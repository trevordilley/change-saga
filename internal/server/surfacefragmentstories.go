package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/livingid"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Raw selections and native read receipts are independent owned values. Every
// consumed relation must have one observation bound to its exact authored data,
// selected deck/owners and current visual digest. No evaluator or reader escapes.
type fragmentStorySelection struct {
	SagaID, DeckTarget, FragmentTarget string
	Owners                             []string
}
type fragmentStoryDigest struct{ Target, Digest string }
type fragmentWrapperStoryRelation struct {
	Binding      string
	Input        capturedAppRelationInput
	Selection    fragmentStorySelection
	Currency     requirements.RelationCurrency
	Digest       string
	StoryID      string
	Story        *inspectorStoryContent
	StoryCurrent bool
}
type fragmentWrapperStories struct {
	SagaID, DeckTarget, FragmentTarget string
	Owners                             []string
	Inputs                             []capturedAppRelationInput
	Digests                            []fragmentStoryDigest
	DeckBinding                        fragmentStorySelection
	Relations                          []fragmentWrapperStoryRelation
}

func (s fragmentWrapperStories) selection() fragmentStorySelection {
	return fragmentStorySelection{SagaID: s.SagaID, DeckTarget: s.DeckTarget, FragmentTarget: s.FragmentTarget, Owners: s.Owners}
}
func captureFragmentWrapperStories(doc *saga.Saga, records requirements.Document, f *saga.Fragment) (*fragmentWrapperStories, error) {
	deck := nativeFragmentStoryDeck(doc, f.Target)
	if deck == nil {
		return nil, nil
	}
	digests, e := saga.CurrentDesignContentDigests(&saga.Saga{Section: &saga.Section{}, Decks: []*saga.Deck{deck}})
	if e != nil {
		return nil, e
	}
	owned := &fragmentWrapperStories{SagaID: doc.Manifest.ID, DeckTarget: deck.Target, FragmentTarget: f.Target}
	owners := map[string]bool{}
	for _, m := range f.Landmarks {
		owned.Owners = append(owned.Owners, m.Target)
		owners[m.Target] = true
	}
	owned.DeckBinding = owned.selection()
	targets := make([]string, 0, len(digests))
	for target := range digests {
		targets = append(targets, target)
	}
	sort.Strings(targets)
	for _, target := range targets {
		owned.Digests = append(owned.Digests, fragmentStoryDigest{Target: target, Digest: digests[target]})
	}
	evaluator := requirements.NewRelationEvaluator(records)
	for _, r := range records.Relations {
		ref, selected := nativeFragmentStoryRelation(r, deck.Target, f.Target, owners)
		if !selected {
			continue
		}
		id := ref.ID
		if ref.Kind == livingid.KindCriterion {
			id = ref.ParentID
		}
		inputs := requirements.StaleInputs{CurrentContentDigests: digests, Missing: map[string]bool{}}
		story := records.FindStory(id)
		if story == nil {
			inputs.Missing[r.To] = true
		}
		owned.Inputs = append(owned.Inputs, captureAppRelationInput(r))
		owned.Relations = append(owned.Relations, fragmentWrapperStoryRelation{Input: captureAppRelationInput(r), Selection: owned.selection(), Currency: evaluator.Evaluate(r, inputs), Digest: digests[r.From], StoryID: id, Story: inspectorStoryContentOf(records, id), StoryCurrent: story != nil && story.CurrentRevision != nil})
	}
	for n := range owned.Relations {
		owned.Relations[n].Binding = fragmentStoryReadBinding(owned.Relations[n])
	}
	// Detach even when this bounded raw capture seam is used independently.
	data, e := json.Marshal(owned)
	if e != nil {
		return nil, e
	}
	var detached fragmentWrapperStories
	if e = json.Unmarshal(data, &detached); e != nil {
		return nil, e
	}
	if e = detached.validate(f); e != nil {
		return nil, e
	}
	return &detached, nil
}

