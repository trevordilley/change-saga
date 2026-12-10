package server

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"reflect"

	"github.com/twentyideas/changesaga/internal/changeview"
	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// StaticCaptureFacts is supplied by the original native caller, bound to the
// same exact selection. In particular, landing/checkpoint facts are not inferred
// from selected OIDs, and related review intersections must be complete.
// The later command owns obtaining these facts from the normal native owner.
type StaticCaptureFacts struct {
	DeckContent     func(context.Context, CapturedViewContext, *saga.Saga) (StaticDeckContent, error)
	View            CapturedViewContext
	Landing         ReviewLandingMetadata
	Checkpoints     map[string]*checkpointReviewView
	RelatedReviews  *relatedReviewIndex
	Newness         *technicalNewness
	PlanComparisons []PlanComparisonMetadata
	Shell           func(context.Context, CapturedViewContext, SurfaceRequest) (PageShellData, error)
	// These resolve reportable needs through accepted owning native adapters.
	FragmentReads    func(context.Context, CapturedViewContext, []ProductFragmentWrapperNeed) ([]SurfaceRequest, error)
	DeprecationReads func(context.Context, CapturedViewContext, []ReviewDeprecationRead) ([]SurfaceRequest, error)
	Families         []StaticNativeFamily
}

// StaticNativeFamily describes an accepted producer, catalog and URL adapter.
// No speculative SurfaceKind, body-byte provider or HTML crawl is accepted.
type StaticNativeFamily struct {
	Producer SurfaceProducer
	Catalog  ReadSurfaceCatalog
	Kinds    []SurfaceKind
	Request  func(SurfaceRequest) (StaticRequest, error)
}

type staticCapture struct {
	document            *saga.Saga
	deprecationInputs   *DeprecationReadDataset
	deprecationCaptured map[string]bool

	lazy     bool
	registry *StaticRouteRegistry
	selected SelectedSnapshot
	owners   map[SurfaceKind]StaticNativeFamily
	pages    map[SurfaceKind]PageShellProducer
}

