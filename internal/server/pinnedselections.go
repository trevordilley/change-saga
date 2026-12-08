package server

import (
	"context"
	"errors"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// CapturedItemSelections retains native path diagnostics independently from code
// currency. Missing authored paths remain meaningful inspector content.
type CapturedItemSelections struct {
	View       itemSelectionsView
	Selected   []CapturedCode
	Containing []CapturedCode
}

func (p PinnedCodeSurfaceProducer) captureItemSelections(ctx context.Context, view CapturedViewContext, inventory requirements.Inventory, pin saga.DocumentationLink, target string) (*CapturedItemSelections, error) {
	item := findItem(p.Document, target)
	if item == nil {
		parts := strings.Split(target, ":")
		if len(parts) == 7 && parts[0] == "urn" && parts[1] == "change-saga" && parts[2] == p.Document.Manifest.ID && parts[3] == "whiteboard" && parts[5] == "element" {
			options := requirements.LoadOptions{}
			if view.SagaGitSource.Repository != "" {
				options.GitSource = &view.SagaGitSource
			}
			revision, err := requirements.LoadWhiteboardWithOptions(p.Document.Root, p.Document.Manifest.ID, parts[4], "", options)
			if err != nil {
				return nil, err
			}
			if revision != nil {
				if element, ok := revision.Document.Element(parts[6]); ok {
					item = requirements.WhiteboardItem(p.Document.Manifest.ID, parts[4], *revision, element)
				}
			}
		}
	}
	return p.captureSelectionsForItem(ctx, view, inventory, pin, item)
}

func (p PinnedCodeSurfaceProducer) captureSelectionsForItem(ctx context.Context, view CapturedViewContext, inventory requirements.Inventory, pin saga.DocumentationLink, item *saga.Item) (*CapturedItemSelections, error) {
	if item == nil || item.Documentation == nil {
		return nil, nil
	}
	captured := &CapturedItemSelections{View: itemSelectionsView{Item: item.Target, Label: item.Label, View: item.DocumentationView}}
	if captured.View.Label == "" {
		captured.View.Label = item.ID
	}
	if *item.Documentation != pin {
		captured.View.Mismatch = true
		return captured, nil
	}
	if len(item.Selections) == 0 {
		return captured, nil
	}
	resolver, head, close, err := p.codeContext(ctx, view)
	if err != nil {
		return nil, err
	}
	defer close()
	for _, selection := range item.Selections {
		sv := selectionView{ID: selection.ID, Evidence: selection.Evidence}
		for _, hop := range selection.Path {
			kind, _, _ := technicalTargetParts(hop.Target)
			sv.Hops = append(sv.Hops, selectionHopView{Name: entityName(inventory, hop), Kind: technicalKindTitle(kind), Href: technicalPinHref(hop, inventory), Status: inventory.LinkStatus(hop)})
		}
		resolution, err := inventory.ResolveSelection(pin, selection)
		var problem *requirements.SelectionError
		var containing CapturedCode
		switch {
		case errors.As(err, &problem):
			sv.ProblemCode, sv.Problem = string(problem.Code), problem.Message
		case err != nil:
			sv.ProblemCode, sv.Problem = "unresolved", err.Error()
		default:
			sv.OwnerEdge = resolution.OwnerEdge
			containing, err = captureCode(ctx, resolver, head, []coderef.Reference{resolution.Evidence.Reference}, "selection", false, false, !p.AllowUnavailable)
			if err != nil {
				return nil, err
			}
			if len(containing.References) > 0 {
				sv.Containing, sv.ContainingStale = containing.References[0].LocationLabel, containing.References[0].Stale
			}
		}
		selected, err := captureCode(ctx, resolver, head, []coderef.Reference{selection.Code}, "selection", false, true, !p.AllowUnavailable)
		if err != nil {
			return nil, err
		}
		switch {
		case resolver == nil:
			sv.Integrity = "unknown: the code repository is not available"
		case requirements.VerifySelectedBytes(ctx, resolver.Author, selection) != nil:
			sv.Integrity = "differs: the saved digest does not match the selected lines at their commit"
		default:
			sv.Integrity = "matches"
		}
		captured.View.Selections = append(captured.View.Selections, sv)
		captured.Selected = append(captured.Selected, selected)
		captured.Containing = append(captured.Containing, containing)
	}
	return captured, ctx.Err()
}

func projectCapturedSelections(input CapturedItemSelections) *itemSelectionsView {
	view := input.View
	view.Selections = append([]selectionView(nil), input.View.Selections...)
	for index := range view.Selections {
		view.Selections[index].Selected = projectCapturedCode(input.Selected[index])
	}
	return &view
}
