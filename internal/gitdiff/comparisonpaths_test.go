package gitdiff

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/gitexec"
)

func TestComparisonPathCaptureBoundsAndWorkCounts(t *testing.T) {
	c := &comparisonPathsCapture{root: "selected"}
	key := [4]string{"state", "environment", strings.Repeat("a", 40), strings.Repeat("b", 40)}
	builds := 0
	compute := func() (string, error) { builds++; return "a\x00b\x00", nil }
	read := func(repo string, k [4]string) {
		t.Helper()
		if got, err := c.read(context.Background(), repo, k, compute); err != nil || got != "a\x00b\x00" {
			t.Fatalf("paths = %q, %v", got, err)
		}
	}
	for range 3 {
		read("selected", key)
	}
	if builds != 1 {
		t.Fatalf("three identical questions rebuilt path union %d times", builds)
	}
	t.Log("three adjacent exact-pair questions: union builds 3 -> 1")
	for i := range key {
		changed := key
		changed[i] += "changed"
		read("selected", changed)
	}
	read("other", key)
	if builds != 6 {
		t.Fatalf("state, environment, either pin, and root must bind: builds=%d", builds)
	}
	c.close()
	read("selected", key)
	if builds != 7 || c.valid || c.paths != "" || c.key != [4]string{} {
		t.Fatalf("close retained or served paths: %+v, builds=%d", c, builds)
	}
	c = &comparisonPathsCapture{root: "selected"}
	failures := 0
	for range 2 {
		_, err := c.read(context.Background(), "selected", key, func() (string, error) {
			failures++
			return "", errors.New("read failed")
		})
		if err == nil {
			t.Fatal("failed input became an answer")
		}
	}
	if failures != 2 || c.valid {
		t.Fatal("failed path union was retained")
	}
	large := strings.Repeat("x", maxCapturedComparisonPaths+1)
	_, _ = c.read(context.Background(), "selected", key, func() (string, error) { return large, nil })
	if c.valid {
		t.Fatal("oversized union was retained")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.read(canceled, "selected", key, compute); !errors.Is(err, context.Canceled) || builds != 7 {
		t.Fatalf("canceled input ran compute: %v, builds=%d", err, builds)
	}
}

func selectedComparisonPathsFixture(t *testing.T) (context.Context, string, string, string, string) {
	t.Helper()
	repo, base, head := treeCacheFixture(t)
	// Include paths needing exact NUL framing, plus a deleted old-side path.
	writeGitTestFile(t, filepath.Join(repo, "sub", "tab\tand\nnewline.txt"), "content\n")
	gitTest(t, repo, "rm", "sub/data.txt")
	gitTest(t, repo, "add", ".")
	gitTest(t, repo, "commit", "-m", "unusual path")
	head = strings.TrimSpace(gitTest(t, repo, "rev-parse", "HEAD"))
	root := filepath.Join(t.TempDir(), "selected")
	gitTest(t, repo, "worktree", "add", "--detach", root, head)
	t.Cleanup(func() { gitTest(t, repo, "worktree", "remove", "--force", root) })
	ctx, end, err := gitexec.BeginReadTree(context.Background(), repo, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(end)
	return ctx, repo, root, base, head
}

// Reproduce the original uncached native path/attribute input independently of
// comparisonPathUnion, including Git's per-path attribute ordering and bytes.
func originalComparisonAttributes(t *testing.T, ctx context.Context, root, from, to string) (string, []byte) {
	t.Helper()
	paths := map[string]bool{}
	for _, commit := range []string{from, to} {
		output, err := gitexec.CommandContext(ctx, "-C", root, "ls-tree", "-r", "--name-only", "-z", commit).Output()
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range bytes.Split(output, []byte{0}) {
			if len(p) > 0 {
				paths[string(p)] = true
			}
		}
	}
	ordered := make([]string, 0, len(paths))
	for p := range paths {
		ordered = append(ordered, p)
	}
	sort.Strings(ordered)
	stdin := ""
	if len(ordered) > 0 {
		stdin = strings.Join(ordered, "\x00") + "\x00"
	}
	cmd := gitexec.CommandContext(ctx, "-C", root, "check-attr", "--all", "-z", "--stdin")
	cmd.Stdin = strings.NewReader(stdin)
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return stdin, output
}

func TestComparisonPathCaptureNativeParityAndFreshAttributes(t *testing.T) {
	ctx, repo, root, base, head := selectedComparisonPathsFixture(t)
	// Original staged binary rules must not replace selected index fallback.
	writeGitTestFile(t, filepath.Join(repo, ".gitattributes"), "*.txt -diff\n")
	gitTest(t, repo, "add", ".gitattributes")
	global := filepath.Join(t.TempDir(), "attributes")
	writeGitTestFile(t, global, "*.txt custom=global\n")
	gitTest(t, repo, "config", "core.attributesFile", global)
	info := filepath.Join(repo, ".git", "info", "attributes")
	writeGitTestFile(t, info, "*.txt other=info\n")
	attr := filepath.Join(root, "sub", ".gitattributes")
	writeGitTestFile(t, attr, "*.txt  diff\n")
	owned, close := BeginComparisonPathCapture(ctx, root)
	defer close()
	c := owned.Value(comparisonPathsContextKey{}).(*comparisonPathsCapture)
	check := func() string {
		t.Helper()
		stdin, nativeAttributes := originalComparisonAttributes(t, ctx, root, base, head)
		state, ok := gitexec.FreshComparisonDigest(ctx, root)
		if !ok {
			t.Fatal("cannot capture settings")
		}
		for range 2 {
			got, err := comparisonAttributes(owned, root, base, head, state)
			if err != nil || !bytes.Equal(got, nativeAttributes) {
				t.Fatalf("native attribute bytes differ: %q != %q, %v", got, nativeAttributes, err)
			}
		}
		if !c.valid || c.paths != stdin {
			t.Fatalf("original NUL stdin differs: %q != %q", c.paths, stdin)
		}
		a, err := ComparisonIdentity(ctx, root, base, head)
		b, ownedErr := ComparisonIdentity(owned, root, base, head)
		if err != nil || ownedErr != nil || a != b {
			t.Fatalf("identity parity: %q / %q, %v / %v", a, b, err, ownedErr)
		}
		key, ok := treeChangesKey(ctx, root, base, head)
		ownedKey, ownedOK := treeChangesKey(owned, root, base, head)
		if !ok || !ownedOK || key != ownedKey {
			t.Fatalf("tree key parity: %+v / %+v", key, ownedKey)
		}
		native, err := treeChangesOnce(ctx, root, base, head)
		got, ownedErr := TreeChanges(owned, root, base, head)
		if err != nil || ownedErr != nil || !reflect.DeepEqual(native, got) {
			t.Fatalf("native body parity: %+v / %+v, %v / %v", native, got, err, ownedErr)
		}
		return a
	}
	before := check()
	canonical, err := gitexec.TopLevel(ctx, root)
	if err != nil || c.root != canonical {
		t.Fatalf("capture must bind the resolver's canonical selected root: %s, %v", c.root, err)
	}
	if identity, err := ComparisonIdentity(owned, canonical, base, head); err != nil || identity != before {
		t.Fatalf("canonical selected-root alias changed identity: %v", err)
	}
	if _, err := c.pathsFor(owned, root, base, head, "changed during path capture"); err == nil {
		t.Fatal("path union accepted a mismatching opening state")
	}
	stat, err := os.Stat(attr)
	if err != nil {
		t.Fatal(err)
	}
	writeGitTestFile(t, attr, "*.txt -diff\n")
	if err := os.Chtimes(attr, stat.ModTime(), stat.ModTime()); err != nil {
		t.Fatal(err)
	}
	if before == check() {
		t.Fatal("same-size/mtime nested attribute edit reused an identity")
	}
	// Selected index fallback is checked by Git, even with retained union stdin.
	gitTest(t, root, "add", "sub/.gitattributes")
	before = check()
	if err := os.Remove(attr); err != nil {
		t.Fatal(err)
	}
	if before != check() {
		t.Fatal("selected index fallback changed after file removal")
	}
	before = check()
	writeGitTestFile(t, global, "*.txt custom=edited\n")
	if before == check() {
		t.Fatal("global attribute edit reused identity")
	}
	before = check()
	writeGitTestFile(t, info, "*.txt other=edited\n")
	if before == check() {
		t.Fatal("info attribute edit reused identity")
	}
	before = check()
	gitTest(t, repo, "config", "diff.custom.binary", "true")
	if before == check() {
		t.Fatal("original config edit reused identity")
	}
	before = check()
	gitTest(t, repo, "replace", base, head)
	if before == check() {
		t.Fatal("history replacement reused identity")
	}
	before = check()
	t.Setenv("GIT_NO_REPLACE_OBJECTS", "1")
	if before == check() {
		t.Fatal("history environment edit reused identity")
	}
	if _, err := ComparisonIdentity(owned, root, strings.Repeat("a", 40), head); err == nil {
		t.Fatal("missing pin accepted")
	}
	tree := strings.TrimSpace(gitTest(t, repo, "rev-parse", head+"^{tree}"))
	orphan := strings.TrimSpace(gitTest(t, repo, "commit-tree", tree, "-m", "unreachable capture pin"))
	if _, err := ComparisonIdentity(owned, root, orphan, head); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, ".git", "objects", orphan[:2], orphan[2:])); err != nil {
		t.Fatal(err)
	}
	if _, err := ComparisonIdentity(owned, root, orphan, head); err == nil {
		t.Fatal("retained union hid a pruned commit in the same capture")
	}
	canceled, cancel := context.WithCancel(owned)
	cancel()
	if _, err := ComparisonIdentity(canceled, root, base, head); err == nil {
		t.Fatal("canceled input accepted")
	}
}

