package server

import (
	"fmt"
	"os"
	"syscall"
)

// Reserve the name with an exclusive mkdir, then rename the complete sibling
// over our own empty reservation. A competing export can never replace it.
// No completed manifest is visible at the destination before the rename.
func staticExportRename(stage, output string) error {
	if err := os.Mkdir(output, 0700); err != nil {
		return fmt.Errorf("reserve export output: %w", err)
	}
	// os.Rename deliberately refuses any existing directory before invoking
	// the syscall. The low-level rename can atomically replace our empty,
	// exclusively reserved directory on the supported Unix file hosts.
	if err := syscall.Rename(stage, output); err != nil {
		_ = os.Remove(output) // removes only the empty reservation
		return err
	}
	return nil
}
