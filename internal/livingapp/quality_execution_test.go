package livingapp

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/reviewstate"
)

func executableTestPlanFixture() (*session, TestSelectionOptions) {
	s, _, _ := testPlanFixture()
	s.quality.SagaID = fixtureSaga
	for i := range s.quality.TestCases {
		s.quality.TestCases[i].CurrentRevision.TestCase = testURN(s.quality.TestCases[i].Identity.ID)
		s.quality.TestCases[i].CurrentRevision.Steps = []quality.Step{{ID: "assert", Action: "Exercise", ExpectedResult: "Expected outcome"}}
	}
	s.quality.Executions = []quality.Execution{{Feature: "core", Title: "Smoke suite", Blocks: []quality.ExecutionBlock{
		{ID: "requirements", Kind: "instructions", Prose: "Install the runtime. Manual fixture approval is needed."},
		{ID: "setup", Kind: "setup", Shell: "export APP_ENV=test\n./prepare.sh"},
		{ID: "smoke", Kind: "invocation", Cwd: "apps/web", Shell: "./smoke.sh --label refund", Tests: []quality.ExecutionMapping{{TestCase: testURN("unit"), TestRevision: testRevisionURN("unit", "r1")}, {TestCase: testURN("e2e"), TestRevision: testRevisionURN("e2e", "r1")}}},
		{ID: "unrelated", Kind: "invocation", Shell: "./other.sh", Tests: []quality.ExecutionMapping{{TestCase: testURN("unrelated"), TestRevision: testRevisionURN("unrelated", "r1")}}},
		{ID: "cleanup", Kind: "cleanup", Shell: "./cleanup.sh"},
	}}}
	return s, TestSelectionOptions{Story: storyURN}
}
func selectFixture(s *session, o TestSelectionOptions) ReviewTestPlan {
	_, r, c := testPlanFixture()
	return s.selectQualityTests(context.Background(), r, reviewstate.Range{BaseOID: fixtureBase, HeadOID: fixtureHead}, c, coderesolve.Pinned{}, nil, o)
}
func TestQualitySelectionSuiteSharedSetupOrderCwdNoLegacy(t *testing.T) {
	s, o := executableTestPlanFixture()
	plan := selectFixture(s, o)
	if !plan.Complete || len(plan.Tests) != 2 || len(plan.Execution) != 1 {
		t.Fatalf("plan: %+v", plan)
	}
	if len(plan.Execution[0].Blocks) != 4 {
		t.Fatalf("unrelated invocation leaked: %+v", plan.Execution)
	}
	script := TestPlanScript(plan)
	if strings.Count(script, "./prepare.sh") != 1 || strings.Count(script, "./smoke.sh --label refund") != 1 || strings.Contains(script, "go test -run") || strings.Contains(script, "./other.sh") {
		t.Fatal(script)
	}
	if !strings.Contains(script, "cd \"$saga_source_root\"/'apps/web'") {
		t.Fatal(script)
	}
	if !(strings.Index(script, "./prepare.sh") < strings.Index(script, "./smoke.sh") && strings.Index(script, "./smoke.sh") < strings.Index(script, "./cleanup.sh")) {
		t.Fatal(script)
	}
	if !strings.Contains(script, "# Install the runtime.") {
		t.Fatal("prose requirements lost", script)
	}
	if len(plan.Tests[0].Commands) != 1 || len(plan.Tests[1].Commands) != 1 {
		t.Fatal(plan.Tests)
	}
	// Criterion scopes deliberately retain sibling cases in the whole story.
	o.Story = ""
	o.Criterion = criterionURN("cutoff")
	if got := selectFixture(s, o); len(got.Tests) != 2 {
		t.Fatalf("criterion scope: %+v", got)
	}
}
func TestQualitySelectionManualMissingStaleAndUnmappedRemainExplicit(t *testing.T) {
	for _, tt := range []struct {
		name, code string
		change     func(*session)
	}{
		{"no command", "missing_command", func(s *session) { s.quality.Executions = nil }},
		{"stale mapping", "stale_execution_mapping", func(s *session) {
			s.quality.Executions[0].Blocks[2].Tests[0].TestRevision = testRevisionURN("unit", "old")
		}},
		{"manual", "manual_test", func(s *session) { s.quality.TestCases[0].CurrentRevision.Automation = quality.AutomationManual }},
		{"hybrid", "hybrid_test", func(s *session) { s.quality.TestCases[0].CurrentRevision.Automation = quality.AutomationHybrid }},
		{"instructions only", "instructions_only", func(s *session) {
			s.quality.Executions[0].Blocks[2].Shell = ""
			s.quality.Executions[0].Blocks[2].Prose = "Use the manual runner"
		}},
		{"product source stale", "test_evidence_issue", func(s *session) {
			e := quality.Evidence{ID: "product", Role: quality.EvidenceImplementationUnderTest, TestRevision: testRevisionURN("unit", "r1"), Code: []coderef.Reference{{Commit: fixtureBase, Path: "refund.go", Start: 3, End: 3}}}
			s.quality.TestCases[0].Evidence = append(s.quality.TestCases[0].Evidence, e)
			s.quality.TestCases[0].EvidenceHeads = append(s.quality.TestCases[0].EvidenceHeads, testURN("unit")+":evidence:product")
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, o := executableTestPlanFixture()
			tt.change(s)
			plan := selectFixture(s, o)
			if plan.Complete {
				t.Fatal(plan)
			}
			found := false
			for _, g := range plan.Gaps {
				found = found || g.Code == tt.code
			}
			if !found {
				t.Fatalf("missing %s: %+v", tt.code, plan.Gaps)
			}
			if !strings.Contains(TestPlanScript(plan), "# "+tt.code+":") {
				t.Fatal("partial script lost its gap comments")
			}
			if strings.Contains(TestPlanScript(plan), "\nexit 3\n") {
				t.Fatal("emitter imposed a completeness execution policy")
			}
			if len(plan.Tests) != 2 {
				t.Fatal("candidate hidden", plan.Tests)
			}
		})
	}
	s, o := executableTestPlanFixture()
	o.Story = ""
	o.All = true
	if plan := selectFixture(s, o); len(plan.Tests) != 3 {
		t.Fatalf("all excludes orphan: %+v", plan)
	}
}
func TestE2ECoverageCountsDefinitionsImplementationAndExecutionSeparately(t *testing.T) {
	s, _ := bankTestPlanFixture()
	s.requirements.Stories[0].CurrentLifecycle.State = requirements.StateAccepted
	s.quality.Banks[0].Tests[1].Level = "e2e"
	// One E2E criterion, sibling covered only by a unit case: partial story.
	report := s.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "")
	if report.E2E.Total != 2 || report.E2E.Covered != 1 || report.Definitions.Covered != 2 || report.Stories.Partially != 1 || report.Execution.Covered != 2 {
		t.Fatalf("report: %+v", report)
	}
	// A second accepted story with no tests stays in the denominator.
	empty := refundStory("forgotten")
	empty.Identity.ID = "empty"
	s.requirements.Stories = append(s.requirements.Stories, empty)
	report = s.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "")
	if report.E2E.Total != 3 || report.E2E.Missing != 2 || report.Stories.Uncovered != 1 {
		t.Fatalf("zero-test story omitted: %+v", report)
	}
	s.quality.Banks[0].Tests[1].Code = nil
	report = s.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "")
	if report.E2E.Covered != 0 || report.Definitions.Covered != 2 {
		t.Fatalf("definition confused with implementation: %+v", report)
	}
	if !strings.Contains(report.Text(), "missing current test_implementation") {
		t.Fatal(report.Text())
	}
}

