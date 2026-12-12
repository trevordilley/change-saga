package server

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/twentyideas/changesaga/internal/prepdiag"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/semanticgraph"
	"github.com/twentyideas/changesaga/internal/theme"
)

// selectedInputs belongs to one open committed snapshot. It never survives its
// callback: full native inputs retain real history readers, unlike saved shell
// projections. Independent consumers share acquisition, not rendered bodies.
type selectedInputs struct {
	narrative       selectedInput[selectedDocument]
	full            selectedInput[selectedDocument]
	records         selectedInput[requirements.Document]
	projected       selectedInput[requirements.Document]
	quality         selectedInput[quality.Document]
	inventory       selectedInput[requirements.InventoryCapture]
	metadata        selectedInput[requirements.WhiteboardMetadata]
	prototypes      selectedInput[prototypes.Document]
	theme           selectedInput[*theme.File]
	technicalUsages technicalUsageCache
	boards          sync.Map
}
type selectedDocument struct {
	document   *saga.Saga
	validation saga.Validation
}
type selectedInput[T any] struct {
	once  sync.Once
	value T
	err   error
}

func (v *selectedInput[T]) get(ctx context.Context, name string, load func(context.Context) (T, error)) (T, error) {
	if err := ctx.Err(); err != nil {
		var zero T
		return zero, err
	}
	v.once.Do(func() {
		loadCtx, end := prepdiag.Span(ctx, "input_"+name, "")
		defer end()
		prepdiag.Count(ctx, "input_load_"+name, 1)
		v.value, v.err = load(loadCtx)
	})
	if v.err != nil {
		invalidateSharedPreparation(ctx)
	}
	if err := ctx.Err(); err != nil {
		var zero T
		return zero, err
	}
	return v.value, v.err
}
func (s SelectedSnapshot) loadNarrative(ctx context.Context) (*saga.Saga, saga.Validation, error) {
	if s.inputs == nil {
		return saga.LoadNarrative(s.SagaRoot)
	}
	v, err := s.inputs.narrative.get(ctx, "narrative", func(context.Context) (selectedDocument, error) {
		d, v, e := saga.LoadNarrative(s.SagaRoot)
		return selectedDocument{d, v}, e
	})
	return v.document, v.validation, err
}
func (s SelectedSnapshot) loadFullDocument(ctx context.Context) (*saga.Saga, saga.Validation, error) {
	if s.inputs == nil {
		return saga.Load(s.SagaRoot)
	}
	v, err := s.inputs.full.get(ctx, "full_document", func(context.Context) (selectedDocument, error) {
		d, v, e := saga.Load(s.SagaRoot)
		return selectedDocument{d, v}, e
	})
	return v.document, v.validation, err
}
func (s SelectedSnapshot) loadRecords(ctx context.Context, id string) (requirements.Document, error) {
	if s.View.Snapshot.SagaID != "" && id != s.View.Snapshot.SagaID {
		return requirements.Document{}, fmt.Errorf("selected input Saga identity mismatch")
	}
	load := func(ctx context.Context) (requirements.Document, error) {
		return requirements.LoadWithOptions(s.SagaRoot, id, requirements.LoadOptions{GitSource: &s.View.SagaGitSource, DiagnosticContext: ctx})
	}
	if s.inputs == nil {
		return load(ctx)
	}
	v, err := s.inputs.records.get(ctx, "records", load)
	// Native consumers append projected relations. Keep their slice private.
	v.Relations = slices.Clone(v.Relations)
	return v, err
}

