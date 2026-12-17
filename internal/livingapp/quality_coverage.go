package livingapp

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/coderef"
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
	Filter              AutomationFilter    `json:"automation_filter"`
	Platforms           []PlatformCoverage  `json:"platforms"`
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
type PlatformCoverage struct {
	Platform  string              `json:"platform"`
	E2E       CoverageCounts      `json:"current_implemented_e2e_criteria"`
	Execution CoverageCounts      `json:"execution_instruction_criteria"`
	Stories   StoryCoverageCounts `json:"e2e_stories"`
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
	Implementations []AutomatedImplementation `json:"automated_implementations"`
	TestCase        string                    `json:"test_case"`
	Level           string                    `json:"level"`
	Definition      bool                      `json:"definition_current"`
	E2E             bool                      `json:"implemented_e2e_current"`
	Execution       bool                      `json:"execution_current"`
	Reasons         []string                  `json:"reasons"`
}
type StoryCoverage struct {
	Story    string   `json:"story"`
	Criteria int      `json:"criteria"`
	Covered  int      `json:"covered"`
	State    string   `json:"state"`
	Missing  []string `json:"missing_criteria"`
	Reasons  []string `json:"reasons"`
}

func QualityCoverage(ctx context.Context, root, checkout, head, feature string, filters ...AutomationFilter) (QualityCoverageReport, error) {
	opened, err := openAuthored(ctx, OpenOptions{SagaRoot: root})
	if err != nil {
		return QualityCoverageReport{}, err
	}
	s := opened.(*session)
	filter := AutomationFilter{}
	if len(filters) > 0 {
		filter = filters[0]
	}
	s, err = s.filteredAutomation(filter)
	if err != nil {
		return QualityCoverageReport{}, err
	}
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
	report.Filter = filter
	report.Platforms = []PlatformCoverage{}
	platforms := map[string]bool{}
	for _, b := range s.quality.Banks {
		platforms[b.Platform] = true
	}
	for platform := range platforms {
		part, _ := s.filteredAutomation(AutomationFilter{Platform: platform})
		r := part.qualityCoverage(ctx, resolver, oid, feature)
		report.Platforms = append(report.Platforms, PlatformCoverage{Platform: platform, E2E: r.E2E, Execution: r.Execution, Stories: r.Stories})
	}
	sort.Slice(report.Platforms, func(i, j int) bool { return report.Platforms[i].Platform < report.Platforms[j].Platform })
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
		DenominatorComplete: true, SourceIssues: []string{}, Scope: "All current criteria of accepted stories in non-archived features (built and planned); no run results. Definition coverage needs a current verifies link and mapped steps. E2E additionally needs an active automated entry explicitly classified level=e2e in a project test bank, a current case/step mapping and current exact test implementation evidence. Top-level E2E counts mean at least one qualifying implementation in the selected banks; each platform is reported separately. A platform does not establish coverage for another platform. Case-level legacy classifications do not qualify. Execution availability is independent of E2E and includes authored prose instructions. Counts do not establish tests passed.", Criteria: []CriterionCoverage{}, StoryDetails: []StoryCoverage{}}
	tests := map[string]*quality.TestCase{}
	for i := range s.quality.TestCases {
		t := &s.quality.TestCases[i]
		u, _ := qualityid.TestCase(s.requirements.SagaID, t.Identity.ID)
		tests[u] = t
	}
	type executionBinding struct {
		Bank    *quality.TestBank
		Test    quality.AutomatedTest
		Mapping quality.ExecutionMapping
	}
	bindings := map[string][]executionBinding{}
	executionAvailable := map[string]bool{}
	executionIssues := map[string][]string{}
	for _, e := range s.quality.Executions {
		currency := quality.ResolveExecutionCurrency(ctx, s.quality, e, resolver, head)
		if e.Bank != nil && e.Bank.Template != "" {
			issues := quality.TemplateIssues(*e.Bank, func(ref coderef.Reference) bool {
				at := resolver.Resolve(ctx, ref, head)
				return at.Current() && !at.Provisional
			})
			for _, entry := range e.Bank.Tests {
				for _, mapping := range entry.Cases {
					why := append([]string{}, issues...)
					for _, block := range e.Blocks {
						if block.Kind != "invocation" || contains(block.AutomatedTests, entry.ID) {
							why = append(why, currency[block.ID][""]...)
						}
					}
					if len(why) == 0 {
						bindings[mapping.TestCase] = append(bindings[mapping.TestCase], executionBinding{e.Bank, entry, mapping})
					} else {
						executionIssues[mapping.TestCase] = append(executionIssues[mapping.TestCase], why...)
					}
				}
			}
			continue
		}
		for _, b := range e.Blocks {
			for _, m := range b.Tests {
				why := currency[b.ID][m.TestCase]
				if len(why) == 0 {
					if e.Bank == nil {
						executionAvailable[m.TestCase] = true
					} else {
						for _, id := range b.AutomatedTests {
							if entry := e.Bank.FindTest(id); entry != nil {
								for _, mapping := range entry.Cases {
									if mapping.TestCase == m.TestCase {
										bindings[m.TestCase] = append(bindings[m.TestCase], executionBinding{e.Bank, *entry, mapping})
									}
								}
							}
						}
					}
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
						candidate.Implementations = s.bankImplementations(ctx, link.From, cu, resolver, head)
						if len(candidate.Implementations) == 0 {
							candidate.Reasons = append(candidate.Reasons, "missing automated implementation mapping in selected test banks")
						}
						for _, impl := range candidate.Implementations {
							if impl.Level == "e2e" && impl.Current && candidate.Definition {
								candidate.E2E = true
							}
							for _, reason := range impl.Reasons {
								candidate.Reasons = append(candidate.Reasons, impl.AutomatedTest+": "+reason)
							}
						}
						if !candidate.E2E {
							candidate.Reasons = append(candidate.Reasons, "no current explicitly classified E2E implementation in selected test banks")
						}

						candidate.Execution = executionAvailable[link.From]
						for _, binding := range bindings[link.From] {
							if len(quality.BankTestIssues(s.quality, *binding.Bank, binding.Test, binding.Mapping, cu, func(coderef.Reference) bool { return true })) == 0 {
								candidate.Execution = true
							}
						}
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
	if report.Filter.Bank != "" || report.Filter.Platform != "" {
		fmt.Fprintf(&b, "Implementation scope: bank=%q platform=%q\n", report.Filter.Bank, report.Filter.Platform)
	}
	for _, p := range report.Platforms {
		fmt.Fprintf(&b, "Platform %s: CURRENT E2E %d/%d criteria; stories %d fully, %d partially, %d uncovered\n", p.Platform, p.E2E.Covered, p.E2E.Total, p.Stories.Fully, p.Stories.Partially, p.Stories.Uncovered)
	}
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
