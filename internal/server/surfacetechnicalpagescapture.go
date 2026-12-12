package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/inventoryview"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"

	"github.com/twentyideas/changesaga/internal/prepdiag"
)

// TechnicalPageDataset owns finite per-page raw inputs. No selected-tree root,
// history object or source resolver survives this capture boundary.
type TechnicalPageDataset struct {
	sagaID       string
	pages        []technicalCapturedPage
	inlineBoards []technicalCapturedPage
	assets       AssetInventory
	byRequest    map[string]int
}
type technicalCapturedPage struct {
	Request SurfaceRequest
	Content TechnicalPageContent
	Use     ReadSurfaceUse
}
type technicalCaptureSources struct {
	selected  SelectedSnapshot
	document  *saga.Saga
	inventory requirements.InventoryCapture
	metadata  requirements.WhiteboardMetadata
	boards    []DirectoryWhiteboard
	newness   *technicalNewness
	assets    AssetInventory
	usages    technicalUsageCache
	pinsOnce  sync.Once
	pins      []saga.DocumentationLink
}

func (s *technicalCaptureSources) usageIndex(ctx context.Context) (technicalUsageIndex, error) {
	if s.selected.inputs != nil {
		return s.selected.loadTechnicalUsageIndex(ctx)
	}
	return s.usages.get(ctx, s.document, s.inventory.Inventory)
}
func (s *technicalCaptureSources) definitionPins() []saga.DocumentationLink {
	s.pinsOnce.Do(func() { s.pins = technicalDefinitionPins(&s.inventory.Inventory) })
	// Per-page closure expansion must not append into another page's base pins.
	return append([]saga.DocumentationLink(nil), s.pins...)
}

