package diagram

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
)

// AbstractionScope describes an appearance's local registry. Parent is source
// ownership, not geometric parentage. HostLevels[i] is the host position of local
// level i. Nil freezes the local opening level for imported registries.
type AbstractionScope struct {
	Mode        string             `json:"mode"`
	Path        string             `json:"path"`
	Parent      string             `json:"parent"`
	Frame       string             `json:"frame,omitempty"`
	Levels      []AbstractionLevel `json:"levels,omitempty"`
	Initial     int                `json:"initial"`
	HostLevels  []int              `json:"host_levels,omitempty"`
	FixedDetail bool               `json:"fixed_detail,omitempty"`
}

type AbstractionInstance struct {
	Decorative bool        `json:"decorative,omitempty"`
	Path       string      `json:"path"`
	Scope      string      `json:"scope"`
	Range      *LevelRange `json:"range,omitempty"`
	Expands    string      `json:"expands,omitempty"`
	From       string      `json:"from,omitempty"`
	To         string      `json:"to,omitempty"`
	Gates      []string    `json:"gates,omitempty"`
	// Membership contains painted root level IDs after suppression, endpoint
	// and frame gating. Authored membership remains in Range and the scope Levels.
	Membership []string `json:"membership"`
	Suppressed bool     `json:"suppressed,omitempty"`
}

// AbstractionScene is a bounded runtime projection. It is never stored in an
// authored drawing and carries no replacement source pins or element identities.
type AbstractionScene struct {
	Scopes      []AbstractionScope      `json:"scopes"`
	Instances   []AbstractionInstance   `json:"instances"`
	Order       []int                   `json:"order"`
	Diagnostics []AbstractionDiagnostic `json:"diagnostics,omitempty"`
}

// Abstraction returns an independent snapshot for query/browser consumers.
// Ordinary compositions without any registry return nil.
func (c *Composition) Abstraction() *AbstractionScene {
	if c.abstraction == nil {
		return nil
	}
	data, _ := json.Marshal(c.abstraction)
	var out AbstractionScene
	_ = json.Unmarshal(data, &out)
	return &out
}

