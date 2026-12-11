package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/requirements"

	"github.com/twentyideas/changesaga/internal/prepdiag"
)

// selectedNativeCatalog borrows the existing native owners only for a selected
// callback. The registry holds described inputs, never a complete manifest or a
// queue of ready bodies. Export alone binds transport routes and closes a site.
type selectedNativeCatalog struct {
	capture                  *staticCapture
	declarationOwner         *staticExportShellOwner
	initialized              bool
	assetExpectations        map[string][]CapturedAsset
	inspectorPins            map[string]bool
	families                 []StaticNativeFamily
	pages                    []ReadSurfaceCatalog
	inspectors               *TechnicalInspectorDataset
	inspectorProducer        SurfaceProducer
	visitPrivateSurface      func(context.Context, SurfaceSpec, SurfaceProducer) error
	assets                   *AssetInventory
	priorityAssets           map[string]bool
	acquireRequest           func(context.Context, SurfaceRequest) error
	acquireAssetExpectations func(context.Context) error
	selectSurface            func(context.Context, CapturedViewContext, CatalogSurface) error
	observeAbsence           func(context.Context, SurfaceSpec) error
	stages                   []func(context.Context, func(SurfaceRequest, SurfaceProducer) error) error
	navigationRoots          []SurfaceRequest
	earlyStages              []func(context.Context, func(SurfaceRequest, SurfaceProducer) error) error
}

var _ SurfaceProducer = (*selectedNativeCatalog)(nil)
var _ ReadSurfaceCatalog = (*selectedNativeCatalog)(nil)

// withSelectedNativeCatalog is a lifetime-scoped native producer/catalog
// factory. A return-only factory would release native comparison readers before
// lazy description; the continuation keeps them paired with the selected tree.
func withSelectedNativeCatalog(ctx context.Context, selected SelectedSnapshot, facts StaticCaptureFacts, visit func(context.Context, SurfaceProducer, ReadSurfaceCatalog) error) error {
	_, err := captureSelectedNative(ctx, selected, facts, func(ctx context.Context, n *selectedNativeCatalog) error { return visit(ctx, n, n) })
	return err
}
func (n *selectedNativeCatalog) DescribeSurface(ctx context.Context, view CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	return n.capture.registry.DescribeSurface(ctx, view, request)
}
func (n *selectedNativeCatalog) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	return n.capture.registry.RenderSurface(ctx, spec)
}
func (n *selectedNativeCatalog) DiscoverReadDependencies(ctx context.Context, spec SurfaceSpec, body []byte) ([]SurfaceRequest, error) {
	return n.capture.registry.DiscoverReadDependencies(ctx, spec, body)
}

