package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

// FragmentWrapperDeckContent implements the core's structural StaticDeckContent
// contract without owning route/response metadata. All reads finish at capture;
// native view construction and exactly one decoration happen only on a miss.
type FragmentWrapperDeckContent struct {
	metadata       []byte
	fragments      []fragmentWrapperInputs
	items          []fragmentWrapperDeckItem
	initialTargets []string
}

type fragmentWrapperDeckItem struct {
	Target  string
	HasCode bool
}

var _ SurfaceInputs = FragmentWrapperDeckContent{}

// DeckContent must run inside the selected callback, with the same narrative
// document used for the native deck metadata. It consumes the existing owned
// fragment dataset, never a second native renderer, resolver or source tree.
func (d *FragmentWrapperDataset) DeckContent(ctx context.Context, document *saga.Saga) (FragmentWrapperDeckContent, error) {
	if e := ctx.Err(); e != nil {
		return FragmentWrapperDeckContent{}, e
	}
	if d == nil {
		return FragmentWrapperDeckContent{}, fmt.Errorf("deck content requires captured fragment dataset")
	}
	metadata, e := fragmentDeckMetadata(document)
	if e != nil {
		return FragmentWrapperDeckContent{}, e
	}
	var native saga.Saga
	if e = json.Unmarshal(metadata, &native); e != nil {
		return FragmentWrapperDeckContent{}, e
	}
	content := FragmentWrapperDeckContent{metadata: metadata}
	content.initialTargets = fragmentDeckInitialTargets(document)

	for _, deck := range document.DocumentationDecks() {
		for _, slide := range deck.Slides {
			for _, item := range slide.Items {
				content.items = append(content.items, fragmentWrapperDeckItem{item.Target, item.HasCode})
			}
		}
	}
	seen := map[string]bool{}
	var failure error
	productWalkSections(&native, func(section *saga.Section) {
		if failure != nil {
			return
		}
		for _, fragment := range section.Fragments {
			if seen[fragment.Target] {
				failure = fmt.Errorf("duplicate native deck fragment %s", fragment.Target)
				return
			}
			seen[fragment.Target] = true
			owned, e := d.FragmentInputs(fragment.Target)
			if e != nil {
				failure = e
				return
			}
			if _, e = owned.canonicalSurfaceInputs(); e != nil {
				failure = e
				return
			}
			selected := findFragmentByTarget(document, fragment.Target)
			if selected == nil || selected.HasCode != owned.HasCode || !sameFragmentStoryValue(selected.SlideMeta, owned.Slide) || !sameFragmentStoryValue(selected.Diagram, owned.Diagram) || len(selected.Landmarks) != len(owned.Landmarks) {
				failure = fmt.Errorf("native deck private fragment metadata mismatch")
				return
			}
			for n, item := range selected.Landmarks {
				if item.Target != owned.Landmarks[n].Landmark.Target || item.HasCode != owned.Landmarks[n].HasCode || !sameFragmentStoryValue(item.ItemMeta, owned.Landmarks[n].Item) {
					failure = fmt.Errorf("native deck private Item metadata mismatch")
					return
				}
			}
			content.fragments = append(content.fragments, owned)
		}
	})
	if failure != nil {
		return FragmentWrapperDeckContent{}, failure
	}
	if _, e = content.canonicalSurfaceInputs(); e != nil {
		return FragmentWrapperDeckContent{}, e
	}
	return content, ctx.Err()
}

// Scheduler hints use the reader's existing semantic first-use entry. They
// are not part of native rendering inputs and never manufacture dependencies.
func fragmentDeckInitialTargets(document *saga.Saga) []string {
	var targets []string
	initialDecks := document.DocumentationDecks()
	// The reader's top-level Onboarding entry is the native first-use path.
	// Implementation decks can precede it in the general documentation list.
	if len(document.Onboarding) > 0 {
		initialDecks = document.Onboarding
	}
	for _, deck := range initialDecks {
		targets = append(targets, deck.Target)
		if len(deck.Slides) > 0 {
			targets = append(targets, deck.Slides[0].Target)
		}
		break
	}

	return targets
}

