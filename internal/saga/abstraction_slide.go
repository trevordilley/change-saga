package saga

import (
	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"os"
	"path/filepath"
	"strings"
)

// Selected static SVG omits inactive paint, but its Items and evidence remain
// authored against the exact complete source. Only a verified, known-inactive
// semantic element can use that source instead of a visible SVG element.
func inactiveDiagramElement(slide *Slide, id string) bool {
	if slide.Diagram == nil || slide.MediaType != "image/svg+xml" {
		return false
	}
	pin := slide.Diagram
	if pin.Renderer != diagram.Renderer || filepath.Base(pin.Source) != pin.Source || !strings.HasPrefix(pin.Source, "24-a-") || filepath.Ext(pin.Source) != ".json" {
		return false
	}
	if slide.inactiveDiagramElements != nil && slide.inactiveDiagramDigest == pin.SourceDigest {
		return slide.inactiveDiagramElements[id]
	}
	slide.inactiveDiagramElements = map[string]bool{}
	slide.inactiveDiagramDigest = pin.SourceDigest
	path := filepath.Join(slide.Directory, pin.Source)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil || coderef.DigestBytes(data) != pin.SourceDigest {
		return false
	}
	d, err := diagram.Decode(data)
	if err != nil || d.Abstraction == nil {
		return false
	}
	c, err := diagram.ResolveComposition(d, nil)
	if err != nil {
		return false
	}
	scene := c.Abstraction()
	description, err := c.Describe("")
	if err != nil {
		return false
	}
	inactive := map[string]bool{}
	for _, p := range scene.Project(float64(scene.Scopes[0].Initial), true) {
		inactive[p.Path] = p.Opacity == 0
	}
	for _, element := range append(description.Elements, description.Connections...) {
		if !element.Element.Decorative && inactive[element.Path] {
			slide.inactiveDiagramElements[element.Element.ID] = true
		}
	}
	return slide.inactiveDiagramElements[id]
}
