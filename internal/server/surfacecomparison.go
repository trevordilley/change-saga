package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

const SurfaceComparison SurfaceKind = "comparison-code"

// ComparisonArgs selects the native contextual page, including its existing
// cursor. A review is named by its route, never by the opening comparison.
type ComparisonArgs struct {
	File, Ref, Target, View, Cursor string
	Limit                           int
}

func (a ComparisonArgs) canonicalSurfaceArgs() ([]byte, error) {
	if a.Limit < 0 || a.Limit > maxSurfacePageLimit {
		return nil, fmt.Errorf("invalid comparison page limit")
	}
	// Native selectors admit Git filenames containing CR/LF. JSON preserves
	// those bytes in the key; route-specific native parsers validate selections.
	return json.Marshal(a)
}

func ComparisonSurfaceRequest(route string, args ComparisonArgs) SurfaceRequest {
	return SurfaceRequest{Kind: SurfaceComparison, Representation: RepresentationAsync, LogicalPath: route, CanonicalArgs: args}
}

// DisplayLines is explicit because ChangeSet deliberately excludes native
// context rows from its ordinary JSON encoding. No projections live here.
type ComparisonSurfaceInputs struct {
	Catalog                                           gitdiff.Catalog
	Changes                                           gitdiff.ChangeSet
	DisplayLines                                      []gitdiff.DisplayLine
	Matched                                           []string
	Owner, SelectedPath, ReviewID, AttributesIdentity string
	Start, End, Total                                 int
	Next                                              string
	Provisional                                       bool
}

func (i ComparisonSurfaceInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	// These are opening labels only. Native catalogFileView/makeFileViews use
	// exact OIDs and owned rows; review metadata also displays exact OIDs.
	// Keep OIDs, repository, atom refs, cursor/window and selections keyed.
	i.Catalog.Mode, i.Catalog.Base, i.Catalog.Head = "", "", ""
	i.Changes.Mode, i.Changes.Base, i.Changes.Head = "", "", ""
	data, err := json.Marshal(i)
	return []fragmentcache.InputValue{{Name: "comparison-code", Value: data}}, err
}

// SourceRoot is borrowed only during Describe/enumeration. Selected callers
// must pair it with ReadSelectedSnapshot's callback context. Owned inputs can
// be projected after both extracted trees and original resolvers are closed.
type ComparisonSurfaceProducer struct {
	Document   *saga.Saga
	Template   *template.Template
	SourceRoot string
	Range      gitdiff.Range
	live       *app
	// Optional native capture hook is package-local, used to exercise drift.
	afterCapture func()
	// Explicit selected-callback raw owner; ordinary/live demand leaves nil.
	capture *selectedComparisonCapture
}

var _ SurfaceProducer = ComparisonSurfaceProducer{}
var _ ReadSurfaceCatalog = ComparisonSurfaceProducer{}
var errComparisonProvisional = errors.New("comparison inputs changed during capture")

func comparisonRoute(route string) (review string, file bool, err error) {
	switch route {
	case "/api/code":
		return "", false, nil
	case "/api/file-diff":
		return "", true, nil
	}
	if strings.HasPrefix(route, "/reviews/") {
		parts := strings.Split(strings.TrimPrefix(route, "/reviews/"), "/")
		if len(parts) == 2 && parts[0] != "" && (parts[1] == "code" || parts[1] == "file-diff") {
			id, decodeErr := url.PathUnescape(parts[0])
			if decodeErr == nil {
				return id, parts[1] == "file-diff", nil
			}
		}
	}
	return "", false, fmt.Errorf("unsupported comparison route")
}

