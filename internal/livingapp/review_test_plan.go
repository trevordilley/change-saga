package livingapp

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/inventoryview"
	"github.com/twentyideas/changesaga/internal/livingid"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/qualityid"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

// ReviewTestPlan selects tests, never executes them or records a passing run.
// Complete means the recorded mapping has no reported gaps, not that these
// tests prove the change correct or cover undeclared dependencies.
type ReviewTestPlan struct {
	Source    *CodeLookup          `json:"source_lookup,omitempty"`
	Filter    AutomationFilter     `json:"automation_filter"`
	Schema    string               `json:"schema"`
	Snapshot  string               `json:"snapshot"`
	Review    string               `json:"review"`
	Range     reviewstate.Range    `json:"range"`
	Strategy  string               `json:"strategy"`
	Complete  bool                 `json:"complete"`
	Stories   []TestPlanStory      `json:"stories"`
	Tests     []PlannedTest        `json:"tests"`
	Commands  []string             `json:"commands"`
	Execution []ExecutionSelection `json:"execution"`
	Gaps      []TestPlanGap        `json:"gaps"`
}

type TestPlanStory struct {
	Story string     `json:"story"`
	Title string     `json:"title"`
	Via   [][]string `json:"via"`
}

type PlannedTest struct {
	TestCase        string                    `json:"test_case"`
	Revision        string                    `json:"revision"`
	Title           string                    `json:"title"`
	Automation      quality.Automation        `json:"automation"`
	Level           string                    `json:"level,omitempty"`
	Stories         []string                  `json:"stories"`
	Criteria        []string                  `json:"criteria"`
	Implementations []AutomatedImplementation `json:"automated_implementations"`
	Evidence        []PlannedEvidence         `json:"evidence"`
	Code            []coderef.Location        `json:"code"`
	Commands        []TestPlanCommand         `json:"commands"`
	Reasons         []string                  `json:"reasons"`
}

// Commands are authored invocations, never inferred from filenames. Source
// identifies the execution block; Run is legacy review-adapter provenance only.
type TestPlanCommand struct {
	Command string `json:"command"`
	Run     string `json:"run,omitempty"`
	Source  string `json:"source,omitempty"`
	Cwd     string `json:"cwd,omitempty"`
}

type TestPlanGap = quality.TemplateGap

// TestSelectionOptions selects one scope. Against/Head is an exact Git comparison,
// including release ranges; a named Review is only a range adapter. Ref names a
// source location at its own commit against current Saga definitions.
type TestSelectionOptions struct {
	Against, Head, Story, Criterion, Review, Ref string
	Bank, Platform                               string
	All                                          bool
	qualityChanges                               []string
	location                                     *coderef.Location
	selections                                   []inventoryview.ItemSelection
	LegacyFallback                               bool // only the deprecated review adapter may consult run metadata
}

func PlanReviewTests(ctx context.Context, root, checkout, reviewID string) (ReviewTestPlan, error) {
	return PlanQualityTests(ctx, root, checkout, TestSelectionOptions{Review: reviewID, LegacyFallback: true})
}

