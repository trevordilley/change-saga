package server

import (
	"context"
	"errors"
	"fmt"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/semanticgraph"
)

// CaptureSelectedDirectories runs inside ReadSelectedSnapshot's callback.
// ctx and SourceRoot remain paired for native Git readers, and original saved
// history stays bounded through GitSource. Nothing borrowed survives capture.
// Shell capture is independent; this function never opens a comparison or
// calls app.shell, a template, Markdown, or a visual renderer.
func CaptureSelectedDirectories(ctx context.Context, selected SelectedSnapshot, comparison ...*technicalNewness) (*DirectoryDataset, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var newness *technicalNewness
	if len(comparison) > 1 {
		return nil, fmt.Errorf("directory capture accepts one native comparison metadata value")
	}
	if len(comparison) == 1 {
		newness = comparison[0]
	}
	if selected.View.Snapshot.Comparison.Kind != fragmentcache.NoComparison && selected.View.Snapshot.Comparison.Kind != "" && newness == nil {
		return nil, fmt.Errorf("selected directory comparison requires already captured native newness metadata")
	}
	document, validation, err := saga.LoadNarrative(selected.SagaRoot)
	if err != nil {
		return nil, err
	}
	if !validation.Valid {
		return nil, fmt.Errorf("selected directory narrative is invalid")
	}
	options := requirements.LoadOptions{GitSource: &selected.View.SagaGitSource}
	records, err := requirements.LoadWithOptions(selected.SagaRoot, document.Manifest.ID, options)
	if err != nil {
		return nil, err
	}
	if err = semanticgraph.ProjectSlideCriterionLinks(document, &records); err != nil {
		return nil, err
	}
	tests, err := quality.Load(selected.SagaRoot)
	if err != nil {
		return nil, err
	}
	inventory, err := requirements.CaptureInventory(selected.SagaRoot, document.Manifest.ID, selected.View.SagaGitSource)
	if err != nil {
		return nil, err
	}
	metadata, err := requirements.LoadWhiteboardMetadata(selected.SagaRoot, document.Manifest.ID)
	if err != nil {
		return nil, err
	}
	ids, err := requirements.ListWhiteboardIDs(selected.SagaRoot)
	if err != nil {
		return nil, err
	}
	boards := []DirectoryWhiteboard{}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		revision, err := requirements.LoadWhiteboardWithOptions(selected.SagaRoot, document.Manifest.ID, id, "", options)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		board := DirectoryWhiteboard{ID: id, Name: id}
		// Current discovery has the same optional gap as whiteboardDocuments.
		// Required inventory/metadata and exact saved-object reads stay fatal.
		if err != nil {
			board.Note = "This whiteboard could not be opened."
		} else if revision != nil {
			board.Name = revision.Name
		}
		if name := metadata.Boards[id].Name; name != "" {
			board.Name = name
		}
		// Keep archived identities in the complete dataset; native projection
		// already retains their metadata/archive flag independently of roles.
		boards = append(boards, board)
	}
	// Only term-place location/freshness metadata consumes the selected source
	// context. The source OID itself is never injected into directory keys.
	reader := &app{root: selected.SagaRoot, sourceDir: selected.SourceRoot, rng: gitdiff.Range{Head: selected.View.SourceCommit}}
	places := reader.termPlaces(ctx, records)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return CaptureDirectoryDataset(ctx, DirectoryPageSources{Newness: newness, Document: document, Records: records, Quality: tests, Inventory: inventory.Inventory, InventoryVisuals: inventory.Visuals, WhiteboardMetadata: metadata, Whiteboards: boards, TermPlaces: places})
}
