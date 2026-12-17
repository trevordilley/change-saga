//go:build !darwin && !linux && !freebsd && !openbsd && !netbsd && !dragonfly

package server

import (
	"crypto/sha256"
	"fmt"
	"os"
)

// Without a portable change-time API, content is the safe freshness proof.
func changeStamp(path string, _ os.FileInfo) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(b)), nil
}
