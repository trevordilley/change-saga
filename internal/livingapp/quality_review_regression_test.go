package livingapp

import (
	"context"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestQualityBankCurrentCoverageHonorsCanonicalProductEvidence(t *testing.T) {
	for _, mode := range []string{"current", "stale source", "stale definition", "historical head", "other step"} {
		t.Run(mode, func(t *testing.T) {
			s, o := bankTestPlanFixture()
			s.requirements.Stories[0].CurrentLifecycle.State = requirements.StateAccepted
			tc := &s.quality.TestCases[1]
			e := quality.Evidence{ID: "product", Role: quality.EvidenceImplementationUnderTest, TestRevision: testRevisionURN("e2e", "r1"), Code: []coderef.Reference{{Commit: fixtureHead, Path: "product.go", Start: 1, End: 1}}}
			if mode != "current" {
				e.Code[0].Commit = fixtureBase
			}
			if mode == "stale definition" {
				e.TestRevision = testRevisionURN("e2e", "old")
			}
			if mode == "other step" {
				tc.CurrentRevision.Steps = []quality.Step{{ID: "assert", Action: "Assert", ExpectedResult: "Valid", Criteria: []string{criterionURN("eligible")}}, {ID: "other", Action: "Inspect", ExpectedResult: "Valid", Criteria: []string{criterionURN("cutoff")}}}
				e.Steps = []string{"other"}
				s.quality.Banks[0].Tests[1].Cases[0].Steps = []string{"assert"}
			}
			tc.Evidence = append(tc.Evidence, e)
			if mode != "historical head" {
				tc.EvidenceHeads = append(tc.EvidenceHeads, testURN("e2e")+":evidence:product")
			}
			s.quality.Executions = []quality.Execution{quality.BankExecution(s.quality.Banks[0])}
			report := s.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "")
			want := 1
			if mode == "stale source" || mode == "stale definition" {
				want = 0
			}
			if report.E2E.Covered != want || report.Definitions.Covered != 2 {
				t.Fatalf("%s: %+v", mode, report)
			}
			if want == 0 {
				plan := selectFixture(s, o)
				found := false
				for _, gap := range plan.Gaps {
					found = found || gap.Code == "automated_implementation_issue" && strings.Contains(gap.Message, "implementation_under_test")
				}
				if !found || plan.Complete {
					t.Fatalf("stale product omitted from plan: %+v", plan)
				}
				for _, gap := range plan.Gaps {
					if gap.Code == "missing_test_code" && gap.Target == testURN("e2e") {
						t.Fatalf("product currency hid current test source: %+v", plan)
					}
				}
				retained := false
				for _, execution := range plan.Execution {
					for _, entry := range execution.TemplateTests {
						if entry.ID == "e2e" {
							retained = !entry.Current && len(entry.Issues) > 0
						}
					}
				}
				if !retained {
					t.Fatalf("stale product dropped authored test candidate: %+v", plan)
				}
			}
		})
	}
}

func TestQualityLegacyCaseCriteriaSurviveCompleteStepMapping(t *testing.T) {
	s, _ := bankTestPlanFixture()
	s.requirements.Stories[0].CurrentLifecycle.State = requirements.StateAccepted
	before := s.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "")
	s.quality.Banks[0].Tests[1].Cases[0].Steps = []string{"assert"}
	s.quality.Executions = []quality.Execution{quality.BankExecution(s.quality.Banks[0])}
	after := s.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "")
	if before.E2E.Covered != 1 || after.E2E.Covered != before.E2E.Covered || after.Execution.Covered != before.Execution.Covered {
		t.Fatalf("whole mapping %+v; complete steps %+v", before, after)
	}
	s.quality.TestCases[1].CurrentRevision.Steps = append(s.quality.TestCases[1].CurrentRevision.Steps, quality.Step{ID: "unknown-criterion-step", Action: "Inspect", ExpectedResult: "Valid"})
	partial := s.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "")
	if partial.E2E.Covered != 0 {
		t.Fatal("partial implicit criteria established E2E", partial)
	}
	found := false
	for _, c := range partial.Criteria {
		for _, candidate := range c.Candidates {
			for _, reason := range candidate.Reasons {
				found = found || strings.Contains(reason, "partial automated step mapping")
			}
		}
	}
	if !found {
		t.Fatal(partial)
	}
}

func TestQualityPartialStepsDoNotPoolAcrossPlatforms(t *testing.T) {
	for _, samePlatform := range []bool{false, true} {
		t.Run(map[bool]string{false: "different platforms", true: "same platform"}[samePlatform], func(t *testing.T) {
			s, o := selectorTemplateFixture()
			s.quality.TestCases[1].CurrentRevision.Steps = []quality.Step{{ID: "s1", Action: "One", ExpectedResult: "Valid"}, {ID: "s2", Action: "Two", ExpectedResult: "Valid"}}
			web := &s.quality.Banks[0]
			web.Tests[1].Cases[0].Steps = []string{"s1"}
			other := *web
			other.ID = "other"
			other.Platform = "ios"
			if samePlatform {
				other.Platform = web.Platform
			}
			other.Tests = append([]quality.AutomatedTest{}, web.Tests...)
			other.Tests[1].Cases = []quality.ExecutionMapping{{TestCase: web.Tests[1].Cases[0].TestCase, TestRevision: web.Tests[1].Cases[0].TestRevision, Steps: []string{"s2"}}}
			s.quality.Banks = append(s.quality.Banks, other)
			s.quality.Executions = []quality.Execution{quality.BankExecution(*web), quality.BankExecution(other)}
			plan := selectFixture(s, o)
			manual := 0
			for _, g := range plan.Gaps {
				if g.Code == "manual_portion" {
					manual++
				}
			}
			want := 2
			if samePlatform {
				want = 0
			}
			if manual != want || plan.Complete != samePlatform {
				t.Fatalf("partial platform scope: %+v", plan.Gaps)
			}
		})
	}
}

