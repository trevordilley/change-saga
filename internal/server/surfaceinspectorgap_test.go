package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
)

func inspectorCurrentGapFixture(t *testing.T, saved bool) (string, string, SurfaceRequest) {
	t.Helper()
	root, repo := technicalFixture(t)
	var valid *requirements.WhiteboardRevision
	for _, id := range []string{"broken", "valid"} {
		doc := diagram.Document{Version: 1, Width: 500, Height: 250, Elements: []diagram.Element{{ID: "owner", Kind: "node", Shape: "rect", Label: "Valid owner", Width: 240, Height: 100, Style: "normal", Record: "urn:change-saga:test:feature:core"}}}
		revision, err := requirements.PublishWhiteboard(context.Background(), root, "test", id, "", "", "Reading actions", doc)
		if err != nil {
			t.Fatal(err)
		}
		if id == "valid" {
			valid = revision
		}
	}
	if saved {
		targets := requirements.DeprecationTargets{Root: root, SagaID: "test"}
		pin, err := targets.Pin("urn:change-saga:test:whiteboard:valid", "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := requirements.AddDeprecation(root, "test", requirements.AddDeprecationInput{ID: "saved-reading", DeprecationDefinition: requirements.DeprecationDefinition{Reason: "Preserve an explicitly authored saved reading", Scope: "content", Target: pin}}); err != nil {
			t.Fatal(err)
		}
	}
	// Deliberately malformed authored current content, as in native directory
	// gap regressions. No source schema or loader admission is widened.
	writeServerFile(t, serverBoardCurrentPath(root, "broken"), `{}`)
	commitServerDocumentation(t, root)
	return root, repo, TechnicalInspectorRequest("/api/whiteboard-element", TechnicalInspectorArgs{Board: "valid", ContentDigest: whiteboardContentDigest(*valid), Element: "owner"})
}

func TestPreparedTechnicalInspectorMalformedCurrentGapPreservesOtherCatalog(t *testing.T) {
	root, repo, request := inspectorCurrentGapFixture(t, false)
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	gap := (&app{root: root, sourceDir: repo}).makeNamedWhiteboardView(inventory, "broken", "")
	if gap == nil || gap.Note == "" || gap.Visual != "" {
		t.Fatal("native malformed current board is not a no-actions reading gap")
	}
	native := httptest.NewRecorder()
	newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)}).ServeHTTP(native, httptest.NewRequest("GET", inspectorHref(request), nil))
	if native.Code != 200 {
		t.Fatal("independent native inspector unavailable", native.Code, native.Body.String())
	}
	dataset := captureInspectorTest(t, root)
	validActions := 0
	if err := dataset.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(entry CatalogSurface) error {
		var board string
		switch args := entry.Request.CanonicalArgs.(type) {
		case TechnicalInspectorArgs:
			board = args.Board
		case PinnedCodeArgs:
			board = args.Board
		}
		if board == "broken" {
			t.Fatal("optional malformed current board manufactured element actions")
		}
		if board == "valid" {
			validActions++
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if validActions != 1 {
		t.Fatal("independent valid inspector was lost", validActions)
	}
	producer := dataset.Producer()
	spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	ready, err := (SurfacePreparer{Producer: producer}).PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if ready.Status != native.Code || ready.MediaType != native.Header().Get("Content-Type") || !bytes.Equal(ready.Body, native.Body.Bytes()) {
		t.Fatal("independent native inspector parity changed beside a malformed current gap")
	}
	if len(ready.Headers) != 1 || ready.Headers[0].Value != native.Header().Get("Cache-Control") {
		t.Fatal("independent inspector response metadata changed")
	}
}

func TestPreparedTechnicalInspectorCurrentGapDoesNotHideRequiredSavedDigest(t *testing.T) {
	root, _, request := inspectorCurrentGapFixture(t, true)
	args := request.CanonicalArgs.(TechnicalInspectorArgs)
	dir := filepath.Join(root, requirements.DeprecationPackagePath("saved-reading"))
	record, err := currentrecord.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	var revision requirements.DeprecationRevision
	if err := json.Unmarshal(record.Content, &revision); err != nil {
		t.Fatal(err)
	}
	missing := "sha256:" + strings.Repeat("f", 64)
	revision.Target.ContentDigest, revision.Target.Revision = missing, ""
	record.Content, err = currentrecord.Content(revision)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, currentrecord.Name), data, 0600); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	err = ReadSelectedSnapshot(context.Background(), technicalPreparedSelection(root), func(ctx context.Context, selected SelectedSnapshot) error {
		dataset, err := CaptureSelectedTechnicalInspectors(ctx, selected)
		if err == nil || dataset != nil || !strings.Contains(err.Error(), "required inspector board valid "+missing) {
			t.Fatalf("explicit saved digest was silently treated as optional current gap: %v", err)
		}
		// Direct saved reading also refuses substitution, while the current board
		// still has its original, independently valid content and digest.
		saved := TechnicalInspectorRequest("/api/whiteboard-element", TechnicalInspectorArgs{Board: args.Board, Element: args.Element, ContentDigest: missing, Saved: true})
		spec, err := CaptureSelectedTechnicalInspector(ctx, selected, saved)
		var selection *selectionError
		if !errors.As(err, &selection) || selection.status != 404 || spec.InputFingerprint != "" {
			t.Fatalf("missing saved pin substituted current actions: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPreparedTechnicalInspectorCurrentGapKeepsRequiredFailuresStrict(t *testing.T) {
	for _, failure := range []string{"cancellation", "metadata", "inventory", "object"} {
		t.Run(failure, func(t *testing.T) {
			root, _, _ := inspectorCurrentGapFixture(t, false)
			switch failure {
			case "metadata":
				writeServerFile(t, filepath.Join(root, requirements.WhiteboardDir, requirements.WhiteboardMetadataName), `{}`)
			case "inventory":
				writeServerFile(t, filepath.Join(root, filepath.FromSlash(requirements.TechnicalPath("component", "reader")), currentrecord.Name), `{}`)
			}
			if failure == "metadata" || failure == "inventory" {
				commitServerDocumentation(t, root)
			}
			selection := technicalPreparedSelection(root)
			if failure == "object" {
				selection.RequiredSourceCommits = []string{strings.Repeat("f", 40)}
			}
			visited := false
			err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
				visited = true
				if failure == "cancellation" {
					canceled, cancel := context.WithCancel(ctx)
					cancel()
					dataset, err := CaptureSelectedTechnicalInspectors(canceled, selected)
					if !errors.Is(err, context.Canceled) || dataset != nil {
						t.Fatalf("cancellation was hidden by an optional gap: %v", err)
					}
					return nil
				}
				dataset, err := CaptureSelectedTechnicalInspectors(ctx, selected)
				if err == nil || dataset != nil {
					t.Fatalf("required %s failure was hidden by optional current gap", failure)
				}
				return nil
			})
			if failure == "object" {
				if err == nil || visited || !strings.Contains(err.Error(), "required pin") {
					t.Fatal("required object failure was not preserved", err, visited)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}