func TestE2ECoverageRejectsStaleInactiveAndUnclassifiedCandidates(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*session)
	}{
		{"unit", func(s *session) { s.quality.Banks[0].Tests[1].Level = "unit" }},
		{"integration", func(s *session) { s.quality.Banks[0].Tests[1].Level = "integration" }},
		{"unclassified", func(s *session) { s.quality.Banks[0].Tests[1].Level = "" }},
		{"retired", func(s *session) { s.quality.TestCases[1].CurrentLifecycle.State = quality.StateRetired }},
		{"deprecated", func(s *session) { s.quality.TestCases[1].CurrentLifecycle.State = quality.StateDeprecated }},
		{"stale source", func(s *session) { s.quality.Banks[0].Tests[1].Code[0].Commit = fixtureBase }},
		{"stale definition", func(s *session) { s.quality.TestCases[1].CurrentRevision.ID = "r2" }},
		{"superseded", func(s *session) { s.requirements.Relations[1].State = requirements.RelationSuperseded }},
		{"stale criterion", func(s *session) {
			s.currency = []requirements.RelationCurrency{{Relation: relationURN("unit-cutoff"), Status: requirements.CurrencyCurrent}, {Relation: relationURN("e2e-eligible"), Status: requirements.CurrencyStale}, {Relation: relationURN("unit-eligible"), Status: requirements.CurrencyCurrent}}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := bankTestPlanFixture()
			s.quality.Banks[0].Tests[1].Level = "e2e"
			tt.change(s)
			report := s.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "")
			if report.E2E.Covered != 0 {
				t.Fatalf("uncertain candidate established CURRENT E2E: %+v", report)
			}
		})
	}
	s, _ := bankTestPlanFixture()
	s.quality.Banks[0].Tests[1].Level = "e2e"
	before := s.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "")
	for i := range s.quality.TestCases {
		s.quality.TestCases[i].Runs = nil
		s.quality.TestCases[i].CurrentRun = nil
		s.quality.TestCases[i].HeadRun = nil
	}
	after := s.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "")
	if before.Text() != after.Text() {
		t.Fatal("run metadata influenced coverage")
	}
}

