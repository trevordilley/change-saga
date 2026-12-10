package diagram

import (
	"fmt"
	"strings"
)

func prepareAbstractionRender(d Document, options Options, c *Composition, scope string) (*Composition, Options, bool, error) {
	if scope == "" && options.Level != "" {
		if options.Interactive {
			return nil, options, false, fmt.Errorf("selected level is only supported in static output")
		}
		root := d
		if c != nil {
			root = c.document
		}
		found := false
		if root.Abstraction != nil {
			for _, level := range root.Abstraction.Levels {
				found = found || level.ID == options.Level
			}
		}
		if !found {
			return nil, options, false, fmt.Errorf("unknown root abstraction level %q", options.Level)
		}
	}
	if c == nil && d.Abstraction != nil {
		var err error
		c, err = ResolveComposition(d, nil)
		if err != nil {
			return nil, options, false, err
		}
	}
	fixed := d.Abstraction != nil
	if c == nil || c.abstraction == nil {
		return c, options, fixed, nil
	}
	for _, s := range c.abstraction.Scopes {
		if s.Path == scope {
			fixed = s.FixedDetail
			break
		}
	}
	if options.projection == nil {
		depth := 0.0
		if c.document.Abstraction != nil {
			depth = float64(c.document.Abstraction.openingIndex())
			if options.Level != "" {
				for i, level := range c.document.Abstraction.Levels {
					if level.ID == options.Level {
						depth = float64(i)
					}
				}
			}
		}
		options.projection = map[string]ProjectedInstance{}
		for _, p := range c.abstraction.Project(depth, !options.Interactive) {
			options.projection[p.Path] = p
		}
	}
	return c, options, fixed, nil
}
func (r *renderer) abstractionPaint(e Element, g *node) {
	if !r.fixedDetail {
		return
	}
	path := joinInstance(r.scope, elementPath(r.doc, e))
	g.set("data-abstraction-representation", path)
	g.set("data-abstraction-fixed-detail", "true")
	g.set("data-abstraction-scope", r.scope)
	if p, ok := r.options.projection[path]; ok {
		g.set("opacity", num(p.Opacity))
		interactive := p.Interactive && !e.Decorative
		g.set("data-abstraction-interactive", boolString(interactive))
		if !interactive {
			g.set("aria-hidden", "true")
			g.set("pointer-events", "none")
		}
	}
	if r.composition != nil && r.composition.abstraction != nil {
		v := r.composition.abstraction.Instances[r.composition.index[path]]
		g.set("data-abstraction-membership", strings.Join(v.Membership, ","))
	}
}
func boolString(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
