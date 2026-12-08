package sagalineage

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func historyGit(t *testing.T, repo string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=History test", "-c", "user.email=history@example.test"}, args...)...)
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func historyFixture(t *testing.T) (string, string, string) {
	t.Helper()
	repo := t.TempDir()
	historyGit(t, repo, "init", "-q", "-b", "main")
	if err := os.Mkdir(filepath.Join(repo, "app.saga"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"saga.json": `{"id":"test"}`, "one": "one", "two": "two"} {
		if err := os.WriteFile(filepath.Join(repo, "app.saga", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	historyGit(t, repo, "add", ".")
	historyGit(t, repo, "commit", "-qm", "Born")
	first := historyGit(t, repo, "rev-parse", "HEAD")
	historyGit(t, repo, "mv", "app.saga", "change.saga")
	historyGit(t, repo, "commit", "-qm", "Move")
	return repo, first, historyGit(t, repo, "rev-parse", "HEAD")
}

func TestBoundedLineageRetainsNativeReplacementAndConfigContext(t *testing.T) {
	ctx := context.Background()
	repo, first, head := historyFixture(t)
	normal, err := At(ctx, repo, "change.saga", head)
	if err != nil || len(normal.Moves) != 1 || normal.Born != first {
		t.Fatalf("normal lineage = %+v, %v", normal, err)
	}
	move := normal.Moves[0]
	carried, err := CarriedAt(ctx, repo, move)
	if err != nil || carried.Exact != 3 {
		t.Fatalf("normal carried = %+v, %v", carried, err)
	}
	before, ok := historyKey(ctx, repo, "change.saga", head)
	if !ok {
		t.Fatal("native config identity unavailable")
	}
	historyGit(t, repo, "config", "log.follow", "true")
	after, ok := historyKey(ctx, repo, "change.saga", head)
	if !ok || after == before {
		t.Fatal("config change absent from process-local history identity")
	}
	// The same selected full OID now has no parents under native replacement
	// context. Neither lineage nor carried maps may reuse their warmed answers.
	historyGit(t, repo, "replace", "--graft", head)
	replaced, err := At(ctx, repo, "change.saga", head)
	if err != nil || len(replaced.Moves) != 0 || replaced.Born != head {
		t.Fatalf("replaced lineage reused old context = %+v, %v", replaced, err)
	}
	if _, err := CarriedAt(ctx, repo, move); err == nil {
		t.Fatal("cached carried trees fabricated the replaced commit's missing parent")
	}
	// Environment overrides also belong to the native context, not a new
	// commit-only immutability assumption.
	t.Setenv("GIT_NO_REPLACE_OBJECTS", "1")
	original, err := At(ctx, repo, "change.saga", head)
	if err != nil || len(original.Moves) != 1 || original.Born != first {
		t.Fatalf("replacement environment ignored = %+v, %v", original, err)
	}
	carried, err = CarriedAt(ctx, repo, move)
	if err != nil || carried.Exact != 3 {
		t.Fatalf("original carried = %+v, %v", carried, err)
	}
}

func TestCheckedLineageReadsFailWhenOriginalHistoryDisappears(t *testing.T) {
	ctx := context.Background()
	repo, _, head := historyFixture(t)
	lineage, err := At(ctx, repo, "change.saga", head)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CarriedAt(ctx, repo, lineage.Moves[0]); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(repo, ".git"), filepath.Join(repo, "hidden-git")); err != nil {
		t.Fatal(err)
	}
	if _, err := At(ctx, repo, "change.saga", head); err == nil {
		t.Fatal("missing DB reused warmed lineage")
	}
	if _, err := CarriedAt(ctx, repo, lineage.Moves[0]); err == nil {
		t.Fatal("missing DB reused warmed carried map")
	}
	if _, _, err := lineage.PathAtChecked(ctx, repo, head); err == nil {
		t.Fatal("missing DB fabricated a path")
	}
	// The ordinary live API retains its existing unresolved ancestry behavior.
	if at, exists := lineage.PathAt(ctx, repo, head); !exists || at != "change.saga" {
		t.Fatalf("live PathAt changed: %q %v", at, exists)
	}
}
