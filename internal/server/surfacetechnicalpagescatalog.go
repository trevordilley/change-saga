package server

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/twentyideas/changesaga/internal/requirements"
)

// Request identity includes saved pin/focus selectors, not just the URL path.
// Index final request slots; prototype adaptation may still replace their owned
// content later without making copied index values stale.
func (d *TechnicalPageDataset) indexRequests() error {
	byRequest := make(map[string]int, len(d.pages))
	for i, page := range d.pages {
		key, err := page.Request.canonical()
		if err != nil {
			return err
		}
		if _, exists := byRequest[string(key)]; !exists {
			byRequest[string(key)] = i
		}
	}
	d.byRequest = byRequest
	return nil
}

func (d *TechnicalPageDataset) Content(request SurfaceRequest) (TechnicalPageContent, error) {
	if d == nil {
		return TechnicalPageContent{}, fmt.Errorf("technical pages require captured dataset")
	}
	key, err := request.canonical()
	if err != nil {
		return TechnicalPageContent{}, err
	}
	if d.byRequest != nil {
		if i, ok := d.byRequest[string(key)]; ok {
			return cloneTechnicalContent(d.pages[i].Content), nil
		}
		return TechnicalPageContent{}, fmt.Errorf("technical selection is outside the captured finite catalog")
	}
	for _, page := range d.pages {
		candidate, err := page.Request.canonical()
		if err != nil {
			return TechnicalPageContent{}, err
		}
		if string(candidate) == string(key) {
			return cloneTechnicalContent(page.Content), nil
		}
	}
	return TechnicalPageContent{}, fmt.Errorf("technical selection is outside the captured finite catalog")
}

