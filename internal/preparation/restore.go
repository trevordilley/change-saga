package preparation

import (
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// Restore validates bounded metadata only. It never opens a source, invokes a
// renderer, or declares saved output complete. Described nodes receive a Recheck
// action when claimed; queued order survives and interrupted work follows it.
// Failed nodes retain explicit retry ownership. No callback token is restored.
func Restore(saved Snapshot, expected fragmentcache.ContextKey, limits Limits) (*Graph, error) {
	g, err := validatedGraph(saved, expected, limits)
	if err != nil {
		return nil, err
	}
	for _, r := range saved.Nodes {
		n := g.nodes[r.ID]
		n.unchecked = r.Described
		if n.State != Failed {
			n.State = Waiting
		}
	}
	for _, p := range saved.Pending {
		g.enqueue(g.nodes[p.ID])
	}
	// Stable identity ordering for work that was active/blocked/completed. It
	// must not leap ahead of the already recorded unfinished FIFO frontier.
	ids := make([]string, 0, len(g.nodes))
	for id := range g.nodes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		g.enqueue(g.nodes[id])
	}
	return g, nil
}

// Saved returns a detached, untrusted candidate for this recheck claim. The
// caller must obtain current expected inputs/dependencies from their native
// owner and verify bytes through the normal cache before Confirm.
func (g *Graph) Saved(w Work) (Record, error) {
	n, err := g.claimed(w, Recheck)
	if err != nil {
		return Record{}, err
	}
	r := n.Record
	r.Dependencies = append([]Dependency{}, r.Dependencies...)
	return r, nil
}

// Confirm accepts a current owner's independently checked description. output
// is empty on a verified cache miss; otherwise it must identify bytes verified
// against that current input by the normal store. A mismatch changes nothing:
// the owner should Invalidate this ID (including mandatory ancestors), then
// rediscover it. A cached parent still awaits all mandatory children's checks.
func (g *Graph) Confirm(w Work, input fragmentcache.InputKey, dependencies []Dependency, output fragmentcache.OutputDigest) error {
	n, err := g.claimed(w, Recheck)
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
	if input != n.Input || !slices.Equal(edges, n.Dependencies) {
		return ErrChanged
	}
	if output != "" {
		if err := output.Validate(); err != nil {
			return err
		}
		if n.Output != "" && n.Output != output {
			return ErrChanged
		}
	}
	n.unchecked, n.token, n.State, n.Output = false, 0, Waiting, output
	g.refresh(n)
	return nil
}

// Build reverse edges and check mandatory cycles without recursively traversing
// every prefix. The cycle check visits each node and mandatory edge once.
func validatedGraph(s Snapshot, expected fragmentcache.ContextKey, limits Limits) (*Graph, error) {
	g, err := New(expected, limits)
	if err != nil {
		return nil, err
	}
	bad := func() (*Graph, error) { return nil, fmt.Errorf("invalid preparation checkpoint") }
	if s.Version != FormatVersion || s.Context != expected {
		return bad()
	}
	if len(s.Nodes) > g.limits.Nodes || len(s.Pending) > len(s.Nodes) {
		return nil, ErrLimit
	}
	for _, r := range s.Nodes {
		if !validID(r.ID) || g.nodes[r.ID] != nil {
			return bad()
		}
		switch r.State {
		case Queued, Running, Waiting, Complete, Failed:
		default:
			return bad()
		}
		if r.Priority && r.State == Complete {
			return bad()
		}
		if (r.State == Failed) != (r.Reason != "") || len(r.Reason) > 1024 || !utf8.ValidString(r.Reason) {
			return bad()
		}
		if !r.Described {
			if r.Input != "" || r.Output != "" || len(r.Dependencies) != 0 || r.State == Complete || r.State == Waiting {
				return bad()
			}
		} else if r.Input.Validate() != nil || r.Output != "" && r.Output.Validate() != nil || r.State == Complete && r.Output == "" {
			return bad()
		}
		edges, err := normalizedDependencies(r.Dependencies, g.limits.Edges-g.edges)
		if err != nil {
			return nil, err
		}
		if len(edges) != len(r.Dependencies) {
			return bad()
		}
		r.Dependencies = edges // detached, canonical order
		g.edges += len(edges)
		g.nodes[r.ID] = &node{Record: r, parents: map[string]bool{}}
	}
	remaining := make(map[string]int, len(g.nodes))
	for _, n := range g.nodes {
		for _, e := range n.Dependencies {
			child := g.nodes[e.ID]
			if child == nil {
				return bad()
			}
			if e.Kind == Required {
				remaining[n.ID]++
				n.remaining++
				child.parents[n.ID] = true
				if n.State == Complete && child.State != Complete {
					return bad()
				}
			}
		}
	}
	var ready []string
	for id := range g.nodes {
		if remaining[id] == 0 {
			ready = append(ready, id)
		}
	}
	visited := 0
	for len(ready) > 0 {
		id := ready[len(ready)-1]
		ready = ready[:len(ready)-1]
		visited++
		for parent := range g.nodes[id].parents {
			remaining[parent]--
			if remaining[parent] == 0 {
				ready = append(ready, parent)
			}
		}
	}
	if visited != len(g.nodes) {
		return nil, ErrCycle
	}
	queued := map[string]bool{}
	for _, p := range s.Pending {
		n := g.nodes[p.ID]
		if n == nil || queued[p.ID] || n.State != Queued || !n.Described && p.Stage != Discover || n.Described && p.Stage != Prepare && p.Stage != Recheck {
			return bad()
		}
		queued[p.ID] = true
	}
	for id, n := range g.nodes {
		if (n.State == Queued) != queued[id] {
			return bad()
		}
	}
	return g, nil
}
