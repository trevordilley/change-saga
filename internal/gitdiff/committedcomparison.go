package gitdiff

import (
	"bytes"
	"context"
	"sync"

	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/prepdiag"
)

// Only sealed committed publication views can retain complete comparison
// answers. Live views still observe effective settings/attributes on every use.
// Values are small metadata, not source readers, patches, or rendered bodies.
type committedComparisonCapture struct {
	mu     sync.Mutex
	closed bool
	values map[[3]string][]byte
}

func committedComparisons(ctx context.Context, repo string) *committedComparisonCapture {
	if !gitexec.IsCommittedReadTree(ctx, repo) || !gitexec.CommittedPolicyScopeSealed(ctx) {
		return nil
	}
	c, _ := ctx.Value(comparisonPathsContextKey{}).(*comparisonPathsCapture)
	if c == nil {
		return nil
	}
	root, err := gitexec.TopLevel(ctx, repo)
	if err != nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || root != c.root {
		return nil
	}
	return c.facts
}

func (c *committedComparisonCapture) get(ctx context.Context, kind, from, to string, compute func() ([]byte, error)) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := [3]string{kind, from, to}
	if !c.closed {
		if value, ok := c.values[key]; ok {
			prepdiag.Count(ctx, "committed_comparison_"+kind+"_hit", 1)
			return bytes.Clone(value), nil
		}
	}
	prepdiag.Count(ctx, "committed_comparison_"+kind+"_compute", 1)
	value, err := compute()
	if err == nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err == nil && ctx.Err() == nil && !c.closed && len(c.values) < 4096 && len(value) <= 64<<10 {
		if c.values == nil {
			c.values = map[[3]string][]byte{}
		}
		c.values[key] = bytes.Clone(value)
	}
	return value, err
}

func (c *committedComparisonCapture) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	c.values = nil
}
