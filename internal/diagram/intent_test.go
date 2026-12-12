package diagram

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const intentStory = "urn:change-saga:Test.Saga:story:Story_1"

func intentDocument() Document {
	return Document{Version: 1, Width: 900, Height: 600, Elements: []Element{
		{ID: "child", Kind: "node", Shape: "rect", Parent: "section", Label: "Child", Style: "normal", Width: 100, Height: 60, Stories: []string{intentStory}},
		{ID: "override", Kind: "node", Shape: "rect", Parent: "section", Label: "Override", Style: "normal", X: 200, Width: 100, Height: 60, Intent: "implemented", Record: intentStory},
		{ID: "section", Kind: "group", Shape: "section", Label: "Section", Style: "normal", Width: 600, Height: 300, Intent: "proposed"},
		{ID: "plain", Kind: "node", Shape: "rect", Label: "Plain", Style: "normal", X: 650, Width: 100, Height: 60, CriterionLinks: []CriterionLink{{Criterion: intentStory + ":criterion:read"}}},
		{ID: "link", Kind: "edge", Style: "normal", Stories: []string{intentStory}, From: "child", To: "override", Points: []Point{{100, 30}, {200, 30}}},
	}}
}
func TestIntentValidationAndSchema(t *testing.T) {
	schema := compileSchema(t)
	for _, tc := range []struct {
		name   string
		change func(*Element)
		valid  bool
	}{
		{"optional", func(e *Element) { e.Intent = ""; e.Stories = nil }, true},
		{"implemented", func(e *Element) { e.Intent = "implemented" }, true},
		{"invalid intent", func(e *Element) { e.Intent = "accepted" }, false},
		{"unspecified is omission", func(e *Element) { e.Intent = "unspecified" }, false},
		{"invalid story", func(e *Element) { e.Stories = []string{"story:read"} }, false},
		{"revision is not story", func(e *Element) { e.Stories = []string{intentStory + ":revision:r1"} }, false},
		{"duplicates", func(e *Element) { e.Stories = []string{intentStory, intentStory} }, false},
		{"decorative intent", func(e *Element) { e.Decorative = true; e.Intent = "proposed" }, false},
		{"decorative stories", func(e *Element) { e.Decorative = true; e.Intent = ""; e.Stories = []string{intentStory} }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := intentDocument()
			d.Elements = d.Elements[:1]
			d.Elements[0].Parent = ""
			tc.change(&d.Elements[0])
			err := d.Validate()
			if (err == nil) != tc.valid {
				t.Fatalf("validation: %v", err)
			}
			data, _ := json.Marshal(d)
			var v any
			json.Unmarshal(data, &v)
			if err := schema.Validate(v); (err == nil) != tc.valid {
				t.Fatalf("schema: %v", err)
			}
		})
	}
}
func TestIntentInheritanceAndOutlineFilters(t *testing.T) {
	d := intentDocument()
	m := DocumentMetadata(d)
	if m["child"].Intent != "proposed" || m["override"].Intent != "implemented" || m["plain"].Intent != "unspecified" {
		t.Fatal(m)
	}
	for _, id := range []string{"child", "override", "plain"} {
		if !reflect.DeepEqual(m[id].Stories, []string{intentStory}) {
			t.Fatal(m[id])
		}
	}
	if len(m["section"].Stories) != 0 {
		t.Fatal("inherited stories")
	}
	for _, tc := range []struct {
		filter Filter
		ids    []string
	}{
		{Filter{Stories: []string{intentStory}}, []string{"child", "override", "plain", "link"}},
		{Filter{Stories: []string{intentStory}, Intents: []string{"proposed"}}, []string{"child"}},
		{Filter{Intents: []string{"implemented", "unspecified"}}, []string{"override", "plain"}},
		{Filter{Stories: []string{"urn:change-saga:test:story:other"}}, []string{}},
	} {
		got := DescribeFiltered(d, 0, 100, tc.filter)
		ids := []string{}
		for _, e := range got.Elements {
			ids = append(ids, e.ID)
		}
		if !reflect.DeepEqual(ids, tc.ids) {
			t.Fatalf("%+v: %v", tc.filter, ids)
		}
	}
	page := DescribeFiltered(d, 1, 1, Filter{Stories: []string{intentStory}})
	if page.Total != 4 || page.Elements[0].ID != "override" || !page.HasMore {
		t.Fatal(page)
	}
	var text strings.Builder
	DescribeFiltered(d, 0, 10, Filter{Intents: []string{"implemented"}}).WriteText(&text)
	if !strings.Contains(text.String(), "intent=implemented stories="+intentStory) {
		t.Fatal(text.String())
	}
	if d.Elements[0].Intent != "" {
		t.Fatal("projection mutated source")
	}
}
func TestCompositionIntentAcrossFrames(t *testing.T) {
	child := Document{Version: 1, Width: 400, Height: 200, Elements: []Element{
		{ID: "leaf", Kind: "node", Shape: "rect", Label: "Leaf", Width: 100, Height: 60, Style: "normal", Stories: []string{intentStory}},
		{ID: "override", Kind: "node", Shape: "rect", Label: "Built", X: 200, Width: 100, Height: 60, Style: "normal", Intent: "implemented", Stories: []string{intentStory}},
	}}
	root := Document{Version: 1, Width: 900, Height: 600, Elements: []Element{
		{ID: "decoration", Kind: "graphic", Style: "normal", Decorative: true, Fragment: `<rect width="2" height="2"/>`},
		{ID: "frame", Kind: "frame", Label: "Imported", Width: 800, Height: 400, Style: "normal", Intent: "proposed", Source: &SourceReference{Target: "erd:child", Revision: "r1"}},
	}}
	c, err := ResolveComposition(root, func(SourceReference) (ResolvedSource, error) { return ResolvedSource{Document: &child}, nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.SemanticMetadata()["decoration"]; ok {
		t.Fatal("decorative element received semantic metadata")
	}
	out, err := c.DescribeFiltered("frame", Filter{Stories: []string{intentStory}, Intents: []string{"proposed"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Elements) != 1 || out.Elements[0].Path != "frame/leaf" || out.Elements[0].Intent != "proposed" {
		t.Fatal(out)
	}
	svg, err := c.Render(Options{Interactive: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(svg), `data-intent="proposed"`) || !strings.Contains(string(svg), `data-stories="`+intentStory+`"`) || !strings.Contains(string(svg), `data-intent-badge="implemented"`) {
		t.Fatal(string(svg))
	}
	if child.Elements[0].Intent != "" {
		t.Fatal("mutated pinned source")
	}
}
func TestLinkedStoriesDeduplicatesAllSourcesAndFilterValidation(t *testing.T) {
	e := Element{Stories: []string{intentStory}, Record: intentStory, CriterionLinks: []CriterionLink{{Criterion: intentStory + ":criterion:read"}}}
	if got := LinkedStories(e); !reflect.DeepEqual(got, []string{intentStory}) {
		t.Fatal(got)
	}
	for _, f := range []Filter{{Stories: []string{"bad"}}, {Intents: []string{"accepted"}}} {
		if f.Validate() == nil {
			t.Fatal(f)
		}
	}
	if err := (Filter{Stories: []string{intentStory}, Intents: []string{"proposed", "implemented", "unspecified"}}).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestOutlineIntentFiltersPreserveMatchesUnderUnmatchedParents(t *testing.T) {
	d := intentDocument()
	// This test does not need criterion pins; the links are purely reading metadata.
	c, err := ResolveComposition(d, nil)
	if err != nil {
		t.Fatal(err)
	}
	outline, err := c.Outline(OutlineOptions{Filter: Filter{Stories: []string{intentStory}, Intents: []string{"implemented"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(outline.Concepts) != 1 || outline.Concepts[0].ID != "section/override" || outline.Concepts[0].Intent != "implemented" || len(outline.Relations) != 0 {
		t.Fatalf("%+v", outline)
	}
	var text strings.Builder
	outline.WriteText(&text, "whiteboard describe --id board")
	if !strings.Contains(text.String(), "intent=implemented stories="+intentStory) {
		t.Fatal(text.String())
	}
}

func TestOutlineIntentFiltersRespectLevelRepresentations(t *testing.T) {
	first := "urn:change-saga:test:story:first"
	second := "urn:change-saga:test:story:second"
	d := Document{Version: 1, Width: 800, Height: 500, Abstraction: &Abstraction{Version: 1, Levels: []AbstractionLevel{{ID: "overview", Name: "Overview", Zoom: 1}, {ID: "detail", Name: "Detail", Zoom: 2}}}, Elements: []Element{
		{ID: "summary", Kind: "node", Shape: "rect", Style: "normal", Width: 400, Height: 200, Label: "Summary", Intent: "proposed", Stories: []string{first}, Abstraction: &ElementAbstraction{Through: "overview"}},
		{ID: "detail", Kind: "node", Shape: "rect", Style: "normal", Width: 400, Height: 200, Label: "Detail", Intent: "implemented", Stories: []string{second}, Abstraction: &ElementAbstraction{From: "detail", Expands: "summary"}},
	}}
	c, err := ResolveComposition(d, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		level, story, intent string
		count                int
	}{
		{"overview", first, "proposed", 1}, {"detail", first, "proposed", 0}, {"detail", second, "implemented", 1}, {"", first, "proposed", 1},
	} {
		out, err := c.Outline(OutlineOptions{Level: tc.level, Filter: Filter{Stories: []string{tc.story}, Intents: []string{tc.intent}}})
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Concepts) != tc.count {
			t.Fatalf("%+v: %+v", tc, out)
		}
		if tc.count > 0 && (out.Concepts[0].Intent != tc.intent || !reflect.DeepEqual(out.Concepts[0].Stories, []string{tc.story})) {
			t.Fatal(out.Concepts[0])
		}
	}
}

func TestConnectionFiltersRequireOwnMetadataAndBothEndpoints(t *testing.T) {
	d := intentDocument()
	f := Filter{Stories: []string{intentStory}}
	check := func(want bool) {
		t.Helper()
		out := DescribeFiltered(d, 0, 100, f)
		found := false
		for _, e := range out.Elements {
			if e.ID == "link" {
				found = true
			}
		}
		if found != want {
			t.Fatalf("connection match=%v, want %v", found, want)
		}
		c, err := ResolveComposition(d, nil)
		if err != nil {
			t.Fatal(err)
		}
		full, err := c.DescribeFiltered("", f)
		if err != nil {
			t.Fatal(err)
		}
		if (len(full.Connections) == 1) != want {
			t.Fatal(full.Connections)
		}
		outline, err := c.Outline(OutlineOptions{Filter: f})
		if err != nil {
			t.Fatal(err)
		}
		relations := len(outline.Relations)
		var count func([]*OutlineConcept)
		count = func(list []*OutlineConcept) {
			for _, concept := range list {
				relations += len(concept.Relations)
				count(concept.Children)
			}
		}
		count(outline.Concepts)
		if (relations == 1) != want {
			t.Fatal(outline)
		}
	}
	check(true)
	d.Elements[4].Stories = nil
	check(false)
	d.Elements[4].Stories = []string{intentStory}
	d.Elements[4].Intent = "implemented"
	d.Elements[1].Intent = "proposed"
	f.Intents = []string{"proposed"}
	check(false)
	f.Intents = nil
	d.Elements[1].Record = ""
	check(false)
}

func TestOutlineConnectionFiltersUseExactEndpointRepresentations(t *testing.T) {
	first := "urn:change-saga:test:story:first"
	second := "urn:change-saga:test:story:second"
	d := Document{Version: 1, Width: 800, Height: 500, Abstraction: &Abstraction{Version: 1, Levels: []AbstractionLevel{{ID: "overview", Name: "Overview", Zoom: 1}, {ID: "detail", Name: "Detail", Zoom: 2}}}, Elements: []Element{
		{ID: "summary", Kind: "node", Shape: "rect", Style: "normal", Width: 200, Height: 100, Stories: []string{first}, Abstraction: &ElementAbstraction{Through: "overview"}},
		{ID: "detail", Kind: "node", Shape: "rect", Style: "normal", Width: 200, Height: 100, Stories: []string{second}, Abstraction: &ElementAbstraction{From: "detail", Expands: "summary"}},
		{ID: "other", Kind: "node", Shape: "rect", Style: "normal", X: 400, Width: 200, Height: 100, Stories: []string{second}},
		{ID: "link", Kind: "edge", Style: "normal", From: "summary", To: "other", Points: []Point{{200, 50}, {400, 50}}, Stories: []string{second}},
	}}
	c, err := ResolveComposition(d, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := c.Outline(OutlineOptions{Filter: Filter{Stories: []string{second}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Concepts) != 2 || len(out.Relations) != 0 {
		t.Fatal(out)
	}
}

func TestIntentBadgesFollowAuthoredTypographyOnLargeBoards(t *testing.T) {
	d := Document{Version: 1, Width: 5000, Height: 3000, Styles: map[string]Style{"large": {Fill: "#ffffff", Stroke: "#000000", Ink: "#000000", StrokeWidth: 4, FontSize: 200}}, Elements: []Element{{ID: "reader", Kind: "node", Shape: "rect", Style: "large", Label: "Reader", X: 100, Y: 200, Width: 2000, Height: 600, Intent: "implemented"}}}
	svg, err := Render(d, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(svg), `data-intent-badge="implemented" x="1948" y="-78" text-anchor="end" font-size="130"`) {
		t.Fatal(string(svg))
	}
	if d.Elements[0].X != 100 || d.Elements[0].Width != 2000 {
		t.Fatal("marker changed authored geometry")
	}
}

func TestFilteredFocusRetainsUnmatchedEnclosingContext(t *testing.T) {
	c, err := ResolveComposition(intentDocument(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, intent := range []string{"implemented", "proposed"} {
		out, err := c.DescribeFiltered("section/override", Filter{Stories: []string{intentStory}, Intents: []string{intent}})
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Context) != 1 || out.Context[0].Path != "section" || out.Context[0].Intent != "proposed" {
			t.Fatalf("lost enclosing context: %+v", out)
		}
		want := 0
		if intent == "implemented" {
			want = 1
		}
		if len(out.Elements) != want {
			t.Fatalf("unexpected matches: %+v", out.Elements)
		}
	}
}
func TestRenderedStoryMetadataIncludesCriterionAndRecordLinks(t *testing.T) {
	d := Document{Version: 1, Width: 600, Height: 300, Elements: []Element{
		{ID: "criterion", Kind: "node", Shape: "rect", Style: "normal", Label: "Criterion", Width: 180, Height: 80, CriterionLinks: []CriterionLink{{Criterion: intentStory + ":criterion:read"}}},
		{ID: "record", Kind: "node", Shape: "rect", Style: "normal", Label: "Record", X: 200, Width: 180, Height: 80, Record: intentStory},
	}}
	svg, err := Render(d, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(svg), `data-stories="`+intentStory+`"`) != 2 || strings.Count(string(svg), `data-intent="unspecified"`) != 2 {
		t.Fatal(string(svg))
	}
}
