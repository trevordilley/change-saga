package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

type TechnicalInspectorDataset struct {
	surfaces []inspectorCapturedSurface
	assets   AssetInventory
}
type inspectorCapturedSurface struct {
	request SurfaceRequest
	inputs  SurfaceInputs
	reads   []SurfaceRequest
	failure *selectionError
}

var _ ReadSurfaceCatalog = (*TechnicalInspectorDataset)(nil)

// CaptureSelectedTechnicalInspectors exhausts the finite authored graph while
// selected file/index/attributes and original history/object readers are alive.
// It enumerates current, retired and archived reading identities, exact imports,
// saved definition pins, and every native item/relationship/interaction panel.
func CaptureSelectedTechnicalInspectors(ctx context.Context, selected SelectedSnapshot) (*TechnicalInspectorDataset, error) {
	s, err := selectedInspectorSources(ctx, selected)
	if err != nil {
		return nil, err
	}
	queue, err := selectedInspectorIdentities(ctx, selected, s)
	if err != nil {
		return nil, err
	}
	d := &TechnicalInspectorDataset{}
	seen := map[string]bool{}
	for _, request := range queue {
		key, err := request.canonical()
		if err != nil {
			return nil, err
		}
		seen[string(key)] = true
	}
	add := func(request SurfaceRequest) error {
		key, err := request.canonical()
		if err != nil {
			return err
		}
		if !seen[string(key)] {
			seen[string(key)] = true
			queue = append(queue, request)
		}
		return nil
	}
	// Dependencies can add an exact item/source request to the same finite list.
	for i := 0; i < len(queue); i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(queue) > 100000 {
			return nil, fmt.Errorf("inspector request closure exceeds native bound")
		}
		request := queue[i]
		spec, err := s.capture(ctx, request)
		if err != nil {
			var selection *selectionError
			if !errors.As(err, &selection) {
				return nil, err
			}
			copy := *selection
			d.surfaces = append(d.surfaces, inspectorCapturedSurface{request: request, failure: &copy})
			continue
		}
		d.surfaces = append(d.surfaces, inspectorCapturedSurface{request: request, inputs: spec.OwnedInputs, reads: spec.Dependencies})
		for _, read := range spec.Dependencies {
			if read.Kind == SurfaceTechnicalInspector || read.Kind == SurfacePinnedCode {
				if err := add(read); err != nil {
					return nil, err
				}
			}
		}
	}
	d.assets = inspectorSourceAssets(s)
	if err := selected.ValidateSourceInputs(ctx); err != nil {
		return nil, err
	}
	return d, ctx.Err()
}

