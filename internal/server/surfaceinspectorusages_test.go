package server

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// The native target-only endpoint queries at most 500 uses and displays at most
// 200. It has no paging control. Preserve that reading contract: report the
// complete counts and explicit omitted-row diagnostic, never claim every row
// was emitted. This fixture publishes real admitted owners, not a synthetic
// UsePage whose totals and truncation flags were assigned by the test.
func TestPreparedTechnicalUsagesRealAuthoredOverflowMatchesNative(t *testing.T) {
	root, repo := technicalFixture(t)
	const target = "urn:change-saga:test:component:store"
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	record := inventory.Find(target)
	currentPin := saga.DocumentationLink{Target: target, Revision: requirements.ContentPin(target, record.CurrentRevision.ID)}
	var oldPin saga.DocumentationLink
	for _, pin := range inventory.Find("urn:change-saga:test:system:flags").CurrentRevision.Components {
		if pin.Target == target {
			oldPin = pin
		}
	}
	if oldPin.Target == "" || oldPin == currentPin || inventory.Pinned(oldPin) == nil {
		t.Fatal("fixture must retain an independently readable stale definition pin")
	}
	const authoredOwners = 201
	board := diagram.Document{Version: 1, Width: 2100, Height: 2100}
	for n := 0; n < authoredOwners; n++ {
		pin := currentPin
		if n == authoredOwners-1 {
			pin = oldPin
		}
		board.Elements = append(board.Elements, diagram.Element{ID: fmt.Sprintf("use-%03d", n), Kind: "node", Shape: "rect", Style: "normal", Label: fmt.Sprintf("Use %03d", n), X: float64(n%15) * 140, Y: float64(n/15) * 140, Width: 120, Height: 90, Documentation: &pin})
	}
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "usage-owners", "", "", "Declared usage owners", board); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	document, validation, err := saga.LoadNarrative(root)
	if err != nil || !validation.Valid {
		t.Fatalf("native authored fixture: %v %+v", err, validation)
	}
	inventory, err = requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	nativeView := indexTechnicalUsages(document, inventory).view(target)
	// The native system in technicalFixture contributes one additional use; one
	// board owner and that system pin stale content. Current counts describe all
	// queried owners, including those beyond the displayed 200-row window.
	if nativeView.Total != 202 || nativeView.Items != authoredOwners || nativeView.Current != 200 || len(nativeView.Usages) != 200 || nativeView.Truncated != 2 || nativeView.Incomplete || nativeView.DepthCut {
		t.Fatalf("native authored usage facts changed: %+v", nativeView)
	}
	request := TechnicalUsagesRequest(target)
	recorder := httptest.NewRecorder()
	newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)}).ServeHTTP(recorder, httptest.NewRequest("GET", inspectorHref(request), nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("native usage endpoint: %d %s", recorder.Code, recorder.Body.String())
	}
	expected := append([]byte{}, recorder.Body.Bytes()...)
	if rows := bytes.Count(expected, []byte("<li data-technical-usage=")); rows != 200 {
		t.Fatalf("native emitted %d usage rows, want its actual cap of 200", rows)
	}
	for _, fact := range []string{"201 slide Items use", "200 pin its current content directly", "202 declared uses in all", "2 more uses are not listed here."} {
		if !bytes.Contains(expected, []byte(fact)) {
			t.Fatalf("native explicit count/truncation missing %q", fact)
		}
	}
	if bytes.Contains(expected, []byte("lower bounds")) {
		t.Fatal("complete reverse query was incorrectly reported incomplete")
	}
	dataset := captureInspectorTest(t, root)
	var usageTargets []string
	if err := dataset.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(entry CatalogSurface) error {
		if entry.Request.LogicalPath != "/api/technical-usages" {
			return nil
		}
		args, ok := entry.Request.CanonicalArgs.(TechnicalInspectorArgs)
		if !ok || args != (TechnicalInspectorArgs{Target: args.Target}) || entry.Request.Kind != SurfaceTechnicalInspector || entry.Use != ReadSurfaceUtility {
			return fmt.Errorf("invented native usage window: %+v", entry.Request)
		}
		usageTargets = append(usageTargets, args.Target)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(usageTargets) != len(inventory.Records) {
		t.Fatalf("actual admitted target catalog: %v", usageTargets)
	}
	targetCount := 0
	for _, candidate := range usageTargets {
		if candidate == target {
			targetCount++
		}
	}
	if targetCount != 1 {
		t.Fatalf("wanted one target-only usage request, got %d", targetCount)
	}
	producer := dataset.Producer()
	storeRoot := t.TempDir()
	owner := fragmentcache.CacheOwner{SagaRoot: root}
	store, err := fragmentcache.Open(storeRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	preparer := SurfacePreparer{Producer: producer, Store: store}
	spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	captured := spec.OwnedInputs.(technicalInspectorInputs)
	if captured.Uses.Total != 202 || len(captured.Uses.Uses) != 202 || captured.Uses.Truncated || captured.Uses.CycleCut || captured.Uses.DepthCut {
		t.Fatalf("owned native query receipt lost facts: %+v", captured.Uses)
	}
	ready, err := preparer.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	assertParity := func(result PrepareResult) {
		t.Helper()
		headers := http.Header{}
		headers.Set("Content-Type", result.MediaType)
		for _, header := range result.Headers {
			headers.Add(string(header.Name), header.Value)
		}
		if result.Status != recorder.Code || !bytes.Equal(result.Body, expected) || !reflect.DeepEqual(headers, recorder.Header()) {
			t.Fatalf("native overflow byte/status/header parity: status %d/%d, headers %v/%v, bytes equal=%v", result.Status, recorder.Code, headers, recorder.Header(), bytes.Equal(result.Body, expected))
		}
	}
	assertParity(ready)
	key, err := surfaceContext("native-usage-overflow").Key()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = preparer.EnsurePersist(context.Background(), key, ready); err != nil {
		t.Fatal(err)
	}
	reopened, err := fragmentcache.Open(storeRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	// Reopened native hits retain the same bounded body and finite metadata.
	producer.Template = template.Must(template.New("no-native-projection").Parse("unusable on a miss"))
	hit, err := (SurfacePreparer{Producer: producer, Store: reopened}).PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	assertParity(hit)
	if strings.Contains(string(hit.Body), "next_cursor") || strings.Contains(string(hit.Body), "data-next-page") {
		t.Fatal("nonexistent continuation control was invented")
	}
}
