package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

func staticPackageFixture(t *testing.T) *AssetInventory {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"index.html":                     `<!doctype html><link rel="stylesheet" href="styles/main.css"><script src="app.js"></script><a id="next" href="pages/two.html?mode=1#part">Next</a><div id="pictures"></div>`,
		"pages/two.html":                 `<!doctype html><script src="../app.js"></script><a id="unicode" href="caf%C3%A9%20%23%3F%25%20literal%252e.html?x=1#part">Unicode</a><div id="pictures"></div>`,
		"pages/café #?% literal%2e.html": `<!doctype html><p id="message">café 😺</p>`,
		"app.js":                         `window.classic=true;window.parentBlocked=false;try{parent.document.body.dataset.escaped='yes'}catch{window.parentBlocked=true};document.addEventListener('DOMContentLoaded',()=>{for(const name of ['image.png','vector.svg']){const image=document.createElement('img');image.id=name;image.src=new URL((location.pathname.includes('/pages/')?'../':'')+'assets/'+name+'?dynamic=1#image',document.baseURI);document.querySelector('#pictures').append(image)}});`,
		"styles/main.css":                `@import "nested/colors.css";body{background-image:url(../assets/vector.svg?css=1#preview)}`,
		"styles/nested/colors.css":       `body{color:rgb(12,34,56)}`,
		"assets/vector.svg":              `<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40" viewBox="10 20 80 40" onload="window.attributeEscape=true"><rect x="10" y="20" width="80" height="40" fill="#123456"/><script>window.svgRan=true;try{parent.document.body.dataset.escaped='yes';window.parentBlocked=false}catch{window.parentBlocked=true}</script></svg>`,
		"unused/chunk.js":                `window.unreferenced=true`,
		"unused/café #?%.bin":            "\x00\xffopaque",
		"payload.js":                     "window.authoredPayload=true",
		"wrapper.js":                     "window.authoredWrapper=true",
	}
	for name, body := range files {
		writeServerFile(t, filepath.Join(root, filepath.FromSlash(name)), body)
	}
	// A real one-pixel PNG, shared with the accepted isolated-document probe.
	png := []byte{137, 80, 78, 71, 13, 10, 26, 10, 0, 0, 0, 13, 73, 72, 68, 82, 0, 0, 0, 1, 0, 0, 0, 1, 8, 4, 0, 0, 0, 181, 28, 12, 2, 0, 0, 0, 11, 73, 68, 65, 84, 120, 218, 99, 100, 248, 15, 0, 1, 5, 1, 1, 39, 24, 227, 102, 0, 0, 0, 0, 73, 69, 78, 68, 174, 66, 96, 130}
	if err := os.WriteFile(filepath.Join(root, "assets/image.png"), png, 0o600); err != nil {
		t.Fatal(err)
	}
	inventory := &AssetInventory{ExternalLinks: []ExternalAssetLink{{Target: "external", Revision: "exact-external-revision", URL: "https://example.test/external"}}}
	if err := walkAssetTree(context.Background(), root, root, false, func(name string, body []byte) error {
		logical := (&url.URL{Path: "/pkg/" + name}).EscapedPath()
		args := AssetArgs{Package: "owned-package", File: name}
		inputs := authoredAssetInputs(assetMediaType(name, body), body, AssetSourceIdentity{Path: "original/" + name, Commit: "exact-pin", Object: "exact-object", Digest: coderef.DigestBytes(body)}, AssetRepositoryPrototype)
		inputs.ResourceURL = logical
		inventory.Assets = append(inventory.Assets, CapturedAsset{Request: assetRequest(SurfaceAsset, logical, args), Inputs: inputs, ResourceURL: logical})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	return inventory
}

func prepareStaticPackageNative(t *testing.T, inventory *AssetInventory) []PrepareResult {
	t.Helper()
	p := SurfacePreparer{Producer: AssetSurfaceProducer{Inventory: inventory}}
	results := []PrepareResult{}
	for _, asset := range inventory.Assets {
		spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, asset.Request)
		if err != nil {
			t.Fatal(err)
		}
		ready, err := p.PrepareSurface(context.Background(), spec)
		if err != nil {
			t.Fatal(err)
		}
		results = append(results, ready)
	}
	return results
}

func staticPackageResults(projection StaticPackageProjection) []PrepareResult {
	results := []PrepareResult{projection.Manifest}
	for _, receipt := range projection.Fonts {
		results = append(results, receipt.Result)
	}
	if projection.Documents.Payload.descriptor != nil {
		results = append(results, projection.Documents.Payload)
	}
	for _, artifact := range projection.Artifacts {
		results = append(results, artifact.Result)
	}
	return results
}