func TestQualityExecutionPrerequisitesAndUnrelatedDependencyCurrency(t *testing.T) {
	s, o := executableTestPlanFixture()
	// The prerequisite is an invocation for another case; it must be retained
	// for this case's selected suite despite not itself reaching the story.
	blocks := s.quality.Executions[0].Blocks
	before := blocks[3]
	before.ID = "prepare-other-suite"
	blocks = append(append(append([]quality.ExecutionBlock{}, blocks[:2]...), before), blocks[2:]...)
	blocks[3].Needs = []string{before.ID}
	s.quality.Executions[0].Blocks = blocks
	plan := selectFixture(s, o)
	if !plan.Complete || len(plan.Execution[0].Blocks) != 5 {
		t.Fatalf("prerequisite dropped: %+v", plan)
	}
	if !strings.Contains(TestPlanScript(plan), "./other.sh") {
		t.Fatal("dependency invocation was omitted")
	}
	// Changing unrelated invocation dependencies does not stale selected commands.
	blocks[len(blocks)-2].Code = []coderef.Reference{{Commit: fixtureBase, Path: "other.sh", Digest: "sha256:" + strings.Repeat("a", 64)}}
	plan = selectFixture(s, o)
	if !plan.Complete {
		t.Fatalf("unrelated invocation staled plan: %+v", plan.Gaps)
	}
	// Changing the declared prerequisite does affect execution availability.
	blocks[2].Code = blocks[len(blocks)-2].Code
	plan = selectFixture(s, o)
	if plan.Complete {
		t.Fatal("stale prerequisite ignored")
	}
	report := s.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "")
	if report.Execution.Covered != 0 {
		t.Fatalf("stale prerequisite established execution availability: %+v", report)
	}
}

