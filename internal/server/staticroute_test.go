package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/testfixture"
)

func TestStaticRouteCanonicalSemanticRequests(t *testing.T) {
	equivalent := []string{"/api/example?target=caf%C3%A9+space&part=a%2Fb&part=c&_=1", "/api/example?part=a%2fb&part=c&target=caf%C3%A9%20space&visitor=x&token=y"}
	var first string
	for _, raw := range equivalent {
		r, e := ParseStaticRequest(raw, RepresentationAsync)
		if e != nil {
			t.Fatal(e)
		}
		key, e := r.Key()
		if e != nil {
			t.Fatal(e)
		}
		if first == "" {
			first = key
		} else if first != key {
			t.Fatalf("equivalent queries differ: %s / %s", first, key)
		}
	}
	reverse, _ := ParseStaticRequest("/api/example?part=c&part=a%2Fb&target=caf%C3%A9+space", RepresentationAsync)
	key, _ := reverse.Key()
	if key == first {
		t.Fatal("repeated semantic values reordered")
	}
	seen := map[string]bool{}
	for _, rep := range []Representation{RepresentationFull, RepresentationHX, RepresentationHXKeptShell, RepresentationHXReplacementShell, RepresentationAsync, RepresentationJSON, RepresentationAsset} {
		r, _ := ParseStaticRequest(equivalent[0], rep)
		k, _ := r.Key()
		if seen[k] {
			t.Fatal("representation alias")
		}
		seen[k] = true
	}
	for _, raw := range []string{"https://host/x", "//host/x", "/x?bad=%zz", "/a/../b", "/a/%2e%2e/b", "/a#fragment"} {
		if _, e := ParseStaticRequest(raw, RepresentationFull); e == nil {
			t.Fatalf("accepted bad native URL %s", raw)
		}
	}
	a, _ := ParseStaticRequest("/a%2Fb", RepresentationAsset)
	b, _ := ParseStaticRequest("/a/b", RepresentationAsset)
	ka, _ := a.Key()
	kb, _ := b.Key()
	if ka == kb {
		t.Fatal("encoded slash lost segment identity")
	}
}

func TestStaticRouteAuditMatchesActualNewMux(t *testing.T) {
	file, e := parser.ParseFile(token.NewFileSet(), "server.go", nil, 0)
	if e != nil {
		t.Fatal(e)
	}
	var actual []string
	ast.Inspect(file, func(n ast.Node) bool {
		fn, ok := n.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "newMux" {
			return true
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			id, ok := call.Fun.(*ast.Ident)
			if !ok || id.Name != "page" && id.Name != "handle" {
				return true
			}
			switch x := call.Args[0].(type) {
			case *ast.BasicLit:
				v, e := strconv.Unquote(x.Value)
				if e != nil {
					t.Fatal(e)
				}
				if strings.HasPrefix(v, "GET ") {
					actual = append(actual, v)
				}
			case *ast.BinaryExpr:
				sel, ok := x.Y.(*ast.SelectorExpr)
				if !ok {
					t.Fatal("new dynamic route needs audit")
				}
				switch sel.Sel.Name {
				case "FontPath":
					actual = append(actual, "GET "+diagram.FontPath)
				case "MonoFontPath":
					actual = append(actual, "GET "+diagram.MonoFontPath)
				default:
					t.Fatal("unknown route expression")
				}
			}
			return true
		})
		return false
	})
	var expected []string
	for _, route := range StaticNativeRouteAudit() {
		if !strings.HasPrefix(route.Pattern, "GET ") || route.Contract == "" {
			t.Fatal("mutable or unclassified static capability", route)
		}
		expected = append(expected, route.Pattern)
	}
	sort.Strings(expected)
	sort.Strings(actual)
	if !reflect.DeepEqual(expected, actual) {
		t.Fatalf("GET audit drift\nexpected %v\nactual %v", expected, actual)
	}
	unavailable := StaticUnavailableRoutes()
	if len(unavailable) != 3 {
		t.Fatalf("required read silently excluded: %+v", unavailable)
	}
}

type staticCountingProducer struct {
	SurfaceProducer
	renders *int
}

func (p staticCountingProducer) RenderSurface(ctx context.Context, s SurfaceSpec) (SurfaceResponse, error) {
	*p.renders++
	return p.SurfaceProducer.RenderSurface(ctx, s)
}

