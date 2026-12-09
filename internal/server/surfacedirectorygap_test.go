package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/testfixture"
)

func directoryCommittedCurrentGapFixture(t *testing.T) (string, string) {
	t.Helper()
	root, repo := termSaga(t)
	if _, err := testfixture.WriteERDWhiteboardFixture(context.Background(), root, repo); err != nil {
		t.Fatal(err)
	}
	doc := diagram.Document{Version: 1, Width: 400, Height: 200, Elements: []diagram.Element{{ID: "old", Kind: "node", Shape: "rect", Label: "Old", Width: 200, Height: 100, Style: "normal"}}}
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "old-notes", "", "", "Original archive name", doc); err != nil {
		t.Fatal(err)
	}
	for _, write := range []requirements.WhiteboardMetadataWrite{{Operation: "rename", ID: "data-model", Name: "Metadata model"}, {Operation: "rename", ID: "old-notes", Name: "Archived metadata"}, {Operation: "archive", ID: "old-notes"}} {
		if _, err := requirements.UpdateWhiteboardMetadata(context.Background(), root, "test", write); err != nil {
			t.Fatal(err)
		}
	}
	writeServerFile(t, serverBoardCurrentPath(root, "data-model"), `{}`)
	writeServerFile(t, serverBoardCurrentPath(root, "old-notes"), `{}`)
	commitServerDocumentation(t, root)
	return root, repo
}
func directoryGapSelection(root string) SnapshotSelection {
	return SnapshotSelection{SagaRoot: root, SagaRevision: "HEAD", Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/a.git"}}
}

func TestPreparedDirectoryCurrentWhiteboardGapMatchesNativeDiscovery(t *testing.T) {
	root, repo := directoryCommittedCurrentGapFixture(t)
	native, err := (&app{root: root, sourceDir: repo}).whiteboardDocuments("test")
	if err != nil {
		t.Fatal(err)
	}
	if len(native) != 1 || native[0].ID != "data-model" || native[0].Name != "Metadata model" || native[0].Note != "This whiteboard could not be opened." {
		t.Fatalf("native current discovery fixture changed: %+v", native)
	}
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	diagnostic := (&app{root: root, sourceDir: repo}).makeNamedWhiteboardView(inventory, "data-model", "")
	if diagnostic == nil || diagnostic.Note == "" || diagnostic.Visual != "" {
		t.Fatal("native malformed-current board did not remain diagnostic")
	}
	var dataset *DirectoryDataset
	var borrowed string
	err = ReadSelectedSnapshot(context.Background(), directoryGapSelection(root), func(ctx context.Context, selected SelectedSnapshot) error {
		borrowed = selected.SagaRoot
		var err error
		dataset, err = CaptureSelectedDirectories(ctx, selected)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(borrowed); !os.IsNotExist(err) {
		t.Fatal("selected capture root survived")
	}
	content := directoryContent(t, dataset, "/technical/erd", "")
	raw, err := content.decode()
	if err != nil {
		t.Fatal(err)
	}
	var active []whiteboardDocumentView
	archived := false
	for _, row := range directoryWhiteboardDocuments(raw) {
		if !row.Archived {
			active = append(active, row)
		} else if row.ID == "old-notes" {
			archived = row.Name == "Archived metadata" && row.Note == "This whiteboard could not be opened."
		}
	}
	if !reflect.DeepEqual(active, native) || !archived {
		t.Fatalf("current gap/title/archive semantics changed: active=%+v native=%+v archived=%v", active, native, archived)
	}
	stored, err := content.TechnicalInlineSelection()
	if err != nil {
		t.Fatal(err)
	}
	if stored.WhiteboardID != "data-model" {
		t.Fatal("optional current gap erased its native role selection")
	}
	// The native diagnostic is raw note metadata; the existing shared peer
	// contract composes it without inventing a successful canvas or another shell.
	renders, reads := 0, 0
	peer := directoryInlineTestContent{Raw: strings.ReplaceAll(diagnostic.Note, root, "[selected source]"), Selection: stored, Renders: &renders, Reads: &reads}
	joined, err := content.WithTechnicalInline(peer)
	if err != nil {
		t.Fatal(err)
	}
	page, err := joined.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	if page.Technical.DataModel.Whiteboard.Note != peer.Raw || page.Technical.DataModel.Whiteboard.Visual != "" || page.Technical.DataModel.Entities == nil || len(page.Technical.DataModel.Documents) == 0 {
		t.Fatal("native gap was promoted to a visual or removed the readable directory")
	}
	producer := dataset.PageProducerWithInline(func(context.Context, CapturedViewContext, DirectoryPageArgs) (PageShellData, error) {
		return PageShellData{SagaID: "test", ShellVersion: "owned"}, nil
	}, func(_ context.Context, _ CapturedViewContext, _ DirectoryPageArgs, selection DirectoryTechnicalInlineSelection) (PageShellContent, error) {
		if selection != stored {
			t.Fatal("inline selection changed")
		}
		return peer, nil
	})
	for _, request := range PageShellRepresentations(DirectoryPageRequest("/technical/erd", ""), PageStaticReadOnly) {
		spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
		if err != nil {
			t.Fatal(err)
		}
		body, err := producer.RenderSurface(context.Background(), spec)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body.Body), "data-whiteboard-note") || !strings.Contains(string(body.Body), "data-technical-erd-documents") {
			t.Fatal("native directory/diagnostic body missing", request.Representation)
		}
	}
	foundArchived := false
	if err := dataset.EnumerateDirectoryDetails(context.Background(), func(selection DirectoryDetailSelection) error {
		foundArchived = foundArchived || selection.Kind == DirectoryWhiteboardDetail && selection.ID == "old-notes"
		return nil
	}); err != nil || !foundArchived {
		t.Fatal("archived direct reading identity was lost", err)
	}
}

func TestPreparedDirectoryCurrentGapKeepsRequiredFailuresFatal(t *testing.T) {
	for _, kind := range []string{"metadata", "inventory", "cancelled", "exact-object"} {
		t.Run(kind, func(t *testing.T) {
			root, _ := directoryCommittedCurrentGapFixture(t)
			selection := directoryGapSelection(root)
			switch kind {
			case "metadata":
				writeServerFile(t, filepath.Join(root, requirements.WhiteboardDir, requirements.WhiteboardMetadataName), `{}`)
				commitServerDocumentation(t, root)
			case "inventory":
				inventory, err := requirements.LoadInventory(root, "test")
				if err != nil {
					t.Fatal(err)
				}
				for _, record := range inventory.Records {
					if record.CurrentRevision != nil && record.CurrentRevision.Visual != nil {
						if err := os.Remove(filepath.Join(root, requirements.TechnicalPath(record.Kind, record.Identity.ID), filepath.FromSlash(record.CurrentRevision.Visual.Path))); err != nil {
							t.Fatal(err)
						}
						break
					}
				}
				commitServerDocumentation(t, root)
			case "cancelled":
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				dataset, err := CaptureSelectedDirectories(ctx, SelectedSnapshot{SagaRoot: root})
				if !errors.Is(err, context.Canceled) || dataset != nil {
					t.Fatal("cancellation became an optional row", err)
				}
				return
			case "exact-object":
				selection.RequiredSagaCommits = []string{strings.Repeat("f", 40)}
			}
			called := false
			err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
				called = true
				dataset, err := CaptureSelectedDirectories(ctx, selected)
				if err == nil || dataset != nil {
					t.Fatal("required error became successful optional discovery", kind)
				}
				return err
			})
			if err == nil || kind == "exact-object" && called {
				t.Fatal("required selected-state failure used fallback", kind, err)
			}
		})
	}
}
