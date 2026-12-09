package server

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func staticDocumentAsset(t *testing.T, file, media string, body []byte) (PrepareResult, SurfaceSpec) {
	t.Helper()
	logical := (&url.URL{Path: "/pkg/" + file}).EscapedPath()
	return staticDocumentAssetAt(t, file, logical, media, body)
}

func staticDocumentAssetAt(t *testing.T, file, logical, media string, body []byte) (PrepareResult, SurfaceSpec) {
	t.Helper()
	request := assetRequest(SurfaceAsset, logical, AssetArgs{Package: "owned-package", File: file})
	inputs := authoredAssetInputs(media, body, AssetSourceIdentity{Path: "original/" + file, Commit: "captured-pin"}, AssetHTMLPrototype)
	inputs.ResourceURL = logical
	return staticDocumentAssetFromInputs(t, request, inputs)
}

func staticDocumentAssetFromInputs(t *testing.T, request SurfaceRequest, inputs AssetSurfaceInputs) (PrepareResult, SurfaceSpec) {
	t.Helper()
	producer := AssetSurfaceProducer{Inventory: &AssetInventory{Assets: []CapturedAsset{{Request: request, Inputs: inputs, ResourceURL: inputs.ResourceURL}}}}
	p := SurfacePreparer{Producer: producer}
	spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	result, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	return result, spec
}

func staticDocumentOptions(result PrepareResult) StaticDocumentOptions {
	u := result.Asset.ResourceURL
	return StaticDocumentOptions{BasePath: "/org/repo/", Documents: []StaticDocumentSelection{{Asset: result.Asset.Selection, DocumentPath: u, BaseURL: u}}}
}

func TestStaticDocumentsOwnedSerializerAndArtifacts(t *testing.T) {
	malicious := []byte("<!doctype html><script>parent.evil=1</script></script><script>globalThis.escape=true</script>\u2028\u2029é😺\x00")
	raw, spec := staticDocumentAsset(t, "café #?% literal%2e.html", "text/html; charset=utf-8", malicious)
	inputs := spec.OwnedInputs.(AssetSurfaceInputs)
	inputs.Source.Path = "</script><script>globalThis.metadataEscape=true</script>\u2028\u2029"
	raw, _ = staticDocumentAssetFromInputs(t, spec.SurfaceRequest, inputs)
	before := bytes.Clone(raw.Body)
	p := SurfacePreparer{}
	options := staticDocumentOptions(raw)
	got, err := p.PrepareStaticDocuments(context.Background(), []PrepareResult{raw}, options)
	if err != nil {
		t.Fatal(err)
	}
	var payload staticDocumentPayload
	if err := json.Unmarshal(got.Payload.Body, &payload); err != nil {
		t.Fatal(err)
	}
	decoded := "/org/repo/pkg/café #?% literal%2e.html"
	entry := payload.Documents[decoded]
	if !bytes.Equal(entry.Bytes, malicious) || !reflect.DeepEqual(entry.Asset, *raw.Asset) || entry.Encoding != "utf-8" {
		t.Fatal("serializer lost owned bytes, encoding or original metadata")
	}
	if !bytes.Equal(raw.Body, before) || raw.Asset.Class != AssetActive {
		t.Fatal("projection mutated or blessed native active source")
	}
	if got.Payload.Asset != nil || got.Payload.MediaType != "application/json" || len(got.Artifacts) != 3 {
		t.Fatal("inert data was classified as native source or artifacts were omitted")
	}
	for _, artifact := range got.Artifacts {
		if artifact.Result.Asset != nil || artifact.Result.descriptor.Renderer == assetRenderer() || bytes.Contains(artifact.Result.Body, malicious) {
			t.Fatal("trusted projection confused raw source and generated code")
		}
		switch artifact.Kind {
		case StaticDocumentWrapper:
			if artifact.Path != "/org/repo/pkg/caf%C3%A9%20%23%3F%25%20literal%252e.html" || !bytes.Contains(artifact.Result.Body, []byte("<script defer src=\"/org/repo/_saga/static-documents/")) {
				t.Fatalf("wrapper lost exact escaped document/hashed resource URLs: %s", artifact.Path)
			}
		case StaticDocumentInitializer:
			if !strings.HasSuffix(artifact.Path, staticDocumentHash(artifact.Result.Body)+".initializer.js") ||
				!bytes.HasPrefix(artifact.Result.Body, []byte("globalThis."+staticDocumentField+" = {")) ||
				bytes.Contains(artifact.Result.Body, []byte("</script")) || bytes.ContainsAny(artifact.Result.Body, "\u2028\u2029") {
				t.Fatal("initializer is not serializer-only inert assignment at its content hash")
			}
		case StaticDocumentBootstrap:
			if !strings.HasSuffix(artifact.Path, staticDocumentHash(artifact.Result.Body)+".bootstrap.js") || !bytes.Equal(artifact.Result.Body, staticDocumentBootstrap) {
				t.Fatal("bootstrap name does not describe exact trusted bytes")
			}
		default:
			t.Fatal("unclassified artifact")
		}
	}
	// All outputs are detached from the caller's buffers/options.
	raw.Body[0] = '!'
	options.Documents[0].BaseURL = "/different.html"
	if !bytes.Equal(entry.Bytes, malicious) || !bytes.Equal(before, malicious) {
		t.Fatal("returned projection aliases native input")
	}
}

