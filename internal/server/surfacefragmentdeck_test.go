package server

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Structural compile check, without importing the core worker's draft type.
var _ interface {
	SurfaceInputs
	nativeDeckView(context.Context, *saga.Saga) (*sectionView, error)
} = FragmentWrapperDeckContent{}

func TestFragmentWrapperDeckContentNativeParityOwnedReceiptsAndKeys(t *testing.T) {
	selection, repo, _ := fragmentSlideFixture(t)
	doc, v, e := saga.LoadNarrative(selection.SagaRoot)
	if e != nil || !v.Valid {
		t.Fatal(e)
	}
	// The shared native body projection baseline includes native story rows;
	// provider must neither reevaluate them after cleanup nor decorate twice.
	_, nativeRoot, err := (&app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t)}).decks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var content FragmentWrapperDeckContent
	var owned saga.Saga
	e = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		assets, e := CaptureAssetInventory(ctx, s)
		if e != nil {
			return e
		}
		dataset, e := CaptureSelectedFragmentWrappers(ctx, s, assets)
		if e != nil {
			return e
		}
		document, v, e := saga.LoadNarrative(s.SagaRoot)
		if e != nil || !v.Valid {
			return e
		}
		content, e = dataset.DeckContent(ctx, document)
		if e != nil {
			return e
		}
		raw, e := json.Marshal(document)
		if e != nil {
			return e
		}
		return json.Unmarshal(raw, &owned)
	})
	if e != nil {
		t.Fatal(e)
	}
	values, e := content.canonicalSurfaceInputs()
	if e != nil {
		t.Fatal(e)
	}
	if len(values) < 2 {
		t.Fatal("deck provider omitted raw metadata or fragment preimage")
	}
	// Unrelated narrative facts are outside the finite native deck metadata.
	ignored := owned
	ignored.Manifest.Title = "different outer title"
	if _, e = fragmentDeckMetadata(&ignored); e != nil {
		t.Fatal(e)
	}
	if e = os.RemoveAll(repo); e != nil {
		t.Fatal(e)
	}
	view, e := content.nativeDeckView(context.Background(), &owned)
	if e != nil {
		t.Fatal(e)
	}
	var out bytes.Buffer
	if e = serverTemplate(t).ExecuteTemplate(&out, "deck-viewer", view); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(out.Bytes(), []byte(nativeRoot)) {
		t.Fatalf("owned StaticDeckContent differs from native /decks\nnative:%s\nowned:%s", nativeRoot, out.String())
	}
	// Body identity includes viewer front metadata as well as fragment bodies.
	mutated := content
	var meta saga.Saga
	if e = json.Unmarshal(content.metadata, &meta); e != nil {
		t.Fatal(e)
	}
	meta.Decks[0].Slides[0].Front = []string{"Changed viewer front"}
	mutated.metadata, e = json.Marshal(&meta)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = mutated.canonicalSurfaceInputs(); e == nil {
		t.Fatal("metadata/private fragment mismatch accepted before key")
	}
	changed := owned
	changed.Decks = append([]*saga.Deck{}, owned.Decks...)
	deckCopy := *changed.Decks[0]
	changed.Decks[0] = &deckCopy
	deckCopy.Title = "changed deck"
	if _, e = content.nativeDeckView(context.Background(), &changed); e == nil {
		t.Fatal("mismatched caller deck metadata accepted")
	}
	missing := content
	missing.fragments = nil
	if _, e = missing.canonicalSurfaceInputs(); e == nil {
		t.Fatal("missing owned fragment accepted before fingerprint")
	}
	bad := content
	bad.fragments = append([]fragmentWrapperInputs{}, content.fragments...)
	visual := requirements.InventoryVisualInputs{Target: "urn:change-saga:visual:component:check", Kind: "component", ID: "check", Revision: "saved", Visual: requirements.Visual{Path: "check.svg", MediaType: "image/svg+xml", Digest: coderef.DigestBytes([]byte("expected"))}, Bytes: []byte("mismatch")}
	request := InventoryVisualRequest(visual)
	bad.fragments[0].Assets = append(append([]fragmentWrapperAsset{}, content.fragments[0].Assets...), fragmentWrapperAsset{Kind: request.Kind, Path: request.LogicalPath, Args: request.CanonicalArgs.(AssetArgs), Inputs: AssetSurfaceInputs{Provenance: AssetInventoryVisual, Class: AssetActive, MediaType: "image/svg+xml", InventoryVisual: &visual}})
	if _, e = bad.canonicalSurfaceInputs(); e != nil {
		t.Fatal("deferred native check rendered before key", e)
	}
	if _, e = bad.nativeDeckView(context.Background(), &owned); e == nil {
		t.Fatal("deck provider omitted required native visual check")
	}
	if len(doc.Decks) == 0 {
		t.Fatal("fixture did not exercise native metadata")
	}
}

func TestFragmentWrapperDeckContentMissingCaptureAndEmptyNativeDecks(t *testing.T) {
	document, _, _ := narrativeInputFixture(t)
	empty := &FragmentWrapperDataset{}
	content, e := empty.DeckContent(context.Background(), document)
	if e != nil {
		t.Fatal(e)
	}
	view, e := content.nativeDeckView(context.Background(), document)
	if e != nil || view != nil {
		t.Fatal("native no-deck response must remain empty", e)
	}
	if _, e = (*FragmentWrapperDataset)(nil).DeckContent(context.Background(), document); e == nil {
		t.Fatal("nil captured dataset accepted")
	}
	if _, e = empty.DeckContent(context.Background(), nil); e == nil {
		t.Fatal("nil native metadata accepted")
	}
	selection, _, _ := fragmentSlideFixture(t)
	selectedDoc, v, e := saga.LoadNarrative(selection.SagaRoot)
	if e != nil || !v.Valid {
		t.Fatal(e)
	}
	if _, e = empty.DeckContent(context.Background(), selectedDoc); e == nil {
		t.Fatal("metadata-only deck substituted for owned bodies")
	}
	// A partial page document must not silently erase slides that its native
	// deck models still require.
	selectedDoc.Section = &saga.Section{}
	if _, e = empty.DeckContent(context.Background(), selectedDoc); e == nil {
		t.Fatal("incomplete native deck tree accepted")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = content.nativeDeckView(ctx, document); e == nil {
		t.Fatal("projection cancellation ignored")
	}
}