func TestStaticPackagesWholeCapturedTreeAndSVGRepresentations(t *testing.T) {
	inventory := staticPackageFixture(t)
	native := prepareStaticPackageNative(t, inventory)
	before, _ := json.Marshal(native)
	got, err := (SurfacePreparer{}).PrepareStaticPackages(context.Background(), inventory, native, StaticPackageOptions{BasePath: "/org/repo/"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Resources) != len(native) || !reflect.DeepEqual(got.ExternalLinks, inventory.ExternalLinks) {
		t.Fatal("lost finite member or external linkout")
	}
	artifacts := map[string]PrepareResult{}
	for _, artifact := range got.Artifacts {
		artifacts[artifact.Path] = artifact.Result
	}
	var payload staticDocumentPayload
	if err := json.Unmarshal(got.Documents.Payload.Body, &payload); err != nil {
		t.Fatal(err)
	}
	for _, entry := range got.Resources {
		original := native[0]
		for _, raw := range native {
			if raw.Asset.Selection == entry.Asset.Selection {
				original = raw
			}
		}
		if entry.NativeInput != original.descriptor.Input || entry.NativeOutput != original.OutputDigest {
			t.Fatal("receipt lost native input/output binding")
		}
		copied, exists := artifacts[entry.Path]
		if !exists {
			t.Fatalf("missing whole-tree output %s", entry.Path)
		}
		switch entry.Kind {
		case StaticPackagePassive:
			if !bytes.Equal(copied.Body, original.Body) || !reflect.DeepEqual(copied.descriptor, original.descriptor) {
				t.Fatalf("passive native bytes/key changed: %s", entry.Path)
			}
		case StaticPackageDocument:
			decoded, _ := url.PathUnescape(entry.ActiveOpenPath)
			if !bytes.Equal(payload.Documents[decoded].Bytes, original.Body) || bytes.Contains(copied.Body, original.Body) {
				t.Fatal("HTML did not retain exact bytes only in inert payload at original path")
			}
		case StaticPackageSVGPreview:
			decoded, _ := url.PathUnescape(entry.ActiveOpenPath)
			if !bytes.Equal(payload.Documents[decoded].Bytes, original.Body) || payload.Documents[decoded].BaseURL != entry.Path {
				t.Fatal("active SVG lost original bytes/base")
			}
			var envelope struct {
				XMLName xml.Name
				Width   string `xml:"width,attr"`
				Height  string `xml:"height,attr"`
				ViewBox string `xml:"viewBox,attr"`
				Image   struct {
					Href   string `xml:"href,attr"`
					X      string `xml:"x,attr"`
					Y      string `xml:"y,attr"`
					Width  string `xml:"width,attr"`
					Height string `xml:"height,attr"`
				} `xml:"image"`
			}
			if err := xml.Unmarshal(copied.Body, &envelope); err != nil {
				t.Fatal(err)
			}
			if envelope.Width != "80" || envelope.Height != "40" || envelope.ViewBox != "10 20 80 40" || envelope.Image.X != "10" || envelope.Image.Y != "20" || envelope.Image.Width != "80" || envelope.Image.Height != "40" {
				t.Fatalf("lost safe original geometry: %+v", envelope)
			}
			source, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(envelope.Image.Href, "data:image/svg+xml;charset=utf-8;base64,"))
			if err != nil || !bytes.Equal(source, original.Body) || bytes.Contains(copied.Body, []byte("<script")) || bytes.Contains(copied.Body, []byte("onload=")) {
				t.Fatal("SVG envelope leaked active XML instead of exact image-mode source")
			}
		default:
			t.Fatal("unclassified resource")
		}
	}
	after, _ := json.Marshal(native)
	if !bytes.Equal(before, after) {
		t.Fatal("packaging changed native results")
	}
	if !bytes.Contains(got.Manifest.Body, []byte(`"passive_preview_path"`)) || !bytes.Contains(got.Manifest.Body, []byte(`"active_open_path"`)) || !bytes.Contains(got.Manifest.Body, []byte(`"external_linkouts"`)) {
		t.Fatal("missing user-visible interaction distinction/linkouts")
	}
}

