package requirements

import (
	"fmt"

	"github.com/twentyideas/changesaga/internal/diagram"
)

// ExportWhiteboard selects static output from the same exact resolved sources
// as the reader. It never rewrites the document, opening level or source pins.
func ExportWhiteboard(root, sagaID, boardID, level string) ([]byte, error) {
	resolved, err := LoadResolvedWhiteboard(root, sagaID, boardID, "")
	if err != nil {
		return nil, err
	}
	if resolved == nil {
		return nil, fmt.Errorf("whiteboard %q does not exist", boardID)
	}
	title := resolved.Revision.Name
	if a := resolved.Revision.Document.Abstraction; a != nil && len(a.Levels) > 0 {
		selected := level
		if selected == "" {
			selected = a.InitialLevel
		}
		if selected == "" {
			selected = a.Levels[0].ID
		}
		for _, candidate := range a.Levels {
			if candidate.ID == selected {
				title += " — " + candidate.Name
				break
			}
		}
	}
	svg, err := resolved.Composition.Render(diagram.Options{Title: title, Level: level})
	if err != nil {
		return nil, err
	}
	return portableDiagramSVG(svg), nil
}