// Freeze the exact native read input and result, independently of the raw
// selected relation list. This is a bounded receipt binding, not a cache key.
func fragmentStoryReadBinding(receipt fragmentWrapperStoryRelation) string {
	receipt.Binding = ""
	raw, e := json.Marshal(receipt)
	if e != nil {
		return ""
	}
	return coderef.DigestBytes(raw)
}
func sameFragmentStoryValue(a, b any) bool {
	x, e := json.Marshal(a)
	if e != nil {
		return false
	}
	y, e := json.Marshal(b)
	return e == nil && bytes.Equal(x, y)
}
func (s fragmentWrapperStories) validate(f *saga.Fragment) error {
	selection := s.selection()
	if f == nil || selection.FragmentTarget != f.Target || !sameFragmentStoryValue(selection, s.DeckBinding) {
		return fmt.Errorf("mismatched native fragment deck receipt")
	}
	owners := map[string]bool{}
	var targets []string
	for _, m := range f.Landmarks {
		targets = append(targets, m.Target)
		if owners[m.Target] {
			return fmt.Errorf("duplicate native fragment story owner")
		}
		owners[m.Target] = true
	}
	if !sameFragmentStoryValue(targets, s.Owners) {
		return fmt.Errorf("mismatched native fragment story owners")
	}
	digests := map[string]string{}
	for _, d := range s.Digests {
		if d.Target == "" || !currentrecord.ValidDigest(d.Digest) {
			return fmt.Errorf("invalid native fragment digest receipt")
		}
		if _, ok := digests[d.Target]; ok {
			return fmt.Errorf("duplicate native fragment digest receipt")
		}
		digests[d.Target] = d.Digest
	}
	if digests[s.DeckTarget] == "" {
		return fmt.Errorf("missing native fragment deck digest receipt")
	}
	if len(s.Inputs) != len(s.Relations) {
		return fmt.Errorf("fragment story receipts must cover every native relation")
	}
	receipts := map[string]fragmentWrapperStoryRelation{}
	for _, r := range s.Relations {
		if r.Binding == "" || r.Binding != fragmentStoryReadBinding(r) {
			return fmt.Errorf("native fragment read receipt changed after observation")
		}
		if _, ok := receipts[r.Input.Relation.ID]; ok {
			return fmt.Errorf("duplicate native fragment story receipt")
		}
		receipts[r.Input.Relation.ID] = r
	}
	seen := map[string]bool{}
	for _, input := range s.Inputs {
		r := input.Relation
		if seen[r.ID] {
			return fmt.Errorf("duplicate native fragment relation")
		}
		seen[r.ID] = true
		receipt, found := receipts[r.ID]
		if !found || !sameFragmentStoryValue(receipt.Input, input) || !sameFragmentStoryValue(receipt.Selection, selection) {
			return fmt.Errorf("missing or mismatched bound native fragment relation receipt")
		}
		ref, selected := nativeFragmentStoryRelation(r, s.DeckTarget, f.Target, owners)
		if !selected {
			return fmt.Errorf("receipt describes an unselected native fragment relation")
		}
		id := ref.ID
		if ref.Kind == livingid.KindCriterion {
			id = ref.ParentID
		}
		if receipt.StoryID != id || receipt.Story == nil && receipt.StoryCurrent {
			return fmt.Errorf("mismatched native fragment story selection")
		}
		digest, found := digests[r.From]
		if !found || receipt.Digest != digest {
			return fmt.Errorf("missing or mismatched native fragment relation digest receipt")
		}
		c := receipt.Currency
		scope := r.Scope
		if scope == "" {
			scope = requirements.ScopeSelf
		}
		if c.Relation != "urn:change-saga:"+s.SagaID+":relation:"+r.ID || c.Type != r.Type || c.From != r.From || c.To != r.To || c.Scope != scope || c.Version != r.Version {
			return fmt.Errorf("mismatched native fragment currency receipt")
		}
		switch c.Status {
		case requirements.CurrencyCurrent, requirements.CurrencyStale, requirements.CurrencyConflicted, requirements.CurrencyInvalid, requirements.CurrencySuperseded:
		default:
			return fmt.Errorf("invalid native fragment currency receipt")
		}
	}
	return nil
}

// The native live default is still requirements.NewRelationEvaluator. Captured
// projection constructs this lookup only after validating complete bindings.
type fragmentStoryCurrency interface {
	Evaluate(requirements.Relation, requirements.StaleInputs) requirements.RelationCurrency
}
type fragmentStoryReceipts map[string]requirements.RelationCurrency