func TestStaticRouteNormalStoreOwnedInputsAndUnknownRefusal(t *testing.T) {
	p, spec, key, _ := surfaceFixture(t)
	renders := 0
	producer := staticCountingProducer{p.Producer, &renders}
	registry := NewStaticRouteRegistry()
	if e := registry.Register(spec, producer); e != nil {
		t.Fatal(e)
	}
	if e := registry.Register(spec, producer); e != nil {
		t.Fatal("equal expected input must dedup", e)
	}
	declared := spec
	declared.Dependencies = []SurfaceRequest{spec.SurfaceRequest}
	if e := registry.Register(declared, producer); e != nil {
		t.Fatal("equal inputs with declared reads must dedup", e)
	}
	logical, e := NativeStaticRequest(spec.SurfaceRequest)
	if e != nil {
		t.Fatal(e)
	}
	logical.Query.Set("token", "must-not-publish")
	logical.Query.Set("visitor", "must-not-publish")
	if e = registry.Bind(logical, spec.SurfaceRequest); e != nil {
		t.Fatal(e)
	}
	bad := logical
	bad.Query = url.Values{"target": {spec.CanonicalArgs.(NarrativeArgs).Target}, "unknown": {"semantic"}}
	if _, e = registry.Resolve(bad); e == nil {
		t.Fatal("unknown semantic selection resolved")
	}
	if e = registry.Register(SurfaceSpec{}, producer); e == nil {
		t.Fatal("empty/pre-key spec acquired registration")
	}
	changed := spec.OwnedInputs.(NarrativeSurfaceInputs)
	changed.Fragment.Body = append(append([]byte{}, changed.Fragment.Body...), []byte("different expectation")...)
	other, e := NewSurfaceSpec(spec.SurfaceRequest, changed, spec.Renderer, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = registry.Register(other, producer); e == nil {
		t.Fatal("last-wins expected data")
	}
	view := CapturedViewContext{Snapshot: surfaceContext("first")}
	if k, _ := view.Snapshot.Key(); k != key {
		t.Fatal("fixture context")
	}
	m, e := registry.Prepare(context.Background(), view, p)
	if e != nil {
		t.Fatal(e)
	}
	if data, err := json.Marshal(m); err != nil || bytes.Contains(data, []byte("must-not-publish")) {
		t.Fatal("transient fields escaped into manifest", err)
	}
	if len(m.Objects) != 1 || len(m.Objects[0].Dependencies) != 1 {
		t.Fatal("declared dependency union lost")
	}
	if len(m.Objects) != 1 || renders != 1 {
		t.Fatal("normal preparation failed", renders)
	}
	m2, e := registry.Prepare(context.Background(), view, p)
	if e != nil {
		t.Fatal(e)
	}
	if renders != 1 || !reflect.DeepEqual(m, m2) {
		t.Fatal("warm manifest re-rendered or drifted")
	}
	if m.Objects[0].Descriptor.Input != spec.InputFingerprint || m.Objects[0].Descriptor.Output != fragmentcache.DigestOutput(mustStaticLookup(t, p, spec)) {
		t.Fatal("native descriptors replaced")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = registry.Prepare(canceled, view, p); !errors.Is(e, context.Canceled) {
		t.Fatal("cancellation lost", e)
	}
	p.ValidateContext = func(context.Context) error { return errors.New("selected drift") }
	if _, e = registry.Prepare(context.Background(), view, p); e == nil {
		t.Fatal("ValidateContext bypassed")
	}
}
func mustStaticLookup(t *testing.T, p SurfacePreparer, s SurfaceSpec) []byte {
	t.Helper()
	hit, ok := p.Store.Lookup(s.InputFingerprint, s.Surface, s.Renderer)
	if !ok {
		t.Fatal("normal owning store not warmed")
	}
	return hit.Body
}

func TestStaticRouteNativePaginationClosureAndHeaders(t *testing.T) {
	fixture, _, producer := comparisonFixture(t)
	writeServerFile(t, filepath.Join(fixture.repo, "second.go"), "package second\n")
	serverGit(t, fixture.repo, "add", "second.go")
	serverGit(t, fixture.repo, "commit", "-qm", "second changed file")
	ctx, close := gitexec.BeginIsolated(context.Background())
	defer close()
	registry := NewStaticRouteRegistry()
	renders := 0
	counted := staticCountingProducer{producer, &renders}
	register := func(request SurfaceRequest) error {
		spec, e := producer.DescribeSurface(ctx, CapturedViewContext{}, request)
		if e != nil {
			return e
		}
		if e = registry.Register(spec, counted); e != nil {
			return e
		}
		logical, e := NativeStaticRequest(request)
		if e != nil {
			return e
		}
		return registry.Bind(logical, request)
	}
	if e := register(ComparisonSurfaceRequest("/api/code", ComparisonArgs{Limit: 1})); e != nil {
		t.Fatal(e)
	}
	store, e := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()})
	if e != nil {
		t.Fatal(e)
	}
	view := CapturedViewContext{Snapshot: surfaceContext("pagination")}
	if _, e = registry.Prepare(ctx, view, SurfacePreparer{Store: store}); e == nil || !strings.Contains(e.Error(), "missing registered dependency") {
		t.Fatal("incomplete graph advertised", e)
	}
	registry.captureMissing = register
	m, e := registry.Prepare(ctx, view, SurfacePreparer{Store: store})
	if e != nil {
		t.Fatal(e)
	}
	if len(m.Objects) < 3 {
		t.Fatalf("native file windows missing: %d", len(m.Objects))
	}
	hadNext := false
	for _, object := range m.Objects {
		if e = object.Descriptor.Validate(); e != nil {
			t.Fatal(e)
		}
		for _, h := range object.Descriptor.Headers {
			if h.Name == fragmentcache.HeaderNextCursor {
				hadNext = true
				if len(object.Dependencies) == 0 {
					t.Fatal("pagination header lost continuation")
				}
			}
		}
	}
	if !hadNext {
		t.Fatal("fixture did not exercise actual cursor")
	}
	before := renders
	m2, e := registry.Prepare(ctx, view, SurfacePreparer{Store: store})
	if e != nil {
		t.Fatal(e)
	}
	if before != renders || !reflect.DeepEqual(m, m2) {
		t.Fatal("hit closure/headers differ")
	}
	data, e := json.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	var decoded StaticManifest
	if e = json.Unmarshal(data, &decoded); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(m, decoded) {
		t.Fatal("manifest metadata failed round trip")
	}
}

