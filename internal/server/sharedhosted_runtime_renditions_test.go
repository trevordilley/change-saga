package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func TestSharedHostedRuntimeCompletedNativeRenditions(t *testing.T) {
	selection, _, _ := sharedDecksFixture(t)
	client := newHostedPublishClient()
	stop := errors.New("actual native rendition group accepted")
	ctx := context.WithValue(t.Context(), sharedNativeCaptureHooksKey{}, &sharedNativeCaptureHooks{product: func(context.Context, SelectedSnapshot, SurfaceRequest, *relatedReviewIndex) (ProductPageContent, error) {
		return ProductPageContent{}, fmt.Errorf("unrelated product must not gate ready slide renditions")
	}})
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
		return withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, producer SurfaceProducer, catalog ReadSurfaceCatalog) error {
			native := producer.(*selectedNativeCatalog)
			p := SurfacePreparer{Producer: producer, Store: store}
			runtime, err := newSharedHostedRuntime(ctx, selected.View, native, p, fragmentcache.SharedOptions{UploadBucket: "test-bucket"}, client)
			if err != nil {
				return err
			}
			native.selectSurface = runtime.selectSurface
			return catalog.EnumerateReadSurfaces(ctx, selected.View, func(surface CatalogSurface) error {
				if surface.Request.Kind != SurfaceAsset && surface.Request.Kind != SurfaceVisual {
					return nil
				}
				spec, err := producer.DescribeSurface(ctx, selected.View, surface.Request)
				if err != nil {
					return err
				}
				result, err := p.PrepareSurface(ctx, spec)
				if err != nil {
					return err
				}
				if _, err = p.EnsurePersist(ctx, runtime.projection.Context, result); err != nil {
					return err
				}
				err = runtime.unitReady(ctx, selected.View, spec, result)
				if errors.Is(err, ErrSurfaceNotCompleted) {
					return nil
				}
				if err != nil {
					return err
				}
				if result.Asset == nil || !strings.HasPrefix(result.Asset.ResourceURL, "/f/") || result.MediaType != "image/svg+xml" {
					return nil
				}
				found := map[string]bool{}
				for _, asset := range native.assets.Assets {
					args := asset.Request.CanonicalArgs.(AssetArgs)
					if asset.ResourceURL != result.Asset.ResourceURL || args.Package != result.Asset.Selection.Package || args.File != result.Asset.Selection.File {
						continue
					}
					declaration, err := runtime.declaration(ctx, asset.Request)
					if err != nil {
						return err
					}
					key, _ := sharedHostedRuntimeKey(declaration.Declaration.Route.ReceiptURL)
					object, exists := client.objects[key]
					if !exists {
						return fmt.Errorf("completed rendition %q waits for another whole catalog sweep", args.Scheme)
					}
					var ready SharedHostedReadyReceipt
					if err = json.Unmarshal(object.body, &ready); err != nil || ready.Key != declaration.Declaration.Route.Key {
						return fmt.Errorf("wrong rendition readiness: %v", err)
					}
					found[args.Scheme] = true
				}
				if len(found) != 3 || !found[""] || !found["light"] || !found["dark"] {
					return fmt.Errorf("actual native rendition coverage differs: %v", found)
				}
				return stop
			})
		})
	})
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
}
