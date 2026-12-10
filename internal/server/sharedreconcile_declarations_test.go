package server

import (
	"context"
	"errors"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func TestSharedReconcileDeclarationsPrecedeEveryDemandOwnerAndRender(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	declarations, captures, renders, bindings := 0, 0, 0, 0
	ctx = context.WithValue(ctx, surfaceRenderObserverKey{}, func(surfaceRenderEvent) { renders++ })
	ctx = context.WithValue(ctx, sharedNativeCaptureHooksKey{}, &sharedNativeCaptureHooks{product: func(ctx context.Context, selected SelectedSnapshot, request SurfaceRequest, related *relatedReviewIndex) (ProductPageContent, error) {
		captures++
		return CaptureSelectedProductPage(ctx, selected, request, related)
	}})
	a.sharedWatch = &sharedWatchHooks{
		declareSurfaces: func(_ context.Context, view CapturedViewContext, needs []CatalogSurface) error {
			declarations++
			if captures != 0 || renders != 0 || bindings != 0 || len(needs) == 0 || len(needs) > sharedReconcileLimit {
				t.Error("declarations required demand work", captures, renders, bindings, len(needs))
			}
			if view.Snapshot.FactsReceipt == "" {
				t.Error("declarations lost captured native context")
			}
			kinds := map[SurfaceKind]bool{}
			for _, need := range needs {
				kinds[sharedTestPage(need.Request).Kind] = true
				if _, err := need.Request.canonical(); err != nil {
					return err
				}
				if need.Asset != nil {
					t.Error("declaration invented asset completion metadata")
				}
			}
			for _, kind := range []SurfaceKind{SurfaceNarrative, SurfaceDirectoryPage, SurfaceProductPage, SurfaceTechnicalPage, SurfacePlanPage, SurfaceReviewPage} {
				if !kinds[kind] {
					t.Error("missing metadata-known native family", kind)
				}
			}
			cancel()
			return nil
		},
		publish: func(context.Context, fragmentcache.SnapshotContext, fragmentcache.Descriptor, []byte) error {
			t.Error("declaration required native publication")
			return nil
		},
		unitReady: func(context.Context, CapturedViewContext, SurfaceSpec, PrepareResult) error { bindings++; return nil },
	}
	err := a.prepareSharedSelection(ctx, watchObserved(t, a))
	if !errors.Is(err, context.Canceled) || declarations != 1 || captures != 0 || renders != 0 || bindings != 0 {
		t.Fatal("factory declaration was not before demand traversal", err, declarations, captures, renders, bindings)
	}
}

func TestSharedReconcileDeclaredPrimarySelectorsMatchNativeCatalog(t *testing.T) {
	f := newServerReviewFixture(t)
	addServerPlan(t, f.root, "declarations")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Native declaration parity")
	a := &app{root: f.root, sourceDir: f.repo, shared: fragmentcache.SharedOptions{UploadBucket: "test-bucket"}}
	selection, err := resolveSelectedNativeSelection(t.Context(), watchObserved(t, a))
	if err != nil {
		t.Fatal(err)
	}
	matched := 0
	err = ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		facts, err := captureSelectedNativeFacts(ctx, s)
		if err != nil {
			return err
		}
		if err = bindSelectedNativeFacts(&s, &facts); err != nil {
			return err
		}
		return withSelectedNativeCatalog(ctx, s, facts, func(ctx context.Context, p SurfaceProducer, catalog ReadSurfaceCatalog) error {
			n := p.(*selectedNativeCatalog)
			needs, err := n.DeclaredSurfaces(ctx)
			if err != nil {
				return err
			}
			if len(n.capture.registry.specs) != 0 {
				t.Fatal("structural declarations described native bodies")
			}
			declared := map[string]bool{}
			for _, need := range needs {
				key, err := need.Request.canonical()
				if err != nil {
					return err
				}
				declared[string(key)] = true
			}
			return catalog.EnumerateReadSurfaces(ctx, s.View, func(surface CatalogSurface) error {
				switch sharedTestPage(surface.Request).Kind {
				case SurfaceDirectoryPage, SurfaceProductPage, SurfacePlanPage, SurfaceReviewPage, SurfaceTechnicalPage:
				default:
					return nil
				}
				key, err := surface.Request.canonical()
				if err != nil {
					return err
				}
				if !declared[string(key)] {
					t.Error("metadata declaration omitted native structural request", string(key))
				} else {
					matched++
				}
				return nil
			})
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if matched < 10 {
		t.Fatal("native structural parity fixture did not exercise pages", matched)
	}
	t.Logf("metadata declarations matched %d actual native primary page selectors, including Plan and saved review", matched)
}

func sharedTestPage(request SurfaceRequest) SurfaceRequest {
	if args, ok := request.CanonicalArgs.(PageShellArgs); ok {
		return args.Page
	}
	return request
}
