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

func TestBankTemplateRoundTripAndInertRendering(t *testing.T) {
	root := newQualitySaga(t, false)
	bank := testBankFixture()
	bank.Blocks = nil
	bank.Tests[0].Selector = "Category=Smoke"
	bank.Template = "dotnet test --filter {{shquote (join .Selectors \"|\")}}\n"
	if _, err := SetBank(root, bank, false); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(bank, doc.Banks[0]) {
		t.Fatal("template/selector changed")
	}
	output, err := RenderBankTemplate(bank.Template, TemplateData{Selectors: []string{"Category=Smoke", "Name=O'Brien"}})
	if err != nil || output != "dotnet test --filter 'Category=Smoke|Name=O'\"'\"'Brien'\n" {
		t.Fatalf("interpolation: %q %v", output, err)
	}
	for _, body := range []string{"{{", "{{exec \"touch marker\"}}", "{{.Unknown}}"} {
		bad := bank
		bad.Template = body
		if ValidateBank(bad, "checkout") == nil {
			t.Fatalf("invalid template accepted: %s", body)
		}
	}
	// Old bank documents remain readable; emission needs an explicit template.
	bank.Template = ""
	bank.Blocks = []ExecutionBlock{}
	if _, err := SetBank(root, bank, false); err != nil {
		t.Fatal(err)
	}
}

func TestBankTemplateValidatesPartialBranchesAndManifestCasing(t *testing.T) {
	for _, body := range []string{
		"{{range .Gaps}}{{.Bogus}}{{end}}",
		"{{if not .Complete}}{{.Bogus}}{{end}}",
		"{{range .Tests}}{{if not .Current}}{{.Bogus}}{{end}}{{end}}",
		"{{range .Blocks}}{{if not .Current}}{{.Bogus}}{{end}}{{end}}",
	} {
		bank := testBankFixture()
		bank.Template = body
		if err := ValidateBankTemplate(bank); err == nil {
			t.Fatalf("partial binding accepted: %s", body)
		}
	}
	data := TemplateData{Bank: TemplateBank{ID: "dotnet"}, Cases: []TemplateCase{{TestCase: "case"}}, Blocks: []TemplateBlock{{Current: true, SelectedTests: []string{"case"}}}}
	out, err := RenderBankTemplate("{{json .}}", data)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &manifest); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"bank", "against", "head", "complete", "tests", "selectors", "cases", "blocks", "gaps"} {
		if _, ok := manifest[key]; !ok {
			t.Fatalf("missing manifest field %s: %s", key, out)
		}
	}
	if strings.Contains(out, `"TestCase"`) || strings.Contains(out, `"SelectedTests"`) || !strings.Contains(out, `"test_case":"case"`) || !strings.Contains(out, `"selected_tests":["case"]`) {
		t.Fatal(out)
	}
	out, err = RenderBankTemplate("{{psquote .Bank.Title}}", TemplateData{Bank: TemplateBank{Title: "O'Brien $env:HOME `test"}})
	if err != nil || out != "'O''Brien $env:HOME `test'" {
		t.Fatalf("PowerShell quoting: %q %v", out, err)
	}
}

func TestBankTemplateProseLinesAndOutputLimit(t *testing.T) {
	output, err := RenderBankTemplate("{{range lines .Bank.Title}}# {{.}}\n{{end}}", TemplateData{Bank: TemplateBank{Title: "Setup\nEnvironment"}})
	if err != nil || output != "# Setup\n# Environment\n" {
		t.Fatalf("prose interpolation: %q %v", output, err)
	}
	if output, err = RenderBankTemplate("prefix{{.Bank.Title}}", TemplateData{Bank: TemplateBank{Title: strings.Repeat("x", MaxTemplateOutputBytes)}}); err == nil || output != "" {
		t.Fatal("over-limit or partial output escaped renderer")
	}
}
