//go:build !darwin && !linux && !freebsd && !openbsd && !netbsd && !dragonfly

package compiledsaga

// Windows and other platforms use an owned read-only byte buffer. Keeping
// mapping separate allows a native Windows backend without changing readers.
func mapFile(path string) ([]byte, func() error, error) { return readFile(path) }