func TestStaticDocumentsIdentityNormalCacheAndSourceRemoval(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	cacheRoot := t.TempDir()
	source := filepath.Join(root, "index.html")
	writeServerFile(t, source, "<h1>Owned</h1>")
	body, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	raw, spec := staticDocumentAsset(t, "index.html", "text/html; charset=utf-8", body)
	owner := fragmentcache.CacheOwner{SagaRoot: root}
	cache, err := fragmentcache.Open(cacheRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Store: cache}
	key, _ := surfaceContext("static-documents").Key()
	if _, err := p.EnsurePersist(ctx, key, raw); err != nil {
		t.Fatal(err)
	}
	nativeState := assetTreeState(t, root)
	options := staticDocumentOptions(raw)
	first, err := p.PrepareStaticDocuments(ctx, []PrepareResult{raw}, options)
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range append([]PrepareResult{first.Payload}, projectionResults(first)...) {
		if _, err := p.EnsurePersist(ctx, key, result); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(nativeState, assetTreeState(t, root)) {
		t.Fatal("projection wrote authored source/config/index")
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	reopened, err := fragmentcache.Open(cacheRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	hit, ok := reopened.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer)
	if !ok || !bytes.Equal(hit.Body, raw.Body) || hit.Descriptor.Renderer != assetRenderer() {
		t.Fatal("native prefix-neutral entry changed or could not reopen after projection")
	}
	state := assetTreeState(t, cacheRoot)
	lookup := &staticDocumentHitCounter{narrativeLookup: reopened}
	second, err := (SurfacePreparer{Cache: lookup}).PrepareStaticDocuments(ctx, []PrepareResult{raw}, options)
	if err != nil || lookup.hits != len(first.Artifacts)+1 || !reflect.DeepEqual(first, second) || !reflect.DeepEqual(state, assetTreeState(t, cacheRoot)) {
		t.Fatalf("reopened projection was not stable/read-only: %v", err)
	}
	// The native object stays identical under another hosting prefix, while
	// packaging keys/names reflect actual base/document/metadata/payload inputs.
	for _, change := range []string{"base", "captured-resource", "bytes", "source"} {
		t.Run(change, func(t *testing.T) {
			asset, spec := staticDocumentAsset(t, "index.html", "text/html; charset=utf-8", body)
			opt := staticDocumentOptions(asset)
			switch change {
			case "base":
				opt.BasePath = "/another/"
			case "captured-resource":
				asset, _ = staticDocumentAssetAt(t, "index.html", "/captured/other.html", "text/html; charset=utf-8", body)
				opt = staticDocumentOptions(asset)
			case "bytes":
				asset, _ = staticDocumentAsset(t, "index.html", "text/html; charset=utf-8", []byte("<h1>Changed</h1>"))
			case "source":
				inputs := spec.OwnedInputs.(AssetSurfaceInputs)
				inputs.Source.Commit = "another-pin"
				asset, _ = staticDocumentAssetFromInputs(t, spec.SurfaceRequest, inputs)
			}
			changed, err := p.PrepareStaticDocuments(ctx, []PrepareResult{asset}, opt)
			if err != nil || changed.Payload.descriptor.Input == first.Payload.descriptor.Input || changed.Artifacts[0].Path == first.Artifacts[0].Path {
				t.Fatalf("%s absent from projection identity: %v", change, err)
			}
			if path.Base(changed.Artifacts[1].Path) != path.Base(first.Artifacts[1].Path) {
				t.Fatal("payload input changed unrelated trusted bootstrap bytes")
			}
		})
	}
}

type staticDocumentHitCounter struct {
	narrativeLookup
	hits int
}

func (c *staticDocumentHitCounter) Lookup(input fragmentcache.InputKey, surface fragmentcache.Surface, renderer fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
	result, hit := c.narrativeLookup.Lookup(input, surface, renderer)
	if hit {
		c.hits++
	}
	return result, hit
}

// Opt-in real browser test. The managed parent command bounds the entire child
// process tree. The standalone probe starts/stops its own ephemeral headerless
// server and browser; it needs no live Change Saga process or existing port.
func TestStaticDocumentsHeaderlessBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE to an existing Playwright package.json (no install)")
	}
	output := os.Getenv("STATIC_DOCUMENT_BROWSER_OUTPUT")
	if output == "" {
		output = t.TempDir()
	}
	if err := os.MkdirAll(output, 0o700); err != nil {
		t.Fatal(err)
	}
	type file struct {
		Body      []byte `json:"body"`
		MediaType string `json:"media_type"`
	}
	fixture := struct {
		Files       map[string]file `json:"files"`
		Initializer string          `json:"initializer"`
	}{Files: map[string]file{}}
	common := `<script>
window.probe = {origin:self.origin, path:location.pathname, search:location.search, hash:location.hash, href:location.href, base:document.baseURI};
for (const [name, action] of Object.entries({parentDOM:()=>parent.document.body, parentStorage:()=>parent.localStorage, topDOM:()=>top.document.body, openerDOM:()=>top.opener.document.body, localStorage:()=>localStorage.setItem('escape','1'), sessionStorage:()=>sessionStorage.setItem('escape','1'), cookie:()=>document.cookie, topNavigation:()=>top.location.href='/denied/top', parentNavigation:()=>parent.location.href='/denied/parent', indexedDB:()=>indexedDB.open('escape')})) { try {action(); probe[name]=false} catch {probe[name]=true} }
probe.fetchDenied=false;fetch('/denied/fetch').catch(()=>probe.fetchDenied=true);
try {const xhr=new XMLHttpRequest();xhr.open('GET','/denied/xhr');xhr.send()}catch{}
try {navigator.sendBeacon('/denied/beacon','escape')}catch{}
try {new WebSocket('ws://'+location.host+'/denied/socket')}catch{}
const form=document.createElement('form');form.action='/denied/form';form.method='post';document.body.append(form);form.submit();
const object=document.createElement('object');object.data='/denied/object';document.body.append(object);
document.querySelector('base').href='https://denied.invalid/';
probe.baseAfterMutation=document.baseURI;
window.probeReady=true;
</script>`
	documents := []struct{ file, media, source, route, base string }{
		{"index.html", "text/html; charset=utf-8", `<!doctype html><base href="https://denied.invalid/"><link rel="stylesheet" href="assets/styles/main.css"><script src="assets/app.js"></script><img id="picture" src="assets/image.png"><a id="next" href="pages/two.html?mode=1#part">Next</a>` + common, "/pkg/index.html", "/pkg/index.html"},
		{"pages/two.html", "text/html; charset=utf-8", `<!doctype html><link rel="stylesheet" href="../assets/styles/main.css"><script src="../assets/app.js"></script><img id="picture" src="../assets/image.png"><a id="back" href="../index.html?return=1#back">Back</a>` + common, "/pkg/pages/two.html", "/pkg/pages/two.html"},
		{"pages/café #?% literal%2e.html", "text/html; charset=utf-8", `<script src="../assets/app.js"></script><p id="unicode">café 😺 \u2028 \u2029</p>` + common, "/pkg/pages/caf%C3%A9%20%23%3F%25%20literal%252e.html", "/pkg/pages/caf%C3%A9%20%23%3F%25%20literal%252e.html"},
		{"malicious.html", "text/html; charset=utf-8", `</script><script>window.maliciousRan=true;try{parent.document.body.dataset.escaped='yes'}catch{}</script><p id="malicious">` + "\u2028\u2029😺</script>\";globalThis.initializerEscape=true;//" + `</p>` + common, "/pkg/malicious.html", "/pkg/malicious.html"},
		{"assets/original.svg", "image/svg+xml", `<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40" viewBox="0 0 80 40"><rect id="svgRect" width="80" height="40" fill="#123456"/><script>window.svgWorked=true;window.svgParentBlocked=false;try{parent.document.body.dataset.escaped='yes'}catch{window.svgParentBlocked=true}</script></svg>`, "/active/vector.html", "/pkg/assets/original.svg"},
		{"encoded.html", "text/html; charset=windows-1252", "<p id=encoded>caf\xe9</p>" + common, "/pkg/encoded.html", "/pkg/encoded.html"},
	}
	assets := []PrepareResult{}
	options := StaticDocumentOptions{BasePath: "/org/repo/"}
	for _, doc := range documents {
		asset, _ := staticDocumentAsset(t, doc.file, doc.media, []byte(doc.source))
		assets = append(assets, asset)
		base := doc.base
		if strings.HasPrefix(doc.media, "text/html") {
			base = ""
		} // derive from native receipt in the actual browser fixture
		options.Documents = append(options.Documents, StaticDocumentSelection{Asset: asset.Asset.Selection, DocumentPath: doc.route, BaseURL: base})
	}
	utf16Source := utf16.Encode([]rune("<p id=encoded>café 😺</p>" + common))
	utf16Bytes := []byte{0xff, 0xfe}
	for _, value := range utf16Source {
		utf16Bytes = binary.LittleEndian.AppendUint16(utf16Bytes, value)
	}
	utf16Asset, _ := staticDocumentAsset(t, "utf16.html", "text/html", utf16Bytes)
	assets = append(assets, utf16Asset)
	options.Documents = append(options.Documents, StaticDocumentSelection{Asset: utf16Asset.Asset.Selection, DocumentPath: "/pkg/utf16.html", BaseURL: "/pkg/utf16.html"})
	// Hostile package names retain their ordinary paths and cannot replace any
	// generated initializer/bootstrap. The package peer will copy such resources.
	for _, name := range []string{"payload.js", "wrapper.js"} {
		fixture.Files["/org/repo/pkg/"+name] = file{Body: []byte("globalThis.namespaceEscape=true"), MediaType: "text/javascript"}
		asset, _ := staticDocumentAsset(t, name, "text/javascript", fixture.Files["/org/repo/pkg/"+name].Body)
		assets = append(assets, asset)
	}
	got, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), assets, options)
	if err != nil {
		t.Fatal(err)
	}
	for _, artifact := range got.Artifacts {
		fixture.Files[artifact.Path] = file{Body: artifact.Result.Body, MediaType: artifact.Result.MediaType}
		if artifact.Kind == StaticDocumentInitializer {
			fixture.Initializer = artifact.Path
		}
	}
	fixture.Files["/org/repo/pkg/assets/app.js"] = file{Body: []byte("window.nativeClassic=true;"), MediaType: "text/javascript"}
	fixture.Files["/org/repo/pkg/assets/styles/main.css"] = file{Body: []byte(`@import "../common.css";body{background-image:url(../image.png)}`), MediaType: "text/css"}
	fixture.Files["/org/repo/pkg/assets/common.css"] = file{Body: []byte(`body{color:rgb(12,34,56)}`), MediaType: "text/css"}
	fixture.Files["/org/repo/pkg/assets/image.png"] = file{Body: []byte{137, 80, 78, 71, 13, 10, 26, 10, 0, 0, 0, 13, 73, 72, 68, 82, 0, 0, 0, 1, 0, 0, 0, 1, 8, 4, 0, 0, 0, 181, 28, 12, 2, 0, 0, 0, 11, 73, 68, 65, 84, 120, 218, 99, 100, 248, 15, 0, 1, 5, 1, 1, 39, 24, 227, 102, 0, 0, 0, 0, 73, 69, 78, 68, 174, 66, 96, 130}, MediaType: "image/png"}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	fixturePath := filepath.Join(output, "fixture.json")
	if err := os.WriteFile(fixturePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	probe, err := filepath.Abs("../../e2e/support/static-documents-probe.mjs")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), "node", probe, fixturePath, output)
	log, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("headerless browser probe: %v\n%s", err, log)
	}
	t.Logf("%s", log)
}