// Native deck traversal and overviews use only this finite metadata slice.
// JSON drops filesystem/history locators; private fragment state is separately
// owned in fragmentWrapperInputs. Authorship receipts do not enter body keys.
func fragmentDeckMetadata(document *saga.Saga) ([]byte, error) {
	if document == nil || document.Section == nil {
		return nil, fmt.Errorf("deck projection requires paired native document")
	}
	_, root := splitReportAndDeckSections(document.Section)
	native := saga.Saga{Manifest: saga.Manifest{ID: document.Manifest.ID}, Section: root, Decks: document.DocumentationDecks()}
	encoded, e := json.Marshal(native)
	if e != nil {
		return nil, e
	}
	var owned saga.Saga
	if e = json.Unmarshal(encoded, &owned); e != nil {
		return nil, e
	}
	productWalkSections(&owned, func(section *saga.Section) {
		section.Path = ""
		for _, fragment := range section.Fragments {
			fragment.Path = ""
			fragment.Code = nil
		}
	})
	for _, deck := range owned.Decks {
		deck.Path = ""
		for _, slide := range deck.Slides {
			slide.Path = ""
			slide.AuthoringSnapshot = ""
			slide.AuthoringHeads = nil
			slide.AuthoringConflict = false
			for _, item := range slide.Items {
				item.Path = ""
			}
		}
	}
	return json.Marshal(owned)
}

func (c FragmentWrapperDeckContent) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	var document saga.Saga
	if len(c.metadata) == 0 {
		return nil, fmt.Errorf("deck content missing native metadata")
	}
	if e := json.Unmarshal(c.metadata, &document); e != nil {
		return nil, e
	}
	byTarget := map[string]fragmentWrapperInputs{}
	for _, input := range c.fragments {
		if _, ok := byTarget[input.Fragment.Target]; ok {
			return nil, fmt.Errorf("duplicate owned native deck fragment")
		}
		byTarget[input.Fragment.Target] = input
	}
	models := map[string]*saga.Slide{}
	for _, deck := range document.Decks {
		for _, slide := range deck.Slides {
			models[slide.Target] = slide
		}
	}
	var failure error
	seen := map[string]bool{}
	productWalkSections(&document, func(section *saga.Section) {
		for _, fragment := range section.Fragments {
			input, ok := byTarget[fragment.Target]
			model := models[fragment.Target]
			if seen[fragment.Target] || !ok || model == nil || !sameFragmentStoryValue(input.Slide, &model.SlideManifest) || input.Fragment.ID != fragment.ID || input.Fragment.Title != fragment.Title || input.Fragment.MediaType != fragment.MediaType || input.Fragment.Entrypoint != fragment.Entrypoint {
				failure = fmt.Errorf("missing or mismatched owned native deck fragment")
				return
			}
			seen[fragment.Target] = true
		}
	})
	if failure != nil {
		return nil, failure
	}
	if len(seen) != len(c.fragments) || len(seen) != len(models) {
		return nil, fmt.Errorf("missing or unexpected owned native deck fragments")
	}
	if e := c.restoreDeckItems(&document); e != nil {
		return nil, e
	}
	// The metadata owns viewer fronts, deck/Item overview fields and order. Native
	// wrapper input values own actual bodies/notes/statuses and validate receipts.
	metadata, e := json.Marshal(struct {
		Document json.RawMessage
		Items    []fragmentWrapperDeckItem
	}{c.metadata, c.items})
	if e != nil {
		return nil, e
	}
	values := []fragmentcache.InputValue{{Name: "native-owned-deck-metadata-v2", Value: metadata}}
	for n, input := range c.fragments {
		raw, e := input.canonicalSurfaceInputs()
		if e != nil {
			return nil, e
		}
		for _, value := range raw {
			values = append(values, fragmentcache.InputValue{Name: fmt.Sprintf("native-owned-deck-fragment/%d/%s", n, value.Name), Value: value.Value})
		}
	}
	return values, nil
}

// The native narrative loader keeps code presence separate from lazy evidence.
// The deck model's private bit must survive independently of fragment landmarks.
func (c FragmentWrapperDeckContent) restoreDeckItems(document *saga.Saga) error {
	landmarks := map[string]bool{}
	for _, fragment := range c.fragments {
		for _, landmark := range fragment.Landmarks {
			landmarks[landmark.Landmark.Target] = landmark.HasCode
		}
	}
	states := map[string]bool{}
	for _, item := range c.items {
		if _, duplicate := states[item.Target]; duplicate {
			return fmt.Errorf("duplicate native deck Item state")
		}
		present, found := landmarks[item.Target]
		if !found || present != item.HasCode {
			return fmt.Errorf("native deck Item state differs from owned fragment")
		}
		states[item.Target] = item.HasCode
	}
	count := 0
	for _, deck := range document.DocumentationDecks() {
		for _, slide := range deck.Slides {
			for _, item := range slide.Items {
				state, found := states[item.Target]
				if !found {
					return fmt.Errorf("missing native deck Item state")
				}
				item.HasCode = state
				count++
			}
		}
	}
	if count != len(states) {
		return fmt.Errorf("unexpected native deck Item state")
	}
	return nil
}

