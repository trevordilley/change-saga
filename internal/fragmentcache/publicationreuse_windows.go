package fragmentcache

import "os"

func openPublicationFile(path string) (*os.File, error) {
	// FlushFileBuffers requires write access; no truncation or write occurs.
	return os.OpenFile(path, os.O_RDWR, 0)
}

func publicationModeMatches(mode, perm os.FileMode) bool {
	// Windows Chmod (used by WriteFile) controls only the owner-write bit;
	// native Stat synthesizes the other Unix permission bits.
	return mode&0o200 == perm&0o200
}
