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

// InventoryCapture pairs native metadata with every deferred visual consistency
// check. Inventory is a callback-scoped native reader: it may retain original
// history locators and lazily resolve saved pins. Project owned page inputs
// before releasing the selected tree; only Visuals are detached render inputs.
// Successful capture retains schema/pin/file digest validation, but does not
// claim render consistency until the paired Visuals are prepared/validated.
type InventoryCapture struct {
	Inventory Inventory
	Visuals   []InventoryVisualInputs
}

// InventoryCaptureError identifies which existing native read failed, without
// changing its diagnostic or error chain. A target-health reader can preserve
// authored metadata validation health while refusing a missing required visual
// closure; every other caller remains strict on either error.
type InventoryCapturePhase string

const (
	InventoryCaptureMetadata      InventoryCapturePhase = "metadata"
	InventoryCaptureVisualClosure InventoryCapturePhase = "visual-closure"
)

type InventoryCaptureError struct {
	Phase InventoryCapturePhase
	Err   error
}

func (e *InventoryCaptureError) Error() string { return e.Err.Error() }
func (e *InventoryCaptureError) Unwrap() error { return e.Err }

// CaptureInventory uses the native loader once without SVG rendering, then
// captures its complete finite consistency closure. Consumers must keep Visuals
// with their metadata projection for post-key rendering or asset dependencies.
func CaptureInventory(root, sagaID string, sources ...currentrecord.GitSource) (InventoryCapture, error) {
	inventory, err := loadInventory(root, sagaID, false, sources...)
	if err != nil {
		return InventoryCapture{}, &InventoryCaptureError{Phase: InventoryCaptureMetadata, Err: err}
	}
	visuals, err := captureInventoryVisuals(root, &inventory)
	if err != nil {
		return InventoryCapture{}, &InventoryCaptureError{Phase: InventoryCaptureVisualClosure, Err: err}
	}
	return InventoryCapture{Inventory: inventory, Visuals: visuals}, nil
}

func CaptureInventoryVisuals(root, sagaID string, sources ...currentrecord.GitSource) ([]InventoryVisualInputs, error) {
	captured, err := CaptureInventory(root, sagaID, sources...)
	return captured.Visuals, err
}

func captureInventoryVisuals(root string, inventory *Inventory) ([]InventoryVisualInputs, error) {
	var err error
	result := []InventoryVisualInputs{}
	for _, record := range inventory.Records {
		for _, revision := range record.Revisions {
			if revision.Visual == nil {
				continue
			}
			input, err := CaptureInventoryVisual(root, inventory, record.Target, ContentPin(record.Target, revision.ID))
			if err != nil {
				return nil, err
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

// CaptureInventoryVisual captures one exact native visual after the caller has
// resolved its saved pin closure. The native consistency check remains deferred.
func CaptureInventoryVisual(root string, inventory *Inventory, target, pin string) (InventoryVisualInputs, error) {
	record := inventory.Find(target)
	if record == nil {
		return InventoryVisualInputs{}, fmt.Errorf("missing visual owner %s", target)
	}
	revision := record.Revision(pin)
	if revision == nil || revision.Visual == nil {
		return InventoryVisualInputs{}, fmt.Errorf("missing saved visual %s", pin)
	}
	var err error

	input := InventoryVisualInputs{Target: record.Target, Revision: revision.ID, Kind: record.Kind, ID: record.Identity.ID, Visual: *revision.Visual, Options: diagram.Options{Title: revision.Name, Description: revision.Explanation}, Bindings: revision.Bindings}
	input.Bytes, err = os.ReadFile(filepath.Join(root, filepath.FromSlash(TechnicalPath(record.Kind, record.Identity.ID)), filepath.FromSlash(revision.Visual.Path)))
	if err != nil {
		return InventoryVisualInputs{}, fmt.Errorf("required visual %s %s: %w", record.Target, revision.Visual.Path, err)
	}
	if err := ValidateVisual(input.Bytes, revision.Visual.Digest, revision.Bindings); err != nil {
		return InventoryVisualInputs{}, err
	}
	if revision.Diagram != nil {
		doc, err := boundERDDiagram(*revision)
		if err != nil {
			return InventoryVisualInputs{}, err
		}
		composition, err := resolveInventoryComposition(root, inventory, doc, revision.Directory)
		if err != nil {
			return InventoryVisualInputs{}, err
		}
		captured, err := composition.CaptureInputs()
		if err != nil {
			return InventoryVisualInputs{}, err
		}
		input.Composition = &captured
	}
	data, err := json.Marshal(input)
	if err != nil {
		return InventoryVisualInputs{}, err
	}
	var owned InventoryVisualInputs
	err = json.Unmarshal(data, &owned)
	return owned, err
}
