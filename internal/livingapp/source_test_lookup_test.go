package livingapp

import (
	"context"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/gitdiff"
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