func CaptureSelectedTechnicalPages(ctx context.Context, selected SelectedSnapshot, comparison ...*technicalNewness) (*TechnicalPageDataset, error) {
	ctx, diagEnd := prepdiag.Span(ctx, "technical_capture", "")
	defer diagEnd()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(comparison) > 1 {
		return nil, fmt.Errorf("technical capture accepts one native comparison metadata value")
	}
	s := technicalCaptureSources{selected: selected}
	if len(comparison) == 1 {
		s.newness = comparison[0]
	}
	if kind := selected.View.Snapshot.Comparison.Kind; kind != "" && kind != fragmentcache.NoComparison && s.newness == nil {
		return nil, fmt.Errorf("selected technical comparison requires already captured native newness metadata")
	}
	document, validation, err := selected.loadNarrative(ctx)
	if err != nil {
		return nil, err
	}
	if !validation.Valid {
		return nil, fmt.Errorf("technical pages require valid selected narrative")
	}
	s.document = document
	s.inventory, err = selected.loadInventory(ctx, document.Manifest.ID)
	if err != nil {
		return nil, err
	}
	s.metadata, err = selected.loadWhiteboardMetadata(ctx, document.Manifest.ID)
	if err != nil {
		return nil, err
	}
	ids, err := requirements.ListWhiteboardIDs(selected.SagaRoot)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		s.boards = append(s.boards, DirectoryWhiteboard{ID: id})
	}
	records, err := selected.loadRecords(ctx, document.Manifest.ID)
	if err != nil {
		return nil, err
	}
	selections := technicalDetailSelections(DirectoryPageSources{Document: document, Inventory: s.inventory.Inventory, Records: records, Whiteboards: s.boards, WhiteboardMetadata: s.metadata})
	// Used By and definition pages emit the native canonical pin URL, whose
	// spelling can differ from the stored revision ID. Own those exact finite
	// links as well as the existing ID selections; never fall back to current
	// content or infer an alias from an unowned digest.
	for _, record := range s.inventory.Inventory.Records {
		for _, revision := range record.Revisions {
			pin := saga.DocumentationLink{Target: record.Target, Revision: requirements.ContentPin(record.Target, revision.ID)}
			href := technicalPinHref(pin, s.inventory.Inventory)
			if href == "" {
				continue // The native reader emits no link for an unresolved pin.
			}
			link, err := url.Parse(href)
			if err != nil {
				return nil, fmt.Errorf("native technical revision link: %w", err)
			}
			selections = append(selections, DirectoryDetailSelection{Kind: DirectoryTechnicalRecord, RecordKind: record.Kind, ID: record.Identity.ID, ContentDigest: link.Query().Get("content_digest"), LogicalPath: link.Path})
		}
	}
	// Explicit current-view pins include Item links, definition relationships and
	// saved source frames. They are finite authored selections, never all Git.
	pins := s.definitionPins()
	var walkDeck func(*saga.Deck)
	walkDeck = func(deck *saga.Deck) {
		if deck == nil {
			return
		}
		for _, slide := range deck.Slides {
			for _, item := range slide.Items {
				if item.Documentation != nil {
					pins = append(pins, *item.Documentation)
				}
			}
		}
	}
	for _, deck := range document.Decks {
		walkDeck(deck)
	}
	for _, review := range document.Reviews {
		walkDeck(review.Deck)
	}
	for _, id := range ids {
		board, err := selected.loadWhiteboard(ctx, document.Manifest.ID, id, "")
		if err == nil && board != nil {
			pins = append(pins, technicalDiagramPins(board.Document)...)
		}
	}
	// Expand exact saved definitions while original history is still borrowed.
	seenPins := map[saga.DocumentationLink]bool{}
	for i := 0; i < len(pins); i++ {
		if len(pins) > 100000 {
			return nil, fmt.Errorf("technical pin closure exceeds native bound")
		}
		pin := pins[i]
		if seenPins[pin] {
			continue
		}
		seenPins[pin] = true
		if revision := s.inventory.Inventory.Pinned(pin); revision != nil {
			pins = append(pins, technicalRevisionPins(*revision, pin.Target)...)
		}
	}
	for _, pin := range pins {
		if kind, id, ok := technicalTargetParts(pin.Target); ok {
			selections = append(selections, DirectoryDetailSelection{Kind: DirectoryTechnicalRecord, RecordKind: kind, ID: id, ContentDigest: strings.TrimPrefix(pin.Revision, pin.Target+":revision:"), LogicalPath: technicalHref(kind, id, "")})
		}
	}
	// Native board navigation names the same exact pin without browser focus.
	// Retain that owned base as well as every explicitly authored focus selector.
	for _, selection := range append([]DirectoryDetailSelection{}, selections...) {
		if selection.Kind == DirectoryWhiteboardDetail && selection.Focus != "" {
			selection.Focus = ""
			selections = append(selections, selection)
		}
	}
	dataset := &TechnicalPageDataset{sagaID: document.Manifest.ID}
	seen := map[string]bool{}
	for _, selection := range selections {
		switch selection.Kind {
		case DirectoryTechnicalRecord, DirectoryTechnicalEssay, DirectoryWhiteboardDetail:
		default:
			continue
		}
		args := TechnicalPageArgs{Kind: selection.Kind, RecordKind: selection.RecordKind, ID: selection.ID, ContentDigest: selection.ContentDigest, Focus: selection.Focus}
		if selection.LogicalPath != "" && selection.LogicalPath != args.path() {
			args.Path = selection.LogicalPath
		}
		request := TechnicalPageRequest(args)
		key, err := request.canonical()
		if err != nil {
			return nil, err
		}
		if seen[string(key)] {
			continue
		}
		seen[string(key)] = true
		content, err := s.capture(ctx, args)
		if err != nil {
			return nil, err
		}
		// Authored saved-pin reading selections are required closure, including
		// unresolved pins. Native projection must fail rather than demoting
		// missing content to optional runtime/theme diagnostic inventory.
		page := technicalCapturedPage{Request: request, Content: content, Use: ReadSurfaceUtility}
		dataset.pages = append(dataset.pages, page)
		if args.Kind == DirectoryWhiteboardDetail && args.ContentDigest == "" {
			dataset.inlineBoards = append(dataset.inlineBoards, page)
		}
	}
	// The historical data-model alias keeps the directory family's complete
	// native table/summary inputs and composes only its selected inline board.
	// Current /technical/erd enumeration remains owned by the directory family.
	if err := dataset.captureAliases(ctx, selected, s.newness); err != nil {
		return nil, err
	}
	dataset.assets = s.assets
	// The normal asset family owns deferred native visual checks too.
	seenAssets := map[string]bool{}
	for _, asset := range dataset.assets.Assets {
		key, err := asset.Request.canonical()
		if err != nil {
			return nil, err
		}
		seenAssets[string(key)] = true
	}
	for _, page := range dataset.pages {
		var raw technicalPageRaw
		if err := json.Unmarshal(page.Content.raw, &raw); err != nil {
			return nil, err
		}
		for _, visual := range raw.Visuals {
			request := InventoryVisualRequest(visual)
			key, err := request.canonical()
			if err != nil {
				return nil, err
			}
			if seenAssets[string(key)] {
				continue
			}
			seenAssets[string(key)] = true
			check := visual
			dataset.assets.Assets = append(dataset.assets.Assets, CapturedAsset{Request: request, Inputs: AssetSurfaceInputs{MediaType: visual.Visual.MediaType, Class: AssetActive, Provenance: AssetInventoryVisual, Source: AssetSourceIdentity{Digest: visual.Visual.Digest, Path: visual.Visual.Path}, InventoryVisual: &check}})
		}
	}
	if err := dataset.indexRequests(); err != nil {
		return nil, err
	}
	return dataset, ctx.Err()
}