func projectionResults(projection StaticDocumentProjection) []PrepareResult {
	results := []PrepareResult{}
	for _, artifact := range projection.Artifacts {
		results = append(results, artifact.Result)
	}
	return results
}

func TestStaticDocumentsRefuseIncompleteUnsupportedAndUnsafe(t *testing.T) {
	for _, test := range []string{"pending", "missing-metadata", "missing-descriptor", "mutated-bytes", "bad-digest", "bad-provenance", "bad-selection", "missing-selection", "duplicate-selection", "duplicate-route", "svg-route", "xml", "xhtml", "unsupported-encoding", "passive", "namespace-resource", "namespace-member", "namespace-route", "namespace-base", "external-base", "traversal", "encoded-traversal", "double-slash", "query", "fragment", "noncanonical-escape", "no-base", "no-documents"} {
		t.Run(test, func(t *testing.T) {
			raw, _ := staticDocumentAsset(t, "index.html", "text/html; charset=utf-8", []byte("<h1>Owned</h1>"))
			options := staticDocumentOptions(raw)
			assets := []PrepareResult{raw}
			switch test {
			case "pending":
				assets[0].Completion = SurfacePending
			case "missing-metadata":
				assets[0].Asset = nil
			case "missing-descriptor":
				assets[0].descriptor = nil
			case "mutated-bytes":
				assets[0].Body = []byte("changed")
			case "bad-digest":
				assets[0].OutputDigest = ""
			case "bad-provenance":
				assets[0].Asset.Provenance = "guessed-from-filename"
			case "bad-selection":
				assets[0].Asset.Selection.File = "../unsafe.html"
			case "missing-selection":
				options.Documents[0].Asset.File = "missing.html"
			case "duplicate-selection":
				assets = append(assets, raw)
			case "duplicate-route":
				options.Documents = append(options.Documents, options.Documents[0])
			case "svg-route":
				options.Documents[0].DocumentPath = "/unsafe.svg"
			case "xml", "xhtml":
				media := "application/xml"
				if test == "xhtml" {
					media = "application/xhtml+xml"
				}
				assets[0], _ = staticDocumentAsset(t, "index.html", media, []byte("<root/>"))
			case "unsupported-encoding":
				assets[0], _ = staticDocumentAsset(t, "index.html", "image/svg+xml; charset=unknown", []byte("<svg/>"))
			case "passive":
				assets[0], _ = staticDocumentAsset(t, "index.html", "text/plain", []byte("<h1>Not HTML</h1>"))
			case "namespace-resource":
				assets[0].Asset.ResourceURL = "/_saga/static-documents/payload.js"
			case "namespace-member":
				assets[0].Asset.Selection.File = "_saga/static-documents/payload.js"
			case "namespace-route":
				options.Documents[0].DocumentPath = "/_saga/static-documents/index.html"
			case "namespace-base":
				options.Documents[0].BaseURL = "/_saga/static-documents/index.html"
			case "external-base":
				options.Documents[0].BaseURL = "https://example.test/index.html"
			case "traversal":
				options.Documents[0].DocumentPath = "/pkg/../index.html"
			case "encoded-traversal":
				options.Documents[0].DocumentPath = "/pkg/%2e%2e/index.html"
			case "double-slash":
				options.BasePath = "//outside/"
			case "query":
				options.Documents[0].DocumentPath += "?sandbox=1"
			case "fragment":
				options.Documents[0].DocumentPath += "#sandbox"
			case "noncanonical-escape":
				options.Documents[0].DocumentPath = "/pkg/%69ndex.html"
			case "no-base":
				options.BasePath = ""
			case "no-documents":
				options.Documents = nil
			}
			if _, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), assets, options); err == nil {
				t.Fatalf("accepted %s", test)
			}
		})
	}
}

