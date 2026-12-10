package saga

import (
	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"os"
	"path/filepath"
	"testing"
)

func TestAbstractionSlideInactiveSelectorsNeedExactSource(t *testing.T) {
	dir := t.TempDir()
	d := diagram.Document{Version: 1, Width: 800, Height: 600, Abstraction: &diagram.Abstraction{Version: 1, Levels: []diagram.AbstractionLevel{{ID: "overview", Name: "Overview", Zoom: 1}, {ID: "detail", Name: "Detail", Zoom: 2}}}, Elements: []diagram.Element{
		{ID: "active", Kind: "node", Shape: "rect", Width: 200, Height: 100, Style: "normal"},
		{ID: "inactive", Kind: "node", Shape: "rect", X: 300, Width: 200, Height: 100, Style: "normal", Abstraction: &diagram.ElementAbstraction{From: "detail"}},
	}}
	data, err := diagram.Encode(d)
	if err != nil {
		t.Fatal(err)
	}
	name := "24-a-test.json"
	if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
		t.Fatal(err)
	}
	slide := &Slide{Directory: dir, SlideManifest: SlideManifest{MediaType: "image/svg+xml"}, Diagram: &DiagramSource{Source: name, SourceDigest: coderef.DigestBytes(data), Renderer: diagram.Renderer}}
	if !inactiveDiagramElement(slide, "inactive") || inactiveDiagramElement(slide, "active") || inactiveDiagramElement(slide, "missing") {
		t.Fatal("did not distinguish absent source/active/selected-out elements")
	}
	copy := *slide
	copy.inactiveDiagramElements = nil
	copy.Diagram = &DiagramSource{Source: name, SourceDigest: "sha256:bad", Renderer: diagram.Renderer}
	if inactiveDiagramElement(&copy, "inactive") {
		t.Fatal("accepted stale source digest")
	}
	slide.Diagram.Renderer = "unknown"
	if inactiveDiagramElement(slide, "inactive") {
		t.Fatal("cached unknown renderer accepted")
	}
}
