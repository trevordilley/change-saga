package diagram

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	jsonschema "github.com/santhosh-tekuri/jsonschema/v6"
)

func abstractionDoc() Document {
	return Document{Version: 1, Width: 1000, Height: 800, Abstraction: &Abstraction{Version: 1, Levels: []AbstractionLevel{{"abstract", "Abstract", 1}, {"system", "System", 2}, {"detail", "Detail", 4}, {"code", "Code", 8}}}, Elements: []Element{}}
}

func TestAbstractionContractRoundTrip(t *testing.T) {
	schema := compileSchema(t)
	for _, n := range []int{1, 4, 32} {
		d := abstractionDoc()
		if n == 32 {
			for len(d.Abstraction.Levels) < 32 {
				i := len(d.Abstraction.Levels)
				d.Abstraction.Levels = append(d.Abstraction.Levels, AbstractionLevel{ID: "level-" + strings.Repeat("a", i), Name: "Level", Zoom: math.Pow(2, float64(i))})
			}
		} else {
			d.Abstraction.Levels = d.Abstraction.Levels[:n]
		}
		d.Elements = []Element{{ID: "box", Kind: "node", Shape: "rect", Style: "normal", Width: 200, Height: 100, Abstraction: &ElementAbstraction{From: "abstract"}}}
		data, err := Encode(d)
		if err != nil {
			t.Fatal(err)
		}
		value, _ := jsonschema.UnmarshalJSON(strings.NewReader(string(data)))
		if err = schema.Validate(value); err != nil {
			t.Fatal(err)
		}
		got, err := Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if err = got.Validate(); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, d) {
			t.Fatalf("round trip changed metadata: %#v", got)
		}
	}
	// Canonical legacy sources preserve bytes and do not gain empty metadata.
	d := sample()
	before, _ := Encode(d)
	got, err := Decode(before)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := Encode(got)
	if string(before) != string(after) || strings.Contains(string(after), `"abstraction"`) {
		t.Fatal("legacy encoding changed")
	}
	if Contract()["abstraction"].(map[string]any)["version"] != 1 {
		t.Fatal("missing contract")
	}
}

func TestAbstractionDecodeUnsupportedAndUnknown(t *testing.T) {
	for _, a := range []string{`null`, `{"version":2,"levels":[]}`, `{"version":1,"levels":[],"guess":true}`, `{"version":1,"levels":[{"id":"a","name":"A","zoom":1,"guess":true}]}`} {
		raw := `{"version":1,"width":100,"height":100,"elements":[],"abstraction":` + a + `}`
		if _, err := Decode([]byte(raw)); err == nil {
			t.Errorf("decoded unsupported metadata: %s", raw)
		}
		value, _ := jsonschema.UnmarshalJSON(strings.NewReader(raw))
		if compileSchema(t).Validate(value) == nil {
			t.Errorf("schema accepted %s", raw)
		}
	}
}

func TestAbstractionMapSchemaClosedKeys(t *testing.T) {
	schema := compileSchema(t)
	for _, tc := range []struct {
		key   string
		value any
		valid bool
	}{
		{"child", "system", true},
		{"a" + strings.Repeat("b", 63), "system", true},
		{"Child", "system", false},
		{"a" + strings.Repeat("b", 64), "system", false},
		{"child", "System", false},
		{"child", nil, false},
	} {
		raw, err := os.ReadFile("testdata/abstraction-merge/base.json")
		if err != nil {
			t.Fatal(err)
		}
		var value map[string]any
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatal(err)
		}
		frame := value["elements"].([]any)[1].(map[string]any)
		frame["abstraction"].(map[string]any)["level_map"] = map[string]any{tc.key: tc.value}
		if err := schema.Validate(value); (err == nil) != tc.valid {
			t.Errorf("map %q: %#v: %v, valid=%v", tc.key, tc.value, err, tc.valid)
		}
	}
}

func TestAbstractionRegistryValidation(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Document)
		want string
	}{
		{"zero", func(d *Document) { d.Abstraction.Levels = nil }, "requires 1-32"},
		{"version", func(d *Document) { d.Abstraction.Version = 2 }, "unsupported abstraction version"},
		{"duplicate", func(d *Document) { d.Abstraction.Levels[1].ID = "abstract" }, "duplicate level"},
		{"name", func(d *Document) { d.Abstraction.Levels[0].Name = "  " }, "name must be nonblank"},
		{"anchor", func(d *Document) { d.Abstraction.Levels[0].Zoom = 0 }, "zoom must be positive"},
		{"nonfinite", func(d *Document) { d.Abstraction.Levels[0].Zoom = math.Inf(1) }, "zoom must be positive"},
		{"order", func(d *Document) { d.Abstraction.Levels[1].Zoom = 1 }, "zoom must strictly increase"},
		{"width", func(d *Document) { d.Abstraction.Levels[0].Zoom = math.SmallestNonzeroFloat64 }, "unsafe nonfinite"},
		{"initial", func(d *Document) { d.Abstraction.InitialLevel = "missing" }, "initial_level: unknown"},
		{"orphan", func(d *Document) {
			d.Abstraction = nil
			d.Elements = []Element{{ID: "box", Kind: "node", Shape: "rect", Style: "normal", Width: 100, Height: 100, Abstraction: &ElementAbstraction{}}}
		}, "box.abstraction requires"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := abstractionDoc()
			tt.edit(&d)
			err := d.Validate()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want %s", err, tt.want)
			}
		})
	}
}

func TestAbstractionContractExample(t *testing.T) {
	data, err := os.ReadFile("../../docs/design/levels-of-abstraction/example.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if err = d.Validate(); err != nil {
		t.Fatal(err)
	}
	var value any
	if err = json.Unmarshal(data, &value); err != nil {
		t.Fatal(err)
	}
	if err = compileSchema(t).Validate(value); err != nil {
		t.Fatal(err)
	}
}

func TestAbstractionDecodeRejectsNullMetadataValues(t *testing.T) {
	for _, field := range []string{`"from":null`, `"through":null`, `"expands":null`, `"level_map":null`, `"level_map":{"child":null}`} {
		raw := `{"version":1,"width":100,"height":100,"elements":[{"id":"box","kind":"node","style":"normal","x":0,"y":0,"abstraction":{` + field + `}}],"abstraction":{"version":1,"levels":[{"id":"one","name":"One","zoom":1}]}}`
		if _, err := Decode([]byte(raw)); err == nil {
			t.Fatalf("silently decoded null metadata: %s", field)
		}
	}
}
