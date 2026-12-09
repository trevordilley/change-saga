package requirements

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
)

func TestAbstractionRenderedVisualPolicy(t *testing.T) {
	d := diagram.Document{Version: 1, Width: 800, Height: 600, Abstraction: &diagram.Abstraction{Version: 1, Levels: []diagram.AbstractionLevel{{ID: "overview", Name: "Overview", Zoom: 1}, {ID: "detail", Name: "Detail", Zoom: 2}}}, Elements: []diagram.Element{
		{ID: "summary", Kind: "node", Shape: "rect", Label: "Summary", Width: 400, Height: 200, Style: "normal", Abstraction: &diagram.ElementAbstraction{Through: "overview"}},
		{ID: "child", Kind: "node", Shape: "rect", Label: "Child", Width: 200, Height: 100, Style: "normal", Abstraction: &diagram.ElementAbstraction{From: "detail", Expands: "summary"}},
	}}
	root, _, entity := whiteboardFixture(t)
	_, err := WriteTechnicalRevision(context.Background(), root, "test", TechnicalWrite{Kind: KindERD, ID: "abstraction-policy", Create: true, Definition: TechnicalDefinition{Name: "Abstraction policy", Explanation: "Exercise the real ERD publication and portable SVG policy.", Directory: []DocumentationLink{entity}, Diagram: &d}})
	if err != nil {
		t.Fatal("ERD publication rejected shared abstraction metadata", err)
	}
	inventory, err := LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	revision := inventory.Find("urn:change-saga:test:erd:abstraction-policy").CurrentRevision
	svg, err := os.ReadFile(filepath.Join(root, TechnicalPath(KindERD, "abstraction-policy"), revision.Visual.Path))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(svg), `pointer-events="none"`) {
		t.Fatal("fixture did not exercise inactive representation")
	}
	if err = ValidateVisual(svg, revision.Visual.Digest, revision.Bindings); err != nil {
		t.Fatal("shared rendered metadata rejected by ERD visual policy", err)
	}
}