func TestStaticPackagesNormalStoreReuseAfterCleanupAndIdentity(t *testing.T) {
	inventory := staticPackageFixture(t)
	native := prepareStaticPackageNative(t, inventory)
	cacheRoot := t.TempDir()
	owner := fragmentcache.CacheOwner{SagaRoot: filepath.Join(t.TempDir(), "removed-source")}
	cache, err := fragmentcache.Open(cacheRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Store: cache}
	key, _ := surfaceContext("static-packages").Key()
	first, err := p.PrepareStaticPackages(context.Background(), inventory, native, StaticPackageOptions{BasePath: "/org/repo/"})
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range append(native, staticPackageResults(first)...) {
		if _, err := p.EnsurePersist(context.Background(), key, result); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := fragmentcache.Open(cacheRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	state := assetTreeState(t, cacheRoot)
	lookup := &staticDocumentHitCounter{narrativeLookup: reopened}
	second, err := (SurfacePreparer{Cache: lookup}).PrepareStaticPackages(context.Background(), inventory, native, StaticPackageOptions{BasePath: "/org/repo/"})
	if err != nil || !reflect.DeepEqual(first, second) || lookup.hits != len(first.Documents.Artifacts)+3 || !reflect.DeepEqual(state, assetTreeState(t, cacheRoot)) {
		t.Fatalf("normal store reuse failed hits=%d: %v", lookup.hits, err)
	}
	for _, raw := range native {
		d := raw.descriptor
		hit, ok := reopened.Lookup(d.Input, d.Surface, d.Renderer)
		if !ok || !bytes.Equal(hit.Body, raw.Body) {
			t.Fatal("native prefix-neutral cache changed")
		}
	}
	for _, change := range []string{"prefix", "passive-content", "svg-content", "source-pin"} {
		t.Run(change, func(t *testing.T) {
			inv := staticPackageFixture(t)
			opt := StaticPackageOptions{BasePath: "/org/repo/"}
			switch change {
			case "prefix":
				opt.BasePath = "/other/"
			default:
				for i := range inv.Assets {
					if strings.HasSuffix(inv.Assets[i].ResourceURL, "vector.svg") && change != "passive-content" || strings.HasSuffix(inv.Assets[i].ResourceURL, "chunk.js") && change == "passive-content" {
						if change == "source-pin" {
							inv.Assets[i].Inputs.Source.Commit = "different-exact-pin"
						} else {
							inv.Assets[i].Inputs.Bytes = append(inv.Assets[i].Inputs.Bytes, []byte("\n ")...)
						}
					}
				}
			}
			changed, err := p.PrepareStaticPackages(context.Background(), inv, prepareStaticPackageNative(t, inv), opt)
			if err != nil || changed.Manifest.descriptor.Input == first.Manifest.descriptor.Input {
				t.Fatalf("manifest ignored %s: %v", change, err)
			}
		})
	}
}

func TestStaticPackagesRejectMissingChangedOrUnsafeInputs(t *testing.T) {
	for _, change := range []string{"missing", "extra", "pending", "body", "source", "capture-input", "capture-resource", "metadata-resource", "descriptor", "headers", "reserved-resource", "reserved-member", "escape", "encoded-escape", "file-subtree", "different-owner", "unsupported-active", "empty-resource", "svg-root", "svg-width", "svg-viewbox", "canceled"} {
		t.Run(change, func(t *testing.T) {
			inv := staticPackageFixture(t)
			native := prepareStaticPackageNative(t, inv)
			options := StaticPackageOptions{BasePath: "/org/repo/"}
			ctx := context.Background()
			modifyCapture := func(index int, logical string, file string) {
				args := inv.Assets[index].Request.CanonicalArgs.(AssetArgs)
				args.File = file
				inv.Assets[index].Request.CanonicalArgs = args
				inv.Assets[index].Request.LogicalPath = logical
				inv.Assets[index].ResourceURL = logical
				inv.Assets[index].Inputs.ResourceURL = logical
				native = prepareStaticPackageNative(t, inv)
			}
			switch change {
			case "missing":
				native = native[1:]
			case "extra":
				native = append(native, native[0])
			case "pending":
				native[0].Completion = SurfacePending
			case "body":
				native[0].Body = append(native[0].Body, '!')
			case "source":
				native[0].Asset.Source.Commit = "forged"
			case "capture-input":
				inv.Assets[0].Inputs.Bytes = append(inv.Assets[0].Inputs.Bytes, '!')
			case "capture-resource":
				inv.Assets[0].ResourceURL = "/forged"
			case "metadata-resource":
				native[0].Asset.ResourceURL = "/forged"
			case "descriptor":
				native[0].descriptor.Input = ""
			case "headers":
				native[0].Headers = nil
				native[0].descriptor.Headers = nil
			case "reserved-resource":
				modifyCapture(0, "/_saga/static-packages/evil.js", "evil.js")
			case "reserved-member":
				modifyCapture(0, "/safe.js", "_saga/static-documents/evil.js")
			case "escape":
				inv.Assets[0].Request.LogicalPath = "/pkg/../escape.js"
			case "encoded-escape":
				inv.Assets[0].ResourceURL = "/pkg/%2e%2e/escape.js"
			case "file-subtree":
				modifyCapture(0, "/pkg/assets", "assets")
			case "different-owner":
				modifyCapture(0, inv.Assets[1].ResourceURL, "other.js")
			case "unsupported-active":
				inv.Assets[0].Inputs.MediaType = "application/xhtml+xml"
				inv.Assets[0].Inputs.Class = AssetActive
				native = prepareStaticPackageNative(t, inv)
			case "empty-resource":
				inv.Assets[0].ResourceURL = ""
				inv.Assets[0].Inputs.ResourceURL = ""
				native = prepareStaticPackageNative(t, inv)
			case "svg-root", "svg-width", "svg-viewbox":
				for i := range inv.Assets {
					if strings.HasSuffix(inv.Assets[i].ResourceURL, "vector.svg") {
						inv.Assets[i].Inputs.Bytes = []byte(map[string]string{"svg-root": `<html/>`, "svg-width": `<svg width="1&quot; onload=&quot;evil"/>`, "svg-viewbox": `<svg viewBox="0 0 NaN 10"/>`}[change])
					}
				}
				native = prepareStaticPackageNative(t, inv)
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			got, err := (SurfacePreparer{}).PrepareStaticPackages(ctx, inv, native, options)
			if err == nil || !reflect.DeepEqual(got, StaticPackageProjection{}) {
				t.Fatalf("accepted invalid %s or returned partial publication: %v", change, err)
			}
		})
	}
}

func TestStaticPackagesCaptureRejectsSymlinksAndMissingDeclaredFiles(t *testing.T) {
	root := t.TempDir()
	writeServerFile(t, filepath.Join(root, "index.html"), "<p>owned</p>")
	if err := os.Symlink(filepath.Join(root, "index.html"), filepath.Join(root, "link.html")); err != nil {
		t.Fatal(err)
	}
	if err := walkAssetTree(context.Background(), root, root, false, func(string, []byte) error { return nil }); err == nil {
		t.Fatal("native containment accepted symlink")
	}
	if _, err := readAssetFile(root, root, "missing.html"); err == nil {
		t.Fatal("native declared-file contract accepted missing file")
	}
}

func TestStaticPackagesHeaderlessBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE to installed Playwright package.json")
	}
	output := os.Getenv("STATIC_PACKAGE_BROWSER_OUTPUT")
	if output == "" {
		output = t.TempDir()
	}
	if err := os.MkdirAll(output, 0o700); err != nil {
		t.Fatal(err)
	}
	inv := staticPackageFixture(t)
	for name, source := range map[string]string{
		"aspect.svg":       `<svg xmlns="http://www.w3.org/2000/svg" width="160" height="40" viewBox="0 0 80 40"><rect width="80" height="40" fill="#123456"/></svg>`,
		"stretched.svg":    `<svg xmlns="http://www.w3.org/2000/svg" width="160" height="40" viewBox="0 0 80 40" preserveAspectRatio="none"><rect width="80" height="40" fill="#123456"/></svg>`,
		"viewbox-only.svg": `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 80 40"><rect width="80" height="40" fill="#123456"/></svg>`,
	} {
		logical := "/pkg/assets/" + name
		inputs := authoredAssetInputs("image/svg+xml", []byte(source), AssetSourceIdentity{Digest: coderef.DigestBytes([]byte(source))}, AssetHTMLPrototype)
		inputs.ResourceURL = logical
		inv.Assets = append(inv.Assets, CapturedAsset{Request: assetRequest(SurfaceAsset, logical, AssetArgs{Package: "owned-package", File: "assets/" + name}), Inputs: inputs, ResourceURL: logical})
	}
	composition, err := diagram.ResolveComposition(diagram.Document{Version: 1, Width: 96, Height: 48, Elements: []diagram.Element{{ID: "box", Kind: "node", Shape: "rect", X: 8, Y: 8, Width: 80, Height: 32, Style: "normal"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	owned, err := composition.CaptureInputs()
	if err != nil {
		t.Fatal(err)
	}
	// This fixture's native producer explicitly owns its URL. Actual native
	// catalog entries without that receipt remain refused by the separate test.
	nativeURL := "/native/generated.svg"
	inv.Assets = append(inv.Assets, CapturedAsset{Request: assetRequest(SurfaceAsset, nativeURL, AssetArgs{Package: "native-renderer-fixture", File: "generated.svg"}), ResourceURL: nativeURL, Inputs: AssetSurfaceInputs{Class: AssetNative, Provenance: AssetNativeRenderer, MediaType: "image/svg+xml", Composition: &owned, ResourceURL: nativeURL}})
	completed := prepareStaticPackageNative(t, inv)
	got, err := (SurfacePreparer{}).PrepareStaticPackages(t.Context(), inv, completed, StaticPackageOptions{BasePath: "/org/repo/"})
	if err != nil {
		t.Fatal(err)
	}
	type file struct {
		Body      []byte `json:"body"`
		MediaType string `json:"media_type"`
	}
	fixture := struct {
		Files      map[string]file         `json:"files"`
		References map[string]file         `json:"references"`
		Resources  []StaticPackageResource `json:"resources"`
	}{Files: map[string]file{}, References: map[string]file{}, Resources: got.Resources}
	for _, asset := range completed {
		if asset.MediaType == "image/svg+xml" {
			fixture.References["/reference/"+asset.Asset.Selection.File] = file{asset.Body, asset.MediaType}
		}
	}
	for _, artifact := range got.Artifacts {
		fixture.Files[artifact.Path] = file{artifact.Result.Body, artifact.Result.MediaType}
	}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	fixturePath := filepath.Join(output, "fixture.json")
	if err := os.WriteFile(fixturePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	probe, err := filepath.Abs("staticpackage_probe.mjs")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), "node", probe, fixturePath, output)
	log, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("headerless package browser: %v\n%s", err, log)
	}
	t.Logf("%s", log)
}

// Exercise native Git-selected capture rather than constructing a package path
// graph from HTML. The original selected extraction is already gone on return.
func TestStaticPackagesActualPinnedNativeCapture(t *testing.T) {
	selection, repo, _ := selectedAssetsFixture(t)
	before := assetTreeState(t, repo)
	var inventory *AssetInventory
	var extracted string
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		extracted = selected.SagaRoot
		var err error
		inventory, err = CaptureAssetInventory(ctx, selected)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(extracted); !os.IsNotExist(err) {
		t.Fatal("selected capture still exists")
	}
	packages := inventory
	native := prepareStaticPackageNative(t, packages)
	got, err := (SurfacePreparer{}).PrepareStaticPackages(context.Background(), packages, native, StaticPackageOptions{BasePath: "/selected/", Scheme: "dark"})
	if err != nil {
		t.Fatal(err)
	}
	foundUnreferenced, foundPinned, foundEncoded, foundSVG := false, false, false, false
	for _, entry := range got.Resources {
		if entry.Asset.Provenance == AssetRepositoryPrototype {
			foundPinned = true
			if entry.Asset.Source.Commit == "" || entry.Asset.Source.Object == "" || entry.Asset.Source.Repository == "" {
				t.Fatal("lost actual original repo/object/commit")
			}
			foundUnreferenced = foundUnreferenced || strings.HasSuffix(entry.Asset.Selection.File, "unused.js")
			foundEncoded = foundEncoded || strings.Contains(entry.Path, "caf%C3%A9%20%23%3F%25.css")
		}
		if entry.Kind == StaticPackageSVGPreview {
			foundSVG = true
			if entry.Asset.Selection.Scheme != "dark" {
				t.Fatal("did not select captured native dark variant")
			}
		}
	}
	if !foundPinned || !foundUnreferenced || !foundEncoded || !foundSVG {
		t.Fatal("native selected package lost contained/pinned/unobserved files or variants")
	}
	if !reflect.DeepEqual(before, assetTreeState(t, repo)) {
		t.Fatal("package projection touched original source/index")
	}
	if len(got.InternalResources) == 0 {
		t.Fatal("native generated checks were discarded from internal metadata")
	}
}

func TestStaticPackagesSVGGeometryEncodingAndDeterminism(t *testing.T) {
	for _, test := range []struct {
		media    string
		body     []byte
		encoding string
	}{
		{"image/svg+xml; charset=windows-1252", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="8em" height="4em"><text>caf` + "\xe9" + `</text></svg>`), "windows-1252"},
		{"image/svg+xml", []byte(`<?xml version="1.0" encoding="iso-8859-1"?><svg xmlns="http://www.w3.org/2000/svg" viewBox="-10,-20,80,40"/>`), "windows-1252"},
	} {
		raw, _ := staticDocumentAsset(t, "encoded.svg", test.media, test.body)
		geometry, err := staticPackageSVGGeometry(raw)
		if err != nil {
			t.Fatal(err)
		}
		if geometry.Encoding != test.encoding {
			t.Fatalf("lost captured source decoder: %s", geometry.Encoding)
		}
		envelope := staticPackageSVGEnvelope(raw.Body, geometry)
		expected := []byte("data:image/svg+xml;charset=" + test.encoding + ";base64," + base64.StdEncoding.EncodeToString(test.body))
		if !bytes.Contains(envelope, expected) {
			t.Fatal("source decoder or exact byte payload lost")
		}
	}
	inv := staticPackageFixture(t)
	native := prepareStaticPackageNative(t, inv)
	options := StaticPackageOptions{BasePath: "/org/repo/"}
	first, err := (SurfacePreparer{}).PrepareStaticPackages(context.Background(), inv, native, options)
	if err != nil {
		t.Fatal(err)
	}
	for i, j := 0, len(inv.Assets)-1; i < j; i, j = i+1, j-1 {
		inv.Assets[i], inv.Assets[j] = inv.Assets[j], inv.Assets[i]
		native[i], native[j] = native[j], native[i]
	}
	second, err := (SurfacePreparer{}).PrepareStaticPackages(context.Background(), inv, native, options)
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatalf("input iteration order changed package projection: %v", err)
	}
}

func TestStaticPackagesPassiveNativeAliasesAndExternalOnly(t *testing.T) {
	inventory := &AssetInventory{}
	for _, logical := range []string{"/app.js", "/assets/hash/app.js"} {
		inputs := AssetSurfaceInputs{Class: AssetNative, Provenance: AssetNativeShell, Bytes: []byte("window.native=true"), MediaType: "text/javascript", ResourceURL: logical}
		inventory.Assets = append(inventory.Assets, CapturedAsset{Request: assetRequest(SurfaceAsset, logical, AssetArgs{Package: "native-shell", File: "app.js"}), Inputs: inputs, ResourceURL: logical})
	}
	native := prepareStaticPackageNative(t, inventory)
	got, err := (SurfacePreparer{}).PrepareStaticPackages(context.Background(), inventory, native, StaticPackageOptions{BasePath: "/org/"})
	if err != nil || len(got.Resources) != 2 || len(got.Artifacts) != 2 {
		t.Fatalf("native passive aliases lost exact request ownership: %v", err)
	}
	if got.Resources[0].NativeInput == got.Resources[1].NativeInput {
		t.Fatal("distinct canonical native alias requests lost identity")
	}
	links := &AssetInventory{ExternalLinks: []ExternalAssetLink{{Target: "external", Revision: "exact-pin", URL: "https://example.test/demo"}}}
	got, err = (SurfacePreparer{}).PrepareStaticPackages(context.Background(), links, nil, StaticPackageOptions{BasePath: "/org/"})
	if err != nil || len(got.Artifacts) != 0 || !reflect.DeepEqual(got.ExternalLinks, links.ExternalLinks) || got.Manifest.Completion != SurfaceCompleted {
		t.Fatalf("external prototype must retain labeled linkout without copied bytes: %v", err)
	}
}

func TestStaticPackagesActualInternalChecksRemainNonpublic(t *testing.T) {
	selection, _, _ := selectedAssetsFixture(t)
	checks := &AssetInventory{}
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		inventory, err := CaptureAssetInventory(ctx, selected)
		if err != nil {
			return err
		}
		for _, asset := range inventory.Assets {
			if asset.Request.Kind == SurfaceVisual || asset.Inputs.InventoryVisual != nil {
				if asset.ResourceURL != "" || asset.Inputs.ResourceURL != "" {
					t.Fatal("native check unexpectedly claims a public resource URL")
				}
				checks.Assets = append(checks.Assets, asset)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(checks.Assets) == 0 {
		t.Fatal("fixture must include actual native generated checks")
	}
	completed := prepareStaticPackageNative(t, checks)
	got, err := (SurfacePreparer{}).PrepareStaticPackages(context.Background(), checks, completed, StaticPackageOptions{BasePath: "/org/"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Resources) != 0 || len(got.Artifacts) != 0 || len(got.Documents.Artifacts) != 0 || got.Documents.Payload.descriptor != nil || len(got.InternalResources) != len(completed) {
		t.Fatal("internal native identities were discarded or promoted to public resources")
	}
	for _, entry := range got.InternalResources {
		found := false
		for _, native := range completed {
			if native.descriptor.Surface == entry.NativeSurface {
				found = true
				if entry.NativeInput != native.descriptor.Input || entry.NativeOutput != native.OutputDigest || !reflect.DeepEqual(entry.Asset, *native.Asset) {
					t.Fatal("internal check lost exact completed native receipt")
				}
			}
		}
		if !found {
			t.Fatal("internal receipt has no completed native source")
		}
	}
	var manifest struct {
		Internal []StaticPackageInternalResource `json:"internal_checks"`
	}
	if err := json.Unmarshal(got.Manifest.Body, &manifest); err != nil || !reflect.DeepEqual(manifest.Internal, got.InternalResources) {
		t.Fatalf("manifest lost internal-only classification/receipt: %v", err)
	}
	public := staticPackageFixture(t)
	publicNative := prepareStaticPackageNative(t, public)
	baseline, err := (SurfacePreparer{}).PrepareStaticPackages(context.Background(), public, publicNative, StaticPackageOptions{BasePath: "/org/"})
	if err != nil {
		t.Fatal(err)
	}
	combined := &AssetInventory{Assets: append(append([]CapturedAsset{}, public.Assets...), checks.Assets...), ExternalLinks: public.ExternalLinks}
	withChecks, err := (SurfacePreparer{}).PrepareStaticPackages(context.Background(), combined, append(append([]PrepareResult{}, publicNative...), completed...), StaticPackageOptions{BasePath: "/org/"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(baseline.Artifacts, withChecks.Artifacts) || !reflect.DeepEqual(baseline.Resources, withChecks.Resources) || !reflect.DeepEqual(baseline.Documents, withChecks.Documents) || baseline.Manifest.descriptor.Input == withChecks.Manifest.descriptor.Input {
		t.Fatal("internal receipt changed public bytes/keys or was absent from manifest identity")
	}
	for _, change := range []string{"missing", "pending", "mutated-source", "bytes"} {
		t.Run(change, func(t *testing.T) {
			native := prepareStaticPackageNative(t, checks)
			switch change {
			case "missing":
				native = native[1:]
			case "pending":
				native[0].Completion = SurfacePending
			case "mutated-source":
				native[0].Asset.Source.Digest = "changed"
			case "bytes":
				native[0].Body = append(native[0].Body, '!')
			}
			got, err := (SurfacePreparer{}).PrepareStaticPackages(context.Background(), checks, native, StaticPackageOptions{BasePath: "/org/"})
			if err == nil || !reflect.DeepEqual(got, StaticPackageProjection{}) {
				t.Fatal("internal-only status bypassed completed native input validation")
			}
		})
	}
}

func TestStaticPackagesExtensionlessPackageAndNativeHTMLRoutes(t *testing.T) {
	for _, family := range []string{"contained-package", "native-review-visual"} {
		t.Run(family, func(t *testing.T) {
			var root, repo, logical string
			if family == "contained-package" {
				document, _, fragmentDir := narrativeInputFixture(t)
				root, repo, logical = document.Root, filepath.Dir(document.Root), "/f/story/without-extension"
				writeServerFile(t, filepath.Join(fragmentDir, "without-extension"), "<!doctype html><h1>Extensionless contained document</h1>")
			} else {
				fixture := newServerReviewFixture(t)
				root, repo, logical = fixture.root, fixture.repo, "/reviews/pr-7/visual/html"
				deck := saga.ReviewDeckTarget("app", "pr-7", "pr-7")
				slide := saga.ReviewSlideTarget("app", "pr-7", "html")
				name, err := saga.FlatSlideFilename(deck, slide, 1)
				if err != nil {
					t.Fatal(err)
				}
				asset, err := saga.FlatSlideAssetFilename(name, ".html")
				if err != nil {
					t.Fatal(err)
				}
				dir := filepath.Join(saga.ReviewDir(root, "pr-7"), saga.ReviewDeckDir)
				writeServerJSON(t, filepath.Join(dir, name), saga.SlideManifest{Version: saga.DeckRecordVersion, ID: "html", DeckID: "pr-7", Rank: 1, Title: "HTML visual", Intent: "explain", Layout: "diagram", MediaType: "text/html", Entrypoint: asset, Takeaway: "Retain the native document route."})
				writeServerFile(t, filepath.Join(dir, asset), "<!doctype html><h1>Native HTML visual</h1>")
			}
			inventory, err := CaptureAssetInventory(context.Background(), SelectedSnapshot{SagaRoot: root})
			if err != nil {
				t.Fatal(err)
			}
			native := prepareStaticPackageNative(t, inventory)
			got, err := (SurfacePreparer{}).PrepareStaticPackages(context.Background(), inventory, native, StaticPackageOptions{BasePath: "/org/repo/"})
			if err != nil {
				t.Fatal(err)
			}
			var original PrepareResult
			for _, raw := range native {
				if raw.Asset.ResourceURL == logical && raw.Asset.Selection.Scheme == "" {
					original = raw
					break
				}
			}
			if original.descriptor == nil {
				t.Fatalf("actual native capture omitted extensionless resource %s", logical)
			}
			handler := newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)})
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, logical, nil))
			if response.Code != 200 || !bytes.Equal(response.Body.Bytes(), original.Body) {
				t.Fatalf("native route parity failed: status=%d path=%s native-http-bytes=%d captured-native-bytes=%d http-type=%s captured-type=%s", response.Code, logical, response.Body.Len(), len(original.Body), response.Header().Get("Content-Type"), original.MediaType)
			}
			found := false
			for _, entry := range got.Resources {
				if entry.Asset.ResourceURL != logical {
					continue
				}
				found = true
				if entry.Kind != StaticPackageDocument || entry.ActiveOpenPath != "/org/repo"+logical+"/index.html" || entry.Path != entry.ActiveOpenPath {
					t.Fatal("extensionless HTML lost original native route")
				}
				var payload staticDocumentPayload
				if err := json.Unmarshal(got.Documents.Payload.Body, &payload); err != nil {
					t.Fatal(err)
				}
				key := "/org/repo" + logical
				if !bytes.Equal(payload.Documents[key].Bytes, original.Body) || payload.Documents[key].BaseURL != key || payload.Aliases[entry.Path] != key || payload.Aliases[key+"/"] != key {
					t.Fatal("extensionless wrapper lost exact native payload/base")
				}
				wrapper := false
				for _, artifact := range got.Artifacts {
					if artifact.Path == entry.Path {
						wrapper = true
						if bytes.Equal(artifact.Result.Body, original.Body) || artifact.Result.Asset != nil {
							t.Fatal("authored document was published directly")
						}
					}
				}
				if !wrapper {
					t.Fatal("missing extensionless trusted wrapper")
				}
			}
			if !found {
				t.Fatal("extensionless resource lost from full inventory")
			}
		})
	}
}

func TestStaticPackagesSVGNativeAliasesUseExactCapturedBase(t *testing.T) {
	inventory := &AssetInventory{}
	for _, logical := range []string{"/pkg/vector.svg", "/alias/vector.svg"} {
		inputs := authoredAssetInputs("image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"/>`), AssetSourceIdentity{Path: "original/vector.svg"}, AssetHTMLPrototype)
		inputs.ResourceURL = logical
		inventory.Assets = append(inventory.Assets, CapturedAsset{Request: assetRequest(SurfaceAsset, logical, AssetArgs{Package: "owned-package", File: "vector.svg"}), Inputs: inputs, ResourceURL: logical})
	}
	got, err := (SurfacePreparer{}).PrepareStaticPackages(context.Background(), inventory, prepareStaticPackageNative(t, inventory), StaticPackageOptions{BasePath: "/org/"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Resources) != 2 || got.Resources[0].ActiveOpenPath == got.Resources[1].ActiveOpenPath {
		t.Fatal("SVG aliases lost exact independent active routes")
	}
	var payload staticDocumentPayload
	if err := json.Unmarshal(got.Documents.Payload.Body, &payload); err != nil {
		t.Fatal(err)
	}
	for _, entry := range got.Resources {
		if payload.Documents[entry.ActiveOpenPath].BaseURL != entry.Path {
			t.Fatal("SVG alias selected a different captured resource base")
		}
	}
}

func TestStaticPackagesActualFlatDiagramSidecarIsInternal(t *testing.T) {
	fixture := newServerReviewFixture(t)
	deck := saga.ReviewDeckTarget("app", "pr-7", "pr-7")
	slide := saga.ReviewSlideTarget("app", "pr-7", "sidecar")
	dir := filepath.Join(saga.ReviewDir(fixture.root, "pr-7"), saga.ReviewDeckDir)
	visual := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20"><rect width="20" height="20"/></svg>`)
	asset, err := saga.SlideAssetFilename(visual, ".svg")
	if err != nil {
		t.Fatal(err)
	}
	source, err := json.Marshal(diagram.Document{Version: 1, Width: 20, Height: 20, Elements: []diagram.Element{{ID: "node", Kind: "node", Shape: "rect", X: 1, Y: 1, Width: 10, Height: 10, Style: "normal"}}})
	if err != nil {
		t.Fatal(err)
	}
	sourceName, err := saga.SlideAssetFilename(source, ".json")
	if err != nil {
		t.Fatal(err)
	}
	revision := saga.SlideTransactionRevision{ParentSnapshots: []string{}, RequestID: "static-package-sidecar", CreatedAt: time.Now().UTC(), Asset: asset, AssetDigest: coderef.DigestBytes(visual), Slide: saga.SlideManifest{Version: saga.DeckRecordVersion, ID: "sidecar", DeckID: "pr-7", Title: "Sidecar", Intent: "explain", Layout: "diagram", MediaType: "image/svg+xml", Entrypoint: asset, Takeaway: "Retain native source-only input without publishing a route."}, Items: []saga.TransactionItem{}, Diagram: &saga.DiagramSource{Source: sourceName, SourceDigest: coderef.DigestBytes(source), Renderer: diagram.Renderer}}
	revision.Snapshot, err = saga.SlideRevisionSnapshot(revision)
	if err != nil {
		t.Fatal(err)
	}
	writeServerJSON(t, filepath.Join(dir, saga.SlideTransactionFilename(deck, slide)), saga.SlideTransactionRecord{Version: saga.SlideTransactionVersion, DeckID: "pr-7", SlideID: "sidecar", Current: revision.Snapshot, Revisions: []saga.SlideTransactionRevision{revision}})
	writeServerFile(t, filepath.Join(dir, asset), string(visual))
	writeServerFile(t, filepath.Join(dir, sourceName), string(source))
	inventory, err := CaptureAssetInventory(context.Background(), SelectedSnapshot{SagaRoot: fixture.root})
	if err != nil {
		t.Fatal(err)
	}
	native := prepareStaticPackageNative(t, inventory)
	got, err := (SurfacePreparer{}).PrepareStaticPackages(context.Background(), inventory, native, StaticPackageOptions{BasePath: "/org/"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, internal := range got.InternalResources {
		if internal.Asset.Provenance != AssetDiagramSource {
			continue
		}
		found = true
		if internal.Asset.ResourceURL != "" || internal.Asset.Selection.File != sourceName || internal.Asset.Source.Digest != coderef.DigestBytes(source) || internal.NativeOutput != fragmentcache.DigestOutput(source) {
			t.Fatal("lost actual native source-only sidecar receipt")
		}
		for _, entry := range got.Resources {
			if entry.Asset.Selection == internal.Asset.Selection {
				t.Fatal("internal sidecar promoted to public resource")
			}
		}
		for _, artifact := range got.Artifacts {
			if strings.HasSuffix(artifact.Path, "/"+sourceName) {
				t.Fatal("sidecar implementation identity invented a public file URL")
			}
		}
	}
	if !found || !bytes.Contains(got.Manifest.Body, []byte(`"provenance":"authored-diagram-source"`)) {
		t.Fatal("source-only native sidecar discarded from manifest")
	}
}
