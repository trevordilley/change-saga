package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/inventoryview"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func inheritedCoverageInventoryFixture(t *testing.T) (root, repo, base, head, owner string) {
	t.Helper()
	root, repo, pins := dataModelFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	ctx := context.Background()
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	pin := pins["report"]
	evidence := inventory.Pinned(pin).Code[0]
	drawing := diagram.Document{Version: 1, Width: 400, Height: 200, Elements: []diagram.Element{{ID: "report", Kind: "node", Shape: "rect", X: 20, Y: 20, Width: 180, Height: 100, Style: "normal", Label: "Report"}}}
	_, err = requirements.WriteTechnicalRevision(ctx, root, "test", requirements.TechnicalWrite{Kind: requirements.KindERD, ID: "structured", Create: true, Definition: requirements.TechnicalDefinition{Name: "Structured reports", Explanation: "Native check", Directory: []saga.DocumentationLink{pin}, Bindings: []requirements.Binding{{ID: "report", Element: "report", Entity: &pin}}, Diagram: &drawing}})
	if err != nil {
		t.Fatal(err)
	}
	selected := diagram.Document{Version: 1, Width: 500, Height: 250, Elements: []diagram.Element{{ID: "owner", Kind: "node", Shape: "rect", X: 20, Y: 20, Width: 300, Height: 120, Style: "normal", Label: "Selected source", Documentation: &pin, Selections: []saga.ItemSelection{{ID: "row", Path: []saga.DocumentationLink{pin}, Evidence: evidence.ID, Code: evidence.Reference}}}}}
	if _, err = requirements.PublishWhiteboard(ctx, root, "test", "selected-source", "", "", "Selected source", selected); err != nil {
		t.Fatal(err)
	}
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "inherited coverage and native check")
	base = strings.TrimSpace(serverGit(t, repo, "rev-list", "--max-parents=0", "HEAD"))
	head = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	return root, repo, base, head, requirements.WhiteboardElementTarget("test", "selected-source", "owner")
}

