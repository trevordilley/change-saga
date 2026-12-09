package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/planstore"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/theme"
)

func selectedAssetsFixture(t *testing.T) (SnapshotSelection, string, string) {
	t.Helper()
	document, _, fragmentDir := narrativeInputFixture(t)
	root := document.Root
	repo := filepath.Dir(root)
	serverGit(t, repo, "init", "-q", "-b", "main")
	serverGit(t, repo, "config", "user.name", "Asset test")
	serverGit(t, repo, "config", "user.email", "assets@example.test")
	writeServerFile(t, filepath.Join(fragmentDir, "assets/nested/unreferenced.css"), "body{background:url(../image.png)}")
	writeServerFile(t, filepath.Join(fragmentDir, "assets/image.png"), "a native image fixture")
	writeServerFile(t, filepath.Join(fragmentDir, "assets/art.svg"), `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20"><rect width="20" height="20" fill="var(--accent)"/></svg>`)
	writeServerFile(t, filepath.Join(root, "theme.css"), `:root{--accent:#123456}:root[data-theme="dark"]{--accent:#abcdef}`)
	writeServerFile(t, filepath.Join(repo, "demo/index.html"), `<link href="nested/style.css" rel="stylesheet"><p>Pinned</p>`)
	writeServerFile(t, filepath.Join(repo, "demo/nested/style.css"), `p{background:url(image.png)}`)
	writeServerFile(t, filepath.Join(repo, "demo/nested/image.png"), "pinned image")
	writeServerFile(t, filepath.Join(repo, "demo/unused.js"), "window.pinned=true")
	writeServerFile(t, filepath.Join(repo, "demo/nested/café #?%.css"), "p{color:blue}")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "source")
	source, err := prototypes.ResolveRepoSource(context.Background(), repo, "demo/index.html", "demo", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prototypes.AddRepo(root, "capture", prototypes.AddRepoInput{Feature: "core", ID: "repo", Title: "Repo", State: prototypes.StateReady, Source: source}); err != nil {
		t.Fatal(err)
	}
	html := t.TempDir()
	writeServerFile(t, filepath.Join(html, "index.html"), `<h1>Saved HTML</h1>`)
	writeServerFile(t, filepath.Join(html, "nested/style.css"), "h1{color:red}")
	writeServerFile(t, filepath.Join(html, "nested/unused.png"), "html image")
	writeServerFile(t, filepath.Join(html, "nested/with space%?#.css"), "h1{color:blue}")
	writeServerFile(t, filepath.Join(html, "nested/café #?%.css"), "h1{background:blue}")
	if _, err := prototypes.AddHTML(root, "capture", prototypes.AddHTMLInput{Feature: "core", ID: "local", Title: "Local", State: prototypes.StateReady, SourcePath: html}); err != nil {
		t.Fatal(err)
	}
	if _, err := prototypes.AddExternal(root, "capture", prototypes.AddExternalInput{Feature: "core", ID: "external", Title: "External", State: prototypes.StateReady, URL: "https://example.test/demo"}); err != nil {
		t.Fatal(err)
	}
	registry, err := prototypes.Load(root, "capture")
	if err != nil {
		t.Fatal(err)
	}
	pin, _ := currentrecord.Digest(*registry.Find("local").CurrentRevision)
	board := diagram.Document{Version: 1, Width: 1200, Height: 800, Elements: []diagram.Element{{ID: "app", Kind: "prototype", Label: "Try saved", X: 40, Y: 100, Width: 700, Height: 500, Style: "primary", Source: &diagram.SourceReference{Target: "urn:change-saga:capture:prototype:local", Revision: pin}}}}
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "capture", "architecture", "", "", "Architecture", board); err != nil {
		t.Fatal(err)
	}
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "saved app")
	writeServerFile(t, filepath.Join(html, "index.html"), "<h1>Current HTML</h1>")
	if _, err := prototypes.Revise(root, "capture", prototypes.ReviseInput{Prototype: "urn:change-saga:capture:prototype:local", Title: "Current", State: prototypes.StateReady, HTMLSourcePath: html}); err != nil {
		t.Fatal(err)
	}
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "selected")
	selected := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	writeServerFile(t, filepath.Join(repo, "demo/index.html"), "dirty staged source")
	serverGit(t, repo, "add", "demo/index.html")
	writeServerFile(t, filepath.Join(repo, "demo/nested/style.css"), "dirty source css")
	return SnapshotSelection{SagaRoot: root, SagaRevision: selected, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/app.git"}}, repo, pin
}

