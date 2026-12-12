package gitexec

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommittedCanonicalRootLookupPreservesAliasAndBoundaryRules(t *testing.T) {
	repo, commits := history(t)
	root := filepath.Join(t.TempDir(), "source")
	ctx, end, err := BeginCommittedReadTree(t.Context(), repo, root, commits[len(commits)-1])
	if err != nil {
		t.Fatal(err)
	}
	defer end()
	want, ok := committedTreeAt(ctx, root)
	if !ok {
		t.Fatal("owned root missing")
	}
	for _, name := range []string{want.root, want.original} {
		got, ok := committedTreeAt(ctx, name)
		if !ok || got.root != want.root || got.original != want.original {
			t.Fatal("canonical root changed owner", name)
		}
		if got := committedWorkingDirectory(want, name); got != want.root {
			t.Fatal("canonical working directory changed", got)
		}
	}
	if got, ok := committedLogicalRoot(ctx, want.original); !ok || got != want.original {
		t.Fatal("logical root changed", got, ok)
	}
	if _, ok := committedTreeAt(ctx, t.TempDir()); ok {
		t.Fatal("foreign directory acquired view")
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err = os.Symlink(want.root, alias); err == nil {
		got, ok := committedTreeAt(ctx, alias)
		if !ok || got.root != want.root || committedWorkingDirectory(want, alias) != want.root {
			t.Fatal("symlink alias lost native fallback")
		}
	}
}

func TestCommittedTreeIgnoresAmbientStateAndLeavesOriginalAlone(t *testing.T) {
	repo, commits := history(t)
	var err error
	repo, err = filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(repo, "a.go"), "stable committed source\n")
	write(t, filepath.Join(repo, ".gitattributes"), "*.go check=committed\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "committed render policy")
	head := git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "remote", "add", "origin", "https://example.test/original.git")
	attrs := filepath.Join(t.TempDir(), "global-attributes")
	write(t, attrs, "*.go check=global\n")
	git(t, repo, "config", "core.attributesFile", attrs)
	write(t, filepath.Join(repo, ".git", "info", "attributes"), "*.go check=info\n")
	write(t, filepath.Join(repo, ".gitattributes"), "*.go check=dirty\n")
	git(t, repo, "replace", head, commits[0])
	beforeWorktrees := git(t, repo, "worktree", "list", "--porcelain")
	root := filepath.Join(t.TempDir(), "selected")
	ctx, end, err := BeginCommittedReadTree(context.Background(), repo, root, head)
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	defer func() {
		if !closed {
			end()
		}
	}()
	read := func(args ...string) string {
		t.Helper()
		b, e := CommandContext(ctx, append([]string{"-C", root}, args...)...).Output()
		if e != nil {
			t.Fatal(e)
		}
		return strings.TrimSpace(string(b))
	}
	if got := read("show", head+":a.go"); got != "stable committed source" {
		t.Fatalf("replacement/checkout leaked: %q", got)
	}
	if got := read("check-attr", "check", "--", "a.go"); got != "a.go: check: committed" {
		t.Fatalf("uncommitted attributes leaked: %q", got)
	}
	before, _ := FreshComparisonDigest(ctx, root)
	git(t, repo, "config", "diff.algorithm", "patience")
	git(t, repo, "remote", "set-url", "origin", "https://example.test/new.git")
	write(t, attrs, "*.go check=changed\n")
	git(t, repo, "update-ref", "refs/heads/main", commits[1], head)
	t.Setenv("GIT_DIFF_OPTS", "--unified=99")
	if got := read("check-attr", "check", "--", "a.go"); got != "a.go: check: committed" {
		t.Fatal(got)
	}
	if got := read("rev-parse", "HEAD"); got != head {
		t.Fatal("job HEAD moved", got)
	}
	if got := read("remote", "get-url", "origin"); got != "https://example.test/original.git" {
		t.Fatal("job locator moved", got)
	}
	if after, _ := FreshComparisonDigest(ctx, root); after != before {
		t.Fatal("immutable digest follows host settings")
	}
	if got, err := TopLevel(ctx, repo); err != nil || got != repo {
		t.Fatalf("lost logical owner: %q %v", got, err)
	}
	if got, err := TopLevel(ctx, filepath.Join(repo, "app.saga")); err != nil || got != repo {
		t.Fatalf("lost logical subdirectory: %q %v", got, err)
	}
	if original := git(t, repo, "worktree", "list", "--porcelain"); strings.Count(original, "worktree ") != strings.Count(beforeWorktrees, "worktree ") {
		t.Fatal("registered a worktree in the live repository")
	}
	end()
	closed = true
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("private job tree was not released")
	}
	if got := git(t, repo, "rev-parse", "HEAD"); got != commits[1] {
		t.Fatal("job cleanup changed original HEAD")
	}
}