func TestStaticDocumentsEncodingAndSVGHTMLRoute(t *testing.T) {
	for _, test := range []struct {
		media    string
		bytes    []byte
		encoding string
	}{
		{"text/html", []byte("<meta charset=windows-1252><p>caf\xe9</p>"), "windows-1252"},
		{"text/html; charset=utf-8", []byte("<p>café</p>"), "utf-8"},
		{"text/html", []byte{0xff, 0xfe, '<', 0, 'p', 0, '>', 0}, "utf-16le"},
		{"image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><text>café</text></svg>`), "utf-8"},
		{"image/svg+xml", []byte(`<?xml version="1.0" encoding="iso-8859-1"?><svg/>`), "windows-1252"},
	} {
		t.Run(fmt.Sprint(test.media, test.encoding), func(t *testing.T) {
			file := "original.svg"
			if strings.HasPrefix(test.media, "text/html") {
				file = "original.html"
			}
			raw, _ := staticDocumentAsset(t, file, test.media, test.bytes)
			options := staticDocumentOptions(raw)
			if strings.HasPrefix(test.media, "image/svg+xml") {
				options.Documents[0].DocumentPath = "/active/vector.html"
			}
			got, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{raw}, options)
			if err != nil {
				t.Fatal(err)
			}
			var data staticDocumentPayload
			if err := json.Unmarshal(got.Payload.Body, &data); err != nil {
				t.Fatal(err)
			}
			entry := data.Documents["/org/repo"+options.Documents[0].DocumentPath]
			if entry.Encoding != test.encoding || entry.BaseURL != "/org/repo/pkg/"+file || !bytes.Equal(entry.Bytes, raw.Body) {
				t.Fatalf("lost encoding/original SVG base/bytes: %+v", entry)
			}
		})
	}
}

