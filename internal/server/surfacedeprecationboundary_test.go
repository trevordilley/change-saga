package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
)

func TestPreparedDeprecationWholeCompositionKeyValidationAndReopen(t *testing.T) {
	for _, mode := range []string{"full-health", "children"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			root, repo, _ := historyChecksFixture(t)
			target := "urn:change-saga:test:whiteboard:checks"
			targets := requirements.DeprecationTargets{Root: root, SagaID: "test"}
			pin, err := targets.Pin(target, "n")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = requirements.AddDeprecation(root, "test", requirements.AddDeprecationInput{ID: "appearance", RevisionID: "r1", EventID: "active", DeprecationDefinition: requirements.DeprecationDefinition{Scope: "content", Reason: "Native whole composition is consumed", Target: pin}}); err != nil {
				t.Fatal(err)
			}
			head := commitServerDocumentation(t, root)
			args := DeprecationReadArgs{Deprecation: "appearance"}
			if mode == "children" {
				args = DeprecationReadArgs{Target: target, Children: true, Compact: true}
			}
			request := DeprecationReadRequest(args)
			var view CapturedViewContext
			capture := func(revision string) (*DeprecationReadDataset, SurfaceSpec) {
				t.Helper()
				var dataset *DeprecationReadDataset
				var spec SurfaceSpec
				err := ReadSelectedSnapshot(ctx, deprecationSelection(root, revision), func(ctx context.Context, s SelectedSnapshot) error {
					view = s.View
					var err error
					dataset, err = CaptureSelectedDeprecationReads(ctx, s, mustSelectedDocument(t, s.SagaRoot), []DeprecationReadArgs{args})
					if err != nil {
						return err
					}
					spec, err = dataset.DescribeSurface(ctx, s.View, request)
					return err
				})
				if err != nil {
					t.Fatal("raw capture rendered before key", err)
				}
				return dataset, spec
			}
			dataset, spec := capture(head)
			expected := nativeDeprecationResponse(t, &app{root: root, sourceDir: repo, template: serverTemplate(t)}, args)
			owned := spec.OwnedInputs.(deprecationReadInputs)
			if len(owned.Compositions) == 0 || owned.Compositions[0].Options.Title != "Checks" {
				t.Fatal("whole composition or native options omitted")
			}
			originalRaw, _ := json.Marshal(owned)
			var changed deprecationReadInputs
			if err = json.Unmarshal(originalRaw, &changed); err != nil {
				t.Fatal(err)
			}
			changed.Compositions[0].Document.Elements[0].Width++
			changedSpec, err := NewSurfaceSpec(request, changed, deprecationReadRenderer(), nil)
			if err != nil || changedSpec.InputFingerprint == spec.InputFingerprint {
				t.Fatal("consumed whole composition did not invalidate fingerprint", err)
			}
			changed.Compositions[0].Options.Title = "Different native title"
			optionSpec, err := NewSurfaceSpec(request, changed, deprecationReadRenderer(), nil)
			if err != nil || optionSpec.InputFingerprint == changedSpec.InputFingerprint {
				t.Fatal("native render options did not invalidate fingerprint", err)
			}
			storeRoot := t.TempDir()
			store, err := fragmentcache.Open(storeRoot, view.Owner)
			if err != nil {
				t.Fatal(err)
			}
			var renders atomic.Int32
			producer := deprecationCountingProducer{SurfaceProducer: dataset, renders: &renders}
			preparer := SurfacePreparer{Producer: producer, Cache: store, Store: store}
			ready, err := preparer.PrepareSurface(ctx, spec)
			if err != nil {
				t.Fatal(err)
			}
			assertNativeDeprecationResponse(t, ready.SurfaceResponse, expected)
			key, err := view.Snapshot.Key()
			if err != nil {
				t.Fatal(err)
			}
			if _, err = preparer.EnsurePersist(ctx, key, ready); err != nil {
				t.Fatal(err)
			}
			// A native whole-board overflow is independent of saved technical visuals.
			// Its raw closure is readable, but the deferred native render must refuse.
			directory := filepath.Join(root, requirements.WhiteboardDir, "checks")
			record, err := currentrecord.Read(directory)
			if err != nil {
				t.Fatal(err)
			}
			var board requirements.WhiteboardRevision
			if err = json.Unmarshal(record.Content, &board); err != nil {
				t.Fatal(err)
			}
			board.Document.Elements[0].Label = strings.Repeat("overflow ", 100)
			record.Content, err = currentrecord.Content(board)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(record)
			if err != nil {
				t.Fatal(err)
			}
			writeServerFile(t, filepath.Join(directory, currentrecord.Name), string(raw))
			broken, brokenSpec := capture(commitServerDocumentation(t, root))
			if brokenSpec.InputFingerprint == spec.InputFingerprint {
				t.Fatal("overflow closure retained successful fingerprint")
			}
			failed, err := (SurfacePreparer{Producer: broken, Cache: store, Store: store}).PrepareSurface(ctx, brokenSpec)
			if err == nil || !strings.Contains(err.Error(), "text overflow") || failed.descriptor != nil {
				t.Fatal("whole native render failure gained descriptor", err)
			}
			if _, err = preparer.EnsurePersist(ctx, key, failed); err == nil {
				t.Fatal("failed whole composition was publishable")
			}
			if err = os.RemoveAll(repo); err != nil {
				t.Fatal(err)
			}
			reopened, err := fragmentcache.Open(storeRoot, view.Owner)
			if err != nil {
				t.Fatal(err)
			}
			preparer.Cache, preparer.Store = reopened, reopened
			before := renders.Load()
			hit, err := preparer.PrepareSurface(ctx, spec)
			if err != nil {
				t.Fatal(err)
			}
			if renders.Load() != before || !reflect.DeepEqual(hit.Dependencies, ready.Dependencies) || len(hit.Dependencies) == 0 {
				t.Fatal("reopened hit rendered or lost actual read/check closure")
			}
			checks, err := dataset.ExpectedInventoryVisualInputs()
			if err != nil {
				t.Fatal(err)
			}
			assets := &AssetInventory{}
			for _, check := range checks {
				check := check
				assets.Assets = append(assets.Assets, CapturedAsset{Request: InventoryVisualRequest(check), Inputs: AssetSurfaceInputs{MediaType: check.Visual.MediaType, Class: AssetActive, Provenance: AssetInventoryVisual, Source: AssetSourceIdentity{Digest: check.Visual.Digest, Path: check.Visual.Path}, InventoryVisual: &check}})
			}
			for _, peer := range hit.Dependencies {
				var owner SurfaceProducer = dataset
				if peer.Kind == SurfaceAsset {
					owner = AssetSurfaceProducer{Inventory: assets}
				}
				p := SurfacePreparer{Producer: owner}
				s, err := p.DescribeSurface(ctx, view, peer)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = p.PrepareSurface(ctx, s); err != nil {
					t.Fatal(err)
				}
			}
			// Even a successful reopened hit must rehash the complete expected receipt.
			altered := spec
			altered.OwnedInputs = changed
			if result, err := preparer.PrepareSurface(ctx, altered); err == nil || result.descriptor != nil {
				t.Fatal("whole composition mutation bypassed expected-input rehash", err)
			}
		})
	}
}

