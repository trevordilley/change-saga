// Package diagram is the shared structured source for slide diagrams and whiteboards.
//
// A Document is the authoritative drawing: every element carries explicit
// geometry, and nothing in this package lays out, resizes, or reroutes
// anything on the author's behalf in a plain diagram. Composition resolves
// pinned child frames and simple connection endpoints through their transforms.
// Render turns a plain Document into the exact
// SVG bytes a slide publishes; Describe projects it into a compact reading
// view that deliberately omits geometry and cannot rebuild the drawing.
package diagram

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
)

const (
	// Version is the diagram source record version.
	Version = 1
	// Renderer identifies the deterministic SVG renderer. Rendering the same
	// Document with the same Renderer produces the same bytes.
	Renderer = "change-saga-diagram/2"

	// Deep levels of abstraction need room for every level's detail on one board.
	MaxElements       = 5000
	MaxFragmentBytes  = 64 << 10
	MaxTotalFragments = 256 << 10
	MaxLabelRunes     = 2000
	MaxDescribeLimit  = 100
	// Canvas extent is independent of drawing complexity and opening zoom.
	// Deep whiteboards draw their most concrete level at ordinary sizes and
	// each more abstract level larger, so the canvas grows with depth.
	MaxCanvasDimension = 10000000
	// MaxZoomDepth is how far a level may zoom relative to the canvas before
	// whiteboard check warns (AbstractionPrecisionWarnings).
	// Browsers stay sub-pixel accurate while a coordinate is at most about
	// 10,000 times the visible camera width; beyond that, panning visibly jitters.
	MaxZoomDepth = 10000
	// Text, strokes, icons and arrowheads scale with the level they belong to,
	// so the overview of a deep board needs sizes far above the concrete level's.
	MaxFontSize       = 100000
	MaxStrokeWidth    = 10000
	DefaultWidth      = 1280
	DefaultHeight     = 720
	defaultBackground = "#fafaf8"
)

var (
	identifier    = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	colorPattern  = regexp.MustCompile(`^(#[a-fA-F0-9]{6}|none)$`)
	reservedID    = "diagram-"
	elementKinds  = map[string]bool{"node": true, "edge": true, "text": true, "group": true, "graphic": true, "sticky": true, "annotation": true, "code": true, "frame": true, "connection": true, "prototype": true}
	nodeShapes    = map[string]bool{"service": true, "datastore": true, "decision": true, "rect": true, "ellipse": true, "boundary": true}
	frameShapes   = map[string]bool{"rect": true, "boundary": true, "section": true}
	textAlignment = map[string]bool{"": true, "start": true, "middle": true, "end": true}
)

// DocumentationLink pins the exact saved definition inspected by an element.
type DocumentationLink struct {
	Target   string `json:"target"`
	Revision string `json:"revision"`
}

// CriterionLink is an exact semantic link pinned to its story revision.
// ItemSelection selects exact code through a declared path of saved definitions.
type ItemSelection struct {
	ID       string              `json:"id"`
	Path     []DocumentationLink `json:"path"`
	Evidence string              `json:"evidence"`
	Code     coderef.Reference   `json:"code"`
}

type CriterionLink struct {
	ID            string `json:"id"`
	Criterion     string `json:"criterion"`
	StoryRevision string `json:"story_revision"`
	Rationale     string `json:"rationale"`
}

type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Box is an element-local rectangle.
type Box struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Style is a complete, reusable presentation. Elements reference styles by
// name; graphics may use currentColor to follow the style's stroke.
type Style struct {
	Fill        string  `json:"fill"`
	Stroke      string  `json:"stroke"`
	Ink         string  `json:"ink"`
	StrokeWidth float64 `json:"stroke_width"`
	FontSize    float64 `json:"font_size"`
	Dash        bool    `json:"dash,omitempty"`
}

