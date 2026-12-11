package gitdiff

import (
	"context"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestComparisonIdentitiesNativeParityAndFreshInputs(t *testing.T) {
	ctx, repo, root, base, head := selectedComparisonPathsFixture(t)
	ctx, closePaths := BeginComparisonPathCapture(ctx, root)
	defer closePaths()
	// Different path sets (including deleted, tab/newline and non-ASCII paths).
	writeGitTestFile(t, filepath.Join(repo, "later", "café.txt"), "new\n")
	gitTest(t, repo, "add", ".")
	gitTest(t, repo, "commit", "-m", "later path")
	later := strings.TrimSpace(gitTest(t, repo, "rev-parse", "HEAD"))
	pairs := []ComparisonPair{{base, base}, {base, head}, {head, later}, {later, later}, {head, base}, {base, head}}
	global := filepath.Join(t.TempDir(), "attributes")
	writeGitTestFile(t, global, "*.txt custom=global\n")
	gitTest(t, repo, "config", "core.attributesFile", global)
	info := filepath.Join(repo, ".git", "info", "attributes")
	writeGitTestFile(t, info, "*.txt other=info\n")
	attr := filepath.Join(root, "sub", ".gitattributes")
	writeGitTestFile(t, attr, "*.txt diff\n")
	check := func() []string {
		t.Helper()
		got, err := ComparisonIdentities(ctx, root, pairs)
		if err != nil {
			t.Fatal(err)
		}
		want := make([]string, len(pairs))
		for i, pair := range pairs {
			want[i], err = ComparisonIdentity(ctx, root, pair.From, pair.To)
			if err != nil {
				t.Fatal(err)
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("batch differs from native independent identities:\n%q\n%q", got, want)
		}
		// Ordinary live callers retain native parity too; no selected context required.
		live, err := ComparisonIdentities(context.Background(), root, pairs)
		if err != nil {
			t.Fatal(err)
		}
		for i, pair := range pairs {
			want, err := ComparisonIdentity(context.Background(), root, pair.From, pair.To)
			if err != nil || live[i] != want {
				t.Fatalf("live identity %d differs: %v", i, err)
			}
		}
		return got
	}
	changed := func(before []string) {
		t.Helper()
		if reflect.DeepEqual(before, check()) {
			t.Fatal("mutable native input was ignored")
		}
	}
	before := check()
	stat, err := os.Stat(attr)
	if err != nil {
		t.Fatal(err)
	}
	writeGitTestFile(t, attr, "*.txt -diff\n")
	if err := os.Chtimes(attr, stat.ModTime(), stat.ModTime()); err != nil {
		t.Fatal(err)
	}
	changed(before)
	gitTest(t, root, "add", "sub/.gitattributes")
	before = check()
	if err := os.Remove(attr); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, check()) {
		t.Fatal("selected index fallback changed")
	}
	before = check()
	writeGitTestFile(t, global, "*.txt custom=edited\n")
	changed(before)
	before = check()
	writeGitTestFile(t, info, "*.txt other=edited\n")
	changed(before)
	before = check()
	gitTest(t, repo, "config", "diff.custom.binary", "true")
	changed(before)
	before = check()
	gitTest(t, repo, "replace", base, head)
	changed(before)
	before = check()
	t.Setenv("GIT_NO_REPLACE_OBJECTS", "1")
	changed(before)
	before = check()
	t.Setenv("GIT_DIFF_OPTS", "--unified=5")
	changed(before)
	if _, err := ComparisonIdentities(ctx, root, []ComparisonPair{{"HEAD", head}}); err == nil {
		t.Fatal("non-pinned range accepted")
	}
	if _, err := ComparisonIdentities(ctx, root, []ComparisonPair{{strings.Repeat("a", 40), head}}); err == nil {
		t.Fatal("unavailable commit accepted")
	}
	blob := strings.TrimSpace(gitTest(t, repo, "rev-parse", head+":sub/tab\tand\nnewline.txt"))
	if _, err := ComparisonIdentities(ctx, root, []ComparisonPair{{blob, head}}); err == nil {
		t.Fatal("blob accepted as commit")
	}
	tree := strings.TrimSpace(gitTest(t, repo, "rev-parse", head+"^{tree}"))
	orphan := strings.TrimSpace(gitTest(t, repo, "commit-tree", tree, "-m", "unreachable batch pin"))
	if _, err := ComparisonIdentities(ctx, root, []ComparisonPair{{orphan, head}}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, ".git", "objects", orphan[:2], orphan[2:])); err != nil {
		t.Fatal(err)
	}
	if _, err := ComparisonIdentities(ctx, root, []ComparisonPair{{orphan, head}}); err == nil {
		t.Fatal("pruned native pin accepted")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := ComparisonIdentities(canceled, root, pairs); err == nil {
		t.Fatal("canceled batch accepted")
	}
	if _, err := ComparisonIdentities(canceled, root, nil); err == nil {
		t.Fatal("canceled empty batch accepted")
	}
}

func TestComparisonIdentitiesRetainsOwnedPlanOnly(t *testing.T) {
	ctx, _, root, base, head := selectedComparisonPathsFixture(t)
	ctx, closePaths := BeginComparisonPathCapture(ctx, root)
	c := ctx.Value(comparisonPathsContextKey{}).(*comparisonPathsCapture)
	pairs := []ComparisonPair{{base, head}, {base, base}, {head, head}}
	first, err := ComparisonIdentities(ctx, root, pairs)
	if err != nil || c.batch == nil {
		t.Fatalf("first plan not captured: %v", err)
	}
	plan := c.batch
	second, err := ComparisonIdentities(ctx, root, pairs)
	if err != nil || !reflect.DeepEqual(first, second) || plan != c.batch {
		t.Fatalf("unchanged validation rebuilt the owned plan: %v", err)
	}
	if _, err = ComparisonIdentities(ctx, root, pairs[:1]); err != nil || plan == c.batch {
		t.Fatalf("changed range set reused a different plan: %v", err)
	}
	closePaths()
	if c.batch != nil || c.batchKey != [3]string{} {
		t.Fatal("closed source capture retained a batch plan")
	}
	if _, err = ComparisonIdentities(ctx, root, pairs); err != nil || c.batch != nil {
		t.Fatalf("closed capture installed a new plan: %v", err)
	}
}

func TestComparisonIdentitiesOneFreshNativeAttributeReadPerBatch(t *testing.T) {
	ctx, _, root, base, head := selectedComparisonPathsFixture(t)
	trace := filepath.Join(t.TempDir(), "git.trace")
	t.Setenv("GIT_TRACE", trace)
	pairs := []ComparisonPair{{base, head}, {base, base}, {head, head}, {base, head}}
	for range 2 {
		if _, err := ComparisonIdentities(ctx, root, pairs); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if calls := strings.Count(string(data), "check-attr --all -z --stdin"); calls != 2 {
		t.Fatalf("two batches need two fresh native attribute reads, got %d", calls)
	}
	t.Log("8 overlapping range questions use 2 fresh native check-attr reads; independent native identity parity is checked separately")
}

// Supply an existing repository to measure native work on its actual trees;
// this benchmark never changes refs, configuration, the index or the worktree.
func BenchmarkComparisonIdentities(b *testing.B) {
	repo := os.Getenv("CHANGE_SAGA_COMPARISON_BENCH_REPO")
	if repo == "" {
		b.Skip("set CHANGE_SAGA_COMPARISON_BENCH_REPO for an existing repository")
	}
	output, err := exec.Command("git", "-C", repo, "rev-list", "--max-count=24", "HEAD").Output()
	if err != nil {
		b.Fatal(err)
	}
	commits := strings.Fields(string(output))
	if len(commits) < 2 {
		b.Fatal("benchmark needs two committed trees")
	}
	pairs := make([]ComparisonPair, 0, len(commits)-1)
	for _, commit := range commits[1:] {
		pairs = append(pairs, ComparisonPair{commit, commits[0]})
	}
	for _, name := range []string{"independent", "batch", "owned-plan"} {
		b.Run(name, func(b *testing.B) {
			ctx, end, err := gitexec.BeginReadTree(context.Background(), repo, repo)
			if err != nil {
				b.Fatal(err)
			}
			defer end()
			if name == "owned-plan" {
				var closePaths func()
				ctx, closePaths = BeginComparisonPathCapture(ctx, repo)
				defer closePaths()
			}
			b.ResetTimer()
			for range b.N {
				if name != "independent" {
					if _, err := ComparisonIdentities(ctx, repo, pairs); err != nil {
						b.Fatal(err)
					}
				} else {
					for _, pair := range pairs {
						if _, err := ComparisonIdentity(ctx, repo, pair.From, pair.To); err != nil {
							b.Fatal(err)
						}
					}
				}
			}
			b.ReportMetric(float64(len(pairs)), "ranges/op")
			if capture, ok := ctx.Value(comparisonPathsContextKey{}).(*comparisonPathsCapture); ok {
				if capture.batch == nil {
					b.Log("owned plan exceeded retention bound")
				} else {
					b.ReportMetric(float64(capture.batch.size), "plan-bytes")
				}
			}
		})
	}
}