func (p ComparisonSurfaceProducer) captureCatalog(ctx context.Context, view CapturedViewContext, review string) (gitdiff.Catalog, string, error) {
	if p.capture != nil {
		return p.capture.catalog(ctx, p, view, review)
	}
	root, err := gitexec.TopLevel(ctx, p.SourceRoot)
	if err != nil {
		return gitdiff.Catalog{}, "", err
	}
	p.SourceRoot = root
	selected := view.SagaGitSource.Commit != ""
	if selected && (p.SourceRoot == "" || !gitexec.UsesReadTree(ctx, p.SourceRoot) || view.CodeResolver == nil) {
		return gitdiff.Catalog{}, "", fmt.Errorf("selected comparison requires paired callback context and source root")
	}
	var catalog gitdiff.Catalog
	expected := ""
	if selected {
		base, head := view.SourceCommit, view.SourceCommit
		expected = view.AttributesIdentity
		if c := view.Snapshot.Comparison; c.Kind == fragmentcache.CommittedComparison {
			base, head = c.Base, c.Head
		}
		if review != "" {
			found := false
			for _, rng := range view.ReviewRanges {
				if rng.ID == review {
					base, head, expected, found = rng.Base, rng.Head, rng.AttributesIdentity, true
					break
				}
			}
			if !found {
				return catalog, "", fmt.Errorf("review %s requires an independently captured exact range", review)
			}
		}
		// Verify the declared identity against the retained original, not the
		// selected worktree's temporary file URI.
		if err = gitdiff.VerifyRepository(ctx, view.OriginalSourceRepository, p.Document.Manifest.Source.Repository); err != nil {
			return catalog, "", err
		}
		catalog, err = comparisonReadCatalog(ctx, p.SourceRoot, p.Document.Manifest.Source.Repository, base, head, gitdiff.ReadOptions{AllowRepositoryMismatch: true, ExactBounds: true})
	} else if review != "" {
		rng, rangeErr := reviewstate.ResolveRange(ctx, p.SourceRoot, p.Document.FindReview(review))
		if rangeErr != nil {
			return catalog, "", &selectionError{status: 409, message: "The review's range could not be read: " + rangeErr.Error()}
		}
		catalog, err = comparisonReadCatalog(ctx, p.SourceRoot, p.Document.Manifest.Source.Repository, rng.BaseOID, rng.HeadOID, gitdiff.ReadOptions{AllowRepositoryMismatch: true})
	} else if p.live != nil {
		catalog, err = p.live.sourceCatalog(ctx, p.Document.Manifest)
	} else {
		catalog, err = gitdiff.ReadCatalogRange(ctx, p.SourceRoot, p.Document.Manifest.Source.Repository, p.Range, gitdiff.ReadOptions{})
	}
	if err != nil {
		return catalog, "", err
	}
	identity, err := comparisonReadIdentity(ctx, p.SourceRoot, catalog.BaseOID, catalog.HeadOID)
	if err != nil {
		return catalog, "", err
	}
	if selected && identity != expected {
		return catalog, "", errComparisonProvisional
	}
	// Read metadata under the captured effective inputs too: the live catalog
	// cache intentionally tracks revisions, while attributes may change numstat.
	fresh, err := comparisonReadCatalog(ctx, p.SourceRoot, p.Document.Manifest.Source.Repository, catalog.BaseOID, catalog.HeadOID, gitdiff.ReadOptions{AllowRepositoryMismatch: review != "" || selected, ExactBounds: true})
	if err != nil {
		return catalog, "", err
	}
	fresh.Mode, fresh.Base, fresh.Head = catalog.Mode, catalog.Base, catalog.Head
	return fresh, identity, nil
}

