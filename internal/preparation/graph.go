// Package preparation retains incrementally discovered work without owning a
// renderer, source handle, body cache or publication destination. One worker owns
// a Graph. Consumers must establish current input ownership before Describe and
// verify completed bytes before Finish; graph metadata grants no such authority.
package preparation

import (
	"container/list"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

const FormatVersion = 2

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
	Recheck  Stage = "recheck"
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
	Priority     bool                       `json:"priority,omitempty"`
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
	ErrLimit   = errors.New("preparation graph limit exceeded")
	ErrCycle   = errors.New("mandatory preparation dependency cycle")
	ErrClaim   = errors.New("stale or invalid preparation claim")
	ErrChanged = errors.New("saved preparation inputs or dependencies changed")
)

type node struct {
	Record
	parents   map[string]bool // reverse mandatory edges only
	token     uint64
	queued    bool
	queueAt   *list.Element
	unchecked bool // restored knowledge has no current input/cache authority
	remaining int  // incomplete mandatory children; derived, never checkpointed
}

type Graph struct {
	context fragmentcache.ContextKey
	limits  Limits
	nodes   map[string]*node
	queue   list.List
	edges   int
	serial  uint64
}

func New(context fragmentcache.ContextKey, limits Limits) (*Graph, error) {
	if err := context.Validate(); err != nil {
		return nil, err
	}
	limits, err := normalizedLimits(limits)
	if err != nil {
		return nil, err
	}
	return &Graph{context: context, limits: limits, nodes: map[string]*node{}}, nil
}

func normalizedLimits(limits Limits) (Limits, error) {
	if limits == (Limits{}) {
		limits = Limits{Nodes: 100000, Edges: 1000000}
	}
	if limits.Nodes < 1 || limits.Nodes > 100000 || limits.Edges < 1 || limits.Edges > 1000000 {
		return Limits{}, ErrLimit
	}
	return limits, nil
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
	n.queueAt = g.queue.PushBack(n.ID)
}

func (g *Graph) refresh(n *node) {
	if g.refreshOne(n) {
		g.wakeParents(n)
	}
}

// refreshOne returns true only when a revalidated cached result settles.
func (g *Graph) refreshOne(n *node) bool {
	if n.State == Running || n.State == Complete || n.State == Failed {
		return false
	}
	if n.Described && !n.unchecked {
		if n.remaining > 0 {
			n.State = Waiting
			return false
		}
		if n.Output != "" {
			n.State, n.Priority = Complete, false
			return true
		}
	}
	g.enqueue(n)
	return false
}

func nextStage(n *node) Stage {
	if n.unchecked {
		return Recheck
	}
	if n.Described {
		return Prepare
	}
	return Discover
}

func (g *Graph) Runnable() int { return g.queue.Len() }

func (g *Graph) Claim() (Work, bool) {
	if first := g.queue.Front(); first != nil {
		return g.ClaimID(first.Value.(string))
	}
	return Work{}, false
}

// ClaimID takes already runnable work without scanning or replaying the rest
// of the frontier. A consumer may immediately prepare its just-described page,
// or prioritize foreground demand; waiting/completed nodes cannot be claimed.
func (g *Graph) ClaimID(id string) (Work, bool) {
	n := g.nodes[id]
	if n == nil || !n.queued || n.State != Queued || n.queueAt == nil {
		return Work{}, false
	}
	g.queue.Remove(n.queueAt)
	n.queueAt = nil
	stage := nextStage(n)
	g.serial++
	n.State, n.queued, n.token = Running, false, g.serial
	return Work{ID: id, Stage: stage, token: n.token, owner: g}, true
}

// Node returns detached metadata for one identity, without copying a whole
// snapshot on every unit. It grants no current input or cache authority.
func (g *Graph) Node(id string) (Record, bool) {
	n := g.nodes[id]
	if n == nil {
		return Record{}, false
	}
	r := n.Record
	r.Dependencies = append([]Dependency{}, r.Dependencies...)
	return r, true
}

// Prioritize moves only already runnable work. It neither revives completed
// work nor grants input/cache authority, and never traverses the rest of a Saga.
func (g *Graph) Prioritize(id string) bool {
	n := g.nodes[id]
	if n == nil || n.queueAt == nil || !n.queued {
		return false
	}
	g.queue.MoveToFront(n.queueAt)
	return true
}

// SetPriority retains a bounded consumer scheduling hint for an existing
// identity. It grants no claim, readiness, input identity or queue precedence.
func (g *Graph) SetPriority(id string, priority bool) {
	if n := g.nodes[id]; n != nil {
		n.Priority = priority && n.State != Complete
	}
}

// Priority reports scheduling metadata only, without copying dependency edges.
func (g *Graph) Priority(id string) bool {
	n := g.nodes[id]
	return n != nil && n.Priority
}

