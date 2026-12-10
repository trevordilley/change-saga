package requirements

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
)

func TestWhiteboardAbstractionLegacyAndResolvedValidation(t *testing.T) {
	root, pin, _ := whiteboardFixture(t)
	d := boardDocument(pin)
	ctx := context.Background()
	if _, err := publishLegacyWhiteboardFixture(ctx, root, "test", "legacy", "r1", "", "Legacy", d); err != nil {
		t.Fatal(err)
	}
	legacyPath := filepath.Join(root, WhiteboardDir, "legacy", "revisions", "r1.json")
	before, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadWhiteboard(root, "test", "legacy", "")
	if err != nil {
		t.Fatal(err)
	}
	digest, _ := WhiteboardContentDigest(*loaded)
	ops, err := diagram.DecodeOperations([]byte(`[{"op":"level-add","id":"overview","set":{"name":"Overview","zoom":1}}]`))
	if err != nil {
		t.Fatal(err)
	}
	result, err := EditWhiteboardAbstraction(ctx, root, "test", "legacy", digest, ops, false)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(legacyPath)
	if string(before) != string(after) {
		t.Fatal("discarded or altered legacy original")
	}
	current, err := LoadWhiteboard(root, "test", "legacy", "")
	if err != nil {
		t.Fatal(err)
	}
	if *current.Document.Elements[1].Source != *loaded.Document.Elements[1].Source {
		t.Fatal("exact source pin changed")
	}
	saved, _ := os.ReadFile(filepath.Join(root, WhiteboardDir, "legacy", "current.json"))
	invalid, _ := diagram.DecodeOperations([]byte(`[{"op":"level-map-set","id":"jobs","set":{"level_map":{"invented":"overview"}}}]`))
	if _, err := EditWhiteboardAbstraction(ctx, root, "test", "legacy", result.ContentDigest, invalid, false); err == nil || !strings.Contains(err.Error(), "no child registry") {
		t.Fatal("full composition validation was bypassed", err)
	}
	unchanged, _ := os.ReadFile(filepath.Join(root, WhiteboardDir, "legacy", "current.json"))
	if string(saved) != string(unchanged) {
		t.Fatal("failed composition edit partially wrote")
	}
}
