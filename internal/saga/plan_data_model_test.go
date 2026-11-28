package saga

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	jsonschema "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/twentyideas/changesaga/internal/diagram"
)

func TestPlanDataModelKeepsOperationBoundariesExplicit(t *testing.T) {
	for _, test := range []struct {
		name, body string
		valid      bool
	}{
		{"unassessed", `null`, true},
		{"explicit unchanged", `{"summary":"Only presentation changes; no data relationships change.","changes":[]}`, true},
		{"create", `{"changes":[{"id":"owns","operation":"create","relation":"Account owns Projects","after":"Account 1 to many Project","rationale":"Scope projects to their owner."}]}`, true},
		{"change", `{"changes":[{"id":"owns","operation":"change","relation":"Ownership","before":"One owner","after":"Several owners","rationale":"Support collaboration."}]}`, true},
		{"delete", `{"changes":[{"id":"owns","operation":"delete","relation":"Ownership","before":"One owner","rationale":"Remove redundant ownership."}]}`, true},
		{"missing assessment", `{}`, false},
		{"null list", `{"changes":null}`, false},
		{"null drawing", `{"summary":"None","changes":[],"diagram":null}`, false},
		{"null bindings", `{"summary":"None","changes":[],"bindings":null}`, false},
		{"bindings require source", `{"summary":"None","changes":[],"bindings":[]}`, false},
		{"silent unchanged", `{"changes":[]}`, false},
		{"unknown field", `{"changes":[],"summary":"None","approve":true}`, false},
		{"create with old relationship", `{"changes":[{"id":"x","operation":"create","relation":"X","before":"Old","after":"New","rationale":"Why"}]}`, false},
		{"delete with replacement", `{"changes":[{"id":"x","operation":"delete","relation":"X","before":"Old","after":"New","rationale":"Why"}]}`, false},
		{"unchanged labeled change", `{"changes":[{"id":"x","operation":"change","relation":"X","before":" Same ","after":"Same","rationale":"Why"}]}`, false},
		{"missing reason", `{"changes":[{"id":"x","operation":"create","relation":"X","after":"New"}]}`, false},
		{"null snapshot", `{"changes":[{"id":"x","operation":"create","relation":"X","before":null,"after":"New","rationale":"Why"}]}`, false},
		{"duplicate identity", `{"changes":[{"id":"x","operation":"create","relation":"X","after":"New","rationale":"Why"},{"id":"x","operation":"delete","relation":"Y","before":"Old","rationale":"Why"}]}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var model *PlanDataModel
			err := json.Unmarshal([]byte(test.body), &model)
			if err == nil {
				err = ValidatePlanDataModel(model)
			}
			if (err == nil) != test.valid {
				t.Fatalf("valid=%v: %v", test.valid, err)
			}
		})
	}
}

func TestPlanDataModelRequiresExplicitVisualBindings(t *testing.T) {
	for _, test := range []struct {
		name  string
		alter func(*PlanDataModel)
		valid bool
	}{
		{"canonical entity baseline", func(m *PlanDataModel) {
			m.Diagram.Elements[0].Source = &diagram.SourceReference{Target: "urn:change-saga:app:data-entity:account", Revision: "sha256:" + strings.Repeat("a", 64)}
		}, true},
		{"unpinned source", func(m *PlanDataModel) {
			m.Diagram.Elements[0].Source = &diagram.SourceReference{Target: "urn:change-saga:app:data-entity:account", Revision: "latest"}
		}, false},
		{"wrong kind source", func(m *PlanDataModel) {
			m.Diagram.Elements[0].Source = &diagram.SourceReference{Target: "urn:change-saga:app:component:account", Revision: "sha256:" + strings.Repeat("a", 64)}
		}, false},
		{"field selector unsupported", func(m *PlanDataModel) {
			m.Diagram.Elements[0].Source = &diagram.SourceReference{Target: "urn:change-saga:app:data-entity:account", Revision: "sha256:" + strings.Repeat("a", 64), Element: "field"}
		}, false},
		{"relationship requires edge", func(m *PlanDataModel) {
			m.Diagram.Elements[0].Source = &diagram.SourceReference{Target: "urn:change-saga:app:data-entity:account", Revision: "sha256:" + strings.Repeat("a", 64), Relationship: "owns"}
		}, false},
		{"authored relationship", func(*PlanDataModel) {}, true},
		{"missing association", func(m *PlanDataModel) { m.Bindings = nil }, false},
		{"unknown change", func(m *PlanDataModel) { m.Bindings[0].Change = "missing" }, false},
		{"unknown element", func(m *PlanDataModel) { m.Bindings[0].Element = "missing" }, false},
		{"duplicate association", func(m *PlanDataModel) { m.Bindings = append(m.Bindings, m.Bindings[0]) }, false},
		{"decorative association", func(m *PlanDataModel) { m.Diagram.Elements[2].Decorative = true }, false},
		{"binding without drawing", func(m *PlanDataModel) { m.Diagram = nil }, false},
		{"no semantic inference from prose", func(m *PlanDataModel) { m.Diagram = nil; m.Bindings = nil }, true},
		{"broken drawing", func(m *PlanDataModel) { m.Diagram.Elements[2].To = "absent" }, false},
		{"unsupported import", func(m *PlanDataModel) { m.Diagram.Elements[2].Kind = "frame" }, false},
		{"unsupported evidence owner", func(m *PlanDataModel) { m.Diagram.Elements[0].Record = "urn:change-saga:app:story:test" }, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			d := diagram.New()
			d.Elements = []diagram.Element{
				{ID: "account", Kind: "node", Shape: "rect", Label: "Account", X: 20, Y: 30, Width: 220, Height: 100, Style: "normal"},
				{ID: "project", Kind: "node", Shape: "rect", Label: "Project", X: 500, Y: 30, Width: 220, Height: 100, Style: "normal"},
				{ID: "owns", Kind: "edge", From: "account", To: "project", Points: []diagram.Point{{X: 240, Y: 80}, {X: 500, Y: 80}}, Style: "secondary", Head: "arrow"},
			}
			m := &PlanDataModel{Changes: []PlanDataRelationChange{{ID: "ownership", Operation: "create", Relation: "Ownership", After: "Account owns Project", Rationale: "Scope ownership."}}, Diagram: &d, Bindings: []PlanDataModelBinding{{Change: "ownership", Element: "owns"}}}
			test.alter(m)
			if err := ValidatePlanDataModel(m); (err == nil) != test.valid {
				t.Fatalf("valid=%v: %v", test.valid, err)
			}
		})
	}
}

func TestPlanRejectsNullAssessmentAndUnknownFields(t *testing.T) {
	for _, body := range []string{`{"data_model":null}`, `{"unknown":true}`, `{"data_model":{"changes":[],"summary":"None","unknown":true}}`} {
		var manifest PlanManifest
		if err := json.Unmarshal([]byte(body), &manifest); err == nil {
			t.Fatalf("accepted %s", body)
		}
	}
}

func TestPlanDataModelPublishedSchema(t *testing.T) {
	compiler := jsonschema.NewCompiler()
	diagram, err := os.ReadFile(filepath.Join("..", "..", "schema", "v5", "diagram.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	resource, err := jsonschema.UnmarshalJSON(strings.NewReader(string(diagram)))
	if err != nil {
		t.Fatal(err)
	}
	if err := compiler.AddResource("https://changesaga.dev/schema/v5/diagram.schema.json", resource); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile(filepath.Join("..", "..", "schema", "v5", "plan.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	baseline := `{"summary":"Inspect existing context.","changes":[],"diagram":{"version":1,"width":1000,"height":600,"elements":[{"id":"entity","kind":"node","shape":"rect","x":20,"y":20,"width":400,"height":150,"label":"Existing entity","style":"normal","source":{"target":"urn:change-saga:app:data-entity:project","revision":"sha256:` + strings.Repeat("a", 64) + `"}}]}}`
	for _, test := range []struct {
		name, model string
		valid       bool
	}{
		{"native entity baseline", baseline, true},
		{"native baseline requires digest", strings.Replace(baseline, "sha256:"+strings.Repeat("a", 64), "latest", 1), false},
		{"native baseline requires entity", strings.Replace(baseline, ":data-entity:", ":component:", 1), false},
		{"node cannot select relationship", strings.Replace(baseline, `"source":{`, `"source":{"relationship":"owns",`, 1), false},
		{"older Plan", "", true},
		{"explicit no changes", `{"summary":"No relationships change.","changes":[]}`, true},
		{"creation", `{"changes":[{"id":"owner","operation":"create","relation":"Ownership","after":"Account owns Project","rationale":"Stable ownership"}]}`, true},
		{"change", `{"changes":[{"id":"owner","operation":"change","relation":"Ownership","before":"Workspace owns Project","after":"Account owns Project","rationale":"Stable ownership"}]}`, true},
		{"deletion", `{"changes":[{"id":"owner","operation":"delete","relation":"Ownership","before":"Workspace owns Project","rationale":"Redundant ownership"}]}`, true},
		{"null assessment", `null`, false},
		{"missing changes", `{}`, false},
		{"null changes", `{"changes":null}`, false},
		{"unexplained no changes", `{"changes":[]}`, false},
		{"unknown field", `{"summary":"None","changes":[],"approved":true}`, false},
		{"missing replacement", `{"changes":[{"id":"owner","operation":"change","relation":"Ownership","before":"Workspace owns Project","rationale":"Stable ownership"}]}`, false},
		{"creation with before", `{"changes":[{"id":"owner","operation":"create","relation":"Ownership","before":"Workspace owns Project","after":"Account owns Project","rationale":"Stable ownership"}]}`, false},
		{"deletion with after", `{"changes":[{"id":"owner","operation":"delete","relation":"Ownership","before":"Workspace owns Project","after":"Account owns Project","rationale":"Stable ownership"}]}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := `{"$schema":"https://changesaga.dev/schema/v5/plan.schema.json","version":5,"id":"first","title":"First","created_at":"2026-11-27T00:00:00Z"`
			if test.model != "" {
				body += `,"data_model":` + test.model
			}
			value, err := jsonschema.UnmarshalJSON(strings.NewReader(body + "}"))
			if err != nil {
				t.Fatal(err)
			}
			if err := schema.Validate(value); (err == nil) != test.valid {
				t.Fatalf("valid=%v: %v", test.valid, err)
			}
		})
	}
}
