package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

var narrativeTestRenderer = fragmentcache.Renderer{ID: "native-test", FormatVersion: 1}

func narrativeInputFixture(t *testing.T) (*saga.Saga, fragmentcache.Surface, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "capture.saga")
	dir := filepath.Join(root, "___features", "core.feature", "story.fragment")
	writeServerFile(t, filepath.Join(root, "saga.json"), `{"version":5,"id":"capture","title":"Capture","source":{"repository":"https://example.test/app.git"}}`)
	writeServerFeature(t, root)
	writeServerFile(t, filepath.Join(dir, "fragment.json"), `{"version":2,"id":"story","title":"Story","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeServerFile(t, filepath.Join(dir, "content.md"), "A captured story.\n")
	writeServerFile(t, filepath.Join(dir, "___landmarks", "mark.landmark", "landmark.json"), `{"version":2,"id":"mark","label":"Mark","selector":{"type":"text","exact":"captured","prefix":"A ","suffix":" story."}}`)
	document, validation, err := saga.LoadNarrative(root)
	if err != nil || !validation.Valid {
		t.Fatalf("load narrative: %v, %#v", err, validation)
	}
	return document, fragmentcache.Surface{Target: saga.FragmentTarget("capture", "story"), Representation: "narrative-html", Version: 1}, dir
}

func mustCaptureNarrative(t *testing.T, document *saga.Saga, surface fragmentcache.Surface) capturedNarrativeInputs {
	t.Helper()
	got, err := captureNarrativeInputs(document, surface.Target, surface, narrativeTestRenderer)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestNarrativeInputEveryTypedFieldChangesKey(t *testing.T) {
	document, surface, _ := narrativeInputFixture(t)
	base := mustCaptureNarrative(t, document, surface).Inputs
	// Region/element/heading fields and hotspots are deliberately fingerprinted
	// in full even though live validators disallow some combinations on prose.
	base.Landmarks[0].Hotspot = &saga.LandmarkRegion{X: .1, Y: .2, Width: .3, Height: .4}
	key, err := narrativeInputKey(base, surface, narrativeTestRenderer)
	if err != nil {
		t.Fatal(err)
	}
	changes := map[string]func(*saga.NarrativeFragmentInputs){
		"id":               func(v *saga.NarrativeFragmentInputs) { v.ID += "-new" },
		"target":           func(v *saga.NarrativeFragmentInputs) { v.Target += "-new" },
		"title":            func(v *saga.NarrativeFragmentInputs) { v.Title += " new" },
		"media":            func(v *saga.NarrativeFragmentInputs) { v.MediaType = "text/plain" },
		"entrypoint":       func(v *saga.NarrativeFragmentInputs) { v.Entrypoint = "other.md" },
		"code":             func(v *saga.NarrativeFragmentInputs) { v.HasCode = true },
		"body":             func(v *saga.NarrativeFragmentInputs) { v.Body[0] = 'Z' },
		"landmark-target":  func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Target += "-new" },
		"landmark-id":      func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].ID += "-new" },
		"landmark-label":   func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Label += " new" },
		"landmark-code":    func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].HasCode = true },
		"selector-type":    func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Selector.Type = "heading" },
		"selector-element": func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Selector.ElementID = "element" },
		"selector-heading": func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Selector.HeadingID = "heading" },
		"selector-exact":   func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Selector.Exact += " new" },
		"selector-prefix":  func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Selector.Prefix += " new" },
		"selector-suffix":  func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Selector.Suffix += " new" },
		"selector-x":       func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Selector.X = .1 },
		"selector-y":       func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Selector.Y = .1 },
		"selector-width":   func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Selector.Width = .1 },
		"selector-height":  func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Selector.Height = .1 },
		"hotspot-x":        func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Hotspot.X += .1 },
		"hotspot-y":        func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Hotspot.Y += .1 },
		"hotspot-width":    func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Hotspot.Width += .1 },
		"hotspot-height":   func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Hotspot.Height += .1 },
		"hotspot-absence":  func(v *saga.NarrativeFragmentInputs) { v.Landmarks[0].Hotspot = nil },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			encoded, _ := json.Marshal(base)
			var value saga.NarrativeFragmentInputs
			if err := json.Unmarshal(encoded, &value); err != nil {
				t.Fatal(err)
			}
			change(&value)
			selectedSurface := surface
			selectedSurface.Target = value.Target
			got, err := narrativeInputKey(value, selectedSurface, narrativeTestRenderer)
			if err != nil || got == key {
				t.Fatalf("field edit did not change key: %s, %v", got, err)
			}
		})
	}
	for _, config := range []struct {
		surface  fragmentcache.Surface
		renderer fragmentcache.Renderer
	}{
		{fragmentcache.Surface{Target: base.Target, Representation: "other", Version: 1}, narrativeTestRenderer},
		{fragmentcache.Surface{Target: base.Target, Representation: surface.Representation, Version: 2}, narrativeTestRenderer},
		{surface, fragmentcache.Renderer{ID: "other", FormatVersion: 1}},
		{surface, fragmentcache.Renderer{ID: narrativeTestRenderer.ID, FormatVersion: 2}},
	} {
		got, err := narrativeInputKey(base, config.surface, config.renderer)
		if err != nil || got == key {
			t.Fatalf("config edit did not change key: %s, %v", got, err)
		}
	}
}

func TestNarrativeInputSameSizeMtimeAndPostcaptureEdits(t *testing.T) {
	document, surface, dir := narrativeInputFixture(t)
	first := mustCaptureNarrative(t, document, surface)
	bodyPath := filepath.Join(dir, "content.md")
	info, err := os.Stat(bodyPath)
	if err != nil {
		t.Fatal(err)
	}
	writeServerFile(t, bodyPath, "A captured story.!")
	if err := os.Chtimes(bodyPath, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	newInfo, err := os.Stat(bodyPath)
	if err != nil || info.Size() != newInfo.Size() || !info.ModTime().Equal(newInfo.ModTime()) {
		t.Fatalf("fixture stats differ: %v", err)
	}
	// Keep the cached selector valid while changing no metadata.
	second := mustCaptureNarrative(t, document, surface)
	if first.Key == second.Key {
		t.Fatal("same-size/same-mtime edit reused a key")
	}
	writeServerFile(t, bodyPath, "gone")
	if string(first.Inputs.Body) != "A captured story.\n" || string(second.Inputs.Body) != "A captured story.!" {
		t.Fatal("later edit changed captured body")
	}
	key, err := narrativeInputKey(first.Inputs, surface, narrativeTestRenderer)
	if err != nil || key != first.Key {
		t.Fatalf("owned value/key pair changed: %v", err)
	}
}

func TestNarrativeInputBoundedCaptureBypassesEditsAndFailures(t *testing.T) {
	for _, failure := range []string{"stable", "edit", "validation", "read"} {
		t.Run(failure, func(t *testing.T) {
			document, surface, dir := narrativeInputFixture(t)
			calls := 0
			capture := func(root, id string, selected *saga.Fragment) (saga.NarrativeFragmentInputs, saga.Validation, error) {
				calls++
				value, validation, err := saga.CaptureNarrativeFragment(root, id, selected)
				if calls == 1 {
					switch failure {
					case "edit":
						writeServerFile(t, filepath.Join(dir, "content.md"), "A captured story.\nChanged.\n")
					case "validation":
						writeServerFile(t, filepath.Join(dir, "fragment.json"), `{invalid`)
					case "read":
						if err := os.RemoveAll(dir); err != nil {
							t.Fatal(err)
						}
					}
				}
				return value, validation, err
			}
			got, err := captureNarrativeInputsWith(document, surface.Target, surface, narrativeTestRenderer, capture)
			if failure == "stable" {
				if err != nil || calls != 2 || len(got.Inputs.Body) == 0 || got.Key == "" {
					t.Fatalf("stable capture must return paired values after two observations: %#v, %v, calls %d", got, err, calls)
				}
				return
			}
			if err == nil || calls != 2 || !reflect.DeepEqual(got, capturedNarrativeInputs{}) {
				t.Fatalf("capture must bypass with no usable key: %#v, %v, calls %d", got, err, calls)
			}
		})
	}
}

func TestNarrativeInputLandmarksMarkersAndEmptyEntrypoint(t *testing.T) {
	document, surface, dir := narrativeInputFixture(t)
	previous := mustCaptureNarrative(t, document, surface).Key
	checkChanged := func() {
		t.Helper()
		next := mustCaptureNarrative(t, document, surface).Key
		if next == previous {
			t.Fatal("selected input edit did not change key")
		}
		previous = next
	}
	for _, codeDir := range []string{filepath.Join(dir, saga.CodeDirName), filepath.Join(dir, "___landmarks", "mark.landmark", saga.CodeDirName)} {
		writeServerFile(t, filepath.Join(codeDir, "broken.json"), `{invalid evidence must remain unopened`)
		checkChanged()
		writeServerFile(t, filepath.Join(codeDir, "broken.json"), `different invalid evidence`)
		if got := mustCaptureNarrative(t, document, surface).Key; got != previous {
			t.Fatal("evidence contents entered input key")
		}
		if err := os.RemoveAll(codeDir); err != nil {
			t.Fatal(err)
		}
		checkChanged()
	}
	landmark := filepath.Join(dir, "___landmarks", "extra.landmark")
	writeServerFile(t, filepath.Join(landmark, "landmark.json"), `{"version":2,"id":"extra","label":"Extra","selector":{"type":"text","exact":"captured"}}`)
	checkChanged()
	if err := os.RemoveAll(landmark); err != nil {
		t.Fatal(err)
	}
	checkChanged()
	if err := os.RemoveAll(filepath.Join(dir, "___landmarks")); err != nil {
		t.Fatal(err)
	}
	writeServerFile(t, filepath.Join(dir, "content.md"), "")
	checkChanged()
	writeServerFile(t, filepath.Join(dir, "empty.md"), "")
	writeServerFile(t, filepath.Join(dir, "fragment.json"), `{"version":2,"id":"story","title":"Story","media_type":"text/plain","entrypoint":"content.md"}`)
	checkChanged()
	writeServerFile(t, filepath.Join(dir, "fragment.json"), `{"version":2,"id":"story","title":"Story","media_type":"text/plain","entrypoint":"empty.md"}`)
	checkChanged()
}

func TestNarrativeInputIgnoresCheckoutCommitAndComparisons(t *testing.T) {
	document, surface, _ := narrativeInputFixture(t)
	before := mustCaptureNarrative(t, document, surface)
	repository := filepath.Dir(document.Root)
	serverGit(t, repository, "init")
	serverGit(t, repository, "config", "user.email", "capture@example.test")
	serverGit(t, repository, "config", "user.name", "Capture Test")
	serverGit(t, repository, "add", ".")
	serverGit(t, repository, "commit", "-m", "narrative")
	firstCommit := serverGit(t, repository, "rev-parse", "HEAD")
	writeServerFile(t, filepath.Join(repository, "source.go"), "package unrelated\n")
	serverGit(t, repository, "add", "source.go")
	serverGit(t, repository, "commit", "-m", "unrelated source")
	if firstCommit == serverGit(t, repository, "rev-parse", "HEAD") {
		t.Fatal("source commit did not change")
	}
	if after := mustCaptureNarrative(t, document, surface); after.Key != before.Key {
		t.Fatal("source commit invalidated prose")
	}
	other := filepath.Join(t.TempDir(), "different-checkout", "copied.saga")
	if err := os.CopyFS(other, os.DirFS(document.Root)); err != nil {
		t.Fatal(err)
	}
	application := &app{root: other, sourceDir: repository, comparisonLoader: func(context.Context) (*reviewSnapshot, error) {
		t.Fatal("capture opened comparison")
		return nil, fmt.Errorf("comparison forbidden")
	}}
	document = application.narrativeDocument(context.Background())
	if document == nil {
		t.Fatal("relocated narrative did not load")
	}
	// No records/requirements or comparison service is needed by capture.
	writeServerFile(t, filepath.Join(other, "___stories", "broken.story", "story.json"), `{invalid unrelated record`)
	after := mustCaptureNarrative(t, document, surface)
	if after.Key != before.Key || application.cache.builds != 0 {
		t.Fatal("placement or unrelated record invalidated capture")
	}
	encoded, err := json.Marshal(after.Inputs)
	if err != nil || strings.Contains(string(encoded), other) || strings.Contains(string(encoded), repository) {
		t.Fatalf("absolute checkout path in inputs: %s, %v", encoded, err)
	}
}
