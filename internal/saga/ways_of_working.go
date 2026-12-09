package saga

import (
	"os"
	"path/filepath"

	"github.com/twentyideas/changesaga/internal/applayout"
)

// WaysOfWorking is the defined SDLC guidance area under Overview. Each page is
// optional, so adopting it never forces existing Sagas to author new standards.
type WaysOfWorking struct {
	Standards *Fragment `json:"standards,omitempty"`
	Decks     []*Deck   `json:"decks,omitempty"`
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
		if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() || (name != applayout.StandardsOfQuality && name != EmbeddedSlidesDir) {
			addIssue(validation, "error", relativePath(root, filepath.Join(dir, name)), "Ways of Working holds only standards-of-quality.fragment and ___slides with its three defined process decks")
			continue
		}
		if name == applayout.StandardsOfQuality {
			result.Standards, err = loadFragment(root, filepath.Join(dir, name), manifest.ID, options, validation)
			if err != nil {
				return nil, err
			}
			if result.Standards.MediaType != "text/markdown" || result.Standards.Title != "Standards of Quality" {
				addIssue(validation, "error", result.Standards.Path, "Standards of Quality must be a Markdown essay titled Standards of Quality")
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
