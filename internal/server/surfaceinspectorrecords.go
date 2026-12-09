package server

import (
	"strings"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func (s *inspectorCaptureSources) captureRecord(target string) (*inspectorRecordInputs, error) {
	raw := &inspectorRecordInputs{Target: target}
	parts := strings.Split(target, ":")
	if len(parts) < 5 {
		return raw, nil
	}
	kind, id := parts[3], parts[4]
	switch kind {
	case "story":
		raw.Story = inspectorStoryContentOf(s.records, id)
	case "feature":
		for _, f := range s.records.Features {
			if f.ID == id {
				raw.FeatureTitle = f.Title
				break
			}
		}
	case "persona":
		if p := s.records.FindPersona(id); p != nil && p.CurrentRevision != nil {
			raw.Name = p.CurrentRevision.Name
		}
	case "term":
		if t := s.records.FindTerm(id); t != nil && t.CurrentRevision != nil {
			raw.Name = t.CurrentRevision.Name
		}
	case "whiteboard":
		options := requirements.LoadOptions{}
		if s.selected.View.SagaGitSource.Repository != "" {
			options.GitSource = &s.selected.View.SagaGitSource
		}
		board, err := requirements.LoadWhiteboardWithOptions(s.selected.SagaRoot, s.document.Manifest.ID, id, "", options)
		if err == nil && board != nil && len(parts) == 7 {
			if e, ok := board.Document.Element(parts[6]); ok {
				// Only label/parent IDs affect the native linked record's path.
				raw.Board = &inspectorLinkedBoard{}
				for current := e; ; {
					raw.Board.Elements = append(raw.Board.Elements, inspectorLinkedBoardElement{ID: current.ID, Parent: current.Parent, Label: current.Label})
					if current.Parent == "" {
						break
					}
					parent, ok := board.Document.Element(current.Parent)
					if !ok {
						break
					}
					current = parent
				}
			}
		}
	default:
		if location, ok := indexManifestTargets(s.document)[target]; ok {
			raw.Location = &inspectorRecordLocation{Kind: location.Kind, Title: location.Title, Chapter: location.Chapter, Href: location.Href}
		}
	}
	return raw, nil
}
func projectInspectorRecord(raw *inspectorRecordInputs) traceLink {
	if raw == nil {
		return traceLink{}
	}
	parts := strings.Split(raw.Target, ":")
	if len(parts) < 5 {
		return traceLink{Kind: "Record", Title: raw.Target, Target: raw.Target}
	}
	kind, id := parts[3], parts[4]
	records := requirements.Document{}
	if raw.Story != nil {
		records.Stories = []requirements.Story{{Identity: requirements.StoryIdentity{ID: id}, CurrentRevision: &requirements.Revision{Title: raw.Story.Title, AcceptanceCriteria: raw.Story.Criteria}}}
	}
	if raw.FeatureTitle != "" {
		records.Features = []applayout.Feature{{FeatureManifest: applayout.FeatureManifest{ID: id, Title: raw.FeatureTitle}}}
	}
	if raw.Name != "" {
		if kind == "persona" {
			records.Personas = []requirements.Persona{{Identity: requirements.RecordIdentity{ID: id}, CurrentRevision: &requirements.PersonaRevision{Name: raw.Name}}}
		}
		if kind == "term" {
			records.Terms = []requirements.Term{{Identity: requirements.RecordIdentity{ID: id}, CurrentRevision: &requirements.TermRevision{Name: raw.Name}}}
		}
	}
	graph := &appGraph{document: &saga.Saga{}, requirements: records, locations: map[string]manifestTargetLocation{}}
	if raw.Location != nil {
		graph.locations[raw.Target] = manifestTargetLocation{ManifestOwnerView: ManifestOwnerView{Kind: raw.Location.Kind, Title: raw.Location.Title, Chapter: raw.Location.Chapter, Href: raw.Location.Href}}
	}
	if kind == "whiteboard" {
		var value *requirements.WhiteboardRevision
		if raw.Board != nil {
			value = &requirements.WhiteboardRevision{}
			for _, e := range raw.Board.Elements {
				value.Document.Elements = append(value.Document.Elements, diagram.Element{ID: e.ID, Parent: e.Parent, Label: e.Label})
			}
		}
		board := &graphWhiteboard{value: value}
		board.once.Do(func() {})
		graph.whiteboards.Store(parts[2]+":"+id, board)
	}
	return graph.link(raw.Target)
}
