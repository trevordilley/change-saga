package livingapp

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/livingid"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/qualityid"
	"github.com/twentyideas/changesaga/internal/requirements"
)

type CoverageCounts struct {
	Total   int `json:"total"`
	Covered int `json:"covered"`
	Missing int `json:"missing"`
}
type StoryCoverageCounts struct {
	Total     int `json:"total"`
	Fully     int `json:"fully_covered"`
	Partially int `json:"partially_covered"`
	Uncovered int `json:"uncovered"`
}
type QualityCoverageReport struct {
	Schema              string              `json:"schema"`
	Snapshot            string              `json:"snapshot"`
	Head                string              `json:"head"`
	SourceIssues        []string            `json:"source_issues"`
	DenominatorComplete bool                `json:"denominator_complete"`
	Scope               string              `json:"scope"`
	Definitions         CoverageCounts      `json:"test_definition_criteria"`
	E2E                 CoverageCounts      `json:"current_implemented_e2e_criteria"`
	Execution           CoverageCounts      `json:"execution_instruction_criteria"`
	Stories             StoryCoverageCounts `json:"e2e_stories"`
	Criteria            []CriterionCoverage `json:"criteria"`
	StoryDetails        []StoryCoverage     `json:"stories"`
}
type CriterionCoverage struct {
	Criterion  string              `json:"criterion"`
	Story      string              `json:"story"`
	Definition bool                `json:"test_definition"`
	E2E        bool                `json:"current_implemented_e2e"`
	Execution  bool                `json:"execution_instructions"`
	Candidates []CoverageCandidate `json:"candidates"`
	Reasons    []string            `json:"reasons"`
}
type CoverageCandidate struct {
	TestCase   string   `json:"test_case"`
	Level      string   `json:"level"`
	Definition bool     `json:"definition_current"`
	E2E        bool     `json:"implemented_e2e_current"`
	Execution  bool     `json:"execution_current"`
	Reasons    []string `json:"reasons"`
}
type StoryCoverage struct {
	Story    string   `json:"story"`
	Criteria int      `json:"criteria"`
	Covered  int      `json:"covered"`
	State    string   `json:"state"`
	Missing  []string `json:"missing_criteria"`
	Reasons  []string `json:"reasons"`
}

func QualityCoverage(ctx context.Context, root, checkout, head, feature string) (QualityCoverageReport, error) {
	opened, err := Open(ctx, OpenOptions{SagaRoot: root})
	if err != nil {
		return QualityCoverageReport{}, err
	}
	s := opened.(*session)
	if err = s.validateFeatureFilter(&Filters{Feature: feature}); err != nil {
		return QualityCoverageReport{}, err
	}
	if checkout == "" {
		checkout = s.saga.Root
	}
	explicitHead := head != ""
	if head == "" {
		head = "HEAD"
	}
	oid, ok := gitexec.ResolveCommit(ctx, checkout, head)
	if !ok && explicitHead {
		return QualityCoverageReport{}, fmt.Errorf("head %q does not resolve", head)
	}
	var resolver coverage.Resolver = unavailableQualitySource{}
	source, sourceErr := coderesolve.New(ctx, checkout)
	if source != nil {
		defer source.Close()
		if ok {
			resolver = source
		}
	}
	report := s.qualityCoverage(ctx, resolver, oid, feature)
	if !ok || sourceErr != nil {
		report.SourceIssues = append(report.SourceIssues, "Source HEAD unavailable; exact implementation/execution dependencies cannot establish current coverage. Pass --repo to assess them.")
	}

	after, err := snapshotTree(root)
	if err != nil {
		return report, err
	}
	if after != s.snapshot {
		return report, fmt.Errorf("Saga changed during coverage; retry")
	}
	return report, ctx.Err()
}

func definitionIssues(test *quality.TestCase, criterion string) []string {
	issues := []string{}
	if test == nil || test.CurrentRevision == nil {
		return []string{"missing or conflicted test definition"}
	}
	if test.CurrentLifecycle == nil || test.CurrentLifecycle.State == quality.StateRetired || test.CurrentLifecycle.State == quality.StateDeprecated {
		issues = append(issues, "inactive or unresolved test lifecycle")
	}
	if len(test.CurrentRevision.Steps) == 0 {
		issues = append(issues, "missing ordered test steps")
	}
	explicit, mapped := false, false
	for _, step := range test.CurrentRevision.Steps {
		explicit = explicit || len(step.Criteria) > 0
		mapped = mapped || contains(step.Criteria, criterion)
	}
	if explicit && !mapped {
		issues = append(issues, "no assertion step maps this criterion")
	}
	return issues
}

