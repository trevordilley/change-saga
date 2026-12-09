package server

import (
	"bytes"
	"context"
	"encoding/json"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/testfixture"
)

func TestPreparedTechnicalInspectorDefinitionsReuseAcrossUnrelatedRecords(t *testing.T) {
	root, _ := technicalFixture(t)
	commitServerDocumentation(t, root)
	pin := currentServerPin(t, root, "urn:change-saga:test:component:reader")
	requests := []SurfaceRequest{
		TechnicalInspectorRequest("/api/diagram-annotation", TechnicalInspectorArgs{Target: "urn:change-saga:test:component:reader", ContentDigest: pin}),
		TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: "urn:change-saga:test:component:reader", ContentDigest: pin}),
		TechnicalUsagesRequest("urn:change-saga:test:component:reader"),
	}
	dataset := captureInspectorTest(t, root)
	p := dataset.Producer()
	projections := 0
	tmpl := serverTemplate(t).Funcs(template.FuncMap{"countInspectorProjection": func() string { projections++; return "" }})
	for _, name := range []string{"annotation-affordance", "documentation", "technical-usages"} {
		original := tmpl.Lookup(name).Tree.Root.String()
		tmpl = template.Must(tmpl.Parse(`{{define "` + name + `"}}{{countInspectorProjection}}` + original + `{{end}}`))
	}
	p.Template = tmpl
	storeRoot := t.TempDir()
	owner := fragmentcache.CacheOwner{SagaRoot: root}
	store, err := fragmentcache.Open(storeRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	preparer := SurfacePreparer{Producer: p, Store: store}
	contextKey, err := surfaceContext("definition-inspectors").Key()
	if err != nil {
		t.Fatal(err)
	}
	var specs []SurfaceSpec
	var ready []PrepareResult
	for _, request := range requests {
		spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
		if err != nil {
			t.Fatal(err)
		}
		result, err := preparer.PrepareSurface(context.Background(), spec)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = preparer.EnsurePersist(context.Background(), contextKey, result); err != nil {
			t.Fatal(err)
		}
		specs = append(specs, spec)
		ready = append(ready, result)
	}
	if projections != len(requests) {
		t.Fatal("native partial projection instrumentation failed", projections)
	}
	inv, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := requirements.WriteTechnical(root, "test", "component", "other", "r1", nil, requirements.TechnicalDefinition{Name: "Other", Explanation: "A real unrelated record edit.", Code: inv.Find("urn:change-saga:test:component:reader").CurrentRevision.Code}, true); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	dataset = captureInspectorTest(t, root)
	p.Dataset = dataset
	reopened, err := fragmentcache.Open(storeRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	preparer = SurfacePreparer{Producer: p, Store: reopened}
	for i, request := range requests {
		spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
		if err != nil {
			t.Fatal(err)
		}
		if spec.InputFingerprint != specs[i].InputFingerprint {
			t.Fatalf("unrelated record invalidated %s", inspectorHref(request))
		}
		hit, err := preparer.PrepareSurface(context.Background(), spec)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(hit.Body, ready[i].Body) {
			t.Fatal("reopened output changed")
		}
	}
	if projections != len(requests) {
		t.Fatal("reopened inspector hit projected again", projections)
	}
}

func TestPreparedTechnicalInspectorDefersEveryNativeVisualCheck(t *testing.T) {
	root, repo := termSaga(t)
	if _, err := testfixture.WriteERDWhiteboardFixture(context.Background(), root, repo); err != nil {
		t.Fatal(err)
	}
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	var target, dir string
	for _, record := range inventory.Records {
		if record.CurrentRevision != nil && record.CurrentRevision.Diagram != nil {
			target = record.Target
			dir = filepath.Join(root, filepath.FromSlash(requirements.TechnicalPath(record.Kind, record.Identity.ID)))
			break
		}
	}
	if target == "" {
		t.Fatal("fixture has no native structured visual")
	}
	// A malformed authored visual/source pairing is intentionally inadmissible to
	// LoadInventory. Capture must own the raw pair first and defer that same native
	// render consistency rejection until asset preparation after fingerprinting.
	current, err := currentrecord.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	var definition requirements.TechnicalRevision
	if err := currentrecord.Project(current.Content, &definition); err != nil {
		t.Fatal(err)
	}
	definition.Diagram.Elements[0].Label = "Changed source"
	current.Content, err = currentrecord.Content(definition)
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
	if _, err := requirements.LoadInventory(root, "test"); err == nil {
		t.Fatal("native consistency fixture was unexpectedly admitted")
	}
	commitServerDocumentation(t, root)
	var spec SurfaceSpec
	var captured requirements.InventoryCapture
	err = ReadSelectedSnapshot(context.Background(), technicalPreparedSelection(root), func(ctx context.Context, s SelectedSnapshot) error {
		var err error
		captured, err = requirements.CaptureInventory(s.SagaRoot, "test", s.View.SagaGitSource)
		if err != nil {
			return err
		}
		// A usage partial has no dependency on the changed drawing's labels; it
		// still carries every native validation dependency consumed by inventory.
		spec, err = CaptureSelectedTechnicalInspector(ctx, s, TechnicalUsagesRequest(target))
		return err
	})
	if err != nil {
		t.Fatal("capture rendered a deferred visual before key", err)
	}
	if spec.InputFingerprint == "" {
		t.Fatal("raw inspector had no key")
	}
	var selectedVisual *requirements.InventoryVisualInputs
	for i := range captured.Visuals {
		if captured.Visuals[i].Target == target {
			selectedVisual = &captured.Visuals[i]
			break
		}
	}
	if selectedVisual == nil {
		t.Fatal("changed visual check was dropped")
	}
	wanted := InventoryVisualRequest(*selectedVisual)
	wantKey, _ := wanted.canonical()
	found := false
	for _, dep := range spec.Dependencies {
		key, _ := dep.canonical()
		found = found || string(key) == string(wantKey)
	}
	if !found {
		t.Fatal("deferred consumed visual omitted from inspector closure")
	}
	inputs := AssetSurfaceInputs{MediaType: selectedVisual.Visual.MediaType, Class: AssetActive, Provenance: AssetInventoryVisual, Source: AssetSourceIdentity{Digest: selectedVisual.Visual.Digest, Path: selectedVisual.Visual.Path}, InventoryVisual: selectedVisual}
	assetSpec, err := NewSurfaceSpec(wanted, inputs, assetRenderer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := (SurfacePreparer{Producer: AssetSurfaceProducer{}}).PrepareSurface(context.Background(), assetSpec)
	if err == nil || result.Completion != SurfaceFailed || result.descriptor != nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatal("deferred native visual mismatch became a completed descriptor", err)
	}
}
