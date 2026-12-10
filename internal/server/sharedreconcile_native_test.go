package server

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func TestSharedReconcileLazyProductOwnerHeldAfterProseOriginAcceptance(t *testing.T) {
	for _, fail := range []bool{false, true} {
		name := "held"
		if fail {
			name = "failed"
		}
		t.Run(name, func(t *testing.T) {
			a, _, _ := watchNarrativeFixture(t)
			remote := newWatchS3()
			held := make(chan struct{})
			release := make(chan struct{})
			var once atomic.Bool
			var prose atomic.Int32
			a.sharedWatch = &sharedWatchHooks{publish: func(ctx context.Context, c fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
				if err := remote.publish(a.shared)(ctx, c, d, b); err != nil {
					return err
				}
				if d.Surface.Representation == "narrative-html" {
					prose.Add(1)
				}
				return nil
			}}
			hooks := &sharedNativeCaptureHooks{product: func(ctx context.Context, s SelectedSnapshot, r SurfaceRequest, related *relatedReviewIndex) (ProductPageContent, error) {
				first := once.CompareAndSwap(false, true)
				if first {
					close(held)
					select {
					case <-release:
					case <-ctx.Done():
						return ProductPageContent{}, ctx.Err()
					}
				}
				// The real existing selected product owner acquires this selection; no
				// replacement catalog, renderer or prepared spec is injected.
				content, err := CaptureSelectedProductPage(ctx, s, r, related)
				if err == nil && first && fail {
					return ProductPageContent{}, errors.New("product owner capture unavailable after native acquisition")
				}
				return content, err
			}}
			ctx, cancel := context.WithCancel(context.WithValue(t.Context(), sharedNativeCaptureHooksKey{}, hooks))
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- a.prepareSharedSelection(ctx, watchObserved(t, a)) }()
			watchReceive(t, held)
			if prose.Load() != 2 {
				cancel()
				close(release)
				watchReceive(t, done)
				t.Fatalf("product owner acquisition blocked actual prose publication: %d", prose.Load())
			}
			remote.mu.Lock()
			entries := 0
			for key := range remote.objects {
				if strings.HasSuffix(key, "/entry") {
					entries++
				}
			}
			remote.mu.Unlock()
			if entries < 2 {
				t.Fatal("prose callback did not reach the conditional destination", entries)
			}
			close(release)
			err := watchReceive(t, done)
			if fail {
				if err == nil || !strings.Contains(err.Error(), "product owner capture unavailable") {
					t.Fatal("lost concrete product owner failure", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			t.Logf("native product owner %s: both prose entries accepted before release; ready origin entries before product=%d", name, entries)
		})
	}
}

func TestSharedReconcileLazyCatalogStopDoesNotAcquireProductOwner(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	selection, err := resolveSelectedNativeSelection(t.Context(), watchObserved(t, a))
	if err != nil {
		t.Fatal(err)
	}
	stop := errors.New("prose caller finished")
	acquired := 0
	ctx := context.WithValue(t.Context(), sharedNativeCaptureHooksKey{}, &sharedNativeCaptureHooks{product: func(ctx context.Context, s SelectedSnapshot, r SurfaceRequest, related *relatedReviewIndex) (ProductPageContent, error) {
		acquired++
		return CaptureSelectedProductPage(ctx, s, r, related)
	}})
	err = ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, s SelectedSnapshot) error {
		facts, err := captureSelectedNativeFacts(ctx, s)
		if err != nil {
			return err
		}
		if err = bindSelectedNativeFacts(&s, &facts); err != nil {
			return err
		}
		return withSelectedNativeCatalog(ctx, s, facts, func(ctx context.Context, _ SurfaceProducer, catalog ReadSurfaceCatalog) error {
			return catalog.EnumerateReadSurfaces(ctx, s.View, func(surface CatalogSurface) error {
				if surface.Request.Kind != SurfaceNarrative {
					t.Error("first ready unit was not independent prose", surface.Request.Kind)
				}
				return stop
			})
		})
	})
	if !errors.Is(err, stop) || acquired != 0 {
		t.Fatal("early catalog caller acquired product inputs", err, acquired)
	}
}

