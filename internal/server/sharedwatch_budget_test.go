package server

import (
	"context"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func TestSharedWatchPassBudgetKeepsParentDeadlineAndImmediateStop(t *testing.T) {
	for _, parentBudget := range []time.Duration{time.Hour, time.Minute} {
		t.Run(parentBudget.String(), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), parentBudget)
			defer cancel()
			started := make(chan time.Duration, 1)
			stopped := make(chan struct{})
			a := &app{shared: fragmentcache.SharedOptions{UploadBucket: "test-bucket"}, sharedWatch: &sharedWatchHooks{
				ticks: make(chan time.Time),
				observe: func(ctx context.Context) (sharedWatchSelection, error) {
					return sharedWatchSelection{Identity: "one committed selection"}, ctx.Err()
				},
				prepare: func(ctx context.Context, _ SnapshotSelection) error {
					deadline, ok := ctx.Deadline()
					if !ok {
						started <- 0
					} else {
						started <- time.Until(deadline)
					}
					<-ctx.Done()
					return ctx.Err()
				},
			}}
			go func() { defer close(stopped); a.watchSharedCommits(ctx) }()
			remaining := watchReceive(t, started)
			if parentBudget == time.Hour && (remaining <= 2*time.Minute || remaining > 10*time.Minute) {
				t.Error("real selected acquisition retained the too-short old budget or became unbounded", remaining)
			}
			if parentBudget == time.Minute && (remaining <= 0 || remaining > time.Minute) {
				t.Error("worker extended its caller's earlier deadline", remaining)
			}
			cancel()
			watchReceive(t, stopped)
		})
	}
}
