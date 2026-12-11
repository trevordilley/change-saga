package server

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/saga"
)

type relatedPlanningProbe struct {
	planned     map[string]bool
	missing     bool
	provisional bool
}

func (r *relatedPlanningProbe) PrepareReferences(refs []coderef.Reference, views ...string) {
	for _, ref := range refs {
		for _, view := range views {
			r.planned[ref.Key()+view] = true
		}
	}
}
func (r *relatedPlanningProbe) Resolve(ctx context.Context, ref coderef.Reference, view string) coderesolve.Resolution {
	if !r.planned[ref.Key()+view] {
		r.missing = true
	}
	value := (coderesolve.Pinned{}).Resolve(ctx, ref, view)
	value.Provisional = r.provisional
	return value
}

func TestSettledResolverPreservesCoveragePlanningAndProvisionalState(t *testing.T) {
	head := strings.Repeat("a", 40)
	changes := gitdiff.ChangeSet{BaseOID: head, HeadOID: head, Atoms: []gitdiff.Atom{{Key: "one", Kind: "line", Path: "a.go", Side: "new", Line: 1}, {Key: "two", Kind: "line", Path: "b.go", Side: "new", Line: 1}}}
	walk := func(visit func(string, []saga.CodeFile)) {
		for _, path := range []string{"a.go", "b.go"} {
			visit(path, []saga.CodeFile{{References: []coderef.Reference{{Commit: head, Path: path, Start: 1, End: 1, Digest: "sha256:" + strings.Repeat("b", 64)}}}})
		}
	}
	expected := coverage.EvaluateTargets(t.Context(), walk, saga.Validation{Valid: true}, changes, coderesolve.Pinned{})
	for _, provisional := range []bool{false, true} {
		probe := &relatedPlanningProbe{planned: map[string]bool{}, provisional: provisional}
		wrapped := &settledResolver{resolver: probe}
		actual := coverage.EvaluateTargets(t.Context(), walk, saga.Validation{Valid: true}, changes, wrapped)
		if probe.missing || len(probe.planned) != 2 {
			t.Fatal("coverage lost bounded reference planning through wrapper", probe.planned)
		}
		if !reflect.DeepEqual(actual, expected) {
			t.Fatal("planning changed coverage findings", actual, expected)
		}
		if wrapped.provisional.Load() != provisional {
			t.Fatal("planning bypassed provisional tracking")
		}
	}
}