func (c *staticCapture) register(ctx context.Context, request SurfaceRequest) error {
	if c.lazy {
		return ctx.Err()
	}
	if _, e := request.canonical(); e != nil {
		return e
	}
	var family StaticNativeFamily
	if request.Kind == SurfacePageShell {
		args, ok := request.CanonicalArgs.(PageShellArgs)
		if !ok {
			return fmt.Errorf("invalid shell request")
		}
		producer, ok := c.pages[args.Page.Kind]
		if !ok {
			return fmt.Errorf("missing native page owner %s", args.Page.Kind)
		}
		family = StaticNativeFamily{Producer: producer, Kinds: []SurfaceKind{SurfacePageShell}, Request: NativeStaticRequest}
	} else if shell, ok := c.pages[request.Kind]; ok {
		family = StaticNativeFamily{Producer: staticCorePageProducer{shell}, Kinds: []SurfaceKind{request.Kind}}
	} else {
		var ok bool
		family, ok = c.owners[request.Kind]
		if !ok {
			return fmt.Errorf("missing accepted owning producer for %s", request.Kind)
		}
	}
	if family.Producer == nil {
		return fmt.Errorf("missing owning native producer")
	}
	if e := family.Validate(); e != nil {
		return e
	}
	if !staticKindIn(request.Kind, family.Kinds) {
		return fmt.Errorf("native family does not own kind %s", request.Kind)
	}
	spec, e := describeStaticNative(ctx, c.selected.View, family.Producer, request)
	if e != nil {
		return e
	}
	spec, e = c.withPeerReads(ctx, spec)
	if e != nil {
		return e
	}
	if c.nativeAbsence(spec) {
		return nil
	}
	if e = c.registry.Register(spec, family.Producer); e != nil {
		return e
	}
	if e = c.registerVisuals(ctx, spec); e != nil {
		return e
	}
	if _, internal := c.pages[request.Kind]; internal {
		return nil
	}
	if a, ok := request.CanonicalArgs.(PinnedCodeArgs); ok && request.LogicalPath == "/api/documentation" && a.Interaction == "" {
		return nil
	}
	adapter := family.Request
	if adapter == nil {
		adapter = NativeStaticRequest
	}
	logical, e := adapter(request)
	if e != nil {
		return e
	}
	// Deferred checks have logical cache identities but no native live URL.
	if input, ok := spec.OwnedInputs.(AssetSurfaceInputs); ok && input.ResourceURL == "" {
		return nil
	}
	if e = c.registry.BindWithAdapter(logical, request, adapter); e != nil {
		return e
	}
	return nil
}
func settleStaticSpec(ctx context.Context, spec SurfaceSpec) (SurfaceSpec, error) {
	var readiness SurfaceReadiness
	switch input := spec.OwnedInputs.(type) {
	case CoverageSurfaceInputs:
		if input.Pending {
			readiness = input.readiness
		}
	case HistorySurfaceInputs:
		if input.Pending {
			readiness = input.readiness
		}
	}
	if input, ok := spec.OwnedInputs.(CoverageSurfaceInputs); ok && input.Pending && readiness == nil {
		return SurfaceSpec{}, ErrSurfaceNotCompleted
	}
	if input, ok := spec.OwnedInputs.(HistorySurfaceInputs); ok && input.Pending && readiness == nil {
		return SurfaceSpec{}, ErrSurfaceNotCompleted
	}
	if readiness != nil {
		stable, e := readiness.AwaitSurface(ctx)
		if e != nil {
			return SurfaceSpec{}, e
		}
		if input, ok := stable.OwnedInputs.(CoverageSurfaceInputs); ok && input.Pending {
			return SurfaceSpec{}, ErrSurfaceNotCompleted
		}
		if input, ok := stable.OwnedInputs.(HistorySurfaceInputs); ok && input.Pending {
			return SurfaceSpec{}, ErrSurfaceNotCompleted
		}
		return stable, ctx.Err()
	}
	return spec, ctx.Err()
}
func (c *staticCapture) registerVisuals(ctx context.Context, spec SurfaceSpec) error {
	var visuals []requirements.InventoryVisualInputs
	switch input := spec.OwnedInputs.(type) {
	case HistorySurfaceInputs:
		visuals = input.Visuals
	case PinnedCodeSurfaceInputs:
		visuals = input.InventoryVisuals
	case CoverageSurfaceInputs:
		if input.Comparison != nil {
			visuals = input.Comparison.Visuals
		}
	}
	return c.addVisuals(ctx, visuals)
}
func (c *staticCapture) addVisuals(ctx context.Context, visuals []requirements.InventoryVisualInputs) error {
	for _, v := range visuals {
		visual := v
		regular, _ := diagram.Font()
		mono, _ := diagram.MonoFont()
		input := AssetSurfaceInputs{MediaType: visual.Visual.MediaType, Class: AssetActive, Provenance: AssetInventoryVisual, Source: AssetSourceIdentity{Digest: visual.Visual.Digest, Path: visual.Visual.Path}, InventoryVisual: &visual}
		if visual.Composition != nil {
			input.FontDigests = []string{coderef.DigestBytes(regular), coderef.DigestBytes(mono)}
		}
		asset := CapturedAsset{Request: InventoryVisualRequest(visual), Inputs: input}
		producer := AssetSurfaceProducer{Inventory: &AssetInventory{Assets: []CapturedAsset{asset}}}
		spec, e := producer.DescribeSurface(ctx, c.selected.View, asset.Request)
		if e != nil {
			return e
		}
		if c.nativeAbsence(spec) {
			return nil
		}
		if e = c.registry.Register(spec, producer); e != nil {
			return e
		}
	}
	return ctx.Err()
}

// CaptureStaticRoutes runs inside ReadSelectedSnapshot and closes every actual
// typed read before releasing either selected tree. It neither renders nor
// publishes. Completed owned inputs may later use the normal preparer/store.
func CaptureStaticRoutes(ctx context.Context, selected SelectedSnapshot, facts StaticCaptureFacts) (*CapturedStaticRoutes, error) {
	return captureSelectedNative(ctx, selected, facts, nil)
}

