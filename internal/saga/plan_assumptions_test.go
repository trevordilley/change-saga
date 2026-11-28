package saga

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	jsonschema "github.com/santhosh-tekuri/jsonschema/v6"
)

func TestPlanAssumptionsKeepHumanInputAndAssessmentDistinct(t *testing.T) {
	valid := `{"human_input":"Explicit human answer in the test scenario","initial":[{"id":"boundary","title":"Existing boundary","statement":"The existing boundary supports the chosen approach.","check":"Inspect the boundary contract and run the scoped experiment.","if_false":"Revisit the affected approach."}],"outcome":[]}`
	cases := []struct {
		name, body string
		ok         bool
	}{
		{"human input", valid, true},
		{"explicit none", `{"human_input":"Human explicitly identified none in this test scenario","initial":[],"outcome":[]}`, true},
		{"missing input", strings.Replace(valid, `"Explicit human answer in the test scenario"`, `""`, 1), false},
		{"unknown field", strings.Replace(valid, `"initial":`, `"invented":true,"initial":`, 1), false},
		{"missing set", `{"human_input":"Human response","initial":[]}`, false},
		{"null set", strings.Replace(valid, `"outcome":[]`, `"outcome":null`, 1), false},
		{"null status", strings.Replace(valid, `"id":"boundary"`, `"id":"boundary","status":null`, 1), false},
		{"unknown status", strings.Replace(valid, `"id":"boundary"`, `"id":"boundary","status":"done"`, 1), false},
		{"unsupported pass", strings.Replace(valid, `"id":"boundary"`, `"id":"boundary","status":"supported"`, 1), false},
		{"unsupported refutation", strings.Replace(valid, `"id":"boundary"`, `"id":"boundary","status":"refuted"`, 1), false},
		{"recorded refutation", strings.Replace(valid, `"id":"boundary"`, `"id":"boundary","status":"refuted","evidence":"Scoped experiment contradicted the premise."`, 1), true},
		{"inconclusive evidence", strings.Replace(valid, `"id":"boundary"`, `"id":"boundary","evidence":"Experiment is not yet conclusive."`, 1), true},
		{"unknown record field", strings.Replace(valid, `"id":"boundary"`, `"id":"boundary","approved":true`, 1), false},
	}
	compiler := jsonschema.NewCompiler()
	raw, err := os.ReadFile(filepath.Join("..", "..", "schema", "v5", "diagram.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	resource, err := jsonschema.UnmarshalJSON(strings.NewReader(string(raw)))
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
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var value PlanAssumptions
			err := json.Unmarshal([]byte(c.body), &value)
			if err == nil {
				err = ValidatePlanAssumptions(&value)
			}
			if (err == nil) != c.ok {
				t.Fatalf("valid=%v: %v", c.ok, err)
			}
			body := `{"$schema":"https://changesaga.dev/schema/v5/plan.schema.json","version":5,"id":"p","title":"P","created_at":"2026-11-28T00:00:00Z","assumptions":` + c.body + `}`
			decoded, err := jsonschema.UnmarshalJSON(strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			if err := schema.Validate(decoded); (err == nil) != c.ok {
				t.Fatalf("schema valid=%v: %v", c.ok, err)
			}
		})
	}
	var null PlanManifest
	if err := json.Unmarshal([]byte(`{"assumptions":null}`), &null); err == nil {
		t.Fatal("null assumptions accepted")
	}
}

func TestPlanAssumptionsScopeStableIdentityAndTaskReferences(t *testing.T) {
	one := PlanAssumption{ID: "premise", Title: "Premise", Statement: "A consequential premise", Check: "Run the scoped check", IfFalse: "Replan this Task", Tasks: []string{"a"}}
	wide := one
	wide.ID = "outcome"
	wide.Tasks = nil
	p := &Plan{PlanManifest: PlanManifest{Assumptions: &PlanAssumptions{HumanInput: "Human test input", Initial: []PlanAssumption{one}, Outcome: []PlanAssumption{wide}}}, Target: PlanTarget("app", "p")}
	if err := ValidatePlanAssumptions(p.Assumptions); err != nil {
		t.Fatal(err)
	}
	if err := ValidatePlanAssumptionTasks(p.Assumptions, []TaskManifest{{ID: "a"}}); err != nil {
		t.Fatal(err)
	}
	if err := ValidatePlanAssumptionTasks(p.Assumptions, []TaskManifest{{ID: "b"}}); err == nil {
		t.Fatal("dangling Task accepted")
	}
	if len(p.AssumptionsForTask("a")) != 2 || len(p.AssumptionsForTask("b")) != 1 {
		t.Fatal("lost direct or Plan-wide scope")
	}
	target := p.AssumptionRecords()[0].Target
	p.Assumptions.Initial = []PlanAssumption{}
	p.Assumptions.Outcome = append(p.Assumptions.Outcome, one)
	if p.AssumptionRecords()[1].Target != target {
		t.Fatal("classification changed stable identity")
	}
	p.Assumptions.Initial = []PlanAssumption{one}
	if err := ValidatePlanAssumptions(p.Assumptions); err == nil {
		t.Fatal("duplicate ID across sets accepted")
	}
}
