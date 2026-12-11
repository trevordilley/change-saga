package store

import (
	"io/fs"
	"os"
	"path/filepath"
)

// WriteCacheFile atomically installs disposable generated data without fsync.
// A crash may lose the record; its reader must treat absence/damage as a miss.
// Authored records and durable publication continue to use WriteFile.
func WriteCacheFile(path string, data []byte, perm fs.FileMode, exclusive bool) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".change-saga-cache-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer func() { _ = f.Close(); _ = os.Remove(name) }()
	if err = f.Chmod(perm); err != nil {
		return err
	}
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if exclusive {
		return os.Link(name, path)
	}
	return os.Rename(name, path)
}
