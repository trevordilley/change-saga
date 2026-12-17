package compiledsaga

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// SourceContext must contain resolved full commit identities. An empty context
// means authored semantics only, not source coverage evaluated at an assumed HEAD.
// WORKTREE source comparisons are refused: no revision identity can describe them.
type SourceContext struct{ Repository, Base, Head string }
type Inputs struct {
	Format, Compiler                                         int
	Root, Kind, Tree, Commit, GitState, SourceState, Profile string
	Source                                                   SourceContext
}

func (i Inputs) Digest() [32]byte { b, _ := json.Marshal(i); return sha256.Sum256(b) }
func git(ctx context.Context, root string, args ...string) ([]byte, error) {
	prefix := []string{"--no-optional-locks", "-C", root, "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false", "-c", "core.ignorestat=false", "-c", "core.trustctime=true", "-c", "core.checkstat=default"}
	return exec.CommandContext(ctx, "git", append(prefix, args...)...).Output()
}

// Identify uses Git's clean-tree proof when available. Dirty/non-Git trees are
// content-hashed, including ignored/untracked files; metadata alone is never a
// persistent cache identity. HEAD also bounds historical content-pin resolution.
func Identify(ctx context.Context, root string, source SourceContext) (Inputs, error) {
	return identify(ctx, root, source, gitStatProofAvailable())
}

// Git for Windows cannot use change time to detect same-size edits whose
// modification time was restored. Such platforms always identify the actual
// working bytes, even when Git reports a clean index.
func gitStatProofAvailable() bool {
	switch runtime.GOOS {
	case "darwin", "linux", "freebsd", "openbsd", "netbsd", "dragonfly":
		return true
	default:
		return false
	}
}

func identify(ctx context.Context, root string, source SourceContext, trustGitStat bool) (Inputs, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return Inputs{}, err
	}
	info, err := os.Lstat(root)
	if err != nil {
		return Inputs{}, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return Inputs{}, fmt.Errorf("Saga root must be a real directory")
	}
	inputs := Inputs{Format: Version, Compiler: CompilerVersion, Root: root, Kind: "working-tree", Source: source}
	if source.Repository != "" || source.Head != "" || source.Base != "" {
		if source.Repository == "" || !fullOID(source.Head) || source.Base != "" && !fullOID(source.Base) {
			return Inputs{}, fmt.Errorf("compiled source context requires repository and full commit IDs")
		}
		inputs.Source.Repository, err = filepath.Abs(source.Repository)
		if err != nil {
			return Inputs{}, err
		}
		top, e := git(ctx, inputs.Source.Repository, "rev-parse", "--show-toplevel")
		if e != nil {
			return Inputs{}, e
		}
		inputs.Source.Repository = strings.TrimSpace(string(top))
		inputs.SourceState, err = sourceState(ctx, inputs.Source.Repository)
		if err != nil {
			return Inputs{}, err
		}
		for _, rev := range []string{source.Base, source.Head} {
			if rev == "" {
				continue
			}
			b, e := git(ctx, inputs.Source.Repository, "rev-parse", "--verify", rev+"^{commit}")
			if e != nil || strings.TrimSpace(string(b)) != rev {
				return Inputs{}, fmt.Errorf("invalid source commit %s", rev)
			}
		}
	}
	head, e := git(ctx, root, "rev-parse", "--verify", "HEAD")
	if e == nil {
		inputs.Commit = strings.TrimSpace(string(head))
		top, err := git(ctx, root, "rev-parse", "--show-toplevel")
		if err != nil {
			return Inputs{}, err
		}
		inputs.GitState, err = sourceState(ctx, strings.TrimSpace(string(top)))
		if err != nil {
			return Inputs{}, err
		}
		status, statusErr := git(ctx, root, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignored=matching", "--", ".")
		tracked, trackedErr := git(ctx, root, "ls-files", "-v", "-z", "--", ".")
		safe := trackedErr == nil
		for _, entry := range strings.Split(string(tracked), "\x00") {
			if entry != "" && (entry[0] != 'H') {
				safe = false
			}
		}
		if trustGitStat && statusErr == nil && len(status) == 0 && safe {
			prefix, err := git(ctx, root, "rev-parse", "--show-prefix")
			if err != nil {
				return Inputs{}, err
			}
			rel := strings.TrimSuffix(strings.TrimSpace(string(prefix)), "/")
			spec := inputs.Commit + ":" + rel
			tree, err := git(ctx, root, "rev-parse", "--verify", spec)
			if err == nil {
				inputs.Kind = "committed"
				inputs.Tree = strings.TrimSpace(string(tree))
				return inputs, nil
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return Inputs{}, err
	}
	inputs.Tree, err = hashTree(ctx, root)
	return inputs, err
}
func fullOID(v string) bool {
	if len(v) != 40 && len(v) != 64 {
		return false
	}
	for _, c := range v {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func hashTree(ctx context.Context, root string) (string, error) {
	h := sha256.New()
	buffer := make([]byte, 32*1024)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() && entry.Name() == ".git" {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink in Saga: %s", rel)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%d:%s:%d:", len(filepath.ToSlash(rel)), filepath.ToSlash(rel), info.Mode().Type())
		if entry.IsDir() {
			return nil
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("special file in Saga: %s", rel)
		}
		fmt.Fprintf(h, "%d:", info.Size())
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		_, err = io.CopyBuffer(h, struct{ io.Reader }{f}, buffer)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		return closeErr
	})
	if err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}
