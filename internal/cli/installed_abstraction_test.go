package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"

	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/skills"
)

func TestInstalledAbstractionWorkflowWithoutSourceCheckout(t *testing.T) {
	// Extract inputs from the package actually printed by install-skill. A binary
	// user has neither this repository's examples directory nor its working tree.
	var guide string
	for _, file := range skills.ChangeSaga() {
		if file.Path == "references/levels-of-abstraction.md" {
			guide = file.Content
		}
	}
	blocks := regexp.MustCompile("(?s)```json\n(.*?)\n```").FindAllStringSubmatch(guide, -1)
	if len(blocks) < 2 {
		t.Fatal("installed guide lacks complete source and operation inputs")
	}
	working := t.TempDir()
	source, operations := filepath.Join(working, "checkout.json"), filepath.Join(working, "edit.json")
	for file, content := range map[string]string{source: blocks[0][1], operations: blocks[1][1]} {
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	root, _, _ := abstractionCLIFixture(t)
	run := func(args ...string) {
		t.Helper()
		var output bytes.Buffer
		if err := Whiteboard(context.Background(), append(args, root), &output); err != nil {
			t.Fatal(err, output.String())
		}
	}
	run("publish", "--id", "checkout", "--name", "Checkout", "--from", source)
	board, err := requirements.LoadWhiteboard(root, "atomic", "checkout", "")
	if err != nil {
		t.Fatal(err)
	}
	digest, err := requirements.WhiteboardContentDigest(*board)
	if err != nil {
		t.Fatal(err)
	}
	before := sagaFileHashes(t, root)
	edit := []string{"abstraction", "edit", "--id", "checkout", "--expected-content-digest", digest, "--from", operations, "--json"}
	run(append(append([]string{}, edit...), "--dry-run")...)
	if !reflect.DeepEqual(before, sagaFileHashes(t, root)) {
		t.Fatal("installed example dry run changed Saga files")
	}
	run(edit...)
	run("describe", "--id", "checkout", "--format", "json")
	run("check", "--id", "checkout", "--json")
	output := filepath.Join(working, "checkout-detail.svg")
	run("export", "--id", "checkout", "--level", "detail", "--output", output)
	data, err := os.ReadFile(output)
	if err != nil || !bytes.Contains(data, []byte("Checkout records")) || !bytes.Contains(data, []byte("Identity persists")) {
		t.Fatal("installed guide did not produce its selected detail view", err)
	}
	board, err = requirements.LoadWhiteboard(root, "atomic", "checkout", "")
	if err != nil {
		t.Fatal(err)
	}
	levels := board.Document.Abstraction.Levels
	if len(levels) != 2 || levels[1].ID != "detail" || levels[1].Name != "Service detail" || levels[1].Zoom != 4 {
		t.Fatal("installed operation example lost stable identity or intended result")
	}
}