func (c FragmentWrapperDeckContent) nativeDeckReads(ctx context.Context) ([]SurfaceRequest, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if _, e := c.canonicalSurfaceInputs(); e != nil {
		return nil, e
	}
	requests := map[string]SurfaceRequest{}
	for _, fragment := range c.fragments {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		reads, e := fragment.reads()
		if e != nil {
			return nil, e
		}
		for _, read := range reads {
			key, e := read.canonical()
			if e != nil {
				return nil, e
			}
			requests[string(key)] = read
		}
	}
	keys := make([]string, 0, len(requests))
	for key := range requests {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	reads := make([]SurfaceRequest, 0, len(keys))
	for _, key := range keys {
		reads = append(reads, requests[key])
	}
	return reads, ctx.Err()
}

// nativeDeckView owns all story/overview decoration; its caller only executes
// the native deck-viewer template. nil means the native empty /decks body.
func (c FragmentWrapperDeckContent) nativeDeckView(ctx context.Context, document *saga.Saga) (*sectionView, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	metadata, e := fragmentDeckMetadata(document)
	if e != nil {
		return nil, e
	}
	if !bytes.Equal(metadata, c.metadata) {
		return nil, fmt.Errorf("native deck metadata changed after capture")
	}
	if _, e = c.canonicalSurfaceInputs(); e != nil {
		return nil, e
	}
	var owned saga.Saga
	if e = json.Unmarshal(c.metadata, &owned); e != nil {
		return nil, e
	}
	if e = c.restoreDeckItems(&owned); e != nil {
		return nil, e
	}
	if len(owned.Decks) == 0 {
		return nil, nil
	}
	byTarget := map[string]fragmentWrapperInputs{}
	for _, input := range c.fragments {
		if _, exists := byTarget[input.Fragment.Target]; exists {
			return nil, fmt.Errorf("duplicate owned native deck fragment")
		}
		byTarget[input.Fragment.Target] = input
	}
	root, e := makeSectionViewWithFragments(owned.Section, viewScope{backgroundFrames: true}, func(fragment *saga.Fragment, scope viewScope) (*fragmentView, error) {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		input, ok := byTarget[fragment.Target]
		if !ok {
			return nil, fmt.Errorf("missing owned native deck fragment %s", fragment.Target)
		}
		for _, asset := range input.Assets {
			if asset.Inputs.InventoryVisual != nil {
				if e := asset.Inputs.InventoryVisual.ValidateRendered(); e != nil {
					return nil, e
				}
			}
		}
		return projectFragmentWrapperWithScope(input, scope)
	})
	if e != nil {
		return nil, e
	}
	labelDeckRoles(root, &owned)
	return root, ctx.Err()
}

func (c FragmentWrapperDeckContent) initialPreparationReads() []SurfaceRequest {
	var hints []SurfaceRequest
	// Storage/section traversal can differ from the authored deck order. Match
	// the actual first slide selected by native deck metadata before choosing
	// its visible entrypoint; an unrelated first stored fragment is not a hint
	// for this initial presentation.
	selected := false
	for _, target := range c.initialTargets {
		for _, fragment := range c.fragments {
			if fragment.Fragment.Target == target {
				hints = append(hints, fragment.initialPreparationReads()...)
				selected = true
				break
			}
		}
		if selected {
			break
		}
	}
	if !selected { // Legacy finite metadata can have no embedded deck target.
		for _, fragment := range c.fragments {
			if reads := fragment.initialPreparationReads(); len(reads) > 0 {
				hints = append(hints, reads...)
				break
			}
		}
	}
	for _, target := range c.initialTargets {
		hints = append(hints, DeprecationReadRequest(DeprecationReadArgs{Target: target, Children: true, Compact: true}))
	}
	return hints
}