func breakCoverageInventory(t *testing.T, root, kind string) {
	t.Helper()
	path := filepath.Join(root, requirements.TechnicalPath(requirements.KindERD, "structured"), currentrecord.Name)
	if kind == "unreadable" {
		if err := os.WriteFile(path, []byte("{broken JSON"), 0600); err != nil {
			t.Fatal(err)
		}
		return
	}
	record, err := currentrecord.Read(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	var content requirements.TechnicalRevision
	if err = json.Unmarshal(record.Content, &content); err != nil {
		t.Fatal(err)
	}
	content.Diagram.Elements[0].Label = "Source differs from the saved SVG"
	record.Content, err = currentrecord.Content(content)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestCoverageSurfaceBrokenInventoryPreservesLiveBareReport(t *testing.T) {
	for _, kind := range []string{"structured-mismatch", "unreadable"} {
		t.Run(kind, func(t *testing.T) {
			root, repo, base, head, owner := inheritedCoverageInventoryFixture(t)
			ctx := context.Background()
			document, validation, err := saga.Load(root)
			if err != nil || !validation.Valid {
				t.Fatal(err)
			}
			changes, err := gitdiff.Read(ctx, repo, document.Manifest.Source.Repository, base, head)
			if err != nil {
				t.Fatal(err)
			}
			resolver, err := coderesolve.New(ctx, repo)
			if err != nil {
				t.Fatal(err)
			}
			defer resolver.Close()
			inventory, err := requirements.LoadInventory(root, "test")
			if err != nil {
				t.Fatal(err)
			}
			inherited, _ := inventoryview.InheritedReferences(ctx, document, &inventory, head, resolver)
			bare := coverage.EvaluateInherited(ctx, document, nil, validation, changes, resolver)
			withInheritance := coverage.EvaluateInherited(ctx, document, inherited, validation, changes, resolver)
			if len(inherited) == 0 || withInheritance.Summary.Covered <= bare.Summary.Covered {
				t.Fatalf("fixture did not distinguish bare/inherited reports: bare=%+v inherited=%+v", bare.Summary, withInheritance.Summary)
			}
			breakCoverageInventory(t, root, kind)
			if _, err = requirements.LoadInventory(root, "test"); err == nil {
				t.Fatal("broken inventory passed original native loader")
			}
			tmpl := serverTemplate(t)
			a := &app{root: root, sourceDir: repo, rng: gitdiff.Range{Against: base, Head: head}, template: tmpl}
			p := &CoverageSurfaceProducer{Document: document, Template: tmpl, native: a}
			spec, err := p.DescribeSurface(ctx, CapturedViewContext{}, CoverageTotalsSurfaceRequest())
			if err != nil {
				t.Fatal(err)
			}
			raw := spec.OwnedInputs.(CoverageSurfaceInputs)
			if kind == "structured-mismatch" {
				if raw.Comparison.Report.Summary.Covered != withInheritance.Summary.Covered {
					t.Fatal("capture discarded raw native inheritance")
				}
				if a.cachedCoverageTotals() != nil {
					t.Fatal("root exposed unvalidated inherited totals")
				}
			}
			failed, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
			if err == nil || failed.descriptor != nil || failed.Completion == SurfaceCompleted {
				t.Fatal("failed required inventory became immutable success")
			}
			if _, err = (SurfacePreparer{Producer: p}).EnsurePersist(ctx, fragmentcache.ContextKey(""), failed); !errors.Is(err, ErrSurfaceNotCompleted) {
				t.Fatalf("failed publication: %v", err)
			}
			// Ordinary consumers must receive the historical no-inheritance report,
			// never the raw candidate captured for the post-key check above.
			settled := a.snapshot(ctx)
			if settled == nil || !reflect.DeepEqual(settled.report.Summary, bare.Summary) || !reflect.DeepEqual(settled.report.Ownership, bare.Ownership) {
				t.Fatal("ordinary snapshot exposed widened/unvalidated inheritance")
			}
			if state, _ := a.snapshotState(); state != "ready" {
				t.Fatalf("native fallback readiness changed: %s", state)
			}
			if _, present := settled.targetAtoms[owner]; present {
				t.Fatal("fallback retained inherited target index")
			}
			if kind == "structured-mismatch" && raw.Comparison.Report.Summary.Covered != withInheritance.Summary.Covered {
				t.Fatal("native settlement mutated owned raw capture")
			}
			// Also exercise a cold live route, so a pre-settled snapshot cannot hide a
			// failed Render -> native fallback status/body regression.
			live := &app{root: root, sourceDir: repo, rng: a.rng, template: tmpl}
			handler := newMux(live)
			for _, path := range []string{"/api/totals", "/api/coverage?mode=code", "/api/coverage?mode=saga", "/api/coverage-file?file=fixture%2Freport.go"} {
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
				if response.Code != 200 {
					t.Fatalf("live %s returned %d: %s", path, response.Code, response.Body.String())
				}
				if response.Header().Get("Cache-Control") != "no-store" {
					t.Fatal("fallback changed native HTTP cache policy")
				}
				if bytes.Contains(response.Body.Bytes(), []byte("data-owner-inherited")) {
					t.Fatal("live fallback rendered invalid inherited ownership")
				}
			}
			totals := httptest.NewRecorder()
			handler.ServeHTTP(totals, httptest.NewRequest(http.MethodGet, "/api/totals", nil))
			expected := snapshotCoverageTotals(settled)
			var want bytes.Buffer
			if err = tmpl.ExecuteTemplate(&want, "coverage-totals", expected); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(want.Bytes(), totals.Body.Bytes()) {
				t.Fatal("native live totals differ from bare report")
			}
			target := httptest.NewRecorder()
			handler.ServeHTTP(target, httptest.NewRequest(http.MethodGet, "/api/coverage-target?target="+url.QueryEscape(owner), nil))
			if target.Code != 404 {
				t.Fatalf("bare native target status=%d", target.Code)
			}
			fallback, err := p.DescribeSurface(ctx, CapturedViewContext{}, CoverageTotalsSurfaceRequest())
			if err != nil {
				t.Fatal(err)
			}
			output, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, fallback)
			if err == nil || output.descriptor != nil {
				t.Fatal("no-cache native fallback acquired successful descriptor")
			}
		})
	}
}

func TestCoverageSurfaceNativeSnapshotSettlementIsConcurrentAndSingleOwner(t *testing.T) {
	root, repo, base, head, _ := inheritedCoverageInventoryFixture(t)
	breakCoverageInventory(t, root, "structured-mismatch")
	a := &app{root: root, sourceDir: repo, rng: gitdiff.Range{Against: base, Head: head}, template: serverTemplate(t)}
	raw := a.captureSnapshot(context.Background())
	if raw == nil || !raw.coverageDeferred {
		t.Fatal("no raw check captured")
	}
	var wg sync.WaitGroup
	results := make(chan *reviewSnapshot, 8)
	for range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); results <- a.snapshot(context.Background()) }()
	}
	wg.Wait()
	close(results)
	var same *reviewSnapshot
	for result := range results {
		if result == nil || result.coverageDeferred || !result.coverageFallback {
			t.Fatal("unsettled native generation escaped")
		}
		if same == nil {
			same = result
		} else if same != result {
			t.Fatal("native callers did not reuse one settled generation")
		}
	}
	if a.cache.current != same || same == raw {
		t.Fatal("native settlement did not replace the same cache owner generation")
	}
}