func (p ComparisonSurfaceProducer) DescribeSurface(ctx context.Context, view CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	args, ok := request.CanonicalArgs.(ComparisonArgs)
	if !ok || request.Kind != SurfaceComparison || request.Representation != RepresentationAsync || p.Document == nil {
		return SurfaceSpec{}, fmt.Errorf("unsupported comparison surface")
	}
	if _, err := request.canonical(); err != nil {
		return SurfaceSpec{}, err
	}
	if p.capture != nil {
		if err := p.capture.check(ctx, p, view); err != nil {
			return SurfaceSpec{}, err
		}
	} else {
		root, err := gitexec.TopLevel(ctx, p.SourceRoot)
		if err != nil {
			return SurfaceSpec{}, err
		}
		p.SourceRoot = root
	}
	review, fileBody, err := comparisonRoute(request.LogicalPath)
	if err != nil {
		return SurfaceSpec{}, err
	}
	if review != "" && p.Document.FindReview(review) == nil {
		return SurfaceSpec{}, &selectionError{status: 404, message: "review not found"}
	}
	if (!fileBody && (args.Target != "" || args.View != "")) || (fileBody && args.Ref != "") || (review != "" && (args.Target != "" || args.View != "")) {
		return SurfaceSpec{}, fmt.Errorf("invalid comparison route selection")
	}
	if fileBody && args.File == "" {
		return SurfaceSpec{}, &selectionError{status: 400, message: "missing changed file"}
	}
	if p.capture != nil && p.afterCapture == nil {
		if spec, found := p.capture.takeDescription(request); found {
			if err := p.capture.check(ctx, p, view); err != nil {
				return SurfaceSpec{}, err
			}
			return spec, nil
		}
	}
	catalog, identity, err := p.captureCatalog(ctx, view, review)
	if err != nil {
		return SurfaceSpec{}, err
	}
	input := ComparisonSurfaceInputs{Catalog: catalog, Owner: saga.SagaTarget(p.Document.Manifest.ID), ReviewID: review, AttributesIdentity: identity}
	key := "code\x00" + sourceCatalogIdentity(catalog) + "\x00" + args.File + "\x00" + args.Ref
	total := len(catalog.Files)
	if review != "" {
		key = "review-code\x00" + sourceCatalogIdentity(catalog) + "\x00" + args.File
	}
	if !fileBody {
		input.SelectedPath, err = selectedCatalogValues(catalog, args.File, args.Ref)
		if err != nil {
			if _, ok := err.(*selectionError); !ok {
				err = &selectionError{status: 400, message: err.Error()}
			}
			return SurfaceSpec{}, err
		}
	} else {
		// Catalog-only selectors consume owned bytes. Patch/target reads still
		// acquire native inputs and must bracket them with fresh identity checks.
		if p.capture != nil {
			if err := p.capture.validateIdentity(ctx, p, view, catalog, identity); err != nil {
				return SurfaceSpec{}, err
			}
		}
		file, found := catalogFile(catalog, args.File)
		if !found {
			return SurfaceSpec{}, &selectionError{status: 404, message: "changed file not found"}
		}
		input.SelectedPath = args.File
		if args.Target != "" {
			if !targetExists(p.Document, args.Target) {
				return SurfaceSpec{}, &selectionError{status: 400, message: "unknown narrative target"}
			}
			evidence, evidenceErr := loadNarrativeEvidence(p.Document, args.Target)
			if evidenceErr != nil {
				return SurfaceSpec{}, evidenceErr
			}
			resolver, _, close, resolveErr := (PinnedCodeSurfaceProducer{SourceRoot: p.SourceRoot, Range: p.Range}).codeContext(ctx, view)
			if resolveErr != nil {
				return SurfaceSpec{}, resolveErr
			}
			selection, selectionErr := selectCatalogTargetCode(ctx, p.SourceRoot, catalog, evidence, args.Target, args.File, resolver)
			close()
			if selectionErr != nil {
				return SurfaceSpec{}, selectionErr
			}
			input.Changes, input.Owner = selection.changes, args.Target
			for _, atom := range selection.matched {
				input.Matched = append(input.Matched, atom.Ref)
			}
		} else {
			input.Changes, err = gitdiff.ReadFile(ctx, p.SourceRoot, catalog, file)
			if err != nil {
				return SurfaceSpec{}, err
			}
		}
		input.DisplayLines = input.Changes.DisplayLines
		// Native makeFileViews emits each display row, falling back to atoms
		// only when the parser has no display context.
		total = comparisonLineCount(input.Changes, args.File)
		key = "file-diff\x00" + sourceCatalogIdentity(catalog) + "\x00" + args.File + "\x00" + args.Target + "\x00" + args.View
		if review != "" {
			key = "review-file-diff\x00" + sourceCatalogIdentity(catalog) + "\x00" + args.File
		}
	}
	window, err := coveragePageWindow(args.Cursor, strconvLimit(args.Limit), key, total, defaultSurfacePageLimit, maxSurfacePageLimit)
	if err != nil {
		return SurfaceSpec{}, &selectionError{status: 400, message: err.Error()}
	}
	input.Start, input.End, input.Total, input.Next = window.start, window.end, window.total, window.next
	if p.afterCapture != nil {
		p.afterCapture()
	}
	if p.capture != nil {
		if fileBody || p.afterCapture != nil {
			if err := p.capture.validateIdentity(ctx, p, view, catalog, identity); err != nil {
				return SurfaceSpec{}, err
			}
		}
		if err := p.capture.check(ctx, p, view); err != nil {
			return SurfaceSpec{}, err
		}
	} else {
		after, err := comparisonReadIdentity(ctx, p.SourceRoot, catalog.BaseOID, catalog.HeadOID)
		if err != nil {
			return SurfaceSpec{}, err
		}
		if after != identity {
			if view.SagaGitSource.Commit != "" {
				return SurfaceSpec{}, errComparisonProvisional
			}
			input.Provisional = true
		}
	}
	data, err := json.Marshal(input)
	if err != nil {
		return SurfaceSpec{}, err
	}
	var owned ComparisonSurfaceInputs
	if err := json.Unmarshal(data, &owned); err != nil {
		return SurfaceSpec{}, err
	}
	return NewSurfaceSpec(request, owned, narrativeRenderer(), nil)
}

