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
	"github.com/twentyideas/changesaga/internal/currentrecord"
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
	changed.Stories.Relations[0].Binding = fragmentStoryReadBinding(changed.Stories.Relations[0])
	other, e := NewSurfaceSpec(spec.SurfaceRequest, changed, spec.Renderer, nil)
	if e != nil || other.InputFingerprint == spec.InputFingerprint {
		t.Fatal("native status receipt absent from key", e)
	}
	changed.Stories.Relations[0].Currency.From = "missing"
	invalid, e := NewSurfaceSpec(spec.SurfaceRequest, changed, spec.Renderer, nil)
	if e == nil {
		if _, e = (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), invalid); e == nil {
			t.Fatal("mismatched currency receipt produced a descriptor")
		}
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

func TestFragmentWrapperCriterionCarryStaleLegacyAndBorrowedFreeze(t *testing.T) {
	selection, repo, target := fragmentSlideFixture(t)
	root := selection.SagaRoot
	story := "urn:change-saga:visual:story:checkout"
	criteria := []requirements.Criterion{{ID: "kept", Statement: "Kept criterion bytes"}, {ID: "changed", Statement: "Original changed criterion"}}
	if _, e := requirements.ReviseStory(root, "visual", requirements.ReviseStoryInput{Story: story, Title: "Confirmed title", Statement: "Read saved criteria", AcceptanceCriteria: criteria}); e != nil {
		t.Fatal(e)
	}
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "confirmed criterion content")
	records, e := requirements.Load(root, "visual")
	if e != nil {
		t.Fatal(e)
	}
	confirmed := requirements.ContentPin(story, records.FindStory("checkout").CurrentRevision.ID)
	doc, v, e := saga.LoadNarrative(root)
	if e != nil || !v.Valid {
		t.Fatal(e)
	}
	deck := doc.Decks[0]
	item := deck.Slides[0].Items[0].Target
	for _, id := range []string{"kept", "changed"} {
		if _, e = requirements.AddRelation(root, "visual", requirements.AddRelationInput{Feature: "core", ID: "criterion-" + id, Type: requirements.RelationExplains, From: item, To: story + ":criterion:" + id, ToRevision: confirmed, Rationale: "Exact criterion " + id}); e != nil {
			t.Fatal(e)
		}
	}
	// Legacy broad records remain readable even though current writers require
	// precise Item ownership. Use their actual persisted native record shape.
	for id, from := range map[string]string{"legacy-slide": target, "legacy-deck": deck.Target} {
		writeServerJSON(t, filepath.Join(serverFeatureDir(root), "___requirements/relations/"+id+".json"), requirements.Relation{Schema: currentrecord.RelationSchema, Version: requirements.V5RelationVersion, ID: id, Type: requirements.RelationExplains, From: from, To: story, ToRevision: confirmed, Scope: requirements.ScopeSelf, State: requirements.RelationActive, Rationale: "Retained broad " + id, CreatedAt: time.Now().UTC()})
	}
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "exact criteria and legacy broad links")
	criteria[1].Statement = "New changed criterion"
	if _, e = requirements.ReviseStory(root, "visual", requirements.ReviseStoryInput{Story: story, Title: "Current title", Statement: "Read saved criteria", AcceptanceCriteria: criteria}); e != nil {
		t.Fatal(e)
	}
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "current record keeps one criterion and changes another")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	native := nativeWrapper(t, root, target)
	if native.Code != 200 || !strings.Contains(native.Body.String(), "Whole slide") || !strings.Contains(native.Body.String(), "Whole deck") {
		t.Fatalf("legacy native fixture failed: %d %s", native.Code, native.Body.String())
	}
	_, nativeDeckBody, e := (&app{root: root, sourceDir: repo, template: serverTemplate(t)}).decks(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	var deckContent FragmentWrapperDeckContent
	var deckDocument saga.Saga
	var spec SurfaceSpec
	var producer FragmentWrapperSurfaceProducer
	e = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		assets, e := CaptureAssetInventory(ctx, s)
		if e != nil {
			return e
		}
		dataset, e := CaptureSelectedFragmentWrappers(ctx, s, assets)
		if e != nil {
			return e
		}
		borrowed, v, e := saga.LoadNarrative(s.SagaRoot)
		if e != nil || !v.Valid {
			return fmt.Errorf("native fixture: %v", e)
		}
		rawRecords, e := requirements.LoadWithOptions(s.SagaRoot, "visual", requirements.LoadOptions{GitSource: &s.View.SagaGitSource})
		if e != nil {
			return e
		}
		deckContent, e = dataset.DeckContent(ctx, borrowed)
		if e != nil {
			return e
		}
		metadata, e := json.Marshal(borrowed)
		if e != nil {
			return e
		}
		if e = json.Unmarshal(metadata, &deckDocument); e != nil {
			return e
		}
		rawFragment := findFragmentByTarget(borrowed, target)
		captured, e := captureFragmentWrapperStories(borrowed, rawRecords, rawFragment)
		if e != nil {
			return e
		}
		carried, stale := false, false
		for _, r := range captured.Relations {
			switch r.Input.Relation.ID {
			case "criterion-kept":
				carried = r.Currency.Current() && len(r.Currency.CarriedForward) == 1 && r.Currency.CarriedForward[0].Confirmed == confirmed
			case "criterion-changed":
				stale = r.Currency.Status == requirements.CurrencyStale && len(r.Currency.Reasons) > 0
			}
		}
		if !carried || !stale {
			return fmt.Errorf("native current-record receipts did not carry/stale independently: %+v", captured.Relations)
		}
		for n := range dataset.entries {
			if dataset.entries[n].Fragment.Target == target {
				dataset.entries[n].Stories = captured
			}
		}
		producer = dataset.Producer()
		spec, e = producer.DescribeSurface(ctx, s.View, FragmentWrapperRequest(target))
		if e != nil {
			return e
		}
		// Caller records and dataset receipts are borrowed independently of the spec.
		for n := range rawRecords.Relations {
			rawRecords.Relations[n].Rationale = "borrowed edit"
			rawRecords.Relations[n].ToRevision = "sha256:" + strings.Repeat("f", 64)
		}
		rawFragment.Landmarks[0].Label = "borrowed owner edit"
		for n := range captured.Digests {
			captured.Digests[n].Digest = "sha256:" + strings.Repeat("f", 64)
		}
		captured.Inputs[0].Relation.Rationale = "edited dataset relation"
		captured.Relations[0].Currency.Status = requirements.CurrencyInvalid
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	if e = os.RemoveAll(repo); e != nil {
		t.Fatal(e)
	}
	result, e := (SurfacePreparer{Producer: producer}).PrepareSurface(context.Background(), spec)
	if e != nil {
		t.Fatal(e)
	}
	deckView, e := deckContent.nativeDeckView(context.Background(), &deckDocument)
	if e != nil {
		t.Fatal(e)
	}
	var deckRendered bytes.Buffer
	if e = serverTemplate(t).ExecuteTemplate(&deckRendered, "deck-viewer", deckView); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(deckRendered.Bytes(), []byte(nativeDeckBody)) {
		t.Fatal("source-free deck provider lost native carried/stale/legacy currency")
	}
	if !bytes.Equal(result.Body, native.Body.Bytes()) || result.Status != native.Code || result.MediaType != native.Header().Get("Content-Type") {
		t.Fatalf("source-free carried/stale/legacy output mismatch\nnative:%s\nowned:%s", native.Body.String(), result.Body)
	}
}

