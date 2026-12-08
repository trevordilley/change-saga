package requirements

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/twentyideas/changesaga/internal/currentrecord"
)

func TestInventoryVisualCaptureDefersNativeRenderConsistency(t *testing.T) {
	root, _, _ := whiteboardFixture(t)
	captures, err := CaptureInventoryVisuals(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	if len(captures) != 1 || captures[0].Composition == nil {
		t.Fatal("structured native input not captured")
	}
	if err := captures[0].ValidateRendered(); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, TechnicalPath(KindERD, "jobs"))
	record, err := currentrecord.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	var content TechnicalRevision
	if err := json.Unmarshal(record.Content, &content); err != nil {
		t.Fatal(err)
	}
	content.Diagram.Elements[0].Label = "Changed source"
	record.Content, err = currentrecord.Content(content)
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
	if _, err := LoadInventory(root, "test"); err == nil {
		t.Fatal("native validation accepted mismatched SVG")
	}
	deferred, err := CaptureInventoryVisuals(root, "test")
	if err != nil {
		t.Fatalf("capture rendered before fingerprint: %v", err)
	}
	if err := deferred[0].ValidateRendered(); err == nil {
		t.Fatal("preparation discarded native source/visual consistency check")
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if err := captures[0].ValidateRendered(); err != nil {
		t.Fatalf("owned native inputs reopened source: %v", err)
	}
}
