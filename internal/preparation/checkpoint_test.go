package preparation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func checkpointCache(t *testing.T) (*fragmentcache.Store, fragmentcache.CacheOwner, string) {
	t.Helper()
	owner := fragmentcache.CacheOwner{SagaRoot: filepath.Join(t.TempDir(), "project.saga")}
	must(t, os.Mkdir(owner.SagaRoot, 0o700))
	base := t.TempDir()
	c, err := fragmentcache.Open(base, owner)
	must(t, err)
	return c, owner, base
}

func checkpoints(t *testing.T, cache *fragmentcache.Store, limits Limits) *Checkpoints {
	t.Helper()
	c, err := NewCheckpoints(cache, limits)
	must(t, err)
	return c
}

func completedParent(t *testing.T) *Graph {
	t.Helper()
	g := newGraph(t, Limits{})
	must(t, g.Add("parent"))
	must(t, g.Describe(claim(t, g, "parent", Discover), testInput, []Dependency{{"font", Required}}))
	must(t, g.Describe(claim(t, g, "font", Discover), testInput, nil))
	must(t, g.Finish(claim(t, g, "font", Prepare), testOutput))
	must(t, g.Finish(claim(t, g, "parent", Prepare), testOutput))
	return g
}

func TestCheckpointRestartRetainsFrontierAndRevokesActiveClaims(t *testing.T) {
	cache, owner, base := checkpointCache(t)
	c := checkpoints(t, cache, Limits{})
	g := completedParent(t)
	must(t, g.Add("active"))
	old := claim(t, g, "active", Discover)
	must(t, g.Add("queued"))
	must(t, c.Save(context.Background(), g))
	reopened, err := fragmentcache.Open(base, owner)
	must(t, err)
	resumed, hit, err := checkpoints(t, reopened, Limits{}).Load(context.Background(), testContext)
	must(t, err)
	if !hit {
		t.Fatal("normal original-owner checkpoint did not reopen")
	}
	if record(t, resumed, "parent").State == Complete || record(t, resumed, "font").State == Complete {
		t.Fatal("saved completion bypassed current validation")
	}
	if err := resumed.Describe(old, testInput, nil); !errors.Is(err, ErrClaim) {
		t.Fatalf("old process claim survived: %v", err)
	}
	must(t, resumed.Describe(claim(t, resumed, "queued", Discover), testInput, nil))
	must(t, resumed.Describe(claim(t, resumed, "active", Discover), testInput, nil))
	font := claim(t, resumed, "font", Recheck)
	parent := claim(t, resumed, "parent", Recheck)
	saved, err := resumed.Saved(parent)
	must(t, err)
	saved.Dependencies[0].ID = "mutated detached copy"
	if err := resumed.Describe(parent, testInput, nil); !errors.Is(err, ErrClaim) {
		t.Fatal("recheck was treated as authority to rediscover/prepare")
	}
	must(t, resumed.Confirm(parent, testInput, []Dependency{{"font", Required}}, testOutput))
	if record(t, resumed, "parent").State != Waiting {
		t.Fatal("cached parent completed before its mandatory child rechecked")
	}
	must(t, resumed.Confirm(font, testInput, nil, testOutput))
	if record(t, resumed, "parent").State != Complete {
		t.Fatal("verified prerequisite did not settle cached parent")
	}
	must(t, resumed.Finish(claim(t, resumed, "queued", Prepare), testOutput))
	must(t, resumed.Finish(claim(t, resumed, "active", Prepare), testOutput))
	if _, ok := resumed.Claim(); ok {
		t.Fatal("replayed completed discovery or rendering")
	}
}

