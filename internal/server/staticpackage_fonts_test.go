package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func staticPackageFontFixture(t *testing.T) (*AssetInventory, []PrepareResult) {
	t.Helper()
	inventory := staticPackageFixture(t)
	for i := range inventory.Assets {
		asset := &inventory.Assets[i]
		switch asset.Request.CanonicalArgs.(AssetArgs).File {
		case "styles/main.css":
			asset.Inputs.Bytes = append(asset.Inputs.Bytes, []byte(`@font-face{font-family:"Package Fixture";src:url('../fonts/regular.ttf?font=1#face')}#font-sample{font:24px "Package Fixture",monospace}`)...)
		case "index.html":
			asset.Inputs.Bytes = append(asset.Inputs.Bytes, []byte(`<p id="font-sample">Measured native diagram</p><img id="native-preview" src="diagrams/native.svg?preview=1#visual">`)...)
		}
		asset.Inputs.Source.Digest = coderef.DigestBytes(asset.Inputs.Bytes)
	}
	source, fonts := staticNativeDiagram(t)
	for _, scheme := range []string{"", "light", "dark"} {
		args := source.Asset.Selection
		args.Scheme = scheme
		inputs := authoredAssetInputs(source.MediaType, source.Body, source.Asset.Source, source.Asset.Provenance)
		inputs.ResourceURL = source.Asset.ResourceURL
		inputs.ApplySlideTheme = true
		inventory.Assets = append(inventory.Assets, CapturedAsset{Request: assetRequest(SurfaceAsset, inputs.ResourceURL, args), Inputs: inputs, ResourceURL: inputs.ResourceURL})
	}
	for _, font := range fonts {
		inputs := AssetSurfaceInputs{Bytes: font.Body, MediaType: font.MediaType, Class: font.Asset.Class, Provenance: font.Asset.Provenance, ResourceURL: font.Asset.ResourceURL}
		inventory.Assets = append(inventory.Assets, CapturedAsset{Request: assetRequest(SurfaceAsset, inputs.ResourceURL, font.Asset.Selection), Inputs: inputs, ResourceURL: inputs.ResourceURL})
	}
	regular, _ := diagram.Font()
	inputs := authoredAssetInputs("font/ttf", regular, AssetSourceIdentity{Path: "fonts/regular.ttf"}, AssetHTMLPrototype)
	inputs.ResourceURL = "/pkg/fonts/regular.ttf"
	inventory.Assets = append(inventory.Assets, CapturedAsset{Request: assetRequest(SurfaceAsset, inputs.ResourceURL, AssetArgs{Package: "owned-package", File: "fonts/regular.ttf"}), Inputs: inputs, ResourceURL: inputs.ResourceURL})
	return inventory, prepareStaticPackageNative(t, inventory)
}

func packageFontReceipts(t *testing.T, p SurfacePreparer, native []PrepareResult, prefix string) []StaticFontResource {
	t.Helper()
	// These are explicit fixture-owned containment facts. The package adapter
	// receives only sealed receipts and never derives roots from native aliases.
	got, err := p.PrepareStaticFonts(context.Background(), native, StaticFontOptions{BasePath: prefix, Packages: []StaticFontPackage{{Package: "owned-package", RootURL: "/pkg/"}}})
	if err != nil {
		t.Fatal(err)
	}
	return got.Resources
}

