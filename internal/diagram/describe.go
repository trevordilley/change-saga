package diagram

import (
	"fmt"
	"strconv"
	"strings"
)

// Summary is one semantic element in the reading view.
type Summary struct {
	Intent         string              `json:"intent"`
	Stories        []string            `json:"stories"`
	Abstraction    *ElementAbstraction `json:"abstraction,omitempty"`
	AuthoredLevels []AbstractionLevel  `json:"authored_levels,omitempty"`
	Source         *SourceReference    `json:"source,omitempty"`
	Summary        string              `json:"summary,omitempty"`
	Visibility     string              `json:"visibility,omitempty"`
	ID             string              `json:"id"`
	Kind           string              `json:"kind"`
	Shape          string              `json:"shape,omitempty"`
	Label          string              `json:"label,omitempty"`
	Detail         string              `json:"detail,omitempty"`
	Description    string              `json:"description,omitempty"`
	Note           string              `json:"note,omitempty"`
	From           string              `json:"from,omitempty"`
	To             string              `json:"to,omitempty"`
	Parent         string              `json:"parent,omitempty"`
	Icon           string              `json:"icon,omitempty"`
	// An edge's terminators and end labels, when they say more than a plain
	// arrow: ERD cardinality, UML ends, or a start marker.
	Tail           string   `json:"tail,omitempty"`
	Head           string   `json:"head,omitempty"`
	TailLabel      string   `json:"tail_label,omitempty"`
	HeadLabel      string   `json:"head_label,omitempty"`
	Fields         Fields   `json:"fields,omitempty"`
	FromField      string   `json:"from_field,omitempty"`
	ToField        string   `json:"to_field,omitempty"`
	About          string   `json:"about,omitempty"`
	Members        []string `json:"members,omitempty"`
	Step           int      `json:"step,omitempty"`
	Code           string   `json:"code,omitempty"`
	Language       string   `json:"language,omitempty"`
	LineNumbers    bool     `json:"line_numbers,omitempty"`
	HighlightLines []int    `json:"highlight_lines,omitempty"`
}

// Omitted names what every reading view leaves out.
var Omitted = []string{"geometry", "styles", "decorative_elements", "fragment_markup"}

// Description is the single reading projection behind every describe format.
// It cannot rebuild the drawing and is not an editable syntax.
type Description struct {
	Abstraction            *Abstraction            `json:"abstraction,omitempty"`
	Elements               []Summary               `json:"elements"`
	Offset                 int                     `json:"offset"`
	Total                  int                     `json:"total"`
	NextOffset             int                     `json:"next_offset"`
	HasMore                bool                    `json:"has_more"`
	Omitted                []string                `json:"omitted"`
	Reveal                 string                  `json:"reveal,omitempty"`
	Steps                  int                     `json:"steps,omitempty"`
	AbstractionDiagnostics []AbstractionDiagnostic `json:"abstraction_diagnostics,omitempty"`
}

// Describe projects the semantic (non-decorative) elements of d in document
// order, one bounded page at a time.
func Describe(d Document, offset, limit int) Description {
	return DescribeFiltered(d, offset, limit, Filter{})
}

// DescribeFiltered applies semantic filters before pagination.
func DescribeFiltered(d Document, offset, limit int, filter Filter) Description {
	metadata := DocumentMetadata(d)
	matches := documentMatches(d, metadata, filter)
	all := []Summary{}
	reveal := planReveal(d)
	for _, e := range d.Elements {
		if e.Decorative || !matches[e.ID] {
			continue
		}
		summary := Summary{Intent: metadata[e.ID].Intent, Stories: metadata[e.ID].Stories, Abstraction: e.Abstraction, AuthoredLevels: authoredAbstractionLevels(d, e), Source: e.Source, Summary: e.Summary, Visibility: e.Visibility, ID: e.ID, Kind: e.Kind, Shape: describedShape(e.Shape), Label: e.Label, Detail: e.Detail, Description: e.Description, Note: e.Note, From: e.From, To: e.To, Parent: e.Parent, Icon: e.Icon, TailLabel: e.TailLabel, HeadLabel: e.HeadLabel, Fields: e.Fields, FromField: e.FromField, ToField: e.ToField, About: e.About, Members: sectionMembers(d, e), Step: reveal.step[e.ID], Code: e.Code, Language: e.Language, LineNumbers: e.LineNumbers, HighlightLines: append([]int(nil), e.HighlightLines...)}
		if e.Tail != "none" {
			summary.Tail = e.Tail
		}
		if e.Head != "arrow" && e.Head != "none" {
			summary.Head = e.Head
		}
		all = append(all, summary)
	}
	offset = max(0, min(offset, len(all)))
	end := min(offset+max(limit, 0), len(all))
	return Description{Abstraction: d.Abstraction, Elements: all[offset:end], Offset: offset, Total: len(all), NextOffset: end, HasMore: end < len(all), Omitted: append([]string{}, Omitted...), Reveal: d.Reveal, Steps: reveal.steps, AbstractionDiagnostics: d.AbstractionDiagnostics()}
}

