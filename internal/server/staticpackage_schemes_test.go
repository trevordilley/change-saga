package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
)

func staticSchemeFixture(t *testing.T) *AssetInventory {
	t.Helper()
	source := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40" viewBox="10 20 80 40"><rect id="ink" x="10" y="20" width="80" height="40" fill="var(--ink)"/><script>window.svgRan=true;try{parent.document.body.dataset.escaped='yes';window.parentBlocked=false}catch{window.parentBlocked=true}</script></svg>`)
	if visualPaperBytes("image/svg+xml", source) {
		t.Fatal("fixture must exercise native themed, non-paper visual")
	}
	inventory := &AssetInventory{}
	for _, scheme := range []string{"", "light", "dark"} {
		args := AssetArgs{Package: "themed", File: "themed.svg", Scheme: scheme}
		inputs := authoredAssetInputs("image/svg+xml", source, AssetSourceIdentity{Path: "original/themed.svg", Commit: "exact-pin", Object: "exact-object", Digest: coderef.DigestBytes(source)}, AssetRepositoryPrototype)
		inputs.ResourceURL = "/f/themed/themed.svg"
		inputs.ApplySlideTheme = true
		inventory.Assets = append(inventory.Assets, CapturedAsset{Request: assetRequest(SurfaceAsset, inputs.ResourceURL, args), Inputs: inputs, ResourceURL: inputs.ResourceURL})
	}
	return inventory
}

func TestStaticSchemeSingleSelectionCompatibility(t *testing.T) {
	inventory := staticSchemeFixture(t)
	native := prepareStaticPackageNative(t, inventory)
	if bytes.Equal(native[1].Body, native[2].Body) || !bytes.Contains(native[1].Body, []byte("color-scheme:light")) || !bytes.Contains(native[2].Body, []byte("color-scheme:dark")) {
		t.Fatal("native producer did not produce real light/dark bytes")
	}
	projection, err := (SurfacePreparer{}).PrepareStaticPackages(t.Context(), inventory, native, StaticPackageOptions{BasePath: "/org/repo/"})
	if err != nil {
		t.Fatal(err)
	}
	var payload staticDocumentPayload
	if err = json.Unmarshal(projection.Documents.Payload.Body, &payload); err != nil {
		t.Fatal(err)
	}
	for _, entry := range payload.Documents {
		if !bytes.Equal(entry.Bytes, native[0].Body) {
			t.Fatal("unexpected selected source")
		}
		t.Logf("reproduced: wrapper contains only OS-following bytes (%d), explicit light=%d dark=%d bytes absent as selections", len(entry.Bytes), len(native[1].Body), len(native[2].Body))
	}
	changed := staticSchemeFixture(t)
	changed.Assets[2].Inputs.Bytes = append(bytes.Clone(changed.Assets[2].Inputs.Bytes), []byte("<!-- dark-only change -->")...)
	changed.Assets[2].Inputs.Source.Digest = coderef.DigestBytes(changed.Assets[2].Inputs.Bytes)
	changedNative := prepareStaticPackageNative(t, changed)
	again, err := (SurfacePreparer{}).PrepareStaticPackages(t.Context(), changed, changedNative, StaticPackageOptions{BasePath: "/org/repo/"})
	if err != nil || !reflect.DeepEqual(projection, again) {
		t.Fatal("unrequested variant invalidated single-selection packaging", err)
	}

}

