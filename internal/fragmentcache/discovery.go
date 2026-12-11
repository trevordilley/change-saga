package fragmentcache

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/twentyideas/changesaga/internal/store"
)

const MaxDiscoveryBytes = 1 << 20

// Discovery records are disposable derived metadata. They never mark objects,
// install descriptors, or authorize input ownership. Readers do not take locks.
func (s *Store) ReadDiscovery(ctx context.Context, input InputKey) ([]byte, bool, error) {
	if err := input.Validate(); err != nil {
		return nil, false, err
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return nil, false, nil
	}
	defer root.Close()
	info, err := root.Lstat("discovery")
	if err != nil || !info.IsDir() {
		return nil, false, nil
	}
	path := filepath.Join("discovery", strings.TrimPrefix(string(input), "input:v1:sha256:")+".json")
	info, err = root.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxDiscoveryBytes {
		return nil, false, nil
	}
	file, err := root.Open(path)
	if err != nil {
		return nil, false, nil
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxDiscoveryBytes+1))
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if err != nil || len(data) == 0 || len(data) > MaxDiscoveryBytes {
		return nil, false, nil
	}
	return data, true, nil
}
func (s *Store) WriteDiscovery(ctx context.Context, input InputKey, data []byte) error {
	if err := input.Validate(); err != nil {
		return err
	}
	if len(data) == 0 || len(data) > MaxDiscoveryBytes {
		return fmt.Errorf("discovery record exceeds bounds")
	}
	return s.mutateContext(ctx, func() error {
		dir, err := store.EnsureDirWithin(s.root, filepath.Join(s.root, "discovery"))
		if err != nil {
			return err
		}
		if err = os.Chmod(dir, 0700); err != nil {
			return err
		}
		path := filepath.Join(dir, strings.TrimPrefix(string(input), "input:v1:sha256:")+".json")
		if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
			return fmt.Errorf("discovery record must be regular")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err = syncCacheRoot(ctx, s.root); err != nil {
			return err
		}
		return cacheWrite(ctx, path, data, 0600, false)
	})
}
func (s *Store) pruneDiscovery(ctx context.Context) error {
	dir := filepath.Join(s.root, "discovery")
	files, err := derivedDir(ctx, dir)
	if err != nil {
		return err
	}
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := file.Name()
		input := InputKey("input:v1:sha256:" + strings.TrimSuffix(name, ".json"))
		if input.Validate() != nil || !strings.HasSuffix(name, ".json") {
			continue
		}
		if info, err := os.Lstat(s.descriptorPath(input)); err == nil && info.Mode().IsRegular() {
			continue
		}
		if err := removeDerivedFile(ctx, filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}
