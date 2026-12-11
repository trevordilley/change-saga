package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

const SurfaceCoverage SurfaceKind = "coverage"

// CoverageArgs is the native finite coverage selection. Documented scope is
// independent of the opening comparison. Review names a review's own range.
type CoverageArgs struct {
	Mode, Scope, File, Target, Review, Cursor string
	Limit                                     int
}

func (a CoverageArgs) canonicalSurfaceArgs() ([]byte, error) {
	for _, v := range []string{a.Mode, a.Scope, a.Target, a.Review, a.Cursor} {
		if strings.TrimSpace(v) != v || strings.ContainsAny(v, "\r\n\x00") {
			return nil, fmt.Errorf("invalid coverage selection")
		}
	}
	if a.Limit < 0 || a.Limit > maxSurfacePageLimit {
		return nil, fmt.Errorf("invalid coverage page limit")
	}
	return json.Marshal(a)
}
func CoverageSurfaceRequest(path string, args CoverageArgs) SurfaceRequest {
	if path == "/api/coverage" && args.Mode == "" {
		args.Mode = "code"
	}
	return SurfaceRequest{Kind: SurfaceCoverage, Representation: RepresentationAsync, LogicalPath: path, CanonicalArgs: args}
}
func CoverageTotalsSurfaceRequest() SurfaceRequest {
	return CoverageSurfaceRequest("/api/totals", CoverageArgs{})
}

// CapturedCoverageComparison retains the native report and native reverse
// indexes, never a source diff body, document locator or rendered chunk.
// Ownership is explicit because coverage.Report intentionally omits it in JSON.
type CapturedCoverageComparison struct {
	Visuals                []requirements.InventoryVisualInputs
	Changes                gitdiff.ChangeSet
	Report                 coverage.Report
	Ownership              map[string][]coverage.Assignment
	Identity               string
	FileOrder, TargetOrder []string
	FileAtoms, TargetAtoms map[string][]int
	TargetFiles            map[string][]string
	TargetFileAtoms        map[string]map[string][]int
	FileCoverage           map[string]ManifestFileView
	Locations              map[string]ManifestOwnerView
}

func captureCoverageComparison(s *reviewSnapshot) *CapturedCoverageComparison {
	c := &CapturedCoverageComparison{Changes: s.changes, Report: s.report, Ownership: s.report.Ownership, Identity: s.identity, FileOrder: s.fileOrder, TargetOrder: s.targetOrder, FileAtoms: s.fileAtoms, TargetAtoms: s.targetAtoms, TargetFiles: s.targetFiles, TargetFileAtoms: s.targetFileAtoms, FileCoverage: s.fileCoverage, Locations: map[string]ManifestOwnerView{}}
	c.Visuals = s.coverageVisuals
	c.Changes.DisplayLines = nil
	c.Changes.Base, c.Changes.Head = c.Changes.BaseOID, c.Changes.HeadOID
	c.Report.Base, c.Report.Head = c.Report.BaseOID, c.Report.HeadOID
	for target, location := range s.locations {
		c.Locations[target] = location.ManifestOwnerView
	}
	return c
}
func (c CapturedCoverageComparison) snapshot() *reviewSnapshot {
	s := &reviewSnapshot{changes: c.Changes, report: c.Report, identity: c.Identity, fileOrder: c.FileOrder, targetOrder: c.TargetOrder, fileAtoms: c.FileAtoms, targetAtoms: c.TargetAtoms, targetFiles: c.TargetFiles, targetFileAtoms: c.TargetFileAtoms, fileCoverage: c.FileCoverage, locations: map[string]manifestTargetLocation{}}
	s.report.Ownership = c.Ownership
	for target, location := range c.Locations {
		s.locations[target] = manifestTargetLocation{ManifestOwnerView: location}
	}
	return s
}

type capturedCoverageWindow struct {
	Start, End, Total int
	Next              string
	Paged             bool
}

