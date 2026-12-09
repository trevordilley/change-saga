package server

import (
	"bytes"
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestPreparedTechnicalInspectorsSavedBoardAndExactSelections(t *testing.T) {
	root, repo, pins := dataModelFixture(t)
	inv, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	pin := pins["report"]
	evidence := inv.Pinned(pin).Code[0]
	doc := diagram.Document{Version: 1, Width: 800, Height: 400, Elements: []diagram.Element{{ID: "subset", Kind: "node", Shape: "rect", Width: 320, Height: 100, Label: "Exact saved selection", Note: "Saved **reader note**", Style: "normal", Documentation: &pin, Selections: []saga.ItemSelection{{ID: "subset", Path: []saga.DocumentationLink{pin}, Evidence: evidence.ID, Code: evidence.Reference}}}}}
	b, err := requirements.PublishWhiteboard(context.Background(), root, "test", "selection", "", "", "Saved selection", doc)
	if err != nil {
		t.Fatal(err)
	}
	oldDigest := whiteboardContentDigest(*b)
	commitServerDocumentation(t, root)
	targets := requirements.DeprecationTargets{Root: root, SagaID: "test"}
	baseline, err := targets.Pin("urn:change-saga:test:whiteboard:selection", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := requirements.AddDeprecation(root, "test", requirements.AddDeprecationInput{ID: "saved-reading", DeprecationDefinition: requirements.DeprecationDefinition{Reason: "Retain direct saved reading", Scope: "content", Target: baseline}}); err != nil {
		t.Fatal(err)
	}
	// The old board and definition survive only through exact original history.
	doc.Elements[0].Label = "Replacement selection"
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "selection", "", "", "Changed selection", doc); err != nil {
		t.Fatal(err)
	}
	definition := inv.Pinned(pin).TechnicalDefinition
	definition.Name = "New report definition"
	resolver, err := coderesolve.New(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	_, err = requirements.WriteTechnicalRevision(context.Background(), root, "test", requirements.TechnicalWrite{Kind: requirements.KindDataEntity, ID: inv.Find(pin.Target).Identity.ID, Definition: definition, Repository: "https://example.test/a.git", Resolver: resolver})
	resolver.Close()
	if err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	requests := []SurfaceRequest{
		TechnicalInspectorRequest("/api/whiteboard-element", TechnicalInspectorArgs{Board: "selection", ContentDigest: oldDigest, Element: "subset", Saved: true}),
		TechnicalInspectorRequest("/api/whiteboard-element", TechnicalInspectorArgs{Board: "selection", ContentDigest: oldDigest, Element: "subset", Saved: true, Panel: "code"}),
		TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: pin.Target, ContentDigest: pin.Revision, Item: requirements.WhiteboardElementTarget("test", "selection", "subset")}),
	}
	mux := newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)})
	var expected [][]byte
	for _, request := range requests {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest("GET", inspectorHref(request), nil))
		if rr.Code != 200 {
			t.Fatalf("native saved selection %d %s", rr.Code, rr.Body.String())
		}
		expected = append(expected, append([]byte{}, rr.Body.Bytes()...))
	}
	dataset := captureInspectorTest(t, root)
	p := dataset.Producer()
	p.Template = serverTemplate(t)
	specs := make([]SurfaceSpec, len(requests))
	for i, request := range requests {
		specs[i], err = p.DescribeSurface(context.Background(), CapturedViewContext{}, request)
		if err != nil {
			t.Fatalf("saved request missing from finite catalog: %s %v", inspectorHref(request), err)
		}
	}
	if specs[1].Kind != SurfacePinnedCode {
		t.Fatal("code panel did not reuse accepted typed request")
	}
	// Complete removal proves no source/history/tree access remains in projection.
	moved := repo + "-offline"
	if err := os.Rename(repo, moved); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(moved, repo)
	for i, spec := range specs {
		ready, err := (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), spec)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(ready.Body, expected[i]) {
			t.Fatalf("saved parity %s\ngot %s\nwant %s", inspectorHref(requests[i]), ready.Body, expected[i])
		}
		if i == 1 && (!bytes.Contains(ready.Body, []byte("Exact saved selection")) || !bytes.Contains(ready.Body, []byte("data-selection-integrity=\"matches\""))) {
			t.Fatal("saved selection label/integrity lost", string(ready.Body))
		}
	}
}

