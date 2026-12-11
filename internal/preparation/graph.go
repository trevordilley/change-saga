// Package preparation retains incrementally discovered work without owning a
// renderer, source handle, body cache or publication destination. One worker owns
// a Graph. Consumers must establish current input ownership before Describe and
// verify completed bytes before Finish; graph metadata grants no such authority.
package preparation

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

const FormatVersion = 1

type EdgeKind string

const (
	Required EdgeKind = "required"
	Lazy     EdgeKind = "lazy"
)

type Dependency struct {
	ID   string   `json:"id"`
	Kind EdgeKind `json:"kind"`
}

type Stage string

const (
	Discover Stage = "discover"
	Prepare  Stage = "prepare"
)

type State string

const (
	Queued   State = "queued"
	Running  State = "running"
	Waiting  State = "waiting"
	Complete State = "complete"
	Failed   State = "failed"
)

// Record is detached, serializable discovery knowledge, not a live producer or
// proof of cache/publication readiness. Persistence/import must revalidate it.
type Record struct {
	ID           string                     `json:"id"`
	Input        fragmentcache.InputKey     `json:"input,omitempty"`
	Output       fragmentcache.OutputDigest `json:"output,omitempty"`
	Dependencies []Dependency               `json:"dependencies"`
	Described    bool                       `json:"described"`
	State        State                      `json:"state"`
	Reason       string                     `json:"reason,omitempty"`
}

type Snapshot struct {
	Version int                      `json:"version"`
	Context fragmentcache.ContextKey `json:"context"`
	Nodes   []Record                 `json:"nodes"`
	Pending []Pending                `json:"pending"`
}

type Pending struct {
	ID    string `json:"id"`
	Stage Stage  `json:"stage"`
}

// Work is a callback claim. Its token is process-local, never shared/checkpointed.
// Invalidation or release revokes it, preventing late completion of stale work.
type Work struct {
	ID    string
	Stage Stage
	token uint64
	owner *Graph
}

type Limits struct{ Nodes, Edges int }

var (
	ErrLimit = errors.New("preparation graph limit exceeded")
	ErrCycle = errors.New("mandatory preparation dependency cycle")
	ErrClaim = errors.New("stale or invalid preparation claim")
)

type node struct {
	Record
	parents map[string]bool // reverse mandatory edges only
	token   uint64
	queued  bool
}

type Graph struct {
	context fragmentcache.ContextKey
	limits  Limits
	nodes   map[string]*node
	queue   []string
	edges   int
	serial  uint64
}

func New(context fragmentcache.ContextKey, limits Limits) (*Graph, error) {
	if err := context.Validate(); err != nil {
		return nil, err
	}
	if limits == (Limits{}) {
		limits = Limits{Nodes: 100000, Edges: 1000000}
	}
	if limits.Nodes < 1 || limits.Nodes > 100000 || limits.Edges < 1 || limits.Edges > 1000000 {
		return nil, ErrLimit
	}
	return &Graph{context: context, limits: limits, nodes: map[string]*node{}}, nil
}

func validID(id string) bool {
	return id != "" && len(id) <= 8192 && utf8.ValidString(id) && strings.TrimSpace(id) == id && !strings.ContainsRune(id, '\x00')
}

// Add queues discovery once. Merely referring to a lazy node never blocks its
// parent; no global inventory or recursive acquisition is needed here.
func (g *Graph) Add(id string) error {
	if !validID(id) {
		return fmt.Errorf("invalid preparation identity")
	}
	if _, found := g.nodes[id]; found {
		return nil
	}
	if len(g.nodes) == g.limits.Nodes {
		return ErrLimit
	}
	n := &node{Record: Record{ID: id, Dependencies: []Dependency{}}, parents: map[string]bool{}}
	g.nodes[id] = n
	g.enqueue(n)
	return nil
}

