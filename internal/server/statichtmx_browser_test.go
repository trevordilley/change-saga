package server

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// An installed-browser boundary check of the Go-emitted adapter, native shell
// compositor and native lazy response. This is not the later app navigation
// Task: the initial fixture and lifecycle observer are deliberately bounded.
func TestStaticHTMXHeaderlessBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE to an installed Playwright package.json")
	}
	output := os.Getenv("STATIC_HTMX_BROWSER_OUTPUT")
	if output == "" {
		output = t.TempDir()
	}
	if err := os.MkdirAll(output, 0700); err != nil {
		t.Fatal(err)
	}
	type fixtureCase struct {
		Base             string           `json:"base"`
		Initializer      string           `json:"initializer"`
		Bootstrap        string           `json:"bootstrap"`
		RequestBootstrap string           `json:"request_bootstrap"`
		Directories      string           `json:"directories"`
		Config           StaticHTMXConfig `json:"config"`
	}
	fixture := struct {
		Files map[string]staticRequestFile `json:"files"`
		Cases []fixtureCase                `json:"cases"`
	}{Files: map[string]staticRequestFile{}}
	for _, base := range []string{"/", "/repo/", "/org/repo/"} {
		manifest, requests, shells, files := staticHTMXFixture(t, base)
		projection, err := (SurfacePreparer{}).PrepareStaticHTMX(context.Background(), requests, shells)
		if err != nil {
			t.Fatal(err)
		}
		directories, err := (SurfacePreparer{}).PrepareStaticDirectories(context.Background(), manifest, base)
		if err != nil {
			t.Fatal(err)
		}
		for path, file := range files {
			fixture.Files[path] = file
		}
		for _, artifact := range []StaticRequestArtifact{requests.Bootstrap, projection.Initializer, projection.Bootstrap} {
			fixture.Files[artifact.Path] = staticRequestFile{Body: artifact.Result.Body, MediaType: artifact.Result.MediaType}
		}
		fixture.Files[directories.Path] = staticRequestFile{Body: directories.Result.Body, MediaType: directories.Result.MediaType}
		fixture.Cases = append(fixture.Cases, fixtureCase{base, projection.Initializer.Path, projection.Bootstrap.Path, requests.Bootstrap.Path, directories.Path, projection.Config})
	}
	htmx, err := os.ReadFile("assets/htmx/htmx.min.js")
	if err != nil {
		t.Fatal(err)
	}
	fixture.Files["/fixture-htmx.js"] = staticRequestFile{Body: htmx, MediaType: staticRequestMediaType}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(output, "fixture.json")
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	probe, err := filepath.Abs("statichtmx_probe.mjs")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), "node", probe, file, output)
	log, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("headerless htmx probe: %v\n%s", err, log)
	}
	t.Log(string(log))
}