func strconvLimit(limit int) string {
	if limit == 0 {
		return ""
	}
	return strconv.Itoa(limit)
}

// Count the same selected native rows without constructing any display views.
// Mixed product/Saga renames can contain context without a product atom.
func comparisonLineCount(changes gitdiff.ChangeSet, file string) int {
	renames := map[string]string{}
	for _, atom := range changes.Atoms {
		if atom.Event == "rename" && atom.OldPath != "" && atom.NewPath != "" {
			renames[atom.OldPath] = atom.NewPath
		}
	}
	path := func(value string) string {
		if moved := renames[value]; moved != "" {
			return moved
		}
		return value
	}
	atoms := 0
	for _, atom := range changes.Atoms {
		if path(firstNonEmptyString(atom.Path, atom.NewPath)) == file {
			atoms++
		}
	}
	if atoms == 0 {
		return 0
	}
	rows := 0
	for _, line := range changes.DisplayLines {
		if path(line.Path) == file {
			rows++
		}
	}
	if rows == 0 {
		return atoms
	}
	return rows
}

func (p ComparisonSurfaceProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	input, ok := spec.OwnedInputs.(ComparisonSurfaceInputs)
	if !ok || spec.Kind != SurfaceComparison {
		return SurfaceResponse{}, fmt.Errorf("invalid comparison inputs")
	}
	args := spec.CanonicalArgs.(ComparisonArgs)
	_, fileBody, err := comparisonRoute(spec.LogicalPath)
	if err != nil {
		return SurfaceResponse{}, err
	}
	window := pageWindow{start: input.Start, end: input.End, total: input.Total, next: input.Next}
	name := "code-page"
	var data any
	if fileBody {
		input.Changes.DisplayLines = input.DisplayLines
		file, _ := catalogFile(input.Catalog, args.File)
		selected := catalogFileView(input.Catalog, file)
		for _, candidate := range makeFileViews(input.Changes, input.Owner) {
			if candidate.Path == args.File {
				selected = candidate
				break
			}
		}
		if args.Target != "" {
			linked := map[string]bool{}
			for _, ref := range input.Matched {
				linked[ref] = true
			}
			for _, line := range selected.Lines {
				line.Linked = line.Atom != nil && linked[line.Atom.Ref]
			}
		}
		selected.Lines = selected.Lines[input.Start:input.End]
		page := fileDiffPageView{File: selected, NextCursor: input.Next, HasMore: window.hasMore(), Returned: input.End - input.Start}
		if input.ReviewID != "" {
			page.ReviewBase, page.ReviewHead = input.Catalog.BaseOID, input.Catalog.HeadOID
		}
		name, data = "file-diff-page", page
		if args.View == "manifest" {
			name = "manifest-file-diff-page"
		}
	} else {
		data = projectComparisonCode(input)
	}
	tmpl := p.Template
	if tmpl == nil {
		return SurfaceResponse{}, fmt.Errorf("comparison requires native page templates")
	}
	var body bytes.Buffer
	if err := tmpl.ExecuteTemplate(&body, name, data); err != nil {
		return SurfaceResponse{}, err
	}
	response := SurfaceResponse{Completion: SurfaceCompleted, Body: body.Bytes(), MediaType: "text/html; charset=utf-8", Status: 200, Headers: comparisonPageHeaders(window)}
	if input.Provisional {
		response.Completion = SurfaceFailed
		return response, errComparisonProvisional
	}
	return response, ctx.Err()
}

func projectComparisonCode(input ComparisonSurfaceInputs) codePageView {
	catalog := input.Catalog
	base := ""
	if input.ReviewID != "" {
		base = reviewHref(input.ReviewID)
	}
	view := func(summary gitdiff.FileSummary) *FileDiffView {
		file := catalogFileView(catalog, summary)
		if base != "" {
			file.Href = codeDiffURLAt(base, file.Path, "")
		}
		file.Selected = file.Path == input.SelectedPath
		return file
	}
	files := make([]*FileDiffView, 0, input.End-input.Start)
	for _, file := range catalog.Files[input.Start:input.End] {
		files = append(files, view(file))
	}
	result := codePageView{Tree: makeChangedFileTree(files), RelatedEmpty: "Loading explanations…", DiffHref: "/api/file-diff", Explanations: true, EmptyNote: "No product code changes in this comparison.", TotalFiles: len(catalog.Files), NextCursor: input.Next, HasMore: input.End < input.Total, Returned: input.End - input.Start}
	if file, ok := catalogFile(catalog, input.SelectedPath); ok {
		result.Selected = view(file)
	}
	if base != "" {
		result.RelatedEmpty, result.DiffHref, result.EmptyNote, result.Explanations, result.DiffLimit = "", base+"/file-diff", "This review's range changes no files.", false, maxDiffPageLimit
	}
	return result
}

