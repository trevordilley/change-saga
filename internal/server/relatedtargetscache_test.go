package server

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/prepdiag"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
)

func TestRelatedTargetsCachePersistsIndependentRangesAcrossBuilds(t *testing.T) {
	root := t.TempDir()
	c := &relatedTargetsCache{root: root, namespace: "same-native-policy"}
	var calls atomic.Int32
	load := func() ([]string, error) { calls.Add(1); return []string{"target"}, nil }
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if _, err := c.compute(t.Context(), "range-a", load); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	// A fresh acquisition and a different Saga commit can reuse this exact range.
	next := &relatedTargetsCache{root: root, namespace: c.namespace}
	v, err := next.compute(t.Context(), "range-a", load)
	if err != nil || len(v) != 1 || calls.Load() != 1 {
		t.Fatal(v, err, calls.Load())
	}
	v[0] = "mutated"
	v, _ = next.compute(t.Context(), "range-a", load)
	if v[0] != "target" {
		t.Fatal("caller mutated cached targets")
	}
	_, _ = next.compute(t.Context(), "range-b", load)
	if calls.Load() != 2 {
		t.Fatal("changed range did not rebuild")
	}
	other := &relatedTargetsCache{root: root, namespace: "different-render-policy"}
	_, _ = other.compute(t.Context(), "range-a", load)
	if calls.Load() != 3 {
		t.Fatal("different renderer reused result")
	}
}
func TestRelatedTargetsCacheRejectsCanceledFailedAndCorruptResults(t *testing.T) {
	root := t.TempDir()
	c := &relatedTargetsCache{root: root, namespace: "test"}
	ctx, cancel := context.WithCancel(t.Context())
	_, err := c.compute(ctx, "a", func() ([]string, error) { cancel(); return []string{"incomplete"}, nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatal("canceled result accepted", err)
	}
	if _, err := os.Stat(c.path("a")); !os.IsNotExist(err) {
		t.Fatal("canceled result persisted", err)
	}
	v, err := c.compute(t.Context(), "a", func() ([]string, error) { return []string{"complete"}, nil })
	if err != nil || v[0] != "complete" {
		t.Fatal("canceled in-flight result poisoned retry", v, err)
	}
	if err := os.WriteFile(c.path("a"), []byte(`{"Checksum":"wrong","Data":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	fresh := &relatedTargetsCache{root: root, namespace: "test"}
	v, err = fresh.compute(t.Context(), "a", func() ([]string, error) { return []string{"repaired"}, nil })
	if err != nil || v[0] != "repaired" {
		t.Fatal("corrupt record did not regenerate", v, err)
	}
	if matches, _ := filepath.Glob(filepath.Join(root, ".change-saga-cache-*")); len(matches) != 0 {
		t.Fatal("temporary writes leaked", matches)
	}
}

func TestRelatedTargetsNativeAcquisitionReusesAfterProseCommit(t *testing.T) {
	f := newServerReviewFixture(t)
	documentTheFixture(t, f)
	writeServerFile(t, filepath.Join(f.repo, ".gitattributes"), "*.go diff\n")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Committed diff attributes")
	// Prose commits must not move the feature/pg review head under test.
	serverGit(t, f.repo, "checkout", "--detach", "HEAD")
	t.Setenv(fragmentcache.DirEnv, t.TempDir())
	a := &app{root: f.root, sourceDir: f.repo}
	var expected map[string][]relatedReviewView
	for pass := 0; pass < 2; pass++ {
		if pass == 1 {
			p := filepath.Join(serverFeatureDir(f.root), applayout.DesignDir, "queue-design.chapter", "enqueue-design.fragment", "content.md")
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			writeServerFile(t, p, string(data)+"\nProse-only update.\n")
			serverGit(t, f.repo, "add", ".")
			serverGit(t, f.repo, "commit", "-qm", "Change prose without changing code references")
		}
		path := filepath.Join(t.TempDir(), "trace")
		t.Setenv("CHANGE_SAGA_PREP_DIAGNOSTIC", path)
		trace := prepdiag.NewFromEnv()
		ctx := prepdiag.With(t.Context(), trace)
		err := readResolvedPublicationSnapshot(ctx, watchObserved(t, a), func(ctx context.Context, s SelectedSnapshot) error {
			cache, err := fragmentcache.Default(s.View.Owner)
			if err != nil {
				return err
			}
			ctx = context.WithValue(ctx, nativeAcquisitionCacheKey{}, cache)
			facts, err := captureSelectedNativeFacts(ctx, s)
			if err != nil {
				return err
			}
			if pass == 0 {
				expected = facts.RelatedReviews.byRecord
			} else if !reflect.DeepEqual(expected, facts.RelatedReviews.byRecord) {
				t.Fatal("cached intersections changed native results")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		trace.Write("complete")
		data, err := os.ReadFile(path + ".complete.json")
		if err != nil {
			t.Fatal(err)
		}
		var result struct {
			Counts map[string]int `json:"counts"`
		}
		if err = json.Unmarshal(data, &result); err != nil {
			t.Fatal(err)
		}
		if pass == 0 && result.Counts["related_range_compute"] == 0 {
			t.Fatal("did not exercise real range computation", result.Counts)
		}
		if pass == 1 && (result.Counts["related_range_hit"] == 0 || result.Counts["related_range_compute"] != 0) {
			t.Fatal("prose commit recomputed unchanged native ranges", result.Counts)
		}
	}
}
