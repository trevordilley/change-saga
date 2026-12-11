package fragmentcache

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/store"
)

// MaxPreparationCheckpointBytes bounds derived discovery metadata independently
// of node/edge limits. Checkpoints never contain artifact bytes or GC roots.
const MaxPreparationCheckpointBytes = 32 << 20

func (s *Store) checkpointPath(key ContextKey) string {
	return filepath.Join(s.root, "preparation", strings.TrimPrefix(string(key), "context:v1:sha256:")+".json")
}

// WritePreparationCheckpoint atomically replaces one context's private metadata
// under the normal bucket's writer locks. This opaque record cannot install an
// entry/descriptor/object. The preparation package owns its schema/validation.
func (s *Store) WritePreparationCheckpoint(ctx context.Context, key ContextKey, data []byte) error {
	if err := key.Validate(); err != nil {
		return err
	}
	if len(data) == 0 || len(data) > MaxPreparationCheckpointBytes {
		return fmt.Errorf("preparation checkpoint exceeds byte bounds")
	}
	return s.mutateContext(ctx, func() error {
		dir, err := store.EnsureDirWithin(s.root, filepath.Join(s.root, "preparation"))
		if err != nil {
			return err
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return err
		}
		// Persist the child directory's name as well as the file that WriteFile
		// will sync inside it, including the first checkpoint in a fresh bucket.
		if err := syncCacheRoot(ctx, s.root); err != nil {
			return err
		}
		path := s.checkpointPath(key)
		if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
			return fmt.Errorf("preparation checkpoint must be a regular file")
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return cacheWrite(ctx, path, data, 0o600, false)
	})
}

// ReadPreparationCheckpoint is lock-free and creates nothing. Damaged, missing
// or inaccessible derived records miss. The rooted open prevents a raced path
// replacement from reading outside this original owner's bucket.
func (s *Store) ReadPreparationCheckpoint(ctx context.Context, key ContextKey) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if err := key.Validate(); err != nil {
		return nil, false, err
	}
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return nil, false, nil
	}
	defer root.Close()
	info, err := root.Lstat("preparation")
	if err != nil || !info.IsDir() {
		return nil, false, nil
	}
	path := filepath.Join("preparation", filepath.Base(s.checkpointPath(key)))
	info, err = root.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxPreparationCheckpointBytes {
		return nil, false, nil
	}
	f, err := root.Open(path)
	if err != nil {
		return nil, false, nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxPreparationCheckpointBytes+1))
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if err != nil || len(data) == 0 || len(data) > MaxPreparationCheckpointBytes {
		return nil, false, nil
	}
	return data, true, nil
}

// Checkpoint retention is independent of ready-entry retention: useful progress
// can exist before any fragment is ready. Metadata never marks output objects.
// Caller holds the bucket mutation locks, as for the ordinary collector.
func (s *Store) prunePreparation(ctx context.Context, pins map[ContextKey]bool, retain int) error {
	dir := filepath.Join(s.root, "preparation")
	files, err := derivedDir(ctx, dir)
	if err != nil {
		return err
	}
	type candidate struct {
		info os.FileInfo
		key  ContextKey
	}
	var candidates []candidate
	remaining := retain
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !file.Type().IsRegular() || !digestFilename(file.Name(), ".json") {
			continue
		}
		info, err := file.Info()
		if err != nil {
			return err
		}
		key := ContextKey("context:v1:sha256:" + strings.TrimSuffix(file.Name(), ".json"))
		candidates = append(candidates, candidate{info, key})
		if pins[key] {
			remaining--
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].info.ModTime().Equal(candidates[j].info.ModTime()) {
			return candidates[i].key < candidates[j].key
		}
		return candidates[i].info.ModTime().After(candidates[j].info.ModTime())
	})
	for _, file := range candidates {
		if pins[file.key] {
			continue
		}
		if remaining > 0 {
			remaining--
			continue
		}
		if err := removeDerivedFile(ctx, s.checkpointPath(file.key)); err != nil {
			return err
		}
	}
	return ctx.Err()
}