func TestStaticSchemeVariantsExactBodiesReopenAndInvalidation(t *testing.T) {
	inventory := staticSchemeFixture(t)
	native := prepareStaticPackageNative(t, inventory)
	options := StaticPackageOptions{BasePath: "/org/repo/", SchemeVariants: []string{"dark", "", "light"}}
	owner := fragmentcache.CacheOwner{SagaRoot: t.TempDir()}
	root := t.TempDir()
	cache, err := fragmentcache.Open(root, owner)
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Store: cache}
	first, err := p.PrepareStaticPackages(t.Context(), inventory, native, options)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Resources) != 1 || len(first.SchemeVariants) != 2 {
		t.Fatal("lost finite selected renditions")
	}
	var payload staticDocumentPayload
	if err = json.Unmarshal(first.Documents.Payload.Body, &payload); err != nil {
		t.Fatal(err)
	}
	for _, data := range payload.Documents {
		if len(data.Variants) != 3 {
			t.Fatal("inert payload does not bind three exact bodies")
		}
		for _, raw := range native {
			if !bytes.Equal(data.Variants[raw.Asset.Selection.Scheme].Bytes, raw.Body) {
				t.Fatal("native scheme bytes changed")
			}
		}
	}
	for _, r := range first.SchemeVariants {
		if r.Path == first.Resources[0].Path || r.ActiveOpenPath != first.Resources[0].ActiveOpenPath {
			t.Fatal("passive paths/shared isolated URL differ")
		}
	}
	key, _ := surfaceContext("scheme-variants").Key()
	for _, r := range append(native, staticPackageResults(first)...) {
		if _, err = p.EnsurePersist(t.Context(), key, r); err != nil {
			t.Fatal(err)
		}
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
	again, err := (SurfacePreparer{Cache: lookup}).PrepareStaticPackages(t.Context(), inventory, native, options)
	if err != nil || hits != len(staticPackageResults(first)) || !reflect.DeepEqual(first, again) {
		t.Fatal("normal original-owner bypass/reopen failed", err, hits, len(staticPackageResults(first)))
	}
	options.SchemeVariants = []string{"light", "dark", ""}
	ordered, err := (SurfacePreparer{}).PrepareStaticPackages(t.Context(), inventory, native, options)
	if err != nil || !reflect.DeepEqual(first, ordered) {
		t.Fatal("caller variant order entered keys", err)
	}
	changed := staticSchemeFixture(t)
	changed.Assets[2].Inputs.Bytes = bytes.ReplaceAll(changed.Assets[2].Inputs.Bytes, []byte("var(--ink)"), []byte("var(--bg)"))
	changed.Assets[2].Inputs.Source.Digest = coderef.DigestBytes(changed.Assets[2].Inputs.Bytes)
	changedNative := prepareStaticPackageNative(t, changed)
	next, err := (SurfacePreparer{Cache: lookup}).PrepareStaticPackages(t.Context(), changed, changedNative, options)
	if err != nil {
		t.Fatal(err)
	}
	if next.Documents.Payload.descriptor.Input == first.Documents.Payload.descriptor.Input || next.Manifest.descriptor.Input == first.Manifest.descriptor.Input {
		t.Fatal("consumed variant absent from packaging key")
	}
	oldArtifacts := map[string]PrepareResult{}
	for _, a := range first.Artifacts {
		oldArtifacts[a.Path] = a.Result
	}
	for _, r := range append(append([]StaticPackageResource{}, next.Resources...), next.SchemeVariants...) {
		if r.Asset.Selection.Scheme == "dark" {
			continue
		}
		var nextArtifact PrepareResult
		for _, a := range next.Artifacts {
			if a.Path == r.Path {
				nextArtifact = a.Result
			}
		}
		if !reflect.DeepEqual(oldArtifacts[r.Path], nextArtifact) {
			t.Fatal("unchanged source envelope failed reuse")
		}
	}
}

