package server

import (
	"bytes"
	"context"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestPreparedDirectoryCapturesRealWhiteboardRelationLabelsAndFocus(t *testing.T) {
	ctx := context.Background()
	root, _ := termSaga(t)
	drawing := diagram.Document{Version: 1, Width: 800, Height: 500, Elements: []diagram.Element{
		{ID: "lane", Kind: "group", Shape: "section", Label: "Original lane", Width: 700, Height: 400, Style: "normal"},
		{ID: "owner", Kind: "node", Shape: "rect", Parent: "lane", Label: "Original owner", X: 40, Y: 50, Width: 240, Height: 120, Style: "normal"},
	}}
	publish := func() {
		t.Helper()
		if _, err := requirements.PublishWhiteboard(ctx, root, "test", "architecture", "", "", "Architecture", drawing); err != nil {
			t.Fatal(err)
		}
	}
	publish()
	records, err := requirements.Load(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	story := records.FindStory("sit")
	if story == nil || story.CurrentRevision == nil {
		t.Fatal("native story fixture missing")
	}
	storyTarget := "urn:change-saga:test:story:sit"
	elementTarget := requirements.WhiteboardElementTarget("test", "architecture", "owner")
	if _, err := requirements.AddRelation(root, "test", requirements.AddRelationInput{Feature: "core", ID: "board-explains-story", Type: requirements.RelationExplains, From: elementTarget, To: storyTarget, ToRevision: requirements.ContentPin(storyTarget, story.CurrentRevision.ID), Rationale: "The authored owner element explains the assessment story."}); err != nil {
		t.Fatal(err)
	}
	records, err = requirements.Load(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	document, validation, err := saga.LoadNarrative(root)
	if err != nil || !validation.Valid {
		t.Fatalf("native narrative: %v %#v", err, validation)
	}
	tests, err := quality.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := requirements.LoadWhiteboardMetadata(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	sources := DirectoryPageSources{Document: document, Records: records, Quality: tests, Inventory: requirements.Inventory{SagaID: "test"}, WhiteboardMetadata: metadata, Whiteboards: []DirectoryWhiteboard{{ID: "architecture", Name: "Architecture"}}}
	live := newAppGraph(document, records, tests)
	if live.capturedLinks != nil {
		t.Fatal("live graph acquired captured-link overrides")
	}
	original := live.traceTo(storyTarget).Slides
	if len(original) != 1 || original[0].Title != "Original owner" {
		t.Fatalf("native relation link missing: %+v", original)
	}
	href, err := url.Parse(original[0].Href)
	if err != nil || href.Path != "/technical/whiteboards/architecture" || href.Query().Get("focus") != "lane/owner" {
		t.Fatalf("native focus URL missing: %+v %v", original[0], err)
	}
	captured := mustDirectoryDataset(t, sources)
	content := directoryContent(t, captured, "/features", "all")
	oldSpec, err := NewSurfaceSpec(DirectoryPageRequest("/features", "all"), content, narrativeRenderer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	assertCaptured := func() {
		t.Helper()
		raw, err := content.decode()
		if err != nil {
			t.Fatal(err)
		}
		if raw.Document.Root != "" || raw.Records.Root != "" {
			t.Fatal("captured graph retained source roots")
		}
		trace := raw.appGraph().traceTo(storyTarget).Slides
		if !reflect.DeepEqual(trace, original) {
			t.Fatalf("captured native relation changed: got %+v want %+v", trace, original)
		}
		projected, err := content.directoryContent(ctx, PageStaticReadOnly)
		if err != nil {
			t.Fatal(err)
		}
		if projected.Features.Total != 1 || projected.Features.Rows[0].Cells[0].Href != "/features/core" {
			t.Fatal("source-free native directory projection lost its row")
		}
	}
	assertCaptured()
	// Mutate only the authored label. Recapture must invalidate even though the
	// stable element identity, relation and directory row-set are unchanged.
	drawing.Elements[1].Label = "Updated owner"
	publish()
	recaptured := mustDirectoryDataset(t, sources)
	changed, err := NewSurfaceSpec(DirectoryPageRequest("/features", "all"), directoryContent(t, recaptured, "/features", "all"), narrativeRenderer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if changed.InputFingerprint == oldSpec.InputFingerprint {
		t.Fatal("native relation label change did not invalidate inputs")
	}
	fresh := newAppGraph(document, records, tests)
	if fresh.capturedLinks != nil || fresh.link(elementTarget).Title != "Updated owner" {
		t.Fatal("live nil-map graph no longer resolves the current board")
	}
	if !reflect.DeepEqual(live.traceTo(storyTarget).Slides, original) {
		t.Fatal("existing live graph lost its native per-page snapshot")
	}
	assertCaptured()
	// Change the native focus path too, then delete all selected source files.
	drawing.Elements[0].ID = "moved-lane"
	drawing.Elements[1].Parent = "moved-lane"
	publish()
	if err := os.RemoveAll(filepath.Join(root, requirements.WhiteboardDir, "architecture")); err != nil {
		t.Fatal(err)
	}
	assertCaptured()
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	assertCaptured()
	inputs, err := content.canonicalSurfaceInputs()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(inputs[0].Value, []byte(root)) {
		t.Fatal("temporary source locator entered owned directory inputs")
	}
}
