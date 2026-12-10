package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

// A fresh callback must re-admit current owners before trusting completed native
// prerequisites, without visiting or projecting those assets again.
func TestSharedReconcileDecksFreshCatalogCachedDelivery(t *testing.T) {
	selection, repo, _ := sharedDecksFixture(t)
	doc := mustSelectedDocument(t, selection.SagaRoot)
	doc.Decks[0].Overview = &saga.DeckOverview{Body: "![Mandatory native visual](slide:change)"}
	writeServerJSON(t, filepath.Join(selection.SagaRoot, doc.Decks[0].Path), doc.Decks[0].DeckManifest)
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "Actual immediate native deck SVG")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	selection.SourceRevision = selection.SagaRevision
	native := httptest.NewRecorder()
	newMux(&app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t)}).ServeHTTP(native, httptest.NewRequest(http.MethodGet, "/decks", nil))
	if native.Code != 200 {
		t.Fatalf("native deck fixture status=%d", native.Code)
	}
	phase := 1
	firstRenders, freshRenders := 0, 0
	ctx := context.WithValue(t.Context(), surfaceRenderObserverKey{}, func(event surfaceRenderEvent) {
		if phase == 1 {
			firstRenders++
		} else if event.Kind == string(SurfaceAsset) || event.Kind == string(SurfaceVisual) || event.Kind == string(surfaceStaticNative) {
			freshRenders++
		}
	})
	err := ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
		facts, err := captureSelectedNativeFacts(ctx, selected)
		if err != nil {
			return err
		}
		if err = bindSelectedNativeFacts(&selected, &facts); err != nil {
			return err
		}
		store, err := fragmentcache.Open(t.TempDir(), selected.View.Owner)
		if err != nil {
			return err
		}
		key, err := selected.View.Snapshot.Key()
		if err != nil {
			return err
		}
		priorSpecs := map[string]SurfaceSpec{}
		var parentSpec SurfaceSpec
		var parentResult PrepareResult
		prerequisiteComplete := errors.New("actual required native prerequisites persisted")
		err = withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, producer SurfaceProducer, catalog ReadSurfaceCatalog) error {
			n := producer.(*selectedNativeCatalog)
			fullGateCalls := 0
			gate := n.acquireAssetExpectations
			n.acquireAssetExpectations = func(ctx context.Context) error { fullGateCalls++; return gate(ctx) }
			p := SurfacePreparer{Producer: producer, Store: store}
			runtime := &sharedHostedRuntime{view: selected.View, native: n, preparer: p}
			return catalog.EnumerateReadSurfaces(ctx, selected.View, func(surface CatalogSurface) error {
				r := surface.Request
				home := r.Kind == SurfacePageShell && r.LogicalPath == "/" && r.Representation == RepresentationFull
				if r.Kind != SurfaceAsset && r.Kind != SurfaceVisual && r.LogicalPath != "/decks" && !home {
					return nil
				}
				spec, err := producer.DescribeSurface(ctx, selected.View, r)
				if err != nil {
					return err
				}
				checkCtx, done := p.withSurfaceInputs(ctx)
				if err = selectedNativeChecks(checkCtx, spec); err != nil {
					return err
				}
				checks, err := done()
				if err != nil {
					return err
				}
				result, err := p.PrepareSurface(ctx, spec)
				if err != nil {
					return err
				}
				result.preparedInputs = append(checks, result.preparedInputs...)
				if _, err = p.EnsurePersist(ctx, key, result); err != nil {
					return err
				}
				if home {
					if _, _, _, err := runtime.deliveryUnits(ctx, spec, result); err != nil {
						return fmt.Errorf("reserved HOME closure: %w", err)
					}
					if fullGateCalls != 0 {
						return fmt.Errorf("solely reserved HOME acquired unrelated asset owners")
					}
					return nil
				}
				if spec.LogicalPath == "/decks" {
					if !bytes.Equal(result.Body, native.Body.Bytes()) {
						return fmt.Errorf("first catalog changed native parent bytes")
					}
					parentSpec, parentResult = spec, result
					_, _, _, err = runtime.deliveryUnits(ctx, spec, result)
					if !errors.Is(err, ErrSurfaceNotCompleted) {
						return fmt.Errorf("first parent should await actual native prerequisites: %v", err)
					}
				}
				if parentSpec.Kind == "" {
					return nil
				}
				units, inventory, assets, deliveryErr := runtime.deliveryUnits(ctx, parentSpec, parentResult)
				if errors.Is(deliveryErr, ErrSurfaceNotCompleted) {
					return nil
				}
				if deliveryErr != nil {
					return deliveryErr
				}
				internal, schemes := 0, map[string]bool{}
				for _, a := range inventory.Assets {
					canonical, err := a.Request.canonical()
					if err != nil {
						return err
					}
					owned, ok := n.capture.registry.specs[string(canonical)]
					if !ok {
						return fmt.Errorf("first completed closure lacks normal registered owner")
					}
					priorSpecs[string(canonical)] = owned.spec
					if _, ok := store.Lookup(owned.spec.InputFingerprint, owned.spec.Surface, owned.spec.Renderer); !ok {
						return fmt.Errorf("first normal persistence absent")
					}
					if a.Inputs.Provenance == AssetDiagramSource {
						internal++
					}
					if strings.HasPrefix(a.Request.LogicalPath, "/f/change/") && a.ResourceURL != "" {
						schemes[a.Request.CanonicalArgs.(AssetArgs).Scheme] = true
					}
				}
				if internal == 0 || !schemes[""] || !schemes["light"] || !schemes["dark"] {
					return fmt.Errorf("real fixture lacks required SVG schemes/internal JSON: %v %d", schemes, internal)
				}
				t.Logf("PRIOR catalog closure normal gate/checks/Prepare/EnsurePersist complete: units=%d inventory=%d assets=%d internalJSON=%d schemes=%v renders=%d", len(units), len(inventory.Assets), len(assets), internal, schemes, firstRenders)
				return prerequisiteComplete
			})
		})
		if !errors.Is(err, prerequisiteComplete) {
			return fmt.Errorf("first native catalog failed: %w", err)
		}
		phase = 2
		for _, scenario := range []string{"same", "unknown_seed_inventory", "changed_input", "missing_owner", "missing_cache", "competing_conflict", "gate_refusal", "canceled"} {
			t.Run(scenario, func(t *testing.T) {
				freshRenders = 0
				finished := errors.New("fresh parent boundary checked")
				var target SurfaceSpec
				var source SurfaceSpec
				for _, old := range priorSpecs {
					inputs := old.OwnedInputs.(AssetSurfaceInputs)
					if strings.HasPrefix(old.LogicalPath, "/f/change/") && old.CanonicalArgs.(AssetArgs).Scheme == "" && inputs.Provenance == AssetAuthoredSlide {
						target = old
					}
					if inputs.Provenance == AssetDiagramSource {
						source = old
					}
				}
				if target.Kind == "" || source.Kind == "" {
					t.Fatal("missing actual native fixture prerequisite")
				}
				if scenario == "missing_cache" {
					path := filepath.Join(store.Root(), "descriptors", strings.TrimPrefix(string(source.InputFingerprint), "input:v1:sha256:")+".json")
					data, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
					defer func() {
						if err := os.WriteFile(path, data, 0600); err != nil {
							t.Error(err)
						}
					}()
				}
				err := withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, producer SurfaceProducer, catalog ReadSurfaceCatalog) error {
					n := producer.(*selectedNativeCatalog)
					p := SurfacePreparer{Producer: producer, Store: store}
					client := newHostedPublishClient()
					runtime, err := newSharedHostedRuntime(ctx, selected.View, n, p, fragmentcache.SharedOptions{UploadBucket: "test-bucket"}, client)
					if err != nil {
						return err
					}
					gate := n.acquireAssetExpectations
					mutated := false
					gateCalls := 0
					gateErr := errors.New("required current owner unavailable")
					n.acquireAssetExpectations = func(ctx context.Context) error {
						gateCalls++
						if scenario == "gate_refusal" {
							return gateErr
						}
						if err := gate(ctx); err != nil {
							return err
						}
						if mutated {
							return nil
						}
						mutated = true
						id := target.canonicalRequest
						switch scenario {
						case "changed_input":
							for i := range n.assets.Assets {
								a := &n.assets.Assets[i]
								k, _ := a.Request.canonical()
								if string(k) == id {
									a.Inputs.Bytes = append(bytes.Clone(a.Inputs.Bytes), ' ')
								}
							}
							for i := range n.assetExpectations[id] {
								a := &n.assetExpectations[id][i]
								a.Inputs.Bytes = append(bytes.Clone(a.Inputs.Bytes), ' ')
							}
						case "missing_owner":
							id = source.canonicalRequest
							var current []CapturedAsset
							for _, a := range n.assets.Assets {
								k, _ := a.Request.canonical()
								if string(k) != id {
									current = append(current, a)
								}
							}
							n.assets.Assets = current
							delete(n.assetExpectations, id)
						case "competing_conflict":
							other := n.assetExpectations[id][0]
							other.Inputs.Bytes = append(bytes.Clone(other.Inputs.Bytes), ' ')
							n.assetExpectations[id] = append(n.assetExpectations[id], other)
						}
						return nil
					}
					assetVisits := 0
					return catalog.EnumerateReadSurfaces(ctx, selected.View, func(surface CatalogSurface) error {
						r := surface.Request
						if r.Kind == SurfaceAsset || r.Kind == SurfaceVisual {
							if !sharedNativeInfrastructureRequest(r) {
								assetVisits++
							}
							return nil
						}
						home := r.Kind == SurfacePageShell && r.LogicalPath == "/" && r.Representation == RepresentationFull
						if r.LogicalPath != "/decks" && !home {
							return nil
						}
						spec, err := producer.DescribeSurface(ctx, selected.View, r)
						if err != nil {
							return err
						}
						checkCtx, done := p.withSurfaceInputs(ctx)
						if err := selectedNativeChecks(checkCtx, spec); err != nil {
							return err
						}
						checks, err := done()
						if err != nil {
							return err
						}
						result, err := p.PrepareSurface(ctx, spec)
						if err != nil {
							return err
						}
						result.preparedInputs = append(checks, result.preparedInputs...)
						if _, err := p.EnsurePersist(ctx, key, result); err != nil {
							return err
						}
						if home {
							if _, _, _, err := runtime.deliveryUnits(ctx, spec, result); err != nil {
								return fmt.Errorf("fresh reserved HOME closure: %w", err)
							}
							if gateCalls != 0 {
								return fmt.Errorf("fresh solely reserved HOME acquired full competing owners")
							}
							return nil
						}
						if spec.InputFingerprint != parentSpec.InputFingerprint || result.OutputDigest != parentResult.OutputDigest || !bytes.Equal(result.Body, parentResult.Body) || freshRenders != 0 || assetVisits != 0 {
							return fmt.Errorf("fresh early parent was not an exact zero-render cache hit")
						}
						if scenario == "unknown_seed_inventory" {
							// Drop only the baseline public inventory view, not its actual
							// owning capture. The full gate must restore current owned inputs.
							partial := *n.assets
							partial.Assets = nil
							for _, a := range n.assets.Assets {
								if sharedNativeInfrastructureRequest(a.Request) {
									partial.Assets = append(partial.Assets, a)
								}
							}
							n.assets = &partial
						}
						callCtx := ctx
						if scenario == "canceled" {
							canceled, cancel := context.WithCancel(ctx)
							cancel()
							callCtx = canceled
						}
						units, inventory, assets, deliveryErr := runtime.deliveryUnits(callCtx, spec, result)
						positive := scenario == "same" || scenario == "unknown_seed_inventory"
						if positive {
							if deliveryErr != nil {
								return fmt.Errorf("fresh completed delivery stayed pending after current native admission: %w", deliveryErr)
							}
							if len(assets) != len(priorSpecs) || len(inventory.Assets) != len(priorSpecs) {
								return fmt.Errorf("fresh delivery lost actual prerequisite closure")
							}
							for _, unit := range units {
								if unit.Result.Asset != nil && unit.Result.Asset.Provenance == AssetDiagramSource {
									return fmt.Errorf("internal source became public")
								}
							}
							for id, old := range priorSpecs {
								owned, ok := n.capture.registry.specs[id]
								if !ok || owned.spec.InputFingerprint != old.InputFingerprint || owned.spec.Renderer != old.Renderer {
									return fmt.Errorf("fresh current native admission differs: %s", old.LogicalPath)
								}
							}
							if err := runtime.unitReady(ctx, selected.View, spec, result); err != nil {
								return fmt.Errorf("fresh cached parent Ready: %w", err)
							}
							declaration, err := runtime.declaration(ctx, r)
							if err != nil {
								return err
							}
							receipt, err := sharedHostedRuntimeKey(declaration.Declaration.Route.ReceiptURL)
							if err != nil {
								return err
							}
							object, ok := client.objects[receipt]
							if !ok {
								return fmt.Errorf("fresh parent has no actual Ready receipt")
							}
							var ready SharedHostedReadyReceipt
							if err := json.Unmarshal(object.body, &ready); err != nil {
								return err
							}
							found := false
							for _, entry := range ready.Entries {
								if entry.Key == ready.Key {
									found = entry.Descriptor.Output == parentResult.OutputDigest && entry.ExpectedInput == parentSpec.InputFingerprint
								}
							}
							if !found {
								return fmt.Errorf("fresh Ready changed native parent identity")
							}
						} else {
							if scenario == "competing_conflict" {
								if deliveryErr == nil || !strings.Contains(deliveryErr.Error(), "incompatible expected inputs") {
									return fmt.Errorf("competing current owner hidden: %v", deliveryErr)
								}
							} else if scenario == "gate_refusal" {
								if !errors.Is(deliveryErr, gateErr) {
									return fmt.Errorf("full native owner gate refusal lost: %v", deliveryErr)
								}
							} else if scenario == "canceled" {
								if !errors.Is(deliveryErr, context.Canceled) {
									return fmt.Errorf("canceled admission: %v", deliveryErr)
								}
							} else if !errors.Is(deliveryErr, ErrSurfaceNotCompleted) {
								return fmt.Errorf("missing/changed current prerequisite did not refuse: %v", deliveryErr)
							}
							for path := range client.objects {
								if strings.Contains(path, "/routes/") {
									return fmt.Errorf("refused current inputs advertised Ready")
								}
							}
							if scenario != "canceled" && scenario != "gate_refusal" {
								for id, old := range priorSpecs {
									logical, _ := NativeStaticRequest(old.SurfaceRequest)
									k, _ := logical.Key()
									if !n.priorityAssets[k] {
										return fmt.Errorf("pending prerequisite lost priority: %s %s", id, k)
									}
								}
							}
						}
						if freshRenders != 0 || assetVisits != 0 {
							return fmt.Errorf("re-admission rendered or visited native assets: renders=%d visits=%d", freshRenders, assetVisits)
						}
						if scenario != "canceled" && gateCalls == 0 {
							return fmt.Errorf("non-infrastructure required closure bypassed full owner gate")
						}
						t.Logf("fresh=%s gateCalls=%d required=%d addedNativeRenders=%d nonInfrastructureVisits=%d delivery=%v", scenario, gateCalls, len(priorSpecs), freshRenders, assetVisits, deliveryErr)
						return finished
					})
				})
				if !errors.Is(err, finished) {
					t.Fatal(err)
				}
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
