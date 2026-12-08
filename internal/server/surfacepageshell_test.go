package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/theme"
)

type shellTestCounts struct{ renders, discoveries int }
type shellTestContent struct {
	Raw    string
	HTML   bool
	Fail   bool
	Counts *shellTestCounts
}

func (i shellTestContent) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	value, err := json.Marshal(struct {
		Raw        string
		HTML, Fail bool
	}{i.Raw, i.HTML, i.Fail})
	return []fragmentcache.InputValue{{Name: "fixture", Value: value}}, err
}
func (i shellTestContent) pageContent(ctx context.Context, _ PageCapability) (*pageData, error) {
	i.Counts.renders++
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if i.Fail {
		return nil, errors.New("native producer failed")
	}
	body := markdown(i.Raw)
	if i.HTML {
		body = template.HTML(i.Raw)
	}
	return &pageData{Reviews: body}, nil
}
func (i shellTestContent) discoverPageReads(ctx context.Context, _ []byte) ([]SurfaceRequest, error) {
	i.Counts.discoveries++
	return []SurfaceRequest{NarrativeSurfaceRequest(saga.FragmentTarget("shell", "lazy"))}, ctx.Err()
}
func shellTestPage() SurfaceRequest {
	return SurfaceRequest{Kind: "shell-fixture", Representation: RepresentationCore, LogicalPath: "/plans/example", CanonicalArgs: NarrativeArgs{Target: saga.FragmentTarget("shell", "example")}}
}
func shellTestCapture() PageShellData {
	return PageShellData{
		SagaID: "shell", SagaTitle: "Prepared shell", PageTitle: "Native page", Opening: "Observing selected commit",
		ShellVersion: "selected-state", EmbeddedDecks: true, Comparing: true,
		Nav: []*navNodeView{{Title: "Overview", Href: "/", NodeID: "nav-overview", Active: true, Children: []*navNodeView{{Title: "A native link", Href: "/features", NodeID: "nav-features"}}}},
	}
}
func shellTestProducer(shell *PageShellData, content *shellTestContent) PageShellProducer {
	return PageShellProducer{Capture: func(ctx context.Context, _ CapturedViewContext, page SurfaceRequest, capability PageCapability) (PageShellCapture, error) {
		if _, err := page.canonical(); err != nil {
			return PageShellCapture{}, err
		}
		return PageShellCapture{Shell: *shell, Content: *content}, ctx.Err()
	}}
}
func describeShell(t *testing.T, p SurfacePreparer, representation Representation, capability PageCapability) SurfaceSpec {
	t.Helper()
	spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, PageShellRequest(shellTestPage(), representation, capability))
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

