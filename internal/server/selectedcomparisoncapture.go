package server

import (
	"context"
	"fmt"
	"html/template"
	"reflect"
	"slices"
	"sync"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/saga"
)

// NewSelectedComparisonCapture explicitly owns raw native catalog receipts for
// ONE ReadSelectedSnapshot callback. Use the returned context for descriptions
// and enumeration, and defer close before leaving that callback. Close releases
// receipts and refuses further descriptions; already owned specs still project
// through the ordinary native renderer after source cleanup.
//
// Code selectors consume the captured catalog without reacquiring Git inputs.
// Callers MUST retain selected.ValidateSourceInputs before/after assembly and
// the normal preparer's validation before durable publication. File/target
// patches remain fresh native reads, checked against the receipt before/after;
// neither this owner nor its handoff stores rendered views or response bytes.
func NewSelectedComparisonCapture(ctx context.Context, selected SelectedSnapshot, document *saga.Saga, tmpl *template.Template) (context.Context, ComparisonSurfaceProducer, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, ComparisonSurfaceProducer{}, nil, err
	}
	view := selected.View
	if document == nil || document.Root != selected.SagaRoot || document.Manifest.ID != view.Snapshot.SagaID ||
		view.SagaGitSource.Commit == "" || view.CodeResolver == nil || view.AttributesIdentity == "" ||
		view.Snapshot.Source == nil || view.Snapshot.Source.ComparisonIdentity != view.AttributesIdentity {
		return nil, ComparisonSurfaceProducer{}, nil, fmt.Errorf("selected comparison capture requires the exact selected document and source view")
	}
	if err := view.Snapshot.Validate(); err != nil {
		return nil, ComparisonSurfaceProducer{}, nil, err
	}
	if view.Snapshot.Snapshot.Kind != fragmentcache.CommittedSnapshot || view.Snapshot.Source.Snapshot.Kind != fragmentcache.CommittedSnapshot ||
		view.SagaGitSource.Commit != view.Snapshot.Snapshot.Commit || view.SagaGitSource.SagaPath != view.Snapshot.SagaPath ||
		view.SourceCommit != view.Snapshot.Source.Snapshot.Commit || view.CodeResolver.Repository() != view.OriginalSourceRepository {
		return nil, ComparisonSurfaceProducer{}, nil, fmt.Errorf("selected comparison capture requires matching original selected source identities")
	}
	root, err := gitexec.TopLevel(ctx, selected.SourceRoot)
	if err != nil {
		return nil, ComparisonSurfaceProducer{}, nil, err
	}
	original := gitexec.SettingsRepository(ctx, root)
	if gitexec.IsCommittedReadTree(ctx, root) {
		original = gitexec.CacheRepository(ctx, root)
	}
	if !gitexec.UsesReadTree(ctx, root) || view.OriginalSourceRepository == "" || original != view.OriginalSourceRepository {
		return nil, ComparisonSurfaceProducer{}, nil, fmt.Errorf("selected comparison capture requires paired native callback context and source root")
	}
	if err := gitdiff.VerifyRepository(ctx, view.OriginalSourceRepository, document.Manifest.Source.Repository); err != nil {
		return nil, ComparisonSurfaceProducer{}, nil, err
	}
	// Own every mutable part of the view used for equality/range selection. The
	// resolver handles are identity/lifetime handles, never receipt contents.
	view.ReviewRanges = slices.Clone(view.ReviewRanges)
	source := *view.Snapshot.Source
	view.Snapshot.Source = &source
	rng := gitdiff.Range{Head: view.SourceCommit}
	if view.Snapshot.Comparison.Kind == fragmentcache.CommittedComparison {
		rng.Against, rng.Head = view.Snapshot.Comparison.Base, view.Snapshot.Comparison.Head
	}
	c := &selectedComparisonCapture{lifetime: ctx, root: root, documentRoot: document.Root,
		repository: document.Manifest.Source.Repository, view: view, rng: rng,
		receipts: make(map[selectedComparisonRange]selectedComparisonReceipt)}
	ownedCtx := context.WithValue(ctx, selectedComparisonContextKey{}, c)
	producer := ComparisonSurfaceProducer{Document: document, Template: tmpl, SourceRoot: root, Range: rng, capture: c}
	return ownedCtx, producer, c.close, nil
}

