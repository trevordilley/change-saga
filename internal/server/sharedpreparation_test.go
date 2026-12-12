package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/prepdiag"
)

func TestSharedPreparationRetainsOwnersAcrossBoundedPasses(t *testing.T) {
	root, repo := technicalFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	commitServerDocumentation(t, root)
	selection := technicalPreparedSelection(root)
	type nativeResult struct {
		Context    fragmentcache.ContextKey
		Descriptor fragmentcache.Descriptor
	}
	run := func(retain bool) (map[string]nativeResult, map[string]int64) {
		t.Helper()
		t.Setenv(fragmentcache.DirEnv, t.TempDir())
		a := &app{root: root, sourceDir: repo, shared: fragmentcache.SharedOptions{UploadBucket: "test-bucket"}}
		remote := newWatchS3()
		results := map[string]nativeResult{}
		a.sharedWatch = &sharedWatchHooks{publish: func(ctx context.Context, c fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
			if err := remote.publish(a.shared)(ctx, c, d, b); err != nil {
				return err
			}
			key, _ := c.Key()
			results[d.Surface.Target+" "+d.Surface.Representation+" "+string(d.Input)] = nativeResult{key, d}
			return nil
		}}
		trace := prepdiag.New(filepath.Join(t.TempDir(), "trace"))
		ctx := context.WithValue(prepdiag.With(t.Context(), trace), sharedReconcileContextKey{}, &a.sharedReconcile)
		ctx = context.WithValue(ctx, sharedNativeCaptureHooksKey{}, &sharedNativeCaptureHooks{technical: func(ctx context.Context, selected SelectedSnapshot, n *technicalNewness) (*TechnicalPageDataset, error) {
			prepdiag.Count(ctx, "test_technical_owner_capture", 1)
			return CaptureSelectedTechnicalPages(ctx, selected, n)
		}})
		pass := func(s *sharedPreparationSession) error {
			a.sharedReconcile.start()
			err := s.prepare()
			a.sharedReconcile.finish(err)
			if !errors.Is(err, errSharedReconcileYield) {
				return fmt.Errorf("fixture did not reach a bounded yield: %w", err)
			}
			if attempts := a.sharedReconcile.attemptCount(); attempts != sharedReconcileUnits {
				return fmt.Errorf("changed pass bound: %d", attempts)
			}
			return nil
		}
		var err error
		started := time.Now()
		if retain {
			err = a.withSharedPreparation(ctx, selection, func(s *sharedPreparationSession) error {
				for range 3 {
					if err := pass(s); err != nil {
						return err
					}
				}
				return nil
			})
		} else {
			for range 3 {
				if err = a.withSharedPreparation(ctx, selection, pass); err != nil {
					break
				}
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("retained=%v three-pass elapsed=%s", retain, time.Since(started))
		return results, trace.Progress().Counts
	}
	before, oldCounts := run(false)
	after, newCounts := run(true)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("publication changed: reopened=%d retained=%d", len(before), len(after))
	}
	if len(after) < sharedReconcileUnits*2 {
		t.Fatal("did not advance to new work", len(after))
	}
	if oldCounts["preparation_session_open"] != 3 || newCounts["preparation_session_open"] != 1 || newCounts["preparation_pass"] != 3 {
		t.Fatal("session lifetime changed", oldCounts, newCounts)
	}
	if oldCounts["test_technical_owner_capture"] != 3 || newCounts["test_technical_owner_capture"] != 1 {
		t.Fatal("technical owner still recaptured", oldCounts, newCounts)
	}
	// Every shell asset competes with the actual technical asset owner. That owner
	// consumes inventory exactly once in the retained callback, versus each reopen.
	if oldCounts["input_load_inventory"] != 3 || newCounts["input_load_inventory"] != 1 {
		t.Fatal("native inventory still reacquired", oldCounts, newCounts)
	}
	encoded, _ := json.Marshal(after)
	t.Logf("exact native results=%d; sessions %d -> %d; inventory loads %d -> %d; descriptor-set=%s", len(after), oldCounts["preparation_session_open"], newCounts["preparation_session_open"], oldCounts["input_load_inventory"], newCounts["input_load_inventory"], fragmentcache.DigestOutput(encoded))
}

func TestSharedPreparationFailedCaptureReopensAndClosesReaders(t *testing.T) {
	root, repo := technicalFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	commitServerDocumentation(t, root)
	t.Setenv(fragmentcache.DirEnv, t.TempDir())
	a := &app{root: root, sourceDir: repo, shared: fragmentcache.SharedOptions{UploadBucket: "test-bucket"}}
	selection := technicalPreparedSelection(root)
	calls := 0
	hooks := &sharedNativeCaptureHooks{technical: func(ctx context.Context, s SelectedSnapshot, n *technicalNewness) (*TechnicalPageDataset, error) {
		calls++
		if calls == 1 {
			return nil, ErrSurfaceNotCompleted
		}
		return CaptureSelectedTechnicalPages(ctx, s, n)
	}}
	ctx := context.WithValue(t.Context(), sharedNativeCaptureHooksKey{}, hooks)
	for attempt := range 2 {
		var escaped *sharedPreparationSession
		var borrowed string
		err := a.withSharedPreparation(ctx, selection, func(s *sharedPreparationSession) error {
			escaped = s
			borrowed = s.selected.SourceRoot
			n := s.catalog.(*selectedNativeCatalog)
			if err := n.initializeNative(); err != nil {
				return err
			}
			err := n.acquireAssetExpectations(s.ctx)
			if attempt == 0 {
				if !errors.Is(err, ErrSurfaceNotCompleted) || !s.failedCapture.Load() {
					return fmt.Errorf("failed capture was retained as reusable: %v", err)
				}
				if err := s.prepare(); err == nil {
					return fmt.Errorf("failed capture reused")
				}
				return nil
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if escaped.open || escaped.catalog != nil || escaped.ctx != nil {
			t.Fatal("closed session retained borrowed readers")
		}
		if err := escaped.prepare(); err == nil {
			t.Fatal("closed session prepared")
		}
		if _, err := os.Stat(borrowed); !os.IsNotExist(err) {
			t.Fatal("source tree survived callback", err)
		}
	}
	if calls != 2 {
		t.Fatal("failed native owner was not retried", calls)
	}
}

func TestSharedPreparationCancellationStopsRetainedWork(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	selection := watchObserved(t, a)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := a.withSharedPreparation(ctx, selection, func(s *sharedPreparationSession) error {
		cancel()
		if err := s.prepare(); !errors.Is(err, context.Canceled) {
			return fmt.Errorf("retained work ignored cancellation: %v", err)
		}
		return nil
	})
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSharedPreparationBackgroundYieldsToNextSelection(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	a.sharedWatch = &sharedWatchHooks{publish: newWatchS3().publish(a.shared)}
	r := &a.sharedReconcile
	r.sameSelection = func() bool { return false }
	trace := prepdiag.New(filepath.Join(t.TempDir(), "trace"))
	ctx := context.WithValue(prepdiag.With(t.Context(), trace), sharedReconcileContextKey{}, r)
	err := a.prepareSharedJob(ctx, watchObserved(t, a))
	if !errors.Is(err, errSharedReconcileYield) || r.attemptCount() != sharedReconcileUnits || trace.Progress().Counts["preparation_pass"] != 1 {
		t.Fatal("new commit waited beyond chunk boundary", err, trace.Progress())
	}
}

func TestSharedPreparationBackgroundRetainsOwnersAcrossChunks(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	a.sharedWatch = &sharedWatchHooks{publish: newWatchS3().publish(a.shared)}
	trace := prepdiag.New(filepath.Join(t.TempDir(), "trace"))
	ctx := context.WithValue(prepdiag.With(t.Context(), trace), sharedReconcileContextKey{}, &a.sharedReconcile)
	if err := a.prepareSharedJob(ctx, watchObserved(t, a)); err != nil {
		t.Fatal(err)
	}
	counts := trace.Progress().Counts
	if counts["preparation_pass"] < 2 || counts["preparation_session_open"] != 1 || counts["input_load_inventory"] != 1 {
		t.Fatal("background job reacquired between chunks", counts)
	}
}

func TestSyncRetainsOneSessionAcrossPasses(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	report, err := Sync(t.Context(), SyncOptions{SagaRoot: a.root, Repository: a.sourceDir, Commit: "HEAD", RepositoryID: "example.test/retained", Output: t.TempDir(), Duration: 90 * time.Second, MaxPasses: 3}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	var diagnostic struct {
		Counts map[string]int64 `json:"counts"`
	}
	if err := json.Unmarshal(report.Diagnostics, &diagnostic); err != nil {
		t.Fatal(err)
	}
	if report.Passes != 3 || diagnostic.Counts["preparation_session_open"] != 1 || diagnostic.Counts["preparation_pass"] != 3 {
		t.Fatal("finite sync rebuilt owners", report.Passes, diagnostic.Counts)
	}
}
