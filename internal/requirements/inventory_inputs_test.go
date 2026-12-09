package requirements

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestInventoryInputsRoundTripOwnsSynthesizedIDsHeadsDigestAndExactAliases(t *testing.T) {
	root, oldPin, entity := whiteboardFixture(t)
	commitCurrencyFixture(t, root)
	initial, err := LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	old := initial.Pinned(oldPin)
	definition := old.TechnicalDefinition
	definition.Name = "Current jobs"
	if _, err := WriteTechnicalRevision(context.Background(), root, "test", TechnicalWrite{Kind: KindERD, ID: "jobs", Definition: definition}); err != nil {
		t.Fatal(err)
	}
	commitCurrencyFixture(t, root)
	bundle, err := CaptureInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	record := bundle.Inventory.Find(oldPin.Target)
	currentDigest, err := record.CurrentContentDigest()
	if err != nil {
		t.Fatal(err)
	}
	currentPin := DocumentationLink{Target: record.Target, Revision: ContentPin(record.Target, record.CurrentRevision.ID)}
	missing := DocumentationLink{Target: record.Target, Revision: "sha256:" + strings.Repeat("f", 64)}
	missingLegacy := DocumentationLink{Target: record.Target, Revision: record.Target + ":revision:not-saved"}
	pins := []DocumentationLink{oldPin, currentPin, missing, missingLegacy, entity}
	captured, err := bundle.Inventory.CaptureInputs(pins)
	if err != nil {
		t.Fatal(err)
	}
	nativeID, nativeEventID := record.CurrentRevision.ID, record.CurrentLifecycle.ID
	nativeHeads := append([]string{}, record.RevisionHeads...)
	nativeStateHeads := append([]string{}, record.LifecycleHeads...)
	nativeStatus := map[DocumentationLink]string{}
	for _, pin := range pins {
		nativeStatus[pin] = bundle.Inventory.LinkStatus(pin)
	}
	if !strings.HasPrefix(nativeID, "sha256-") || nativeEventID != "current" {
		t.Fatal("fixture did not exercise IDs omitted by authored MarshalJSON")
	}
	encoded, err := json.Marshal(captured)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encoded, []byte(root)) || bytes.Contains(encoded, []byte(filepath.Dir(root))) {
		t.Fatal("capture retained a filesystem locator")
	}
	var owned InventoryInputs
	if err = json.Unmarshal(encoded, &owned); err != nil {
		t.Fatal(err)
	}
	// The captured values must survive mutation of both current and lazily
	// resolved historical native metadata, not just deletion of authored files.
	record.CurrentRevision.Name = "mutated current"
	record.CurrentRevision.Diagram.Elements[0].Label = "mutated diagram"
	record.CurrentLifecycle.State = "retired"
	record.RevisionHeads[0] = "mutated revision head"
	record.LifecycleHeads[0] = "mutated event head"
	saved := record.Revision(oldPin.Revision)
	saved.Name = "mutated saved"
	saved.Directory[0].Target = "mutated saved directory"
	repo := filepath.Dir(root)
	offline := repo + "-offline"
	if err = os.Rename(repo, offline); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(offline, repo)
	restored := owned.Inventory()
	current := restored.Find(oldPin.Target)
	if current.root != "" || current.gitSource != nil || current.historyMu != nil {
		t.Fatal("root/history handle escaped into restored reader")
	}
	if current.CurrentRevision.ID != nativeID || current.CurrentLifecycle.ID != nativeEventID || current.Revisions[0].ID != nativeID || current.Events[0].ID != nativeEventID {
		t.Fatal("synthesized revision/event identities were dropped")
	}
	if !reflect.DeepEqual(current.RevisionHeads, nativeHeads) || !reflect.DeepEqual(current.LifecycleHeads, nativeStateHeads) {
		t.Fatal("native heads changed during round-trip")
	}
	if digest, err := current.CurrentContentDigest(); err != nil || digest != currentDigest {
		t.Fatal("captured current digest changed", digest, err)
	}
	if current.CurrentRevision.Name != "Current jobs" || current.CurrentRevision.Diagram.Elements[0].Label != "Job" || current.CurrentLifecycle.State != "active" {
		t.Fatal("postcapture source mutation changed owned current metadata")
	}
	original := restored.Pinned(oldPin)
	if original == nil || original.Name != "Jobs" || original.Directory[0] != entity {
		t.Fatal("exact saved alias changed or followed current content")
	}
	for _, pin := range pins {
		if restored.LinkStatus(pin) != nativeStatus[pin] {
			t.Fatalf("native pin status changed for %+v: %s vs %s", pin, restored.LinkStatus(pin), nativeStatus[pin])
		}
	}
	for _, pin := range []DocumentationLink{missing, missingLegacy} {
		value, exists := current.historical[pin.Revision]
		if !exists || value != nil || restored.Pinned(pin) != nil {
			t.Fatal("explicit nil/missing alias was dropped or substituted", pin)
		}
	}
	if restored.Pinned(DocumentationLink{Target: record.Target, Revision: "sha256:" + strings.Repeat("e", 64)}) != nil {
		t.Fatal("uncaptured historical pin acquired replacement content")
	}
}

func TestInventoryInputsRootlessAliasesDoNotChangeLiveRevisionLookup(t *testing.T) {
	target := "urn:change-saga:test:component:store"
	pin := target + ":revision:detached"
	revision := &TechnicalRevision{ID: "detached", TechnicalDefinition: TechnicalDefinition{Name: "Exact saved"}}
	live := TechnicalRecord{Target: target, root: t.TempDir(), historical: map[string]*TechnicalRevision{pin: revision}}
	if live.Revision(pin) != nil {
		t.Fatal("additive capture support changed rooted native legacy lookup")
	}
	live.root = ""
	if live.Revision(pin) != revision {
		t.Fatal("rootless exact alias could not be read")
	}
	live.historical[pin] = nil
	if live.Revision(pin) != nil {
		t.Fatal("rootless nil alias selected replacement content")
	}
}
