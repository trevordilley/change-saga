package requirements

import (
	"fmt"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/prototypes"
)

// Publication/check requires resolvable pins. Readback keeps the drawing intact
// when a registered prototype or saved package subsequently becomes unavailable.
func validateWhiteboardPrototypePins(root, sagaID string, composition *diagram.Composition) error {
	var registry *prototypes.Document
	description, err := composition.Describe("")
	if err != nil {
		return err
	}
	for _, instance := range description.Elements {
		e := instance.Element
		if e.Kind != "prototype" {
			continue
		}
		if registry == nil {
			loaded, err := prototypes.Load(root, sagaID)
			if err != nil {
				return err
			}
			registry = &loaded
		}
		p, revision, err := registry.ResolvePin(e.Source.Target, e.Source.Revision)
		if err != nil {
			return fmt.Errorf("prototype %s: %w", e.ID, err)
		}
		if err := registry.CheckFiles(*p, *revision); err != nil {
			return fmt.Errorf("prototype %s: %w", e.ID, err)
		}
	}
	return nil
}
