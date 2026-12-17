//go:build !darwin && !linux && !freebsd && !openbsd && !netbsd && !dragonfly

package server

import "os"

// Without a portable change-time API, content is the safe freshness proof.
func changeStamp(path string, _ os.FileInfo) (string, error) {
	return contentChangeStamp(path)
}