// selectedInspectorIdentities is the existing finite authored identity walk.
// It loads authored metadata/boards, but never describes code or renders a body.
// Eager capture and progressive demand share this exact selection algorithm.
func selectedInspectorIdentities(ctx context.Context, selected SelectedSnapshot, s *inspectorCaptureSources) ([]SurfaceRequest, error) {
	seen := map[string]bool{}
	var queue []SurfaceRequest
	add := func(request SurfaceRequest) error {
		key, err := request.canonical()
		if err != nil {
			return err
		}
		if !seen[string(key)] {
			seen[string(key)] = true
			queue = append(queue, request)
		}
		return nil
	}
	var pins []saga.DocumentationLink
	for _, r := range s.inventory.Inventory.Records {
		if err := add(TechnicalUsagesRequest(r.Target)); err != nil {
			return nil, err
		}
		for _, revision := range r.Revisions {
			pins = append(pins, saga.DocumentationLink{Target: r.Target, Revision: requirements.ContentPin(r.Target, revision.ID)})
		}
	}
	for _, item := range allCodeItems(s.document) {
		if item.Documentation != nil {
			pins = append(pins, *item.Documentation)
			if err := add(TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: item.Documentation.Target, ContentDigest: item.Documentation.Revision, Item: item.Target})); err != nil {
				return nil, err
			}
		}
		for _, selection := range item.Selections {
			pins = append(pins, selection.Path...)
		}
	}
	type boardSelection struct {
		id, digest string
		saved      bool
	}
	var boards []boardSelection
	ids, err := requirements.ListWhiteboardIDs(selected.SagaRoot)
	if err != nil {
		return nil, err
	}
	metadata, err := requirements.LoadWhiteboardMetadata(selected.SagaRoot, s.document.Manifest.ID)
	if err != nil {
		return nil, err
	}
	var listed []DirectoryWhiteboard
	for _, id := range ids {
		listed = append(listed, DirectoryWhiteboard{ID: id})
	}
	for _, selection := range technicalDetailSelections(DirectoryPageSources{Document: s.document, Records: s.records, Inventory: s.inventory.Inventory, Whiteboards: listed, WhiteboardMetadata: metadata}) {
		switch selection.Kind {
		case DirectoryWhiteboardDetail:
			boards = append(boards, boardSelection{id: selection.ID, digest: selection.ContentDigest, saved: selection.ContentDigest != ""})
		case DirectoryTechnicalRecord:
			if selection.ContentDigest != "" {
				target, _ := requirements.TechnicalURN(s.document.Manifest.ID, selection.RecordKind, selection.ID)
				pins = append(pins, saga.DocumentationLink{Target: target, Revision: selection.ContentDigest})
			}
		}
	}
	// All admitted diagram sources share native technical pin admission.
	// Saved board reading selections came from the existing native page catalog.
	collectDiagram := func(doc diagram.Document) error {
		for _, e := range doc.Elements {
			if e.Documentation != nil {
				pins = append(pins, *e.Documentation)
			}
			for _, selection := range e.Selections {
				pins = append(pins, selection.Path...)
			}
			if e.Source == nil || e.Kind == "prototype" {
				continue
			}

			pin := saga.DocumentationLink{Target: e.Source.Target, Revision: e.Source.Revision}
			if validInspectorPin(s.document.Manifest.ID, pin) {
				pins = append(pins, pin)
				if err := add(TechnicalInspectorRequest("/api/diagram-annotation", TechnicalInspectorArgs{Target: pin.Target, ContentDigest: pin.Revision, Relationship: e.Source.Relationship})); err != nil {
					return err
				}
			}
		}
		return nil
	}
	// Sidecars are native admitted raw diagram documents, not SVG/HTTP scraping.
	decks := append([]*saga.Deck{}, s.document.Decks...)
	decks = append(decks, s.document.Onboarding...)
	for _, r := range s.document.Reviews {
		if r.Deck != nil {
			decks = append(decks, r.Deck)
		}
	}
	for _, p := range s.document.Plans {
		if p.Deck != nil {
			decks = append(decks, p.Deck)
		}
		if p.DataModel != nil && p.DataModel.Diagram != nil {
			if err := collectDiagram(*p.DataModel.Diagram); err != nil {
				return nil, err
			}
		}
	}
	for _, deck := range decks {
		for _, slide := range deck.Slides {
			if slide.Diagram != nil {
				data, err := os.ReadFile(filepath.Join(slide.Directory, filepath.FromSlash(slide.Diagram.Source)))
				if err != nil {
					return nil, err
				}
				if coderef.DigestBytes(data) != slide.Diagram.SourceDigest {
					return nil, fmt.Errorf("native diagram source digest changed")
				}
				doc, err := diagram.Decode(data)
				if err != nil {
					return nil, err
				}
				if err := doc.Validate(); err != nil {
					return nil, err
				}
				if err := collectDiagram(doc); err != nil {
					return nil, err
				}
			}
		}
	}
	seenBoards := map[boardSelection]bool{}
	seenPins := map[saga.DocumentationLink]bool{}
	// Boards and definitions expand the exact authored definition graph.
	// Explicit bounds fail; nothing truncates.
	for bi, pi := 0, 0; bi < len(boards) || pi < len(pins); {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(boards)+len(pins) > 100000 {
			return nil, fmt.Errorf("inspector authored selection closure exceeds native bound")
		}
		if bi < len(boards) {
			b := boards[bi]
			bi++
			if seenBoards[b] {
				continue
			}
			seenBoards[b] = true
			options := requirements.LoadOptions{GitSource: &selected.View.SagaGitSource}
			revision, err := requirements.LoadWhiteboardWithOptions(selected.SagaRoot, s.document.Manifest.ID, b.id, b.digest, options)
			if canceled := ctx.Err(); canceled != nil {
				return nil, canceled
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}
			// Native current pages keep an unavailable/malformed board as a gap.
			// That page has no element actions to capture; it must not hide other
			// readable inspectors. Explicit saved digests remain required reads.
			if b.digest == "" && (err != nil || revision == nil) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("required inspector board %s %s is unavailable: %w", b.id, b.digest, err)
			}
			if revision == nil {
				return nil, fmt.Errorf("required inspector board %s %s is unavailable", b.id, b.digest)
			}
			if err := collectDiagram(revision.Document); err != nil {
				return nil, err
			}
			for _, e := range revision.Document.Elements {
				if e.Decorative {
					continue
				}
				args := TechnicalInspectorArgs{Board: b.id, ContentDigest: whiteboardContentDigest(*revision), Element: e.ID, Saved: b.saved}
				if err := add(TechnicalInspectorRequest("/api/whiteboard-element", args)); err != nil {
					return nil, err
				}
				if len(e.Evidence)+len(e.Selections) > 0 {
					args.Panel = "code"
					if err := add(TechnicalInspectorRequest("/api/whiteboard-element", args)); err != nil {
						return nil, err
					}
				}
				item := requirements.WhiteboardItem(s.document.Manifest.ID, b.id, *revision, e)
				if e.Documentation != nil {
					if err := add(TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: e.Documentation.Target, ContentDigest: e.Documentation.Revision, Item: item.Target})); err != nil {
						return nil, err
					}
				}
			}
		} else {
			pin := pins[pi]
			pi++
			if seenPins[pin] {
				continue
			}
			seenPins[pin] = true
			if !validInspectorPin(s.document.Manifest.ID, pin) {
				continue
			}
			if err := add(TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: pin.Target, ContentDigest: pin.Revision})); err != nil {
				return nil, err
			}
			if err := add(TechnicalUsagesRequest(pin.Target)); err != nil {
				return nil, err
			}
			revision := s.inventory.Inventory.Pinned(pin)
			if revision == nil {
				continue
			} // required missing request remains in the catalog
			pins = append(pins, technicalRevisionPins(*revision, pin.Target)...)
			if revision.Diagram != nil {
				if err := collectDiagram(*revision.Diagram); err != nil {
					return nil, err
				}
			}
			for _, relationship := range append([]string{""}, inspectorRelationshipIDs(revision)...) {
				args := TechnicalInspectorArgs{Target: pin.Target, ContentDigest: pin.Revision, Relationship: relationship}
				if err := add(TechnicalInspectorRequest("/api/documentation", args)); err != nil {
					return nil, err
				}
				if err := add(TechnicalInspectorRequest("/api/diagram-annotation", args)); err != nil {
					return nil, err
				}
				args.Panel = "code"
				if err := add(TechnicalInspectorRequest("/api/diagram-annotation", args)); err != nil {
					return nil, err
				}
			}
			for _, edge := range revision.Interactions {
				if err := add(TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: pin.Target, ContentDigest: pin.Revision, Interaction: edge.ID})); err != nil {
					return nil, err
				}
			}
		}
	}
	return queue, ctx.Err()
}

