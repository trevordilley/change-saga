package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

type sharedDecksOrderingOwner struct {
	SurfaceProducer
	before func(context.Context, SurfaceRequest) error
}

func (p sharedDecksOrderingOwner) DescribeSurface(ctx context.Context, view CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	if err := p.before(ctx, request); err != nil {
		return SurfaceSpec{}, err
	}
	return p.SurfaceProducer.DescribeSurface(ctx, view, request)
}

func TestSharedReconcileDecksEarlyRootsBeforeHomeProse(t *testing.T) {
	for _, holdKind := range []SurfaceKind{SurfaceNarrative, SurfaceHistory} {
		t.Run(string(holdKind), func(t *testing.T) {
			selection, repo, nativeDeck := sharedDecksFixture(t)
			for _, part := range []struct{ dir, id, title, body string }{{applayout.OverviewPitch, "pitch", "Elevator pitch", "Native pitch content."}, {applayout.OverviewDescription, "description", "Description", "Native description content."}} {
				dir := filepath.Join(selection.SagaRoot, applayout.OverviewDir, part.dir)
				writeServerFile(t, filepath.Join(dir, "fragment.json"), fmt.Sprintf(`{"version":2,"id":%q,"title":%q,"media_type":"text/markdown","entrypoint":"content.md"}`, part.id, part.title))
				writeServerFile(t, filepath.Join(dir, "content.md"), part.body+"\n")
			}
			serverGit(t, repo, "add", ".")
			serverGit(t, repo, "commit", "-qm", "Actual HOME pitch and description")
			selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
			selection.SourceRevision = selection.SagaRevision
			held := make(chan SurfaceRequest, 1)
			var first atomic.Bool
			var homeReady, deckReady, homeLazyOwned, assetReady atomic.Bool
			var homeRenders, deckRenders, assetRenders atomic.Int32
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan error, 1)
			go func() {
				done <- ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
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
					targets := map[string]bool{saga.FragmentTarget(selected.View.Snapshot.SagaID, "pitch"): true, saga.FragmentTarget(selected.View.Snapshot.SagaID, "description"): true}
					return withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, producer SurfaceProducer, catalog ReadSurfaceCatalog) error {
						n := producer.(*selectedNativeCatalog)
						for i, family := range n.families {
							if !staticKindIn(holdKind, family.Kinds) {
								continue
							}
							original := family.Producer
							// Preserve the actual native catalog while observing only Describe entry.
							if prose, ok := original.(NarrativeSurfaceProducer); ok {
								n.families[i].Catalog = prose
							}
							n.families[i].Producer = sharedDecksOrderingOwner{SurfaceProducer: original, before: func(ctx context.Context, r SurfaceRequest) error {
								target := ""
								switch args := r.CanonicalArgs.(type) {
								case NarrativeArgs:
									target = args.Target
								case HistoryArgs:
									target = args.Target
								}
								if r.Kind == holdKind && targets[target] && first.CompareAndSwap(false, true) {
									held <- r
									<-ctx.Done()
									return ctx.Err()
								}
								return ctx.Err()
							}}
						}
						ownedDeckAssets := map[string]fragmentWrapperAsset{}
						p := SurfacePreparer{Producer: producer, Store: store}
						ctx = context.WithValue(ctx, surfaceRenderObserverKey{}, func(event surfaceRenderEvent) {
							if event.Path == "/" && event.Kind == string(SurfacePageShell) {
								homeRenders.Add(1)
							}
							if event.Path == "/decks" {
								deckRenders.Add(1)
							}
							if _, owned := ownedDeckAssets[event.CanonicalRequest]; owned {
								assetRenders.Add(1)
							}
						})
						return catalog.EnumerateReadSurfaces(ctx, selected.View, func(surface CatalogSurface) error {
							canonical, e := surface.Request.canonical()
							if e != nil {
								return e
							}
							ownedAsset, isDeckAsset := ownedDeckAssets[string(canonical)]
							if !(surface.Request.Kind == SurfacePageShell && surface.Request.LogicalPath == "/" && surface.Request.Representation == RepresentationFull) && surface.Request.LogicalPath != "/decks" && !isDeckAsset {
								return nil
							}
							spec, e := producer.DescribeSurface(ctx, selected.View, surface.Request)
							if e != nil {
								return e
							}
							if surface.Request.LogicalPath == "/" {
								reads, e := producer.DiscoverReadDependencies(ctx, spec, nil)
								if e != nil {
									return e
								}
								found := map[string]bool{}
								for _, read := range append(append([]SurfaceRequest{}, spec.Dependencies...), reads...) {
									if args, ok := read.CanonicalArgs.(NarrativeArgs); ok && targets[args.Target] {
										found[args.Target] = true
									}
								}
								if len(found) != 2 {
									return fmt.Errorf("actual native HOME did not declare pitch+description: %v", found)
								}
								homeLazyOwned.Store(true)
							}
							checkCtx, completedChecks := p.withSurfaceInputs(ctx)
							if e = selectedNativeChecks(checkCtx, spec); e != nil {
								return e
							}
							checks, e := completedChecks()
							if e != nil {
								return e
							}
							result, e := p.PrepareSurface(ctx, spec)
							if e != nil {
								return e
							}
							result.preparedInputs = append(checks, result.preparedInputs...)
							if _, e = p.EnsurePersist(ctx, key, result); e != nil {
								return e
							}
							if surface.Request.LogicalPath == "/" {
								homeReady.Store(true)
							} else if isDeckAsset {
								if !deckReady.Load() {
									return fmt.Errorf("actual deck asset preceded native parent")
								}
								expected, e := (AssetSurfaceProducer{Inventory: &AssetInventory{Assets: []CapturedAsset{{Request: surface.Request, Inputs: ownedAsset.Inputs, ResourceURL: ownedAsset.Inputs.ResourceURL}}}}).DescribeSurface(ctx, selected.View, surface.Request)
								if e != nil {
									return e
								}
								if spec.InputFingerprint != expected.InputFingerprint || spec.Renderer != expected.Renderer || result.Asset == nil || result.Asset.Source != ownedAsset.Inputs.Source || result.Asset.Provenance != ownedAsset.Inputs.Provenance {
									return fmt.Errorf("normal deck asset differs from actual owned wrapper source/key")
								}
								logical, e := NativeStaticRequest(surface.Request)
								if e != nil {
									return e
								}
								nativeAsset := httptest.NewRecorder()
								newMux(&app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t)}).ServeHTTP(nativeAsset, httptest.NewRequest(http.MethodGet, logical.Path+"?"+logical.Query.Encode(), nil))
								if nativeAsset.Code != result.Status || nativeAsset.Header().Get("Content-Type") != result.MediaType || !bytes.Equal(nativeAsset.Body.Bytes(), result.Body) {
									return fmt.Errorf("normal deck asset changed native bytes/status/MIME")
								}
								persisted, ok := store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer)
								if !ok || persisted.Descriptor.Output != result.OutputDigest || !bytes.Equal(persisted.Body, result.Body) {
									return fmt.Errorf("normal deck asset missing from original-owner store")
								}
								assetReady.Store(true)
							} else {
								if !homeReady.Load() {
									return fmt.Errorf("decks preceded actual HOME preparation")
								}
								if !bytes.Equal(result.Body, nativeDeck.Body.Bytes()) || preparedResponseHeader(result, fragmentcache.HeaderCacheControl) != "no-cache" {
									return fmt.Errorf("early decks changed actual native bytes/header")
								}
								input := spec.OwnedInputs.(staticNativeInputs)
								content := input.DeckContent.(FragmentWrapperDeckContent)
								for _, fragment := range content.fragments {
									for _, asset := range fragment.Assets {
										if asset.Inputs.ResourceURL != "" {
											id, e := asset.request().canonical()
											if e != nil {
												return e
											}
											ownedDeckAssets[string(id)] = asset
										}
									}
								}
								if len(ownedDeckAssets) == 0 {
									return fmt.Errorf("native deck did not own actual URL-bearing assets")
								}
								deckReady.Store(true)
							}
							return nil
						})
					})
				})
			}()
			var request SurfaceRequest
			select {
			case request = <-held:
			case err := <-done:
				t.Fatalf("native prose acquisition was never held: %v", err)
			}
			beforeHome, beforeDeck, lazy, beforeAsset := homeReady.Load(), deckReady.Load(), homeLazyOwned.Load(), assetReady.Load()
			cancel()
			if err := watchReceive(t, done); !errors.Is(err, context.Canceled) {
				t.Fatal("held selected lifetime did not cancel", err)
			}
			if !beforeHome || !beforeDeck || !lazy || !beforeAsset || homeRenders.Load() != 1 || deckRenders.Load() != 1 || assetRenders.Load() == 0 {
				t.Fatalf("HOME lazy %s blocked early deck asset: home=%v decks=%v asset=%v lazyPitchDescription=%v homeRenders=%d deckRenders=%d assetRenders=%d held=%s", holdKind, beforeHome, beforeDeck, beforeAsset, lazy, homeRenders.Load(), deckRenders.Load(), assetRenders.Load(), request.LogicalPath)
			}
			t.Logf("actual native HOME pitch+description declared; HOME and exact /decks persisted once plus %d real asset renders/verified store units before held %s acquisition; cancellation preserved", assetRenders.Load(), holdKind)
		})
	}
}