func TestRecheckMismatchIsAtomicAndInvalidatesOnlyMandatoryAncestors(t *testing.T) {
	for _, change := range []string{"input", "dependencies", "output"} {
		t.Run(change, func(t *testing.T) {
			g := completedParent(t)
			must(t, g.Add("lazy-referrer"))
			must(t, g.Describe(claim(t, g, "lazy-referrer", Discover), testInput, []Dependency{{"font", Lazy}}))
			must(t, g.Finish(claim(t, g, "lazy-referrer", Prepare), testOutput))
			r, err := Restore(g.Snapshot(), testContext, Limits{})
			must(t, err)
			w := claim(t, r, "font", Recheck)
			input, output := testInput, testOutput
			var deps []Dependency
			switch change {
			case "input":
				input = fragmentcache.InputKey("input:v1:sha256:" + strings.Repeat("d", 64))
			case "dependencies":
				deps = []Dependency{{"lazy-referrer", Lazy}}
			case "output":
				output = fragmentcache.DigestOutput([]byte("other"))
			}
			before := r.Snapshot()
			if err := r.Confirm(w, input, deps, output); !errors.Is(err, ErrChanged) {
				t.Fatalf("accepted changed %s: %v", change, err)
			}
			if !reflect.DeepEqual(before, r.Snapshot()) {
				t.Fatal("failed recheck partially changed graph")
			}
			must(t, r.Invalidate("font"))
			if record(t, r, "font").Described || record(t, r, "parent").Described || !record(t, r, "lazy-referrer").Described {
				t.Fatal("incorrect invalidation closure")
			}
		})
	}
}

func cachedFixture(t *testing.T, cache *fragmentcache.Store, key fragmentcache.ContextKey, text string) fragmentcache.Descriptor {
	t.Helper()
	body := []byte(text)
	inputs := fragmentcache.CapturedInputs{
		Version: 1, Surface: fragmentcache.Surface{Target: "urn:change-saga:test:fragment:body", Representation: "narrative-html", Version: 1},
		Renderer: fragmentcache.Renderer{ID: "native-test", FormatVersion: 1}, Values: []fragmentcache.InputValue{{Name: "body", Value: body}},
	}
	input, err := inputs.Fingerprint()
	must(t, err)
	d := fragmentcache.Descriptor{Version: 1, Input: input, Surface: inputs.Surface, Renderer: inputs.Renderer, ContentType: "text/html", Output: fragmentcache.DigestOutput(body), Dependencies: []fragmentcache.OutputDigest{}}
	must(t, cache.Publish(key, d, body))
	return d
}

func TestCheckpointDoesNotRetainPrunedOutputOrAuthorizeCacheHit(t *testing.T) {
	cache, _, _ := checkpointCache(t)
	oldContext := fragmentcache.ContextKey("context:v1:sha256:" + strings.Repeat("1", 64))
	newContext := fragmentcache.ContextKey("context:v1:sha256:" + strings.Repeat("2", 64))
	d := cachedFixture(t, cache, oldContext, "old prepared bytes")
	g := newGraph(t, Limits{})
	must(t, g.Add("body"))
	must(t, g.Describe(claim(t, g, "body", Discover), d.Input, nil))
	must(t, g.Finish(claim(t, g, "body", Prepare), d.Output))
	c := checkpoints(t, cache, Limits{})
	must(t, c.Save(context.Background(), g))
	cachedFixture(t, cache, newContext, "independent newer bytes")
	// Protect discovery in the current context, which has no installed entry.
	// Its reference to the old output must not become a collector root.
	must(t, cache.PruneContext(context.Background(), []fragmentcache.ContextKey{testContext}, 1))
	if _, hit := cache.Lookup(d.Input, d.Surface, d.Renderer); hit {
		t.Fatal("untrusted checkpoint retained an otherwise unreachable artifact")
	}
	r, hit, err := c.Load(context.Background(), testContext)
	must(t, err)
	if !hit {
		t.Fatal("protected discovery before first entry was pruned")
	}
	w := claim(t, r, "body", Recheck)
	// This is a real normal-store miss. Only the existing native producer may
	// fill it; the graph cannot convert a remembered digest into owned bytes.
	must(t, r.Confirm(w, d.Input, nil, ""))
	if record(t, r, "body").State != Queued {
		t.Fatal("evicted body stayed complete")
	}
	must(t, r.Finish(claim(t, r, "body", Prepare), d.Output))
}

func encodedCheckpoint(t *testing.T, s Snapshot) []byte {
	t.Helper()
	data, err := json.Marshal(s)
	must(t, err)
	result, err := json.Marshal(checkpoint{Version: FormatVersion, Checksum: fragmentcache.DigestOutput(data), Graph: data})
	must(t, err)
	return result
}

