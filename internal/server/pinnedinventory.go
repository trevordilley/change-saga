package server

import (
	"context"
	"fmt"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
)

// Version the pinned response contract independently from the legacy narrative
// renderer: prior successful headerless descriptors must never alias no-store
// responses or a surface that now owns deferred native inventory checks.
func pinnedCodeRenderer() fragmentcache.Renderer {
	return fragmentcache.Renderer{ID: "pinned-code/2/" + rendererIdentity, FormatVersion: 1}
}

func (i PinnedCodeSurfaceInputs) preparesSurfaceInputs() bool { return len(i.InventoryVisuals) > 0 }

func pinnedInventoryAsset(visual requirements.InventoryVisualInputs) CapturedAsset {
	return CapturedAsset{Request: InventoryVisualRequest(visual), Inputs: AssetSurfaceInputs{MediaType: visual.Visual.MediaType, Class: AssetActive, Provenance: AssetInventoryVisual, Source: AssetSourceIdentity{Digest: visual.Visual.Digest, Path: visual.Visual.Path}, InventoryVisual: &visual}}
}

// Use the accepted asset producer/preparer for the native consistency check.
// Capture owns bytes and composition; only a cache miss renders/validates them.
// The parent's normal preparation scope retains children for EnsurePersist.
func preparePinnedInventoryVisuals(ctx context.Context, visuals []requirements.InventoryVisualInputs) error {
	for _, visual := range visuals {
		asset := pinnedInventoryAsset(visual)
		spec, err := NewSurfaceSpec(asset.Request, asset.Inputs, assetRenderer(), nil)
		if err != nil {
			return err
		}
		if _, err := prepareSurfaceInput(ctx, AssetSurfaceProducer{}, spec); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// A paired borrowed seam cannot quietly replace CaptureInventory with naked
// metadata. Every visual the native load consumed must retain its owned check;
// structured sources must keep the deferred native composition, too.
func requirePinnedInventoryVisuals(capture requirements.InventoryCapture) error {
	for _, record := range capture.Inventory.Records {
		for _, revision := range record.Revisions {
			if revision.Visual == nil {
				continue
			}
			found := false
			for _, visual := range capture.Visuals {
				if visual.Target == record.Target && visual.Revision == revision.ID && visual.Visual == *revision.Visual {
					if revision.Diagram != nil && visual.Composition == nil {
						return fmt.Errorf("paired pinned inventory capture omitted structured visual composition for %s", record.Target)
					}
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("paired pinned inventory capture omitted native visual check for %s", record.Target)
			}
		}
	}
	return nil
}
