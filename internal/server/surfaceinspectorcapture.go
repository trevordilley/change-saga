package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/inventoryview"
	"github.com/twentyideas/changesaga/internal/livingid"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/semanticgraph"
)

type inspectorCaptureSources struct {
	root      string
	view      CapturedViewContext
	document  *saga.Saga
	records   requirements.Document
	inventory requirements.InventoryCapture
	code      PinnedCodeSurfaceProducer
	usages    technicalUsageCache
	selected  *SelectedSnapshot
}

func selectedInspectorSources(ctx context.Context, selected SelectedSnapshot) (*inspectorCaptureSources, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := selected.ValidateSourceInputs(ctx); err != nil {
		return nil, err
	}
	doc, v, err := selected.loadNarrative(ctx)
	if err != nil {
		return nil, err
	}
	if !v.Valid {
		return nil, fmt.Errorf("inspectors require valid native narrative")
	}
	return newInspectorCaptureSources(ctx, selected.SagaRoot, doc, selected.View, PinnedCodeSurfaceProducer{SourceRoot: selected.SourceRoot}, selected)
}

// Both native demand and selected capture pair raw inventory checks with their
// real roots/code owner. Only the selected wrapper borrows extraction context.
func newInspectorCaptureSources(ctx context.Context, root string, doc *saga.Saga, view CapturedViewContext, code PinnedCodeSurfaceProducer, selected ...SelectedSnapshot) (*inspectorCaptureSources, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	options := requirements.LoadOptions{}
	var sources []currentrecord.GitSource
	if view.SagaGitSource.Repository != "" {
		options.GitSource = &view.SagaGitSource
		sources = append(sources, view.SagaGitSource)
	}
	var inventory requirements.InventoryCapture
	var records requirements.Document
	var err error
	if len(selected) == 1 && selected[0].inputs != nil {
		inventory, err = selected[0].loadInventory(ctx, doc.Manifest.ID)
		if err == nil {
			records, err = selected[0].loadProjectedRecords(ctx, doc.Manifest.ID)
		}
	} else {
		inventory, err = requirements.CaptureInventory(root, doc.Manifest.ID, sources...)
		if err == nil {
			records, err = requirements.LoadWithOptions(root, doc.Manifest.ID, options)
		}
		if err == nil {
			err = semanticgraph.ProjectSlideCriterionLinks(doc, &records)
		}
	}
	if err != nil {
		return nil, err
	}

	s := &inspectorCaptureSources{root: root, view: view, document: doc, records: records, inventory: inventory}
	if len(selected) == 1 {
		snapshot := selected[0]
		s.selected = &snapshot
	}
	s.code = code
	s.code.Document, s.code.inventory = doc, &s.inventory
	return s, nil
}