// Keep the original no-GitSource contract for non-publication wrapper callers.
func (s SelectedSnapshot) loadRecordsWithOptions(ctx context.Context, id string, options requirements.LoadOptions) (requirements.Document, error) {
	if s.inputs == nil {
		return requirements.LoadWithOptions(s.SagaRoot, id, options)
	}
	return s.loadRecords(ctx, id)
}
func (s SelectedSnapshot) loadProjectedRecords(ctx context.Context, id string) (requirements.Document, error) {
	load := func(ctx context.Context) (requirements.Document, error) {
		records, err := s.loadRecords(ctx, id)
		if err != nil {
			return records, err
		}
		doc, validation, err := s.loadNarrative(ctx)
		if err != nil {
			return records, err
		}
		if !validation.Valid {
			return records, fmt.Errorf("invalid selected narrative")
		}
		err = semanticgraph.ProjectSlideCriterionLinks(doc, &records)
		return records, err
	}
	if s.inputs == nil {
		return load(ctx)
	}
	if s.View.Snapshot.SagaID != "" && id != s.View.Snapshot.SagaID {
		return requirements.Document{}, fmt.Errorf("selected input Saga identity mismatch")
	}
	v, err := s.inputs.projected.get(ctx, "projected_records", load)
	v.Relations = slices.Clone(v.Relations)
	return v, err
}
func (s SelectedSnapshot) loadQuality(ctx context.Context) (quality.Document, error) {
	if s.inputs == nil {
		return quality.Load(s.SagaRoot)
	}
	return s.inputs.quality.get(ctx, "quality", func(ctx context.Context) (quality.Document, error) { return quality.Load(s.SagaRoot) })
}
func (s SelectedSnapshot) loadInventory(ctx context.Context, id string) (requirements.InventoryCapture, error) {
	if s.View.Snapshot.SagaID != "" && id != s.View.Snapshot.SagaID {
		return requirements.InventoryCapture{}, fmt.Errorf("selected input Saga identity mismatch")
	}
	load := func(ctx context.Context) (requirements.InventoryCapture, error) {
		return requirements.CaptureInventory(s.SagaRoot, id, s.View.SagaGitSource)
	}
	if s.inputs == nil {
		return load(ctx)
	}
	return s.inputs.inventory.get(ctx, "inventory", load)
}
func (s SelectedSnapshot) loadWhiteboardMetadata(ctx context.Context, id string) (requirements.WhiteboardMetadata, error) {
	if s.View.Snapshot.SagaID != "" && id != s.View.Snapshot.SagaID {
		return requirements.WhiteboardMetadata{}, fmt.Errorf("selected input Saga identity mismatch")
	}
	load := func(ctx context.Context) (requirements.WhiteboardMetadata, error) {
		return requirements.LoadWhiteboardMetadata(s.SagaRoot, id)
	}
	if s.inputs == nil {
		return load(ctx)
	}
	return s.inputs.metadata.get(ctx, "whiteboard_metadata", load)
}
func (s SelectedSnapshot) loadPrototypes(ctx context.Context, id string) (prototypes.Document, error) {
	if s.View.Snapshot.SagaID != "" && id != s.View.Snapshot.SagaID {
		return prototypes.Document{}, fmt.Errorf("selected input Saga identity mismatch")
	}
	load := func(ctx context.Context) (prototypes.Document, error) {
		return prototypes.LoadWithOptions(s.SagaRoot, id, prototypes.LoadOptions{RepositoryRoot: s.SourceRoot})
	}
	if s.inputs == nil {
		return load(ctx)
	}
	return s.inputs.prototypes.get(ctx, "prototypes", load)
}
func (s SelectedSnapshot) loadTheme(ctx context.Context) (*theme.File, error) {
	if s.inputs == nil {
		return theme.Load(s.SagaRoot)
	}
	return s.inputs.theme.get(ctx, "theme", func(ctx context.Context) (*theme.File, error) { return theme.Load(s.SagaRoot) })
}

func (s SelectedSnapshot) loadWhiteboard(ctx context.Context, id, board, selector string) (*requirements.WhiteboardRevision, error) {
	load := func(ctx context.Context) (*requirements.WhiteboardRevision, error) {
		return requirements.LoadWhiteboardWithOptions(s.SagaRoot, id, board, selector, requirements.LoadOptions{GitSource: &s.View.SagaGitSource, DiagnosticContext: ctx})
	}
	if s.inputs == nil {
		return load(ctx)
	}
	if s.View.Snapshot.SagaID != "" && id != s.View.Snapshot.SagaID {
		return nil, fmt.Errorf("selected input Saga identity mismatch")
	}
	v, _ := s.inputs.boards.LoadOrStore(board+"\x00"+selector, &selectedInput[*requirements.WhiteboardRevision]{})
	return v.(*selectedInput[*requirements.WhiteboardRevision]).get(ctx, "whiteboard", load)
}
