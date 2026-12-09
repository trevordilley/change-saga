//go:build !windows

package fragmentcache

import "os"

func openPublicationFile(path string) (*os.File, error) {
	// Unix fsync accepts a read-only descriptor, including a readonly object
	// whose exact bytes the old immutable-object path would have accepted.
	return os.Open(path)
}

func publicationModeMatches(mode, perm os.FileMode) bool {
	return mode == perm
}