// CaptureSelectedTechnicalInspector is the demand equivalent of the finite
// dataset. It must run in the selected callback with its paired source root.
func CaptureSelectedTechnicalInspector(ctx context.Context, selected SelectedSnapshot, request SurfaceRequest) (SurfaceSpec, error) {
	s, err := selectedInspectorSources(ctx, selected)
	if err != nil {
		return SurfaceSpec{}, err
	}
	spec, err := s.capture(ctx, request)
	if err != nil {
		return SurfaceSpec{}, err
	}
	if err := selected.ValidateSourceInputs(ctx); err != nil {
		return SurfaceSpec{}, err
	}
	return spec, nil
}
func (s *inspectorCaptureSources) capture(ctx context.Context, request SurfaceRequest) (SurfaceSpec, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	if _, err := request.canonical(); err != nil {
		return SurfaceSpec{}, err
	}
	if request.Kind == SurfacePinnedCode {
		a, ok := request.CanonicalArgs.(PinnedCodeArgs)
		if !ok {
			return SurfaceSpec{}, fmt.Errorf("invalid native code request")
		}
		// Validate native admission/status before the accepted code capture, whose
		// internal-only documentation panel is not itself a full HTTP drawer.
		if err := s.validate(request.LogicalPath, TechnicalInspectorArgs{Target: a.Target, ContentDigest: a.ContentDigest, Board: a.Board, Element: a.Element, Relationship: a.Relationship, Interaction: a.Interaction, Item: a.Item, Panel: a.Panel, Saved: a.Saved}); err != nil {
			return SurfaceSpec{}, err
		}
		spec, err := s.code.DescribeSurface(ctx, s.view, request)
		if err != nil {
			return SurfaceSpec{}, err
		}
		input := spec.OwnedInputs.(PinnedCodeSurfaceInputs)
		if input.Diagram != nil && input.Diagram.Scope != nil {
			scope := input.Diagram.Scope
			for _, group := range scope.Groups {
				for _, owner := range group.Owners {
					spec.Dependencies = append(spec.Dependencies, inspectorDocumentationRead(owner.Pin, owner.Relationship))
				}
			}
			for _, owner := range scope.WithoutCode {
				spec.Dependencies = append(spec.Dependencies, inspectorDocumentationRead(owner.Pin, owner.Relationship))
			}
		}
		spec.Dependencies = append(spec.Dependencies, s.visualReads()...)
		return spec, ctx.Err()
	}
	a, ok := request.CanonicalArgs.(TechnicalInspectorArgs)
	if !ok || request.Kind != SurfaceTechnicalInspector || request.Representation != RepresentationInspector {
		return SurfaceSpec{}, fmt.Errorf("invalid native inspector request")
	}
	if err := s.validate(request.LogicalPath, a); err != nil {
		return SurfaceSpec{}, err
	}
	wanted, err := TechnicalInspectorRequest(request.LogicalPath, a).canonical()
	actual, actualErr := request.canonical()
	if err != nil || actualErr != nil || string(wanted) != string(actual) {
		return SurfaceSpec{}, inspectorError(400, "Invalid native inspector representation")
	}
	raw := technicalInspectorInputs{SagaID: s.document.Manifest.ID, Code: PinnedCodeSurfaceInputs{InventoryVisuals: s.inventory.Visuals}}
	var reads []SurfaceRequest
	inventory := &s.inventory.Inventory
	pins := []saga.DocumentationLink{}
	pin := saga.DocumentationLink{Target: a.Target, Revision: a.ContentDigest}
	switch request.LogicalPath {
	case "/api/whiteboard-element":
		revision, e, err := s.boardElement(a)
		if err != nil {
			return SurfaceSpec{}, err
		}
		item := requirements.WhiteboardItem(raw.SagaID, a.Board, *revision, e)
		// Geometry, paths and unrelated elements are not consumed by this partial;
		// the requested whole-board digest remains in the contextual request key.
		raw.Board = &inspectorBoardInputs{RevisionID: revision.ID, Element: diagram.Element{ID: e.ID, Kind: e.Kind, Record: e.Record, Documentation: e.Documentation, Source: e.Source, Evidence: e.Evidence, Selections: e.Selections}, ItemTarget: item.Target, Label: item.Label}
		raw.Stories = captureInspectorWhiteboardStories(s.records, *item)
		if e.Record != "" {
			raw.Record, err = s.captureRecord(e.Record)
			if err != nil {
				return SurfaceSpec{}, err
			}
		}
		if len(e.Evidence)+len(e.Selections) > 0 {
			reads = append(reads, PinnedCodeSurfaceRequest(request.LogicalPath, PinnedCodeArgs{Board: a.Board, ContentDigest: a.ContentDigest, Element: a.Element, Panel: "code", Saved: a.Saved}))
		}
		docPin := e.Documentation
		if docPin == nil && e.Source != nil && e.Kind != "prototype" {
			docPin = &saga.DocumentationLink{Target: e.Source.Target, Revision: e.Source.Revision}
		}
		if docPin != nil && validInspectorPin(raw.SagaID, *docPin) {
			reads = append(reads, TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: docPin.Target, ContentDigest: docPin.Revision, Item: item.Target, Relationship: sourceRelationship(e)}))
		}
	case "/api/diagram-annotation":
		revision := inventory.Pinned(pin)
		pins = append(pins, pin)
		if a.Relationship == "" {
			var err error
			raw.Stories, err = captureInspectorDiagramStories(s.document, s.records, pin)
			if err != nil {
				return SurfaceSpec{}, err
			}
		}
		evidence := revision.Code
		for _, edge := range revision.Relationships {
			if edge.ID == a.Relationship {
				evidence = edge.Code
			}
		}
		hasCode := len(evidence) > 0
		if a.Relationship == "" && inventory.Find(pin.Target).Kind == requirements.KindERD {
			for _, member := range revision.Directory {
				if r := inventory.Pinned(member); r != nil {
					hasCode = hasCode || len(r.Code) > 0
					for _, edge := range r.Relationships {
						hasCode = hasCode || len(edge.Code) > 0
					}
				}
			}
		}
		reads = append(reads, TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: a.Target, ContentDigest: a.ContentDigest, Relationship: a.Relationship}))
		if hasCode {
			reads = append(reads, PinnedCodeSurfaceRequest(request.LogicalPath, PinnedCodeArgs{Target: a.Target, ContentDigest: a.ContentDigest, Relationship: a.Relationship, Panel: "code"}))
		}
	case "/api/documentation":
		pins = append(pins, pin)
		record, revision := inventory.Find(pin.Target), inventory.Pinned(pin)
		codeRequest := PinnedCodeSurfaceRequest(request.LogicalPath, PinnedCodeArgs{Target: a.Target, ContentDigest: a.ContentDigest, Relationship: a.Relationship, Item: a.Item})
		spec, err := s.code.DescribeSurface(ctx, s.view, codeRequest)
		if err != nil {
			return SurfaceSpec{}, err
		}
		raw.Code = spec.OwnedInputs.(PinnedCodeSurfaceInputs)
		// Item selection hops and exact definitions are captured through the same
		// accepted saved-selection resolver, never re-resolved after the callback.
		if item := findItem(s.document, a.Item); item != nil {
			for _, selection := range item.Selections {
				pins = append(pins, selection.Path...)
			}
		}
		if record.Kind == requirements.KindERD {
			var refs []coderef.Reference
			for _, member := range revision.Directory {
				if r := inventory.Pinned(member); r != nil {
					refs = append(refs, requirements.References(r.Code)...)
					for _, edge := range r.Relationships {
						refs = append(refs, requirements.References(edge.Code)...)
					}
				}
			}
			if len(refs) > 0 {
				resolver, head, close, err := s.code.codeContext(ctx, s.view)
				if err != nil {
					return SurfaceSpec{}, err
				}
				raw.Evidence, err = captureCode(ctx, resolver, head, refs, "data model", true, false, !s.code.AllowUnavailable)
				close()
				if err != nil {
					return SurfaceSpec{}, err
				}
			}
		}
		reads = append(reads, TechnicalUsagesRequest(a.Target))
		for _, member := range revision.Components {
			reads = append(reads, inspectorDocumentationRead(member, ""))
		}
		if record.CurrentRevision != nil && inventory.LinkStatus(pin) != "current" {
			reads = append(reads, inspectorDocumentationRead(saga.DocumentationLink{Target: pin.Target, Revision: requirements.ContentPin(pin.Target, record.CurrentRevision.ID)}, ""))
		}
		if record.Kind == requirements.KindERD {
			for _, member := range revision.Directory {
				reads = append(reads, inspectorDocumentationRead(member, ""))
				if entity := inventory.Pinned(member); entity != nil {
					for _, edge := range entity.Relationships {
						reads = append(reads, inspectorDocumentationRead(member, edge.ID))
					}
				}
			}
		}
		for _, edge := range revision.Interactions {
			reads = append(reads, TechnicalInspectorRequest(request.LogicalPath, TechnicalInspectorArgs{Target: a.Target, ContentDigest: a.ContentDigest, Interaction: edge.ID}))
		}
		for _, edge := range revision.Relationships {
			reads = append(reads, TechnicalInspectorRequest(request.LogicalPath, TechnicalInspectorArgs{Target: a.Target, ContentDigest: a.ContentDigest, Relationship: edge.ID}))
		}
	case "/api/technical-usages":
		var index technicalUsageIndex
		var indexErr error
		if s.selected != nil && s.selected.inputs != nil {
			index, indexErr = s.selected.loadTechnicalUsageIndex(ctx)
		} else {
			index, indexErr = s.usages.get(ctx, s.document, *inventory)
		}
		if indexErr != nil {
			return SurfaceSpec{}, indexErr
		}
		raw.Uses = index.index.Uses(a.Target, inventoryview.UseOptions{Depth: 1, Limit: inventoryview.MaxLimit})
		for _, use := range raw.Uses.Uses {
			raw.UseLabels = append(raw.UseLabels, index.usageLabels(use))
			pins = append(pins, use.Path...)
			if use.Owner != "" {
				pins = append(pins, saga.DocumentationLink{Target: use.Owner, Revision: use.OwnerRevision})
			}
		}
	}
	if len(pins) > 0 {
		var err error
		raw.Inventory, err = captureInspectorInventory(inventory, pins, request.LogicalPath == "/api/documentation" && inventory.Find(pin.Target).Kind == requirements.KindDataEntity, pin.Target)
		if err != nil {
			return SurfaceSpec{}, err
		}
	}
	// Raw Inventory intentionally defers every native visual consistency check.
	// They are dependencies even if none of their SVG bytes appear in this drawer.
	reads = append(reads, s.visualReads()...)
	bytes, err := json.Marshal(raw)
	if err != nil {
		return SurfaceSpec{}, err
	}
	var owned technicalInspectorInputs
	if err = json.Unmarshal(bytes, &owned); err != nil {
		return SurfaceSpec{}, err
	}
	return NewSurfaceSpec(request, owned, narrativeRenderer(), reads)
}
func sourceRelationship(e diagram.Element) string {
	if e.Documentation == nil && e.Source != nil {
		return e.Source.Relationship
	}
	return ""
}
func validInspectorPin(sagaID string, pin saga.DocumentationLink) bool {
	return saga.ValidDocumentationLink(sagaID, pin) || saga.ValidPinOfKinds(sagaID, pin, requirements.KindERD)
}
func inspectorError(status int, message string) error {
	return &selectionError{status: status, message: message}
}
func (s *inspectorCaptureSources) validate(path string, a TechnicalInspectorArgs) error {
	if path == "/api/whiteboard-element" {
		if a.Target != "" || a.Relationship != "" || a.Interaction != "" || a.Item != "" || (a.Panel != "" && a.Panel != "code") {
			return inspectorError(400, "Invalid whiteboard element selection")
		}
		_, _, err := s.boardElement(a)
		return err
	}
	if path == "/api/technical-usages" {
		if a != (TechnicalInspectorArgs{Target: a.Target}) {
			return inspectorError(400, "Invalid definition reference")
		}
		if _, _, ok := technicalTargetParts(a.Target); !ok || !strings.HasPrefix(a.Target, "urn:change-saga:"+s.document.Manifest.ID+":") {
			return inspectorError(400, "Invalid definition reference")
		}
		if s.inventory.Inventory.Find(a.Target) == nil {
			return inspectorError(404, "The definition is missing.")
		}
		return nil
	}
	if path != "/api/documentation" && path != "/api/diagram-annotation" {
		return inspectorError(404, "Unknown native inspector")
	}
	if a.Board != "" || a.Element != "" || a.Saved || (a.Panel != "" && (path != "/api/diagram-annotation" || a.Panel != "code")) {
		return inspectorError(400, "Invalid documentation reference")
	}
	pin := saga.DocumentationLink{Target: a.Target, Revision: a.ContentDigest}
	if !validInspectorPin(s.document.Manifest.ID, pin) {
		return inspectorError(400, "Invalid documentation reference")
	}
	revision := s.inventory.Inventory.Pinned(pin)
	if revision == nil {
		if path == "/api/diagram-annotation" {
			return inspectorError(404, "The saved definition is missing. Nothing was substituted.")
		}
		return inspectorError(404, "The referenced definition or revision is missing. The saved link has not been replaced.")
	}
	if a.Interaction != "" {
		if path != "/api/documentation" || a.Relationship != "" {
			return inspectorError(400, "Invalid documentation reference")
		}
		for _, edge := range revision.Interactions {
			if edge.ID == a.Interaction {
				return nil
			}
		}
		return inspectorError(404, "Interaction not found in the saved revision")
	}
	if a.Relationship != "" {
		for _, edge := range revision.Relationships {
			if edge.ID == a.Relationship {
				return nil
			}
		}
		if path == "/api/diagram-annotation" {
			return inspectorError(404, "The relationship is missing from the saved revision.")
		}
		return inspectorError(404, "Relationship not found in the saved revision. Nothing was substituted.")
	}
	return nil
}
func (s *inspectorCaptureSources) boardElement(a TechnicalInspectorArgs) (*requirements.WhiteboardRevision, diagram.Element, error) {
	if !livingid.ValidID(a.Board) || !currentrecord.ValidDigest(a.ContentDigest) || !saga.ValidMarkdownAnchor(a.Element) {
		return nil, diagram.Element{}, inspectorError(400, "An exact whiteboard content digest and element are required.")
	}
	selected := ""
	if a.Saved {
		selected = a.ContentDigest
	}
	options := requirements.LoadOptions{}
	if s.view.SagaGitSource.Repository != "" {
		options.GitSource = &s.view.SagaGitSource
	}
	revision, err := requirements.LoadWhiteboardWithOptions(s.root, s.document.Manifest.ID, a.Board, selected, options)
	if err != nil || revision == nil {
		return nil, diagram.Element{}, inspectorError(404, "The whiteboard is unavailable. Nothing was substituted.")
	}
	if whiteboardContentDigest(*revision) != a.ContentDigest {
		return nil, diagram.Element{}, inspectorError(409, "The whiteboard changed since this page was opened. Reload it before inspecting replacement evidence.")
	}
	e, ok := revision.Document.Element(a.Element)
	if !ok || e.Decorative {
		return nil, e, inspectorError(404, "The saved element is unavailable.")
	}
	return revision, e, nil
}
func (s *inspectorCaptureSources) visualReads() []SurfaceRequest {
	var reads []SurfaceRequest
	for _, v := range s.inventory.Visuals {
		reads = append(reads, InventoryVisualRequest(v))
	}
	return reads
}

