package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/twentyideas/changesaga/internal/requirements"
)

func TestAbstractionCompatibilityReadsAndIncrementalAdoption(t *testing.T) {
	root, _, beforeDoc := abstractionCLIFixture(t)
	ctx := context.Background()
	before := sagaFileHashes(t, root)
	for _, args := range [][]string{{"get", "--id", "selected", root}, {"describe", "--id", "selected", "--format", "json", root}, {"check", "--id", "selected", "--json", root}, {"list", "--json", root}} {
		var out bytes.Buffer
		if err := Whiteboard(ctx, args, &out); err != nil {
			t.Fatal(args, err)
		}
	}
	var query bytes.Buffer
	if err := Query(ctx, []string{"whiteboards", "--saga", root}, &query); err != nil {
		t.Fatal(err, query.String())
	}
	if !reflect.DeepEqual(before, sagaFileHashes(t, root)) {
		t.Fatal("legacy reads rewrote authored files")
	}
	selectedPath := filepath.Join(root, requirements.WhiteboardDir, "selected", "current.json")
	selectedBefore, err := os.ReadFile(selectedPath)
	if err != nil {
		t.Fatal(err)
	}
	neighborPath := filepath.Join(root, requirements.WhiteboardDir, "neighbor", "current.json")
	neighborBefore, err := os.ReadFile(neighborPath)
	if err != nil {
		t.Fatal(err)
	}
	var rename bytes.Buffer
	if err := Whiteboard(ctx, []string{"rename", "--id", "neighbor", "--name", "Renamed neighbor", root}, &rename); err != nil {
		t.Fatal(err)
	}
	afterRename, err := os.ReadFile(selectedPath)
	if err != nil || !bytes.Equal(selectedBefore, afterRename) {
		t.Fatal("unrelated save changed ordinary source", err)
	}
	current, err := requirements.LoadWhiteboard(root, "atomic", "selected", "")
	if err != nil {
		t.Fatal(err)
	}
	digest, _ := requirements.WhiteboardContentDigest(*current)
	file := filepath.Join(t.TempDir(), "opt-in.json")
	writeFile(t, file, `[{"op":"level-add","id":"only","set":{"name":"One level","zoom":1}}]`)
	var out bytes.Buffer
	if err := Whiteboard(ctx, []string{"abstraction", "edit", "--id", "selected", "--expected-content-digest", digest, "--from", file, "--json", root}, &out); err != nil {
		t.Fatal(err, out.String())
	}
	opted, err := requirements.LoadWhiteboard(root, "atomic", "selected", "")
	if err != nil {
		t.Fatal(err)
	}
	if opted.Document.Abstraction == nil || !reflect.DeepEqual(opted.Document.Elements, beforeDoc.Elements) {
		t.Fatal("adoption changed geometry/identity or omitted registry")
	}
	neighborAfter, err := os.ReadFile(neighborPath)
	if err != nil || !bytes.Equal(neighborBefore, neighborAfter) {
		t.Fatal("adoption rewrote the other board", err)
	}
	var neighbor map[string]any
	if err := json.Unmarshal(neighborAfter, &neighbor); err != nil {
		t.Fatal(err)
	}
	content := neighbor["content"].(map[string]any)
	doc := content["document"].(map[string]any)
	if _, ok := doc["abstraction"]; ok {
		t.Fatal("adoption injected metadata into another board")
	}
}