func assetTreeState(t *testing.T, root string) map[string]string {
	t.Helper()
	state := map[string]string{}
	err := filepath.WalkDir(root, func(full string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.Name() == ".git" {
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if e.IsDir() {
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(full)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, full)
		state[rel] = fmt.Sprintf("%s:%d:%x", info.Mode(), info.ModTime().UnixNano(), data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func TestAssetInventorySelectedPinnedPackagesLifetimeAndNativeParity(t *testing.T) {
	selection, repo, pin := selectedAssetsFixture(t)
	before := assetTreeState(t, repo)
	gitBefore := serverGit(t, repo, "status", "--porcelain=v1")
	var inventory *AssetInventory
	var expectedBoard []byte
	var expectedTheme *theme.File
	var capturedRoot string
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		capturedRoot = selected.SagaRoot
		var err error
		inventory, err = CaptureAssetInventory(ctx, selected)
		if err != nil {
			return err
		}
		resolved, err := requirements.LoadResolvedWhiteboardWithOptions(selected.SagaRoot, "capture", "architecture", "", requirements.LoadOptions{GitSource: &selected.View.SagaGitSource})
		if err != nil {
			return err
		}
		expectedBoard = append([]byte{}, resolved.SVG...)
		expectedTheme, err = theme.Load(selected.SagaRoot)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(capturedRoot); !os.IsNotExist(err) {
		t.Fatal("selected capture was not released")
	}
	if !reflect.DeepEqual(before, assetTreeState(t, repo)) || gitBefore != serverGit(t, repo, "status", "--porcelain=v1") {
		t.Fatal("capture changed authored content, mode, mtime or Git state")
	}
	producer := AssetSurfaceProducer{Inventory: inventory}
	preparer := SurfacePreparer{Producer: producer}
	found := map[string]bool{}
	native := newMux(&app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t)})
	boardDeps := []SurfaceRequest{}
	for _, asset := range inventory.Assets {
		args := asset.Request.CanonicalArgs.(AssetArgs)
		if asset.ResourceURL != "" && asset.Request.LogicalPath != asset.ResourceURL {
			t.Fatal("concrete native URL was collapsed in surface identity")
		}
		found[asset.Request.LogicalPath+"#"+args.Scheme] = true
		spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, asset.Request)
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := jsonAssetInputs(spec.OwnedInputs)
		if bytes.Contains(encoded, []byte(capturedRoot)) || bytes.Contains(encoded, []byte(repo)) {
			t.Fatal("temporary/original locator escaped into owned inputs")
		}
		result, err := preparer.PrepareSurface(context.Background(), spec)
		if err != nil {
			t.Fatalf("%s: %v", asset.Request.LogicalPath, err)
		}
		if result.OutputDigest != fragmentcache.DigestOutput(result.Body) {
			t.Fatal("output digest does not name exact body")
		}
		if args.Package == "urn:change-saga:capture:whiteboard:architecture" {
			if result.Asset == nil || result.Asset.Class != AssetNative || result.Asset.Provenance != AssetNativeRenderer || result.Asset.ResourceURL != "" {
				t.Fatal("native generated provenance is missing or falsely declares a live resource")
			}
			if !bytes.Contains(encoded, []byte(pin)) {
				t.Fatal("prototype capture lost its saved pin")
			}
			expected := injectSlideStyle(expectedBoard, "image/svg+xml", slideVisualStyle(args.Scheme, expectedTheme))
			if !bytes.Equal(expected, result.Body) {
				t.Fatal("captured board changed native renderer bytes")
			}
			boardDeps = result.Dependencies
			continue
		}
		recorder := httptest.NewRecorder()
		href := asset.ResourceURL
		if args.Scheme != "" {
			href += "?saga_scheme=" + args.Scheme
		}
		native.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, href, nil))
		if recorder.Code != 200 || !bytes.Equal(recorder.Body.Bytes(), result.Body) || recorder.Header().Get("Content-Type") != result.MediaType {
			t.Fatalf("native parity %s: %d type=%q wanted %q body parity=%v", href, recorder.Code, recorder.Header().Get("Content-Type"), result.MediaType, bytes.Equal(recorder.Body.Bytes(), result.Body))
		}
		if result.Asset == nil || result.Asset.Class != asset.Inputs.Class || result.Asset.Provenance != asset.Inputs.Provenance || result.Asset.Source != asset.Inputs.Source {
			t.Fatal("preparation lost explicit asset classification/provenance")
		}
		for _, header := range result.Headers {
			if recorder.Header().Get(string(header.Name)) != header.Value {
				t.Fatalf("native metadata mismatch %s %s: got %q want %q", href, header.Name, recorder.Header().Get(string(header.Name)), header.Value)
			}
		}
		if asset.Inputs.Class == AssetActive && !strings.HasPrefix(recorder.Header().Get("Content-Security-Policy"), "sandbox allow-scripts;") {
			t.Fatal("active authored bytes lack native sandbox policy")
		}
		if strings.Contains(args.Package, ":prototype:repo:") && bytes.Contains(result.Body, []byte("dirty")) {
			t.Fatal("read dirty repo bytes instead of exact source pin")
		}
	}
	for _, name := range []string{diagram.FontPath, diagram.MonoFontPath, "/theme.css", assetPath("app.css"), assetPath("theme.js"), assetPath("htmx.min.js"), assetPath("app.js"), "/f/story/assets/nested/unreferenced.css", "/f/story/assets/image.png", "/f/story/assets/art.svg", "/f/story/assets/art.svg#light", "/f/story/assets/art.svg#dark"} {
		if !found[name] && !found[name+"#"] {
			t.Errorf("missing required native asset %s", name)
		}
	}
	repoFiles, htmlFiles := 0, 0
	utf8Repo, utf8HTML := false, false
	savedDep := false
	for _, a := range inventory.Assets {
		args := a.Request.CanonicalArgs.(AssetArgs)
		if strings.Contains(args.Package, ":prototype:repo:") {
			repoFiles++
			utf8Repo = utf8Repo || args.File == "nested/café #?%.css"
		}
		if strings.Contains(args.Package, ":prototype:local:") {
			htmlFiles++
			utf8HTML = utf8HTML || args.File == "html/nested/café #?%.css"
		}
	}
	for _, dep := range boardDeps {
		if strings.Contains(dep.CanonicalArgs.(AssetArgs).Package, ":prototype:local:") {
			savedDep = true
		}
	}
	if repoFiles != 5 || htmlFiles != 10 || !savedDep || !utf8Repo || !utf8HTML {
		t.Fatalf("incomplete packages or lazy source closure: repo=%d html=%d savedDep=%v", repoFiles, htmlFiles, savedDep)
	}
	if len(inventory.ExternalLinks) != 1 || inventory.ExternalLinks[0].URL != "https://example.test/demo" {
		t.Fatalf("external link lost its explicit external identity: %+v", inventory.ExternalLinks)
	}
	count := 0
	if err := producer.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(surface CatalogSurface) error {
		count++
		if surface.Use != ReadSurfaceUtility {
			t.Fatal("asset is not utility")
		}
		if surface.Asset == nil || surface.Asset.Class == "" || surface.Asset.Provenance == "" {
			t.Fatal("catalog lost asset classification/provenance")
		}

		return nil
	}); err != nil || count != len(inventory.Assets) {
		t.Fatal("catalog is incomplete", err)
	}
	if !reflect.DeepEqual(before, assetTreeState(t, repo)) {
		t.Fatal("preparation changed authored files")
	}
}

