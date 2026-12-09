package server

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"net/url"
	"strings"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/inventoryview"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

const SurfaceTechnicalPage SurfaceKind = "technical-page"

// TechnicalPageArgs retains actual native selectors, including legacy IDs and
// focus paths. Paths never contain query strings or temporary source locators.
type TechnicalPageArgs struct {
	Kind                                 DirectoryDetailKind
	RecordKind, ID, ContentDigest, Focus string
	// Path is populated only for a native named URL retained after role changes.
	Path string
}

func (a TechnicalPageArgs) canonicalSurfaceArgs() ([]byte, error) {
	for _, v := range []string{a.RecordKind, a.ID, a.ContentDigest, a.Focus, a.Path} {
		if strings.TrimSpace(v) != v || strings.ContainsAny(v, "\x00\r\n") {
			return nil, fmt.Errorf("invalid technical selector")
		}
	}
	if a.Path != "" && (a.Kind != DirectoryWhiteboardDetail || a.Path != "/technical/whiteboards/"+url.PathEscape(a.ID)) {
		return nil, fmt.Errorf("unsupported retained technical path")
	}
	if a.ID == "" || strings.ContainsAny(a.ID, "/\\") {
		return nil, fmt.Errorf("technical page requires identity")
	}
	switch a.Kind {
	case DirectoryTechnicalRecord:
		if _, err := requirements.TechnicalURN("selection", a.RecordKind, a.ID); err != nil {
			return nil, err
		}
	case DirectoryWhiteboardDetail:
		if a.RecordKind != "" {
			return nil, fmt.Errorf("whiteboard cannot select record kind")
		}
	case DirectoryTechnicalEssay:
		if a.RecordKind != "" || a.ContentDigest != "" || a.Focus != "" {
			return nil, fmt.Errorf("essay has no content selector")
		}
	default:
		return nil, fmt.Errorf("unsupported technical page family")
	}
	return json.Marshal(a)
}
func (a TechnicalPageArgs) path() string {
	if a.Path != "" {
		return a.Path
	}
	switch a.Kind {
	case DirectoryTechnicalRecord:
		return technicalHref(a.RecordKind, a.ID, "")
	case DirectoryTechnicalEssay:
		return "/technical/pages/" + url.PathEscape(a.ID)
	default:
		return strings.SplitN(whiteboardHref(a.ID, ""), "?", 2)[0]
	}
}
func TechnicalPageRequest(args TechnicalPageArgs) SurfaceRequest {
	return SurfaceRequest{Kind: SurfaceTechnicalPage, Representation: RepresentationCore, LogicalPath: args.path(), CanonicalArgs: args}
}

// All members are owned raw records, native status receipts, or authored bytes.
// Neither pageData nor rendered Markdown/SVG enters this input schema.
type technicalPageRaw struct {
	SagaID                      string
	Inventory                   requirements.InventoryInputs
	Metadata                    requirements.WhiteboardMetadata
	MetadataStored              bool
	Visuals                     []requirements.InventoryVisualInputs
	VisualFailures              []technicalVisualFailure
	Uses                        inventoryview.UsePage
	UseLabels                   []technicalUsageLabels
	Code                        CapturedCode
	Newness                     *directoryNewnessInputs
	Board                       *technicalBoardInputs
	Essay                       *saga.NarrativeFragmentInputs
	EssaySubtext, EssayAbstract string
	EssayPages                  []traceLink
	Inline                      DirectoryTechnicalInlineSelection
	Single                      *technicalPageRaw
}
type technicalBoardInputs struct {
	ID, Selector, CurrentDigest, Note, GapName string
	Unresolved                                 bool
	Revision                                   *requirements.WhiteboardRevision
	Composition                                *diagram.CompositionInputs
	Stale                                      []technicalElementStatus
	Prototypes                                 []technicalPrototypeInputs
}

// technicalVisualFailure owns a native read/validation diagnostic for one
// exact saved visual. It retains no error object or filesystem locator.
type technicalVisualFailure struct {
	Target string
	Visual requirements.Visual
	Note   string
}

type technicalElementStatus struct {
	ID    string
	Stale bool
}

type TechnicalPageContent struct {
	args             TechnicalPageArgs
	raw              []byte
	reads            []SurfaceRequest
	directory        *DirectoryPageContent
	aliasUnavailable bool
}

var _ PageShellContent = TechnicalPageContent{}

