package fragmentcache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// DefaultRetainedContexts bounds local history, not bytes. Protected contexts
// may temporarily exceed this target; there are no process-wide reader leases.
const DefaultRetainedContexts = 3

// PruneContext retires old context maps and their unreachable descriptors and
// objects. Call from background persistence only after successful publication.
// protected is a brief caller-owned snapshot of current and queued/inflight
// contexts; work queued later can republish its owned descriptor and bytes.
//
// Selection and the entire mark/sweep hold the exact publication bucket's two
// mutation locks. Readers remain lock-free and may miss during eviction. Checks
// between filesystem operations honor cancellation; an active syscall may finish.
func (s *Store) PruneContext(ctx context.Context, protected []ContextKey, retain int) error {
	if retain < 1 {
		return fmt.Errorf("fragment retention must be positive")
	}
	pins := make(map[ContextKey]bool, len(protected))
	for _, key := range protected {
		if err := key.Validate(); err != nil {
			return err
		}
		pins[key] = true
	}
	return s.mutateContext(ctx, func() error {
		marks, err := s.retireAndMark(ctx, pins, retain)
		if err != nil {
			return err
		}
		if err := s.sweep(ctx, marks); err != nil {
			return err
		}
		if err := s.pruneDiscovery(ctx); err != nil {
			return err
		}
		return s.prunePreparation(ctx, pins, retain)
	})
}

type fragmentMarks struct {
	descriptors map[string]bool
	objects     map[string]bool
}

type retainedContext struct {
	key     ContextKey
	path    string
	time    time.Time
	files   []os.DirEntry
	entries []Entry
}

// retireAndMark and sweep require mutateContext across BOTH calls, including
// their boundary. Keeping these phases private also permits deterministic tests
// of the real writer/collector interleaving without production fault hooks.
func (s *Store) retireAndMark(ctx context.Context, pins map[ContextKey]bool, retain int) (fragmentMarks, error) {
	marks := fragmentMarks{descriptors: map[string]bool{}, objects: map[string]bool{}}
	// Check all known parent directories before deleting anything. Never follow
	// a directory symlink into authored or unrelated data, even inside the bucket.
	for _, dir := range []string{"entries", "descriptors", "objects", "preparation", "discovery"} {
		if _, err := derivedDir(ctx, filepath.Join(s.root, dir)); err != nil {
			return marks, err
		}
	}
	contexts, err := s.contexts(ctx)
	if err != nil {
		return marks, err
	}
	sort.Slice(contexts, func(i, j int) bool {
		if contexts[i].time.Equal(contexts[j].time) {
			return contexts[i].key < contexts[j].key
		}
		return contexts[i].time.After(contexts[j].time)
	})
	remaining := retain
	for _, candidate := range contexts {
		if pins[candidate.key] && len(candidate.entries) > 0 {
			remaining--
		}
	}
	for _, candidate := range contexts {
		if err := ctx.Err(); err != nil {
			return marks, err
		}
		keep := pins[candidate.key]
		if !keep && len(candidate.entries) > 0 && remaining > 0 {
			keep = true
			remaining--
		}
		if keep {
			if err := s.markContext(ctx, candidate, marks); err != nil {
				return marks, err
			}
			continue
		}
		for _, file := range candidate.files {
			if err := removeDerivedFile(ctx, filepath.Join(candidate.path, file.Name())); err != nil {
				return marks, err
			}
		}
		if err := ctx.Err(); err != nil {
			return marks, err
		}
		// Remove only an empty directory, never unknown files/subdirectories that
		// a future derived format might add. RemoveAll would exceed this scope.
		if err := os.Remove(candidate.path); err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ENOTEMPTY) && !errors.Is(err, syscall.EEXIST) {
			return marks, err
		}
	}
	return marks, nil
}

func (s *Store) contexts(ctx context.Context) ([]retainedContext, error) {
	entries, err := derivedDir(ctx, filepath.Join(s.root, "entries"))
	if err != nil {
		return nil, err
	}
	var result []retainedContext
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !entry.IsDir() || !digestFilename(entry.Name(), "") {
			continue
		}
		key := ContextKey("context:v1:sha256:" + entry.Name())
		path := filepath.Join(s.root, "entries", entry.Name())
		files, err := derivedDir(ctx, path)
		if err != nil {
			return nil, err
		}
		var known []os.DirEntry
		var valid []Entry
		var newest time.Time
		for _, file := range files {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if file.Type().IsRegular() && digestFilename(file.Name(), ".json") {
				known = append(known, file)
				data, err := os.ReadFile(filepath.Join(path, file.Name()))
				if err != nil {
					return nil, err
				}
				var record Entry
				if json.Unmarshal(data, &record) != nil || record.Validate() != nil || record.Context != key || filepath.Base(s.entryPath(key, record.Surface)) != file.Name() {
					continue
				}
				valid = append(valid, record)
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				info, err := file.Info()
				if err != nil {
					return nil, err
				}
				if info.ModTime().After(newest) {
					newest = info.ModTime()
				}
			}
		}
		if len(known) == 0 {
			continue
		}
		// Only valid installed entries count as ready history or refresh recency.
		// Invalid-only maps may be retired, but protected ones use no ready slot.
		// Directory/staging/unknown-file timestamps are not publication evidence.
		result = append(result, retainedContext{key: key, path: path, time: newest, files: known, entries: valid})
	}
	return result, nil
}

func (s *Store) markContext(ctx context.Context, candidate retainedContext, marks fragmentMarks) error {
	// These entries were validated during selection under this same bucket
	// lock; no supported writer can change them before marking completes.
	for _, entry := range candidate.entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		path := s.descriptorPath(entry.Input)
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var descriptor Descriptor
		if json.Unmarshal(data, &descriptor) != nil || descriptor.Validate() != nil || descriptor.Input != entry.Input || descriptor.Surface != entry.Surface {
			continue
		}
		marks.descriptors[filepath.Base(path)] = true
		marks.objects[filepath.Base(s.objectPath(descriptor.Output))] = true
		// Only explicitly declared direct dependency digests are roots. The
		// first narrative family declares none; there is no transitive engine.
		for _, dependency := range descriptor.Dependencies {
			if err := ctx.Err(); err != nil {
				return err
			}
			marks.objects[filepath.Base(s.objectPath(dependency))] = true
		}
	}
	return nil
}

func (s *Store) sweep(ctx context.Context, marks fragmentMarks) error {
	for _, bucket := range []struct {
		dir, suffix string
		live        map[string]bool
	}{{"descriptors", ".json", marks.descriptors}, {"objects", "", marks.objects}} {
		files, err := derivedDir(ctx, filepath.Join(s.root, bucket.dir))
		if err != nil {
			return err
		}
		for _, file := range files {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !file.Type().IsRegular() || !digestFilename(file.Name(), bucket.suffix) || bucket.live[file.Name()] {
				continue
			}
			if err := removeDerivedFile(ctx, filepath.Join(s.root, bucket.dir, file.Name())); err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}

func digestFilename(name, suffix string) bool {
	return len(name) == 64+len(suffix) && strings.HasSuffix(name, suffix) && lowercaseHex(strings.TrimSuffix(name, suffix))
}

func derivedDir(ctx context.Context, path string) ([]os.DirEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("fragment derived directory is not a directory: %s", path)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return os.ReadDir(path)
}

func removeDerivedFile(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// A regular derived file only: skip symlinks and directories rather than
	// traversing them or recursively deleting anything they might contain.
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Remove(path)
}