func jsonAssetInputs(inputs SurfaceInputs) ([]byte, error) {
	values, err := inputs.canonicalSurfaceInputs()
	if err != nil {
		return nil, err
	}
	return values[0].Value, nil
}

type assetRenderCounter struct {
	AssetSurfaceProducer
	renders, discovers *int
	forbid             bool
}

func (p assetRenderCounter) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	*p.renders++
	if p.forbid {
		return SurfaceResponse{}, fmt.Errorf("renderer was called on hit")
	}
	return p.AssetSurfaceProducer.RenderSurface(ctx, spec)
}
func (p assetRenderCounter) DiscoverReadDependencies(ctx context.Context, spec SurfaceSpec, body []byte) ([]SurfaceRequest, error) {
	*p.discovers++
	return p.AssetSurfaceProducer.DiscoverReadDependencies(ctx, spec, body)
}

func TestAssetSurfaceNormalCacheOwnedInputsAndNoRendererOnHit(t *testing.T) {
	document, _, dir := narrativeInputFixture(t)
	writeServerFile(t, filepath.Join(dir, "assets/art.svg"), `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20"><rect width="20" height="20"/></svg>`)
	inventory, err := CaptureAssetInventory(context.Background(), SelectedSnapshot{SagaRoot: document.Root})
	if err != nil {
		t.Fatal(err)
	}
	cacheDir := t.TempDir()
	cache, err := fragmentcache.Open(cacheDir, fragmentcache.CacheOwner{SagaRoot: document.Root})
	if err != nil {
		t.Fatal(err)
	}
	renders, discovers := 0, 0
	producer := assetRenderCounter{AssetSurfaceProducer: AssetSurfaceProducer{Inventory: inventory}, renders: &renders, discovers: &discovers}
	preparer := SurfacePreparer{Producer: producer, Store: cache}
	var request SurfaceRequest
	for _, a := range inventory.Assets {
		if a.Request.LogicalPath == "/f/story/assets/art.svg" && a.Request.CanonicalArgs.(AssetArgs).Scheme == "dark" {
			request = a.Request
		}
	}
	spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	specAgain, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil || specAgain.InputFingerprint != spec.InputFingerprint {
		t.Fatal("same inputs changed key", err)
	}
	// Destroy all capture roots and the producer's inventory. A spec must own its
	// bytes, theme and composition, and dependencies cannot borrow package slices.
	if err := os.RemoveAll(document.Root); err != nil {
		t.Fatal(err)
	}
	for i := range inventory.Assets {
		inventory.Assets[i].Inputs.Bytes = []byte("tampered")
		inventory.Assets[i].Inputs.Theme = nil
	}
	result, err := preparer.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	contextKey, _ := surfaceContext("assets").Key()
	if _, err := preparer.EnsurePersist(context.Background(), contextKey, result); err != nil {
		t.Fatal(err)
	}
	if renders != 1 || discovers != 1 {
		t.Fatal("unexpected first render/discovery counts")
	}
	reopened, err := fragmentcache.Open(cacheDir, fragmentcache.CacheOwner{SagaRoot: document.Root})
	if err != nil {
		t.Fatal(err)
	}
	producer.forbid = true
	cached := SurfacePreparer{Producer: producer, Cache: reopened}
	hit, err := cached.PrepareSurface(context.Background(), specAgain)
	if err != nil {
		t.Fatal(err)
	}
	if result.Asset == nil || hit.Asset == nil || hit.Asset.Class != AssetActive || hit.Asset.Provenance != AssetAuthoredFragment || !reflect.DeepEqual(result.Asset, hit.Asset) || !reflect.DeepEqual(result.Headers, hit.Headers) {
		t.Fatal("cache hit lost explicit active provenance or native response metadata")
	}
	// Results own metadata independently of the inventory and other lookups.
	hit.Asset.Class = AssetNative
	if result.Asset.Class != AssetActive {
		t.Fatal("prepared metadata aliases another result")
	}
	if renders != 1 || discovers != 2 || !bytes.Equal(hit.Body, result.Body) || hit.OutputDigest != result.OutputDigest || len(hit.Dependencies) == 0 {
		t.Fatal("normal asset cache did not reuse body with fresh finite dependencies")
	}
	if _, err := reopened.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); !err {
		t.Fatal("normal cache format was not used")
	}
	changed := spec.OwnedInputs.(AssetSurfaceInputs)
	changed.Bytes = []byte("different source")
	other, err := NewSurfaceSpec(request, changed, spec.Renderer, nil)
	if err != nil || other.InputFingerprint == spec.InputFingerprint {
		t.Fatal("source bytes absent from fingerprint")
	}
}

