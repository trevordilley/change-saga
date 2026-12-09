package server

import (
	"context"
	"fmt"
	"sort"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// CapturedStaticRoutes retains exact native owned inputs and finite topology.
// View keeps original cache owner/OIDs; selected paths never enter body keys.
type CapturedStaticRoutes struct {
	FontPackages    map[string]StaticFontPackage
	Registry        *StaticRouteRegistry
	View            CapturedViewContext
	ExternalLinks   []ExternalAssetLink
	RecordRedirects []StaticRecordRedirect
}

func (c *CapturedStaticRoutes) Prepare(ctx context.Context, preparer SurfacePreparer) (StaticManifest, error) {
	if c == nil || c.Registry == nil {
		return StaticManifest{}, fmt.Errorf("captured native registry required")
	}
	manifest, err := c.Registry.Prepare(ctx, c.View, preparer)
	if err != nil {
		return StaticManifest{}, err
	}
	manifest.ExternalLinks = append([]ExternalAssetLink{}, c.ExternalLinks...)
	manifest.RecordRedirects = append([]StaticRecordRedirect{}, c.RecordRedirects...)
	if err = manifest.Validate(); err != nil {
		return StaticManifest{}, err
	}
	if preparer.ValidateContext != nil {
		if err = preparer.ValidateContext(ctx); err != nil {
			return StaticManifest{}, err
		}
	}
	if err = ctx.Err(); err != nil {
		return StaticManifest{}, err
	}
	return manifest, nil
}

// Existing synchronous selected-callback entry uses the same owner/preparer.
func CaptureAndPrepareStaticRoutes(ctx context.Context, selected SelectedSnapshot, facts StaticCaptureFacts) (StaticManifest, error) {
	captured, err := CaptureStaticRoutes(ctx, selected, facts)
	if err != nil {
		return StaticManifest{}, err
	}
	store, err := fragmentcache.Default(selected.View.Owner)
	if err != nil {
		return StaticManifest{}, err
	}
	return captured.Prepare(ctx, SurfacePreparer{Store: store, ValidateContext: selected.ValidateSourceInputs})
}

// All whitelisted native family discovery seams have been audited as reads of
// owned DTOs (including continuation windows), with no body parsing. Run them
// before cleanup, then recheck them normally on both cache hits and misses.
func (c *staticCapture) closeOwnedReads(ctx context.Context) error {
	queue := append([]string{}, c.registry.registered...)
	sort.Strings(queue)
	processed := map[string]int{}
	queued := map[string]bool{}
	for _, key := range queue {
		queued[key] = true
	}
	for i := 0; i < len(queue); i++ {
		if i >= 100000 {
			return fmt.Errorf("native owned read closure exceeds finite bound")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		key := queue[i]
		delete(queued, key)
		entry := c.registry.specs[key]
		processed[key] = len(entry.discoveries)
		reads, err := c.registry.DiscoverReadDependencies(ctx, entry.spec, nil)
		if err != nil {
			return err
		}
		for _, read := range append(append([]SurfaceRequest{}, entry.spec.Dependencies...), reads...) {
			selector, err := read.canonical()
			if err != nil {
				return err
			}
			if _, ok := c.registry.specs[string(selector)]; ok {
				continue
			}
			if c.registry.absences[string(selector)].Status != 0 {
				continue
			}
			if err = c.register(ctx, read); err != nil {
				return fmt.Errorf("capture owning read of %s: %w", key, err)
			}
			if _, ok := c.registry.specs[string(selector)]; !ok && c.registry.absences[string(selector)].Status == 0 {
				return fmt.Errorf("native owned read capture omitted %s", selector)
			}
		}
		var dirty []string
		for _, candidate := range c.registry.registered {
			if processed[candidate] != len(c.registry.specs[candidate].discoveries) && !queued[candidate] {
				dirty = append(dirty, candidate)
				queued[candidate] = true
			}
		}
		sort.Strings(dirty)
		queue = append(queue, dirty...)
	}
	c.registry.captureMissing = nil
	return ctx.Err()
}
