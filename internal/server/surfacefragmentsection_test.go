package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/saga"
)

func TestFragmentWrapperScopedSectionMatchesNativeDecksAfterCleanup(t *testing.T) {
	selection, repo, target := fragmentSlideFixture(t)
	document, v, e := saga.LoadNarrative(selection.SagaRoot)
	if e != nil || !v.Valid {
		t.Fatal(e)
	}
	deck := document.Decks[0]
	manifest := deck.DeckManifest
	manifest.Overview = &saga.DeckOverview{Subtext: "Captured native overview", Abstract: "Exact **overview** facts", Body: "# Owned deck essay\n\n[Read the Item](annotation:premise)\n\n![Flow](slide:change)", Annotations: []saga.OverviewAnnotation{{ID: "premise", Label: "Surprise evidence", Slide: "change", Item: "premise"}}}
	writeServerJSON(t, filepath.Join(selection.SagaRoot, deck.Path), manifest)
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "authored native deck overview")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	native := httptest.NewRecorder()
	newMux(&app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t)}).ServeHTTP(native, httptest.NewRequest(http.MethodGet, "/decks", nil))
	if native.Code != 200 || native.Header().Get("Cache-Control") != "no-cache" || native.Header().Get("ETag") == "" {
		t.Fatalf("native /decks contract: %d %v %s", native.Code, native.Header(), native.Body.String())
	}
	for _, want := range []string{"Captured native overview", "Surprise evidence", "Safe checkout", "Bound note", "data-frame-src=", "data-slide-front", "The implementation path is explicit."} {
		if !strings.Contains(native.Body.String(), want) {
			t.Fatalf("native /decks fixture lacks %s", want)
		}
	}
	var ownedDocument saga.Saga
	ownedFragments := map[string]fragmentWrapperInputs{}
	var dataset *FragmentWrapperDataset
	e = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		assets, e := CaptureAssetInventory(ctx, s)
		if e != nil {
			return e
		}
		dataset, e = CaptureSelectedFragmentWrappers(ctx, s, assets)
		if e != nil {
			return e
		}
		document, v, e := saga.LoadNarrative(s.SagaRoot)
		if e != nil || !v.Valid {
			return e
		}
		raw, e := json.Marshal(document)
		if e != nil {
			return e
		}
		if e = json.Unmarshal(raw, &ownedDocument); e != nil {
			return e
		}
		// JSON intentionally omits private slide/Item/diagram fields. Owned callback
		// inputs restore them without requiring source metadata on the section tree.
		_, slides := splitReportAndDeckSections(document.Section)
		for _, deck := range slides.Children {
			for _, fragment := range deck.Fragments {
				input, e := dataset.FragmentInputs(fragment.Target)
				if e != nil {
					return e
				}
				if input.Slide == nil || input.Diagram == nil || input.Landmarks[0].Item == nil || input.Stories == nil {
					return errors.New("owned native deck fragment lost private inputs")
				}
				if _, e = input.canonicalSurfaceInputs(); e != nil {
					return e
				}
				ownedFragments[fragment.Target] = input
			}
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	// Returning raw inputs never exposes the dataset backing memory.
	borrowed, e := dataset.FragmentInputs(target)
	if e != nil {
		t.Fatal(e)
	}
	borrowed.Body[0] = 'X'
	borrowed.Slide.Takeaway = "borrowed front edit"
	borrowed.Landmarks[0].Item.Body = "borrowed Item edit"
	fresh, e := dataset.FragmentInputs(target)
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Equal(borrowed.Body, fresh.Body) || fresh.Slide.Takeaway == borrowed.Slide.Takeaway || fresh.Landmarks[0].Item.Body == borrowed.Landmarks[0].Item.Body {
		t.Fatal("fragment input accessor aliases dataset")
	}
	if e = os.RemoveAll(repo); e != nil {
		t.Fatal(e)
	}
	_, slides := splitReportAndDeckSections(ownedDocument.Section)
	calls := 0
	root, e := makeSectionViewWithFragments(slides, viewScope{backgroundFrames: true}, func(fragment *saga.Fragment, scope viewScope) (*fragmentView, error) {
		calls++
		input, ok := ownedFragments[fragment.Target]
		if !ok {
			return nil, errors.New("missing owned fragment")
		}
		if !scope.backgroundFrames {
			return nil, errors.New("native background frame scope lost")
		}
		return projectFragmentWrapperWithScope(input, scope)
	})
	if e != nil {
		t.Fatal(e)
	}
	if calls != 1 || root.ChildViews[0].FragmentViews[0].SectionTitle != "Architecture" || !root.ChildViews[0].FragmentViews[0].BackgroundFrame {
		t.Fatal("native private section/front scope was not restored")
	}
	labelDeckRoles(root, &ownedDocument)
	var out bytes.Buffer
	if e = serverTemplate(t).ExecuteTemplate(&out, "deck-viewer", root); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(out.Bytes(), native.Body.Bytes()) {
		t.Fatalf("detached native section projection differs from /decks\nnative: %s\nowned: %s", native.Body.String(), out.String())
	}
	if e = validateImmutablePage(context.Background(), out.Bytes()); e != nil {
		t.Fatal(e)
	}
}

func TestFragmentWrapperSectionProjectionScopeAndErrorPropagation(t *testing.T) {
	f := &saga.Fragment{ID: "scope", Target: saga.FragmentTarget("capture", "scope"), MediaType: "image/png", Entrypoint: "scope.png"}
	root := &saga.Section{ID: "root", Target: "urn:change-saga:capture:section:root", Children: []*saga.Section{{Kind: "chapter", ID: "chapter", Target: saga.ChapterTarget("capture", "chapter"), Fragments: []*saga.Fragment{f}}}}
	calls := 0
	callback := func(fragment *saga.Fragment, scope viewScope) (*fragmentView, error) {
		calls++
		return makeFragmentViewBase(fragment, scope), nil
	}
	view, e := makeSectionViewWithFragments(root, viewScope{summarizeChapters: true, backgroundFrames: true}, callback)
	if e != nil || calls != 0 || !view.ChildViews[0].Deferred {
		t.Fatal("summary traversal invoked fragment projection", e)
	}
	sentinel := errors.New("owned projection failed")
	if _, e = makeSectionViewWithFragments(root, viewScope{}, func(*saga.Fragment, viewScope) (*fragmentView, error) { return nil, sentinel }); !errors.Is(e, sentinel) {
		t.Fatal("callback error was swallowed", e)
	}
	if _, e = makeSectionViewWithFragments(root, viewScope{}, func(*saga.Fragment, viewScope) (*fragmentView, error) {
		return &fragmentView{Fragment: &saga.Fragment{Target: "different"}}, nil
	}); e == nil {
		t.Fatal("different fragment selection accepted")
	}
	if _, e = makeSectionViewWithFragments(root, viewScope{}, func(*saga.Fragment, viewScope) (*fragmentView, error) { return nil, nil }); e == nil {
		t.Fatal("missing fragment projection accepted")
	}
	// The shared native scope helper must preserve deferred descriptors without
	// reading body/notes/stories, as makeFragmentView does for deferred content.
	owned := fragmentWrapperInputs{Fragment: *f, Stories: &fragmentWrapperStories{}}
	deferred, e := projectFragmentWrapperWithScope(owned, viewScope{deferContent: true, backgroundFrames: true})
	if e != nil || !deferred.Deferred || !deferred.BackgroundFrame {
		t.Fatal("native deferred projection changed", e)
	}
}
