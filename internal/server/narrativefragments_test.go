package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/saga"
)

func producerFixture(t *testing.T, overview bool, mediaType, body string) (*saga.Saga, fragmentcache.Surface, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "producer.saga")
	dir := filepath.Join(serverFeatureDir(root), "explanation.fragment")
	if overview {
		dir = filepath.Join(root, "___overview", "pitch.fragment")
	}
	writeServerFile(t, filepath.Join(root, "saga.json"), `{"version":5,"id":"producer","title":"Producer","source":{"repository":"https://example.test/app.git"}}`)
	writeServerFeature(t, root)
	writeServerFile(t, filepath.Join(dir, "fragment.json"), fmt.Sprintf(`{"version":2,"id":"explanation","title":"Explanation","media_type":%q,"entrypoint":"content.txt"}`, mediaType))
	writeServerFile(t, filepath.Join(dir, "content.txt"), body)
	if body != "" {
		writeServerFile(t, filepath.Join(dir, "___landmarks", "mark.landmark", "landmark.json"), `{"version":2,"id":"mark","label":"Marked text","selector":{"type":"text","exact":"captured","prefix":"A ","suffix":" story."}}`)
		// Lazy presence must not parse the evidence or touch its source repository.
		writeServerFile(t, filepath.Join(dir, saga.CodeDirName, "broken.json"), `{invalid evidence`)
		writeServerFile(t, filepath.Join(dir, "___landmarks", "mark.landmark", saga.CodeDirName, "broken.json"), `{invalid evidence`)
		if mediaType == "text/markdown" {
			writeServerFile(t, filepath.Join(dir, "___landmarks", "topic.landmark", "landmark.json"), `{"version":2,"id":"topic","label":"Topic heading","selector":{"type":"heading","heading_id":"topic"}}`)
		}
	}
	document, validation, err := saga.LoadNarrative(root)
	if err != nil || !validation.Valid {
		t.Fatalf("load narrative: %v, %#v", err, validation)
	}
	return document, fragmentcache.Surface{Target: saga.FragmentTarget("producer", "explanation"), Representation: "narrative-html", Version: 1}, dir
}

func TestNarrativeFragmentProducerNativeEquivalence(t *testing.T) {
	for _, overview := range []bool{true, false} {
		for _, mediaType := range []string{"text/markdown", "text/plain"} {
			t.Run(fmt.Sprintf("overview=%t/%s", overview, mediaType), func(t *testing.T) {
				body := "A captured story.\n<escaped>&\n"
				if mediaType == "text/markdown" {
					body = "# Topic {#topic}\n\nA captured story. [Core](urn:change-saga:producer:feature:core)\n"
				}
				document, surface, _ := producerFixture(t, overview, mediaType, body)
				inputs := mustCaptureNarrative(t, document, surface).Inputs
				tmpl := serverTemplate(t)
				var native bytes.Buffer
				if err := tmpl.ExecuteTemplate(&native, "fragment", makeFragmentView(findFragmentByTarget(document, surface.Target), viewScope{})); err != nil {
					t.Fatal(err)
				}
				got, contentType, err := renderNarrativeFragment(tmpl, inputs)
				if err != nil || contentType != "text/html; charset=utf-8" || !bytes.Equal(got, native.Bytes()) {
					t.Fatalf("producer differs from native: content type %q, error %v\ngot: %s\nwant: %s", contentType, err, got, native.Bytes())
				}
				dom := domID(inputs.Target)
				for _, want := range []string{
					`id="` + dom + `"`, `data-target="` + inputs.Target + `"`,
					`data-copy-link="#` + dom + `"`, `href="#` + dom + `--mark"`,
					`data-landmark-anchor="` + dom + `--mark"`, `data-landmark-type="text"`,
					`data-exact="captured"`, `data-prefix="A "`, `data-suffix=" story."`,
					`data-landmark-affordance-template`, `data-target-code-template="diffs-` + dom + `--mark"`,
					`data-history-href="/api/history?target=` + url.QueryEscape(inputs.Target) + `"`,
					`data-target-code-href="/api/target-code?target=` + url.QueryEscape(inputs.Target) + `"`,
					`hx-get="/api/deprecations?compact=1&amp;target=` + url.QueryEscape(inputs.Target) + `&amp;children=1"`,
				} {
					if !bytes.Contains(got, []byte(want)) {
						t.Errorf("missing native markup %q", want)
					}
				}
				if mediaType == "text/markdown" {
					for _, want := range []string{`<h3 id="` + dom + `--topic"`, `id="landmark-meta-` + dom + `--topic"`, `data-heading-id="topic"`, `href="/records/urn:change-saga:producer:feature:core"`} {
						if !bytes.Contains(got, []byte(want)) {
							t.Errorf("missing Markdown markup %q", want)
						}
					}
				} else if !bytes.Contains(got, []byte("<pre class=\"plain\" data-selectable>A captured story.\n&lt;escaped&gt;&amp;\n</pre>")) {
					t.Error("plain text did not preserve native escaping")
				}
			})
		}
	}
}