func cloneTechnicalContent(c TechnicalPageContent) TechnicalPageContent {
	c.raw = append([]byte{}, c.raw...)
	c.reads = append([]SurfaceRequest{}, c.reads...)
	if c.directory != nil {
		owned := *c.directory
		owned.raw = append([]byte{}, owned.raw...)
		owned.visualReads = append([]SurfaceRequest{}, owned.visualReads...)
		c.directory = &owned
	}
	return c
}
func (d *TechnicalPageDataset) EnumerateReadSurfaces(ctx context.Context, _ CapturedViewContext, yield func(CatalogSurface) error) error {
	if d == nil || yield == nil {
		return fmt.Errorf("technical catalog requires captured pages and visitor")
	}
	for _, page := range d.pages {
		if page.Request.LogicalPath == "/technical/erd" && page.Content.args.Kind == DirectoryWhiteboardDetail && page.Content.args.ContentDigest == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := yield(CatalogSurface{Request: page.Request, Use: page.Use}); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// InlineContent is the real native peer for DirectoryDataset.PageProducerWithInline.
// It selects only the directory's already settled role and sole-active predicate.
// Its raw table/board/ERD inputs join the directory fingerprint before projection.
func (d *TechnicalPageDataset) InlineContent(selection DirectoryTechnicalInlineSelection) (PageShellContent, error) {
	if d == nil || !selection.Required() {
		return nil, fmt.Errorf("technical inline selection is required")
	}
	raw := technicalPageRaw{SagaID: d.sagaID, Inline: selection}
	var reads []SurfaceRequest
	if selection.WhiteboardID != "" {
		found := false
		for _, page := range d.inlineBoards {
			if page.Content.args.ID != selection.WhiteboardID {
				continue
			}
			if err := json.Unmarshal(page.Content.raw, &raw); err != nil {
				return nil, err
			}
			raw.Inline = selection
			reads = append(reads, page.Content.reads...)
			found = true
			break
		}
		if !found {
			return nil, fmt.Errorf("selected native inline whiteboard was not captured")
		}
	}
	if selection.SingleTarget != "" {
		kind, id, ok := technicalTargetParts(selection.SingleTarget)
		if !ok || kind != requirements.KindERD {
			return nil, fmt.Errorf("invalid selected inline ERD")
		}
		page, err := d.Content(TechnicalPageRequest(TechnicalPageArgs{Kind: DirectoryTechnicalRecord, RecordKind: kind, ID: id}))
		if err != nil {
			return nil, err
		}
		var single technicalPageRaw
		if err := json.Unmarshal(page.raw, &single); err != nil {
			return nil, err
		}
		inventory := single.Inventory.Inventory()
		record := inventory.Find(selection.SingleTarget)
		if record == nil || record.CurrentRevision == nil || record.CurrentRevision.ID != selection.SingleRevision || record.CurrentLifecycle == nil || record.CurrentLifecycle.State != "active" {
			return nil, fmt.Errorf("selected inline ERD no longer matches native current active content")
		}
		count := 0
		for _, r := range inventory.Records {
			if r.Kind == kind {
				count++
			}
		}
		if count != 1 {
			return nil, fmt.Errorf("inline ERD requires exactly one total native ERD record")
		}
		raw.Single = &single
		if raw.Inventory.SagaID == "" {
			raw.Inventory = single.Inventory
		}
		reads = append(reads, page.reads...)
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	return TechnicalPageContent{raw: encoded, reads: reads}, nil
}

func (d *TechnicalPageDataset) PageProducer(shell PageShellData) PageShellProducer {
	return d.PageProducerWithReads(func(context.Context, CapturedViewContext, TechnicalPageArgs) (PageShellData, error) {
		return shell, nil
	}, nil)
}
func (d *TechnicalPageDataset) PageProducerFor(capture func(context.Context, CapturedViewContext, TechnicalPageArgs) (PageShellData, error)) PageShellProducer {
	return d.PageProducerWithReads(capture, nil)
}

// The caller supplies existing typed inspector/usage requests here when that
// family is available. No future SurfaceKind or endpoint protocol is invented.
func (d *TechnicalPageDataset) PageProducerWithReads(capture func(context.Context, CapturedViewContext, TechnicalPageArgs) (PageShellData, error), captureReads func(context.Context, CapturedViewContext, TechnicalPageArgs) ([]SurfaceRequest, error)) PageShellProducer {
	return PageShellProducer{Capture: func(ctx context.Context, view CapturedViewContext, request SurfaceRequest, _ PageCapability) (PageShellCapture, error) {
		content, err := d.Content(request)
		if err != nil {
			return PageShellCapture{}, err
		}
		if capture == nil {
			return PageShellCapture{}, fmt.Errorf("technical producer requires native shell capture")
		}
		shell, err := capture(ctx, view, content.args)
		if err != nil {
			return PageShellCapture{}, err
		}
		if shell.SagaID != d.sagaID {
			return PageShellCapture{}, fmt.Errorf("technical shell must share captured Saga identity")
		}
		encoded, err := json.Marshal(shell)
		if err != nil {
			return PageShellCapture{}, err
		}
		var owned PageShellData
		if err = json.Unmarshal(encoded, &owned); err != nil {
			return PageShellCapture{}, err
		}
		owned.PageTitle, err = content.PageTitle()
		if err != nil {
			return PageShellCapture{}, err
		}
		var reads []SurfaceRequest
		if captureReads != nil {
			reads, err = captureReads(ctx, view, content.args)
			if err != nil {
				return PageShellCapture{}, err
			}
		}
		return PageShellCapture{Shell: owned, Content: content, Dependencies: reads}, ctx.Err()
	}}
}

var _ ReadSurfaceCatalog = (*TechnicalPageDataset)(nil)

// AssetInventory returns owned finite resources and native deferred checks for
// the captured pages. Compose its AssetSurfaceProducer into the same preparer
// and original normal store as page shells. Authored active bytes retain their
// native class/provenance; isolated publication remains a later transport task.
func (d *TechnicalPageDataset) AssetInventory() (*AssetInventory, error) {
	if d == nil {
		return nil, fmt.Errorf("technical assets require captured dataset")
	}
	out := &AssetInventory{}
	seen := map[string]bool{}
	for _, asset := range d.assets.Assets {
		key, err := asset.Request.canonical()
		if err != nil {
			return nil, err
		}
		if seen[string(key)] {
			continue
		}
		seen[string(key)] = true
		data, err := json.Marshal(asset.Inputs)
		if err != nil {
			return nil, err
		}
		var input AssetSurfaceInputs
		if err = json.Unmarshal(data, &input); err != nil {
			return nil, err
		}
		input.Dependencies = append([]SurfaceRequest{}, asset.Inputs.Dependencies...)
		out.Assets = append(out.Assets, CapturedAsset{Request: asset.Request, Inputs: input, ResourceURL: asset.ResourceURL})
	}
	encoded, err := json.Marshal(d.assets.ExternalLinks)
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(encoded, &out.ExternalLinks); err != nil {
		return nil, err
	}
	return out, nil
}