func TestAssetInventoryRejectsUnsafeMissingAndMismatchedInputs(t *testing.T) {
	for _, name := range []string{"../escape", "/escape", "nested/../escape", "nested/___secret/file", "nested/fragment.json", "back\\slash", ""} {
		if validAssetRelative(name) {
			t.Fatalf("accepted unsafe relative asset %q", name)
		}
	}
	for _, kind := range []string{"symlink", "directory-symlink", "reserved", "missing-entry", "missing-package", "digest-mismatch"} {
		t.Run(kind, func(t *testing.T) {
			document, _, dir := narrativeInputFixture(t)
			outside := t.TempDir()
			writeServerFile(t, filepath.Join(outside, "secret.css"), "secret")
			switch kind {
			case "symlink":
				if err := os.Symlink(filepath.Join(outside, "secret.css"), filepath.Join(dir, "link.css")); err != nil {
					t.Fatal(err)
				}
			case "directory-symlink":
				if err := os.Symlink(outside, filepath.Join(dir, "assets")); err != nil {
					t.Fatal(err)
				}
			case "reserved":
				writeServerFile(t, filepath.Join(dir, "assets/___secret/secret.css"), "secret")
			case "missing-entry":
				os.Remove(filepath.Join(dir, "content.md"))
			case "missing-package", "digest-mismatch":
				html := t.TempDir()
				writeServerFile(t, filepath.Join(html, "index.html"), "<p>Saved</p>")
				if _, err := prototypes.AddHTML(document.Root, "capture", prototypes.AddHTMLInput{Feature: "core", ID: "bad", Title: "Bad", State: prototypes.StateReady, SourcePath: html}); err != nil {
					t.Fatal(err)
				}
				registry, err := prototypes.Load(document.Root, "capture")
				if err != nil {
					t.Fatal(err)
				}
				p := registry.Find("bad")
				revision := p.CurrentRevision
				pkg, err := registry.RevisionDir(*p, revision.ID)
				if err != nil {
					t.Fatal(err)
				}
				if kind == "missing-package" {
					os.RemoveAll(filepath.Join(pkg, "html"))
				} else {
					writeServerFile(t, filepath.Join(pkg, "html/index.html"), "<p>Tampered</p>")
				}
			}
			if _, err := CaptureAssetInventory(context.Background(), SelectedSnapshot{SagaRoot: document.Root}); err == nil {
				t.Fatalf("accepted %s", kind)
			}
		})
	}
}

