package server

import (
	"context"
	"fmt"
)

// ReviewPageCatalog exposes only shell pages; ReviewDataset's complete native
// family catalog also includes async summaries and every item offset. The
// assembler composes the former with PageShellCatalog for all four variants.
type ReviewPageCatalog struct{ Dataset *ReviewDataset }

func (c ReviewPageCatalog) EnumerateReadSurfaces(ctx context.Context, _ CapturedViewContext, yield func(CatalogSurface) error) error {
	if c.Dataset == nil {
		return fmt.Errorf("review catalog requires capture")
	}
	for _, a := range c.Dataset.selections {
		if a.Part != "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := yield(CatalogSurface{Request: ReviewPageRequest(a), Use: ReadSurfaceUtility}); err != nil {
			return err
		}
	}
	return ctx.Err()
}
func (d *ReviewDataset) EnumerateReadSurfaces(ctx context.Context, _ CapturedViewContext, yield func(CatalogSurface) error) error {
	if d == nil {
		return fmt.Errorf("review catalog requires capture")
	}
	for _, a := range d.selections {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := yield(CatalogSurface{Request: ReviewPageRequest(a), Use: ReadSurfaceUtility}); err != nil {
			return err
		}
	}
	return ctx.Err()
}