var textSections = []struct{ kind, heading string }{{"prototype", "Prototypes"}, {"frame", "Frames"}, {"connection", "Connections"}, {"section", "Sections"}, {"group", "Groups"}, {"node", "Nodes"}, {"edge", "Edges"}, {"text", "Text"}, {"code", "Code examples"}, {"graphic", "Graphics"}, {"note", "Notes"}}

// WriteText renders the elements as compact Graphviz-like reading text in
// sections, preserving document order within each section.
func (v Description) WriteText(b *strings.Builder) {
	WriteAbstractionRegistry(b, v.Abstraction)
	for _, diagnostic := range v.AbstractionDiagnostics {
		fmt.Fprintf(b, "\n%s.%s: %s\n", diagnostic.Element, diagnostic.Field, diagnostic.Message)
	}
	if v.Reveal != "" {
		fmt.Fprintf(b, "\nReveal: %s in %d steps; step=N is when an element appears, equal steps together.\n", v.Reveal, v.Steps)
	}
	for _, section := range textSections {
		heading := false
		for _, e := range v.Elements {
			if textSection(e) != section.kind {
				continue
			}
			if !heading {
				fmt.Fprintf(b, "\n%s:\n", section.heading)
				heading = true
			}
			b.WriteString("  " + e.ID)
			shape := e.Shape
			switch section.kind {
			case "edge", "connection":
				b.WriteString(": " + endpoint(e.From, e.FromField) + " -> " + endpoint(e.To, e.ToField))
			case "section":
				shape = ""
			case "note":
				b.WriteString(": " + noteWord(e))
				if e.About != "" {
					b.WriteString(" about " + e.About)
				}
				shape = ""
			}
			if e.Source != nil {
				fmt.Fprintf(b, " source=%s@%s", Plain(e.Source.Target), Plain(e.Source.Revision))
				if e.Source.Element != "" {
					fmt.Fprintf(b, " element=%s", Plain(e.Source.Element))
				}
				if e.Source.Relationship != "" {
					fmt.Fprintf(b, " relationship=%s", Plain(e.Source.Relationship))
				}
			}
			if e.Label != "" {
				b.WriteString(" " + strconv.Quote(e.Label))
			}
			for _, attr := range [][2]string{{"shape", shape}, {"in", e.Parent}, {"icon", e.Icon}, {"tail", e.Tail}, {"head", e.Head}} {
				if attr[1] != "" {
					fmt.Fprintf(b, " %s=%s", attr[0], attr[1])
				}
			}
			for _, attr := range [][2]string{{"tail_label", e.TailLabel}, {"head_label", e.HeadLabel}} {
				if attr[1] != "" {
					fmt.Fprintf(b, " %s=%s", attr[0], strconv.Quote(attr[1]))
				}
			}
			if e.Step > 0 {
				fmt.Fprintf(b, " step=%d", e.Step)
			}
			b.WriteString("\n")
			WriteElementAbstraction(b, e.Abstraction)
			if e.Code != "" {
				fmt.Fprintf(b, "    language: %s\n    code: %s\n", Plain(e.Language), strconv.Quote(e.Code))
				if e.LineNumbers {
					b.WriteString("    line_numbers: true\n")
				}
				if len(e.HighlightLines) > 0 {
					fmt.Fprintf(b, "    highlight_lines: %v\n", e.HighlightLines)
				}
			}
			if len(e.Fields) > 0 {
				b.WriteString("    fields: " + e.Fields.String() + "\n")
			}
			for _, field := range [][2]string{{"summary", e.Summary}, {"visibility", e.Visibility}, {"members", strings.Join(e.Members, ", ")}, {"detail", e.Detail}, {"description", e.Description}, {"note", e.Note}} {
				if field[1] != "" {
					fmt.Fprintf(b, "    %s: %s\n", field[0], Plain(field[1]))
				}
			}
			fmt.Fprintf(b, "    intent=%s stories=%s\n", e.Intent, strings.Join(e.Stories, ","))
		}
	}
	switch {
	case v.Total == 0:
		b.WriteString("\nNo semantic diagram elements.\n")
	case len(v.Elements) == 0:
		fmt.Fprintf(b, "\nNo elements at offset %d of %d.\n", v.Offset, v.Total)
	case v.HasMore:
		fmt.Fprintf(b, "\nShowing elements %d-%d of %d; continue with --offset %d.\n", v.Offset+1, v.NextOffset, v.Total, v.NextOffset)
	default:
		fmt.Fprintf(b, "\nShowing elements %d-%d of %d.\n", v.Offset+1, v.NextOffset, v.Total)
	}
}

// Plain leaves ordinary prose unquoted but quotes anything that could break
// line structure or be misread, such as newlines or surrounding spaces.
func Plain(s string) string {
	if q := strconv.Quote(s); q[1:len(q)-1] == s && strings.TrimSpace(s) == s {
		return s
	}
	return strconv.Quote(s)
}
