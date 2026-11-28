package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/saga"
)

func assumptionFixture() *saga.PlanAssumptions {
	return &saga.PlanAssumptions{HumanInput: "Synthetic test scenario: human supplied and confirmed these statements.", Initial: []saga.PlanAssumption{{ID: "premise", Title: "Existing contract", Statement: "The existing contract supports this approach.", Tasks: []string{"work"}, Check: "Run the existing contract probe.", IfFalse: "Revisit the affected work before continuing."}}, Outcome: []saga.PlanAssumption{{ID: "result", Title: "Expected behavior", Statement: "The expected behavior holds after implementation.", Check: "Compare the result to the human-agreed baseline.", IfFalse: "The implementation needs further work."}}}
}

func TestPlanCreationAsksHumanWithoutInventingAssumptions(t *testing.T) {
	root := newPlanFixture(t).root
	output := run(t, Plan, "create", "--id", "new", "--title", "New draft", "--json", root)
	var result struct {
		OK        bool     `json:"ok"`
		Questions []string `json:"questions"`
		Next      string   `json:"next"`
	}
	if err := json.Unmarshal([]byte(output), &result); err != nil || !result.OK || len(result.Questions) != 2 {
		t.Fatalf("creation: %s %v", output, err)
	}
	if !strings.HasPrefix(result.Questions[0], "Assumptions:") || !strings.HasPrefix(result.Questions[1], "Expectations:") || !strings.Contains(result.Next, "human") {
		t.Fatal("missing human interview")
	}
	if loadedPlan(t, root, "new").Assumptions != nil {
		t.Fatal("creator invented assumptions or an empty answer")
	}
	before := entityFiles(t, root)
	guide := run(t, Plan, "guide", "--plan", "new", root)
	for _, want := range []string{"have not been collected", "never supply or save", "human_input", "ambiguous scope"} {
		if !strings.Contains(guide, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if !reflect.DeepEqual(before, entityFiles(t, root)) {
		t.Fatal("guide recorded a fictional human response")
	}
}

func TestPlanAssumptionsPublicationQueriesAndJudgmentsStaySeparate(t *testing.T) {
	root := newPlanFixture(t).root
	run(t, Task, "add", "--plan", "first", "--id", "work", "--title", "Chosen implementation", "--story", planStoryURN, root)
	run(t, Plan, "add-phase", "--plan", "first", "--id", "gate", "--title", "Human review", "--checkpoint", root)
	run(t, Plan, "expect", "--plan", "first", "--checkpoint", "gate", "--id", "reviewed", "--statement", "The human reviewed this stretch", root)
	original := loadedPlan(t, root, "first")
	input := filepath.Join(t.TempDir(), "assumptions.json")
	value := assumptionFixture()
	save := func() {
		t.Helper()
		data, _ := json.Marshal(value)
		if err := os.WriteFile(input, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	save()
	before := entityFiles(t, root)
	run(t, Plan, "set", "--plan", "first", "--assumptions-source", input, "--dry-run", root)
	if !reflect.DeepEqual(before, entityFiles(t, root)) {
		t.Fatal("preview wrote assumptions")
	}
	run(t, Plan, "set", "--plan", "first", "--assumptions-source", input, root)
	published := entityFiles(t, root)
	result := run(t, Plan, "set", "--plan", "first", "--assumptions-source", input, "--json", root)
	var replay contentEditOutput
	if err := json.Unmarshal([]byte(result), &replay); err != nil || !replay.Replayed || !reflect.DeepEqual(published, entityFiles(t, root)) {
		t.Fatal("same-value replay wrote content")
	}
	value.Outcome[0].Tasks = []string{}
	save()
	result = run(t, Plan, "set", "--plan", "first", "--assumptions-source", input, "--json", root)
	if err := json.Unmarshal([]byte(result), &replay); err != nil || !replay.Replayed || !reflect.DeepEqual(published, entityFiles(t, root)) {
		t.Fatal("explicit empty Task scope was not an idempotent Plan-wide scope")
	}
	value.Outcome[0].Tasks = nil
	plan := loadedPlan(t, root, "first")
	if !reflect.DeepEqual(plan.Assumptions, value) || !reflect.DeepEqual(plan.Phases, original.Phases) {
		t.Fatal("publication lost input or changed checkpoint judgment")
	}
	var output bytes.Buffer
	if err := Query(context.Background(), []string{"plan", "--saga", root, "--plan", "first"}, &output); err != nil {
		t.Fatal(err)
	}
	var queried struct {
		Data struct {
			Plan struct {
				Assumptions *saga.PlanAssumptions       `json:"assumptions"`
				Records     []saga.PlanAssumptionRecord `json:"assumption_records"`
			} `json:"plan"`
		} `json:"data"`
	}
	if err := json.Unmarshal(output.Bytes(), &queried); err != nil || !reflect.DeepEqual(queried.Data.Plan.Assumptions, value) || len(queried.Data.Plan.Records) != 2 {
		t.Fatalf("query lost records: %s", &output)
	}
	if queried.Data.Plan.Records[0].Target != plan.Target+":assumption:premise" {
		t.Fatal("unstable target")
	}
	value.Initial[0].Status = "refuted"
	value.Initial[0].Evidence = "The scoped contract probe contradicted the premise."
	save()
	run(t, Plan, "set", "--plan", "first", "--assumptions-source", input, root)
	if report := run(t, Plan, "guide", "--plan", "first", root); !strings.Contains(report, "Assumption premise is refuted") || !strings.Contains(report, "Expectation result remains unverified") {
		t.Fatal(report)
	}
	if ready := run(t, Task, "list", "--plan", "first", "--ready", root); !strings.Contains(ready, "Chosen implementation") {
		t.Fatal("warning changed execution readiness")
	}
	if msg := refused(t, taskCommand, "remove", "--plan", "first", "--task", "work", root); !strings.Contains(msg, "assumption premise") {
		t.Fatal(msg)
	}
	run(t, Task, "done", "--plan", "first", "--task", "work", root)
	if got := loadedPlan(t, root, "first"); got.Assumptions.Outcome[0].Status != "" || got.Phases[0].Checkpoint.Passed != nil {
		t.Fatal("done Task asserted an outcome or checkpoint pass")
	}
	run(t, Plan, "set", "--plan", "first", "--title", "Updated draft", root)
	if !reflect.DeepEqual(loadedPlan(t, root, "first").Assumptions, value) {
		t.Fatal("omitted flag changed assumptions")
	}
	output.Reset()
	if err := Query(context.Background(), []string{"task", "--saga", root, "--task", "work"}, &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), `"assumptions"`) || !strings.Contains(output.String(), `:assumption:result`) {
		t.Fatal("Task query lost its Plan-wide outcome")
	}
	before = entityFiles(t, root)
	value.Initial[0].Tasks = []string{"absent"}
	save()
	if msg := refused(t, planCommand, "set", "--plan", "first", "--assumptions-source", input, root); !strings.Contains(msg, "not in this Plan") {
		t.Fatal(msg)
	}
	if !reflect.DeepEqual(before, entityFiles(t, root)) {
		t.Fatal("invalid link wrote content")
	}
}