func TestAssetRepoPackageRejectsSymlinksReservedAndObjectMismatch(t *testing.T) {
	for _, kind := range []string{"symlink", "single-symlink", "reserved", "mismatched-object", "missing-file"} {
		t.Run(kind, func(t *testing.T) {
			repo := t.TempDir()
			serverGit(t, repo, "init", "-q", "-b", "main")
			serverGit(t, repo, "config", "user.name", "Test")
			serverGit(t, repo, "config", "user.email", "t@example.test")
			writeServerFile(t, filepath.Join(repo, "demo/index.html"), "<p>Saved</p>")
			if kind == "symlink" || kind == "single-symlink" {
				if err := os.Symlink("index.html", filepath.Join(repo, "demo/link.html")); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "reserved" {
				writeServerFile(t, filepath.Join(repo, "demo/nested/___secret.txt"), "secret")
			}
			serverGit(t, repo, "add", ".")
			serverGit(t, repo, "commit", "-qm", "package")
			entry, root := "demo/index.html", "demo"
			if kind == "single-symlink" {
				entry, root = "demo/link.html", ""
			}
			source, err := prototypes.ResolveRepoSource(context.Background(), repo, entry, root, "HEAD")
			if err != nil {
				t.Fatal(err)
			}
			if kind == "mismatched-object" {
				source.Object = strings.Repeat("0", 40)
			}
			if kind == "missing-file" {
				source.Entrypoint = "demo/missing.html"
			}
			if _, err := captureRepoPackage(context.Background(), repo, source); err == nil {
				t.Fatalf("accepted unsafe pinned package %s", kind)
			}
		})
	}
}

func TestAssetInventoryNativePlanReviewAndGeneratedModel(t *testing.T) {
	fixture := newServerReviewFixture(t)
	model := diagram.Document{Version: 1, Width: 600, Height: 400, Elements: []diagram.Element{{ID: "entity", Kind: "node", Shape: "rect", Label: "Account", X: 50, Y: 50, Width: 300, Height: 150, Style: "normal"}}}
	if err := planstore.Create(fixture.root, saga.PlanManifest{ID: "work", Title: "Work", DataModel: &saga.PlanDataModel{Summary: "Proposed relation", Changes: []saga.PlanDataRelationChange{}, Diagram: &model}}, saga.DeckManifest{ID: "work", Title: "Work", Objective: "Explain the work."}); err != nil {
		t.Fatal(err)
	}
	deckTarget := saga.PlanDeckTarget("app", "work", "work")
	slideTarget := saga.PlanSlideTarget("app", "work", "flow")
	deckDir := filepath.Join(saga.PlanDir(fixture.root, "work"), saga.PlanDeckDir)
	visual := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20"><rect width="20" height="20"/></svg>`)
	assetName, err := saga.SlideAssetFilename(visual, ".svg")
	if err != nil {
		t.Fatal(err)
	}
	source := diagram.Document{Version: 1, Width: 20, Height: 20, Elements: []diagram.Element{{ID: "node", Kind: "node", Shape: "rect", X: 1, Y: 1, Width: 10, Height: 10, Style: "normal"}}}
	sourceBytes, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	sourceName, err := saga.SlideAssetFilename(sourceBytes, ".json")
	if err != nil {
		t.Fatal(err)
	}
	revision := saga.SlideTransactionRevision{ParentSnapshots: []string{}, RequestID: "native-asset-fixture", CreatedAt: time.Now().UTC(), Asset: assetName, AssetDigest: coderef.DigestBytes(visual), Slide: saga.SlideManifest{Version: saga.DeckRecordVersion, ID: "flow", DeckID: "work", Title: "Flow", Intent: "explain", Layout: "diagram", MediaType: "image/svg+xml", Entrypoint: assetName, Takeaway: "Owned native bytes."}, Items: []saga.TransactionItem{}, Diagram: &saga.DiagramSource{Source: sourceName, SourceDigest: coderef.DigestBytes(sourceBytes), Renderer: diagram.Renderer}}
	revision.Snapshot, err = saga.SlideRevisionSnapshot(revision)
	if err != nil {
		t.Fatal(err)
	}
	writeServerJSON(t, filepath.Join(deckDir, saga.SlideTransactionFilename(deckTarget, slideTarget)), saga.SlideTransactionRecord{Version: saga.SlideTransactionVersion, DeckID: "work", SlideID: "flow", Current: revision.Snapshot, Revisions: []saga.SlideTransactionRevision{revision}})
	writeServerFile(t, filepath.Join(deckDir, assetName), string(visual))
	writeServerFile(t, filepath.Join(deckDir, sourceName), string(sourceBytes))
	inventory, err := CaptureAssetInventory(context.Background(), SelectedSnapshot{SagaRoot: fixture.root})
	if err != nil {
		t.Fatal(err)
	}
	producer := AssetSurfaceProducer{Inventory: inventory}
	preparer := SurfacePreparer{Producer: producer}
	handler := newMux(&app{root: fixture.root, sourceDir: fixture.repo})
	found := map[string]int{}
	sourceCaptured := false
	for _, a := range inventory.Assets {
		if a.Inputs.Provenance == AssetDiagramSource {
			sourceCaptured = true
			if a.ResourceURL != "" || len(a.Inputs.Headers) != 0 || !bytes.Equal(a.Inputs.Bytes, sourceBytes) || a.Inputs.Source.Digest != coderef.DigestBytes(sourceBytes) {
				t.Fatal("diagram sidecar lost exact source or invented a live response")
			}
			spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, a.Request)
			if err != nil {
				t.Fatal(err)
			}
			result, err := preparer.PrepareSurface(context.Background(), spec)
			if err != nil {
				t.Fatal(err)
			}
			if result.Asset == nil || result.Asset.Provenance != AssetDiagramSource || result.Asset.ResourceURL != "" || result.Asset.Class != AssetPassive {
				t.Fatal("source-only provenance lost during preparation")
			}
			continue
		}
		if strings.HasPrefix(a.Request.LogicalPath, "/plans/work/visual/") || strings.HasPrefix(a.Request.LogicalPath, "/reviews/pr-7/visual/") {
			args := a.Request.CanonicalArgs.(AssetArgs)
			spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, a.Request)
			if err != nil {
				t.Fatal(err)
			}
			result, err := preparer.PrepareSurface(context.Background(), spec)
			if err != nil {
				t.Fatal(err)
			}
			url := a.ResourceURL
			if args.Scheme != "" {
				url += "?saga_scheme=" + args.Scheme
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
			if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), result.Body) || rec.Header().Get("Content-Type") != result.MediaType || a.Inputs.Class != AssetActive {
				t.Fatalf("native slide parity failed: %s", url)
			}
			found[a.Request.LogicalPath]++
		}
		if a.Request.Kind == SurfaceVisual && a.Request.LogicalPath == "/plans/work/data-model/visual" {
			spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, a.Request)
			if err != nil {
				t.Fatal(err)
			}
			result, err := preparer.PrepareSurface(context.Background(), spec)
			if err != nil {
				t.Fatal(err)
			}
			comp, err := diagram.ResolveComposition(model, nil)
			if err != nil {
				t.Fatal(err)
			}
			expected, err := comp.Render(diagram.Options{Title: "Work — Data Model", Description: "Proposed relation"})
			if err != nil {
				t.Fatal(err)
			}
			args := a.Request.CanonicalArgs.(AssetArgs)
			expected = injectSlideStyle(expected, "image/svg+xml", slideVisualStyle(args.Scheme, nil))
			if !bytes.Equal(expected, result.Body) {
				t.Fatal("Plan Data Model changed native renderer bytes")
			}
			found[a.Request.LogicalPath]++
		}
	}
	if !sourceCaptured {
		t.Fatal("native diagram sidecar omitted from finite inventory")
	}
	for _, path := range []string{"/plans/work/visual/flow", "/reviews/pr-7/visual/queue", "/plans/work/data-model/visual"} {
		if found[path] != 3 {
			t.Errorf("missing actual variants for %s: %d", path, found[path])
		}
	}

}

