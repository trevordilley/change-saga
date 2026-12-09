package changeview

import (
	"context"
	"sort"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// HistoryTargets enumerates the committed native record inventory, including
// independently loaded technical definitions and whiteboards. It does not
// derive closure from rendered links, or limit the number of history events.
func HistoryTargets(ctx context.Context, root string, document *saga.Saga, sources ...currentrecord.GitSource) ([]string, error) {
	return HistoryTargetsWithChecks(ctx, root, document, nil, sources...)
}

// HistoryTargetsWithChecks retains every consumed deferred check for a raw
// catalog. Nil keeps the ordinary reader's validation path.
func HistoryTargetsWithChecks(ctx context.Context, root string, document *saga.Saga, checks *[]requirements.InventoryVisualInputs, sources ...currentrecord.GitSource) ([]string, error) {
	snapshot, err := loadSnapshotWithChecks(ctx, root, document, checks, sources...)
	if err != nil {
		return nil, err
	}
	targets := map[string]bool{}
	for target := range snapshot.inventory.Nodes {
		targets[target] = true
	}
	var inventory requirements.Inventory
	if snapshot.capturedInventory != nil {
		inventory = *snapshot.capturedInventory
	} else if checks != nil {
		var raw requirements.InventoryCapture
		raw, err = requirements.CaptureInventory(root, document.Manifest.ID, sources...)
		if err != nil {
			return nil, err
		}
		inventory = raw.Inventory
		*checks = append(*checks, raw.Visuals...)
	} else {
		inventory, err = requirements.LoadInventory(root, document.Manifest.ID, sources...)
		if err != nil {
			return nil, err
		}
	}
	for _, r := range inventory.Records {
		targets[r.Target] = true
	}
	boards, err := requirements.ListWhiteboardIDs(root)
	if err != nil {
		return nil, err
	}
	for _, b := range boards {
		targets["urn:change-saga:"+document.Manifest.ID+":whiteboard:"+b] = true
	}
	result := make([]string, 0, len(targets))
	for target := range targets {
		result = append(result, target)
	}
	sort.Strings(result)
	return result, ctx.Err()
}