// currentImplementation checks current heads only, and only evidence relevant to
// this criterion. Existing source resolution remaps moved lines without silently
// repinning. Stale product-code evidence also prevents CURRENT E2E coverage.
func currentImplementation(ctx context.Context, doc quality.Document, test *quality.TestCase, criterion string, resolver coverage.Resolver, head string) (bool, []string) {
	reasons := []string{}
	implemented := false
	if test == nil || test.CurrentRevision == nil {
		return false, []string{"missing test definition"}
	}
	pin, _ := qualityid.Revision(doc.SagaID, test.Identity.ID, test.CurrentRevision.ID)
	for _, e := range test.Evidence {
		eid, _ := qualityid.Evidence(doc.SagaID, test.Identity.ID, e.ID)
		if !contains(test.EvidenceHeads, eid) || e.Role == quality.EvidenceExecutionArtifact {
			continue
		}
		if len(e.Steps) > 0 {
			relevant := false
			for _, step := range test.CurrentRevision.Steps {
				if contains(e.Steps, step.ID) && contains(step.Criteria, criterion) {
					relevant = true
				}
			}
			if !relevant {
				continue
			}
		}
		current := true
		if e.TestRevision != pin {
			current = false
			reasons = append(reasons, "stale "+string(e.Role)+" definition pin: "+eid)
		}
		for _, ref := range e.Code {
			at := unavailableQualitySource{}.Resolve(ctx, ref, head)
			if resolver != nil {
				at = resolver.Resolve(ctx, ref, head)
			}
			if !at.Current() || at.Provisional {
				current = false
				reasons = append(reasons, "stale "+string(e.Role)+" source: "+ref.Location().String())
			}
		}
		if current && e.Role == quality.EvidenceTestImplementation && len(e.Code) > 0 {
			implemented = true
		}
	}
	if !implemented {
		reasons = append(reasons, "missing current test_implementation evidence")
	}
	return implemented && len(reasons) == 0, uniqueSorted(reasons)
}

func (s *session) qualityCoverage(ctx context.Context, resolver coverage.Resolver, head, feature string) QualityCoverageReport {
	report := QualityCoverageReport{Schema: "change-saga.quality-coverage/v1", Snapshot: s.snapshot, Head: head,
		DenominatorComplete: true, SourceIssues: []string{}, Scope: "All current criteria of accepted stories in non-archived features (built and planned); no run results. Definition coverage needs a current verifies link and mapped steps. E2E additionally needs explicit level=e2e and current exact test implementation evidence. Execution availability is independent of E2E and includes authored prose instructions. Counts do not establish tests passed.", Criteria: []CriterionCoverage{}, StoryDetails: []StoryCoverage{}}
	tests := map[string]*quality.TestCase{}
	for i := range s.quality.TestCases {
		t := &s.quality.TestCases[i]
		u, _ := qualityid.TestCase(s.requirements.SagaID, t.Identity.ID)
		tests[u] = t
	}
	executionAvailable := map[string]bool{}
	executionIssues := map[string][]string{}
	for _, e := range s.quality.Executions {
		currency := quality.ResolveExecutionCurrency(ctx, s.quality, e, resolver, head)
		for _, b := range e.Blocks {
			for _, m := range b.Tests {
				why := currency[b.ID][m.TestCase]
				if len(why) == 0 {
					executionAvailable[m.TestCase] = true
				} else {
					executionIssues[m.TestCase] = append(executionIssues[m.TestCase], why...)
				}
			}
		}
	}
	links := LinksFromCurrency(s.requirements, s.currency)
	archived := map[string]bool{}
	for _, f := range s.requirements.Features {
		archived[f.ID] = f.Plan.Archived
	}
	for _, story := range s.requirements.Stories {
		if feature != "" && feature != story.Feature && feature != applayout.FeatureURN(s.requirements.SagaID, story.Feature) {
			continue
		}
		if archived[story.Feature] || story.CurrentLifecycle == nil || story.CurrentLifecycle.State != requirements.StateAccepted {
			continue
		}
		su, _ := livingid.Story(s.requirements.SagaID, story.Identity.ID)
		sr := StoryCoverage{Story: su, State: "uncovered", Missing: []string{}, Reasons: []string{}}
		if story.CurrentRevision == nil {
			sr.Reasons = append(sr.Reasons, "unresolved story definition; criterion denominator is unknown")
			report.DenominatorComplete = false
		} else {
			for _, criterion := range story.CurrentRevision.AcceptanceCriteria {
				cu, _ := livingid.Criterion(s.requirements.SagaID, story.Identity.ID, criterion.ID)
				row := CriterionCoverage{Criterion: cu, Story: su, Candidates: []CoverageCandidate{}, Reasons: []string{}}
				for _, link := range links {
					if !link.Active || link.Type != requirements.RelationVerifies || (link.To != cu && link.To != su) {
						continue
					}
					test := tests[link.From]
					candidate := CoverageCandidate{TestCase: link.From, Reasons: definitionIssues(test, cu)}
					if link.Currency != requirements.CurrencyCurrent {
						candidate.Reasons = append(candidate.Reasons, "verifies relation is "+string(link.Currency))
					}
					candidate.Definition = len(candidate.Reasons) == 0
					if test != nil && test.CurrentRevision != nil {
						candidate.Level = test.CurrentRevision.Level
						implemented, reasons := currentImplementation(ctx, s.quality, test, cu, resolver, head)
						candidate.Reasons = append(candidate.Reasons, reasons...)
						if candidate.Level != "e2e" {
							candidate.Reasons = append(candidate.Reasons, "test is not explicitly classified e2e")
						}
						candidate.E2E = candidate.Definition && candidate.Level == "e2e" && implemented && test.CurrentRevision.Automation != quality.AutomationManual
						if test.CurrentRevision.Automation == quality.AutomationManual {
							candidate.Reasons = append(candidate.Reasons, "manual case has no automated E2E portion")
						}
						candidate.Execution = executionAvailable[link.From]
						candidate.Reasons = append(candidate.Reasons, executionIssues[link.From]...)
						if !candidate.Execution {
							candidate.Reasons = append(candidate.Reasons, "missing current execution instructions")
						}
					}
					candidate.Reasons = uniqueSorted(candidate.Reasons)
					row.Definition = row.Definition || candidate.Definition
					row.E2E = row.E2E || candidate.E2E
					row.Execution = row.Execution || candidate.Definition && candidate.Execution
					row.Candidates = append(row.Candidates, candidate)
				}
				if len(row.Candidates) == 0 {
					row.Reasons = append(row.Reasons, "no active verifies relation")
				}
				if !row.E2E {
					row.Reasons = append(row.Reasons, "no current implemented E2E case")
					sr.Missing = append(sr.Missing, cu)
				} else {
					sr.Covered++
				}
				sr.Criteria++
				countCoverage(&report.Definitions, row.Definition)
				countCoverage(&report.E2E, row.E2E)
				countCoverage(&report.Execution, row.Execution)
				report.Criteria = append(report.Criteria, row)
			}
		}
		if sr.Criteria > 0 && sr.Covered == sr.Criteria {
			sr.State = "fully_covered"
			report.Stories.Fully++
		} else if sr.Covered > 0 {
			sr.State = "partially_covered"
			report.Stories.Partially++
		} else {
			report.Stories.Uncovered++
			if sr.Criteria == 0 {
				sr.Reasons = append(sr.Reasons, "no current criteria available")
			}
		}
		report.Stories.Total++
		report.StoryDetails = append(report.StoryDetails, sr)
	}
	sort.Slice(report.Criteria, func(i, j int) bool { return report.Criteria[i].Criterion < report.Criteria[j].Criterion })
	for i := range report.Criteria {
		sort.Slice(report.Criteria[i].Candidates, func(a, b int) bool {
			return report.Criteria[i].Candidates[a].TestCase < report.Criteria[i].Candidates[b].TestCase
		})
	}
	sort.Slice(report.StoryDetails, func(i, j int) bool { return report.StoryDetails[i].Story < report.StoryDetails[j].Story })
	return report
}
func countCoverage(c *CoverageCounts, covered bool) {
	c.Total++
	if covered {
		c.Covered++
	} else {
		c.Missing++
	}
}

