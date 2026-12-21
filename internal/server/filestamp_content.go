package server

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"sync"
)

var changeStampBuffers = sync.Pool{New: func() any { return make([]byte, 32*1024) }}

// contentChangeStamp keeps the portable freshness check's allocations bounded
// when evidence files grow; the complete contents still participate in the hash.
func contentChangeStamp(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	buffer := changeStampBuffers.Get().([]byte)
	defer changeStampBuffers.Put(buffer)
	h := sha256.New()
	// Hide File.WriteTo so CopyBuffer always uses the bounded shared buffer.
	_, readErr := io.CopyBuffer(h, struct{ io.Reader }{f}, buffer)
	closeErr := f.Close()
	if readErr != nil {
		return "", readErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