func (w capturedCoverageWindow) native() pageWindow {
	return pageWindow{start: w.Start, end: w.End, total: w.Total, next: w.Next}
}

type CoverageSurfaceInputs struct {
	Comparison           *CapturedCoverageComparison
	Observed             []capturedObservedRecord
	Observing            bool
	Owners               *capturedCoverageOwners
	Review               *reviewstate.Report
	AttributesIdentity   string
	Window               capturedCoverageWindow
	Pending, Provisional bool
	readiness            SurfaceReadiness
}

func (i CoverageSurfaceInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	data, err := json.Marshal(i)
	return []fragmentcache.InputValue{{Name: "native-coverage", Value: data}}, err
}

// NewCoverageSurfaceProducer creates the native provider for borrowed selected
// files. Keep both this SourceRoot and the callback context; exact object reads
// use the retained original resolver through the pinned-code native adapter.
// Its native app is the sole report/cache owner for this capture, not a second
// coverage implementation or report cache.
func NewCoverageSurfaceProducer(document *saga.Saga, sourceRoot string, rng gitdiff.Range, tmpl *template.Template) *CoverageSurfaceProducer {
	return &CoverageSurfaceProducer{native: &app{root: document.Root, sourceDir: sourceRoot, rng: rng, template: tmpl}, Document: document, Template: tmpl}
}

type CoverageSurfaceProducer struct {
	Document *saga.Saga
	Template *template.Template
	native   *app
}

var _ SurfaceProducer = (*CoverageSurfaceProducer)(nil)
var _ ReadSurfaceCatalog = (*CoverageSurfaceProducer)(nil)

