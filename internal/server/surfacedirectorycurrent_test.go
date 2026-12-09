package server

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/testfixture"
)

// Use the real native writer fixture: synthesized current IDs are deliberately
// omitted by authored MarshalJSON and were not exercised by the r1 fixtures.
func TestPreparedDirectoryOwnsNativeCurrentTechnicalIDsAndSingleSelection(t *testing.T) {
	root, repo := termSaga(t)
	if _, err := testfixture.WriteInventoryFixture(context.Background(), root, repo); err != nil {
		t.Fatal(err)
	}
	native, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	var legacyTarget, legacyID, retiredTarget, retiredKind, retiredID string
	for _, record := range native.Records {
		if record.Kind == "component" {
			legacyTarget, legacyID = record.Target, record.Identity.ID
		}
		if record.Kind == "system" {
			retiredTarget, retiredKind, retiredID = record.Target, record.Kind, record.Identity.ID
		}
	}
	if legacyTarget == "" || retiredTarget == "" {
		t.Fatal("fixture has no component")
	}
	if _, err := requirements.SetTechnicalState(root, "test", retiredKind, retiredID, "retired", "retired", "Retired fixture component", nil); err != nil {
		t.Fatal(err)
	}
	// Keep a real legacy peer beside the modern current-format records, after
	// all writers have finished their ordinary normalization work.
	legacyServerTestPackage(t, root, requirements.TechnicalPath("component", legacyID), "record", legacyTarget, requirements.TechnicalSchema("component", "-revision"), requirements.TechnicalSchema("component", "-event"), 5, "r1", "active")
	commitServerDocumentation(t, root)
	type expectedTechnical struct {
		ID, Digest, State, Reason string
		Heads                     []string
	}
	expected := map[string]expectedTechnical{}
	var dataset *DirectoryDataset
	var selection DirectoryTechnicalInlineSelection
	var borrowed string
	var erdDefinition requirements.TechnicalDefinition
	var erdID string
	err = ReadSelectedSnapshot(context.Background(), SnapshotSelection{SagaRoot: root, SagaRevision: "HEAD", Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/a.git"}}, func(ctx context.Context, selected SelectedSnapshot) error {
		borrowed = selected.SagaRoot
		captured, err := requirements.CaptureInventory(selected.SagaRoot, "test", selected.View.SagaGitSource)
		if err != nil {
			return err
		}
		for _, record := range captured.Inventory.Records {
			if record.CurrentRevision == nil || record.CurrentLifecycle == nil {
				t.Fatal("fixture has ambiguous current content")
			}
			digest, err := record.CurrentContentDigest()
			if err != nil {
				return err
			}
			expected[record.Target] = expectedTechnical{ID: record.CurrentRevision.ID, Digest: digest, State: record.CurrentLifecycle.State, Reason: record.CurrentLifecycle.Reason, Heads: append([]string{}, record.RevisionHeads...)}
			if record.Kind == requirements.KindERD {
				erdDefinition, erdID = record.CurrentRevision.TechnicalDefinition, record.Identity.ID
			}
		}
		selection = captureDirectoryTechnicalInline(DirectoryPageSources{Inventory: captured.Inventory})
		dataset, err = CaptureSelectedDirectories(ctx, selected)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(borrowed); !os.IsNotExist(err) {
		t.Fatal("borrowed selected root survived cleanup")
	}
	if selection.SingleTarget == "" || !strings.HasPrefix(selection.SingleRevision, "sha256-") {
		t.Fatalf("fixture did not select one modern native ERD: %+v", selection)
	}
	if expected[legacyTarget].ID != "r1" || expected[legacyTarget].State != "active" || expected[retiredTarget].State != "retired" {
		t.Fatal("legacy/lifecycle preservation fixture changed")
	}
	// Change the real current record, then remove the repository. Restoration
	// must use the owned selected state rather than consulting the new current.
	erdDefinition.Name = "Changed after directory capture"
	visualBytes, err := os.ReadFile(filepath.Join(root, requirements.TechnicalPath(requirements.KindERD, erdID), filepath.FromSlash(erdDefinition.Visual.Path)))
	if err != nil {
		t.Fatal(err)
	}
	updated, err := requirements.WriteTechnicalRevision(context.Background(), root, "test", requirements.TechnicalWrite{Kind: requirements.KindERD, ID: erdID, Definition: erdDefinition, Visual: visualBytes})
	if err != nil {
		t.Fatal(err)
	}
	if updated.ContentDigest == expected[selection.SingleTarget].Digest {
		t.Fatal("fixture did not change current authored content")
	}
	offline := repo + "-offline"
	if err = os.Rename(repo, offline); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(offline, repo)
	content := directoryContent(t, dataset, "/technical/erd", "")
	raw, err := content.decode()
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range raw.Inventory.Records {
		want := expected[record.Target]
		if record.CurrentRevision == nil || record.CurrentRevision.ID != want.ID {
			t.Fatalf("owned current ID for %s = %v; want %s", record.Target, record.CurrentRevision, want.ID)
		}
		if !reflect.DeepEqual(record.RevisionHeads, want.Heads) {
			t.Fatal("owned native revision heads changed", record.Target)
		}
		if len(record.Revisions) != 1 || record.Revisions[0].ID != want.ID {
			t.Fatal("owned native revision list lost its identity", record.Target)
		}
		if record.CurrentLifecycle == nil || record.CurrentLifecycle.State != want.State || record.CurrentLifecycle.Reason != want.Reason {
			t.Fatal("technical lifecycle changed", record.Target)
		}
		if strings.HasPrefix(want.ID, "sha256-") {
			digest, err := record.CurrentContentDigest()
			if err != nil || digest != want.Digest {
				t.Fatal("native current digest no longer resolves from its selected ID", record.Target, err)
			}
		}
	}
	stored, err := content.TechnicalInlineSelection()
	if err != nil {
		t.Fatal(err)
	}
	restored := captureDirectoryTechnicalInline(DirectoryPageSources{Inventory: raw.Inventory, WhiteboardMetadata: raw.Metadata, Whiteboards: raw.Whiteboards})
	if stored != selection || restored != selection {
		t.Fatalf("pre/postdetach native Single selections diverged: before=%+v stored=%+v restored=%+v", selection, stored, restored)
	}
	// Reuse the accepted peer fixture to exercise the actual native composition
	// guard with IDs obtained from the detached technical reader, not hardcoded r1.
	renders, reads := 0, 0
	peer := directoryInlineTestContent{Raw: raw.Inventory.Find(restored.SingleTarget).CurrentRevision.Name, Selection: restored, Renders: &renders, Reads: &reads}
	joined, err := content.WithTechnicalInline(peer)
	if err != nil {
		t.Fatal(err)
	}
	page, err := joined.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	if page.Technical.DataModel.Single == nil || page.Technical.DataModel.Single.Revision != selection.SingleRevision {
		t.Fatal("native directory/technical inline identity was lost")
	}
	peer.Selection.SingleRevision = ""
	refused, err := content.WithTechnicalInline(peer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = refused.pageContent(context.Background(), PageStaticReadOnly); err == nil {
		t.Fatal("native inline mismatch refusal was weakened")
	}
}
