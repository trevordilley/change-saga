package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// One small actual command-assembly fixture. Existing transport/package browser
// suites own their full matrices; this checks the new exported disk boundary.
func TestStaticExportHeaderlessBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set installed Playwright package.json")
	}
	f := savedHistoryFixture(t)
	// Real native non-paper visual: its token-driven light/dark renditions
	// must survive the actual export, font/package adapters and theme caller.
	document := mustReviewDocument(t, f.root)
	slide := document.FindReview("pr-7").Deck.Slides[0]
	source := `<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40" viewBox="0 0 80 40"><rect id="node" width="80" height="40" fill="var(--ink)"/></svg>`
	if visualPaperBytes("image/svg+xml", []byte(source)) {
		t.Fatal("export theme fixture must be native non-paper visual")
	}
	writeServerFile(t, filepath.Join(slide.Directory, slide.Entrypoint), source)
	writeServerFile(t, filepath.Join(f.root, "theme.css"), `:root { --ink: #123456; } :root[data-theme="dark"] { --ink: #abcdef; }`)
	mustReviewDocument(t, f.root)
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Selected token-based native visual")
	f.selection.SagaRevision = strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	evidence := os.Getenv("STATIC_EXPORT_BROWSER_OUTPUT")
	if evidence == "" {
		evidence = t.TempDir()
	}
	if err := os.MkdirAll(evidence, 0700); err != nil {
		t.Fatal(err)
	}
	nativeDigests := map[string]fragmentcache.OutputDigest{}
	native := newMux(&app{root: f.root, sourceDir: f.repo, template: serverTemplate(t)})
	for _, scheme := range []string{"", "light", "dark"} {
		url := "/reviews/pr-7/visual/queue"
		if scheme != "" {
			url += "?saga_scheme=" + scheme
		}
		response := httptest.NewRecorder()
		native.ServeHTTP(response, httptest.NewRequest(http.MethodGet, url, nil))
		if response.Code != 200 {
			t.Fatal("native visual unavailable", scheme, response.Code, response.Body.String())
		}
		nativeDigests[scheme] = fragmentcache.DigestOutput(response.Body.Bytes())
	}
	if nativeDigests["light"] == nativeDigests["dark"] {
		t.Fatal("native theme fixture did not vary")
	}
	encoded, err := json.Marshal(nativeDigests)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(evidence, "actual-export-native-assets.json"), encoded, 0600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "publication")
	report, err := ExportStatic(t.Context(), f.selection, StaticExportOptions{Output: output, BasePath: "/published/", CacheRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.RemoveAll(f.repo); err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), "node", "staticexport_probe.mjs", output, evidence)
	command.Env = os.Environ()
	log, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("actual exported-disk browser: %v\n%s", err, log)
	}
	t.Logf("resolved Saga=%s source=%s prepared=%d reused=%d; %s", report.Context.Snapshot.Commit, report.Context.Source.Snapshot.Commit, report.Prepared, report.Reused, log)
}