func TestStaticRouteHistoricalVisualRegistrationRejectsConflicts(t *testing.T) {
	visual := requirements.InventoryVisualInputs{Target: "urn:change-saga:test:system:sample", Kind: "system", ID: "sample", Revision: "r1", Visual: requirements.Visual{Path: "legacy.svg", MediaType: "image/svg+xml", Digest: "sha256:" + strings.Repeat("1", 64)}, Bytes: []byte("owned historical bytes")}
	c := staticCapture{registry: NewStaticRouteRegistry()}
	ctx := context.Background()
	if e := c.addVisuals(ctx, []requirements.InventoryVisualInputs{visual, visual}); e != nil {
		t.Fatal(e)
	}
	if len(c.registry.specs) != 1 {
		t.Fatal("equal historical input not deduplicated")
	}
	changed := visual
	changed.Bytes = []byte("incompatible historical expectation")
	if e := c.addVisuals(ctx, []requirements.InventoryVisualInputs{changed}); e == nil {
		t.Fatal("historical conflict overwritten")
	}
	for _, registered := range c.registry.specs {
		input := registered.spec.OwnedInputs.(AssetSurfaceInputs)
		if !bytes.Equal(input.InventoryVisual.Bytes, visual.Bytes) {
			t.Fatal("historical bytes absent from owning DTO")
		}
	}
}

