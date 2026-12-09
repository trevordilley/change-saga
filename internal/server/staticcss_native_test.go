package server

import (
	"bytes"
	"context"
	"encoding/json"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/prototypes"
)

func TestStaticCSSSelectedFullInventoryAndExtensionlessNativeURL(t *testing.T) {
	ctx := context.Background()
	selection, repo, _ := selectedAssetsFixture(t)
	packageSource := t.TempDir()
	page := `<!doctype html><link rel="stylesheet" href="../styles/main.css"><p id="sample">Measured native diagram</p><script>window.nativeEntryReady=true</script>`
	writeServerFile(t, filepath.Join(packageSource, "index.html"), "<!doctype html><p>Package index</p>")
	writeServerFile(t, filepath.Join(packageSource, "pages/entry"), page)
	writeServerFile(t, filepath.Join(packageSource, "styles/main.css"), `@import "nested/colors.css?condition=1#part" supports(display:block) screen;@font-face{font-family:"Opaque Fixture";src:url('../fonts/regular.ttf?font=1#face')}#sample{font:24px "Opaque Fixture",monospace}`)
	writeServerFile(t, filepath.Join(packageSource, "styles/nested/colors.css"), `#sample{color:rgb(12,34,56)}`)
	regular, _ := diagram.Font()
	writeServerFile(t, filepath.Join(packageSource, "fonts/regular.ttf"), string(regular))
	if _, err := prototypes.AddHTML(selection.SagaRoot, "capture", prototypes.AddHTMLInput{Feature: "core", ID: "fonted", Title: "Font package", State: prototypes.StateReady, SourcePath: packageSource}); err != nil {
		t.Fatal(err)
	}
	// A real authored SurfaceAsset SVG exercises bundled-font adaptation at its
	// captured URL; generated implementation/check visuals stay internal.
	diagramSource, _ := staticNativeDiagram(t)
	writeServerFile(t, filepath.Join(selection.SagaRoot, "___features/core.feature/story.fragment/assets/fonted.svg"), string(diagramSource.Body))
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "selected font resources")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	before := assetTreeState(t, repo)
	var inventory *AssetInventory
	var capturedRoot string
	if err := ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
		capturedRoot = selected.SagaRoot
		var err error
		inventory, err = CaptureAssetInventory(ctx, selected)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(capturedRoot); !os.IsNotExist(err) {
		t.Fatal("selected capture still available")
	}
	producer := AssetSurfaceProducer{Inventory: inventory}
	preparer := SurfacePreparer{Producer: producer}
	completed, published := []PrepareResult{}, []PrepareResult{}
	roots := map[string]string{}
	aliases := map[AssetArgs]int{}
	var extensionless PrepareResult
	var authoredSVG PrepareResult
	for _, asset := range inventory.Assets {
		spec, err := preparer.DescribeSurface(ctx, CapturedViewContext{}, asset.Request)
		if err != nil {
			t.Fatal(err)
		}
		result, err := preparer.PrepareSurface(ctx, spec)
		if err != nil {
			t.Fatal(err)
		}
		completed = append(completed, result)
		if result.Asset.ResourceURL == "" {
			continue
		}
		published = append(published, result)
		aliases[result.Asset.Selection]++
		if result.Asset.Class != AssetNative {
			escapedFile := (&url.URL{Path: result.Asset.Selection.File}).EscapedPath()
			if !strings.HasSuffix(result.Asset.ResourceURL, escapedFile) {
				t.Fatalf("fixture package URL/file mismatch: %+v", result.Asset)
			}
			root := strings.TrimSuffix(result.Asset.ResourceURL, escapedFile)
			if old := roots[result.Asset.Selection.Package]; old != "" && old != root {
				t.Fatal("fixture package roots disagree")
			}
			roots[result.Asset.Selection.Package] = root
		}
		if strings.Contains(result.Asset.Selection.Package, ":prototype:fonted:") && strings.HasSuffix(result.Asset.ResourceURL, "/pages/entry") {
			extensionless = result
		}
		if result.Asset.ResourceURL == "/f/story/assets/fonted.svg" && result.Asset.Selection.Scheme == "" {
			authoredSVG = result
		}
	}
	internalChecks := 0
	for _, result := range completed {
		if result.Asset.ResourceURL == "" {
			internalChecks++
		}
	}
	if internalChecks == 0 {
		t.Fatal("actual whole inventory lacked internal check receipts")
	}
	foundAliases := false
	for key, count := range aliases {
		if key.Package == "native-shell" && count > 1 {
			foundAliases = true
		}
	}
	if !foundAliases || extensionless.Asset == nil || authoredSVG.Asset == nil {
		t.Fatal("actual inventory lacked native aliases, extensionless HTML or authored SVG")
	}
	media, _, _ := mime.ParseMediaType(extensionless.MediaType)
	if media != "text/html" || !bytes.Equal(extensionless.Body, []byte(page)) {
		t.Fatal("native extensionless MIME/body changed")
	}
	native := newMux(&app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t)})
	recorder := httptest.NewRecorder()
	native.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, extensionless.Asset.ResourceURL+"?exact=1", nil))
	if recorder.Code != 200 || recorder.Header().Get("Content-Type") != extensionless.MediaType || !bytes.Equal(recorder.Body.Bytes(), extensionless.Body) {
		t.Fatal("actual extensionless asset differs from native URL response")
	}
	documentOptions := StaticDocumentOptions{BasePath: "/org/repo/", Documents: []StaticDocumentSelection{{Asset: extensionless.Asset.Selection, DocumentPath: extensionless.Asset.ResourceURL}}}
	documents, err := (SurfacePreparer{}).PrepareStaticDocuments(ctx, completed, documentOptions)
	if err != nil {
		t.Fatal("actual complete inventory refused native aliases/extensionless URL", err)
	}
	var payload staticDocumentPayload
	if err := json.Unmarshal(documents.Payload.Body, &payload); err != nil {
		t.Fatal(err)
	}
	key := "/org/repo/" + strings.TrimPrefix(extensionless.Asset.ResourceURL, "/")
	if len(payload.Documents) != 1 || payload.Documents[key].BaseURL != key || !bytes.Equal(payload.Documents[key].Bytes, extensionless.Body) {
		t.Fatal("extensionless payload changed exact native URL/base/body")
	}
	fontOptions := StaticFontOptions{BasePath: "/org/repo/"}
	for pkg, root := range roots {
		fontOptions.Packages = append(fontOptions.Packages, StaticFontPackage{Package: pkg, RootURL: root})
	}
	sort.Slice(fontOptions.Packages, func(i, j int) bool { return fontOptions.Packages[i].Package < fontOptions.Packages[j].Package })
	fonts, err := (SurfacePreparer{}).PrepareStaticFonts(ctx, completed, fontOptions)
	if err != nil {
		t.Fatal("actual completed whole inventory refused native aliases/font projection", err)
	}
	cssFound, svgFound := false, false
	for _, resource := range fonts.Resources {
		if resource.Path == "" {
			t.Fatal("unconsumed internal check visual projected")
		}
		var original PrepareResult
		for _, candidate := range published {
			if candidate.Asset.Selection == resource.Source && "/org/repo/"+strings.TrimPrefix(candidate.Asset.ResourceURL, "/") == resource.Path {
				original = candidate
				break
			}
		}
		if original.Asset == nil {
			t.Fatal("projection lost exact native resource alias")
		}
		content, _, err := staticFontContent(original, resource)
		if err != nil {
			t.Fatal(err)
		}
		if original.Asset.Selection == authoredSVG.Asset.Selection && original.Asset.ResourceURL == authoredSVG.Asset.ResourceURL {
			svgFound = true
			if svgWithoutStyles(t, content) != svgWithoutStyles(t, original.Body) {
				t.Fatal("actual authored SVG geometry changed")
			}
		}
		if strings.Contains(resource.Source.Package, ":prototype:fonted:") {
			cssFound = true
			if !bytes.Contains(content, []byte("data:font/ttf;base64,")) {
				t.Fatal("actual package stylesheet font not embedded")
			}
		}
	}
	if !cssFound || !svgFound {
		t.Fatal("actual package CSS or captured authored SVG font projection missing")
	}
	if !reflect.DeepEqual(before, assetTreeState(t, repo)) {
		t.Fatal("capture/projection modified original native inventory source")
	}
	// Exact aliases are legitimate; duplicate exact completed requests are not.
	if _, err := (SurfacePreparer{}).PrepareStaticFonts(ctx, append(completed, completed[0]), fontOptions); err == nil {
		t.Fatal("duplicate exact native input accepted")
	}
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		return
	}
	output := os.Getenv("STATIC_CSS_NATIVE_BROWSER_OUTPUT")
	if output == "" {
		output = t.TempDir()
	}
	if err := os.MkdirAll(output, 0700); err != nil {
		t.Fatal(err)
	}
	type file struct {
		Body      []byte `json:"body"`
		MediaType string `json:"media_type"`
	}
	fixture := struct {
		Files map[string]file `json:"files"`
		Entry string          `json:"entry"`
	}{Files: map[string]file{}, Entry: key}
	for _, result := range published {
		fixture.Files["/org/repo/"+strings.TrimPrefix(result.Asset.ResourceURL, "/")] = file{result.Body, result.MediaType}
	}
	for _, resource := range fonts.Resources {
		fixture.Files[resource.Path] = file{resource.Result.Body, resource.Result.MediaType}
	}
	for _, artifact := range documents.Artifacts {
		fixture.Files[artifact.Path] = file{artifact.Result.Body, artifact.Result.MediaType}
	}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	fixturePath := filepath.Join(output, "fixture.json")
	if err := os.WriteFile(fixturePath, data, 0600); err != nil {
		t.Fatal(err)
	}
	helper, err := filepath.Abs("../../e2e/support/static-css-native-probe.mjs")
	if err != nil {
		t.Fatal(err)
	}
	result, err := exec.Command("node", helper, fixturePath, output).CombinedOutput()
	if err != nil {
		t.Fatalf("actual native package browser: %v\n%s", err, result)
	}
	t.Log(string(result))
}