func TestCheckpointLoadSafelyMissesCorruptionVersionsAndWrongContext(t *testing.T) {
	cache, _, _ := checkpointCache(t)
	c := checkpoints(t, cache, Limits{})
	base := completedParent(t).Snapshot()
	for _, name := range []string{"missing", "truncated", "checksum", "version", "graph version", "context", "unknown field", "duplicate field", "trailing", "invalid graph"} {
		t.Run(name, func(t *testing.T) {
			data := encodedCheckpoint(t, base)
			s := base
			s.Nodes = append([]Record(nil), base.Nodes...)
			switch name {
			case "missing":
			case "truncated":
				data = data[:len(data)/2]
			case "checksum":
				data = []byte(strings.Replace(string(data), "parent", "pArent", 1))
			case "version":
				data = []byte(strings.Replace(string(data), `"version":2`, `"version":99`, 1))
			case "graph version":
				s.Version = 99
				data = encodedCheckpoint(t, s)
			case "context":
				s.Context = fragmentcache.ContextKey("context:v1:sha256:" + strings.Repeat("e", 64))
				data = encodedCheckpoint(t, s)
			case "unknown field":
				data = append([]byte(`{"unknown":true,`), data[1:]...)
			case "duplicate field":
				data = append([]byte(`{"version":99,`), data[1:]...)
			case "trailing":
				data = append(data, []byte(" {}")...)
			case "invalid graph":
				s.Nodes[0].Input = "invalid"
				data = encodedCheckpoint(t, s)
			}
			if name != "missing" {
				must(t, cache.WritePreparationCheckpoint(context.Background(), testContext, data))
			}
			if _, hit, err := c.Load(context.Background(), testContext); hit || err != nil {
				t.Fatalf("unsafe hit/error for %s: %v %v", name, hit, err)
			}
		})
	}
}

func TestRestoreValidatesGraphStructureBeforeAnyWork(t *testing.T) {
	base := completedParent(t).Snapshot()
	mutations := map[string]func(*Snapshot){
		"duplicate node": func(s *Snapshot) { s.Nodes = append(s.Nodes, s.Nodes[0]) },
		"unknown state":  func(s *Snapshot) { s.Nodes[0].State = "published" },
		"missing child":  func(s *Snapshot) { s.Nodes[1].Dependencies[0].ID = "absent" },
		"duplicate edge": func(s *Snapshot) {
			s.Nodes[1].Dependencies = append(s.Nodes[1].Dependencies, s.Nodes[1].Dependencies[0])
		},
		"mandatory cycle":         func(s *Snapshot) { s.Nodes[0].Dependencies = []Dependency{{"parent", Required}} },
		"incomplete prerequisite": func(s *Snapshot) { s.Nodes[0].State = Running; s.Nodes[0].Output = "" },
		"false completion":        func(s *Snapshot) { s.Nodes[0].Output = "" },
		"undescribed inputs":      func(s *Snapshot) { s.Nodes[0].Described = false },
		"forged reason":           func(s *Snapshot) { s.Nodes[0].Reason = "failed but complete" },
		"forged queue":            func(s *Snapshot) { s.Pending = []Pending{{"font", Prepare}} },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			raw, err := json.Marshal(base)
			must(t, err)
			var s Snapshot
			must(t, json.Unmarshal(raw, &s))
			mutate(&s)
			if _, err := Restore(s, testContext, Limits{}); err == nil {
				t.Fatal("malformed checkpoint accepted")
			}
		})
	}
	if _, err := Restore(base, testContext, Limits{Nodes: 1, Edges: 1}); !errors.Is(err, ErrLimit) {
		t.Fatal("node budget bypassed")
	}
	base.Nodes[0].Dependencies = []Dependency{{"parent", Lazy}}
	if _, err := Restore(base, testContext, Limits{Nodes: 2, Edges: 1}); !errors.Is(err, ErrLimit) {
		t.Fatal("edge budget bypassed")
	}
}

