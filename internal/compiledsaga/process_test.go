package compiledsaga

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCacheProcessHelper(t *testing.T) {
	if os.Getenv("SAGA_COMPILED_HELPER") != "1" {
		t.Skip("subprocess helper")
	}
	ctx := context.Background()
	inputs, err := Identify(ctx, os.Getenv("SAGA_COMPILED_ROOT"), SourceContext{})
	if err != nil {
		t.Fatal(err)
	}
	cache, err := OpenCache(os.Getenv("SAGA_COMPILED_CACHE"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := cache.Open(ctx, inputs, func(context.Context) (Model, error) {
		if os.Getenv("SAGA_COMPILED_REUSE") == "1" {
			return Model{}, fmt.Errorf("restart unexpectedly recompiled")
		}
		f, err := os.OpenFile(os.Getenv("SAGA_COMPILED_LOG"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return Model{}, err
		}
		_, err = f.WriteString("compile\n")
		f.Close()
		return testModel(), err
	})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, ok, err := r.Lookup("a"); err != nil || !ok {
		t.Fatalf("lookup: %v", err)
	}
}
func TestCompilationAcrossProcessesAndRestart(t *testing.T) {
	root, cache, log := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "builds")
	if err := os.WriteFile(filepath.Join(root, "saga.json"), []byte("same input"), 0600); err != nil {
		t.Fatal(err)
	}
	command := func(reuse bool) *exec.Cmd {
		c := exec.Command(os.Args[0], "-test.run=^TestCacheProcessHelper$")
		c.Env = append(os.Environ(), "SAGA_COMPILED_HELPER=1", "SAGA_COMPILED_ROOT="+root, "SAGA_COMPILED_CACHE="+cache, "SAGA_COMPILED_LOG="+log, fmt.Sprintf("SAGA_COMPILED_REUSE=%d", map[bool]int{false: 0, true: 1}[reuse]))
		return c
	}
	commands := make([]*exec.Cmd, 4)
	for i := range commands {
		commands[i] = command(false)
		if err := commands[i].Start(); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range commands {
		if err := c.Wait(); err != nil {
			t.Fatal(err)
		}
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "plan9" {
		b, err := os.ReadFile(log)
		if err != nil || strings.Count(string(b), "compile") != 1 {
			t.Fatalf("cross-process builds %q %v", b, err)
		}
	}
	if b, err := command(true).CombinedOutput(); err != nil {
		t.Fatalf("restart: %s %v", b, err)
	}
}
func TestGitIdentityCommitSwitchDirtyAndHiddenFiles(t *testing.T) {
	t.Run("native", func(t *testing.T) {
		testGitIdentity(t, Identify, gitStatProofAvailable())
	})
	t.Run("content-proof", func(t *testing.T) {
		testGitIdentity(t, func(ctx context.Context, root string, source SourceContext) (Inputs, error) {
			return identify(ctx, root, source, false)
		}, false)
	})
}

func testGitIdentity(t *testing.T, identify func(context.Context, string, SourceContext) (Inputs, error), committedProof bool) {
	ctx := context.Background()
	repo := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		b, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s %v", args, b, err)
		}
		return strings.TrimSpace(string(b))
	}
	run("init", "-b", "main")
	run("config", "user.name", "Compiler test")
	run("config", "user.email", "compiler@example.test")
	root := filepath.Join(repo, "change.saga")
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "saga.json")
	writeSaga := func(contents string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeSaga("one")
	run("add", ".")
	run("commit", "-m", "one")
	first := run("rev-parse", "HEAD")
	wantKind := "working-tree"
	if committedProof {
		wantKind = "committed"
	}
	a, err := identify(ctx, root, SourceContext{})
	if err != nil || a.Kind != wantKind {
		t.Fatalf("clean identity %+v %v", a, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	writeSaga("two")
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	b, err := identify(ctx, root, SourceContext{})
	if err != nil || a.Digest() == b.Digest() || b.Kind != "working-tree" {
		t.Fatalf("dirty identity %+v %v", b, err)
	}
	// Git can treat the edit as clean on Windows. Stage its bytes explicitly
	// so the commit-switch part of the fixture does not rely on a stat check.
	const gitPath = "change.saga/saga.json"
	blob := run("hash-object", "-w", "--", gitPath)
	run("update-index", "--cacheinfo", "100644,"+blob+","+gitPath)
	run("commit", "-m", "two")
	second := run("rev-parse", "HEAD")
	if got := run("show", "HEAD:"+gitPath); got != "two" {
		t.Fatalf("second commit contains %q, want %q", got, "two")
	}
	c, err := identify(ctx, root, SourceContext{})
	if err != nil || c.Digest() == a.Digest() {
		t.Fatal("commit identity unchanged", err)
	}
	run("checkout", "--detach", first)
	again, err := identify(ctx, root, SourceContext{})
	if err != nil || again != a {
		t.Fatalf("commit return identity differs %+v %+v %v", again, a, err)
	}
	run("checkout", "--detach", second)
	run("update-index", "--assume-unchanged", gitPath)
	writeSaga("tri")
	hidden, err := identify(ctx, root, SourceContext{})
	if err != nil || hidden.Kind != "working-tree" || hidden.Digest() == c.Digest() {
		t.Fatalf("assume-unchanged edit hidden %+v %v", hidden, err)
	}
	os.WriteFile(filepath.Join(root, "ignored.json"), []byte("input"), 0600)
	os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("ignored.json\n"), 0600)
	ignored, err := identify(ctx, root, SourceContext{})
	if err != nil || ignored.Digest() == hidden.Digest() {
		t.Fatal("ignored compiler input hidden", err)
	}
}
