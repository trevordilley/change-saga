package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/testfixture"
)

func pinnedInventoryFixture(t *testing.T, mismatch bool) (string, string, *saga.Saga, requirements.InventoryCapture, saga.DocumentationLink) {
	t.Helper()
	root, repo := termSaga(t)
	if _, err := testfixture.WriteERDWhiteboardFixture(context.Background(), root, repo); err != nil {
		t.Fatal(err)
	}
	capture, err := requirements.CaptureInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	var pin saga.DocumentationLink
	for _, record := range capture.Inventory.Records {
		if record.CurrentRevision != nil && record.CurrentRevision.Diagram != nil {
			pin = saga.DocumentationLink{Target: record.Target, Revision: requirements.ContentPin(record.Target, record.CurrentRevision.ID)}
			if mismatch {
				dir := filepath.Join(root, filepath.FromSlash(requirements.TechnicalPath(record.Kind, record.Identity.ID)))
				current, err := currentrecord.Read(dir)
				if err != nil {
					t.Fatal(err)
				}
				var revision requirements.TechnicalRevision
				if err := currentrecord.Project(current.Content, &revision); err != nil {
					t.Fatal(err)
				}
				revision.Diagram.Elements[0].Label = "Changed source"
				current.Content, err = currentrecord.Content(revision)
				if err != nil {
					t.Fatal(err)
				}
				data, err := json.Marshal(current)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, currentrecord.Name), data, 0600); err != nil {
					t.Fatal(err)
				}
				capture, err = requirements.CaptureInventory(root, "test")
				if err != nil {
					t.Fatal("raw capture performed native rendering", err)
				}
				updated := capture.Inventory.Find(record.Target)
				pin.Revision = requirements.ContentPin(pin.Target, updated.CurrentRevision.ID)
			}
			break
		}
	}
	if pin.Target == "" {
		t.Fatal("fixture has no structured ERD")
	}
	if mismatch {
		if _, err := requirements.LoadInventory(root, "test"); err == nil {
			t.Fatal("native loader admitted mismatched structured visual")
		}
	}
	commitServerDocumentation(t, root)
	doc, v, err := saga.LoadNarrative(root)
	if err != nil || !v.Valid {
		t.Fatalf("native fixture: %v %+v", err, v)
	}
	return root, repo, doc, capture, pin
}
func requirePinnedVisualDependencies(t *testing.T, reads []SurfaceRequest, visuals []requirements.InventoryVisualInputs) {
	t.Helper()
	for _, visual := range visuals {
		wanted, _ := InventoryVisualRequest(visual).canonical()
		found := false
		for _, read := range reads {
			key, _ := read.canonical()
			found = found || string(key) == string(wanted)
		}
		if !found {
			t.Fatalf("consumed native visual check missing: %s %s", visual.Target, visual.Revision)
		}
	}
}
func TestPinnedInventoryDirectMismatchIsRawUntilPostKeyPreparation(t *testing.T) {
	root, repo, doc, captured, pin := pinnedInventoryFixture(t, true)
	producer := PinnedCodeSurfaceProducer{Document: doc, SourceRoot: repo, Template: template.Must(template.New("no-projection").Parse("code projection must not run"))}
	request := PinnedCodeSurfaceRequest("/api/diagram-annotation", PinnedCodeArgs{Target: pin.Target, ContentDigest: pin.Revision, Panel: "code"})
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	preparer := SurfacePreparer{Producer: producer, Store: store}
	spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal("direct Describe eagerly rendered inventory", err)
	}
	owned := spec.OwnedInputs.(PinnedCodeSurfaceInputs)
	if spec.InputFingerprint == "" || len(owned.InventoryVisuals) != len(captured.Visuals) {
		t.Fatal("direct pinned capture dropped paired checks")
	}
	reads, err := producer.DiscoverReadDependencies(context.Background(), spec, nil)
	if err != nil {
		t.Fatal(err)
	}
	requirePinnedVisualDependencies(t, reads, captured.Visuals)
	var catalog []SurfaceRequest
	if err := producer.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(surface CatalogSurface) error {
		catalog = append(catalog, surface.Request)
		if surface.Request.Kind == SurfaceAsset && surface.Asset == nil {
			return fmt.Errorf("visual check catalog lost asset metadata")
		}
		return nil
	}); err != nil {
		t.Fatal("direct catalog eagerly rendered inventory", err)
	}
	requirePinnedVisualDependencies(t, catalog, captured.Visuals)
	ready, err := preparer.PrepareSurface(context.Background(), spec)
	if err == nil || !strings.Contains(err.Error(), "does not match") || ready.Completion != SurfaceFailed || ready.descriptor != nil {
		t.Fatalf("mismatch did not fail native post-key check: %v %+v", err, ready)
	}
	key, err := surfaceContext("raw-pinned-mismatch").Key()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := preparer.EnsurePersist(context.Background(), key, ready); !errors.Is(err, ErrSurfaceNotCompleted) {
		t.Fatal("failed native visual persisted", err)
	}
	assertSurfaceUnpublished(t, preparer, spec)
	// Reject an attempted metadata-only shortcut through the paired seam.
	naked := captured
	naked.Visuals = nil
	producer.inventory = &naked
	if _, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request); err == nil || !strings.Contains(err.Error(), "omitted native visual check") {
		t.Fatal("metadata-only borrowed capture dropped native validation", err)
	}
	// Paths that never load inventory must not acquire unrelated failed checks.
	producer.inventory = &captured
	producer.Template = serverTemplate(t)
	reference := PinnedCodeSurfaceRequest("/api/reference-code", PinnedCodeArgs{Target: "urn:change-saga:test:term:testtaker"})
	referenceSpec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, reference)
	if err != nil {
		t.Fatal(err)
	}
	if len(referenceSpec.OwnedInputs.(PinnedCodeSurfaceInputs).InventoryVisuals) != 0 {
		t.Fatal("reference-code acquired unrelated inventory checks")
	}
	if _, err := (SurfacePreparer{Producer: producer}).PrepareSurface(context.Background(), referenceSpec); err != nil {
		t.Fatal(err)
	}
	fixture, taskDoc, _ := pinnedTaskFixture(t)
	taskProducer := PinnedCodeSurfaceProducer{Document: taskDoc, SourceRoot: fixture.repo, Template: serverTemplate(t), inventory: &captured}
	taskSpec, err := taskProducer.DescribeSurface(context.Background(), CapturedViewContext{}, PinnedCodeSurfaceRequest("/api/task-code", PinnedCodeArgs{Plan: "pins", Task: "read"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(taskSpec.OwnedInputs.(PinnedCodeSurfaceInputs).InventoryVisuals) != 0 {
		t.Fatal("task-code acquired unrelated inventory checks")
	}
	if _, err := (SurfacePreparer{Producer: taskProducer}).PrepareSurface(context.Background(), taskSpec); err != nil {
		t.Fatal(err)
	}
}

type legacyPinnedContractInputs struct{ values []fragmentcache.InputValue }

func (i legacyPinnedContractInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	return i.values, nil
}

func TestPinnedInventoryVersionedNoStoreAndNormalReopenedHit(t *testing.T) {
	root, repo, doc, captured, pin := pinnedInventoryFixture(t, false)
	request := PinnedCodeSurfaceRequest("/api/diagram-annotation", PinnedCodeArgs{Target: pin.Target, ContentDigest: pin.Revision, Panel: "code"})
	native := httptest.NewRecorder()
	newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)}).ServeHTTP(native, httptest.NewRequest("GET", inspectorHref(request), nil))
	if native.Code != 200 || native.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("native fixture response", native.Code, native.Header())
	}
	projections := 0
	tmpl := serverTemplate(t)
	tree := tmpl.Lookup("diagram-annotation-code").Tree.Root.String()
	tmpl = template.Must(tmpl.Funcs(template.FuncMap{"pinnedProjection": func() string { projections++; return "" }}).Parse(`{{define "diagram-annotation-code"}}{{pinnedProjection}}` + tree + `{{end}}`))
	producer := PinnedCodeSurfaceProducer{Document: doc, SourceRoot: repo, Template: tmpl}
	storeRoot := t.TempDir()
	owner := fragmentcache.CacheOwner{SagaRoot: root}
	store, err := fragmentcache.Open(storeRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	prep := SurfacePreparer{Producer: producer, Store: store}
	spec, err := prep.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	values, err := spec.OwnedInputs.canonicalSurfaceInputs()
	if err != nil {
		t.Fatal(err)
	}
	// "pinned-code" is the exact pre-correction fixed DTO and request. The old
	// renderer had no pinned response-contract version and published Headers:nil.
	// Publish a real old descriptor/object/entry, and prove the corrected lookup
	// misses it before producing a no-store descriptor under the new renderer.
	if len(values) != 2 || values[0].Name != "pinned-code" {
		t.Fatal("expected legacy payload plus paired visual input")
	}
	legacy, err := NewSurfaceSpec(request, legacyPinnedContractInputs{values: values[:1]}, narrativeRenderer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	key, err := surfaceContext("pinned-no-store-version").Key()
	if err != nil {
		t.Fatal(err)
	}
	old := fragmentcache.Descriptor{Version: fragmentcache.IdentityVersion, Input: legacy.InputFingerprint, Surface: legacy.Surface, Renderer: legacy.Renderer, ContentType: native.Header().Get("Content-Type"), Output: fragmentcache.DigestOutput(native.Body.Bytes()), Dependencies: []fragmentcache.OutputDigest{}}
	if err := store.PublishContext(context.Background(), key, old, native.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	oldHit, found := store.Lookup(legacy.InputFingerprint, legacy.Surface, legacy.Renderer)
	if !found || len(oldHit.Descriptor.Headers) != 0 {
		t.Fatal("genuine old headerless entry was not seeded")
	}
	if spec.InputFingerprint == legacy.InputFingerprint || spec.Renderer == legacy.Renderer {
		t.Fatal("corrected pinned contract aliases legacy headerless key")
	}
	if _, found := store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); found {
		t.Fatal("corrected key hit old headerless descriptor")
	}
	ready, err := prep.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if projections != 1 {
		t.Fatal("corrected contract did not miss old descriptor and project once", projections)
	}
	assertParity := func(result PrepareResult) {
		t.Helper()
		headers := http.Header{}
		headers.Set("Content-Type", result.MediaType)
		for _, h := range result.Headers {
			headers.Add(string(h.Name), h.Value)
		}
		if result.Status != native.Code || !bytes.Equal(result.Body, native.Body.Bytes()) || !reflect.DeepEqual(headers, native.Header()) {
			t.Fatalf("native metadata/body parity: %d %v", result.Status, headers)
		}
	}
	assertParity(ready)
	if ready.descriptor == nil || !reflect.DeepEqual(ready.descriptor.Headers, ready.Headers) {
		t.Fatal("completed descriptor lost finite no-store")
	}
	requirePinnedVisualDependencies(t, ready.Dependencies, captured.Visuals)
	if len(ready.preparedInputs) != len(captured.Visuals) {
		t.Fatal("post-key checks bypassed normal child preparation")
	}
	if _, err = prep.EnsurePersist(context.Background(), key, ready); err != nil {
		t.Fatal(err)
	}
	reopened, err := fragmentcache.Open(storeRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, visual := range captured.Visuals {
		asset := pinnedInventoryAsset(visual)
		child, err := NewSurfaceSpec(asset.Request, asset.Inputs, assetRenderer(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := reopened.Lookup(child.InputFingerprint, child.Surface, child.Renderer); !ok {
			t.Fatal("owned native visual check did not persist through common store")
		}
	}
	producer.Template = template.Must(template.New("no-code-projection").Parse("must hit"))
	prep = SurfacePreparer{Producer: producer, Store: reopened}
	again, err := prep.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	hit, err := prep.PrepareSurface(context.Background(), again)
	if err != nil {
		t.Fatal(err)
	}
	assertParity(hit)
	requirePinnedVisualDependencies(t, hit.Dependencies, captured.Visuals)
	if projections != 1 || len(hit.preparedInputs) != 0 {
		t.Fatal("normal parent hit reran native projection")
	}
	// The optional borrowed seam must preserve the exact common key and checks.
	producer.inventory = &captured
	paired, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	if paired.InputFingerprint != spec.InputFingerprint {
		t.Fatal("paired capture changed common pinned identity")
	}
}

func TestPinnedInventoryInspectorPairRetainsPostKeyValidation(t *testing.T) {
	root, _, _, _, pin := pinnedInventoryFixture(t, true)
	var direct, code, full SurfaceSpec
	err := ReadSelectedSnapshot(context.Background(), technicalPreparedSelection(root), func(ctx context.Context, selected SelectedSnapshot) error {
		doc, v, err := saga.LoadNarrative(selected.SagaRoot)
		if err != nil || !v.Valid {
			return fmt.Errorf("selected native narrative: %v", err)
		}
		request := PinnedCodeSurfaceRequest("/api/diagram-annotation", PinnedCodeArgs{Target: pin.Target, ContentDigest: pin.Revision, Panel: "code"})
		direct, err = (PinnedCodeSurfaceProducer{Document: doc, SourceRoot: selected.SourceRoot}).DescribeSurface(ctx, selected.View, request)
		if err != nil {
			return err
		}
		code, err = CaptureSelectedTechnicalInspector(ctx, selected, request)
		if err != nil {
			return err
		}
		full, err = CaptureSelectedTechnicalInspector(ctx, selected, TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: pin.Target, ContentDigest: pin.Revision}))
		return err
	})
	if err != nil {
		t.Fatal("paired capture eagerly rendered", err)
	}
	if direct.InputFingerprint != code.InputFingerprint || direct.Renderer != code.Renderer {
		t.Fatal("inspector pair duplicated the common code key")
	}
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	producer := TechnicalInspectorSurfaceProducer{Template: serverTemplate(t)}
	for _, spec := range []SurfaceSpec{code, full} {
		ready, err := (SurfacePreparer{Producer: producer, Store: store}).PrepareSurface(context.Background(), spec)
		if err == nil || !strings.Contains(err.Error(), "does not match") || ready.Completion != SurfaceFailed || ready.descriptor != nil {
			t.Fatalf("inspector dropped paired validation: %v", err)
		}
		assertSurfaceUnpublished(t, SurfacePreparer{Producer: producer, Store: store}, spec)
	}
}
