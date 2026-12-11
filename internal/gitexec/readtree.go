package gitexec

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// A readTree keeps original Git configuration/HEAD/includeIf/history context
// while borrowing committed files and index from a disposable detached tree.
// It is process-local, never a portable identity or a change to repository config.
type readTree struct {
	original, gitDir, commonDir, root, index, attributesFile string
	committed                                                *committedGit
}
type readTreeKey struct{}

// BeginReadTree starts an isolated, owned session for native Git reads at root.
// Commands targeting root retain the original Git directory (including its
// worktree config and conditional includes), but use the committed read tree's
// index. The session must end before root is removed. No process environment or
// original files are modified, and commands targeting other repositories keep
// their ordinary behavior.
func BeginReadTree(ctx context.Context, original, root string) (context.Context, func(), error) {
	gitDir, commonDir, ok := GitDirs(ctx, original)
	if !ok {
		return nil, nil, fmt.Errorf("locate original Git context in %s", original)
	}
	selectedDir, selectedCommon, ok := GitDirs(ctx, root)
	if !ok {
		return nil, nil, fmt.Errorf("locate selected Git index in %s", root)
	}
	if selectedCommon != commonDir {
		return nil, nil, fmt.Errorf("selected read tree %s does not belong to original repository %s", root, original)
	}
	canonical, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, nil, err
	}
	tree := readTree{original: original, gitDir: gitDir, commonDir: commonDir, root: canonical, index: filepath.Join(selectedDir, "index")}
	// core.attributesFile may be relative to the original invocation directory.
	// Pin that consumed path while running diff from the selected file tree.
	attributes, attrErr := CommandContext(ctx, "-C", original, "config", "--path", "--get", "core.attributesFile").Output()
	if attrErr == nil {
		tree.attributesFile = strings.TrimSpace(string(attributes))
		if tree.attributesFile != "" && !filepath.IsAbs(tree.attributesFile) {
			tree.attributesFile = filepath.Join(original, tree.attributesFile)
		}
	} else if failure, ok := attrErr.(*exec.ExitError); !ok || failure.ExitCode() != 1 {
		return nil, nil, fmt.Errorf("read original attributes configuration: %w", attrErr)
	}
	ctx, end := begin(context.WithValue(ctx, readTreeKey{}, tree), true)
	return ctx, end, nil
}

func readTreeAt(ctx context.Context, dir string) (readTree, bool) {
	if tree, ok := committedTreeAt(ctx, dir); ok {
		return tree, true
	}
	tree, ok := ctx.Value(readTreeKey{}).(readTree)
	if !ok {
		return readTree{}, false
	}
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return readTree{}, false
	}
	if absolute != tree.root {
		absolute, err = filepath.EvalSymlinks(absolute)
		if err != nil {
			return readTree{}, false
		}
	}
	return tree, absolute == tree.root
}

// UsesReadTree reports whether Git's index is the committed read-tree index.
// Its generated filename is placement only; actual attribute values are the
// comparison dependency, not this filename or the caller's overridden index.
func UsesReadTree(ctx context.Context, dir string) bool { _, ok := readTreeAt(ctx, dir); return ok }

// CommandContext is exec.CommandContext for Git, honoring an owned read tree.
// Use it when a native reader needs stdin or uncached/fresh command output.
func CommandContext(ctx context.Context, args ...string) *exec.Cmd {
	return commandWithCancellation(ctx, command(ctx, args...))
}

func command(ctx context.Context, args ...string) *exec.Cmd {
	for index := 0; index+1 < len(args); index++ {
		if args[index] == "--" {
			break
		}
		if args[index] != "-C" {
			continue
		}
		tree, ok := readTreeAt(ctx, args[index+1])
		if !ok {
			continue
		}
		owned := append([]string{}, args...)
		owned[index+1] = tree.root
		if tree.committed != nil {
			owned[index+1] = committedWorkingDirectory(tree, args[index+1])
		}
		prefix := []string{"--git-dir=" + tree.gitDir, "--work-tree=" + tree.root}
		if tree.attributesFile != "" {
			prefix = append(prefix, "-c", "core.attributesFile="+tree.attributesFile)
		}
		owned = append(prefix, owned...)
		executable := "git"
		if tree.committed != nil {
			executable = tree.committed.executable
		}
		cmd := exec.Command(executable, owned...)
		for _, entry := range RenderEnvironment(ctx, args[index+1]) {
			if strings.HasPrefix(entry, "GIT_INDEX_FILE=") {
				continue
			}
			cmd.Env = append(cmd.Env, entry)
		}
		cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+tree.index)
		return cmd
	}
	trees, _ := ctx.Value(committedTreesKey{}).([]readTree)
	if len(trees) > 0 {
		fixed := trees[len(trees)-1].committed
		cmd := exec.Command(fixed.executable, args...)
		cmd.Env = append([]string{}, fixed.env...)
		return cmd
	}
	return exec.Command("git", args...)
}

func commandWithCancellation(ctx context.Context, cmd *exec.Cmd) *exec.Cmd {
	// Construct through os/exec so cancellation, including an already canceled
	// caller, has exactly the standard library lifetime behavior.
	cancellable := exec.CommandContext(ctx, cmd.Path, cmd.Args[1:]...)
	cancellable.Env = cmd.Env
	return cancellable
}

// SettingsRepository is the native settings locator: the original repository
// for borrowed live settings, or the private fixed-policy view for publication.
func SettingsRepository(ctx context.Context, dir string) string {
	if tree, ok := readTreeAt(ctx, dir); ok {
		if tree.committed != nil {
			return tree.root
		}
		return tree.original
	}
	return dir
}