func TestRestoreDeepCachedChainChecksOnceThenSettlesWithoutRecursion(t *testing.T) {
	const count = 5000
	s := Snapshot{Version: FormatVersion, Context: testContext, Pending: []Pending{}}
	for i := 0; i < count; i++ {
		r := Record{ID: fmt.Sprintf("node-%05d", i), Input: testInput, Output: testOutput, Described: true, State: Complete}
		if i+1 < count {
			r.Dependencies = []Dependency{{fmt.Sprintf("node-%05d", i+1), Required}}
		}
		s.Nodes = append(s.Nodes, r)
	}
	g, err := Restore(s, testContext, Limits{})
	must(t, err)
	for i := 0; i < count; i++ {
		w := claim(t, g, fmt.Sprintf("node-%05d", i), Recheck)
		r, err := g.Saved(w)
		must(t, err)
		must(t, g.Confirm(w, testInput, r.Dependencies, testOutput))
	}
	for _, r := range g.Snapshot().Nodes {
		if r.State != Complete {
			t.Fatalf("did not settle verified chain: %s", r.ID)
		}
	}
	if _, ok := g.Claim(); ok {
		t.Fatal("cached chain replayed discovery/render work")
	}
}

func TestResavingPartlyRecheckedGraphRequiresChecksAgainAfterRestart(t *testing.T) {
	cache, _, _ := checkpointCache(t)
	c := checkpoints(t, cache, Limits{})
	g := completedParent(t)
	must(t, c.Save(context.Background(), g))
	r, hit, err := c.Load(context.Background(), testContext)
	must(t, err)
	if !hit {
		t.Fatal("miss")
	}
	font := claim(t, r, "font", Recheck)
	parent := claim(t, r, "parent", Recheck)
	must(t, r.Confirm(parent, testInput, []Dependency{{"font", Required}}, testOutput))
	// font check is in flight, parent has verified local bytes but is blocked.
	must(t, c.Save(context.Background(), r))
	resumed, hit, err := c.Load(context.Background(), testContext)
	must(t, err)
	if !hit {
		t.Fatal("partially checked checkpoint could not resume")
	}
	if err := resumed.Confirm(font, testInput, nil, testOutput); !errors.Is(err, ErrClaim) {
		t.Fatal("old check survived restart")
	}
	for _, id := range []string{"font", "parent"} {
		w := claim(t, resumed, id, Recheck)
		saved, err := resumed.Saved(w)
		must(t, err)
		must(t, resumed.Confirm(w, testInput, saved.Dependencies, testOutput))
	}
	if record(t, resumed, "parent").State != Complete {
		t.Fatal("did not finish")
	}
}

func TestCheckpointCurrentNormalStoreHitAvoidsDiscoveryAndPreparation(t *testing.T) {
	cache, _, _ := checkpointCache(t)
	d := cachedFixture(t, cache, testContext, "native prepared body")
	g := newGraph(t, Limits{})
	must(t, g.Add("body"))
	must(t, g.Describe(claim(t, g, "body", Discover), d.Input, nil))
	must(t, g.Finish(claim(t, g, "body", Prepare), d.Output))
	c := checkpoints(t, cache, Limits{})
	must(t, c.Save(context.Background(), g))
	r, hit, err := c.Load(context.Background(), testContext)
	must(t, err)
	if !hit {
		t.Fatal("miss")
	}
	w := claim(t, r, "body", Recheck)
	// Fresh expected descriptor/input comes from the current owner. Looking up
	// the saved digest alone would not be an authorized cache read.
	f, hit := cache.Lookup(d.Input, d.Surface, d.Renderer)
	if !hit || string(f.Body) != "native prepared body" {
		t.Fatal("normal store did not verify bytes")
	}
	must(t, r.Confirm(w, d.Input, nil, f.Descriptor.Output))
	if record(t, r, "body").State != Complete {
		t.Fatal("verified hit was not reused")
	}
	if _, ok := r.Claim(); ok {
		t.Fatal("hit repeated discovery or preparation")
	}
}