func TestStaticCSSExactNativeAliasesAndFontDependencies(t *testing.T) {
	ctx := context.Background()
	css := []byte(`@font-face{font-family:One;src:url('../fonts/regular.ttf')}@font-face{font-family:Two;src:url('../fonts/second.ttf')}`)
	source, _ := staticDocumentAssetAt(t, "styles/main.css", "/pkg/styles/main.css", "text/css; charset=utf-8", css)
	alias, _ := staticDocumentAssetAt(t, "styles/main.css", "/pkg/alternate/main.css", "text/css; charset=utf-8", css)
	first, _ := staticDocumentAssetAt(t, "fonts/regular.ttf", "/pkg/fonts/regular.ttf", "font/ttf", []byte("first exact font alias"))
	second, _ := staticDocumentAssetAt(t, "fonts/regular.ttf", "/pkg/fonts/second.ttf", "font/ttf", []byte("second exact font alias"))
	projection, err := (SurfacePreparer{}).PrepareStaticFonts(ctx, []PrepareResult{source, alias, first, second}, staticFontOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(projection.Resources) != 2 {
		t.Fatal("stylesheet aliases collapsed")
	}
	seen := map[string]bool{}
	for _, receipt := range projection.Resources {
		original := source
		if receipt.ResourceURL == alias.Asset.ResourceURL {
			original = alias
		}
		if receipt.Source != source.Asset.Selection || receipt.ResourceURL != original.Asset.ResourceURL || receipt.Path != "/org/repo/"+strings.TrimPrefix(receipt.ResourceURL, "/") {
			t.Fatal("receipt lost exact alias identity")
		}
		body, _, err := staticFontContent(original, receipt)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(body, []byte(staticFontDataURL(first, ""))) || !bytes.Contains(body, []byte(staticFontDataURL(second, ""))) {
			t.Fatal("font aliases collapsed actual distinct byte dependencies")
		}
		other := source
		if original.Asset.ResourceURL == source.Asset.ResourceURL {
			other = alias
		}
		if _, _, err := staticFontContent(other, receipt); err == nil {
			t.Fatal("receipt accepted another native alias")
		}
		forged := receipt
		forged.ResourceURL = "/forged.css"
		if _, _, err := staticFontContent(original, forged); err == nil {
			t.Fatal("forged public native URL accepted")
		}
		seen[receipt.ResourceURL] = true
	}
	if len(seen) != 2 {
		t.Fatal("native aliases collapsed in output mapping")
	}
}

func TestStaticCSSInternalCheckOnlyAssetsRemainInternal(t *testing.T) {
	generated, _ := staticNativeDiagram(t)
	args := AssetArgs{Package: "internal-diagram-check", File: "diagram.svg"}
	internal, _ := staticDocumentAssetFromInputs(t, assetRequest(SurfaceVisual, "/internal/diagram-check.svg", args), AssetSurfaceInputs{Bytes: generated.Body, MediaType: "image/svg+xml", Class: AssetNative, Provenance: AssetNativeRenderer})
	before := bytes.Clone(internal.Body)
	lookup := &staticCSSLookupCounter{}
	projection, err := (SurfacePreparer{Cache: lookup}).PrepareStaticFonts(context.Background(), []PrepareResult{internal}, StaticFontOptions{BasePath: "/org/repo/"})
	if err != nil || len(projection.Resources) != 0 || lookup.calls != 0 || internal.Asset.ResourceURL != "" || !bytes.Equal(internal.Body, before) {
		t.Fatalf("internal check identity became a publication/font dependency: %v", err)
	}
	internal.Completion = SurfacePending
	if _, err := (SurfacePreparer{Cache: lookup}).PrepareStaticFonts(context.Background(), []PrepareResult{internal}, StaticFontOptions{BasePath: "/org/repo/"}); err == nil {
		t.Fatal("internal pending result bypassed native receipt validation")
	}
}