func (p *CoverageSurfaceProducer) DescribeSurface(ctx context.Context, view CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	if p == nil || p.native == nil || p.Document == nil {
		return SurfaceSpec{}, fmt.Errorf("coverage requires a native provider and document")
	}
	if view.SagaGitSource.Commit != "" {
		selected := SelectedSnapshot{View: view, SourceRoot: p.native.sourceDir, SagaRoot: p.Document.Root}
		if err := selected.ValidateSourceInputs(ctx); err != nil {
			return SurfaceSpec{}, err
		}
		spec, err := p.describeSurface(ctx, view, request)
		if err != nil {
			return spec, err
		}
		if err := selected.ValidateSourceInputs(ctx); err != nil {
			return SurfaceSpec{}, err
		}
		return spec, nil
	}
	return p.describeSurface(ctx, view, request)
}
func (p *CoverageSurfaceProducer) describeSurface(ctx context.Context, view CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	args, ok := request.CanonicalArgs.(CoverageArgs)
	if !ok || request.Kind != SurfaceCoverage || request.Representation != RepresentationAsync || p.native == nil || p.Document == nil {
		return SurfaceSpec{}, fmt.Errorf("unsupported coverage surface")
	}
	if _, err := request.canonical(); err != nil {
		return SurfaceSpec{}, err
	}
	if err := validateCoverageRequest(request, args); err != nil {
		return SurfaceSpec{}, err
	}
	a := p.native
	input := CoverageSurfaceInputs{}
	switch {
	case args.Review != "":
		report, attrs, provisional, err := p.captureReviewCoverage(ctx, view, args.Review)
		if err != nil {
			return SurfaceSpec{}, err
		}
		input.Review, input.AttributesIdentity, input.Provisional = report, attrs, provisional
	case request.LogicalPath == "/api/file-owners":
		catalog, err := a.sourceCatalog(ctx, p.Document.Manifest)
		if err != nil {
			return SurfaceSpec{}, err
		}
		owners, err := p.captureFileOwners(ctx, view, catalog, args.File)
		if err != nil {
			return SurfaceSpec{}, err
		}
		input.Owners = owners
		input.Provisional = owners.Provisional
		input.AttributesIdentity, err = p.comparisonIdentity(ctx, catalog.BaseOID, catalog.HeadOID)
		if err != nil {
			return SurfaceSpec{}, err
		}
	case (request.LogicalPath == "/api/coverage" && args.Scope == "documented") || a.rng.Observe() && (request.LogicalPath == "/api/coverage" || request.LogicalPath == "/api/totals"):
		graph, documented, err := a.observeGraph(ctx)
		if err != nil {
			return SurfaceSpec{}, err
		}
		resolver, head, close, err := (PinnedCodeSurfaceProducer{SourceRoot: a.sourceDir, Range: a.rng, AllowUnavailable: view.SagaGitSource.Commit == ""}).codeContext(ctx, view)
		if err != nil {
			return SurfaceSpec{}, err
		}
		defer close()
		settled := &settledResolver{resolver: resolver}
		if resolver == nil {
			input.Observed = captureObservedCoverage(ctx, graph, documented, nil, head)
			input.Provisional = true
		} else {
			input.Observed = captureObservedCoverage(ctx, graph, documented, settled, head)
			input.Provisional = settled.provisional.Load()
		}
		input.Observing = true
		if resolver != nil {
			input.AttributesIdentity, err = p.comparisonIdentity(ctx, head, head)
			if err != nil {
				return SurfaceSpec{}, err
			}
		}
	default:
		current := a.captureSnapshot(ctx)
		if current == nil {
			a.cache.mutex.Lock()
			building, done, buildErr := a.cache.building, a.cache.done, a.cache.buildErr
			a.cache.mutex.Unlock()
			if !building {
				if buildErr == nil {
					buildErr = fmt.Errorf("The saga could not be loaded.")
				}
				return SurfaceSpec{}, buildErr
			}
			input.Pending = true
			input.readiness = coverageReadiness{Producer: p, View: view, Request: request, Done: done}
			return NewSurfaceSpec(request, input, narrativeRenderer(), nil)
		}
		if current.diffErr != nil {
			return SurfaceSpec{}, fmt.Errorf("The source comparison could not be loaded: %w", current.diffErr)
		}
		if view.Snapshot.Comparison.Kind == fragmentcache.CommittedComparison && (current.changes.BaseOID != view.Snapshot.Comparison.Base || current.changes.HeadOID != view.Snapshot.Comparison.Head) {
			return SurfaceSpec{}, fmt.Errorf("coverage did not preserve selected exact comparison bounds")
		}
		input.Comparison = captureCoverageComparison(current)
		input.Provisional = current.provisional || current.coverageFallback
		// Bind bytes to the environment verified around their construction,
		// rather than relabeling a cached report with later current settings.
		input.AttributesIdentity = current.comparisonIdentity
		if input.AttributesIdentity == "" {
			input.Provisional = true
		}
		key, total, limit := "", 0, defaultSurfacePageLimit
		switch request.LogicalPath {
		case "/api/coverage":
			total = len(current.fileOrder)
			if args.Mode == "saga" {
				total = len(current.targetOrder) + len(current.report.StaleReferences)
			}
			key = "coverage\x00" + current.identity + "\x00" + args.Mode
		case "/api/coverage-file":
			indexes, found := current.fileAtoms[args.File]
			if !found {
				return SurfaceSpec{}, &selectionError{status: 404, message: "changed file not found"}
			}
			total, limit = len(indexes), maxSurfacePageLimit
			key = "coverage-file\x00" + current.identity + "\x00" + args.File
		case "/api/coverage-target":
			paths, found := current.targetFiles[args.Target]
			if !found {
				return SurfaceSpec{}, &selectionError{status: 404, message: "coverage target not found"}
			}
			total = len(paths)
			key = "coverage-target\x00" + current.identity + "\x00" + args.Target
		}
		if key != "" {
			rawLimit := ""
			if args.Limit != 0 {
				rawLimit = strconv.Itoa(args.Limit)
			}
			window, err := coveragePageWindow(args.Cursor, rawLimit, key, total, limit, maxSurfacePageLimit)
			if err != nil {
				return SurfaceSpec{}, &selectionError{status: 400, message: err.Error()}
			}
			input.Window = capturedCoverageWindow{Start: window.start, End: window.end, Total: window.total, Next: window.next, Paged: true}
		}
	}
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	// Detach authored slices, report maps, and diagnostic records before callback
	// cleanup. Only owned portable values survive into projection/template work.
	data, err := json.Marshal(input)
	if err != nil {
		return SurfaceSpec{}, err
	}
	var owned CoverageSurfaceInputs
	if err = json.Unmarshal(data, &owned); err != nil {
		return SurfaceSpec{}, err
	}
	return NewSurfaceSpec(request, owned, narrativeRenderer(), nil)
}
func validateCoverageRequest(r SurfaceRequest, a CoverageArgs) error {
	bad := func() error { return &selectionError{status: 400, message: "invalid coverage selection"} }
	switch r.LogicalPath {
	case "/api/coverage":
		if a.Mode != "code" && a.Mode != "saga" {
			return &selectionError{status: 400, message: "mode must be code or saga"}
		}
		if a.Scope != "" && a.Scope != "documented" || a.File != "" || a.Target != "" || a.Review != "" {
			return bad()
		}
	case "/api/coverage-file":
		if a.Target != "" || a.Mode != "" || a.Scope != "" || a.Review != "" {
			return bad()
		}
	case "/api/coverage-target":
		if a.File != "" || a.Mode != "" || a.Scope != "" || a.Review != "" {
			return bad()
		}
	case "/api/totals":
		if a != (CoverageArgs{}) {
			return bad()
		}
	case "/api/file-owners":
		if a.File == "" {
			return &selectionError{status: 400, message: "file is required"}
		}
		if a != (CoverageArgs{File: a.File}) {
			return bad()
		}
	default:
		if a.Review == "" || a != (CoverageArgs{Review: a.Review}) || r.LogicalPath != reviewHref(a.Review)+"/coverage" {
			return bad()
		}
	}
	return nil
}
func (p *CoverageSurfaceProducer) comparisonIdentity(ctx context.Context, base, head string) (string, error) {
	top, err := gitexec.TopLevel(ctx, p.native.sourceDir)
	if err != nil {
		return "", err
	}
	return gitdiff.ComparisonIdentity(ctx, top, base, head)
}

