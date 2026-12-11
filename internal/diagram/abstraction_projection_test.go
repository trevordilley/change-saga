package diagram

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type projectionVectors struct {
	Document Document `json:"document"`
	Depth    []struct {
		Width float64 `json:"width"`
		Want  float64 `json:"want"`
	} `json:"depth"`
	Fade []struct {
		Depth    float64 `json:"depth"`
		Outgoing float64 `json:"outgoing"`
		Incoming float64 `json:"incoming"`
	} `json:"fade"`
	Insets CameraInsets `json:"insets"`
	Home   []struct {
		VW   float64 `json:"vw"`
		VH   float64 `json:"vh"`
		Want Box     `json:"want"`
	} `json:"home"`
	Resize []struct {
		View Box     `json:"view"`
		VW   float64 `json:"vw"`
		VH   float64 `json:"vh"`
		Want Box     `json:"want"`
	} `json:"resize"`
	Zoom []struct {
		View   Box     `json:"view"`
		Factor float64 `json:"factor"`
		AX     float64 `json:"ax"`
		AY     float64 `json:"ay"`
		VW     float64 `json:"vw"`
		VH     float64 `json:"vh"`
		Fit    float64 `json:"fit"`
		Want   Box     `json:"want"`
	} `json:"zoom"`
	Jump []struct {
		View Box     `json:"view"`
		ID   string  `json:"id"`
		VW   float64 `json:"vw"`
		VH   float64 `json:"vh"`
		Want Box     `json:"want"`
	} `json:"jump"`
	Limits []struct {
		Current float64      `json:"current"`
		Fit     float64      `json:"fit"`
		Want    CameraLimits `json:"want"`
	} `json:"limits"`

	Mapped []struct {
		Host    float64 `json:"host"`
		Anchors []int   `json:"anchors"`
		Want    float64 `json:"want"`
	} `json:"mapped"`
}

func near(t *testing.T, got, want float64) {
	t.Helper()
	if math.IsNaN(got) || math.IsInf(got, 0) || math.Abs(got-want) > 1e-10*math.Max(1, math.Abs(want)) {
		t.Fatalf("got %.15g, want %.15g", got, want)
	}
}
func nearBox(t *testing.T, got, want Box) {
	t.Helper()
	near(t, got.X, want.X)
	near(t, got.Y, want.Y)
	near(t, got.Width, want.Width)
	near(t, got.Height, want.Height)
}
func loadProjectionVectors(t *testing.T) projectionVectors {
	t.Helper()
	data, err := os.ReadFile("testdata/abstraction-projection.json")
	if err != nil {
		t.Fatal(err)
	}
	var v projectionVectors
	if err = json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}