func TestStaticSchemeVariantsRefuseBeforeLookup(t *testing.T) {
	p := SurfacePreparer{Cache: narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		t.Fatal("invalid variant reached lookup")
		return fragmentcache.Fragment{}, false
	})}
	for _, name := range []string{"missing", "duplicate", "unknown", "mismatch"} {
		t.Run(name, func(t *testing.T) {
			inventory := staticSchemeFixture(t)
			options := StaticPackageOptions{BasePath: "/repo/", SchemeVariants: []string{"", "light", "dark"}}
			if name == "missing" {
				inventory.Assets = inventory.Assets[:2]
			}
			native := prepareStaticPackageNative(t, inventory)
			switch name {
			case "duplicate":
				options.SchemeVariants = []string{"dark", "dark"}
			case "unknown":
				options.SchemeVariants = []string{"sepia"}
			case "mismatch":
				native[2] = native[1]
			}
			if _, err := p.PrepareStaticPackages(t.Context(), inventory, native, options); err == nil {
				t.Fatal("invalid variants accepted")
			}
		})
	}
	// An unthemed authored resource remains a single source even with the opt-in.
	inventory := staticPackageFixture(t)
	if _, err := (SurfacePreparer{}).PrepareStaticPackages(t.Context(), inventory, prepareStaticPackageNative(t, inventory), StaticPackageOptions{BasePath: "/repo/", SchemeVariants: []string{"", "light", "dark"}}); err != nil {
		t.Fatal(err)
	}
}

func staticSchemeNavigation(t *testing.T, inventory *AssetInventory, native []PrepareResult, packages StaticPackageProjection, base string) (StaticRequestProjection, StaticNavigationProjection) {
	t.Helper()
	manifest, _, shells, _ := staticHTMXFixture(t, base)
	for i, asset := range inventory.Assets {
		spec, err := (AssetSurfaceProducer{Inventory: inventory}).DescribeSurface(t.Context(), CapturedViewContext{}, asset.Request)
		if err != nil {
			t.Fatal(err)
		}
		request, err := NativeStaticRequest(asset.Request)
		if err != nil {
			t.Fatal(err)
		}
		response, err := staticNativeHTTPResponse(spec.canonicalRequest, *native[i].descriptor)
		if err != nil {
			t.Fatal(err)
		}
		manifest.Objects = append(manifest.Objects, StaticManifestObject{Use: StaticPublicRead, Selector: spec.canonicalRequest, ExpectedInput: spec.InputFingerprint, Descriptor: *native[i].descriptor, Asset: native[i].Asset, Dependencies: []string{}})
		manifest.Routes = append(manifest.Routes, StaticManifestRoute{Request: request, Selector: spec.canonicalRequest, Response: response})
	}
	requests, err := (SurfacePreparer{}).PrepareStaticRequests(t.Context(), manifest, StaticRequestOptions{BasePath: base, ObjectURL: func(d fragmentcache.Descriptor) (string, error) {
		return base + "objects/" + strings.TrimPrefix(string(d.Output), "sha256:") + ".bin", nil
	}, ActiveAssets: native})
	if err != nil {
		t.Fatal(err)
	}
	htmx, err := (SurfacePreparer{}).PrepareStaticHTMX(t.Context(), requests, shells)
	if err != nil {
		t.Fatal(err)
	}
	nav, err := (SurfacePreparer{}).PrepareStaticNavigation(t.Context(), requests, htmx, StaticNavigationOptions{Packages: &packages})
	if err != nil {
		t.Fatal(err)
	}
	return requests, nav
}

