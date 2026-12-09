package diagram

import "strings"

func prepareAbstractionRender(d Document, options Options, c *Composition, scope string) (*Composition, Options, bool, error) {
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
