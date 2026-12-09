package server

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Bounded installed-Chrome reading check, not whole-export certification.
func TestStaticNavigationStylesHeaderlessBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set installed Playwright package.json")
	}
	output := os.Getenv("STATIC_NAVIGATION_STYLES_OUTPUT")
	if output == "" {
		output = t.TempDir()
	}
	if err := os.MkdirAll(output, 0700); err != nil {
		t.Fatal(err)
	}
	type browserCase struct {
		Base     string                       `json:"base"`
		Launcher string                       `json:"launcher"`
		Config   StaticNavigationConfig       `json:"config"`
		Requests StaticRequestConfig          `json:"requests"`
		Files    map[string]staticRequestFile `json:"files"`
	}
	var cases []browserCase
	for _, base := range []string{"/published/", "/reviews/"} {
		f := staticNavigationStylesFixture(t, base)
		navigation, err := (SurfacePreparer{}).PrepareStaticNavigation(t.Context(), f.requests, f.htmx, f.options)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range f.packages.Artifacts {
			f.files[a.Path] = staticRequestFile{Body: a.Result.Body, MediaType: a.Result.MediaType}
		}
		for _, a := range []StaticRequestArtifact{f.requests.Initializer, f.requests.Bootstrap, f.htmx.Initializer, f.htmx.Bootstrap, navigation.Initializer, navigation.Bootstrap, navigation.Launcher} {
			f.files[a.Path] = staticRequestFile{Body: a.Result.Body, MediaType: a.Result.MediaType}
		}
		cases = append(cases, browserCase{base, navigation.Launcher.Path, navigation.Config, f.requests.Config, f.files})
	}
	data, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(output, "fixture.json")
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	probe, err := filepath.Abs("staticnavigationstyles_probe.mjs")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), "node", probe, file, output)
	log, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("native inline styles browser: %v\n%s", err, log)
	}
	t.Log(string(log))
}
