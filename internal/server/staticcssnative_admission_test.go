package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"path"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func staticCSSCompiledNativeFixture(t *testing.T) (*AssetInventory, []PrepareResult) {
	t.Helper()
	inventory := &AssetInventory{}
	a := shellAssets["app.css"]
	add := func(logical string, args AssetArgs, inputs AssetSurfaceInputs) {
		inputs.ResourceURL = logical
		inventory.Assets = append(inventory.Assets, CapturedAsset{Request: assetRequest(SurfaceAsset, logical, args), Inputs: inputs, ResourceURL: logical})
	}
	add(a.Path(), AssetArgs{Package: "native-shell", File: a.name}, AssetSurfaceInputs{Bytes: bytes.Clone(a.body), MediaType: a.contentType, Class: AssetNative, Provenance: AssetNativeShell, Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: fragmentcache.CacheImmutable}}})
	for _, font := range []struct {
		url  string
		read func() ([]byte, string)
	}{{diagram.FontPath, diagram.Font}, {diagram.MonoFontPath, diagram.MonoFont}} {
		body, _ := font.read()
		add(font.url, AssetArgs{Package: "native-font", File: path.Base(font.url)}, AssetSurfaceInputs{Bytes: body, MediaType: "font/ttf", Class: AssetNative, Provenance: AssetNativeFont})
	}
	return inventory, prepareStaticPackageNative(t, inventory)
}

func TestStaticCSSCompiledNativeAdmissionAndPackage(t *testing.T) {
	inventory, native := staticCSSCompiledNativeFixture(t)
	before := make([]PrepareResult, len(native))
	for i, r := range native {
		before[i] = cloneStaticPackageResult(r)
	}
	if !bytes.Equal(native[0].Body, []byte(appStyles)) {
		t.Fatal("fixture is not actual compiled app.css")
	}
	if urls := staticCSSFontURLs(string(native[0].Body)); len(urls) != 1 || urls[0].value != diagram.FontPath {
		t.Fatalf("compiled font contract changed: %+v", urls)
	}
	for _, base := range []string{"/published/", "/reviews/"} {
		root, owner := t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()}
		store, err := fragmentcache.Open(root, owner)
		if err != nil {
			t.Fatal(err)
		}
		p := SurfacePreparer{Store: store}
		projection, err := p.PrepareStaticFonts(t.Context(), native, StaticFontOptions{BasePath: base})
		if err != nil || len(projection.Resources) != 1 {
			t.Fatalf("compiled native CSS not admitted: %v, resources %d", err, len(projection.Resources))
		}
		r := projection.Resources[0]
		dataURL := "data:font/ttf;base64," + base64.StdEncoding.EncodeToString(native[1].Body)
		want := bytes.Replace(native[0].Body, []byte(`url("`+diagram.FontPath+`")`), []byte(`url("`+dataURL+`")`), 1)
		if !bytes.Equal(r.Result.Body, want) || r.Result.OutputDigest == native[0].OutputDigest || r.Result.descriptor.Input == native[0].descriptor.Input || r.Path != base+strings.TrimPrefix(native[0].Asset.ResourceURL, "/") {
			t.Fatal("derived CSS changed native identity or unrelated bytes")
		}
		if _, _, err = staticFontContent(native[0], r); err != nil {
			t.Fatal(err)
		}
		exported, err := prepareStaticExportFonts(t.Context(), SurfacePreparer{}, native, base, nil)
		if err != nil || len(exported.Resources) != 1 || !bytes.Equal(exported.Resources[0].Result.Body, r.Result.Body) {
			t.Fatalf("export font owner skipped compiled CSS: %v", err)
		}
		packages, err := (SurfacePreparer{}).PrepareStaticPackages(t.Context(), inventory, native, StaticPackageOptions{BasePath: base, Fonts: exported.Resources})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, resource := range packages.Resources {
			if resource.Asset.ResourceURL != native[0].Asset.ResourceURL {
				continue
			}
			found = true
			if resource.Kind != StaticPackageFontCSS || resource.FontAdaptation == nil || resource.NativeInput != native[0].descriptor.Input || resource.NativeOutput != native[0].OutputDigest || resource.FontAdaptation.Output != r.Result.OutputDigest {
				t.Fatal("package lost native/derived CSS receipt distinction")
			}
			for _, a := range packages.Artifacts {
				if a.Path == resource.Path && !bytes.Equal(a.Result.Body, want) {
					t.Fatal("package did not serve selected derived CSS")
				}
			}
		}
		if !found {
			t.Fatal("compiled CSS delivery absent")
		}
		key, _ := surfaceContext("compiled-native-css").Key()
		if _, err = p.EnsurePersist(t.Context(), key, r.Result); err != nil {
			t.Fatal(err)
		}
		reopened, err := fragmentcache.Open(root, owner)
		if err != nil {
			t.Fatal(err)
		}
		hits := 0
		lookup := narrativeLookupFunc(func(k fragmentcache.InputKey, s fragmentcache.Surface, r fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
			f, ok := reopened.Lookup(k, s, r)
			if ok {
				hits++
			}
			return f, ok
		})
		again, err := (SurfacePreparer{Cache: lookup}).PrepareStaticFonts(t.Context(), native, StaticFontOptions{BasePath: base})
		if err != nil || hits != 1 || !bytes.Equal(again.Resources[0].Result.Body, want) {
			t.Fatalf("native CSS normal-store reopen failed: %v, hits %d", err, hits)
		}
	}
	if !reflect.DeepEqual(before, native) {
		t.Fatal("native CSS/font bodies/descriptors/keys changed")
	}
}

