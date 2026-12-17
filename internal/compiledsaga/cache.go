package compiledsaga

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

	"github.com/twentyideas/changesaga/internal/snapshotcache"
)

const artifactName = "saga.bin"

var ErrInputsChanged = errors.New("Saga inputs changed during compilation; retry open")

type Cache struct{ store *snapshotcache.Store }

func DefaultCache() (*Cache, error) {
	base, err := snapshotcache.Default()
	if err != nil {
		return nil, err
	}
	return OpenCache(filepath.Join(base.Root(), "compiled-v1"))
}
func OpenCache(root string) (*Cache, error) {
	s, err := snapshotcache.Open(root)
	if err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(s.Root())
	if err != nil {
		return nil, err
	}
	s, err = snapshotcache.Open(real)
	if err != nil {
		return nil, err
	}
	return &Cache{store: s}, nil
}
func (c *Cache) Root() string { return c.store.Root() }
func cacheKey(i Inputs) snapshotcache.Key {
	sum := i.Digest()
	return snapshotcache.Key{Saga: i.Root, Tree: hex.EncodeToString(sum[:]), Source: "compiled-v1"}
}

// Open returns an immutable reader. A process lock coalesces compilation on
// Unix; atomic generation publication also makes concurrent portable writers
// safe. Existing mapped files are never truncated or rewritten.
func (c *Cache) Open(ctx context.Context, inputs Inputs, compile func(context.Context) (Model, error)) (*Reader, error) {
	realSaga, err := filepath.EvalSymlinks(inputs.Root)
	if err != nil {
		return nil, err
	}
	// Different Windows drives/shares cannot contain one another. Rel rejects
	// that valid arrangement, so only ask for a relative path on one volume.
	if strings.EqualFold(filepath.VolumeName(realSaga), filepath.VolumeName(c.Root())) {
		rel, err := filepath.Rel(realSaga, c.Root())
		if err != nil {
			return nil, err
		}
		if rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("compiled cache must be outside the Saga")
		}
	}
	key := cacheKey(inputs)
	open := func() (*Reader, bool) {
		dir, ok := c.store.Lookup(key)
		if !ok {
			return nil, false
		}
		r, err := Open(filepath.Join(dir, artifactName))
		if err != nil {
			return nil, false
		}
		id, _ := r.Identity()
		if id != inputs.Digest() {
			_ = r.Close()
			return nil, false
		}
		return r, true
	}
	if r, ok := open(); ok {
		return r, nil
	}
	lockDir := filepath.Join(c.Root(), "locks")
	if err := os.MkdirAll(lockDir, 0700); err != nil {
		return nil, err
	}
	lockID := sha256.Sum256([]byte(inputs.Root))
	unlock, err := lockCompilation(ctx, filepath.Join(lockDir, hex.EncodeToString(lockID[:])+".lock"))
	if err != nil {
		return nil, err
	}
	defer unlock()
	if r, ok := open(); ok {
		return r, nil
	}
	// Damage is disposable. Unlink the old generation, never edit mapped bytes.
	if dir, ok := c.store.Lookup(key); ok {
		if err := os.RemoveAll(dir); err != nil {
			return nil, err
		}
	}
	if compile == nil {
		return nil, fmt.Errorf("compile callback required on cache miss")
	}
	_, _, err = c.store.Build(key, func(dir string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		before, err := Identify(ctx, inputs.Root, inputs.Source)
		if err != nil {
			return err
		}
		before.Profile = inputs.Profile
		if before != inputs {
			return ErrInputsChanged
		}
		model, err := compile(ctx)
		if err != nil {
			return err
		}
		after, err := Identify(ctx, inputs.Root, inputs.Source)
		if err != nil {
			return err
		}
		after.Profile = inputs.Profile
		if after != inputs {
			return ErrInputsChanged
		}
		metadata, _ := json.Marshal(inputs)
		model.Entities = append(model.Entities, Entity{ID: "$inputs", Kind: "inputs", Data: metadata})
		data, err := Encode(model, inputs.Digest())
		if err != nil {
			return err
		}
		// Validate the produced image before making it observable by readers.
		check, err := FromBytes(data)
		if err != nil {
			return err
		}
		_ = check.Close()
		f, err := os.OpenFile(filepath.Join(dir, artifactName), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		if err == nil {
			err = f.Sync()
		}
		closeErr := f.Close()
		if err != nil {
			return err
		}
		return closeErr
	})
	if err != nil {
		return nil, err
	}
	r, ok := open()
	if !ok {
		return nil, fmt.Errorf("compiled artifact was removed before opening; retry")
	}
	return r, nil
}

// Inspect validates the generation, returning its input manifest and size.
func (c *Cache) Inspect(inputs Inputs) (string, int, error) {
	dir, ok := c.store.Lookup(cacheKey(inputs))
	if !ok {
		return "", 0, os.ErrNotExist
	}
	path := filepath.Join(dir, artifactName)
	r, err := Open(path)
	if err != nil {
		return path, 0, err
	}
	defer r.Close()
	id, _ := r.Identity()
	if id != inputs.Digest() {
		return path, 0, ErrInvalid
	}
	return path, r.Size(), nil
}
func (c *Cache) Prune(inputs Inputs, keep int) error {
	return c.store.PrunePublished(cacheKey(inputs), keep)
}
func (c *Cache) Discard(inputs Inputs) error { return c.store.Discard(cacheKey(inputs)) }

// OpenExisting never compiles or mutates the cache. It validates one image and
// returns os.ErrNotExist for a miss; malformed images return ErrInvalid.
func (c *Cache) OpenExisting(inputs Inputs) (*Reader, error) {
	dir, ok := c.store.Lookup(cacheKey(inputs))
	if !ok {
		return nil, os.ErrNotExist
	}
	r, err := Open(filepath.Join(dir, artifactName))
	if err != nil {
		return nil, err
	}
	id, _ := r.Identity()
	if id != inputs.Digest() {
		r.Close()
		return nil, ErrInvalid
	}
	return r, nil
}

func (c *Cache) HasSaga(root string) bool { return c.store.HasSaga(root) }
