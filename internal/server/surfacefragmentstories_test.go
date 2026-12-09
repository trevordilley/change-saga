package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func fragmentSlideFixture(t *testing.T) (SnapshotSelection, string, string) {
	t.Helper()
	repo := t.TempDir()
	root := filepath.Join(repo, "visual.saga")
	writeEmbeddedSlideFixture(t, root)
	doc, v, e := saga.LoadNarrative(root)
	if e != nil || !v.Valid {
		t.Fatalf("fixture: %v %+v", e, v)
	}
	deck := doc.Decks[0]
	slide := deck.Slides[0]
	if e = os.Remove(filepath.Join(slide.Directory, slide.Entrypoint)); e != nil {
		t.Fatal(e)
	}
	if e = os.Remove(filepath.Join(root, slide.Path)); e != nil {
		t.Fatal(e)
	}
	for _, item := range slide.Items {
		if e = os.Remove(filepath.Join(root, item.Path)); e != nil {
			t.Fatal(e)
		}
	}
	source := diagram.Document{Version: 1, Width: 400, Height: 200, Elements: []diagram.Element{
		{ID: "premise", Kind: "node", Shape: "rect", Label: "Owned", X: 20, Y: 20, Width: 150, Height: 60, Style: "normal", Note: "**Bound note** with a [record](https://example.test/record)."},
		{ID: "unbound", Kind: "node", Shape: "rect", Label: "Extra", X: 220, Y: 20, Width: 150, Height: 60, Style: "normal", Note: "Unbound _note_."},
	}}
	sourceBytes, e := json.Marshal(source)
	if e != nil {
		t.Fatal(e)
	}
	visual, e := diagram.Render(source, diagram.Options{})
	if e != nil {
		t.Fatal(e)
	}
	media, extension := "image/svg+xml", ".svg"
	item := slide.Items[0].ItemManifest
	pin := &saga.DiagramSource{SourceDigest: coderef.DigestBytes(sourceBytes), Renderer: diagram.Renderer}

	assetName, e := saga.SlideAssetFilename(visual, extension)
	if e != nil {
		t.Fatal(e)
	}
	sourceName, e := saga.SlideAssetFilename(sourceBytes, ".json")
	if e != nil {
		t.Fatal(e)
	}
	if pin != nil {
		pin.Source = sourceName
	}
	manifest := slide.SlideManifest
	manifest.Entrypoint, manifest.MediaType = assetName, media
	revision := saga.SlideTransactionRevision{ParentSnapshots: []string{}, RequestID: "wrapper-test", CreatedAt: time.Now().UTC(), Asset: assetName, AssetDigest: coderef.DigestBytes(visual), Slide: manifest, Diagram: pin, Items: []saga.TransactionItem{{Item: item}}}
	revision.Snapshot, e = saga.SlideRevisionSnapshot(revision)
	if e != nil {
		t.Fatal(e)
	}
	writeServerJSON(t, filepath.Join(slide.Directory, saga.SlideTransactionFilename(deck.Target, slide.Target)), saga.SlideTransactionRecord{Version: saga.SlideTransactionVersion, DeckID: deck.ID, SlideID: slide.ID, Current: revision.Snapshot, Revisions: []saga.SlideTransactionRevision{revision}})
	writeServerFile(t, filepath.Join(slide.Directory, assetName), string(visual))
	if pin != nil {
		writeServerFile(t, filepath.Join(slide.Directory, sourceName), string(sourceBytes))
	}
	story, e := requirements.AddStory(root, "visual", requirements.AddStoryInput{Feature: "core", ID: "checkout", Title: "Safe checkout", Statement: "Preserve the cart", AcceptanceCriteria: []requirements.Criterion{{ID: "safe", Statement: "Cart is preserved"}}, RequestID: "story-test"})
	if e != nil {
		t.Fatal(e)
	}
	storyRecords, e := requirements.Load(root, "visual")
	if e != nil {
		t.Fatal(e)
	}
	storyPin := requirements.ContentPin(story.URN, storyRecords.FindStory("checkout").CurrentRevision.ID)
	if _, e = requirements.AddRelation(root, "visual", requirements.AddRelationInput{Feature: "core", ID: "item-story", Type: requirements.RelationExplains, From: slide.Items[0].Target, To: story.URN, ToRevision: storyPin, Rationale: "The exact Item explains checkout."}); e != nil {
		t.Fatal(e)
	}
	serverGit(t, repo, "init", "-q", "-b", "main")
	serverGit(t, repo, "config", "user.name", "Wrapper slide test")
	serverGit(t, repo, "config", "user.email", "wrapper@example.test")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "selected native slide")
	if _, v, e := saga.LoadNarrative(root); e != nil || !v.Valid {
		t.Fatalf("native slide fixture invalid: %v %+v", e, v)
	}
	return SnapshotSelection{SagaRoot: root, SagaRevision: strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD")), Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}}, repo, slide.Target
}