func (c *Composition) compileAbstraction() error {
	enabled := c.document.Abstraction != nil
	for _, s := range c.sources {
		if s.Document != nil && s.Document.Abstraction != nil {
			enabled = true
		}
	}
	if !enabled {
		return nil
	}
	scene := &AbstractionScene{}
	scopeIndex := map[string]int{}
	docs := map[string]Document{"": c.document}
	addScope := func(path, parent, frame string, doc Document, fixed bool) {
		s := AbstractionScope{Path: path, Parent: parent, Frame: frame, FixedDetail: fixed || doc.Abstraction != nil, Mode: "legacy"}
		if s.FixedDetail {
			s.Mode = "fixed-detail"
		}
		if doc.Abstraction != nil {
			s.Mode = "root"
			if frame != "" {
				s.Mode = "frozen"
			}
		}
		if doc.Abstraction != nil {
			s.Levels = append([]AbstractionLevel{}, doc.Abstraction.Levels...)
			s.Initial = doc.Abstraction.openingIndex()
		}
		scopeIndex[path] = len(scene.Scopes)
		scene.Scopes = append(scene.Scopes, s)
		docs[path] = doc
		if s.FixedDetail {
			for _, diag := range fixedDetailDiagnostics(doc) {
				diag.Element = c.reference(path, diag.Element)
				scene.Diagnostics = append(scene.Diagnostics, diag)
			}
		}
	}
	addScope("", "", "", c.document, false)
	// The canonical index is already bounded and source-owner-first.
	for _, inst := range c.instances {
		if inst.Element.Kind != "frame" {
			continue
		}
		source := c.sources[inst.Path]
		doc := Document{}
		if source.Document != nil {
			doc = *source.Document
		}
		parent := scene.Scopes[scopeIndex[inst.scope]]
		addScope(inst.Path, inst.scope, inst.Path, doc, parent.FixedDetail)
		child := &scene.Scopes[scopeIndex[inst.Path]]
		m := inst.Element.Abstraction
		if m == nil || m.LevelMap == nil {
			continue
		}
		if len(child.Levels) == 0 {
			return fmt.Errorf("%s.abstraction.level_map: pinned source has no child registry (opaque sources have no inferred levels)", inst.Path)
		}
		if len(m.LevelMap) != len(child.Levels) {
			return fmt.Errorf("%s.abstraction.level_map: map every child level exactly once (want %d, got %d)", inst.Path, len(child.Levels), len(m.LevelMap))
		}
		host := docs[inst.scope].Abstraction
		if host == nil {
			return fmt.Errorf("%s.abstraction.level_map requires a host registry", inst.Path)
		}
		frameRange, err := host.elementRange(inst.Element)
		if err != nil {
			return err
		}
		childIDs := map[string]bool{}
		for _, l := range child.Levels {
			childIDs[l.ID] = true
		}
		keys := make([]string, 0, len(m.LevelMap))
		for key := range m.LevelMap {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if !childIDs[key] {
				return fmt.Errorf("%s.abstraction.level_map[%q]: unknown child level", inst.Path, key)
			}
		}
		previous := -1
		for i, l := range child.Levels {
			hostID, ok := m.LevelMap[l.ID]
			if !ok {
				return fmt.Errorf("%s.abstraction.level_map[%q]: missing child level", inst.Path, l.ID)
			}
			h, ok := host.levelIndex(hostID)
			if !ok {
				return fmt.Errorf("%s.abstraction.level_map[%q]: unknown host level %q", inst.Path, l.ID, hostID)
			}
			if h < frameRange.From || h > frameRange.Through {
				return fmt.Errorf("%s.abstraction.level_map[%q]: outside frame range", inst.Path, l.ID)
			}
			if i == 0 && h != frameRange.From {
				return fmt.Errorf("%s.abstraction.level_map[%q]: first mapping must equal frame.from", inst.Path, l.ID)
			}
			if h <= previous {
				return fmt.Errorf("%s.abstraction.level_map[%q]: host positions must be distinct and increasing in child order", inst.Path, l.ID)
			}
			child.Mode = "mapped"
			child.HostLevels = append(child.HostLevels, h)
			previous = h
		}
	}
	for _, inst := range c.instances {
		scope := scene.Scopes[scopeIndex[inst.scope]]
		v := AbstractionInstance{Decorative: inst.Element.Decorative, Path: inst.Path, Scope: inst.scope, From: inst.From, To: inst.To, Membership: []string{}, Suppressed: scope.FixedDetail && inst.Element.Visibility == "overview"}
		// About is not a connection endpoint dependency.
		if inst.Element.Kind != "edge" && inst.Element.Kind != "connection" {
			v.From = ""
			v.To = ""
		}
		if a := docs[inst.scope].Abstraction; a != nil {
			r, err := a.elementRange(inst.Element)
			if err != nil {
				return fmt.Errorf("%s: %w", inst.Path, err)
			}
			v.Range = &r
			if m := inst.Element.Abstraction; m != nil && m.Expands != "" {
				v.Expands = c.reference(inst.scope, m.Expands)
				target, ok := c.index[v.Expands]
				if !ok || c.instances[target].scope != inst.scope {
					return fmt.Errorf("%s.abstraction.expands: unresolved same-scope target %q", inst.Path, m.Expands)
				}
				other := c.instances[target]
				if inst.Bounds == nil || other.Bounds == nil || !containsBox(*other.Bounds, *inst.Bounds) {
					return fmt.Errorf("%s.abstraction.expands: resolved world bounds exceed target %s region", inst.Path, v.Expands)
				}
			}
		}
		for owner := inst.scope; owner != ""; owner = scene.Scopes[scopeIndex[owner]].Parent {
			v.Gates = append(v.Gates, owner)
		}
		scene.Instances = append(scene.Instances, v)
	}
	// Check dependency cycles once at compilation, rather than recursing without
	// bounds on every camera tick. Endpoints may precede or follow connections.
	index := scene.instanceIndex()
	state := map[string]int{}
	var visit func(string) error
	visit = func(path string) error {
		if state[path] == 1 {
			return fmt.Errorf("%s: cyclic abstraction endpoint/source gate dependency", path)
		}
		if state[path] == 2 {
			return nil
		}
		state[path] = 1
		i, ok := index[path]
		if !ok {
			return fmt.Errorf("%s: missing abstraction instance", path)
		}
		v := scene.Instances[i]
		for _, p := range append(append([]string{}, v.Gates...), v.From, v.To) {
			if p != "" {
				if err := visit(p); err != nil {
					return err
				}
			}
		}
		state[path] = 2
		scene.Order = append(scene.Order, i)
		return nil
	}
	for _, v := range scene.Instances {
		if err := visit(v.Path); err != nil {
			return err
		}
	}
	// Stable-state overlap across root anchors. On a registry-free host, child
	// registries are frozen and the sole check is the current opening state.
	count := max(1, len(scene.Scopes[0].Levels))
	overlap := make([]bool, len(scene.Instances))
	presentedOverlap := make([]bool, len(scene.Instances))
	for depth := 0; depth < count; depth++ {
		structural := scene.stableMembership(float64(depth), false)
		presented := scene.stableMembership(float64(depth), true)
		for i, v := range scene.Instances {
			overlap[i] = overlap[i] || structural[v.Path]
			if presented[v.Path] {
				presentedOverlap[i] = true
				if len(scene.Scopes[0].Levels) > 0 {
					scene.Instances[i].Membership = append(scene.Instances[i].Membership, scene.Scopes[0].Levels[depth].ID)
				}
			}
		}
	}
	// Suppression changes presentation, not whether legacy references are valid.
	for i, v := range scene.Instances {
		if v.From != "" && v.To != "" && !v.Suppressed && overlap[i] && !presentedOverlap[i] {
			scene.Diagnostics = append(scene.Diagnostics, AbstractionDiagnostic{Element: v.Path, Field: "endpoints", Message: "fixed detailed presentation suppresses this connection through an endpoint or source frame; authored references remain saved"})
		}
	}
	// A frozen source is still a valid reusable multi-level drawing. Validate
	// its internal links across its own semantic domain, rather than rejecting
	// links intentionally inactive at the frozen opening. Host links into that
	// source still use the host domain and the actual frozen depth.
	domains := map[string][]int{}
	for i, v := range scene.Instances {
		if v.From == "" || v.To == "" {
			continue
		}
		domain := v.Scope
		for domain != "" {
			scope := scene.Scopes[scopeIndex[domain]]
			if len(scope.Levels) > 0 && len(scope.HostLevels) == 0 {
				break
			}
			domain = scope.Parent
		}
		if domain != "" {
			domains[domain] = append(domains[domain], i)
		}
	}
	for domain, indices := range domains {
		for _, i := range indices {
			overlap[i] = false
		}
		for depth := 0; depth < len(scene.Scopes[scopeIndex[domain]].Levels); depth++ {
			active := scene.membershipInDomain(float64(depth), domain, false)
			for _, i := range indices {
				overlap[i] = overlap[i] || active[scene.Instances[i].Path]
			}
		}
	}
	for i, v := range scene.Instances {
		if v.From != "" && v.To != "" && !overlap[i] {
			return fmt.Errorf("%s.abstraction: permitted range has no overlap with both resolved endpoints %s and %s after frame gates", v.Path, v.From, v.To)
		}
	}
	c.abstraction = scene
	return nil
}
func (s *AbstractionScene) instanceIndex() map[string]int {
	out := make(map[string]int, len(s.Instances))
	for i, v := range s.Instances {
		out[v.Path] = i
	}
	return out
}

