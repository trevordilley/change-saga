package requirements

import (
	"fmt"

	"github.com/twentyideas/changesaga/internal/saga"
)

// ValidatePlanDataModelSources checks explicitly authored baselines without
// changing the inventory, importing evidence ownership or following current pins.
func ValidatePlanDataModelSources(root, sagaID string, model *saga.PlanDataModel) error {
	if model == nil || model.Diagram == nil {
		return nil
	}
	var inventory *Inventory
	for _, element := range model.Diagram.Elements {
		if element.Source == nil {
			continue
		}
		if inventory == nil {
			loaded, err := LoadInventory(root, sagaID)
			if err != nil {
				return err
			}
			inventory = &loaded
		}
		if _, _, err := resolveDiagramSource(inventory, *element.Source); err != nil {
			return fmt.Errorf("data model element %s baseline: %w", element.ID, err)
		}
	}
	return nil
}