func (report QualityCoverageReport) Text() string {
	var b strings.Builder
	fmt.Fprintln(&b, report.Scope)
	for _, issue := range report.SourceIssues {
		fmt.Fprintln(&b, issue)
	}
	if !report.DenominatorComplete {
		fmt.Fprintln(&b, "Criterion denominator is incomplete; inspect unresolved story definitions.")
	}
	for _, axis := range []struct {
		name string
		c    CoverageCounts
	}{{"Test definitions", report.Definitions}, {"CURRENT implemented E2E", report.E2E}, {"Execution instructions", report.Execution}} {
		fmt.Fprintf(&b, "%s: %d total criteria, %d covered, %d missing\n", axis.name, axis.c.Total, axis.c.Covered, axis.c.Missing)
	}
	fmt.Fprintf(&b, "E2E stories: %d total, %d fully covered, %d partially covered, %d uncovered\n", report.Stories.Total, report.Stories.Fully, report.Stories.Partially, report.Stories.Uncovered)
	for _, s := range report.StoryDetails {
		if s.State != "fully_covered" {
			fmt.Fprintf(&b, "%s: %s (%d/%d); missing: %s %s\n", s.Story, s.State, s.Covered, s.Criteria, strings.Join(s.Missing, ", "), strings.Join(s.Reasons, "; "))
		}
	}
	for _, c := range report.Criteria {
		if c.E2E {
			continue
		}
		fmt.Fprintf(&b, "%s: %s\n", c.Criterion, strings.Join(c.Reasons, "; "))
		for _, t := range c.Candidates {
			fmt.Fprintf(&b, "  %s: %s\n", t.TestCase, strings.Join(t.Reasons, "; "))
		}
	}
	return b.String()
}