func TestPreparedTechnicalInspectorSelectedAttrsAndHEADRemainPaired(t *testing.T) {
	root, repo := technicalFixture(t)
	commitServerDocumentation(t, root)
	pin := currentServerPin(t, root, "urn:change-saga:test:component:reader")
	request := TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: "urn:change-saga:test:component:reader", ContentDigest: pin})
	selection := technicalPreparedSelection(root)
	selectedCommit := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	selection.SagaRevision = selectedCommit
	var before, after SurfaceSpec
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		var err error
		before, err = CaptureSelectedTechnicalInspector(ctx, s, request)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// Dirty worktree and staged attributes deliberately disagree with selected
	// files/index. A branch advance inside the callback must not change status.
	writeServerFile(t, filepath.Join(repo, ".gitattributes"), "*.go -diff\n")
	serverGit(t, repo, "add", ".gitattributes")
	writeServerFile(t, filepath.Join(repo, ".gitattributes"), "*.go diff=unrelated\n")
	err = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		writeServerFile(t, filepath.Join(repo, "kinds.go"), strings.ReplaceAll(serverKinds, "testtaker", "later_kind"))
		serverGit(t, repo, "add", "kinds.go")
		serverGit(t, repo, "commit", "-qm", "advance original branch after selected roots exist")
		var err error
		after, err = CaptureSelectedTechnicalInspector(ctx, s, request)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if before.InputFingerprint != after.InputFingerprint {
		t.Fatal("original dirty attrs/index or later HEAD changed paired inspector input")
	}
	producer := TechnicalInspectorSurfaceProducer{Template: serverTemplate(t)}
	response, err := producer.RenderSurface(context.Background(), after)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(response.Body, []byte("testtaker")) || bytes.Contains(response.Body, []byte("later_kind")) {
		t.Fatal("original later source substituted saved code")
	}
}

func TestPreparedTechnicalInspectorStoryFactsAreOwned(t *testing.T) {
	root, repo := technicalFixture(t)
	written, err := requirements.AddStory(root, "test", requirements.AddStoryInput{Feature: "core", ID: "inspect", RevisionID: "r1", EventID: "proposed", Title: "Read exact inspector", Statement: "As a reader, I inspect saved facts.", AcceptanceCriteria: []requirements.Criterion{{ID: "exact", Statement: "Saved references stay exact."}}})
	if err != nil {
		t.Fatal(err)
	}
	_ = written
	records, err := requirements.Load(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	story := records.FindStory("inspect")
	if story == nil || len(story.RevisionHeads) != 1 {
		t.Fatal("story fixture")
	}
	inv, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	ref := inv.Find("urn:change-saga:test:component:reader").CurrentRevision.Code[0].Reference
	doc := diagram.Document{Version: 1, Width: 500, Height: 250, Elements: []diagram.Element{{ID: "owner", Kind: "node", Shape: "rect", Width: 240, Height: 100, Style: "normal", Label: "Story owner", Evidence: []coderef.Reference{ref}, CriterionLinks: []saga.CriterionLink{{ID: "explains", Criterion: "urn:change-saga:test:story:inspect:criterion:exact", StoryRevision: story.RevisionHeads[0], Rationale: "Explain the saved reading."}}}}}
	board, err := requirements.PublishWhiteboard(context.Background(), root, "test", "stories", "", "", "Stories", doc)
	if err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	request := TechnicalInspectorRequest("/api/whiteboard-element", TechnicalInspectorArgs{Board: "stories", ContentDigest: whiteboardContentDigest(*board), Element: "owner"})
	dataset := captureInspectorTest(t, root)
	p := dataset.Producer()
	p.Template = serverTemplate(t)
	spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	native := httptest.NewRecorder()
	newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)}).ServeHTTP(native, httptest.NewRequest("GET", inspectorHref(request), nil))
	moved := repo + "-offline"
	if err := os.Rename(repo, moved); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(moved, repo)
	response, err := p.RenderSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"Read exact inspector", "Saved references stay exact.", "Explain the saved reading.", "data-status=\"current\""} {
		if !bytes.Contains(response.Body, []byte(text)) {
			t.Fatalf("owned story fact missing %s: %s", text, response.Body)
		}
	}
	if !bytes.Equal(native.Body.Bytes(), response.Body) {
		t.Fatal(fmt.Sprintf("story parity\ngot %s\nwant %s", response.Body, native.Body.Bytes()))
	}
}

func TestPreparedTechnicalInspectorRejectsSourceContextDriftBeforeKey(t *testing.T) {
	root, repo := technicalFixture(t)
	commitServerDocumentation(t, root)
	pin := currentServerPin(t, root, "urn:change-saga:test:component:reader")
	request := TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: "urn:change-saga:test:component:reader", ContentDigest: pin})
	observed := false
	err := ReadSelectedSnapshot(context.Background(), technicalPreparedSelection(root), func(ctx context.Context, s SelectedSnapshot) error {
		writeServerFile(t, filepath.Join(repo, ".git", "info", "attributes"), "*.go -diff\n")
		defer os.Remove(filepath.Join(repo, ".git", "info", "attributes"))
		spec, err := CaptureSelectedTechnicalInspector(ctx, s, request)
		if err == nil || spec.InputFingerprint != "" {
			return fmt.Errorf("source drift admitted successful spec: %v", err)
		}
		observed = strings.Contains(err.Error(), "changed during selected preparation")
		return nil
	})
	if err != nil || !observed {
		t.Fatal("source environment drift not refused before inspector key", err)
	}
}
