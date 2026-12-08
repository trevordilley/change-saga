package diagram

import "regexp"

var prototypeTarget = regexp.MustCompile(`^urn:change-saga:[A-Za-z0-9][A-Za-z0-9._-]{0,127}:prototype:[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
var prototypeDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func validatePrototype(e Element, fail func(string, ...any)) {
	if e.Decorative || e.Source == nil || !prototypeTarget.MatchString(e.Source.Target) || !prototypeDigest.MatchString(e.Source.Revision) || e.Source.Element != "" || e.Source.Relationship != "" {
		fail("prototype requires a semantic canonical prototype source target and exact sha256 content digest without selectors")
	}
	if e.Width < 240 || e.Height < 180 {
		fail("prototype needs width >= 240 and height >= 180 for its controls")
	}
	if e.Shape != "" {
		fail("prototype does not take a shape")
	}
}

// A portable drawing carries a cheap authored preview, never executable HTML.
// Only the whiteboard reader can mount a sandbox after explicit activation.
func (r *renderer) prototypePreview(e Element, style Style, g *node) error {
	paint(g.add("rect", "width", num(e.Width), "height", num(e.Height), "rx", "6"), style)
	if err := r.text(g, e.Label, Box{X: 20, Y: 20, Width: e.Width - 40, Height: 60}, style.FontSize, style.Ink, true, "start"); err != nil {
		return err
	}
	if err := r.text(g, e.Summary, Box{X: 20, Y: 90, Width: e.Width - 40, Height: e.Height - 142}, 18, style.Ink, true, "start"); err != nil {
		return err
	}
	return r.text(g, "Prototype · focus to explore", Box{X: 20, Y: e.Height - 40, Width: e.Width - 40, Height: 28}, 16, style.Ink, false, "start")
}
