package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path"
	"path/filepath"
)

const selectedShellReceiptPolicy = "selected-content-v1"

// Immutable selected roots have disposable extraction mtimes. Read the same
// native documentation file set as sagaFingerprints, committing to actual
// content instead. This is a native selected read-only shell input, not a claim
// that its opaque version equals a live checkout's stat-based freshness token.
// The live root request still uses its existing stat-only fast path.
func staticExportShellReceipt(ctx context.Context, root string) (string, error) {
	listings, err := listSaga(root, false)
	if err != nil {
		return "", err
	}
	digest := sha256.New()
	fmt.Fprintf(digest, "%s\x00", selectedShellReceiptPolicy)
	var visit func(string) error
	visit = func(relative string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		fmt.Fprintf(digest, "d\x00%s\x00", relative)
		for _, entry := range listings[relative] {
			name := entry.name
			if relative != "." {
				name = path.Join(relative, name)
			}
			if entry.dir {
				if !skipDocumentationDirectory(entry.name) {
					if err := visit(name); err != nil {
						return err
					}
				}
				continue
			}
			body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
			if err != nil {
				return err
			}
			content := sha256.Sum256(body)
			fmt.Fprintf(digest, "f\x00%s\x00%d\x00%x\x00", name, len(body), content)
		}
		return nil
	}
	if err = visit("."); err != nil {
		return "", err
	}
	return selectedShellReceiptPolicy + ":" + hex.EncodeToString(digest.Sum(nil)), ctx.Err()
}