func inspectorIdentityDataset(ctx context.Context, selected SelectedSnapshot, sources *inspectorCaptureSources) (*TechnicalInspectorDataset, error) {
	requests, err := selectedInspectorIdentities(ctx, selected, sources)
	if err != nil {
		return nil, err
	}
	d := &TechnicalInspectorDataset{assets: inspectorSourceAssets(sources)}
	for _, request := range requests {
		d.surfaces = append(d.surfaces, inspectorCapturedSurface{request: request})
	}
	return d, nil
}

func inspectorSourceAssets(s *inspectorCaptureSources) AssetInventory {
	var assets AssetInventory
	for _, visual := range s.inventory.Visuals {
		v := visual
		assets.Assets = append(assets.Assets, CapturedAsset{Request: InventoryVisualRequest(v), Inputs: AssetSurfaceInputs{MediaType: v.Visual.MediaType, Class: AssetActive, Provenance: AssetInventoryVisual, Source: AssetSourceIdentity{Digest: v.Visual.Digest, Path: v.Visual.Path}, InventoryVisual: &v}})
	}
	return assets
}
func inspectorRelationshipIDs(revision *requirements.TechnicalRevision) []string {
	var ids []string
	for _, r := range revision.Relationships {
		ids = append(ids, r.ID)
	}
	return ids
}
func (d *TechnicalInspectorDataset) describe(request SurfaceRequest) (SurfaceSpec, error) {
	key, err := request.canonical()
	if err != nil {
		return SurfaceSpec{}, err
	}
	for _, entry := range d.surfaces {
		candidate, err := entry.request.canonical()
		if err != nil {
			return SurfaceSpec{}, err
		}
		if string(key) != string(candidate) {
			continue
		}
		if entry.failure != nil {
			copy := *entry.failure
			return SurfaceSpec{}, &copy
		}
		data, err := json.Marshal(entry.inputs)
		if err != nil {
			return SurfaceSpec{}, err
		}
		var owned SurfaceInputs
		if request.Kind == SurfacePinnedCode {
			var v PinnedCodeSurfaceInputs
			err = json.Unmarshal(data, &v)
			owned = v
		} else {
			var v technicalInspectorInputs
			err = json.Unmarshal(data, &v)
			owned = v
		}
		if err != nil {
			return SurfaceSpec{}, err
		}
		renderer := narrativeRenderer()
		if request.Kind == SurfacePinnedCode {
			renderer = pinnedCodeRenderer()
		}
		return NewSurfaceSpec(request, owned, renderer, entry.reads)
	}
	return SurfaceSpec{}, fmt.Errorf("inspector selection is outside the captured finite catalog")
}
func (d *TechnicalInspectorDataset) EnumerateReadSurfaces(ctx context.Context, _ CapturedViewContext, yield func(CatalogSurface) error) error {
	if d == nil || yield == nil {
		return fmt.Errorf("inspector catalog requires owned inputs and visitor")
	}
	for _, entry := range d.surfaces {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := yield(CatalogSurface{Request: entry.request, Use: ReadSurfaceUtility}); err != nil {
			return err
		}
	}
	return ctx.Err()
}
func (d *TechnicalInspectorDataset) Producer() TechnicalInspectorSurfaceProducer {
	return TechnicalInspectorSurfaceProducer{Dataset: d}
}
func (d *TechnicalInspectorDataset) AssetInventory() (*AssetInventory, error) {
	if d == nil {
		return nil, fmt.Errorf("inspector assets require captured dataset")
	}
	// Share the accepted detached asset owner; no private asset/cache protocol.
	return (&TechnicalPageDataset{assets: d.assets}).AssetInventory()
}

