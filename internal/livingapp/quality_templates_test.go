package livingapp

import (
	"context"
	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
	"strings"
	"testing"
)

func selectorTemplateFixture() (*session, TestSelectionOptions) {
	s, o := bankTestPlanFixture()
	bank := &s.quality.Banks[0]
	bank.Blocks = nil
	bank.Template = "{{.Bank.Platform}}:{{join .Selectors \",\"}}\n"
	for i := range bank.Tests {
		bank.Tests[i].Selector = "refund"
	}
	bank.Tests[2].Selector = "unrelated"
	s.quality.Executions = []quality.Execution{quality.BankExecution(*bank)}
	return s, o
}
func TestBankTemplateSelectsDeduplicatesAndOwnsEveryOutputByte(t *testing.T) {
	s, o := selectorTemplateFixture()
	plan := selectFixture(s, o)
	got, err := QualityExecOutput(plan)
	if err != nil || !plan.Complete || got != "web:refund\n" || len(plan.Execution[0].TemplateTests) != 2 {
		t.Fatalf("bank output: %q %v %+v", got, err, plan.Gaps)
	}
	bank := &s.quality.Banks[0]
	bank.Template = "{{json .Selectors}}"
	s.quality.Executions = []quality.Execution{quality.BankExecution(*bank)}
	plan = selectFixture(s, o)
	got, err = QualityExecOutput(plan)
	if err != nil || got != `["refund"]` {
		t.Fatalf("CLI changed bank-defined JSON: %q %v", got, err)
	}
	// The same case can have a different platform output. Concatenation adds no
	// guessed headers, separators, shell syntax or output-format conversion.
	other := *bank
	other.ID = "ios"
	other.Platform = "ios"
	other.Template = "IOS{{range .Tests}}:{{.ID}}{{end}}\n"
	s.quality.Banks = append(s.quality.Banks, other)
	s.quality.Executions = append(s.quality.Executions, quality.BankExecution(other))
	plan = selectFixture(s, o)
	got, err = QualityExecOutput(plan)
	if err != nil || got != "[\"refund\"]IOS:unit:e2e\n" {
		t.Fatalf("bank contexts lost: %q %v", got, err)
	}
	for _, test := range plan.Tests {
		if len(test.Commands) != 2 {
			t.Fatalf("implementation mappings lost: %+v", test.Commands)
		}
	}
}
func TestBankTemplateMissingStaleAndInvalidBindingsStayExplicit(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		change     func(*quality.TestBank)
	}{
		{"missing", "missing_execution_template", func(b *quality.TestBank) { b.Template = ""; b.Blocks = []quality.ExecutionBlock{} }},
		{"source", "stale_execution_template", func(b *quality.TestBank) {
			b.TemplateCode = []coderef.Reference{{Commit: fixtureBase, Path: "runner.sh"}}
		}},
		{"binding", "execution_template_error", func(b *quality.TestBank) { b.Template = "{{.Unknown}}" }},
		{"stale case", "missing_command", func(b *quality.TestBank) {
			for i := range b.Tests {
				b.Tests[i].Cases[0].TestRevision = testRevisionURN(b.Tests[i].ID, "old")
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, o := selectorTemplateFixture()
			tc.change(&s.quality.Banks[0])
			s.quality.Executions = []quality.Execution{quality.BankExecution(s.quality.Banks[0])}
			plan := selectFixture(s, o)
			out, err := QualityExecOutput(plan)
			fatal := tc.code == "execution_template_error" || tc.code == "missing_execution_template"
			if (err != nil) != fatal || out != "" || plan.Complete {
				t.Fatalf("invalid template emitted output %q %v %+v", out, err, plan.Gaps)
			}
			found := false
			for _, gap := range plan.Gaps {
				found = found || gap.Code == tc.code
			}
			if !found {
				t.Fatalf("missing %s: %+v", tc.code, plan.Gaps)
			}
		})
	}
}
func TestBankTemplateCanExposeGapsAndKeepCurrentCandidates(t *testing.T) {
	s, o := selectorTemplateFixture()
	s.quality.Banks[0].Template = "{{range .Gaps}}{{.Code}}\n{{end}}{{join .Selectors \",\"}}"
	s.quality.Executions = []quality.Execution{quality.BankExecution(s.quality.Banks[0])}
	s.quality.TestCases[0].CurrentRevision.Steps = append(s.quality.TestCases[0].CurrentRevision.Steps, quality.Step{ID: "manual", Action: "Inspect", ExpectedResult: "Readable"})
	s.quality.Banks[0].Tests[0].Cases[0].Steps = []string{"assert"}
	s.quality.Executions = []quality.Execution{quality.BankExecution(s.quality.Banks[0])}
	plan := selectFixture(s, o)
	out, err := QualityExecOutput(plan)
	if err != nil || plan.Complete || !strings.Contains(out, "manual_portion\n") || !strings.HasSuffix(out, "refund") {
		t.Fatalf("partial data unavailable to template: %q %v %+v", out, err, plan.Gaps)
	}
	report := s.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "")
	if report.Execution.Covered != 1 {
		t.Fatalf("template-only instructions unavailable: %+v", report)
	}
}

