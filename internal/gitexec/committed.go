package gitexec

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Committed Git reads have a renderer-owned policy. They use committed files
// and attributes, captured remote locators/refs, no checkout/global attributes,
// replace refs, grafts, hooks or configured filters. Live readers keep their
// ordinary Git behavior. The policy marker participates in comparison identity.
const CommittedPolicy = "committed-render-v1"

type committedTreesKey struct{}
type committedGit struct {
	env               []string
	executable, state string
}

// BeginCommittedReadTree creates an independent Git view backed by the original
// content-addressed object store. It never registers a worktree or changes refs,
// configuration or index in the original repository. The caller owns root,
// which must not exist, until close; no source handles escape that lifetime.
func BeginCommittedReadTree(ctx context.Context, original, root, commit string) (context.Context, func(), error) {
	if !IsObjectName(commit) {
		return nil, nil, fmt.Errorf("committed read tree requires a full commit OID")
	}
	if _, err := os.Lstat(root); !os.IsNotExist(err) {
		return nil, nil, fmt.Errorf("committed read tree needs an absent private directory")
	}
	original, err := filepath.EvalSymlinks(original)
	if err != nil {
		return nil, nil, err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, nil, err
	}
	exe, err := exec.LookPath("git")
	if err != nil {
		return nil, nil, err
	}
	env := []string{}
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GIT_") {
			env = append(env, e)
		}
	}
	env = append(env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull, "GIT_ATTR_NOSYSTEM=1", "GIT_NO_REPLACE_OBJECTS=1", "GIT_TERMINAL_PROMPT=0", "GIT_SAGA_RENDER_POLICY="+CommittedPolicy)
	bare, err := os.MkdirTemp(filepath.Dir(root), ".committed-git-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(root); _ = os.RemoveAll(bare) }
	ok := false
	defer func() {
		if !ok {
			cleanup()
		}
	}()
	run := func(args []string, input string) ([]byte, error) {
		c := exec.CommandContext(ctx, exe, args...)
		c.Env = env
		if input != "" {
			c.Stdin = strings.NewReader(input)
		}
		b, e := c.Output()
		if e != nil {
			if x, yes := e.(*exec.ExitError); yes {
				return nil, fmt.Errorf("committed Git %s: %s", args[0], strings.TrimSpace(string(x.Stderr)))
			}
			return nil, e
		}
		return b, nil
	}
	format := "sha1"
	if len(commit) == 64 {
		format = "sha256"
	}
	if _, err = run([]string{"init", "--quiet", "--bare", "--object-format=" + format, bare}, ""); err != nil {
		return nil, nil, err
	}
	objects, err := CommandContext(ctx, "-C", original, "rev-parse", "--git-path", "objects").Output()
	if err != nil {
		return nil, nil, err
	}
	objectDir := strings.TrimSpace(string(objects))
	if !filepath.IsAbs(objectDir) {
		objectDir = filepath.Join(original, objectDir)
	}
	if strings.ContainsAny(objectDir, "\r\n") {
		return nil, nil, fmt.Errorf("object-store path cannot be represented as a Git alternate")
	}
	if err = os.WriteFile(filepath.Join(bare, "objects", "info", "alternates"), []byte(objectDir+"\n"), 0600); err != nil {
		return nil, nil, err
	}
	cfg := func(key, value string) error {
		_, e := run([]string{"--git-dir=" + bare, "config", "--add", key, value}, "")
		return e
	}
	// Normalize checkout behavior; optional host features cannot affect a render.
	for _, kv := range [][2]string{{"core.filemode", "false"}, {"core.autocrlf", "false"}, {"core.eol", "lf"}, {"core.attributesFile", os.DevNull}, {"core.hooksPath", os.DevNull}, {"core.fsmonitor", "false"}, {"core.untrackedCache", "false"}} {
		if err = cfg(kv[0], kv[1]); err != nil {
			return nil, nil, err
		}
	}
	remotes, err := CommandContext(ctx, "-C", original, "config", "--null", "--get-regexp", `^remote\..*\.url$`).Output()
	if err != nil {
		if x, yes := err.(*exec.ExitError); !yes || x.ExitCode() != 1 {
			return nil, nil, err
		}
	}
	for _, entry := range strings.Split(string(remotes), "\x00") {
		if entry == "" {
			continue
		}
		key, value, yes := strings.Cut(entry, "\n")
		if !yes {
			return nil, nil, fmt.Errorf("invalid remote locator")
		}
		if err = cfg(key, value); err != nil {
			return nil, nil, err
		}
	}
	refs, err := CommandContext(ctx, "-C", original, "for-each-ref", "--format=%(refname) %(objectname)").Output()
	if err != nil {
		return nil, nil, err
	}
	var updates strings.Builder
	for _, line := range strings.Split(string(refs), "\n") {
		if line == "" {
			continue
		}
		name, oid, yes := strings.Cut(line, " ")
		if !yes || !IsObjectName(oid) {
			return nil, nil, fmt.Errorf("invalid committed ref snapshot")
		}
		if !strings.HasPrefix(name, "refs/replace/") {
			fmt.Fprintf(&updates, "create %s %s\n", name, oid)
		}
	}
	if updates.Len() > 0 {
		if _, err = run([]string{"--git-dir=" + bare, "update-ref", "--stdin"}, updates.String()); err != nil {
			return nil, nil, err
		}
	}
	if err = os.WriteFile(filepath.Join(bare, "HEAD"), []byte(commit+"\n"), 0600); err != nil {
		return nil, nil, err
	}
	if _, err = run([]string{"--git-dir=" + bare, "worktree", "add", "--quiet", "--detach", root, commit}, ""); err != nil {
		return nil, nil, err
	}
	gitfile, err := os.ReadFile(filepath.Join(root, ".git"))
	if err != nil {
		return nil, nil, err
	}
	dir := strings.TrimSpace(strings.TrimPrefix(string(gitfile), "gitdir:"))
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, nil, err
	}
	tree := readTree{original: original, gitDir: dir, commonDir: bare, root: root, index: filepath.Join(dir, "index"), attributesFile: os.DevNull}
	// A fixed digest is an execution-scope memo key, not a portable artifact ID.
	// Portable identities still hash actual native config/attributes and commits.
	sum := sha256.Sum256([]byte(CommittedPolicy + "\x00" + commit + "\x00" + string(remotes)))
	tree.committed = &committedGit{env: env, executable: exe, state: fmt.Sprintf("%x", sum)}
	trees, _ := ctx.Value(committedTreesKey{}).([]readTree)
	trees = append(append([]readTree{}, trees...), tree)
	owned, end := begin(context.WithValue(ctx, committedTreesKey{}, trees), true)
	ok = true
	return owned, func() { end(); cleanup() }, nil
}

