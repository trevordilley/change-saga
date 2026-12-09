package server

import (
	"bytes"
	"encoding/json"
	"html/template"
	"path"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

type navigationStylesFixture struct {
	manifest  StaticManifest
	requests  StaticRequestProjection
	htmx      StaticHTMXProjection
	packages  StaticPackageProjection
	options   StaticNavigationOptions
	files     map[string]staticRequestFile
	inventory *AssetInventory
	native    []PrepareResult
}

// The native shell compositor, whiteboard template/helper, diagram renderer,
// appJS, htmx and actual Go fonts all participate. No synthetic font URL/body
// or new rendering implementation is used by the adapter or browser probe.
func staticNavigationStylesFixture(t *testing.T, base string) navigationStylesFixture {
	return staticNavigationStylesFixtureWithInlineSVG(t, base, true)
}

func staticNavigationStylesFixtureWithInlineSVG(t *testing.T, base string, standalone bool) navigationStylesFixture {
	t.Helper()
	key, _ := surfaceContext("native-inline-styles").Key()
	f := navigationStylesFixture{manifest: StaticManifest{Version: 1, Context: key}, files: map[string]staticRequestFile{}}
	appendResult := func(spec SurfaceSpec, result PrepareResult) {
		t.Helper()
		r, err := NativeStaticRequest(spec.SurfaceRequest)
		if err != nil {
			t.Fatal(err)
		}
		response, err := staticNativeHTTPResponse(spec.canonicalRequest, *result.descriptor)
		if err != nil {
			t.Fatal(err)
		}
		f.manifest.Objects = append(f.manifest.Objects, StaticManifestObject{Use: StaticPublicRead, Selector: spec.canonicalRequest, ExpectedInput: spec.InputFingerprint, Descriptor: *result.descriptor, Dependencies: []string{}})
		f.manifest.Routes = append(f.manifest.Routes, StaticManifestRoute{Request: r, Selector: spec.canonicalRequest, Response: response})
		f.files[base+"objects/"+string(result.OutputDigest)[7:]+".bin"] = staticRequestFile{Body: bytes.Clone(result.Body), MediaType: result.MediaType}
	}
	inventory := &AssetInventory{}
	var native []PrepareResult
	addAsset := func(logical string, args AssetArgs, inputs AssetSurfaceInputs) {
		t.Helper()
		inputs.ResourceURL = logical
		req := assetRequest(SurfaceAsset, logical, args)
		result, spec := staticDocumentAssetFromInputs(t, req, inputs)
		inventory.Assets = append(inventory.Assets, CapturedAsset{Request: req, Inputs: inputs, ResourceURL: logical})
		native = append(native, result)
		appendResult(spec, result)
		if inputs.Provenance == AssetNativeFont {
			f.options.NativeFonts = append(f.options.NativeFonts, result)
		}
	}
	names := []string{}
	for name := range shellAssets {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		a := shellAssets[name]
		addAsset(a.Path(), AssetArgs{Package: "native-shell", File: name}, AssetSurfaceInputs{Bytes: a.body, MediaType: a.contentType, Class: AssetNative, Provenance: AssetNativeShell})
	}
	addAsset("/theme.css", AssetArgs{Package: "native-theme", File: "theme.css"}, AssetSurfaceInputs{Bytes: []byte("/* no selected theme overrides */"), MediaType: "text/css; charset=utf-8", Class: AssetNative, Provenance: AssetNativeShell})
	for _, font := range []struct {
		url  string
		read func() ([]byte, string)
	}{{diagram.FontPath, diagram.Font}, {diagram.MonoFontPath, diagram.MonoFont}} {
		body, _ := font.read()
		addAsset(font.url, AssetArgs{Package: "native-font", File: path.Base(font.url)}, AssetSurfaceInputs{Bytes: body, MediaType: "font/ttf", Class: AssetNative, Provenance: AssetNativeFont})
	}
	d := diagram.New()
	d.Width, d.Height = 640, 240
	d.Elements = []diagram.Element{{ID: "first", Kind: "text", Label: "Native regular", X: 24, Y: 20, Width: 570, Height: 40, Style: "normal"}, {ID: "second", Kind: "code", Label: "Native mono", Code: "const value = 42;", X: 24, Y: 80, Width: 570, Height: 130, Style: "code"}}
	svg, err := diagram.Render(d, diagram.Options{Title: "Native inline font geometry"})
	if err != nil {
		t.Fatal(err)
	}
	inline, err := inlineWhiteboardSVG(svg)
	if err != nil {
		t.Fatal(err)
	}
	geometry, _ := json.Marshal([]whiteboardGeometry{{Path: "first", Bounds: &diagram.Box{X: 24, Y: 20, Width: 570, Height: 40}}, {Path: "second", Bounds: &diagram.Box{X: 24, Y: 80, Width: 570, Height: 130}}})
	board := &whiteboardView{ID: "inline", Href: "/technical/whiteboards/inline", Name: "Native inline board", Visual: template.HTML(inline), Metadata: string(geometry), Sections: []whiteboardSectionView{{Path: "first", Title: "First"}, {Path: "second", Title: "Second"}}}
	var content bytes.Buffer
	tmpl := serverTemplate(t)
	if err = tmpl.ExecuteTemplate(&content, "whiteboard-start", board); err != nil {
		t.Fatal(err)
	}
	if err = tmpl.ExecuteTemplate(&content, "whiteboard-end", board); err != nil {
		t.Fatal(err)
	}
	// The real standalone diagram's inline stylesheet is also a native HTML
	// reading surface. Keep it as emitted, alongside the native inline helper.
	if standalone {
		content.Write(svg)
	}
	content.WriteString(`<iframe id="mount-frame" src="data:text/html,%3Cp%3EInert%20native%20frame%3C/p%3E"></iframe>`)
	content.WriteString(`<style id="css-literals">/* url('/_diagram/fonts/go-regular.ttf') */.literal::after{content:"url('/_diagram/fonts/go-mono.ttf')"}.literal{background-image:url('/unused-authored.png')}</style><div data-whiteboard-url="/reviews/pr-7" id="collision-coordinate"></div>`)
	shell := shellTestCapture()
	shell.EmbeddedDecks = false
	shell.Comparing = false
	shell.Nav = []*navNodeView{{Title: "First", Href: board.Href + "?focus=first", NodeID: "first"}, {Title: "Second", Href: board.Href + "?focus=second", NodeID: "second"}}
	var shells []StaticHTMXShell
	for _, rep := range []Representation{RepresentationFull, RepresentationHXKeptShell, RepresentationHXReplacementShell} {
		data := shellTestContent{HTML: true, Raw: content.String(), Counts: &shellTestCounts{}}
		p := SurfacePreparer{Producer: shellTestProducer(&shell, &data)}
		req := PageShellRequest(TechnicalPageRequest(TechnicalPageArgs{Kind: DirectoryWhiteboardDetail, ID: "inline", Focus: "second"}), rep, PageStaticReadOnly)
		spec, err := p.DescribeSurface(t.Context(), CapturedViewContext{}, req)
		if err != nil {
			t.Fatal(err)
		}
		result, err := p.PrepareSurface(t.Context(), spec)
		if err != nil {
			t.Fatal(err)
		}
		appendResult(spec, result)
		f.options.NativeHTML = append(f.options.NativeHTML, result)
		fact, err := CaptureStaticHTMXShell(spec, result)
		if err != nil {
			t.Fatal(err)
		}
		shells = append(shells, fact)
	}
	f.requests, err = (SurfacePreparer{}).PrepareStaticRequests(t.Context(), f.manifest, StaticRequestOptions{BasePath: base, ObjectURL: func(d fragmentcache.Descriptor) (string, error) {
		return base + "objects/" + string(d.Output)[7:] + ".bin", nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	f.htmx, err = (SurfacePreparer{}).PrepareStaticHTMX(t.Context(), f.requests, shells)
	if err != nil {
		t.Fatal(err)
	}
	f.packages, err = (SurfacePreparer{}).PrepareStaticPackages(t.Context(), inventory, native, StaticPackageOptions{BasePath: base})
	if err != nil {
		t.Fatal(err)
	}
	f.options.Packages = &f.packages
	f.inventory, f.native = inventory, native
	return f
}

func TestStaticNavigationStylesExactNativeReceiptsAndNormalStore(t *testing.T) {
	f := staticNavigationStylesFixture(t, "/published/")
	before := make([]PrepareResult, len(f.options.NativeHTML))
	for i, result := range f.options.NativeHTML {
		before[i] = cloneStaticPackageResult(result)
	}
	root, owner := t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()}
	store, err := fragmentcache.Open(root, owner)
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Store: store}
	got, err := p.PrepareStaticNavigation(t.Context(), f.requests, f.htmx, f.options)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Config.Styles) != 1 || len(got.Config.Styles[0].Fonts) != 2 || len(got.Config.Styles[0].Sources) != 3 {
		t.Fatalf("missing native inline evidence: %+v", got.Config.Styles)
	}
	style := got.Config.Styles[0]
	if !strings.Contains(style.Delivery, "/published/"+strings.TrimPrefix(diagram.FontPath, "/")) || !strings.Contains(style.Delivery, "/published/"+strings.TrimPrefix(diagram.MonoFontPath, "/")) {
		t.Fatal("font URL prefix missing")
	}
	if !reflect.DeepEqual(before, f.options.NativeHTML) {
		t.Fatal("native bodies/descriptors/inputs changed")
	}
	for _, a := range []StaticRequestArtifact{got.Initializer, got.Bootstrap, got.Launcher} {
		if _, err = p.EnsurePersist(t.Context(), f.manifest.Context, a.Result); err != nil {
			t.Fatal(err)
		}
	}
	hits := 0
	reopened, err := fragmentcache.Open(root, owner)
	if err != nil {
		t.Fatal(err)
	}
	p.Cache = narrativeLookupFunc(func(k fragmentcache.InputKey, s fragmentcache.Surface, r fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		v, ok := reopened.Lookup(k, s, r)
		if ok {
			hits++
		}
		return v, ok
	})
	again, err := p.PrepareStaticNavigation(t.Context(), f.requests, f.htmx, f.options)
	if err != nil || hits != 3 || !bytes.Equal(got.Initializer.Result.Body, again.Initializer.Result.Body) {
		t.Fatal("normal navigation reuse", err, hits)
	}
	without, err := (SurfacePreparer{}).PrepareStaticNavigation(t.Context(), f.requests, f.htmx, StaticNavigationOptions{Packages: &f.packages})
	if err != nil || len(without.Config.Styles) != 0 || without.Initializer.Result.descriptor.Input == got.Initializer.Result.descriptor.Input {
		t.Fatal("nil compatibility/key separation", err)
	}
}

func TestStaticNavigationStylesRejectBeforePackagingLookup(t *testing.T) {
	f := staticNavigationStylesFixture(t, "/reviews/")
	p := SurfacePreparer{Cache: narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		t.Fatal("invalid style reached packaging lookup")
		return fragmentcache.Fragment{}, false
	})}
	for _, name := range []string{"body", "body-resealed", "parent", "font-body", "font-body-resealed", "font-parent", "font-metadata", "missing-font", "missing-package", "authored-html"} {
		t.Run(name, func(t *testing.T) {
			opts := f.options
			opts.NativeHTML = append([]PrepareResult{}, opts.NativeHTML...)
			opts.NativeFonts = append([]PrepareResult{}, opts.NativeFonts...)
			switch name {
			case "body":
				opts.NativeHTML[0].Body = append(bytes.Clone(opts.NativeHTML[0].Body), ' ')
			case "body-resealed":
				opts.NativeHTML[0] = cloneStaticPackageResult(opts.NativeHTML[0])
				opts.NativeHTML[0].Body = append(opts.NativeHTML[0].Body, ' ')
				opts.NativeHTML[0].OutputDigest = fragmentcache.DigestOutput(opts.NativeHTML[0].Body)
				opts.NativeHTML[0].descriptor.Output = opts.NativeHTML[0].OutputDigest
			case "parent":
				opts.NativeHTML[0] = cloneStaticPackageResult(opts.NativeHTML[0])
				opts.NativeHTML[0].descriptor.Surface.Target = "foreign"
			case "font-body":
				opts.NativeFonts[0].Body = append(bytes.Clone(opts.NativeFonts[0].Body), ' ')
			case "font-body-resealed":
				opts.NativeFonts[0] = cloneStaticPackageResult(opts.NativeFonts[0])
				opts.NativeFonts[0].Body = append(opts.NativeFonts[0].Body, ' ')
				opts.NativeFonts[0].OutputDigest = fragmentcache.DigestOutput(opts.NativeFonts[0].Body)
				opts.NativeFonts[0].descriptor.Output = opts.NativeFonts[0].OutputDigest
			case "font-parent":
				opts.NativeFonts[0] = cloneStaticPackageResult(opts.NativeFonts[0])
				opts.NativeFonts[0].descriptor.Input = opts.NativeFonts[1].descriptor.Input
			case "font-metadata":
				opts.NativeFonts[0] = cloneStaticPackageResult(opts.NativeFonts[0])
				opts.NativeFonts[0].Asset.Source.Path = "foreign"
			case "missing-font":
				opts.NativeFonts = opts.NativeFonts[:1]
			case "missing-package":
				opts.Packages = nil
			case "authored-html":
				opts.NativeHTML = []PrepareResult{opts.NativeFonts[0]}
			}
			if _, err := p.PrepareStaticNavigation(t.Context(), f.requests, f.htmx, opts); err == nil {
				t.Fatal("invalid receipt accepted")
			}
		})
	}
}

func TestStaticNavigationStylesTokenizerPreservesRawCSS(t *testing.T) {
	f := staticNavigationStylesFixture(t, "/published/")
	css := `/* @font-face{src:url('/_diagram/fonts/go-regular.ttf')} */.a{content:"url('/_diagram/fonts/go-mono.ttf')";background:url('/_diagram/fonts/go-regular.ttf')}@font-face{font-family:a;src: URL( "/_diagram/fonts/go-regular.ttf" ) format('truetype')}@font-face{font-family:b;src:url('/unknown-font.ttf')}`
	// Exercise the exact existing tokenizer callback used by the adapter.
	got, err := staticCSSReplace(css, func(value string) (string, error) {
		if value == diagram.FontPath {
			return f.requests.Config.BasePath + strings.TrimPrefix(value, "/"), nil
		}
		return value, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	expected := strings.Replace(css, `URL( "/_diagram/fonts/go-regular.ttf" )`, `URL( "/published/_diagram/fonts/go-regular.ttf" )`, 1)
	if got != expected {
		t.Fatalf("raw CSS changed outside one URL token:\n%s", got)
	}
}
