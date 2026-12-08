package requirements

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
)

// InventoryVisualInputs owns a native inventory visual and its deferred native
// source/visual consistency check. Capturing checks saved bytes/digests without
// rendering; preparation performs the same native render check as LoadInventory.
type InventoryVisualInputs struct {
	Target      string                     `json:"target"`
	Revision    string                     `json:"revision"`
	Kind        string                     `json:"kind"`
	ID          string                     `json:"id"`
	Visual      Visual                     `json:"visual"`
	Bytes       []byte                     `json:"bytes"`
	Composition *diagram.CompositionInputs `json:"composition,omitempty"`
	Options     diagram.Options            `json:"options"`
	Bindings    []Binding                  `json:"bindings"`
}

func CaptureInventoryVisuals(root, sagaID string, sources ...currentrecord.GitSource) ([]InventoryVisualInputs, error) {
	inventory, err := loadInventory(root, sagaID, false, sources...)
	if err != nil {
		return nil, err
	}
	result := []InventoryVisualInputs{}
	for _, record := range inventory.Records {
		for _, revision := range record.Revisions {
			if revision.Visual == nil {
				continue
			}
			input := InventoryVisualInputs{Target: record.Target, Revision: revision.ID, Kind: record.Kind, ID: record.Identity.ID, Visual: *revision.Visual, Options: diagram.Options{Title: revision.Name, Description: revision.Explanation}, Bindings: revision.Bindings}
			input.Bytes, err = os.ReadFile(filepath.Join(root, filepath.FromSlash(TechnicalPath(record.Kind, record.Identity.ID)), filepath.FromSlash(revision.Visual.Path)))
			if err != nil {
				return nil, fmt.Errorf("required visual %s %s: %w", record.Target, revision.Visual.Path, err)
			}
			if err := ValidateVisual(input.Bytes, revision.Visual.Digest, revision.Bindings); err != nil {
				return nil, err
			}
			if revision.Diagram != nil {
				doc, err := boundERDDiagram(revision)
				if err != nil {
					return nil, err
				}
				composition, err := resolveInventoryComposition(root, &inventory, doc, revision.Directory)
				if err != nil {
					return nil, err
				}
				captured, err := composition.CaptureInputs()
				if err != nil {
					return nil, err
				}
				input.Composition = &captured
			}
			result = append(result, input)
		}
	}
	// Detach nested definitions and bindings so only this DTO escapes storage.
	data, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	var owned []InventoryVisualInputs
	err = json.Unmarshal(data, &owned)
	return owned, err
}

func (i InventoryVisualInputs) ValidateRendered() error {
	if i.Composition == nil {
		return ValidateVisual(i.Bytes, i.Visual.Digest, i.Bindings)
	}
	composition, err := i.Composition.Resolve()
	if err != nil {
		return err
	}
	rendered, err := composition.Render(i.Options)
	if err != nil {
		return err
	}
	if err := ValidateVisual(stripInventoryFonts(rendered), i.Visual.Digest, i.Bindings); err != nil {
		return fmt.Errorf("ERD %s revision %s structured diagram does not match its visual: %w", i.Target, i.Revision, err)
	}
	return nil
}