// Only definitions actually read by the selected projection participate in its
// key. Reverse incoming relationships and ERD memberships are native authored
// dependencies; another unrelated board or record is not.
func captureInspectorInventory(inventory *requirements.Inventory, pins []saga.DocumentationLink, reverse bool, target string) (requirements.InventoryInputs, error) {
	if reverse {
		for _, r := range inventory.Records {
			if r.CurrentRevision == nil {
				continue
			}
			include := false
			if r.Kind == requirements.KindDataEntity && r.Target != target {
				for _, edge := range r.CurrentRevision.Relationships {
					include = include || edge.Destination.Target == target
				}
			}
			if r.Kind == requirements.KindERD {
				for _, member := range r.CurrentRevision.Directory {
					include = include || member.Target == target
				}
			}
			if include {
				pins = append(pins, saga.DocumentationLink{Target: r.Target, Revision: requirements.ContentPin(r.Target, r.CurrentRevision.ID)})
			}
		}
	}
	seen := map[saga.DocumentationLink]bool{}
	targets := map[string]bool{}
	for i := 0; i < len(pins); i++ {
		if len(pins) > 100000 {
			return requirements.InventoryInputs{}, fmt.Errorf("inspector saved pin closure exceeds native bound")
		}
		pin := pins[i]
		if seen[pin] {
			continue
		}
		seen[pin] = true
		targets[pin.Target] = true
		if r := inventory.Pinned(pin); r != nil {
			pins = append(pins, technicalRevisionPins(*r, pin.Target)...)
		}
	}
	// The selected native inventory was already loaded and the complete pin
	// closure resolved above. Detach only the records this drawer consumes,
	// rather than serializing every record and throwing most of it away.
	selected := *inventory
	selected.Records = nil
	for _, record := range inventory.Records {
		if targets[record.Target] {
			selected.Records = append(selected.Records, record)
		}
	}
	inputs, err := selected.CaptureInputs(pins)
	if err != nil {
		return inputs, err
	}
	// Preserve the native empty-array spelling after filtering a nonempty
	// inventory, including an unresolved saved pin.
	if len(inventory.Records) > 0 && inputs.Records == nil {
		inputs.Records = []requirements.InventoryRecordInputs{}
	}
	return inputs, nil
}

func inspectorDocumentationRead(pin saga.DocumentationLink, relationship string) SurfaceRequest {
	return TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: pin.Target, ContentDigest: pin.Revision, Relationship: relationship})
}