func TestFragmentWrapperStoryReceiptsRejectMissingDuplicateAndMismatched(t *testing.T) {
	selection, _, target := fragmentSlideFixture(t)
	d, view := captureWrapperFixture(t, selection)
	producer := d.Producer()
	spec, e := producer.DescribeSurface(context.Background(), view, FragmentWrapperRequest(target))
	if e != nil {
		t.Fatal(e)
	}
	mutations := map[string]func(*fragmentWrapperStories){
		"missing observation binding": func(s *fragmentWrapperStories) { s.Relations[0].Binding = "" },
		"modified observation status": func(s *fragmentWrapperStories) { s.Relations[0].Currency.Status = requirements.CurrencyInvalid },
		"missing receipt":             func(s *fragmentWrapperStories) { s.Relations = nil },
		"duplicate receipt":           func(s *fragmentWrapperStories) { s.Relations = append(s.Relations, s.Relations[0]) },
		"missing deck read":           func(s *fragmentWrapperStories) { s.DeckBinding = fragmentStorySelection{} },
		"deck mismatch":               func(s *fragmentWrapperStories) { s.DeckTarget += "other" },
		"owner mismatch":              func(s *fragmentWrapperStories) { s.Owners[0] += "other" },
		"raw identity":                func(s *fragmentWrapperStories) { s.Inputs[0].Relation.ID += "other" },
		"raw type":                    func(s *fragmentWrapperStories) { s.Inputs[0].Relation.Type = requirements.RelationAddresses },
		"raw endpoint":                func(s *fragmentWrapperStories) { s.Inputs[0].Relation.To += "other" },
		"raw scope":                   func(s *fragmentWrapperStories) { s.Inputs[0].Relation.Scope = "subtree" },
		"raw version":                 func(s *fragmentWrapperStories) { s.Inputs[0].Relation.Version++ },
		"raw pin":                     func(s *fragmentWrapperStories) { s.Inputs[0].Relation.ToRevision = "sha256:" + strings.Repeat("f", 64) },
		"raw rationale":               func(s *fragmentWrapperStories) { s.Inputs[0].Relation.Rationale += "different" },
		"receipt pin": func(s *fragmentWrapperStories) {
			s.Relations[0].Input.Relation.ToRevision = "sha256:" + strings.Repeat("f", 64)
		},
		"receipt digest":     func(s *fragmentWrapperStories) { s.Relations[0].Digest = "sha256:" + strings.Repeat("f", 64) },
		"missing digests":    func(s *fragmentWrapperStories) { s.Digests = nil },
		"duplicate digest":   func(s *fragmentWrapperStories) { s.Digests = append(s.Digests, s.Digests[0]) },
		"currency endpoints": func(s *fragmentWrapperStories) { s.Relations[0].Currency.From += "other" },
		"missing currency":   func(s *fragmentWrapperStories) { s.Relations[0].Currency = requirements.RelationCurrency{} },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(spec.OwnedInputs)
			var i fragmentWrapperInputs
			if e := json.Unmarshal(raw, &i); e != nil {
				t.Fatal(e)
			}
			mutate(i.Stories)
			// The same constructor also guards direct miss-time native projection.
			if _, e := newCapturedFragmentStoryDecorator(*i.Stories, fragmentWrapperMetadata(i)); e == nil {
				t.Fatal("invalid native binding accepted by captured constructor")
			}
			if _, e := NewSurfaceSpec(spec.SurfaceRequest, i, spec.Renderer, nil); e == nil {
				t.Fatal("invalid native binding accepted before fingerprint")
			}
		})
	}
}

