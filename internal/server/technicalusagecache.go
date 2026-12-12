package server

import (
	"context"
	"fmt"
	"sync"

	"github.com/twentyideas/changesaga/internal/prepdiag"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// A usage index reads current whiteboard items as well as inventory records.
// Keep it with one open selected snapshot/capture, never across commits or after
// its borrowed roots close. Returned pages still contain detached raw inputs.
type technicalUsageCache struct {
	once  sync.Once
	value technicalUsageIndex
}

func (c *technicalUsageCache) get(ctx context.Context, document *saga.Saga, inventory requirements.Inventory) (technicalUsageIndex, error) {
	if err := ctx.Err(); err != nil {
		return technicalUsageIndex{}, err
	}
	c.once.Do(func() {
		buildCtx, end := prepdiag.Span(ctx, "technical_usage_index", "")
		defer end()
		prepdiag.Count(buildCtx, "technical_usage_index_build", 1)
		c.value = indexTechnicalUsages(document, inventory)
	})
	return c.value, ctx.Err()
}

func (s SelectedSnapshot) loadTechnicalUsageIndex(ctx context.Context) (technicalUsageIndex, error) {
	document, validation, err := s.loadNarrative(ctx)
	if err != nil {
		return technicalUsageIndex{}, err
	}
	if !validation.Valid {
		return technicalUsageIndex{}, fmt.Errorf("technical usage index requires valid selected narrative")
	}
	inventory, err := s.loadInventory(ctx, document.Manifest.ID)
	if err != nil {
		return technicalUsageIndex{}, err
	}
	if s.inputs == nil {
		var cache technicalUsageCache
		return cache.get(ctx, document, inventory.Inventory)
	}
	return s.inputs.technicalUsages.get(ctx, document, inventory.Inventory)
}
