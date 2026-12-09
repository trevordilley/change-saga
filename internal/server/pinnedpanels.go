package server

import (
	"context"
	"fmt"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/livingid"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

type CapturedDiagramCode struct {
	DOMID          string
	ReferenceCount int
	Scope          *diagramERDScope
}

func (p PinnedCodeSurfaceProducer) captureDiagramCode(ctx context.Context, view CapturedViewContext, args PinnedCodeArgs) ([]coderef.Reference, string, PinnedCodeSurfaceInputs, error) {
	input := PinnedCodeSurfaceInputs{Target: args.Target}
	fail := func(message string) ([]coderef.Reference, string, PinnedCodeSurfaceInputs, error) {
		return nil, "", input, fmt.Errorf("%s", message)
	}
	if args != (PinnedCodeArgs{Target: args.Target, ContentDigest: args.ContentDigest, Relationship: args.Relationship, Panel: "code"}) {
		return fail("invalid diagram code selection")
	}
	pin := saga.DocumentationLink{Target: args.Target, Revision: args.ContentDigest}
	if !saga.ValidDocumentationLink(p.Document.Manifest.ID, pin) && !saga.ValidPinOfKinds(p.Document.Manifest.ID, pin, requirements.KindERD) {
		return fail("invalid pinned diagram definition")
	}
	captured, err := p.codeInventory(view)
	if err != nil {
		return nil, "", input, err
	}
	inventory := captured.Inventory
	input.InventoryVisuals = captured.Visuals
	revision := inventory.Pinned(pin)
	if revision == nil {
		return fail("missing pinned diagram definition")
	}
	label, evidence := revision.Name, revision.Code
	if args.Relationship != "" {
		found := false
		for _, edge := range revision.Relationships {
			if edge.ID == args.Relationship {
				label, evidence, found = edge.Label, edge.Code, true
				break
			}
		}
		if !found {
			return fail("missing pinned relationship")
		}
	}
	input.Title = label
	metadata := &CapturedDiagramCode{DOMID: domID(pin.Revision + ":relationship:" + args.Relationship), ReferenceCount: len(evidence)}
	input.Diagram = metadata
	subject := "diagram element"
	if args.Relationship == "" && inventory.Find(pin.Target).Kind == requirements.KindERD {
		metadata.Scope = diagramERDEvidence(inventory, revision)
		metadata.ReferenceCount = len(metadata.Scope.Groups)
		evidence = make([]requirements.Evidence, len(metadata.Scope.Groups))
		for index, group := range metadata.Scope.Groups {
			evidence[index].Reference = group.reference
		}
		subject = "data model member"
	}
	return requirements.References(evidence), subject, input, ctx.Err()
}

func (p PinnedCodeSurfaceProducer) captureWhiteboardCode(ctx context.Context, view CapturedViewContext, args PinnedCodeArgs) ([]coderef.Reference, string, PinnedCodeSurfaceInputs, error) {
	input := PinnedCodeSurfaceInputs{}
	fail := func(status int, message string) ([]coderef.Reference, string, PinnedCodeSurfaceInputs, error) {
		return nil, "", input, &selectionError{status: status, message: message}
	}
	if args != (PinnedCodeArgs{Board: args.Board, ContentDigest: args.ContentDigest, Element: args.Element, Saved: args.Saved, Panel: "code"}) || !livingid.ValidID(args.Board) || !currentrecord.ValidDigest(args.ContentDigest) || !saga.ValidMarkdownAnchor(args.Element) {
		return fail(400, "An exact whiteboard content digest and element are required.")
	}
	options := requirements.LoadOptions{}
	if view.SagaGitSource.Repository != "" {
		options.GitSource = &view.SagaGitSource
	}
	selected := ""
	if args.Saved {
		selected = args.ContentDigest
	}
	revision, err := requirements.LoadWhiteboardWithOptions(p.Document.Root, p.Document.Manifest.ID, args.Board, selected, options)
	if err != nil || revision == nil {
		return fail(404, "The whiteboard is unavailable. Nothing was substituted.")
	}
	if whiteboardContentDigest(*revision) != args.ContentDigest {
		return fail(409, "The whiteboard changed since this page was opened. Reload it before inspecting replacement evidence.")
	}
	element, ok := revision.Document.Element(args.Element)
	if !ok || element.Decorative {
		return fail(404, "The saved element is unavailable.")
	}
	item := requirements.WhiteboardItem(p.Document.Manifest.ID, args.Board, *revision, element)
	input.Target, input.Title = item.Target, item.Label
	input.Diagram = &CapturedDiagramCode{DOMID: domID(requirements.ContentPin(item.Target, revision.ID)), ReferenceCount: len(element.Evidence) + len(element.Selections)}
	if len(element.Selections) > 0 && element.Documentation != nil {
		captured, err := p.codeInventory(view)
		if err != nil {
			return nil, "", input, err
		}
		inventory := captured.Inventory
		input.InventoryVisuals = captured.Visuals
		input.Selections, err = p.captureSelectionsForItem(ctx, view, inventory, *element.Documentation, item)
		if err != nil {
			return nil, "", input, err
		}
	}
	return element.Evidence, "whiteboard element", input, ctx.Err()
}

// A zero original source is the live path, not an explicit historical bound.
// Passing an empty variadic GitSource would suppress native saved-pin lookup.
func (p PinnedCodeSurfaceProducer) codeInventory(view CapturedViewContext) (requirements.InventoryCapture, error) {
	if p.inventory != nil {
		if err := requirePinnedInventoryVisuals(*p.inventory); err != nil {
			return requirements.InventoryCapture{}, err
		}
		return *p.inventory, nil
	}
	if view.SagaGitSource.Repository != "" {
		return requirements.CaptureInventory(p.Document.Root, p.Document.Manifest.ID, view.SagaGitSource)
	}
	return requirements.CaptureInventory(p.Document.Root, p.Document.Manifest.ID)
}
