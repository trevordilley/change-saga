package requirements

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/currentrecord"
)

func TestInventoryVisualCaptureDefersNativeRenderConsistency(t *testing.T) {
	root, _, _ := whiteboardFixture(t)
	bundle, err := CaptureInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	captures := bundle.Visuals
	native, err := LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := json.Marshal(bundle.Inventory)
	if err != nil {
		t.Fatal(err)
	}
	expectedMetadata, err := json.Marshal(native)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(metadata, expectedMetadata) {
		t.Fatal("captured metadata changed the native inventory projection")
	}
	wrapper, err := CaptureInventoryVisuals(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	x, _ := json.Marshal(captures)
	y, _ := json.Marshal(wrapper)
	if !bytes.Equal(x, y) {
		t.Fatal("visual-only compatibility API changed native checks")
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
	deferred, err := CaptureInventory(root, "test")
	if err != nil {
		t.Fatalf("capture rendered before fingerprint: %v", err)
	}
	if deferred.Inventory.Find("urn:change-saga:test:erd:jobs").CurrentRevision.Diagram.Elements[0].Label != "Changed source" {
		t.Fatal("raw native metadata was not returned with its check")
	}
	if err := deferred.Visuals[0].ValidateRendered(); err == nil {
		t.Fatal("preparation discarded native source/visual consistency check")
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if err := captures[0].ValidateRendered(); err != nil {
		t.Fatalf("owned native inputs reopened source: %v", err)
	}
}

func TestInventoryCaptureRejectsInvalidStructuredSourceClosure(t *testing.T) {
	root, _, entity := whiteboardFixture(t)
	captured, err := CaptureInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	if captured.Inventory.Find(entity.Target) == nil || len(captured.Visuals) != 1 {
		t.Fatal("native metadata/consistency closure was incomplete")
	}
	if err := os.RemoveAll(filepath.Join(root, TechnicalPath(KindDataEntity, "job"))); err != nil {
		t.Fatal(err)
	}
	broken, err := CaptureInventory(root, "test")
	if err == nil {
		t.Fatal("captured a structured visual with missing pinned source")
	}
	if len(broken.Inventory.Records) != 0 || len(broken.Visuals) != 0 {
		t.Fatal("invalid capture returned successful-looking partial metadata/checks")
	}
}

func TestCaptureInventoryVisualCurrentAndSavedPinsKeepExactBytesAndDiagnostics(t *testing.T) {
	root, oldPin, entity := whiteboardFixture(t)
	commitCurrencyFixture(t, root)
	initial, err := CaptureInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	old, err := CaptureInventoryVisual(root, &initial.Inventory, oldPin.Target, oldPin.Revision)
	if err != nil {
		t.Fatal(err)
	}
	next := initial.Inventory.Pinned(oldPin).TechnicalDefinition
	next.Diagram.Elements[0].Label = "New job"
	updated, err := WriteTechnicalRevision(context.Background(), root, "test", TechnicalWrite{Kind: KindERD, ID: "jobs", Definition: next})
	if err != nil {
		t.Fatal(err)
	}
	commitCurrencyFixture(t, root)
	native, err := CaptureInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	current, err := CaptureInventoryVisual(root, &native.Inventory, oldPin.Target, updated.ContentDigest)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(old.Bytes, current.Bytes) || old.Visual.Digest == current.Visual.Digest {
		t.Fatal("fixture failed to change current visual bytes")
	}
	inputs, err := native.Inventory.CaptureInputs([]DocumentationLink{oldPin, {Target: oldPin.Target, Revision: updated.ContentDigest}, entity})
	if err != nil {
		t.Fatal(err)
	}
	rootless := inputs.Inventory()
	saved, err := CaptureInventoryVisual(root, &rootless, oldPin.Target, oldPin.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(saved.Bytes, old.Bytes) || saved.Visual != old.Visual || saved.Composition == nil {
		t.Fatal("saved visual followed current input or dropped deferred native consistency")
	}
	if err = saved.ValidateRendered(); err != nil {
		t.Fatal(err)
	}
	if err = current.ValidateRendered(); err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(root, TechnicalPath(KindERD, "jobs"), filepath.FromSlash(old.Visual.Path))
	if err = os.Remove(oldPath); err != nil {
		t.Fatal(err)
	}
	refused, err := CaptureInventoryVisual(root, &rootless, oldPin.Target, oldPin.Revision)
	if err == nil || !strings.Contains(err.Error(), "required visual "+oldPin.Target+" "+old.Visual.Path) || len(refused.Bytes) != 0 || refused.Composition != nil {
		t.Fatal("missing saved visual lost its native diagnostic or substituted current data", err)
	}
	if stillCurrent, err := CaptureInventoryVisual(root, &rootless, oldPin.Target, updated.ContentDigest); err != nil || !bytes.Equal(stillCurrent.Bytes, current.Bytes) {
		t.Fatal("missing historical visual damaged independent current content", err)
	}
	if err = os.WriteFile(oldPath, current.Bytes, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = CaptureInventoryVisual(root, &rootless, oldPin.Target, oldPin.Revision); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatal("saved path containing current SVG bytes was accepted", err)
	}
	// Source mutation and complete repository removal cannot affect deferred
	// consistency work that owns the complete original source/visual closure.
	native.Inventory.Find(oldPin.Target).CurrentRevision.Diagram.Elements[0].Label = "Mutated native metadata"
	repo := filepath.Dir(root)
	offline := repo + "-offline"
	if err = os.Rename(repo, offline); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(offline, repo)
	if err = saved.ValidateRendered(); err != nil {
		t.Fatal("saved native check reopened source", err)
	}
	if err = current.ValidateRendered(); err != nil {
		t.Fatal("current native check reopened source", err)
	}
}