func TestNarrativeFragmentProducerEmptyBodyEntrypoint(t *testing.T) {
	for _, mediaType := range []string{"text/markdown", "text/plain"} {
		t.Run(mediaType, func(t *testing.T) {
			document, surface, dir := producerFixture(t, true, mediaType, "")
			tmpl := serverTemplate(t)
			first := mustCaptureNarrative(t, document, surface)
			before, _, err := renderNarrativeFragment(tmpl, first.Inputs)
			if err != nil || !bytes.Contains(before, []byte(`<a href="/f/explanation/content.txt">Open file</a>`)) {
				t.Fatalf("empty fallback: %s, %v", before, err)
			}
			var native bytes.Buffer
			if err := tmpl.ExecuteTemplate(&native, "fragment", makeFragmentView(findFragmentByTarget(document, surface.Target), viewScope{})); err != nil || !bytes.Equal(before, native.Bytes()) {
				t.Fatalf("empty native equivalence: %v", err)
			}
			writeServerFile(t, filepath.Join(dir, "nested", "empty file.txt"), "")
			writeServerFile(t, filepath.Join(dir, "fragment.json"), fmt.Sprintf(`{"version":2,"id":"explanation","title":"Explanation","media_type":%q,"entrypoint":"nested/empty file.txt"}`, mediaType))
			second := mustCaptureNarrative(t, document, surface)
			after, _, err := renderNarrativeFragment(tmpl, second.Inputs)
			if err != nil || first.Key == second.Key || bytes.Equal(before, after) || !bytes.Contains(after, []byte(`<a href="/f/explanation/nested/empty%20file.txt">Open file</a>`)) {
				t.Fatalf("entrypoint rename failed to change key and fallback: %s, %v", after, err)
			}
		})
	}
}

func TestNarrativeFragmentProducerUsesOnlyOwnedCapture(t *testing.T) {
	document, surface, dir := producerFixture(t, false, "text/markdown", "# Topic {#topic}\n\nA captured story.\n")
	inputs := mustCaptureNarrative(t, document, surface).Inputs
	tmpl := serverTemplate(t)
	before, _, err := renderNarrativeFragment(tmpl, inputs)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(inputs)
	writeServerFile(t, filepath.Join(dir, "content.txt"), "Changed after capture.")
	writeServerFile(t, filepath.Join(dir, "fragment.json"), `{invalid metadata`)
	for _, remove := range []bool{false, true} {
		if remove {
			if err := os.RemoveAll(document.Root); err != nil {
				t.Fatal(err)
			}
		}
		after, contentType, err := renderNarrativeFragment(tmpl, inputs)
		if err != nil || contentType != "text/html; charset=utf-8" || !bytes.Equal(before, after) {
			t.Fatalf("postcapture edit/removal changed output: %v", err)
		}
		// Mutating one result must not affect subsequent renders or input bytes.
		after[0] = '!'
	}
	afterInputs, _ := json.Marshal(inputs)
	if !bytes.Equal(encoded, afterInputs) {
		t.Fatal("producer modified captured inputs")
	}
}

func TestNarrativeFragmentProducerPreservesRegionViews(t *testing.T) {
	// Prose capture currently rejects regions. Exercise the typed adapter here
	// without widening eligibility, and keep the shared visual controls intact.
	region := saga.LandmarkRegion{X: .1, Y: .2, Width: .3, Height: .4}
	inputs := saga.NarrativeFragmentInputs{
		ID: "regions", Target: saga.FragmentTarget("producer", "regions"),
		MediaType: "text/plain", Entrypoint: "content.txt", Body: []byte("Body"),
		Landmarks: []saga.NarrativeLandmarkInputs{
			{ID: "region", Target: "region-target", Label: "Region", Selector: saga.LandmarkSelector{Type: "region", X: region.X, Y: region.Y, Width: region.Width, Height: region.Height}},
			{ID: "hotspot", Target: "hotspot-target", Label: "Hotspot", Selector: saga.LandmarkSelector{Type: "element", ElementID: "element"}, Hotspot: &region, HasCode: true},
		},
	}
	view := makeNarrativeFragmentView(inputs)
	for _, landmark := range view.LandmarkViews {
		if landmark.Region == nil || *landmark.Region != region {
			t.Fatalf("lost region coordinates: %#v", landmark.Region)
		}
	}
	body, _, err := renderNarrativeFragment(serverTemplate(t), inputs)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"region", "hotspot"} {
		if !bytes.Contains(body, []byte(`data-landmark-visual="`+view.DOMID+`--`+id+`" data-x="0.1" data-y="0.2" data-width="0.3" data-height="0.4"`)) {
			t.Errorf("missing region affordance for %s", id)
		}
	}
}

