package saga

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
)

// PlanDataModel is an authored assessment of proposed application relationships.
// Missing means unassessed; an empty Changes list needs an explicit summary.
type PlanDataModel struct {
	Summary  string                   `json:"summary,omitempty"`
	Changes  []PlanDataRelationChange `json:"changes"`
	Diagram  *diagram.Document        `json:"diagram,omitempty"`
	Bindings []PlanDataModelBinding   `json:"bindings,omitempty"`
}

// A binding explicitly associates a visual element with an assessed change.
// Entity identities, cardinalities and connections are never inferred from prose.
type PlanDataModelBinding struct {
	Change  string `json:"change"`
	Element string `json:"element"`
}

type PlanDataRelationChange struct {
	ID        string `json:"id"`
	Operation string `json:"operation"`
	Relation  string `json:"relation"`
	Before    string `json:"before,omitempty"`
	After     string `json:"after,omitempty"`
	Rationale string `json:"rationale"`
}

func (manifest *PlanManifest) UnmarshalJSON(data []byte) error {
	type plain PlanManifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode((*plain)(manifest)); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if raw, ok := fields["assumptions"]; ok && bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("assumptions must be a human-supplied set, not null")
	}
	if model, ok := fields["data_model"]; ok && bytes.Equal(bytes.TrimSpace(model), []byte("null")) {
		return fmt.Errorf("data_model must be an assessment object, not null")
	}
	return nil
}

func (model *PlanDataModel) UnmarshalJSON(data []byte) error {
	type plain PlanDataModel
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode((*plain)(model)); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if changes, ok := fields["changes"]; !ok || bytes.Equal(bytes.TrimSpace(changes), []byte("null")) {
		return fmt.Errorf("data model changes must be an array, including [] for an explicit no-change assessment")
	}
	if summary, ok := fields["summary"]; ok && bytes.Equal(bytes.TrimSpace(summary), []byte("null")) {
		return fmt.Errorf("data model summary must be text, not null")
	}
	for _, name := range []string{"diagram", "bindings"} {
		if value, ok := fields[name]; ok && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("data model %s must not be null", name)
		}
	}
	return nil
}

func (change *PlanDataRelationChange) UnmarshalJSON(data []byte) error {
	type plain PlanDataRelationChange
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode((*plain)(change)); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for _, name := range []string{"before", "after"} {
		if value, ok := fields[name]; ok && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("data model %s must be text, not null", name)
		}
	}
	return nil
}

func ValidatePlanDataModel(model *PlanDataModel) error {
	if model == nil {
		return nil
	}
	if model.Changes == nil {
		return fmt.Errorf("data model changes must be an array")
	}
	if len(model.Changes) > 1000 {
		return fmt.Errorf("data model has more than 1000 relationship changes")
	}
	if len(model.Changes) == 0 && strings.TrimSpace(model.Summary) == "" {
		return fmt.Errorf("a data model assessment with no changes needs a summary explaining why")
	}
	seen := map[string]bool{}
	for _, change := range model.Changes {
		if !ValidID(change.ID) || seen[change.ID] {
			return fmt.Errorf("data model change %q needs a unique stable id", change.ID)
		}
		seen[change.ID] = true
		if strings.TrimSpace(change.Relation) == "" || strings.TrimSpace(change.Rationale) == "" {
			return fmt.Errorf("data model change %q needs a relation and rationale", change.ID)
		}
		before, after := strings.TrimSpace(change.Before), strings.TrimSpace(change.After)
		valid := false
		switch change.Operation {
		case "create":
			valid = change.Before == "" && after != ""
		case "change":
			valid = before != "" && after != "" && before != after
		case "delete":
			valid = before != "" && change.After == ""
		default:
			return fmt.Errorf("data model change %q operation must be create, change or delete", change.ID)
		}
		if !valid {
			return fmt.Errorf("data model change %q has invalid before/after descriptions for %s", change.ID, change.Operation)
		}
	}
	if model.Diagram == nil {
		if model.Bindings != nil {
			return fmt.Errorf("data model bindings require an authored diagram")
		}
		return nil
	}
	for _, element := range model.Diagram.Elements {
		if source := element.Source; source != nil {
			parts := strings.Split(source.Target, ":")
			if len(parts) != 5 || !ValidPinOfKinds(parts[2], diagram.DocumentationLink{Target: source.Target, Revision: source.Revision}, "data-entity") || !currentrecord.ValidDigest(source.Revision) || source.Element != "" || (element.Kind != "node" && element.Kind != "edge") || element.Decorative || (source.Relationship != "" && element.Kind != "edge") {
				return fmt.Errorf("data model element %q source must pin an exact data-entity content digest; only edges may select an owned relationship", element.ID)
			}
		}
		if element.Kind == "frame" || element.Kind == "connection" {
			return fmt.Errorf("data model diagram must be self-contained; use native entities and edges")
		}
		if len(element.Evidence) != 0 || len(element.CriterionLinks) != 0 || element.Record != "" || element.Documentation != nil || len(element.Selections) != 0 {
			return fmt.Errorf("data model element %q cannot own evidence or record links; keep exact source references on Tasks", element.ID)
		}
	}
	if _, err := diagram.Render(*model.Diagram, diagram.Options{}); err != nil {
		return fmt.Errorf("data model diagram: %w", err)
	}
	if len(model.Bindings) > 10000 {
		return fmt.Errorf("data model has more than 10000 visual bindings")
	}
	bound := map[string]bool{}
	pairs := map[PlanDataModelBinding]bool{}
	for _, binding := range model.Bindings {
		if !seen[binding.Change] {
			return fmt.Errorf("data model binding names unknown change %q", binding.Change)
		}
		element, ok := model.Diagram.Element(binding.Element)
		if !ok || element.Decorative {
			return fmt.Errorf("data model binding needs a semantic element: %q", binding.Element)
		}
		if pairs[binding] {
			return fmt.Errorf("duplicate data model binding for change %q and element %q", binding.Change, binding.Element)
		}
		pairs[binding], bound[binding.Change] = true, true
	}
	for _, change := range model.Changes {
		if !bound[change.ID] {
			return fmt.Errorf("data model change %q has no visual binding", change.ID)
		}
	}
	return nil
}