// TechnicalInspectorReadsForDiagram supplies exact native source and authored
// documentation selectors to existing page-family read seams.
func TechnicalInspectorReadsForDiagram(doc diagram.Document) []SurfaceRequest {
	var reads []SurfaceRequest
	for _, e := range doc.Elements {
		if e.Documentation != nil {
			reads = append(reads, TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: e.Documentation.Target, ContentDigest: e.Documentation.Revision}))
		}
		if e.Source != nil && e.Kind != "prototype" {
			parts := strings.Split(e.Source.Target, ":")
			if len(parts) == 5 && parts[3] != "whiteboard" {
				reads = append(reads, TechnicalInspectorRequest("/api/diagram-annotation", TechnicalInspectorArgs{Target: e.Source.Target, ContentDigest: e.Source.Revision, Relationship: e.Source.Relationship}))
			}
		}
	}
	return reads
}

// ReadRequestsForPage selects owned entry requests from a settled native page
// identity; it never discovers links by parsing HTML or rendering that page.
func (d *TechnicalInspectorDataset) ReadRequestsForPage(args TechnicalPageArgs) ([]SurfaceRequest, error) {
	if d == nil {
		return nil, fmt.Errorf("inspector reads require captured dataset")
	}
	var reads []SurfaceRequest
	for _, entry := range d.surfaces {
		a, ok := entry.request.CanonicalArgs.(TechnicalInspectorArgs)
		if !ok {
			continue
		}
		if args.Kind == DirectoryWhiteboardDetail && a.Board == args.ID && a.Panel == "" && (args.ContentDigest == "" && !a.Saved || a.ContentDigest == args.ContentDigest) {
			reads = append(reads, entry.request)
		}
		if args.Kind == DirectoryTechnicalRecord && entry.request.LogicalPath == "/api/documentation" && a.Item == "" && a.Relationship == "" {
			kind, id, ok := technicalTargetParts(a.Target)
			if ok && kind == args.RecordKind && id == args.ID && (args.ContentDigest == "" || a.ContentDigest == args.ContentDigest) {
				reads = append(reads, entry.request)
			}
		}
	}
	return reads, nil
}