type selectedComparisonContextKey struct{}

type selectedComparisonRange struct{ base, head, identity string }
type selectedComparisonReceipt struct {
	catalog  gitdiff.Catalog
	identity string
}

// This is deliberately family-local and callback-local. Holding the mutex
// through acquisition coalesces concurrent readers of the exact same range.
// Failures are never installed as successful empty/current catalogs.
type selectedComparisonCapture struct {
	mu                             sync.Mutex
	lifetime                       context.Context
	root, documentRoot, repository string
	view                           CapturedViewContext
	rng                            gitdiff.Range
	closed                         bool
	failure                        error
	receipts                       map[selectedComparisonRange]selectedComparisonReceipt
	pending                        *SurfaceSpec
}

func (c *selectedComparisonCapture) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed, c.receipts, c.pending = true, nil, nil
	c.lifetime, c.view = nil, CapturedViewContext{}
}

func (c *selectedComparisonCapture) checkLocked(ctx context.Context, p ComparisonSurfaceProducer, view CapturedViewContext) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.closed {
		return fmt.Errorf("selected comparison capture is closed")
	}
	if err := c.lifetime.Err(); err != nil {
		return err
	}
	if c.failure != nil {
		return c.failure
	}
	if ctx.Value(selectedComparisonContextKey{}) != c || p.SourceRoot != c.root || p.Range != c.rng ||
		p.live != nil || p.Document == nil || p.Document.Root != c.documentRoot ||
		p.Document.Manifest.ID != c.view.Snapshot.SagaID || p.Document.Manifest.Source.Repository != c.repository ||
		!gitexec.UsesReadTree(ctx, c.root) || view.CodeResolver != c.view.CodeResolver || view.AttributionResolver != c.view.AttributionResolver ||
		!reflect.DeepEqual(view, c.view) {
		return fmt.Errorf("selected comparison receipt does not match callback context, root, document or exact view")
	}
	return nil
}

func (c *selectedComparisonCapture) check(ctx context.Context, p ComparisonSurfaceProducer, view CapturedViewContext) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.checkLocked(ctx, p, view)
}

func (c *selectedComparisonCapture) selectedRange(review string) (selectedComparisonRange, error) {
	rng := selectedComparisonRange{base: c.view.SourceCommit, head: c.view.SourceCommit, identity: c.view.AttributesIdentity}
	if comparison := c.view.Snapshot.Comparison; comparison.Kind == fragmentcache.CommittedComparison {
		rng.base, rng.head = comparison.Base, comparison.Head
	}
	if review != "" {
		for _, captured := range c.view.ReviewRanges {
			if captured.ID == review {
				if captured.AttributesIdentity == "" {
					break
				}
				return selectedComparisonRange{captured.Base, captured.Head, captured.AttributesIdentity}, nil
			}
		}
		return selectedComparisonRange{}, fmt.Errorf("review %s requires an independently captured exact range", review)
	}
	return rng, nil
}

func (c *selectedComparisonCapture) catalog(ctx context.Context, p ComparisonSurfaceProducer, view CapturedViewContext, review string) (gitdiff.Catalog, string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkLocked(ctx, p, view); err != nil {
		return gitdiff.Catalog{}, "", err
	}
	rng, err := c.selectedRange(review)
	if err != nil {
		return gitdiff.Catalog{}, "", err
	}
	if receipt, ok := c.receipts[rng]; ok {
		return cloneComparisonCatalog(receipt.catalog), receipt.identity, nil
	}
	before, err := comparisonReadIdentity(ctx, c.root, rng.base, rng.head)
	if err != nil {
		return gitdiff.Catalog{}, "", err
	}
	if before != rng.identity {
		c.failure = errComparisonProvisional
		return gitdiff.Catalog{}, "", c.failure
	}
	catalog, err := comparisonReadCatalog(ctx, c.root, c.repository, rng.base, rng.head, gitdiff.ReadOptions{AllowRepositoryMismatch: true, ExactBounds: true})
	if err != nil {
		return gitdiff.Catalog{}, "", err
	}
	after, err := comparisonReadIdentity(ctx, c.root, rng.base, rng.head)
	if err != nil {
		return gitdiff.Catalog{}, "", err
	}
	if after != before || catalog.BaseOID != rng.base || catalog.HeadOID != rng.head {
		c.failure = errComparisonProvisional
		return gitdiff.Catalog{}, "", c.failure
	}
	if err := c.checkLocked(ctx, p, view); err != nil {
		return gitdiff.Catalog{}, "", err
	}
	c.receipts[rng] = selectedComparisonReceipt{cloneComparisonCatalog(catalog), after}
	return cloneComparisonCatalog(catalog), after, nil
}