func TestQualityExecutionStatusAndQueryExposeStaleMappings(t *testing.T) {
	s, _ := executableTestPlanFixture()
	s.quality.Executions[0].Blocks[2].Tests[0].TestRevision = testRevisionURN("unit", "old")
	result, err := s.Query(context.Background(), Query{Operation: "quality-execution", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result.Data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "earlier test definition") || !strings.Contains(string(data), "not_assessed") {
		t.Fatal(string(data))
	}
	in := qualityFixture(t)
	in.Quality.Executions = s.quality.Executions
	status := Assemble(in)
	found := false
	for _, stale := range status.Stale {
		found = found || stale.Kind == "quality_execution"
	}
	if !found {
		t.Fatal("execution mapping missing from staleness machinery")
	}
}

type provisionalQualitySource struct{}

func (provisionalQualitySource) Resolve(_ context.Context, ref coderef.Reference, _ string) coderesolve.Resolution {
	return coderesolve.Resolution{State: coderesolve.Current, Location: ref.Location(), Provisional: true, Reason: "pinned source unavailable; digest candidate only"}
}
func TestQualityCurrentCoverageRequiresVerifiedPinnedSource(t *testing.T) {
	s, _ := bankTestPlanFixture()
	report := s.qualityCoverage(context.Background(), provisionalQualitySource{}, fixtureHead, "")
	if report.E2E.Covered != 0 || report.Definitions.Covered != 2 {
		t.Fatalf("provisional source established CURRENT E2E: %+v", report)
	}
	ref := s.quality.TestCases[1].Evidence[0].Code[0]
	if code := resolveQualitySource(context.Background(), ref, fixtureHead, provisionalQualitySource{}); len(code.Current) > 0 {
		t.Fatal("status established current code from unverified source pin", code)
	}
	// A comparison's current base cannot hide a changed head dependency.
	ref.Commit = fixtureBase
	if code := resolveQualitySource(context.Background(), ref, fixtureHead, coderesolve.Pinned{}); len(code.Current) > 0 {
		t.Fatal("base-side evidence established head currency", code)
	}
}

func TestQualityScriptIsParseableWithoutExecutingAuthoredInstructions(t *testing.T) {
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("POSIX shell parser unavailable")
	}
	s, o := executableTestPlanFixture()
	s.quality.Executions[0].Blocks[1].Shell = "fixture() {\n  cat <<'SAGA_FIXTURE'\n$(must-never-execute)\nSAGA_FIXTURE\n}\nexport APP_ENV=test"
	plan := selectFixture(s, o)
	if !plan.Complete {
		t.Fatal(plan.Gaps)
	}
	// -n parses only. Do not execute the authored blocks, in this test or CI.
	command := exec.Command(shell, "-n")
	command.Stdin = strings.NewReader(TestPlanScript(plan))
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("script syntax: %v %s\n%s", err, output, TestPlanScript(plan))
	}
}