func TestNarrativeFragmentProducerCleanTemplateError(t *testing.T) {
	failure := errors.New("template failed after prefix")
	tmpl := template.Must(template.New("test").Funcs(template.FuncMap{
		"fail": func() (string, error) { return "", failure },
	}).Parse(`{{define "fragment"}}partial output{{fail}}{{end}}`))
	inputs := saga.NarrativeFragmentInputs{MediaType: "text/plain"}
	body, contentType, err := renderNarrativeFragment(tmpl, inputs)
	if !errors.Is(err, failure) || body != nil || contentType != "" || !strings.Contains(err.Error(), "render narrative fragment") {
		t.Fatalf("failure returned usable output: %q, %q, %v", body, contentType, err)
	}
	body, contentType, err = renderNarrativeFragment(template.New("missing"), inputs)
	if err == nil || body != nil || contentType != "" {
		t.Fatalf("missing template returned usable output: %q, %q, %v", body, contentType, err)
	}
}

func TestNarrativeFragmentProducerRejectsUnsupportedMedia(t *testing.T) {
	tmpl := template.Must(template.New("test").Funcs(template.FuncMap{
		"rendered": func() string {
			t.Fatal("unsupported media reached the fragment template")
			return ""
		},
	}).Parse(`{{define "fragment"}}{{rendered}}{{end}}`))
	for _, mediaType := range []string{"", "text/html", "image/svg+xml", "image/png", "application/json"} {
		t.Run(mediaType, func(t *testing.T) {
			body, contentType, err := renderNarrativeFragment(tmpl, saga.NarrativeFragmentInputs{MediaType: mediaType})
			if !errors.Is(err, saga.ErrNarrativeCaptureUnsupported) || body != nil || contentType != "" {
				t.Fatalf("unsupported media returned usable output: %q, %q, %v", body, contentType, err)
			}
		})
	}
}

func TestNarrativeFragmentProducerPreservesScopedDiskPath(t *testing.T) {
	dir := t.TempDir()
	writeServerFile(t, filepath.Join(dir, "visual.svg"), `<svg viewBox="0 0 1200 640"></svg>`)
	writeServerFile(t, filepath.Join(dir, "source.json"), `{"version":1,"width":100,"height":100,"elements":[{"id":"a","kind":"node","shape":"rect","x":0,"y":0,"width":10,"height":10,"style":"normal","label":"A","note":"Bound note"},{"id":"b","kind":"node","shape":"rect","x":20,"y":0,"width":10,"height":10,"style":"normal","label":"B","note":"Unbound note"}]}`)
	fragment := &saga.Fragment{
		ID: "visual", Target: "visual-target", Directory: dir, Entrypoint: "visual.svg", MediaType: "image/svg+xml",
		Diagram:   &saga.DiagramSource{Source: "source.json"},
		Landmarks: []saga.Landmark{{ID: "mark", Target: "mark-target", Selector: saga.LandmarkSelector{Type: "element", ElementID: "a"}}},
	}
	scope := viewScope{backgroundFrames: true, changes: map[string][]gitdiff.Atom{
		fragment.Target: {{Path: "source.go", Kind: "line", Side: "new", Line: 1, Content: "new"}},
		"mark-target":   {{Path: "source.go", Kind: "line", Side: "new", Line: 1, Content: "new"}},
	}}
	view := makeFragmentView(fragment, scope)
	if !view.Interactive || !view.BackgroundFrame || view.AspectRatio != "1.87500000" || !strings.Contains(view.URL, "?saga_aspect=1.87500000") {
		t.Fatalf("disk-backed SVG view lost frame/aspect behavior: %#v", view)
	}
	if view.ChangeCount != 1 || view.Attached == nil || view.LandmarkViews[0].ChangeCount != 1 || view.LandmarkViews[0].Attached == nil {
		t.Fatal("shared view lost scoped fragment/landmark code")
	}
	if !strings.Contains(string(view.LandmarkViews[0].Note), "Bound note") || len(view.ElementNotes) != 1 || view.ElementNotes[0].ElementID != "b" || !strings.Contains(string(view.ElementNotes[0].Note), "Unbound note") {
		t.Fatal("disk-backed view lost bound/unbound slide notes")
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	scope.deferContent = true
	deferred := makeFragmentView(fragment, scope)
	if !deferred.Deferred || deferred.Interactive || deferred.Attached != nil || len(deferred.LandmarkViews) != 0 {
		t.Fatal("descriptor unexpectedly materialized disk-backed content or code")
	}
}