func committedTreeAt(ctx context.Context, dir string) (readTree, bool) {
	trees, _ := ctx.Value(committedTreesKey{}).([]readTree)
	if len(trees) == 0 {
		return readTree{}, false
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return readTree{}, false
	}
	if p, e := filepath.EvalSymlinks(abs); e == nil {
		abs = p
	}
	var selected readTree
	longest := -1
	for i := len(trees) - 1; i >= 0; i-- {
		t := trees[i]
		for _, root := range []string{t.root, t.original} {
			rel, e := filepath.Rel(root, abs)
			if e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && len(root) > longest {
				selected, longest = t, len(root)
			}
		}
	}
	return selected, longest >= 0
}

func committedWorkingDirectory(tree readTree, dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}
	if canonical, err := filepath.EvalSymlinks(abs); err == nil {
		abs = canonical
	}
	for _, root := range []string{tree.root, tree.original} {
		rel, err := filepath.Rel(root, abs)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.Join(tree.root, rel)
		}
	}
	return dir
}
func committedLogicalRoot(ctx context.Context, dir string) (string, bool) {
	trees, _ := ctx.Value(committedTreesKey{}).([]readTree)
	if len(trees) == 0 {
		return "", false
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	if p, e := filepath.EvalSymlinks(abs); e == nil {
		abs = p
	}
	selected := ""
	for i := len(trees) - 1; i >= 0; i-- {
		t := trees[i]
		rel, e := filepath.Rel(t.original, abs)
		if e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && len(t.original) > len(selected) {
			selected = t.original
		}
	}
	return selected, selected != ""
}
func IsCommittedReadTree(ctx context.Context, repo string) bool {
	_, ok := committedTreeAt(ctx, repo)
	return ok
}

// RenderEnvironment returns the fixed job environment or the ordinary live one.
func RenderEnvironment(ctx context.Context, repo string) []string {
	if t, ok := committedTreeAt(ctx, repo); ok {
		return append([]string{}, t.committed.env...)
	}
	return os.Environ()
}

// CacheRepository is the stable original owner of an immutable Git view, never
// its disposable checkout placement. Live callers retain their existing key.
func CacheRepository(ctx context.Context, repo string) string {
	if t, ok := committedTreeAt(ctx, repo); ok {
		return t.original
	}
	return repo
}

// ComparisonEnvironment excludes machine home locations from the committed
// policy's identity: committed jobs do not consume global Git settings there.
func ComparisonEnvironment(ctx context.Context, repo string) []string {
	env := RenderEnvironment(ctx, repo)
	if !IsCommittedReadTree(ctx, repo) {
		return env
	}
	out := make([]string, 0, len(env))
	for _, entry := range env {
		if !strings.HasPrefix(entry, "HOME=") && !strings.HasPrefix(entry, "XDG_CONFIG_HOME=") && !strings.HasPrefix(entry, "USERPROFILE=") {
			out = append(out, entry)
		}
	}
	return out
}
