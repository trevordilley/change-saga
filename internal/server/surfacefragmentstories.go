package server

import (
	"fmt"

	"github.com/twentyideas/changesaga/internal/livingid"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Currency is captured while original history is available. Native rendering
// consumes these exact relation/status receipts and current story facts only.
type fragmentWrapperStoryRelation struct {
	Input    capturedAppRelationInput
	Currency requirements.RelationCurrency
	Digest   string
	StoryID  string
	Story    *inspectorStoryContent
}
type fragmentWrapperStories struct {
	SagaID, DeckTarget string
	Relations          []fragmentWrapperStoryRelation
}

func captureFragmentWrapperStories(doc *saga.Saga, records requirements.Document, f *saga.Fragment) (*fragmentWrapperStories, error) {
	var deck *saga.Deck
	for _, candidate := range doc.Decks {
		for _, slide := range candidate.Slides {
			if slide.Target == f.Target {
				deck = candidate
				break
			}
		}
	}
	if deck == nil {
		return nil, nil
	}
	digests, e := saga.CurrentDesignContentDigests(&saga.Saga{Section: &saga.Section{}, Decks: []*saga.Deck{deck}})
	if e != nil {
		return nil, e
	}
	owned := &fragmentWrapperStories{SagaID: doc.Manifest.ID, DeckTarget: deck.Target}
	targets := map[string]bool{f.Target: true, deck.Target: true}
	for _, m := range f.Landmarks {
		targets[m.Target] = true
	}
	evaluator := requirements.NewRelationEvaluator(records)
	for _, r := range records.Relations {
		if !targets[r.From] || r.State != requirements.RelationActive || r.Type != requirements.RelationExplains && r.Type != requirements.RelationAddresses {
			continue
		}
		ref, e := livingid.Parse(r.To)
		if e != nil || ref.Kind != livingid.KindStory && ref.Kind != livingid.KindCriterion {
			continue
		}
		id := ref.ID
		if ref.Kind == livingid.KindCriterion {
			id = ref.ParentID
		}
		inputs := requirements.StaleInputs{CurrentContentDigests: digests, Missing: map[string]bool{}}
		if records.FindStory(id) == nil {
			inputs.Missing[r.To] = true
		}
		owned.Relations = append(owned.Relations, fragmentWrapperStoryRelation{Input: captureAppRelationInput(r), Currency: evaluator.Evaluate(r, inputs), Digest: digests[r.From], StoryID: id, Story: inspectorStoryContentOf(records, id)})
	}
	return owned, nil
}

// The interface is the native decorator's only varying operation. Its live
// implementation remains requirements.NewRelationEvaluator, unchanged.
type fragmentStoryCurrency interface {
	Evaluate(requirements.Relation, requirements.StaleInputs) requirements.RelationCurrency
}
type fragmentStoryReceipts map[string]requirements.RelationCurrency

func (r fragmentStoryReceipts) Evaluate(relation requirements.Relation, _ requirements.StaleInputs) requirements.RelationCurrency {
	return r[relation.ID]
}
func (s fragmentWrapperStories) decorate(view *fragmentView) error {
	deck := &saga.Deck{Target: s.DeckTarget, Slides: []*saga.Slide{{Target: view.Target}}}
	records := requirements.Document{SagaID: s.SagaID}
	digests := map[string]string{}
	receipts := fragmentStoryReceipts{}
	seen := map[string]bool{}
	for _, f := range s.Relations {
		r := f.Input.Relation
		c := f.Currency
		scope := r.Scope
		if scope == "" {
			scope = requirements.ScopeSelf
		}
		if _, ok := receipts[r.ID]; ok {
			return fmt.Errorf("duplicate fragment story receipt")
		}
		if c.Relation != "urn:change-saga:"+s.SagaID+":relation:"+r.ID || c.Type != r.Type || c.From != r.From || c.To != r.To || c.Scope != scope || c.Version != r.Version || c.Status == "" {
			return fmt.Errorf("mismatched native fragment story receipt")
		}
		switch c.Status {
		case requirements.CurrencyCurrent, requirements.CurrencyStale, requirements.CurrencyConflicted, requirements.CurrencyInvalid, requirements.CurrencySuperseded:
		default:
			return fmt.Errorf("invalid native fragment story currency")
		}
		records.Relations = append(records.Relations, r)
		receipts[r.ID] = c
		digests[r.From] = f.Digest
		if f.Story != nil && !seen[f.StoryID] {
			seen[f.StoryID] = true
			records.Stories = append(records.Stories, requirements.Story{Identity: requirements.StoryIdentity{ID: f.StoryID}, CurrentRevision: &requirements.Revision{Title: f.Story.Title, AcceptanceCriteria: f.Story.Criteria}})
		}
	}
	decorator := storyLinkDecorator{document: &saga.Saga{Section: &saga.Section{}, Decks: []*saga.Deck{deck}}, records: records, digests: map[*saga.Deck]map[string]string{deck: digests}, currency: receipts}
	decorator.stories = map[string]requirements.Story{}
	for _, story := range records.Stories {
		decorator.stories[story.Identity.ID] = story
	}
	return decorator.decorate(view)
}
