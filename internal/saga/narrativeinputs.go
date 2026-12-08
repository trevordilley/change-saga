package saga

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// NarrativeFragmentInputs is the complete owned input for ordinary prose.
// Entrypoint is package-relative (and therefore repository-relative), never an
// absolute checkout path. Even an empty body uses it for the asset fallback.
// No evidence, source context, document pointers or deferred reads are retained.
type NarrativeFragmentInputs struct {
	ID         string                    `json:"id"`
	Target     string                    `json:"target"`
	Title      string                    `json:"title"`
	MediaType  string                    `json:"media_type"`
	Entrypoint string                    `json:"entrypoint"`
	HasCode    bool                      `json:"has_code"`
	Body       []byte                    `json:"body"`
	Landmarks  []NarrativeLandmarkInputs `json:"landmarks"`
}

type NarrativeLandmarkInputs struct {
	Target   string           `json:"target"`
	ID       string           `json:"id"`
	Label    string           `json:"label"`
	Selector LandmarkSelector `json:"selector"`
	Hotspot  *LandmarkRegion  `json:"hotspot,omitempty"`
	HasCode  bool             `json:"has_code"`
}

// ErrNarrativeCaptureUnsupported leaves all other families on their live path.
var ErrNarrativeCaptureUnsupported = errors.New("unsupported narrative fragment capture")

// CaptureNarrativeFragment recaptures only the package selected from a validated
// current narrative document. selected locates the package; its cached metadata
// and body are not trusted as render inputs. Callers must not mutate selected
// concurrently. An immutable selected-tree caller may use this single capture;
// live callers must compare two complete captures before enabling cache reuse.
// This is not an atomic tree snapshot or proof of a committed working tree.
func CaptureNarrativeFragment(root, sagaID string, selected *Fragment) (NarrativeFragmentInputs, Validation, error) {
	validation := Validation{Valid: true, Issues: []Issue{}}
	if !IsOrdinaryNarrativeFragment(selected) {
		return NarrativeFragmentInputs{}, validation, ErrNarrativeCaptureUnsupported
	}
	rel, err := filepath.Rel(root, selected.Directory)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return NarrativeFragmentInputs{}, validation, fmt.Errorf("selected fragment must be inside its Saga")
	}
	fragment, err := loadFragment(root, selected.Directory, sagaID, loadOptions{skipCoverage: true}, &validation)
	validation.Valid = !hasErrors(validation.Issues)
	if err != nil {
		return NarrativeFragmentInputs{}, validation, err
	}
	if !validation.Valid {
		return NarrativeFragmentInputs{}, validation, fmt.Errorf("selected narrative fragment failed validation")
	}
	if !IsOrdinaryNarrativeFragment(fragment) {
		return NarrativeFragmentInputs{}, validation, ErrNarrativeCaptureUnsupported
	}
	if fragment.Target != selected.Target {
		return NarrativeFragmentInputs{}, validation, fmt.Errorf("selected narrative target changed during capture")
	}
	body, err := os.ReadFile(filepath.Join(fragment.Directory, filepath.FromSlash(fragment.Entrypoint)))
	if err != nil {
		return NarrativeFragmentInputs{}, validation, err
	}
	return ownNarrativeFragment(fragment, body), validation, nil
}

// IsOrdinaryNarrativeFragment is the catalog eligibility hint for ordinary
// prose capture. Capture rechecks freshly loaded metadata before owning inputs.
func IsOrdinaryNarrativeFragment(fragment *Fragment) bool {
	if fragment == nil || fragment.SlideMeta != nil || fragment.Diagram != nil ||
		(fragment.MediaType != "text/markdown" && fragment.MediaType != "text/plain") {
		return false
	}
	for _, landmark := range fragment.Landmarks {
		if landmark.ItemMeta != nil {
			return false
		}
	}
	return true
}

func ownNarrativeFragment(fragment *Fragment, body []byte) NarrativeFragmentInputs {
	inputs := NarrativeFragmentInputs{
		ID: fragment.ID, Target: fragment.Target, Title: fragment.Title,
		MediaType: fragment.MediaType, Entrypoint: fragment.Entrypoint,
		HasCode: fragment.HasCode, Body: append([]byte{}, body...),
		Landmarks: make([]NarrativeLandmarkInputs, len(fragment.Landmarks)),
	}
	// loadLandmarks returns stable ID order. Each selector is a value; the one
	// optional pointer must be copied so it cannot alias mutable document state.
	for i, landmark := range fragment.Landmarks {
		inputs.Landmarks[i] = NarrativeLandmarkInputs{
			Target: landmark.Target, ID: landmark.ID, Label: landmark.Label,
			Selector: landmark.Selector, HasCode: landmark.HasCode,
		}
		if landmark.Hotspot != nil {
			hotspot := *landmark.Hotspot
			inputs.Landmarks[i].Hotspot = &hotspot
		}
	}
	return inputs
}