func (g *Graph) enqueue(n *node) {
	if n.queued || n.State == Running || n.State == Complete || n.State == Failed {
		return
	}
	n.State, n.queued = Queued, true
	g.queue = append(g.queue, n.ID)
}

func (g *Graph) refresh(n *node) {
	if n.State == Running || n.State == Complete || n.State == Failed {
		return
	}
	if n.Described {
		for _, edge := range n.Dependencies {
			if edge.Kind == Required && g.nodes[edge.ID].State != Complete {
				n.State = Waiting
				return
			}
		}
	}
	g.enqueue(n)
}

func (g *Graph) Claim() (Work, bool) {
	for len(g.queue) > 0 {
		id := g.queue[0]
		g.queue[0] = ""
		g.queue = g.queue[1:]
		n := g.nodes[id]
		if !n.queued || n.State != Queued {
			continue
		}
		stage := Discover
		if n.Described {
			stage = Prepare
		}
		g.serial++
		n.State, n.queued, n.token = Running, false, g.serial
		return Work{ID: id, Stage: stage, token: n.token, owner: g}, true
	}
	return Work{}, false
}

func (g *Graph) claimed(w Work, stage Stage) (*node, error) {
	n := g.nodes[w.ID]
	if stage != Discover && stage != Prepare || w.owner != g || n == nil || n.State != Running || w.token == 0 || n.token != w.token || w.Stage != stage || (stage == Discover) == n.Described {
		return nil, ErrClaim
	}
	return n, nil
}

// Describe atomically binds validated inputs and learned edges. It discovers
// children lazily, rejects mandatory cycles, and never invokes their producers.
func (g *Graph) Describe(w Work, input fragmentcache.InputKey, dependencies []Dependency) error {
	n, err := g.claimed(w, Discover)
	if err != nil {
		return err
	}
	if err := input.Validate(); err != nil {
		return err
	}
	if len(dependencies) > g.limits.Edges {
		return ErrLimit
	}
	// Collapse repeated edges. A mandatory reference dominates a lazy reference
	// to the same identity; the child is still discovered only once.
	unique := map[string]EdgeKind{}
	for _, edge := range dependencies {
		if !validID(edge.ID) || edge.Kind != Required && edge.Kind != Lazy {
			return fmt.Errorf("invalid preparation dependency")
		}
		if unique[edge.ID] != Required {
			unique[edge.ID] = edge.Kind
		}
	}
	missing := 0
	edges := make([]Dependency, 0, len(unique))
	for id, kind := range unique {
		if g.nodes[id] == nil {
			missing++
		}
		if kind == Required && g.reaches(id, w.ID) {
			return fmt.Errorf("%w: %s -> %s", ErrCycle, w.ID, id)
		}
		edges = append(edges, Dependency{ID: id, Kind: kind})
	}
	if len(g.nodes)+missing > g.limits.Nodes || g.edges-len(n.Dependencies)+len(edges) > g.limits.Edges {
		return ErrLimit
	}
	sort.Slice(edges, func(i, j int) bool { return edges[i].ID < edges[j].ID })
	for _, old := range n.Dependencies {
		if old.Kind == Required {
			delete(g.nodes[old.ID].parents, n.ID)
		}
	}
	g.edges += len(edges) - len(n.Dependencies)
	n.Input, n.Dependencies, n.Described, n.State, n.token = input, edges, true, Waiting, 0
	for _, edge := range edges {
		// All additions have been validated and bounded before any mutation.
		_ = g.Add(edge.ID)
		if edge.Kind == Required {
			g.nodes[edge.ID].parents[n.ID] = true
		}
	}
	g.refresh(n)
	return nil
}

