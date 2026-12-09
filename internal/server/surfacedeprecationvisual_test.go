package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestPreparedDeprecationRetainsDeferredVisualsAndActualAssetOwner(t *testing.T) {
	root, repo, head := historyChecksFixture(t)
	target := "urn:change-saga:test:whiteboard:checks"
	request := DeprecationReadRequest(DeprecationReadArgs{Target: target, Children: true, Compact: true})
	capture := func(head string) (*DeprecationReadDataset, SurfaceSpec, error) {
		var d *DeprecationReadDataset
		var spec SurfaceSpec
		e := ReadSelectedSnapshot(context.Background(), deprecationSelection(root, head), func(ctx context.Context, s SelectedSnapshot) error {
			var e error
			d, e = CaptureSelectedDeprecationReads(ctx, s, mustSelectedDocument(t, s.SagaRoot), []DeprecationReadArgs{request.CanonicalArgs.(DeprecationReadArgs)})
			if e != nil {
				return e
			}
			spec, e = d.DescribeSurface(ctx, s.View, request)
			return e
		})
		return d, spec, e
	}
	d, spec, e := capture(head)
	if e != nil {
		t.Fatal(e)
	}
	checks, e := d.ExpectedInventoryVisualInputs()
	if e != nil || len(checks) != 1 {
		t.Fatal("consumed native inventory checks lost", e, len(checks))
	}
	p := SurfacePreparer{Producer: d}
	ready, e := p.PrepareSurface(context.Background(), spec)
	if e != nil {
		t.Fatal(e)
	}
	native := nativeDeprecationResponse(t, &app{root: root, sourceDir: repo, template: serverTemplate(t)}, request.CanonicalArgs.(DeprecationReadArgs))
	assertNativeDeprecationResponse(t, ready.SurfaceResponse, native)
	inventory := &AssetInventory{}
	for _, check := range checks {
		check := check
		inventory.Assets = append(inventory.Assets, CapturedAsset{Request: InventoryVisualRequest(check), Inputs: AssetSurfaceInputs{MediaType: check.Visual.MediaType, Class: AssetActive, Provenance: AssetInventoryVisual, Source: AssetSourceIdentity{Digest: check.Visual.Digest, Path: check.Visual.Path}, InventoryVisual: &check}})
	}
	assets := SurfacePreparer{Producer: AssetSurfaceProducer{Inventory: inventory}}
	for _, peer := range ready.Dependencies {
		if peer.Kind != SurfaceAsset {
			t.Fatal("unexpected peer", peer.Kind)
		}
		owned, e := assets.DescribeSurface(context.Background(), CapturedViewContext{}, peer)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = assets.PrepareSurface(context.Background(), owned); e != nil {
			t.Fatal(e)
		}
	}
	if len(ready.Dependencies) != 1 {
		t.Fatal("exact consumed visual dependency missing")
	}
	// Only native saved visual/source validation is deferred; capture must never
	// turn a mismatching structured SVG into an 'unresolved' health success.
	editHistoryCheckDiagram(t, root, "Changed without updating saved visual")
	bad := commitServerDocumentation(t, root)
	broken, brokenSpec, e := capture(bad)
	if e != nil {
		t.Fatalf("capture rendered SVG before key: %v", e)
	}
	if brokenSpec.InputFingerprint == spec.InputFingerprint {
		t.Fatal("consumed visual/source did not invalidate key")
	}
	failed, e := (SurfacePreparer{Producer: broken}).PrepareSurface(context.Background(), brokenSpec)
	if e == nil || failed.descriptor != nil {
		t.Fatal("visual mismatch published descriptor", e)
	}
	// Expected inputs are rehashed before hits, including a changed owned visual.
	altered := spec
	i := altered.OwnedInputs.(deprecationReadInputs)
	i.Visuals[0].Bytes = append([]byte{}, i.Visuals[0].Bytes...)
	i.Visuals[0].Bytes = append(i.Visuals[0].Bytes, ' ')
	altered.OwnedInputs = i
	if got, e := p.PrepareSurface(context.Background(), altered); e == nil || got.descriptor != nil {
		t.Fatal("borrowed visual mutation bypassed expected-input rehash", e)
	}
}

