package diagram

import (
	_ "embed"
	"fmt"
	"math"
)

// AbstractionProjectionScript contains pure domain helpers for the future
// browser integration; the same JSON vectors exercise it and the Go projector.
//
//go:embed abstraction_projection.js
var AbstractionProjectionScript string

// DepthForCamera uses logs directly to avoid overflowing R/W or anchor ratios.
func DepthForCamera(levels []AbstractionLevel, reference, width float64) float64 {
	if len(levels) < 2 || !positiveFinite(reference) || !positiveFinite(width) {
		return 0
	}
	previous := reference / levels[0].Zoom
	if width >= previous {
		return 0
	}
	for i := 1; i < len(levels); i++ {
		next := reference / levels[i].Zoom
		if width >= next {
			return float64(i-1) + logRatio(previous, width)/logRatio(previous, next)
		}
		previous = next
	}
	return float64(len(levels) - 1)
}

// logRatio retains precision for neighboring anchors and avoids ratio overflow.
func logRatio(a, b float64) float64 {
	ratio := a / b
	if ratio >= .5 && ratio <= 2 {
		return math.Log1p((a - b) / b)
	}
	return math.Log(a) - math.Log(b)
}
func (d Document) LevelCameraWidth(id string) (float64, error) {
	if d.Abstraction == nil {
		return 0, fmt.Errorf("drawing has no authored abstraction registry")
	}
	i, ok := d.Abstraction.levelIndex(id)
	if !ok {
		return 0, fmt.Errorf("unknown abstraction level %q", id)
	}
	width := d.AbstractionReferenceWidth() / d.Abstraction.Levels[i].Zoom
	if !positiveFinite(width) {
		return 0, fmt.Errorf("level %s has unsafe camera width", id)
	}
	return width, nil
}

type CameraLimits struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

func (d Document) AbstractionCameraLimits(currentWidth, fitWidth float64) CameraLimits {
	limits := CameraLimits{math.Max(1, d.Width/512), d.Width * 2}
	include := func(w float64) {
		if positiveFinite(w) {
			limits.Min = math.Min(limits.Min, w)
			limits.Max = math.Max(limits.Max, w)
		}
	}
	if d.Abstraction != nil {
		for _, l := range d.Abstraction.Levels {
			include(d.AbstractionReferenceWidth() / l.Zoom)
		}
	}
	include(currentWidth)
	include(fitWidth)
	return limits
}

type CameraInsets struct {
	Left   float64 `json:"left"`
	Right  float64 `json:"right"`
	Top    float64 `json:"top"`
	Bottom float64 `json:"bottom"`
}

func validCameraBox(v Box) bool {
	return positiveFinite(v.Width) && positiveFinite(v.Height) && !math.IsNaN(v.X) && !math.IsInf(v.X, 0) && !math.IsNaN(v.Y) && !math.IsInf(v.Y, 0)
}

// NormalizeCamera preserves center and world width on resize. False means the
// observation is zero-sized or unsafe; callers keep their previous view.
func NormalizeCamera(v Box, vw, vh float64) (Box, bool) {
	if !validCameraBox(v) || !positiveFinite(vw) || !positiveFinite(vh) {
		return v, false
	}
	h := v.Width * (vh / vw)
	out := Box{v.X, v.Y + (v.Height-h)/2, v.Width, h}
	if !validCameraBox(out) {
		return v, false
	}
	return out, true
}
func cameraAt(center Point, width, vw, vh float64, insets CameraInsets) (Box, bool) {
	if !positiveFinite(vw) || !positiveFinite(vh) || !positiveFinite(width) {
		return Box{}, false
	}
	height := width * (vh / vw)
	usableX := (insets.Left + vw - insets.Right) / 2
	usableY := (insets.Top + vh - insets.Bottom) / 2
	out := Box{center.X - width*(usableX/vw), center.Y - height*(usableY/vh), width, height}
	return out, validCameraBox(out)
}
func FitCamera(box Box, vw, vh float64, insets CameraInsets) (Box, bool) {
	uw, uh := vw-insets.Left-insets.Right, vh-insets.Top-insets.Bottom
	if !validCameraBox(box) || !positiveFinite(uw) || !positiveFinite(uh) {
		return Box{}, false
	}
	width := math.Max(box.Width*(vw/uw), box.Height*(vw/uh))
	return cameraAt(Point{box.X + box.Width/2, box.Y + box.Height/2}, width, vw, vh, insets)
}
func (d Document) HomeCamera(vw, vh float64, insets CameraInsets) (Box, bool) {
	opening := Box{Width: d.Width, Height: d.Height}
	if d.Viewport != nil {
		opening = *d.Viewport
	}
	if d.Abstraction == nil {
		return FitCamera(opening, vw, vh, insets)
	}
	if len(d.Abstraction.Levels) == 0 {
		return Box{}, false
	}
	width := d.AbstractionReferenceWidth() / d.Abstraction.Levels[d.Abstraction.openingIndex()].Zoom
	return cameraAt(Point{opening.X + opening.Width/2, opening.Y + opening.Height/2}, width, vw, vh, insets)
}