func TestStaticSchemeNativeThemeHeaderlessBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set installed Playwright package.json")
	}
	inventory := staticSchemeFixture(t)
	native := prepareStaticPackageNative(t, inventory)
	base := "/org/repo/"
	packages, err := (SurfacePreparer{}).PrepareStaticPackages(t.Context(), inventory, native, StaticPackageOptions{BasePath: base, Scheme: "dark", SchemeVariants: []string{"", "light", "dark"}})
	if err != nil {
		t.Fatal(err)
	}
	requests, nav := staticSchemeNavigation(t, inventory, native, packages, base)
	if len(nav.Config.Resources) != 3 {
		t.Fatal("navigation lost exact native scheme bindings")
	}
	files := map[string]staticRequestFile{}
	for _, a := range packages.Artifacts {
		files[a.Path] = staticRequestFile{Body: a.Result.Body, MediaType: a.Result.MediaType}
	}
	for _, a := range []StaticRequestArtifact{requests.Initializer, requests.Bootstrap, nav.Initializer, nav.Bootstrap} {
		files[a.Path] = staticRequestFile{Body: a.Result.Body, MediaType: a.Result.MediaType}
	}
	files["/theme.js"] = staticRequestFile{Body: []byte(themeBoot + slideSchemeBoot), MediaType: "text/javascript"}
	files["/app.js"] = staticRequestFile{Body: []byte(appJavaScript), MediaType: "text/javascript"}
	host := fmt.Sprintf(`<!doctype html><meta charset="utf-8"><script src="%s"></script><script src="%s"></script><script src="%s"></script><script src="%s"></script><script src="/theme.js"></script><body><button data-theme-toggle>Theme</button><script src="/app.js"></script>`, requests.Initializer.Path, requests.Bootstrap.Path, nav.Initializer.Path, nav.Bootstrap.Path)
	files[base+"host.html"] = staticRequestFile{Body: []byte(host), MediaType: "text/html"}
	// The parity reference invokes the actual native HTTP visual handler on a
	// separate test-owned source. The exported file host receives only artifacts.
	liveSource := filepath.Join(t.TempDir(), "themed.svg")
	writeServerFile(t, liveSource, string(inventory.Assets[0].Inputs.Bytes))
	live := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file, err := os.Open(liveSource)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		serveSlideVisual(w, r, "themed.svg", "image/svg+xml", info.ModTime(), file, nil)
	}))
	defer live.Close()
	fixture := struct {
		Files     map[string]staticRequestFile `json:"files"`
		Resources []StaticPackageResource      `json:"resources"`
		Native    []PrepareResult              `json:"native"`
		Base      string                       `json:"base"`
		LiveURL   string                       `json:"live_url"`
	}{files, append(packages.Resources, packages.SchemeVariants...), native, base, live.URL}
	output := os.Getenv("STATIC_SCHEME_BROWSER_OUTPUT")
	if output == "" {
		output = t.TempDir()
	}
	if err = os.MkdirAll(output, 0700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	fixturePath := filepath.Join(output, "fixture.json")
	if err = os.WriteFile(fixturePath, data, 0600); err != nil {
		t.Fatal(err)
	}
	probe, err := filepath.Abs("staticpackage_schemes_probe.mjs")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), "node", probe, fixturePath, output)
	log, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("theme browser: %v\n%s", err, log)
	}
	t.Logf("%s", log)
}

func TestStaticSchemeVariantsComposeEachFontReceipt(t *testing.T) {
	inventory, native := staticPackageFontFixture(t)
	fonts := packageFontReceipts(t, SurfacePreparer{}, native, "/repo/")
	got, err := (SurfacePreparer{}).PrepareStaticPackages(t.Context(), inventory, native, StaticPackageOptions{BasePath: "/repo/", SchemeVariants: []string{"", "light", "dark"}, Fonts: fonts})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Fonts) != len(fonts) {
		t.Fatal("missing exact selected font rendition")
	}
	var payload staticDocumentPayload
	if err = json.Unmarshal(got.Documents.Payload.Body, &payload); err != nil {
		t.Fatal(err)
	}
	for _, resource := range append(append([]StaticPackageResource{}, got.Resources...), got.SchemeVariants...) {
		if resource.Asset.Selection.File != "diagrams/native.svg" {
			continue
		}
		if resource.FontAdaptation == nil {
			t.Fatal("scheme lost font composition receipt")
		}
		var receipt StaticFontResource
		for _, font := range fonts {
			if font.Source == resource.Asset.Selection && font.ResourceURL == resource.Asset.ResourceURL {
				receipt = font
			}
		}
		if receipt.Result.descriptor == nil {
			t.Fatal("missing source font adaptation")
		}
		data := payload.Documents[resource.ActiveOpenPath].Variants[resource.Asset.Selection.Scheme]
		if !bytes.Equal(data.Bytes, receipt.Result.Body) || data.Asset.Selection != receipt.Source {
			t.Fatal("scheme reused another font rendition")
		}
	}
}

