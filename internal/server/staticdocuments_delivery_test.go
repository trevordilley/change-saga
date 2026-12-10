package server

import (
	"bytes"
	"encoding/json"
	"net/url"
	"path"
	"reflect"
	"testing"
)

func TestStaticDocumentsHTMLDeliveryUsesOrdinaryIndexes(t *testing.T) {
	for _, file := range []string{"entry", "entry.custom", "café %2e entry", "entry.html", "entry.htm"} {
		t.Run(file, func(t *testing.T) {
			raw, _ := staticDocumentAsset(t, file, "text/html; charset=utf-8", []byte(`<!doctype html><h1>Original</h1><img src="sibling.svg">`))
			before := *raw.descriptor
			options := staticDocumentOptions(raw)
			projection, err := (SurfacePreparer{}).PrepareStaticDocuments(t.Context(), []PrepareResult{raw}, options)
			if err != nil {
				t.Fatal(err)
			}
			logical := options.BasePath + raw.Asset.ResourceURL[1:]
			physical := staticDocumentDeliveryPath(logical, raw.MediaType)
			if path.Ext(physical) != ".html" && path.Ext(physical) != ".htm" {
				t.Fatal("wrapper has no ordinary HTML MIME suffix", physical)
			}
			var payload staticDocumentPayload
			if err := json.Unmarshal(projection.Payload.Body, &payload); err != nil {
				t.Fatal(err)
			}
			u, _ := url.Parse(logical)
			if len(payload.Documents) != 1 || payload.Documents[u.Path].BaseURL != logical || !bytes.Equal(payload.Documents[u.Path].Bytes, raw.Body) || !reflect.DeepEqual(*raw.descriptor, before) {
				t.Fatal("delivery changed native bytes, identity or relative resource base")
			}
			if physical != logical {
				p, _ := url.Parse(physical)
				if len(payload.Aliases) != 2 || payload.Aliases[p.Path] != u.Path || payload.Aliases[u.Path+"/"] != u.Path {
					t.Fatal("original/directory/index URLs do not select the same exact native payload")
				}
			} else if len(payload.Aliases) != 0 {
				t.Fatal("ordinary HTML names acquired unnecessary aliases")
			}
			found := false
			for _, artifact := range projection.Artifacts {
				if artifact.Kind == StaticDocumentWrapper {
					found = true
					if artifact.Path != physical {
						t.Fatal("wrapper copied to a different publication URL", artifact.Path)
					}
				}
			}
			if !found {
				t.Fatal("missing isolated HTML delivery")
			}
		})
	}
}

func TestStaticPackagesNativeSVGDeliveryHasImageSuffix(t *testing.T) {
	inventory := staticSchemeFixture(t)
	for i := range inventory.Assets {
		asset := &inventory.Assets[i]
		asset.ResourceURL = "/reviews/pr-7/visual/queue"
		asset.Inputs.ResourceURL = asset.ResourceURL
		asset.Request.LogicalPath = asset.ResourceURL
	}
	native := prepareStaticPackageNative(t, inventory)
	packages, err := (SurfacePreparer{}).PrepareStaticPackages(t.Context(), inventory, native, StaticPackageOptions{BasePath: "/repo/", SchemeVariants: []string{"", "light", "dark"}})
	if err != nil {
		t.Fatal(err)
	}
	_, navigation := staticSchemeNavigation(t, inventory, native, packages, "/repo/")
	if len(navigation.Config.Resources) != 3 {
		t.Fatal("missing exact native scheme deliveries")
	}
	for _, resource := range navigation.Config.Resources {
		if resource.ResourceURL != "/reviews/pr-7/visual/queue" || path.Ext(resource.Path) != ".svg" || path.Ext(resource.ActiveOpenPath) != ".html" {
			t.Fatal("synthetic native SVG URL lacks a MIME-safe image and isolated document delivery", resource)
		}
	}
}
