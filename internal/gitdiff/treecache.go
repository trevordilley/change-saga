package gitdiff

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/snapshotcache"
	"github.com/twentyideas/changesaga/internal/store"
)

// Tree comparisons, unlike whole health reports, have a small, explicit set
// of dependencies. Cache only successful hunk geometry, never a verdict about
// a Saga or a missing object. Git still verifies every pin on each command.
// Bump this format when the canonical diff or parser semantics change.
const treeChangesFormat = "tree-changes/v1"

const treeChangesFile = "changes.json"

type cachedChanges struct {
	Format   string
	Checksum string
	Changes  []FileChange
}

func changesChecksum(changes []FileChange) string {
	data, _ := json.Marshal(changes)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func readCachedChanges(dir string) ([]FileChange, bool) {
	data, err := os.ReadFile(filepath.Join(dir, treeChangesFile))
	var saved cachedChanges
	if err != nil || json.Unmarshal(data, &saved) != nil || saved.Format != treeChangesFormat || saved.Checksum != changesChecksum(saved.Changes) {
		return nil, false
	}
	return saved.Changes, true
}

func cachedTreeChanges(ctx context.Context, repo, from, to string, compute func() ([]FileChange, error)) ([]FileChange, error) {
	return cacheTreeChanges(ctx, func() (snapshotcache.Key, bool) {
		return treeChangesKey(ctx, repo, from, to)
	}, compute)
}

func cacheTreeChanges(ctx context.Context, inputs func() (snapshotcache.Key, bool), compute func() ([]FileChange, error)) ([]FileChange, error) {
	key, ok := inputs()
	if !ok {
		return compute()
	}
	cache, err := snapshotcache.Default()
	if err != nil {
		return compute()
	}
	if dir, found := cache.Lookup(key); found {
		if changes, ok := readCachedChanges(dir); ok {
			return changes, nil
		}
		// Damaged derived data is disposable; rebuild this generation alone.
		_ = os.RemoveAll(dir)
	}
	var changes []FileChange
	var computeErr error
	evaluated := false
	dir, _, buildErr := cache.Build(key, func(stage string) error {
		evaluated = true
		changes, computeErr = compute()
		if computeErr != nil {
			return computeErr
		}
		// Attribute files, configuration, and refs can be edited outside this
		// process. Publish only if the inputs still name the same comparison.
		after, valid := inputs()
		if !valid || after != key || ctx.Err() != nil {
			return errors.New("tree comparison inputs changed during build")
		}
		return store.WriteJSON(filepath.Join(stage, treeChangesFile), cachedChanges{
			Format: treeChangesFormat, Checksum: changesChecksum(changes), Changes: changes,
		}, false)
	})
	if evaluated {
		if buildErr == nil {
			// Keep several complete checks' comparisons while bounding disk use.
			_ = cache.PrunePublished(key, 128)
		}
		return changes, computeErr
	}
	if buildErr == nil {
		if changes, ok := readCachedChanges(dir); ok {
			return changes, nil
		}
	}
	// Cache availability never determines whether a report can be produced.
	return compute()
}

func treeChangesKey(ctx context.Context, repo, from, to string) (snapshotcache.Key, bool) {
	if memo := committedComparisons(ctx, repo); memo != nil && gitexec.IsObjectName(from) && gitexec.IsObjectName(to) {
		data, err := memo.get(ctx, "tree-key", from, to, func() ([]byte, error) {
			key, ok := nativeTreeChangesKey(ctx, repo, from, to)
			if !ok {
				return nil, errors.New("native comparison cache inputs unavailable")
			}
			return json.Marshal(key)
		})
		var key snapshotcache.Key
		if err != nil || json.Unmarshal(data, &key) != nil {
			return snapshotcache.Key{}, false
		}
		return key, true
	}
	return nativeTreeChangesKey(ctx, repo, from, to)
}

func nativeTreeChangesKey(ctx context.Context, repo, from, to string) (snapshotcache.Key, bool) {
	if !gitexec.IsObjectName(from) || !gitexec.IsObjectName(to) {
		return snapshotcache.Key{}, false
	}
	absolute, err := filepath.Abs(gitexec.CacheRepository(ctx, repo))
	if err != nil {
		return snapshotcache.Key{}, false
	}
	state, ok := gitexec.FreshComparisonDigest(ctx, repo)
	if !ok {
		return snapshotcache.Key{}, false
	}
	attributes, err := comparisonAttributes(ctx, repo, from, to, state)
	if err != nil {
		return snapshotcache.Key{}, false
	}
	if after, ok := gitexec.FreshComparisonDigest(ctx, repo); !ok || after != state {
		return snapshotcache.Key{}, false
	}
	version, err := gitexec.Output(ctx, "--version")
	if err != nil {
		return snapshotcache.Key{}, false
	}
	var environment []string
	selectedIndex := gitexec.UsesReadTree(ctx, repo)
	for _, entry := range gitexec.ComparisonEnvironment(ctx, repo) {
		if selectedIndex && strings.HasPrefix(entry, "GIT_INDEX_FILE=") {
			continue
		}
		if strings.HasPrefix(entry, "GIT_") || strings.HasPrefix(entry, "HOME=") || strings.HasPrefix(entry, "XDG_CONFIG_HOME=") || strings.HasPrefix(entry, "USERPROFILE=") {
			environment = append(environment, entry)
		}
	}
	sort.Strings(environment)
	hash := sha256.New()
	for _, input := range [][]byte{[]byte(state), version, []byte(strings.Join(environment, "\x00")), attributes} {
		hash.Write(input)
		hash.Write([]byte{0})
	}
	return snapshotcache.Key{
		Saga:   absolute,
		Tree:   treeChangesFormat + "\x00" + hex.EncodeToString(hash.Sum(nil)),
		Source: from + "\x00" + to,
	}, true
}

// comparisonAttributes asks Git about the effective rules on the full union of
// compared paths, including nested/global/info attributes and index fallback.
func comparisonAttributes(ctx context.Context, repo, from, to, state string) ([]byte, error) {
	for _, commit := range []string{from, to} {
		// Object availability is checked even on a cache hit: a fetch or gc
		// may have changed it without moving a ref.
		kind, answered := gitexec.ObjectType(ctx, repo, commit)
		if !answered {
			output, err := gitexec.Output(ctx, "-C", repo, "cat-file", "-t", commit)
			if err != nil {
				return nil, fmt.Errorf("read effective comparison attributes for %s..%s in %s", from, to, repo)
			}
			kind = strings.TrimSpace(string(output))
		}
		if kind != "commit" {
			return nil, fmt.Errorf("read effective comparison attributes for %s..%s in %s", from, to, repo)
		}
	}
	var paths string
	var err error
	if capture, ok := ctx.Value(comparisonPathsContextKey{}).(*comparisonPathsCapture); ok {
		paths, err = capture.pathsFor(ctx, repo, from, to, state)
	} else {
		paths, err = comparisonPathUnion(ctx, repo, from, to, state)
	}
	if err != nil {
		return nil, err
	}
	// Immutable selected views reuse per-path answers; other readers retain
	// fresh nested/untracked/global/info attributes and index fallback.
	attributes, err := comparisonAttributeQuery(ctx, repo, state, paths)
	if err != nil {
		return nil, fmt.Errorf("read effective comparison attributes for %s..%s in %s", from, to, repo)
	}
	return attributes, nil
}

func comparisonPathUnion(ctx context.Context, repo, from, to, state string) (string, error) {
	paths := map[string]bool{}
	for _, commit := range []string{from, to} {
		output, err := gitexec.Stable(ctx, repo, []string{commit}, []string{"tree-cache-paths", state, commit}, func() ([]byte, error) {
			return gitexec.CommandContext(ctx, "-C", repo, "ls-tree", "-r", "--name-only", "-z", commit).Output()
		})
		if err != nil {
			return "", fmt.Errorf("read effective comparison attributes for %s..%s in %s", from, to, repo)
		}
		for path := range bytes.SplitSeq(output, []byte{0}) {
			if len(path) != 0 {
				paths[string(path)] = true
			}
		}
	}
	ordered := make([]string, 0, len(paths))
	for path := range paths {
		ordered = append(ordered, path)
	}
	sort.Strings(ordered)
	if len(ordered) == 0 {
		return "", nil
	}
	return strings.Join(ordered, "\x00") + "\x00", nil
}

// ComparisonIdentity describes the native committed comparison's effective
// inputs independently of cache/worktree placement. The tree cache's file-state
// digest is a stability guard only: it contains Git directory paths. Hash actual
// effective attributes, configuration, history overrides, version/environment
// instead, so allocating another detached tree does not change this identity.
// This is not a promise of deterministic output across different environments.
func ComparisonIdentity(ctx context.Context, repo, from, to string) (string, error) {
	if memo := committedComparisons(ctx, repo); memo != nil && gitexec.IsObjectName(from) && gitexec.IsObjectName(to) {
		value, err := memo.get(ctx, "identity", from, to, func() ([]byte, error) {
			value, err := nativeComparisonIdentity(ctx, repo, from, to)
			return []byte(value), err
		})
		return string(value), err
	}
	return nativeComparisonIdentity(ctx, repo, from, to)
}

func nativeComparisonIdentity(ctx context.Context, repo, from, to string) (string, error) {
	if !gitexec.IsObjectName(from) || !gitexec.IsObjectName(to) {
		return "", fmt.Errorf("comparison identity requires full commit OIDs")
	}
	before, ok := gitexec.FreshComparisonDigest(ctx, repo)
	if !ok {
		return "", fmt.Errorf("cannot capture native comparison configuration in %s", repo)
	}
	attributes, err := comparisonAttributes(ctx, repo, from, to, before)
	if err != nil {
		return "", err
	}
	run := func(args ...string) ([]byte, error) {
		return gitexec.CommandContext(ctx, append([]string{"-C", repo}, args...)...).Output()
	}
	config, err := gitexec.CommandContext(ctx, "-C", gitexec.SettingsRepository(ctx, repo), "config", "--null", "--list").Output()
	if err != nil {
		return "", err
	}
	version, err := gitexec.CommandContext(ctx, "--version").Output()
	if err != nil {
		return "", err
	}
	replacements, err := run("for-each-ref", "--format=%(refname) %(objectname)", replacementRefBaseFor(ctx, repo))
	if err != nil {
		return "", err
	}
	var history [][]byte
	for _, name := range []string{"shallow", "info/grafts"} {
		file, err := run("rev-parse", "--git-path", name)
		if err != nil {
			return "", err
		}
		filename := strings.TrimSpace(string(file))
		if !filepath.IsAbs(filename) {
			filename = filepath.Join(repo, filename)
		}
		data, err := os.ReadFile(filename)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		history = append(history, data)
	}
	var environment []string
	selectedIndex := gitexec.UsesReadTree(ctx, repo)
	for _, entry := range gitexec.ComparisonEnvironment(ctx, repo) {
		if selectedIndex && strings.HasPrefix(entry, "GIT_INDEX_FILE=") {
			continue
		}
		if strings.HasPrefix(entry, "GIT_") || strings.HasPrefix(entry, "HOME=") || strings.HasPrefix(entry, "XDG_CONFIG_HOME=") || strings.HasPrefix(entry, "USERPROFILE=") {
			environment = append(environment, entry)
		}
	}
	sort.Strings(environment)
	hash := sha256.New()
	inputs := append([][]byte{[]byte("native-comparison/v1"), []byte(from), []byte(to), config, attributes, version, []byte(strings.Join(environment, "\x00")), replacements}, history...)
	for _, input := range inputs {
		hash.Write(input)
		hash.Write([]byte{0})
	}
	if after, ok := gitexec.FreshComparisonDigest(ctx, repo); !ok || before != after {
		return "", fmt.Errorf("native comparison configuration changed during capture")
	}
	return hex.EncodeToString(hash.Sum(nil)), ctx.Err()
}

func replacementRefBase() string {
	if base, ok := os.LookupEnv("GIT_REPLACE_REF_BASE"); ok {
		return base
	}
	return "refs/replace"
}

func replacementRefBaseFor(ctx context.Context, repo string) string {
	for _, entry := range gitexec.ComparisonEnvironment(ctx, repo) {
		if value, ok := strings.CutPrefix(entry, "GIT_REPLACE_REF_BASE="); ok {
			return value
		}
	}
	return "refs/replace"
}