func TestCoverageSurfacePreservesNativeCatalogFilenames(t *testing.T) {
	fixture := newServerReviewFixture(t)
	names := []string{" leading.go", "trailing.go ", "line\nfeed.go", "carriage\rreturn.go", " "}
	for _, name := range names {
		writeServerFile(t, filepath.Join(fixture.repo, name), "package unusual\n")
	}
	serverGit(t, fixture.repo, "add", ".")
	serverGit(t, fixture.repo, "commit", "-qm", "native filename selections")
	head := strings.TrimSpace(serverGit(t, fixture.repo, "rev-parse", "HEAD"))
	document := mustSelectedDocument(t, fixture.root)
	p := NewCoverageSurfaceProducer(document, fixture.repo, gitdiff.Range{Against: "main", Head: head}, serverTemplate(t))
	handler := newMux(p.native)
	for _, path := range []string{"/api/coverage-file", "/api/coverage-target"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != 404 {
			t.Fatalf("native missing selection %s=%d", path, response.Code)
		}
	}
	missing := httptest.NewRecorder()
	handler.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/api/file-owners", nil))
	if missing.Code != 400 || !strings.Contains(missing.Body.String(), "file is required") {
		t.Fatal("native missing owner selection changed")
	}
	for _, name := range names {
		t.Run(url.QueryEscape(name), func(t *testing.T) {
			request := CoverageSurfaceRequest("/api/coverage-file", CoverageArgs{File: name, Limit: 1})
			spec := coverageDescribe(t, p, request)
			if spec.CanonicalArgs.(CoverageArgs).File != name {
				t.Fatal("typed filename was normalized")
			}
			prepared, err := (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), spec)
			if err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/coverage-file?file="+url.QueryEscape(name)+"&limit=1", nil))
			if response.Code != 200 || !bytes.Equal(response.Body.Bytes(), prepared.Body) {
				t.Fatalf("native file selection changed: %d %s", response.Code, response.Body.String())
			}
			for _, dependency := range prepared.Dependencies {
				if dependency.Kind == SurfaceCoverage && dependency.LogicalPath == "/api/coverage-file" {
					next := coverageDescribe(t, p, dependency)
					if _, err = (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), next); err != nil {
						t.Fatal(err)
					}
				}
			}
			owners := httptest.NewRecorder()
			handler.ServeHTTP(owners, httptest.NewRequest(http.MethodGet, "/api/file-owners?file="+url.QueryEscape(name), nil))
			if owners.Code != 200 {
				t.Fatalf("native owner filename selection=%d: %s", owners.Code, owners.Body.String())
			}
		})
	}
	emitted := map[string]bool{}
	if err := p.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(row CatalogSurface) error {
		if row.Request.LogicalPath == "/api/coverage-file" {
			emitted[row.Request.CanonicalArgs.(CoverageArgs).File] = true
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if !emitted[name] {
			t.Fatalf("finite catalog lost exact filename %q", name)
		}
	}
}