// A visitor consumes native families inside the selected comparison lifetime,
// before exporter-only route binding, transport variants and graph closure.
func captureSelectedNative(ctx context.Context, selected SelectedSnapshot, facts StaticCaptureFacts, visit func(context.Context, *selectedNativeCatalog) error) (*CapturedStaticRoutes, error) {
	if !reflect.DeepEqual(facts.View, selected.View) || facts.Shell == nil {
		return nil, fmt.Errorf("static assembly requires original native facts for the exact selected view")
	}

	if err := selected.ValidateSourceInputs(ctx); err != nil {
		return nil, err
	}
	doc, v, e := saga.LoadNarrative(selected.SagaRoot)
	if e != nil {
		return nil, e
	}
	if !v.Valid {
		return nil, fmt.Errorf("invalid selected static narrative")
	}
	landing := facts.Landing
	if len(doc.Reviews) > 0 {
		if e = landing.validate(selected, doc); e != nil {
			return nil, e
		}
	} else {
		// No landing decision is consumed by an empty native review index. Supply
		// only the exact identity receipt required by that family, with no states.
		landing = ReviewLandingMetadata{SagaCommit: selected.View.SagaGitSource.Commit, SourceCommit: selected.View.SourceCommit, ReviewRanges: append([]CapturedRange{}, selected.View.ReviewRanges...)}
	}
	rng := gitdiff.Range{Head: selected.View.SourceCommit}
	if selected.View.Snapshot.Comparison.Kind == fragmentcache.CommittedComparison {
		rng.Against = selected.View.Snapshot.Comparison.Base
		rng.Head = selected.View.Snapshot.Comparison.Head
	}
	tmpl, e := newPageTemplateFor(rng)
	if e != nil {
		return nil, e
	}
	ctx, comparisons, closeComparisons, e := NewSelectedComparisonCapture(ctx, selected, doc, tmpl)
	if e != nil {
		return nil, e
	}
	defer closeComparisons()
	var ownerFailures []error
	ownerFailure := func(family string, err error) error {
		if err == nil {
			return nil
		}
		failure := fmt.Errorf("capture native %s: %w", family, err)
		if visit == nil {
			return failure
		}
		ownerFailures = append(ownerFailures, failure)
		if r := reconcileFrom(ctx); r != nil {
			r.missingOwner(family)
		}
		return nil
	}
	directories, e := CaptureSelectedDirectories(ctx, selected, facts.Newness)
	if err := ownerFailure("directories", e); err != nil {
		return nil, err
	}
	technical, e := CaptureSelectedTechnicalPages(ctx, selected, facts.Newness)
	if err := ownerFailure("technical pages", e); err != nil {
		return nil, err
	}
	var product *ProductDataset
	if directories != nil {
		product, e = CaptureSelectedProductPages(ctx, selected, directories, facts.RelatedReviews)
	} else {
		e = fmt.Errorf("directory owner unavailable")
	}
	if err := ownerFailure("product pages", e); err != nil {
		return nil, err
	}
	if technical != nil && product != nil {
		if err := ownerFailure("prototype pages", captureStaticPrototypePages(ctx, selected, technical, product, facts.RelatedReviews)); err != nil {
			return nil, err
		}
	}
	plans, e := CaptureSelectedPlans(ctx, selected, facts.PlanComparisons...)
	if err := ownerFailure("plans", e); err != nil {
		return nil, err
	}
	coverage := NewSelectedCoverageSurfaceProducer(selected, doc, tmpl)
	// The accepted review owner requires full native evidence, unlike prose
	// metadata families. Read it only when actual saved reviews are consumed.
	reviewDocument := doc
	if len(doc.Reviews) > 0 {
		var validation saga.Validation
		reviewDocument, validation, e = saga.Load(selected.SagaRoot)
		if e != nil {
			if err := ownerFailure("review evidence", e); err != nil {
				return nil, err
			}
		}
		if !validation.Valid {
			if err := ownerFailure("review evidence", fmt.Errorf("invalid full native review evidence")); err != nil {
				return nil, err
			}
			reviewDocument = nil
		}
	}
	var reviews *ReviewDataset
	if reviewDocument != nil {
		reviews, e = CaptureSelectedReviewPages(ctx, selected, ReviewPageSources{Document: reviewDocument, Landing: landing, Coverage: coverage, Checkpoints: facts.Checkpoints})
	} else {
		e = fmt.Errorf("review evidence owner unavailable")
	}
	if err := ownerFailure("reviews", e); err != nil {
		return nil, err
	}
	inspectors, e := CaptureSelectedTechnicalInspectors(ctx, selected)
	if err := ownerFailure("inspectors", e); err != nil {
		return nil, err
	}
	assets, e := captureAssetInventory(ctx, selected, doc)
	if err := ownerFailure("assets", e); err != nil {
		return nil, err
	}
	wrappers, e := CaptureSelectedFragmentWrappers(ctx, selected, assets)
	if err := ownerFailure("fragment wrappers", e); err != nil {
		return nil, err
	}
	c := &staticCapture{document: doc, deprecationInputs: &DeprecationReadDataset{}, deprecationCaptured: map[string]bool{}, registry: NewStaticRouteRegistry(), selected: selected, owners: map[SurfaceKind]StaticNativeFamily{}, pages: map[SurfaceKind]PageShellProducer{}}
	c.lazy = visit != nil
	if facts.FragmentReads == nil {
		facts.FragmentReads = func(_ context.Context, _ CapturedViewContext, needs []ProductFragmentWrapperNeed) ([]SurfaceRequest, error) {
			if wrappers == nil {
				return nil, fmt.Errorf("native fragment wrapper owner unavailable")
			}
			return wrappers.RequestsForNeeds(needs)
		}
	}
	if facts.DeprecationReads == nil {
		facts.DeprecationReads = func(ctx context.Context, view CapturedViewContext, needs []ReviewDeprecationRead) ([]SurfaceRequest, error) {
			for _, need := range needs {
				if _, err := c.ensureDeprecation(ctx, DeprecationReadArgs{Target: need.Target, Reference: need.Reference, Children: need.Children, Compact: true}); err != nil {
					return nil, err
				}
			}
			return c.deprecationInputs.ReviewReadRequests(ctx, view, needs)
		}
	}
	if facts.DeckContent == nil {
		facts.DeckContent = func(ctx context.Context, _ CapturedViewContext, document *saga.Saga) (StaticDeckContent, error) {
			if wrappers == nil {
				return nil, fmt.Errorf("native fragment wrapper owner unavailable")
			}
			return wrappers.DeckContent(ctx, document)
		}
	}
	shells := func(ctx context.Context, view CapturedViewContext, request SurfaceRequest) (PageShellData, error) {
		return facts.Shell(ctx, view, request)
	}
	fragments := func(ctx context.Context, view CapturedViewContext, needs []ProductFragmentWrapperNeed) ([]SurfaceRequest, error) {
		if len(needs) == 0 {
			return nil, ctx.Err()
		}
		if facts.FragmentReads == nil {
			return nil, fmt.Errorf("required nonordinary fragment wrappers lack native adapter: %v", needs)
		}
		requests, err := facts.FragmentReads(ctx, view, needs)
		if err != nil {
			return nil, err
		}
		for _, need := range needs {
			found := false
			for _, request := range requests {
				logical, e := c.logical(request)
				if e != nil {
					return nil, e
				}
				if logical.Path == need.LogicalPath() && logical.Query.Get("target") == need.Target {
					found = true
				}
			}
			if !found {
				return nil, fmt.Errorf("native fragment wrapper need was not resolved: %s", need.Target)
			}
		}
		for _, request := range requests {
			if err = c.register(ctx, request); err != nil {
				return nil, err
			}
		}
		return requests, ctx.Err()
	}
	deprecations := func(ctx context.Context, view CapturedViewContext, needs []ReviewDeprecationRead) ([]SurfaceRequest, error) {
		if len(needs) == 0 {
			return nil, ctx.Err()
		}
		if facts.DeprecationReads == nil {
			return nil, fmt.Errorf("required deprecation reading panels lack native adapter: %v", needs)
		}
		requests, err := facts.DeprecationReads(ctx, view, needs)
		if err != nil {
			return nil, err
		}
		for _, need := range needs {
			found := false
			for _, request := range requests {
				logical, e := c.logical(request)
				if e != nil {
					return nil, e
				}
				if logical.Path == need.LogicalPath() && logical.Query.Get("compact") == "1" && logical.Query.Get("target") == need.Target && logical.Query.Get("ref") == need.Reference && (logical.Query.Get("children") == "1") == need.Children {
					found = true
				}
			}
			if !found {
				return nil, fmt.Errorf("native deprecation need was not resolved: %+v", need)
			}
		}
		for _, request := range requests {
			if err = c.register(ctx, request); err != nil {
				return nil, err
			}
		}
		return requests, ctx.Err()
	}
	if directories != nil {
		c.pages[SurfaceDirectoryPage] = directories.PageProducerWithReads(func(ctx context.Context, v CapturedViewContext, a DirectoryPageArgs) (PageShellData, error) {
			return shells(ctx, v, DirectoryPageRequest(a.Path, a.Group))
		}, func(_ context.Context, _ CapturedViewContext, _ DirectoryPageArgs, s DirectoryTechnicalInlineSelection) (PageShellContent, error) {
			if technical == nil {
				return nil, fmt.Errorf("native technical owner unavailable")
			}
			return technical.InlineContent(s)
		}, func(_ context.Context, _ CapturedViewContext, args DirectoryPageArgs) ([]SurfaceRequest, error) {
			reads := []SurfaceRequest{CoverageTotalsSurfaceRequest()}
			if args.Path != "/technical/erd" {
				return reads, nil
			}
			content, err := directories.Content(DirectoryPageRequest(args.Path, args.Group))
			if err != nil {
				return nil, err
			}
			selection, err := content.TechnicalInlineSelection()
			if err != nil {
				return nil, err
			}
			var selections []TechnicalPageArgs
			if selection.WhiteboardID != "" {
				selections = append(selections, TechnicalPageArgs{Kind: DirectoryWhiteboardDetail, ID: selection.WhiteboardID})
			}
			if selection.SingleTarget != "" {
				kind, id, ok := technicalTargetParts(selection.SingleTarget)
				if !ok {
					return nil, fmt.Errorf("invalid inline technical target")
				}
				selections = append(selections, TechnicalPageArgs{Kind: DirectoryTechnicalRecord, RecordKind: kind, ID: id})
			}
			for _, selection := range selections {
				if inspectors == nil {
					return nil, fmt.Errorf("native inspector owner unavailable")
				}
				requests, err := inspectors.ReadRequestsForPage(selection)
				if err != nil {
					return nil, err
				}
				reads = append(reads, requests...)
			}
			return reads, nil
		})

	}
	if technical != nil {
		c.pages[SurfaceTechnicalPage] = technical.PageProducerWithReads(func(ctx context.Context, v CapturedViewContext, a TechnicalPageArgs) (PageShellData, error) {
			return shells(ctx, v, TechnicalPageRequest(a))
		}, func(_ context.Context, _ CapturedViewContext, a TechnicalPageArgs) ([]SurfaceRequest, error) {
			if inspectors == nil {
				return nil, fmt.Errorf("native inspector owner unavailable")
			}
			return inspectors.ReadRequestsForPage(a)
		})

	}
	if product != nil {
		c.pages[SurfaceProductPage] = product.PageProducerWithFragmentReads(func(ctx context.Context, v CapturedViewContext, a ProductPageArgs) (PageShellData, error) {
			return shells(ctx, v, ProductPageRequest(a))
		}, func(ctx context.Context, v CapturedViewContext, _ ProductPageArgs, n []ProductFragmentWrapperNeed) ([]SurfaceRequest, error) {
			return fragments(ctx, v, n)
		})

	}
	if plans != nil {
		c.pages[SurfacePlanPage] = plans.PageProducerFor(func(ctx context.Context, v CapturedViewContext, a PlanPageArgs) (PageShellData, error) {
			return shells(ctx, v, PlanPageRequest(a))
		})

	}
	if reviews != nil {
		c.pages[SurfaceReviewPage] = reviews.PageProducerWithReads(func(ctx context.Context, v CapturedViewContext, a ReviewPageArgs) (PageShellData, error) {
			return shells(ctx, v, ReviewPageRequest(a))
		}, func(ctx context.Context, v CapturedViewContext, _ ReviewPageArgs, n []ReviewDeprecationRead) ([]SurfaceRequest, error) {
			return deprecations(ctx, v, n)
		})

	}

	sections := ProductSectionProducer{Dataset: product, CaptureReads: func(ctx context.Context, v CapturedViewContext, _ ProductSectionArgs, n []ProductFragmentWrapperNeed) ([]SurfaceRequest, error) {
		return fragments(ctx, v, n)
	}}
	history := NewSelectedHistorySurfaceProducer(selected, doc, tmpl, coverage)
	var wrapperProducer FragmentWrapperSurfaceProducer
	if wrappers != nil {
		wrapperProducer = wrappers.Producer()
		wrapperProducer.Template = tmpl
		wrapperProducer.CaptureReads = func(ctx context.Context, _ CapturedViewContext, args FragmentWrapperArgs) ([]SurfaceRequest, error) {
			request, err := c.ensureDeprecation(ctx, DeprecationReadArgs{Target: args.Target, Children: true, Compact: true})
			if err != nil {
				return nil, err
			}
			return []SurfaceRequest{request}, nil
		}

	}
	families := []StaticNativeFamily{
		{c.deprecationInputs, nil, []SurfaceKind{SurfaceDeprecationRead}, nil},
		{wrapperProducer, wrapperProducer, []SurfaceKind{SurfaceFragmentWrapper}, nil},
		{NarrativeSurfaceProducer{Document: doc, Template: tmpl}, nil, []SurfaceKind{SurfaceNarrative}, nil},
		{sections, sections, []SurfaceKind{SurfaceProductSection}, nil},
		{comparisons, comparisons, []SurfaceKind{SurfaceComparison}, nil},
		{PinnedCodeSurfaceProducer{Document: doc, Template: tmpl, SourceRoot: selected.SourceRoot, Range: rng}, PinnedCodeSurfaceProducer{Document: doc, Template: tmpl, SourceRoot: selected.SourceRoot, Range: rng}, []SurfaceKind{SurfacePinnedCode}, nil},
		{coverage, coverage, []SurfaceKind{SurfaceCoverage}, nil}, {history, history, []SurfaceKind{SurfaceHistory}, nil},
		{NewSelectedFeedbackSurfaceProducer(selected, doc), NewSelectedFeedbackSurfaceProducer(selected, doc), []SurfaceKind{SurfaceFeedback}, nil},
		{reviews.ReadProducerWithReads(func(ctx context.Context, v CapturedViewContext, _ SurfaceRequest, n []ReviewDeprecationRead) ([]SurfaceRequest, error) {
			return deprecations(ctx, v, n)
		}), reviews, []SurfaceKind{SurfaceReviewRead}, nil},
	}

	if visit != nil {
		filtered := families[:0]
		for _, family := range families {
			if (staticKindIn(SurfaceFragmentWrapper, family.Kinds) && wrappers == nil) || (staticKindIn(SurfaceProductSection, family.Kinds) && product == nil) || (staticKindIn(SurfaceReviewRead, family.Kinds) && reviews == nil) {
				continue
			}
			filtered = append(filtered, family)
		}
		families = filtered
		var pages []ReadSurfaceCatalog
		if directories != nil {
			pages = append(pages, directories)
		}
		if technical != nil {
			pages = append(pages, technical)
		}
		if product != nil {
			pages = append(pages, product)
		}
		if plans != nil {
			pages = append(pages, plans)
		}
		if reviews != nil {
			pages = append(pages, ReviewPageCatalog{Dataset: reviews})
		}
		for _, inventory := range []interface {
			AssetInventory() (*AssetInventory, error)
		}{technical, inspectors, wrappers} {
			if reflect.ValueOf(inventory).IsNil() {
				continue
			}
			extra, err := inventory.AssetInventory()
			if err != nil {
				ownerFailures = append(ownerFailures, fmt.Errorf("capture native inventory %T: %w", inventory, err))
				continue
			}
			if assets != nil {
				assets.Assets = append(assets.Assets, extra.Assets...)
			}
		}
		return nil, errors.Join(append(ownerFailures, visit(ctx, &selectedNativeCatalog{capture: c, families: append(families, facts.Families...),
			pages:      pages,
			inspectors: inspectors, assets: assets}))...)
	}
	// Inspector catalog includes pinned code panels. Register through its actual
	// owner directly, then retain the generic pin producer for other dependencies.
	addCatalog := func(catalog ReadSurfaceCatalog, producer SurfaceProducer, adapter func(SurfaceRequest) (StaticRequest, error), allowed ...SurfaceKind) error {
		return catalog.EnumerateReadSurfaces(ctx, selected.View, func(s CatalogSurface) error {
			if !staticKindIn(s.Request.Kind, allowed) {
				return fmt.Errorf("native catalog %T yielded unowned/unreviewed kind %s", catalog, s.Request.Kind)
			}
			if s.Use != ReadSurfaceUtility {
				return fmt.Errorf("required catalog contains unavailable read %s", s.Request.LogicalPath)
			}
			if s.Request.Kind == SurfaceReviewPage {
				return nil
			}
			if s.Request.Kind == SurfaceAsset {
				if _, assetOwner := producer.(AssetSurfaceProducer); !assetOwner {
					key, err := s.Request.canonical()
					if err != nil {
						return err
					}
					if _, ok := c.registry.specs[string(key)]; !ok {
						return fmt.Errorf("historical catalog check lacks owned input: %s", key)
					}
					return nil
				}
			}
			spec, e := describeStaticNative(ctx, selected.View, producer, s.Request)
			if e != nil {
				return e
			}
			spec, e = c.withPeerReads(ctx, spec)
			if e != nil {
				return e
			}

			if c.nativeAbsence(spec) {
				return nil
			}
			if e = c.registry.Register(spec, producer); e != nil {
				return e
			}
			if e = c.registerVisuals(ctx, spec); e != nil {
				return e
			}
			if input, ok := spec.OwnedInputs.(AssetSurfaceInputs); ok && input.ResourceURL == "" {
				return nil
			}
			if a, ok := s.Request.CanonicalArgs.(PinnedCodeArgs); ok && s.Request.LogicalPath == "/api/documentation" && a.Interaction == "" {
				return nil
			}
			if a, ok := s.Request.CanonicalArgs.(FeedbackArgs); ok && (a.Side != "" || a.Thread != "" || a.Line != 0 || a.End != 0) {
				return nil
			}
			if adapter == nil {
				adapter = NativeStaticRequest
			}
			logical, e := adapter(s.Request)
			if e != nil {
				return e
			}
			return c.registry.BindWithAdapter(logical, s.Request, adapter)
		})
	}
	var historical []requirements.InventoryVisualInputs
	_, e = changeview.HistoryTargetsWithChecks(ctx, selected.SagaRoot, doc, &historical, selected.View.SagaGitSource)
	if e != nil {
		return nil, fmt.Errorf("capture native history catalog: %w", e)
	}
	if e = c.addVisuals(ctx, historical); e != nil {
		return nil, e
	}
	for _, f := range append(families, facts.Families...) {
		if err := f.Validate(); err != nil {
			return nil, err
		}
		for _, kind := range f.Kinds {
			if _, ok := c.owners[kind]; ok {
				return nil, fmt.Errorf("duplicate native owner %s", kind)
			}
			c.owners[kind] = f
		}
		if f.Catalog != nil {
			allowed := append([]SurfaceKind{}, f.Kinds...)
			switch f.Producer.(type) {
			case *HistorySurfaceProducer, PinnedCodeSurfaceProducer:
				allowed = append(allowed, SurfaceAsset)
			case reviewReadProducer:
				allowed = append(allowed, SurfaceReviewPage)
			}
			if e = addCatalog(f.Catalog, f.Producer, f.Request, allowed...); e != nil {
				return nil, fmt.Errorf("capture native catalog %T: %w", f.Catalog, e)
			}
		}
	}
	inspectorProducer := inspectors.Producer()
	c.owners[SurfaceTechnicalInspector] = StaticNativeFamily{Producer: inspectorProducer, Kinds: []SurfaceKind{SurfaceTechnicalInspector}}
	if e = addCatalog(inspectors, inspectorProducer, nil, SurfaceTechnicalInspector, SurfacePinnedCode); e != nil {
		return nil, e
	}
	for _, inventory := range []interface {
		AssetInventory() (*AssetInventory, error)
	}{technical, inspectors, wrappers} {
		extra, err := inventory.AssetInventory()
		if err != nil {
			return nil, err
		}
		assets.Assets = append(assets.Assets, extra.Assets...)
		assets.ExternalLinks = append(assets.ExternalLinks, extra.ExternalLinks...)
	}
	// Register one asset at a time: AssetSurfaceProducer's first match must never
	// mask incompatible selected/historical expectations under one selector.
	for _, asset := range assets.Assets {

		if asset.Inputs.InventoryVisual != nil {
			if e = c.captureNativeVisualAsset(ctx, asset); e != nil {
				return nil, e
			}
			continue
		}
		producer := AssetSurfaceProducer{Inventory: &AssetInventory{Assets: []CapturedAsset{asset}}}
		if e = addCatalog(producer, producer, nil, SurfaceAsset, SurfaceVisual); e != nil {
			return nil, e
		}
	}
	c.owners[SurfaceAsset] = StaticNativeFamily{Producer: AssetSurfaceProducer{Inventory: assets}, Kinds: []SurfaceKind{SurfaceAsset, SurfaceVisual}}
	c.owners[SurfaceVisual] = c.owners[SurfaceAsset]
	for _, catalog := range []ReadSurfaceCatalog{directories, technical, product, plans, ReviewPageCatalog{Dataset: reviews}} {
		if e = (PageShellCatalog{Pages: catalog, Capability: PageStaticReadOnly}).EnumerateReadSurfaces(ctx, selected.View, func(s CatalogSurface) error { return c.register(ctx, s.Request) }); e != nil {
			return nil, e
		}
	}
	var deckContent StaticDeckContent
	if facts.DeckContent != nil {
		deckContent, e = facts.DeckContent(ctx, selected.View, doc)
		if e != nil {
			return nil, e
		}
	}
	index, e := CaptureStaticAnchorIndex(doc)
	if e != nil {
		return nil, e
	}
	if e = c.registry.SetAnchorIndex(index); e != nil {
		return nil, e
	}
	native, e := captureStaticNative(ctx, selected, doc, deckContent)
	if e != nil {
		return nil, e
	}
	for _, spec := range native {
		spec, e = c.withPeerReads(ctx, spec)
		if e != nil {
			return nil, e
		}
		if e = c.registry.Register(spec, staticNativeProducer{}); e != nil {
			return nil, e
		}
		logical, err := NativeStaticRequest(spec.SurfaceRequest)
		if err != nil {
			return nil, err
		}
		if e = c.registry.Bind(logical, spec.SurfaceRequest); e != nil {
			return nil, e
		}
	}
	var redirects []StaticRecordRedirect
	targets, err := changeview.HistoryTargetsWithChecks(ctx, selected.SagaRoot, doc, nil, selected.View.SagaGitSource)
	if err != nil {
		return nil, fmt.Errorf("capture native redirect history: %w", err)
	}
	reader := &app{root: selected.SagaRoot, sourceDir: selected.SourceRoot}
	for _, target := range targets {
		if href := reader.recordPage(ctx, doc, target); href != "" {
			redirects = append(redirects, staticNativeRedirect(recordLinkPrefix+url.PathEscape(target), href, false))
		}
	}
	for _, child := range doc.Section.Children {
		if child.Kind != "chapter" {
			continue
		}
		destination := "/#" + domID(child.Target)
		for _, feature := range doc.Features {
			if feature.Design != nil && containsSection(feature.Design, child) || feature.Report != nil && containsSection(feature.Report, child) {
				destination = featureHref(feature.ID) + "#" + domID(child.Target)
			}
		}
		redirects = append(redirects, staticNativeRedirect("/chapters/"+url.PathEscape(child.ID), destination, true))
	}
	for _, redirect := range redirects {
		if err := redirect.Validate(); err != nil {
			return nil, err
		}
	}
	if err := c.closeOwnedReads(ctx); err != nil {
		return nil, err
	}
	if err := selected.ValidateSourceInputs(ctx); err != nil {
		return nil, err
	}
	return &CapturedStaticRoutes{FontPackages: assets.FontPackages, Registry: c.registry, View: selected.View, ExternalLinks: assets.ExternalLinks, RecordRedirects: redirects}, nil
}

