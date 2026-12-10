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