func TestStaticRouteSelectedAssembly(t *testing.T) {
	root, repo := technicalFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	technicalPreparedEssay(t, root)
	if _, err := testfixture.WriteERDWhiteboardFixture(context.Background(), root, repo); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	original := &app{root: root, sourceDir: repo, template: serverTemplate(t)}
	originalRelated := original.relatedReviews(context.Background())
	nativeShells := map[string]PageShellData{}
	nativeMux := newMux(original)
	e := ReadSelectedSnapshot(context.Background(), technicalPreparedSelection(root), func(ctx context.Context, s SelectedSnapshot) error {
		facts := StaticCaptureFacts{View: s.View, RelatedReviews: originalRelated, Shell: func(_ context.Context, _ CapturedViewContext, r SurfaceRequest) (PageShellData, error) {
			logical, err := NativeStaticRequest(r)
			if err != nil {
				return PageShellData{}, err
			}
			key, err := logical.Key()
			if err != nil {
				return PageShellData{}, err
			}
			if shell, ok := nativeShells[key]; ok {
				return shell, nil
			}
			raw := logical.Path
			if query := logical.Query.Encode(); query != "" {
				raw += "?" + query
			}
			// The original native owner reads its own original root/context. Only the
			// already captured shell fields cross into selected capture.
			nativeRequest := httptest.NewRequest("GET", raw, nil)
			_, pattern := nativeMux.Handler(nativeRequest)
			if pattern == "" {
				return PageShellData{}, fmt.Errorf("native page route is missing: %s", raw)
			}
			var data *pageData
			// Let ServeMux populate exactly the native route's PathValue fields,
			// without rendering a whole response just to obtain shell facts.
			shellMux := http.NewServeMux()
			shellMux.HandleFunc(pattern, func(_ http.ResponseWriter, request *http.Request) {
				data, err = original.shell(request)
			})
			shellMux.ServeHTTP(httptest.NewRecorder(), nativeRequest)
			if err != nil {
				return PageShellData{}, err
			}
			shell, err := CapturePageShell(data, original.sagaTheme())
			if err == nil {
				nativeShells[key] = shell
			}
			return shell, err
		}}
		manifest, e := CaptureAndPrepareStaticRoutes(ctx, s, facts)
		if e != nil {
			return e
		}
		paths := map[string]bool{}
		for _, r := range manifest.Routes {
			paths[r.Request.Path] = true
		}
		for _, absence := range manifest.NativeAbsences {
			paths[absence.Request.Path] = true
			if absence.Status != 404 || absence.ExpectedInput == "" {
				return fmt.Errorf("native observing absence lost")
			}
		}
		for _, required := range []string{"/", "/technical", "/technical/pages/reliability", "/api/totals", "/api/layers", "/api/change", "/api/locate", "/decks"} {
			if !paths[required] {
				return fmt.Errorf("required native read absent: %s", required)
			}
		}
		internalPins, publicInspectors := 0, 0
		for _, route := range manifest.Routes {
			if route.Request.Path == "/api/documentation" && route.Request.Query.Get("interaction") == "" {
				var selection struct{ Kind SurfaceKind }
				if err := json.Unmarshal([]byte(route.Selector), &selection); err != nil {
					return err
				}
				if selection.Kind != SurfaceTechnicalInspector {
					return fmt.Errorf("public documentation alias is not a complete inspector")
				}
				publicInspectors++
			}
		}
		store, err := fragmentcache.Default(s.View.Owner)
		if err != nil {
			return err
		}
		for _, o := range manifest.Objects {
			var selection struct {
				Kind        SurfaceKind
				LogicalPath string
			}
			if err := json.Unmarshal([]byte(o.Selector), &selection); err != nil {
				return err
			}
			if selection.Kind == SurfacePinnedCode && selection.LogicalPath == "/api/documentation" && o.Use == StaticInternalInput {
				if _, ok := store.Lookup(o.Descriptor.Input, o.Descriptor.Surface, o.Descriptor.Renderer); !ok {
					return fmt.Errorf("internal common code panel not persisted")
				}
				internalPins++
			}
			if strings.Contains(o.Selector, s.SagaRoot) || strings.Contains(o.Selector, s.SourceRoot) {
				return fmt.Errorf("borrowed capture root leaked into key")
			}
		}
		if internalPins == 0 || publicInspectors == 0 {
			return fmt.Errorf("actual internal pins/public inspectors not exercised: %d/%d", internalPins, publicInspectors)
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}

func TestStaticRouteEntryStubsAndPrefixIdentity(t *testing.T) {
	sources := planSurfaceFixture(t)
	dataset := mustPlanDataset(t, sources)
	producer := dataset.PageProducer(PageShellData{SagaID: "app", ShellVersion: "native-entry", SagaTitle: sources.Document.Manifest.Title})
	request := PageShellRequest(PlanPageRequest(PlanPageArgs{Plan: "work", Section: "assumptions"}), RepresentationFull, PageStaticReadOnly)
	store, e := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: sources.Document.Root})
	if e != nil {
		t.Fatal(e)
	}
	p := SurfacePreparer{Producer: producer, Store: store}
	spec, e := p.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if e != nil {
		t.Fatal(e)
	}
	registry := NewStaticRouteRegistry()
	if e = registry.Register(spec, producer); e != nil {
		t.Fatal(e)
	}
	logical, e := NativeStaticRequest(request)
	if e != nil {
		t.Fatal(e)
	}
	if e = registry.Bind(logical, request); e != nil {
		t.Fatal(e)
	}
	snapshot := surfaceContext("native-entries")
	snapshot.SagaID = "app"
	manifest, e := registry.Prepare(context.Background(), CapturedViewContext{Snapshot: snapshot}, p)
	if e != nil {
		t.Fatal(e)
	}
	assumption := sources.Document.Plans[0].AssumptionRecords()[0]
	redirects := []StaticRecordRedirect{staticNativeRedirect(recordLinkPrefix+url.PathEscape(assumption.Target), planAssumptionHref("work", assumption.Target), false)}
	entries, e := StaticEntries(manifest, "/project", redirects, func(d fragmentcache.Descriptor) (string, error) { return "/project/objects/page.html", nil })
	if e != nil {
		t.Fatal(e)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.LogicalURL, recordLinkPrefix) && (entry.Redirect == nil || !reflect.DeepEqual(*entry.Redirect, redirects[0])) {
			t.Fatal("entry lost native redirect metadata")
		}
	}
	if len(entries) != 3 {
		t.Fatal("missing index/.nojekyll/record stub", len(entries))
	}
	root := t.TempDir()
	if e = WriteStaticEntries(root, entries); e != nil {
		t.Fatal(e)
	}
	for _, entry := range entries {
		body, e := os.ReadFile(filepath.Join(root, filepath.FromSlash(entry.File)))
		if e != nil || !bytes.Equal(body, entry.Body) {
			t.Fatal("entry not emitted", entry.File, e)
		}
		if entry.File != ".nojekyll" && (!bytes.Contains(body, []byte("/project/")) || !bytes.Contains(body, []byte("location.replace(target.href)")) || bytes.Contains(body, []byte("http-equiv=\"refresh\""))) {
			t.Fatal("stub requires rewrite server", string(body))
		}
	}
	if !bytes.Contains(entries[len(entries)-1].Body, []byte("index.html#"+domID(assumption.Target))) {
		t.Fatal("record anchor lost")
	}
	other, e := StaticEntries(manifest, "/other", redirects, func(d fragmentcache.Descriptor) (string, error) { return "/other/objects/page.html", nil })
	if e != nil {
		t.Fatal(e)
	}
	if entries[1].Input == other[1].Input || entries[1].Output == other[1].Output {
		t.Fatal("prefix-changing adapter bytes alias")
	}
	if spec.InputFingerprint != manifest.Objects[0].Descriptor.Input {
		t.Fatal("native key rewritten")
	}
	for _, prefix := range []string{"//host", "relative", "/a/../b", "/a?x=y"} {
		if _, e = StaticEntries(manifest, prefix, nil, func(fragmentcache.Descriptor) (string, error) { return "/page.html", nil }); e == nil {
			t.Fatal("invalid prefix", prefix)
		}
	}
	broken := manifest
	broken.Objects = append([]StaticManifestObject{}, manifest.Objects...)
	broken.Objects[0].Dependencies = []string{"uncaptured-owned-read"}
	if partial, err := StaticEntries(broken, "/project", redirects, func(fragmentcache.Descriptor) (string, error) { return "/project/objects/page.html", nil }); err == nil || len(partial) != 0 {
		t.Fatal("unclosed graph produced a successful entry set", err)
	}
	escape := StaticEntry{File: "../outside", Body: []byte("x"), Output: fragmentcache.DigestOutput([]byte("x"))}
	if e = WriteStaticEntries(root, []StaticEntry{escape}); e == nil {
		t.Fatal("entry escaped output")
	}
}

