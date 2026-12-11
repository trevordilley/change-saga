package gitdiff

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/gitexec"
)

var errComparisonBatchTooLarge = errors.New("comparison path batch exceeds bound")

// This is a plan over committed trees, not a validation result. Git still
// checks availability, attributes, settings and history on every use. Keeping
// the split ranges and sorted union avoids rebuilding them for each fragment.
type comparisonBatchPaths struct {
	paths map[ComparisonPair][]string
	all   map[string]bool
	stdin string
	size  int
}

const maxCapturedComparisonBatchPaths = 64 << 20

func comparisonBatchPathsFor(ctx context.Context, repo string, pairs []ComparisonPair, state string) (*comparisonBatchPaths, error) {
	compute := func() (*comparisonBatchPaths, error) { return buildComparisonBatchPaths(ctx, repo, pairs, state) }
	c, ok := ctx.Value(comparisonPathsContextKey{}).(*comparisonPathsCapture)
	if !ok || !gitexec.UsesReadTree(ctx, repo) {
		return compute()
	}
	root, err := gitexec.TopLevel(ctx, repo)
	if err != nil || root != c.root {
		return compute()
	}
	hash := sha256.New()
	for _, pair := range pairs {
		_, _ = hash.Write([]byte(pair.From + "\x00" + pair.To + "\x00"))
	}
	key := [3]string{state, comparisonPathsEnvironment(), fmt.Sprintf("%x", hash.Sum(nil))}
	return c.readBatch(ctx, key, func() (*comparisonBatchPaths, error) {
		plan, err := compute()
		if err != nil {
			return nil, err
		}
		if after, ok := gitexec.FreshComparisonDigest(ctx, repo); !ok || after != state || comparisonPathsEnvironment() != key[1] {
			return nil, fmt.Errorf("native comparison inputs changed during path capture")
		}
		return plan, nil
	})
}

func (c *comparisonPathsCapture) readBatch(ctx context.Context, key [3]string, compute func() (*comparisonBatchPaths, error)) (*comparisonBatchPaths, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.closed {
		return compute()
	}
	if c.batch != nil && c.batchKey == key {
		return c.batch, nil
	}
	plan, err := compute()
	if err == nil && ctx.Err() == nil && plan.size <= maxCapturedComparisonBatchPaths {
		c.batchKey, c.batch = key, plan
	}
	return plan, err
}

func buildComparisonBatchPaths(ctx context.Context, repo string, pairs []ComparisonPair, state string) (*comparisonBatchPaths, error) {
	plan := &comparisonBatchPaths{paths: map[ComparisonPair][]string{}, all: map[string]bool{}}
	for _, pair := range pairs {
		if _, ok := plan.paths[pair]; ok {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		list, err := comparisonPathUnion(ctx, repo, pair.From, pair.To, state)
		if err != nil {
			return nil, err
		}
		parts := strings.Split(strings.TrimSuffix(list, "\x00"), "\x00")
		if list == "" {
			parts = nil
		}
		// Bound both the strings and retained slice/map overhead, including
		// short paths. Large batches keep their ordinary uncached behavior.
		plan.size += len(list) + 16*len(parts) + 128
		if plan.size > 64<<20 {
			return nil, errComparisonBatchTooLarge
		}
		plan.paths[pair] = parts
		for _, path := range parts {
			if !plan.all[path] {
				plan.size += len(path) + 64
				plan.all[path] = true
			}
		}
	}
	ordered := make([]string, 0, len(plan.all))
	for path := range plan.all {
		ordered = append(ordered, path)
	}
	sort.Strings(ordered)
	if len(ordered) > 0 {
		plan.stdin = strings.Join(ordered, "\x00") + "\x00"
	}
	plan.size += len(plan.stdin)
	return plan, nil
}
