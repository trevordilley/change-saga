package server

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/prepdiag"
)

// Explicit local diagnostic: the actual committed Saga, no fixture renderer,
// network or upload. Run with a five-minute process bound. Cache construction
// alone is timed, so this is not a full-publisher speedup benchmark.
func TestSelectedInputsLiteralCacheBuild(t *testing.T) {
	root := os.Getenv("CHANGE_SAGA_LITERAL_CACHE_SAGA")
	if root == "" {
		t.Skip("set CHANGE_SAGA_LITERAL_CACHE_SAGA for bounded real-Saga diagnostic")
	}
	a := &app{root: root, sourceDir: filepath.Dir(root), rng: gitdiff.Range{Head: os.Getenv("CHANGE_SAGA_LITERAL_CACHE_SOURCE")}}
	diagnostic := os.Getenv("CHANGE_SAGA_PREP_DIAGNOSTIC")
	if diagnostic == "" {
		t.Fatal("diagnostic output path required")
	}
	cacheRoot := os.Getenv("CHANGE_SAGA_LITERAL_CACHE_OUTPUT")
	if cacheRoot == "" {
		t.Fatal("isolated cache output required")
	}
	t.Setenv(fragmentcache.DirEnv, cacheRoot)
	trace := prepdiag.NewFromEnv()
	ctx, cancel := context.WithTimeout(t.Context(), 270*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { trace.Write("deadline") })
	defer stop()
	defer trace.Write("complete")
	ctx = prepdiag.With(ctx, trace)
	started := time.Now()
	err := readResolvedPublicationSnapshot(ctx, watchObserved(t, a), func(ctx context.Context, s SelectedSnapshot) error {
		store, err := fragmentcache.Default(s.View.Owner)
		if err != nil {
			return err
		}
		ctx = context.WithValue(ctx, nativeAcquisitionCacheKey{}, store)
		facts, err := captureSelectedNativeFacts(ctx, s)
		if err != nil {
			return err
		}
		if err = bindSelectedNativeFacts(&s, &facts); err != nil {
			return err
		}
		key, err := s.View.Snapshot.Key()
		if err != nil {
			return err
		}
		t.Logf("actual selected context=%s cache-build=%s", key, time.Since(started))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