func TestStaticRouteRequiredNativeDeckProjectionGate(t *testing.T) {
	root := filepath.Join(t.TempDir(), "visual.saga")
	writeEmbeddedSlideFixture(t, root)
	document, validation, e := saga.LoadNarrative(root)
	if e != nil || !validation.Valid {
		t.Fatalf("native deck: %v %v", e, validation)
	}
	specs, e := captureStaticNative(context.Background(), SelectedSnapshot{SagaRoot: root}, document, nil)
	if e == nil || !strings.Contains(e.Error(), "required /decks") || len(specs) != 0 {
		t.Fatal("missing owning native fragment projection claimed closure", e)
	}
}

func TestStaticRouteNativeAnchorOwnedJSONAndDefaults(t *testing.T) {
	document, _, _ := narrativeInputFixture(t)
	specs, e := captureStaticNative(context.Background(), SelectedSnapshot{SagaRoot: document.Root}, document, nil)
	if e != nil {
		t.Fatal(e)
	}
	registry := NewStaticRouteRegistry()
	index, err := CaptureStaticAnchorIndex(document)
	if err != nil {
		t.Fatal(err)
	}
	if err = registry.SetAnchorIndex(index); err != nil {
		t.Fatal(err)
	}
	anchors := 0
	for _, spec := range specs {
		if spec.LogicalPath != "/api/locate" {
			continue
		}
		anchors++
		if e = registry.Register(spec, staticNativeProducer{}); e != nil {
			t.Fatal(e)
		}
		logical, e := NativeStaticRequest(spec.SurfaceRequest)
		if e != nil {
			t.Fatal(e)
		}
		if e = registry.Bind(logical, spec.SurfaceRequest); e != nil {
			t.Fatal(e)
		}
		anchor := logical.Query.Get("anchor")
		for _, suffix := range []string{"", "--heading--details"} {
			r := StaticRequest{Path: "/api/locate", Query: url.Values{"anchor": {anchor + suffix}}, Representation: RepresentationJSON}
			found, e := registry.Resolve(r)
			if e != nil {
				t.Fatal(e)
			}
			described, e := registry.DescribeSurface(context.Background(), CapturedViewContext{}, found)
			if e != nil {
				t.Fatal(e)
			}
			result, e := (SurfacePreparer{Producer: registry}).PrepareSurface(context.Background(), described)
			if e != nil {
				t.Fatal(e)
			}
			place, ok := locateAnchorIn(document, anchor+suffix)
			if !ok {
				t.Fatal("native suffix resolution changed")
			}
			var data map[string]string
			if e = json.Unmarshal(result.Body, &data); e != nil {
				t.Fatal(e)
			}
			if data["target"] != place.fragment || data["fragment"] != domID(place.fragment) && place.fragment != "" || data["chapter"] != domID(place.chapter) && place.chapter != "" {
				t.Fatal("native location JSON changed")
			}
		}
	}
	if anchors == 0 {
		t.Fatal("anchor fixture empty")
	}
	for _, pair := range [][2]string{{"/features", "/features?group=all"}, {"/api/coverage", "/api/coverage?mode=code&cursor="}} {
		a, _ := ParseStaticRequest(pair[0], RepresentationAsync)
		b, _ := ParseStaticRequest(pair[1], RepresentationAsync)
		ka, _ := a.Key()
		kb, _ := b.Key()
		if ka != kb {
			t.Fatal("native default changed", pair)
		}
	}
	for _, path := range []string{"/api/runtime-stop", "/reviews/id/decision", "/reviews/id/comment", "/api/runtime", "/theme", "/unknown"} {
		if staticPreparedGET(path) {
			t.Fatal("mutable/unavailable/unknown route included", path)
		}
	}
}