func (p *CoverageSurfaceProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	input, ok := spec.OwnedInputs.(CoverageSurfaceInputs)
	if !ok || spec.Kind != SurfaceCoverage || spec.Representation != RepresentationAsync {
		return SurfaceResponse{}, fmt.Errorf("invalid coverage inputs")
	}
	if input.Pending {
		return SurfaceResponse{Completion: SurfacePending, Status: 202, MediaType: "text/plain; charset=utf-8", Body: []byte("Building review cache\n"), Headers: []fragmentcache.Header{{Name: "Retry-After", Value: "1"}}, Readiness: input.readiness}, nil
	}
	if input.Comparison != nil {
		for _, visual := range input.Comparison.Visuals {
			if err := visual.ValidateRendered(); err != nil {
				return SurfaceResponse{}, err
			}
		}
	}
	args, ok := spec.CanonicalArgs.(CoverageArgs)
	if !ok {
		return SurfaceResponse{}, fmt.Errorf("invalid coverage args")
	}
	name := ""
	var data any
	tmpl := p.Template
	switch {
	case input.Review != nil:
		v := reviewCoverageSurfaceView{Report: *input.Review}
		if input.Review.Coverage != nil {
			v.Coverage = reviewCoverage(input.Review.Coverage)
		}
		name, data, tmpl = "review-coverage-surface", v, reviewTemplates
	case input.Owners != nil:
		name, data = "file-owners", input.Owners.project()
	case input.Observing:
		mode := args.Mode
		if mode == "" {
			mode = "saga"
		}
		name, data = "observe-coverage-page", projectObservedCoverage(input.Observed, mode)
		if spec.LogicalPath == "/api/totals" {
			name = "observe-totals"
		}
	case input.Comparison != nil:
		s := input.Comparison.snapshot()
		w := input.Window.native()
		switch spec.LogicalPath {
		case "/api/coverage":
			name, data = "coverage-page", projectCoveragePage(s, args.Mode, w)
		case "/api/coverage-file":
			name, data = "coverage-file-page", projectCoverageFile(s, args.File, s.fileAtoms[args.File], w)
		case "/api/coverage-target":
			name, data = "coverage-target-page", projectCoverageTarget(s, args.Target, s.targetFiles[args.Target], w)
		case "/api/totals":
			name, data = "coverage-totals", snapshotCoverageTotals(s)
		}
	}
	if tmpl == nil || name == "" {
		return SurfaceResponse{}, fmt.Errorf("missing native coverage template")
	}
	var body bytes.Buffer
	if err := tmpl.ExecuteTemplate(&body, name, data); err != nil {
		return SurfaceResponse{}, err
	}
	response := SurfaceResponse{Completion: SurfaceCompleted, Status: 200, MediaType: "text/html; charset=utf-8", Body: body.Bytes()}
	if input.Window.Paged {
		response.Headers = coverageWindowHeaders(input.Window.native())
	}
	if input.Provisional {
		response.Completion = SurfaceFailed
	}
	return response, ctx.Err()
}
func snapshotCoverageTotals(s *reviewSnapshot) *coverageTotalsView {
	return &coverageTotalsView{Files: len(s.fileOrder), Total: s.report.Summary.Total, Covered: s.report.Summary.Covered, Uncovered: s.report.Summary.Uncovered, Overlapping: s.report.Summary.Overlapping, Orphaned: s.report.Summary.Stale, Complete: s.report.Complete}
}
func coverageWindowHeaders(w pageWindow) []fragmentcache.Header {
	headers := []fragmentcache.Header{{Name: "X-Change-Saga-Total", Value: strconv.Itoa(w.total)}, {Name: "X-Change-Saga-Returned", Value: strconv.Itoa(w.end - w.start)}, {Name: "X-Change-Saga-Has-More", Value: strconv.FormatBool(w.hasMore())}}
	if w.next != "" {
		headers = append(headers, fragmentcache.Header{Name: "X-Change-Saga-Next-Cursor", Value: w.next})
	}
	return headers
}

