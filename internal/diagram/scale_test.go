package diagram

import (
	"strings"
	"testing"
)

func TestScalePathDataKeepsArcAnglesAndFlags(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"M10 20L30 40", "M 20 40 L 60 80"},
		{"M10,20 30,40", "M 20 40 60 80"},
		{"m1 2h3v-4z", "m 2 4 h 6 v -8 z"},
		{"M0 0A5 6 30 0 1 10 12", "M 0 0 A 10 12 30 0 1 20 24"},
		{"M0 0a5 6 30 0110 12", "M 0 0 a 10 12 30 0 1 20 24"},
		{"M.5-1.5e1C1 2 3 4 5 6", "M 1 -30 C 2 4 6 8 10 12"},
	} {
		got, err := scalePathData(tc.in, 2)
		if err != nil || got != tc.want {
			t.Errorf("scalePathData(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
		if !validPathData(got) {
			t.Errorf("scaled path %q is not valid path data", got)
		}
	}
	if _, err := scalePathData("10 20", 2); err == nil {
		t.Error("path without a leading command must fail")
	}
}

func TestScaleKeepsPrototypeLayoutWidth(t *testing.T) {
	d := New()
	d.Elements = []Element{{ID: "p", Kind: "prototype", X: 10, Y: 10, Width: 900, Height: 650, Style: "normal"},
		{ID: "q", Kind: "prototype", X: 10, Y: 700, Width: 900, Height: 650, ViewportWidth: 390, Style: "normal"}}
	if err := ScaleDocument(&d, 8); err != nil {
		t.Fatal(err)
	}
	if p := d.Elements[0]; p.Width != 7200 || p.ViewportWidth != 900 {
		t.Errorf("unset viewport_width must keep the pre-scale layout width: %+v", p)
	}
	if q := d.Elements[1]; q.ViewportWidth != 390 {
		t.Errorf("authored viewport_width must not change: %+v", q)
	}
}

func TestViewportWidthAppliesOnlyToPrototypesWithinRange(t *testing.T) {
	for _, tc := range []struct {
		e    Element
		want string
	}{
		{Element{ID: "n", Kind: "node", Shape: "rect", Width: 100, Height: 50, Style: "normal", ViewportWidth: 390}, "viewport_width applies only to prototypes"},
		{Element{ID: "p", Kind: "prototype", Width: 900, Height: 650, Style: "normal", ViewportWidth: 50}, "viewport_width must be"},
	} {
		d := New()
		d.Elements = []Element{tc.e}
		if err := d.Validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", tc.e.ID, err, tc.want)
		}
	}
}

func TestScaleOperationMultipliesLengthsAndKeepsLevels(t *testing.T) {
	d := New()
	d.Width, d.Height = 1000, 800
	d.Viewport = &Box{X: 10, Y: 20, Width: 500, Height: 400}
	d.Styles = map[string]Style{"own": {Fill: "none", Stroke: "none", Ink: "none", StrokeWidth: 1, FontSize: 10}}
	d.Abstraction = &Abstraction{Version: 1, Levels: []AbstractionLevel{{ID: "overview", Name: "Overview", Zoom: 1}, {ID: "detail", Name: "Detail", Zoom: 2}}}
	d.Elements = []Element{
		{ID: "a", Kind: "node", Shape: "rect", Label: "A", X: 10, Y: 10, Width: 100, Height: 50, Style: "normal"},
		{ID: "b", Kind: "node", Shape: "rect", Label: "B", X: 300, Y: 10, Width: 100, Height: 50, Style: "own"},
		{ID: "ab", Kind: "edge", From: "a", To: "b", Points: []Point{{X: 110, Y: 35}, {X: 300, Y: 35}}, Style: "normal"},
		{ID: "g", Kind: "graphic", X: 500, Y: 500, Width: 40, Height: 40, Fragment: `<circle cx="20" cy="20" r="10"/>`, Style: "normal"},
	}
	if err := d.Validate(); err != nil {
		t.Fatalf("fixture invalid: %v", err)
	}
	factor := 4.0
	scaled, changed, err := Edit(d, []Operation{{Op: "scale", Value: &factor}})
	if err != nil {
		t.Fatal(err)
	}
	if err := scaled.Validate(); err != nil {
		t.Fatalf("scaled document invalid: %v", err)
	}
	if len(changed) != len(d.Elements) {
		t.Errorf("changed = %v; want every element", changed)
	}
	if scaled.Width != 4000 || scaled.Height != 3200 || *scaled.Viewport != (Box{X: 40, Y: 80, Width: 2000, Height: 1600}) {
		t.Errorf("canvas/viewport not scaled: %v x %v, %+v", scaled.Width, scaled.Height, scaled.Viewport)
	}
	if a := scaled.Elements[0]; a.X != 40 || a.Width != 400 || a.Height != 200 {
		t.Errorf("geometry not scaled: %+v", a)
	}
	if p := scaled.Elements[2].Points[1]; p != (Point{X: 1200, Y: 140}) {
		t.Errorf("route not scaled: %+v", p)
	}
	if normal := scaled.Styles["normal"]; normal.FontSize != DefaultStyles()["normal"].FontSize*4 || normal.StrokeWidth != 8 {
		t.Errorf("referenced default style not materialized and scaled: %+v", normal)
	}
	if own := scaled.Styles["own"]; own.FontSize != 40 || own.StrokeWidth != 4 {
		t.Errorf("document style not scaled: %+v", own)
	}
	if _, unused := scaled.Styles["title"]; unused {
		t.Error("unreferenced default styles must not be materialized")
	}
	if !strings.HasPrefix(scaled.Elements[3].Fragment, `<g transform="scale(4)">`) {
		t.Errorf("fragment not wrapped: %s", scaled.Elements[3].Fragment)
	}
	if scaled.Abstraction.Levels[1].Zoom != 2 {
		t.Error("level zoom anchors are relative to the reference width and must not change")
	}
	if d.Width != 1000 || d.Elements[0].X != 10 {
		t.Error("Edit must not mutate its input")
	}
	for _, bad := range []float64{0, -1} {
		if _, _, err := Edit(d, []Operation{{Op: "scale", Value: &bad}}); err == nil {
			t.Errorf("scale %v must fail", bad)
		}
	}
	if _, _, err := Edit(d, []Operation{{Op: "scale"}}); err == nil {
		t.Error("scale without a value must fail")
	}
}