func technicalDefinitionPins(inventory *requirements.Inventory) []saga.DocumentationLink {
	var pins []saga.DocumentationLink
	for _, r := range inventory.Records {
		for _, revision := range r.Revisions {
			pins = append(pins, technicalRevisionPins(revision, r.Target)...)
		}
	}
	return pins
}
func technicalRevisionPins(r requirements.TechnicalRevision, target string) []saga.DocumentationLink {
	pins := append([]saga.DocumentationLink{}, r.Components...)
	if r.Baseline != "" && r.Baseline != requirements.BaselineNone {
		pins = append(pins, saga.DocumentationLink{Target: target, Revision: r.Baseline})
	}
	pins = append(pins, r.Directory...)
	pins = append(pins, r.Pins...)
	if r.ERD != nil {
		pins = append(pins, *r.ERD)
	}
	for _, h := range r.Holders {
		pins = append(pins, h.Component)
	}
	for _, edge := range r.Relationships {
		pins = append(pins, edge.Destination)
	}
	for _, binding := range r.Bindings {
		if binding.Entity != nil {
			pins = append(pins, *binding.Entity)
		}
		if binding.Relationship != nil {
			pins = append(pins, binding.Relationship.Owner)
		}
	}
	if r.Diagram != nil {
		pins = append(pins, technicalDiagramPins(*r.Diagram)...)
	}
	return pins
}
func technicalDiagramPins(doc diagram.Document) []saga.DocumentationLink {
	var pins []saga.DocumentationLink
	for _, e := range doc.Elements {
		if e.Source != nil && e.Kind != "prototype" {
			pins = append(pins, saga.DocumentationLink{Target: e.Source.Target, Revision: e.Source.Revision})
		}
		if e.Documentation != nil {
			pins = append(pins, *e.Documentation)
		}
	}
	return pins
}
func captureTechnicalInventory(inventory *requirements.Inventory, pins []saga.DocumentationLink) (requirements.InventoryInputs, error) {
	seen := map[saga.DocumentationLink]bool{}
	for i := 0; i < len(pins); i++ {
		if len(pins) > 100000 {
			return requirements.InventoryInputs{}, fmt.Errorf("technical pin closure exceeds native bound")
		}
		pin := pins[i]
		if seen[pin] {
			continue
		}
		seen[pin] = true
		if revision := inventory.Pinned(pin); revision != nil {
			pins = append(pins, technicalRevisionPins(*revision, pin.Target)...)
		}
	}
	return inventory.CaptureInputs(pins)
}
func (s *technicalCaptureSources) capture(ctx context.Context, args TechnicalPageArgs) (TechnicalPageContent, error) {
	if err := ctx.Err(); err != nil {
		return TechnicalPageContent{}, err
	}
	raw := technicalPageRaw{SagaID: s.document.Manifest.ID}
	var reads []SurfaceRequest
	if args.Kind == DirectoryTechnicalEssay {
		fragment := s.document.OverviewPart("technical-design-" + args.ID + ".fragment")
		if fragment == nil {
			return TechnicalPageContent{}, errTechnicalNotFound
		}
		input, _, err := saga.CaptureNarrativeFragment(s.selected.SagaRoot, raw.SagaID, fragment)
		if err != nil {
			return TechnicalPageContent{}, err
		}
		raw.Essay = &input
		raw.EssaySubtext, raw.EssayAbstract = fragment.Subtext, fragment.Abstract
		raw.EssayPages = technicalEssayPages(s.document)
	} else {
		raw.Metadata, raw.MetadataStored = s.metadata, s.metadata.Stored
		pins := s.definitionPins()
		if args.Kind == DirectoryWhiteboardDetail {
			board, err := s.captureBoard(ctx, args)
			if err != nil {
				return TechnicalPageContent{}, err
			}
			raw.Board = board
			if board.Revision != nil {
				pins = append(pins, technicalDiagramPins(board.Revision.Document)...)
			}
			for _, prototype := range board.Prototypes {
				for _, asset := range prototype.Assets {
					reads = append(reads, assetRequest(SurfaceAsset, asset.Path, asset.Args))
				}
			}
			if board.Revision != nil {
				for _, e := range board.Revision.Document.Elements {
					if !e.Decorative && (len(e.Evidence) > 0 || len(e.Selections) > 0) {
						reads = append(reads, PinnedCodeSurfaceRequest("/api/whiteboard-element", PinnedCodeArgs{Board: args.ID, ContentDigest: whiteboardContentDigest(*board.Revision), Element: e.ID, Panel: "code", Saved: args.ContentDigest != "" && args.ContentDigest != board.CurrentDigest}))
					}
				}
			}
		} else {
			target, err := requirements.TechnicalURN(raw.SagaID, args.RecordKind, args.ID)
			if err != nil {
				return TechnicalPageContent{}, err
			}
			record := s.inventory.Inventory.Find(target)
			if record != nil {
				revisionID := args.ContentDigest
				if revisionID == "" && record.CurrentRevision != nil {
					revisionID = record.CurrentRevision.ID
				}
				pin := saga.DocumentationLink{Target: target, Revision: requirements.ContentPin(target, revisionID)}
				pins = append(pins, pin)
				revision := s.inventory.Inventory.Pinned(pin)
				if revision != nil && args.RecordKind != requirements.KindERD && args.RecordKind != requirements.KindERDOverlay {
					raw.Code = CapturedCode{Subject: args.RecordKind, Pinned: args.RecordKind == requirements.KindDataEntity, Notes: true}
					if len(revision.Code) > 0 {
						producer := PinnedCodeSurfaceProducer{SourceRoot: s.selected.SourceRoot}
						resolver, head, close, err := producer.codeContext(ctx, s.selected.View)
						if err != nil {
							return TechnicalPageContent{}, err
						}
						raw.Code, err = captureCode(ctx, resolver, head, requirements.References(revision.Code), args.RecordKind, args.RecordKind == requirements.KindDataEntity, true, true)
						close()
						if err != nil {
							return TechnicalPageContent{}, err
						}
					}
					for _, edge := range revision.Interactions {
						reads = append(reads, PinnedCodeSurfaceRequest("/api/documentation", PinnedCodeArgs{Target: target, ContentDigest: pin.Revision, Interaction: edge.ID}))
					}
					for _, edge := range revision.Relationships {
						reads = append(reads, PinnedCodeSurfaceRequest("/api/documentation", PinnedCodeArgs{Target: target, ContentDigest: pin.Revision, Relationship: edge.ID}))
					}
				}
				usages, err := s.usageIndex(ctx)
				if err != nil {
					return TechnicalPageContent{}, err
				}
				raw.Uses = usages.index.Uses(target, inventoryview.UseOptions{Depth: 1, Limit: inventoryview.MaxLimit})
				for _, use := range raw.Uses.Uses {
					raw.UseLabels = append(raw.UseLabels, usages.usageLabels(use))
					pins = append(pins, use.Path...)
				}
			}
			raw.Newness = captureDirectoryNewness(s.newness)
		}
		var err error
		raw.Inventory, err = captureTechnicalInventory(&s.inventory.Inventory, pins)
		if err != nil {
			return TechnicalPageContent{}, err
		}
		raw.Visuals, raw.VisualFailures, err = s.captureVisuals(raw.Inventory)
		if err != nil {
			return TechnicalPageContent{}, err
		}
		for _, visual := range raw.Visuals {
			reads = append(reads, InventoryVisualRequest(visual))
		}
	}
	bytes, err := json.Marshal(raw)
	if err != nil {
		return TechnicalPageContent{}, err
	}
	return TechnicalPageContent{args: args, raw: bytes, reads: reads}, nil
}
func (s *technicalCaptureSources) captureVisuals(inputs requirements.InventoryInputs) ([]requirements.InventoryVisualInputs, []technicalVisualFailure, error) {
	var failures []technicalVisualFailure
	visuals := append([]requirements.InventoryVisualInputs{}, s.inventory.Visuals...)
	for _, record := range inputs.Records {
		for _, saved := range record.Saved {
			r := saved.Revision
			if r == nil || r.Visual == nil {
				continue
			}
			found := false
			for _, v := range visuals {
				if v.Target == record.Record.Target && v.Visual == *r.Visual {
					found = true
					break
				}
			}
			if found {
				continue
			}
			inventory := inputs.Inventory()
			visual, err := requirements.CaptureInventoryVisual(s.selected.SagaRoot, &inventory, record.Record.Target, saved.Pin)
			if err != nil {
				failures = append(failures, technicalVisualFailure{Target: record.Record.Target, Visual: *r.Visual, Note: s.diagnostic(err)})
				continue
			} // native detail retains this exact unavailable-drawing diagnostic
			visuals = append(visuals, visual)
		}
	}
	return visuals, failures, nil
}
func (s *technicalCaptureSources) captureBoard(ctx context.Context, args TechnicalPageArgs) (*technicalBoardInputs, error) {
	ctx, diagEnd := prepdiag.Span(ctx, "board_capture", args.ID)
	defer diagEnd()
	b := &technicalBoardInputs{ID: args.ID, Selector: args.ContentDigest}
	options := requirements.LoadOptions{GitSource: &s.selected.View.SagaGitSource}
	currentCtx, currentEnd := prepdiag.Span(ctx, "board_current_history", args.ID)
	options.DiagnosticContext = currentCtx
	current, err := s.selected.loadWhiteboard(currentCtx, s.document.Manifest.ID, args.ID, "")
	currentEnd()
	options.DiagnosticContext = ctx
	if err == nil && current != nil {
		b.CurrentDigest = whiteboardContentDigest(*current)
	}
	exists := false
	for _, board := range s.boards {
		exists = exists || board.ID == args.ID
	}
	if !exists && args.ContentDigest == "" {
		if design, ok := technicalDesignBoardOf(args.ID); ok {
			b.GapName = design.Title
			b.Note = "This whiteboard has not been authored yet. " + design.Note
			return b, nil
		}
	}
	if args.ContentDigest != "" {
		selected, err := s.selected.loadWhiteboard(ctx, s.document.Manifest.ID, args.ID, args.ContentDigest)
		if err != nil || selected == nil {
			b.Unresolved = true
			return b, nil
		}
	} else if !exists {
		b.Unresolved = true
		return b, nil
	}
	compositionCtx, compositionEnd := prepdiag.Span(ctx, "board_composition_history_inventory", args.ID)
	options.DiagnosticContext = compositionCtx
	revision, composition, err := requirements.LoadWhiteboardCompositionWithOptions(s.selected.SagaRoot, s.document.Manifest.ID, args.ID, args.ContentDigest, options)
	compositionEnd()
	if err != nil {
		b.Note = "The whiteboard could not be opened: " + s.diagnostic(err)
		return b, nil
	}
	if revision == nil {
		b.Note = "The whiteboard could not be opened. Nothing was substituted."
		return b, nil
	}
	b.Revision, b.Composition = revision, &composition
	if whiteboardHasEvidence(revision.Document) {
		// Native remapping/config/attributes must use the paired callback context.
		producer := PinnedCodeSurfaceProducer{SourceRoot: s.selected.SourceRoot}
		resolver, head, close, err := producer.codeContext(ctx, s.selected.View)
		if err != nil {
			return nil, err
		}
		defer close()
		for _, e := range revision.Document.Elements {
			b.Stale = append(b.Stale, technicalElementStatus{ID: e.ID, Stale: whiteboardElementIsStale(ctx, s.inventory.Inventory, e, resolver, head)})
		}
	}
	b.Prototypes, err = s.capturePrototypes(ctx, composition)
	return b, err
}
func (s *technicalCaptureSources) diagnostic(err error) string {
	text := err.Error()
	for _, root := range []string{s.selected.SagaRoot, s.selected.SourceRoot, s.selected.View.OriginalSagaRepository, s.selected.View.OriginalSourceRepository} {
		if root != "" {
			text = strings.ReplaceAll(text, root, "[selected source]")
		}
	}
	return text
}

