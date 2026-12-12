package gitdiff

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/prepdiag"
)

func TestCommittedComparisonCaptureKeepsNativeIdentityAndKeys(t *testing.T) {
	repo, base, head := treeCacheFixture(t)
	trace := prepdiag.New(filepath.Join(t.TempDir(), "profile"))
	ctx, closePolicy := gitexec.BeginCommittedPolicyScope(prepdiag.With(t.Context(), trace))
	defer closePolicy()
	root := filepath.Join(t.TempDir(), "source")
	ctx, end, err := gitexec.BeginCommittedReadTree(ctx, repo, root, head)
	if err != nil {
		t.Fatal(err)
	}
	defer end()
	unsealed, closeUnsealed := BeginComparisonPathCapture(ctx, root)
	if committedComparisons(unsealed, root) != nil {
		t.Fatal("unsealed policy acquired comparison memo")
	}
	closeUnsealed()
	gitexec.SealCommittedPolicyScope(ctx)
	want, err := nativeComparisonIdentity(ctx, root, base, head)
	if err != nil {
		t.Fatal(err)
	}
	wantKey, ok := nativeTreeChangesKey(ctx, root, base, head)
	if !ok {
		t.Fatal("missing native tree key")
	}
	owned, closeCapture := BeginComparisonPathCapture(ctx, root)
	for range 3 {
		got, err := ComparisonIdentity(owned, root, base, head)
		if err != nil || got != want {
			t.Fatal("changed comparison identity", got, want, err)
		}
		gotKey, ok := treeChangesKey(owned, root, base, head)
		if !ok || gotKey != wantKey {
			t.Fatal("changed comparison key", gotKey, wantKey)
		}
	}
	counts := trace.Progress().Counts
	for _, kind := range []string{"identity", "tree-key"} {
		if counts["committed_comparison_"+kind+"_compute"] != 1 || counts["committed_comparison_"+kind+"_hit"] != 2 {
			t.Fatal("repeated frozen comparison", counts)
		}
	}
	missing := strings.Repeat("a", 40)
	for range 2 {
		if _, err := ComparisonIdentity(owned, root, missing, head); err == nil {
			t.Fatal("missing commit became valid")
		}
	}
	closeCapture()
	if committedComparisons(owned, root) != nil {
		t.Fatal("closed capture retained answers")
	}
	if got, err := ComparisonIdentity(owned, root, base, head); err != nil || got != want {
		t.Fatal("closed capture changed native fallback", got, err)
	}
	if committedComparisons(ctx, repo) != nil {
		t.Fatal("unpaired root acquired comparison capture")
	}
}

func TestCommittedComparisonCaptureDoesNotRetainFailuresOrCancellation(t *testing.T) {
	c := &committedComparisonCapture{}
	calls := 0
	for range 2 {
		_, err := c.get(t.Context(), "identity", "a", "b", func() ([]byte, error) { calls++; return nil, errors.New("unavailable") })
		if err == nil {
			t.Fatal("failure became successful")
		}
	}
	if calls != 2 || len(c.values) != 0 {
		t.Fatal("failure retained")
	}
	ctx, cancel := context.WithCancel(t.Context())
	_, err := c.get(ctx, "identity", "a", "b", func() ([]byte, error) { cancel(); return []byte("value"), nil })
	if !errors.Is(err, context.Canceled) || len(c.values) != 0 {
		t.Fatal("cancellation retained", err)
	}
	b, err := c.get(t.Context(), "identity", "a", "b", func() ([]byte, error) { return []byte("value"), nil })
	if err != nil {
		t.Fatal(err)
	}
	b[0] = 'X'
	again, err := c.get(t.Context(), "identity", "a", "b", func() ([]byte, error) { t.Fatal("cache miss"); return nil, nil })
	if err != nil || string(again) != "value" {
		t.Fatal("returned bytes mutated cache", again, err)
	}
	c.close()
	if c.values != nil {
		t.Fatal("close retained comparison data")
	}
}
