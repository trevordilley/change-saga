package livingapp

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestQualityRecordChangesIgnoreRunAndEvidenceMetadata(t *testing.T) {
	repo := t.TempDir()
	root := filepath.Join(repo, "app.saga")
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-b", "main")
	git("config", "user.name", "Fixture")
	git("config", "user.email", "fixture@example.invalid")
	// Contents are irrelevant to path discovery. This fixture creates no
	// execution results or assertions about a framework having run.
	paths := []string{"___quality/banks/dotnet.json", "___quality/test-cases/checkout.test/current.json", "___quality/test-cases/checkout.test/runs/history.json", "___quality/test-cases/checkout.test/evidence/history.json"}
	write := func(body string) {
		for _, path := range paths {
			name := filepath.Join(root, filepath.FromSlash(path))
			if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name, []byte(body), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	write("baseline\n")
	git("add", ".")
	git("commit", "-m", "Baseline paths")
	base := git("rev-parse", "HEAD")
	write("changed\n")
	git("add", ".")
	git("commit", "-m", "Change documentation and historical metadata")
	// Calling from a subdirectory still uses repository-relative diff paths.
	got, err := qualityRecordChanges(context.Background(), root, root, base, "HEAD")
	if err != nil || !reflect.DeepEqual(got, paths[:2]) {
		t.Fatalf("record selection: %v %v", got, err)
	}
}
