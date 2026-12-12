package gitdiff

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/twentyideas/changesaga/internal/gitexec"
)

type comparisonPathsContextKey struct{}

// BeginComparisonPathCapture reuses only the sorted path-union stdin of the
// last exact comparison in an owned selected read tree. Object availability,
// effective attributes, configuration and history are still read normally on
// every comparison. Committed publication additionally retains per-path
// attribute answers from its fixed source view. Once the committed job scope
// is sealed it also retains successful comparison identities/cache keys.
// Ordinary live contexts are unchanged. Close releases the retained path list;
// subsequent calls simply use the ordinary native path.
func BeginComparisonPathCapture(ctx context.Context, root string) (context.Context, func()) {
	if !gitexec.UsesReadTree(ctx, root) {
		return ctx, func() {}
	}
	canonical, err := gitexec.TopLevel(ctx, root)
	if err != nil {
		return ctx, func() {}
	}
	c := &comparisonPathsCapture{root: canonical}
	if gitexec.IsCommittedReadTree(ctx, root) {
		c.attributes = &committedAttributeCapture{}
		c.facts = &committedComparisonCapture{}
	}
	return context.WithValue(ctx, comparisonPathsContextKey{}, c), c.close
}

// A single entry covers adjacent tree-cache key / publication / identity
// questions without retaining a full path list for every historical pin.
const maxCapturedComparisonPaths = 1 << 20

type comparisonPathsCapture struct {
	mu         sync.Mutex
	root       string
	closed     bool
	key        [4]string // fresh configuration/history state, environment, from/to OIDs
	paths      string
	valid      bool
	batchKey   [3]string // fresh history/settings, environment, exact ordered pairs
	batch      *comparisonBatchPaths
	attributes *committedAttributeCapture
	facts      *committedComparisonCapture
}

func (c *comparisonPathsCapture) close() {
	c.mu.Lock()
	c.closed, c.valid, c.paths, c.key = true, false, "", [4]string{}
	c.batch, c.batchKey = nil, [3]string{}
	attributes, facts := c.attributes, c.facts
	c.mu.Unlock()
	// A comparison computation can use path/attribute captures. Release the
	// path lock before joining/clearing its separately owned metadata memo.
	if facts != nil {
		facts.close()
	}
	if attributes != nil {
		attributes.close()
	}
}

func comparisonPathsEnvironment() string {
	// History can change without file edits, e.g. GIT_NO_REPLACE_OBJECTS.
	// Include the complete environment, including PATH choosing Git itself.
	environment := os.Environ()
	sort.Strings(environment)
	// Only the digest is retained; provider credentials or other environment
	// values do not need another long-lived copy in this capture's cache key.
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(environment, "\x00"))))
}

func (c *comparisonPathsCapture) pathsFor(ctx context.Context, repo, from, to, state string) (string, error) {
	// SourceRoot and a resolver's canonical root may be symlink aliases.
	// Only the context's exact paired read tree can share this payload.
	if !gitexec.UsesReadTree(ctx, repo) {
		return comparisonPathUnion(ctx, repo, from, to, state)
	}
	root, err := gitexec.TopLevel(ctx, repo)
	if err != nil || root != c.root {
		return comparisonPathUnion(ctx, repo, from, to, state)
	}
	key := [4]string{state, comparisonPathsEnvironment(), from, to}
	return c.read(ctx, root, key, func() (string, error) {
		paths, err := comparisonPathUnion(ctx, repo, from, to, state)
		if err != nil {
			return "", err
		}
		// Do not install a union built while history/settings changed under its
		// opening key. The enclosing identity/key still checks after attributes.
		after, ok := gitexec.FreshComparisonDigest(ctx, repo)
		if !ok || after != state || comparisonPathsEnvironment() != key[1] {
			return "", fmt.Errorf("native comparison inputs changed during path capture")
		}
		return paths, nil
	})
}

func (c *comparisonPathsCapture) read(ctx context.Context, repo string, key [4]string, compute func() (string, error)) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if c.closed || repo != c.root {
		return compute()
	}
	if c.valid && key == c.key {
		return c.paths, ctx.Err()
	}
	paths, err := compute()
	if err == nil && ctx.Err() == nil && len(paths) <= maxCapturedComparisonPaths {
		c.key, c.paths, c.valid = key, paths, true
	}
	return paths, err
}
