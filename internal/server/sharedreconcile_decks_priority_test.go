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
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestSharedReconcileDecksRequiredAssetsBeforeDeferred(t *testing.T) {
	repo := t.TempDir()
	root := filepath.Join(repo, "visual.saga")
	writeEmbeddedSlideFixture(t, root)
	doc := mustSelectedDocument(t, root)
	deck := doc.Decks[0]
	deck.Overview = &saga.DeckOverview{Body: "![Critical visual](slide:change)"}
	writeServerJSON(t, filepath.Join(root, deck.Path), deck.DeckManifest)
	target := saga.SlideTarget(doc.Manifest.ID, "aaa-deferred")
	name, err := saga.FlatSlideFilename(deck.Target, target, 1)
	if err != nil {
		t.Fatal(err)
	}
	asset, err := saga.FlatSlideAssetFilename(name, ".svg")
	if err != nil {
		t.Fatal(err)
	}
	writeServerJSON(t, filepath.Join(deck.Directory, name), saga.SlideManifest{Version: 4, ID: "aaa-deferred", DeckID: deck.ID, Title: "Unrelated deferred visual", Rank: 1, Intent: "explain", Layout: "diagram", MediaType: "image/svg+xml", Entrypoint: asset, Takeaway: "Independent frame."})
	writeServerFile(t, filepath.Join(deck.Directory, asset), `<svg xmlns="http://www.w3.org/2000/svg"><text>Independent deferred visual</text></svg>`)
	serverGit(t, repo, "init", "-q", "-b", "main")
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/acme/app.git")
	serverGit(t, repo, "config", "user.name", "Native asset priority test")
	serverGit(t, repo, "config", "user.email", "priority@example.test")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "Actual required overview SVG and independent deferred frame")
	revision := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	selection := SnapshotSelection{SagaRoot: root, SagaRevision: revision, SourceRepository: repo, SourceRevision: revision, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}}
	native := httptest.NewRecorder()
	newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)}).ServeHTTP(native, httptest.NewRequest(http.MethodGet, "/decks", nil))
	if native.Code != 200 || !strings.Contains(native.Body.String(), "data-frame-src=") {
		t.Fatalf("native fixture %d", native.Code)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	parentRenders, criticalRenders := 0, 0
	ctx = context.WithValue(ctx, surfaceRenderObserverKey{}, func(e surfaceRenderEvent) {
		if e.Path == "/decks" {
			parentRenders++
		}
		if strings.HasPrefix(e.Path, "/f/change/") {
			criticalRenders++
		}
	})
	var catalogOwner *selectedNativeCatalog
	var criticalSpecs []SurfaceSpec
	held := false
	err = ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
		facts, e := captureSelectedNativeFacts(ctx, selected)
		if e != nil {
			return e
		}
		if e = bindSelectedNativeFacts(&selected, &facts); e != nil {
			return e
		}
		store, e := fragmentcache.Open(t.TempDir(), selected.View.Owner)
		if e != nil {
			return e
		}
		key, e := selected.View.Snapshot.Key()
		if e != nil {
			return e
		}
		return withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, producer SurfaceProducer, catalog ReadSurfaceCatalog) error {
			n := producer.(*selectedNativeCatalog)
			catalogOwner = n
			acquire := n.acquireRequest
			n.acquireRequest = func(ctx context.Context, r SurfaceRequest) error {
				if (r.Kind == SurfaceAsset || r.Kind == SurfaceVisual) && strings.HasPrefix(r.LogicalPath, "/f/aaa-deferred/") {
					held = true
					if len(criticalSpecs) != 3 || parentRenders != 1 || criticalRenders != 3 {
						return fmt.Errorf("unrelated deferred asset preceded mandatory closure: persisted=%d parentRenders=%d criticalRenders=%d", len(criticalSpecs), parentRenders, criticalRenders)
					}
					schemes := map[string]bool{}
					for _, s := range criticalSpecs {
						schemes[s.CanonicalArgs.(AssetArgs).Scheme] = true
						if _, ok := store.Lookup(s.InputFingerprint, s.Surface, s.Renderer); !ok {
							return fmt.Errorf("required rendition missing original-owner normal-store receipt: %+v", s.CanonicalArgs)
						}
					}
					if !schemes[""] || !schemes["light"] || !schemes["dark"] {
						return fmt.Errorf("required normal-store receipts omitted an actual scheme: %v", schemes)
					}
					cancel()
					return ctx.Err()
				}
				return acquire(ctx, r)
			}
			p := SurfacePreparer{Producer: producer, Store: store}
			client := newHostedPublishClient()
			runtime, e := newSharedHostedRuntime(ctx, selected.View, n, p, fragmentcache.SharedOptions{UploadBucket: "test-bucket"}, client)
			if e != nil {
				return e
			}
			return catalog.EnumerateReadSurfaces(ctx, selected.View, func(surface CatalogSurface) error {
				r := surface.Request
				if r.Kind != SurfaceAsset && r.Kind != SurfaceVisual && r.LogicalPath != "/decks" {
					return nil
				}
				spec, e := producer.DescribeSurface(ctx, selected.View, r)
				if e != nil {
					return e
				}
				checkCtx, done := p.withSurfaceInputs(ctx)
				if e = selectedNativeChecks(checkCtx, spec); e != nil {
					return e
				}
				checks, e := done()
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
				if spec.LogicalPath == "/decks" {
					if !bytes.Equal(result.Body, native.Body.Bytes()) {
						return fmt.Errorf("priority changed actual native parent bytes")
					}
					mandatory := map[string]bool{}
					if e = sharedHostedVisitMandatoryAssets([]PrepareResult{result}, func(r StaticRequest) error {
						k, e := r.Key()
						if e == nil {
							mandatory[k] = true
						}
						return e
					}); e != nil {
						return e
					}
					criticalPackage := ""
					for _, a := range n.assets.Assets {
						logical, e := NativeStaticRequest(a.Request)
						if e != nil {
							return e
						}
						k, e := logical.Key()
						if e != nil {
							return e
						}
						if mandatory[k] && strings.HasPrefix(a.Request.LogicalPath, "/f/change/") {
							criticalPackage = a.Request.CanonicalArgs.(AssetArgs).Package
						}
					}
					if criticalPackage == "" {
						return fmt.Errorf("actual native parent has no mandatory owned critical SVG")
					}
					// Use the actual runtime callback: the parent is honestly pending,
					// but its existing mandatory closure becomes ordering metadata.
					if e := runtime.unitReady(ctx, selected.View, spec, result); !errors.Is(e, ErrSurfaceNotCompleted) {
						return fmt.Errorf("required asset absence did not leave actual parent pending: %v", e)
					}
					for object := range client.objects {
						if strings.Contains(object, "/routes/") {
							return fmt.Errorf("pending parent published a Ready record")
						}
					}
					deferredSeen := false
					for _, a := range n.assets.Assets {
						logical, e := NativeStaticRequest(a.Request)
						if e != nil {
							return e
						}
						k, e := logical.Key()
						if e != nil {
							return e
						}
						if strings.HasPrefix(a.Request.LogicalPath, "/f/aaa-deferred/") {
							deferredSeen = true
							if n.priorityAssets[k] {
								return fmt.Errorf("unrelated deferred asset acquired required priority")
							}
						}
						if (a.Request.CanonicalArgs.(AssetArgs).Package == criticalPackage || a.Inputs.Provenance == AssetNativeFont) && !n.priorityAssets[k] {
							return fmt.Errorf("actual runtime omitted required captured resource priority: %s", k)
						}
					}
					if !deferredSeen {
						return fmt.Errorf("actual inventory lacks independent earlier deferred SVG")
					}
					reads, e := producer.DiscoverReadDependencies(ctx, spec, nil)
					if e != nil {
						return e
					}
					firstDeferred, firstCritical := -1, -1
					for i, read := range reads {
						if strings.HasPrefix(read.LogicalPath, "/f/aaa-deferred/") && firstDeferred < 0 {
							firstDeferred = i
						}
						if strings.HasPrefix(read.LogicalPath, "/f/change/") && firstCritical < 0 {
							firstCritical = i
						}
					}
					if firstDeferred < 0 || firstCritical <= firstDeferred {
						return fmt.Errorf("fixture does not put unrelated asset before critical in actual reads: deferred=%d critical=%d", firstDeferred, firstCritical)
					}
				}
				if strings.HasPrefix(spec.LogicalPath, "/f/change/") {
					if result.Status != 200 || result.MediaType != "image/svg+xml" || result.Asset == nil || result.Asset.Provenance != AssetAuthoredSlide {
						return fmt.Errorf("critical asset lost native owned response")
					}
					criticalSpecs = append(criticalSpecs, spec)
					// Simulate a later callback changing the live metadata set. All
					// remaining critical ranks must use the post-root frozen snapshot.
					clear(n.priorityAssets)
				}
				return nil
			})
		})
	})
	if !held || !errors.Is(err, context.Canceled) {
		t.Fatal("did not reach/cancel independent deferred native asset after mandatory closure", held, err)
	}
	if catalogOwner == nil || catalogOwner.priorityAssets != nil {
		t.Fatal("callback priority identities survived cancellation")
	}
	t.Log("actual runtime pending callback prioritizes owned mandatory SVG default/light/dark before held unrelated earlier deferred asset; one exact parent render, no false Ready, normal-store receipts, frozen ranks, competing-owner gate and cancellation retained")
}
