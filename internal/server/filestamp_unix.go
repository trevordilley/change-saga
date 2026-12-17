//go:build darwin || linux || freebsd || openbsd || netbsd || dragonfly

package server

import (
	"fmt"
	"os"
	"reflect"
)

// changeStamp uses inode/change time to detect edits that deliberately restore
// mtime and size. It excludes atime, so reading a file cannot invalidate it.
// Stat field spellings differ across supported Unix kernels.
func changeStamp(_ string, info os.FileInfo) (string, error) {
	v := reflect.ValueOf(info.Sys())
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if !v.IsValid() || v.Kind() != reflect.Struct {
		return "", fmt.Errorf("missing filesystem change identity")
	}
	var stamp reflect.Value
	for _, name := range []string{"Ctimespec", "Ctim"} {
		stamp = v.FieldByName(name)
		if stamp.IsValid() {
			break
		}
	}
	inode := v.FieldByName("Ino")
	if !stamp.IsValid() || !inode.IsValid() {
		return "", fmt.Errorf("missing filesystem change time")
	}
	return fmt.Sprintf("%v:%v", inode.Interface(), stamp.Interface()), nil
}
