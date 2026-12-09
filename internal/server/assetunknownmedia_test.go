package server

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestAssetInventoryUnknownExtensionPreservesNativeStyleDecision(t *testing.T) {
	for _, name := range []string{"without-extension", "index.unregistered-sagahtml", "index.html"} {
		t.Run(name, func(t *testing.T) {
			selection, repo, target := fragmentWrapperFixture(t, "text/html", name, "<!doctype html><head></head><p id=\"mark\">Native file bytes</p>")
			var inventory *AssetInventory
			var view CapturedViewContext
			err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
				view = selected.View
				var err error
				inventory, err = CaptureAssetInventory(ctx, selected)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			native := map[string]*httptest.ResponseRecorder{}
			for _, scheme := range []string{"", "light", "dark"} {
				response := httptest.NewRecorder()
				newMux(&app{root: selection.SagaRoot, sourceDir: repo}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/f/story/"+name+"?"+slideSchemeParam+"="+scheme, nil))
				native[scheme] = response
			}
			if err = os.RemoveAll(repo); err != nil {
				t.Fatal(err)
			}
			preparer := SurfacePreparer{Producer: AssetSurfaceProducer{Inventory: inventory}}
			found := 0
			for _, asset := range inventory.Assets {
				args := asset.Request.CanonicalArgs.(AssetArgs)
				if args.Package != target || args.File != name {
					continue
				}
				found++
				spec, err := preparer.DescribeSurface(context.Background(), view, asset.Request)
				if err != nil {
					t.Fatal(err)
				}
				result, err := preparer.PrepareSurface(context.Background(), spec)
				if err != nil {
					t.Fatal(err)
				}
				want := native[args.Scheme]
				if result.Status != want.Code || result.MediaType != want.Header().Get("Content-Type") || !bytes.Equal(result.Body, want.Body.Bytes()) {
					t.Fatalf("native %s MIME/style parity lost after source removal", args.Scheme)
				}
				if asset.Inputs.ApplySlideTheme != (name == "index.html") {
					t.Fatal("unknown-extension bytes acquired native-unconsumed theme/font reads")
				}
				if name != "index.html" {
					for _, dependency := range spec.Dependencies {
						if args, ok := dependency.CanonicalArgs.(AssetArgs); ok && args.Package == "native-font" {
							t.Fatal("unstyled native bytes acquired generated-font reads")
						}
					}
				}
			}
			if found != 3 {
				t.Fatal("native visual scheme selections omitted", found)
			}
		})
	}
}
