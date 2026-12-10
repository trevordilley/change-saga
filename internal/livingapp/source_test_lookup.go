package livingapp

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/inventoryview"
	"github.com/twentyideas/changesaga/internal/saga"
)

// CodeLookup reports source provenance, not proof that a test covers every
// behavior. Current Saga definitions are viewed against Location.Commit.
type CodeLookup struct {
	Location coderef.Location `json:"location"`
	Matches  []CodeMatch      `json:"matches"`
}
type CodeMatch struct {
	Target        string                         `json:"target"`
	EvidenceFile  string                         `json:"evidence_file,omitempty"`
	Reference     coderef.Reference              `json:"reference"`
	Location      *coderef.Location              `json:"location,omitempty"`
	SourceCurrent bool                           `json:"source_current"`
	Selection     *inventoryview.SelectionResult `json:"inherited_selection,omitempty"`
	Reasons       []string                       `json:"reasons"`
}

func resolveTestLocation(ctx context.Context, checkout string, resolver *coderesolve.Resolver, value string) (coderef.Location, error) {
	revision, rest, ok := strings.Cut(value, ":")
	if !ok || revision == "" {
		return coderef.Location{}, fmt.Errorf("expected COMMIT:PATH[#LSTART[-LEND]]")
	}
	commit, ok := gitexec.ResolveCommit(ctx, checkout, revision)
	if !ok {
		return coderef.Location{}, fmt.Errorf("commit %q does not resolve", revision)
	}
	location, err := coderef.ParseLocation(commit + ":" + rest)
	if err != nil {
		return coderef.Location{}, err
	}
	// Validate existence and bounds without persisting a new source pin.
	if _, err := resolver.Author(ctx, location, ""); err != nil {
		return coderef.Location{}, err
	}
	return location, nil
}

func intersectsSource(a, b coderef.Location) bool {
	return a.Commit == b.Commit && a.Path == b.Path && (a.WholeFile() || b.WholeFile() || a.Start <= b.End && b.Start <= a.End)
}

// Reuse the planner's exact ownership walk. Proposals retain stale candidates
// only; they never become current coverage and are never written back.
func lookupCodeOwners(ctx context.Context, walk func(func(string, []saga.CodeFile)), resolver coverage.Resolver, lookup *CodeLookup) map[string][]coverage.Assignment {
	owners := map[string][]coverage.Assignment{}
	seen := map[string]bool{}
	walk(func(target string, files []saga.CodeFile) {
		for _, file := range files {
			for i, ref := range file.References {
				at := resolver.Resolve(ctx, ref, lookup.Location.Commit)
				current := at.Current() && !at.Provisional
				var location *coderef.Location
				reasons := []string{}
				if current {
					location = &at.Location
				} else {
					reasons = append(reasons, "Source dependency needs reassessment: "+ref.Location().String()+": "+at.Reason)
					if proposer, ok := resolver.(interface {
						Propose(context.Context, coderef.Reference, string) coderesolve.Proposal
					}); ok {
						proposal := proposer.Propose(ctx, ref, lookup.Location.Commit)
						location = proposal.Location
					}
					// A missing/invalid pin may not support remapping. Keep same-file
					// candidates explicitly unresolved rather than asserting numeric ranges.
					if location == nil && ref.Path == lookup.Location.Path {
						reasons = append(reasons, "Exact range unavailable; conservative same-file candidate")
					} else if location == nil {
						continue
					}
				}
				if location != nil && !intersectsSource(*location, lookup.Location) {
					continue
				}
				key := target + "\x00" + file.Path + "\x00" + ref.Key()
				if seen[key] {
					continue
				}
				seen[key] = true
				lookup.Matches = append(lookup.Matches, CodeMatch{Target: target, EvidenceFile: file.Path, Reference: ref, Location: location, SourceCurrent: current, Reasons: reasons})
				owners["ref"] = append(owners["ref"], coverage.Assignment{Target: target, EvidenceFile: file.Path, Reference: i + 1})
			}
		}
	})
	sort.Slice(lookup.Matches, func(i, j int) bool {
		a, b := lookup.Matches[i], lookup.Matches[j]
		return a.Target+"\x00"+a.EvidenceFile+"\x00"+a.Reference.Key() < b.Target+"\x00"+b.EvidenceFile+"\x00"+b.Reference.Key()
	})
	return owners
}

// Ranges must have a current mapped owner for every requested line. Whole-file
// lookup is intersection discovery, not a claim of full-file test coverage.
func sourceOwnersCover(lookup CodeLookup, mapped map[string]bool) bool {
	var spans []coderef.Location
	for _, match := range lookup.Matches {
		if !mapped[match.Target] || !match.SourceCurrent || match.Location == nil || match.Selection != nil && !match.Selection.Eligible {
			continue
		}
		if lookup.Location.WholeFile() || match.Location.WholeFile() {
			return true
		}
		spans = append(spans, *match.Location)
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].Start < spans[j].Start })
	next := lookup.Location.Start
	for _, span := range spans {
		if span.Start > next {
			break
		}
		if span.End >= next {
			next = span.End + 1
		}
		if next > lookup.Location.End {
			return true
		}
	}
	return false
}

// bankOwnsTestSource consults the ownership results themselves, not source
// filenames. A bank entry must own the queried range or the same diff atoms.
func bankOwnsTestSource(evidence, testCase string, ownership map[string][]coverage.Assignment, entries map[string][]string, lookup *CodeLookup) bool {
	if lookup != nil {
		view := CodeLookup{Location: lookup.Location}
		mapped := map[string]bool{}
		for _, match := range lookup.Matches {
			if contains(entries[match.Target], testCase) {
				view.Matches = append(view.Matches, match)
				mapped[match.Target] = true
			}
		}
		found := false
		for _, match := range lookup.Matches {
			if match.Target != evidence {
				continue
			}
			if match.Location == nil {
				return false
			}
			portion := lookup.Location
			if !match.Location.WholeFile() {
				if portion.WholeFile() {
					portion = *match.Location
				} else {
					portion.Start = max(portion.Start, match.Location.Start)
					portion.End = min(portion.End, match.Location.End)
				}
			}
			view.Location = portion
			if !sourceOwnersCover(view, mapped) {
				return false
			}
			found = true
		}
		return found
	}
	for _, assignments := range ownership {
		ownsEvidence, ownsEntry := false, false
		for _, assignment := range assignments {
			ownsEvidence = ownsEvidence || assignment.Target == evidence
			ownsEntry = ownsEntry || contains(entries[assignment.Target], testCase)
		}
		if ownsEvidence && !ownsEntry {
			return false
		}
	}
	return true
}

func inheritedSelectionOrigin(selection inventoryview.ItemSelection) string {
	return selection.Item + "#selection-" + selection.Result.Selection.ID
}

func annotateInheritedMatches(lookup *CodeLookup, selections []inventoryview.ItemSelection) {
	for i := range lookup.Matches {
		match := &lookup.Matches[i]
		for _, selection := range selections {
			if match.Target != selection.Item || match.EvidenceFile != inheritedSelectionOrigin(selection) {
				continue
			}
			result := selection.Result
			match.Selection = &result
			for _, reason := range result.Reasons {
				match.Reasons = append(match.Reasons, "Inherited selection "+result.Selection.ID+": "+reason.Code+": "+reason.Detail)
			}
			if !result.Eligible && len(result.Reasons) == 0 {
				match.Reasons = append(match.Reasons, "Inherited selection currency is unresolved")
			}
		}
	}
}
