package server

import (
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Directory bytes consume code counts, resolved term places, and lazy HasCode
// flags, never source evidence objects. Drop those objects after ownership and
// metadata capture so repinning unrendered code cannot invalidate a table.
func stripDirectoryEvidence(raw *directoryRaw) {
	raw.Document.Claims, raw.Document.Verifications, raw.Document.Merges = nil, nil, nil
	var walk func(*saga.Section)
	walk = func(s *saga.Section) {
		if s == nil {
			return
		}
		s.Code = nil
		for _, f := range s.Fragments {
			f.Code = nil
			for i := range f.Landmarks {
				f.Landmarks[i].Code = nil
			}
		}
		for _, child := range s.Children {
			walk(child)
		}
	}
	walk(raw.Document.Section)
	walk(raw.Document.Overview)
	walk(raw.Document.DesignSystem)
	var decks func([]*saga.Deck)
	decks = func(ds []*saga.Deck) {
		for _, d := range ds {
			for _, slide := range d.Slides {
				slide.AuthoringSnapshot = ""
				slide.AuthoringHeads = nil
				for _, item := range slide.Items {
					item.Code = nil
					item.DocumentationView = ""
					item.Selections = make([]saga.ItemSelection, len(item.Selections))
				}
			}
		}
	}
	decks(raw.Document.Decks)
	decks(raw.Document.Onboarding)
	for _, f := range raw.Document.Features {
		walk(f.Report)
		walk(f.Design)
		decks(f.Decks)
	}
	for _, theme := range raw.Document.FeatureThemes {
		theme.Overview = ""
		decks(theme.Decks)
	}
	for i := range raw.Fragments {
		for j := range raw.Fragments[i].Items {
			item := raw.Fragments[i].Items[j].Item
			if item != nil {
				item.DocumentationView = ""
				item.Selections = make([]saga.ItemSelection, len(item.Selections))
			}
		}
	}
	for i := range raw.Records.Terms {
		if r := raw.Records.Terms[i].CurrentRevision; r != nil {
			r.Code = nil
		}
	}
	for i := range raw.Records.Deprecations {
		if r := raw.Records.Deprecations[i].CurrentRevision; r != nil {
			r.Code = nil
		}
	}
	for i := range raw.States.Deprecations {
		for j := range raw.States.Deprecations[i].Revisions {
			raw.States.Deprecations[i].Revisions[j].Code = nil
		}
	}
	for i := range raw.Inventory.Records {
		if r := raw.Inventory.Records[i].CurrentRevision; r != nil {
			r.TechnicalDefinition = requirements.TechnicalDefinition{Name: r.Name, Explanation: r.Explanation, Intent: r.Intent, Code: make([]requirements.Evidence, len(r.Code)), Holders: r.Holders, Relationships: make([]requirements.Relationship, len(r.Relationships))}
		}
	}
	for i := range raw.States.Technical {
		for j := range raw.States.Technical[i].Revisions {
			r := &raw.States.Technical[i].Revisions[j]
			*r = requirements.TechnicalRevision{ID: r.ID}
		}
	}
	for i := range raw.Quality.TestCases {
		test := &raw.Quality.TestCases[i]
		test.Evidence, test.Runs = nil, nil
		test.HeadRun, test.CurrentRun = nil, nil
	}
	raw.Quality.Policies, raw.Quality.PolicySets = nil, nil
	raw.Records.Citations = nil
}