func TestPreparedPageShellNativeCompositionAndNormalCache(t *testing.T) {
	counts := &shellTestCounts{}
	content := shellTestContent{Raw: "# Native prose\n\nA typed, owned input.", Counts: counts}
	shell := shellTestCapture()
	producer := shellTestProducer(&shell, &content)
	// Store selection belongs to the original owner, never to selected-tree paths.
	cacheDir, owner := t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()}
	store, err := fragmentcache.Open(cacheDir, owner)
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Producer: producer, Store: store}
	contextKey, err := surfaceContext("shell-selected").Key()
	if err != nil {
		t.Fatal(err)
	}
	bodies := map[Representation]string{}
	keys := map[fragmentcache.InputKey]bool{}
	for _, request := range PageShellRepresentations(shellTestPage(), PageStaticReadOnly) {
		before := counts.renders
		spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{OriginalSagaRepository: "/original", OriginalSourceRepository: "/source"}, request)
		if err != nil || counts.renders != before {
			t.Fatalf("Describe rendered: %v, count %d", err, counts.renders)
		}
		if keys[spec.InputFingerprint] {
			t.Fatal("shell representations alias")
		}
		keys[spec.InputFingerprint] = true
		ready, err := p.PrepareSurface(context.Background(), spec)
		if err != nil {
			t.Fatal(err)
		}
		if ready.descriptor == nil || ready.Completion != SurfaceCompleted || counts.renders != before+1 {
			t.Fatalf("not one successful native render: %#v", ready)
		}
		bodies[request.Representation] = string(ready.Body)
		if len(ready.Dependencies) != 1 {
			t.Fatal("lazy family dependencies missing")
		}
		if _, err := p.EnsurePersist(context.Background(), contextKey, ready); err != nil {
			t.Fatal(err)
		}
		if counts.renders != before+1 {
			t.Fatal("EnsurePersist rerendered completed result")
		}
		// Reopen the original owner's normal disk store to prove durable reuse.
		p.Store, err = fragmentcache.Open(cacheDir, owner)
		if err != nil {
			t.Fatal(err)
		}
		specAgain, err := p.DescribeSurface(context.Background(), CapturedViewContext{OriginalSagaRepository: "/another/temporary/tree"}, request)
		if err != nil || specAgain.InputFingerprint != spec.InputFingerprint {
			t.Fatalf("locator changed identity: %v", err)
		}
		discoveries := counts.discoveries
		hit, err := p.PrepareSurface(context.Background(), specAgain)
		if err != nil || counts.renders != before+1 || !bytes.Equal(hit.Body, ready.Body) {
			t.Fatalf("cache hit executed native renderer: %v", err)
		}
		if len(hit.Headers) != 1 || hit.Headers[0].Name != fragmentcache.HeaderVary || hit.Headers[0].Value != pageVary {
			t.Fatal("normal store lost native page response metadata")
		}
		if counts.discoveries != discoveries+1 || len(hit.Dependencies) != 1 {
			t.Fatal("hit skipped finite dependency discovery")
		}
	}
	full, kept, replaced, core := bodies[RepresentationFull], bodies[RepresentationHXKeptShell], bodies[RepresentationHXReplacementShell], bodies[RepresentationCore]
	if !strings.HasPrefix(full, "<!doctype html>") || pageContent(full) != core || !strings.Contains(kept, "\n"+core+"\n") || !strings.Contains(replaced, "\n"+core+"\n") {
		t.Fatal("full/partial/core do not compose identical native content")
	}
	for _, partial := range []string{kept, replaced} {
		for _, part := range []string{"<title>", `id="page-tabs" hx-swap-oob="true"`, `id="page-surfaces" hx-swap-oob="true"`} {
			if !strings.Contains(partial, part) {
				t.Fatalf("partial lacks native OOB %s", part)
			}
		}
	}
	if strings.Contains(kept, `class="doc-tree"`) || strings.Contains(kept, `id="view-slides"`) || !strings.Contains(kept, `id="sidebar-tabs" hx-swap-oob="true"`) {
		t.Fatal("kept shell resends shared nodes")
	}
	if !strings.Contains(replaced, `class="doc-tree"`) || !strings.Contains(replaced, `id="view-slides" hx-swap-oob="true"`) || strings.Count(replaced, `id="nav-state"`) != 1 || strings.Count(replaced, `id="code-side"`) != 1 {
		t.Fatal("replacement shell loses or duplicates native OOB nodes")
	}
	if strings.Contains(full, "data-deck-viewer") || !strings.Contains(full, `hx-get="/decks"`) || !strings.Contains(full, `href="/features"`) {
		t.Fatal("lazy decks or prefix-neutral navigation changed")
	}
	// Compare prepared bytes directly with ordinary native renderPage output.
	for representation, body := range bodies {
		if representation == RepresentationCore {
			continue
		}
		data, err := content.pageContent(context.Background(), PageStaticReadOnly)
		if err != nil {
			t.Fatal(err)
		}
		shell.apply(data)
		request := httptest.NewRequest("GET", shellTestPage().LogicalPath, nil)
		if representation != RepresentationFull {
			request.Header.Set("HX-Request", "true")
			request.Header.Set("HX-Target", "page")
			if representation == RepresentationHXKeptShell {
				request.Header.Set("X-Saga-Shell", shell.ShellVersion)
			}
		}
		recorder := httptest.NewRecorder()
		(&app{template: serverTemplate(t)}).renderPage(recorder, request, data, "failure")
		if recorder.Body.String() != body || recorder.Header().Get("Vary") != pageVary {
			t.Fatalf("prepared %s differs from native endpoint", representation)
		}
	}
}