func TestPreparedDeprecationCurrentGapAndRequiredSavedPin(t *testing.T) {
	root, repo, head, target := deprecationReadFixture(t)
	digest := currentServerBoardPin(t, root, "systems")
	// A current optional CURRENT gap retains annotations without child roll-up. A saved
	// selection also refuses this malformed current record, as native does.
	writeServerFile(t, serverBoardCurrentPath(root, "systems"), `{}`)
	next := commitServerDocumentation(t, root)
	selections := []DeprecationReadArgs{{Target: target, Children: true, Compact: true}, {Target: "urn:change-saga:test:whiteboard:missing", Children: true, Compact: true}}
	var dataset *DeprecationReadDataset
	selection := deprecationSelection(root, next)
	selection.SourceRevision = head
	e := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		doc := mustSelectedDocument(t, s.SagaRoot)
		if missing, e := CaptureSelectedDeprecationReads(ctx, s, doc, []DeprecationReadArgs{{Target: target, Children: true, Compact: true, ContentDigest: digest}}); e == nil || missing != nil {
			return fmt.Errorf("malformed current record substituted for exact saved selection")
		}
		var e error
		dataset, e = CaptureSelectedDeprecationReads(ctx, s, doc, selections)
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	for _, a := range selections {
		if a.ContentDigest != "" {
			continue
		}
		spec, e := dataset.DescribeSurface(context.Background(), CapturedViewContext{}, DeprecationReadRequest(a))
		if e != nil {
			t.Fatal(e)
		}
		response, e := dataset.RenderSurface(context.Background(), spec)
		if e != nil {
			t.Fatal(e)
		}
		native := nativeDeprecationResponse(t, &app{root: root, sourceDir: repo, template: serverTemplate(t)}, a)
		assertNativeDeprecationResponse(t, response, native)
	}
	// Do not retain an implicit original source dependency after callback cleanup.
	if e = os.RemoveAll(repo); e != nil {
		t.Fatal(e)
	}
	for _, a := range selections {
		spec, e := dataset.DescribeSurface(context.Background(), CapturedViewContext{}, DeprecationReadRequest(a))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = dataset.RenderSurface(context.Background(), spec); e != nil {
			t.Fatal(e)
		}
	}
}

