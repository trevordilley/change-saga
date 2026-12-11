package server

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/preparation"
)

// Exercise the real observer/worker handoff with explicit stage rendezvous,
// rather than relying on rendering 64 native units within a short wall clock.
func TestSharedWatchPublicationPolicyLifetimeAndFailedOpeningRecovery(t *testing.T) {
	for _, unresolved := range []bool{false, true} {
		t.Run(fmt.Sprint("unresolved=", unresolved), func(t *testing.T) {
			a, _, _ := watchNarrativeFixture(t)
			selection := watchObserved(t, a)
			ref := "refs/heads/policy-input"
			if !unresolved {
				serverGit(t, a.sourceDir, "update-ref", ref, selection.SourceRevision)
			}
			var latest atomic.Value
			latest.Store(selection)
			var phase atomic.Int32
			phase.Store(1)
			ticks := make(chan time.Time, 3)
			observed := make(chan int32, 4)
			type result struct {
				ref, origin string
				err         error
			}
			results := make(chan result, 3)
			releases := []chan struct{}{make(chan struct{}), make(chan struct{})}
			steps := 3
			if unresolved {
				steps = 2
			}
			calls := 0
			a.sharedWatch = &sharedWatchHooks{ticks: ticks,
				observe: func(context.Context) (sharedWatchSelection, error) {
					n := phase.Load()
					observed <- n
					return sharedWatchSelection{Selection: latest.Load().(SnapshotSelection), Identity: fmt.Sprint(n)}, nil
				},
				prepare: func(ctx context.Context, selected SnapshotSelection) error {
					calls++
					r := result{}
					r.err = ReadPublicationSnapshot(ctx, selected, func(ctx context.Context, snapshot SelectedSnapshot) error {
						b, err := gitexec.CommandContext(ctx, "-C", snapshot.SourceRoot, "rev-parse", ref).Output()
						r.ref = strings.TrimSpace(string(b))
						if err != nil {
							return err
						}
						b, err = gitexec.CommandContext(ctx, "-C", snapshot.SourceRoot, "remote", "get-url", "origin").Output()
						r.origin = strings.TrimSpace(string(b))
						return err
					})
					if r.err == nil {
						gitexec.SealCommittedPolicyScope(ctx)
					}
					results <- r
					if calls < steps {
						select {
						case <-releases[calls-1]:
						case <-ctx.Done():
							return ctx.Err()
						}
						if r.err != nil {
							return r.err
						}
						return errSharedReconcileYield
					}
					return r.err
				},
			}
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() { defer close(done); a.watchSharedCommits(ctx) }()
			defer func() { cancel(); <-done }()
			watchReceive(t, observed)
			first := watchReceive(t, results)
			if (first.err != nil) != unresolved {
				t.Fatalf("unexpected initial opening: %+v", first)
			}
			moved := strings.TrimSpace(serverGit(t, a.sourceDir, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "New job source"))
			wanted := moved
			if unresolved {
				wanted = selection.SourceRevision
			}
			serverGit(t, a.sourceDir, "update-ref", ref, wanted)
			if !unresolved {
				serverGit(t, a.sourceDir, "remote", "set-url", "origin", "https://example.test/next-job.git")
			}
			phase.Store(2)
			ticks <- time.Now()
			watchReceive(t, observed)
			close(releases[0])
			second := watchReceive(t, results)
			if second.err != nil {
				t.Fatal(second.err)
			}
			if unresolved {
				if second.ref != wanted {
					t.Fatal("retry kept the missing opening", second)
				}
				return
			}
			if second.ref != first.ref || second.origin != first.origin {
				t.Fatal("bounded pass reopened inputs", first, second)
			}
			selection.SagaRevision, selection.SourceRevision = moved, moved
			latest.Store(selection)
			phase.Store(3)
			ticks <- time.Now()
			watchReceive(t, observed)
			close(releases[1])
			third := watchReceive(t, results)
			if third.err != nil || third.ref != moved || third.origin != "https://example.test/next-job.git" {
				t.Fatal("new commit reused the earlier job opening", third)
			}
		})
	}
}

func TestSharedWatchPublicationSettledGraphStaysIdle(t *testing.T) {
	for _, pending := range []bool{false, true} {
		t.Run(fmt.Sprint("pending=", pending), func(t *testing.T) {
			ticks := make(chan time.Time)
			observed := make(chan struct{}, 4)
			prepared := make(chan struct{}, 4)
			clockRead := make(chan struct{}, 8)
			var clock atomic.Int64
			clock.Store(time.Now().Unix())
			a := &app{shared: fragmentcache.SharedOptions{UploadBucket: "test"}}
			a.sharedWatch = &sharedWatchHooks{ticks: ticks,
				now: func() time.Time { clockRead <- struct{}{}; return time.Unix(clock.Load(), 0) },
				observe: func(context.Context) (sharedWatchSelection, error) {
					observed <- struct{}{}
					return sharedWatchSelection{Identity: "same"}, nil
				},
				prepare: func(context.Context, SnapshotSelection) error {
					key := fragmentcache.ContextKey("context:v1:sha256:" + strings.Repeat("a", 64))
					g, err := preparation.New(key, preparation.Limits{})
					if err != nil {
						return err
					}
					if pending {
						if err := g.Add("pending"); err != nil {
							return err
						}
					}
					a.sharedReconcile.begin(key)
					a.sharedReconcile.frontier = &nativeFrontier{graph: g, enumerated: true}
					prepared <- struct{}{}
					return nil
				},
			}
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() { defer close(done); a.watchSharedCommits(ctx) }()
			defer func() { cancel(); <-done }()
			watchReceive(t, observed)
			watchReceive(t, prepared)
			watchReceive(t, clockRead)
			clock.Add(3600)
			ticks <- time.Now()
			// An unbuffered second tick is a barrier after the first observation.
			ticks <- time.Now()
			if got := len(clockRead) > 0; got != pending {
				t.Fatalf("completed graph replayed or pending work stranded: clock_checked=%v pending=%v", got, pending)
			}
		})
	}
}
