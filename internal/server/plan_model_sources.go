package server

import (
	"net/http"
	"sort"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// A baseline is an exact canonical pin, not a name match. The current overall
// ERD supplies navigation only when it actually depicts that same saved source.
func (a *app) planModelSources(r *http.Request, plan *saga.Plan, sagaID string) func(diagram.SourceReference) planModelSourceView {
	if plan.DataModel == nil || plan.DataModel.Diagram == nil {
		return nil
	}
	hasSources := false
	for _, element := range plan.DataModel.Diagram.Elements {
		hasSources = hasSources || element.Source != nil
	}
	if !hasSources {
		return nil
	}
	inventory, inventoryErr := a.sagaFiles(r.Context()).inventory(sagaID)
	return planModelSourceResolver(a.root, sagaID, inventory, inventoryErr, requirements.LoadOptions{})
}

// planModelSourceResolver captures exact native baseline/navigation metadata.
// The composition loader does not render; original GitSource bounds saved pins.
func planModelSourceResolver(root, sagaID string, inventory requirements.Inventory, inventoryErr error, options requirements.LoadOptions) func(diagram.SourceReference) planModelSourceView {
	destinations := map[diagram.SourceReference][]planLink{}
	boardNote := "No overall ERD is assigned. The assessed definition remains independently addressable."
	if metadata, err := requirements.LoadWhiteboardMetadata(root, sagaID); err == nil && metadata.Roles["erd"] != "" {
		id := metadata.Roles["erd"]
		boardNote = "The overall ERD could not be opened. The assessed baseline has not changed."
		if revision, inputs, err := requirements.LoadWhiteboardCompositionWithOptions(root, sagaID, id, "", options); err == nil && revision != nil {
			if composition, err := inputs.Resolve(); err == nil {
				if description, err := composition.Describe(""); err == nil {
					boardNote = "This exact baseline is not depicted in the current overall ERD. No different content was substituted."
					base := whiteboardMetadataHref(metadata, id, whiteboardContentDigest(*revision))
					seenPaths := map[string]bool{}
					for _, instance := range append(description.Elements, description.Connections...) {
						if seenPaths[instance.Path] {
							continue
						}
						seenPaths[instance.Path] = true
						if instance.Source != nil && (instance.Element.Kind == "node" || instance.Element.Kind == "edge" || instance.Element.Kind == "connection" || (instance.Element.Kind == "binding" && instance.Bounds != nil)) {
							destinations[*instance.Source] = append(destinations[*instance.Source], planLink{Title: instance.Path, Href: whiteboardFocusHref(base, instance.Path)})
						}
					}
				}
			}
		}
	}
	cache := map[diagram.SourceReference]planModelSourceView{}
	return func(source diagram.SourceReference) planModelSourceView {
		if view, ok := cache[source]; ok {
			return view
		}
		view := planModelSourceView{Target: source.Target, Digest: source.Revision, Name: source.Target, State: "unresolved", Note: "The exact assessed baseline is unavailable. Nothing was substituted."}
		pin := saga.DocumentationLink{Target: source.Target, Revision: source.Revision}
		if inventoryErr == nil && saga.ValidPinOfKinds(sagaID, pin, requirements.KindDataEntity) {
			if entity := inventory.Pinned(pin); entity != nil {
				view.Name = entity.Name
				found := source.Relationship == ""
				for _, edge := range entity.Relationships {
					if edge.ID == source.Relationship {
						view.Name += " · " + edge.Label
						found = true
					}
				}
				if found {
					view.State, view.Href, view.Note = inventory.LinkStatus(pin), technicalPinHref(pin, inventory), boardNote
					view.ERD = append([]planLink(nil), destinations[source]...)
					sort.Slice(view.ERD, func(i, j int) bool { return view.ERD[i].Title < view.ERD[j].Title })
					if len(view.ERD) > 0 {
						view.Note = "The ERD link preserves the exact board content and its depicted entity baseline."
					}
				}
			}
		}
		cache[source] = view
		return view
	}
}