func TestPreparedDeprecationExpectedCheckConflictsRefuseAssembly(t *testing.T) {
	root, _, head := historyChecksFixture(t)
	var dataset *DeprecationReadDataset
	e := ReadSelectedSnapshot(context.Background(), deprecationSelection(root, head), func(ctx context.Context, s SelectedSnapshot) error {
		var e error
		dataset, e = CaptureSelectedDeprecationReads(ctx, s, mustSelectedDocument(t, s.SagaRoot), []DeprecationReadArgs{{Target: "urn:change-saga:test:whiteboard:checks", Children: true, Compact: true}})
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	visual, e := dataset.ExpectedInventoryVisualInputs()
	if e != nil || len(visual) != 1 {
		t.Fatal(e)
	}
	original := dataset.reads[0]
	var i deprecationReadInputs
	if e = json.Unmarshal(original.Raw, &i); e != nil {
		t.Fatal(e)
	}
	i.Visuals[0].Bytes = append(i.Visuals[0].Bytes, ' ')
	raw, e := json.Marshal(i)
	if e != nil {
		t.Fatal(e)
	}
	dataset.reads = append(dataset.reads, capturedDeprecationRead{Request: original.Request, Raw: raw})
	if _, e = dataset.ExpectedInventoryVisualInputs(); e == nil {
		t.Fatal("conflicting historical expectations silently chose a last writer")
	}
	if bytes.Equal(raw, original.Raw) {
		t.Fatal("test did not change expected facts")
	}
}

func TestPreparedDeprecationFullHealthDefersConsumedInventoryChecks(t *testing.T) {
	for _, kind := range []string{"technical", "appearance"} {
		t.Run(kind, func(t *testing.T) {
			root, _, _ := historyChecksFixture(t)
			target, element := "urn:change-saga:test:erd:jobs", ""
			if kind == "appearance" {
				target, element = "urn:change-saga:test:whiteboard:checks", "n"
			}
			targets := requirements.DeprecationTargets{Root: root, SagaID: "test"}
			pin, e := targets.Pin(target, element)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = requirements.AddDeprecation(root, "test", requirements.AddDeprecationInput{ID: "old-health", RevisionID: "r1", EventID: "active", DeprecationDefinition: requirements.DeprecationDefinition{Scope: "content", Reason: "Native health consumes inventory", Target: pin}}); e != nil {
				t.Fatal(e)
			}
			head := commitServerDocumentation(t, root)
			capture := func(head string) (*DeprecationReadDataset, SurfaceSpec, error) {
				var d *DeprecationReadDataset
				var spec SurfaceSpec
				e := ReadSelectedSnapshot(context.Background(), deprecationSelection(root, head), func(ctx context.Context, s SelectedSnapshot) error {
					var e error
					d, e = CaptureSelectedDeprecationReads(ctx, s, mustSelectedDocument(t, s.SagaRoot), []DeprecationReadArgs{{Deprecation: "old-health"}})
					if e != nil {
						return e
					}
					spec, e = d.DescribeSurface(ctx, s.View, DeprecationReadRequest(DeprecationReadArgs{Deprecation: "old-health"}))
					return e
				})
				return d, spec, e
			}
			d, spec, e := capture(head)
			if e != nil {
				t.Fatal(e)
			}
			checks, e := d.ExpectedInventoryVisualInputs()
			if e != nil || len(checks) != 1 {
				t.Fatalf("native %s health omitted consumed deferred inventory checks: %d %v", kind, len(checks), e)
			}
			if _, e := (SurfacePreparer{Producer: d}).PrepareSurface(context.Background(), spec); e != nil {
				t.Fatal(e)
			}
			editHistoryCheckDiagram(t, root, "Changed without refreshing rendered visual")
			bad := commitServerDocumentation(t, root)
			d, spec, e = capture(bad)
			if e != nil {
				t.Fatalf("full health rendered native SVG before fingerprint: %v", e)
			}
			failed, e := (SurfacePreparer{Producer: d}).PrepareSurface(context.Background(), spec)
			if e == nil || failed.descriptor != nil {
				t.Fatal("inconsistent full health published a descriptor", e)
			}
		})
	}
}

func TestPreparedDeprecationSavedCompositionOwnsExactNestedPins(t *testing.T) {
	root, repo, _ := historyChecksFixture(t)
	inventory, e := requirements.LoadInventory(root, "test")
	if e != nil {
		t.Fatal(e)
	}
	record := inventory.Find("urn:change-saga:test:erd:jobs")
	pin := saga.DocumentationLink{Target: record.Target, Revision: currentServerPin(t, root, record.Target)}
	board := diagram.Document{Version: 1, Width: 600, Height: 300, Elements: []diagram.Element{{ID: "frame", Kind: "frame", Label: "Saved jobs", Width: 400, Height: 200, Style: "normal", Source: &diagram.SourceReference{Target: pin.Target, Revision: pin.Revision}}}}
	if _, e = requirements.PublishWhiteboard(context.Background(), root, "test", "saved-jobs", "", "", "Saved jobs", board); e != nil {
		t.Fatal(e)
	}
	target := "urn:change-saga:test:whiteboard:saved-jobs"
	targets := requirements.DeprecationTargets{Root: root, SagaID: "test"}
	assertion, e := targets.Pin(target, "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = requirements.AddDeprecation(root, "test", requirements.AddDeprecationInput{ID: "saved-board", RevisionID: "r1", EventID: "active", DeprecationDefinition: requirements.DeprecationDefinition{Scope: "content", Reason: "Keep exact historical composition", Target: assertion}}); e != nil {
		t.Fatal(e)
	}
	digest := currentServerBoardPin(t, root, "saved-jobs")
	commitServerDocumentation(t, root)
	definition := record.CurrentRevision.TechnicalDefinition
	changed := *definition.Diagram
	changed.Elements = append([]diagram.Element{}, changed.Elements...)
	changed.Elements[0].Note = "New current source geometry note"
	definition.Diagram = &changed
	updated, e := requirements.WriteTechnicalRevision(context.Background(), root, "test", requirements.TechnicalWrite{Kind: requirements.KindERD, ID: "jobs", Definition: definition})
	if e != nil {
		t.Fatal(e)
	}
	board.Elements[0].Source.Revision = updated.ContentDigest
	if _, e = requirements.PublishWhiteboard(context.Background(), root, "test", "saved-jobs", "", "", "New jobs", board); e != nil {
		t.Fatal(e)
	}
	head := commitServerDocumentation(t, root)
	args := DeprecationReadArgs{Target: target, Children: true, Compact: true, ContentDigest: digest}
	expected := nativeDeprecationResponse(t, &app{root: root, sourceDir: repo, template: serverTemplate(t)}, args)
	var d *DeprecationReadDataset
	e = ReadSelectedSnapshot(context.Background(), deprecationSelection(root, head), func(ctx context.Context, s SelectedSnapshot) error {
		var e error
		d, e = CaptureSelectedDeprecationReads(ctx, s, mustSelectedDocument(t, s.SagaRoot), []DeprecationReadArgs{args})
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	spec, e := d.DescribeSurface(context.Background(), CapturedViewContext{}, DeprecationReadRequest(args))
	if e != nil {
		t.Fatal(e)
	}
	owned := spec.OwnedInputs.(deprecationReadInputs)
	oldSource := false
	for _, composition := range owned.Compositions {
		for _, source := range composition.Sources {
			if source.Reference.Target == pin.Target && source.Reference.Revision == pin.Revision {
				oldSource = true
			}
		}
	}
	if !oldSource {
		t.Fatal("selected old board followed current ERD pin")
	}
	checks, e := d.ExpectedInventoryVisualInputs()
	if e != nil {
		t.Fatal(e)
	}
	if len(checks) < 2 {
		t.Fatal("current and exact saved native visual checks were not retained")
	}
	if e = os.RemoveAll(repo); e != nil {
		t.Fatal(e)
	}
	response, e := d.RenderSurface(context.Background(), spec)
	if e != nil {
		t.Fatal(e)
	}
	assertNativeDeprecationResponse(t, response, expected)
	// Every declared expected read is prepared by the existing asset owner.
	assets := &AssetInventory{}
	for _, check := range checks {
		check := check
		assets.Assets = append(assets.Assets, CapturedAsset{Request: InventoryVisualRequest(check), Inputs: AssetSurfaceInputs{MediaType: check.Visual.MediaType, Class: AssetActive, Provenance: AssetInventoryVisual, Source: AssetSourceIdentity{Digest: check.Visual.Digest, Path: check.Visual.Path}, InventoryVisual: &check}})
	}
	peers, e := d.DiscoverReadDependencies(context.Background(), spec, response.Body)
	if e != nil {
		t.Fatal(e)
	}
	for _, peer := range peers {
		var p SurfaceProducer = d
		if peer.Kind == SurfaceAsset {
			p = AssetSurfaceProducer{Inventory: assets}
		}
		preparer := SurfacePreparer{Producer: p}
		spec, e := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, peer)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = preparer.PrepareSurface(context.Background(), spec); e != nil {
			t.Fatal(e)
		}
	}
}

func TestPreparedDeprecationOwnsActualLegacyCompositionPins(t *testing.T) {
	root, repo := directoryStructuredInventoryFixture(t)
	inventory, e := requirements.LoadInventory(root, "test")
	if e != nil {
		t.Fatal(e)
	}
	target := "urn:change-saga:test:whiteboard:legacy-source"
	erd := "urn:change-saga:test:erd:jobs"
	board := diagram.Document{Version: 1, Width: 600, Height: 300, Elements: []diagram.Element{{ID: "legacy-frame", Kind: "frame", Label: "Legacy jobs", Width: 400, Height: 200, Style: "normal", Source: &diagram.SourceReference{Target: erd, Revision: currentServerPin(t, root, erd)}}}}
	if _, e = requirements.PublishWhiteboard(context.Background(), root, "test", "legacy-source", "", "", "Legacy source", board); e != nil {
		t.Fatal(e)
	}
	targets := requirements.DeprecationTargets{Root: root, SagaID: "test"}
	pin, e := targets.Pin(target, "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = requirements.AddDeprecation(root, "test", requirements.AddDeprecationInput{ID: "legacy-board", RevisionID: "r1", EventID: "active", DeprecationDefinition: requirements.DeprecationDefinition{Scope: "content", Reason: "Retain the actual legacy source", Target: pin}}); e != nil {
		t.Fatal(e)
	}
	for _, record := range inventory.Records {
		legacyServerTestPackage(t, root, requirements.TechnicalPath(record.Kind, record.Identity.ID), "record", record.Target, requirements.TechnicalSchema(record.Kind, "-revision"), requirements.TechnicalSchema(record.Kind, "-event"), 5, "r1", "active")
	}
	current, e := requirements.LoadWhiteboard(root, "test", "legacy-source", "")
	if e != nil {
		t.Fatal(e)
	}
	type legacy requirements.WhiteboardRevision
	current.ID = "r1"
	current.CreatedAt = time.Date(2026, 8, 31, 19, 0, 0, 0, time.UTC)
	current.Parents = []string{}
	raw, e := json.Marshal(legacy(*current))
	if e != nil {
		t.Fatal(e)
	}
	directory := filepath.Join(root, requirements.WhiteboardDir, "legacy-source")
	writeServerFile(t, filepath.Join(directory, "revisions/r1.json"), string(raw))
	if e = os.Remove(filepath.Join(directory, "current.json")); e != nil {
		t.Fatal(e)
	}
	digest := currentServerBoardPin(t, root, "legacy-source")
	head := commitServerDocumentation(t, root)
	args := DeprecationReadArgs{Target: target, Children: true, Compact: true, ContentDigest: digest}
	native := nativeDeprecationResponse(t, &app{root: root, sourceDir: repo, template: serverTemplate(t)}, args)
	var dataset *DeprecationReadDataset
	e = ReadSelectedSnapshot(context.Background(), deprecationSelection(root, head), func(ctx context.Context, s SelectedSnapshot) error {
		var e error
		dataset, e = CaptureSelectedDeprecationReads(ctx, s, mustSelectedDocument(t, s.SagaRoot), []DeprecationReadArgs{args})
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	if e = os.RemoveAll(repo); e != nil {
		t.Fatal(e)
	}
	spec, e := dataset.DescribeSurface(context.Background(), CapturedViewContext{}, DeprecationReadRequest(args))
	if e != nil {
		t.Fatal(e)
	}
	response, e := dataset.RenderSurface(context.Background(), spec)
	if e != nil {
		t.Fatal(e)
	}
	assertNativeDeprecationResponse(t, response, native)
	inputs := spec.OwnedInputs.(deprecationReadInputs)
	if len(inputs.Compositions) == 0 || len(inputs.Visuals) == 0 {
		t.Fatal("legacy native composition/check closure was discarded")
	}
	for _, composition := range inputs.Compositions {
		if _, e := composition.Resolve(); e != nil {
			t.Fatal(e)
		}
	}
}

func TestPreparedDeprecationPreservesNativeUnresolvedAuthoredHealth(t *testing.T) {
	root, repo, _, _ := deprecationReadFixture(t)
	// The native metadata loader rejects authored inventory shape before any
	// visual closure is consumed. Its unresolved assertion health stays readable.
	writeServerFile(t, filepath.Join(root, requirements.InventoryDir, "unknown"), "authored invalid inventory entry")
	head := commitServerDocumentation(t, root)
	args := DeprecationReadArgs{Deprecation: "code"}
	expected := nativeDeprecationResponse(t, &app{root: root, sourceDir: repo, template: serverTemplate(t)}, args)
	if !bytes.Contains(expected.Body.Bytes(), []byte(`data-target-health="unresolved"`)) {
		t.Fatal("native fixture did not produce unresolved health")
	}
	var dataset *DeprecationReadDataset
	e := ReadSelectedSnapshot(context.Background(), deprecationSelection(root, head), func(ctx context.Context, s SelectedSnapshot) error {
		var e error
		dataset, e = CaptureSelectedDeprecationReads(ctx, s, mustSelectedDocument(t, s.SagaRoot), []DeprecationReadArgs{args})
		return e
	})
	if e != nil {
		t.Fatal("stable authored health became a failed selected read", e)
	}
	spec, e := dataset.DescribeSurface(context.Background(), CapturedViewContext{}, DeprecationReadRequest(args))
	if e != nil {
		t.Fatal(e)
	}
	inputs := spec.OwnedInputs.(deprecationReadInputs)
	if len(inputs.TargetReadFailures) == 0 || len(inputs.Visuals) != 0 {
		t.Fatal("native failure receipt was lost or replaced by fabricated metadata/checks")
	}
	if e = os.RemoveAll(repo); e != nil {
		t.Fatal(e)
	}
	ready, e := (SurfacePreparer{Producer: dataset}).PrepareSurface(context.Background(), spec)
	if e != nil {
		t.Fatal(e)
	}
	assertNativeDeprecationResponse(t, ready.SurfaceResponse, expected)
}