func TestStaticDocumentsEmptyOwnedDocument(t *testing.T) {
	raw, _ := staticDocumentAsset(t, "empty.html", "text/html; charset=utf-8", nil)
	// nil and []byte{} have the same owned content/digest. Both must transport
	// an empty base64 string, rather than the unrelated base64 text "null".
	for _, body := range [][]byte{nil, {}} {
		raw.Body = body
		got, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{raw}, staticDocumentOptions(raw))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(got.Payload.Body, []byte(`"bytes":""`)) || bytes.Contains(got.Payload.Body, []byte(`"bytes":null`)) {
			t.Fatal("empty source did not serialize as empty base64")
		}
	}
}

func TestStaticDocumentsCapturedBaseAndExactNativeReceipt(t *testing.T) {
	raw, _ := staticDocumentAsset(t, "index.html", "text/html; charset=utf-8", []byte("<p>Captured</p>"))
	options := staticDocumentOptions(raw)
	explicit, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{raw}, options)
	if err != nil {
		t.Fatal(err)
	}
	options.Documents[0].BaseURL = ""
	derived, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{raw}, options)
	if err != nil || !reflect.DeepEqual(explicit, derived) {
		t.Fatalf("derived captured base differed from exact explicit base: %v", err)
	}
	for _, base := range []string{"/another/index.html", "https://foreign.invalid/index.html", "/pkg/index.html?sandbox=1", "/pkg/index.html#opaque", "/pkg/%69ndex.html", "/org/repo/pkg/index.html"} {
		options.Documents[0].BaseURL = base
		if _, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{raw}, options); err == nil {
			t.Fatalf("accepted base unbound to native resource URL: %s", base)
		}
	}
	for _, change := range []string{"missing-resource", "unmatched-resource", "selection-file", "selection-scheme", "selection-package", "class", "provenance", "headers", "descriptor-status", "descriptor-input", "descriptor-request", "html-route"} {
		t.Run(change, func(t *testing.T) {
			asset, _ := staticDocumentAsset(t, "index.html", "text/html; charset=utf-8", []byte("<p>Captured</p>"))
			options := staticDocumentOptions(asset)
			switch change {
			case "missing-resource":
				asset.Asset.ResourceURL = ""
			case "unmatched-resource":
				asset.Asset.ResourceURL = "/forged/index.html"
				options.Documents[0].BaseURL = asset.Asset.ResourceURL
			case "selection-file":
				asset.Asset.Selection.File = "other.html"
				options.Documents[0].Asset = asset.Asset.Selection
			case "selection-scheme":
				asset.Asset.Selection.Scheme = "dark"
				options.Documents[0].Asset = asset.Asset.Selection
			case "selection-package":
				asset.Asset.Selection.Package = "another-package"
				options.Documents[0].Asset = asset.Asset.Selection
			case "class":
				asset.Asset.Class = AssetPassive
			case "provenance":
				asset.Asset.Provenance = AssetNativeRenderer
			case "headers":
				asset.Headers = append(asset.Headers, fragmentcache.Header{Name: fragmentcache.HeaderContentTypeOptions, Value: "nosniff"})
			case "descriptor-status":
				asset.descriptor.Status = 201
			case "descriptor-input":
				asset.descriptor.Input = ""
			case "descriptor-request":
				asset.descriptor.Surface.Target = `{"Kind":"native-asset","Args":{"Package":"other","File":"index.html"}}`
			case "html-route":
				options.Documents[0].DocumentPath = "/arbitrary.html"
			}
			if _, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{asset}, options); err == nil {
				t.Fatal("accepted unmatched/changed native receipt")
			}
		})
	}
	// Scheme/payload variants can be distinct valid native selections, but must
	// never select a last writer at a shared HTML artifact path.
	_, spec := staticDocumentAsset(t, "index.html", "text/html; charset=utf-8", []byte("<p>Captured</p>"))
	request := spec.SurfaceRequest
	args := request.CanonicalArgs.(AssetArgs)
	args.Scheme = "dark"
	request.CanonicalArgs = args
	inputs := spec.OwnedInputs.(AssetSurfaceInputs)
	inputs.Bytes = []byte("<p>Dark variant</p>")
	dark, _ := staticDocumentAssetFromInputs(t, request, inputs)
	options = staticDocumentOptions(raw)
	options.Documents = append(options.Documents, staticDocumentOptions(dark).Documents[0])
	if _, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{raw, dark}, options); err == nil {
		t.Fatal("accepted incompatible scheme/payload at the same document route")
	}
}

