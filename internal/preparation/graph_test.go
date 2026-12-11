package preparation

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

var (
	testContext = fragmentcache.ContextKey("context:v1:sha256:" + strings.Repeat("a", 64))
	testInput   = fragmentcache.InputKey("input:v1:sha256:" + strings.Repeat("b", 64))
	testOutput  = fragmentcache.OutputDigest("sha256:" + strings.Repeat("c", 64))
)

func newGraph(t *testing.T, limits Limits) *Graph {
	t.Helper()
	g, err := New(testContext, limits)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func claim(t *testing.T, g *Graph, id string, stage Stage) Work {
	t.Helper()
	w, ok := g.Claim()
	if !ok || w.ID != id || w.Stage != stage {
		t.Fatalf("claim = %+v, %v; want %s %s", w, ok, id, stage)
	}
	return w
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func record(t *testing.T, g *Graph, id string) Record {
	t.Helper()
	for _, n := range g.Snapshot().Nodes {
		if n.ID == id {
			return n
		}
	}
	t.Fatalf("missing node %s", id)
	return Record{}
}

func TestClaimCannotCrossGraphOwnership(t *testing.T) {
	a, b := newGraph(t, Limits{}), newGraph(t, Limits{})
	must(t, a.Add("same-id"))
	must(t, b.Add("same-id"))
	aw, bw := claim(t, a, "same-id", Discover), claim(t, b, "same-id", Discover)
	if err := b.Describe(aw, testInput, nil); !errors.Is(err, ErrClaim) {
		t.Fatalf("foreign claim accepted: %v", err)
	}
	must(t, b.Describe(bw, testInput, nil))
	must(t, a.Describe(aw, testInput, nil))
}

func TestClaimSpecificRunnableWorkPreservesTheRemainingFrontier(t *testing.T) {
	g := newGraph(t, Limits{})
	for _, id := range []string{"first", "demand", "last"} {
		must(t, g.Add(id))
	}
	w, ok := g.ClaimID("demand")
	if !ok || w.Stage != Discover {
		t.Fatal("could not prioritize known demand")
	}
	must(t, g.Describe(w, testInput, nil))
	w, ok = g.ClaimID("demand")
	if !ok || w.Stage != Prepare {
		t.Fatal("could not prepare the described page immediately")
	}
	must(t, g.Finish(w, testOutput))
	if _, ok := g.ClaimID("demand"); ok {
		t.Fatal("claimed completed work twice")
	}
	claim(t, g, "first", Discover)
	claim(t, g, "last", Discover)
	if _, ok := g.Claim(); ok {
		t.Fatal("stale queue entry replayed already completed demand")
	}
}

// A diamond models two fragments sharing a font; the lazy branch deliberately
// fails. No recursive catalog needs to finish for the independently ready root.
func TestLazyDiamondResumesWithoutRepeatedDiscoveryOrPreparation(t *testing.T) {
	g := newGraph(t, Limits{})
	must(t, g.Add("story"))
	must(t, g.Add("story"))
	described, prepared := map[string]int{}, map[string]int{}
	for steps := 0; steps < 20; steps++ {
		w, ok := g.Claim()
		if !ok {
			break
		}
		if w.Stage == Discover {
			described[w.ID]++
			var deps []Dependency
			switch w.ID {
			case "story":
				deps = []Dependency{{"left", Lazy}, {"left", Required}, {"right", Required}, {"unrelated-story", Lazy}}
			case "left", "right":
				deps = []Dependency{{"font", Required}}
			case "unrelated-story":
				must(t, g.Fail(w, "not acquired yet"))
				continue
			}
			must(t, g.Describe(w, testInput, deps))
		} else {
			prepared[w.ID]++
			if w.ID == "story" && (prepared["font"] != 1 || prepared["left"] != 1 || prepared["right"] != 1) {
				t.Fatal("parent ran before mandatory prerequisites")
			}
			must(t, g.Finish(w, testOutput))
		}
		// Each step may be a separate bounded pass; the same graph remains owned.
		_ = g.Snapshot()
	}
	if record(t, g, "story").State != Complete || record(t, g, "unrelated-story").State != Failed {
		t.Fatal("lazy failure prevented independently ready story")
	}
	for _, id := range []string{"story", "left", "right", "font"} {
		if described[id] != 1 || prepared[id] != 1 {
			t.Fatalf("repeated work for %s: discovery %d preparation %d", id, described[id], prepared[id])
		}
	}
	if _, ok := g.Claim(); ok {
		t.Fatal("finished graph replayed a prefix")
	}
}

func TestMandatoryCycleRejectsAtomicallyButLazyCycleIsAllowed(t *testing.T) {
	g := newGraph(t, Limits{})
	must(t, g.Add("a"))
	must(t, g.Describe(claim(t, g, "a", Discover), testInput, []Dependency{{"b", Required}}))
	w := claim(t, g, "b", Discover)
	before := g.Snapshot()
	if err := g.Describe(w, testInput, []Dependency{{"a", Required}, {"new", Lazy}}); !errors.Is(err, ErrCycle) {
		t.Fatalf("cycle error = %v", err)
	}
	if !reflect.DeepEqual(before, g.Snapshot()) {
		t.Fatal("cycle failure partially changed graph")
	}
	must(t, g.Describe(w, testInput, []Dependency{{"a", Lazy}}))
	must(t, g.Finish(claim(t, g, "b", Prepare), testOutput))
	must(t, g.Finish(claim(t, g, "a", Prepare), testOutput))
	if _, ok := g.Claim(); ok {
		t.Fatal("lazy cycle scheduled duplicate work")
	}
}

func TestInvalidationRevokesLateClaimsAndOnlyMandatoryAncestors(t *testing.T) {
	g := newGraph(t, Limits{})
	must(t, g.Add("parent"))
	must(t, g.Describe(claim(t, g, "parent", Discover), testInput, []Dependency{{"child", Required}}))
	must(t, g.Describe(claim(t, g, "child", Discover), testInput, nil))
	must(t, g.Finish(claim(t, g, "child", Prepare), testOutput))
	old := claim(t, g, "parent", Prepare)
	must(t, g.Add("lazy-referrer"))
	must(t, g.Describe(claim(t, g, "lazy-referrer", Discover), testInput, []Dependency{{"child", Lazy}}))
	must(t, g.Finish(claim(t, g, "lazy-referrer", Prepare), testOutput))
	must(t, g.Invalidate("child"))
	if err := g.Finish(old, testOutput); !errors.Is(err, ErrClaim) {
		t.Fatalf("stale completion = %v", err)
	}
	if record(t, g, "lazy-referrer").State != Complete {
		t.Fatal("lazy referrer was invalidated as if it consumed child's bytes")
	}
	for _, id := range []string{"child", "parent"} {
		n := record(t, g, id)
		if n.Described || n.Input != "" || n.Output != "" {
			t.Fatalf("stale inputs survived invalidation: %+v", n)
		}
		w := claim(t, g, id, Discover)
		must(t, g.Describe(w, testInput, nil))
	}
}

func TestReleaseAndExplicitRetryDoNotSpinOrStrandParents(t *testing.T) {
	g := newGraph(t, Limits{})
	must(t, g.Add("page"))
	w := claim(t, g, "page", Discover)
	must(t, g.Release(w))
	if err := g.Describe(w, testInput, nil); !errors.Is(err, ErrClaim) {
		t.Fatalf("released callback accepted: %v", err)
	}
	must(t, g.Describe(claim(t, g, "page", Discover), testInput, []Dependency{{"asset", Required}}))
	w = claim(t, g, "asset", Discover)
	must(t, g.Fail(w, "missing source"))
	if _, ok := g.Claim(); ok {
		t.Fatal("failed prerequisite caused a busy retry loop or parent preparation")
	}
	if record(t, g, "page").State != Waiting {
		t.Fatal("parent not retained waiting for its known prerequisite")
	}
	must(t, g.Retry("asset"))
	must(t, g.Describe(claim(t, g, "asset", Discover), testInput, nil))
	must(t, g.Finish(claim(t, g, "asset", Prepare), testOutput))
	must(t, g.Finish(claim(t, g, "page", Prepare), testOutput))
}

func TestBoundsAndInvalidInputCannotPartiallyPublishDiscovery(t *testing.T) {
	g := newGraph(t, Limits{Nodes: 2, Edges: 1})
	must(t, g.Add("root"))
	w := claim(t, g, "root", Discover)
	before := g.Snapshot()
	for _, tc := range []struct {
		input fragmentcache.InputKey
		edges []Dependency
	}{
		{"invalid", nil},
		{testInput, []Dependency{{"a", Required}, {"b", Required}}},
		{testInput, []Dependency{{"a", "unknown"}}},
		{testInput, []Dependency{{"../not-a-path-but-an-id\x00", Lazy}}},
	} {
		if err := g.Describe(w, tc.input, tc.edges); err == nil {
			t.Fatalf("accepted invalid discovery: %+v", tc)
		}
		if !reflect.DeepEqual(before, g.Snapshot()) {
			t.Fatal("invalid operation partially mutated graph")
		}
	}
	must(t, g.Describe(w, testInput, []Dependency{{"asset", Required}}))
	if err := g.Add("extra"); !errors.Is(err, ErrLimit) {
		t.Fatalf("node limit = %v", err)
	}
	if _, err := New("bad-context", Limits{}); err == nil {
		t.Fatal("accepted unscoped graph")
	}
}

func TestSnapshotIsDetachedDeterministicAndContainsNoClaims(t *testing.T) {
	g := newGraph(t, Limits{})
	must(t, g.Add("parent"))
	must(t, g.Describe(claim(t, g, "parent", Discover), testInput, []Dependency{{"leaf", Required}}))
	first, err := json.Marshal(g.Snapshot())
	must(t, err)
	copy := g.Snapshot()
	copy.Nodes[0].ID = "corrupt"
	copy.Nodes[len(copy.Nodes)-1].Dependencies[0].ID = "corrupt"
	copy.Pending[0].ID = "corrupt"
	second, err := json.Marshal(g.Snapshot())
	must(t, err)
	if string(first) != string(second) || strings.Contains(string(first), "token") || strings.Contains(string(first), "body") {
		t.Fatalf("snapshot mutated original or exported runtime authority: %s", second)
	}
	if g.Snapshot().Version != FormatVersion || g.Snapshot().Context != testContext {
		t.Fatal("missing version/context scope")
	}
}

func TestInvalidationQueuesBehindUnrelatedWork(t *testing.T) {
	g := newGraph(t, Limits{})
	must(t, g.Add("changed"))
	must(t, g.Add("other"))
	must(t, g.Invalidate("changed"))
	claim(t, g, "other", Discover)
	w := claim(t, g, "changed", Discover)
	must(t, g.Describe(w, testInput, nil))
	must(t, g.Finish(claim(t, g, "changed", Prepare), testOutput))
	if _, ok := g.Claim(); ok {
		t.Fatal("old queue occurrence scheduled a duplicate")
	}
}

func TestManyIndependentRootsStayIncremental(t *testing.T) {
	g := newGraph(t, Limits{Nodes: 1000, Edges: 1000})
	// Starting one root does not require knowing the other 999.
	must(t, g.Add("first"))
	must(t, g.Describe(claim(t, g, "first", Discover), testInput, nil))
	must(t, g.Finish(claim(t, g, "first", Prepare), testOutput))
	for i := 0; i < 999; i++ {
		must(t, g.Add(fmt.Sprintf("later-%04d", i)))
	}
	count := 0
	for {
		w, ok := g.Claim()
		if !ok {
			break
		}
		count++
		if w.Stage == Discover {
			must(t, g.Describe(w, testInput, nil))
		} else {
			must(t, g.Finish(w, testOutput))
		}
	}
	if count != 999*2 || record(t, g, "first").State != Complete {
		t.Fatalf("prefix replay or missing work: %d", count)
	}
}

func TestPreparedBodyLearnsLazyReferencesWithoutBlockingOrReplaying(t *testing.T) {
	g := newGraph(t, Limits{Nodes: 4, Edges: 4})
	must(t, g.Add("parent"))
	must(t, g.Describe(claim(t, g, "parent", Discover), testInput, nil))
	w := claim(t, g, "parent", Prepare)
	if err := g.LearnLazy(w, []string{"child", "\x00bad"}); err == nil {
		t.Fatal("accepted invalid late dependency")
	}
	if len(g.Snapshot().Nodes) != 1 {
		t.Fatal("partial mutation after invalid dependency")
	}
	must(t, g.LearnLazy(w, []string{"child", "child", "later"}))
	if !g.Prioritize("later") {
		t.Fatal("could not prioritize exact child")
	}
	must(t, g.Finish(w, testOutput))
	if g.Prioritize("parent") {
		t.Fatal("priority revived completed body")
	}
	claim(t, g, "later", Discover)
	claim(t, g, "child", Discover)
	if record(t, g, "parent").State != Complete {
		t.Fatal("lazy children blocked parent")
	}
}
