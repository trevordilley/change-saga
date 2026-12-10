package quality

import (
	"bytes"
	"encoding/json"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/twentyideas/changesaga/internal/coderef"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func testBankFixture() TestBank {
	old := executionFixture()
	bank := TestBank{Schema: BankSchemaURL, Version: Version, ID: "web", Title: "Web automated tests", Platform: "web", Runtime: "Node", Tests: []AutomatedTest{{ID: "smoke", Title: "Smoke suite", Level: "e2e", Cases: old.Blocks[2].Tests, Code: []coderef.Reference{{Commit: strings.Repeat("a", 40), Path: "tests/smoke.js", Digest: "sha256:" + strings.Repeat("b", 64)}}}}, Blocks: old.Blocks}
	bank.Blocks[2].Tests = nil
	bank.Blocks[2].AutomatedTests = []string{"smoke"}
	return bank
}
func TestBankRoundTripAndStrictMapping(t *testing.T) {
	root := newQualitySaga(t, false)
	bank := testBankFixture()
	if _, err := SetBank(root, bank, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, BankPath(bank.ID))); !os.IsNotExist(err) {
		t.Fatal("dry-run wrote")
	}
	if _, err := SetBank(root, bank, false); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Banks) != 1 || !reflect.DeepEqual(doc.Banks[0], bank) {
		t.Fatalf("roundtrip: %+v", doc.Banks)
	}
	if len(doc.Executions) != 1 || !reflect.DeepEqual(doc.Executions[0].Blocks[2].Tests[0], bank.Tests[0].Cases[0]) {
		t.Fatal("projection lost mapping")
	}
	for _, bad := range []func(*TestBank){func(b *TestBank) { b.Tests[0].Level = "automated" }, func(b *TestBank) { b.Blocks[2].AutomatedTests = []string{"missing"} }, func(b *TestBank) { b.Tests[0].Code = nil }, func(b *TestBank) { b.Platform = "" }} {
		b := testBankFixture()
		bad(&b)
		if ValidateBank(b, "checkout") == nil {
			t.Fatal("invalid bank accepted")
		}
	}
}
func TestGlobalCasePreservesPinsAcrossStorageMove(t *testing.T) {
	root := newQualitySaga(t, false)
	addDeadline(t, root)
	before := loadDeadline(t, root)
	dir := filepath.Join(root, RootDir, "test-cases")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(testPackage(root, "deadline"), filepath.Join(dir, "deadline.test")); err != nil {
		t.Fatal(err)
	}
	after := loadDeadline(t, root)
	if after.Feature != "" || !reflect.DeepEqual(before.CurrentRevision, after.CurrentRevision) || !reflect.DeepEqual(before.Evidence, after.Evidence) {
		t.Fatalf("move changed identity or pins: %+v", after)
	}
	if _, err := ReviseTestCase(root, ReviseTestCaseInput{TestCase: deadlineURN, Definition: deadlineDefinition()}); err != nil {
		t.Fatal(err)
	}
}

func TestBankPublishedSchemaMatchesWriter(t *testing.T) {
	schema, err := jsonschema.NewCompiler().Compile(filepath.Join("..", "..", "schema", "v5", "test-bank.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(testBankFixture())
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if err = schema.Validate(value); err != nil {
		t.Fatal(err)
	}
	value.(map[string]any)["result"] = "passed"
	if schema.Validate(value) == nil {
		t.Fatal("schema accepted execution result")
	}
}