func PlanQualityTests(ctx context.Context, root, checkout string, options TestSelectionOptions) (ReviewTestPlan, error) {
	scopes := 0
	for _, v := range []bool{options.Against != "", options.Story != "", options.Criterion != "", options.Review != "", options.Ref != "", options.All} {
		if v {
			scopes++
		}
	}
	if scopes != 1 || options.Head != "" && options.Against == "" {
		return ReviewTestPlan{}, fmt.Errorf("select exactly one of --against, --story, --criterion, --review, --ref, --all; --head requires --against")
	}
	opened, err := openAuthored(ctx, OpenOptions{SagaRoot: root})
	if err != nil {
		return ReviewTestPlan{}, err
	}
	s := opened.(*session)
	_, err = s.filteredAutomation(AutomationFilter{Bank: options.Bank, Platform: options.Platform})
	if err != nil {
		return ReviewTestPlan{}, err
	}
	if checkout == "" {
		checkout = s.saga.Root
	}
	source, sourceErr := coderesolve.New(ctx, checkout)
	comparing := options.Review != "" || options.Against != ""
	var resolver coverage.Resolver = unavailableQualitySource{}
	if sourceErr != nil && (comparing || options.Ref != "") {
		return ReviewTestPlan{}, sourceErr
	}
	if source != nil {
		defer source.Close()
		resolver = source
	}
	if options.Ref != "" {
		location, err := resolveTestLocation(ctx, checkout, source, options.Ref)
		if err != nil {
			return ReviewTestPlan{}, fmt.Errorf("--ref: %w", err)
		}
		options.location = &location
	}
	review := &saga.Review{}
	rng := reviewstate.Range{}
	if options.Review != "" {
		review = s.saga.FindReview(options.Review)
		if review == nil {
			return ReviewTestPlan{}, fmt.Errorf("review %q was not found", options.Review)
		}
		rng, err = reviewstate.ResolveRange(ctx, checkout, review)
		if err != nil {
			return ReviewTestPlan{}, err
		}
	} else {
		head := options.Head
		if options.location != nil {
			head = options.location.Commit
		}
		if head == "" {
			head = "HEAD"
		}
		var ok bool
		rng.HeadOID, ok = gitexec.ResolveCommit(ctx, checkout, head)
		if !ok {
			if comparing {
				return ReviewTestPlan{}, fmt.Errorf("head %q does not resolve", head)
			}
			sourceErr = fmt.Errorf("source HEAD is unavailable; pass --repo to assess exact source currency")
			resolver = unavailableQualitySource{}
		}
		rng.BaseOID = rng.HeadOID
		if options.Against != "" {
			rng.BaseOID, ok = gitexec.ResolveCommit(ctx, checkout, options.Against)
			if !ok {
				return ReviewTestPlan{}, fmt.Errorf("against %q does not resolve", options.Against)
			}
		}
	}
	changes := gitdiff.ChangeSet{BaseOID: rng.BaseOID, HeadOID: rng.HeadOID}
	var inherited []coverage.InheritedReference
	if options.Review != "" || options.Against != "" {
		changes, err = gitdiff.ReadWithOptions(ctx, checkout, s.saga.Manifest.Source.Repository, rng.BaseOID, rng.HeadOID, gitdiff.ReadOptions{AllowRepositoryMismatch: true})
		if err != nil {
			return ReviewTestPlan{}, err
		}
	}
	if comparing || options.location != nil {
		inv, err := requirements.LoadInventory(s.saga.Root, s.saga.Manifest.ID)
		if err != nil {
			return ReviewTestPlan{}, err
		}
		if options.location != nil {
			// Discovery retains saved selections independently of coverage eligibility.
			options.selections = inventoryview.ItemSelections(ctx, s.saga, &inv, rng.HeadOID, source)
		} else {
			inherited, _ = inventoryview.InheritedReferences(ctx, s.saga, &inv, rng.HeadOID, source)
		}
		if rng.BaseOID != rng.HeadOID {
			base, _ := inventoryview.InheritedReferences(ctx, s.saga, &inv, rng.BaseOID, source)
			inherited = append(inherited, base...)
		}
	}
	if comparing {
		options.qualityChanges, err = qualityRecordChanges(ctx, checkout, s.saga.Root, rng.BaseOID, rng.HeadOID)
		if err != nil {
			return ReviewTestPlan{}, err
		}
	}
	result := s.selectQualityTests(ctx, review, rng, changes, resolver, inherited, options)
	if sourceErr != nil {
		result.Gaps = append(result.Gaps, TestPlanGap{Code: "source_unavailable", Target: s.saga.Manifest.Source.Repository, Message: sourceErr.Error()})
		result.Complete = false
	}
	after, err := snapshotTree(s.saga.Root)
	if err != nil {
		return ReviewTestPlan{}, err
	}
	if after != s.snapshot {
		return ReviewTestPlan{}, fmt.Errorf("Saga changed while selecting tests; retry the command")
	}
	return result, ctx.Err()
}