func TestStaticPackagesComposeSelectedFontReceipts(t *testing.T) {
	inventory, native := staticPackageFontFixture(t)
	before := make([]PrepareResult, len(native))
	for i, raw := range native {
		before[i] = cloneStaticPackageResult(raw)
	}
	fonts := packageFontReceipts(t, SurfacePreparer{}, native, "/org/repo/")
	if len(fonts) != 4 {
		t.Fatalf("fixture must include CSS and all three native SVG schemes: %d", len(fonts))
	}
	got, err := (SurfacePreparer{}).PrepareStaticPackages(context.Background(), inventory, native, StaticPackageOptions{BasePath: "/org/repo/", Scheme: "dark", Fonts: fonts})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Fonts) != 2 {
		t.Fatal("font receipt selection did not follow exact chosen native scheme/fallback")
	}
	var payload staticDocumentPayload
	if err := json.Unmarshal(got.Documents.Payload.Body, &payload); err != nil {
		t.Fatal(err)
	}
	for _, receipt := range got.Fonts {
		var entry StaticPackageResource
		for _, candidate := range got.Resources {
			if candidate.Asset.Selection == receipt.Source && candidate.Asset.ResourceURL == receipt.ResourceURL {
				entry = candidate
			}
		}
		if entry.FontAdaptation == nil || entry.FontAdaptation.Input != receipt.Result.descriptor.Input || entry.FontAdaptation.Output != receipt.Result.OutputDigest || entry.FontAdaptation.Renderer != staticFontRenderer() {
			t.Fatal("adaptation lost explicit identity separate from native source")
		}
		if receipt.Source.Scheme != "" && receipt.Source.Scheme != "dark" {
			t.Fatal("unselected native font scheme leaked")
		}
		var artifact PrepareResult
		for _, candidate := range got.Artifacts {
			if candidate.Path == entry.Path {
				artifact = candidate.Result
			}
		}
		switch receipt.Source.File {
		case "styles/main.css":
			if entry.Kind != StaticPackageFontCSS || !bytes.Equal(artifact.Body, receipt.Result.Body) || artifact.Asset != nil || artifact.descriptor.Renderer == assetRenderer() {
				t.Fatal("adapted CSS was omitted or masqueraded as native")
			}
			if !bytes.Contains(artifact.Body, []byte("data:font/ttf;base64,")) || !bytes.Contains(artifact.Body, []byte(`@import "nested/colors.css";`)) || !bytes.Contains(artifact.Body, []byte("url(../assets/vector.svg?css=1#preview)")) {
				t.Fatal("font adaptation changed ordinary stylesheet dependencies")
			}
		case "diagrams/native.svg":
			if receipt.Source.Scheme != "dark" || entry.Kind != StaticPackageSVGPreview {
				t.Fatal("native SVG selected wrong source/scheme")
			}
			decoded := payload.Documents[entry.ActiveOpenPath]
			if !bytes.Equal(decoded.Bytes, receipt.Result.Body) || !reflect.DeepEqual(decoded.Asset, entry.Asset) || decoded.BaseURL != entry.Path {
				t.Fatal("active payload did not compose sealed font bytes with original native metadata/base")
			}
			var envelope struct {
				Image struct {
					Href string `xml:"href,attr"`
				} `xml:"image"`
			}
			if err := xml.Unmarshal(artifact.Body, &envelope); err != nil {
				t.Fatal(err)
			}
			body, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(envelope.Image.Href, "data:image/svg+xml;charset=utf-8;base64,"))
			if err != nil || !bytes.Equal(body, receipt.Result.Body) {
				t.Fatal("passive SVG did not embed exact selected font adaptation")
			}
		default:
			t.Fatal("unexpected selected font receipt")
		}
	}
	if !reflect.DeepEqual(before, native) {
		t.Fatal("font composition mutated native bytes/keys/metadata")
	}
	if !bytes.Contains(got.Manifest.Body, []byte(`"font_adaptation"`)) || got.Manifest.descriptor.Renderer.FormatVersion != 4 {
		t.Fatal("new packaging metadata lacks explicit adaptation/version")
	}
	raw, err := (SurfacePreparer{}).PrepareStaticPackages(context.Background(), inventory, native, StaticPackageOptions{BasePath: "/org/repo/", Scheme: "dark"})
	if err != nil || got.Manifest.descriptor.Input == raw.Manifest.descriptor.Input || got.Documents.Payload.descriptor.Input == raw.Documents.Payload.descriptor.Input {
		t.Fatalf("font content absent from packaging input identity: %v", err)
	}
}

