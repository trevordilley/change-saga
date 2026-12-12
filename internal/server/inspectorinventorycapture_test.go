package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestInspectorInventoryFilteredCaptureKeepsNativeDTO(t *testing.T) {
	root, _ := technicalFixture(t)
	inv, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"urn:change-saga:test:component:store", "urn:change-saga:test:system:flags", "urn:change-saga:test:component:absent"} {
		pins := []saga.DocumentationLink{{Target: target, Revision: requirements.ContentPin(target, "r1")}}
		// The pre-optimization native contract: resolve the full pin closure,
		// detach the full inventory, then keep only consumed target records.
		closure := append([]saga.DocumentationLink{}, pins...)
		seen := map[saga.DocumentationLink]bool{}
		targets := map[string]bool{}
		for i := 0; i < len(closure); i++ {
			pin := closure[i]
			if seen[pin] {
				continue
			}
			seen[pin] = true
			targets[pin.Target] = true
			if rev := inv.Pinned(pin); rev != nil {
				closure = append(closure, technicalRevisionPins(*rev, pin.Target)...)
			}
		}
		want, err := inv.CaptureInputs(closure)
		if err != nil {
			t.Fatal(err)
		}
		filtered := want.Records[:0]
		for _, row := range want.Records {
			if targets[row.Record.Target] {
				filtered = append(filtered, row)
			}
		}
		want.Records = filtered
		got, err := captureInspectorInventory(&inv, pins, false, target)
		if err != nil {
			t.Fatal(err)
		}
		a, _ := json.Marshal(want)
		b, _ := json.Marshal(got)
		if !bytes.Equal(a, b) {
			t.Fatalf("inspector DTO changed for %s", target)
		}
	}
}

func BenchmarkInspectorInventoryCommittedSaga(b *testing.B) {
	root, commit := os.Getenv("CHANGE_SAGA_BENCH_SAGA"), os.Getenv("CHANGE_SAGA_BENCH_COMMIT")
	if root == "" || commit == "" {
		b.Skip("set exact committed Saga source")
	}
	ns := fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "github.com/trevordilley/change-saga"}
	selection := SnapshotSelection{SagaRoot: root, SagaRevision: commit, Repository: ns, SourceRepository: filepath.Dir(root), SourceRevision: commit, SourceNamespace: ns}
	err := readResolvedPublicationSnapshot(b.Context(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		doc, _, err := s.loadNarrative(ctx)
		if err != nil {
			return err
		}
		captured, err := s.loadInventory(ctx, doc.Manifest.ID)
		if err != nil {
			return err
		}
		inv := &captured.Inventory
		for _, record := range inv.Records {
			if record.CurrentRevision == nil {
				continue
			}
			pins := []saga.DocumentationLink{{Target: record.Target, Revision: requirements.ContentPin(record.Target, record.CurrentRevision.ID)}}
			b.Run("capture", func(b *testing.B) {
				var got requirements.InventoryInputs
				b.ReportAllocs()
				for b.Loop() {
					var err error
					got, err = captureInspectorInventory(inv, pins, false, record.Target)
					if err != nil {
						b.Fatal(err)
					}
				}
				data, err := json.Marshal(got)
				if err != nil {
					b.Fatal(err)
				}
				b.Logf("inventory=%d selected=%d target=%s dto=%s", len(inv.Records), len(got.Records), record.Target, fragmentcache.DigestOutput(data))
			})
			return nil
		}
		return fmt.Errorf("no committed current technical record")
	})
	if err != nil {
		b.Fatal(err)
	}
}