func TestAssetInventoryExactURLReservedFilename(t *testing.T) {
	document, _, dir := narrativeInputFixture(t)
	files := map[string]string{
		"assets/name?#%.svg":           "/f/story/assets/name%3F%23%25.svg",
		"assets/nested/with space.svg": "/f/story/assets/nested/with%20space.svg",
		"assets/percent%name.svg":      "/f/story/assets/percent%25name.svg",
		"assets/café.svg":              "/f/story/assets/caf%C3%A9.svg",
		"assets/literal%2e%2e.svg":     "/f/story/assets/literal%252e%252e.svg",
	}
	for file := range files {
		writeServerFile(t, filepath.Join(dir, filepath.FromSlash(file)), `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20"/>`)
	}
	inventory, err := CaptureAssetInventory(context.Background(), SelectedSnapshot{SagaRoot: document.Root})
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	handler := newMux(&app{root: document.Root})
	preparer := SurfacePreparer{Producer: AssetSurfaceProducer{Inventory: inventory}}
	for _, a := range inventory.Assets {
		args := a.Request.CanonicalArgs.(AssetArgs)
		escaped, ok := files[args.File]
		if !ok {
			continue
		}
		found++
		if a.Request.LogicalPath != escaped || a.ResourceURL != escaped {
			t.Fatalf("lost canonical native URL: %+v %s", a.Request, a.ResourceURL)
		}
		spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, a.Request)
		if err != nil {
			t.Fatal(err)
		}
		got, err := preparer.PrepareSurface(context.Background(), spec)
		if err != nil {
			t.Fatal(err)
		}
		if got.Asset == nil || got.Asset.Selection.File != args.File {
			t.Fatal("exact package-relative filename was not retained in typed metadata")
		}
		url := a.ResourceURL
		if args.Scheme != "" {
			url += "?saga_scheme=" + args.Scheme
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
		if rec.Code != 200 || !bytes.Equal(got.Body, rec.Body.Bytes()) {
			t.Fatalf("exact canonical native path changed response: %s %d", url, rec.Code)
		}
	}
	if found != len(files)*3 {
		t.Fatal("not all legal file names and visual variants were inventoried")
	}
}