func TestStaticRouteNativeFrameAspectAndRequiredTaskReference(t *testing.T) {
	a, e := ParseStaticRequest("/f/slide/a.svg?saga_scheme=dark", RepresentationAsset)
	if e != nil {
		t.Fatal(e)
	}
	b, e := ParseStaticRequest("/f/slide/a.svg?saga_scheme=dark&saga_aspect=1.75000000", RepresentationAsset)
	if e != nil {
		t.Fatal(e)
	}
	ka, _ := a.Key()
	kb, _ := b.Key()
	if ka != kb {
		t.Fatal("client aspect hint became an asset byte variant")
	}
	for _, value := range []string{"0", "NaN", "+Inf", "invalid"} {
		if _, e = ParseStaticRequest("/f/slide/a.svg?saga_aspect="+url.QueryEscape(value), RepresentationAsset); e == nil {
			t.Fatal("invalid native aspect hint accepted", value)
		}
	}
	request, e := NativeStaticRequest(PinnedCodeSurfaceRequest("/api/task-code", PinnedCodeArgs{Plan: "p", Task: "t", Reference: 0}))
	if e != nil || request.Query.Get("reference") != "0" {
		t.Fatal("required reference=0 omitted", e)
	}
	absent := request
	absent.Query = url.Values{"plan": {"p"}, "task": {"t"}}
	ka, _ = request.Key()
	kb, _ = absent.Key()
	if ka == kb {
		t.Fatal("missing required task reference aliased")
	}
}

