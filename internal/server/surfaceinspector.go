package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"net/url"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/inventoryview"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

const SurfaceTechnicalInspector SurfaceKind = "technical-inspector"

// These are actual native selectors. Code panels retain their accepted typed
// requests, including saved-board and contextual digest inputs.
type TechnicalInspectorArgs struct {
	Target, ContentDigest, Board, Element, Relationship, Interaction, Item, Panel string
	Saved                                                                         bool
}

func (a TechnicalInspectorArgs) canonicalSurfaceArgs() ([]byte, error) {
	for _, v := range []string{a.Target, a.ContentDigest, a.Board, a.Element, a.Relationship, a.Interaction, a.Item, a.Panel} {
		if strings.TrimSpace(v) != v || strings.ContainsAny(v, "\x00\r\n") {
			return nil, fmt.Errorf("invalid inspector selector")
		}
	}
	return json.Marshal(a)
}

// TechnicalInspectorRequest selects a complete native partial. Only interaction
// responses and explicit code panels are identical to accepted pinned-code units.
// A documentation relationship still includes its complete definition wrapper.
func TechnicalInspectorRequest(path string, a TechnicalInspectorArgs) SurfaceRequest {
	if (path == "/api/whiteboard-element" || path == "/api/diagram-annotation") && a.Panel == "code" || path == "/api/documentation" && a.Interaction != "" {
		return PinnedCodeSurfaceRequest(path, PinnedCodeArgs{Target: a.Target, ContentDigest: a.ContentDigest, Board: a.Board, Element: a.Element, Relationship: a.Relationship, Interaction: a.Interaction, Item: a.Item, Panel: a.Panel, Saved: a.Saved})
	}
	return SurfaceRequest{Kind: SurfaceTechnicalInspector, Representation: RepresentationInspector, LogicalPath: path, CanonicalArgs: a}
}
func TechnicalUsagesRequest(target string) SurfaceRequest {
	return TechnicalInspectorRequest("/api/technical-usages", TechnicalInspectorArgs{Target: target})
}

type inspectorBoardInputs struct {
	RevisionID        string
	Element           diagram.Element
	ItemTarget, Label string
}
type inspectorRecordLocation struct{ Kind, Title, Chapter, Href string }
type inspectorLinkedBoardElement struct{ ID, Parent, Label string }
type inspectorLinkedBoard struct{ Elements []inspectorLinkedBoardElement }
type inspectorRecordInputs struct {
	Target             string
	Story              *inspectorStoryContent
	FeatureTitle, Name string
	Location           *inspectorRecordLocation
	Board              *inspectorLinkedBoard
}

// All fields are raw authored records, captured code or native status/query
// receipts. No HTML, Markdown projection, roots, callbacks or resolvers escape.
type technicalInspectorInputs struct {
	SagaID    string
	Inventory requirements.InventoryInputs
	Board     *inspectorBoardInputs
	Stories   []inspectorStoryFact
	Record    *inspectorRecordInputs
	Code      PinnedCodeSurfaceInputs
	Evidence  CapturedCode
	Uses      inventoryview.UsePage
	UseLabels []technicalUsageLabels
}

func (i technicalInspectorInputs) preparesSurfaceInputs() bool {
	return len(i.Code.InventoryVisuals) > 0
}

func (i technicalInspectorInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	code, err := i.Code.canonicalSurfaceInputs()
	if err != nil {
		return nil, err
	}
	i.Code = PinnedCodeSurfaceInputs{}
	evidence := i.Evidence.nativeRenderInputs()
	i.Evidence = CapturedCode{}
	data, err := json.Marshal(struct {
		Raw      technicalInspectorInputs
		Code     []fragmentcache.InputValue
		Evidence capturedCodeRenderInputs
	}{i, code, evidence})
	return []fragmentcache.InputValue{{Name: "native-inspector-inputs", Value: data}}, err
}

type TechnicalInspectorSurfaceProducer struct {
	Dataset  *TechnicalInspectorDataset
	Template *template.Template
	// Native demand supplies the paired current raw owner, never an extracted
	// snapshot or a second catalog/cache identity.
	live *inspectorCaptureSources
}

var _ SurfaceProducer = TechnicalInspectorSurfaceProducer{}

