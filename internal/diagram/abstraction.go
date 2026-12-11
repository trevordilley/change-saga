package diagram

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

const AbstractionVersion = 1
const MaxAbstractionLevels = 32

// Abstraction is optional authored metadata, never inferred from camera state.
// Array order is abstract to concrete; editable names are never reference keys.
type Abstraction struct {
	Version      int                `json:"version"`
	Levels       []AbstractionLevel `json:"levels"`
	InitialLevel string             `json:"initial_level,omitempty"`
}

type AbstractionLevel struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Zoom float64 `json:"zoom"`
}

// ElementAbstraction uses inclusive local level IDs. Omitted bounds span the
// registry. Expands is semantic replacement, independent of geometric Parent.
// A nil LevelMap freezes an imported registry at its authored opening level.
type ElementAbstraction struct {
	From     string            `json:"from,omitempty"`
	Through  string            `json:"through,omitempty"`
	Expands  string            `json:"expands,omitempty"`
	LevelMap map[string]string `json:"level_map,omitempty"`
}

func checkAbstractionEncoding(data []byte, d Document) error {
	var raw struct {
		Abstraction json.RawMessage `json:"abstraction"`
		Elements    []struct {
			Abstraction json.RawMessage `json:"abstraction"`
		} `json:"elements"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if bytes.Equal(bytes.TrimSpace(raw.Abstraction), []byte("null")) {
		return fmt.Errorf("abstraction must be an object, not null; omit it for a legacy drawing")
	}
	if d.Abstraction != nil && d.Abstraction.Version != AbstractionVersion {
		return fmt.Errorf("unsupported abstraction version %d (supported: %d)", d.Abstraction.Version, AbstractionVersion)
	}
	if err := rejectNullAbstraction(raw.Abstraction, "abstraction"); err != nil {
		return err
	}
	for i, e := range raw.Elements {
		if err := rejectNullAbstraction(e.Abstraction, fmt.Sprintf("elements[%d].abstraction", i)); err != nil {
			return err
		}
		if bytes.Equal(bytes.TrimSpace(e.Abstraction), []byte("null")) {
			return fmt.Errorf("elements[%d].abstraction must be an object, not null", i)
		}
	}
	return nil
}

// Nulls have no meaning in this additive extension. Refuse them rather than
// decoding them into zero values and silently dropping authored metadata.
func rejectNullAbstraction(raw json.RawMessage, path string) error {
	if len(raw) == 0 {
		return nil
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	var visit func(any, string) error
	visit = func(v any, p string) error {
		switch x := v.(type) {
		case nil:
			return fmt.Errorf("%s: null is unsupported; omit optional metadata instead", p)
		case map[string]any:
			keys := make([]string, 0, len(x))
			for key := range x {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				if err := visit(x[key], p+"."+key); err != nil {
					return err
				}
			}
		case []any:
			for i, item := range x {
				if err := visit(item, fmt.Sprintf("%s[%d]", p, i)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return visit(value, path)
}

// Unlike finite geometry, anchors need not be below the canvas coordinate cap.
func positiveFinite(n float64) bool { return n > 0 && !math.IsNaN(n) && !math.IsInf(n, 0) }

// AbstractionReferenceWidth is independent of screen scale and fitting insets.
func (d Document) AbstractionReferenceWidth() float64 {
	if d.Viewport != nil {
		return d.Viewport.Width
	}
	return d.Width
}

func validateAbstraction(d Document, add func(string, ...any)) {
	a := d.Abstraction
	if a == nil {
		for _, e := range d.Elements {
			if e.Abstraction != nil {
				add("%s.abstraction requires document.abstraction", e.ID)
			}
		}
		return
	}
	if a.Version != AbstractionVersion {
		add("unsupported abstraction version %d (supported: %d)", a.Version, AbstractionVersion)
	}
	if len(a.Levels) < 1 || len(a.Levels) > MaxAbstractionLevels {
		add("abstraction.levels requires 1-%d levels", MaxAbstractionLevels)
	}
	seen := map[string]bool{}
	for i, level := range a.Levels {
		field := fmt.Sprintf("abstraction.levels[%d]", i)
		if !identifier.MatchString(level.ID) {
			add("%s.id must match %s", field, identifier)
		}
		if seen[level.ID] {
			add("%s.id: duplicate level %q", field, level.ID)
		}
		seen[level.ID] = true
		if strings.TrimSpace(level.Name) == "" || len([]rune(level.Name)) > MaxLabelRunes {
			add("%s.name must be nonblank and at most %d characters", field, MaxLabelRunes)
		}
		if !positiveFinite(level.Zoom) {
			add("%s.zoom must be positive and finite", field)
		}
		if i > 0 && level.Zoom <= a.Levels[i-1].Zoom {
			add("%s.zoom must strictly increase", field)
		}
		if i > 0 && positiveFinite(level.Zoom) && positiveFinite(a.Levels[i-1].Zoom) && d.AbstractionReferenceWidth()/level.Zoom >= d.AbstractionReferenceWidth()/a.Levels[i-1].Zoom {
			add("%s.zoom: derived camera widths must strictly decrease; anchors are indistinguishable or reversed", field)
		}
		if !positiveFinite(d.AbstractionReferenceWidth() / level.Zoom) {
			add("%s.zoom produces an unsafe nonfinite or zero camera width", field)
		}
	}
	validateAbstractionGraph(d, add)
	if a.InitialLevel != "" && !seen[a.InitialLevel] {
		add("abstraction.initial_level: unknown level %q", a.InitialLevel)
	}
}

func abstractionContract() map[string]any {
	return map[string]any{
		"version": AbstractionVersion, "max_levels": MaxAbstractionLevels,
		"document":         "optional abstraction {version:1, levels:[{id,name,zoom}], initial_level?:id}; levels are ordered abstract to concrete; positive finite zoom anchors strictly increase",
		"element":          "optional abstraction {from?:id, through?:id, expands?:local-element-id, level_map?:{child-level-id:host-level-id}}; omitted range spans all levels",
		"composition":      "frame range gates the whole import; absent map freezes child opening level; map every child level once to increasing distinct host levels, starting at frame.from; clamp at the last child level",
		"presentation":     "opted-in appearances use fixed detail before abstraction: suppress overview-only paint; retain detail-only paint, authored fields, imported detail and exact endpoints; disable legacy scale gates, automatic summaries and collapsed edge promotion",
		"camera":           "physical zoom is independent of semantic depth; reference width R is viewport.width or document.width; semanticZoom=R/cameraWidth; one level has constant depth zero",
		"range_operations": []string{"range-set id set:{from?,through?}; replaces both bounds, omitted bounds span the registry", "range-clear id", "expand-set id set:{expands}", "expand-clear id", "level-map-set id set:{level_map}", "level-map-clear id"},
		"level_operations": []string{"level-add id [before] set:{name,zoom}", "level-rename id set:{name}", "level-move id [before] [set:{zoom}]; omitted before appends to the end, including zoom-only edits", "level-remove id"},
		"compatibility":    "drawing version 1 and Saga version 5 unchanged; absent metadata is never injected; unsupported metadata versions fail; exact source pins are never refreshed by adoption",
	}
}

// AbstractionPrecisionWarnings reports levels whose camera is narrower than the
// canvas extent ÷ MaxZoomDepth. Browsers stop placing content precisely at
// that depth, so panning visibly jitters. It is report-only: such boards stay
// valid, and authors can enlarge the concrete levels' drawing or split the board.
func (d Document) AbstractionPrecisionWarnings() []string {
	if d.Abstraction == nil {
		return nil
	}
	var out []string
	extent := math.Max(d.Width, d.Height)
	for i, level := range d.Abstraction.Levels {
		if width := d.AbstractionReferenceWidth() / level.Zoom; positiveFinite(width) && width < extent/MaxZoomDepth {
			out = append(out, fmt.Sprintf("abstraction.levels[%d] %s: camera width %s is below %s (canvas extent ÷ %d); browsers cannot place content precisely that deep, so panning may jitter. Enlarge the more concrete levels' drawing or split the board.",
				i, level.ID, strconv.FormatFloat(width, 'g', 6, 64), strconv.FormatFloat(extent/MaxZoomDepth, 'g', 6, 64), MaxZoomDepth))
		}
	}
	return out
}