func TestStaticRouteNativePageStateAndTechnicalFocus(t *testing.T) {
	a, _ := ParseStaticRequest("/features", RepresentationFull)
	b, e := ParseStaticRequest("/features?view=slides&file=a.go&ref=exact&mode=code", RepresentationFull)
	if e != nil {
		t.Fatal(e)
	}
	ka, _ := a.Key()
	kb, _ := b.Key()
	if ka != kb {
		t.Fatal("browser view state became a page byte variant")
	}
	if _, e = ParseStaticRequest("/features?view=unknown", RepresentationFull); e == nil {
		t.Fatal("unknown native view accepted")
	}
	request, e := NativeStaticRequest(TechnicalPageRequest(TechnicalPageArgs{Kind: DirectoryWhiteboardDetail, ID: "model", Focus: "section/old"}))
	if e != nil || request.Query.Get("focus") != "section/old" || request.Query.Get("q") != "" {
		t.Fatal("actual native focus selector changed", e)
	}
}

func TestStaticRouteBindingRequiresExplicitNativeSemantics(t *testing.T) {
	p, spec, _, _ := surfaceFixture(t)
	registry := NewStaticRouteRegistry()
	if err := registry.Register(spec, p.Producer); err != nil {
		t.Fatal(err)
	}
	native, err := NativeStaticRequest(spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	bad := native
	bad.Query = url.Values{"target": {spec.CanonicalArgs.(NarrativeArgs).Target}, "unknown": {"semantic"}}
	if err = registry.Bind(bad, spec.SurfaceRequest); err == nil {
		t.Fatal("unknown query alias admitted")
	}
	if err = registry.BindWithAdapter(bad, spec.SurfaceRequest, func(SurfaceRequest) (StaticRequest, error) { return bad, nil }); err == nil {
		t.Fatal("adapter supplied unknown query admitted")
	}
	if err = registry.Bind(native, spec.SurfaceRequest); err != nil {
		t.Fatal(err)
	}
	native.Query["target"] = append(native.Query["target"], "ignored-by-native-Query.Get")
	if found, err := registry.Resolve(native); err != nil || !reflect.DeepEqual(found, spec.SurfaceRequest) {
		t.Fatal("native first-value equivalence lost", err)
	}
	native.Query["target"] = []string{"ignored-by-native-Query.Get", spec.CanonicalArgs.(NarrativeArgs).Target}
	if _, err = registry.Resolve(native); err == nil {
		t.Fatal("duplicate order lost first-value selection")
	}
	a, _ := ParseStaticRequest("/api/deprecations?compact=1&target=first&target=second", RepresentationInspector)
	b, _ := ParseStaticRequest("/api/deprecations?compact=1&target=first&target=third", RepresentationInspector)
	ka, _ := a.Key()
	kb, _ := b.Key()
	if ka == kb {
		t.Fatal("native summary detail-link query values discarded")
	}
}

func TestStaticRouteRegistrationRejectsNativeResponseAndRendererConflicts(t *testing.T) {
	counts := &shellTestCounts{}
	content := shellTestContent{Raw: "Native content", Counts: counts}
	shell := shellTestCapture()
	shell.Response = &PageShellResponseMetadata{Status: 200, MediaType: "text/html; charset=utf-8", CacheControl: fragmentcache.CacheNoStore}
	producer := shellTestProducer(&shell, &content)
	request := PageShellRequest(shellTestPage(), RepresentationFull, PageStaticReadOnly)
	original, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	registry := NewStaticRouteRegistry()
	if err = registry.Register(original, producer); err != nil {
		t.Fatal(err)
	}
	for _, metadata := range []PageShellResponseMetadata{{Status: 200, MediaType: "text/html; charset=utf-8", CacheControl: fragmentcache.CacheNoCache}, {Status: 201, MediaType: "text/html; charset=utf-8", CacheControl: fragmentcache.CacheNoStore}} {
		shell.Response = &metadata
		changed, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
		if err != nil {
			t.Fatal(err)
		}
		if err = registry.Register(changed, producer); err == nil {
			t.Fatal("same selector accepted conflicting native response contract")
		}
	}
	renderer := original.Renderer
	renderer.ID += "/different"
	changed, err := NewSurfaceSpec(request, original.OwnedInputs, renderer, original.Dependencies)
	if err != nil {
		t.Fatal(err)
	}
	if err = registry.Register(changed, producer); err == nil {
		t.Fatal("same selector accepted incompatible renderer")
	}
	if counts.renders != 0 {
		t.Fatal("conflict checks rendered before lookup")
	}
	registered := registry.specs[original.canonicalRequest].spec
	if registered.InputFingerprint != original.InputFingerprint {
		t.Fatal("conflict replaced first expectation")
	}
}

func TestStaticRouteUnsupportedNativeCombinationNeverRegisters(t *testing.T) {
	producer, _ := largeCoverageSurfaceFixture(t)
	registry := NewStaticRouteRegistry()
	for _, args := range []CoverageArgs{{Mode: "unsupported"}, {Mode: "code", File: "file-000.go"}, {Mode: "saga", Target: "unexpected"}} {
		spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, CoverageSurfaceRequest("/api/coverage", args))
		if err == nil || spec.InputFingerprint != "" {
			t.Fatal("unsupported native combination acquired spec", err)
		}
		if err = registry.Register(spec, producer); err == nil {
			t.Fatal("pre-key error registered")
		}
	}
	if len(registry.specs) != 0 || len(registry.registered) != 0 {
		t.Fatal("unsupported selection acquired descriptor candidate")
	}
}

