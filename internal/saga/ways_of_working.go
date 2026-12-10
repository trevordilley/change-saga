package saga

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/twentyideas/changesaga/internal/applayout"
)

// WaysOfWorking is the defined SDLC guidance area under Overview. Each page is
// optional, so adopting it never forces existing Sagas to author new standards.
type WaysOfWorking struct {
	Standards *Fragment   `json:"standards,omitempty"`
	WorkKinds []*Fragment `json:"work_kinds,omitempty"`
	Decks     []*Deck     `json:"decks,omitempty"`
}

func loadWaysOfWorking(root string, manifest Manifest, options loadOptions, validation *Validation) (*WaysOfWorking, error) {
	if !metadataDirectorySafe(root, root, applayout.OverviewDir, validation) {
		return nil, nil
	}
	parent := filepath.Join(root, applayout.OverviewDir)
	if !metadataDirectorySafe(root, parent, applayout.OverviewWaysOfWorking, validation) {
		return nil, nil
	}
	dir := filepath.Join(root, applayout.WaysOfWorkingDir)
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	result := &WaysOfWorking{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() || (name != applayout.WorkStandards && name != "definition-of-done" && name != EmbeddedSlidesDir) {
			addIssue(validation, "error", relativePath(root, filepath.Join(dir, name)), "Ways of Working holds only work-standards.fragment, definition-of-done workflow pages and ___slides with its three defined process decks")
			continue
		}
		if name == "definition-of-done" {
			result.WorkKinds, err = loadWorkKinds(root, manifest, options, validation)
			if err != nil {
				return nil, err
			}
			continue
		}
		if name == applayout.WorkStandards {
			result.Standards, err = loadFragment(root, filepath.Join(dir, name), manifest.ID, options, validation)
			if err != nil {
				return nil, err
			}
			if result.Standards.MediaType != "text/markdown" || result.Standards.Title != "Definition of Done" {
				addIssue(validation, "error", result.Standards.Path, "Definition of Done must be a Markdown essay titled Definition of Done")
			}
		} else {
			result.Decks, err = loadEmbeddedDecks(root, filepath.Join(dir, name), DeckRoleWaysOfWorking, manifest, options, validation)
			if err != nil {
				return nil, err
			}
			for _, deck := range result.Decks {
				title, ok := applayout.WaysOfWorkingDeckTitle(deck.ID)
				if !ok || deck.Title != title {
					addIssue(validation, "error", deck.Path, "Ways of Working decks must be version-control-strategy (Version Control Strategy), reviewing-work (Reviewing Work), or releasing-work (Releasing Work)")
				}
			}
		}
	}
	// The page sequence is defined even if a raw author changes deck ranks.
	ordered := []*Deck{}
	for _, id := range applayout.WaysOfWorkingDeckIDs {
		for _, deck := range result.Decks {
			if deck.ID == id {
				ordered = append(ordered, deck)
			}
		}
	}
	result.Decks = ordered
	return result, nil
}

func loadWorkKinds(root string, manifest Manifest, options loadOptions, validation *Validation) ([]*Fragment, error) {
	dir := filepath.Join(root, applayout.DefinitionOfDoneDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	byKind := map[string]*Fragment{}
	for _, entry := range entries {
		id := strings.TrimSuffix(entry.Name(), ".fragment")
		title, known := applayout.WorkKindTitle(id)
		if !known || entry.Name() != id+".fragment" || !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			addIssue(validation, "error", relativePath(root, filepath.Join(dir, entry.Name())), "Definition of Done holds only features.fragment, tasks.fragment and bugs.fragment workflow essays")
			continue
		}
		fragment, err := loadFragment(root, filepath.Join(dir, entry.Name()), manifest.ID, options, validation)
		if err != nil {
			return nil, err
		}
		if fragment.Title != title || fragment.MediaType != "text/markdown" {
			addIssue(validation, "error", fragment.Path, "work-kind workflow must be a Markdown essay with its defined title: "+title)
		}
		byKind[id] = fragment
	}
	var result []*Fragment
	for _, id := range applayout.WorkKindIDs {
		if fragment := byKind[id]; fragment != nil {
			result = append(result, fragment)
		}
	}
	return result, nil
}

func (w *WaysOfWorking) WorkKind(id string) *Fragment {
	if w != nil {
		for _, fragment := range w.WorkKinds {
			if filepath.Base(fragment.Path) == id+".fragment" {
				return fragment
			}
		}
	}
	return nil
}

func (w *WaysOfWorking) Essays() []*Fragment {
	if w == nil {
		return nil
	}
	var essays []*Fragment
	if w.Standards != nil {
		essays = append(essays, w.Standards)
	}
	return append(essays, w.WorkKinds...)
}

func (w *WaysOfWorking) Deck(id string) *Deck {
	if w != nil {
		for _, deck := range w.Decks {
			if deck.ID == id {
				return deck
			}
		}
	}
	return nil
}