func TestFragmentWrapperNativeNotesItemsStories(t *testing.T) {
	selection, repo, target := fragmentSlideFixture(t)
	native := nativeWrapper(t, selection.SagaRoot, target)
	if native.Code != 200 {
		t.Fatalf("native failed %d %s", native.Code, native.Body.String())
	}
	if !strings.Contains(native.Body.String(), "Safe checkout") {
		t.Fatal("native story fixture not exercised")
	}
	if !strings.Contains(native.Body.String(), "Bound note") || !strings.Contains(native.Body.String(), "Unbound") {
		t.Fatal("native notes fixture not exercised")
	}
	d, view := captureWrapperFixture(t, selection)
	p := d.Producer()
	spec, e := p.DescribeSurface(context.Background(), view, FragmentWrapperRequest(target))
	if e != nil {
		t.Fatal(e)
	}
	i := spec.OwnedInputs.(fragmentWrapperInputs)
	if i.Slide == nil || i.Landmarks[0].Item == nil || i.Stories == nil || len(i.Stories.Relations) != 1 {
		t.Fatal("private Item/source/story metadata lost")
	}
	if e = os.RemoveAll(repo); e != nil {
		t.Fatal(e)
	}
	ready, e := (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), spec)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(ready.Body, native.Body.Bytes()) || ready.Status != native.Code || ready.MediaType != native.Header().Get("Content-Type") || ready.Headers[0].Value != native.Header().Get("Cache-Control") {
		t.Fatalf("native detached slide parity failed\nnative: %s\nowned: %s", native.Body.String(), ready.Body)
	}
	if e = validateImmutablePage(context.Background(), ready.Body); e != nil {
		t.Fatalf("native Item/story wrapper read-only control contract: %v", e)
	}
	// An ordinary request cannot silently claim this private slide identity.
	for _, entry := range d.entries {
		if saga.IsOrdinaryNarrativeFragment(&entry.Fragment) {
			t.Fatal("nonordinary metadata was reclassified as prose")
		}
	}
	raw, _ := json.Marshal(i)
	var changed fragmentWrapperInputs
	if e = json.Unmarshal(raw, &changed); e != nil {
		t.Fatal(e)
	}
	changed.Stories.Relations[0].Currency.Status = requirements.CurrencyStale
	other, e := NewSurfaceSpec(spec.SurfaceRequest, changed, spec.Renderer, nil)
	if e != nil || other.InputFingerprint == spec.InputFingerprint {
		t.Fatal("native status receipt absent from key", e)
	}
	changed.Stories.Relations[0].Currency.From = "missing"
	invalid, e := NewSurfaceSpec(spec.SurfaceRequest, changed, spec.Renderer, nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), invalid); e == nil {
		t.Fatal("mismatched currency receipt produced a descriptor")
	}
}

func TestFragmentWrapperOriginalHistoryStoryReceiptAndMissingPin(t *testing.T) {
	selection, repo, target := fragmentSlideFixture(t)
	records, e := requirements.Load(selection.SagaRoot, "visual")
	if e != nil {
		t.Fatal(e)
	}
	current := records.FindStory("checkout").CurrentRevision
	// Keep the relation's exact old saved story pin. Native history must judge
	// the old obligation using the original object reader while files are selected.
	if _, e = requirements.ReviseStory(selection.SagaRoot, "visual", requirements.ReviseStoryInput{Story: "urn:change-saga:visual:story:checkout", Title: "Revised checkout", Statement: current.Statement, AcceptanceCriteria: current.AcceptanceCriteria}); e != nil {
		t.Fatal(e)
	}
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "revised current story with retained exact pin")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	native := nativeWrapper(t, selection.SagaRoot, target)
	if native.Code != 200 || !strings.Contains(native.Body.String(), `data-status="stale"`) {
		t.Fatalf("native historical fixture not stale: %d %s", native.Code, native.Body.String())
	}
	d, view := captureWrapperFixture(t, selection)
	p := d.Producer()
	spec, e := p.DescribeSurface(context.Background(), view, FragmentWrapperRequest(target))
	if e != nil {
		t.Fatal(e)
	}
	i := spec.OwnedInputs.(fragmentWrapperInputs)
	if i.Stories.Relations[0].Currency.Status != requirements.CurrencyStale {
		t.Fatal("selected original-history currency lost")
	}
	// Required source pins fail explicitly, with no descriptor or substitute SVG.
	e = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		assets, e := CaptureAssetInventory(ctx, s)
		if e != nil {
			return e
		}
		doc, v, e := saga.LoadNarrative(s.SagaRoot)
		if e != nil || !v.Valid {
			return fmt.Errorf("fixture invalid: %v", e)
		}
		fragment := findFragmentByTarget(doc, target)
		if e = os.Remove(filepath.Join(fragment.Directory, fragment.Diagram.Source)); e != nil {
			return e
		}
		if _, e = CaptureSelectedFragmentWrappers(ctx, s, assets); e == nil {
			return errors.New("missing required structured source pin accepted")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	if e = os.RemoveAll(repo); e != nil {
		t.Fatal(e)
	}
	ready, e := (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), spec)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(ready.Body, native.Body.Bytes()) {
		t.Fatal("saved original history receipt changed after cleanup")
	}
}