func (s *session) reviewTestPlan(ctx context.Context, review *saga.Review, rng reviewstate.Range, changes gitdiff.ChangeSet, resolver coverage.Resolver, inherited []coverage.InheritedReference) ReviewTestPlan {
	return s.selectQualityTests(ctx, review, rng, changes, resolver, inherited, TestSelectionOptions{LegacyFallback: true})
}
func (s *session) selectQualityTests(ctx context.Context, review *saga.Review, rng reviewstate.Range, changes gitdiff.ChangeSet, resolver coverage.Resolver, inherited []coverage.InheritedReference, options TestSelectionOptions) ReviewTestPlan {
	result := ReviewTestPlan{Filter: AutomationFilter{Bank: options.Bank, Platform: options.Platform}, Schema: "change-saga.test-plan/v1", Snapshot: s.snapshot, Review: review.Target, Range: rng,
		Strategy: "whole-story selection for intent/product changes through recorded dependencies; bank-entry selection for test/recipe changes; no inferred dependencies",
		Stories:  []TestPlanStory{}, Tests: []PlannedTest{}, Commands: []string{}, Gaps: []TestPlanGap{}}
	if options.location != nil {
		result.Source = &CodeLookup{Location: *options.location, Matches: []CodeMatch{}}
		result.Strategy = "recorded source intersection at the requested commit; whole-story selection for product/intent owners, bank-entry selection for test/config owners; current Saga definitions; no inferred dependencies"
	}
	gaps := map[TestPlanGap]bool{}
	gap := func(code, target, message string) {
		gaps[TestPlanGap{Code: code, Target: target, Message: message}] = true
	}
	links := LinksFromCurrency(s.requirements, s.currency)
	decks := append([]*saga.Deck{}, s.saga.Decks...)
	if review.Deck != nil {
		decks = append(decks, review.Deck)
	}
	graph := ImpactGraph(StatusInputs{SagaID: s.requirements.SagaID, Decks: decks, Stories: s.requirements.Stories, Links: links, Quality: s.quality})
	linkByURN := map[string]Link{}
	for _, link := range links {
		linkByURN[link.URN] = link
	}
	stories := map[string]*requirements.Story{}
	for i := range s.requirements.Stories {
		story := &s.requirements.Stories[i]
		urn, _ := livingid.Story(s.requirements.SagaID, story.Identity.ID)
		stories[urn] = story
	}
	storyOf := func(target string) string {
		ref, err := livingid.Parse(target)
		if err != nil || ref.SagaID != s.requirements.SagaID {
			return ""
		}
		if ref.Kind == livingid.KindStory {
			return target
		}
		if ref.Kind == livingid.KindCriterion {
			urn, _ := livingid.Story(ref.SagaID, ref.ParentID)
			return urn
		}
		return ""
	}
	affected := map[string]*TestPlanStory{}
	addStory := func(target string, path []string) bool {
		urn := storyOf(target)
		if urn == "" {
			return false
		}
		story := stories[urn]
		if story == nil {
			gap("missing_story", urn, "An affected code owner refers to a missing story.")
			return false
		}
		row := affected[urn]
		if row == nil {
			row = &TestPlanStory{Story: urn, Via: [][]string{}}
			if story.CurrentRevision != nil {
				row.Title = story.CurrentRevision.Title
			} else {
				gap("conflicted_story", urn, "Resolve the story revision heads before trusting the plan.")
			}
			if story.CurrentLifecycle == nil || story.CurrentLifecycle.State == requirements.StateRetired {
				gap("unresolved_story_lifecycle", urn, "The affected story is retired or has unresolved lifecycle heads.")
			}
			affected[urn] = row
		}
		if target != urn {
			path = append(append([]string{}, path...), urn)
		}
		key := strings.Join(path, "\x00")
		for _, old := range row.Via {
			if strings.Join(old, "\x00") == key {
				return true
			}
		}
		row.Via = append(row.Via, path)
		return true
	}
	tests := map[string]*quality.TestCase{}
	verifies := map[string][]Link{}
	for _, link := range links {
		if link.Active && link.Type == requirements.RelationVerifies {
			verifies[link.From] = append(verifies[link.From], link)
		}
	}
	for i := range s.quality.TestCases {
		test := &s.quality.TestCases[i]
		urn, _ := qualityid.TestCase(s.requirements.SagaID, test.Identity.ID)
		tests[urn] = test
	}
	// Resolve evidence on both sides of the comparison. Only this review is walked;
	// unrelated review decks cannot introduce stories into its plan.
	entryCases := map[string][]string{}
	bankCases := map[string]bool{}
	evidenceCases := map[string]string{}
	ownership := testPlanOwnership(ctx, func(visit func(string, []saga.CodeFile)) {
		coverage.WalkDocumentCode(s.saga, visit)
		if review.Deck != nil {
			for _, slide := range review.Deck.Slides {
				for _, item := range slide.Items {
					visit(item.Target, item.Code)
				}
			}
		}
		for _, ref := range inherited {
			visit(ref.Item, []saga.CodeFile{{References: []coderef.Reference{ref.Reference}}})
		}
		for _, selection := range options.selections {
			visit(selection.Item, []saga.CodeFile{{Path: inheritedSelectionOrigin(selection), References: []coderef.Reference{selection.Result.Selection.Code}}})
		}
		for _, bank := range s.quality.Banks {
			for index, entry := range bank.Tests {
				target := quality.AutomatedTestTarget(s.quality.SagaID, bank.ID, entry.ID)
				for _, mapping := range entry.Cases {
					entryCases[target] = append(entryCases[target], mapping.TestCase)
					bankCases[mapping.TestCase] = true
					// Product changes fan out through intent; test/config changes remain
					// local to the authored implementation, even across platform filters.
					visit(mapping.TestCase, []saga.CodeFile{{Path: fmt.Sprintf("%s#/tests/%d/implementation_under_test", quality.BankPath(bank.ID), index), References: entry.ImplementationUnderTest}})
				}
				visit(target, []saga.CodeFile{{Path: fmt.Sprintf("%s#/tests/%d/code", quality.BankPath(bank.ID), index), References: entry.Code}, {Path: quality.BankPath(bank.ID) + "#/template_code", References: bank.TemplateCode}})
			}
		}
		for _, e := range s.quality.Executions {
			mapped := []string{}
			for _, b := range e.Blocks {
				for _, m := range b.Tests {
					mapped = append(mapped, m.TestCase)
				}
			}
			for _, b := range e.Blocks {
				owners := mapped
				if b.Kind == "invocation" {
					owners = nil
					for _, m := range b.Tests {
						owners = append(owners, m.TestCase)
					}
				}
				if e.Bank != nil {
					owners = nil
					for _, entry := range e.Bank.Tests {
						if b.Kind != "invocation" || contains(b.AutomatedTests, entry.ID) {
							owners = append(owners, quality.AutomatedTestTarget(s.quality.SagaID, e.Bank.ID, entry.ID))
						}
					}
				}
				for _, u := range uniqueSorted(owners) {
					visit(u, []saga.CodeFile{{Path: e.Path() + "#" + b.ID, References: b.Code}})
				}
			}
		}
		for urn, test := range tests {
			for _, evidence := range test.Evidence {
				eid, _ := qualityid.Evidence(s.requirements.SagaID, test.Identity.ID, evidence.ID)
				if contains(test.EvidenceHeads, eid) && evidence.Role != quality.EvidenceExecutionArtifact {
					for _, ref := range evidence.Code {
						targets := []string{urn}
						if evidence.Role == quality.EvidenceTestImplementation && bankCases[urn] {
							// A case's independent evidence does not assign ownership to
							// bank entries merely because their paths happen to match.
							targets = []string{eid}
							evidenceCases[eid] = urn
						}
						for _, target := range targets {
							visit(target, []saga.CodeFile{{Path: eid, References: []coderef.Reference{ref}}})
						}
					}
				}
			}
		}
	}, changes, resolver, result.Source)
	if result.Source != nil {
		annotateInheritedMatches(result.Source, options.selections)
		for _, match := range result.Source.Matches {
			if match.Selection != nil && !match.Selection.Eligible {
				gap("inherited_selection_issue", match.EvidenceFile, strings.Join(match.Reasons, "; "))
			}
			if !match.SourceCurrent {
				gap("stale_source_mapping", match.Target, strings.Join(match.Reasons, "; "))
			}
		}
	}
	owners := map[string]bool{}
	for _, assignments := range ownership {
		for _, owner := range assignments {
			owners[owner.Target] = true
		}
	}
	for _, path := range options.qualityChanges {
		targets := s.qualityRecordOwners(path)
		if len(targets) == 0 {
			gap("quality_record_changed", path, "A Quality/intent record changed or was removed without a current selectable owner; inspect it and choose an explicit story or --all scope.")
		}
		for _, target := range targets {
			owners[target] = true
		}
	}
	ownerMapped := map[string]bool{}
	directTests := map[string]bool{}
	for _, owner := range sortedKeys(owners) {
		if evidenceCases[owner] != "" {
			continue
		}
		if len(entryCases[owner]) > 0 {
			// This source is known even when its bank is outside the requested
			// emission scope. Filtering must not turn it into an unmapped change.
			ownerMapped[owner] = true
			continue
		}
		if storyOf(owner) != "" {
			ownerMapped[owner] = addStory(owner, []string{owner})
		}
		for _, reach := range graph.Requirements[owner] {
			if addStory(reach.Requirement, reach.Path) {
				ownerMapped[owner] = true
			}
			if link := linkByURN[reach.Relation]; link.Currency != requirements.CurrencyCurrent {
				gap("stale_story_link", reach.Relation, "The code-to-story link needs confirmation; its story is included conservatively.")
			}
		}
		if tests[owner] != nil {
			directTests[owner] = true
			for _, link := range verifies[owner] {
				if addStory(link.To, []string{owner, link.To}) {
					ownerMapped[owner] = true
				}
			}
		}
	}
	if review.Deck != nil {
		for _, slide := range review.Deck.Slides {
			for _, item := range slide.Items {
				if !owners[item.Target] {
					continue
				}
				if addStory(item.Record, []string{item.Target, item.Record}) {
					ownerMapped[item.Target] = true
				}
				for _, link := range item.CriterionLinks {
					if addStory(link.Criterion, []string{item.Target, link.Criterion}) {
						ownerMapped[item.Target] = true
					}
					if story := stories[storyOf(link.Criterion)]; story != nil && story.CurrentRevision != nil {
						current, _ := livingid.Revision(s.requirements.SagaID, story.Identity.ID, story.CurrentRevision.ID)
						if current != link.StoryRevision {
							gap("stale_story_link", item.Target, "The review Item pins an earlier story revision; its story is included conservatively.")
						}
					}
				}
			}
		}
	}
	if options.Story != "" || options.Criterion != "" {
		target := options.Story
		if options.Criterion != "" {
			target = options.Criterion
		}
		if !strings.HasPrefix(target, "urn:") {
			target, _ = livingid.Story(s.requirements.SagaID, target)
		}
		if !addStory(target, []string{target}) {
			gap("missing_scope", target, "The requested story or criterion was not found.")
		}
		if options.Criterion != "" {
			found := false
			for _, story := range stories {
				if story.CurrentRevision != nil {
					for _, c := range story.CurrentRevision.AcceptanceCriteria {
						u, _ := livingid.Criterion(s.requirements.SagaID, story.Identity.ID, c.ID)
						found = found || u == target
					}
				}
			}
			if !found {
				gap("missing_criterion", target, "The criterion is not in the current story definition.")
			}
		}
	}
	if options.All {
		for urn := range stories {
			addStory(urn, []string{urn})
		}
		for urn := range tests {
			directTests[urn] = true
		}
	}
	// Only intent/product changes select whole stories. Implementation-only
	// changes select the matching entries, while retaining their story links.
	broadStories := map[string]bool{}
	for urn := range affected {
		broadStories[urn] = true
	}
	broadTests := map[string]bool{}
	for urn := range directTests {
		broadTests[urn] = true
	}
	// Canonical test source stays discoverable even when no authored bank
	// source owns it. Such evidence selects the case locally, never a bank
	// entry or sibling story case by filename/proximity. Exact entry ownership
	// is already recorded by the same source walk, before output filtering.
	for _, owner := range sortedKeys(evidenceCases) {
		if !owners[owner] {
			continue
		}
		urn := evidenceCases[owner]
		if bankOwnsTestSource(owner, urn, ownership, entryCases, result.Source) {
			ownerMapped[owner] = true
			continue
		}
		directTests[urn] = true
		for _, link := range verifies[urn] {
			if addStory(link.To, []string{owner, urn, link.To}) {
				ownerMapped[owner] = true
			}
		}
		gap("unmapped_automated_source", owner, "Canonical test implementation evidence has no exact bank-entry source ownership for this selection; the case remains a candidate without inventing an invocation.")
	}
	// Group unmapped changes by path, keeping the plan compact on large reviews.
	for _, atom := range changes.Atoms {
		mapped := false
		for _, owner := range ownership[atom.Key] {
			mapped = mapped || ownerMapped[owner.Target]
		}
		if !mapped {
			gap("unmapped_change", atom.Path, "Some changed code has no recorded path to a user story; the plan may omit tests.")
		}
	}
	if result.Source != nil && !sourceOwnersCover(*result.Source, ownerMapped) {
		gap("unmapped_source", result.Source.Location.String(), "Some requested source has no current recorded path to a story; candidates are conservative and may omit tests.")
	}

	emitted, _ := s.filteredAutomation(AutomationFilter{Bank: options.Bank, Platform: options.Platform})
	selectedBanks := []quality.TestBank{}
	for _, bank := range emitted.quality.Banks {
		selectedEntries := []quality.AutomatedTest{}
		for _, entry := range bank.Tests {
			target := quality.AutomatedTestTarget(s.quality.SagaID, bank.ID, entry.ID)
			local := owners[target]
			include := local || options.All
			for _, m := range entry.Cases {
				include = include || broadTests[m.TestCase]
				for _, link := range verifies[m.TestCase] {
					include = include || broadStories[storyOf(link.To)]
				}
			}
			if !include {
				continue
			}
			selectedEntries = append(selectedEntries, entry)
			if local {
				for _, m := range entry.Cases {
					directTests[m.TestCase] = true
					if canonical := tests[m.TestCase]; canonical != nil && canonical.CurrentLifecycle != nil && (canonical.CurrentLifecycle.State == quality.StateRetired || canonical.CurrentLifecycle.State == quality.StateDeprecated) {
						gap("inactive_case_mapping", target, "Selected automated entry maps an inactive canonical case: "+m.TestCase+" ("+string(canonical.CurrentLifecycle.State)+")")
					}
					if tests[m.TestCase] == nil {
						gap("invalid_execution_link", target, "Missing canonical test case: "+m.TestCase)
					}
					for _, link := range verifies[m.TestCase] {
						addStory(link.To, []string{target, m.TestCase, link.To})
					}
				}
			}
		}
		if len(selectedEntries) > 0 {
			bank.Tests = selectedEntries
			selectedBanks = append(selectedBanks, bank)
		}
	}
	// Preserve legacy non-bank documents, and replace only the bank projection.
	projected := emitted.quality
	projected.Banks = selectedBanks
	projected.Executions = nil
	for _, e := range emitted.quality.Executions {
		if e.Bank == nil {
			projected.Executions = append(projected.Executions, e)
		}
	}
	for _, bank := range selectedBanks {
		projected.Executions = append(projected.Executions, quality.BankExecution(bank))
	}
	s = &session{snapshot: emitted.snapshot, saga: emitted.saga, requirements: emitted.requirements, quality: projected, currency: emitted.currency, exceptions: emitted.exceptions, adopted: emitted.adopted}
	selectedByStory := map[string]bool{}
	selectedByCriterion := map[string]bool{}
	for _, urn := range sortedKeys(tests) {
		test := tests[urn]
		storySet, criteria := []string{}, []string{}
		for _, link := range verifies[urn] {
			if story := storyOf(link.To); affected[story] != nil && (broadStories[story] || directTests[urn]) {
				storySet = append(storySet, story)
				criteria = append(criteria, link.To)
			}
		}
		storySet, criteria = uniqueSorted(storySet), uniqueSorted(criteria)
		if len(storySet) == 0 && !directTests[urn] {
			continue
		}
		if test.CurrentRevision == nil || test.CurrentLifecycle == nil {
			gap("conflicted_test", urn, "Resolve the test definition and lifecycle heads before selecting it.")
			continue
		}
		if test.CurrentLifecycle.State == quality.StateRetired || test.CurrentLifecycle.State == quality.StateDeprecated {
			continue
		}
		bankMapped := s.hasBankCase(urn)
		if test.CurrentRevision.Automation == quality.AutomationManual && options.LegacyFallback && !bankMapped {
			gap("manual_test", urn, "An affected story has a manual test; it is not in the automated list.")
			continue
		}
		revision, _ := qualityid.Revision(s.requirements.SagaID, test.Identity.ID, test.CurrentRevision.ID)
		row := PlannedTest{TestCase: urn, Revision: revision, Title: test.CurrentRevision.Title, Automation: test.CurrentRevision.Automation, Level: test.CurrentRevision.Level,
			Stories: storySet, Criteria: criteria, Code: []coderef.Location{}, Commands: []TestPlanCommand{}, Reasons: []string{}}
		if len(storySet) > 0 {
			row.Reasons = append(row.Reasons, "verifies an affected story")
		}
		if directTests[urn] {
			if options.All {
				row.Reasons = append(row.Reasons, "included by --all")
			} else {
				if result.Source != nil {
					row.Reasons = append(row.Reasons, "recorded test/product source or execution dependency intersects the requested location")
				} else {
					row.Reasons = append(row.Reasons, "test source or an execution dependency intersects changed code, or execution metadata changed")
				}
			}
		}
		if len(verifies[urn]) == 0 {
			gap("unlinked_test", urn, "The selected test has no active user-story link.")
		}
		if row.Automation == quality.AutomationManual && !bankMapped {
			gap("manual_test", urn, "This selected case requires manual verification.")
		}
		if row.Automation == quality.AutomationHybrid && !bankMapped {
			gap("hybrid_test", urn, "This case also has manual steps; the recorded command may cover only its automated portion.")
		}
		for _, link := range verifies[urn] {
			if affected[storyOf(link.To)] != nil && link.Currency != requirements.CurrencyCurrent {
				gap("stale_test_link", link.URN, "Confirm this test-to-story link; the test is included conservatively.")
			} else if link.Currency == requirements.CurrencyCurrent {
				selectedByCriterion[link.To] = true
			}
		}
		row.Evidence = []PlannedEvidence{}
		for _, e := range test.Evidence {
			eid, _ := qualityid.Evidence(s.requirements.SagaID, test.Identity.ID, e.ID)
			if !contains(test.EvidenceHeads, eid) || e.Role == quality.EvidenceExecutionArtifact {
				continue
			}
			source := PlannedEvidence{Evidence: eid, Role: e.Role, TestRevision: e.TestRevision, Steps: append([]string{}, e.Steps...), Code: append([]coderef.Reference{}, e.Code...), Current: true, Reasons: []string{}}
			if e.TestRevision != revision {
				source.Reasons = append(source.Reasons, "pins an earlier test definition")
			}
			for _, ref := range e.Code {
				at := resolver.Resolve(ctx, ref, rng.HeadOID)
				if !at.Current() || at.Provisional {
					source.Reasons = append(source.Reasons, "stale source: "+ref.Location().String())
				}
			}
			source.Current = len(source.Reasons) == 0
			if !source.Current && !bankMapped {
				gap("stale_source_evidence", eid, strings.Join(source.Reasons, "; "))
			}
			row.Evidence = append(row.Evidence, source)
		}
		codeSeen := map[string]bool{}
		for _, evidence := range test.Evidence {
			if bankMapped {
				continue
			}
			eid, _ := qualityid.Evidence(s.requirements.SagaID, test.Identity.ID, evidence.ID)
			if !contains(test.EvidenceHeads, eid) || evidence.Role != quality.EvidenceTestImplementation {
				continue
			}
			if evidence.TestRevision != revision {
				gap("stale_test_evidence", urn, "Test implementation evidence pins a different test revision.")
				continue
			}
			for _, ref := range evidence.Code {
				resolved := resolver.Resolve(ctx, ref, rng.HeadOID)
				if !resolved.Current() || resolved.Provisional {
					gap("stale_test_code", urn, "Test implementation code cannot be resolved at the review head: "+ref.Location().String())
					continue
				}
				key := resolved.Location.String()
				if !codeSeen[key] {
					row.Code = append(row.Code, resolved.Location)
					codeSeen[key] = true
				}
			}
		}
		if (!options.LegacyFallback || len(s.quality.Executions) > 0) && !bankMapped {
			for _, criterion := range criteria {
				_, why := currentImplementation(ctx, s.quality, test, criterion, resolver, rng.HeadOID)
				for _, reason := range why {
					gap("test_evidence_issue", urn, reason)
				}
			}
			for _, criterion := range criteria {
				for _, issue := range definitionIssues(test, criterion) {
					gap("test_definition_issue", urn, issue)
				}
			}
		}
		if bankMapped {
			for _, criterion := range criteria {
				for _, issue := range definitionIssues(test, criterion) {
					gap("test_definition_issue", urn, issue)
				}
			}
			covered := map[string]map[string]bool{}
			whole := map[string]bool{}
			for _, bank := range emitted.quality.Banks {
				for _, entry := range bank.Tests {
					for _, m := range entry.Cases {
						if m.TestCase == urn && m.TestRevision == revision && entry.Active() {
							if covered[bank.Platform] == nil {
								covered[bank.Platform] = map[string]bool{}
							}
							if len(m.Steps) == 0 {
								whole[bank.Platform] = true
							}
							for _, step := range m.Steps {
								covered[bank.Platform][step] = true
							}
						}
					}
				}
			}
			for _, platform := range sortedKeys(covered) {
				if whole[platform] {
					continue
				}
				for _, step := range test.CurrentRevision.Steps {
					if !covered[platform][step.ID] {
						gap("manual_portion", urn, "No automated implementation for platform "+platform+" in the selected scope maps case step "+step.ID+"; manual or additional verification is needed.")
					}
				}
			}
		}

		row.Implementations = s.bankImplementations(ctx, urn, "", resolver, rng.HeadOID)
		for _, implementation := range row.Implementations {
			for _, why := range implementation.Reasons {
				gap("automated_implementation_issue", implementation.AutomatedTest, why)
			}
			for _, ref := range implementation.Code {
				at := resolver.Resolve(ctx, ref, rng.HeadOID)
				if at.Current() && !at.Provisional {
					row.Code = append(row.Code, at.Location)
				}
			}
		}
		if len(row.Code) == 0 {
			gap("missing_test_code", urn, "No current test_implementation code reference is available.")
		}
		if options.LegacyFallback && len(s.quality.Executions) == 0 {
			// Legacy review compatibility only; quality list/exec never read runs.
			var latest *quality.Run
			for i := range test.Runs {
				run := &test.Runs[i]
				if run.TestRevision != revision || strings.TrimSpace(run.Command) == "" {
					continue
				}
				if latest == nil || run.ExecutedAt.After(latest.ExecutedAt) || run.ExecutedAt.Equal(latest.ExecutedAt) && run.ID < latest.ID {
					latest = run
				}
			}
			if latest != nil {
				runURN, _ := qualityid.Run(s.requirements.SagaID, test.Identity.ID, latest.ID)
				row.Commands = append(row.Commands, TestPlanCommand{Command: latest.Command, Run: runURN})
				result.Commands = append(result.Commands, latest.Command)
			} else {
				gap("missing_command", urn, "No run command is recorded for this test revision; use its code locations to choose an invocation.")
			}
		}
		sort.Slice(row.Code, func(i, j int) bool { return row.Code[i].String() < row.Code[j].String() })
		for _, story := range storySet {
			selectedByStory[story] = true
		}
		result.Tests = append(result.Tests, row)
	}
	for _, urn := range sortedKeys(affected) {
		row := affected[urn]
		sort.Slice(row.Via, func(i, j int) bool { return strings.Join(row.Via[i], "\x00") < strings.Join(row.Via[j], "\x00") })
		result.Stories = append(result.Stories, *row)
		if !selectedByStory[urn] {
			gap("no_automated_tests", urn, "No current selectable test case remains for this affected story in the requested scope.")
		}
		if story := stories[urn]; story.CurrentRevision != nil && broadStories[urn] {
			for _, criterion := range story.CurrentRevision.AcceptanceCriteria {
				id, _ := livingid.Criterion(s.requirements.SagaID, story.Identity.ID, criterion.ID)
				if !selectedByCriterion[id] {
					gap("criterion_without_automated_test", id, "No selected automated test has a current link to this criterion of the affected story.")
				}
			}
		}
	}
	for value := range gaps {
		result.Gaps = append(result.Gaps, value)
	}
	if !options.LegacyFallback || len(s.quality.Executions) > 0 {
		s.mapExecutions(ctx, &result, resolver, rng.HeadOID, options.All)
	}
	sort.Slice(result.Gaps, func(i, j int) bool {
		a, b := result.Gaps[i], result.Gaps[j]
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		if a.Target != b.Target {
			return a.Target < b.Target
		}
		return a.Message < b.Message
	})
	result.Complete = len(result.Gaps) == 0
	finalizeBankTemplates(&result)
	if options.LegacyFallback && len(s.quality.Executions) == 0 {
		result.Commands = uniqueSorted(result.Commands)
	}
	return result
}

