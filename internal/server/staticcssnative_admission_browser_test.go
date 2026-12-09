package server

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestStaticCSSCompiledNativeHeaderlessBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set installed Playwright package.json")
	}
	output := os.Getenv("STATIC_CSS_COMPILED_NATIVE_OUTPUT")
	if output == "" {
		output = t.TempDir()
	}
	if err := os.MkdirAll(output, 0700); err != nil {
		t.Fatal(err)
	}
	type browserCase struct {
		Base     string                       `json:"base"`
		Launcher string                       `json:"launcher"`
		CSS      StaticNavigationResource     `json:"css"`
		RawCSS   []byte                       `json:"raw_css"`
		Files    map[string]staticRequestFile `json:"files"`
	}
	var cases []browserCase
	for _, base := range []string{"/published/", "/reviews/"} {
		// This uses only native inlineWhiteboardSVG, which strips all style
		// nodes. No standalone SVG face can override the compiled app.css face.
		f := staticNavigationStylesFixtureWithInlineSVG(t, base, false)
		fonts, err := prepareStaticExportFonts(t.Context(), SurfacePreparer{}, f.native, base, nil)
		if err != nil {
			t.Fatal(err)
		}
		packages, err := (SurfacePreparer{}).PrepareStaticPackages(t.Context(), f.inventory, f.native, StaticPackageOptions{BasePath: base, Fonts: fonts.Resources})
		if err != nil {
			t.Fatal(err)
		}
		navigation, err := (SurfacePreparer{}).PrepareStaticNavigation(t.Context(), f.requests, f.htmx, StaticNavigationOptions{Packages: &packages})
		if err != nil || len(navigation.Config.Styles) != 0 {
			t.Fatalf("CSS-only fixture used inline font adaptation: %v", err)
		}
		var css StaticNavigationResource
		for _, r := range navigation.Config.Resources {
			if r.ResourceURL == shellAssets["app.css"].Path() {
				css = r
			}
		}
		if css.Path == "" {
			t.Fatal("native CSS navigation resource missing")
		}
		for _, a := range packages.Artifacts {
			f.files[a.Path] = staticRequestFile{Body: a.Result.Body, MediaType: a.Result.MediaType}
		}
		for _, a := range []StaticRequestArtifact{f.requests.Initializer, f.requests.Bootstrap, f.htmx.Initializer, f.htmx.Bootstrap, navigation.Initializer, navigation.Bootstrap, navigation.Launcher} {
			f.files[a.Path] = staticRequestFile{Body: a.Result.Body, MediaType: a.Result.MediaType}
		}
		cases = append(cases, browserCase{base, navigation.Launcher.Path, css, shellAssets["app.css"].body, f.files})
	}
	data, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(output, "fixture.json")
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	probe, err := filepath.Abs("staticcssnative_admission_probe.mjs")
	if err != nil {
		t.Fatal(err)
	}
	log, err := exec.CommandContext(t.Context(), "node", probe, file, output).CombinedOutput()
	if err != nil {
		t.Fatalf("compiled native CSS browser: %v\n%s", err, log)
	}
	t.Log(string(log))
}