type coverageReadiness struct {
	Producer *CoverageSurfaceProducer
	View     CapturedViewContext
	Request  SurfaceRequest
	Done     <-chan struct{}
}

func (r coverageReadiness) AwaitSurface(ctx context.Context) (SurfaceSpec, error) {
	if r.Done == nil {
		return SurfaceSpec{}, fmt.Errorf("coverage build has no readiness continuation")
	}
	select {
	case <-ctx.Done():
		return SurfaceSpec{}, ctx.Err()
	case <-r.Done:
	}
	state, buildErr := r.Producer.native.snapshotState()
	if state != "ready" {
		if buildErr == nil {
			buildErr = fmt.Errorf("coverage preparation did not publish a stable report")
		}
		return SurfaceSpec{}, buildErr
	}
	spec, err := r.Producer.DescribeSurface(ctx, r.View, r.Request)
	if err == nil && spec.OwnedInputs.(CoverageSurfaceInputs).Pending {
		err = fmt.Errorf("coverage preparation did not become ready")
	}
	return spec, err
}

// Live demand shares the normal owner lookup. Optional persistence starts only
// after complete Write and supported Flush, through its existing bounded intake.
func (a *app) writeCoverageSurface(w http.ResponseWriter, r *http.Request, args CoverageArgs) {
	// Preserve the native cold boundary before even a Saga load. Managed builds
	// already own their work; foreground pending reads return immediately.
	if !a.rng.Observe() && args.Scope != "documented" && args.Review == "" && r.URL.Path != "/api/file-owners" {
		if state, _ := a.snapshotState(); state == "building" {
			w.Header().Set("Retry-After", "1")
			http.Error(w, "Building review cache", 202)
			return
		}
	}

	document := a.narrativeDocument(r.Context())
	if document == nil {
		http.Error(w, "The saga could not be loaded.", 500)
		return
	}
	p := &CoverageSurfaceProducer{Document: document, Template: a.template, native: a}
	request := CoverageSurfaceRequest(r.URL.Path, args)
	preparer := a.liveSurfacePreparer(p)
	spec, err := preparer.DescribeSurface(r.Context(), CapturedViewContext{}, request)
	if err != nil {
		status := 500
		if selection, ok := err.(*selectionError); ok {
			status = selection.status
		}
		http.Error(w, err.Error(), status)
		return
	}
	var result PrepareResult
	if spec.OwnedInputs.(CoverageSurfaceInputs).Provisional {
		result.SurfaceResponse, err = p.RenderSurface(r.Context(), spec)
	} else {
		result, err = preparer.PrepareSurface(r.Context(), spec)
	}
	if err != nil {
		// A broken inventory's native live view remains the bare coverage
		// report. The raw required check still failed: never look up or publish
		// this fallback as immutable successful output.
		if input := spec.OwnedInputs.(CoverageSurfaceInputs); input.Comparison != nil && len(input.Comparison.Visuals) > 0 && r.Context().Err() == nil {
			if current := a.snapshot(r.Context()); current != nil && current.coverageFallback {
				fallback, describeErr := p.DescribeSurface(r.Context(), CapturedViewContext{}, request)
				if describeErr != nil {
					status := 500
					if selected, ok := describeErr.(*selectionError); ok {
						status = selected.status
					}
					http.Error(w, describeErr.Error(), status)
					return
				}
				result = PrepareResult{}
				result.SurfaceResponse, err = p.RenderSurface(r.Context(), fallback)
			}
		}
	}
	if err != nil {
		http.Error(w, "The coverage could not be rendered.", 500)
		return
	}
	writeIncrementalHeaders(w, result.MediaType)
	for _, header := range result.Headers {
		w.Header().Set(string(header.Name), header.Value)
	}
	w.WriteHeader(result.Status)
	n, err := w.Write(result.Body)
	if err == nil && n == len(result.Body) && result.descriptor != nil && http.NewResponseController(w).Flush() == nil && a.fragmentPersistence != nil {
		if key := a.fragmentPersistence.contextFor(document); key != nil {
			a.fragmentPersistence.trySubmit(preparedNarrativeFragment{Discovery: result.discovery, DiscoveryStore: result.discoveryStore, Body: result.Body, ContentType: result.MediaType, Descriptor: *result.descriptor, Entry: &fragmentcache.Entry{Version: fragmentcache.IdentityVersion, Context: *key, Surface: spec.Surface, Input: spec.InputFingerprint}})
		}
	}
}
func coverageArgsFromHTTP(r *http.Request) (CoverageArgs, error) {
	q := r.URL.Query()
	a := CoverageArgs{Mode: q.Get("mode"), Scope: q.Get("scope"), File: q.Get("file"), Target: q.Get("target"), Cursor: q.Get("cursor")}
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return a, fmt.Errorf("limit must be between 1 and %d", maxSurfacePageLimit)
		}
		a.Limit = min(n, maxSurfacePageLimit)
	}
	return a, nil
}