func TestComparisonPathCaptureKeepsNativeCommandReadsAndLiveDefaults(t *testing.T) {
	ctx, repo, root, base, head := selectedComparisonPathsFixture(t)
	trace := filepath.Join(t.TempDir(), "git.trace")
	t.Setenv("GIT_TRACE", trace)
	owned, close := BeginComparisonPathCapture(ctx, root)
	defer close()
	for range 3 {
		if _, err := ComparisonIdentity(owned, root, base, head); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if calls := strings.Count(string(data), "check-attr --all -z --stdin"); calls != 3 {
		t.Fatalf("three identity questions require three fresh native attribute reads; got %d", calls)
	}
	t.Log("three identity questions retain three fresh native check-attr reads")
	live := context.Background()
	if got, end := BeginComparisonPathCapture(live, repo); got != live {
		end()
		t.Fatal("ordinary live context acquired a capture")
	}
	before, err := ComparisonIdentity(live, repo, base, head)
	if err != nil {
		t.Fatal(err)
	}
	writeGitTestFile(t, filepath.Join(repo, "sub", ".gitattributes"), "*.txt -diff\n")
	after, err := ComparisonIdentity(live, repo, base, head)
	if err != nil || before == after {
		t.Fatalf("ordinary live edit not observed on next request: %v", err)
	}
}
