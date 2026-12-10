package diagram

import (
	"fmt"
	"sort"
)

// LevelRange is a compiled inclusive interval, never persisted into source.
type LevelRange struct {
	From    int `json:"from"`
	Through int `json:"through"`
}

func (a *Abstraction) levelIndex(id string) (int, bool) {
	for i, l := range a.Levels {
		if l.ID == id {
			return i, true
		}
	}
	return 0, false
}
func (a *Abstraction) openingIndex() int {
	if i, ok := a.levelIndex(a.InitialLevel); ok {
		return i
	}
	return 0
}
func (a *Abstraction) elementRange(e Element) (LevelRange, error) {
	r := LevelRange{0, len(a.Levels) - 1}
	if e.Abstraction == nil {
		return r, nil
	}
	for _, f := range []struct {
		name, id string
		dest     *int
	}{{"from", e.Abstraction.From, &r.From}, {"through", e.Abstraction.Through, &r.Through}} {
		if f.id == "" {
			continue
		}
		i, ok := a.levelIndex(f.id)
		if !ok {
			return r, fmt.Errorf("%s.abstraction.%s: unknown level %q", e.ID, f.name, f.id)
		}
		*f.dest = i
	}
	if r.From > r.Through {
		return r, fmt.Errorf("%s.abstraction: from follows through", e.ID)
	}
	return r, nil
}

func validateAbstractionGraph(d Document, add func(string, ...any)) {
	a := d.Abstraction
	if a == nil || len(a.Levels) == 0 {
		return
	}
	byID := map[string]Element{}
	ranges := map[string]LevelRange{}
	for _, e := range d.Elements {
		byID[e.ID] = e
		r, err := a.elementRange(e)
		if err != nil {
			add("%v", err)
		} else {
			ranges[e.ID] = r
		}
	}
	for _, e := range d.Elements {
		if m := e.Abstraction; m != nil {
			if m.LevelMap != nil {
				if e.Kind != "frame" {
					add("%s.abstraction.level_map: only frames map child levels", e.ID)
				}
				if len(m.LevelMap) == 0 || len(m.LevelMap) > MaxAbstractionLevels {
					add("%s.abstraction.level_map requires 1-%d child mappings", e.ID, MaxAbstractionLevels)
				}
				keys := make([]string, 0, len(m.LevelMap))
				for k := range m.LevelMap {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				seen := map[string]bool{}
				for _, child := range keys {
					host := m.LevelMap[child]
					if !identifier.MatchString(child) {
						add("%s.abstraction.level_map[%q]: invalid child level ID", e.ID, child)
					}
					i, ok := a.levelIndex(host)
					if !ok {
						add("%s.abstraction.level_map[%q]: unknown host level %q", e.ID, child, host)
					} else if r, valid := ranges[e.ID]; valid && (i < r.From || i > r.Through) {
						add("%s.abstraction.level_map[%q]: host level %q outside frame range", e.ID, child, host)
					}
					if seen[host] {
						add("%s.abstraction.level_map[%q]: duplicate host level %q", e.ID, child, host)
					}
					seen[host] = true
				}
			}
			if m.Expands != "" {
				target, ok := byID[m.Expands]
				if !ok {
					add("%s.abstraction.expands: unknown same-document target %q", e.ID, m.Expands)
					continue
				}
				if e.ID == target.ID {
					add("%s.abstraction.expands: self-expansion", e.ID)
				}
				childRange, childOK := ranges[e.ID]
				targetRange, targetOK := ranges[target.ID]
				if childOK && targetOK && (childRange.From <= targetRange.From || targetRange.Through+1 != childRange.From) {
					add("%s.abstraction.expands: target %s must end immediately before child from (adjacent replacement, no gap or overlap)", e.ID, target.ID)
				}
				if !expansionRepresentation(e) || !expansionRepresentation(target) {
					add("%s.abstraction.expands: %s and %s require known bounded representations", e.ID, e.ID, target.ID)
				} else {
					x, y := origin(d, e.ID)
					tx, ty := origin(d, target.ID)
					if !containsBox(Box{tx, ty, target.Width, target.Height}, Box{x, y, e.Width, e.Height}) {
						add("%s.abstraction.expands: representation lies outside target %s region", e.ID, target.ID)
					}
				}
			}
		}
		// Cross-document connection paths need the canonical composition index.
		if e.Kind == "edge" || e.Kind == "connection" {
			r, ok := ranges[e.ID]
			if !ok {
				continue
			}
			local := true
			for _, id := range []string{e.From, e.To} {
				if endpoint, exists := ranges[id]; exists {
					r.From = max(r.From, endpoint.From)
					r.Through = min(r.Through, endpoint.Through)
				} else {
					local = false
				}
			}
			if local && r.From > r.Through {
				add("%s.abstraction: permitted range has no overlap with both endpoints %s and %s", e.ID, e.From, e.To)
			}
		}
	}
	// Walk semantic links independently of geometric ancestry; bounded by elements.
	state := map[string]int{}
	var visit func(string)
	visit = func(id string) {
		if state[id] == 1 {
			add("%s.abstraction.expands: expansion cycle", id)
			return
		}
		if state[id] == 2 {
			return
		}
		state[id] = 1
		if e, ok := byID[id]; ok && e.Abstraction != nil && e.Abstraction.Expands != "" {
			visit(e.Abstraction.Expands)
		}
		state[id] = 2
	}
	for _, e := range d.Elements {
		visit(e.ID)
	}
}

func expansionRepresentation(e Element) bool {
	return e.Kind != "edge" && e.Kind != "connection" && e.Width > 0 && e.Height > 0 && finite(e.Width) && finite(e.Height)
}

// SVG coordinates are rounded to thousandths; allow no larger geometry drift.
const abstractionBoundsTolerance = .001

func containsBox(outer, inner Box) bool {
	return inner.X >= outer.X-abstractionBoundsTolerance && inner.Y >= outer.Y-abstractionBoundsTolerance && inner.X+inner.Width <= outer.X+outer.Width+abstractionBoundsTolerance && inner.Y+inner.Height <= outer.Y+outer.Height+abstractionBoundsTolerance
}

// AbstractionDiagnostic discloses legacy automatic controls disabled in an
// opted-in appearance. It is advisory: saved fields remain untouched.
type AbstractionDiagnostic struct {
	Element string `json:"element"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (d Document) AbstractionDiagnostics() []AbstractionDiagnostic {
	if d.Abstraction == nil {
		return nil
	}
	return fixedDetailDiagnostics(d)
}
func fixedDetailDiagnostics(d Document) []AbstractionDiagnostic {
	var out []AbstractionDiagnostic
	for _, e := range d.Elements {
		add := func(field, message string) { out = append(out, AbstractionDiagnostic{e.ID, field, message}) }
		if e.Visibility != "" {
			add("visibility", "automatic overview/detail visibility is inactive; fixed detailed paint precedes abstraction ranges")
		}
		if e.DetailScale != 0 {
			add("detail_scale", "automatic frame threshold is inactive; imported detail follows the frame range")
		}
		if e.Summary != "" {
			add("summary", "automatic summary switching is inactive in fixed detailed presentation")
		}
		if len(e.Fields) > 0 {
			add("fields", "automatic field switching is inactive; retain authored detailed fields")
		}
		if e.Decorative {
			add("decorative", "automatic scale-based decoration switching is inactive")
		}
	}
	return out
}