func comparisonPageHeaders(window pageWindow) []fragmentcache.Header {
	result := []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: "no-store"}, {Name: fragmentcache.HeaderTotal, Value: strconv.Itoa(window.total)}, {Name: fragmentcache.HeaderReturned, Value: strconv.Itoa(window.end - window.start)}, {Name: fragmentcache.HeaderHasMore, Value: strconv.FormatBool(window.hasMore())}}
	if window.next != "" {
		result = append(result, fragmentcache.Header{Name: fragmentcache.HeaderNextCursor, Value: window.next})
	}
	return result
}

// Discover continuations from owned native windows, including on cache hits.
// File choices are finite catalog selections, not parsed out of rendered HTML.
func (p ComparisonSurfaceProducer) DiscoverReadDependencies(ctx context.Context, spec SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	input, ok := spec.OwnedInputs.(ComparisonSurfaceInputs)
	if !ok {
		return nil, fmt.Errorf("invalid comparison dependencies")
	}
	args := spec.CanonicalArgs.(ComparisonArgs)
	var reads []SurfaceRequest
	if input.Next != "" {
		next := args
		next.Cursor = input.Next
		reads = append(reads, ComparisonSurfaceRequest(spec.LogicalPath, next))
	}
	_, fileBody, err := comparisonRoute(spec.LogicalPath)
	if err != nil {
		return nil, err
	}
	if !fileBody && input.SelectedPath != "" {
		route := "/api/file-diff"
		selected := ComparisonArgs{File: input.SelectedPath}
		if input.ReviewID != "" {
			route, selected.Limit = reviewHref(input.ReviewID)+"/file-diff", maxDiffPageLimit
		}
		reads = append(reads, ComparisonSurfaceRequest(route, selected))
	}
	return reads, ctx.Err()
}

// Enumerate the finite native file/old-new/target/view selections. Pagination
// closure is described without projecting rows; normal demand stays one page.
func (p ComparisonSurfaceProducer) EnumerateReadSurfaces(ctx context.Context, view CapturedViewContext, yield func(CatalogSurface) error) error {
	if yield == nil || p.Document == nil {
		return fmt.Errorf("comparison catalog requires document and visitor")
	}
	walk := func(route string, args ComparisonArgs) error {
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			request := ComparisonSurfaceRequest(route, args)
			spec, err := p.DescribeSurface(ctx, view, request)
			if err != nil {
				return err
			}
			visit := func() error { return yield(CatalogSurface{Request: request, Use: ReadSurfaceUtility}) }
			if p.capture != nil {
				err = p.capture.withDescription(spec, visit)
			} else {
				err = visit()
			}
			if err != nil {
				return err
			}
			next := spec.OwnedInputs.(ComparisonSurfaceInputs).Next
			if next == "" {
				return nil
			}
			args.Cursor = next
		}
	}
	ranges := []string{""}
	for _, review := range p.Document.Reviews {
		ranges = append(ranges, review.ID)
	}
	for _, review := range ranges {
		catalog, _, err := p.captureCatalog(ctx, view, review)
		if err != nil {
			return err
		}
		code, diff := "/api/code", "/api/file-diff"
		if review != "" {
			code, diff = reviewHref(review)+"/code", reviewHref(review)+"/file-diff"
		}
		if err := walk(code, ComparisonArgs{}); err != nil {
			return err
		}
		for _, file := range catalog.Files {
			if err := walk(code, ComparisonArgs{File: file.Path}); err != nil {
				return err
			}
			for _, location := range []coderef.Location{{Commit: catalog.BaseOID, Path: firstNonEmptyString(file.OldPath, file.Path)}, {Commit: catalog.HeadOID, Path: firstNonEmptyString(file.NewPath, file.Path)}} {
				for _, selectedFile := range []string{"", file.Path} {
					if err := walk(code, ComparisonArgs{File: selectedFile, Ref: location.String()}); err != nil {
						return err
					}
				}
			}
			limits := []int{0}
			if review != "" {
				limits = append(limits, maxDiffPageLimit)
			}
			for _, limit := range limits {
				if err := walk(diff, ComparisonArgs{File: file.Path, Limit: limit}); err != nil {
					return err
				}
			}
			if review == "" {
				if err := walk(diff, ComparisonArgs{File: file.Path, View: "manifest"}); err != nil {
					return err
				}
			}
		}
		if review != "" {
			continue
		}
		// Every native target can carry authored code, including chapter and
		// slide roll-ups. Only its referenced catalog files are reachable.
		targets := []string{saga.SagaTarget(p.Document.Manifest.ID)}
		var sections func(*saga.Section)
		sections = func(section *saga.Section) {
			targets = append(targets, section.Target)
			for _, fragment := range section.Fragments {
				targets = append(targets, fragment.Target)
				for _, item := range fragment.Landmarks {
					targets = append(targets, item.Target)
				}
			}
			for _, child := range section.Children {
				sections(child)
			}
		}
		sections(p.Document.Section)
		seen := map[string]bool{}
		for _, target := range targets {
			if target == "" || seen[target] {
				continue
			}
			seen[target] = true
			evidence, err := loadNarrativeEvidence(p.Document, target)
			if err != nil {
				return err
			}
			for _, file := range catalogFilesForEvidence(catalog, evidence) {
				for _, mode := range []string{"", "manifest"} {
					if err := walk(diff, ComparisonArgs{File: file.Path, Target: target, View: mode}); err != nil {
						return err
					}
				}
			}
		}
	}
	return ctx.Err()
}