func TestPreparedPageShellFingerprintsActualInputsBeforeRendering(t *testing.T) {
	counts := &shellTestCounts{}
	content := shellTestContent{Raw: "Native prose", Counts: counts}
	shell := shellTestCapture()
	p := SurfacePreparer{Producer: shellTestProducer(&shell, &content)}
	baseline := describeShell(t, p, RepresentationFull, PageStaticReadOnly)
	for name, mutate := range map[string]func(){
		"title":               func() { shell.PageTitle += " changed" },
		"saga-title":          func() { shell.SagaTitle += " changed" },
		"navigation":          func() { shell.Nav[0].Children[0].Title += " changed" },
		"navigation-state":    func() { shell.Nav[0].Active = !shell.Nav[0].Active },
		"shell-version":       func() { shell.ShellVersion += " changed" },
		"view":                func() { shell.PlanSide = true },
		"comparison":          func() { shell.Comparing = false },
		"lazy-code-selection": func() { shell.ReviewCodeHref = "/reviews/selected/code" },
		"theme":               func() { shell.Theme = &theme.File{Light: []theme.Override{{Name: "--bg", Value: "#ffffff"}}} },
		"content":             func() { content.Raw += " changed" },
	} {
		t.Run(name, func(t *testing.T) {
			shell = shellTestCapture()
			content.Raw = "Native prose"
			mutate()
			changed := describeShell(t, p, RepresentationFull, PageStaticReadOnly)
			if changed.InputFingerprint == baseline.InputFingerprint {
				t.Fatal("actual input missing from fingerprint")
			}
		})
	}
	shell = shellTestCapture()
	content.Raw = "Native prose"
	live := describeShell(t, p, RepresentationFull, PageLiveReadOnly)
	if live.InputFingerprint == baseline.InputFingerprint {
		t.Fatal("static and live capability alias")
	}
	if counts.renders != 0 {
		t.Fatal("fingerprinting executed the native renderer")
	}
	// Captured navigation/theme are detached from subsequent caller edits.
	shell.Nav[0].Title = "edited after description"
	ready, err := p.PrepareSurface(context.Background(), baseline)
	if err != nil || strings.Contains(string(ready.Body), "edited after description") {
		t.Fatalf("borrowed shell input: %v", err)
	}
}

func TestPreparedPageShellRejectsMutationsErrorsAndUnsupportedSelections(t *testing.T) {
	counts := &shellTestCounts{}
	shell := shellTestCapture()
	content := shellTestContent{Counts: counts, HTML: true}
	p := SurfacePreparer{Producer: shellTestProducer(&shell, &content)}
	for _, raw := range []string{
		`<form method="post" action="/reviews/r/decision"><button>Approve</button></form>`,
		`<div data-review-token="process-secret">Review</div>`,
		`<input name="token" value="process-secret">`,
		`<button hx-post="/reviews/r/comment">Comment</button>`,
		`<button data-review-annotation-toggle="slide">Annotate</button>`,
		`<div data-review-annotation-toolbox>Tools</div>`,
		`<INPUT NAME="to&#107;en" value="process-secret">`,
		`<form method=PoSt><button>Approve</button></form>`,
		`<button formmethod="post">Approve</button>`,
	} {
		content.Raw = raw
		for _, representation := range []Representation{RepresentationCore, RepresentationFull, RepresentationHXKeptShell, RepresentationHXReplacementShell} {
			result, err := p.PrepareSurface(context.Background(), describeShell(t, p, representation, PageStaticReadOnly))
			if err == nil || result.descriptor != nil || result.OutputDigest != "" {
				t.Fatalf("cached mutation controls: %s", raw)
			}
		}
	}
	content.Raw = "Native failure"
	content.Fail = true
	result, err := p.PrepareSurface(context.Background(), describeShell(t, p, RepresentationCore, PageStaticReadOnly))
	if err == nil || !strings.Contains(err.Error(), "native producer failed") || result.descriptor != nil {
		t.Fatal("producer error became immutable success")
	}
	for _, representation := range []Representation{RepresentationHX, RepresentationAsync, RepresentationJSON} {
		_, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, PageShellRequest(shellTestPage(), representation, PageStaticReadOnly))
		if err == nil {
			t.Fatalf("accepted unspecified shell representation %s", representation)
		}
	}
	_, err = p.DescribeSurface(context.Background(), CapturedViewContext{}, PageShellRequest(shellTestPage(), RepresentationFull, PageCapability("live-mutations")))
	if err == nil {
		t.Fatal("accepted token-bearing capability")
	}
	shell.ShellVersion = ""
	if _, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, PageShellRequest(shellTestPage(), RepresentationHXKeptShell, PageStaticReadOnly)); err == nil {
		t.Fatal("unknown native shell was kept")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.DescribeSurface(ctx, CapturedViewContext{}, PageShellRequest(shellTestPage(), RepresentationFull, PageStaticReadOnly)); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored canceled capture")
	}
}

type shellPageCatalog struct{}

func (shellPageCatalog) EnumerateReadSurfaces(ctx context.Context, _ CapturedViewContext, yield func(CatalogSurface) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return yield(CatalogSurface{Request: shellTestPage(), Use: ReadSurfaceUtility})
}