func TestStaticRouteDeprecationLiteralQueryEcho(t *testing.T) {
	root, repo := termSaga(t)
	drawing := diagram.Document{Version: 1, Width: 600, Height: 400, Elements: []diagram.Element{{ID: "legacy", Kind: "node", Shape: "rect", X: 20, Y: 20, Width: 200, Height: 120, Style: "normal", Label: "Legacy"}}}
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "systems", "b1", "", "Systems", drawing); err != nil {
		t.Fatal(err)
	}
	target := "urn:change-saga:test:whiteboard:systems"
	targets := requirements.DeprecationTargets{Root: root, SagaID: "test"}
	pin, err := targets.Pin(target, "legacy")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = requirements.AddDeprecation(root, "test", requirements.AddDeprecationInput{ID: "literal", RevisionID: "r1", EventID: "active", DeprecationDefinition: requirements.DeprecationDefinition{Reason: "Read the native literal query", Scope: "content", Target: pin}}); err != nil {
		t.Fatal(err)
	}
	handler := newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)})
	keys := map[string]bool{}
	for _, children := range [][]string{nil, {""}, {"0"}, {"false"}, {"0", "1"}, {"0", ""}} {
		query := url.Values{"target": {target}, "compact": {"1"}}
		if children != nil {
			query["children"] = children
		}
		raw := "/api/deprecations?" + query.Encode()
		request, err := ParseStaticRequest(raw, RepresentationAsync)
		if err != nil {
			t.Fatal(err)
		}
		key, err := request.Key()
		if err != nil {
			t.Fatal(err)
		}
		if keys[key] {
			t.Fatal("native echoed query variants collapsed", raw)
		}
		keys[key] = true
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", raw, nil))
		if response.Code != 200 {
			t.Fatalf("native query fixture failed: %d %s", response.Code, response.Body.String())
		}
		detail := url.Values{}
		for name, values := range query {
			detail[name] = append([]string{}, values...)
		}
		detail.Del("compact")
		detail.Set("deprecation", "urn:change-saga:test:deprecation:literal")
		if !strings.Contains(response.Body.String(), html.EscapeString("/api/deprecations?"+detail.Encode())) {
			t.Fatal("native summary no longer echoes the admitted query receipt", raw, response.Body.String())
		}
	}
}
