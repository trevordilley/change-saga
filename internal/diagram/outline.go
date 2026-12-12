package diagram

import (
	"fmt"
	"io"
	"strings"
)

// An Outline is the compact, hierarchical reading of a board: one entry per
// concept (every representation an expands chain links, across levels), nested
// under the concept that geometrically contains it at the same or a more
// abstract level, with connections listed where both ends meet. It carries
// meaning (labels, notes, descriptions, source pins and links), not drawing.
type Outline struct {
	filter      Filter
	Levels      []AbstractionLevel `json:"levels,omitempty"`
	Level       string             `json:"level,omitempty"`
	Inside      string             `json:"inside,omitempty"`
	LevelCounts map[string]int     `json:"level_counts,omitempty"`
	Concepts    []*OutlineConcept  `json:"concepts"`
	Relations   []OutlineRelation  `json:"relations,omitempty"`
	// Next suggests the reads that go deeper from here.
	Next []string `json:"next,omitempty"`
}

type OutlineConcept struct {
	Intent        string             `json:"intent"`
	Stories       []string           `json:"stories"`
	ID            string             `json:"id"`
	Paths         []string           `json:"paths"`
	Kind          string             `json:"kind"`
	Shape         string             `json:"shape,omitempty"`
	Label         string             `json:"label,omitempty"`
	Levels        []string           `json:"levels,omitempty"`
	Detail        string             `json:"detail,omitempty"`
	Description   string             `json:"description,omitempty"`
	Note          string             `json:"note,omitempty"`
	Summary       string             `json:"summary,omitempty"`
	Fields        string             `json:"fields,omitempty"`
	Source        *SourceReference   `json:"source,omitempty"`
	Documentation *DocumentationLink `json:"documentation,omitempty"`
	Record        string             `json:"record,omitempty"`
	Children      []*OutlineConcept  `json:"children,omitempty"`
	Relations     []OutlineRelation  `json:"relations,omitempty"`
	// MoreInside counts concepts within this one that the current read hides;
	// DeeperLevels are the levels where they (or this concept) appear.
	MoreInside   int      `json:"more_inside,omitempty"`
	DeeperLevels []string `json:"deeper_levels,omitempty"`

	reps   []Instance
	first  int
	area   float64
	parent *OutlineConcept
}

type OutlineRelation struct {
	Intent  string   `json:"intent"`
	Stories []string `json:"stories"`
	ID      string   `json:"id"`
	From    string   `json:"from"`
	To      string   `json:"to"`
	Label   string   `json:"label,omitempty"`
	Note    string   `json:"note,omitempty"`
	Levels  []string `json:"levels,omitempty"`
}

// OutlineOptions narrows the outline. Level keeps what is painted at that root
// level; Inside keeps one concept's subtree (any of its paths may name it).
type OutlineOptions struct {
	Filter Filter
	Level  string
	Inside string
}

