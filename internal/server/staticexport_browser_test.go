package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// One small actual command-assembly fixture. Existing transport/package browser
// suites own their full matrices; this checks the new exported disk boundary.
func TestStaticExportHeaderlessBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set installed Playwright package.json")
	}
	f := savedHistoryFixture(t)
	evidence := os.Getenv("STATIC_EXPORT_BROWSER_OUTPUT")
	if evidence == "" {
		evidence = t.TempDir()
	}
	if err := os.MkdirAll(evidence, 0700); err != nil {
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
