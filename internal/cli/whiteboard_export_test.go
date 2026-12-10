package cli

import (
	"bytes"
	"context"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestWhiteboardExportSelectedLevelReadOnly(t *testing.T) {
	root, _, d := abstractionCLIFixture(t)
	ctx := context.Background()
	d.Abstraction = &diagram.Abstraction{Version: 1, InitialLevel: "detail", Levels: []diagram.AbstractionLevel{{ID: "overview", Name: "Overview", Zoom: 1}, {ID: "detail", Name: "Detail", Zoom: 2}}}
	d.Elements[0].Abstraction = &diagram.ElementAbstraction{Through: "overview"}
	d.Elements = append(d.Elements, diagram.Element{ID: "detail", Kind: "node", Shape: "rect", Label: "Detail", Width: 200, Height: 100, Style: "normal", Abstraction: &diagram.ElementAbstraction{From: "detail", Expands: "plain"}})
	if _, err := requirements.PublishWhiteboard(ctx, root, "atomic", "selected", "", "", "Selected", d); err != nil {
		t.Fatal(err)
	}
	before := sagaFileHashes(t, root)
	output := filepath.Join(t.TempDir(), "selected.svg")
	run := func(level string) error {
		var out bytes.Buffer
		args := []string{"export", "--id", "selected", "--output", output}
		if level != "" {
			args = append(args, "--level", level)
		}
		return Whiteboard(ctx, append(args, root), &out)
	}
	if err := run(""); err != nil {
		t.Fatal(err)
	}
	initial, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if err := requirements.ValidateVisual(initial, "", nil); err != nil {
		t.Fatal("export is not a portable static SVG", err)
	}
	if !strings.Contains(string(initial), "Selected — Detail") {
		t.Fatal("default export lacks selected level context")
	}
	if strings.Contains(string(initial), `id="plain"`) || !strings.Contains(string(initial), `id="detail"`) {
		t.Fatal("default did not select initial detail")
	}
	if err := run("overview"); err != nil {
		t.Fatal(err)
	}
	overview, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(overview), "Selected — Overview") {
		t.Fatal("explicit export lacks selected level context")
	}
	if !strings.Contains(string(overview), `id="plain"`) || strings.Contains(string(overview), `id="detail"`) {
		t.Fatal("selected output cached another level")
	}
	if err := run("missing"); err == nil {
		t.Fatal("unknown selection accepted")
	}
	after, err := os.ReadFile(output)
	if err != nil || !bytes.Equal(after, overview) {
		t.Fatal("failed export changed destination", err)
	}
	var out bytes.Buffer
	if err := Whiteboard(ctx, []string{"export", "--id", "selected", "--level", "detail", "--output", filepath.Join(root, "asset.svg"), root}, &out); err == nil {
		t.Fatal("export overwrote Saga content")
	}
	if !reflect.DeepEqual(before, sagaFileHashes(t, root)) {
		t.Fatal("export mutated source/current/pins")
	}
	resolved, err := requirements.LoadResolvedWhiteboard(root, "atomic", "selected", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(resolved.SVG), `id="plain"`) || !strings.Contains(string(resolved.SVG), `opacity="0"`) {
		t.Fatal("interactive builder lost retained inactive paint")
	}
}