func TestStaticDocumentsDeterministicSelectionAndNamespaceAncestors(t *testing.T) {
	first, _ := staticDocumentAsset(t, "index.html", "text/html; charset=utf-8", []byte("<p>First</p>"))
	second, _ := staticDocumentAsset(t, "pages/two.html", "text/html; charset=utf-8", []byte("<p>Second</p>"))
	options := staticDocumentOptions(first)
	options.Documents = append(options.Documents, staticDocumentOptions(second).Documents[0])
	a, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{first, second}, options)
	if err != nil {
		t.Fatal(err)
	}
	options.Documents[0], options.Documents[1] = options.Documents[1], options.Documents[0]
	b, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{second, first}, options)
	if err != nil || !reflect.DeepEqual(a, b) {
		t.Fatalf("input iteration order changed projection: %v", err)
	}
	for _, resource := range []string{"/_saga", "/_saga/static-documents", "/_saga/static-documents/child.js"} {
		t.Run(resource, func(t *testing.T) {
			asset, _ := staticDocumentAssetAt(t, "payload.js", resource, "text/javascript", []byte("globalThis.escape=true"))
			if _, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{first, asset}, staticDocumentOptions(first)); err == nil {
				t.Fatal("allowed a file to replace/obstruct trusted namespace")
			}
		})
	}
	for _, label := range []string{"x-user-defined", "replacement", "utf-32"} {
		asset, _ := staticDocumentAsset(t, "original.svg", "image/svg+xml; charset="+label, []byte("<svg/>"))
		options := staticDocumentOptions(asset)
		options.Documents[0].DocumentPath = "/active.html"
		if _, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{asset}, options); err == nil {
			t.Fatalf("accepted unsupported native decoder %s", label)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (SurfacePreparer{}).PrepareStaticDocuments(ctx, []PrepareResult{first}, staticDocumentOptions(first)); err != context.Canceled {
		t.Fatalf("ignored cancellation: %v", err)
	}
}