// Exact required review ranges bypass moving-ref and landed-parent fallback.
// The native coverage evaluator/report cache remains the only implementation.
func (p *CoverageSurfaceProducer) captureReviewCoverage(ctx context.Context, view CapturedViewContext, id string) (*reviewstate.Report, string, bool, error) {
	document, validation, err := saga.Load(p.Document.Root)
	if err != nil || !validation.Valid {
		return nil, "", false, fmt.Errorf("The saga could not be loaded. Run change-saga validate for details.")
	}
	review := document.FindReview(id)
	if review == nil {
		return nil, "", false, &selectionError{status: 404, message: "review not found"}
	}
	if view.SagaGitSource.Commit == "" {
		report := p.native.reviewReports(ctx, document, []*saga.Review{review})[0]
		attrs := ""
		contextKnown := true
		if report.Range != nil {
			var err error
			attrs, err = p.comparisonIdentity(ctx, report.Range.BaseOID, report.Range.HeadOID)
			if err != nil {
				contextKnown = false
			}
		}
		provisional := report.Coverage == nil || !contextKnown
		if contextKnown && report.Range != nil && report.Coverage != nil {
			settled, err := p.native.cachedReviewCoverageMatches(review, *report.Range, document.Manifest.Source.Repository, attrs, report.Coverage)
			if err != nil {
				return nil, "", false, err
			}
			// The native report cache refuses every provisional resolution. A
			// concurrent eviction is conservative: diagnostics stay readable live.
			provisional = !settled
		}
		return &reviewstate.Report{Range: report.Range, Merged: report.Merged, Diagnostics: report.Diagnostics, Coverage: report.Coverage}, attrs, provisional, nil
	}
	var selected *CapturedRange
	for index := range view.ReviewRanges {
		if view.ReviewRanges[index].ID == id {
			selected = &view.ReviewRanges[index]
			break
		}
	}
	if selected == nil {
		return nil, "", false, fmt.Errorf("required exact range for review %s was not captured", id)
	}
	resolver, _, close, err := (PinnedCodeSurfaceProducer{SourceRoot: p.native.sourceDir}).codeContext(ctx, view)
	if err != nil {
		return nil, "", false, err
	}
	defer close()
	for _, oid := range []string{selected.Base, selected.Head} {
		exists, err := resolver.CommitExists(ctx, oid)
		if err != nil || !exists {
			return nil, "", false, fmt.Errorf("required review commit %s is unavailable", oid)
		}
	}
	attrs, err := p.comparisonIdentity(ctx, selected.Base, selected.Head)
	if err != nil {
		return nil, "", false, err
	}
	if attrs != selected.AttributesIdentity {
		return nil, "", false, fmt.Errorf("native source comparison inputs changed during capture")
	}
	rng := reviewstate.Range{BaseOID: selected.Base, HeadOID: selected.Head, Frozen: review.Merged != nil}
	if !rng.Frozen {
		rng.Following = firstNonEmptyString(review.Head, "HEAD")
	}

	settled := &settledResolver{resolver: resolver}
	covered, err := p.native.reviewCoverageWithResolver(ctx, review, rng, document.Manifest.Source.Repository, settled)
	if err != nil {
		return nil, "", false, err
	}
	if covered.BaseOID != selected.Base || covered.HeadOID != selected.Head {
		return nil, "", false, fmt.Errorf("review coverage did not preserve required exact range")
	}
	report := &reviewstate.Report{Range: &rng, Merged: review.Merged, Coverage: covered}
	if settled.provisional.Load() {
		return nil, "", false, fmt.Errorf("required review coverage is provisional")
	}
	return report, attrs, false, nil
}

