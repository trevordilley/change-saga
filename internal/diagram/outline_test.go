package diagram

import (
	"strings"
	"testing"
)

// A three-level board: a summary card expands into a section with two
// components and a relationship; one component expands into a two-step flow.
func outlineFixture(t *testing.T) *Composition {
	t.Helper()
	d := New()
	d.Width, d.Height = 4000, 2000
	d.Abstraction = &Abstraction{Version: 1, InitialLevel: "overview", Levels: []AbstractionLevel{
		{ID: "overview", Name: "Overview", Zoom: 1}, {ID: "sections", Name: "Sections", Zoom: 2}, {ID: "internals", Name: "Internals", Zoom: 4}}}
	d.Elements = []Element{
		{ID: "card", Kind: "node", Shape: "rect", Label: "Checkout", X: 0, Y: 0, Width: 2000, Height: 1000, Style: "normal", Note: "Turns a cart into an order.", Abstraction: &ElementAbstraction{Through: "overview"}},
		{ID: "section", Kind: "node", Shape: "rect", Label: "Checkout", X: 0, Y: 0, Width: 2000, Height: 1000, Style: "normal", Abstraction: &ElementAbstraction{From: "sections", Expands: "card"}},
		{ID: "api", Kind: "node", Shape: "rect", Label: "API", X: 100, Y: 200, Width: 800, Height: 600, Style: "normal", Abstraction: &ElementAbstraction{From: "sections", Through: "sections"}},
		{ID: "api-inside", Kind: "node", Shape: "rect", Label: "API", X: 100, Y: 200, Width: 800, Height: 600, Style: "normal", Abstraction: &ElementAbstraction{From: "internals", Expands: "api"}},
		{ID: "store", Kind: "node", Shape: "rect", Label: "Order store", X: 1100, Y: 200, Width: 800, Height: 600, Style: "normal", Abstraction: &ElementAbstraction{From: "sections"}},
		{ID: "api-store", Kind: "edge", From: "api", To: "store", Label: "writes", LabelBox: &Box{X: 940, Y: 460, Width: 120, Height: 30}, Points: []Point{{X: 900, Y: 500}, {X: 1100, Y: 500}}, Style: "normal", Abstraction: &ElementAbstraction{From: "sections", Through: "sections"}},
		{ID: "validate", Kind: "node", Shape: "rect", Label: "Validate", X: 150, Y: 400, Width: 300, Height: 200, Style: "normal", Abstraction: &ElementAbstraction{From: "internals"}},
		{ID: "persist", Kind: "node", Shape: "rect", Label: "Persist", X: 550, Y: 400, Width: 300, Height: 200, Style: "normal", Abstraction: &ElementAbstraction{From: "internals"}},
		{ID: "flow", Kind: "edge", From: "validate", To: "persist", Points: []Point{{X: 450, Y: 500}, {X: 550, Y: 500}}, Style: "normal", Abstraction: &ElementAbstraction{From: "internals"}},
	}
	if err := d.Validate(); err != nil {
		t.Fatalf("fixture invalid: %v", err)
	}
	c, err := ResolveComposition(d, func(SourceReference) (ResolvedSource, error) { return ResolvedSource{}, nil })
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func find(list []*OutlineConcept, id string) *OutlineConcept {
	for _, c := range list {
		if c.ID == id {
			return c
		}
		if found := find(c.Children, id); found != nil {
			return found
		}
	}
	return nil
}

func TestOutlineMergesRepresentationsAndNestsByContainment(t *testing.T) {
	o, err := outlineFixture(t).Outline(OutlineOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Concepts) != 1 || o.Concepts[0].ID != "card" {
		t.Fatalf("the card is the only root concept: %+v", o.Concepts)
	}
	card := o.Concepts[0]
	if strings.Join(card.Paths, ",") != "card,section" || strings.Join(card.Levels, ",") != "overview,sections,internals" {
		t.Errorf("card representations not merged: %v %v", card.Paths, card.Levels)
	}
	api := find(o.Concepts, "api")
	if api == nil || strings.Join(api.Paths, ",") != "api,api-inside" || find(card.Children, "api") == nil {
		t.Fatalf("api must merge its representations under the card: %+v", api)
	}
	if find(api.Children, "validate") == nil || find(api.Children, "persist") == nil {
		t.Error("the flow parts must nest inside the component they detail")
	}
	if len(api.Relations) != 1 || api.Relations[0].From != "validate" || api.Relations[0].To != "persist" {
		t.Errorf("the flow belongs to the component: %+v", api.Relations)
	}
	if len(card.Relations) != 1 || card.Relations[0].Label != "writes" {
		t.Errorf("api → store belongs to the card that contains both: %+v", card.Relations)
	}
	if o.LevelCounts["overview"] != 1 || o.LevelCounts["internals"] != 5 {
		t.Errorf("level counts: %v", o.LevelCounts)
	}
}

func TestOutlineReadsOneLevelOrOneInside(t *testing.T) {
	c := outlineFixture(t)
	overview, err := c.Outline(OutlineOptions{Level: "overview"})
	if err != nil {
		t.Fatal(err)
	}
	if len(overview.Concepts) != 1 || len(overview.Concepts[0].Children) != 0 || overview.Concepts[0].Note == "" {
		t.Errorf("overview shows only the card with its note: %+v", overview.Concepts)
	}
	sections, _ := c.Outline(OutlineOptions{Level: "sections"})
	if find(sections.Concepts, "validate") != nil || find(sections.Concepts, "store") == nil {
		t.Error("a level keeps only what is painted there")
	}
	inside, err := c.Outline(OutlineOptions{Inside: "api-inside"})
	if err != nil {
		t.Fatal(err)
	}
	if len(inside.Concepts) != 1 || inside.Concepts[0].ID != "api" || len(inside.Concepts[0].Children) != 2 {
		t.Errorf("inside reads one concept's subtree from any of its paths: %+v", inside.Concepts)
	}
	if _, err := c.Outline(OutlineOptions{Level: "nope"}); err == nil || !strings.Contains(err.Error(), "overview, sections, internals") {
		t.Errorf("unknown level names the board's levels: %v", err)
	}
	var text strings.Builder
	overview.WriteText(&text, "whiteboard describe --id board")
	for _, want := range []string{`overview "Overview" (1)`, "- Checkout [node] card → section", "Turns a cart into an order.", "▸ 4 more inside at sections, internals: --inside card", "Next: whiteboard describe --id board --level sections (3 concepts), or --inside card (4 inside)."} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("text outline lacks %q:\n%s", want, text.String())
		}
	}
}
