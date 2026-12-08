package requirements

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/twentyideas/changesaga/internal/currentrecord"
)

func TestSavedWhiteboardOutsideGitRetainsNestedInventorySource(t *testing.T) {
	root, pin, _ := whiteboardFixture(t)
	commitCurrencyFixture(t, root)
	saved, err := PublishWhiteboard(context.Background(), root, "test", "erd", "", "", "Original", boardDocument(pin))
	if err != nil {
		t.Fatal(err)
	}
	digest, err := WhiteboardContentDigest(*saved)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := LoadResolvedWhiteboard(root, "test", "erd", digest)
	if err != nil {
		t.Fatal(err)
	}
	commitCurrencyFixture(t, root)
	inventory, err := LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	def := inventory.Pinned(pin).TechnicalDefinition
	doc := *def.Diagram
	doc.Elements = append(doc.Elements[:0:0], doc.Elements...)
	doc.Elements[0].Note = "New detail"
	def.Diagram = &doc
	updated, err := WriteTechnicalRevision(context.Background(), root, "test", TechnicalWrite{Kind: KindERD, ID: "jobs", Definition: def})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PublishWhiteboard(context.Background(), root, "test", "erd", "", "", "Selected", boardDocument(DocumentationLink{Target: pin.Target, Revision: updated.ContentDigest})); err != nil {
		t.Fatal(err)
	}
	selected := commitCurrencyFixture(t, root)
	archive := filepath.Join(t.TempDir(), "selected.saga")
	if err := os.CopyFS(archive, os.DirFS(root)); err != nil {
		t.Fatal(err)
	}
	// The ordinary extracted-root reader cannot rediscover the historical DB.
	if _, err := LoadResolvedWhiteboard(archive, "test", "erd", digest); err == nil {
		t.Fatal("archive unexpectedly discovered Git history")
	}
	if _, err := PublishWhiteboard(context.Background(), root, "test", "erd", "", "", "Future", boardDocument(DocumentationLink{Target: pin.Target, Revision: updated.ContentDigest})); err != nil {
		t.Fatal(err)
	}
	future := commitCurrencyFixture(t, root)
	source := currentrecord.GitSource{Repository: filepath.Dir(root), SagaPath: filepath.Base(root), Commit: selected}
	actual, err := LoadResolvedWhiteboardWithOptions(archive, "test", "erd", digest, LoadOptions{GitSource: &source})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actual.SVG, expected.SVG) {
		t.Fatal("historical board or nested inventory pin followed newer content")
	}
	futureBoard, err := LoadWhiteboard(root, "test", "erd", "")
	if err != nil {
		t.Fatal(err)
	}
	futurePin, _ := WhiteboardContentDigest(*futureBoard)
	if _, err := LoadWhiteboardWithOptions(archive, "test", "erd", futurePin, LoadOptions{GitSource: &source}); err == nil {
		t.Fatalf("selected %s read later board at %s", selected, future)
	}
}