func TestBankTemplatesExposeOtherBankBindingFailures(t *testing.T) {
	s, o := selectorTemplateFixture()
	s.quality.Banks[0].Template = "{{.Complete}}|{{len .Gaps}}"
	other := s.quality.Banks[0]
	other.ID = "invalid"
	other.Template = "{{.NoSuchBinding}}"
	s.quality.Banks = append(s.quality.Banks, other)
	s.quality.Executions = []quality.Execution{quality.BankExecution(s.quality.Banks[0]), quality.BankExecution(other)}
	plan := selectFixture(s, o)
	out, err := QualityExecOutput(plan)
	if err == nil || out != "" || len(plan.Execution) != 2 || plan.Execution[0].Output != "false|1" {
		t.Fatalf("template received misleading completeness: %q %v %+v", out, err, plan.Gaps)
	}
}

func TestBankTemplateCurrencyUsesItsOwnDependencies(t *testing.T) {
	s, o := selectorTemplateFixture()
	s.quality.Banks[0].Blocks = []quality.ExecutionBlock{{ID: "legacy-notes", Kind: "instructions", Prose: "Old runner documentation", Code: []coderef.Reference{{Commit: fixtureBase, Path: "old-runner.sh"}}}}
	s.quality.Executions = []quality.Execution{quality.BankExecution(s.quality.Banks[0])}
	plan := selectFixture(s, o)
	out, err := QualityExecOutput(plan)
	if err != nil || out != "web:refund\n" || !plan.Execution[0].TemplateCurrent {
		t.Fatalf("unrelated documented runner staled output template: %q %v %+v", out, err, plan.Gaps)
	}
}

func TestBankTestOnlyChangesKeepUnrelatedCriteriaOutsideSelection(t *testing.T) {
	s, _ := selectorTemplateFixture()
	changes := gitdiff.ChangeSet{BaseOID: fixtureBase, HeadOID: fixtureHead, Atoms: []gitdiff.Atom{{Key: "assertion", Kind: "line", Path: "e2e_test.go", Side: "new", Line: 6}}}
	plan := s.selectQualityTests(context.Background(), &saga.Review{}, reviewstate.Range{BaseOID: fixtureBase, HeadOID: fixtureHead}, changes, coderesolve.Pinned{}, nil, TestSelectionOptions{})
	if !plan.Complete || len(plan.Tests) != 1 || plan.Tests[0].TestCase != testURN("e2e") || len(plan.Execution) != 1 || len(plan.Execution[0].TemplateTests) != 1 {
		t.Fatalf("test-only edit fanned out through the story: %+v", plan)
	}
	if len(plan.Tests[0].Criteria) != 1 || plan.Tests[0].Criteria[0] != criterionURN("eligible") {
		t.Fatal(plan.Tests)
	}
}

func TestBankTestOnlyChangesDoNotInventManualStepsFromUnselectedEntries(t *testing.T) {
	s, _ := selectorTemplateFixture()
	for i := range s.quality.TestCases {
		if s.quality.TestCases[i].Identity.ID == "e2e" {
			s.quality.TestCases[i].CurrentRevision.Steps = append(s.quality.TestCases[i].CurrentRevision.Steps, quality.Step{ID: "other", Action: "Check another outcome", ExpectedResult: "Expected"})
		}
	}
	bank := &s.quality.Banks[0]
	for i := range bank.Tests {
		if bank.Tests[i].ID != "e2e" {
			continue
		}
		bank.Tests[i].Cases[0].Steps = []string{"assert"}
		other := bank.Tests[i]
		other.ID = "e2e-other"
		other.Cases = []quality.ExecutionMapping{{TestCase: testURN("e2e"), TestRevision: testRevisionURN("e2e", "r1"), Steps: []string{"other"}}}
		other.Code = []coderef.Reference{{Commit: fixtureHead, Path: "other_test.go", Start: 5, End: 8}}
		bank.Tests = append(bank.Tests, other)
		break
	}
	s.quality.Executions = []quality.Execution{quality.BankExecution(*bank)}
	changes := gitdiff.ChangeSet{BaseOID: fixtureBase, HeadOID: fixtureHead, Atoms: []gitdiff.Atom{{Key: "assertion", Kind: "line", Path: "e2e_test.go", Side: "new", Line: 6}}}
	plan := s.selectQualityTests(context.Background(), &saga.Review{}, reviewstate.Range{BaseOID: fixtureBase, HeadOID: fixtureHead}, changes, coderesolve.Pinned{}, nil, TestSelectionOptions{})
	if !plan.Complete || len(plan.Execution) != 1 || len(plan.Execution[0].TemplateTests) != 1 || plan.Execution[0].TemplateTests[0].Cases[0].Steps[0] != "assert" {
		t.Fatalf("unselected implemented step reported manual: %+v", plan)
	}
}