func (r fragmentStoryReceipts) Evaluate(relation requirements.Relation, _ requirements.StaleInputs) requirements.RelationCurrency {
	return r[relation.ID]
}
func newCapturedFragmentStoryDecorator(s fragmentWrapperStories, f *saga.Fragment) (*storyLinkDecorator, error) {
	if e := s.validate(f); e != nil {
		return nil, e
	}
	deck := &saga.Deck{Target: s.DeckTarget, Slides: []*saga.Slide{{Target: f.Target}}}
	records := requirements.Document{SagaID: s.SagaID}
	digests := map[string]string{}
	for _, d := range s.Digests {
		digests[d.Target] = d.Digest
	}
	receipts := fragmentStoryReceipts{}
	byID := map[string]fragmentWrapperStoryRelation{}
	for _, r := range s.Relations {
		byID[r.Input.Relation.ID] = r
	}
	seen := map[string]bool{}
	for _, input := range s.Inputs {
		r := byID[input.Relation.ID]
		records.Relations = append(records.Relations, input.Relation)
		receipts[input.Relation.ID] = r.Currency
		if r.Story != nil && !seen[r.StoryID] {
			seen[r.StoryID] = true
			story := requirements.Story{Identity: requirements.StoryIdentity{ID: r.StoryID}}
			if r.StoryCurrent {
				story.CurrentRevision = &requirements.Revision{Title: r.Story.Title, AcceptanceCriteria: r.Story.Criteria}
			}
			records.Stories = append(records.Stories, story)
		}
	}
	decorator := &storyLinkDecorator{document: &saga.Saga{Section: &saga.Section{}, Decks: []*saga.Deck{deck}}, records: records, digests: map[*saga.Deck]map[string]string{deck: digests}, currency: receipts, stories: map[string]requirements.Story{}}
	for _, story := range records.Stories {
		decorator.stories[story.Identity.ID] = story
	}
	return decorator, nil
}
func (s fragmentWrapperStories) decorate(view *fragmentView) error {
	decorator, e := newCapturedFragmentStoryDecorator(s, view.Fragment)
	if e != nil {
		return e
	}
	return decorator.decorate(view)
}

// The body preimage contains raw fields actually used by the native rows, in
// native relation order. Full pins/digests/reasons remain validated owned read
// receipts but cannot invalidate identical rendered output by themselves.
type fragmentStoryRenderContent struct {
	Current   bool
	Title     string
	Criterion *fragmentStoryRenderCriterion
}
type fragmentStoryRenderCriterion struct{ ID, Statement string }
type fragmentStoryRenderRelation struct {
	From, To, Rationale string
	Status              requirements.Currency
	Story               *fragmentStoryRenderContent
}
type fragmentWrapperStoryRenderInputs struct {
	SagaID, DeckTarget string
	Relations          []fragmentStoryRenderRelation
}

func (s fragmentWrapperStories) renderInputs(f *saga.Fragment) (*fragmentWrapperStoryRenderInputs, error) {
	if e := s.validate(f); e != nil {
		return nil, e
	}
	out := &fragmentWrapperStoryRenderInputs{SagaID: s.SagaID, DeckTarget: s.DeckTarget}
	byID := map[string]fragmentWrapperStoryRelation{}
	for _, r := range s.Relations {
		byID[r.Input.Relation.ID] = r
	}
	for _, input := range s.Inputs {
		r := input.Relation
		observed := byID[r.ID]
		row := fragmentStoryRenderRelation{From: r.From, To: r.To, Rationale: r.Rationale, Status: observed.Currency.Status}
		if observed.Story != nil {
			row.Story = &fragmentStoryRenderContent{Current: observed.StoryCurrent}
			if observed.StoryCurrent {
				row.Story.Title = observed.Story.Title
				ref, _ := livingid.Parse(r.To)
				if ref.Kind == livingid.KindCriterion {
					for _, c := range observed.Story.Criteria {
						if c.ID == ref.ID {
							row.Story.Criterion = &fragmentStoryRenderCriterion{ID: c.ID, Statement: c.Statement}
						}
					}
				}
			}
		}
		out.Relations = append(out.Relations, row)
	}
	return out, nil
}