// JumpCamera keeps the world center and has no frame-focus side effect.
func (d Document) JumpCamera(v Box, id string, vw, vh float64) (Box, bool) {
	width, err := d.LevelCameraWidth(id)
	if err != nil || !validCameraBox(v) {
		return v, false
	}
	out, ok := cameraAt(Point{v.X + v.Width/2, v.Y + v.Height/2}, width, vw, vh, CameraInsets{})
	if !ok {
		return v, false
	}
	return out, true
}

// ZoomCamera anchors at a viewport-relative pointer fraction, or (.5,.5).
func (d Document) ZoomCamera(v Box, factor, ax, ay, vw, vh, fitWidth float64) (Box, bool) {
	if !positiveFinite(factor) || math.IsNaN(ax) || math.IsInf(ax, 0) || math.IsNaN(ay) || math.IsInf(ay, 0) {
		return v, false
	}
	normalized, ok := NormalizeCamera(v, vw, vh)
	if !ok {
		return v, false
	}
	v = normalized
	limits := d.AbstractionCameraLimits(v.Width, fitWidth)
	width := math.Max(limits.Min, math.Min(limits.Max, v.Width*factor))
	ratio := width / v.Width
	out := Box{v.X + (v.Width-width)*ax, v.Y + (v.Height-v.Height*ratio)*ay, width, v.Height * ratio}
	if !validCameraBox(out) {
		return v, false
	}
	return out, true
}

func RangeOpacity(r LevelRange, depth float64, reduced bool) float64 {
	if reduced {
		n := int(math.Floor(depth + .5))
		if n >= r.From && n <= r.Through {
			return 1
		}
		return 0
	}
	smooth := func(t float64) float64 { t = math.Max(0, math.Min(1, t)); return t * t * (3 - 2*t) }
	incoming := smooth((depth - (float64(r.From) - .5 - .2)) / .4)
	outgoing := 1 - smooth((depth-(float64(r.Through)+.5-.2))/.4)
	return math.Min(incoming, outgoing)
}

type ProjectedInstance struct {
	Path        string  `json:"path"`
	Opacity     float64 `json:"opacity"`
	Interactive bool    `json:"interactive"`
}

// Project applies the same range, endpoint and frame gates used by membership.
// Expansion sets transfer interaction at the midpoint; incoming wins ties.
func (s *AbstractionScene) Project(depth float64, reduced bool) []ProjectedInstance {
	local := s.LocalDepths(depth)
	index := s.instanceIndex()
	out := make([]ProjectedInstance, len(s.Instances))

	for _, i := range s.Order {
		v := s.Instances[i]
		p := ProjectedInstance{v.Path, 1, !v.Decorative}
		if v.Suppressed {
			p.Opacity = 0
			p.Interactive = false
		}
		if v.Range != nil {
			p.Opacity = math.Min(p.Opacity, RangeOpacity(*v.Range, local[v.Scope], reduced))
			n := int(math.Floor(local[v.Scope] + .5))
			p.Interactive = p.Interactive && n >= v.Range.From && n <= v.Range.Through
		}
		apply := func(path string) {
			if path == "" {
				return
			}
			other := out[index[path]]
			p.Opacity = math.Min(p.Opacity, other.Opacity)
			p.Interactive = p.Interactive && other.Interactive
		}
		for _, path := range v.Gates {
			apply(path)
		}
		apply(v.From)
		apply(v.To)
		out[i] = p
	}
	return out
}