// Page selections referenced by other producers remain normal internal core
// units; public routes use PageShellCatalog's separately keyed representations.
type staticCorePageProducer struct{ shell PageShellProducer }

func (p staticCorePageProducer) DescribeSurface(ctx context.Context, v CapturedViewContext, r SurfaceRequest) (SurfaceSpec, error) {
	if r.Representation != RepresentationCore {
		return SurfaceSpec{}, fmt.Errorf("invalid internal page representation")
	}
	spec, e := p.shell.DescribeSurface(ctx, v, PageShellRequest(r, RepresentationCore, PageStaticReadOnly))
	if e != nil {
		return SurfaceSpec{}, e
	}
	return NewSurfaceSpec(r, spec.OwnedInputs, spec.Renderer, spec.Dependencies)
}
func (p staticCorePageProducer) RenderSurface(ctx context.Context, s SurfaceSpec) (SurfaceResponse, error) {
	s.SurfaceRequest = PageShellRequest(s.SurfaceRequest, RepresentationCore, PageStaticReadOnly)
	return p.shell.RenderSurface(ctx, s)
}
func (p staticCorePageProducer) DiscoverReadDependencies(ctx context.Context, s SurfaceSpec, b []byte) ([]SurfaceRequest, error) {
	return p.shell.DiscoverReadDependencies(ctx, s, b)
}