// LearnLazy retains references discovered from a verified prepared body. They
// do not become mandatory render dependencies or delay this body's completion.
func (g *Graph) LearnLazy(w Work, ids []string) error {
	n, err := g.claimed(w, Prepare)
	if err != nil {
		return err
	}
	deps := append([]Dependency{}, n.Dependencies...)
	for _, id := range ids {
		deps = append(deps, Dependency{ID: id, Kind: Lazy})
	}
	edges, err := normalizedDependencies(deps, g.limits.Edges)
	if err != nil {
		return err
	}
	missing := 0
	for _, d := range edges {
		if g.nodes[d.ID] == nil {
			missing++
		}
	}
	if len(g.nodes)+missing > g.limits.Nodes || g.edges-len(n.Dependencies)+len(edges) > g.limits.Edges {
		return ErrLimit
	}
	g.edges += len(edges) - len(n.Dependencies)
	n.Dependencies = edges
	for _, d := range edges {
		_ = g.Add(d.ID)
	}
	return nil
}

func (g *Graph) claimed(w Work, stage Stage) (*node, error) {
	n := g.nodes[w.ID]
	if w.owner != g || n == nil || n.State != Running || w.token == 0 || n.token != w.token || w.Stage != stage || nextStage(n) != stage {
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
	edges, err := normalizedDependencies(dependencies, g.limits.Edges)
	if err != nil {
		return err
	}
	missing := 0
	for _, edge := range edges {
		if g.nodes[edge.ID] == nil {
			missing++
		}
		if edge.Kind == Required && g.reaches(edge.ID, w.ID) {
			return fmt.Errorf("%w: %s -> %s", ErrCycle, w.ID, edge.ID)
		}
	}
	if len(g.nodes)+missing > g.limits.Nodes || g.edges-len(n.Dependencies)+len(edges) > g.limits.Edges {
		return ErrLimit
	}
	for _, old := range n.Dependencies {
		if old.Kind == Required {
			delete(g.nodes[old.ID].parents, n.ID)
		}
	}
	g.edges += len(edges) - len(n.Dependencies)
	n.Input, n.Dependencies, n.Described, n.State, n.token = input, edges, true, Waiting, 0
	n.remaining = 0
	for _, edge := range edges {
		// All additions have been validated and bounded before any mutation.
		_ = g.Add(edge.ID)
		if edge.Kind == Required {
			g.nodes[edge.ID].parents[n.ID] = true
			if g.nodes[edge.ID].State != Complete {
				n.remaining++
			}
		}
	}
	g.refresh(n)
	return nil
}

func normalizedDependencies(dependencies []Dependency, limit int) ([]Dependency, error) {
	if len(dependencies) > limit {
		return nil, ErrLimit
	}
	// A mandatory reference dominates a duplicate lazy reference.
	unique := map[string]EdgeKind{}
	for _, edge := range dependencies {
		if !validID(edge.ID) || edge.Kind != Required && edge.Kind != Lazy {
			return nil, fmt.Errorf("invalid preparation dependency")
		}
		if unique[edge.ID] != Required {
			unique[edge.ID] = edge.Kind
		}
	}
	edges := make([]Dependency, 0, len(unique))
	for id, kind := range unique {
		edges = append(edges, Dependency{ID: id, Kind: kind})
	}
	sort.Slice(edges, func(i, j int) bool { return edges[i].ID < edges[j].ID })
	return edges, nil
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
	n.Output, n.State, n.token, n.Priority = output, Complete, 0, false
	g.wakeParents(n)
	return nil
}

// Walk completions iteratively: a restored chain may be arbitrarily deep within
// graph limits, and each parent must still await its own recheck and children.
func (g *Graph) wakeParents(n *node) {
	queue := []*node{n}
	for len(queue) > 0 {
		child := queue[0]
		queue[0] = nil
		queue = queue[1:]
		parents := make([]string, 0, len(child.parents))
		for parent := range child.parents {
			parents = append(parents, parent)
		}
		sort.Strings(parents)
		for _, id := range parents {
			parent := g.nodes[id]
			parent.remaining--
			if g.refreshOne(parent) {
				queue = append(queue, parent)
			}
		}
	}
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
	// Remove only affected entries; unrelated queued work is never scanned.
	for _, affected := range ids {
		n := g.nodes[affected]
		if n.queueAt != nil {
			g.queue.Remove(n.queueAt)
			n.queueAt = nil
		}
	}
	for _, affected := range ids {
		n := g.nodes[affected]
		for _, edge := range n.Dependencies {
			if edge.Kind == Required {
				delete(g.nodes[edge.ID].parents, affected)
			}
		}
		g.edges -= len(n.Dependencies)
		n.Record = Record{ID: affected, Dependencies: []Dependency{}, State: Waiting}
		n.token, n.queued, n.unchecked = 0, false, false
		n.remaining = 0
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
	for at := g.queue.Front(); at != nil; at = at.Next() {
		id := at.Value.(string)
		n := g.nodes[id]
		if !n.queued || seen[id] || n.State != Queued {
			continue
		}
		seen[id] = true
		s.Pending = append(s.Pending, Pending{ID: id, Stage: nextStage(n)})
	}
	return s
}