func TestAbstractionProjectionVectors(t *testing.T) {
	v := loadProjectionVectors(t)
	d := v.Document
	for _, tt := range v.Depth {
		near(t, DepthForCamera(d.Abstraction.Levels, d.AbstractionReferenceWidth(), tt.Width), tt.Want)
	}
	for _, tt := range v.Fade {
		near(t, RangeOpacity(LevelRange{0, 1}, tt.Depth, false), tt.Outgoing)
		near(t, RangeOpacity(LevelRange{2, 3}, tt.Depth, false), tt.Incoming)
		near(t, RangeOpacity(LevelRange{0, 3}, tt.Depth, false), 1)
	}
	for _, tt := range v.Home {
		got, ok := d.HomeCamera(tt.VW, tt.VH, v.Insets)
		if !ok {
			t.Fatal("invalid home")
		}
		nearBox(t, got, tt.Want)
		near(t, DepthForCamera(d.Abstraction.Levels, d.AbstractionReferenceWidth(), got.Width), 1)
	}
	for _, tt := range v.Resize {
		got, ok := NormalizeCamera(tt.View, tt.VW, tt.VH)
		if !ok {
			t.Fatal("invalid resize")
		}
		nearBox(t, got, tt.Want)
	}
	for _, tt := range v.Zoom {
		got, ok := d.ZoomCamera(tt.View, tt.Factor, tt.AX, tt.AY, tt.VW, tt.VH, tt.Fit)
		if !ok {
			t.Fatal("invalid zoom")
		}
		nearBox(t, got, tt.Want)
	}
	for _, tt := range v.Jump {
		got, ok := d.JumpCamera(tt.View, tt.ID, tt.VW, tt.VH)
		if !ok {
			t.Fatal("invalid jump")
		}
		nearBox(t, got, tt.Want)
	}
	for _, tt := range v.Limits {
		got := d.AbstractionCameraLimits(tt.Current, tt.Fit)
		near(t, got.Min, tt.Want.Min)
		near(t, got.Max, tt.Want.Max)
	}

	for _, tt := range v.Mapped {
		near(t, mappedDepth(tt.Host, tt.Anchors), tt.Want)
	}
}
func TestAbstractionProjectionCameraBoundsAndNavigation(t *testing.T) {
	d := loadProjectionVectors(t).Document
	// Include extreme valid anchors using R, not document width or screen scale.
	d.Abstraction.Levels[0].Zoom = .01
	d.Abstraction.Levels[3].Zoom = 100000
	limits := d.AbstractionCameraLimits(0, 0)
	near(t, limits.Min, .008)
	near(t, limits.Max, 80000)
	for _, l := range d.Abstraction.Levels {
		w, err := d.LevelCameraWidth(l.ID)
		if err != nil || w < limits.Min || w > limits.Max {
			t.Fatal("unreachable anchor", err)
		}
	}
	d = loadProjectionVectors(t).Document
	// Explicit fit may exceed the normal physical bound; next zoom moves smoothly.
	fit, ok := FitCamera(Box{Width: 1600, Height: 900}, 300, 1200, CameraInsets{Top: 80, Bottom: 40, Left: 20, Right: 20})
	if !ok {
		t.Fatal("fit")
	}
	fit.Width = 10000
	fit.Height = 40000
	next, ok := d.ZoomCamera(fit, .8, .3, .7, 300, 1200, 10000)
	if !ok {
		t.Fatal("zoom")
	}
	near(t, next.Width, 8000)
	near(t, next.X+next.Width*.3, fit.X+fit.Width*.3)
	near(t, next.Y+next.Height*.7, fit.Y+fit.Height*.7)
	jumped, ok := d.JumpCamera(next, "services", 300, 1200)
	if !ok {
		t.Fatal("jump")
	}
	near(t, jumped.Width, 200)
	near(t, jumped.X+jumped.Width/2, next.X+next.Width/2)
	near(t, jumped.Y+jumped.Height/2, next.Y+next.Height/2)
	if got, ok := NormalizeCamera(next, 0, 1200); ok || got != next {
		t.Fatal("zero-size resize moved camera")
	}
	if _, ok := NormalizeCamera(next, 300, 0); ok {
		t.Fatal("zero height accepted")
	}
	// One-level and ordinary boards keep physical zoom, with constant depth.
	for _, a := range []*Abstraction{nil, {Version: 1, Levels: []AbstractionLevel{{"one", "One", 1}}}} {
		d.Abstraction = a
		home, ok := d.HomeCamera(800, 600, CameraInsets{})
		if !ok {
			t.Fatal("home")
		}
		zoomed, ok := d.ZoomCamera(home, .8, .5, .5, 800, 600, 0)
		if !ok || zoomed.Width >= home.Width {
			t.Fatal("physical zoom disabled")
		}
		if a != nil {
			near(t, DepthForCamera(a.Levels, 800, zoomed.Width), 0)
		}
	}
}
func TestAbstractionProjectionScene(t *testing.T) {
	h, c := mappedFixture()
	comp, err := ResolveComposition(h, func(SourceReference) (ResolvedSource, error) { return ResolvedSource{Document: &c}, nil })
	if err != nil {
		t.Fatal(err)
	}
	scene := comp.Abstraction()
	for _, depth := range []float64{0, .5, 1, 1.3, 1.5, 1.7, 2, 3, 2, 1.5, 1, 0} {
		p := scene.Project(depth, false)
		byPath := map[string]ProjectedInstance{}
		for _, v := range p {
			byPath[v.Path] = v
		}
		near(t, byPath["frozen/inner"].Opacity, 1)
		if depth == 1.5 {
			near(t, byPath["mapped/outer"].Opacity, .5)
			near(t, byPath["mapped/inner"].Opacity, .5)
			if byPath["mapped/outer"].Interactive || !byPath["mapped/inner"].Interactive {
				t.Fatal("incoming did not win tie")
			}
		}
		reduced := scene.Project(depth, true)
		for _, v := range reduced {
			if v.Opacity != 0 && v.Opacity != 1 {
				t.Fatal("reduced motion faded")
			}
		}
	}
	// Endpoint and frame opacity gate connections by minimum, not multiplication.
	d := expansionDoc()
	comp, err = ResolveComposition(d, nil)
	if err != nil {
		t.Fatal(err)
	}
	scene = comp.Abstraction()
	for _, p := range scene.Project(1.5, false) {
		if p.Path == "link" {
			near(t, p.Opacity, .5)
			if !p.Interactive {
				t.Fatal("incoming link unavailable")
			}
		}
	}
}
func TestAbstractionProjectionBrowserVectors(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable; pure browser helper parity needs Node")
	}
	// This checks JavaScript domain parity, not Safari input or subjective zoom feel.
	script := AbstractionProjectionScript + `
const fs = require('fs'), assert = require('assert');
const v = JSON.parse(fs.readFileSync('testdata/abstraction-projection.json','utf8')), a = ChangeSagaAbstraction, d = v.document;
const near = (got,want) => assert(Number.isFinite(got) && Math.abs(got-want) <= 1e-10*Math.max(1,Math.abs(want)), got+' != '+want);
const box = (got,want) => {assert(got);for(const k of ['x','y','width','height']) near(got[k],want[k]);};
for(const t of v.depth) near(a.depthForCamera(d.abstraction.levels,a.referenceWidth(d),t.width),t.want);
for(const t of v.fade) {near(a.rangeOpacity({from:0,through:1},t.depth),t.outgoing);near(a.rangeOpacity({from:2,through:3},t.depth),t.incoming);}
for(const t of v.home) box(a.homeCamera(d,t.vw,t.vh,v.insets),t.want);
for(const t of v.resize) box(a.normalizeCamera(t.view,t.vw,t.vh),t.want);
for(const t of v.mapped) near(a.mappedDepth(t.host,t.anchors),t.want);
for(const t of v.zoom) box(a.zoomCamera(d,t.view,t.factor,t.ax,t.ay,t.vw,t.vh,t.fit),t.want);
for(const t of v.jump) box(a.jumpCamera(d,t.view,t.id,t.vw,t.vh),t.want);
for(const t of v.limits) {const got=a.cameraLimits(d,t.current,t.fit);near(got.min,t.want.min);near(got.max,t.want.max);}
for(const abstraction of [undefined,{version:1,levels:[{id:'one',name:'One',zoom:1}]}]) {
 const doc={...d,abstraction},home=a.homeCamera(doc,800,600),zoomed=a.zoomCamera(doc,home,.8,.5,.5,800,600);
 assert(zoomed.width<home.width);if(abstraction) near(a.depthForCamera(abstraction.levels,a.referenceWidth(doc),zoomed.width),0);
}
assert.equal(a.normalizeCamera(v.resize[0].view,0,1200),null);
for(const t of JSON.parse(fs.readFileSync(process.argv[2],'utf8'))) {
 const got=a.project(t.scene,t.depth,t.reduced);assert.equal(got.length,t.want.length);
 for(let i=0;i<got.length;i++) {assert.equal(got[i].path,t.want[i].path);near(got[i].opacity,t.want[i].opacity);assert.equal(got[i].interactive,t.want[i].interactive);}
}
`
	type sceneVector struct {
		Scene   *AbstractionScene   `json:"scene"`
		Depth   float64             `json:"depth"`
		Reduced bool                `json:"reduced"`
		Want    []ProjectedInstance `json:"want"`
	}
	vectors := []sceneVector{}
	h, c := mappedFixture()
	comp, err := ResolveComposition(h, func(SourceReference) (ResolvedSource, error) { return ResolvedSource{Document: &c}, nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, depth := range []float64{0, .5, 1, 1.3, 1.5, 1.7, 2, 3} {
		for _, reduced := range []bool{false, true} {
			scene := comp.Abstraction()
			vectors = append(vectors, sceneVector{scene, depth, reduced, scene.Project(depth, reduced)})
		}
	}
	raw, _ := json.Marshal(vectors)
	// Windows caps a command line at 32K characters; pass the script and
	// vectors as files instead of arguments.
	dir := t.TempDir()
	scriptPath, vectorsPath := filepath.Join(dir, "parity.js"), filepath.Join(dir, "vectors.json")
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vectorsPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, scriptPath, vectorsPath).CombinedOutput()
	if err != nil {
		t.Fatalf("browser domain parity: %v\n%s", err, out)
	}
	if strings.TrimSpace(string(out)) != "" {
		t.Log(string(out))
	}
}