// Observing has no native change page. Preserve its finite 404 explicitly;
// accepted completion policy must never manufacture a descriptor for it.
func (c *staticCapture) nativeAbsence(spec SurfaceSpec) bool {
	input, ok := spec.OwnedInputs.(HistorySurfaceInputs)
	if !ok || spec.Kind != SurfaceHistory || spec.LogicalPath != "/api/change" || !input.Range.Observe() || c.selected.View.Snapshot.Comparison.Kind != fragmentcache.NoComparison {
		return false
	}
	request, err := NativeStaticRequest(spec.SurfaceRequest)
	if err != nil {
		return false
	}
	c.registry.absences[spec.canonicalRequest] = staticObservingAbsence(spec, request)
	return true
}

func (c *staticCapture) logical(request SurfaceRequest) (StaticRequest, error) {
	family, ok := c.owners[request.Kind]
	if !ok {
		return StaticRequest{}, fmt.Errorf("no registered native owner for caller read %s", request.Kind)
	}
	if family.Request != nil {
		return family.Request(request)
	}
	return NativeStaticRequest(request)
}

// captureNativeVisualAsset reuses the owning visual check factory and verifies
// every peer expectation before a surface can become independently ready.
func (c *staticCapture) captureNativeVisualAsset(ctx context.Context, asset CapturedAsset) error {
	expected := InventoryVisualRequest(*asset.Inputs.InventoryVisual)
	a, err := asset.Request.canonical()
	if err != nil {
		return err
	}
	b, err := expected.canonical()
	if err != nil {
		return err
	}
	if string(a) != string(b) {
		return fmt.Errorf("inventory visual selector differs from owned expectation")
	}
	if asset.Inputs.ApplySlideTheme || asset.Inputs.ThemeStylesheet || asset.Inputs.Composition != nil || asset.ResourceURL != "" || asset.Inputs.ResourceURL != "" || len(asset.Inputs.Headers) > 0 || len(asset.Inputs.Bytes) > 0 {
		return fmt.Errorf("inventory visual requires its native check factory")
	}
	if e := c.addVisuals(ctx, []requirements.InventoryVisualInputs{*asset.Inputs.InventoryVisual}); e != nil {
		return e
	}
	// The peer supplies the complete expected check DTO. Assembly supplies the
	// native factory's bundled-font dependencies rather than a second variant
	// with those consumed inputs omitted. All expected visual bytes remain keyed.
	key, _ := expected.canonical()
	registered := c.registry.specs[string(key)]
	expectedInput := registered.spec.OwnedInputs.(AssetSurfaceInputs)
	if asset.Inputs.Source != expectedInput.Source || asset.Inputs.Class != expectedInput.Class || asset.Inputs.Provenance != expectedInput.Provenance || asset.Inputs.MediaType != expectedInput.MediaType || asset.Inputs.Theme != nil || len(asset.Inputs.ThemeSource) > 0 || !reflect.DeepEqual(asset.Inputs.Options, expectedInput.Options) {
		return fmt.Errorf("incompatible expected native visual metadata %s", key)
	}
	if len(asset.Inputs.FontDigests) > 0 && !reflect.DeepEqual(asset.Inputs.FontDigests, registered.spec.OwnedInputs.(AssetSurfaceInputs).FontDigests) {
		return fmt.Errorf("incompatible expected native visual fonts %s", key)
	}
	spec := registered.spec
	spec.Dependencies = asset.Inputs.Dependencies
	if e := c.registry.Register(spec, registered.producer); e != nil {
		return e
	}
	return nil
}
