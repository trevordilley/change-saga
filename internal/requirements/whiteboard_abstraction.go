package requirements

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/livingid"
	"github.com/twentyideas/changesaga/internal/store"
)

type WhiteboardAbstractionEditResult struct {
	Whiteboard          string   `json:"whiteboard"`
	BeforeContentDigest string   `json:"before_content_digest"`
	ContentDigest       string   `json:"content_digest"`
	ChangedElements     []string `json:"changed_elements"`
	DryRun              bool     `json:"dry_run"`
}

// EditWhiteboardAbstraction applies the shared operation array under one lock.
// It neither repins evidence nor normalizes references in neighboring records.
// Legacy input is projected read-only; original legacy files are retained when
// publishing the selected current record, so no authored candidate is discarded.
func EditWhiteboardAbstraction(ctx context.Context, root, sagaID, boardID, expected string, operations []diagram.Operation, dryRun bool) (WhiteboardAbstractionEditResult, error) {
	result := WhiteboardAbstractionEditResult{Whiteboard: boardID, DryRun: dryRun}
	if !livingid.ValidID(sagaID) || !livingid.ValidID(boardID) || !currentrecord.ValidDigest(expected) {
		return result, fmt.Errorf("requires valid Saga/board IDs and an exact expected-content-digest")
	}
	for i, op := range operations {
		if !diagram.IsAbstractionOperation(op.Op) && op.Op != "scale" {
			return result, fmt.Errorf("operation %d (%s): whiteboard abstraction edit accepts only level/range/expansion/map operations and scale", i, op.Op)
		}
	}
	err := store.WithSagaLock(root, store.DefaultLockTimeout, func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		current, err := LoadWhiteboard(root, sagaID, boardID, "")
		if err != nil {
			return err
		}
		if current == nil {
			return fmt.Errorf("whiteboard %q does not exist", boardID)
		}
		before, err := WhiteboardContentDigest(*current)
		if err != nil {
			return err
		}
		result.BeforeContentDigest = before
		if before != expected {
			return fmt.Errorf("whiteboard %s content changed: expected %s, current %s; inspect again before editing", boardID, expected, before)
		}
		edited, changed, err := diagram.Edit(current.Document, operations)
		if err != nil {
			return err
		}
		candidate := *current
		candidate.Document = edited
		candidate.ID = "current"
		candidate.Parents = []string{}
		candidate.CreatedAt = mutationTime(candidate.CreatedAt)
		if err := validateWhiteboardRevision(candidate, candidate.ID); err != nil {
			return err
		}
		if err := validateWhiteboardItems(sagaID, edited); err != nil {
			return err
		}
		if err := validateWhiteboardItemPins(root, sagaID, boardID, edited); err != nil {
			return err
		}
		resolved, err := resolveWhiteboard(root, sagaID, candidate)
		if err != nil {
			return err
		}
		if err := validateWhiteboardPrototypePins(root, sagaID, resolved.Composition); err != nil {
			return err
		}
		result.ContentDigest, err = WhiteboardContentDigest(candidate)
		if err != nil {
			return err
		}
		result.ChangedElements = changed
		if err := ctx.Err(); err != nil {
			return err
		}
		if dryRun || result.ContentDigest == before {
			return nil
		}
		// WriteFile atomically replaces only this board's current record. Retaining
		// legacy originals also avoids broad pin-normalization writes on this path.
		return currentrecord.Write(filepath.Join(root, WhiteboardDir, boardID), candidate, nil)
	})
	return result, err
}