func TestStaticDocumentsTrustedPolicyAndClassicTransport(t *testing.T) {
	code := string(staticDocumentBootstrap)
	for _, required := range []string{`self === top || self.origin !== "null"`, `location.protocol !== "http:" && location.protocol !== "https:"`, `frame.setAttribute("sandbox", "allow-scripts")`, `frame.src = location.href`, `document.open()`, `document.close()`, `connect-src 'none'`, `form-action 'none'`, `object-src 'none'`, `base-uri 'none'`} {
		if !strings.Contains(code, required) {
			t.Errorf("missing boundary %s", required)
		}
	}
	for _, forbidden := range []string{"allow-same-origin", "srcdoc", "fetch(", "eval(", "new Function", "serviceWorker"} {
		if strings.Contains(code, forbidden) {
			t.Errorf("unexpected capability %s", forbidden)
		}
	}
	if !strings.HasPrefix(authoredContentPolicy, "sandbox allow-scripts;") {
		t.Fatal("native live HTTP policy changed")
	}
	policy := strings.TrimSuffix(strings.TrimPrefix(authoredContentPolicy, "sandbox allow-scripts; "), "; frame-ancestors 'self'")
	if !strings.Contains(code, `const policy = "`+policy+`";`) {
		t.Fatal("static meta resource policy diverges from native bounded capabilities")
	}
}