func (c *selectedComparisonCapture) validateIdentity(ctx context.Context, p ComparisonSurfaceProducer, view CapturedViewContext, catalog gitdiff.Catalog, expected string) error {
	if err := c.check(ctx, p, view); err != nil {
		return err
	}
	actual, err := comparisonReadIdentity(ctx, c.root, catalog.BaseOID, catalog.HeadOID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if actual != expected {
		c.failure = errComparisonProvisional
		return c.failure
	}
	return c.checkLocked(ctx, p, view)
}

func cloneComparisonCatalog(catalog gitdiff.Catalog) gitdiff.Catalog {
	catalog.Files = slices.Clone(catalog.Files)
	return catalog
}

func cloneComparisonSpec(spec SurfaceSpec) SurfaceSpec {
	input := spec.OwnedInputs.(ComparisonSurfaceInputs)
	input.Catalog = cloneComparisonCatalog(input.Catalog)
	input.Changes.Atoms = slices.Clone(input.Changes.Atoms)
	input.Changes.SagaChanges = slices.Clone(input.Changes.SagaChanges)
	input.Changes.DisplayLines = slices.Clone(input.Changes.DisplayLines)
	input.DisplayLines = slices.Clone(input.DisplayLines)
	input.Matched = slices.Clone(input.Matched)
	spec.OwnedInputs = input
	spec.Dependencies = slices.Clone(spec.Dependencies)
	return spec
}

// Carry the already described native result through the synchronous catalog
// visitor. This one-slot handoff is discarded on return (including errors),
// never retained as a request/spec cache, and never contains rendered bytes.
func (c *selectedComparisonCapture) withDescription(spec SurfaceSpec, visit func() error) error {
	owned := cloneComparisonSpec(spec)
	c.mu.Lock()
	if c.closed || c.failure != nil {
		c.mu.Unlock()
		return fmt.Errorf("selected comparison capture is unavailable")
	}
	c.pending = &owned
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		if c.pending == &owned {
			c.pending = nil
		}
		c.mu.Unlock()
	}()
	return visit()
}

func (c *selectedComparisonCapture) takeDescription(request SurfaceRequest) (SurfaceSpec, bool) {
	canonical, err := request.canonical()
	if err != nil {
		return SurfaceSpec{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.failure != nil || c.pending == nil || c.pending.canonicalRequest != string(canonical) {
		return SurfaceSpec{}, false
	}
	spec := cloneComparisonSpec(*c.pending)
	c.pending = nil
	return spec, true
}

// Test observation is at the actual native acquisition calls, not rendering or
// inferred cache activity. Observers used concurrently must synchronize counts.
type comparisonAcquisitionKey struct{}
type comparisonAcquisition struct{ kind, root, base, head string }

func noteComparisonAcquisition(ctx context.Context, kind, root, base, head string) {
	if observe, ok := ctx.Value(comparisonAcquisitionKey{}).(func(comparisonAcquisition)); ok {
		observe(comparisonAcquisition{kind, root, base, head})
	}
}

func comparisonReadCatalog(ctx context.Context, root, repository, base, head string, options gitdiff.ReadOptions) (gitdiff.Catalog, error) {
	noteComparisonAcquisition(ctx, "catalog", root, base, head)
	return gitdiff.ReadCatalogWithOptions(ctx, root, repository, base, head, options)
}

func comparisonReadIdentity(ctx context.Context, root, base, head string) (string, error) {
	noteComparisonAcquisition(ctx, "identity", root, base, head)
	return gitdiff.ComparisonIdentity(ctx, root, base, head)
}