func comparisonHTTPArgs(r *http.Request) (ComparisonArgs, error) {
	q := r.URL.Query()
	args := ComparisonArgs{File: q.Get("file"), Ref: q.Get("ref"), Target: q.Get("target"), View: q.Get("view"), Cursor: q.Get("cursor")}
	if raw := q.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 {
			return args, fmt.Errorf("limit must be between 1 and %d", maxSurfacePageLimit)
		}
		if limit > maxSurfacePageLimit {
			limit = maxSurfacePageLimit
		}
		args.Limit = limit
	}
	// Discard query selections that these native routes have always ignored.
	review, fileBody, _ := comparisonRoute(r.URL.EscapedPath())
	if fileBody {
		args.Ref = ""
	} else {
		args.Target, args.View = "", ""
	}
	if review != "" {
		args.Target, args.View = "", ""
	}
	if _, err := args.canonicalSurfaceArgs(); err != nil {
		return args, err
	}
	return args, nil
}

func (a *app) writeComparisonSurface(w http.ResponseWriter, r *http.Request, document *saga.Saga) {
	args, err := comparisonHTTPArgs(r)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	producer := ComparisonSurfaceProducer{Document: document, Template: a.template, SourceRoot: a.sourceDir, Range: a.rng, live: a}
	preparer := a.liveSurfacePreparer(producer)
	spec, err := preparer.DescribeSurface(r.Context(), CapturedViewContext{}, ComparisonSurfaceRequest(r.URL.EscapedPath(), args))
	if err != nil {
		status := 500
		if selected, ok := err.(*selectionError); ok {
			status = selected.status
		}
		http.Error(w, err.Error(), status)
		return
	}
	var ready PrepareResult
	if spec.OwnedInputs.(ComparisonSurfaceInputs).Provisional {
		ready.SurfaceResponse, err = producer.RenderSurface(r.Context(), spec)
	} else {
		ready, err = preparer.PrepareSurface(r.Context(), spec)
	}
	if err != nil && !errors.Is(err, errComparisonProvisional) {
		http.Error(w, "The comparison could not be rendered.", 500)
		return
	}
	writeIncrementalHeaders(w, ready.MediaType)
	for _, header := range ready.Headers {
		w.Header().Set(string(header.Name), header.Value)
	}
	if ready.Status != 0 {
		w.WriteHeader(ready.Status)
	}
	n, writeErr := w.Write(ready.Body)
	if writeErr == nil && n == len(ready.Body) && http.NewResponseController(w).Flush() == nil && ready.descriptor != nil && a.fragmentPersistence != nil {
		if key := a.fragmentPersistence.contextFor(document); key != nil {
			a.fragmentPersistence.trySubmit(preparedNarrativeFragment{Discovery: ready.discovery, DiscoveryStore: ready.discoveryStore, Body: ready.Body, ContentType: ready.MediaType, Descriptor: *ready.descriptor, Entry: &fragmentcache.Entry{Version: fragmentcache.IdentityVersion, Context: *key, Surface: spec.Surface, Input: spec.InputFingerprint}})
		}
	}
}
