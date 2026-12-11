package fragmentcache

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/twentyideas/changesaga/internal/store"
)

// All publication helpers require the bucket's in-process and directory writer
// locks. Durable callers resync verified records before publishing dependents.
// Committed preparation opts into disposable cache writes without those barriers.
func (s *Store) publishObjectContext(ctx context.Context, digest OutputDigest, body []byte) error {
	path := s.objectPath(digest)
	if reused, err := reusePublication(ctx, path, body, 0, false); err != nil || reused {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := cacheWrite(ctx, path, body, 0o600, true); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		// Preserve exclusive immutable-object publication, including when an
		// unsupported writer installs a name after the initial absence check.
		if reused, err := reusePublication(ctx, path, body, 0, false); err != nil {
			return err
		} else if !reused {
			if disposableWrites(ctx) {
				return cacheWrite(ctx, path, body, 0o600, false)
			}
			return fmt.Errorf("existing fragment object is corrupt")
		}
	}
	return nil
}

func writePublicationJSON(ctx context.Context, path string, value any, refresh bool) error {
	// Keep the native WriteJSON wire format and replacement mode exactly.
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if reused, err := reusePublication(ctx, path, data, 0o644, refresh); err != nil || reused {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return cacheWrite(ctx, path, data, 0o644, false)
}

// A missing or different value uses the existing atomic writer. Nonregular
// leaves (including symlinks) never count as ready: mutable records are replaced
// by the native writer, and immutable objects are refused. Read/stat/open errors
// are failures, not cache hits or permission to replace unreadable records.
// perm == 0 preserves existing immutable-object permissions as before; JSON
// records with changed permissions are replaced to restore WriteJSON's mode.
func reusePublication(ctx context.Context, path string, data []byte, perm fs.FileMode, refresh bool) (reused bool, err error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, nil
	}
	file, err := openPublicationFile(path)
	if err != nil {
		return false, err
	}
	defer func() {
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}()
	opened, err := file.Stat()
	if err != nil {
		return false, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return false, &os.PathError{Op: "open", Path: path, Err: os.ErrInvalid}
	}
	existing, err := io.ReadAll(io.LimitReader(file, int64(len(data))+1))
	if err != nil {
		return false, err
	}
	if !bytes.Equal(existing, data) || (perm != 0 && !publicationModeMatches(opened.Mode(), perm)) {
		return false, nil
	}
	if err := syncPublicationFile(ctx, path, file, refresh); err != nil {
		return false, err
	}
	return true, nil
}

// Kept separate from verification so tests can exercise actual file-sync and
// directory-sync failures with closed handles and absent parents, without a
// process-wide fault hook. Callers retain the verified handle and writer locks.
func syncPublicationFile(ctx context.Context, path string, file *os.File, refresh bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if refresh {
		// Prune orders ready contexts by entry mtime. Repeated publication must
		// refresh that recency even though it no longer replaces the inode.
		now := time.Now()
		if err := os.Chtimes(path, now, now); err != nil {
			return err
		}
	}
	if disposableWrites(ctx) {
		return ctx.Err()
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := store.SyncDir(filepath.Dir(path)); err != nil {
		// The existing name remains visible; do not claim its durability or
		// roll back a dependency that readers may already hold.
		return &store.PublicationError{Path: path, Published: true, Durable: false, Err: err}
	}
	return ctx.Err()
}