func TestFragmentWrapperStoryKeyUsesOnlyNativeOutputConsumedValues(t *testing.T) {
	selection, _, target := fragmentSlideFixture(t)
	d, view := captureWrapperFixture(t, selection)
	p := d.Producer()
	spec, e := p.DescribeSurface(context.Background(), view, FragmentWrapperRequest(target))
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(spec.OwnedInputs)
	var i fragmentWrapperInputs
	if e = json.Unmarshal(raw, &i); e != nil {
		t.Fatal(e)
	}
	// Date and request provenance are bound
	// validation facts; the native story rows do not render them.
	i.Stories.Inputs[0].Relation.CreatedAt = i.Stories.Inputs[0].Relation.CreatedAt.Add(time.Hour)
	i.Stories.Inputs[0].Relation.RequestID = "different validation provenance"
	i.Fragment.Path = "unconsumed-package-location"
	i.Fragment.Subtext = "unconsumed fragment metadata"
	i.Slide.Rank++
	i.Landmarks[0].Landmark.Description = "unconsumed landmark description"
	i.Stories.Relations[0].Input = i.Stories.Inputs[0]
	i.Stories.Relations[0].Binding = fragmentStoryReadBinding(i.Stories.Relations[0])
	changed, e := NewSurfaceSpec(spec.SurfaceRequest, i, spec.Renderer, nil)
	if e != nil {
		t.Fatal(e)
	}
	if changed.InputFingerprint != spec.InputFingerprint {
		t.Fatal("unconsumed validation receipt invalidated wrapper body")
	}
	first, e := (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), spec)
	if e != nil {
		t.Fatal(e)
	}
	second, e := (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), changed)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(first.Body, second.Body) {
		t.Fatal("excluded validation facts actually changed native output")
	}
}