// Test selection uses intersection rather than explanatory diff coverage: a
// whole-file dependency includes changed lines, and a file event affects every
// dependency inside that file. Narrow ranges still leave unrelated changed
// lines unmapped. A rename can intersect evidence on either side.
func testPlanOwnership(ctx context.Context, walk func(func(string, []saga.CodeFile)), changes gitdiff.ChangeSet, resolver coverage.Resolver, lookup *CodeLookup) map[string][]coverage.Assignment {
	if lookup != nil {
		return lookupCodeOwners(ctx, walk, resolver, lookup)
	}
	if len(changes.Atoms) == 0 {
		return map[string][]coverage.Assignment{}
	}
	byFile := map[string][]gitdiff.Atom{}
	byPath := map[string][]gitdiff.Atom{}
	for _, atom := range changes.Atoms {
		location := changes.Location(atom)
		key := location.Commit + "\x00" + location.Path
		byFile[key] = append(byFile[key], atom)
		for _, path := range uniqueSorted([]string{location.Path, atom.Path, atom.OldPath, atom.NewPath}) {
			if path != "" {
				byPath[path] = append(byPath[path], atom)
			}
		}
		if atom.Event == "rename" && atom.OldPath != "" {
			key = changes.BaseOID + "\x00" + atom.OldPath
			byFile[key] = append(byFile[key], atom)
		}
	}
	ownership := map[string][]coverage.Assignment{}
	walk(func(target string, files []saga.CodeFile) {
		for _, file := range files {
			for i, ref := range file.References {
				locations, _ := coverage.Sides(ctx, ref, changes, resolver)
				for _, resolved := range locations {
					location := resolved.Location
					atoms := byFile[location.Commit+"\x00"+location.Path]
					if location.WholeFile() {
						atoms = byPath[location.Path]
					}
					for _, atom := range atoms {
						if atom.Kind == "event" || location.WholeFile() || atom.Line >= location.Start && atom.Line <= location.End {
							ownership[atom.Key] = append(ownership[atom.Key], coverage.Assignment{Target: target, EvidenceFile: file.Path, Reference: i + 1})
						}
					}
				}
			}
		}
	})
	return ownership
}

// PlannedEvidence retains exact source provenance even when it is stale.
type PlannedEvidence struct {
	Evidence     string               `json:"evidence"`
	Role         quality.EvidenceRole `json:"role"`
	TestRevision string               `json:"test_revision"`
	Steps        []string             `json:"steps,omitempty"`
	Code         []coderef.Reference  `json:"code"`
	Current      bool                 `json:"current"`
	Reasons      []string             `json:"reasons"`
}

// Definitions remain inspectable without a source checkout; missing source can
// never establish current evidence. Comparisons still require actual Git commits.
type unavailableQualitySource struct{}

func (unavailableQualitySource) Resolve(_ context.Context, ref coderef.Reference, _ string) coderesolve.Resolution {
	return coderesolve.Resolution{State: coderesolve.Stale, Location: ref.Location(), Reason: "source repository unavailable", Provisional: true}
}
