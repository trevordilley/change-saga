package diagram

import (
	"math"
	"regexp"
	"strings"
)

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
	if !finite(e.ViewportWidth) || e.ViewportWidth != 0 && (e.ViewportWidth < MinPrototypeViewport || e.ViewportWidth > MaxPrototypeViewport) {
		fail("viewport_width must be %d-%d CSS pixels, or omitted", MinPrototypeViewport, MaxPrototypeViewport)
	}
}

// A prototype page lays out between a small phone and a very wide desktop.
const (
	MinPrototypeViewport = 200
	MaxPrototypeViewport = 4000
)

// A portable drawing carries a cheap authored preview, never executable HTML.
// Only the whiteboard reader can mount a sandbox when its node is visible.
func (r *renderer) prototypePreview(e Element, style Style, g *node) error {
	// The preview's metrics grow with its style above the largest font the
	// fixed layout could ever fit (48 × lineHeight = 60), so large boards get a
	// proportional preview and every existing drawing renders unchanged.
	k := math.Max(1, style.FontSize/48)
	paint(g.add("rect", "width", num(e.Width), "height", num(e.Height), "rx", num(6*k)), style)
	if err := r.text(g, e.Label, Box{X: 20 * k, Y: 20 * k, Width: e.Width - 40*k, Height: 60 * k}, style.FontSize, style.Ink, true, "start"); err != nil {
		return err
	}
	if err := r.text(g, e.Summary, Box{X: 20 * k, Y: 90 * k, Width: e.Width - 40*k, Height: e.Height - 142*k}, 18*k, style.Ink, true, "start"); err != nil {
		return err
	}
	return r.text(g, "Prototype · focus to explore", Box{X: 20 * k, Y: e.Height - 40*k, Width: e.Width - 40*k, Height: 28 * k}, 16*k, style.Ink, false, "start")
}

// prototypeContract exposes the complete authoring path without a network lookup.
// The example's zero digest is deliberately a placeholder; authors replace it
// with the registered definition pin returned by query prototype.
func prototypeContract() map[string]any {
	return map[string]any{
		"kind":                 "prototype",
		"query":                "change-saga query prototype --saga PATH --prototype ID|URN [--repo PATH]",
		"source_mapping":       map[string]string{"source.target": "data.prototype.target", "source.revision": "data.prototype.content_digest"},
		"pin":                  "exact registered definition digest; not source.content_digest (HTML package hash) or a repository commit; never substitute current content",
		"minimum_geometry":     map[string]int{"width": 240, "height": 180},
		"viewport_width":       "optional CSS width (200-4000) the page lays out at, such as 390 for a phone or 1280 for a desktop; the panel keeps the element's proportions and scales to its board box. Set it on boards drawn at large sizes; omitted lays out at the box's board width",
		"recommended_geometry": map[string]int{"width": 900, "height": 650},
		"selectors":            "no shape, source.element or source.relationship; same-Saga prototype target; not decorative",
		"whiteboard_reader": map[string]any{
			"automatic": true, "activation_required": false, "zoom_threshold_required": false, "multiple_visible_frames": true,
			"supported_sources": []string{"html", "repo"}, "external_providers": "external/embed sources stay link-out only",
			"visible_state":  "pan/zoom preserves frame identity and app state while visible",
			"offscreen":      "unload; re-entry starts automatically with a fresh session",
			"navigation":     "Navigate canvas routes input over live apps without resetting them",
			"open_prototype": "canonical full prototype page at the exact saved definition pin, with story/criterion annotations",
		},
		"other_diagrams":   "static portable preview",
		"publication":      "add the element to the complete document; whiteboard publish --id ID --from FILE|- PATH replaces that document; whiteboard check --id ID PATH validates its pins",
		"example_pin":      "replace the example target and zero digest with the query result before publishing",
		"example_document": Document{Version: Version, Width: 1280, Height: 900, Elements: []Element{{ID: "checkout", Kind: "prototype", Label: "Checkout", Summary: "A registered prototype running inside its architecture.", X: 200, Y: 150, Width: 900, Height: 650, Style: "primary", Source: &SourceReference{Target: "urn:change-saga:example:prototype:checkout", Revision: "sha256:" + strings.Repeat("0", 64)}}}},
	}
}
