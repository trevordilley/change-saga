package server

import (
	"context"
	"fmt"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func (p PinnedCodeSurfaceProducer) EnumerateReadSurfaces(ctx context.Context, view CapturedViewContext, yield func(CatalogSurface) error) error {
	if p.Document == nil {
		return fmt.Errorf("code catalog requires a document")
	}
	seen := map[string]bool{}
	emit := func(path string, args PinnedCodeArgs) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		request := PinnedCodeSurfaceRequest(path, args)
		key, err := request.canonical()
		if err != nil {
			return err
		}
		if seen[string(key)] {
			return nil
		}
		seen[string(key)] = true
		return yield(CatalogSurface{Request: request, Use: ReadSurfaceUtility})
	}
	owners, err := p.documentedCode(ctx)
	if err != nil {
		return err
	}
	for _, owner := range owners {
		if err := emit("/api/reference-code", PinnedCodeArgs{Target: owner.target}); err != nil {
			return err
		}
	}
	var walkNarrative func(*saga.Section) error
	walkNarrative = func(section *saga.Section) error {
		if section.HasCode || len(section.Code) > 0 {
			if err := emit("/api/target-code", PinnedCodeArgs{Target: section.Target}); err != nil {
				return err
			}
		}
		for _, fragment := range section.Fragments {
			hasCode := fragment.HasCode || len(fragment.Code) > 0
			for _, landmark := range fragment.Landmarks {
				if landmark.HasCode || len(landmark.Code) > 0 {
					hasCode = true
					if err := emit("/api/target-code", PinnedCodeArgs{Target: landmark.Target}); err != nil {
						return err
					}
				}
			}
			if hasCode {
				if err := emit("/api/target-code", PinnedCodeArgs{Target: fragment.Target}); err != nil {
					return err
				}
			}
		}
		for _, child := range section.Children {
			if err := walkNarrative(child); err != nil {
				return err
			}
		}
		return ctx.Err()
	}
	if err := walkNarrative(p.Document.Section); err != nil {
		return err
	}
	for _, plan := range p.Document.Plans {
		for _, task := range plan.Tasks {
			for index := range task.Code {
				if err := emit("/api/task-code", PinnedCodeArgs{Plan: plan.ID, Task: task.ID, Reference: index}); err != nil {
					return err
				}
			}
		}
	}
	captured, err := p.codeInventory(view)
	if err != nil {
		return err
	}
	inventory := captured.Inventory
	for _, visual := range captured.Visuals {
		if err := ctx.Err(); err != nil {
			return err
		}
		asset := pinnedInventoryAsset(visual)
		if err := yield(CatalogSurface{Request: asset.Request, Use: ReadSurfaceUtility, Asset: asset.Inputs.assetSurfaceMetadata(asset.Request)}); err != nil {
			return err
		}
	}
	// Traverse the finite authored pin graph, including older component/member
	// revisions. Missing definitions remain native missing-pin diagnostics on
	// their containing inspector; they do not manufacture source requirements.
	visited := map[saga.DocumentationLink]bool{}
	var visitPin func(saga.DocumentationLink) error
	visitPin = func(pin saga.DocumentationLink) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if visited[pin] {
			return nil
		}
		visited[pin] = true
		record := inventory.Find(pin.Target)
		if record == nil {
			return nil
		}
		revision := record.Revision(pin.Revision)
		if revision == nil {
			return nil
		}
		if err := enumerateTechnicalCode(pin.Target, pin.Revision, revision, emit); err != nil {
			return err
		}
		for _, linked := range codeDefinitionPins(revision) {
			if err := visitPin(linked); err != nil {
				return err
			}
		}
		return nil
	}
	for _, record := range inventory.Records {
		if record.CurrentRevision != nil {
			if err := visitPin(saga.DocumentationLink{Target: record.Target, Revision: requirements.ContentPin(record.Target, record.CurrentRevision.ID)}); err != nil {
				return err
			}
		}
	}
	visitItem := func(item *saga.Item) error {
		if item.Documentation != nil {
			pin := *item.Documentation
			if err := visitPin(pin); err != nil {
				return err
			}
			record := inventory.Find(pin.Target)
			if len(item.Selections) > 0 && record != nil && record.Revision(pin.Revision) != nil {
				if err := emit("/api/documentation", PinnedCodeArgs{Target: pin.Target, ContentDigest: pin.Revision, Item: item.Target}); err != nil {
					return err
				}
			}
		}
		for _, selection := range item.Selections {
			for _, hop := range selection.Path {
				if err := visitPin(hop); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, item := range allCodeItems(p.Document) {
		if err := visitItem(item); err != nil {
			return err
		}
	}
	boards, err := requirements.ListWhiteboardIDs(p.Document.Root)
	if err != nil {
		return err
	}
	options := requirements.LoadOptions{}
	if view.SagaGitSource.Repository != "" {
		options.GitSource = &view.SagaGitSource
	}
	for _, id := range boards {
		revision, err := requirements.LoadWhiteboardWithOptions(p.Document.Root, p.Document.Manifest.ID, id, "", options)
		if err != nil {
			return err
		}
		if revision == nil {
			continue
		}
		for _, element := range revision.Document.Elements {
			if element.Decorative {
				continue
			}
			item := requirements.WhiteboardItem(p.Document.Manifest.ID, id, *revision, element)
			if err := visitItem(item); err != nil {
				return err
			}
			if len(element.Evidence) > 0 || len(element.Selections) > 0 {
				if err := emit("/api/whiteboard-element", PinnedCodeArgs{Board: id, ContentDigest: whiteboardContentDigest(*revision), Element: element.ID, Panel: "code"}); err != nil {
					return err
				}
			}
			if element.Source != nil && !strings.Contains(element.Source.Target, ":whiteboard:") && !strings.Contains(element.Source.Target, ":prototype:") {
				if err := visitPin(saga.DocumentationLink{Target: element.Source.Target, Revision: element.Source.Revision}); err != nil {
					return err
				}
			}
		}
	}
	return ctx.Err()
}

func enumerateTechnicalCode(target, pin string, revision *requirements.TechnicalRevision, emit func(string, PinnedCodeArgs) error) error {
	if err := emit("/api/documentation", PinnedCodeArgs{Target: target, ContentDigest: pin}); err != nil {
		return err
	}
	kind, _, _ := technicalTargetParts(target)
	diagramKind := kind == "component" || kind == "system" || kind == requirements.KindDataEntity || kind == requirements.KindERD
	if diagramKind {
		if err := emit("/api/diagram-annotation", PinnedCodeArgs{Target: target, ContentDigest: pin, Panel: "code"}); err != nil {
			return err
		}
	}
	for _, edge := range revision.Interactions {
		if err := emit("/api/documentation", PinnedCodeArgs{Target: target, ContentDigest: pin, Interaction: edge.ID}); err != nil {
			return err
		}
	}
	for _, edge := range revision.Relationships {
		if diagramKind {
			if err := emit("/api/diagram-annotation", PinnedCodeArgs{Target: target, ContentDigest: pin, Relationship: edge.ID, Panel: "code"}); err != nil {
				return err
			}
		}
		if err := emit("/api/documentation", PinnedCodeArgs{Target: target, ContentDigest: pin, Relationship: edge.ID}); err != nil {
			return err
		}
	}
	return nil
}

func allCodeItems(document *saga.Saga) []*saga.Item {
	var result []*saga.Item
	decks := append([]*saga.Deck{}, document.Decks...)
	decks = append(decks, document.Onboarding...)
	for _, review := range document.Reviews {
		if review.Deck != nil {
			decks = append(decks, review.Deck)
		}
	}
	for _, plan := range document.Plans {
		if plan.Deck != nil {
			decks = append(decks, plan.Deck)
		}
	}
	for _, deck := range decks {
		for _, slide := range deck.Slides {
			result = append(result, slide.Items...)
		}
	}
	return result
}

func codeDefinitionPins(revision *requirements.TechnicalRevision) []saga.DocumentationLink {
	pins := append([]saga.DocumentationLink{}, revision.Components...)
	for _, holder := range revision.Holders {
		pins = append(pins, holder.Component)
	}
	for _, edge := range revision.Relationships {
		pins = append(pins, edge.Destination)
	}
	pins = append(pins, revision.Directory...)
	pins = append(pins, revision.Pins...)
	if revision.ERD != nil {
		pins = append(pins, *revision.ERD)
	}
	return pins
}

// A selected factory normally loads narrative metadata. Its HasCode flags
// deliberately leave evidence unopened; materialize those owners through the
// native bounded reader rather than silently omitting their source drawers.
func (p PinnedCodeSurfaceProducer) documentedCode(ctx context.Context) ([]documentedCode, error) {
	records, err := requirements.Load(p.Document.Root, p.Document.Manifest.ID)
	if err != nil {
		return nil, err
	}
	tests, err := quality.Load(p.Document.Root)
	if err != nil {
		return nil, err
	}
	owners := collectDocumentedCode(p.Document, records, tests)
	seen := map[string]bool{}
	for _, owner := range owners {
		seen[owner.target] = true
	}
	index := saga.MutationIndexFromDocument(p.Document)
	add := func(target string, hasCode bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !hasCode || seen[target] {
			return nil
		}
		files, validation, err := saga.LoadTargetCode(index, target)
		if err != nil {
			return err
		}
		if !validation.Valid {
			return fmt.Errorf("invalid authored code owner %s", target)
		}
		var references []coderef.Reference
		for _, file := range files {
			references = append(references, file.References...)
		}
		if len(references) > 0 {
			owners = append(owners, documentedCode{target: target, references: references})
			seen[target] = true
		}
		return nil
	}
	var walk func(*saga.Section) error
	walk = func(section *saga.Section) error {
		if err := add(section.Target, section.HasCode); err != nil {
			return err
		}
		for _, fragment := range section.Fragments {
			if err := add(fragment.Target, fragment.HasCode); err != nil {
				return err
			}
			for _, landmark := range fragment.Landmarks {
				if err := add(landmark.Target, landmark.HasCode); err != nil {
					return err
				}
			}
		}
		for _, child := range section.Children {
			if err := walk(child); err != nil {
				return err
			}
		}
		return ctx.Err()
	}
	if err := walk(p.Document.Section); err != nil {
		return nil, err
	}
	// Deck Items can own evidence directly, without any Documentation pin or
	// technical selection. Review/standalone decks need not appear in Section.
	for _, item := range allCodeItems(p.Document) {
		if seen[item.Target] {
			continue
		}
		if len(item.Code) > 0 {
			var references []coderef.Reference
			for _, file := range item.Code {
				references = append(references, file.References...)
			}
			if len(references) > 0 {
				owners = append(owners, documentedCode{target: item.Target, references: references})
				seen[item.Target] = true
			}
			continue
		}
		// Native narrative mutation indexes omit standalone review decks. Their
		// already-validated legacy flat Items use the same bounded evidence reader;
		// complete-slide Items already carry their authoritative evidence above.
		if item.HasCode && index.Targets[item.Target] == "" && item.Directory != "" {
			index.Targets[item.Target] = item.Directory
			index.FlatTargets[item.Target] = true
		}
		if err := add(item.Target, item.HasCode); err != nil {
			return nil, err
		}
	}
	return owners, ctx.Err()
}