func TestCommittedTreeMissingCommitAndCancellation(t *testing.T) {
	repo, _ := history(t)
	root := filepath.Join(t.TempDir(), "selected")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := BeginCommittedReadTree(ctx, repo, root, strings.Repeat("a", 40)); err == nil {
		t.Fatal("canceled job opened")
	}
	if _, _, err := BeginCommittedReadTree(t.Context(), repo, root, strings.Repeat("a", 40)); err == nil {
		t.Fatal("absent commit opened")
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("failed setup leaked a job tree")
	}
}

func TestCommittedTreeKeepsNestedRepositoryScopesDistinct(t *testing.T) {
	outer, commits := history(t)
	outer, err := filepath.EvalSymlinks(outer)
	if err != nil {
		t.Fatal(err)
	}
	inner := filepath.Join(outer, "separate-source")
	git(t, outer, "clone", "--quiet", outer, inner)
	git(t, inner, "config", "user.name", "Nested source")
	git(t, inner, "config", "user.email", "nested@example.test")
	write(t, filepath.Join(inner, "nested.txt"), "Independent repository\n")
	git(t, inner, "add", "nested.txt")
	git(t, inner, "commit", "-qm", "Separate source")
	head := git(t, inner, "rev-parse", "HEAD")
	ctx, closeInner, err := BeginCommittedReadTree(t.Context(), inner, filepath.Join(t.TempDir(), "source"), head)
	if err != nil {
		t.Fatal(err)
	}
	defer closeInner()
	ctx, closeOuter, err := BeginCommittedReadTree(ctx, outer, filepath.Join(t.TempDir(), "saga"), commits[0])
	if err != nil {
		t.Fatal(err)
	}
	defer closeOuter()
	output, err := CommandContext(ctx, "-C", inner, "show", head+":nested.txt").Output()
	if err != nil || string(output) != "Independent repository\n" {
		t.Fatalf("outer repository shadowed nested source: %s %v", output, err)
	}
	if root, err := TopLevel(ctx, filepath.Join(inner, "app.saga")); err != nil || root != inner {
		t.Fatalf("nested logical identity changed: %s %v", root, err)
	}
}

func TestCommittedTreeJobScopeReusesOpeningInputsAcrossPasses(t *testing.T) {
	repo, commits := history(t)
	git(t, repo, "remote", "add", "origin", "https://example.test/opening.git")
	ctx, closeJob := BeginCommittedPolicyScope(t.Context())
	defer closeJob()
	read := func(ctx context.Context) (string, string) {
		t.Helper()
		ctx, closeTree, err := BeginCommittedReadTree(ctx, repo, filepath.Join(t.TempDir(), "tree"), commits[0])
		if err != nil {
			t.Fatal(err)
		}
		defer closeTree()
		ref, err := CommandContext(ctx, "-C", repo, "rev-parse", "refs/heads/main").Output()
		if err != nil {
			t.Fatal(err)
		}
		remote, err := CommandContext(ctx, "-C", repo, "remote", "get-url", "origin").Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(ref)), strings.TrimSpace(string(remote))
	}
	before, locator := read(ctx)
	SealCommittedPolicyScope(ctx)
	if !CommittedPolicyScopeSealed(ctx) {
		t.Fatal("resolved opening was not retained")
	}
	git(t, repo, "update-ref", "refs/heads/main", commits[1])
	git(t, repo, "remote", "set-url", "origin", "https://example.test/next-job.git")
	after, nextLocator := read(ctx)
	if before != after || locator != nextLocator {
		t.Fatal("bounded pass reopened mutable inputs", before, after, locator, nextLocator)
	}
	// Explicitly starting a new job captures the new opening values.
	fresh, closeFresh := BeginCommittedPolicyScope(t.Context())
	defer closeFresh()
	after, nextLocator = read(fresh)
	if after != commits[1] || nextLocator != "https://example.test/next-job.git" {
		t.Fatal("new job reused expired opening inputs", after, nextLocator)
	}
}