func TestStaticCSSCompiledNativeUsedFontRefusalBeforeLookup(t *testing.T) {
	for _, name := range []string{"missing", "wrong-provenance", "wrong-media", "wrong-url", "font-body", "parent-body", "nonnative-root"} {
		t.Run(name, func(t *testing.T) {
			inventory, native := staticCSSCompiledNativeFixture(t)
			switch name {
			case "missing":
				native = append(native[:1:1], native[2:]...)
			case "wrong-provenance":
				inventory.Assets[1].Inputs.Provenance = AssetNativeShell
				native = prepareStaticPackageNative(t, inventory)
			case "wrong-media":
				inventory.Assets[1].Inputs.MediaType = "text/plain"
				native = prepareStaticPackageNative(t, inventory)
			case "wrong-url":
				a := &inventory.Assets[1]
				a.ResourceURL = "/_diagram/fonts/other.ttf"
				a.Inputs.ResourceURL = a.ResourceURL
				a.Request = assetRequest(SurfaceAsset, a.ResourceURL, a.Request.CanonicalArgs.(AssetArgs))
				native = prepareStaticPackageNative(t, inventory)
			case "font-body":
				native[1].Body = append(bytes.Clone(native[1].Body), ' ')
			case "parent-body":
				native[0].Body = append(bytes.Clone(native[0].Body), ' ')
			case "nonnative-root":
				inventory.Assets[0].Inputs.Bytes = append(bytes.Clone(inventory.Assets[0].Inputs.Bytes), []byte(`@font-face{font-family:Unknown;src:url('/elsewhere.ttf')}`)...)
				native = prepareStaticPackageNative(t, inventory)
			}
			for _, export := range []bool{false, true} {
				counter := &staticCSSLookupCounter{}
				p := SurfacePreparer{Cache: counter}
				var err error
				if export {
					_, err = prepareStaticExportFonts(context.Background(), p, native, "/published/", nil)
				} else {
					_, err = p.PrepareStaticFonts(context.Background(), native, StaticFontOptions{BasePath: "/published/"})
				}
				if err == nil || counter.calls != 0 {
					t.Fatalf("invalid native font reached lookup: export=%v err=%v lookups=%d", export, err, counter.calls)
				}
			}
		})
	}
}
