package server

import (
	"context"
	"fmt"
	"html/template"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/inventoryview"
	"github.com/twentyideas/changesaga/internal/saga"
)

// NewSelectedCoverageSurfaceProducer retains the original object/history source
// and native selected file/index context. Use it only inside ReadSelectedSnapshot;
// completed specs and bytes are owned and may outlive that callback.
func NewSelectedCoverageSurfaceProducer(selected SelectedSnapshot, document *saga.Saga, tmpl *template.Template) *CoverageSurfaceProducer {
	view := selected.View
	rng := gitdiff.Range{Head: view.SourceCommit}
	if view.Snapshot.Comparison.Kind == fragmentcache.CommittedComparison {
		rng.Against = view.Snapshot.Comparison.Base
		rng.Head = view.Snapshot.Comparison.Head
	}
	p := NewCoverageSurfaceProducer(document, selected.SourceRoot, rng, tmpl)
	p.native.catalogLoader = func(ctx context.Context, manifest saga.Manifest) (gitdiff.Catalog, error) {
		catalog, err := gitdiff.ReadCatalogWithOptions(ctx, selected.SourceRoot, manifest.Source.Repository, firstNonEmptyString(rng.Against, rng.Head), rng.Head, gitdiff.ReadOptions{ExactBounds: true})
		catalog.Mode, catalog.Base = rng.Mode(), rng.Against
		return catalog, err
	}

	p.native.comparisonLoader = func(ctx context.Context) (*reviewSnapshot, error) {
		if err := selected.ValidateSourceInputs(ctx); err != nil {
			return nil, err
		}
		resolver, _, close, err := (PinnedCodeSurfaceProducer{SourceRoot: selected.SourceRoot, Range: rng}).codeContext(ctx, view)
		if err != nil {
			return nil, err
		}
		defer close()
		structural, validation, err := saga.Load(document.Root)
		if err != nil || !validation.Valid {
			return nil, fmt.Errorf("selected Saga could not be loaded: %v", err)
		}
		built := &reviewSnapshot{document: structural, validation: validation}
		built.changes, err = gitdiff.ReadWithOptions(ctx, selected.SourceRoot, document.Manifest.Source.Repository, firstNonEmptyString(rng.Against, rng.Head), rng.Head, gitdiff.ReadOptions{ExactBounds: true})
		built.changes.Mode, built.changes.Base = rng.Mode(), rng.Against
		if err != nil {
			return nil, err
		}
		if view.Snapshot.Comparison.Kind == fragmentcache.CommittedComparison && (built.changes.BaseOID != rng.Against || built.changes.HeadOID != rng.Head) {
			return nil, fmt.Errorf("coverage did not preserve selected exact comparison bounds")
		}
		settled := &coverageSelectionResolver{SelectionResolver: resolver, settled: &settledResolver{resolver: resolver}}
		if err = p.native.populateCoverageReport(ctx, built, settled, view.SagaGitSource); err != nil {
			return nil, err
		}
		if settled.settled.provisional.Load() {
			return nil, fmt.Errorf("required coverage resolution is provisional")
		}
		if err := selected.ValidateSourceInputs(ctx); err != nil {
			return nil, err
		}
		return built, nil
	}
	return p
}

type coverageSelectionResolver struct {
	inventoryview.SelectionResolver
	settled *settledResolver
}

func (r *coverageSelectionResolver) Resolve(ctx context.Context, reference coderef.Reference, head string) coderesolve.Resolution {
	return r.settled.Resolve(ctx, reference, head)
}
