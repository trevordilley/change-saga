package fragmentcache

import (
	"context"
	"io/fs"

	"github.com/twentyideas/changesaga/internal/store"
)

type disposableWriteKey struct{}

// WithDisposableWrites selects atomic, regenerable cache writes for committed
// preparation. It does not change authored data or remote publication ordering.
func WithDisposableWrites(ctx context.Context) context.Context {
	return context.WithValue(ctx, disposableWriteKey{}, true)
}
func disposableWrites(ctx context.Context) bool {
	v, _ := ctx.Value(disposableWriteKey{}).(bool)
	return v
}
func cacheWrite(ctx context.Context, path string, data []byte, perm fs.FileMode, exclusive bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if disposableWrites(ctx) {
		return store.WriteCacheFile(path, data, perm, exclusive)
	}
	return store.WriteFile(path, data, perm, exclusive)
}

func syncCacheRoot(ctx context.Context, root string) error {
	if disposableWrites(ctx) {
		return ctx.Err()
	}
	return store.SyncDir(root)
}
