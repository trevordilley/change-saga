package server

import (
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
)

func TestStaticClosureHTMLSchemeDeliveryReceipts(t *testing.T) {
	inventory := staticSchemeFixture(t)
	for i := range inventory.Assets {
		asset := &inventory.Assets[i]
		args := asset.Request.CanonicalArgs.(AssetArgs)
		args.File = "themed.html"
		asset.Inputs.Bytes = []byte(`<!doctype html><p style="color:var(--ink)">Native themed HTML</p>`)
		asset.Inputs.Source.Digest = coderef.DigestBytes(asset.Inputs.Bytes)
		asset.Inputs.MediaType = "text/html"
		asset.ResourceURL = "/f/themed/themed.html"
		asset.Inputs.ResourceURL = asset.ResourceURL
		asset.Request = assetRequest(SurfaceAsset, asset.ResourceURL, args)
	}
	native := prepareStaticPackageNative(t, inventory)
	packages, err := (SurfacePreparer{}).PrepareStaticPackages(t.Context(), inventory, native, StaticPackageOptions{BasePath: "/repo/", SchemeVariants: []string{"", "light", "dark"}})
	if err != nil {
		t.Fatal(err)
	}
	requests, navigation := staticSchemeNavigation(t, inventory, native, packages, "/repo/")
	resources := append(append([]StaticPackageResource{}, packages.Resources...), packages.SchemeVariants...)
	if len(resources) != 3 || len(navigation.Config.Resources) != 3 {
		t.Fatal("fixture must retain each exact native rendition")
	}
	for _, resource := range resources {
		if resource.Path != "/repo/f/themed/themed.html" || resource.ActiveOpenPath != resource.Path {
			t.Fatal("HTML rendition lost its shared native wrapper route")
		}
	}
	publication := staticExportPublication{BasePath: "/repo/", PackageResources: resources, Requests: requests.Config, Navigation: navigation.Config}
	for _, entry := range requests.Config.Entries {
		for _, result := range native {
			if entry.ExpectedInput == result.descriptor.Input {
				publication.Native.Objects = append(publication.Native.Objects, StaticManifestObject{Selector: entry.Selector, ExpectedInput: entry.ExpectedInput, Descriptor: entry.Descriptor, Asset: result.Asset})
			}
		}
	}
	verify := func(p staticExportPublication) []StaticClosureIssue {
		v := staticClosureVerifier{p: p, entries: map[string]StaticRequestEntry{}}
		for _, entry := range requests.Config.Entries {
			v.entries[entry.Selector] = entry
		}
		v.verifyPackageFonts()
		return v.report.Issues
	}
	if issues := verify(publication); len(issues) != 0 {
		t.Fatalf("exact shared-path theme receipts refused: %+v", issues)
	}
	for _, test := range []struct {
		name string
		edit func(*staticExportPublication)
	}{
		{"duplicate-source", func(p *staticExportPublication) {
			p.PackageResources = append(p.PackageResources, p.PackageResources[0])
		}},
		{"missing-rendition", func(p *staticExportPublication) { p.PackageResources = p.PackageResources[:2] }},
		{"wrong-source-output", func(p *staticExportPublication) {
			p.PackageResources[1].NativeOutput = p.PackageResources[0].NativeOutput
		}},
		{"wrong-native-metadata", func(p *staticExportPublication) { p.PackageResources[1].Asset.Selection.Scheme = "dark" }},
		{"duplicate-navigation", func(p *staticExportPublication) { p.Navigation.Resources[1] = p.Navigation.Resources[0] }},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := publication
			changed.PackageResources = append([]StaticPackageResource{}, publication.PackageResources...)
			changed.Navigation.Resources = append([]StaticNavigationResource{}, publication.Navigation.Resources...)
			test.edit(&changed)
			if issues := verify(changed); len(issues) == 0 {
				t.Fatal("inexact rendition receipt accepted")
			}
		})
	}
}
