package quality

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/qualityid"
)

func executionFixture() Execution {
	return Execution{Schema: ExecutionSchemaURL, Version: Version, Title: "Run verification", Blocks: []ExecutionBlock{
		{ID: "requirements", Kind: "instructions", Prose: "Install .NET, Java or Node as appropriate. See [setup](https://example.com/setup).\n\nManual account setup is required."},
		{ID: "setup", Kind: "setup", Prose: "Prepare the fixture once.", Shell: "export APP_ENV=test\n./scripts/prepare.sh"},
		{ID: "suite", Kind: "invocation", Cwd: "apps/web", Prose: "Run the smoke label.", Shell: "npm test -- --grep smoke", Tests: []ExecutionMapping{{TestCase: "urn:change-saga:checkout:test-case:deadline", TestRevision: "sha256:" + strings.Repeat("a", 64)}}},
		{ID: "cleanup", Kind: "cleanup", Shell: "./scripts/cleanup.sh"},
	}}
}

func TestExecutionRoundTripDryRunAndOldSaga(t *testing.T) {
	root := newQualitySaga(t, false)
	doc, err := Load(root)
	if err != nil || len(doc.Executions) != 0 {
		t.Fatalf("old saga: %+v %v", doc, err)
	}
	value := executionFixture()
	result, err := SetExecution(root, "core", value, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, result.Path)); !os.IsNotExist(err) {
		t.Fatalf("dry run wrote: %v", err)
	}
	if _, err := SetExecution(root, "core", value, false); err != nil {
		t.Fatal(err)
	}
	doc, err = Load(root)
	if err != nil {
		t.Fatal(err)
	}
	got := doc.Executions[0]
	got.Feature = ""
	if !reflect.DeepEqual(value, got) {
		t.Fatalf("roundtrip changed prose/code/order/cwd: %#v", got)
	}
	value.Blocks[2].Shell = "dotnet test --filter Category=Smoke"
	if _, err := SetExecution(root, "core", value, false); err != nil {
		t.Fatal(err)
	}
	doc, err = Load(root)
	if err != nil || doc.Executions[0].Blocks[2].ID != "suite" {
		t.Fatalf("stable edit: %+v %v", doc, err)
	}
}

func TestExecutionStrictValidationAndUnresolvedLinks(t *testing.T) {
	for _, mutate := range []func(*Execution){
		func(e *Execution) { e.Blocks[2].Tests = nil }, func(e *Execution) { e.Blocks[2].Cwd = "../outside" },
		func(e *Execution) { e.Blocks[1].ID = "requirements" }, func(e *Execution) { e.Blocks[0].Shell = "echo unsafe" },
		func(e *Execution) { e.Blocks[2].Tests[0].TestCase = "not-a-case" }, func(e *Execution) { e.Blocks[2].Tests[0].TestRevision = "HEAD" },
		func(e *Execution) {
			e.Blocks[2].Code = []coderef.Reference{{Commit: "HEAD", Path: "package.json", Digest: "bad"}}
		},
	} {
		e := executionFixture()
		mutate(&e)
		if err := ValidateExecution(e, "checkout"); err == nil {
			t.Fatalf("accepted invalid document: %+v", e)
		}
	}
	// A deleted but well-formed link stays readable and is explicitly unresolved.
	e := executionFixture()
	issues := ExecutionIssues(Document{SagaID: "checkout"}, e, e.Blocks[2], nil)
	if !strings.Contains(strings.Join(issues[e.Blocks[2].Tests[0].TestCase], " "), "missing") {
		t.Fatal(issues)
	}
	root := newQualitySaga(t, false)
	if _, err := SetExecution(root, "core", e, false); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, ExecutionPath("core")))
	var raw map[string]any
	_ = json.Unmarshal(data, &raw)
	raw["result"] = "passed"
	writeJSON(t, filepath.Join(root, ExecutionPath("core")), raw)
	if _, err := Load(root); err == nil {
		t.Fatal("execution accepted results/unknown fields")
	}
}

func TestExecutionPinsOnlyActualDependencies(t *testing.T) {
	e := executionFixture()
	b := e.Blocks[2]
	u := b.Tests[0].TestCase
	test := TestCase{Identity: TestCaseIdentity{ID: "deadline"}, CurrentRevision: &Revision{ID: "sha256-" + strings.Repeat("a", 64), TestCase: u}, CurrentLifecycle: &LifecycleEvent{State: StateActive}}
	doc := Document{SagaID: "checkout", TestCases: []TestCase{test}}
	if got := ExecutionIssues(doc, e, b, nil)[u]; len(got) > 0 {
		t.Fatal(got)
	}
	test.CurrentRevision.ID = "r2"
	if got := ExecutionIssues(doc, e, b, nil)[u]; len(got) == 0 {
		t.Fatal("test definition edit did not stale mapping")
	}
	pin, _ := qualityid.Revision("checkout", "deadline", "r2")
	b.Tests[0].TestRevision = pin
	b.Code = []coderef.Reference{testCode("scripts/smoke.sh", strings.Repeat("a", 40))}
	if got := ExecutionIssues(doc, e, b, func(coderef.Reference) bool { return true })[u]; len(got) > 0 {
		t.Fatal("unchanged actual dependency stale", got)
	}
	if got := ExecutionIssues(doc, e, b, func(coderef.Reference) bool { return false })[u]; len(got) == 0 {
		t.Fatal("changed dependency not stale")
	}
}