func TestSharedReconcileLazyProductDemandMatchesEagerNativeCodeInputs(t *testing.T) {
	root, repo := termSaga(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	commitServerDocumentation(t, root)
	a := &app{root: root, sourceDir: repo, template: serverTemplate(t), shared: fragmentcache.SharedOptions{UploadBucket: "test-bucket"}}
	selection, err := resolveSelectedNativeSelection(t.Context(), watchObserved(t, a))
	if err != nil {
		t.Fatal(err)
	}
	request := ProductPageRequest(ProductPageArgs{Kind: DirectoryTerm, ID: "testtaker"})
	captures := 0
	ctx := context.WithValue(t.Context(), sharedNativeCaptureHooksKey{}, &sharedNativeCaptureHooks{product: func(ctx context.Context, s SelectedSnapshot, r SurfaceRequest, related *relatedReviewIndex) (ProductPageContent, error) {
		captures++
		if r.LogicalPath != request.LogicalPath {
			t.Error("acquired unselected product code", r.LogicalPath)
		}
		return CaptureSelectedProductPage(ctx, s, r, related)
	}})
	err = ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, s SelectedSnapshot) error {
		facts, err := captureSelectedNativeFacts(ctx, s)
		if err != nil {
			return err
		}
		if err = bindSelectedNativeFacts(&s, &facts); err != nil {
			return err
		}
		dirs, err := CaptureSelectedDirectories(ctx, s, facts.Newness)
		if err != nil {
			return err
		}
		eager, err := CaptureSelectedProductPages(ctx, s, dirs, facts.RelatedReviews)
		if err != nil {
			return err
		}
		want, err := eager.Content(request)
		if err != nil {
			return err
		}
		expected, err := want.canonicalSurfaceInputs()
		if err != nil {
			return err
		}
		return withSelectedNativeCatalog(ctx, s, facts, func(ctx context.Context, p SurfaceProducer, _ ReadSurfaceCatalog) error {
			n := p.(*selectedNativeCatalog)
			spec, err := describeStaticNative(ctx, s.View, staticCorePageProducer{shell: n.capture.pages[SurfaceProductPage]}, request)
			if err != nil {
				return err
			}
			got := spec.OwnedInputs.(pageShellInputs).content.(ProductPageContent)
			values, err := got.canonicalSurfaceInputs()
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(values, expected) {
				return errors.New("demand product inputs differ from strict eager native owner")
			}
			if len(got.code) == 0 {
				return errors.New("native selected term code was omitted")
			}
			if captures != 1 {
				return fmt.Errorf("one demand described %d product selections", captures)
			}
			t.Log("one real term-code demand: exact canonical inputs match eager native owner; no unrelated product selection captured")
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSharedReconcileLazyCompetingAssetExpectationBeforeYield(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	selection, err := resolveSelectedNativeSelection(t.Context(), watchObserved(t, a))
	if err != nil {
		t.Fatal(err)
	}
	badUnits, siblings := 0, 0
	err = ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		facts, err := captureSelectedNativeFacts(ctx, s)
		if err != nil {
			return err
		}
		return withSelectedNativeCatalog(ctx, s, facts, func(ctx context.Context, p SurfaceProducer, catalog ReadSurfaceCatalog) error {
			n := p.(*selectedNativeCatalog)
			// Acquiring an explicit asset is deliberate here; ordinary prose callers
			// do not acquire this inventory merely to create or enter the catalog.
			request := assetRequest(SurfaceAsset, "/app.js", AssetArgs{Package: "native-shell", File: "app.js"})
			if err := n.acquireRequest(ctx, request); err != nil {
				return err
			}
			if len(n.assets.Assets) == 0 {
				return errors.New("native asset fixture is empty")
			}
			duplicate := n.assets.Assets[0]
			key, err := duplicate.Request.canonical()
			if err != nil {
				return err
			}
			duplicate.Inputs.Bytes = append(append([]byte{}, duplicate.Inputs.Bytes...), []byte("conflicting native expectation")...)
			n.assets.Assets = append(n.assets.Assets, duplicate)
			return catalog.EnumerateReadSurfaces(ctx, s.View, func(surface CatalogSurface) error {
				actual, err := surface.Request.canonical()
				if err != nil {
					return err
				}
				if string(actual) == string(key) {
					badUnits++
				} else {
					siblings++
				}
				return nil
			})
		})
	})
	if err == nil || !strings.Contains(err.Error(), "incompatible expected inputs") || badUnits != 0 || siblings == 0 {
		t.Fatal("lazy acquisition hid competing native asset inputs", err, badUnits, siblings)
	}
}

func TestSharedReconcileSelectionBeforeFailedOwnerRecoversOriginalRequest(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	remote := newWatchS3()
	selected := map[string]int{}
	var target SurfaceRequest
	targetKey, originalLink := "", ""
	var contextKey fragmentcache.ContextKey
	pass, captures, bindings := 1, 0, 0
	declarationCalls := 0
	declared := map[string]bool{}
	var firstDeclarations []CatalogSurface
	fail := true
	a.sharedWatch = &sharedWatchHooks{
		declareSurfaces: func(_ context.Context, _ CapturedViewContext, needs []CatalogSurface) error {
			declarationCalls++
			if captures != pass-1 || bindings != 0 {
				t.Error("declarations waited for a demand owner or binding")
			}
			declared = map[string]bool{}
			products := 0
			for _, need := range needs {
				key, err := need.Request.canonical()
				if err != nil {
					return err
				}
				if declared[string(key)] || need.Use != ReadSurfaceUtility || need.Asset != nil {
					t.Error("invalid/duplicate pre-Describe declaration")
				}
				declared[string(key)] = true
				if sharedTestPage(need.Request).Kind == SurfaceProductPage {
					products++
				}
			}
			if products < 2 {
				t.Error("declaration froze at first owner rather than including later product selectors", products)
			}
			if pass == 1 {
				firstDeclarations = needs
			} else if !reflect.DeepEqual(firstDeclarations, needs) {
				t.Error("owner recovery changed immutable structural declaration selectors")
			}
			return nil
		},
		selectSurface: func(_ context.Context, view CapturedViewContext, surface CatalogSurface) error {
			if surface.Use != ReadSurfaceUtility || surface.Asset != nil {
				t.Error("pre-Describe invented completion metadata", surface)
			}
			key, err := surface.Request.canonical()
			if err != nil {
				return err
			}
			id := string(key)
			if selected[id] == pass {
				t.Error("duplicate typed selection in one pass", id)
			}
			selected[id] = pass
			if sharedTestPage(surface.Request).Kind == SurfaceProductPage && !declared[id] {
				t.Error("product selection was absent from pre-owner declaration")
			}
			if sharedTestPage(surface.Request).Kind == SurfaceProductPage && targetKey == "" {
				target, targetKey = surface.Request, id
				if _, ok := sharedTestPage(target).CanonicalArgs.(ProductPageArgs); !ok {
					t.Error("lost concrete native product args")
				}
				logical, err := NativeStaticRequest(target)
				if err != nil {
					return err
				}
				originalLink = logical.Path + "?" + logical.Query.Encode()
				contextKey, err = view.Snapshot.Key()
				if err != nil {
					return err
				}
			}
			return nil
		},
		publish: remote.publish(a.shared),
		unitReady: func(_ context.Context, view CapturedViewContext, spec SurfaceSpec, result PrepareResult) error {
			key, err := spec.SurfaceRequest.canonical()
			if err != nil {
				return err
			}
			if string(key) != targetKey {
				return nil
			}
			if fail {
				t.Error("failed owner was bound to immutable ready inputs")
			}
			bindings++
			if selected[targetKey] != pass || spec.InputFingerprint == "" || result.descriptor == nil || result.descriptor.Input != spec.InputFingerprint {
				t.Error("binding did not follow the original typed admission")
			}
			actualKey, _ := view.Snapshot.Key()
			if actualKey != contextKey {
				t.Error("recovery changed captured context")
			}
			logical, err := NativeStaticRequest(spec.SurfaceRequest)
			if err != nil {
				return err
			}
			if logical.Path+"?"+logical.Query.Encode() != originalLink || !reflect.DeepEqual(spec.SurfaceRequest, target) {
				t.Error("recovery replaced the failed original link/typed request")
			}
			entry, _ := fragmentcache.SharedEntryKey(actualKey, spec.Surface)
			remote.mu.Lock()
			_, accepted := remote.objects[entry]
			remote.mu.Unlock()
			if !accepted {
				t.Error("immutable binding preceded native origin acceptance")
			}
			return nil
		},
	}
	hooks := &sharedNativeCaptureHooks{product: func(ctx context.Context, snapshot SelectedSnapshot, request SurfaceRequest, related *relatedReviewIndex) (ProductPageContent, error) {
		key, err := PageShellRequest(request, RepresentationFull, PageStaticReadOnly).canonical()
		if err != nil {
			return ProductPageContent{}, err
		}
		if declarationCalls != pass {
			t.Error("native owner preceded complete structural declaration callback")
		}
		if selected[string(key)] != pass {
			t.Error("native product owner ran before exact typed selection callback")
		}
		content, err := CaptureSelectedProductPage(ctx, snapshot, request, related)
		if string(key) == targetKey {
			captures++
			if fail && err == nil {
				return ProductPageContent{}, errors.New("native product acquisition failed after typed admission")
			}
		}
		return content, err
	}}
	ctx := context.WithValue(t.Context(), sharedNativeCaptureHooksKey{}, hooks)
	selection := watchObserved(t, a)
	if err := a.prepareSharedSelection(ctx, selection); err == nil || !strings.Contains(err.Error(), "native product acquisition failed") {
		t.Fatal("owner failure was hidden", err)
	}
	if targetKey == "" || selected[targetKey] != 1 || captures != 1 || bindings != 0 {
		t.Fatal("failed native owner lost its pending typed request", targetKey, captures, bindings)
	}
	fail = false
	pass = 2
	if err := a.prepareSharedSelection(ctx, selection); err != nil {
		t.Fatal(err)
	}
	if selected[targetKey] != 2 || captures != 2 || bindings != 1 || declarationCalls != 2 {
		t.Fatal("same original selector did not recover", captures, bindings)
	}
	t.Logf("pre-Describe typed need survived failed native owner and later bound exact inputs at original link %s, same captured context", originalLink)
}

func TestSharedReconcileSelectionCancellationDoesNotAcquireNextOwner(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	selected, captures := 0, 0
	a.sharedWatch = &sharedWatchHooks{
		selectSurface: func(_ context.Context, _ CapturedViewContext, surface CatalogSurface) error {
			if sharedTestPage(surface.Request).Kind == SurfaceProductPage {
				selected++
				cancel()
			}
			return nil
		},
		publish: func(context.Context, fragmentcache.SnapshotContext, fragmentcache.Descriptor, []byte) error {
			return nil
		},
	}
	ctx = context.WithValue(ctx, sharedNativeCaptureHooksKey{}, &sharedNativeCaptureHooks{product: func(ctx context.Context, snapshot SelectedSnapshot, request SurfaceRequest, related *relatedReviewIndex) (ProductPageContent, error) {
		captures++
		return CaptureSelectedProductPage(ctx, snapshot, request, related)
	}})
	err := a.prepareSharedSelection(ctx, watchObserved(t, a))
	if !errors.Is(err, context.Canceled) || selected != 1 || captures != 0 {
		t.Fatal("canceled selection callback started its owner", err, selected, captures)
	}
}