func TestPreparedPageShellCatalogIsFiniteAndStopsOnYield(t *testing.T) {
	catalog := PageShellCatalog{Pages: shellPageCatalog{}, Capability: PageStaticReadOnly}
	selections := map[Representation]bool{}
	err := catalog.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(surface CatalogSurface) error {
		if surface.Use != ReadSurfaceUtility || surface.Request.Kind != SurfacePageShell {
			t.Fatal("lost family page selection")
		}
		selections[surface.Request.Representation] = true
		return nil
	})
	if err != nil || len(selections) != 4 || !selections[RepresentationHXKeptShell] || !selections[RepresentationHXReplacementShell] {
		t.Fatalf("missing finite shell variants: %v %v", selections, err)
	}
	stop := errors.New("stop")
	calls := 0
	err = catalog.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(CatalogSurface) error { calls++; return stop })
	if !errors.Is(err, stop) || calls != 1 {
		t.Fatal("catalog ignored traversal stop")
	}
}

func TestPreparedPageShellProseMayExplainMutationAPIs(t *testing.T) {
	shell := shellTestCapture()
	content := shellTestContent{Raw: "Explain `hx-post=\"/example\"`, `data-review-token=\"example\"` and `<form method=post>` as code.", Counts: &shellTestCounts{}}
	p := SurfacePreparer{Producer: shellTestProducer(&shell, &content)}
	ready, err := p.PrepareSurface(context.Background(), describeShell(t, p, RepresentationCore, PageStaticReadOnly))
	if err != nil || ready.descriptor == nil {
		t.Fatalf("ordinary prose rejected as live controls: %v", err)
	}
	content.HTML = true
	content.Raw = `<p title='Explain data-review-token="example" and hx-post="/example"'>Native attribute text</p>
<!-- <form method="post"><input name="token" value="example"></form> -->
<pre>&lt;button data-review-annotation-toggle="slide"&gt;Example&lt;/button&gt;</pre>
<textarea readonly>Example: <form method=post> is text here.</textarea>`
	ready, err = p.PrepareSurface(context.Background(), describeShell(t, p, RepresentationCore, PageStaticReadOnly))
	if err != nil || ready.descriptor == nil {
		t.Fatalf("non-control markup rejected: %v", err)
	}
}

func TestPreparedPageShellHeaderSelection(t *testing.T) {
	for _, tc := range []struct {
		hx, target, restore, held, current string
		want                               Representation
	}{
		{current: "v", want: RepresentationFull},
		{hx: "true", current: "v", want: RepresentationFull},
		{hx: "true", target: "other", current: "v", want: RepresentationFull},
		{target: "page", restore: "true", current: "v", want: RepresentationFull},
		{hx: "true", target: "page", held: "v", current: "v", want: RepresentationHXKeptShell},
		{hx: "true", restore: "true", held: "v", current: "v", want: RepresentationHXKeptShell},
		{hx: "true", target: "page", held: "old", current: "v", want: RepresentationHXReplacementShell},
		{hx: "true", target: "page", want: RepresentationHXReplacementShell},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("HX-Request", tc.hx)
		r.Header.Set("HX-Target", tc.target)
		r.Header.Set("HX-History-Restore-Request", tc.restore)
		r.Header.Set("X-Saga-Shell", tc.held)
		if got := pageRepresentation(r, tc.current); got != tc.want {
			t.Fatalf("%+v => %s", tc, got)
		}
	}
}

func TestPreparedPageShellCaptureOwnsOnlyShellInputs(t *testing.T) {
	data := &pageData{
		Saga: &saga.Saga{Root: "/borrowed/selected/tree", Manifest: saga.Manifest{ID: "shell", Title: "Native title"}},
		Nav:  shellTestCapture().Nav, Reviews: template.HTML("<div>already-rendered live content</div>"),
	}
	themeFile := &theme.File{Light: []theme.Override{{Name: "--bg", Value: "#ffffff"}}}
	captured, err := CapturePageShell(data, themeFile)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(captured)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "borrowed") || strings.Contains(string(encoded), "already-rendered") {
		t.Fatal("shell capture contains locator or pre-rendered content")
	}
	data.Nav[0].Children[0].Title = "Changed navigation"
	themeFile.Light[0].Value = "#000000"
	if captured.Nav[0].Children[0].Title == "Changed navigation" || captured.Theme.Light[0].Value != "#ffffff" {
		t.Fatal("capture borrowed nested native inputs")
	}
}
