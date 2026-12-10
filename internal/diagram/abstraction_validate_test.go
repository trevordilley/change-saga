package diagram

import (
	"strings"
	"testing"
)

func expansionDoc() Document {
	d := abstractionDoc()
	d.Elements = []Element{
		{ID: "region", Kind: "group", X: 100, Y: 50, Style: "normal"},
		{ID: "summary", Kind: "node", Parent: "region", Shape: "rect", Width: 400, Height: 300, Style: "normal", Abstraction: &ElementAbstraction{Through: "system"}},
		{ID: "child", Kind: "node", Parent: "region", X: 20, Y: 20, Shape: "rect", Width: 150, Height: 100, Style: "normal", Abstraction: &ElementAbstraction{From: "detail", Expands: "summary"}},
		{ID: "persistent", Kind: "node", X: 600, Y: 50, Shape: "rect", Width: 200, Height: 100, Style: "normal"},
		{ID: "link", Kind: "edge", From: "persistent", To: "child", Points: []Point{{600, 50}, {120, 70}}, Style: "normal", Abstraction: &ElementAbstraction{From: "detail"}},
	}
	return d
}
func TestAbstractionGraphValidation(t *testing.T) {
	if err := expansionDoc().Validate(); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		edit func(*Document)
		want string
	}{
		{"unknown-range", func(d *Document) { d.Elements[2].Abstraction.From = "missing" }, "child.abstraction.from: unknown level"},
		{"reverse-range", func(d *Document) { d.Elements[2].Abstraction.Through = "system" }, "child.abstraction: from follows"},
		{"unknown-expansion", func(d *Document) { d.Elements[2].Abstraction.Expands = "missing" }, "child.abstraction.expands: unknown same-document"},
		{"self", func(d *Document) { d.Elements[2].Abstraction.Expands = "child" }, "self-expansion"},
		{"cycle", func(d *Document) { d.Elements[1].Abstraction.Expands = "child" }, "expansion cycle"},
		{"gap", func(d *Document) { d.Elements[1].Abstraction.Through = "abstract" }, "adjacent replacement"},
		{"overlap", func(d *Document) { d.Elements[1].Abstraction.Through = "detail" }, "adjacent replacement"},
		{"unbounded", func(d *Document) { d.Elements[1].Kind = "group"; d.Elements[1].Shape = ""; d.Elements[1].Width = 0 }, "known bounded"},
		{"outside", func(d *Document) { d.Elements[2].X = 300 }, "outside target summary"},
		{"translated-outside", func(d *Document) { d.Elements[2].Parent = "" }, "outside target summary"},
		{"empty-edge", func(d *Document) {
			d.Elements[4].Abstraction.Through = "system"
			d.Elements[4].Abstraction.From = "abstract"
		}, "no overlap with both endpoints"},
		{"not-frame", func(d *Document) { d.Elements[2].Abstraction.LevelMap = map[string]string{"a": "detail"} }, "only frames"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := expansionDoc()
			tt.edit(&d)
			err := d.Validate()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want %s", err, tt.want)
			}
		})
	}
	// Bounds tolerance is only renderer rounding, not an arbitrary region margin.
	d := expansionDoc()
	d.Elements[2].X = 250.0005
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	d.Elements[2].X = 250.002
	if d.Validate() == nil {
		t.Fatal("accepted out-of-region reveal")
	}
}
func TestAbstractionGraphFrameMapLocalErrors(t *testing.T) {
	for _, tt := range []struct {
		name string
		m    map[string]string
		want string
	}{
		{"empty", map[string]string{}, "requires 1-32"},
		{"unknown", map[string]string{"overview": "missing"}, "unknown host level"},
		{"outside", map[string]string{"overview": "abstract"}, "outside frame range"},
		{"duplicate", map[string]string{"overview": "detail", "detail": "detail"}, "duplicate host level"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := expansionDoc()
			e := &d.Elements[2]
			e.Kind = "frame"
			e.Shape = ""
			e.Source = &SourceReference{Target: "child", Revision: "exact"}
			e.Abstraction.LevelMap = tt.m
			err := d.Validate()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want %s", err, tt.want)
			}
		})
	}
}
func TestAbstractionDiagnosticsPreserveLegacyFields(t *testing.T) {
	d := expansionDoc()
	d.Elements[1].Visibility = "overview"
	d.Elements[1].Summary = "Summary"
	before, _ := Encode(d)
	view := Describe(d, 0, 100)
	after, _ := Encode(d)
	if len(view.AbstractionDiagnostics) != 2 || string(before) != string(after) {
		t.Fatal("diagnostics absent or source changed")
	}
	var text strings.Builder
	view.WriteText(&text)
	if !strings.Contains(text.String(), "summary.visibility: automatic") {
		t.Fatal(text.String())
	}
	d.Abstraction = nil
	if len(d.AbstractionDiagnostics()) != 0 {
		t.Fatal("ordinary drawing gained abstraction diagnostics")
	}
}