// Outline builds the compact reading of the whole composition.
func (c *Composition) Outline(options OutlineOptions) (Outline, error) {
	description, err := c.Describe("")
	if err != nil {
		return Outline{}, err
	}
	if err := options.Filter.Validate(); err != nil {
		return Outline{}, err
	}
	out := Outline{filter: options.Filter, Level: options.Level, Inside: options.Inside, Concepts: []*OutlineConcept{}}
	levelIndex := map[string]int{}
	if a := c.document.Abstraction; a != nil {
		out.Levels = a.Levels
		for i, l := range a.Levels {
			levelIndex[l.ID] = i
		}
	}
	if options.Level != "" {
		if _, ok := levelIndex[options.Level]; !ok {
			return out, fmt.Errorf("unknown level %q; this diagram's levels are %s", options.Level, levelNames(out.Levels))
		}
	}
	all := make([]string, len(out.Levels))
	for i, l := range out.Levels {
		all[i] = l.ID
	}
	membership := func(i Instance) []string {
		if i.Abstraction == nil || len(out.Levels) == 0 {
			return all
		}
		return i.Abstraction.Membership
	}
	first := func(levels []string) int {
		best := len(out.Levels)
		for _, l := range levels {
			if levelIndex[l] < best {
				best = levelIndex[l]
			}
		}
		return best
	}

	// Concepts: follow expands chains so every representation of one thing is
	// one entry.
	byPath := map[string]Instance{}
	for _, i := range description.Elements {
		byPath[i.Path] = i
	}
	rootOf := func(path string) string {
		seen := map[string]bool{}
		for !seen[path] {
			seen[path] = true
			i, ok := byPath[path]
			if !ok || i.Abstraction == nil || i.Abstraction.Expands == "" {
				return path
			}
			path = i.Abstraction.Expands
		}
		return path
	}
	concepts := map[string]*OutlineConcept{}
	conceptOf := map[string]*OutlineConcept{}
	var order []*OutlineConcept
	var relations []Instance
	for _, i := range description.Elements {
		if i.Element.Kind == "edge" || i.Element.Kind == "connection" {
			relations = append(relations, i)
			continue
		}
		root := rootOf(i.Path)
		concept := concepts[root]
		if concept == nil {
			concept = &OutlineConcept{ID: root, first: len(out.Levels) + 1}
			concepts[root] = concept
			order = append(order, concept)
		}
		concept.reps = append(concept.reps, i)
		concept.Paths = append(concept.Paths, i.Path)
		conceptOf[i.Path] = concept
	}
	for _, concept := range order {
		levels := map[string]bool{}
		for _, r := range concept.reps {
			for _, l := range membership(r) {
				levels[l] = true
			}
			if f := first(membership(r)); f < concept.first {
				concept.first = f
			}
			if r.Bounds != nil && r.Bounds.Width*r.Bounds.Height > concept.area {
				concept.area = r.Bounds.Width * r.Bounds.Height
			}
		}
		for _, l := range out.Levels {
			if levels[l.ID] {
				concept.Levels = append(concept.Levels, l.ID)
			}
		}
	}

	// Parents: an explicit group parent wins; otherwise the smallest concept
	// that contains a representation and is at the same or a more abstract level.
	contains := func(outer, inner *Box) bool {
		const slack = 1e-6
		return outer != nil && inner != nil && inner.X >= outer.X-slack && inner.Y >= outer.Y-slack &&
			inner.X+inner.Width <= outer.X+outer.Width+slack && inner.Y+inner.Height <= outer.Y+outer.Height+slack &&
			outer.Width*outer.Height > inner.Width*inner.Height
	}
	for _, concept := range order {
		var best *OutlineConcept
		for _, r := range concept.reps {
			if r.Parent != "" {
				if p := conceptOf[r.Parent]; p != nil && p != concept {
					best = p
					break
				}
			}
		}
		if best == nil {
			for _, candidate := range order {
				if candidate == concept || candidate.first > concept.first || (best != nil && candidate.area >= best.area) {
					continue
				}
				for _, outer := range candidate.reps {
					found := false
					for _, inner := range concept.reps {
						if contains(outer.Bounds, inner.Bounds) && sharesLevel(membership(outer), membership(inner)) {
							found = true
							break
						}
					}
					if found {
						best = candidate
						break
					}
				}
			}
		}
		// Never create a cycle.
		for p := best; p != nil; p = p.parent {
			if p == concept {
				best = nil
				break
			}
		}
		concept.parent = best
	}

	// Each concept speaks with its representation at the selected level, or
	// its most concrete one when no level is selected.
	conceptMatches := map[*OutlineConcept]bool{}
	for _, concept := range order {
		rep := concept.reps[len(concept.reps)-1]
		if options.Level != "" {
			for _, r := range concept.reps {
				if hasLevel(membership(r), options.Level) {
					rep = r
				}
			}
		}
		for _, r := range concept.reps {
			if (options.Level == "" || hasLevel(membership(r), options.Level)) && options.Filter.Matches(SemanticMetadata{Intent: r.Intent, Stories: r.Stories}) {
				conceptMatches[concept] = true
				if options.Filter.Active() {
					rep = r
				}
			}
		}
		concept.Intent, concept.Stories = rep.Intent, rep.Stories
		e := rep.Element
		concept.Kind, concept.Shape, concept.Label = e.Kind, e.Shape, e.Label
		if len(e.Fields) > 0 {
			concept.Fields = e.Fields.String()
		}
		for _, r := range concept.reps {
			f := r.Element
			concept.Detail = firstNonBlank(concept.Detail, f.Detail)
			concept.Description = firstNonBlank(concept.Description, f.Description)
			concept.Note = firstNonBlank(concept.Note, f.Note)
			concept.Summary = firstNonBlank(concept.Summary, f.Summary)
			if concept.Source == nil {
				concept.Source = r.Source
			}
			if concept.Documentation == nil {
				concept.Documentation = f.Documentation
			}
			if concept.Record == "" {
				concept.Record = f.Record
			}
		}
	}

	out.LevelCounts = map[string]int{}
	for _, concept := range order {
		for _, l := range concept.Levels {
			for _, r := range concept.reps {
				if hasLevel(membership(r), l) && options.Filter.Matches(SemanticMetadata{Intent: r.Intent, Stories: r.Stories}) {
					out.LevelCounts[l]++
					break
				}
			}
		}
	}
	if len(out.LevelCounts) == 0 {
		out.LevelCounts = nil
	}

	// Filtering: a level keeps concepts painted there, nesting each under its
	// closest kept ancestor; inside keeps one subtree.
	keep := map[*OutlineConcept]bool{}
	var insideRoot *OutlineConcept
	if options.Inside != "" {
		insideRoot = conceptOf[strings.TrimPrefix(options.Inside, "/")]
		if insideRoot == nil {
			insideRoot = concepts[strings.TrimPrefix(options.Inside, "/")]
		}
		if insideRoot == nil {
			return out, fmt.Errorf("unknown element %q; use a path from the outline", options.Inside)
		}
	}
	under := func(concept, root *OutlineConcept) bool {
		for p := concept; p != nil; p = p.parent {
			if p == root {
				return true
			}
		}
		return false
	}
	for _, concept := range order {
		if insideRoot != nil && !under(concept, insideRoot) {
			continue
		}
		if options.Level != "" && !hasLevel(concept.Levels, options.Level) {
			continue
		}
		if !conceptMatches[concept] {
			continue
		}
		keep[concept] = true
	}
	for _, concept := range order {
		if !keep[concept] {
			continue
		}
		parent := concept.parent
		for parent != nil && !keep[parent] && (insideRoot == nil || under(parent, insideRoot)) {
			parent = parent.parent
		}
		if parent != nil && keep[parent] {
			parent.Children = append(parent.Children, concept)
		} else {
			out.Concepts = append(out.Concepts, concept)
		}
	}

	// Navigation: tell each shown concept what the read hides inside it.
	if options.Level != "" {
		current := levelIndex[options.Level]
		for _, concept := range order {
			if !keep[concept] {
				continue
			}
			deeper := map[string]bool{}
			for _, l := range concept.Levels {
				if levelIndex[l] > current {
					deeper[l] = true
				}
			}
			for _, other := range order {
				if other == concept || keep[other] || !under(other, concept) {
					continue
				}
				deeperHere := false
				for _, l := range other.Levels {
					if levelIndex[l] > current {
						deeper[l], deeperHere = true, true
					}
				}
				if deeperHere {
					concept.MoreInside++
				}
			}
			for _, l := range out.Levels {
				if deeper[l.ID] && concept.MoreInside > 0 {
					concept.DeeperLevels = append(concept.DeeperLevels, l.ID)
				}
			}
		}
		if current+1 < len(out.Levels) {
			next := out.Levels[current+1]
			out.Next = append(out.Next, fmt.Sprintf("--level %s (%d concepts)", next.ID, out.LevelCounts[next.ID]))
		}
		for _, concept := range order {
			if keep[concept] && concept.MoreInside > 0 && (insideRoot == nil || concept != insideRoot) {
				out.Next = append(out.Next, fmt.Sprintf("--inside %s (%d inside)", concept.Paths[0], concept.MoreInside))
				break
			}
		}
	}

	// Relations attach to the closest kept concept that contains both ends.
	for _, r := range relations {
		if !options.Filter.Matches(SemanticMetadata{Intent: r.Intent, Stories: r.Stories}) {
			continue
		}
		fromRep, toRep := byPath[r.From], byPath[r.To]
		if options.Filter.Active() && (!options.Filter.Matches(SemanticMetadata{Intent: fromRep.Intent, Stories: fromRep.Stories}) || !options.Filter.Matches(SemanticMetadata{Intent: toRep.Intent, Stories: toRep.Stories})) {
			continue
		}
		levels := membership(r)
		if options.Level != "" && !hasLevel(levels, options.Level) {
			continue
		}
		from, to := conceptOf[r.From], conceptOf[r.To]
		if from == nil || to == nil || !keep[from] || !keep[to] {
			continue
		}
		rel := OutlineRelation{Intent: r.Intent, Stories: r.Stories, ID: r.Path, From: from.ID, To: to.ID, Label: r.Element.Label, Note: r.Element.Note}
		if options.Level == "" && len(out.Levels) > 0 && len(levels) < len(out.Levels) {
			rel.Levels = levels
		}
		owner := commonAncestor(from, to, keep)
		if owner == nil {
			out.Relations = append(out.Relations, rel)
		} else {
			owner.Relations = append(owner.Relations, rel)
		}
	}
	// Identical relations drawn once per level read as one relation.
	out.Relations = dedupeRelations(out.Relations)
	var walk func([]*OutlineConcept)
	walk = func(list []*OutlineConcept) {
		for _, c := range list {
			c.Relations = dedupeRelations(c.Relations)
			walk(c.Children)
		}
	}
	walk(out.Concepts)
	return out, nil
}

