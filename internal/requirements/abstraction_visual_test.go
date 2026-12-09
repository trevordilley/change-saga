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
		{ID: "ornament", Kind: "text", Label: "Decorative", X: 500, Y: 400, Width: 150, Height: 50, Style: "normal", Decorative: true},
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

func TestAbstractionStaticVisualRetainsInactiveAuthoredBindings(t *testing.T) {
	root, _, entity := whiteboardFixture(t)
	d := diagram.Document{Version: 1, Width: 800, Height: 600, Abstraction: &diagram.Abstraction{Version: 1, Levels: []diagram.AbstractionLevel{{ID: "summary", Name: "Summary", Zoom: 1}, {ID: "detail", Name: "Detail", Zoom: 2}}}, Elements: []diagram.Element{
		{ID: "bound", Kind: "node", Shape: "rect", Label: "Exact bound entity", Width: 200, Height: 100, Style: "normal", Abstraction: &diagram.ElementAbstraction{From: "detail"}},
	}}
	binding := Binding{ID: "saved-binding", Element: "bound", Entity: &entity}
	result, err := WriteTechnicalRevision(context.Background(), root, "test", TechnicalWrite{Kind: KindERD, ID: "static-bindings", Create: true, Definition: TechnicalDefinition{Name: "Static bindings", Explanation: "Complete source retains inactive bindings.", Directory: []DocumentationLink{entity}, Diagram: &d, Bindings: []Binding{binding}}})
	if err != nil {
		t.Fatal(err)
	}
	inventory, err := LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	revision := inventory.Find(result.URN).CurrentRevision
	if len(revision.Bindings) != 1 || revision.Bindings[0].Element != "bound" || *revision.Bindings[0].Entity != entity {
		t.Fatal("authored binding/pin was dropped")
	}
	data, err := os.ReadFile(filepath.Join(root, TechnicalPath(KindERD, "static-bindings"), revision.Visual.Path))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `id="bound"`) {
		t.Fatal("inactive bound representation remained in static asset")
	}
	// A dangling authored binding remains invalid even though static SVG may omit
	// known inactive source elements. No arbitrary absent binding gets admitted.
	d.Elements = nil
	if _, err := WriteTechnicalRevision(context.Background(), root, "test", TechnicalWrite{Kind: KindERD, ID: "bad-static-binding", Create: true, Definition: TechnicalDefinition{Name: "Bad", Explanation: "Must fail.", Directory: []DocumentationLink{entity}, Diagram: &d, Bindings: []Binding{binding}}}); err == nil {
		t.Fatal("dangling binding accepted")
	}
}
