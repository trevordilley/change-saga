package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/twentyideas/changesaga/internal/snapshotcache"
	"os"
	"path/filepath"
	"testing"
)

func TestCompileCommandLifecycle(t *testing.T) {
	t.Setenv(snapshotcache.DirEnv, t.TempDir())
	root := filepath.Join(t.TempDir(), "test.saga")
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "saga.json"), []byte(`{"version":5,"id":"test","title":"Test","source":{"repository":"https://example.test/app.git"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) map[string]any {
		t.Helper()
		var out bytes.Buffer
		if err := Compile(context.Background(), append(args, root), &out); err != nil {
			t.Fatalf("compile %v: %v %s", args, err, &out)
		}
		var result map[string]any
		if err := json.Unmarshal(out.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	first := run("--json")
	if first["reused"] != false {
		t.Fatal(first)
	}
	second := run("--inspect", "--json")
	if first["identity"] != second["identity"] || second["reused"] != true {
		t.Fatal(second)
	}
	run("--keep", "1", "--json")
	var out bytes.Buffer
	if err := Compile(context.Background(), []string{"--discard", root}, &out); err != nil {
		t.Fatal(err)
	}
	if err := Compile(context.Background(), []string{"--inspect", root}, &out); !os.IsNotExist(err) {
		t.Fatalf("inspect discarded %v", err)
	}
}