// LocalDepths resolves nested maps in source-owner order. Frozen registries use
// their opening index; a one-level registry is always zero.
func (s *AbstractionScene) LocalDepths(rootDepth float64) map[string]float64 {
	return s.localDepthsInDomain(rootDepth, "")
}
func (s *AbstractionScene) localDepthsInDomain(rootDepth float64, domain string) map[string]float64 {
	out := map[string]float64{}
	for i, v := range s.Scopes {
		depth := float64(v.Initial)
		if v.Path == domain {
			depth = rootDepth
		} else if i == 0 {
			depth = float64(v.Initial)
		} else if len(v.HostLevels) > 0 {
			depth = mappedDepth(out[v.Parent], v.HostLevels)
		}
		if len(v.Levels) > 0 {
			depth = math.Max(0, math.Min(float64(len(v.Levels)-1), depth))
		} else {
			depth = 0
		}
		out[v.Path] = depth
	}
	return out
}
func mappedDepth(host float64, anchors []int) float64 {
	if len(anchors) < 2 || host <= float64(anchors[0]) {
		return 0
	}
	for i := 1; i < len(anchors); i++ {
		if host <= float64(anchors[i]) {
			return float64(i-1) + (host-float64(anchors[i-1]))/float64(anchors[i]-anchors[i-1])
		}
	}
	return float64(len(anchors) - 1)
}
func (s *AbstractionScene) stableMembership(depth float64, suppressLegacy bool) map[string]bool {
	return s.membershipInDomain(depth, "", suppressLegacy)
}
func (s *AbstractionScene) membershipInDomain(depth float64, domain string, suppressLegacy bool) map[string]bool {
	local := s.localDepthsInDomain(depth, domain)
	index := s.instanceIndex()
	out := map[string]bool{}
	seen := map[string]bool{}
	var active func(string) bool
	active = func(path string) bool {
		if seen[path] {
			return out[path]
		}
		seen[path] = true
		v := s.Instances[index[path]]
		yes := !suppressLegacy || !v.Suppressed
		if v.Range != nil {
			n := int(math.Floor(local[v.Scope] + .5))
			yes = yes && n >= v.Range.From && n <= v.Range.Through
		}
		for _, gate := range v.Gates {
			if domain != "" && (gate == domain || strings.HasPrefix(domain, gate+"/")) {
				continue
			}
			yes = active(gate) && yes
		}
		for _, p := range []string{v.From, v.To} {
			if p != "" {
				yes = active(p) && yes
			}
		}
		out[path] = yes
		return yes
	}
	for _, v := range s.Instances {
		active(v.Path)
	}
	return out
}
