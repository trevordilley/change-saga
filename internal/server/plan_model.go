package server

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html/template"
	"strings"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/saga"
)

type planModelView struct {
	Whiteboard *whiteboardView
	Changes    []planModelChangeRow
	Selections []planModelSelection
}

type planModelChangeRow struct {
	saga.PlanDataRelationChange
	Drawer, Focus string
}

type planModelSelection struct {
	ID      string
	Changes []saga.PlanDataRelationChange
	Sources []planModelSourceView
}

type planModelSourceView struct {
	Name, Target, Digest, State, Href, Note string
	ERD                                     []planLink
}

func makePlanModelView(plan *saga.Plan, resolvers ...func(diagram.SourceReference) planModelSourceView) (*planModelView, error) {
	view := &planModelView{}
	model := plan.DataModel
	if model == nil {
		return view, nil
	}
	changes := map[string]saga.PlanDataRelationChange{}
	sources := map[string]planModelSourceView{}
	if model.Diagram != nil {
		for _, element := range model.Diagram.Elements {
			if element.Source != nil {
				source := planModelSourceView{Target: element.Source.Target, Digest: element.Source.Revision, State: "unresolved", Note: "The exact assessed baseline is unavailable. Nothing was substituted."}
				if len(resolvers) > 0 {
					source = resolvers[0](*element.Source)
				}
				sources[element.ID] = source
			}
		}
	}
	for _, change := range model.Changes {
		changes[change.ID] = change
		drawer := "plan-model-change-" + domID(plan.Target+":"+change.ID)
		row := planModelChangeRow{PlanDataRelationChange: change, Drawer: drawer}
		if model.Diagram != nil {
			for _, binding := range model.Bindings {
				if binding.Change != change.ID {
					continue
				}
				element, _ := model.Diagram.Element(binding.Element)
				for parent := element.Parent; parent != ""; {
					owner, _ := model.Diagram.Element(parent)
					if owner.Kind == "group" && owner.Shape == "section" {
						row.Focus = boardElementPath(*model.Diagram, parent)
						break
					}
					parent = owner.Parent
				}
				break
			}
		}
		view.Changes = append(view.Changes, row)
		selection := planModelSelection{ID: drawer, Changes: []saga.PlanDataRelationChange{change}}
		seen := map[string]bool{}
		for _, binding := range model.Bindings {
			if source, ok := sources[binding.Element]; ok && binding.Change == change.ID && !seen[binding.Element] {
				selection.Sources = append(selection.Sources, source)
				seen[binding.Element] = true
			}
		}
		view.Selections = append(view.Selections, selection)
	}
	if model.Diagram == nil {
		return view, nil
	}
	composition, err := diagram.ResolveComposition(*model.Diagram, nil)
	if err != nil {
		return nil, err
	}
	data, err := composition.Render(diagram.Options{Title: plan.Title + " — Data Model", Description: model.Summary, Interactive: true})
	if err != nil {
		return nil, err
	}
	visual, err := inlineDiagramSVG(data, "plan-model-"+domID(plan.ID)+"-")
	if err != nil {
		return nil, err
	}
	description, err := composition.Describe("")
	if err != nil {
		return nil, err
	}
	encoded, _ := json.Marshal(model)
	board := &whiteboardView{ID: "plan-" + plan.ID + "-data-model", Name: plan.Title + " · Data Model", Href: planHref(plan.ID) + "/data-model", Revision: fmt.Sprintf("sha256:%x", sha256.Sum256(encoded)), Description: model.Summary}
	if board.Description == "" {
		board.Description = "Proposed relationship changes. Select a bound entity or relationship to inspect what changes and why."
	}
	if model.Diagram.Viewport != nil {
		opening, _ := json.Marshal(model.Diagram.Viewport)
		board.Viewport = string(opening)
	}
	geometry := []whiteboardGeometry{}
	for _, instance := range description.Elements {
		geometry = append(geometry, whiteboardGeometry{Path: instance.Path, Bounds: instance.Bounds, LabelBox: instance.Element.LabelBox, Transform: instance.Transform, Bends: instance.Element.Bends, Curve: instance.Element.Curve})
		if instance.Element.Kind == "group" && instance.Element.Shape == "section" {
			board.Sections = append(board.Sections, whiteboardSectionView{Path: instance.Path, Title: instance.Element.Label})
		}
		if instance.Element.Note != "" {
			board.Notes = append(board.Notes, whiteboardNoteView{Path: instance.Path, Popover: notePopoverView{Label: diagram.AccessibleName(instance.Element), Note: markdownWithAnchors(instance.Element.Note, "plan-model-note-"+domID(instance.Path))}})
		}
	}
	metadata, _ := json.Marshal(geometry)
	board.Metadata = string(metadata)
	board.Abstraction = whiteboardAbstractionMetadata(*model.Diagram, composition)
	if model.Diagram.Abstraction != nil {
		board.Levels = model.Diagram.Abstraction.Levels
	}
	byElement := map[string][]saga.PlanDataRelationChange{}
	for _, binding := range model.Bindings {
		byElement[binding.Element] = append(byElement[binding.Element], changes[binding.Change])
	}
	tree, err := readPresentationSVG(visual)
	if err != nil {
		return nil, err
	}
	nodes := map[string]*presentationSVG{}
	tree.walk(func(node *presentationSVG) {
		if path := node.attr("data-instance-path"); path != "" {
			nodes[path] = node
		}
	})
	for _, element := range model.Diagram.Elements {
		selected := byElement[element.ID]
		source, hasSource := sources[element.ID]
		if len(selected) == 0 && !hasSource {
			continue
		}
		path := boardElementPath(*model.Diagram, element.ID)
		drawer := "plan-model-element-" + domID(plan.Target+":"+element.ID)
		selection := planModelSelection{ID: drawer, Changes: selected}
		if hasSource {
			selection.Sources = []planModelSourceView{source}
		}
		view.Selections = append(view.Selections, selection)
		labels := []string{}
		if hasSource {
			labels = append(labels, "Assessed baseline: "+diagram.AccessibleName(element))
		}
		for _, change := range selected {
			labels = append(labels, change.Operation+": "+change.Relation)
		}
		node := nodes[path]
		if node == nil {
			return nil, fmt.Errorf("data model element %q was not rendered", element.ID)
		}
		node.set("data-whiteboard-action", "plan-model")
		node.set("data-plan-model-element", element.ID)
		node.set("data-plan-drawer", drawer)
		node.set("data-plan-drawer-title", "Relationship changes")
		node.set("data-plan-drawer-beside", "true")
		node.set("aria-label", strings.Join(labels, "; "))
	}
	board.Visual = template.HTML(tree.markup()) // #nosec G203 -- native renderer and SVG sanitizer, then escaped reader-only attributes.
	view.Whiteboard = board
	return view, nil
}