func bankTestPlanFixture() (*session, TestSelectionOptions) {
	s, o := executableTestPlanFixture()
	bank := quality.TestBank{Template: "{{range .Blocks}}{{if .Current}}{{.Shell}}\n{{end}}{{end}}", ID: "web", Title: "Web verification", Platform: "web", Runtime: "Node", Tests: []quality.AutomatedTest{}}
	for _, id := range []string{"unit", "e2e", "unrelated"} {
		for _, test := range s.quality.TestCases {
			if test.Identity.ID != id {
				continue
			}
			level := "unit"
			if id == "e2e" {
				level = "e2e"
			}
			bank.Tests = append(bank.Tests, quality.AutomatedTest{ID: id, Title: id, Level: level, Cases: []quality.ExecutionMapping{{TestCase: testURN(id), TestRevision: testRevisionURN(id, "r1")}}, Code: append([]coderef.Reference{}, test.Evidence[0].Code...)})
		}
	}
	bank.Blocks = append([]quality.ExecutionBlock{}, s.quality.Executions[0].Blocks...)
	for i := range bank.Blocks {
		for _, m := range bank.Blocks[i].Tests {
			for _, entry := range bank.Tests {
				if entry.Cases[0].TestCase == m.TestCase {
					bank.Blocks[i].AutomatedTests = append(bank.Blocks[i].AutomatedTests, entry.ID)
				}
			}
		}
		bank.Blocks[i].Tests = nil
	}
	s.quality.Banks = []quality.TestBank{bank}
	s.quality.Executions = []quality.Execution{quality.BankExecution(bank)}
	return s, o
}
func TestBanksShareCasesKeepPlatformAndLevelIndependent(t *testing.T) {
	s, o := bankTestPlanFixture()
	mobile := s.quality.Banks[0]
	mobile.ID = "ios"
	mobile.Platform = "ios"
	mobile.Runtime = "Xcode"
	mobile.Tests = append([]quality.AutomatedTest{}, mobile.Tests...)
	mobile.Tests[1].Level = "integration"
	mobile.Blocks = append([]quality.ExecutionBlock{}, mobile.Blocks...)
	mobile.Blocks[2].Cwd = "apps/ios"
	mobile.Blocks[2].Shell = "./verify-ios.sh --suite refund"
	s.quality.Banks = append(s.quality.Banks, mobile)
	s.quality.Executions = append(s.quality.Executions, quality.BankExecution(mobile))
	plan := selectFixture(s, o)
	if len(plan.Tests) != 2 || len(plan.Execution) != 2 {
		t.Fatalf("shared cases duplicated: %+v", plan)
	}
	filtered, err := s.filteredAutomation(AutomationFilter{Platform: "ios"})
	if err != nil {
		t.Fatal(err)
	}
	plan = selectFixture(filtered, o)
	script := TestPlanScript(plan)
	if len(plan.Execution) != 1 || !strings.Contains(script, "verify-ios.sh") || strings.Contains(script, "smoke.sh") {
		t.Fatal(script)
	}
	report := filtered.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "")
	if report.E2E.Covered != 0 || report.Definitions.Covered != 2 {
		t.Fatalf("web established ios E2E: %+v", report)
	}
	web, _ := s.filteredAutomation(AutomationFilter{Bank: "web"})
	if report = web.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, ""); report.E2E.Covered != 1 {
		t.Fatal(report)
	}
	// Canonical legacy metadata cannot grant E2E to a unit/integration bank.
	for i := range s.quality.TestCases {
		s.quality.TestCases[i].CurrentRevision.Level = "e2e"
	}
	report = filtered.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "")
	if report.E2E.Covered != 0 {
		t.Fatal(report)
	}
	if _, err = s.filteredAutomation(AutomationFilter{Platform: "android"}); err == nil {
		t.Fatal("unknown platform silently matched")
	}
}
func TestBankStalenessAndPartialStepMappingRemainExplicit(t *testing.T) {
	s, o := bankTestPlanFixture()
	bank := &s.quality.Banks[0]
	bank.Tests[1].Cases[0].Steps = []string{"assert"}
	s.quality.TestCases[1].CurrentRevision.Steps = append(s.quality.TestCases[1].CurrentRevision.Steps, quality.Step{ID: "manual", Action: "Inspect device", ExpectedResult: "Readable"})
	s.quality.Executions = []quality.Execution{quality.BankExecution(*bank)}
	plan := selectFixture(s, o)
	if !strings.Contains(TestPlanScript(plan), "manual_portion") {
		t.Fatalf("manual steps hidden: %+v", plan.Gaps)
	}
	bank.Tests[1].State = quality.StateRetired
	s.quality.Executions = []quality.Execution{quality.BankExecution(*bank)}
	report := s.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "")
	if report.E2E.Covered != 0 {
		t.Fatal(report)
	}
	plan = selectFixture(s, o)
	if plan.Complete || strings.Contains(TestPlanScript(plan), "\n./smoke.sh") {
		t.Fatal("retired mapping emitted", TestPlanScript(plan))
	}
}

func TestQualityGlobalCaseReferencesStoriesAcrossFeatures(t *testing.T) {
	s, _ := bankTestPlanFixture()
	test := s.quality.TestCases[1]
	test.Feature = ""
	s.requirements.Stories[0].Feature = "web-feature"
	second := refundStory("eligible")
	second.Identity.ID = "mobile"
	second.Feature = "mobile-feature"
	s.requirements.Stories = append(s.requirements.Stories, second)
	s.requirements.Relations = append(s.requirements.Relations, requirements.Relation{ID: "shared-mobile", Type: requirements.RelationVerifies, From: testURN(test.Identity.ID), To: "urn:change-saga:" + fixtureSaga + ":story:mobile:criterion:eligible", State: requirements.RelationActive})
	if !s.caseInFeature(test, "web-feature") || !s.caseInFeature(test, "mobile-feature") || s.caseInFeature(test, "unrelated-feature") {
		t.Fatal("global case followed storage instead of authored verifies")
	}
	report := s.qualityCoverage(context.Background(), coderesolve.Pinned{}, fixtureHead, "mobile-feature")
	if report.E2E.Covered != 1 || report.Stories.Fully != 1 {
		t.Fatalf("shared case lost coverage: %+v", report)
	}
}
