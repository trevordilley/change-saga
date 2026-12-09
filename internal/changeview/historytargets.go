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
	snapshot, err := loadSnapshot(ctx, root, document, sources...)
	if err != nil {
		return nil, err
	}
	targets := map[string]bool{}
	for target := range snapshot.inventory.Nodes {
		targets[target] = true
	}
	inventory, err := requirements.CaptureInventory(root, document.Manifest.ID, sources...)
	if err != nil {
		return nil, err
	}
	for _, r := range inventory.Inventory.Records {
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
