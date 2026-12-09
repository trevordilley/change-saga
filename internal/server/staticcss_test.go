package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func staticFontOptions() StaticFontOptions {
	return StaticFontOptions{BasePath: "/org/repo/", Packages: []StaticFontPackage{{Package: "owned-package", RootURL: "/pkg/"}}}
}
func staticFontFixture(t *testing.T, css string) (PrepareResult, PrepareResult) {
	t.Helper()
	source, _ := staticDocumentAsset(t, "styles/main.css", "text/css; charset=utf-8", []byte(css))
	font, _ := staticDocumentAsset(t, "fonts/café #%.ttf", "font/ttf", []byte("exact font fixture"))
	return source, font
}
func TestStaticCSSURLTokensPreserveEveryUnrelatedByte(t *testing.T) {
	css := `/* @font-face{src:url(missing.ttf)} */
@import url('../nested/base.css?x=1#part') layer(base) supports(display:grid) screen and (min-width:1px);
@supports (display:grid) { @FoNt-FaCe { font-family:"url(missing.ttf)"; s\72 c : local("Local Font"), u\72l( '../fonts/caf\e9 \ \25 23\25 25.ttf?v=2#face' /* keep */ ) format("truetype"); } }
p{content:"url(missing.ttf)";background:url('../image.ttf?raw=1#part');--url:"@font-face"}
@font-face{font-family:Second;src:URL(../fonts/caf%C3%A9%20%23%25.ttf)}
`
	source, font := staticFontFixture(t, css)
	before := bytes.Clone(source.Body)
	got, err := (SurfacePreparer{}).PrepareStaticFonts(context.Background(), []PrepareResult{source, font}, staticFontOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Resources) != 1 {
		t.Fatal("missing stylesheet projection")
	}
	r := got.Resources[0]
	data := "data:font/ttf;base64," + base64.StdEncoding.EncodeToString(font.Body)
	want := strings.ReplaceAll(css, `../fonts/caf\e9 \ \25 23\25 25.ttf?v=2#face`, data+"#face")
	want = strings.ReplaceAll(want, "../fonts/caf%C3%A9%20%23%25.ttf", data)
	if string(r.Result.Body) != want {
		t.Fatalf("unexpected token edits: %s", r.Result.Body)
	}
	if !bytes.Equal(source.Body, before) || r.Path != "/org/repo/pkg/styles/main.css" || r.Result.Asset != nil {
		t.Fatal("modified native or confused projection authority")
	}
	content, media, err := staticFontContent(source, r)
	if err != nil || !bytes.Equal(content, r.Result.Body) || media != source.MediaType {
		t.Fatalf("receipt: %v", err)
	}
}
func TestStaticCSSRequiredFontsContainmentAndFailure(t *testing.T) {
	for _, test := range []struct{ name, url, want string }{
		{"missing", "../fonts/missing.ttf", "required contained font"}, {"escaped traversal", `\2e\2e/\2e\2e/out.ttf`, "containment"}, {"percent traversal", "%2e%2e/%2e%2e/out.ttf", "containment"}, {"encoded slash", "..%2f..%2fout.ttf", "containment"}, {"backslash", `..\\out.ttf`, "unsafe font path"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source, font := staticFontFixture(t, `@font-face{src:url("`+test.url+`")}`)
			_, err := (SurfacePreparer{}).PrepareStaticFonts(context.Background(), []PrepareResult{source, font}, staticFontOptions())
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected %s: %v", test.want, err)
			}
		})
	}
	source, font := staticFontFixture(t, `@font-face{src:url(https://fonts.invalid/remote.ttf),url(//fonts.invalid/a.ttf),url(data:font/ttf;base64,AA==)}p{background:url(missing.png)}`)
	got, err := (SurfacePreparer{}).PrepareStaticFonts(context.Background(), []PrepareResult{source, font}, staticFontOptions())
	if err != nil || len(got.Resources) != 0 {
		t.Fatalf("remote/data or image URL rewritten: %v", err)
	}
	for _, mutation := range []string{"pending", "failed", "body", "media", "metadata", "absent-root", "canceled", "empty", "wrong-media"} {
		t.Run(mutation, func(t *testing.T) {
			s, f := staticFontFixture(t, `@font-face{src:url('../fonts/caf%C3%A9%20%23%25.ttf')}`)
			options := staticFontOptions()
			ctx := context.Background()
			switch mutation {
			case "pending":
				s.Completion = SurfacePending
			case "failed":
				s.Completion = SurfaceFailed
			case "body":
				s.Body = []byte("tampered")
			case "media":
				s.MediaType = "text/plain"
			case "metadata":
				s.Asset.Selection.File = "other.css"
			case "absent-root":
				options.Packages = nil
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "empty":
				f, _ = staticDocumentAsset(t, "fonts/café #%.ttf", "font/ttf", nil)
			case "wrong-media":
				f, _ = staticDocumentAsset(t, "fonts/café #%.ttf", "image/png", []byte("image"))
			}
			lookup := &staticCSSLookupCounter{}
			if _, err := (SurfacePreparer{Cache: lookup}).PrepareStaticFonts(ctx, []PrepareResult{s, f}, options); err == nil {
				t.Fatal("invalid input accepted")
			}
			if lookup.calls != 0 {
				t.Fatal("looked up cache before required input validation")
			}
		})
	}
}
func TestStaticCSSEncodingPreservesOriginalRepresentation(t *testing.T) {
	source, font := staticFontFixture(t, "")
	for _, test := range []struct {
		name, media string
		bytes       []byte
	}{
		{"charset", "text/css", []byte("@charset \"windows-1252\";/*caf\xe9*/@font-face{src:url('../fonts/caf%C3%A9%20%23%25.ttf')}p{content:'caf\xe9'}")},
		{"http", "text/css; charset=windows-1252", []byte("/*caf\xe9*/@font-face{src:url('../fonts/caf%C3%A9%20%23%25.ttf')}")},
		{"bom", "text/css; charset=windows-1252", append([]byte{0xef, 0xbb, 0xbf}, []byte("/*café*/@font-face{src:url('../fonts/caf%C3%A9%20%23%25.ttf')}")...)},
	} {
		t.Run(test.name, func(t *testing.T) {
			source, _ = staticDocumentAsset(t, "styles/main.css", test.media, test.bytes)
			projection, err := (SurfacePreparer{}).PrepareStaticFonts(context.Background(), []PrepareResult{source, font}, staticFontOptions())
			if err != nil {
				t.Fatal(err)
			}
			want := bytes.ReplaceAll(test.bytes, []byte("../fonts/caf%C3%A9%20%23%25.ttf"), []byte(staticFontDataURL(font, "")))
			if len(projection.Resources) != 1 || !bytes.Equal(projection.Resources[0].Result.Body, want) || projection.Resources[0].Result.MediaType != test.media {
				t.Fatal("encoding/unrelated bytes changed")
			}
		})
	}
	for _, label := range []string{"utf-16le", "utf-16be"} {
		codec, _ := charsetForStaticTest(label)
		text := `/*café 😺*/@font-face{src:url('../fonts/caf%C3%A9%20%23%25.ttf')}`
		encoded, err := codec.encode(text)
		if err != nil {
			t.Fatal(err)
		}
		s, _ := staticDocumentAsset(t, "styles/main.css", "text/css", encoded)
		got, err := (SurfacePreparer{}).PrepareStaticFonts(context.Background(), []PrepareResult{s, font}, staticFontOptions())
		if err != nil {
			t.Fatal(err)
		}
		want, _ := codec.encode(strings.ReplaceAll(text, "../fonts/caf%C3%A9%20%23%25.ttf", staticFontDataURL(font, "")))
		if !bytes.Equal(got.Resources[0].Result.Body, want) {
			t.Fatal("UTF-16 representation changed")
		}
	}
}
func charsetForStaticTest(label string) (staticFontEncoding, error) {
	bom := []byte{0xff, 0xfe}
	if label == "utf-16be" {
		bom = []byte{0xfe, 0xff}
	}
	_, e, err := decodeStaticFontText(bom, "text/css", false)
	return e, err
}
func staticNativeDiagram(t *testing.T) (PrepareResult, []PrepareResult) {
	t.Helper()
	d := diagram.New()
	d.Width = 640
	d.Height = 240
	d.Elements = []diagram.Element{{ID: "label", Kind: "text", Label: "Measured native diagram", X: 24, Y: 20, Width: 570, Height: 40, Style: "normal"}, {ID: "code", Kind: "code", Label: "Native code", Code: "const value = 42;", X: 24, Y: 80, Width: 570, Height: 130, Style: "code"}}
	body, err := diagram.Render(d, diagram.Options{Title: "Native font geometry"})
	if err != nil {
		t.Fatal(err)
	}
	args := AssetArgs{Package: "owned-package", File: "diagrams/native.svg"}
	inputs := authoredAssetInputs("image/svg+xml", body, AssetSourceIdentity{Path: "diagrams/native.svg"}, AssetAuthoredSlide)
	inputs.ResourceURL = "/pkg/diagrams/native.svg"
	source, _ := staticDocumentAssetFromInputs(t, assetRequest(SurfaceAsset, inputs.ResourceURL, args), inputs)
	fonts := []PrepareResult{}
	for _, font := range []struct {
		url  string
		read func() ([]byte, string)
	}{{diagram.FontPath, diagram.Font}, {diagram.MonoFontPath, diagram.MonoFont}} {
		data, _ := font.read()
		args := AssetArgs{Package: "native-font", File: filepath.Base(font.url)}
		result, _ := staticDocumentAssetFromInputs(t, assetRequest(SurfaceAsset, font.url, args), AssetSurfaceInputs{Bytes: data, MediaType: "font/ttf", Class: AssetNative, Provenance: AssetNativeFont, ResourceURL: font.url})
		fonts = append(fonts, result)
	}
	return source, fonts
}
func svgWithoutStyles(t *testing.T, data []byte) string {
	t.Helper()
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var out bytes.Buffer
	encoder := xml.NewEncoder(&out)
	depth := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		switch token := token.(type) {
		case xml.StartElement:
			if token.Name.Local == "style" || depth > 0 {
				depth++
				continue
			}
		case xml.EndElement:
			if depth > 0 {
				depth--
				continue
			}
		}
		if depth == 0 {
			if err := encoder.EncodeToken(token); err != nil {
				t.Fatal(err)
			}
		}
	}
	encoder.Flush()
	return out.String()
}
func TestStaticCSSNativeSVGFontsAndReceiptBinding(t *testing.T) {
	source, fonts := staticNativeDiagram(t)
	inputs := append([]PrepareResult{source}, fonts...)
	projection, err := (SurfacePreparer{}).PrepareStaticFonts(context.Background(), inputs, staticFontOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(projection.Resources) != 1 {
		t.Fatal("native fonts missing")
	}
	r := projection.Resources[0]
	if r.Path != "/org/repo/pkg/diagrams/native.svg" || r.ResourceURL != source.Asset.ResourceURL {
		t.Fatal("captured authored SVG resource identity changed")
	}
	body, _, err := staticFontContent(source, r)
	if err != nil {
		t.Fatal(err)
	}
	if svgWithoutStyles(t, body) != svgWithoutStyles(t, source.Body) {
		t.Fatal("SVG geometry/text/metadata changed")
	}
	for _, font := range fonts {
		if !bytes.Contains(body, []byte(base64.StdEncoding.EncodeToString(font.Body))) {
			t.Fatal("actual bundled font bytes absent")
		}
	}
	if bytes.Contains(body, []byte(`src:url(&#34;/_diagram/fonts/`)) {
		t.Fatal("external native font remains")
	}
	for _, mutation := range []string{"body", "descriptor", "selection", "source", "native-canonical-request", "media", "path"} {
		t.Run(mutation, func(t *testing.T) {
			copy := r
			copy.Result.Body = bytes.Clone(r.Result.Body)
			copy.Result.descriptor = new(fragmentcache.Descriptor)
			*copy.Result.descriptor = *r.Result.descriptor
			s := source
			switch mutation {
			case "body":
				copy.Result.Body[0] = '!'
			case "descriptor":
				copy.Result.descriptor.Input = source.descriptor.Input
			case "selection":
				copy.Source.File = "other.svg"
			case "source":
				s.OutputDigest = "changed"
			case "native-canonical-request":
				s.descriptor = new(fragmentcache.Descriptor)
				*s.descriptor = *source.descriptor
				s.descriptor.Surface.Target = strings.Replace(s.descriptor.Surface.Target, `"Kind":"native-asset"`, `"Kind":"native-visual"`, 1)
				if s.descriptor.Surface.Target == source.descriptor.Surface.Target {
					t.Fatal("fixture did not substitute native canonical request")
				}
				if err := validateStaticDocumentAsset(s); err != nil {
					t.Fatalf("fixture must reach exact receipt binding: %v", err)
				}
			case "media":
				copy.Result.MediaType = "text/html"
			case "path":
				copy.Path = "/forged.svg"
			}
			_, _, err := staticFontContent(s, copy)
			if err == nil {
				t.Fatal("forged receipt accepted")
			}
		})
	}
}
func TestStaticCSSNormalStoreReuseAndActualDependencies(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	writeServerFile(t, filepath.Join(root, "styles/main.css"), `@font-face{src:url('../fonts/caf%C3%A9%20%23%25.ttf')}`)
	writeServerFile(t, filepath.Join(root, "fonts/café #%.ttf"), "exact font fixture")
	cacheRoot := t.TempDir()
	owner := fragmentcache.CacheOwner{SagaRoot: root}
	store, err := fragmentcache.Open(cacheRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	cssBytes, err := os.ReadFile(filepath.Join(root, "styles/main.css"))
	if err != nil {
		t.Fatal(err)
	}
	fontBytes, err := os.ReadFile(filepath.Join(root, "fonts/café #%.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	source, _ := staticDocumentAsset(t, "styles/main.css", "text/css; charset=utf-8", cssBytes)
	font, _ := staticDocumentAsset(t, "fonts/café #%.ttf", "font/ttf", fontBytes)
	p := SurfacePreparer{Store: store}
	key, _ := surfaceContext("static-fonts").Key()
	if _, err := p.EnsurePersist(ctx, key, source); err != nil {
		t.Fatal(err)
	}
	if _, err := p.EnsurePersist(ctx, key, font); err != nil {
		t.Fatal(err)
	}
	sourceState := assetTreeState(t, root)
	first, err := p.PrepareStaticFonts(ctx, []PrepareResult{source, font}, staticFontOptions())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range first.Resources {
		if _, err := p.EnsurePersist(ctx, key, r.Result); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(sourceState, assetTreeState(t, root)) {
		t.Fatal("projection mutated original source")
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	reopened, err := fragmentcache.Open(cacheRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, nativeSource := range []PrepareResult{source, font} {
		native, ok := reopened.Lookup(nativeSource.descriptor.Input, nativeSource.descriptor.Surface, nativeSource.descriptor.Renderer)
		if !ok || !bytes.Equal(native.Body, nativeSource.Body) {
			t.Fatal("native stylesheet/font cache entry changed")
		}
	}
	lookup := &staticDocumentHitCounter{narrativeLookup: reopened}
	before := assetTreeState(t, cacheRoot)
	second, err := (SurfacePreparer{Cache: lookup}).PrepareStaticFonts(ctx, []PrepareResult{font, source}, staticFontOptions())
	if err != nil || lookup.hits != 1 || !reflect.DeepEqual(first, second) || !reflect.DeepEqual(before, assetTreeState(t, cacheRoot)) {
		t.Fatalf("normal cache reuse failed after source cleanup: %v", err)
	}
	for _, change := range []string{"prefix", "font", "unused"} {
		t.Run(change, func(t *testing.T) {
			options := staticFontOptions()
			s, f := staticFontFixture(t, string(source.Body))
			assets := []PrepareResult{s, f}
			switch change {
			case "prefix":
				options.BasePath = "/different/"
			case "font":
				f, _ = staticDocumentAsset(t, "fonts/café #%.ttf", "font/ttf", []byte("different actual bytes"))
				assets[1] = f
			case "unused":
				unused, _ := staticDocumentAsset(t, "fonts/unused.ttf", "font/ttf", []byte("unused"))
				assets = append(assets, unused)
			}
			got, err := p.PrepareStaticFonts(ctx, assets, options)
			if err != nil {
				t.Fatal(err)
			}
			same := got.Resources[0].Result.descriptor.Input == first.Resources[0].Result.descriptor.Input
			if same != (change == "unused") {
				t.Fatalf("%s dependency identity incorrect", change)
			}
		})
	}
	// Projection inputs retain exact owned bytes, not source tree/whole selection locators.
	data, _ := json.Marshal(first.Resources[0].source)
	if bytes.Contains(data, []byte(root)) {
		t.Fatal("source locator in projection metadata")
	}
}

type staticCSSLookupCounter struct{ calls int }

func (c *staticCSSLookupCounter) Lookup(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
	c.calls++
	return fragmentcache.Fragment{}, false
}
func TestStaticCSSEncodingRejectsLossyInput(t *testing.T) {
	for _, test := range []struct {
		media string
		data  []byte
	}{{"text/css", []byte{0xff, 0xfe, 0x00, 0xd8}}, {"text/css; charset=utf-8", []byte{0xff}}, {"text/css; charset=unavailable", []byte("@font-face{}")}} {
		if _, _, err := decodeStaticFontText(test.data, test.media, false); err == nil {
			t.Fatal("lossy or unsupported CSS decoder accepted")
		}
	}
}
