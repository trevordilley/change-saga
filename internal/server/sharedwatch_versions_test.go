package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
)

// A conservative signal that has been proved equivalent covers the queued
// version too; it must not cause another initial capture after this pass.
func TestSharedWatchValidatedVersionDoesNotRecaptureQueuedWork(t *testing.T) {
	ticks := make(chan time.Time, 4)
	observed := make(chan struct{}, 4)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	done := make(chan struct{})
	var revision, calls atomic.Int32
	revision.Store(1)
	a := &app{shared: fragmentcache.SharedOptions{UploadBucket: "test"}}
	a.sharedWatch = &sharedWatchHooks{ticks: ticks, observe: func(context.Context) (sharedWatchSelection, error) {
		n := revision.Load()
		observed <- struct{}{}
		return sharedWatchSelection{Selection: SnapshotSelection{SagaRevision: "same"}, Identity: fmt.Sprint(n), Observation: fmt.Sprint(n)}, nil
	}, prepare: func(context.Context, SnapshotSelection) error {
		if calls.Add(1) != 1 {
			return fmt.Errorf("redundant queued capture")
		}
		started <- struct{}{}
		<-release
		r := &a.sharedReconcile
		if r.current() || !r.sameSelection() || r.acceptObservation("wrong") || !r.acceptObservation("2") || !r.current() {
			return fmt.Errorf("exact version validation failed")
		}
		return nil
	}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() { defer close(done); a.watchSharedCommits(ctx) }()
	watchReceive(t, started)
	watchReceive(t, observed)
	revision.Store(2)
	for i := 0; i < 2; i++ {
		ticks <- time.Now()
		watchReceive(t, observed)
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s := a.sharedStatus()
		if s.Stage == "entries-ready" {
			break
		}
		time.Sleep(time.Millisecond)
	}
	// Give the worker its already queued version; verification is still a minute away.
	time.Sleep(20 * time.Millisecond)
	cancel()
	watchReceive(t, done)
	if calls.Load() != 1 || a.sharedStatus().Stage != "entries-ready" {
		t.Fatalf("replayed validated acquisition: calls=%d status=%+v", calls.Load(), a.sharedStatus())
	}
}

// Once selected, a committed job finishes its bounded work without repeatedly
// comparing the live checkout/ref/settings state. A changed selection queues
// the next job; it does not invalidate content from the earlier commit.
func TestSharedWatchCommittedJobContinuesAfterLiveInputsChange(t *testing.T) {
	for _, change := range []string{"unused-ref", "source", "config", "attributes", "review-range"} {
		t.Run(change, func(t *testing.T) {
			var a *app
			if change == "review-range" {
				f := newServerReviewFixture(t)
				serverGit(t, f.repo, "checkout", "--detach", f.head)
				t.Setenv(fragmentcache.DirEnv, t.TempDir())
				a = &app{root: f.root, sourceDir: f.repo, rng: gitdiff.Range{Head: f.head}, shared: fragmentcache.SharedOptions{UploadBucket: "test-bucket"}}
			} else {
				a, _, _ = watchNarrativeFixture(t)
			}
			repo := a.sourceDir
			head := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
			attrs := filepath.Join(t.TempDir(), "attributes")
			writeServerFile(t, attrs, "* diff\n")
			if change == "attributes" {
				serverGit(t, repo, "config", "core.attributesFile", attrs)
			}
			if change == "source" {
				serverGit(t, repo, "update-ref", "refs/heads/selected-source", head)
				a.rng = gitdiff.Range{Head: "selected-source"}
			}
			remote := newWatchS3()
			var publications int
			ticks := make(chan time.Time, 4)
			observed := make(chan struct{}, 4)
			observe := a.sharedCommitObserver()
			path := filepath.Join(t.TempDir(), "pass")
			t.Setenv("CHANGE_SAGA_PREP_DIAGNOSTIC", path)
			a.sharedWatch = &sharedWatchHooks{ticks: ticks, observe: func(ctx context.Context) (sharedWatchSelection, error) {
				s, err := observe(ctx)
				observed <- struct{}{}
				return s, err
			}, publish: func(ctx context.Context, c fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
				if c.Source == nil || c.Source.Snapshot.Commit != head {
					return fmt.Errorf("old job switched source commits")
				}
				publications++
				return remote.publish(a.shared)(ctx, c, d, b)
			}, selectionReady: func(ctx context.Context, _ CapturedViewContext) error {
				switch change {
				case "unused-ref":
					serverGit(t, repo, "update-ref", "refs/devswarm/unused", head)
				case "source":
					next := strings.TrimSpace(serverGit(t, repo, "commit-tree", head+"^{tree}", "-p", head, "-m", "Source moved"))
					serverGit(t, repo, "update-ref", "refs/heads/selected-source", next)
				case "review-range":
					next := strings.TrimSpace(serverGit(t, repo, "commit-tree", head+"^{tree}", "-p", head, "-m", "Followed review moved"))
					serverGit(t, repo, "update-ref", "refs/heads/feature/pg", next)
				case "config":
					serverGit(t, repo, "config", "diff.algorithm", "patience")
				case "attributes":
					writeServerFile(t, attrs, "* -diff\n")
				}
				<-observed
				for i := 0; i < 2; i++ {
					ticks <- time.Now()
					select {
					case <-observed:
					case <-ctx.Done():
						return ctx.Err()
					}
				}
				return nil
			}}
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			a.watchSharedCommits(ctx)
			if ctx.Err() != nil {
				t.Fatal("watch did not join", ctx.Err())
			}
			b, err := os.ReadFile(path + ".complete.json")
			if err != nil {
				t.Fatal(err)
			}
			var report struct {
				Counts map[string]int
				Ledger struct {
					Attempted int
					Context   string
				}
				Metrics map[string]struct{ Calls int }
			}
			if err = json.Unmarshal(b, &report); err != nil {
				t.Fatal(err)
			}
			if publications == 0 || report.Counts["due"] == 0 || len(remote.objects) == 0 {
				t.Fatalf("live %s change discarded committed work: publications=%d counts=%v", change, publications, report.Counts)
			}
			if report.Metrics["native_facts"].Calls != 1 {
				t.Fatalf("repeated native capture for an immutable job: %v", report.Metrics)
			}
			if report.Metrics["input_validation"].Calls != 0 {
				t.Fatalf("revalidated fixed source inputs: %v", report.Metrics)
			}
		})
	}
}

// A completed notification is not a completed commit: a bounded preparation
// pass must run again even when the selected observation remains unchanged.
func TestSharedWatchSameGenerationResumesAfterBoundedYield(t *testing.T) {
	for _, failure := range []struct {
		name string
		err  error
	}{
		{"unit-bound", errSharedReconcileYield},
		{"time-bound", errSharedReconcilePassBudget},
		{"pending", fmt.Errorf("pending native delivery")},
	} {
		t.Run(failure.name, func(t *testing.T) {
			ticks := make(chan time.Time, 4)
			calls := make(chan int, 4)
			clockRead := make(chan struct{}, 16)
			var clock atomic.Int64
			clock.Store(time.Now().Unix())
			a := &app{shared: fragmentcache.SharedOptions{UploadBucket: "test"}}
			count := 0
			a.sharedWatch = &sharedWatchHooks{
				ticks: ticks, now: func() time.Time { clockRead <- struct{}{}; return time.Unix(clock.Load(), 0) },
				observe: func(context.Context) (sharedWatchSelection, error) {
					return sharedWatchSelection{Selection: SnapshotSelection{SagaRevision: "same"}, Identity: "same", Observation: "same"}, nil
				},
				prepare: func(context.Context, SnapshotSelection) error { count++; calls <- count; return failure.err },
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan struct{})
			go func() { defer close(done); a.watchSharedCommits(ctx) }()
			for turn := 1; turn <= 3; turn++ {
				select {
				case got := <-calls:
					if got != turn {
						t.Fatalf("pass=%d want %d", got, turn)
					}
				case <-time.After(2 * time.Second):
					t.Fatal("unchanged observation stranded retained work")
				}
				watchReceive(t, clockRead) // Completion schedules the next retry.
				if turn < 3 {
					clock.Add(int64((10 * time.Minute) / time.Second))
					ticks <- time.Now()
					watchReceive(t, clockRead) // Observer checks the scheduled retry time.
				}
			}
			cancel()
			watchReceive(t, done)
		})
	}
}
