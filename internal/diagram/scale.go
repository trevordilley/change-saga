package diagram

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// scaleWrapper matches the wrapper a previous scale added around a fragment.
var scaleWrapper = regexp.MustCompile(`(?s)^<g transform="scale\(([^)]+)\)">(.*)</g>$`)

// defaultIconSize is the renderer's icon size when icon_size is omitted.
const defaultIconSize = 24

// ScaleDocument multiplies every authored length in d by factor about the
// origin: the canvas, opening viewport, element geometry, connector routes,
// label boxes, marker and icon sizes, graphic fragments and every style the
// document uses. Level zoom anchors are relative to the reference width, so
// they stay unchanged and each level still opens on the same content. It makes
// room for deeper levels of abstraction under a board that was drawn too small.
func ScaleDocument(d *Document, factor float64) error {
	if !positiveFinite(factor) {
		return fmt.Errorf("scale factor must be positive and finite")
	}
	// Default icon sizes are fixed (entities use the smaller of 24 and their
	// font), so make them explicit from the unscaled styles first.
	for i := range d.Elements {
		e := &d.Elements[i]
		if e.Icon != "" && e.IconSize == 0 {
			e.IconSize = defaultIconSize
			if style, ok := d.Style(e.Style); ok && e.Shape == "entity" {
				e.IconSize = math.Min(defaultIconSize, style.FontSize)
			}
		}
	}
	// Materialize each referenced default style so it scales with the board
	// instead of staying at the shared default size.
	defaults := DefaultStyles()
	if d.Styles == nil {
		d.Styles = map[string]Style{}
	}
	for _, e := range d.Elements {
		if _, own := d.Styles[e.Style]; !own {
			if style, ok := defaults[e.Style]; ok {
				d.Styles[e.Style] = style
			}
		}
	}
	for name, style := range d.Styles {
		style.FontSize *= factor
		style.StrokeWidth *= factor
		d.Styles[name] = style
	}
	d.Width *= factor
	d.Height *= factor
	scaleBox(d.Viewport, factor)
	for i := range d.Elements {
		e := &d.Elements[i]
		// A prototype page keeps laying out at the width it had before,
		// within the supported viewport range.
		if e.Kind == "prototype" && e.ViewportWidth == 0 {
			e.ViewportWidth = math.Max(MinPrototypeViewport, math.Min(MaxPrototypeViewport, e.Width))
		}
		e.X *= factor
		e.Y *= factor
		e.Width *= factor
		e.Height *= factor
		e.IconSize *= factor
		e.HeadSize *= factor
		for j := range e.Points {
			e.Points[j].X *= factor
			e.Points[j].Y *= factor
		}
		for j := range e.Bends {
			e.Bends[j].X *= factor
			e.Bends[j].Y *= factor
		}
		if e.Target != nil {
			e.Target.X *= factor
			e.Target.Y *= factor
		}
		scaleBox(e.LabelBox, factor)
		scaleBox(e.TailLabelBox, factor)
		scaleBox(e.HeadLabelBox, factor)
		if e.Path != "" {
			path, err := scalePathData(e.Path, factor)
			if err != nil {
				return fmt.Errorf("%s.path: %w", e.ID, err)
			}
			e.Path = path
		}
		// Fragment coordinates are local to the element; one wrapper scales
		// them without rewriting arbitrary SVG.
		if e.Fragment != "" {
			// Repeated scaling folds into the existing wrapper rather than nesting.
			if m := scaleWrapper.FindStringSubmatch(e.Fragment); m != nil {
				if previous, err := strconv.ParseFloat(m[1], 64); err == nil && positiveFinite(previous*factor) {
					e.Fragment = `<g transform="scale(` + exact(previous*factor) + `)">` + m[2] + `</g>`
					continue
				}
			}
			e.Fragment = `<g transform="scale(` + exact(factor) + `)">` + e.Fragment + `</g>`
		}
	}
	return nil
}

func scaleBox(b *Box, factor float64) {
	if b == nil {
		return
	}
	b.X *= factor
	b.Y *= factor
	b.Width *= factor
	b.Height *= factor
}

// pathArguments is the argument count of each SVG path command.
var pathArguments = map[byte]int{'M': 2, 'L': 2, 'H': 1, 'V': 1, 'C': 6, 'S': 4, 'Q': 4, 'T': 2, 'A': 7, 'Z': 0}

// scalePathData multiplies every length in SVG path data by factor. Arc
// rotation and flags are angles and booleans, so they are kept.
func scalePathData(path string, factor float64) (string, error) {
	var out []string
	i, command := 0, byte(0)
	skip := func() {
		for i < len(path) && (path[i] == ' ' || path[i] == ',' || path[i] == '\t' || path[i] == '\n' || path[i] == '\r') {
			i++
		}
	}
	number := func(flag bool) (float64, error) {
		skip()
		if flag { // Arc flags may be written without separators: "0110".
			if i < len(path) && (path[i] == '0' || path[i] == '1') {
				i++
				return float64(path[i-1] - '0'), nil
			}
			return 0, fmt.Errorf("invalid arc flag at %d", i)
		}
		start := i
		if i < len(path) && (path[i] == '+' || path[i] == '-') {
			i++
		}
		dot, digits := false, false
		for i < len(path) {
			c := path[i]
			if c >= '0' && c <= '9' {
				digits = true
			} else if c == '.' && !dot {
				dot = true
			} else {
				break
			}
			i++
		}
		if digits && i < len(path) && (path[i] == 'e' || path[i] == 'E') {
			i++
			if i < len(path) && (path[i] == '+' || path[i] == '-') {
				i++
			}
			for i < len(path) && path[i] >= '0' && path[i] <= '9' {
				i++
			}
		}
		if !digits {
			return 0, fmt.Errorf("expected a number at %d", start)
		}
		return strconv.ParseFloat(path[start:i], 64)
	}
	for {
		skip()
		if i >= len(path) {
			break
		}
		c := path[i]
		upper := c &^ 0x20
		if _, ok := pathArguments[upper]; ok && c != 'e' && c != 'E' {
			command = c
			i++
			out = append(out, string(c))
			if upper == 'Z' {
				continue
			}
		} else if command == 0 || command&^0x20 == 'Z' {
			return "", fmt.Errorf("path data must start with a command")
		}
		upper = command &^ 0x20
		for arg := 0; arg < pathArguments[upper]; arg++ {
			flag := upper == 'A' && (arg == 3 || arg == 4)
			value, err := number(flag)
			if err != nil {
				return "", err
			}
			if !(upper == 'A' && arg >= 2 && arg <= 4) {
				value *= factor
			}
			if math.IsInf(value, 0) || math.IsNaN(value) {
				return "", fmt.Errorf("scaled path overflows")
			}
			out = append(out, exact(value))
		}
		// Implicit repetition: after M, further pairs are L.
		if command == 'M' {
			command = 'L'
		} else if command == 'm' {
			command = 'l'
		}
	}
	return strings.Join(out, " "), nil
}

// exact formats without num's 0.001 rounding, so scaling down stays lossless.
func exact(n float64) string { return strconv.FormatFloat(n, 'g', -1, 64) }
