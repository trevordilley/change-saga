package diagram

import (
	"bytes"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/twentyideas/changesaga/internal/theme"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Options carries the slide-level accessible name and summary.
type Options struct {
	Title       string
	Description string
	Interactive bool
	// Level selects one root registry anchor for static output. Empty uses the
	// authored initial/first level. Interactive output retains every paint.
	Level      string
	projection map[string]ProjectedInstance
	semantic   map[string]SemanticMetadata
}

// widthSlack keeps text measured with the pinned font inside its box when a
// viewer substitutes a system sans-serif of slightly different width.
const widthSlack = 1.04

const lineHeight = 1.25

var measurementFont = sync.OnceValues(func() (*sfnt.Font, error) {
	data, _ := Font()
	return sfnt.Parse(data)
})

// num formats coordinates rounded to thousandths, so the output bytes do not
// depend on floating-point contraction differences between CPU architectures.
func num(n float64) string {
	rounded := math.Round(n*1000) / 1000
	if rounded == 0 {
		rounded = 0 // normalize negative zero
	}
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

// Render validates d and produces its SVG. The output is deterministic for a
// given Document, Options, and Renderer: element order, attributes, and
// numbers are serialized canonically. Every element becomes a group whose id
// is the element ID, so slide Items select elements by ID.
func Render(d Document, options Options) ([]byte, error) {
	for _, e := range d.Elements {
		if e.Kind == "frame" || e.Kind == "connection" || strings.Contains(e.About, "/") {
			return nil, fmt.Errorf("composition requires ResolveComposition and Composition.Render")
		}
	}
	svg, err := renderTree(d, options, nil, "")
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	svg.write(&out, 0)
	return out.Bytes(), nil
}

func renderTree(d Document, options Options, composition *Composition, scope string) (*node, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	var err error
	var fixed bool
	composition, options, fixed, err = prepareAbstractionRender(d, options, composition, scope)
	if err != nil {
		return nil, err
	}
	face, err := measurementFont()
	if err != nil {
		return nil, fmt.Errorf("measurement font: %w", err)
	}
	if options.semantic == nil {
		options.semantic = DocumentMetadata(d)
		if composition != nil {
			options.semantic = composition.SemanticMetadata()
		}
	}
	r := renderer{semantic: options.semantic, options: options, fixedDetail: fixed, doc: d, face: face, reveal: planReveal(d), composition: composition, scope: scope}
	svg := newNode("svg", "xmlns", "http://www.w3.org/2000/svg", "viewBox", fmt.Sprintf("0 0 %s %s", num(d.Width), num(d.Height)),
		"role", "img", "aria-labelledby", "diagram-title", "data-renderer", Renderer)
	svg.add("title", "id", "diagram-title").text = options.Title
	if strings.TrimSpace(options.Description) != "" {
		svg.set("aria-describedby", "diagram-desc")
		svg.add("desc", "id", "diagram-desc").text = options.Description
	}
	defs := svg.add("defs")
	style := defs.add("style")
	style.text = fmt.Sprintf(`@font-face{font-family:"%s";src:url("%s") format("truetype")}text{font-family:"%s",system-ui,-apple-system,"Segoe UI",Roboto,Helvetica,Arial,sans-serif;font-weight:400}`, FontFamily, FontPath, FontFamily)
	r.defs = defs
	r.revealDefs(svg)
	usesIcons := false
	for _, e := range d.Elements {
		usesIcons = usesIcons || e.Icon != ""
	}
	for _, e := range d.Elements {
		if e.Kind == "code" {
			style.text += fmt.Sprintf(`@font-face{font-family:"%s";src:url("%s") format("truetype")}text.diagram-code{font-family:"%s",ui-monospace,Menlo,Consolas,monospace}`, MonoFontFamily, MonoFontPath, MonoFontFamily)
			break
		}
	}
	if usesIcons {
		svg.add("metadata", "id", "diagram-notices").text = "Lucide icons (" + LucideRevision + "):\n" + IconLicense()
	}
	if d.Background != "" && d.Background != "none" {
		svg.add("rect", "width", num(d.Width), "height", num(d.Height), "fill", r.background())
	}
	if err := r.draw("", svg); err != nil {
		return nil, err
	}
	used := map[string]theme.Token{}
	resolveTokens(svg, used)
	style.text += tokenStyle(used)
	return svg, nil
}

type renderer struct {
	semantic    map[string]SemanticMetadata
	options     Options
	fixedDetail bool
	composition *Composition
	scope       string
	doc         Document
	face        *sfnt.Font
	defs        *node
	reveal      revealPlan
}

func (r *renderer) draw(parent string, into *node) error {
	type ordered struct {
		element Element
		index   int
	}
	children := []ordered{}
	for index, e := range r.doc.Elements {
		if e.Parent == parent {
			children = append(children, ordered{e, index})
		}
	}
	sort.SliceStable(children, func(i, j int) bool {
		if children[i].element.Z != children[j].element.Z {
			return children[i].element.Z < children[j].element.Z
		}
		return children[i].index < children[j].index
	})
	for _, child := range children {
		if err := r.element(child.element, into); err != nil {
			return fmt.Errorf("%s: %w", child.element.ID, err)
		}
	}
	return nil
}

func (r *renderer) element(e Element, into *node) error {
	style, _ := r.doc.Style(e.Style)
	g := into.add("g", "id", e.ID, "data-diagram-kind", e.Kind, "transform", fmt.Sprintf("translate(%s %s)", num(e.X), num(e.Y)))
	childrenInto := g
	if r.fixedDetail {
		// The stable semantic ID owns paint only. Geometric children remain under
		// the translated wrapper when this representation fades out.
		wrapper := g
		wrapper.attrs = nil
		wrapper.set("data-abstraction-transform", joinInstance(r.scope, elementPath(r.doc, e)))
		wrapper.set("transform", fmt.Sprintf("translate(%s %s)", num(e.X), num(e.Y)))
		g = wrapper.add("g", "id", e.ID, "data-diagram-kind", e.Kind)
		childrenInto = wrapper
		if e.Kind == "frame" {
			wrapper.set("data-abstraction-frame", joinInstance(r.scope, elementPath(r.doc, e)))
		}
		if !r.options.Interactive {
			path := joinInstance(r.scope, elementPath(r.doc, e))
			if p, ok := r.options.projection[path]; ok && p.Opacity == 0 {
				wrapper.children = nil
				if e.Kind == "group" {
					return r.draw(e.ID, wrapper)
				}
				return nil
			}
		}
	}
	r.revealStep(e, g)
	if r.composition != nil {
		r.compositionMetadata(e, g)
	} else {
		if e.Kind != "prototype" {
			sourceAttributes(g, e.Source)
		}
		if e.Visibility != "" {
			g.set("data-visibility", e.Visibility)
		}
	}
	if e.Decorative {
		g.set("aria-hidden", "true")
	} else {
		g.set("role", "group")
		g.set("aria-label", AccessibleName(e))
		if strings.TrimSpace(e.Description) != "" {
			g.add("title").text = e.Description
		}
		// The note travels with the standalone SVG as plain text, so a screen
		// reader announces it as the group's description.
		if e.Note != "" {
			g.add("desc").text = NoteText(e.Note)
		}
	}
	if !e.Decorative {
		key := e.ID
		if r.composition != nil {
			key = r.instance(e).Path
		}
		m := r.semantic[key]
		if m.Intent != "unspecified" || len(e.Stories) > 0 {
			g.set("data-intent", m.Intent)
			g.set("data-stories", strings.Join(m.Stories, " "))
		}
		if m.Intent != "unspecified" {
			g.set("aria-label", AccessibleName(e)+"; "+m.Intent)
			if e.Width > 0 {
				badgeSize := math.Min(math.Max(12, style.FontSize*.65), e.Width/7)
				inset := math.Max(8, badgeSize*.4)
				badge := g.add("text", "data-intent-badge", m.Intent, "x", num(e.Width-inset), "y", num(-math.Max(8, badgeSize*.6)), "text-anchor", "end", "font-size", num(badgeSize), "fill", style.Ink)
				badge.text = strings.ToUpper(m.Intent[:1]) + m.Intent[1:]
			}
		}
	}
	r.abstractionPaint(e, g)
	switch e.Kind {
	case "prototype":
		return r.prototypePreview(e, style, g)
	case "frame":
		return r.compositionFrame(e, style, g, childrenInto)
	case "connection":
		return r.compositionConnection(e, style, g)
	case "group":
		if e.Shape == "section" {
			if err := r.section(e, style, g); err != nil {
				return err
			}
		} else if e.Shape != "" {
			frame := g.add("rect", "width", num(e.Width), "height", num(e.Height), "rx", "10")
			paint(frame, style)
			if e.Label != "" {
				if err := r.text(g, e.Label, Box{X: 18, Y: 12, Width: e.Width - 36, Height: style.FontSize * lineHeight}, style.FontSize, style.Ink, false, e.Align); err != nil {
					return err
				}
			}
		}
		return r.draw(e.ID, childrenInto)
	case "graphic":
		children, err := parseFragment(e.Fragment)
		if err != nil {
			return err
		}
		// Element IDs cannot contain "_", so prefixed fragment IDs are unique.
		namespaceSVG(&node{children: children}, e.ID+"_")
		g.set("color", firstColor(style.Stroke, style.Ink))
		g.children = append(g.children, children...)
		return nil
	case "edge":
		if r.composition != nil {
			i := r.instance(e)
			e.From, e.To = i.From, i.To
		}
		return r.edge(e, style, g)
	case "text":
		return r.text(g, e.Label, Box{Width: e.Width, Height: e.Height}, style.FontSize, style.Ink, e.Wrap, e.Align)
	case "code":
		return r.codeExample(e, style, g)
	case "sticky", "annotation":
		if r.composition != nil && e.Shape == "bubble" && e.Target == nil && e.About != "" {
			i := r.instance(e)
			target := r.composition.instances[r.composition.index[i.About]]
			p := i.Transform.local(boxBoundary(target.Bounds, i.Transform.point(Point{e.Width / 2, e.Height / 2})))
			e.Target = &p
		}
		return r.board(e, style, g)
	}
	return r.shape(e, style, g)
}

// AccessibleName is the name the renderer gives e: its label, an edge's ends, or
// its id.
func AccessibleName(e Element) string {
	switch {
	case isNote(e):
		return annotationName(e)
	case strings.TrimSpace(e.Label) != "":
		return e.Label
	case e.Kind == "edge":
		return e.From + " to " + e.To
	default:
		return e.ID
	}
}

// background is the colour the canvas and hollow markers paint with: the
// default background follows the canvas token.
func (r *renderer) background() string {
	if r.doc.Background == defaultBackground {
		return canvasBackground
	}
	return r.doc.Background
}

func firstColor(values ...string) string {
	for _, value := range values {
		if value != "" && value != "none" {
			return value
		}
	}
	return "currentColor"
}

func paint(n *node, style Style) {
	n.set("fill", style.Fill)
	n.set("stroke", style.Stroke)
	n.set("stroke-width", num(style.StrokeWidth))
	if style.Dash {
		n.set("stroke-dasharray", "7 6")
	}
}

func (r *renderer) edge(e Element, style Style, g *node) error {
	g.set("data-from", e.From)
	g.set("data-to", e.To)
	if e.FromField != "" {
		g.set("data-from-field", e.FromField)
	}
	if e.ToField != "" {
		g.set("data-to-field", e.ToField)
	}
	line := g.add("path", "d", edgePath(e), "fill", "none", "stroke", style.Stroke, "stroke-width", num(style.StrokeWidth), "stroke-linejoin", "round")
	if dash, lineCap := edgeDash(e, style); dash != "" {
		line.set("stroke-dasharray", dash)
		if lineCap != "" {
			line.set("stroke-linecap", lineCap)
		}
	}
	if e.Tail != "" && e.Tail != "none" {
		line.set("marker-start", r.connectorMarker(e, style, "tail", e.Tail))
	}
	if e.Head != "" && e.Head != "none" {
		line.set("marker-end", r.connectorMarker(e, style, "head", e.Head))
	}
	if err := r.connectorLabels(e, style, g); err != nil {
		return err
	}
	if e.Label != "" {
		return r.text(g, e.Label, *e.LabelBox, style.FontSize, style.Ink, e.Wrap, e.Align)
	}
	return nil
}

func (r *renderer) shape(e Element, style Style, g *node) error {
	if e.Shape == "entity" {
		return r.entity(e, style, g)
	}
	if libraryShapes[e.Shape] {
		return r.library(e, style, g)
	}
	var body *node
	switch e.Shape {
	case "ellipse":
		body = g.add("ellipse", "cx", num(e.Width/2), "cy", num(e.Height/2), "rx", num(e.Width/2), "ry", num(e.Height/2))
	case "decision":
		body = g.add("path", "d", fmt.Sprintf("M%s 0L%s %sL%s %sL0 %sZ", num(e.Width/2), num(e.Width), num(e.Height/2), num(e.Width/2), num(e.Height), num(e.Height/2)))
	case "datastore":
		ry := 14.0
		body = g.add("path", "d", fmt.Sprintf("M0 %sC0 -%s %s -%s %s %sV%sC%s %s 0 %s 0 %sZ", num(ry), num(ry/3), num(e.Width), num(ry/3), num(e.Width), num(ry), num(e.Height-ry), num(e.Width), num(e.Height+ry/3), num(e.Height+ry/3), num(e.Height-ry)))
	default:
		body = g.add("rect", "width", num(e.Width), "height", num(e.Height), "rx", "8")
	}
	paint(body, style)
	if e.Shape == "datastore" {
		rim := g.add("path", "d", fmt.Sprintf("M0 14C0 33 %s 33 %s 14", num(e.Width), num(e.Width)), "fill", "none", "stroke", style.Stroke, "stroke-width", num(style.StrokeWidth))
		if style.Dash {
			rim.set("stroke-dasharray", "7 6")
		}
	}
	left, top := 18.0, 18.0
	switch e.Shape {
	case "datastore":
		top = 40
	case "decision":
		left, top = e.Width*.25, e.Height*.35
	}
	if e.Icon != "" {
		size := e.IconSize
		if size == 0 {
			size = 24
		}
		icon, err := r.icon(e.Icon, left, top, size, style.Ink)
		if err != nil {
			return err
		}
		g.children = append(g.children, icon)
		left += size + 10
	}
	if e.LabelBox != nil {
		if err := r.text(g, e.Label, *e.LabelBox, style.FontSize, style.Ink, e.Wrap, e.Align); err != nil {
			return err
		}
		if e.Detail != "" {
			return r.text(g, e.Detail, Box{X: 18, Y: top, Width: e.Width - 36, Height: e.Height - top - 8}, 15, style.Ink, e.Wrap, e.Align)
		}
		return nil
	}
	width := e.Width - left - 16
	if e.Shape == "decision" {
		width = e.Width * .5
	}
	labelHeight := e.Height - top - 12
	if e.Detail != "" {
		labelHeight = math.Min(labelHeight, 32)
	}
	if err := r.text(g, e.Label, Box{X: left, Y: top, Width: width, Height: labelHeight}, style.FontSize, style.Ink, e.Wrap, e.Align); err != nil {
		return err
	}
	if e.Detail != "" {
		return r.text(g, e.Detail, Box{X: 18, Y: top + 40, Width: e.Width - 36, Height: e.Height - top - 48}, 15, style.Ink, e.Wrap, e.Align)
	}
	return nil
}

var iconRootAttributes = map[string]bool{"viewBox": true, "fill": true, "stroke": true, "stroke-width": true, "stroke-linecap": true, "stroke-linejoin": true}

func (r *renderer) icon(name string, x, y, size float64, ink string) (*node, error) {
	data, err := Icon(name)
	if err != nil {
		return nil, err
	}
	attrs, children, err := parseMarkup(string(data))
	if err != nil {
		return nil, fmt.Errorf("icon %s: %w", name, err)
	}
	icon := newNode("svg", "x", num(x), "y", num(y), "width", num(size), "height", num(size), "color", ink, "aria-hidden", "true")
	for _, attr := range attrs {
		if attr.Name.Space == "" && iconRootAttributes[attr.Name.Local] {
			icon.set(attr.Name.Local, attr.Value)
		}
	}
	icon.children = children
	return icon, nil
}

// text draws s inside box, refusing overflow instead of shrinking or moving
// anything. Newlines are explicit line breaks; wrap breaks at spaces.
func (r *renderer) text(g *node, s string, box Box, size float64, ink string, wrap bool, align string) error {
	if s == "" {
		return nil
	}
	if box.Width <= 0 || box.Height <= 0 {
		return fmt.Errorf("text %q has no room: its box is %sx%s", s, num(box.Width), num(box.Height))
	}
	lines, err := r.lines(s, box.Width, size, wrap)
	if err != nil {
		return err
	}
	if need := float64(len(lines)) * size * lineHeight; need > box.Height+.01 {
		return fmt.Errorf("text overflow: %q needs height %.1f, its box has %.1f", s, need, box.Height)
	}
	x, anchor := box.X, ""
	switch align {
	case "middle":
		x, anchor = box.X+box.Width/2, "middle"
	case "end":
		x, anchor = box.X+box.Width, "end"
	}
	t := g.add("text", "x", num(x), "y", num(box.Y+size), "font-size", num(size), "fill", ink, "xml:space", "preserve")
	if anchor != "" {
		t.set("text-anchor", anchor)
	}
	for index, line := range lines {
		width, err := r.measure(line, size)
		if err != nil {
			return err
		}
		if width*widthSlack > box.Width+.01 {
			return fmt.Errorf("text overflow: %q needs width %.1f, its box has %.1f", line, width*widthSlack, box.Width)
		}
		t.add("tspan", "x", num(x), "y", num(box.Y+size+float64(float64(index)*size*lineHeight))).text = line
	}
	return nil
}

// lines splits s at newlines and, with wrap, breaks each line at spaces to
// fit width.
func (r *renderer) lines(s string, width, size float64, wrap bool) ([]string, error) {
	lines := []string{}
	for _, line := range strings.Split(s, "\n") {
		if !wrap {
			lines = append(lines, line)
			continue
		}
		current := ""
		for _, word := range strings.Fields(line) {
			next := word
			if current != "" {
				next = current + " " + word
			}
			measured, err := r.measure(next, size)
			if err != nil {
				return nil, err
			}
			if measured*widthSlack > width && current != "" {
				lines = append(lines, current)
				current = word
			} else {
				current = next
			}
		}
		lines = append(lines, current)
	}
	return lines, nil
}

func (r *renderer) measure(text string, size float64) (float64, error) {
	var buffer sfnt.Buffer
	var width fixed.Int26_6
	for _, char := range text {
		index, err := r.face.GlyphIndex(&buffer, char)
		if err != nil {
			return 0, err
		}
		if index == 0 && !unicode.IsSpace(char) {
			return 0, fmt.Errorf("the diagram font has no glyph for %q (U+%04X)", char, char)
		}
		advance, err := r.face.GlyphAdvance(&buffer, index, fixed.Int26_6(math.Round(size*64)), font.HintingNone)
		if err != nil {
			return 0, err
		}
		width += advance
	}
	return float64(width) / 64, nil
}
