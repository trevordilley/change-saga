package server

import (
	"context"
	"encoding/json"
)

// captureAliases adapts the native ERD alias through the actual directory raw
// contract. It neither duplicates table projection nor renders another shell.
func (d *TechnicalPageDataset) captureAliases(ctx context.Context, selected SelectedSnapshot, newness *technicalNewness) error {
	required := false
	for _, page := range d.pages {
		required = required || page.Request.LogicalPath == "/technical/erd" && page.Content.args.Kind == DirectoryWhiteboardDetail
	}
	if !required {
		return nil
	}
	directories, err := CaptureSelectedDirectories(ctx, selected, newness)
	if err != nil {
		// Keep independent named pages and the native peer's optional-gap inputs
		// available. An incomplete directory must never masquerade as a full alias.
		for i := range d.pages {
			if d.pages[i].Request.LogicalPath == "/technical/erd" && d.pages[i].Content.args.Kind == DirectoryWhiteboardDetail {
				d.pages[i].Content.aliasUnavailable = true
			}
		}
		return nil
	}
	base, err := directories.Content(DirectoryPageRequest("/technical/erd", ""))
	if err != nil {
		return err
	}
	for i := range d.pages {
		page := &d.pages[i]
		if page.Request.LogicalPath != "/technical/erd" || page.Content.args.Kind != DirectoryWhiteboardDetail {
			continue
		}
		var directory directoryRaw
		if err := json.Unmarshal(base.raw, &directory); err != nil {
			return err
		}
		selection := directory.TechnicalInline
		// The live content_digest alias explicitly selects the original data-model
		// document even after roles move; the sole-active ERD predicate stays native.
		selection.WhiteboardID = page.Content.args.ID
		directory.TechnicalInline = selection
		ownedDirectory := base
		ownedDirectory.raw, err = json.Marshal(directory)
		if err != nil {
			return err
		}
		var raw technicalPageRaw
		if err = json.Unmarshal(page.Content.raw, &raw); err != nil {
			return err
		}
		raw.Inline = selection
		if selection.SingleTarget != "" {
			inline, err := d.InlineContent(DirectoryTechnicalInlineSelection{SingleTarget: selection.SingleTarget, SingleRevision: selection.SingleRevision})
			if err != nil {
				return err
			}
			var peer technicalPageRaw
			if err = json.Unmarshal(inline.(TechnicalPageContent).raw, &peer); err != nil {
				return err
			}
			raw.Single = peer.Single
		}
		page.Content.raw, err = json.Marshal(raw)
		if err != nil {
			return err
		}
		page.Content.directory = &ownedDirectory
		if selection.SingleTarget != "" {
			kind, id, _ := technicalTargetParts(selection.SingleTarget)
			single, err := d.Content(TechnicalPageRequest(TechnicalPageArgs{Kind: DirectoryTechnicalRecord, RecordKind: kind, ID: id}))
			if err != nil {
				return err
			}
			page.Content.reads = append(page.Content.reads, single.reads...)
		}
	}
	return nil
}
