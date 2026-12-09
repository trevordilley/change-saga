package server

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Opt-in bounded installed-Chrome test; its helper owns and closes its temporary
// headerless server/browser. No user service, package install or settings change.
func TestStaticCSSHeaderlessBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE to an already installed Playwright package.json")
	}
	output := os.Getenv("STATIC_CSS_BROWSER_OUTPUT")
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
		Files      map[string]file `json:"files"`
		NativeSVG  []byte          `json:"native_svg"`
		AdaptedSVG []byte          `json:"adapted_svg"`
		SVGLayouts []string        `json:"svg_layouts"`
	}{Files: map[string]file{}}
	for _, layout := range []struct{ name, attributes, style string }{
		{"viewbox", "", ""},
		{"width", ` width="360"`, ""},
		{"fixed", ` width="360" height="180"`, ""},
		{"percentage", ` width="50%" height="50%"`, ""},
		{"authored-style", "", "svg{width:320px;height:170px}"},
	} {
		body := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 640 240"` + layout.attributes + `><style>` + layout.style + `</style><rect x="10" y="20" width="80" height="40" fill="red"/></svg>`)
		source, _ := staticDocumentAsset(t, layout.name+".svg", "image/svg+xml", body)
		fixture.Files["/reference/layout/"+layout.name+".svg"] = file{body, "image/svg+xml"}
		wrapped, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{source}, StaticDocumentOptions{BasePath: "/embedded/", Documents: []StaticDocumentSelection{{Asset: source.Asset.Selection, DocumentPath: "/layout/" + layout.name + ".html"}}})
		if err != nil {
			t.Fatal(err)
		}
		for _, artifact := range wrapped.Artifacts {
			fixture.Files[artifact.Path] = file{artifact.Result.Body, artifact.Result.MediaType}
		}
		fixture.SVGLayouts = append(fixture.SVGLayouts, layout.name)
	}
	svg, fonts := staticNativeDiagram(t)
	projection, err := (SurfacePreparer{}).PrepareStaticFonts(context.Background(), append([]PrepareResult{svg}, fonts...), StaticFontOptions{BasePath: "/embedded/", Packages: staticFontOptions().Packages})
	if err != nil {
		t.Fatal(err)
	}
	adaptedSVG, _, err := staticFontContent(svg, projection.Resources[0])
	if err != nil {
		t.Fatal(err)
	}
	fixture.NativeSVG = svg.Body
	fixture.AdaptedSVG = adaptedSVG
	// Compose the sealed receipt through the actual document adapter. Native
	// metadata/bytes remain the source; only inert active SVG payload is adapted.
	active, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), append([]PrepareResult{svg}, fonts...), StaticDocumentOptions{BasePath: "/embedded/", Documents: []StaticDocumentSelection{{Asset: svg.Asset.Selection, DocumentPath: "/active/native.html"}}, Fonts: projection.Resources})
	if err != nil {
		t.Fatal(err)
	}
	for _, artifact := range active.Artifacts {
		fixture.Files[artifact.Path] = file{artifact.Result.Body, artifact.Result.MediaType}
	}
	// The baseline alone uses the native Go server's font CORS contract. Every
	// ordinary raw/adapted host response deliberately has no ACAO/CSP headers.
	for _, font := range fonts {
		fixture.Files[font.Asset.ResourceURL] = file{font.Body, font.MediaType}
	}
	css := `@import "nested/base.css?exact=1#part" layer(base) supports(display:block) screen;
/* url(fake.ttf) must remain untouched */
@font-face{font-family:"Opaque Fixture";src:url('../fonts/regular.ttf?font=1#face') format('truetype')}
body{margin:0;background-image:url('../images/pixel.svg?image=1#pixel')}#sample{font:24px "Opaque Fixture",monospace}`
	font, _ := staticDocumentAsset(t, "fonts/regular.ttf", "font/ttf", fonts[0].Body)
	source, _ := staticDocumentAsset(t, "styles/main.css", "text/css; charset=utf-8", []byte(css))
	adapted, err := (SurfacePreparer{}).PrepareStaticFonts(context.Background(), []PrepareResult{source, font}, StaticFontOptions{BasePath: "/embedded/", Packages: staticFontOptions().Packages})
	if err != nil {
		t.Fatal(err)
	}
	for _, variant := range []string{"raw", "embedded", "reference"} {
		prefix := "/" + variant + "/"
		svgBody := svg.Body
		if variant == "embedded" {
			svgBody = adaptedSVG
		}
		html := `<!doctype html><link rel="stylesheet" href="styles/main.css"><p id="sample">Measured native diagram</p><div id="diagram">` + string(svgBody) + `</div><script>window.fixtureReady=true;</script>`
		doc, _ := staticDocumentAsset(t, "index.html", "text/html; charset=utf-8", []byte(html))
		wrapped, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{doc}, StaticDocumentOptions{BasePath: prefix, Documents: []StaticDocumentSelection{{Asset: doc.Asset.Selection, DocumentPath: "/pkg/index.html"}}})
		if err != nil {
			t.Fatal(err)
		}
		for _, artifact := range wrapped.Artifacts {
			fixture.Files[artifact.Path] = file{artifact.Result.Body, artifact.Result.MediaType}
		}
		stylesheet := source.Body
		if variant == "embedded" {
			stylesheet = adapted.Resources[0].Result.Body
		}
		fixture.Files[prefix+"pkg/styles/main.css"] = file{stylesheet, source.MediaType}
		fixture.Files[prefix+"pkg/fonts/regular.ttf"] = file{font.Body, font.MediaType}
		fixture.Files[prefix+"pkg/styles/nested/base.css"] = file{[]byte(`@import "../../common.css?second=1#nested" supports(display:block);body{color:rgb(12,34,56)}`), "text/css"}
		fixture.Files[prefix+"pkg/common.css"] = file{[]byte(`#sample{border-top:3px solid rgb(78,90,12)}`), "text/css"}
		fixture.Files[prefix+"pkg/images/pixel.svg"] = file{[]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"><rect width="1" height="1" fill="#123456"/></svg>`), "image/svg+xml"}
	}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	fixturePath := filepath.Join(output, "fixture.json")
	if err := os.WriteFile(fixturePath, data, 0600); err != nil {
		t.Fatal(err)
	}
	helper, err := filepath.Abs("../../e2e/support/static-css-probe.mjs")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", helper, fixturePath, output)
	result, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("installed Chrome probe: %v\n%s", err, result)
	}
	if !strings.Contains(string(result), "static CSS headerless probe passed") {
		t.Fatalf("probe omitted completion: %s", result)
	}
	t.Log(string(result))
}
