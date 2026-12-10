package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
)

func sharedDecksFixture(t *testing.T) (SnapshotSelection, string, *httptest.ResponseRecorder) {
	t.Helper()
	selection, repo, _ := fragmentSlideFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/acme/app.git")
	document := mustSelectedDocument(t, selection.SagaRoot)
	targets := requirements.DeprecationTargets{Root: selection.SagaRoot, SagaID: document.Manifest.ID}
	pin, err := targets.Pin(document.Decks[0].Target, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = requirements.AddDeprecation(selection.SagaRoot, document.Manifest.ID, requirements.AddDeprecationInput{ID: "retired-deck", RevisionID: "r1", EventID: "active", DeprecationDefinition: requirements.DeprecationDefinition{Scope: "content", Reason: "Use the current deck.", Target: pin}}); err != nil {
		t.Fatal(err)
	}
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "Native deck peer deprecation")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	selection.SourceRepository = repo
	selection.SourceRevision = selection.SagaRevision
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	native := httptest.NewRecorder()
	newMux(&app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t)}).ServeHTTP(native, httptest.NewRequest(http.MethodGet, "/decks", nil))
	if native.Code != 200 || native.Body.Len() == 0 || native.Header().Get("ETag") == "" || native.Header().Get("Cache-Control") != "no-cache" || !strings.Contains(native.Body.String(), "Safe checkout") {
		t.Fatalf("actual native deck fixture missing: %d %v %s", native.Code, native.Header(), native.Body.String())
	}
	return selection, repo, native
}