func TestRestoreFailuresNeedExplicitRetryAndLazyCyclesDoNotBlock(t *testing.T) {
	g := newGraph(t, Limits{})
	must(t, g.Add("a"))
	must(t, g.Describe(claim(t, g, "a", Discover), testInput, []Dependency{{"b", Lazy}}))
	must(t, g.Describe(claim(t, g, "b", Discover), testInput, []Dependency{{"a", Lazy}}))
	must(t, g.Finish(claim(t, g, "a", Prepare), testOutput))
	must(t, g.Fail(claim(t, g, "b", Prepare), "native prerequisite unavailable"))
	r, err := Restore(g.Snapshot(), testContext, Limits{})
	must(t, err)
	must(t, r.Confirm(claim(t, r, "a", Recheck), testInput, []Dependency{{"b", Lazy}}, testOutput))
	if _, ok := r.Claim(); ok {
		t.Fatal("failure became an automatic hot retry")
	}
	must(t, r.Retry("b"))
	w := claim(t, r, "b", Recheck)
	must(t, r.Confirm(w, testInput, []Dependency{{"a", Lazy}}, ""))
	must(t, r.Finish(claim(t, r, "b", Prepare), testOutput))
}

func TestRestoreWideParentWaitsForLastRequiredChild(t *testing.T) {
	const count = 5000
	s := Snapshot{Version: FormatVersion, Context: testContext, Pending: []Pending{}}
	parent := Record{ID: "a-parent", Input: testInput, Output: testOutput, Described: true, State: Complete}
	for i := 0; i < count; i++ {
		id := fmt.Sprintf("child-%05d", i)
		parent.Dependencies = append(parent.Dependencies, Dependency{id, Required})
		s.Nodes = append(s.Nodes, Record{ID: id, Input: testInput, Output: testOutput, Described: true, State: Complete})
	}
	s.Nodes = append(s.Nodes, parent)
	g, err := Restore(s, testContext, Limits{})
	must(t, err)
	must(t, g.Confirm(claim(t, g, parent.ID, Recheck), testInput, parent.Dependencies, testOutput))
	for i := 0; i < count; i++ {
		if g.nodes[parent.ID].State != Waiting {
			t.Fatal("parent ran before the last required child")
		}
		must(t, g.Confirm(claim(t, g, fmt.Sprintf("child-%05d", i), Recheck), testInput, nil, testOutput))
	}
	if record(t, g, parent.ID).State != Complete {
		t.Fatal("last child failed to settle parent")
	}
	if _, ok := g.Claim(); ok {
		t.Fatal("repeated wide-graph preparation")
	}
}

func TestCheckpointRetainsPriorityAsMetadataWithoutReadiness(t *testing.T) {
	g, err := New(testContext, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	must(t, g.Add("pending"))
	must(t, g.Add("ordinary"))
	g.SetPriority("pending", true)
	saved := g.Snapshot()
	resumed, err := Restore(saved, testContext, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	pending, ok := resumed.Node("pending")
	if !ok || !pending.Priority || pending.State == Complete {
		t.Fatal("scheduling hint lost or treated as completion", pending)
	}
	w, ok := resumed.Claim()
	if !ok || w.ID != "pending" || w.Stage != Discover {
		t.Fatal("retained hint authorized a native input", w)
	}
	resumed.SetPriority(w.ID, false)
	must(t, resumed.Describe(w, testInput, nil))
	w, _ = resumed.ClaimID(w.ID)
	resumed.SetPriority(w.ID, true)
	must(t, resumed.Finish(w, testOutput))
	done, _ := resumed.Node(w.ID)
	if done.Priority {
		t.Fatal("completed work retained a scheduling hint")
	}
}

func TestCheckpointCachedRecheckClearsPriorityWhenDependencySettles(t *testing.T) {
	g, err := Restore(completedParent(t).Snapshot(), testContext, Limits{})
	must(t, err)
	g.SetPriority("parent", true)
	parent, ok := g.ClaimID("parent")
	if !ok || parent.Stage != Recheck {
		t.Fatal("missing parent recheck", parent)
	}
	must(t, g.Confirm(parent, testInput, []Dependency{{"font", Required}}, testOutput))
	if !g.Priority("parent") {
		t.Fatal("waiting parent lost pending scheduling metadata")
	}
	must(t, g.Confirm(claim(t, g, "font", Recheck), testInput, nil, testOutput))
	if g.Priority("parent") {
		t.Fatal("verified cached completion retained priority")
	}
	_, err = Restore(g.Snapshot(), testContext, Limits{})
	must(t, err)
}
