package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/twentyideas/changesaga/internal/requirements"
)

func TestWhiteboardAbstractionRejectsUnrelatedOperations(t *testing.T) {
	for _, raw := range []string{`[{"op":"move","id":"plain","dx":500}]`, `[{"op":"remove","id":"plain"}]`, `[{"op":"update","id":"plain","set":{"note":"unrelated edit"}}]`} {
		t.Run(raw, func(t *testing.T) {
			root, _, _ := abstractionCLIFixture(t)
			board, err := requirements.LoadWhiteboard(root, "atomic", "selected", "")
			if err != nil {
				t.Fatal(err)
			}
			digest, _ := requirements.WhiteboardContentDigest(*board)
			file := filepath.Join(t.TempDir(), "operations.json")
			writeFile(t, file, raw)
			before := sagaFileHashes(t, root)
			for _, dry := range []bool{true, false} {
				args := []string{"abstraction", "edit", "--id", "selected", "--expected-content-digest", digest, "--from", file, "--json"}
				if dry {
					args = append(args, "--dry-run")
				}
				var output bytes.Buffer
				if err := Whiteboard(context.Background(), append(args, root), &output); err == nil {
					t.Error("focused command accepted unrelated operation", raw)
				}
				if !reflect.DeepEqual(before, sagaFileHashes(t, root)) {
					t.Fatal("rejected operation changed Saga bytes")
				}
			}
		})
	}
}
