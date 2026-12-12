package diagram

import (
	"fmt"
	"regexp"
	"strings"
)

var storyURN = regexp.MustCompile(`^urn:change-saga:[A-Za-z0-9][A-Za-z0-9._-]{0,127}:story:[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func ValidStoryURN(value string) bool { return storyURN.MatchString(value) }

// LinkedStories returns unique direct story links in authored order, including
// the stories named by criterion links and record. Links are never inherited.
func LinkedStories(e Element) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(s string) {
		if ValidStoryURN(s) && !seen[s] {
			out = append(out, s)
			seen[s] = true
		}
	}
	for _, s := range e.Stories {
		add(s)
	}
	for _, link := range e.CriterionLinks {
		parts := strings.Split(link.Criterion, ":")
		if len(parts) >= 5 {
			add(strings.Join(parts[:5], ":"))
		}
	}
	add(e.Record)
	return out
}

// SemanticMetadata is a reading projection, never written back to authored data.
type SemanticMetadata struct {
	Intent  string   `json:"intent"`
	Stories []string `json:"stories"`
}

// Filter ORs within each selection and ANDs the two dimensions. Empty means any.
type Filter struct{ Stories, Intents []string }

func (f Filter) Validate() error {
	for _, s := range f.Stories {
		if !ValidStoryURN(s) {
			return fmt.Errorf("--story requires a story URN: %q", s)
		}
	}
	for _, i := range f.Intents {
		if i != "proposed" && i != "implemented" && i != "unspecified" {
			return fmt.Errorf("--intent must be proposed, implemented or unspecified")
		}
	}
	return nil
}
func (f Filter) Active() bool { return len(f.Stories)+len(f.Intents) > 0 }
func (f Filter) Matches(m SemanticMetadata) bool {
	intent := len(f.Intents) == 0
	for _, i := range f.Intents {
		if i == m.Intent {
			intent = true
		}
	}
	story := len(f.Stories) == 0
	for _, s := range f.Stories {
		for _, linked := range m.Stories {
			if s == linked {
				story = true
			}
		}
	}
	return intent && story
}

// DocumentMetadata resolves intent through explicit parent chains, independent
// of element order. Validation owns cycle errors; this walk is also safe on drafts.
func DocumentMetadata(d Document) map[string]SemanticMetadata {
	elements := map[string]Element{}
	for _, e := range d.Elements {
		elements[e.ID] = e
	}
	out := map[string]SemanticMetadata{}
	for _, e := range d.Elements {
		intent := e.Intent
		parent := e.Parent
		seen := map[string]bool{e.ID: true}
		for intent == "" && parent != "" && !seen[parent] {
			seen[parent] = true
			p := elements[parent]
			intent = p.Intent
			parent = p.Parent
		}
		if intent == "" {
			intent = "unspecified"
		}
		out[e.ID] = SemanticMetadata{intent, LinkedStories(e)}
	}
	return out
}
func documentMatches(d Document, metadata map[string]SemanticMetadata, f Filter) map[string]bool {
	out := map[string]bool{}
	for _, e := range d.Elements {
		out[e.ID] = !e.Decorative && f.Matches(metadata[e.ID])
	}
	if f.Active() {
		for _, e := range d.Elements {
			if e.Kind == "edge" || e.Kind == "connection" {
				out[e.ID] = out[e.ID] && out[e.From] && out[e.To]
			}
		}
	}
	return out
}

// SemanticMetadata resolves across imported frames as well as local groups.
func (c *Composition) SemanticMetadata() map[string]SemanticMetadata {
	out := map[string]SemanticMetadata{}
	for _, inst := range c.instances {
		if inst.Element.Decorative {
			continue
		}
		intent := inst.Element.Intent
		parent := inst.Parent
		seen := map[string]bool{inst.Path: true}
		for intent == "" && parent != "" && !seen[parent] {
			seen[parent] = true
			index, ok := c.index[parent]
			if !ok {
				break
			}
			p := c.instances[index]
			intent = p.Element.Intent
			parent = p.Parent
		}
		if intent == "" {
			intent = "unspecified"
		}
		out[inst.Path] = SemanticMetadata{intent, LinkedStories(inst.Element)}
	}
	return out
}

// DescribeFiltered keeps the same focus and context semantics, narrowing each
// list without removing ancestors from the underlying resolved composition.
func (c *Composition) DescribeFiltered(focus string, f Filter) (CompositionDescription, error) {
	out, err := c.Describe(focus)
	if err != nil {
		return out, err
	}
	metadata := c.SemanticMetadata()
	matches := map[string]bool{}
	for _, i := range c.instances {
		matches[i.Path] = !i.Element.Decorative && f.Matches(metadata[i.Path])
	}
	if f.Active() {
		for _, i := range c.instances {
			if i.Element.Kind == "edge" || i.Element.Kind == "connection" {
				matches[i.Path] = matches[i.Path] && matches[i.From] && matches[i.To]
			}
		}
	}
	keep := func(list []Instance) []Instance {
		result := []Instance{}
		for _, i := range list {
			if matches[i.Path] {
				result = append(result, i)
			}
		}
		return result
	}
	out.Elements = keep(out.Elements)
	out.Connections = keep(out.Connections)
	out.Context = keep(out.Context)
	return out, nil
}
