package diagram

import (
	"reflect"
	"strings"
	"testing"
)

func mappedFixture() (Document, Document) {
	host := abstractionDoc()
	child := abstractionDoc()
	child.Width = 200
	child.Height = 100
	child.Abstraction.Levels = child.Abstraction.Levels[:2]
	child.Abstraction.InitialLevel = "system"
	child.Elements = []Element{
		{ID: "outer", Kind: "node", Shape: "rect", Width: 200, Height: 100, Style: "normal", Abstraction: &ElementAbstraction{Through: "abstract"}},
		{ID: "inner", Kind: "node", Shape: "rect", Width: 200, Height: 100, Style: "normal", Abstraction: &ElementAbstraction{From: "system", Expands: "outer"}},
	}
	summary := compositionNode("summary", 100, 50)
	summary.Width = 400
	summary.Height = 200
	summary.Abstraction = &ElementAbstraction{Through: "abstract"}
	frame := compositionFrame("mapped", "child", 100, 50, 400, 200)
	frame.Abstraction = &ElementAbstraction{From: "system", Expands: "summary", LevelMap: map[string]string{"abstract": "system", "system": "detail"}}
	frozen := compositionFrame("frozen", "child", 550, 50, 400, 200)
	host.Elements = []Element{summary, frame, frozen}
	return host, child
}
func findAbstraction(t *testing.T, s *AbstractionScene, path string) AbstractionInstance {
	t.Helper()
	for _, v := range s.Instances {
		if v.Path == path {
			return v
		}
	}
	t.Fatalf("missing %s", path)
	return AbstractionInstance{}
}
func TestAbstractionCompositionMapsFreezeAndIdentity(t *testing.T) {
	host, child := mappedFixture()
	before, _ := Encode(host)
	sourceBefore, _ := Encode(child)
	calls := 0
	c, err := ResolveComposition(host, func(ref SourceReference) (ResolvedSource, error) {
		calls++
		return ResolvedSource{Document: &child}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	scene := c.Abstraction()
	if scene == nil || calls != 1 {
		t.Fatal("no index or repeated resolution")
	}
	if got := findAbstraction(t, scene, "mapped/inner"); !reflect.DeepEqual(got.Membership, []string{"detail", "code"}) || !reflect.DeepEqual(got.Gates, []string{"mapped"}) || got.Expands != "mapped/outer" {
		t.Fatalf("mapped child: %+v", got)
	}
	if got := findAbstraction(t, scene, "frozen/inner"); len(got.Membership) != 4 {
		t.Fatalf("frozen opening detail did not persist: %+v", got)
	}
	for _, tt := range []struct{ root, local float64 }{{0, 0}, {1, 0}, {1.5, .5}, {2, 1}, {3, 1}} {
		if n := scene.LocalDepths(tt.root)["mapped"]; n != tt.local {
			t.Fatalf("local(%v)=%v", tt.root, n)
		}
	}
	if scene.LocalDepths(0)["frozen"] != 1 {
		t.Fatal("did not freeze opening level")
	}
	after, _ := Encode(host)
	sourceAfter, _ := Encode(child)
	if string(before) != string(after) || string(sourceBefore) != string(sourceAfter) {
		t.Fatal("resolution rewrote source")
	}
	view, _ := c.Describe("")
	for _, inst := range view.Elements {
		if inst.Path == "mapped" && *inst.Source != *host.Elements[1].Source {
			t.Fatal("source pin changed")
		}
	}
	// Caller mutation cannot corrupt another query or repeated instance.
	scene.Instances[0].Membership[0] = "corrupt"
	if c.Abstraction().Instances[0].Membership[0] == "corrupt" {
		t.Fatal("shared mutable projection")
	}
	// A one-level host can freeze a multi-level source, with no artificial map.
	host.Abstraction.Levels = host.Abstraction.Levels[:1]
	host.Elements = host.Elements[2:]
	if _, err := ResolveComposition(host, func(SourceReference) (ResolvedSource, error) { return ResolvedSource{Document: &child}, nil }); err != nil {
		t.Fatal(err)
	}
}
func TestAbstractionCompositionInvalidMaps(t *testing.T) {
	for _, tt := range []struct {
		name string
		edit func(*Document, *Document)
		want string
	}{
		{"partial", func(h, c *Document) { delete(h.Elements[1].Abstraction.LevelMap, "system") }, "map every child level"},
		{"unknown-child", func(h, c *Document) {
			delete(h.Elements[1].Abstraction.LevelMap, "system")
			h.Elements[1].Abstraction.LevelMap["missing"] = "detail"
		}, "unknown child level"},
		{"reverse", func(h, c *Document) {
			h.Elements[1].Abstraction.LevelMap = map[string]string{"abstract": "system", "system": "abstract"}
		}, "outside frame range"},
		{"reverse-interior", func(h, c *Document) {
			c.Abstraction.Levels = append(c.Abstraction.Levels, AbstractionLevel{"third", "Third", 4})
			h.Elements[1].Abstraction.LevelMap = map[string]string{"abstract": "system", "system": "code", "third": "detail"}
		}, "distinct and increasing"},
		{"late-first", func(h, c *Document) {
			h.Elements[1].Abstraction.LevelMap = map[string]string{"abstract": "detail", "system": "code"}
		}, "first mapping must equal frame.from"},
		{"legacy-source", func(h, c *Document) {
			c.Abstraction = nil
			for i := range c.Elements {
				c.Elements[i].Abstraction = nil
			}
		}, "no child registry"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, c := mappedFixture()
			tt.edit(&h, &c)
			_, err := ResolveComposition(h, func(SourceReference) (ResolvedSource, error) { return ResolvedSource{Document: &c}, nil })
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want %s", err, tt.want)
			}
		})
	}
}
func TestAbstractionCompositionGeometricParentDoesNotGate(t *testing.T) {
	d := expansionDoc()
	d.Elements[0].Abstraction = &ElementAbstraction{Through: "abstract"}
	c, err := ResolveComposition(d, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := findAbstraction(t, c.Abstraction(), "region/child")
	if !reflect.DeepEqual(got.Membership, []string{"detail", "code"}) || len(got.Gates) != 0 {
		t.Fatalf("geometric ancestor gated child: %+v", got)
	}
}
func TestAbstractionCompositionNestedSourceGatesAndEndpointOverlap(t *testing.T) {
	h, c := mappedFixture()
	leaf := abstractionDoc()
	leaf.Abstraction = nil
	leaf.Elements = []Element{compositionNode("node", 0, 0)}
	leaf.Width = 40
	leaf.Height = 30
	nested := compositionFrame("nested", "leaf", 0, 0, 200, 100)
	nested.Abstraction = &ElementAbstraction{From: "system"}
	c.Elements = append(c.Elements, nested)
	resolve := func(ref SourceReference) (ResolvedSource, error) {
		if ref.Target == "leaf" {
			return ResolvedSource{Document: &leaf}, nil
		}
		return ResolvedSource{Document: &c}, nil
	}
	comp, err := ResolveComposition(h, resolve)
	if err != nil {
		t.Fatal(err)
	}
	v := findAbstraction(t, comp.Abstraction(), "mapped/nested/node")
	if !reflect.DeepEqual(v.Gates, []string{"mapped/nested", "mapped"}) || !reflect.DeepEqual(v.Membership, []string{"detail", "code"}) {
		t.Fatalf("nested gates: %+v", v)
	}
	// Host connection cannot connect an opening summary to invisible imported detail.
	h.Elements = append(h.Elements, Element{ID: "bad-link", Kind: "connection", Style: "normal", From: "summary", To: "mapped/inner"})
	if _, err = ResolveComposition(h, resolve); err == nil || !strings.Contains(err.Error(), "no overlap with both resolved endpoints") {
		t.Fatal(err)
	}
}
func TestAbstractionCompositionLegacyNoIndex(t *testing.T) {
	d := compositionDoc(100, 100, compositionNode("node", 0, 0))
	c, err := ResolveComposition(d, nil)
	if err != nil || c.Abstraction() != nil {
		t.Fatal("legacy composition gained registry", err)
	}
}

func TestAbstractionCompositionFrozenSourceRetainsInactiveConnections(t *testing.T) {
	h, c := mappedFixture()
	c.Elements = append(c.Elements, compositionNode("peer", 0, 0), Element{ID: "overview-link", Kind: "edge", Style: "normal", From: "outer", To: "peer", Points: []Point{{0, 0}, {40, 30}}, Abstraction: &ElementAbstraction{Through: "abstract"}})
	// Source opens at system; its overview-only edge must remain valid, even
	// though this particular frozen appearance will never paint it.
	h.Elements = h.Elements[2:]
	comp, err := ResolveComposition(h, func(SourceReference) (ResolvedSource, error) { return ResolvedSource{Document: &c}, nil })
	if err != nil {
		t.Fatal(err)
	}
	if got := findAbstraction(t, comp.Abstraction(), "frozen/overview-link"); len(got.Membership) != 0 {
		t.Fatal("inactive frozen link became visible")
	}
}

func TestAbstractionCompositionWorldRegionTolerance(t *testing.T) {
	h, c := mappedFixture()
	h.Width = 3000
	h.Height = 2000
	h.Elements = h.Elements[:2]
	h.Elements[0].Width = 2000
	h.Elements[0].Height = 1000
	h.Elements[1].Width = 2000
	h.Elements[1].Height = 1000
	c.Elements[1].X = .0005 // Accepted local rounding becomes .005 at world scale 10.
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	_, err := ResolveComposition(h, func(SourceReference) (ResolvedSource, error) { return ResolvedSource{Document: &c}, nil })
	if err == nil || !strings.Contains(err.Error(), "resolved world bounds exceed target mapped/outer") {
		t.Fatal(err)
	}
}

func TestAbstractionCompositionRejectsEndpointCycles(t *testing.T) {
	d := abstractionDoc()
	a := compositionNode("node", 0, 0)
	x := Element{ID: "x", Kind: "connection", Style: "normal", From: "y", To: "node", Width: 20, Height: 20}
	y := Element{ID: "y", Kind: "connection", Style: "normal", From: "x", To: "node", Width: 20, Height: 20}
	d.Elements = []Element{a, x, y}
	if _, err := ResolveComposition(d, nil); err == nil || !strings.Contains(err.Error(), "cyclic abstraction endpoint/source gate") {
		t.Fatal(err)
	}
}

func TestAbstractionDescribeNamedScopesAndMembership(t *testing.T) {
	h, c := mappedFixture()
	before, _ := Encode(h)
	comp, err := ResolveComposition(h, func(SourceReference) (ResolvedSource, error) { return ResolvedSource{Document: &c}, nil })
	if err != nil {
		t.Fatal(err)
	}
	view, err := comp.Describe("mapped/inner")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Elements) != 1 || view.Elements[0].Abstraction == nil || len(view.AbstractionScopes) != 3 {
		t.Fatal("focused abstraction inspection lost bounded selection or scope context")
	}
	var text strings.Builder
	WriteAbstractionScopes(&text, view.AbstractionScopes)
	WriteAbstractionInstance(&text, view.Elements[0].Abstraction)
	for _, want := range []string{"mapped; opening=system", "abstract -> system", "clamps", "frozen", "effective root levels: detail, code", "source gates: mapped"} {
		if !strings.Contains(text.String(), want) {
			t.Fatalf("missing %q: %s", want, text.String())
		}
	}
	after, _ := Encode(h)
	if string(before) != string(after) {
		t.Fatal("describe mutated source")
	}
	plain := Describe(h, 0, 1)
	if plain.Abstraction == nil || len(plain.Elements) != 1 || plain.Elements[0].Abstraction == nil || len(plain.Elements[0].AuthoredLevels) != 1 {
		t.Fatal("plain bounded description lost authored levels")
	}
}
