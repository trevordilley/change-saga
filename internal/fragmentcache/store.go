package fragmentcache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/twentyideas/changesaga/internal/store"
)

// DirEnv redirects the common cache root. Fragment records always occupy their
// own child directory, separate from comparison/coverage generations.
const DirEnv = "CHANGE_SAGA_CACHE_DIR"

// Store holds disposable presentation bytes for one original Saga owner. It
// never reads authored inputs or discovers source/Git state. Reuse across input
// checkouts requires keeping the same original CacheOwner.
type Store struct {
	root     string
	mutation *sync.Mutex
}

// Separate handles for the same bucket share the small in-process writer lock.
// The directory lock additionally coordinates writers in other processes.
var bucketMutations sync.Map // canonical bucket path -> *sync.Mutex

// Fragment owns its Body and verified Descriptor. Removing cache files or
// mutating another returned Fragment cannot change these values. The descriptor
// can accompany the bytes into background republication without another read.
type Fragment struct {
	Body        []byte
	ContentType string
	Descriptor  Descriptor
}

// Default uses the OS user cache, or DirEnv when set. Opening a store is an
// explicit preparation operation; request Lookup itself creates nothing.
func Default(owner CacheOwner) (*Store, error) {
	if override := os.Getenv(DirEnv); strings.TrimSpace(override) != "" {
		return Open(override, owner)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	return Open(filepath.Join(cache, "change-saga"), owner)
}

// Open selects <cacheRoot>/fragments/v1/<owner digest>. Owner paths and cache
// placement are resolved through existing symlinks before any creation, so an
// alias cannot place generated records inside the authored Saga.
func Open(cacheRoot string, owner CacheOwner) (*Store, error) {
	if err := owner.Validate(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(cacheRoot) == "" {
		return nil, fmt.Errorf("fragment cache root is required")
	}
	ownerRoot, err := resolvedPath(owner.SagaRoot)
	if err != nil {
		return nil, err
	}
	base, err := resolvedPath(cacheRoot)
	if err != nil {
		return nil, err
	}
	if inside(ownerRoot, base) {
		return nil, fmt.Errorf("fragment cache must be outside the authored Saga")
	}
	root, err := resolvedPath(filepath.Join(base, "fragments", "v1", pathDigest(ownerRoot)))
	if err != nil {
		return nil, err
	}
	if inside(ownerRoot, root) {
		return nil, fmt.Errorf("fragment cache must be outside the authored Saga")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	if err := os.Chmod(root, 0o700); err != nil {
		return nil, err
	}
	mutex, _ := bucketMutations.LoadOrStore(root, &sync.Mutex{})
	return &Store{root: root, mutation: mutex.(*sync.Mutex)}, nil
}

// Root is the private bucket containing objects/, descriptors/ and entries/.
// Entries are partitioned by context, with one file per surface; they select
// input descriptors, which in turn select immutable output objects.
func (s *Store) Root() string { return s.root }

// Lookup uses only the current expected input, surface and renderer. Context
// entries never authorize a hit. No writer lock, source read, mutation or render
// occurs here; missing, incompatible, damaged or pruned records simply miss.
func (s *Store) Lookup(input InputKey, surface Surface, renderer Renderer) (Fragment, bool) {
	if input.Validate() != nil || surface.Validate() != nil || renderer.Validate() != nil {
		return Fragment{}, false
	}
	descriptor, ok := s.readDescriptor(input)
	if !ok || descriptor.Surface != surface || descriptor.Renderer != renderer {
		return Fragment{}, false
	}
	return s.readOutput(descriptor)
}

// Publish is a background/explicit mutation. The complete mutation holds both
// writer locks, publishing object -> descriptor -> context/surface entry using
// the existing atomic store primitives. Errors can leave disposable orphans;
// published dependencies are never rolled back out from under readers.
func (s *Store) Publish(contextKey ContextKey, descriptor Descriptor, body []byte) error {
	return s.PublishContext(context.Background(), contextKey, descriptor, body)
}

// PublishContext permits a server-owned worker to cancel both writer-lock
// waits and publication between stages. An OS write/fsync already in progress
// must finish; cancellation cannot interrupt that syscall. Partial publications
// remain disposable orphans, never a context entry to unprepared dependencies.
func (s *Store) PublishContext(ctx context.Context, contextKey ContextKey, descriptor Descriptor, body []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := contextKey.Validate(); err != nil {
		return err
	}
	if err := supportedDescriptor(descriptor); err != nil {
		return err
	}
	if DigestOutput(body) != descriptor.Output {
		return fmt.Errorf("fragment bytes do not match descriptor output digest")
	}
	entry := Entry{Version: IdentityVersion, Context: contextKey, Surface: descriptor.Surface, Input: descriptor.Input}
	return s.mutateContext(ctx, func() error {
		if err := os.MkdirAll(filepath.Join(s.root, "objects"), 0o700); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		objectPath := s.objectPath(descriptor.Output)
		if err := store.WriteFile(objectPath, body, 0o600, true); err != nil {
			if !errors.Is(err, os.ErrExist) {
				return err
			}
			// Objects are immutable. An existing digest must already contain
			// those exact bytes, rather than being silently overwritten.
			existing, readErr := os.ReadFile(objectPath)
			if readErr != nil {
				return readErr
			}
			if DigestOutput(existing) != descriptor.Output {
				return fmt.Errorf("existing fragment object is corrupt")
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(s.root, "descriptors"), 0o700); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := store.WriteJSON(s.descriptorPath(descriptor.Input), descriptor, false); err != nil {
			return err
		}
		return s.writeEntryContext(ctx, entry)
	})
}

// RecordEntry associates another independently ready context/surface with a
// prepared descriptor. Call it as background bookkeeping after a Lookup hit,
// never as a prerequisite for serving the owned bytes already returned. A
// missing/pruned descriptor or object returns an error without publishing entry.
func (s *Store) RecordEntry(entry Entry) error {
	if err := entry.Validate(); err != nil {
		return err
	}
	return s.mutate(func() error {
		descriptor, ok := s.readDescriptor(entry.Input)
		if !ok || descriptor.Surface != entry.Surface {
			return fmt.Errorf("fragment entry has no matching prepared descriptor")
		}
		if _, ok := s.readOutput(descriptor); !ok {
			return fmt.Errorf("fragment entry has no verified output object")
		}
		return s.writeEntry(entry)
	})
}

func (s *Store) mutate(operation func() error) error {
	return s.mutateContext(context.Background(), operation)
}

func (s *Store) mutateContext(ctx context.Context, operation func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !s.mutation.TryLock() {
		retry := time.NewTicker(10 * time.Millisecond)
		defer retry.Stop()
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-retry.C:
			}
			if s.mutation.TryLock() {
				break
			}
		}
	}
	defer s.mutation.Unlock()
	return store.WithSagaLockContext(ctx, s.root, store.DefaultLockTimeout, operation)
}

func (s *Store) writeEntry(entry Entry) error {
	return s.writeEntryContext(context.Background(), entry)
}

func (s *Store) writeEntryContext(ctx context.Context, entry Entry) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path := s.entryPath(entry.Context, entry.Surface)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return store.WriteJSON(path, entry, false)
}

func (s *Store) readDescriptor(input InputKey) (Descriptor, bool) {
	data, err := os.ReadFile(s.descriptorPath(input))
	if err != nil {
		return Descriptor{}, false
	}
	var descriptor Descriptor
	if json.Unmarshal(data, &descriptor) != nil || supportedDescriptor(descriptor) != nil || descriptor.Input != input {
		return Descriptor{}, false
	}
	return descriptor, true
}

func (s *Store) readOutput(descriptor Descriptor) (Fragment, bool) {
	body, err := os.ReadFile(s.objectPath(descriptor.Output))
	if err != nil || DigestOutput(body) != descriptor.Output {
		return Fragment{}, false
	}
	return Fragment{Body: body, ContentType: descriptor.ContentType, Descriptor: descriptor}, true
}

func supportedDescriptor(descriptor Descriptor) error {
	if err := descriptor.Validate(); err != nil {
		return err
	}
	if len(descriptor.Dependencies) != 0 {
		return fmt.Errorf("fragment dependencies are not supported by this store version")
	}
	return nil
}

func (s *Store) objectPath(digest OutputDigest) string {
	return filepath.Join(s.root, "objects", strings.TrimPrefix(string(digest), "sha256:"))
}

func (s *Store) descriptorPath(input InputKey) string {
	return filepath.Join(s.root, "descriptors", strings.TrimPrefix(string(input), "input:v1:sha256:")+".json")
}

func (s *Store) entryPath(context ContextKey, surface Surface) string {
	encoded, _ := json.Marshal(surface) // fixed struct of strings and int
	return filepath.Join(s.root, "entries", strings.TrimPrefix(string(context), "context:v1:sha256:"), pathDigest(string(encoded))+".json")
}

func pathDigest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func inside(parent, child string) bool {
	relative, err := filepath.Rel(parent, child)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}

// Resolve the existing ancestor, then append the not-yet-created suffix. This
// also checks child symlinks under an otherwise safe cache root before mkdir.
func resolvedPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	var suffix []string
	ancestor := abs
	for {
		_, err := os.Lstat(ancestor)
		if err == nil {
			resolved, err := filepath.EvalSymlinks(ancestor)
			if err != nil {
				return "", err
			}
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return resolved, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		suffix = append(suffix, filepath.Base(ancestor))
		parent := filepath.Dir(ancestor)
		if parent == ancestor {
			return "", err
		}
		ancestor = parent
	}
}
