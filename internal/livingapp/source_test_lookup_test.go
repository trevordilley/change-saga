package livingapp

import (
	"context"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestSourceLookupReusesProductAndBankOwnership(t *testing.T) {
	for _, testSource := range []bool{false, true} {
		t.Run(map[bool]string{false: "product", true: "test"}[testSource], func(t *testing.T) {
			s, o := bankTestPlanFixture()
			o.Story = ""
			product := coderef.Reference{Commit: fixtureHead, Path: "refund.go", Start: 3, End: 4}
			s.quality.Banks[0].Tests[0].ImplementationUnderTest = []coderef.Reference{product}
			location := product.Location()
			if testSource {
				location = s.quality.Banks[0].Tests[0].Code[0].Location()
			}
			o.location = &location
			// No diff or review is needed for a source lookup.
			plan := s.selectQualityTests(context.Background(), &saga.Review{}, reviewstate.Range{BaseOID: fixtureHead, HeadOID: fixtureHead}, gitdiff.ChangeSet{}, coderesolve.Pinned{}, nil, o)
			want := 2
			if testSource {
				want = 1
			}
			if len(plan.Tests) != want || len(plan.Stories) != 1 || plan.Source == nil || len(plan.Source.Matches) == 0 {
				t.Fatalf("lookup %+v", plan)
			}
			for _, g := range plan.Gaps {
				if g.Code == "unmapped_source" {
					t.Fatal(plan.Gaps)
				}
			}
			if len(plan.Execution) != 1 || len(plan.Execution[0].TemplateTests) != want {
				t.Fatalf("bank projection %+v", plan.Execution)
			}
		})
	}
}

func TestSourceLookupUnmappedRangeAndNoRunDependencies(t *testing.T) {
	s, o := bankTestPlanFixture()
	o.Story = ""
	location := coderef.Location{Commit: fixtureHead, Path: "unit_test.go", Start: 4, End: 9}
	o.location = &location
	plan := s.selectQualityTests(context.Background(), &saga.Review{}, reviewstate.Range{BaseOID: fixtureHead, HeadOID: fixtureHead}, gitdiff.ChangeSet{}, coderesolve.Pinned{}, nil, o)
	if len(plan.Tests) != 1 || plan.Complete {
		t.Fatal(plan)
	}
	found := false
	for _, g := range plan.Gaps {
		found = found || g.Code == "unmapped_source"
	}
	if !found {
		t.Fatal(plan.Gaps)
	}
	location.Path = "no-recorded-owner.go"
	for i := range s.quality.TestCases {
		s.quality.TestCases[i].Runs[0].Command = "touch must-not-run"
	}
	plan = s.selectQualityTests(context.Background(), &saga.Review{}, reviewstate.Range{BaseOID: fixtureHead, HeadOID: fixtureHead}, gitdiff.ChangeSet{}, coderesolve.Pinned{}, nil, o)
	if len(plan.Tests) != 0 || len(plan.Stories) != 0 || plan.Complete {
		t.Fatal(plan)
	}
}

type staleLookupResolver struct{}

func (staleLookupResolver) Resolve(_ context.Context, r coderef.Reference, _ string) coderesolve.Resolution {
	return coderesolve.Resolution{State: coderesolve.Stale, Location: r.Location(), Reason: "changed source"}
}
func (staleLookupResolver) Propose(_ context.Context, r coderef.Reference, view string) coderesolve.Proposal {
	l := r.Location()
	l.Commit = view
	l.Start += 2
	l.End += 2
	return coderesolve.Proposal{Location: &l}
}
func TestSourceLookupStaleCandidateNeverEstablishesCurrentOwnership(t *testing.T) {
	lookup := CodeLookup{Location: coderef.Location{Commit: fixtureHead, Path: "refund.go", Start: 5, End: 5}}
	ref := coderef.Reference{Commit: fixtureBase, Path: "refund.go", Start: 3, End: 4}
	owners := lookupCodeOwners(context.Background(), func(visit func(string, []saga.CodeFile)) {
		visit("case", []saga.CodeFile{{References: []coderef.Reference{ref}}})
	}, staleLookupResolver{}, &lookup)
	if len(owners["ref"]) != 1 || len(lookup.Matches) != 1 || lookup.Matches[0].SourceCurrent || !strings.Contains(lookup.Matches[0].Reasons[0], "changed source") {
		t.Fatal(lookup)
	}
	if sourceOwnersCover(lookup, map[string]bool{"case": true}) {
		t.Fatal("stale mapping established current ownership")
	}
	// Even exact source matches cannot invent a story association.
	lookup.Matches[0].SourceCurrent = true
	if sourceOwnersCover(lookup, map[string]bool{}) {
		t.Fatal("unlinked owner covered source")
	}
	if !sourceOwnersCover(lookup, map[string]bool{"case": true}) {
		t.Fatal("current mapped owner omitted")
	}
}

func TestSourceLookupCanonicalEvidenceCannotOwnDisjointBankRange(t *testing.T) {
	for _, scope := range []string{"line", "diff"} {
		t.Run(scope, func(t *testing.T) {
			s, o := bankTestPlanFixture()
			o.Story = ""
			// The same canonical case has independent evidence at L5-L8. Its only
			// bank entry implements another range of the same source file.
			entry := &s.quality.Banks[0].Tests[0]
			entry.Code[0].Start, entry.Code[0].End = 40, 45
			s.quality.Executions = []quality.Execution{quality.BankExecution(s.quality.Banks[0])}
			changes := gitdiff.ChangeSet{BaseOID: fixtureHead, HeadOID: fixtureHead}
			if scope == "line" {
				l := coderef.Location{Commit: fixtureHead, Path: "unit_test.go", Start: 5, End: 5}
				o.location = &l
			} else {
				changes.Atoms = []gitdiff.Atom{{Key: "test-line", Kind: "line", Path: "unit_test.go", Side: "new", Line: 5}}
			}
			plan := s.selectQualityTests(context.Background(), &saga.Review{}, reviewstate.Range{BaseOID: fixtureHead, HeadOID: fixtureHead}, changes, coderesolve.Pinned{}, nil, o)
			if len(plan.Tests) != 1 || plan.Tests[0].TestCase != testURN("unit") || len(plan.Stories) != 1 || len(plan.Execution) != 0 || plan.Complete {
				t.Fatalf("disjoint entry inherited evidence: %+v", plan)
			}
			found := false
			for _, g := range plan.Gaps {
				found = found || g.Code == "unmapped_automated_source"
				if g.Code == "unmapped_change" || g.Code == "unmapped_source" {
					t.Fatalf("canonical story path was lost: %+v", g)
				}
			}
			if !found {
				t.Fatal(plan.Gaps)
			}
		})
	}
}

func TestSourceLookupSameCaseEntriesStayWithinExactRanges(t *testing.T) {
	s, o := bankTestPlanFixture()
	o.Story = ""
	original := s.quality.Banks[0].Tests[0]
	distant := original
	distant.ID = "distant"
	distant.Code = append([]coderef.Reference{}, original.Code...)
	distant.Code[0].Start, distant.Code[0].End = 40, 45
	s.quality.Banks[0].Tests = append(s.quality.Banks[0].Tests, distant)
	s.quality.Executions = []quality.Execution{quality.BankExecution(s.quality.Banks[0])}
	l := coderef.Location{Commit: fixtureHead, Path: "unit_test.go", Start: 5, End: 5}
	o.location = &l
	plan := s.selectQualityTests(context.Background(), &saga.Review{}, reviewstate.Range{BaseOID: fixtureHead, HeadOID: fixtureHead}, gitdiff.ChangeSet{}, coderesolve.Pinned{}, nil, o)
	if !plan.Complete || len(plan.Tests) != 1 || len(plan.Execution) != 1 || len(plan.Execution[0].TemplateTests) != 1 || plan.Execution[0].TemplateTests[0].ID != original.ID {
		t.Fatalf("same-file sibling over-selected: %+v", plan)
	}
}