func TestStaticPackagesRejectFontReceiptsBeforeAnyLookup(t *testing.T) {
	inventory, native := staticPackageFontFixture(t)
	fonts := packageFontReceipts(t, SurfacePreparer{}, native, "/org/repo/")
	var unselected StaticFontResource
	for _, receipt := range fonts {
		if receipt.Source.Scheme == "light" {
			unselected = receipt
		}
	}
	if unselected.Result.descriptor == nil {
		t.Fatal("fixture lacks unselected light receipt")
	}
	for _, change := range []string{"duplicate", "missing-source", "wrong-prefix", "wrong-url", "source-surface", "input", "body", "pending", "native-masquerade", "unselected-invalid", "canceled"} {
		t.Run(change, func(t *testing.T) {
			receipt := unselected
			receipt.Result = cloneStaticPackageResult(receipt.Result)
			options := StaticPackageOptions{BasePath: "/org/repo/", Scheme: "dark", Fonts: []StaticFontResource{receipt}}
			ctx := context.Background()
			switch change {
			case "duplicate":
				options.Fonts = append(options.Fonts, receipt)
			case "missing-source":
				options.Fonts[0].Source.File = "missing.svg"
			case "wrong-prefix":
				options.BasePath = "/other/"
			case "wrong-url":
				options.Fonts[0].ResourceURL = "/pkg/alias.svg"
			case "source-surface":
				options.Fonts[0].sourceSurface.Target += " "
			case "input":
				options.Fonts[0].sourceInput = "different"
			case "body", "unselected-invalid":
				options.Fonts[0].Result.Body = append(options.Fonts[0].Result.Body, '!')
			case "pending":
				options.Fonts[0].Result.Completion = SurfacePending
			case "native-masquerade":
				metadata := receipt.source
				options.Fonts[0].Result.Asset = &metadata
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			counter := &staticCSSLookupCounter{}
			got, err := (SurfacePreparer{Cache: counter}).PrepareStaticPackages(ctx, inventory, native, options)
			if err == nil || counter.calls != 0 || !reflect.DeepEqual(got, StaticPackageProjection{}) {
				t.Fatalf("invalid receipt reached publication/cache lookup: %d %v", counter.calls, err)
			}
		})
	}
}

func TestStaticPackagesFontCompositionNormalStoreReuse(t *testing.T) {
	inventory, native := staticPackageFontFixture(t)
	root := t.TempDir()
	owner := fragmentcache.CacheOwner{SagaRoot: filepath.Join(t.TempDir(), "already-removed-capture")}
	cache, err := fragmentcache.Open(root, owner)
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Store: cache}
	fonts := packageFontReceipts(t, p, native, "/org/repo/")
	options := StaticPackageOptions{BasePath: "/org/repo/", Scheme: "dark", Fonts: fonts}
	first, err := p.PrepareStaticPackages(context.Background(), inventory, native, options)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := surfaceContext("static-package-fonts").Key()
	for _, ready := range append(append([]PrepareResult{}, native...), staticPackageResults(first)...) {
		if _, err := p.EnsurePersist(context.Background(), key, ready); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := fragmentcache.Open(root, owner)
	if err != nil {
		t.Fatal(err)
	}
	state := assetTreeState(t, root)
	counter := &staticDocumentHitCounter{narrativeLookup: reopened}
	second, err := (SurfacePreparer{Cache: counter}).PrepareStaticPackages(context.Background(), inventory, native, options)
	if err != nil || counter.hits == 0 || !reflect.DeepEqual(first, second) || !reflect.DeepEqual(state, assetTreeState(t, root)) {
		t.Fatalf("normal owner/store reuse changed packaged/native entries: %v", err)
	}
	for _, ready := range append(append([]PrepareResult{}, native...), staticPackageResults(first)...) {
		d := ready.descriptor
		if hit, ok := reopened.Lookup(d.Input, d.Surface, d.Renderer); !ok || !bytes.Equal(hit.Body, ready.Body) {
			t.Fatal("native or selected adaptation missing from original normal store")
		}
	}
}

func TestStaticPackagesFontCompositionHeaderlessBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE to installed Playwright package.json")
	}
	output := os.Getenv("STATIC_PACKAGE_FONT_BROWSER_OUTPUT")
	if output == "" {
		output = t.TempDir()
	}
	if err := os.MkdirAll(output, 0o700); err != nil {
		t.Fatal(err)
	}
	inventory, native := staticPackageFontFixture(t)
	type file struct {
		Body      []byte `json:"body"`
		MediaType string `json:"media_type"`
	}
	fixture := struct {
		Files        map[string]file `json:"files"`
		AdaptedEntry string          `json:"adapted_entry"`
		RawEntry     string          `json:"raw_entry"`
		Active       string          `json:"active"`
		Preview      string          `json:"preview"`
	}{Files: map[string]file{}}
	for _, prefix := range []string{"/raw/", "/org/repo/"} {
		options := StaticPackageOptions{BasePath: prefix, Scheme: "dark"}
		if prefix != "/raw/" {
			options.Fonts = packageFontReceipts(t, SurfacePreparer{}, native, prefix)
		}
		got, err := (SurfacePreparer{}).PrepareStaticPackages(t.Context(), inventory, native, options)
		if err != nil {
			t.Fatal(err)
		}
		for _, artifact := range got.Artifacts {
			fixture.Files[artifact.Path] = file{artifact.Result.Body, artifact.Result.MediaType}
		}
		for _, entry := range got.Resources {
			if entry.Asset.Selection.File == "index.html" {
				if prefix == "/raw/" {
					fixture.RawEntry = entry.Path
				} else {
					fixture.AdaptedEntry = entry.Path
				}
			}
			if entry.Asset.Selection.File == "diagrams/native.svg" && prefix != "/raw/" {
				fixture.Active = entry.ActiveOpenPath
				fixture.Preview = entry.PassivePreviewPath
			}
		}
		if prefix != "/raw/" {
			for _, receipt := range got.Fonts {
				if receipt.Source.File == "diagrams/native.svg" {
					fixture.Files["/reference/adapted.svg"] = file{receipt.Result.Body, receipt.Result.MediaType}
				}
			}
		}
	}
	for _, raw := range native {
		if raw.Asset.Selection.File == "diagrams/native.svg" && raw.Asset.Selection.Scheme == "dark" {
			fixture.Files["/reference/native.svg"] = file{raw.Body, raw.MediaType}
		}
		if raw.Asset.Provenance == AssetNativeFont {
			fixture.Files[raw.Asset.ResourceURL] = file{raw.Body, raw.MediaType}
		}
	}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	fixturePath := filepath.Join(output, "fixture.json")
	if err := os.WriteFile(fixturePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	probe, err := filepath.Abs("staticpackage_fonts_probe.mjs")
	if err != nil {
		t.Fatal(err)
	}
	log, err := exec.CommandContext(t.Context(), "node", probe, fixturePath, output).CombinedOutput()
	if err != nil {
		t.Fatalf("package/font browser integration: %v\n%s", err, log)
	}
	t.Logf("%s", log)
}