func TestAssetInventoryThemeOnlyInvalidatesAffectedNativeBytes(t *testing.T) {
	document, _, dir := narrativeInputFixture(t)
	writeServerFile(t, filepath.Join(dir, "assets/plain.css"), "body{color:red}")
	writeServerFile(t, filepath.Join(dir, "assets/art.svg"), `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20"/>`)
	capture := func() map[string]SurfaceSpec {
		t.Helper()
		inventory, err := CaptureAssetInventory(context.Background(), SelectedSnapshot{SagaRoot: document.Root})
		if err != nil {
			t.Fatal(err)
		}
		producer := AssetSurfaceProducer{Inventory: inventory}
		specs := map[string]SurfaceSpec{}
		for _, a := range inventory.Assets {
			args := a.Request.CanonicalArgs.(AssetArgs)
			if args.Scheme != "" {
				continue
			}
			spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, a.Request)
			if err != nil {
				t.Fatal(err)
			}
			specs[a.Request.LogicalPath] = spec
		}
		return specs
	}
	before := capture()
	writeServerFile(t, filepath.Join(document.Root, "theme.css"), `:root{--accent:#123456}`)
	after := capture()
	for _, path := range []string{"/f/story/assets/plain.css", diagram.FontPath, assetPath("app.js")} {
		if before[path].InputFingerprint != after[path].InputFingerprint {
			t.Fatalf("theme change invalidated unaffected native asset %s", path)
		}
	}
	for _, path := range []string{"/f/story/assets/art.svg", "/theme.css"} {
		if before[path].InputFingerprint == after[path].InputFingerprint {
			t.Fatalf("theme input missing from affected native asset %s", path)
		}
	}
}