// Element is one explicitly positioned drawing object. Coordinates are local
// to the parent group, whose position translates its children.
type Element struct {
	ID          string  `json:"id"`
	Kind        string  `json:"kind"`
	Shape       string  `json:"shape,omitempty"`
	Label       string  `json:"label,omitempty"`
	Detail      string  `json:"detail,omitempty"`
	Description string  `json:"description,omitempty"`
	Note        string  `json:"note,omitempty"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Width       float64 `json:"width,omitempty"`
	Height      float64 `json:"height,omitempty"`
	Z           int     `json:"z,omitempty"`
	Parent      string  `json:"parent,omitempty"`
	Style       string  `json:"style"`
	Icon        string  `json:"icon,omitempty"`
	IconSize    float64 `json:"icon_size,omitempty"`
	From        string  `json:"from,omitempty"`
	To          string  `json:"to,omitempty"`
	Points      []Point `json:"points,omitempty"`
	Path        string  `json:"path,omitempty"`
	Head        string  `json:"head,omitempty"`
	HeadSize    float64 `json:"head_size,omitempty"`
	LabelBox    *Box    `json:"label_box,omitempty"`
	Align       string  `json:"align,omitempty"`
	Wrap        bool    `json:"wrap,omitempty"`
	Fragment    string  `json:"fragment,omitempty"`
	Decorative  bool    `json:"decorative,omitempty"`
	// Connector fields: an edge's start marker, its end labels, and how its
	// line is drawn. Head takes the same terminator vocabulary as Tail.
	Tail           string           `json:"tail,omitempty"`
	TailLabel      string           `json:"tail_label,omitempty"`
	TailLabelBox   *Box             `json:"tail_label_box,omitempty"`
	HeadLabel      string           `json:"head_label,omitempty"`
	HeadLabelBox   *Box             `json:"head_label_box,omitempty"`
	Curve          string           `json:"curve,omitempty"`
	Line           string           `json:"line,omitempty"`
	Fields         Fields           `json:"fields,omitempty"`
	FromField      string           `json:"from_field,omitempty"`
	ToField        string           `json:"to_field,omitempty"`
	Color          string           `json:"color,omitempty"`
	About          string           `json:"about,omitempty"`
	Target         *Point           `json:"target,omitempty"`
	Side           string           `json:"side,omitempty"`
	Step           int              `json:"step,omitempty"`
	Code           string           `json:"code,omitempty"`
	Language       string           `json:"language,omitempty"`
	LineNumbers    bool             `json:"line_numbers,omitempty"`
	HighlightLines []int            `json:"highlight_lines,omitempty"`
	Source         *SourceReference `json:"source,omitempty"`
	// Evidence belongs to this semantic element; Code remains displayed code-block text.
	Evidence       []coderef.Reference `json:"evidence,omitempty"`
	CriterionLinks []CriterionLink     `json:"criterion_links,omitempty"`
	// Intent is inherited from enclosing groups and frames; stories are direct links.
	Intent            string             `json:"intent,omitempty"`
	Stories           []string           `json:"stories,omitempty"`
	Record            string             `json:"record,omitempty"`
	Documentation     *DocumentationLink `json:"documentation,omitempty"`
	DocumentationView string             `json:"documentation_view,omitempty"`
	Selections        []ItemSelection    `json:"selections,omitempty"`
	Summary           string             `json:"summary,omitempty"`
	Visibility        string             `json:"visibility,omitempty"`
	DetailScale       float64            `json:"detail_scale,omitempty"`
	// ViewportWidth is the CSS width a prototype's page lays out at; the panel
	// keeps the element's proportions and scales to its board box. Zero lays
	// out at the box's own width in board units.
	ViewportWidth float64             `json:"viewport_width,omitempty"`
	Bends         []Point             `json:"bends,omitempty"`
	Abstraction   *ElementAbstraction `json:"abstraction,omitempty"`
}

// Document is the complete diagram source. Elements are ordered: that order
// is the reading order of Describe and breaks ties between equal z values.
type Document struct {
	Version    int     `json:"version"`
	Width      float64 `json:"width"`
	Height     float64 `json:"height"`
	Background string  `json:"background,omitempty"`
	// Viewport is the authored opening region; it never changes the rendered SVG.
	Viewport    *Box             `json:"viewport,omitempty"`
	Reveal      string           `json:"reveal,omitempty"`
	Styles      map[string]Style `json:"styles,omitempty"`
	Elements    []Element        `json:"elements"`
	Abstraction *Abstraction     `json:"abstraction,omitempty"`
}

// DefaultStyles are available to every Document. A Document style with the
// same name replaces the default completely. Their colours are diagram tokens,
// so they follow light and dark mode and a theme.
func DefaultStyles() map[string]Style {
	return map[string]Style{
		"normal":    {Fill: "@diagram-normal-fill", Stroke: "@diagram-normal-stroke", Ink: "@diagram-normal-ink", StrokeWidth: 2, FontSize: 22},
		"primary":   {Fill: "@diagram-primary-fill", Stroke: "@diagram-primary-stroke", Ink: "@diagram-primary-ink", StrokeWidth: 2, FontSize: 22},
		"emphasis":  {Fill: "none", Stroke: "@diagram-primary-stroke", Ink: "@diagram-primary-ink", StrokeWidth: 4, FontSize: 18},
		"secondary": {Fill: "none", Stroke: "@diagram-secondary-stroke", Ink: "@diagram-secondary-ink", StrokeWidth: 2, FontSize: 18},
		"warning":   {Fill: "@diagram-warning-fill", Stroke: "@diagram-warning-stroke", Ink: "@diagram-warning-ink", StrokeWidth: 2, FontSize: 19},
		"boundary":  {Fill: "@diagram-boundary-fill", Stroke: "@diagram-boundary-stroke", Ink: "@diagram-secondary-ink", StrokeWidth: 1, FontSize: 18, Dash: true},
		"title":     {Fill: "none", Stroke: "none", Ink: "@diagram-title-ink", StrokeWidth: 1, FontSize: 34},
		"caption":   {Fill: "none", Stroke: "none", Ink: "@diagram-secondary-ink", StrokeWidth: 1, FontSize: 15},
		"code":      {Fill: "@diagram-normal-fill", Stroke: "@diagram-normal-stroke", Ink: "@diagram-normal-ink", StrokeWidth: 1, FontSize: 18},
	}
}

// New returns an empty 16:9 Document.
func New() Document {
	return Document{Version: Version, Width: DefaultWidth, Height: DefaultHeight, Background: defaultBackground, Elements: []Element{}}
}

// Style resolves name against the Document's styles, then the defaults.
func (d Document) Style(name string) (Style, bool) {
	if style, ok := d.Styles[name]; ok {
		return style, true
	}
	style, ok := DefaultStyles()[name]
	return style, ok
}

// Index returns the position of id in Elements, or -1.
func (d Document) Index(id string) int {
	for index, element := range d.Elements {
		if element.ID == id {
			return index
		}
	}
	return -1
}

// Element returns the element named id.
func (d Document) Element(id string) (Element, bool) {
	if index := d.Index(id); index >= 0 {
		return d.Elements[index], true
	}
	return Element{}, false
}

// UnmarshalJSON applies the additive metadata contract on every source ingress,
// including nested inventory documents and complete-source publication. A strict
// top-level decoder alone cannot detect null metadata hidden by nil pointers.
func (d *Document) UnmarshalJSON(data []byte) error {
	type wireDocument Document
	var wire wireDocument
	if err := decodeStrict(data, &wire); err != nil {
		return err
	}
	value := Document(wire)
	if err := checkAbstractionEncoding(data, value); err != nil {
		return err
	}
	*d = value
	return nil
}

// Decode strictly reads exactly one Document.
func Decode(data []byte) (Document, error) {
	var d Document
	if err := decodeStrict(data, &d); err != nil {
		return Document{}, err
	}
	return d, nil
}

func decodeStrict(data []byte, out any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return fmt.Errorf("expected exactly one JSON value")
	}
	return nil
}

// Encode returns the canonical stored bytes for d.
func Encode(d Document) ([]byte, error) {
	if d.Elements == nil {
		d.Elements = []Element{}
	}
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// finite also bounds magnitude well above the canvas limit, so a canvas or
// coordinate at exactly MaxCanvasDimension is accepted.
func finite(n float64) bool {
	return !math.IsNaN(n) && !math.IsInf(n, 0) && math.Abs(n) <= 10*MaxCanvasDimension
}

// Validate reports every structural problem at once, so an author can repair
// a whole batch instead of discovering violations one per attempt.
func (d Document) Validate() error {
	var problems []error
	add := func(format string, args ...any) { problems = append(problems, fmt.Errorf(format, args...)) }
	if d.Version != Version {
		add("diagram version must be %d", Version)
	}
	if !finite(d.Width) || !finite(d.Height) || d.Width <= 0 || d.Height <= 0 || d.Width > MaxCanvasDimension || d.Height > MaxCanvasDimension {
		add("canvas width and height must be positive and at most %d", MaxCanvasDimension)
	}
	if v := d.Viewport; v != nil {
		if !finite(v.X) || !finite(v.Y) || !finite(v.Width) || !finite(v.Height) || v.X < 0 || v.Y < 0 || v.Width <= 0 || v.Height <= 0 || v.X+v.Width > d.Width || v.Y+v.Height > d.Height {
			add("viewport must be a positive rectangle within the canvas")
		}
	}
	if d.Background != "" && !validColor(d.Background) {
		add("background must be #rrggbb, none, or a colour token such as @diagram-canvas")
	}
	validateReveal(d, add)
	validateAbstraction(d, add)
	if len(d.Elements) > MaxElements {
		add("a diagram may contain at most %d elements", MaxElements)
	}
	styleNames := make([]string, 0, len(d.Styles))
	for name := range d.Styles {
		styleNames = append(styleNames, name)
	}
	sort.Strings(styleNames)
	for _, name := range styleNames {
		style := d.Styles[name]
		if !identifier.MatchString(name) || !validColor(style.Fill) || !validColor(style.Stroke) || !validColor(style.Ink) ||
			!finite(style.FontSize) || style.FontSize < 8 || style.FontSize > MaxFontSize || !finite(style.StrokeWidth) || style.StrokeWidth < 0 || style.StrokeWidth > MaxStrokeWidth {
			add("style %s: needs a stable name, colors that are #rrggbb, none, or a colour token such as @diagram-primary-fill or @accent, font_size 8-%d, and stroke_width 0-%d", name, MaxFontSize, MaxStrokeWidth)
		}
	}
	fragmentBytes := 0
	for _, e := range d.Elements {
		fragmentBytes += len(e.Fragment)
	}
	if fragmentBytes > MaxTotalFragments {
		add("graphic fragments total %d bytes; a diagram may carry at most %d", fragmentBytes, MaxTotalFragments)
	}
	byID := map[string]Element{}
	for _, e := range d.Elements {
		if !identifier.MatchString(e.ID) || strings.HasPrefix(e.ID, reservedID) {
			add("element %q: id must match %s and not start with %q", e.ID, identifier, reservedID)
			continue
		}
		if _, repeated := byID[e.ID]; repeated {
			add("element %s: duplicate id", e.ID)
		}
		byID[e.ID] = e
	}
	for _, e := range d.Elements {
		fail := func(format string, args ...any) { add("%s: "+format, append([]any{e.ID}, args...)...) }
		if !elementKinds[e.Kind] {
			fail("unsupported kind %q (use node, edge, text, group, graphic, sticky, annotation, or code)", e.Kind)
			continue
		}
		if _, ok := d.Style(e.Style); !ok {
			fail("unknown style %q", e.Style)
		}
		if len([]rune(e.Label)) > MaxLabelRunes || len([]rune(e.Detail)) > MaxLabelRunes || len([]rune(e.Description)) > 2*MaxLabelRunes {
			fail("text is too long")
		}
		if e.Decorative && (e.Intent != "" || len(e.Stories) > 0 || len(e.Evidence) > 0 || len(e.CriterionLinks) > 0 || e.Record != "" || e.Documentation != nil || e.DocumentationView != "" || len(e.Selections) > 0) {
			fail("decorative elements cannot own evidence or semantic links")
		}
		if e.Intent != "" && e.Intent != "proposed" && e.Intent != "implemented" {
			fail("intent must be proposed or implemented")
		}
		if len(e.Stories) > 500 {
			fail("at most 500 stories per element")
		}
		seenStories := map[string]bool{}
		for _, story := range e.Stories {
			if !ValidStoryURN(story) {
				fail("invalid story URN %q", story)
			}
			if seenStories[story] {
				fail("duplicate story %q", story)
			}
			seenStories[story] = true
		}
		if len(e.CriterionLinks) > 500 {
			fail("at most 500 criterion links per element")
		}
		if len(e.Evidence) > 500 {
			fail("at most 500 evidence references per element")
		}
		for _, ref := range e.Evidence {
			if err := coderef.Validate(ref); err != nil {
				fail("evidence: %v", err)
			}
		}
		if e.Note != "" {
			if e.Decorative {
				fail("a decorative element is hidden from readers, so its note would never be read; remove the note or make the element semantic")
			}
			for _, problem := range validateNote(e.Note) {
				fail("%s", problem)
			}
		}
		for _, n := range []float64{e.X, e.Y, e.Width, e.Height, e.IconSize, e.HeadSize} {
			if !finite(n) {
				fail("geometry must be finite")
				break
			}
		}
		if e.Width < 0 || e.Height < 0 {
			fail("width and height must not be negative")
		}
		if !textAlignment[e.Align] {
			fail("align must be start, middle, or end")
		}
		if e.Icon != "" && e.Kind != "node" {
			fail("only nodes take an icon")
		}
		if e.Icon != "" {
			if !IconExists(e.Icon) {
				fail("unknown icon %q; list bundled icons with `change-saga diagram icons`", e.Icon)
			}
			if e.IconSize < 0 || e.IconSize > MaxFontSize {
				fail("icon_size must be 0-%d", MaxFontSize)
			}
		}
		if e.LabelBox != nil {
			box := *e.LabelBox
			if !finite(box.X) || !finite(box.Y) || !finite(box.Width) || !finite(box.Height) || box.Width <= 0 || box.Height <= 0 {
				fail("label_box needs finite coordinates and a positive size")
			}
			if e.Kind != "node" && e.Kind != "edge" && e.Kind != "connection" && !labelBoxAnnotation(e) {
				fail("label_box applies only to nodes, edges, highlights, and brackets")
			}
		}
		if e.Kind != "edge" && e.Kind != "connection" && (e.From != "" || e.To != "" || len(e.Points) > 0 || e.Path != "" || e.Head != "" || e.HeadSize != 0) {
			fail("edge fields (from, to, points, path, head) are only valid on edges")
		}
		validateConnector(e, fail)
		validateCompositionElement(e, fail)
		validateCode(e, fail)
		if e.Kind != "graphic" && e.Fragment != "" {
			fail("fragment is only valid on graphics")
		}
		for _, problem := range validateShape(d, e, byID) {
			fail("%s", problem)
		}
		switch e.Kind {
		case "prototype":
			validatePrototype(e, fail)
		case "node":
			if !nodeShapes[e.Shape] {
				fail("node shape must be one of %s", strings.Join(shapeNames(), ", "))
			}
			if e.Width <= 0 || e.Height <= 0 {
				fail("node needs a positive width and height")
			}
		case "edge":
			for _, end := range []string{e.From, e.To} {
				if end == "" {
					fail("edge needs explicit from and to nodes")
					break
				}
				if n, ok := byID[end]; !ok || (n.Kind != "node" && n.Kind != "prototype") {
					fail("edge endpoint %q is not a node", end)
				}
			}
			if hasPoints := len(e.Points) > 0; hasPoints == (e.Path != "") || (hasPoints && len(e.Points) < 2) {
				fail("edge needs either at least two points or a path, not both")
			}
			for _, p := range e.Points {
				if !finite(p.X) || !finite(p.Y) {
					fail("edge points must be finite")
					break
				}
			}
			if e.Path != "" && !validPathData(e.Path) {
				fail("edge path must contain only SVG path commands and numbers")
			}
			if e.HeadSize < 0 || e.HeadSize > MaxFontSize {
				fail("head_size must be 0-%d", MaxFontSize)
			}
			if e.Label != "" && e.LabelBox == nil {
				fail("an edge label needs an explicit label_box")
			}
			if e.Shape != "" {
				fail("edges do not take a shape")
			}
		case "text":
			if e.Width <= 0 || e.Height <= 0 {
				fail("text needs an explicit positive width and height")
			}
			if e.Shape != "" {
				fail("text does not take a shape")
			}
		case "group":
			if e.Shape != "" && !frameShapes[e.Shape] {
				fail("a group frame shape must be rect, boundary, or section")
			}
			if e.Shape != "" && (e.Width <= 0 || e.Height <= 0) {
				fail("a framed group needs a positive width and height")
			}
			if e.Shape == "" && e.Label != "" && e.Decorative {
				fail("a decorative unframed group label is never shown or read; remove it")
			}
		case "sticky", "annotation":
			// Validated with sections and the annotation fields below.
		case "graphic":
			if strings.TrimSpace(e.Fragment) == "" {
				fail("graphic needs an SVG fragment")
			} else if len(e.Fragment) > MaxFragmentBytes {
				fail("fragment exceeds %d bytes", MaxFragmentBytes)
			} else if _, err := parseFragment(e.Fragment); err != nil {
				fail("%v", err)
			}
		}
		for _, problem := range validateAnnotations(d, e, byID) {
			fail("%s", problem)
		}
		seen := map[string]bool{e.ID: true}
		for parent := e.Parent; parent != ""; {
			if seen[parent] {
				fail("group cycle through %s", parent)
				break
			}
			seen[parent] = true
			group, ok := byID[parent]
			if !ok || group.Kind != "group" {
				fail("parent %q is not a group", parent)
				break
			}
			// A decorative group is aria-hidden and absent from Describe, which
			// would hide a semantic child from readers and assistive technology.
			if group.Decorative && !e.Decorative {
				fail("semantic element inside decorative group %s", parent)
			}
			parent = group.Parent
		}
	}
	return errors.Join(problems...)
}

var pathData = regexp.MustCompile(`^[MmLlHhVvCcSsQqTtAaZz0-9eE.,+\-\s]+$`)

func validPathData(path string) bool { return pathData.MatchString(path) }

// Contract is the diagram vocabulary change-saga spec publishes, so an author
// can discover the source format from the installed CLI without the network.
func Contract() map[string]any {
	styles := []string{}
	for name := range DefaultStyles() {
		styles = append(styles, name)
	}
	sort.Strings(styles)
	sorted := func(values map[string]bool) []string {
		result := []string{}
		for value := range values {
			if value != "" {
				result = append(result, value)
			}
		}
		sort.Strings(result)
		return result
	}
	return map[string]any{
		"schema":               "https://changesaga.dev/schema/v5/diagram.schema.json",
		"version":              Version,
		"renderer":             Renderer,
		"max_canvas_dimension": MaxCanvasDimension,
		"request_field":        "diagram, instead of asset, in an apply-slide request",
		"storage":              "24-a-<digest-prefix>.json beside the rendered 24-a-<digest-prefix>.svg, pinned by the revision's diagram field",
		"element_kinds":        sorted(elementKinds),
		"node_shapes":          sorted(nodeShapes),
		"frame_shapes":         sorted(frameShapes),
		"alignments":           sorted(textAlignment),
		"default_styles":       styles,
		"colors":               "a style colour, and the background, is #rrggbb, none, or a colour token from change-saga spec's theme written @name (such as @diagram-primary-fill or @accent); a token follows light and dark mode and a theme, a hex colour stays as authored; the default styles, palette, and the default background (#fafaf8) paint with diagram tokens",
		"color_tokens":         colorTokenNames(),
		"fields":               []string{"id", "kind", "shape", "label", "detail", "description", "note", "x", "y", "width", "height", "z", "parent", "style", "icon", "icon_size", "from", "to", "points", "path", "head", "head_size", "label_box", "align", "wrap", "fragment", "decorative", "tail", "tail_label", "tail_label_box", "head_label", "head_label_box", "curve", "line", "fields", "from_field", "to_field", "color", "about", "target", "side", "step", "code", "language", "line_numbers", "highlight_lines", "source", "evidence", "criterion_links", "intent", "stories", "record", "documentation", "documentation_view", "selections", "summary", "visibility", "detail_scale", "viewport_width", "bends", "abstraction"},
		"intent":               map[string]any{"values": []string{"proposed", "implemented"}, "inheritance": "nearest enclosing group, section or frame; descendant overrides; omission means unspecified", "stories": "unique story URNs on semantic elements; criterion_links and a story record also link stories; story links are not inherited", "filters": "any selected story AND any selected intent; empty selection means any; connections must match themselves and both endpoints"},
		"abstraction":          abstractionContract(),
		"reveal_modes":         RevealModes(),
		"terminators":          TerminatorNames(),
		"composition": map[string]any{
			"prototype":            "kind prototype with source target (canonical prototype URN) and revision (exact sha256 content digest), width >= 240, height >= 180, label and optional summary; whiteboards automatically run visible supported local HTML in place; other diagrams render a static preview",
			"frame":                "kind frame with source target/revision, positive width/height, label and summary; children fit uniformly and center in the frame",
			"connection":           "kind connection with from/to instance paths and optional element-local bends; semantic source is explicit, never inferred from a line",
			"paths":                "slash-separated group/frame appearances; relative to the containing document or / for board-root paths",
			"visibility":           []string{"overview", "detail"},
			"detail_scale_default": 0.6,
			"opaque_svg":           "whole image; internal focus requires explicit bindings and internal endpoints require binding bounds",
			"limits":               map[string]int{"depth": maxCompositionDepth, "instances": maxCompositionInstances, "svg_bytes": maxCompositionSVGBytes},
		},
		"operations":  OperationNames,
		"font":        FontPath,
		"limits":      map[string]int{"elements": MaxElements, "fragment_bytes": MaxFragmentBytes, "label_runes": MaxLabelRunes, "note_runes": MaxNoteRunes},
		"prototype":   prototypeContract(),
		"entity":      entityContract(),
		"code":        codeContract(),
		"reveal":      "an optional document reveal (\"reveal\": \"fade\") fades the drawing in step by step when a reader opens its slide; an element's optional integer step (1-" + fmt.Sprint(MaxRevealStep) + ") orders it, defaulting to its reading order among semantic elements; equal steps appear together",
		"note_format": "an optional Markdown note on any semantic element, shown when a reader hovers, focuses, or taps it: " + NoteFormat + "; no raw HTML",
		"rules": []string{
			"every coordinate is explicit and local to the parent group; nothing is laid out, resized, or rerouted",
			"element order is reading order and breaks ties between equal z values",
			"each element renders with its id as the SVG id; Items select semantic elements by id",
			"text that does not fit its box is refused",
			"a framed group draws its frame and parents its contents",
			"decorative elements are hidden from describe and assistive technology and may not contain semantic ones",
			"a note is optional depth on demand: describe prints it, the SVG carries it as plain text in the element's desc, and the reviewer shows it rendered on hover or focus",
			"graphics accept allowlisted SVG: shapes, text, textPath, defs, symbol, use, gradients, patterns, clip paths, masks, markers and filters (blur, offset, drop shadow, flood, composite, blend, colour matrix, merge, morphology); colours are hex, rgb()/hsl(), currentColor, @tokens or url(#id); ids and #id references stay inside the fragment and are renamed per element; no scripts, style, images, foreignObject or external references; currentColor follows the style's stroke",
			"triangle, hexagon, parallelogram, document, cloud, actor, queue, circle, and star center their icon, label, and detail in a text area inside the outline and default to align middle; a circle needs equal width and height",
			"describe omits purely geometric shapes (triangle, hexagon, parallelogram, circle, star): a reader follows relationships, not outlines",
			"a section is a group with shape section: a palette-tinted frame with its label in a title tab; sections nest like any group",
			"a sticky is a palette-coloured square of wrapped label text with a renderer-owned shadow; about names the element it annotates",
			"an annotation is a bubble (pointer to target, or to its about element's box), a numbered pin, a translucent highlight, or a bracket facing side; describe lists stickies and annotations as notes about their targets",
			"a reveal plays only in the reviewer's slide view and never under reduced motion; thumbnails, exports, and landmark links show the finished drawing; no element appears before its group, and a decorative element without a step appears with its group or from the start",
		},

		"annotation_shapes": sorted(annotationShapes),
		"bracket_sides":     sorted(bracketSides),
		"palette":           PaletteNames(),
	}
}
