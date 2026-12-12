package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
)

func TestWhiteboardIntentWarningsAreReportOnly(t *testing.T) {
	records := requirements.Document{SagaID: "test"}
	for _, state := range []requirements.LifecycleState{requirements.StateProposed, requirements.StateDeferred, requirements.StateRejected, requirements.StateAccepted, requirements.StateRetired} {
		records.Stories = append(records.Stories, requirements.Story{Identity: requirements.StoryIdentity{ID: string(state)}, CurrentLifecycle: &requirements.LifecycleEvent{State: state}})
	}
	story := func(id string) string { return "urn:change-saga:test:story:" + id }
	for _, tc := range []struct {
		intent   string
		ids      []string
		evidence bool
		warn     bool
	}{
		{"implemented", []string{"proposed", "deferred", "rejected"}, false, true},
		{"implemented", []string{"proposed", "accepted"}, false, false},
		{"implemented", []string{"retired"}, false, false},
		{"implemented", nil, false, false},
		{"proposed", []string{"accepted"}, true, true},
		{"proposed", []string{"accepted"}, false, false},
		{"proposed", []string{"accepted", "proposed"}, true, false},
		{"implemented", []string{"missing"}, false, false},
	} {
		i := diagram.Instance{Path: "scope/element", Intent: tc.intent}
		for _, id := range tc.ids {
			i.Stories = append(i.Stories, story(id))
		}
		if tc.evidence {
			i.Element.Evidence = []coderef.Reference{{Path: "app.go"}}
		}
		warnings := whiteboardIntentWarnings(diagram.CompositionDescription{Elements: []diagram.Instance{i}, Connections: []diagram.Instance{i}}, records)
		if (len(warnings) == 1) != tc.warn {
			t.Fatalf("%+v: %+v", tc, warnings)
		}
	}
}
func TestWhiteboardPublishValidatesStoriesAndDescribeFilters(t *testing.T) {
	repo, _ := sourceRepo(t, map[string]string{"app.go": "package app\n"})
	root := filepath.Join(repo, "board.saga")
	run(t, Init, "--repo", repo, "--repository", "https://example.test/acme/app.git", root)
	run(t, Feature, "add", "--id", "core", "--title", "Core", root)
	run(t, Story, "add", "--feature", "core", "--id", "read", "--title", "Read design", "--statement", "The reader can focus a design on a story.", root)
	story := "urn:change-saga:board:story:read"
	doc := diagram.Document{Version: 1, Width: 800, Height: 500, Elements: []diagram.Element{
		{ID: "scope", Kind: "group", Style: "normal", Intent: "implemented"},
		{ID: "node", Parent: "scope", Kind: "node", Shape: "rect", Style: "normal", Width: 200, Height: 100, Label: "Node", Stories: []string{story}},
		{ID: "other", Kind: "node", Shape: "rect", Style: "normal", X: 300, Width: 200, Height: 100, Label: "Other"},
	}}
	file := filepath.Join(t.TempDir(), "board.json")
	publish := func() error {
		data, _ := json.Marshal(doc)
		writeFile(t, file, string(data))
		return Whiteboard(context.Background(), []string{"publish", "--id", "design", "--from", file, root}, &bytes.Buffer{})
	}
	if err := publish(); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"urn:change-saga:other:story:read", "urn:change-saga:board:story:absent"} {
		doc.Elements[1].Stories = []string{target}
		if err := publish(); err == nil {
			t.Fatal("published missing/foreign story", target)
		}
	}
	doc.Elements[1].Stories = []string{story}
	if err := publish(); err != nil {
		t.Fatal(err)
	}
	out := run(t, Whiteboard, "describe", "--id", "design", "--story", story, "--intent", "implemented", root)
	if !strings.Contains(out, "[node] scope/node") || !strings.Contains(out, "intent=implemented stories="+story) || strings.Contains(out, "other [node]") {
		t.Fatal(out)
	}
	check := run(t, Whiteboard, "check", "--id", "design", "--json", root)
	if !strings.Contains(check, `"valid": true`) || !strings.Contains(check, "implemented_only_unbuilt_stories") {
		t.Fatal(check)
	}
	var buffer bytes.Buffer
	if err := Whiteboard(context.Background(), []string{"describe", "--id", "design", "--intent", "accepted", root}, &buffer); err == nil {
		t.Fatal("invalid filter accepted")
	}
}

func TestDiagramDescribeFiltersElementOutline(t *testing.T) {
	root, repo, base, commit, sagaID := newSlideTransactionFixture(t)
	doc := testDiagram()
	story := "urn:change-saga:" + sagaID + ":story:focus"
	for i := range doc.Elements {
		if doc.Elements[i].ID == "worker" {
			doc.Elements[i].Intent = "proposed"
			doc.Elements[i].Stories = []string{story}
		}
	}
	if _, err := ApplySlideTransaction(context.Background(), root, base, repo, diagramSlideRequest(t, repo, base, commit, sagaID, "intent-create", "create", "absent", doc), false); err != nil {
		t.Fatal(err)
	}
	out, err := runDiagram(t, "", "describe", "--slide", "flow", "--story", story, "--intent", "proposed", "--format", "json", root)
	var value SlideDescription
	if err != nil || json.Unmarshal([]byte(out), &value) != nil || value.Diagram == nil || value.Diagram.Total != 1 || value.Diagram.Elements[0].ID != "worker" || len(value.Items) != 1 {
		t.Fatalf("%s: %v", out, err)
	}
	out, err = runDiagram(t, "", "describe", "--slide", "flow", "--intent", "implemented", "--format", "json", root)
	if err != nil || json.Unmarshal([]byte(out), &value) != nil || value.Diagram.Total != 0 || len(value.Items) != 0 {
		t.Fatalf("%s: %v", out, err)
	}
}

func TestWhiteboardConsistencyLoadFailuresAreReportOnly(t *testing.T) {
	root := newAuthoredSaga(t)
	story := addStory(t, root, testFeature, "design").Resource
	doc := diagram.Document{Version: 1, Width: 400, Height: 200, Elements: []diagram.Element{{ID: "node", Kind: "node", Shape: "rect", Style: "normal", Label: "Design", Width: 200, Height: 100, Stories: []string{story}, Intent: "implemented"}}}
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "atomic", "linked", "", "", "Linked", doc); err != nil {
		t.Fatal(err)
	}
	doc.Elements[0].Stories = nil
	doc.Elements[0].Intent = ""
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "atomic", "plain", "", "", "Plain", doc); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, filepath.FromSlash(requirements.StoryPackagePath(testFeature, "design")), "current.json"), "{")
	linked := run(t, Whiteboard, "check", "--id", "linked", "--json", root)
	if !strings.Contains(linked, `"valid": true`) || !strings.Contains(linked, "intent_consistency_unavailable") {
		t.Fatal(linked)
	}
	plain := run(t, Whiteboard, "check", "--id", "plain", "--json", root)
	if !strings.Contains(plain, `"valid": true`) || strings.Contains(plain, "intent_consistency_unavailable") {
		t.Fatal(plain)
	}
}