func (g *Graph) reaches(from, target string) bool {
	seen := map[string]bool{}
	stack := []string{from}
	for len(stack) > 0 {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if id == target {
			return true
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		if n := g.nodes[id]; n != nil {
			for _, edge := range n.Dependencies {
				if edge.Kind == Required {
					stack = append(stack, edge.ID)
				}
			}
		}
	}
	return false
}

// Finish records a verified local result, not S3 acceptance or hosted Ready.
func (g *Graph) Finish(w Work, output fragmentcache.OutputDigest) error {
	n, err := g.claimed(w, Prepare)
	if err != nil {
		return err
	}
	if err := output.Validate(); err != nil {
		return err
	}
	n.Output, n.State, n.token = output, Complete, 0
	parents := make([]string, 0, len(n.parents))
	for parent := range n.parents {
		parents = append(parents, parent)
	}
	sort.Strings(parents)
	for _, parent := range parents {
		g.refresh(g.nodes[parent])
	}
	return nil
}

// Release makes interrupted work runnable again, revoking the old callback.
func (g *Graph) Release(w Work) error {
	n, err := g.claimed(w, w.Stage)
	if err != nil {
		return err
	}
	n.State, n.token = Waiting, 0
	g.refresh(n)
	return nil
}

func (g *Graph) Fail(w Work, reason string) error {
	n, err := g.claimed(w, w.Stage)
	if err != nil {
		return err
	}
	if reason == "" || len(reason) > 1024 || !utf8.ValidString(reason) {
		return fmt.Errorf("invalid bounded preparation failure reason")
	}
	n.State, n.Reason, n.token = Failed, reason, 0
	return nil
}

func (g *Graph) Retry(id string) error {
	n := g.nodes[id]
	if n == nil || n.State != Failed {
		return fmt.Errorf("preparation node is not failed")
	}
	n.State, n.Reason = Waiting, ""
	g.refresh(n)
	return nil
}

// Invalidate discards changed knowledge and its known mandatory dependents.
// Lazy referrers keep their results. All affected active claims are revoked.
func (g *Graph) Invalidate(id string) error {
	if g.nodes[id] == nil {
		return fmt.Errorf("unknown preparation node")
	}
	ids, seen := []string{id}, map[string]bool{id: true}
	for i := 0; i < len(ids); i++ {
		var parents []string
		for parent := range g.nodes[ids[i]].parents {
			if !seen[parent] {
				parents = append(parents, parent)
				seen[parent] = true
			}
		}
		sort.Strings(parents)
		ids = append(ids, parents...)
	}
	// Remove old queued occurrences before appending rediscovery. Otherwise an
	// old identity could claim its new state early and jump ahead of other work.
	queue := g.queue[:0]
	for _, queued := range g.queue {
		if !seen[queued] {
			queue = append(queue, queued)
		}
	}
	clear(g.queue[len(queue):])
	g.queue = queue
	for _, affected := range ids {
		n := g.nodes[affected]
		for _, edge := range n.Dependencies {
			if edge.Kind == Required {
				delete(g.nodes[edge.ID].parents, affected)
			}
		}
		g.edges -= len(n.Dependencies)
		n.Record = Record{ID: affected, Dependencies: []Dependency{}, State: Waiting}
		n.token, n.queued = 0, false
		g.enqueue(n)
	}
	return nil
}

// Snapshot copies metadata only. It is not a restore API: completed records
// need current owner/input/store verification before reuse after restart/import.
func (g *Graph) Snapshot() Snapshot {
	s := Snapshot{Version: FormatVersion, Context: g.context, Nodes: []Record{}, Pending: []Pending{}}
	for _, n := range g.nodes {
		r := n.Record
		r.Dependencies = append([]Dependency{}, r.Dependencies...)
		s.Nodes = append(s.Nodes, r)
	}
	sort.Slice(s.Nodes, func(i, j int) bool { return s.Nodes[i].ID < s.Nodes[j].ID })
	seen := map[string]bool{}
	for _, id := range g.queue {
		n := g.nodes[id]
		if !n.queued || seen[id] || n.State != Queued {
			continue
		}
		seen[id] = true
		stage := Discover
		if n.Described {
			stage = Prepare
		}
		s.Pending = append(s.Pending, Pending{ID: id, Stage: stage})
	}
	return s
}