func commonAncestor(a, b *OutlineConcept, keep map[*OutlineConcept]bool) *OutlineConcept {
	seen := map[*OutlineConcept]bool{}
	for p := a.parent; p != nil; p = p.parent {
		seen[p] = true
	}
	for p := b.parent; p != nil; p = p.parent {
		if seen[p] && keep[p] {
			return p
		}
	}
	return nil
}

func dedupeRelations(list []OutlineRelation) []OutlineRelation {
	seen := map[string]bool{}
	var out []OutlineRelation
	for _, r := range list {
		key := r.From + "\x00" + r.To + "\x00" + r.Label
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
	}
	return out
}

func sharesLevel(a, b []string) bool {
	for _, x := range a {
		if hasLevel(b, x) {
			return true
		}
	}
	return len(a) == 0 || len(b) == 0
}

func hasLevel(levels []string, id string) bool {
	for _, l := range levels {
		if l == id {
			return true
		}
	}
	return false
}

func firstNonBlank(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func levelNames(levels []AbstractionLevel) string {
	names := make([]string, len(levels))
	for i, l := range levels {
		names[i] = l.ID
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// WriteText renders the outline as an indented reading, with drill-down hints
// when only part of the board is shown. command is the read to extend in
// those hints, such as "whiteboard describe --id ID".
func (o Outline) WriteText(w io.Writer, command string) {
	for _, story := range o.filter.Stories {
		command += " --story " + story
	}
	for _, intent := range o.filter.Intents {
		command += " --intent " + intent
	}
	labels := map[string]string{}
	var collect func([]*OutlineConcept)
	collect = func(list []*OutlineConcept) {
		for _, c := range list {
			labels[c.ID] = strings.SplitN(c.Label, "\n", 2)[0]
			collect(c.Children)
		}
	}
	collect(o.Concepts)
	name := func(id string) string {
		if l := strings.TrimSpace(labels[id]); l != "" {
			return fmt.Sprintf("%q", l)
		}
		return id
	}
	if len(o.Levels) > 0 {
		parts := make([]string, len(o.Levels))
		for i, l := range o.Levels {
			parts[i] = fmt.Sprintf("%s %q (%d)", l.ID, l.Name, o.LevelCounts[l.ID])
		}
		fmt.Fprintf(w, "Levels, abstract to concrete (concepts painted at each): %s\n", strings.Join(parts, " → "))
	}
	switch {
	case o.Inside != "" && o.Level != "":
		fmt.Fprintf(w, "Inside %s at level %s:\n", o.Inside, o.Level)
	case o.Inside != "":
		fmt.Fprintf(w, "Inside %s, every level:\n", o.Inside)
	case o.Level != "":
		fmt.Fprintf(w, "At level %s:\n", o.Level)
	}
	var write func(list []*OutlineConcept, depth int)
	write = func(list []*OutlineConcept, depth int) {
		indent := strings.Repeat("  ", depth)
		for _, c := range list {
			kind := c.Kind
			if c.Shape != "" && c.Shape != "rect" {
				kind += "/" + c.Shape
			}
			label := strings.ReplaceAll(strings.TrimSpace(c.Label), "\n", " / ")
			if label == "" {
				label = "(unlabelled)"
			}
			line := fmt.Sprintf("%s- %s [%s] %s", indent, label, kind, strings.Join(c.Paths, " → "))
			if o.Level == "" && len(o.Levels) > 0 && len(c.Levels) > 0 && len(c.Levels) < len(o.Levels) {
				line += " @" + levelSpan(c.Levels)
			}
			fmt.Fprintln(w, line)
			fmt.Fprintf(w, "%s    intent=%s stories=%s\n", indent, c.Intent, strings.Join(c.Stories, ","))
			for _, text := range []string{c.Detail, c.Description, c.Summary, NoteText(c.Note)} {
				writeProse(w, indent+"    ", text)
			}
			if c.Fields != "" {
				fmt.Fprintf(w, "%s    fields: %s\n", indent, c.Fields)
			}
			if c.Source != nil {
				fmt.Fprintf(w, "%s    source: %s@%s\n", indent, c.Source.Target, c.Source.Revision)
			}
			if c.Documentation != nil {
				fmt.Fprintf(w, "%s    documents: %s\n", indent, c.Documentation.Target)
			}
			if c.Record != "" {
				fmt.Fprintf(w, "%s    record: %s\n", indent, c.Record)
			}
			if c.MoreInside > 0 {
				fmt.Fprintf(w, "%s    ▸ %d more inside at %s: --inside %s\n", indent, c.MoreInside, strings.Join(c.DeeperLevels, ", "), c.Paths[0])
			}
			for _, r := range c.Relations {
				writeRelation(w, indent+"    ", r, name)
			}
			write(c.Children, depth+1)
		}
	}
	write(o.Concepts, 0)
	for _, r := range o.Relations {
		writeRelation(w, "", r, name)
	}
	if len(o.Next) > 0 {
		fmt.Fprintf(w, "Next: %s %s.\n", command, strings.Join(o.Next, ", or "))
	} else if len(o.Levels) > 1 && o.Level != "" {
		fmt.Fprintf(w, "This is the deepest level; --view full lists every representation with geometry.\n")
	}
}

func writeRelation(w io.Writer, indent string, r OutlineRelation, name func(string) string) {
	line := fmt.Sprintf("%s↳ %s → %s", indent, name(r.From), name(r.To))
	if r.Label != "" {
		line += ": " + r.Label
	}
	if len(r.Levels) > 0 {
		line += " @" + levelSpan(r.Levels)
	}
	fmt.Fprintln(w, line)
	fmt.Fprintf(w, "%s  intent=%s stories=%s\n", indent, r.Intent, strings.Join(r.Stories, ","))
	writeProse(w, indent+"  ", NoteText(r.Note))
}

// writeProse prints authored prose as indented lines, dropping blank lines so
// paragraphs stay compact.
func writeProse(w io.Writer, indent, text string) {
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			fmt.Fprintf(w, "%s%s\n", indent, line)
		}
	}
}

func levelSpan(levels []string) string {
	if len(levels) == 1 {
		return levels[0]
	}
	// Levels are in registry order, abstract to concrete.
	return levels[0] + "–" + levels[len(levels)-1]
}