// The catalog seeds every semantic file/target/review selection. Continuation
// requests come from native windows on hits and misses alike.
func (p *CoverageSurfaceProducer) EnumerateReadSurfaces(ctx context.Context, view CapturedViewContext, yield func(CatalogSurface) error) error {
	if p == nil || p.native == nil || p.Document == nil || yield == nil {
		return fmt.Errorf("coverage catalog requires a native provider and callback")
	}
	emit := func(request SurfaceRequest) error {
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := yield(CatalogSurface{Request: request, Use: ReadSurfaceUtility}); err != nil {
				return err
			}
			spec, err := p.DescribeSurface(ctx, view, request)
			if err != nil {
				return err
			}
			input := spec.OwnedInputs.(CoverageSurfaceInputs)
			if input.Pending {
				spec, err = input.readiness.AwaitSurface(ctx)
				if err != nil {
					return err
				}
				input = spec.OwnedInputs.(CoverageSurfaceInputs)
			}
			if input.Provisional {
				return fmt.Errorf("required coverage is unavailable")
			}
			if input.Window.Next == "" {
				return nil
			}
			args := request.CanonicalArgs.(CoverageArgs)
			args.Cursor = input.Window.Next
			request = CoverageSurfaceRequest(request.LogicalPath, args)
		}
	}

	if err := emit(CoverageTotalsSurfaceRequest()); err != nil {
		return err
	}
	for _, mode := range []string{"code", "saga"} {
		if err := emit(CoverageSurfaceRequest("/api/coverage", CoverageArgs{Mode: mode})); err != nil {
			return err
		}
		if err := emit(CoverageSurfaceRequest("/api/coverage", CoverageArgs{Mode: mode, Scope: "documented"})); err != nil {
			return err
		}
	}
	if !p.native.rng.Observe() {
		s := p.native.captureSnapshot(ctx)
		if s == nil {
			return fmt.Errorf("required coverage report is not ready")
		}
		if s.diffErr != nil {
			return s.diffErr
		}
		for _, path := range s.fileOrder {
			if err := emit(CoverageSurfaceRequest("/api/coverage-file", CoverageArgs{File: path})); err != nil {
				return err
			}
		}
		for _, target := range s.targetOrder {
			if err := emit(CoverageSurfaceRequest("/api/coverage-target", CoverageArgs{Target: target})); err != nil {
				return err
			}
		}
	}
	catalog, err := p.native.sourceCatalog(ctx, p.Document.Manifest)
	if err != nil {
		return err
	}
	for _, file := range catalog.Files {
		if err := emit(CoverageSurfaceRequest("/api/file-owners", CoverageArgs{File: file.Path})); err != nil {
			return err
		}
	}
	for _, review := range p.Document.Reviews {
		if err := emit(CoverageSurfaceRequest(reviewHref(review.ID)+"/coverage", CoverageArgs{Review: review.ID})); err != nil {
			return err
		}
	}
	return ctx.Err()
}
func (p *CoverageSurfaceProducer) DiscoverReadDependencies(ctx context.Context, spec SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	input, ok := spec.OwnedInputs.(CoverageSurfaceInputs)
	if !ok {
		return nil, fmt.Errorf("invalid coverage dependency inputs")
	}
	var reads []SurfaceRequest
	args := spec.CanonicalArgs.(CoverageArgs)
	if input.Window.Next != "" {
		next := args
		next.Cursor = input.Window.Next
		reads = append(reads, CoverageSurfaceRequest(spec.LogicalPath, next))
	}
	if input.Comparison != nil && spec.LogicalPath == "/api/coverage" {
		w := input.Window.native()
		if args.Mode == "code" {
			start, end := boundedSlice(w.start, w.end, len(input.Comparison.FileOrder))
			for _, file := range input.Comparison.FileOrder[start:end] {
				reads = append(reads, CoverageSurfaceRequest("/api/coverage-file", CoverageArgs{File: file}))
			}
		} else {
			start, end := boundedSlice(w.start, w.end, len(input.Comparison.TargetOrder))
			for _, target := range input.Comparison.TargetOrder[start:end] {
				reads = append(reads, CoverageSurfaceRequest("/api/coverage-target", CoverageArgs{Target: target}))
			}
		}
	}
	if input.Comparison != nil {
		for _, visual := range input.Comparison.Visuals {
			reads = append(reads, InventoryVisualRequest(visual))
		}
	}
	// Observed rows open the native pinned reference drawer; the pinned-code
	// family owns those bytes. No comparison is started to discover them.
	if input.Observing && spec.LogicalPath == "/api/coverage" {
		for _, record := range input.Observed {
			reads = append(reads, PinnedCodeSurfaceRequest("/api/reference-code", PinnedCodeArgs{Target: record.Link.Target}))
		}
	}
	return reads, ctx.Err()
}
