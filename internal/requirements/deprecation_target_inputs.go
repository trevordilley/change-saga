package requirements

import (
	"encoding/json"
	"fmt"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
)

// DeprecationTargetInputs retains the native reads consumed by target health
// and related-code inspection without a root, resolver or rendered SVG.
type DeprecationTargetInputs struct {
	Visuals      []InventoryVisualInputs
	Compositions []diagram.CompositionInputs
}

// DeprecationTargetCapture uses the ordinary Observe/RelatedCode algorithms.
// Its only change is deferring native inventory consistency rendering.
type DeprecationTargetCapture struct {
	*DeprecationTargets
	source currentrecord.GitSource
	inputs DeprecationTargetInputs
	err    error
}

func NewDeprecationTargetCapture(root, sagaID string, source currentrecord.GitSource) *DeprecationTargetCapture {
	c := &DeprecationTargetCapture{source: source}
	c.DeprecationTargets = &DeprecationTargets{Root: root, SagaID: sagaID, capture: c}
	return c
}
func (c *DeprecationTargetCapture) Inputs() (DeprecationTargetInputs, error) {
	if c.err != nil {
		return DeprecationTargetInputs{}, c.err
	}
	b, e := json.Marshal(c.inputs)
	if e != nil {
		return DeprecationTargetInputs{}, e
	}
	var owned DeprecationTargetInputs
	e = json.Unmarshal(b, &owned)
	return owned, e
}
func (r *DeprecationTargets) loadInventory() error {
	if r.inventory != nil {
		return nil
	}
	if r.capture == nil {
		inventory, e := LoadInventory(r.Root, r.SagaID)
		if e != nil {
			return e
		}
		r.inventory = &inventory
		return nil
	}
	captured, e := CaptureInventory(r.Root, r.SagaID, r.capture.source)
	if e != nil {
		r.capture.err = e
		return e
	}
	r.inventory = &captured.Inventory
	r.capture.inputs.Visuals = append(r.capture.inputs.Visuals, captured.Visuals...)
	return nil
}
func (r *DeprecationTargets) whiteboardComposition(id string) (*diagram.Composition, error) {
	if r.capture == nil {
		board, e := LoadResolvedWhiteboard(r.Root, r.SagaID, id, "")
		if e != nil {
			return nil, e
		}
		return board.Composition, nil
	}
	board, e := LoadWhiteboardWithOptions(r.Root, r.SagaID, id, "", LoadOptions{GitSource: &r.capture.source})
	if e != nil {
		return nil, e
	}
	if board == nil {
		return nil, fmt.Errorf("whiteboard is missing")
	}
	if e = r.loadInventory(); e != nil {
		return nil, e
	}
	composition, e := resolveInventoryComposition(r.Root, r.inventory, board.Document, nil)
	if e != nil {
		r.capture.err = e
		return nil, e
	}
	inputs, e := composition.CaptureInputs()
	if e != nil {
		r.capture.err = e
		return nil, e
	}
	r.capture.inputs.Compositions = append(r.capture.inputs.Compositions, inputs)
	for _, source := range inputs.Sources {
		pin := DocumentationLink{Target: source.Reference.Target, Revision: source.Reference.Revision}
		revision := r.inventory.Pinned(pin)
		if revision == nil {
			e = fmt.Errorf("required deprecation source %s at %s is unavailable", pin.Target, pin.Revision)
			r.capture.err = e
			return nil, e
		}
		if revision.Visual != nil {
			visual, e := CaptureInventoryVisual(r.Root, r.inventory, pin.Target, pin.Revision)
			if e != nil {
				r.capture.err = e
				return nil, e
			}
			r.capture.inputs.Visuals = append(r.capture.inputs.Visuals, visual)
		}
	}
	return composition, nil
}
