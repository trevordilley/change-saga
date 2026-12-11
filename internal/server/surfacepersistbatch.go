package server

import (
	"context"
	"fmt"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/prepdiag"
)

// persistCompletedBatch is for already completed derived delivery groups.
// Native pending readiness remains with EnsurePersist and its original owner.
// Deduplication is confined to each locked store batch, not a process-wide
// assumption that a previously persisted cache entry still exists.
func (p SurfacePreparer) persistCompletedBatch(ctx context.Context, key fragmentcache.ContextKey, results []PrepareResult) error {
	ctx, end := prepdiag.Span(ctx, "store_persist_batch", "")
	defer end()
	if p.Store == nil {
		return fmt.Errorf("surface has no owning store")
	}
	store, batched := p.Store.(interface {
		PublishBatchContext(context.Context, fragmentcache.ContextKey, []fragmentcache.Publication) error
	})
	if !batched {
		for _, ready := range results {
			if _, err := p.EnsurePersist(ctx, key, ready); err != nil {
				return err
			}
		}
		return ctx.Err()
	}
	var batch []fragmentcache.Publication
	var discovery []PrepareResult
	bytes := 0
	flush := func() error {
		if len(batch) == 0 {
			return ctx.Err()
		}
		if p.ValidateContext != nil {
			if err := p.ValidateContext(ctx); err != nil {
				return err
			}
		}
		if err := store.PublishBatchContext(ctx, key, batch); err != nil {
			return err
		}
		// Discovery records use their own normal mutation lock, after the
		// publication lease is released. They never authorize a body hit.
		for _, ready := range discovery {
			if cache := p.discoveryStore(); cache != nil && len(ready.discovery) > 0 {
				_ = cache.WriteDiscovery(ctx, ready.descriptor.Input, ready.discovery)
			}
		}
		batch, discovery, bytes = nil, nil, 0
		return ctx.Err()
	}
	var visit func(PrepareResult) error
	visit = func(ready PrepareResult) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if ready.Completion != SurfaceCompleted || ready.descriptor == nil {
			return ErrSurfaceNotCompleted
		}
		for _, input := range ready.preparedInputs {
			if err := visit(input); err != nil {
				return err
			}
		}
		// Keep each writer lease bounded while retaining dependency order.
		if len(batch) >= 128 || (len(batch) > 0 && bytes+len(ready.Body) > 16<<20) {
			if err := flush(); err != nil {
				return err
			}
		}
		batch = append(batch, fragmentcache.Publication{Descriptor: *ready.descriptor, Body: ready.Body})
		if len(ready.discovery) > 0 {
			discovery = append(discovery, ready)
		}
		bytes += len(ready.Body)
		return nil
	}
	for _, ready := range results {
		if err := visit(ready); err != nil {
			return err
		}
	}
	return flush()
}