func TestQualityTemplateExecutionAvailabilityRequiresRelevantBlockCurrency(t *testing.T) {
	for _, unrelated := range []bool{false, true} {
		t.Run(map[bool]string{false: "shared setup", true: "unrelated invocation"}[unrelated], func(t *testing.T) {
			s, _ := bankTestPlanFixture()
			s.requirements.Stories[0].CurrentLifecycle.State = requirements.StateAccepted
			block := 1
			if unrelated {
				block = 3
			}
			s.quality.Banks[0].Blocks[block].Code = []coderef.Reference{{Commit: fixtureBase, Path: "runner.sh", Start: 1, End: 1}}
			s.quality.Executions = []quality.Execution{quality.BankExecution(s.quality.Banks[0])}
			report := s.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "")
			want := 0
			if unrelated {
				want = 2
			}
			if report.Execution.Covered != want || report.E2E.Covered != 1 {
				t.Fatalf("independent axes/relevant dependency: %+v", report)
			}
		})
	}
}

func TestQualityInactiveCaseMappingIsExplicitForTestOnlySelection(t *testing.T) {
	for _, state := range []quality.LifecycleState{quality.StateRetired, quality.StateDeprecated} {
		for _, linked := range []bool{false, true} {
			t.Run(string(state)+map[bool]string{false: " unlinked", true: " linked"}[linked], func(t *testing.T) {
				s, _ := selectorTemplateFixture()
				s.quality.TestCases[1].CurrentLifecycle.State = state
				if !linked {
					relations := s.requirements.Relations[:0]
					for _, r := range s.requirements.Relations {
						if r.From != testURN("e2e") {
							relations = append(relations, r)
						}
					}
					s.requirements.Relations = relations
				}
				changes := gitdiff.ChangeSet{BaseOID: fixtureHead, HeadOID: fixtureHead, Atoms: []gitdiff.Atom{{Key: "test", Kind: "line", Path: "e2e_test.go", Side: "new", Line: 6}}}
				plan := s.selectQualityTests(context.Background(), &saga.Review{}, reviewstate.Range{BaseOID: fixtureHead, HeadOID: fixtureHead}, changes, coderesolve.Pinned{}, nil, TestSelectionOptions{})
				found := false
				for _, g := range plan.Gaps {
					found = found || g.Code == "inactive_case_mapping" && strings.Contains(g.Target, ":automated-test:e2e")
				}
				if !found || plan.Complete || len(plan.Tests) != 0 || len(plan.Execution) != 0 {
					t.Fatalf("inactive case source silently disappeared: %+v", plan)
				}
			})
		}
	}
}

func TestQualityProductEvidenceDoesNotStaleOtherSelectedEntry(t *testing.T) {
	s, _ := selectorTemplateFixture()
	tc := &s.quality.TestCases[1]
	tc.CurrentRevision.Steps = []quality.Step{{ID: "assert", Action: "One", ExpectedResult: "Valid", Criteria: []string{criterionURN("eligible")}}, {ID: "other", Action: "Two", ExpectedResult: "Valid", Criteria: []string{criterionURN("cutoff")}}}
	tc.Evidence = append(tc.Evidence, quality.Evidence{ID: "other-product", Role: quality.EvidenceImplementationUnderTest, TestRevision: testRevisionURN("e2e", "r1"), Steps: []string{"other"}, Code: []coderef.Reference{{Commit: fixtureBase, Path: "other-product.go", Start: 1, End: 1}}})
	tc.EvidenceHeads = append(tc.EvidenceHeads, testURN("e2e")+":evidence:other-product")
	bank := &s.quality.Banks[0]
	bank.Tests[1].Cases[0].Steps = []string{"assert"}
	other := bank.Tests[1]
	other.ID = "other-e2e"
	other.Code = []coderef.Reference{{Commit: fixtureHead, Path: "other_e2e_test.go", Start: 5, End: 8}}
	other.Cases = []quality.ExecutionMapping{{TestCase: testURN("e2e"), TestRevision: testRevisionURN("e2e", "r1"), Steps: []string{"other"}}}
	bank.Tests = append(bank.Tests, other)
	s.quality.Executions = []quality.Execution{quality.BankExecution(*bank)}
	changes := gitdiff.ChangeSet{BaseOID: fixtureHead, HeadOID: fixtureHead, Atoms: []gitdiff.Atom{{Key: "test", Kind: "line", Path: "e2e_test.go", Side: "new", Line: 6}}}
	plan := s.selectQualityTests(context.Background(), &saga.Review{}, reviewstate.Range{BaseOID: fixtureHead, HeadOID: fixtureHead}, changes, coderesolve.Pinned{}, nil, TestSelectionOptions{})
	if !plan.Complete || len(plan.Execution) != 1 || len(plan.Execution[0].TemplateTests) != 1 || plan.Execution[0].TemplateTests[0].ID != "e2e" || !plan.Tests[0].Implementations[0].Current {
		t.Fatalf("unrelated product dependency tainted selected entry: %+v", plan)
	}
}