func TestAssetCatalogFullResponsesPreserveLiveConditionalAndRange(t *testing.T) {
	document, _, dir := narrativeInputFixture(t)
	writeServerFile(t, filepath.Join(dir, "assets/art.svg"), `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20"/>`)
	writeServerFile(t, filepath.Join(document.Root, "theme.css"), `:root{--accent:#123456}`)
	inventory, err := CaptureAssetInventory(context.Background(), SelectedSnapshot{SagaRoot: document.Root})
	if err != nil {
		t.Fatal(err)
	}
	handler := newMux(&app{root: document.Root})
	preparer := SurfacePreparer{Producer: AssetSurfaceProducer{Inventory: inventory}}
	for _, asset := range inventory.Assets {
		args := asset.Request.CanonicalArgs.(AssetArgs)
		if args.Scheme != "" || asset.ResourceURL != "/f/story/assets/art.svg" && asset.ResourceURL != "/theme.css" {
			continue
		}
		full := httptest.NewRecorder()
		handler.ServeHTTP(full, httptest.NewRequest("GET", asset.ResourceURL, nil))
		tag := full.Header().Get("ETag")
		if full.Code != 200 || tag == "" {
			t.Fatal("native full response lost validator")
		}
		conditional := httptest.NewRequest("GET", asset.ResourceURL, nil)
		conditional.Header.Set("If-None-Match", tag)
		unchanged := httptest.NewRecorder()
		handler.ServeHTTP(unchanged, conditional)
		if unchanged.Code != http.StatusNotModified || unchanged.Body.Len() != 0 {
			t.Fatal("native conditional semantics changed")
		}
		partial := httptest.NewRequest("GET", asset.ResourceURL, nil)
		partial.Header.Set("Range", "bytes=0-9")
		ranged := httptest.NewRecorder()
		handler.ServeHTTP(ranged, partial)
		if ranged.Code != http.StatusPartialContent || ranged.Header().Get("Content-Range") == "" || !bytes.Equal(ranged.Body.Bytes(), full.Body.Bytes()[:10]) {
			t.Fatal("native range semantics changed")
		}
		spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, asset.Request)
		if err != nil {
			t.Fatal(err)
		}
		prepared, err := preparer.PrepareSurface(context.Background(), spec)
		if err != nil {
			t.Fatal(err)
		}
		if prepared.Status != 200 || !bytes.Equal(prepared.Body, full.Body.Bytes()) {
			t.Fatal("catalog captured a conditional/range response")
		}
		for _, header := range prepared.Headers {
			if header.Name == "Content-Range" || header.Name == "Last-Modified" || header.Name == "Date" {
				t.Fatal("catalog retained range/volatile metadata")
			}
		}
	}
}
