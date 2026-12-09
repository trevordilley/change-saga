package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/saga"
)

func comparisonFixture(t *testing.T) (serverReviewFixture, *saga.Saga, ComparisonSurfaceProducer) {
	t.Helper()
	f := newServerReviewFixture(t)
	fragment := filepath.Join(serverFeatureDir(f.root), "comparison.fragment")
	writeServerFile(t, filepath.Join(fragment, "fragment.json"), `{"version":2,"id":"comparison","title":"Comparison evidence","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeServerFile(t, filepath.Join(fragment, "content.md"), "Exact queue evidence.\n")
	writeServerFile(t, filepath.Join(fragment, saga.CodeDirName, "queue.json"), codeRecordJSON(t, f.repo, [2]string{(coderef.Location{Commit: f.head, Path: "queue.go", Start: 3, End: 3}).String(), "Explain queue storage."}))
	doc, validation, err := saga.Load(f.root)
	if err != nil || !validation.Valid {
		t.Fatalf("load: %v %+v", err, validation)
	}
	return f, doc, ComparisonSurfaceProducer{Document: doc, Template: serverTemplate(t), SourceRoot: f.repo, Range: gitdiff.Range{Against: "main", Head: "feature/pg"}}
}

func comparisonPrepared(t *testing.T, p ComparisonSurfaceProducer, route string, args ComparisonArgs) (SurfaceSpec, PrepareResult) {
	t.Helper()
	ctx, close := gitexec.BeginIsolated(context.Background())
	defer close()
	preparer := SurfacePreparer{Producer: p}
	spec, err := preparer.DescribeSurface(ctx, CapturedViewContext{}, ComparisonSurfaceRequest(route, args))
	if err != nil {
		t.Fatalf("describe %s %+v: %v", route, args, err)
	}
	ready, err := preparer.PrepareSurface(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	return spec, ready
}

func comparisonURL(route string, a ComparisonArgs) string {
	q := url.Values{"file": {a.File}, "ref": {a.Ref}, "target": {a.Target}, "view": {a.View}, "cursor": {a.Cursor}}
	if a.Limit != 0 {
		q.Set("limit", strconv.Itoa(a.Limit))
	}
	return route + "?" + q.Encode()
}

func TestComparisonSurfaceNativeWindowsAndOwnedRows(t *testing.T) {
	f, _, p := comparisonFixture(t)
	// Over 200 files and rows; old/new, binary, mode-only, rename and deletion
	// events are all consumed by the existing native projection.
	for _, name := range []string{"deleted.txt", "renamed.txt", "mode.txt"} {
		writeServerFile(t, filepath.Join(f.repo, name), name+"\n")
	}
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "comparison base")
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	for i := 0; i < 205; i++ {
		writeServerFile(t, filepath.Join(f.repo, fmt.Sprintf("tree/f%03d.txt", i)), "new\n")
	}
	var rows strings.Builder
	for i := 0; i < 430; i++ {
		fmt.Fprintf(&rows, "row %03d\n", i)
	}
	writeServerFile(t, filepath.Join(f.repo, "large.txt"), rows.String())
	writeServerFile(t, filepath.Join(f.repo, "binary.dat"), "binary\x00bytes")
	if err := os.Chmod(filepath.Join(f.repo, "mode.txt"), 0755); err != nil {
		t.Fatal(err)
	}
	serverGit(t, f.repo, "rm", "deleted.txt")
	serverGit(t, f.repo, "mv", "renamed.txt", "moved.txt")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "all comparison cases")
	sourceHead := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	writeServerFile(t, filepath.Join(serverFeatureDir(f.root), "comparison.fragment", saga.CodeDirName, "large.json"), codeRecordJSON(t, f.repo, [2]string{(coderef.Location{Commit: sourceHead, Path: "large.txt", Start: 1, End: 430}).String(), "Explain every selected row."}))
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "large target evidence")
	var validation saga.Validation
	var err error
	p.Document, validation, err = saga.Load(f.root)
	if err != nil || !validation.Valid {
		t.Fatalf("large evidence load: %v %+v", err, validation)
	}
	p.Range = gitdiff.Range{Against: base, Head: "HEAD"}
	application, handler := reviewApp(t, f, p.Range)
	application.comparisonLoader = func(context.Context) (*reviewSnapshot, error) {
		t.Fatal("comparison surface built coverage")
		return nil, nil
	}
	for _, file := range []string{"", "large.txt", "binary.dat", "mode.txt", "moved.txt", "deleted.txt"} {
		route := "/api/code"
		if file != "" {
			route = "/api/file-diff"
		}
		for _, mode := range []string{"", "manifest"} {
			if file == "" && mode != "" {
				continue
			}
			args := ComparisonArgs{File: file, View: mode, Limit: 200}
			total, count := -1, 0
			var fullRows []gitdiff.DisplayLine
			for {
				spec, ready := comparisonPrepared(t, p, route, args)
				input := spec.OwnedInputs.(ComparisonSurfaceInputs)
				if total < 0 {
					total = input.Total
				}
				count += input.End - input.Start
				if file == "large.txt" {
					fullRows = append(fullRows, input.DisplayLines[input.Start:input.End]...)
				}
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, comparisonURL(route, args), nil))
				if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), ready.Body) {
					t.Fatalf("native mismatch %s: %d %s", comparisonURL(route, args), w.Code, w.Body.String())
				}
				for _, header := range ready.Headers {
					if w.Header().Get(string(header.Name)) != header.Value {
						t.Fatalf("metadata %s differs", header.Name)
					}
				}
				if file == "" && input.Start == 0 && strings.Count(string(ready.Body), "data-tree-file") != 200 {
					t.Fatal("catalog tree truncated/reordered")
				}
				if input.Next == "" {
					break
				}
				args.Cursor = input.Next
			}
			if count != total {
				t.Fatalf("incomplete rows: %d / %d", count, total)
			}
			if file == "" && total <= 200 {
				t.Fatal("fixture did not cross file page boundary")
			}
			if file == "large.txt" {
				if total <= 200 {
					t.Fatal("fixture did not cross row page boundary")
				}
				catalog, err := gitdiff.ReadCatalogRange(context.Background(), f.repo, p.Document.Manifest.Source.Repository, p.Range, gitdiff.ReadOptions{})
				if err != nil {
					t.Fatal(err)
				}
				entry, _ := catalogFile(catalog, file)
				native, err := gitdiff.ReadFile(context.Background(), f.repo, catalog, entry)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(fullRows, native.DisplayLines) {
					t.Fatal("reconstructed rows differ from whole native diff")
				}
				for index, line := range fullRows {
					if index > 0 && line.Kind == "new" && line.NewLine <= fullRows[index-1].NewLine {
						t.Fatal("rows reordered")
					}
				}
			}
		}
	}
	for _, mode := range []string{"", "manifest"} {
		args := ComparisonArgs{File: "large.txt", Target: saga.FragmentTarget("app", "comparison"), View: mode, Limit: 200}
		returned, linked := 0, 0
		for {
			spec, ready := comparisonPrepared(t, p, "/api/file-diff", args)
			input := spec.OwnedInputs.(ComparisonSurfaceInputs)
			returned += input.End - input.Start
			linked += strings.Count(string(ready.Body), "linked-evidence")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest("GET", comparisonURL("/api/file-diff", args), nil))
			if w.Code != 200 || w.Body.String() != string(ready.Body) {
				t.Fatalf("target continuation native mismatch: %d", w.Code)
			}
			if input.Next == "" {
				break
			}
			args.Cursor = input.Next
		}
		if returned != 431 || (mode == "" && linked != 430) {
			t.Fatalf("target stream lost rows/ownership: %d rows, %d linked", returned, linked)
		}
	}
	// Description owns context rows too, despite ChangeSet's JSON omission.
	spec, ready := comparisonPrepared(t, p, "/api/file-diff", ComparisonArgs{File: "large.txt"})
	input := spec.OwnedInputs.(ComparisonSurfaceInputs)
	input.DisplayLines[0].Content = "mutated"
	if _, err := (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), spec); err == nil {
		t.Fatal("changed owned inputs reused old fingerprint")
	}
	if len(ready.Body) == 0 {
		t.Fatal("missing native body")
	}
}

type comparisonCountingProducer struct {
	ComparisonSurfaceProducer
	renders *int
}

func (p comparisonCountingProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	*p.renders++
	return p.ComparisonSurfaceProducer.RenderSurface(ctx, spec)
}

func TestComparisonSurfaceSharedStoreHitsBeforeProjection(t *testing.T) {
	_, doc, p := comparisonFixture(t)
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: doc.Root})
	if err != nil {
		t.Fatal(err)
	}
	renders := 0
	counted := comparisonCountingProducer{p, &renders}
	preparer := SurfacePreparer{Producer: counted, Store: cache}
	request := ComparisonSurfaceRequest("/api/file-diff", ComparisonArgs{File: "queue.go"})
	spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	ready, err := preparer.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := surfaceContext("comparison").Key()
	if _, err = preparer.EnsurePersist(context.Background(), key, ready); err != nil {
		t.Fatal(err)
	}
	p.Template = template.Must(template.New("cannot-render").Parse("unused"))
	counted.ComparisonSurfaceProducer = p
	preparer.Producer = counted
	again, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	hit, err := preparer.PrepareSurface(context.Background(), again)
	if err != nil || renders != 1 || !bytes.Equal(hit.Body, ready.Body) || !reflect.DeepEqual(hit.Headers, ready.Headers) {
		t.Fatalf("cache hit projected again: renders=%d %v", renders, err)
	}
	if hit.OutputDigest != fragmentcache.DigestOutput(hit.Body) {
		t.Fatal("digest includes metadata")
	}
}

func TestComparisonSurfaceNativeReviewAndTargetChoices(t *testing.T) {
	f, doc, p := comparisonFixture(t)
	_, handler := reviewApp(t, f, gitdiff.Range{Head: "main"})
	// Review range remains independent from this empty opening comparison.
	p.Range = gitdiff.Range{Head: "main"}
	for _, route := range []string{"/reviews/pr-7/code", "/reviews/pr-7/file-diff"} {
		args := ComparisonArgs{File: "queue.go", Limit: 200}
		_, ready := comparisonPrepared(t, p, route, args)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", comparisonURL(route, args), nil))
		if w.Code != 200 || w.Body.String() != string(ready.Body) {
			t.Fatalf("review native mismatch: %d %s", w.Code, w.Body.String())
		}
	}
	p.Range = gitdiff.Range{Against: "main"}
	_, handler = reviewApp(t, f, p.Range)
	for _, location := range []coderef.Location{{Commit: strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "main")), Path: "queue.go"}, {Commit: f.head, Path: "queue.go"}} {
		_, ready := comparisonPrepared(t, p, "/api/code", ComparisonArgs{Ref: location.String()})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", comparisonURL("/api/code", ComparisonArgs{Ref: location.String()}), nil))
		if w.Code != 200 || w.Body.String() != string(ready.Body) {
			t.Fatal("old/new selection changed")
		}
	}
	for _, target := range []string{saga.SagaTarget(doc.Manifest.ID), doc.Section.Target, saga.FragmentTarget("app", "comparison")} {
		for _, mode := range []string{"", "manifest"} {
			args := ComparisonArgs{File: "queue.go", Target: target, View: mode}
			_, ready := comparisonPrepared(t, p, "/api/file-diff", args)
			if target == saga.FragmentTarget("app", "comparison") && mode == "" && !strings.Contains(string(ready.Body), "linked-evidence") {
				t.Fatal("linked owner highlight lost")
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest("GET", comparisonURL("/api/file-diff", args), nil))
			if w.Code != 200 || w.Body.String() != string(ready.Body) {
				t.Fatalf("target changed: %d %s", w.Code, w.Body.String())
			}
		}
	}
	seen := map[string]bool{}
	if err := p.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(surface CatalogSurface) error {
		canonical, _ := surface.Request.canonical()
		seen[string(canonical)] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, request := range []SurfaceRequest{ComparisonSurfaceRequest("/api/code", ComparisonArgs{}), ComparisonSurfaceRequest("/api/file-diff", ComparisonArgs{File: "queue.go", View: "manifest"}), ComparisonSurfaceRequest("/reviews/pr-7/file-diff", ComparisonArgs{File: "queue.go", Limit: 200})} {
		canonical, _ := request.canonical()
		if !seen[string(canonical)] {
			t.Fatalf("catalog omitted %s", canonical)
		}
	}
	stop := errors.New("visitor stopped")
	if err := p.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(CatalogSurface) error { return stop }); !errors.Is(err, stop) {
		t.Fatalf("visitor error lost: %v", err)
	}
}

func TestComparisonSurfaceEffectiveInputsInvalidateAndDriftRefusesSuccess(t *testing.T) {
	f, _, p := comparisonFixture(t)
	writeServerFile(t, filepath.Join(f.repo, "nested", "data.txt"), "old\n")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "attribute base")
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	writeServerFile(t, filepath.Join(f.repo, "nested", "data.txt"), "new\n")
	serverGit(t, f.repo, "commit", "-qam", "attribute head")
	p.Range = gitdiff.Range{Against: base}
	attr := filepath.Join(f.repo, "nested", ".gitattributes")
	writeServerFile(t, attr, "*.txt  diff\n")
	info, err := os.Stat(attr)
	if err != nil {
		t.Fatal(err)
	}
	request := ComparisonSurfaceRequest("/api/file-diff", ComparisonArgs{File: "nested/data.txt"})
	describe := func() SurfaceSpec {
		t.Helper()
		ctx, end := gitexec.BeginIsolated(context.Background())
		defer end()
		spec, err := p.DescribeSurface(ctx, CapturedViewContext{}, request)
		if err != nil {
			t.Fatal(err)
		}
		return spec
	}
	text := describe()
	writeServerFile(t, attr, "*.txt -diff\n")
	if err := os.Chtimes(attr, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	binary := describe()
	if text.InputFingerprint == binary.InputFingerprint || !binary.OwnedInputs.(ComparisonSurfaceInputs).Catalog.Files[0].Binary {
		t.Fatal("same-size/mtime effective attributes did not invalidate")
	}
	writeServerFile(t, attr, "*.txt diff=custom\n")
	serverGit(t, f.repo, "config", "diff.custom.binary", "false")
	customText := describe()
	serverGit(t, f.repo, "config", "diff.custom.binary", "true")
	customBinary := describe()
	if customText.InputFingerprint == customBinary.InputFingerprint {
		t.Fatal("actual native driver config did not invalidate")
	}
	p.afterCapture = func() { serverGit(t, f.repo, "config", "diff.custom.binary", "false") }
	drift := describe()
	if !drift.OwnedInputs.(ComparisonSurfaceInputs).Provisional {
		t.Fatal("in-build drift was not detected")
	}
	ready, err := (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), drift)
	if !errors.Is(err, errComparisonProvisional) || ready.Completion != SurfaceFailed || ready.descriptor != nil || ready.OutputDigest != "" {
		t.Fatalf("drift became immutable success: %+v %v", ready, err)
	}
	if len(ready.Body) == 0 {
		t.Fatal("live native response lost during input drift")
	}
}

func TestComparisonSurfaceSelectedRootsAndNormalStoreEquivalence(t *testing.T) {
	f, _, p := comparisonFixture(t)
	var rows strings.Builder
	for i := 0; i < 420; i++ {
		fmt.Fprintf(&rows, "selected row %03d\n", i)
	}
	writeServerFile(t, filepath.Join(f.repo, "large.txt"), rows.String())
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "selected rows")
	head := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "main"))
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, Comparison: &SelectedRange{Base: base, Head: head, Exact: true}, ReviewRanges: []SelectedRange{{ID: "pr-7", Base: base, Head: head, Exact: true}}}
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: f.root})
	if err != nil {
		t.Fatal(err)
	}
	p.Range = gitdiff.Range{Against: base, Head: head}
	// Capture one ordinary native request and persist it in the owning store.
	request := ComparisonSurfaceRequest("/api/file-diff", ComparisonArgs{File: "large.txt", Limit: 200})
	live, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	preparer := SurfacePreparer{Producer: p, Store: cache}
	liveReady, err := preparer.PrepareSurface(context.Background(), live)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := surfaceContext("comparison").Key()
	if _, err = preparer.EnsurePersist(context.Background(), key, liveReady); err != nil {
		t.Fatal(err)
	}
	var roots []string
	var specs [][]SurfaceSpec
	var bodies [][][]byte
	before := serverGit(t, f.repo, "worktree", "list", "--porcelain")
	for run := 0; run < 2; run++ {
		var captured []SurfaceSpec
		var rendered [][]byte
		err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
			roots = append(roots, selected.SourceRoot)
			doc := mustSelectedDocument(t, selected.SagaRoot)
			producer := ComparisonSurfaceProducer{Document: doc, SourceRoot: selected.SourceRoot, Template: serverTemplate(t)}
			// A hit must survive a renderer incapable of producing the page.
			hitProducer := producer
			hitProducer.Template = template.Must(template.New("no-page").Parse("unused"))
			selectedSpec, err := hitProducer.DescribeSurface(ctx, selected.View, request)
			if err != nil {
				return err
			}
			if selectedSpec.InputFingerprint != live.InputFingerprint {
				return fmt.Errorf("selected/live input keys differ")
			}
			hit, err := (SurfacePreparer{Producer: hitProducer, Store: cache}).PrepareSurface(ctx, selectedSpec)
			if err != nil {
				return err
			}
			if !bytes.Equal(hit.Body, liveReady.Body) {
				return fmt.Errorf("normal-store body differs")
			}
			for _, route := range []string{"/api/code", "/api/file-diff", "/reviews/pr-7/code", "/reviews/pr-7/file-diff"} {
				args := ComparisonArgs{File: "large.txt", Limit: 200}
				for {
					spec, err := producer.DescribeSurface(ctx, selected.View, ComparisonSurfaceRequest(route, args))
					if err != nil {
						return err
					}
					ready, err := (SurfacePreparer{Producer: producer}).PrepareSurface(ctx, spec)
					if err != nil {
						return err
					}
					captured = append(captured, spec)
					rendered = append(rendered, ready.Body)
					input := spec.OwnedInputs.(ComparisonSurfaceInputs)
					if input.Catalog.Repository != "https://example.test/acme/app.git" {
						return fmt.Errorf("temporary namespace leaked")
					}
					if input.Next == "" {
						break
					}
					args.Cursor = input.Next
				}
			}
			bad := producer
			bad.SourceRoot = f.repo
			if _, err := bad.DescribeSurface(ctx, selected.View, request); err == nil {
				return fmt.Errorf("unpaired selected root accepted")
			}
			missing := selected.View
			missing.ReviewRanges = nil
			if _, err := producer.DescribeSurface(ctx, missing, ComparisonSurfaceRequest("/reviews/pr-7/code", ComparisonArgs{})); err == nil {
				return fmt.Errorf("review silently reused opening range")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		specs = append(specs, captured)
		bodies = append(bodies, rendered)
	}
	if roots[0] == roots[1] {
		t.Fatal("fixture reused temporary source root")
	}
	for _, root := range roots {
		if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("source root survived callback: %s %v", root, err)
		}
	}
	if before != serverGit(t, f.repo, "worktree", "list", "--porcelain") {
		t.Fatal("callback leaked registered worktree")
	}
	if len(specs[0]) != len(specs[1]) {
		t.Fatal("continuation catalog differs")
	}
	for index, spec := range specs[0] {
		other := specs[1][index]
		a, b := spec.OwnedInputs.(ComparisonSurfaceInputs), other.OwnedInputs.(ComparisonSurfaceInputs)
		if sourceCatalogIdentity(a.Catalog) != sourceCatalogIdentity(b.Catalog) || a.Next != b.Next || spec.InputFingerprint != other.InputFingerprint || !bytes.Equal(bodies[0][index], bodies[1][index]) {
			t.Fatalf("temporary root changed catalog/cursor/HTML/key at %d", index)
		}
		// All Git/file lifetimes are gone; only the owned spec and template
		// remain, so this cannot resolve through a visitor checkout.
		ready, err := (SurfacePreparer{Producer: ComparisonSurfaceProducer{Template: p.Template}}).PrepareSurface(context.Background(), spec)
		if err != nil || !bytes.Equal(ready.Body, bodies[0][index]) {
			t.Fatalf("owned input projection retained callback paths: %v", err)
		}
	}
}

func TestComparisonSurfaceSelectedExactDivergentAndIndependentReview(t *testing.T) {
	f, _, p := comparisonFixture(t)
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "captured narrative evidence")
	head := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	serverGit(t, f.repo, "checkout", "-qb", "divergent", "main")
	writeServerFile(t, filepath.Join(f.repo, "side-only.txt"), "divergent content\n")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "divergent endpoint")
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	serverGit(t, f.repo, "checkout", "-q", "feature/pg")
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, Comparison: &SelectedRange{Base: base, Head: head, Exact: true}, ReviewRanges: []SelectedRange{{ID: "pr-7", Base: head, Head: base, Exact: true}}}
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		producer := ComparisonSurfaceProducer{Document: mustSelectedDocument(t, selected.SagaRoot), SourceRoot: selected.SourceRoot, Template: p.Template}
		for _, route := range []string{"/api/file-diff", "/reviews/pr-7/file-diff"} {
			spec, err := producer.DescribeSurface(ctx, selected.View, ComparisonSurfaceRequest(route, ComparisonArgs{File: "side-only.txt"}))
			if err != nil {
				return err
			}
			input := spec.OwnedInputs.(ComparisonSurfaceInputs)
			wantBase, wantHead := base, head
			if strings.HasPrefix(route, "/reviews/") {
				wantBase, wantHead = head, base
			}
			if input.Catalog.BaseOID != wantBase || input.Catalog.HeadOID != wantHead {
				return fmt.Errorf("exact independent comparison bounds changed")
			}
			ready, err := (SurfacePreparer{Producer: producer}).PrepareSurface(ctx, spec)
			if err != nil {
				return err
			}
			if !strings.Contains(string(ready.Body), "divergent content") {
				return fmt.Errorf("divergent endpoint rows lost")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestComparisonSurfaceSelectedFailureAndLocalDeclaredIdentity(t *testing.T) {
	f, doc, p := comparisonFixture(t)
	local := (&url.URL{Scheme: "file", Path: f.repo}).String()
	doc.Manifest.Source.Repository = local
	writeServerJSON(t, filepath.Join(f.root, saga.ManifestName), doc.Manifest)
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "local source namespace")
	head := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "main"))
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: head, Repository: fragmentcache.Namespace{Kind: fragmentcache.LocalNamespace, ID: local}, Comparison: &SelectedRange{Base: base, Head: head, Exact: true}}
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		producer := ComparisonSurfaceProducer{Document: mustSelectedDocument(t, selected.SagaRoot), SourceRoot: selected.SourceRoot, Template: p.Template}
		spec, err := producer.DescribeSurface(ctx, selected.View, ComparisonSurfaceRequest("/api/file-diff", ComparisonArgs{File: "queue.go"}))
		if err != nil {
			return err
		}
		if spec.OwnedInputs.(ComparisonSurfaceInputs).Catalog.Repository != local {
			return fmt.Errorf("declared local source replaced by temporary URI")
		}
		temporary := (&url.URL{Scheme: "file", Path: selected.SourceRoot}).String()
		unrelated := (&url.URL{Scheme: "file", Path: t.TempDir()}).String()
		for _, check := range []struct {
			name, repository, declared string
			ctx                        context.Context
			matches                    bool
		}{
			{"paired original", selected.SourceRoot, local, ctx, true},
			{"paired temporary mismatch", selected.SourceRoot, temporary, ctx, false},
			{"paired unrelated mismatch", selected.SourceRoot, unrelated, ctx, false},
			{"unbound original", f.repo, local, context.Background(), true},
			{"unbound original mismatch", f.repo, temporary, context.Background(), false},
			{"unbound selected mismatch", selected.SourceRoot, local, context.Background(), false},
			{"unbound selected local", selected.SourceRoot, temporary, context.Background(), true},
		} {
			verifyErr := gitdiff.VerifyRepository(check.ctx, check.repository, check.declared)
			if check.matches && verifyErr != nil {
				return fmt.Errorf("%s lost native verification: %w", check.name, verifyErr)
			}
			if !check.matches && (verifyErr == nil || !strings.Contains(verifyErr.Error(), "does not match declared repository")) {
				return fmt.Errorf("%s accepted a different declared file identity: %v", check.name, verifyErr)
			}
		}
		changed := *producer.Document
		changed.Manifest.Source.Repository = temporary
		wrongProducer := producer
		wrongProducer.Document = &changed
		if _, err := wrongProducer.DescribeSurface(ctx, selected.View, ComparisonSurfaceRequest("/api/file-diff", ComparisonArgs{File: "queue.go"})); err == nil || !strings.Contains(err.Error(), "does not match declared repository") {
			return fmt.Errorf("selected producer accepted temporary URI instead of original declaration: %v", err)
		}
		producer.afterCapture = func() { serverGit(t, f.repo, "config", "diff.custom.binary", "true") }
		if _, err = producer.DescribeSurface(ctx, selected.View, ComparisonSurfaceRequest("/api/file-diff", ComparisonArgs{File: "queue.go"})); !errors.Is(err, errComparisonProvisional) {
			return fmt.Errorf("selected in-build drift did not fail: %v", err)
		}
		return errors.New("required comparison failed")
	})
	if err == nil || !strings.Contains(err.Error(), "required comparison failed") {
		t.Fatalf("callback failure lost: %v", err)
	}
	selection.Comparison.Head = strings.Repeat("f", 40)
	called := false
	if err := ReadSelectedSnapshot(context.Background(), selection, func(context.Context, SelectedSnapshot) error { called = true; return nil }); err == nil || called {
		t.Fatalf("missing required comparison did not fail before callback: %v", err)
	}
}

func TestComparisonSurfaceDeclaredNamespaceSeparatesCatalogAndCursor(t *testing.T) {
	f, _, p := comparisonFixture(t)
	writeServerFile(t, filepath.Join(f.repo, "another.txt"), "new\n")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "multiple catalog rows")
	first, firstReady := comparisonPrepared(t, p, "/api/code", ComparisonArgs{Limit: 1})
	changed := *p.Document
	changed.Manifest.Source.Repository = "https://example.test/other/project.git"
	p.Document = &changed
	serverGit(t, f.repo, "remote", "set-url", "origin", changed.Manifest.Source.Repository)
	second, secondReady := comparisonPrepared(t, p, "/api/code", ComparisonArgs{Limit: 1})
	a, b := first.OwnedInputs.(ComparisonSurfaceInputs), second.OwnedInputs.(ComparisonSurfaceInputs)
	if a.Catalog.Repository == b.Catalog.Repository || sourceCatalogIdentity(a.Catalog) == sourceCatalogIdentity(b.Catalog) || a.Next == b.Next || first.InputFingerprint == second.InputFingerprint || bytes.Equal(firstReady.Body, secondReady.Body) {
		t.Fatal("declared repository namespace did not separate contextual catalog/cursor/body/key")
	}
}

func TestComparisonSurfaceForegroundDeliveryDoesNotWaitForPersistence(t *testing.T) {
	f, doc, p := comparisonFixture(t)
	response := &narrativeResponse{header: http.Header{}}
	started := make(chan fragmentcache.Descriptor, 1)
	owner := newFragmentPersistence(context.Background(), doc.Root, func(ctx context.Context, _ fragmentcache.ContextKey, descriptor fragmentcache.Descriptor, body []byte) error {
		response.mutex.Lock()
		events := append([]string(nil), response.events...)
		response.mutex.Unlock()
		if len(events) < 2 || events[0] != "write" || events[1] != "flush" {
			t.Errorf("persistence preceded delivered comparison: %v", events)
		}
		if descriptor.Output != fragmentcache.DigestOutput(body) {
			t.Error("descriptor lost owned response bytes")
		}
		started <- descriptor
		<-ctx.Done()
		return ctx.Err()
	}, 1, nil)
	defer owner.stop()
	a := &app{root: doc.Root, sourceDir: f.repo, rng: p.Range, template: p.Template, fragmentPersistence: owner}
	request := httptest.NewRequest("GET", "/api/file-diff?file=queue.go", nil)
	a.writeComparisonSurface(response, request, doc)
	if descriptor := waitNarrative(t, started); descriptor.Surface.Representation != string(RepresentationAsync) {
		t.Fatal("comparison bypassed surface descriptor")
	}
	a.writeComparisonSurface(response, request, doc)
	if len(owner.queue) != 1 {
		t.Fatal("fixture did not fill persistence queue")
	}
	done := make(chan struct{})
	go func() { defer close(done); a.writeComparisonSurface(response, request, doc) }()
	waitNarrative(t, done)
	if len(owner.queue) != 1 {
		t.Fatal("full queue did not drop optional publication")
	}
}

func TestComparisonSurfaceNativeControlCharacterFilenames(t *testing.T) {
	f, _, p := comparisonFixture(t)
	files := []string{"line\nbreak.txt", "carriage\rreturn.txt", "combined\r\nname.txt"}
	for _, file := range files {
		writeServerFile(t, filepath.Join(f.repo, file), "native filename rows\n")
	}
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "native filename selectors")
	head := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	_, handler := reviewApp(t, f, p.Range)
	for _, file := range files {
		for _, route := range []string{"/api/code", "/api/file-diff", "/reviews/pr-7/code", "/reviews/pr-7/file-diff"} {
			args := ComparisonArgs{File: file, Limit: 1}
			if strings.HasSuffix(route, "/code") {
				args.Ref = (coderef.Location{Commit: head, Path: file}).String()
			}
			for {
				spec, ready := comparisonPrepared(t, p, route, args)
				input := spec.OwnedInputs.(ComparisonSurfaceInputs)
				if input.SelectedPath != file || spec.CanonicalArgs.(ComparisonArgs).File != file {
					t.Fatal("native filename bytes changed during capture")
				}
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, httptest.NewRequest("GET", comparisonURL(route, args), nil))
				if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), ready.Body) {
					t.Fatalf("native filename selection %q on %s: HTTP %d %s", file, route, w.Code, w.Body.String())
				}
				if input.Next == "" {
					break
				}
				args.Cursor = input.Next
			}
		}
	}
}

func TestComparisonSurfaceOpeningLabelsExcludedButNativeOIDContextKeyed(t *testing.T) {
	_, _, p := comparisonFixture(t)
	for _, route := range []string{"/api/code", "/api/file-diff", "/reviews/pr-7/code", "/reviews/pr-7/file-diff"} {
		spec, ready := comparisonPrepared(t, p, route, ComparisonArgs{File: "queue.go"})
		input := spec.OwnedInputs.(ComparisonSurfaceInputs)
		input.Catalog.Mode, input.Catalog.Base, input.Catalog.Head = "different mode", "different base label", "different head label"
		input.Changes.Mode, input.Changes.Base, input.Changes.Head = "other mode", "other base label", "other head label"
		labels, err := NewSurfaceSpec(spec.SurfaceRequest, input, spec.Renderer, nil)
		if err != nil {
			t.Fatal(err)
		}
		if labels.InputFingerprint != spec.InputFingerprint {
			t.Fatal("unused opening labels invalidated native surface")
		}
		labelsReady, err := (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), labels)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(ready.Body, labelsReady.Body) || !reflect.DeepEqual(ready.Headers, labelsReady.Headers) {
			t.Fatal("excluded opening labels affected native bytes/metadata")
		}
		for _, change := range []func(*ComparisonSurfaceInputs){
			func(i *ComparisonSurfaceInputs) { i.Catalog.BaseOID = strings.Repeat("a", 40) },
			func(i *ComparisonSurfaceInputs) { i.Catalog.HeadOID = strings.Repeat("b", 40) },
			func(i *ComparisonSurfaceInputs) { i.Changes.BaseOID = strings.Repeat("c", 40) },
			func(i *ComparisonSurfaceInputs) { i.Changes.HeadOID = strings.Repeat("d", 40) },
			func(i *ComparisonSurfaceInputs) { i.Next = "different native continuation" },
		} {
			changed := input
			change(&changed)
			keyed, err := NewSurfaceSpec(spec.SurfaceRequest, changed, spec.Renderer, nil)
			if err != nil {
				t.Fatal(err)
			}
			if keyed.InputFingerprint == spec.InputFingerprint {
				t.Fatal("exact OID/cursor context was excluded from input identity")
			}
		}
	}
}