func (p TechnicalInspectorSurfaceProducer) DescribeSurface(ctx context.Context, view CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	if _, err := request.canonical(); err != nil {
		return SurfaceSpec{}, err
	}
	if p.live != nil {
		return p.live.capture(ctx, request)
	}
	if p.Dataset == nil {
		return SurfaceSpec{}, fmt.Errorf("inspector requires captured native inputs")
	}
	return p.Dataset.describe(request)
}
func (p TechnicalInspectorSurfaceProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	tmpl := p.Template
	if tmpl == nil {
		var err error
		tmpl, err = newPageTemplate()
		if err != nil {
			return SurfaceResponse{}, err
		}
	}
	if spec.Kind == SurfacePinnedCode {
		return (PinnedCodeSurfaceProducer{Template: tmpl}).RenderSurface(ctx, spec)
	}
	i, ok := spec.OwnedInputs.(technicalInspectorInputs)
	a, argsOK := spec.CanonicalArgs.(TechnicalInspectorArgs)
	if !ok || !argsOK || spec.Kind != SurfaceTechnicalInspector {
		return SurfaceResponse{}, fmt.Errorf("invalid inspector inputs")
	}
	if err := preparePinnedInventoryVisuals(ctx, i.Code.InventoryVisuals); err != nil {
		return SurfaceResponse{}, err
	}
	inventory := i.Inventory.Inventory()
	pin := saga.DocumentationLink{Target: a.Target, Revision: a.ContentDigest}
	var data any
	name := "annotation-affordance"
	switch spec.LogicalPath {
	case "/api/whiteboard-element":
		if i.Board == nil {
			return SurfaceResponse{}, fmt.Errorf("missing owned whiteboard element")
		}
		b := i.Board
		item := &saga.Item{Target: b.ItemTarget, ItemManifest: saga.ItemManifest{Label: b.Label}}
		id := domID(requirements.ContentPin(item.Target, b.RevisionID))
		stories := projectInspectorWhiteboardStories(i.SagaID, id, b.Label, i.Stories)
		data = makeWhiteboardElementActions(a.Board, a.ContentDigest, a.Saved, b.Element, item, requirements.WhiteboardElementTarget(i.SagaID, a.Board, a.Element), id, len(b.Element.Evidence)+len(b.Element.Selections), stories, func(target string) traceLink { return projectInspectorRecord(i.Record) })
	case "/api/diagram-annotation":
		revision := inventory.Pinned(pin)
		if revision == nil {
			return SurfaceResponse{}, fmt.Errorf("missing saved definition")
		}
		label, evidence := revision.Name, revision.Code
		for _, edge := range revision.Relationships {
			if edge.ID == a.Relationship {
				label, evidence = edge.Label, edge.Code
			}
		}
		scope := a.Relationship == "" && inventory.Find(pin.Target).Kind == requirements.KindERD
		count := len(evidence)
		if scope {
			count = len(diagramERDEvidence(inventory, revision).Groups)
		}
		view := makeDiagramAnnotationActions(pin, a.Relationship, label, count, scope)
		if a.Relationship == "" {
			view.Stories = projectInspectorDiagramStories(i.SagaID, view.CodeID, label, i.Stories)
		}
		data = view
	case "/api/documentation":
		record := inventory.Find(pin.Target)
		revision := inventory.Pinned(pin)
		if record == nil || revision == nil {
			return SurfaceResponse{}, fmt.Errorf("missing saved definition")
		}
		view := makeDocumentationView(inventory, record, revision, pin)
		view.Code = projectInspectorCode(i.Code)
		if record.Kind == requirements.KindERD {
			view.Evidence = makeERDEvidence(inventory, revision, func(_ []coderef.Reference) []*termCodeView { return projectCapturedCode(i.Evidence) })
		}
		view.FocusRelationship = a.Relationship
		view.PageHref = technicalPinHref(pin, inventory)
		view.UsagesHref = "/api/technical-usages?" + url.Values{"target": {pin.Target}}.Encode()
		if i.Code.Selections != nil {
			view.Selections = projectInspectorSelections(i.Code)
		}
		name, data = "documentation", view
	case "/api/technical-usages":
		name, data = "technical-usages", makeTechnicalUsagesView(a.Target, inventory, i.Uses, i.UseLabels)
	default:
		return SurfaceResponse{}, fmt.Errorf("unsupported native inspector route")
	}
	var body bytes.Buffer
	if err := tmpl.ExecuteTemplate(&body, name, data); err != nil {
		return SurfaceResponse{}, err
	}
	response := SurfaceResponse{Completion: SurfaceCompleted, Status: 200, MediaType: "text/html; charset=utf-8", Headers: []fragmentcache.Header{{Name: "Cache-Control", Value: "no-store"}}, Body: body.Bytes()}
	if pinnedInputsProvisional(i.Code) || i.Evidence.Provisional {
		response.Completion = SurfaceFailed
		return response, ErrPinnedCodeProvisional
	}
	return response, ctx.Err()
}
func projectInspectorCode(input PinnedCodeSurfaceInputs) []*termCodeView {
	input.Code.Blobs = input.Blobs
	return projectCapturedCode(input.Code)
}
func (p TechnicalInspectorSurfaceProducer) DiscoverReadDependencies(ctx context.Context, spec SurfaceSpec, body []byte) ([]SurfaceRequest, error) {
	if spec.Kind == SurfacePinnedCode {
		return (PinnedCodeSurfaceProducer{}).DiscoverReadDependencies(ctx, spec, body)
	}
	if _, ok := spec.OwnedInputs.(technicalInspectorInputs); !ok {
		return nil, fmt.Errorf("invalid inspector dependency inputs")
	}
	return nil, ctx.Err()
}

func projectInspectorSelections(input PinnedCodeSurfaceInputs) *itemSelectionsView {
	if input.Selections == nil {
		return nil
	}
	captured := *input.Selections
	captured.Selected = append([]CapturedCode(nil), captured.Selected...)
	for index := range captured.Selected {
		captured.Selected[index].Blobs = input.Blobs
	}
	return projectCapturedSelections(captured)
}