// EnumerateReadSurfaces describes one unit, yields it immediately, then visits independently
// discoverable reads. One failure is retained while other units keep progressing.
// The seen set contains identities only, not bodies or speculative jobs.
func (n *selectedNativeCatalog) EnumerateReadSurfaces(ctx context.Context, _ CapturedViewContext, yield func(CatalogSurface) error) error {
	prepdiag.Count(ctx, "catalog_traversal", 1)
	c := n.capture
	var stopped error
	var failures []error
	failureCount := 0
	recordFailure := func(err error) {
		if err != nil {
			failureCount++
			if len(failures) < 8 {
				failures = append(failures, err)
			}
		}
	}
	seen := map[string]bool{}
	if !n.initialized {
		for _, f := range n.families {
			if err := f.Validate(); err != nil {
				return err
			}
			for _, kind := range f.Kinds {
				if _, ok := c.owners[kind]; ok {
					return fmt.Errorf("duplicate native owner %s", kind)
				}
				c.owners[kind] = f
			}
		}
		n.assetExpectations = map[string][]CapturedAsset{}
		var capturedAssets []CapturedAsset
		if n.assets != nil {
			capturedAssets = n.assets.Assets
		}
		for _, asset := range capturedAssets {
			key, err := asset.Request.canonical()
			if err != nil {
				return err
			}
			n.assetExpectations[string(key)] = append(n.assetExpectations[string(key)], asset)
		}
		n.inspectorPins = map[string]bool{}
		var inspectorRows []inspectorCapturedSurface
		if n.inspectors != nil {
			inspectorRows = n.inspectors.surfaces
		}
		for _, row := range inspectorRows {
			if row.request.Kind == SurfacePinnedCode {
				key, err := row.request.canonical()
				if err != nil {
					return err
				}
				n.inspectorPins[string(key)] = true
			}
		}
		n.initialized = true
	}

	var inspector SurfaceProducer
	if n.inspectors != nil {
		inspector = n.inspectorProducer
		if inspector == nil {
			inspector = n.inspectors.Producer()
		}
	}
	if inspector != nil {
		c.owners[SurfaceTechnicalInspector] = StaticNativeFamily{Producer: inspector, Kinds: []SurfaceKind{SurfaceTechnicalInspector}}
	}
	assetProducer := AssetSurfaceProducer{Inventory: n.assets}
	if n.assets != nil {
		c.owners[SurfaceAsset] = StaticNativeFamily{Producer: assetProducer, Kinds: []SurfaceKind{SurfaceAsset, SurfaceVisual}}
		c.owners[SurfaceVisual] = c.owners[SurfaceAsset]
	}
	// Early roots must yield independently before recursive reads of a prior
	// root can acquire prose/history. Retain owned request identities only for
	// this enumeration; strict export's nil earlyStages keeps its original walk.
	deferEarlyReads := len(n.earlyStages) > 0
	var earlyReads []SurfaceRequest
	var earlyReadKeys map[string]bool
	if deferEarlyReads {
		earlyReadKeys = map[string]bool{}
		defer func() { n.priorityAssets = nil }()
	}
	var visit func(SurfaceRequest, SurfaceProducer) error
	visit = func(request SurfaceRequest, producer SurfaceProducer) error {
		if sharedNativePrimaryPage(request) {
			for _, shell := range PageShellRepresentations(request, PageStaticReadOnly) {
				if err := visit(shell, nil); err != nil {
					return err
				}
			}
			return ctx.Err()
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if r := reconcileFrom(ctx); r != nil {
			if err := r.boundary(); err != nil {
				return err
			}
		}
		key, err := request.canonical()
		if err != nil {
			recordFailure(err)
			return nil
		}
		preDueCtx := ctx
		ctx, visitEnd := prepdiag.Span(ctx, "visit_pre_due", string(key))
		defer visitEnd()
		prepdiag.Count(ctx, "visited", 1)
		alreadySeen := seen[string(key)]
		if alreadySeen && producer == nil {
			return nil
		}
		if !alreadySeen && len(seen) >= 100000 {
			return fmt.Errorf("native selected catalog exceeds finite bound")
		}
		seen[string(key)] = true
		if !alreadySeen && n.selectSurface != nil {
			// Admission is typed selection only. Even an owner that cannot yet
			// Describe must retain its original request/link for later repair.
			recordFailure(n.selectSurface(ctx, c.selected.View, CatalogSurface{Request: request, Use: ReadSurfaceUtility}))
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		if n.acquireRequest != nil {
			acquireCtx, acquireEnd := prepdiag.Span(ctx, "native_acquisition", string(key))
			acquireErr := n.acquireRequest(acquireCtx, request)
			acquireEnd()
			if err := acquireErr; err != nil {
				if r := reconcileFrom(ctx); r != nil {
					r.captureFailed(string(key), err)
				}
				recordFailure(err)
				return ctx.Err()
			}
		}
		if err := n.registerExpectedInputs(ctx, request, string(key)); err != nil {
			if r := reconcileFrom(ctx); r != nil {
				r.captureFailed(string(key), err)
			}
			recordFailure(fmt.Errorf("native expected %s: %w", key, err))
			return ctx.Err()
		}
		if request.Kind == SurfaceAsset || request.Kind == SurfaceVisual {
			if owned, ok := c.registry.specs[string(key)]; ok {
				producer = owned.producer
			}
		}
		if producer == nil && request.Kind == SurfacePageShell {
			args, ok := request.CanonicalArgs.(PageShellArgs)
			if !ok {
				recordFailure(fmt.Errorf("invalid native page shell selector"))
				return ctx.Err()
			}
			producer = c.pages[args.Page.Kind]
		}
		if producer == nil {
			if old, ok := c.registry.specs[string(key)]; ok {
				producer = old.producer
			} else if page, ok := c.pages[request.Kind]; ok {
				producer = staticCorePageProducer{page}
			} else {
				producer = c.owners[request.Kind].Producer
			}
		}
		// /decks owns a predescribed selected spec. Read it through the registry
		// while retaining staticNativeProducer as its render/discovery owner.
		describer := producer
		if request.Kind == surfaceStaticNative && request.LogicalPath == "/decks" {
			describer = c.registry
		}
		visitCtx := ctx
		ctx, describeEnd := prepdiag.Span(ctx, "describe_peer_register", string(key))
		defer describeEnd()
		spec, err := describeStaticNative(ctx, c.selected.View, describer, request)
		if err == nil {
			spec, err = c.withPeerReads(ctx, spec)
		}
		if err == nil && c.nativeAbsence(spec) {
			if n.observeAbsence != nil {
				recordFailure(n.observeAbsence(ctx, spec))
			}
			return ctx.Err()
		}
		if err == nil {
			err = c.registerVisuals(ctx, spec)
		}
		if err == nil {
			err = c.registry.Register(spec, producer)
			if err == nil {
				spec, err = c.registry.DescribeSurface(ctx, c.selected.View, request)
			}
		}
		describeEnd()
		ctx = visitCtx
		visitEnd()
		ctx = preDueCtx
		var reads []SurfaceRequest
		if err == nil && !alreadySeen {
			if stopped = yield(CatalogSurface{Request: request, Use: ReadSurfaceUtility}); stopped != nil {
				return stopped
			}
		}
		// Native discovery is audited to consume owned DTOs, including continuation
		// windows, and never parse HTML. The normal preparer also rechecks it with
		// verified bytes on both hits and misses before completing the body.
		if err == nil {
			discoveryCtx, discoveryEnd := prepdiag.Span(ctx, "discovery", string(key))
			reads, err = n.DiscoverReadDependencies(discoveryCtx, spec, nil)
			discoveryEnd()
		}
		if err != nil {
			if r := reconcileFrom(ctx); r != nil {
				r.captureFailed(string(key), err)
			}
			recordFailure(fmt.Errorf("native selected %s: %w", key, err))
		}
		// A failed body does not turn unrelated lazy reads into failed objects.
		// Its owned explicit reads can still be useful independently.
		reads = append(append([]SurfaceRequest{}, spec.Dependencies...), reads...)
		for _, read := range reads {
			if deferEarlyReads {
				canonical, err := read.canonical()
				if err != nil {
					recordFailure(err)
					continue
				}
				id := string(canonical)
				if seen[id] || earlyReadKeys[id] {
					continue
				}
				if len(earlyReadKeys) >= 100000 {
					return fmt.Errorf("native selected early reads exceed finite bound")
				}
				earlyReadKeys[id] = true
				earlyReads = append(earlyReads, read)
				continue
			}
			if err := visit(read, nil); err != nil {
				return err
			}
		}
		return ctx.Err()
	}
	enumerate := func(catalog ReadSurfaceCatalog, producer SurfaceProducer) error {
		return catalog.EnumerateReadSurfaces(ctx, c.selected.View, func(s CatalogSurface) error {
			if s.Use != ReadSurfaceUtility {
				return nil
			}
			// ReviewPage is enumerated by the page owner below. Historical asset
			// check requests are supplied by the native inventory, not a pin producer.
			if s.Request.Kind == SurfaceReviewPage || s.Request.Kind == SurfaceAsset && producer != nil {
				if _, ok := producer.(AssetSurfaceProducer); !ok {
					return nil
				}
			}
			return visit(s.Request, producer)
		})
	}
	// Runtime infrastructure and HOME precede recursive lazy reads. A prose
	// fragment's history can require substantial old-tree work; it must not hold
	// the independent native shell/resources behind an unrelated panel. Strict
	// export has no early stages and keeps its original complete capture path.
	for _, stage := range n.earlyStages {
		if err := ctx.Err(); err != nil {
			return err
		}
		if r := reconcileFrom(ctx); r != nil {
			if err := r.boundary(); err != nil {
				return err
			}
		}
		if err := stage(ctx, visit); err != nil {
			if stopped != nil {
				return stopped
			}
			if errors.Is(err, errSharedReconcileYield) {
				return err
			}
			recordFailure(err)
		}
	}
	// Flush through the same visit/seen closure after every early root. Normal
	// mandatory checks/preparation/publication remain in the yield callback;
	// this changes only independently discovered catalog traversal order.
	deferEarlyReads = false
	// Freeze the parent callbacks' required-closure identities after all early
	// roots. This orders existing reads only; every owner gate remains in visit.
	if len(n.priorityAssets) > 100000 {
		return fmt.Errorf("native selected priority assets exceed finite bound")
	}
	priorityAssets := make(map[string]bool, len(n.priorityAssets))
	for key, priority := range n.priorityAssets {
		if priority {
			priorityAssets[key] = true
		}
	}
	// Required resources still come first. Visible annotation reads must not
	// wait for every deferred slide rendition or recursive history owner.
	navigationReads := 0
	for pass := 0; pass < 4; pass++ {
		// Native shell infrastructure is already prepared. A bounded share of
		// ordinary attempts admits feature/story/criterion shells before unrelated
		// renditions or recursive prose/history. Their lazy reads remain deferred.
		if pass == 0 && len(n.navigationRoots) > 0 {
			previousReads := earlyReads
			earlyReads = nil
			earlyReadKeys = map[string]bool{}
			deferEarlyReads = true
			reconcile := reconcileFrom(ctx)
			navigationStart := 0
			if reconcile != nil {
				navigationStart = reconcile.attemptCount()
			}
			for _, request := range n.navigationRoots {
				if reconcile != nil && reconcile.attemptCount()-navigationStart >= 8 {
					break
				}
				if err := visit(request, nil); err != nil {
					return err
				}
			}
			deferEarlyReads = false
			navigationReads = len(earlyReads)
			earlyReads = append(earlyReads, previousReads...)
		}
		for index, read := range earlyReads {
			readPass := 3
			if read.Kind == SurfaceDeprecationRead {
				readPass = 1
			}
			if read.Kind == SurfaceAsset || read.Kind == SurfaceVisual {
				readPass = 2
				if logical, err := NativeStaticRequest(read); err == nil {
					if key, err := logical.Key(); err == nil && priorityAssets[key] {
						readPass = 0
					}
				}
			}
			if navigationReads > 0 && index < navigationReads {
				readPass = 2
			}
			if readPass != pass {
				continue
			}
			if err := visit(read, nil); err != nil {
				return err
			}
		}
	}
	n.priorityAssets = nil
	earlyReads = nil
	earlyReadKeys = nil

	for _, f := range n.families {
		if narrative, ok := f.Producer.(NarrativeSurfaceProducer); ok {
			f.Catalog = narrative
		}
		if f.Catalog != nil {
			if err := enumerate(f.Catalog, f.Producer); err != nil {
				if stopped != nil {
					return stopped
				}
				recordFailure(err)
			}
		}
	}
	for _, stage := range n.stages {
		if err := ctx.Err(); err != nil {
			return err
		}
		if r := reconcileFrom(ctx); r != nil {
			if err := r.boundary(); err != nil {
				return err
			}
		}
		if err := stage(ctx, visit); err != nil {
			if stopped != nil {
				return stopped
			}
			if errors.Is(err, errSharedReconcileYield) {
				return err
			}
			recordFailure(err)
		}
	}
	if n.inspectors != nil {
		inspector = n.inspectorProducer
		if inspector == nil {
			inspector = n.inspectors.Producer()
		}
		if err := enumerate(n.inspectors, inspector); err != nil {
			if stopped != nil {
				return stopped
			}
			recordFailure(err)
		}
	}
	if n.assets != nil {
		assetProducer = AssetSurfaceProducer{Inventory: n.assets}
		if err := enumerate(assetProducer, assetProducer); err != nil {
			if stopped != nil {
				return stopped
			}
			recordFailure(err)
		}
	}
	for _, catalog := range n.pages {
		err := catalog.EnumerateReadSurfaces(ctx, c.selected.View, func(s CatalogSurface) error {
			if s.Use != ReadSurfaceUtility {
				return nil
			}
			return visit(s.Request, nil)
		})
		if err != nil {
			if stopped != nil {
				return stopped
			}
			recordFailure(err)
		}
	}
	if failureCount > len(failures) {
		failures = append(failures, fmt.Errorf("%d additional native surfaces incomplete", failureCount-len(failures)))
	}
	return errors.Join(append(failures, ctx.Err())...)
}

// Delivery may reuse completed native bytes in a fresh catalog, but must first
// acquire every competing owner for non-reserved or unknown resource keys. This
// hook is the same finite native inventory acquisition used by ordinary visits.
func (n *selectedNativeCatalog) acquireDeliveryAssetInputs(ctx context.Context, needed map[string]bool) error {
	ctx, diagEnd := prepdiag.Span(ctx, "delivery_owner_gate", "")
	defer diagEnd()
	if err := ctx.Err(); err != nil {
		return err
	}
	if n.acquireAssetExpectations == nil {
		// Strict/synthetic catalogs can only use their existing registry below.
		return nil
	}
	reserved := map[string]bool{}
	if n.assets != nil {
		for _, asset := range n.assets.Assets {
			if !sharedNativeInfrastructureRequest(asset.Request) || asset.Inputs.Class != AssetNative || asset.Inputs.Provenance != sharedNativeInfrastructureProvenance(asset.Request) {
				continue
			}
			logical, err := NativeStaticRequest(asset.Request)
			if err != nil {
				return err
			}
			key, err := logical.Key()
			if err != nil {
				return err
			}
			reserved[key] = true
		}
	}
	for key := range needed {
		if !reserved[key] {
			return n.acquireAssetExpectations(ctx)
		}
	}
	return ctx.Err()
}

// Re-admission uses current captured expectations, never an old spec or a
// singleton inventory owner. It performs no visit, render or persistence.
func (n *selectedNativeCatalog) describeDeliveryAsset(ctx context.Context, request SurfaceRequest) (SurfaceSpec, error) {
	if request.Kind != SurfaceAsset && request.Kind != SurfaceVisual {
		return SurfaceSpec{}, fmt.Errorf("delivery requires an existing native asset request")
	}
	key, err := request.canonical()
	if err != nil {
		return SurfaceSpec{}, err
	}
	if n.acquireRequest != nil {
		if err := n.acquireRequest(ctx, request); err != nil {
			return SurfaceSpec{}, err
		}
	}
	if n.acquireAssetExpectations != nil && len(n.assetExpectations[string(key)]) == 0 {
		return SurfaceSpec{}, ErrSurfaceNotCompleted
	}
	if err := n.registerExpectedInputs(ctx, request, string(key)); err != nil {
		return SurfaceSpec{}, err
	}
	if _, ok := n.capture.registry.specs[string(key)]; !ok {
		return SurfaceSpec{}, ErrSurfaceNotCompleted
	}
	return n.DescribeSurface(ctx, n.capture.selected.View, request)
}

// Validate all known native expectations for this selector before its first
// publication. This is the same registry collision check export uses; a generic
// first-match asset/pin owner must not hide a competing captured expectation.
func (n *selectedNativeCatalog) registerExpectedInputs(ctx context.Context, request SurfaceRequest, key string) error {
	ctx, diagEnd := prepdiag.Span(ctx, "expected_inputs", key)
	defer diagEnd()
	c := n.capture
	register := func(producer SurfaceProducer) error {
		spec, err := describeStaticNative(ctx, c.selected.View, producer, request)
		if err != nil {
			return err
		}
		spec, err = c.withPeerReads(ctx, spec)
		if err != nil {
			return err
		}
		if err = c.registerVisuals(ctx, spec); err != nil {
			return err
		}
		return c.registry.Register(spec, producer)
	}
	if request.Kind == SurfacePinnedCode {
		if err := register(c.owners[SurfacePinnedCode].Producer); err != nil {
			return err
		}
		if n.inspectorPins[key] {
			producer := n.inspectorProducer
			if producer == nil {
				producer = n.inspectors.Producer()
			}
			if err := register(producer); err != nil {
				return err
			}
		}
	}
	for _, asset := range n.assetExpectations[key] {
		if asset.Inputs.InventoryVisual != nil {
			if err := c.captureNativeVisualAsset(ctx, asset); err != nil {
				return err
			}
		} else if err := register(AssetSurfaceProducer{Inventory: &AssetInventory{Assets: []CapturedAsset{asset}}}); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// This receipt covers owned native observation facts not implied by selected
// commits. It does not enter any native body's input fingerprint. Diagnostic
// elapsed time and borrowed resolver/tree paths are deliberately absent.
func selectedNativeFactsReceipt(selected SelectedSnapshot, facts StaticCaptureFacts) (string, error) {
	var related map[string][]relatedReviewView
	if facts.RelatedReviews != nil {
		related = facts.RelatedReviews.byRecord
	}
	var newnessBase map[string]map[string]bool
	if facts.Newness != nil {
		newnessBase = facts.Newness.base
	}
	data, err := json.Marshal(struct {
		Ranges      []CapturedRange
		Landing     ReviewLandingMetadata
		Checkpoints map[string]*checkpointReviewView
		Plans       []PlanComparisonMetadata
		Related     map[string][]relatedReviewView
		Newness     *technicalNewness
		NewnessBase map[string]map[string]bool
	}{selected.View.ReviewRanges, facts.Landing, facts.Checkpoints, facts.PlanComparisons, related, facts.Newness, newnessBase})
	if err != nil {
		return "", err
	}
	return "facts:v1:" + string(fragmentcache.DigestOutput(data)), nil
}

// RefsDigest is an inexpensive conservative invalidation signal, not a body
// input or receipt. A fresh isolated session checks actual native facts when
// refs move. Advancing an unconsumed ref may invalidate this check but does not
// invent another view identity or prevent an exact older unit from completing.
func selectedNativeObservation(ctx context.Context, selected SelectedSnapshot) (string, error) {
	fresh, end := gitexec.BeginDetached(ctx)
	defer end()
	sagaRefs, ok := gitexec.RefsDigest(fresh, selected.View.OriginalSagaRepository)
	if !ok {
		return "", fmt.Errorf("selected Saga observation unavailable")
	}
	sourceRefs, ok := gitexec.RefsDigest(fresh, selected.View.OriginalSourceRepository)
	if !ok {
		return "", fmt.Errorf("selected source observation unavailable")
	}
	return sagaRefs + "\x00" + sourceRefs, fresh.Err()
}

func bindSelectedNativeFacts(selected *SelectedSnapshot, facts *StaticCaptureFacts) error {
	receipt, err := selectedNativeFactsReceipt(*selected, *facts)
	if err != nil {
		return err
	}
	selected.View.Snapshot.FactsReceipt = receipt
	facts.View = selected.View
	return nil
}

// Private checks that are embedded in a completed body still gate hits. The
// owning native asset/preparer supplies the same checks used during rendering;
// independently discoverable lazy reads remain separate publication units.
func selectedNativeChecks(ctx context.Context, spec SurfaceSpec) error {
	var visuals []requirements.InventoryVisualInputs
	switch input := spec.OwnedInputs.(type) {
	case PinnedCodeSurfaceInputs:
		visuals = input.InventoryVisuals
	case technicalInspectorInputs:
		visuals = input.Code.InventoryVisuals
	case HistorySurfaceInputs:
		visuals = input.Visuals
	case CoverageSurfaceInputs:
		if input.Comparison != nil {
			visuals = input.Comparison.Visuals
		}
	case staticNativeInputs:
		if deck, ok := input.DeckContent.(FragmentWrapperDeckContent); ok {
			for _, fragment := range deck.fragments {
				for _, asset := range fragment.Assets {
					if asset.Inputs.InventoryVisual != nil {
						visuals = append(visuals, *asset.Inputs.InventoryVisual)
					}
				}
			}
		}
	case fragmentWrapperInputs:
		for _, asset := range input.Assets {
			if asset.Inputs.InventoryVisual != nil {
				visuals = append(visuals, *asset.Inputs.InventoryVisual)
			}
		}
	}
	return preparePinnedInventoryVisuals(ctx, visuals)
}

// Avoid treating a raw observation digest as a portable namespace or body key.
func localSharedWatchNamespace(value string) (fragmentcache.Namespace, error) {
	absolute, err := filepath.Abs(value)
	if err != nil {
		return fragmentcache.Namespace{}, err
	}
	canonical, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return fragmentcache.Namespace{}, err
	}
	return fragmentcache.Namespace{Kind: fragmentcache.LocalNamespace, ID: strings.TrimPrefix(string(fragmentcache.DigestOutput([]byte(canonical))), "sha256:")}, nil
}

// Public primary selections always use their normal shell producer, including
// its Core representation. The original page-family Core is an implementation
// input and must not compete for the shell's public Core route.
func sharedNativePrimaryPage(request SurfaceRequest) bool {
	switch request.Kind {
	case SurfaceDirectoryPage, SurfaceProductPage, SurfaceTechnicalPage, SurfacePlanPage, SurfaceReviewPage:
		return true
	}
	return false
}
