package saga

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func narrativeCaptureFixture(t *testing.T) (string, *Fragment) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "capture.saga")
	dir := filepath.Join(root, testFeatureDir, "story.fragment")
	writeTestFile(t, filepath.Join(root, "saga.json"), `{"version":5,"id":"capture","title":"Capture","source":{"repository":"https://example.test/app.git"}}`)
	writeTestFile(t, filepath.Join(dir, "fragment.json"), `{"version":2,"id":"story","title":"Fresh title","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeTestFile(t, filepath.Join(dir, "content.md"), "# Story {#story}\n\nA captured story.\n")
	for _, id := range []string{"zebra", "alpha"} {
		writeTestFile(t, filepath.Join(dir, "___landmarks", id+".landmark", "landmark.json"), `{"version":2,"id":"`+id+`","label":"`+id+`","selector":{"type":"text","exact":"captured"}}`)
		writeTestFile(t, filepath.Join(dir, "___landmarks", id+".landmark", CodeDirName, "broken.json"), "unreadable evidence JSON")
	}
	writeTestFile(t, filepath.Join(dir, CodeDirName, "broken.json"), "unreadable evidence JSON")
	document, validation, err := LoadNarrative(root)
	if err != nil || !validation.Valid {
		t.Fatalf("load narrative: %v, %#v", err, validation)
	}
	return root, document.Section.Fragments[0]
}

func TestFragmentCaptureRecapturesSelectedPackageWithoutEvidence(t *testing.T) {
	root, selected := narrativeCaptureFixture(t)
	selected.Title, selected.HasCode = "stale title", false
	selected.Landmarks = nil
	before := FullLoadCount()
	got, validation, err := CaptureNarrativeFragment(root, "capture", selected)
	if err != nil || !validation.Valid {
		t.Fatalf("capture: %v, %#v", err, validation)
	}
	if got.Title != "Fresh title" || !got.HasCode || got.ID != "story" || got.Target != FragmentTarget("capture", "story") || got.Entrypoint != "content.md" || string(got.Body) != "# Story {#story}\n\nA captured story.\n" {
		t.Fatalf("capture did not recapture package values: %#v", got)
	}
	if len(got.Landmarks) != 2 || got.Landmarks[0].ID != "alpha" || got.Landmarks[1].ID != "zebra" || !got.Landmarks[0].HasCode || got.Landmarks[0].Target != LandmarkTarget("capture", "story", "alpha") {
		t.Fatalf("landmarks not captured in ID order: %#v", got.Landmarks)
	}
	if FullLoadCount() != before {
		t.Fatal("capture invoked a full load")
	}
	// Editing/deleting the package and the cached model cannot alter the DTO.
	want := string(got.Body)
	if err := os.RemoveAll(selected.Directory); err != nil {
		t.Fatal(err)
	}
	selected.ID, selected.Entrypoint = "changed", "other.md"
	if string(got.Body) != want || got.ID != "story" || got.Entrypoint != "content.md" || got.Landmarks[0].Label != "alpha" {
		t.Fatal("capture retained mutable source state")
	}
}

func TestFragmentCaptureOwnsAllMutableValues(t *testing.T) {
	body := []byte("raw body")
	fragment := &Fragment{Landmarks: []Landmark{{ID: "mark", Selector: LandmarkSelector{Type: "text", Exact: "body"}, Hotspot: &LandmarkRegion{X: .1, Y: .2, Width: .3, Height: .4}}}}
	got := ownNarrativeFragment(fragment, body)
	body[0] = 'X'
	fragment.Landmarks[0].ID = "other"
	fragment.Landmarks[0].Selector.Exact = "changed"
	fragment.Landmarks[0].Hotspot.X = .8
	if string(got.Body) != "raw body" || got.Landmarks[0].ID != "mark" || got.Landmarks[0].Selector.Exact != "body" || got.Landmarks[0].Hotspot.X != .1 {
		t.Fatalf("capture aliases original: %#v", got)
	}
}

func TestFragmentCaptureRejectsUnsupportedAndInvalidInputs(t *testing.T) {
	for _, kind := range []string{"media", "slide", "diagram", "item"} {
		t.Run(kind, func(t *testing.T) {
			root, selected := narrativeCaptureFixture(t)
			switch kind {
			case "media":
				selected.MediaType = "text/html"
			case "slide":
				selected.SlideMeta = &SlideManifest{}
			case "diagram":
				selected.Diagram = &DiagramSource{}
			case "item":
				selected.Landmarks[0].ItemMeta = &ItemManifest{}
			}
			_, _, err := CaptureNarrativeFragment(root, "capture", selected)
			if !errors.Is(err, ErrNarrativeCaptureUnsupported) {
				t.Fatalf("unsupported capture: %v", err)
			}
		})
	}
	for _, kind := range []string{"manifest", "landmark", "missing-body", "changed-id", "hotspot", "media-changed"} {
		t.Run(kind, func(t *testing.T) {
			root, selected := narrativeCaptureFixture(t)
			switch kind {
			case "manifest":
				writeTestFile(t, filepath.Join(selected.Directory, "fragment.json"), `{broken`)
			case "landmark":
				writeTestFile(t, filepath.Join(selected.Directory, "___landmarks", "alpha.landmark", "landmark.json"), `{"version":2,"id":"alpha","label":"bad","selector":{"type":"text","exact":"absent"}}`)
			case "missing-body":
				if err := os.Remove(filepath.Join(selected.Directory, "content.md")); err != nil {
					t.Fatal(err)
				}
			case "changed-id":
				writeTestFile(t, filepath.Join(selected.Directory, "fragment.json"), `{"version":2,"id":"other","media_type":"text/plain","entrypoint":"content.md"}`)
			case "hotspot":
				writeTestFile(t, filepath.Join(selected.Directory, "___landmarks", "alpha.landmark", "landmark.json"), `{"version":2,"id":"alpha","label":"bad","selector":{"type":"text","exact":"captured"},"hotspot":{"x":0,"y":0,"width":1,"height":1}}`)
			case "media-changed":
				writeTestFile(t, filepath.Join(selected.Directory, "fragment.json"), `{"version":2,"id":"story","media_type":"text/html","entrypoint":"content.md"}`)
			}
			got, _, err := CaptureNarrativeFragment(root, "capture", selected)
			if err == nil || !reflect.DeepEqual(got, NarrativeFragmentInputs{}) {
				t.Fatalf("invalid capture returned usable inputs: %#v, %v", got, err)
			}
		})
	}
}
