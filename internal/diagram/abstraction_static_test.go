package diagram

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAbstractionStaticSelectedAnchors(t *testing.T) {
	d := expansionDoc()
	d.Elements[len(d.Elements)-1].Head = "arrow"
	d.Abstraction.InitialLevel = "detail"
	before, _ := Encode(d)
	for _, level := range d.Abstraction.Levels {
		svg, err := Render(d, Options{Title: "Selected anchor", Level: level.ID})
		if err != nil {
			t.Fatal(err)
		}
		again, err := Render(d, Options{Title: "Selected anchor", Level: level.ID})
		if err != nil || !bytes.Equal(svg, again) {
			t.Fatal("nondeterministic output", err)
		}
		comp, err := ResolveComposition(d, nil)
		if err != nil {
			t.Fatal(err)
		}
		depth := 0
		for i, l := range d.Abstraction.Levels {
			if l.ID == level.ID {
				depth = i
			}
		}
		attrs := svgAttributes(t, svg)
		for _, p := range comp.Abstraction().Project(float64(depth), true) {
			instance := comp.instances[comp.index[p.Path]]
			_, present := attrs[instance.Element.ID]
			if present != (p.Opacity > 0) {
				t.Fatalf("%s/%s: presence=%v opacity=%v", level.ID, p.Path, present, p.Opacity)
			}
		}
		if depth < 2 && strings.Contains(string(svg), "<marker") {
			t.Fatal("inactive edge marker retained")
		}
		// Golden files cover serialized labels, exact endpoints and surviving transforms.
		path := filepath.Join("testdata", "abstraction-static-"+level.ID+".svg")
		if os.Getenv("UPDATE_ABSTRACTION_GOLDENS") == "1" {
			if err := os.WriteFile(path, svg, 0600); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(want, svg) {
			t.Fatalf("%s golden differs", level.ID)
		}
	}
	defaultSVG, err := Render(d, Options{})
	if err != nil {
		t.Fatal(err)
	}
	explicit, err := Render(d, Options{Level: "detail"})
	if err != nil || !bytes.Equal(defaultSVG, explicit) {
		t.Fatal("default did not select initial level", err)
	}
	after, _ := Encode(d)
	if !bytes.Equal(before, after) {
		t.Fatal("render mutated authored data")
	}
	for _, opts := range []Options{{Level: "missing"}, {Level: "detail", Interactive: true}} {
		if _, err := Render(d, opts); err == nil {
			t.Fatal("invalid selection accepted")
		}
	}
	d.Abstraction = nil
	for i := range d.Elements {
		d.Elements[i].Abstraction = nil
	}
	if _, err := Render(d, Options{Level: "detail"}); err == nil {
		t.Fatal("selection invented registry on legacy source")
	}
}

func TestAbstractionStaticMappedAndFrozenSources(t *testing.T) {
	h, c := mappedFixture()
	comp, err := ResolveComposition(h, func(SourceReference) (ResolvedSource, error) { return ResolvedSource{Document: &c}, nil })
	if err != nil {
		t.Fatal(err)
	}
	for i, level := range h.Abstraction.Levels {
		data, err := comp.Render(Options{Level: level.ID})
		if err != nil {
			t.Fatal(err)
		}
		attrs := svgAttributes(t, data)
		present := map[string]bool{}
		for _, a := range attrs {
			if a["data-abstraction-representation"] != "" {
				present[a["data-abstraction-representation"]] = true
			}
		}
		for _, p := range comp.Abstraction().Project(float64(i), true) {
			if present[p.Path] != (p.Opacity > 0) {
				t.Fatalf("%s/%s: presence=%v opacity=%v", level.ID, p.Path, present[p.Path], p.Opacity)
			}
		}
		if strings.Contains(string(data), `opacity="0"`) {
			t.Fatal("inactive paint leaked into selected output")
		}
	}
	// A one-level host freezes/imports correctly and has one deterministic anchor.
	h.Abstraction.Levels = h.Abstraction.Levels[:1]
	h.Abstraction.InitialLevel = ""
	for i := range h.Elements {
		h.Elements[i].Abstraction = nil
	}
	one, err := ResolveComposition(h, func(SourceReference) (ResolvedSource, error) { return ResolvedSource{Document: &c}, nil })
	if err != nil {
		t.Fatal(err)
	}
	a, err := one.Render(Options{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := one.Render(Options{Level: h.Abstraction.Levels[0].ID})
	if err != nil || !bytes.Equal(a, b) {
		t.Fatal("single-level selection differs", err)
	}
}

func TestAbstractionStaticGappedMapIsDiscrete(t *testing.T) {
	h, child := mappedFixture()
	h.Abstraction.InitialLevel = "detail"
	h.Elements[1].Abstraction.LevelMap["system"] = "code"
	comp, err := ResolveComposition(h, func(SourceReference) (ResolvedSource, error) { return ResolvedSource{Document: &child}, nil })
	if err != nil {
		t.Fatal(err)
	}
	data, err := comp.Render(Options{Level: "detail"})
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, attrs := range svgAttributes(t, data) {
		paths[attrs["data-abstraction-representation"]] = true
	}
	if paths["mapped/outer"] || !paths["mapped/inner"] || strings.Contains(string(data), `opacity="0.5"`) {
		t.Fatal("static gapped map faded instead of choosing the incoming local representation")
	}
	// A root anchor may lie between mapped child anchors. Static output follows
	// the shared discrete/reduced-motion projection; normal interactive travel
	// can still fade continuously through that local midpoint.
	if comp.Abstraction().LocalDepths(2)["mapped"] != .5 {
		t.Fatal("fixture did not exercise a local midpoint")
	}
}