func (c TechnicalPageContent) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	if c.aliasUnavailable {
		return nil, fmt.Errorf("native ERD alias requires complete directory capture")
	}
	if c.directory != nil {
		composed, err := c.directoryComposition()
		if err != nil {
			return nil, err
		}
		return composed.canonicalSurfaceInputs()
	}
	var raw technicalPageRaw
	if err := json.Unmarshal(c.raw, &raw); err != nil {
		return nil, err
	}
	// Original OIDs remain owned in receipts, but only consumed code bytes,
	// labels and statuses participate in reuse identity.
	rawWithoutCode, err := technicalRawWithoutCode(raw)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(struct {
		Raw  json.RawMessage
		Code capturedCodeRenderInputs
	}{rawWithoutCode, raw.Code.nativeRenderInputs()})
	return []fragmentcache.InputValue{{Name: "technical-native-inputs", Value: data}}, err
}
func technicalRawWithoutCode(raw technicalPageRaw) (json.RawMessage, error) {
	raw.Code = CapturedCode{}
	if raw.Single != nil {
		copy := *raw.Single
		copy.Code = CapturedCode{}
		raw.Single = &copy
	}
	return json.Marshal(raw)
}
func (c TechnicalPageContent) discoverPageReads(ctx context.Context, body []byte) ([]SurfaceRequest, error) {
	if c.directory != nil {
		composed, err := c.directoryComposition()
		if err != nil {
			return nil, err
		}
		return composed.discoverPageReads(ctx, body)
	}
	return append([]SurfaceRequest{}, c.reads...), ctx.Err()
}
func (c TechnicalPageContent) pageContent(ctx context.Context, capability PageCapability) (*pageData, error) {
	if c.aliasUnavailable {
		return nil, fmt.Errorf("native ERD alias requires complete directory capture")
	}
	if c.directory != nil {
		composed, err := c.directoryComposition()
		if err != nil {
			return nil, err
		}
		return composed.pageContent(ctx, capability)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var raw technicalPageRaw
	if err := json.Unmarshal(c.raw, &raw); err != nil {
		return nil, err
	}
	return projectTechnicalPage(ctx, c.args, raw)
}
func technicalOwnedVisual(raw technicalPageRaw) func(*requirements.TechnicalRecord, *requirements.Visual) ([]byte, error) {
	return func(record *requirements.TechnicalRecord, visual *requirements.Visual) ([]byte, error) {
		for _, input := range raw.Visuals {
			if input.Target == record.Target && input.Visual == *visual {
				return append([]byte{}, input.Bytes...), nil
			}
		}
		for _, failure := range raw.VisualFailures {
			if failure.Target == record.Target && failure.Visual == *visual {
				return nil, fmt.Errorf("%s", failure.Note)
			}
		}
		return nil, fmt.Errorf("saved authored diagram is unavailable")
	}
}
func projectTechnicalPage(ctx context.Context, args TechnicalPageArgs, raw technicalPageRaw) (*pageData, error) {
	inventory := raw.Inventory.Inventory()
	data := &pageData{}
	if raw.Inline.Required() {
		model := &technicalDataModelView{}
		var err error
		if raw.Board != nil {
			model.Whiteboard, err = projectTechnicalBoard(ctx, raw, inventory)
			if err != nil {
				return nil, err
			}
		}
		if raw.Single != nil {
			selected := raw.Inline
			record := inventory.Find(selected.SingleTarget)
			if record == nil || record.CurrentRevision == nil || record.CurrentRevision.ID != selected.SingleRevision {
				return nil, fmt.Errorf("selected inline ERD unavailable")
			}
			model.Single = makeERDViewWithVisual(inventory, record, record.CurrentRevision, "", technicalOwnedVisual(*raw.Single))
		}
		data.Technical = &technicalPageView{DataModel: model}
		return data, ctx.Err()
	}
	switch args.Kind {
	case DirectoryTechnicalEssay:
		if raw.Essay == nil {
			return nil, errTechnicalNotFound
		}
		essay := makeNarrativeFragmentView(*raw.Essay)
		essay.Subtext, essay.Abstract = raw.EssaySubtext, raw.EssayAbstract
		data.Technical = &technicalPageView{Overview: essay, EssayTitle: raw.Essay.Title, Pages: raw.EssayPages}
	case DirectoryWhiteboardDetail:
		board, err := projectTechnicalBoard(ctx, raw, inventory)
		if err != nil {
			return nil, err
		}
		data.Technical = &technicalPageView{Whiteboard: board}
	case DirectoryTechnicalRecord:
		usages := func(target string) technicalUsagesView {
			page := raw.Uses
			view := technicalUsagesView{Target: target, Total: page.Total, Incomplete: page.Truncated || page.CycleCut, DepthCut: page.DepthCut}
			for i, use := range page.Uses {
				labels := technicalUsageLabels{}
				if i < len(raw.UseLabels) {
					labels = raw.UseLabels[i]
				}
				usage := makeTechnicalUsage(inventory, use, labels)
				if usage.Context != "" {
					view.Items++
					if use.Direct() && use.Status == "current" {
						view.Current++
					}
				}
				if len(view.Usages) < maxTechnicalUsages {
					view.Usages = append(view.Usages, usage)
				}
			}
			view.Truncated = page.Total - len(view.Usages)
			return view
		}
		entity, err := makeTechnicalEntityPage(inventory, args.RecordKind, args.ID, args.ContentDigest, usages, func(record *requirements.TechnicalRecord, revision *requirements.TechnicalRevision, pin saga.DocumentationLink) documentationView {
			definition := makeDocumentationView(inventory, record, revision, pin)
			definition.Code = projectCapturedCode(raw.Code)
			return definition
		}, func(record *requirements.TechnicalRecord, revision *requirements.TechnicalRevision) *erdView {
			return makeERDViewWithVisual(inventory, record, revision, "", technicalOwnedVisual(raw))
		})
		if err != nil {
			return nil, err
		}
		if n := raw.Newness.native(); n != nil {
			entity.NewnessAgainst, entity.NewnessReason = n.Against, n.Reason
			entity.Newness = n.Of(inventory.Find(entity.Target))
		}
		data.TechnicalEntity = entity
	default:
		return nil, fmt.Errorf("unsupported technical projection")
	}
	return data, ctx.Err()
}
func projectTechnicalBoard(ctx context.Context, raw technicalPageRaw, inventory requirements.Inventory) (*whiteboardView, error) {
	b := raw.Board
	if b == nil || b.Unresolved {
		return nil, errTechnicalNotFound
	}
	metadata := raw.Metadata
	metadata.Stored = raw.MetadataStored
	if b.Note != "" {
		return &whiteboardView{ID: b.ID, Name: b.GapName, Href: whiteboardMetadataHref(metadata, b.ID, b.Selector), CurrentHref: whiteboardMetadataHref(metadata, b.ID, ""), Note: b.Note}, nil
	}
	if b.Revision == nil || b.Composition == nil {
		return nil, errTechnicalNotFound
	}
	// Use the accepted asset preparation path for the very same raw composition.
	input := AssetSurfaceInputs{Provenance: AssetNativeRenderer, Class: AssetNative, MediaType: "image/svg+xml", Composition: b.Composition, Options: diagram.Options{Title: b.Revision.Name}}
	request := assetRequest(SurfaceVisual, "/technical/whiteboards/"+url.PathEscape(b.ID)+"/visual", AssetArgs{Package: "urn:change-saga:" + raw.SagaID + ":whiteboard:" + b.ID + ":" + b.Selector, File: "visual.svg"})
	spec, err := NewSurfaceSpec(request, input, assetRenderer(), nil)
	if err != nil {
		return nil, err
	}
	result, err := (AssetSurfaceProducer{}).RenderSurface(ctx, spec)
	if err != nil {
		return nil, err
	}
	composition, err := b.Composition.Resolve()
	if err != nil {
		return nil, err
	}
	resolved := &requirements.ResolvedWhiteboard{Revision: *b.Revision, Composition: composition, SVG: result.Body}
	erd := func(record *requirements.TechnicalRecord, revision *requirements.TechnicalRevision, prefix string) *erdView {
		return makeERDViewWithVisual(inventory, record, revision, prefix, technicalOwnedVisual(raw))
	}
	return makeNamedWhiteboardView(inventory, metadata, b.ID, b.Selector, b.CurrentDigest, resolved,
		func(inv requirements.Inventory, resolved *requirements.ResolvedWhiteboard, visual template.HTML) (template.HTML, map[string]whiteboardSourceCapability) {
			return enhanceWhiteboardSources(inv, resolved, visual, erd)
		},
		func(_ requirements.Inventory, id string, resolved *requirements.ResolvedWhiteboard, visual template.HTML) (template.HTML, []whiteboardStaleElement) {
			return enhanceWhiteboardElementsWithStatus(id, resolved, visual, func(e diagram.Element) bool {
				for _, status := range b.Stale {
					if status.ID == e.ID {
						return status.Stale
					}
				}
				return false
			})
		},
		func(_ string, _ *requirements.ResolvedWhiteboard) []whiteboardPrototypeView {
			return projectTechnicalPrototypes(b.Prototypes)
		}), ctx.Err()
}

// PageTitle reads only captured native title metadata; shell capture need not
// project a definition, render Markdown or lay out a canvas to name its tab.
func (c TechnicalPageContent) PageTitle() (string, error) {
	if c.directory != nil {
		return directoryPageTitle("/technical/erd"), nil
	}
	var raw technicalPageRaw
	if err := json.Unmarshal(c.raw, &raw); err != nil {
		return "", err
	}
	switch c.args.Kind {
	case DirectoryTechnicalEssay:
		if raw.Essay != nil {
			return raw.Essay.Title, nil
		}
	case DirectoryWhiteboardDetail:
		if b := raw.Board; b != nil {
			if b.GapName != "" {
				return b.GapName, nil
			}
			if b.Revision != nil {
				if b.Selector == "" && raw.Metadata.Boards[b.ID].Name != "" {
					return raw.Metadata.Boards[b.ID].Name, nil
				}
				return b.Revision.Name, nil
			}
			return b.ID, nil
		}
	case DirectoryTechnicalRecord:
		inventory := raw.Inventory.Inventory()
		target, _ := requirements.TechnicalURN(raw.SagaID, c.args.RecordKind, c.args.ID)
		if r := inventory.Find(target); r != nil {
			if c.args.ContentDigest == "" && r.CurrentRevision != nil {
				return r.CurrentRevision.Name, nil
			}
			if v := r.Revision(requirements.ContentPin(target, c.args.ContentDigest)); v != nil {
				return v.Name, nil
			}
		}
		return c.args.ID, nil
	}
	return "Technical design", nil
}

func (c TechnicalPageContent) directoryComposition() (PageShellContent, error) {
	native := c
	native.directory = nil
	return c.directory.WithTechnicalInline(native)
}
