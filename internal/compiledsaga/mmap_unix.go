//go:build darwin || linux || freebsd || openbsd || netbsd || dragonfly

package compiledsaga

import (
	"fmt"
	"os"
	"syscall"
)

func mapFile(path string) ([]byte, func() error, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Size() < headerSize || uint64(info.Size()) > uint64(int(^uint(0)>>1)) {
		return nil, nil, fmt.Errorf("%w: file size", ErrInvalid)
	}
	b, err := syscall.Mmap(int(f.Fd()), 0, int(info.Size()), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return readFile(path)
	}
	return b, func() error { return syscall.Munmap(b) }, nil
}