// The shared directory selections preserve current native URLs. Include exact
// authored deprecation pins as well: a whole-board directory link can point to
// current, while its assertion still names saved content in content_digest.
func technicalDetailSelections(sources DirectoryPageSources) []DirectoryDetailSelection {
	selections := directoryDetailSelections(sources)
	for _, record := range sources.Records.Deprecations {
		for _, revision := range record.Revisions {
			targets := []requirements.DeprecationTarget{revision.Target}
			if revision.Replacement != nil {
				targets = append(targets, *revision.Replacement)
			}
			for _, target := range targets {
				selector := firstNonEmptyString(target.ContentDigest, target.Revision)
				selector = strings.TrimPrefix(selector, target.Target+":revision:")
				if selector == "" {
					continue
				}
				parts := strings.Split(target.Target, ":")
				if len(parts) != 5 {
					continue
				}
				kind, id := parts[3], parts[4]
				if kind == "whiteboard" {
					href, err := url.Parse(whiteboardMetadataHref(sources.WhiteboardMetadata, id, selector))
					if err != nil {
						continue
					}
					selections = append(selections, DirectoryDetailSelection{Kind: DirectoryWhiteboardDetail, ID: id, ContentDigest: selector, Focus: target.Element, LogicalPath: href.Path})
				} else if native, err := requirements.TechnicalURN(parts[2], kind, id); err == nil && native == target.Target {
					// Match deprecationPlaceLink's technical families. Other native
					// records (including decks) keep their own reader/alias owner.
					selections = append(selections, DirectoryDetailSelection{Kind: DirectoryTechnicalRecord, RecordKind: kind, ID: id, ContentDigest: selector, LogicalPath: technicalHref(kind, id, "")})
				}
			}
		}
	}
	return selections
}
