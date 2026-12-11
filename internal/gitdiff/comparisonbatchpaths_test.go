package gitdiff

import (
	"context"
	"errors"
	"testing"
)

func TestComparisonBatchPlanScopeBoundsAndFailure(t *testing.T) {
	c := &comparisonPathsCapture{}
	key := [3]string{"history", "environment", "ranges"}
	builds := 0
	compute := func() (*comparisonBatchPaths, error) {
		builds++
		return &comparisonBatchPaths{size: 1024}, nil
	}
	for range 3 {
		if _, err := c.readBatch(t.Context(), key, compute); err != nil {
			t.Fatal(err)
		}
	}
	if builds != 1 {
		t.Fatalf("same immutable plan built %d times", builds)
	}
	for i := range key {
		changed := key
		changed[i] += "changed"
		if _, err := c.readBatch(t.Context(), changed, compute); err != nil {
			t.Fatal(err)
		}
	}
	if builds != 4 {
		t.Fatal("changed history/environment/range set reused a plan")
	}
	c.close()
	if _, err := c.readBatch(t.Context(), key, compute); err != nil || c.batch != nil {
		t.Fatal("closed capture retained a plan")
	}
	c = &comparisonPathsCapture{}
	for range 2 {
		if _, err := c.readBatch(t.Context(), key, func() (*comparisonBatchPaths, error) { return nil, errors.New("failed") }); err == nil {
			t.Fatal("failed capture became a plan")
		}
	}
	if c.batch != nil {
		t.Fatal("failed capture retained a plan")
	}
	if _, err := c.readBatch(t.Context(), key, func() (*comparisonBatchPaths, error) {
		return &comparisonBatchPaths{size: maxCapturedComparisonBatchPaths + 1}, nil
	}); err != nil || c.batch != nil {
		t.Fatal("oversized plan retained")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.readBatch(ctx, key, compute); !errors.Is(err, context.Canceled) || builds != 5 {
		t.Fatal("canceled capture ran work")
	}
}