func TestStaticDocumentsProvidedResourceRouteCollisions(t *testing.T) {
	html, _ := staticDocumentAsset(t, "index.html", "text/html; charset=utf-8", []byte("<p>Matching active source</p>"))
	svg, _ := staticDocumentAsset(t, "original.svg", "image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
	for _, source := range []PrepareResult{html, svg} {
		for _, kind := range []string{"passive", "passive-ancestor", "passive-descendant", "other-html", "other-svg", "native"} {
			t.Run(string(source.MediaType)+"/"+kind, func(t *testing.T) {
				options := staticDocumentOptions(source)
				if source.MediaType == "image/svg+xml" {
					options.Documents[0].DocumentPath = "/active/open.html"
				}
				route := options.Documents[0].DocumentPath
				media, body := "text/css", []byte("body{color:red}")
				if kind == "other-html" {
					media, body = "text/html; charset=utf-8", []byte("<p>Other document</p>")
				}
				if kind == "other-svg" {
					media, body = "image/svg+xml", []byte("<svg/>")
				}
				resource := route
				if kind == "passive-ancestor" {
					resource = path.Dir(route)
				}
				if kind == "passive-descendant" {
					resource = route + "/child.css"
				}
				other, spec := staticDocumentAssetAt(t, "different-resource", resource, media, body)
				if kind == "native" {
					inputs := spec.OwnedInputs.(AssetSurfaceInputs)
					inputs.Class = AssetNative
					inputs.Provenance = AssetNativeShell
					inputs.Headers = nil
					other, _ = staticDocumentAssetFromInputs(t, spec.SurfaceRequest, inputs)
				}
				if _, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{source, other}, options); err == nil || !strings.Contains(err.Error(), "overwrite a different provided resource") {
					t.Fatalf("allowed %s wrapper to replace provided %s resource: %v", source.MediaType, kind, err)
				}
			})
		}
	}
	// Ordinary authored filenames remain safe and never substitute for generated
	// code. Matching active HTML may replace only its own captured resource.
	payload, _ := staticDocumentAsset(t, "payload.js", "text/javascript", []byte("window.authoredPayload=true"))
	wrapper, _ := staticDocumentAsset(t, "wrapper.js", "text/javascript", []byte("window.authoredWrapper=true"))
	if _, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{html, payload, wrapper}, staticDocumentOptions(html)); err != nil {
		t.Fatalf("refused matching HTML with safe ordinary package names: %v", err)
	}
	options := staticDocumentOptions(svg)
	options.Documents[0].DocumentPath = "/active/free.html"
	if _, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{svg, payload, wrapper}, options); err != nil {
		t.Fatalf("refused free SVG HTML route: %v", err)
	}
	options.Documents = append(options.Documents, options.Documents[0])
	options.Documents[1].DocumentPath = options.Documents[0].DocumentPath + "/nested.html"
	options.Documents = append(options.Documents, options.Documents[0])
	options.Documents[2].DocumentPath = options.Documents[0].DocumentPath + "-peer.html"
	if _, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{svg}, options); err == nil {
		t.Fatal("allowed a generated HTML file to replace another generated route's directory")
	}
}

func TestStaticDocumentsConcurrentNormalCachePublication(t *testing.T) {
	raw, _ := staticDocumentAsset(t, "index.html", "text/html; charset=utf-8", []byte("<p>Shared owned input</p>"))
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Store: cache}
	key, _ := surfaceContext("concurrent-static-documents").Key()
	options := staticDocumentOptions(raw)
	var workers sync.WaitGroup
	results := make(chan StaticDocumentProjection, 4)
	errors := make(chan error, 4)
	for range 4 {
		workers.Go(func() {
			projection, err := p.PrepareStaticDocuments(context.Background(), []PrepareResult{raw}, options)
			if err != nil {
				errors <- err
				return
			}
			for _, result := range append([]PrepareResult{raw, projection.Payload}, projectionResults(projection)...) {
				if _, err := p.EnsurePersist(context.Background(), key, result); err != nil {
					errors <- err
					return
				}
			}
			results <- projection
		})
	}
	workers.Wait()
	close(results)
	close(errors)
	for err := range errors {
		t.Error(err)
	}
	var first *StaticDocumentProjection
	for result := range results {
		if first == nil {
			first = &result
			continue
		}
		if !reflect.DeepEqual(*first, result) {
			t.Fatal("concurrent preparation changed deterministic artifacts")
		}
	}
	if first == nil {
		t.Fatal("no successful concurrent projection")
	}
	for _, result := range append([]PrepareResult{raw, first.Payload}, projectionResults(*first)...) {
		descriptor := result.descriptor
		if _, hit := cache.Lookup(descriptor.Input, descriptor.Surface, descriptor.Renderer); !hit {
			t.Fatal("concurrent publication lost normal native/projected object")
		}
	}
}
