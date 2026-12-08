package diagram

import (
	"encoding/json"
	"strings"
	"testing"
)

func prototypeExample() Document {
	d := New()
	d.Elements = []Element{{ID: "demo", Kind: "prototype", Label: "Checkout", Summary: "Try a saved checkout", X: 40, Y: 40, Width: 800, Height: 550, Style: "primary", Source: &SourceReference{Target: "urn:change-saga:shop:prototype:checkout", Revision: "sha256:" + strings.Repeat("a", 64)}}}
	return d
}

func TestPrototypeGrammarSchemaAndPortablePreview(t *testing.T) {
	schema := compileSchema(t)
	d := prototypeExample()
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(d)
	var value any
	json.Unmarshal(data, &value)
	if err := schema.Validate(value); err != nil {
		t.Fatal(err)
	}
	composition, err := ResolveComposition(d, nil)
	if err != nil {
		t.Fatal(err)
	}
	description, _ := composition.Describe("demo")
	if description.Elements[0].Bounds.Width != 800 || *description.Elements[0].Source != *d.Elements[0].Source {
		t.Fatal("prototype lost geometry or exact source")
	}
	svg, err := composition.Render(Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(svg), "Checkout") || strings.Contains(string(svg), "iframe") || strings.Contains(string(svg), "data-documentation-target") {
		t.Fatalf("invalid portable preview: %s", svg)
	}
	for name, change := range map[string]func(*Element){
		"missing pin": func(e *Element) { e.Source = nil },
		"latest":      func(e *Element) { e.Source.Revision = "latest" },
		"inventory":   func(e *Element) { e.Source.Target = "urn:change-saga:shop:component:checkout" },
		"selector":    func(e *Element) { e.Source.Element = "button" },
		"decorative":  func(e *Element) { e.Decorative = true },
		"small":       func(e *Element) { e.Width = 100 },
	} {
		t.Run(name, func(t *testing.T) {
			bad := prototypeExample()
			change(&bad.Elements[0])
			if bad.Validate() == nil {
				t.Fatal("invalid prototype accepted")
			}
			data, _ := json.Marshal(bad)
			json.Unmarshal(data, &value)
			if schema.Validate(value) == nil {
				t.Fatal("schema accepted invalid prototype")
			}
		})
	}
}
