package server

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func directoryStructuredInventoryFixture(t *testing.T) (string, string) {
	t.Helper()
	ctx := context.Background()
	root, repo := termSaga(t)
	if _, err := requirements.AdoptInventoryFormat(root, "test", 2); err != nil {
		t.Fatal(err)
	}
	resolver, err := coderesolve.New(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	defer resolver.Close()
	manifest, err := saga.ReadManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	entity, err := requirements.WriteTechnicalRevision(ctx, root, "test", requirements.TechnicalWrite{Kind: requirements.KindDataEntity, ID: "job", Create: true, Repository: manifest.Source.Repository, Resolver: resolver, Definition: requirements.TechnicalDefinition{Name: "Job", Explanation: "Queued work", Intent: requirements.IntentProposed, Baseline: requirements.BaselineNone}})
	if err != nil {
		t.Fatal(err)
	}
	pin := saga.DocumentationLink{Target: entity.URN, Revision: entity.ContentDigest}
	source := diagram.Document{Version: 1, Width: 400, Height: 200, Elements: []diagram.Element{{ID: "job", Kind: "node", Shape: "rect", Label: "Job", X: 20, Y: 20, Width: 180, Height: 100, Style: "normal"}}}
	if _, err := requirements.WriteTechnicalRevision(ctx, root, "test", requirements.TechnicalWrite{Kind: requirements.KindERD, ID: "jobs", Create: true, Repository: manifest.Source.Repository, Resolver: resolver, Definition: requirements.TechnicalDefinition{Name: "Jobs", Explanation: "Job directory", Directory: []saga.DocumentationLink{pin}, Bindings: []requirements.Binding{{ID: "job", Element: "job", Entity: &pin}}, Diagram: &source}}); err != nil {
		t.Fatal(err)
	}
	return root, repo
}

func TestPreparedDirectorySelectedInventoryDefersAndDeclaresNativeVisualChecks(t *testing.T) {
	ctx := context.Background()
	root, _ := directoryStructuredInventoryFixture(t)
	// A valid native structured fixture becomes source/visual inconsistent while
	// retaining readable schema, pins and the exact original stored SVG bytes.
	dir := filepath.Join(root, requirements.TechnicalPath(requirements.KindERD, "jobs"))
	record, err := currentrecord.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	var content requirements.TechnicalRevision
	if err := json.Unmarshal(record.Content, &content); err != nil {
		t.Fatal(err)
	}
	content.Diagram.Elements[0].Label = "Queue"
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
	if _, err := requirements.LoadInventory(root, "test"); err == nil {
		t.Fatal("native full loader unexpectedly accepted inconsistent structured SVG")
	}
	commitServerDocumentation(t, root)
	selection := SnapshotSelection{SagaRoot: root, SagaRevision: "HEAD", Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/a.git"}}
	var dataset *DirectoryDataset
	var assets *AssetInventory
	var borrowedRoot string
	var contextKey fragmentcache.ContextKey
	err = ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
		borrowedRoot = selected.SagaRoot
		var err error
		dataset, err = CaptureSelectedDirectories(ctx, selected)
		if err != nil {
			return err
		}
		// This is the accepted peer capture/producer, not a second validation path.
		assets, err = CaptureAssetInventory(ctx, selected)
		if err != nil {
			return err
		}
		contextKey, err = selected.View.Snapshot.Key()
		return err
	})
	if err != nil {
		t.Fatalf("directory capture rendered structured SVG before fingerprint: %v", err)
	}
	if _, err := os.Stat(borrowedRoot); !os.IsNotExist(err) {
		t.Fatal("selected extraction unexpectedly survived")
	}
	if len(dataset.visualReads) != 1 {
		t.Fatal("paired inventory consistency closure was discarded")
	}
	request := dataset.visualReads[0]
	var nativeCheck *requirements.InventoryVisualInputs
	for _, asset := range assets.Assets {
		if asset.Inputs.InventoryVisual != nil {
			nativeCheck = asset.Inputs.InventoryVisual
			break
		}
	}
	if nativeCheck == nil {
		t.Fatal("native asset consistency check missing")
	}
	expected := InventoryVisualRequest(*nativeCheck)
	got, _ := request.canonical()
	want, _ := expected.canonical()
	if !bytes.Equal(got, want) {
		t.Fatal("directory invented a visual dependency identity")
	}
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	renders, discoveries := 0, 0
	producer := dataset.PageProducer(PageShellData{SagaID: "test", SagaTitle: "Assessments", ShellVersion: "owned"})
	p := SurfacePreparer{Producer: directoryCountingProducer{SurfaceProducer: producer, renders: &renders, discoveries: &discoveries}, Store: store}
	spec, err := p.DescribeSurface(ctx, CapturedViewContext{}, PageShellRequest(DirectoryPageRequest("/technical/components", ""), RepresentationCore, PageStaticReadOnly))
	if err != nil {
		t.Fatal(err)
	}
	first, err := p.PrepareSurface(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Dependencies) != 1 {
		t.Fatal("completed directory failed to declare its required native check")
	}
	if _, err := p.EnsurePersist(ctx, contextKey, first); err != nil {
		t.Fatal(err)
	}
	hit, err := p.PrepareSurface(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	if renders != 1 || discoveries != 2 || len(hit.Dependencies) != 1 {
		t.Fatal("cache hit lost deferred consistency closure or rerendered the directory")
	}
	assetPreparer := SurfacePreparer{Producer: AssetSurfaceProducer{Inventory: assets}}
	checkSpec, err := assetPreparer.DescribeSurface(ctx, CapturedViewContext{}, hit.Dependencies[0])
	if err != nil {
		t.Fatal(err)
	}
	if checkSpec.InputFingerprint == "" {
		t.Fatal("native check was not fingerprinted before preparation")
	}
	failed, err := assetPreparer.PrepareSurface(ctx, checkSpec)
	if err == nil || !strings.Contains(err.Error(), "structured diagram does not match") || failed.descriptor != nil {
		t.Fatalf("native deferred render consistency was lost: %v", err)
	}
}