func TestPreparedDeprecationProseReadsNeedNoSourceComparison(t *testing.T) {
	ctx := context.Background()
	root, repo, head, target := deprecationReadFixture(t)
	selections := []DeprecationReadArgs{{Target: target, Compact: true}, {Target: target}, {Deprecation: "content"}, {Target: "urn:change-saga:test:plan:ignored", File: "must-not-be-read.go", Compact: true}}
	native := &app{root: root, sourceDir: repo, template: serverTemplate(t)}
	var dataset *DeprecationReadDataset
	var specs []SurfaceSpec
	err := ReadSelectedSnapshot(ctx, deprecationSelection(root, head), func(ctx context.Context, s SelectedSnapshot) error {
		doc := mustSelectedDocument(t, s.SagaRoot)
		baseline, err := CaptureSelectedDeprecationReads(ctx, s, doc, selections)
		if err != nil {
			return err
		}
		// Retain selected Saga/original saved-object identity, remove the independent
		// source comparison context that these native selectors never consume.
		s.SourceRoot = ""
		s.View.CodeResolver = nil
		s.View.SourceCommit = ""
		s.View.AttributesIdentity = ""
		s.View.ReviewRanges = nil
		dataset, err = CaptureSelectedDeprecationReads(ctx, s, doc, selections)
		if err != nil {
			return err
		}
		for _, args := range selections {
			request := DeprecationReadRequest(args)
			old, err := baseline.DescribeSurface(ctx, s.View, request)
			if err != nil {
				return err
			}
			spec, err := dataset.DescribeSurface(ctx, s.View, request)
			if err != nil {
				return err
			}
			if old.InputFingerprint != spec.InputFingerprint {
				t.Fatal("unused source comparison changed prose key")
			}
			specs = append(specs, spec)
		}
		for _, args := range []DeprecationReadArgs{{File: "kinds.go"}, {Reference: head + ":kinds.go", Compact: true}} {
			if d, err := CaptureSelectedDeprecationReads(ctx, s, doc, []DeprecationReadArgs{args}); err == nil || d != nil {
				t.Fatal("source-consuming read accepted absent context")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal("prose capture required independent source comparison", err)
	}
	for n, spec := range specs {
		ready, err := (SurfacePreparer{Producer: dataset}).PrepareSurface(ctx, spec)
		if err != nil {
			t.Fatal(err)
		}
		assertNativeDeprecationResponse(t, ready.SurfaceResponse, nativeDeprecationResponse(t, native, selections[n]))
	}
}