func TestSharedReconcileDecksNativeParityDetachedReuseAndRefusal(t *testing.T) {
	selection, repo, native := sharedDecksFixture(t)
	var spec SurfaceSpec
	var owner fragmentcache.CacheOwner
	var captured fragmentcache.SnapshotContext
	var selectedRoots []string
	cacheRoot := t.TempDir()
	stop := errors.New("deck captured before recursive reads")
	err := ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		selectedRoots = []string{selected.SagaRoot, selected.SourceRoot}
		facts, err := captureSelectedNativeFacts(ctx, selected)
		if err != nil {
			return err
		}
		if err = bindSelectedNativeFacts(&selected, &facts); err != nil {
			return err
		}
		captured = selected.View.Snapshot
		owner = selected.View.Owner
		return withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, producer SurfaceProducer, catalog ReadSurfaceCatalog) error {
			home := false
			return catalog.EnumerateReadSurfaces(ctx, selected.View, func(surface CatalogSurface) error {
				if surface.Request.Kind == SurfacePageShell && surface.Request.LogicalPath == "/" {
					home = true
				}
				if surface.Request.LogicalPath != "/decks" {
					return nil
				}
				if !home {
					t.Fatal("decks gated independent HOME")
				}
				spec, err = producer.DescribeSurface(ctx, selected.View, surface.Request)
				if err != nil {
					return err
				}
				inputs := spec.OwnedInputs.(staticNativeInputs)
				content, ok := inputs.DeckContent.(FragmentWrapperDeckContent)
				if !ok || len(content.fragments) == 0 || len(content.fragments[0].Body) == 0 || content.fragments[0].Stories == nil {
					t.Fatal("deck omitted owned raw bodies/private story metadata")
				}
				strict, err := captureStaticDeck(ctx, selected, mustSelectedDocument(t, selected.SagaRoot), content)
				if err != nil || strict.InputFingerprint != spec.InputFingerprint || strict.Renderer != spec.Renderer {
					t.Fatal("single deck factory changed native identity", err)
				}
				indexCount := 0
				n := producer.(*selectedNativeCatalog)
				for _, registration := range n.capture.registry.specs {
					if registration.spec.LogicalPath == "/api/locate" {
						indexCount++
					}
				}
				if indexCount != 0 {
					t.Fatal("single deck acquisition enumerated anchor specs")
				}
				if _, ok := n.capture.registry.specs[spec.canonicalRequest].producer.(staticNativeProducer); !ok {
					t.Fatal("deck registered a replacement native renderer")
				}
				peer := false
				for _, read := range spec.Dependencies {
					peer = peer || read.Kind == SurfaceDeprecationRead
				}
				reads, err := producer.DiscoverReadDependencies(ctx, spec, nil)
				if err != nil {
					return err
				}
				asset, history := false, false
				for _, read := range reads {
					asset = asset || read.Kind == SurfaceAsset || read.Kind == SurfaceVisual
					history = history || read.Kind == SurfaceHistory
				}
				if !peer || !asset || !history {
					t.Fatal("native deck lost peer deprecation/asset/history closure", peer, asset, history)
				}
				// Closed native constructors refuse missing, foreign and edited projectors
				// before rendering; cancellation is also honored before native capture.
				document := mustSelectedDocument(t, selected.SagaRoot)
				if _, e := captureStaticDeck(ctx, selected, document, nil); e == nil {
					t.Fatal("missing required deck owner admitted")
				}
				edited := content
				edited.metadata = append(bytes.Clone(content.metadata), ' ')
				if _, e := captureStaticDeck(ctx, selected, document, edited); e == nil {
					t.Fatal("foreign deck metadata admitted")
				}
				missing := content
				missing.fragments = nil
				if _, e := captureStaticDeck(ctx, selected, document, missing); e == nil {
					t.Fatal("missing private deck inputs admitted")
				}
				canceled, cancel := context.WithCancel(ctx)
				cancel()
				if _, e := captureStaticDeck(canceled, selected, document, content); !errors.Is(e, context.Canceled) {
					t.Fatal("canceled deck capture", e)
				}
				// Native inventory checks must gate a normal-store hit, too. An invalid
				// detached visual remains a deferred check, never a successful parent.
				badContent := content
				badContent.fragments = append([]fragmentWrapperInputs{}, content.fragments...)
				visual := requirements.InventoryVisualInputs{Target: "urn:change-saga:visual:component:check", Kind: "component", ID: "check", Revision: "saved", Visual: requirements.Visual{Path: "check.svg", MediaType: "image/svg+xml", Digest: coderef.DigestBytes([]byte("expected"))}, Bytes: []byte("mismatch")}
				request := InventoryVisualRequest(visual)
				badContent.fragments[0].Assets = append(append([]fragmentWrapperAsset{}, content.fragments[0].Assets...), fragmentWrapperAsset{Kind: request.Kind, Path: request.LogicalPath, Args: request.CanonicalArgs.(AssetArgs), Inputs: AssetSurfaceInputs{Provenance: AssetInventoryVisual, Class: AssetActive, MediaType: "image/svg+xml", InventoryVisual: &visual}})
				bad := spec
				badInput := inputs
				badInput.DeckContent = badContent
				bad.OwnedInputs = badInput
				if e := selectedNativeChecks(ctx, bad); e == nil {
					t.Fatal("deck omitted deferred native check on normal-store path")
				}
				return stop
			})
		})
	})
	if !errors.Is(err, stop) {
		t.Fatal("lazy deck was not independently yielded", err)
	}
	for _, root := range selectedRoots {
		if _, e := os.Stat(root); !os.IsNotExist(e) {
			t.Fatal("borrowed selected root survived callback", root, e)
		}
	}
	if err = os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}
	store, err := fragmentcache.Open(cacheRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	renders := 0
	ctx := context.WithValue(t.Context(), surfaceRenderObserverKey{}, func(event surfaceRenderEvent) {
		if event.Path == "/decks" {
			renders++
		}
	})
	p := SurfacePreparer{Producer: staticNativeProducer{}, Store: store}
	result, err := p.PrepareSurface(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	if renders != 1 || !bytes.Equal(result.Body, native.Body.Bytes()) || result.Status != native.Code || result.MediaType != native.Header().Get("Content-Type") || preparedResponseHeader(result, fragmentcache.HeaderCacheControl) != native.Header().Get("Cache-Control") {
		t.Fatal("detached native deck parity/adaptation changed", err, renders, result.Status, result.MediaType)
	}
	if spec.OwnedInputs.(staticNativeInputs).DeckDelivery != staticDeckDeliveryPolicy() {
		t.Fatal("native static validator adaptation changed")
	}
	key, err := captured.Key()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.EnsurePersist(ctx, key, result); err != nil {
		t.Fatal(err)
	}
	reopened, err := fragmentcache.Open(cacheRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	p.Cache = reopened
	renders = 0
	hit, err := p.PrepareSurface(ctx, spec)
	if err != nil || renders != 0 || !bytes.Equal(hit.Body, result.Body) || hit.OutputDigest != result.OutputDigest || !reflect.DeepEqual(hit.descriptor, result.descriptor) {
		t.Fatal("source-free normal-store hit projected or changed deck", err, renders)
	}

	t.Logf("actual nonempty /decks bytes/status/media/no-cache preserved; source-free original-owner reopen hit render=%d; peer deprecation and actual asset/history closure retained", renders)
}

func TestSharedReconcileDecksEarlyAfterHomeBeforeHeldProduct(t *testing.T) {
	selection, repo, native := sharedDecksFixture(t)
	t.Setenv(fragmentcache.DirEnv, t.TempDir())
	a := &app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t), shared: fragmentcache.SharedOptions{UploadBucket: "test-bucket"}}
	remote := newWatchS3()
	var home, deck, dep, assets atomic.Int32
	var first atomic.Bool
	held := make(chan struct{})
	hooks := &sharedNativeCaptureHooks{product: func(ctx context.Context, _ SelectedSnapshot, _ SurfaceRequest, _ *relatedReviewIndex) (ProductPageContent, error) {
		if first.CompareAndSwap(false, true) {
			close(held)
		}
		<-ctx.Done()
		return ProductPageContent{}, ctx.Err()
	}}
	ctx, cancel := context.WithCancel(context.WithValue(t.Context(), sharedNativeCaptureHooksKey{}, hooks))
	defer cancel()
	a.sharedWatch = &sharedWatchHooks{publish: remote.publish(a.shared), unitReady: func(_ context.Context, v CapturedViewContext, spec SurfaceSpec, result PrepareResult) error {
		if spec.Kind == SurfacePageShell && spec.LogicalPath == "/" {
			home.Add(1)
		}
		if spec.Kind == SurfaceDeprecationRead {
			dep.Add(1)
		}
		if result.Asset != nil {
			assets.Add(1)
		}
		if spec.LogicalPath == "/decks" {
			if home.Load() == 0 {
				return fmt.Errorf("native deck became ready before HOME")
			}
			if !bytes.Equal(result.Body, native.Body.Bytes()) || preparedResponseHeader(result, fragmentcache.HeaderCacheControl) != "no-cache" {
				return fmt.Errorf("early native deck changed actual bytes/header")
			}
			key, _ := v.Snapshot.Key()
			entry, _ := fragmentcache.SharedEntryKey(key, spec.Surface)
			remote.mu.Lock()
			_, accepted := remote.objects[entry]
			remote.mu.Unlock()
			if !accepted {
				return fmt.Errorf("native deck callback preceded origin acceptance")
			}
			deck.Add(1)
		}
		return nil
	}}
	done := make(chan error, 1)
	go func() { done <- a.prepareSharedSelection(ctx, selection) }()
	watchReceive(t, held)
	if home.Load() == 0 || deck.Load() != 1 || dep.Load() == 0 || assets.Load() == 0 {
		cancel()
		watchReceive(t, done)
		t.Fatal("held unrelated product gated early HOME/decks/native closure", home.Load(), deck.Load(), dep.Load(), assets.Load())
	}
	cancel()
	err := watchReceive(t, done)
	if !errors.Is(err, context.Canceled) {
		t.Fatal("held owner cancellation not preserved", err)
	}
	t.Logf("native HOME then /decks accepted before held product; peer dep=%d actual assets=%d", dep.Load(), assets.Load())
}
