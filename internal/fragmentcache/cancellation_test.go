package fragmentcache

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/store"
)

func TestFragmentCachePublishCancellationBehindWriterLocks(t *testing.T) {
	for _, mode := range []string{"already-canceled", "in-process", "advisory"} {
		t.Run(mode, func(t *testing.T) {
			cache, _, _ := localStore(t)
			body := []byte("owned prepared response")
			descriptor := renderedDescriptor(t, identityInputs(), body)
			key := contextKey(t, identityContext())
			var unlock func()
			switch mode {
			case "in-process":
				cache.mutation.Lock()
				unlock = cache.mutation.Unlock
			case "advisory":
				entered := make(chan struct{})
				release := make(chan struct{})
				done := make(chan error, 1)
				go func() {
					done <- store.WithSagaLock(cache.Root(), time.Second, func() error { close(entered); <-release; return nil })
				}()
				select {
				case <-entered:
				case <-time.After(time.Second):
					t.Fatal("writer did not acquire advisory lock")
				}
				unlock = func() {
					close(release)
					if err := <-done; err != nil {
						t.Error(err)
					}
				}
			}
			if unlock != nil {
				defer unlock()
			}
			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			if mode == "already-canceled" {
				cancel()
			}
			done := make(chan error, 1)
			go func() { done <- cache.PublishContext(ctx, key, descriptor, body) }()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("publication cancellation = %v", err)
				}
			case <-time.After(time.Second):
				t.Fatal("publication did not cancel while writer lock stayed held")
			}
			entries, err := os.ReadDir(cache.Root())
			if err != nil || len(entries) != 0 {
				t.Fatalf("canceled job wrote cache data: %v, %v", entries, err)
			}
			if _, hit := cache.Lookup(descriptor.Input, descriptor.Surface, descriptor.Renderer); hit {
				t.Fatal("canceled publication became a hit")
			}
		})
	}
}
