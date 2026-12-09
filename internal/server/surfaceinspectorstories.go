package server

import (
	"strings"

	"github.com/twentyideas/changesaga/internal/livingid"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Native story currency may consult original bounded Git history. Capture that
// receipt alongside only the actual relation, owner and referenced story facts;
// no reader, fragment directory or rendered story row survives this boundary.
type inspectorStoryContent struct {
	Title    string
	Criteria []requirements.Criterion
}
type inspectorStoryFact struct {
	Relation                        requirements.Relation
	Currency                        requirements.RelationCurrency
	Story                           *inspectorStoryContent
	StoryID, OwnerLabel, OwnerDOMID string
	CurrentContentDigest            string
}

func inspectorStoryContentOf(records requirements.Document, id string) *inspectorStoryContent {
	if s := records.FindStory(id); s != nil {
		value := &inspectorStoryContent{}
		if s.CurrentRevision != nil {
			value.Title = s.CurrentRevision.Title
			value.Criteria = s.CurrentRevision.AcceptanceCriteria
		}
		return value
	}
	return nil
}
func captureInspectorWhiteboardStories(records requirements.Document, item saga.Item) []inspectorStoryFact {
	evaluator := requirements.NewRelationEvaluator(records)
	var facts []inspectorStoryFact
	for _, pin := range item.CriterionLinks {
		parts := strings.Split(pin.Criterion, ":")
		if len(parts) != 7 {
			continue
		}
		relation := requirements.Relation{Version: requirements.V5RelationVersion, ID: pin.ID, Type: requirements.RelationExplains, From: item.Target, To: pin.Criterion, ToRevision: pin.StoryRevision, Scope: requirements.ScopeSelf, State: requirements.RelationActive, Rationale: pin.Rationale}
		facts = append(facts, inspectorStoryFact{Relation: relation, Currency: evaluator.Evaluate(relation, requirements.StaleInputs{}), StoryID: parts[4], Story: inspectorStoryContentOf(records, parts[4]), OwnerLabel: item.Label})
	}
	return facts
}
func projectInspectorWhiteboardStories(sagaID, id, label string, facts []inspectorStoryFact) *storyLinksView {
	result := &storyLinksView{DOMID: id, Title: label}
	for _, f := range facts {
		parts := strings.Split(f.Relation.To, ":")
		target, _ := livingid.Story(sagaID, f.StoryID)
		row := storyLinkView{Story: f.StoryID, StoryTarget: target, StoryHref: requirementStoryHref(f.StoryID), Criterion: parts[6], CriterionHref: requirementCriterionHref(f.StoryID, parts[6]), Item: f.OwnerLabel, Rationale: f.Relation.Rationale, Status: f.Currency.Status}
		if f.Story != nil && f.Story.Title != "" {
			row.Story = f.Story.Title
			for _, c := range f.Story.Criteria {
				if c.ID == parts[6] {
					row.Criterion = c.Statement
				}
			}
		}
		result.Links = append(result.Links, row)
	}
	result.summarize()
	return result
}
func captureInspectorDiagramStories(document *saga.Saga, records requirements.Document, pin saga.DocumentationLink) ([]inspectorStoryFact, error) {
	evaluator := requirements.NewRelationEvaluator(records)
	var facts []inspectorStoryFact
	for _, deck := range document.Decks {
		var digests map[string]string
		for _, slide := range deck.Slides {
			fragment := findFragmentByTarget(document, slide.Target)
			if fragment == nil {
				continue
			}
			for _, landmark := range fragment.Landmarks {
				if landmark.ItemMeta == nil || landmark.ItemMeta.Documentation == nil || *landmark.ItemMeta.Documentation != pin {
					continue
				}
				if digests == nil {
					var err error
					digests, err = saga.CurrentDesignContentDigests(&saga.Saga{Section: &saga.Section{}, Decks: []*saga.Deck{deck}})
					if err != nil {
						return nil, err
					}
				}
				for _, relation := range records.Relations {
					if relation.State != requirements.RelationActive || (relation.Type != requirements.RelationExplains && relation.Type != requirements.RelationAddresses) || relation.From != landmark.Target {
						continue
					}
					ref, err := livingid.Parse(relation.To)
					if err != nil || (ref.Kind != livingid.KindStory && ref.Kind != livingid.KindCriterion) {
						continue
					}
					storyID := ref.ID
					if ref.Kind == livingid.KindCriterion {
						storyID = ref.ParentID
					}
					inputs := requirements.StaleInputs{CurrentContentDigests: digests, Missing: map[string]bool{}}
					if records.FindStory(storyID) == nil {
						inputs.Missing[relation.To] = true
					}
					facts = append(facts, inspectorStoryFact{Relation: relation, Currency: evaluator.Evaluate(relation, inputs), StoryID: storyID, Story: inspectorStoryContentOf(records, storyID), OwnerLabel: landmark.Label, OwnerDOMID: domID(fragment.Target) + "--" + landmark.ID, CurrentContentDigest: digests[landmark.Target]})
				}
			}
		}
	}
	return facts, nil
}
func projectInspectorDiagramStories(sagaID, id, label string, facts []inspectorStoryFact) *storyLinksView {
	result := &storyLinksView{DOMID: "diagram-" + id, Title: label, Provenance: "Stories linked by implementation elements that pin this exact saved definition. These links belong to those elements, not to the whiteboard."}
	for _, f := range facts {
		ref, err := livingid.Parse(f.Relation.To)
		if err != nil {
			continue
		}
		target, _ := livingid.Story(sagaID, f.StoryID)
		row := storyLinkView{Story: f.StoryID, StoryTarget: target, Item: f.OwnerLabel, ItemHref: "/?view=slides#" + f.OwnerDOMID, Rationale: f.Relation.Rationale, Status: f.Currency.Status}
		if f.Story != nil {
			row.StoryHref = requirementStoryHref(f.StoryID)
			if f.Story.Title != "" {
				row.Story = f.Story.Title
			}
			for _, c := range f.Story.Criteria {
				if ref.Kind == livingid.KindCriterion && c.ID == ref.ID {
					row.Criterion = c.Statement
					row.CriterionHref = requirementCriterionHref(f.StoryID, c.ID)
				}
			}
		}
		if ref.Kind == livingid.KindCriterion && row.Criterion == "" {
			row.Criterion = "Criterion " + ref.ID + " (not current)"
		}
		result.Links = append(result.Links, row)
	}
	result.summarize()
	return result
}
