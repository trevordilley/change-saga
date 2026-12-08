package server

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
)

// DirectoryTechnicalInlineSelection preserves the existing native ERD-page
// conveniences independently of the complete directory. Their page family owns
// raw capture, native projection and visual/asset dependency declarations.
type DirectoryTechnicalInlineSelection struct {
	WhiteboardID                 string
	SingleTarget, SingleRevision string
}

func (s DirectoryTechnicalInlineSelection) Required() bool {
	return s.WhiteboardID != "" || s.SingleTarget != ""
}
func captureDirectoryTechnicalInline(s DirectoryPageSources) DirectoryTechnicalInlineSelection {
	var selection DirectoryTechnicalInlineSelection
	id := s.WhiteboardMetadata.Roles["erd"]
	for _, board := range s.Whiteboards {
		if board.ID == id {
			selection.WhiteboardID = id
			break
		}
	}
	var single *requirements.TechnicalRecord
	count := 0
	for i := range s.Inventory.Records {
		r := &s.Inventory.Records[i]
		if r.Kind == requirements.KindERD {
			count++
			single = r
		}
	}
	if count == 1 && single.CurrentRevision != nil && single.CurrentLifecycle != nil && single.CurrentLifecycle.State == "active" {
		selection.SingleTarget, selection.SingleRevision = single.Target, single.CurrentRevision.ID
	}
	return selection
}
func (c DirectoryPageContent) TechnicalInlineSelection() (DirectoryTechnicalInlineSelection, error) {
	var raw struct {
		TechnicalInline DirectoryTechnicalInlineSelection
	}
	if err := json.Unmarshal(c.raw, &raw); err != nil {
		return DirectoryTechnicalInlineSelection{}, err
	}
	return raw.TechnicalInline, nil
}

// pageContent is the existing complete-page contract. A table-only projection
// cannot silently become a successful native page when inline content is due.
// directoryContent remains the independent, pure native table projection.
func (c DirectoryPageContent) pageContent(ctx context.Context, capability PageCapability) (*pageData, error) {
	selection, err := c.TechnicalInlineSelection()
	if err != nil {
		return nil, err
	}
	if selection.Required() {
		return nil, fmt.Errorf("native technical directory requires peer-owned inline content")
	}
	return c.directoryContent(ctx, capability)
}

// WithTechnicalInline accepts the existing PageShellContent contract, not a
// rendered view or another rendering protocol. Its owned raw values join the
// same SurfaceSpec fingerprint before any native projection/template runs.
func (c DirectoryPageContent) WithTechnicalInline(inline PageShellContent) (PageShellContent, error) {
	selection, err := c.TechnicalInlineSelection()
	if err != nil {
		return nil, err
	}
	if c.args.Path != "/technical/erd" || !selection.Required() {
		return nil, fmt.Errorf("directory has no selected native inline content")
	}
	if inline == nil {
		return nil, fmt.Errorf("native technical directory requires peer-owned inline content")
	}
	return directoryInlineContent{directory: c, inline: inline, selection: selection}, nil
}

type directoryInlineContent struct {
	directory DirectoryPageContent
	inline    PageShellContent
	selection DirectoryTechnicalInlineSelection
}

var _ PageShellContent = directoryInlineContent{}

func (c directoryInlineContent) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	values, err := c.directory.canonicalSurfaceInputs()
	if err != nil {
		return nil, err
	}
	inline, err := c.inline.canonicalSurfaceInputs()
	if err != nil {
		return nil, err
	}
	for _, value := range inline {
		values = append(values, fragmentcache.InputValue{Name: "native-technical-inline/" + value.Name, Value: value.Value})
	}
	return values, nil
}
func (c directoryInlineContent) pageContent(ctx context.Context, capability PageCapability) (*pageData, error) {
	data, err := c.directory.directoryContent(ctx, capability)
	if err != nil {
		return nil, err
	}
	peer, err := c.inline.pageContent(ctx, capability)
	if err != nil {
		return nil, err
	}
	if peer == nil || peer.Error != "" || peer.Technical == nil || peer.Technical.DataModel == nil {
		return nil, fmt.Errorf("native technical inline projection is unavailable")
	}
	model := peer.Technical.DataModel
	if c.selection.WhiteboardID != "" {
		if model.Whiteboard == nil || model.Whiteboard.ID != c.selection.WhiteboardID {
			return nil, fmt.Errorf("native inline whiteboard does not match selected ERD role")
		}
	} else if model.Whiteboard != nil {
		return nil, fmt.Errorf("native inline projection supplied an unselected whiteboard")
	}
	if c.selection.SingleTarget != "" {
		if model.Single == nil || model.Single.Target != c.selection.SingleTarget || model.Single.Revision != c.selection.SingleRevision {
			return nil, fmt.Errorf("native inline ERD does not match selected single document")
		}
	} else if model.Single != nil {
		return nil, fmt.Errorf("native inline projection supplied an unselected ERD")
	}
	data.Technical.DataModel.Whiteboard, data.Technical.DataModel.Single = model.Whiteboard, model.Single
	return data, ctx.Err()
}
func (c directoryInlineContent) discoverPageReads(ctx context.Context, body []byte) ([]SurfaceRequest, error) {
	reads, err := c.directory.discoverPageReads(ctx, body)
	if err != nil {
		return nil, err
	}
	inline, err := c.inline.discoverPageReads(ctx, body)
	if err != nil {
		return nil, err
	}
	return append(reads, inline...), ctx.Err()
}