func TestStaticSchemeNavigationExactCatalog(t *testing.T) {
	inventory := staticSchemeFixture(t)
	native := prepareStaticPackageNative(t, inventory)
	packages, err := (SurfacePreparer{}).PrepareStaticPackages(t.Context(), inventory, native, StaticPackageOptions{BasePath: "/repo/", SchemeVariants: []string{"", "light", "dark"}})
	if err != nil {
		t.Fatal(err)
	}
	requests, nav := staticSchemeNavigation(t, inventory, native, packages, "/repo/")
	if len(nav.Config.Resources) != 3 {
		t.Fatal("missing finite exact native resource mappings")
	}
	for _, resource := range nav.Config.Resources {
		found := false
		for _, source := range native {
			found = found || resource.NativeInput == source.descriptor.Input
		}
		if !found {
			t.Fatal("mapping substituted a native source")
		}
	}
	// A still-sealed package must not gain delivery authority from a catalog
	// that lacks one exact native variant, even if the resource URL is present.
	config := requests.Config
	config.Entries = append([]StaticRequestEntry{}, config.Entries...)
	for i, entry := range config.Entries {
		if entry.ExpectedInput == native[2].descriptor.Input {
			config.Entries = append(config.Entries[:i], config.Entries[i+1:]...)
			break
		}
	}
	if _, err = staticNavigationPackageResources(config, &packages); err == nil {
		t.Fatal("missing exact native catalog variant accepted")
	}
}

func TestStaticSchemeHTMLUsesOriginalSharedRoute(t *testing.T) {
	inventory := staticSchemeFixture(t)
	for i := range inventory.Assets {
		asset := &inventory.Assets[i]
		args := asset.Request.CanonicalArgs.(AssetArgs)
		args.File = "themed.html"
		asset.Inputs.Bytes = []byte(`<!doctype html><p style="color:var(--ink)">Native themed HTML</p><a href="next.html?visitor=keep#part">Next</a>`)
		asset.Inputs.MediaType = "text/html"
		asset.Inputs.Source.Digest = coderef.DigestBytes(asset.Inputs.Bytes)
		asset.ResourceURL = "/f/themed/themed.html"
		asset.Inputs.ResourceURL = asset.ResourceURL
		asset.Request = assetRequest(SurfaceAsset, asset.ResourceURL, args)
	}
	native := prepareStaticPackageNative(t, inventory)
	got, err := (SurfacePreparer{}).PrepareStaticPackages(t.Context(), inventory, native, StaticPackageOptions{BasePath: "/repo/", Scheme: "dark", SchemeVariants: []string{"", "light", "dark"}})
	if err != nil {
		t.Fatal(err)
	}
	var payload staticDocumentPayload
	if err = json.Unmarshal(got.Documents.Payload.Body, &payload); err != nil {
		t.Fatal(err)
	}
	route := "/repo/f/themed/themed.html"
	if len(payload.Documents) != 1 || len(payload.Documents[route].Variants) != 3 {
		t.Fatal("themed HTML lost original shared route")
	}
	for _, raw := range native {
		if !bytes.Equal(payload.Documents[route].Variants[raw.Asset.Selection.Scheme].Bytes, raw.Body) {
			t.Fatal("HTML scheme source replaced")
		}
	}
	_, nav := staticSchemeNavigation(t, inventory, native, got, "/repo/")
	for _, resource := range nav.Config.Resources {
		if resource.Path != route || resource.ActiveOpenPath != route {
			t.Fatal("HTML scheme invented a replacement browser path")
		}
	}
}
