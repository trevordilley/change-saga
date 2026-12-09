package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/inventoryview"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/testfixture"
)

func inspectorHref(request SurfaceRequest) string {
	var a TechnicalInspectorArgs
	switch v := request.CanonicalArgs.(type) {
	case TechnicalInspectorArgs:
		a = v
	case PinnedCodeArgs:
		a = TechnicalInspectorArgs{Target: v.Target, ContentDigest: v.ContentDigest, Board: v.Board, Element: v.Element, Relationship: v.Relationship, Interaction: v.Interaction, Item: v.Item, Panel: v.Panel, Saved: v.Saved}
	}
	q := url.Values{}
	for k, v := range map[string]string{"target": a.Target, "content_digest": a.ContentDigest, "board": a.Board, "element": a.Element, "relationship": a.Relationship, "interaction": a.Interaction, "item": a.Item, "panel": a.Panel} {
		if v != "" {
			q.Set(k, v)
		}
	}
	if a.Saved {
		q.Set("saved", "1")
	}
	return request.LogicalPath + "?" + q.Encode()
}
func captureInspectorTest(t *testing.T, root string) *TechnicalInspectorDataset {
	t.Helper()
	var d *TechnicalInspectorDataset
	err := ReadSelectedSnapshot(context.Background(), technicalPreparedSelection(root), func(ctx context.Context, s SelectedSnapshot) error {
		var err error
		d, err = CaptureSelectedTechnicalInspectors(ctx, s)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return d
}
func inspectorTestBoard(t *testing.T, root, name string, ref coderef.Reference, pin *saga.DocumentationLink) *requirements.WhiteboardRevision {
	t.Helper()
	doc := diagram.Document{Version: 1, Width: 800, Height: 400, Elements: []diagram.Element{{ID: "owner", Kind: "node", Shape: "rect", X: 20, Y: 20, Width: 240, Height: 120, Label: "Saved owner", Note: "Keep the **authored note**", Style: "normal", Record: "urn:change-saga:test:feature:core", Documentation: pin, Evidence: []coderef.Reference{ref}}}}
	b, err := requirements.PublishWhiteboard(context.Background(), root, "test", name, "", "", "Owned board", doc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestPreparedTechnicalInspectorsNativeParityAndSourceFree(t *testing.T) {
	root, repo := technicalFixture(t)
	pins, err := testfixture.WriteERDWhiteboardFixture(context.Background(), root, repo)
	if err != nil {
		t.Fatal(err)
	}
	inv, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	r := inv.Find("urn:change-saga:test:component:reader").CurrentRevision
	cloudPin := pins["cloud-record"]
	inspectorTestBoard(t, root, "actions", r.Code[0].Reference, &cloudPin)
	commitServerDocumentation(t, root)
	dataset := captureInspectorTest(t, root)
	producer := dataset.Producer()
	producer.Template = serverTemplate(t)
	mux := newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)})
	type expectation struct {
		request SurfaceRequest
		body    []byte
		status  int
		header  string
	}
	var expected []expectation
	err = dataset.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(c CatalogSurface) error {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest("GET", inspectorHref(c.Request), nil))
		if rr.Code != 200 {
			return fmt.Errorf("native %s: %d %s", inspectorHref(c.Request), rr.Code, rr.Body.String())
		}
		expected = append(expected, expectation{c.Request, append([]byte{}, rr.Body.Bytes()...), rr.Code, rr.Header().Get("Cache-Control")})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(expected) < 25 {
		t.Fatalf("catalog missing legitimate variants: %d", len(expected))
	}
	assets, err := dataset.AssetInventory()
	if err != nil {
		t.Fatal(err)
	}
	if len(assets.Assets) == 0 {
		t.Fatal("deferred visual checks lost")
	}
	moved := repo + "-offline"
	if err := os.Rename(repo, moved); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(moved, repo)
	for _, e := range expected {
		spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, e.request)
		if err != nil {
			t.Fatalf("%s: %v", inspectorHref(e.request), err)
		}
		raw, _ := json.Marshal(spec.OwnedInputs)
		if bytes.Contains(raw, []byte(repo)) || bytes.Contains(raw, []byte("change-saga-selected-")) {
			t.Fatalf("source locator escaped: %s", inspectorHref(e.request))
		}
		ready, err := (SurfacePreparer{Producer: producer}).PrepareSurface(context.Background(), spec)
		if err != nil {
			t.Fatalf("%s: %v", inspectorHref(e.request), err)
		}
		if ready.Status != e.status || !bytes.Equal(ready.Body, e.body) {
			t.Fatalf("native parity %s status=%d want=%d\ngot %s\nwant %s", inspectorHref(e.request), ready.Status, e.status, ready.Body, e.body)
		}
		if !reflect.DeepEqual(ready.Headers, []fragmentcache.Header{{Name: "Cache-Control", Value: e.header}}) {
			t.Fatalf("native headers lost: %+v", ready.Headers)
		}
		for _, asset := range assets.Assets {
			found := false
			for _, dep := range ready.Dependencies {
				x, _ := dep.canonical()
				y, _ := asset.Request.canonical()
				found = found || string(x) == string(y)
			}
			if !found {
				t.Fatal("inspector dropped a consumed inventory visual dependency")
			}
		}
	}
	for _, asset := range assets.Assets {
		spec, err := (AssetSurfaceProducer{Inventory: assets}).DescribeSurface(context.Background(), CapturedViewContext{}, asset.Request)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := (SurfacePreparer{Producer: AssetSurfaceProducer{Inventory: assets}}).PrepareSurface(context.Background(), spec); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPreparedTechnicalInspectorContextualReuseAndReopenedHit(t *testing.T) {
	root, repo := technicalFixture(t)
	inv, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	ref := inv.Find("urn:change-saga:test:component:reader").CurrentRevision.Code[0].Reference
	selected := inspectorTestBoard(t, root, "selected", ref, nil)
	unrelated := inspectorTestBoard(t, root, "unrelated", ref, nil)
	commitServerDocumentation(t, root)
	request := TechnicalInspectorRequest("/api/whiteboard-element", TechnicalInspectorArgs{Board: "selected", ContentDigest: whiteboardContentDigest(*selected), Element: "owner"})
	first := captureInspectorTest(t, root)
	p := first.Producer()
	var projections int
	tmpl := serverTemplate(t)
	original := tmpl.Lookup("annotation-affordance").Tree.Root.String()
	tmpl = template.Must(tmpl.Funcs(template.FuncMap{"inspectorProjection": func() string { projections++; return "" }}).Parse(`{{define "annotation-affordance"}}{{inspectorProjection}}` + original + `{{end}}`))
	p.Template = tmpl
	storeRoot := t.TempDir()
	owner := fragmentcache.CacheOwner{SagaRoot: root}
	store, err := fragmentcache.Open(storeRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	prep := SurfacePreparer{Producer: p, Store: store}
	spec, err := prep.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	ready, err := prep.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	contextKey, err := surfaceContext("inspectors").Key()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = prep.EnsurePersist(context.Background(), contextKey, ready); err != nil {
		t.Fatal(err)
	}
	if projections != 1 {
		t.Fatalf("native projection count %d", projections)
	}
	// Change a real different board and a real unrelated definition, advancing
	// original Git. Selected content/digest/panel inputs remain identical.
	unrelated.Document.Elements[0].Label = "Other changed"
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "unrelated", "", "", "Other", unrelated.Document); err != nil {
		t.Fatal(err)
	}
	if _, err := requirements.WriteTechnical(root, "test", "component", "unrelated", "r1", nil, requirements.TechnicalDefinition{Name: "Unrelated", Explanation: "Independent metadata.", Code: []requirements.Evidence{{Reference: ref}}}, true); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	second := captureInspectorTest(t, root)
	p.Dataset = second
	reopened, err := fragmentcache.Open(storeRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	prep = SurfacePreparer{Producer: p, Store: reopened}
	again, err := prep.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	if again.InputFingerprint != spec.InputFingerprint {
		t.Fatal("unrelated authored edit invalidated selected inspector")
	}
	hit, err := prep.PrepareSurface(context.Background(), again)
	if err != nil {
		t.Fatal(err)
	}
	if projections != 1 || !bytes.Equal(hit.Body, ready.Body) || !reflect.DeepEqual(hit.Dependencies, ready.Dependencies) || !reflect.DeepEqual(hit.Headers, ready.Headers) {
		t.Fatal("reopened normal hit rendered or lost metadata/dependencies")
	}
	// An actual same-board change requires the new digest and panel links.
	selected.Document.Elements[0].Note = "Changed note on this same board"
	updated, err := requirements.PublishWhiteboard(context.Background(), root, "test", "selected", "", "", "Selected", selected.Document)
	if err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	staleStatus := 0
	err = ReadSelectedSnapshot(context.Background(), technicalPreparedSelection(root), func(ctx context.Context, s SelectedSnapshot) error {
		_, err := CaptureSelectedTechnicalInspector(ctx, s, request)
		var selected *selectionError
		if !errors.As(err, &selected) {
			return fmt.Errorf("stale request: %v", err)
		}
		staleStatus = selected.status
		return nil
	})
	if err != nil || staleStatus != 409 {
		t.Fatalf("old digest substituted: %d %v", staleStatus, err)
	}
	changedRequest := TechnicalInspectorRequest("/api/whiteboard-element", TechnicalInspectorArgs{Board: "selected", ContentDigest: whiteboardContentDigest(*updated), Element: "owner"})
	third := captureInspectorTest(t, root)
	changed, err := third.Producer().DescribeSurface(context.Background(), CapturedViewContext{}, changedRequest)
	if err != nil {
		t.Fatal(err)
	}
	if changed.InputFingerprint == spec.InputFingerprint {
		t.Fatal("same-board digest omitted from key")
	}
	changedBody, err := third.Producer().RenderSurface(context.Background(), changed)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(changedBody.Body, ready.Body) || !bytes.Contains(changedBody.Body, []byte(url.QueryEscape(whiteboardContentDigest(*updated)))) {
		t.Fatal("same-board contextual panel link did not change")
	}
	_ = repo
}

func TestPreparedTechnicalInspectorMissingPinAndCancellation(t *testing.T) {
	root, _ := technicalFixture(t)
	commitServerDocumentation(t, root)
	err := ReadSelectedSnapshot(context.Background(), technicalPreparedSelection(root), func(ctx context.Context, s SelectedSnapshot) error {
		for _, test := range []struct {
			request SurfaceRequest
			status  int
		}{
			{TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: "urn:change-saga:test:component:reader", ContentDigest: "sha256:" + strings.Repeat("f", 64)}), 404},
			{TechnicalInspectorRequest("/api/diagram-annotation", TechnicalInspectorArgs{Target: "urn:change-saga:test:component:reader", ContentDigest: "sha256:" + strings.Repeat("f", 64), Panel: "code"}), 404},
			{TechnicalUsagesRequest("urn:change-saga:other:component:reader"), 400},
			{TechnicalUsagesRequest("urn:change-saga:test:component:missing"), 404},
		} {
			spec, err := CaptureSelectedTechnicalInspector(ctx, s, test.request)
			var se *selectionError
			if !errors.As(err, &se) || se.status != test.status || spec.InputFingerprint != "" {
				return fmt.Errorf("invalid selection got spec=%+v error=%v", spec, err)
			}
		}
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := CaptureSelectedTechnicalInspector(canceled, s, TechnicalUsagesRequest("urn:change-saga:test:component:reader")); !errors.Is(err, context.Canceled) {
			return fmt.Errorf("cancellation: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPreparedTechnicalUsagePreservesNativeBoundsAndDiagnostics(t *testing.T) {
	inv := requirements.Inventory{}
	page := inventoryview.UsePage{Total: inventoryview.MaxLimit, DepthCut: true, CycleCut: true, Truncated: true}
	var labels []technicalUsageLabels
	for n := 0; n < inventoryview.MaxLimit; n++ {
		page.Uses = append(page.Uses, inventoryview.Use{Role: inventoryview.RoleImplementationItem, Item: saga.ItemTarget("test", "usage", fmt.Sprintf("use-%d", n)), ItemID: fmt.Sprint(n), Status: "current", Path: []saga.DocumentationLink{{Target: "urn:change-saga:test:component:reader"}}})
		labels = append(labels, technicalUsageLabels{Deck: "Saved deck", Slide: "Saved slide"})
	}
	v := makeTechnicalUsagesView("urn:change-saga:test:component:reader", inv, page, labels)
	if len(v.Usages) != maxTechnicalUsages || v.Truncated != 300 || v.Items != 500 || !v.DepthCut || !v.Incomplete {
		t.Fatalf("native bounds/diagnostics altered: %+v", v)
	}
	var body bytes.Buffer
	if err := serverTemplate(t).ExecuteTemplate(&body, "technical-usages", v); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"300 more uses", "lower bounds", "Owners further up", "data-technical-usage="} {
		if !strings.Contains(body.String(), expected) {
			t.Fatalf("usage diagnostics omitted %s", expected)
		}
	}
}
