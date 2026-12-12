package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"

	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/saga"

	"github.com/twentyideas/changesaga/internal/prepdiag"
)

// Only callback-scoped native DTOs are retained. A selected owner is acquired
// on demand, not while building a complete ProductDataset before first yield.
type sharedNativeOwner[T any] struct {
	loaded bool
	value  T
	err    error
}

func (o *sharedNativeOwner[T]) get(ctx context.Context, family string, capture func(context.Context) (T, error)) (T, error) {
	if !o.loaded {
		ctx, ownerEnd := prepdiag.Span(ctx, "native_owner_capture", family)
		defer ownerEnd()
		prepdiag.Count(ctx, "owner_capture", 1)
		o.loaded = true
		o.value, o.err = capture(ctx)
		if o.err != nil {
			invalidateSharedPreparation(ctx)
			o.err = fmt.Errorf("capture native %s: %w", family, o.err)
			if r := reconcileFrom(ctx); r != nil {
				r.missingOwner(family)
			}
		}
	}
	return o.value, o.err
}

type sharedNativeCaptureHooksKey struct{}
type sharedNativeCaptureHooks struct {
	product   func(context.Context, SelectedSnapshot, SurfaceRequest, *relatedReviewIndex) (ProductPageContent, error)
	technical func(context.Context, SelectedSnapshot, *technicalNewness) (*TechnicalPageDataset, error)
}

func withLazySelectedNative(ctx context.Context, selected SelectedSnapshot, facts StaticCaptureFacts, doc *saga.Saga, tmpl *template.Template, comparisons ComparisonSurfaceProducer, landing ReviewLandingMetadata, visit func(context.Context, *selectedNativeCatalog) error) error {
	c := &staticCapture{document: doc, deprecationInputs: &DeprecationReadDataset{}, deprecationCaptured: map[string]bool{}, lazy: true, registry: NewStaticRouteRegistry(), selected: selected, owners: map[SurfaceKind]StaticNativeFamily{}, pages: map[SurfaceKind]PageShellProducer{}}
	n := &selectedNativeCatalog{capture: c, declarationOwner: facts.declarations}
	shell := func(ctx context.Context, v CapturedViewContext, r SurfaceRequest) (PageShellData, error) {
		return facts.Shell(ctx, v, r)
	}
	var directoryOwner sharedNativeOwner[*DirectoryDataset]
	var technicalOwner sharedNativeOwner[*TechnicalPageDataset]
	var planOwner sharedNativeOwner[*PlanDataset]
	var reviewOwner sharedNativeOwner[*ReviewDataset]
	var inspectorOwner sharedNativeOwner[*TechnicalInspectorDataset]
	var inspectorSourceOwner sharedNativeOwner[*inspectorCaptureSources]
	var assetOwner sharedNativeOwner[*AssetInventory]
	var wrapperOwner sharedNativeOwner[*FragmentWrapperDataset]
	var deckOwner sharedNativeOwner[SurfaceSpec]
	var productSources sharedNativeOwner[ProductPageSources]
	productFailures := map[ProductPageArgs]error{}
	product := &ProductDataset{pages: map[ProductPageArgs]ProductPageContent{}, sections: map[string]productSectionInputs{}, sagaID: doc.Manifest.ID}
	var sectionOwner sharedNativeOwner[*ProductDataset]
	sectionsReady := func(ctx context.Context) (*ProductDataset, error) {
		return sectionOwner.get(ctx, "product sections", func(ctx context.Context) (*ProductDataset, error) {
			if err := product.captureSections(ctx, doc); err != nil {
				return nil, err
			}
			return product, nil
		})
	}
	var directories func(context.Context) (*DirectoryDataset, error)
	var technical func(context.Context) (*TechnicalPageDataset, error)
	var inspectors func(context.Context) (*TechnicalInspectorDataset, error)
	var assets func(context.Context) (*AssetInventory, error)
	var wrappers func(context.Context) (*FragmentWrapperDataset, error)
	var acquireAssets func(context.Context) error
	fragments := func(ctx context.Context, v CapturedViewContext, needs []ProductFragmentWrapperNeed) ([]SurfaceRequest, error) {
		if len(needs) == 0 {
			return nil, ctx.Err()
		}
		if facts.FragmentReads != nil {
			return facts.FragmentReads(ctx, v, needs)
		}
		w, err := wrappers(ctx)
		if err != nil {
			return nil, err
		}
		return w.RequestsForNeeds(needs)
	}
	deprecations := func(ctx context.Context, v CapturedViewContext, needs []ReviewDeprecationRead) ([]SurfaceRequest, error) {
		if facts.DeprecationReads != nil {
			return facts.DeprecationReads(ctx, v, needs)
		}
		for _, need := range needs {
			if _, err := c.ensureDeprecation(ctx, DeprecationReadArgs{Target: need.Target, Reference: need.Reference, Children: need.Children, Compact: true}); err != nil {
				return nil, err
			}
		}
		return c.deprecationInputs.ReviewReadRequests(ctx, v, needs)
	}
	rng := gitdiff.Range{Head: selected.View.SourceCommit}
	if selected.View.Snapshot.Comparison.Base != "" {
		rng.Against = selected.View.Snapshot.Comparison.Base
	}
	coverage := NewSelectedCoverageSurfaceProducer(selected, doc, tmpl)
	pins := PinnedCodeSurfaceProducer{Document: doc, Template: tmpl, SourceRoot: selected.SourceRoot, Range: rng}
	sections := ProductSectionProducer{Dataset: product, CaptureReads: func(ctx context.Context, v CapturedViewContext, _ ProductSectionArgs, needs []ProductFragmentWrapperNeed) ([]SurfaceRequest, error) {
		return fragments(ctx, v, needs)
	}}
	n.families = []StaticNativeFamily{
		{NarrativeSurfaceProducer{Document: doc, Template: tmpl}, nil, []SurfaceKind{SurfaceNarrative}, nil},
		{c.deprecationInputs, nil, []SurfaceKind{SurfaceDeprecationRead}, nil},
		{sections, nil, []SurfaceKind{SurfaceProductSection}, nil},
		{comparisons, comparisons, []SurfaceKind{SurfaceComparison}, nil},
		{pins, pins, []SurfaceKind{SurfacePinnedCode}, nil},
		{coverage, coverage, []SurfaceKind{SurfaceCoverage}, nil},
		{NewSelectedHistorySurfaceProducer(selected, doc, tmpl, coverage), nil, []SurfaceKind{SurfaceHistory}, nil},
		{NewSelectedFeedbackSurfaceProducer(selected, doc), NewSelectedFeedbackSurfaceProducer(selected, doc), []SurfaceKind{SurfaceFeedback}, nil},
		{staticNativeProducer{}, nil, []SurfaceKind{surfaceStaticNative}, nil},
	}
	// History's existing catalog is lazy; no history graph is captured here.
	n.families[6].Catalog = n.families[6].Producer.(ReadSurfaceCatalog)
	n.families = append(n.families, facts.Families...)
	inspectorSources := func(ctx context.Context) (*inspectorCaptureSources, error) {
		sources, err := inspectorSourceOwner.get(ctx, "inspector sources", func(ctx context.Context) (*inspectorCaptureSources, error) {
			return selectedInspectorSources(ctx, selected)
		})
		if err != nil {
			return nil, err
		}
		n.inspectorProducer = TechnicalInspectorSurfaceProducer{Template: tmpl, live: sources}
		c.owners[SurfaceTechnicalInspector] = StaticNativeFamily{Producer: n.inspectorProducer, Kinds: []SurfaceKind{SurfaceTechnicalInspector}}
		return sources, nil
	}
	inspectors = func(ctx context.Context) (*TechnicalInspectorDataset, error) {
		d, err := inspectorOwner.get(ctx, "inspector identities", func(ctx context.Context) (*TechnicalInspectorDataset, error) {
			sources, err := inspectorSources(ctx)
			if err != nil {
				return nil, err
			}
			return inspectorIdentityDataset(ctx, selected, sources)
		})
		if err != nil {
			return nil, err
		}
		n.inspectors = d
		return d, nil
	}
	assets = func(ctx context.Context) (*AssetInventory, error) {
		return assetOwner.get(ctx, "assets", func(ctx context.Context) (*AssetInventory, error) { return captureAssetInventory(ctx, selected, doc) })
	}
	wrappers = func(ctx context.Context) (*FragmentWrapperDataset, error) {
		d, err := wrapperOwner.get(ctx, "fragment wrappers", func(ctx context.Context) (*FragmentWrapperDataset, error) {
			a, err := assets(ctx)
			if err != nil {
				return nil, err
			}
			return CaptureSelectedFragmentWrappers(ctx, selected, a)
		})
		if err != nil {
			return nil, err
		}
		p := d.Producer()
		p.Template = tmpl
		p.CaptureReads = func(ctx context.Context, _ CapturedViewContext, args FragmentWrapperArgs) ([]SurfaceRequest, error) {
			r, err := c.ensureDeprecation(ctx, DeprecationReadArgs{Target: args.Target, Children: true, Compact: true})
			if err != nil {
				return nil, err
			}
			return []SurfaceRequest{r}, nil
		}
		c.owners[SurfaceFragmentWrapper] = StaticNativeFamily{Producer: p, Kinds: []SurfaceKind{SurfaceFragmentWrapper}}
		return d, nil
	}
	directories = func(ctx context.Context) (*DirectoryDataset, error) {
		d, err := directoryOwner.get(ctx, "directories", func(ctx context.Context) (*DirectoryDataset, error) {
			return CaptureSelectedDirectories(ctx, selected, facts.Newness)
		})
		if err != nil {
			return nil, err
		}
		c.pages[SurfaceDirectoryPage] = d.PageProducerWithReads(func(ctx context.Context, v CapturedViewContext, a DirectoryPageArgs) (PageShellData, error) {
			return shell(ctx, v, DirectoryPageRequest(a.Path, a.Group))
		}, func(ctx context.Context, _ CapturedViewContext, _ DirectoryPageArgs, s DirectoryTechnicalInlineSelection) (PageShellContent, error) {
			t, err := technical(ctx)
			if err != nil {
				return nil, err
			}
			return t.InlineContent(s)
		}, func(ctx context.Context, _ CapturedViewContext, a DirectoryPageArgs) ([]SurfaceRequest, error) {
			reads := []SurfaceRequest{CoverageTotalsSurfaceRequest()}
			if a.Path != "/technical/erd" {
				return reads, nil
			}
			content, err := d.Content(DirectoryPageRequest(a.Path, a.Group))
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
			if len(selections) == 0 {
				return reads, nil
			}
			ins, err := inspectors(ctx)
			if err != nil {
				return nil, err
			}
			for _, selection := range selections {
				requests, err := ins.ReadRequestsForPage(selection)
				if err != nil {
					return nil, err
				}
				reads = append(reads, requests...)
			}
			return reads, nil
		})
		return d, nil
	}
	captureTechnical := func(ctx context.Context, s SelectedSnapshot, newness *technicalNewness) (*TechnicalPageDataset, error) {
		return CaptureSelectedTechnicalPages(ctx, s, newness)
	}
	if hooks, ok := ctx.Value(sharedNativeCaptureHooksKey{}).(*sharedNativeCaptureHooks); ok && hooks.technical != nil {
		captureTechnical = hooks.technical
	}
	technicalPrepared := map[string]bool{}
	technical = func(ctx context.Context) (*TechnicalPageDataset, error) {
		d, err := technicalOwner.get(ctx, "technical pages", func(ctx context.Context) (*TechnicalPageDataset, error) {
			return captureTechnical(ctx, selected, facts.Newness)
		})
		if err != nil {
			return nil, err
		}
		base := d.PageProducerWithReads(func(ctx context.Context, v CapturedViewContext, a TechnicalPageArgs) (PageShellData, error) {
			return shell(ctx, v, TechnicalPageRequest(a))
		}, func(ctx context.Context, _ CapturedViewContext, a TechnicalPageArgs) ([]SurfaceRequest, error) {
			i, err := inspectors(ctx)
			if err != nil {
				return nil, err
			}
			return i.ReadRequestsForPage(a)
		})
		c.pages[SurfaceTechnicalPage] = PageShellProducer{Capture: func(ctx context.Context, v CapturedViewContext, r SurfaceRequest, cap PageCapability) (PageShellCapture, error) {
			key, err := r.canonical()
			if err != nil {
				return PageShellCapture{}, err
			}
			if !technicalPrepared[string(key)] {
				// Reuse the original saved-prototype adapter for this selected page only.
				// Its source capture cannot delay another technical/product selection.
				for _, pages := range [][]technicalCapturedPage{d.pages, d.inlineBoards} {
					for index := range pages {
						candidate, _ := pages[index].Request.canonical()
						if string(candidate) == string(key) {
							one := &TechnicalPageDataset{sagaID: d.sagaID, pages: pages[index : index+1]}
							if err := captureStaticPrototypePages(ctx, selected, one, product, facts.RelatedReviews); err != nil {
								return PageShellCapture{}, err
							}
						}
					}
				}
				technicalPrepared[string(key)] = true
			}
			return base.Capture(ctx, v, r, cap)
		}}
		return d, nil
	}
	var sharedProductGraph func() (*appGraph, map[string]capturedAppRelationObservation)
	captureProduct := func(ctx context.Context, selected SelectedSnapshot, request SurfaceRequest, related *relatedReviewIndex) (ProductPageContent, error) {
		sources, err := productSources.get(ctx, "product selections", func(ctx context.Context) (ProductPageSources, error) {
			prepdiag.Count(ctx, "product_sources_capture", 1)
			return selectedProductSources(ctx, selected, nil, related)
		})
		if err != nil {
			return ProductPageContent{}, err
		}
		if sharedProductGraph == nil {
			sharedProductGraph = productGraphCapture(sources)
		}
		return captureProductPageWithGraph(ctx, sources, request, sharedProductGraph)
	}
	if hooks, ok := ctx.Value(sharedNativeCaptureHooksKey{}).(*sharedNativeCaptureHooks); ok && hooks.product != nil {
		captureProduct = hooks.product
	}
	// The existing one-page native owner is called inside Describe, never while
	// enumerating product identities or acquiring a complete ProductDataset.
	c.pages[SurfaceProductPage] = PageShellProducer{Capture: func(ctx context.Context, v CapturedViewContext, r SurfaceRequest, cap PageCapability) (PageShellCapture, error) {
		a, ok := r.CanonicalArgs.(ProductPageArgs)
		if !ok {
			return PageShellCapture{}, fmt.Errorf("invalid product selection")
		}
		if err := productFailures[a]; err != nil {
			return PageShellCapture{}, err
		}
		if _, exists := product.pages[a]; !exists {
			content, err := captureProduct(ctx, selected, r, facts.RelatedReviews)
			if err != nil {
				productFailures[a] = fmt.Errorf("capture native product page %s: %w", r.LogicalPath, err)
				invalidateSharedPreparation(ctx)
				return PageShellCapture{}, productFailures[a]
			}
			product.pages[a] = content
		}
		delegate := product.PageProducerWithFragmentReads(func(ctx context.Context, v CapturedViewContext, a ProductPageArgs) (PageShellData, error) {
			return shell(ctx, v, ProductPageRequest(a))
		}, func(ctx context.Context, v CapturedViewContext, _ ProductPageArgs, needs []ProductFragmentWrapperNeed) ([]SurfaceRequest, error) {
			return fragments(ctx, v, needs)
		})
		return delegate.Capture(ctx, v, r, cap)
	}}
	plans := func(ctx context.Context) (*PlanDataset, error) {
		d, err := planOwner.get(ctx, "plans", func(ctx context.Context) (*PlanDataset, error) {
			return CaptureSelectedPlans(ctx, selected, facts.PlanComparisons...)
		})
		if err != nil {
			return nil, err
		}
		c.pages[SurfacePlanPage] = d.PageProducerFor(func(ctx context.Context, v CapturedViewContext, a PlanPageArgs) (PageShellData, error) {
			return shell(ctx, v, PlanPageRequest(a))
		})
		return d, nil
	}
	reviews := func(ctx context.Context) (*ReviewDataset, error) {
		d, err := reviewOwner.get(ctx, "reviews", func(ctx context.Context) (*ReviewDataset, error) {
			document := doc
			if len(doc.Reviews) > 0 {
				var validation saga.Validation
				var err error
				document, validation, err = selected.loadFullDocument(ctx)
				if err != nil {
					return nil, err
				}
				if !validation.Valid {
					return nil, fmt.Errorf("invalid full native review evidence")
				}
			}
			return CaptureSelectedReviewPages(ctx, selected, ReviewPageSources{Document: document, Landing: landing, Coverage: coverage, Checkpoints: facts.Checkpoints})
		})
		if err != nil {
			return nil, err
		}
		c.pages[SurfaceReviewPage] = d.PageProducerWithReads(func(ctx context.Context, v CapturedViewContext, a ReviewPageArgs) (PageShellData, error) {
			return shell(ctx, v, ReviewPageRequest(a))
		}, func(ctx context.Context, v CapturedViewContext, _ ReviewPageArgs, needs []ReviewDeprecationRead) ([]SurfaceRequest, error) {
			return deprecations(ctx, v, needs)
		})
		c.owners[SurfaceReviewRead] = StaticNativeFamily{Producer: d.ReadProducerWithReads(func(ctx context.Context, v CapturedViewContext, _ SurfaceRequest, needs []ReviewDeprecationRead) ([]SurfaceRequest, error) {
			return deprecations(ctx, v, needs)
		}), Kinds: []SurfaceKind{SurfaceReviewRead}}
		return d, nil
	}
	assetsPrepared := false
	infrastructurePrepared := false
	acquireInfrastructure := func(ctx context.Context) error {
		if assetsPrepared || infrastructurePrepared {
			return nil
		}
		a, err := assets(ctx)
		if err != nil {
			return err
		}
		// Only reserved native infrastructure keys are served before peer-owner
		// inventories. All expectations from the actual owner are retained; other
		// asset namespaces keep the full competing-owner gate below.
		n.assets = a
		if n.assetExpectations == nil {
			n.assetExpectations = map[string][]CapturedAsset{}
		}
		for _, asset := range a.Assets {
			if !sharedNativeInfrastructureRequest(asset.Request) {
				continue
			}
			if asset.Inputs.Class != AssetNative || asset.Inputs.Provenance != sharedNativeInfrastructureProvenance(asset.Request) {
				return fmt.Errorf("native infrastructure lacks native asset provenance")
			}
			key, err := asset.Request.canonical()
			if err != nil {
				return err
			}
			n.assetExpectations[string(key)] = append(n.assetExpectations[string(key)], asset)
		}
		producer := AssetSurfaceProducer{Inventory: a}
		c.owners[SurfaceAsset] = StaticNativeFamily{Producer: producer, Kinds: []SurfaceKind{SurfaceAsset, SurfaceVisual}}
		c.owners[SurfaceVisual] = c.owners[SurfaceAsset]
		infrastructurePrepared = true
		return nil
	}
	acquireAssets = func(ctx context.Context) error {
		if assetsPrepared {
			return nil
		}
		a, assetErr := assets(ctx)
		t, technicalErr := technical(ctx)
		i, inspectorErr := inspectorSources(ctx)
		w, wrapperErr := wrappers(ctx)
		if err := errors.Join(assetErr, technicalErr, inspectorErr, wrapperErr); err != nil {
			return err
		}
		combined := *a
		combined.Assets = append([]CapturedAsset(nil), a.Assets...)
		a = &combined
		for _, owner := range []interface {
			AssetInventory() (*AssetInventory, error)
		}{t, w} {
			extra, err := owner.AssetInventory()
			if err != nil {
				return err
			}
			a.Assets = append(a.Assets, extra.Assets...)
		}
		a.Assets = append(a.Assets, inspectorSourceAssets(i).Assets...)
		n.assets = a
		n.assetExpectations = map[string][]CapturedAsset{}
		for _, asset := range a.Assets {
			key, err := asset.Request.canonical()
			if err != nil {
				return err
			}
			n.assetExpectations[string(key)] = append(n.assetExpectations[string(key)], asset)
		}
		p := AssetSurfaceProducer{Inventory: a}
		c.owners[SurfaceAsset] = StaticNativeFamily{Producer: p, Kinds: []SurfaceKind{SurfaceAsset, SurfaceVisual}}
		c.owners[SurfaceVisual] = c.owners[SurfaceAsset]
		assetsPrepared = true
		return nil
	}
	n.acquireAssetExpectations = acquireAssets
	// This predescribed native endpoint is acquired only after its actual
	// selection is announced. Registry ownership survives callback cleanup.
	decks := func(ctx context.Context) error {
		_, err := deckOwner.get(ctx, "decks", func(ctx context.Context) (SurfaceSpec, error) {
			var content StaticDeckContent
			var err error
			if facts.DeckContent != nil {
				content, err = facts.DeckContent(ctx, selected.View, doc)
			} else {
				var owner *FragmentWrapperDataset
				owner, err = wrappers(ctx)
				if err == nil {
					content, err = owner.DeckContent(ctx, doc)
				}
			}
			if err != nil {
				return SurfaceSpec{}, err
			}
			spec, err := captureStaticDeck(ctx, selected, doc, content)
			if err != nil {
				return SurfaceSpec{}, err
			}
			if err = c.registry.Register(spec, staticNativeProducer{}); err != nil {
				return SurfaceSpec{}, err
			}
			return spec, nil
		})
		return err
	}
	n.acquireRequest = func(ctx context.Context, r SurfaceRequest) error {
		if r.Kind == SurfacePageShell {
			args, ok := r.CanonicalArgs.(PageShellArgs)
			if !ok {
				return fmt.Errorf("invalid native shell request")
			}
			r = args.Page
		}
		switch r.Kind {
		case SurfaceDeprecationRead:
			args, ok := r.CanonicalArgs.(DeprecationReadArgs)
			if !ok {
				return fmt.Errorf("invalid retained deprecation selector")
			}
			_, err := c.ensureDeprecation(ctx, args)
			return err
		case surfacePlanTaskEssay:
			a, ok := r.CanonicalArgs.(planTaskEssayArgs)
			if !ok {
				return fmt.Errorf("invalid retained Task essay selector")
			}
			for _, plan := range doc.Plans {
				if plan.ID == a.Plan {
					units, err := describePlanTaskEssays(ctx, plan)
					if err != nil {
						return err
					}
					for _, unit := range units {
						if unit.Task == a.Task {
							return c.registry.Register(unit.Spec, unit.Producer)
						}
					}
				}
			}
			return fmt.Errorf("retained Task essay is absent")
		case surfaceStaticNative:
			expected, _ := nativeDeckRequest().canonical()
			actual, err := r.canonical()
			if err != nil || string(actual) != string(expected) {
				return fmt.Errorf("lazy native index requires exact /decks selection")
			}
			return decks(ctx)
		case SurfaceProductSection:
			_, err := sectionsReady(ctx)
			return err
		case SurfaceDirectoryPage:
			_, err := directories(ctx)
			return err
		case SurfaceTechnicalPage:
			_, err := technical(ctx)
			return err
		case SurfacePlanPage:
			_, err := plans(ctx)
			return err
		case SurfaceReviewPage, SurfaceReviewRead:
			_, err := reviews(ctx)
			return err
		case SurfaceTechnicalInspector:
			_, err := inspectorSources(ctx)
			return err
		case SurfacePinnedCode:
			// Only native inspector code aliases have a second expectation.
			// Other accepted code routes keep their original pinned owner.
			if r.LogicalPath != "/api/documentation" && r.LogicalPath != "/api/diagram-annotation" && r.LogicalPath != "/api/whiteboard-element" {
				return nil
			}
			if _, err := inspectorSources(ctx); err != nil {
				return err
			}
			key, err := r.canonical()
			if err != nil {
				return err
			}
			if n.inspectorPins == nil {
				n.inspectorPins = map[string]bool{}
			}
			n.inspectorPins[string(key)] = true
			return nil
		case SurfaceAsset, SurfaceVisual:
			if sharedNativeInfrastructureRequest(r) {
				return acquireInfrastructure(ctx)
			}
			return acquireAssets(ctx)
		case SurfaceFragmentWrapper:
			_, err := wrappers(ctx)
			return err
		}
		return ctx.Err()
	}
	enumerate := func(ctx context.Context, catalog ReadSurfaceCatalog, yield func(SurfaceRequest, SurfaceProducer) error) error {
		return catalog.EnumerateReadSurfaces(ctx, selected.View, func(s CatalogSurface) error {
			if s.Use != ReadSurfaceUtility {
				return nil
			}
			return yield(s.Request, nil)
		})
	}
	n.earlyStages = []func(context.Context, func(SurfaceRequest, SurfaceProducer) error) error{
		func(ctx context.Context, yield func(SurfaceRequest, SurfaceProducer) error) error {
			if err := acquireInfrastructure(ctx); err != nil {
				return err
			}
			for _, asset := range n.assets.Assets {
				if sharedNativeInfrastructureRequest(asset.Request) {
					if err := yield(asset.Request, nil); err != nil {
						return err
					}
				}
			}
			return ctx.Err()
		},
		func(ctx context.Context, yield func(SurfaceRequest, SurfaceProducer) error) error {
			if _, err := directories(ctx); err != nil {
				return err
			}
			return yield(PageShellRequest(DirectoryPageRequest("/", ""), RepresentationFull, PageStaticReadOnly), nil)
		},
		func(ctx context.Context, yield func(SurfaceRequest, SurfaceProducer) error) error {
			return yield(nativeDeckRequest(), nil)
		},
	}
	// Structural selectors use the same captured metadata and ordinary lazy
	// owners as the full product catalog. One story and its criteria accompany
	// each feature; remaining stories follow without prose/dependency closure.
	if owner := facts.declarations; owner != nil {
		navigation, _, err := makeRequirementsSurfaceUsing(owner.records, requirementRoute{}, makeRequirementStoryFacts)
		if err != nil {
			return err
		}
		seen := map[ProductPageArgs]bool{}
		add := func(args ProductPageArgs) {
			if !seen[args] {
				seen[args] = true
				n.navigationRoots = append(n.navigationRoots, ProductPageRequest(args))
			}
		}
		addStory := func(story *requirementStoryView) {
			add(ProductPageArgs{Kind: DirectoryStory, ID: story.ID})
			for _, criterion := range story.Criteria {
				add(ProductPageArgs{Kind: DirectoryCriterion, ID: story.ID, CriterionID: criterion.ID})
			}
		}
		for _, feature := range doc.Features {
			add(ProductPageArgs{Kind: DirectoryFeature, ID: feature.ID})
			for _, story := range navigation.Stories {
				if story.Feature == feature.ID {
					addStory(story)
					break
				}
			}
		}
		for _, story := range navigation.Stories {
			addStory(story)
		}
		if len(n.navigationRoots) > sharedReconcileLimit {
			return fmt.Errorf("native product navigation exceeds finite bound")
		}
	}
	n.stages = []func(context.Context, func(SurfaceRequest, SurfaceProducer) error) error{
		func(ctx context.Context, yield func(SurfaceRequest, SurfaceProducer) error) error {
			if _, err := sectionsReady(ctx); err != nil {
				return err
			}
			return enumerate(ctx, sections, yield)
		},
		func(ctx context.Context, yield func(SurfaceRequest, SurfaceProducer) error) error {
			d, err := directories(ctx)
			if err != nil {
				return err
			}
			sources, err := productSources.get(ctx, "product selections", func(ctx context.Context) (ProductPageSources, error) {
				return selectedProductSources(ctx, selected, nil, facts.RelatedReviews)
			})
			if err != nil {
				return err
			}
			sources.Details = d
			return enumerateSharedProductSelections(ctx, sources, func(r SurfaceRequest) error { return yield(r, nil) })
		},
		func(ctx context.Context, yield func(SurfaceRequest, SurfaceProducer) error) error {
			d, err := directories(ctx)
			if err != nil {
				return err
			}
			return enumerate(ctx, d, yield)
		},
		func(ctx context.Context, yield func(SurfaceRequest, SurfaceProducer) error) error {
			d, err := technical(ctx)
			if err != nil {
				return err
			}
			return enumerate(ctx, d, yield)
		},
		func(ctx context.Context, yield func(SurfaceRequest, SurfaceProducer) error) error {
			d, err := plans(ctx)
			if err != nil {
				return err
			}
			// Private implementation units have independent publication/retry
			// obligations even when a completed parent is a normal-store hit.
			if n.visitPrivateSurface != nil {
				if err := visitSharedPlanEssayUnits(ctx, d, n.visitPrivateSurface); err != nil {
					return err
				}
			}
			return enumerate(ctx, PageShellCatalog{Pages: d, Capability: PageStaticReadOnly}, yield)
		},
		func(ctx context.Context, yield func(SurfaceRequest, SurfaceProducer) error) error {
			d, err := reviews(ctx)
			if err != nil {
				return err
			}
			if err := enumerate(ctx, ReviewPageCatalog{Dataset: d}, yield); err != nil {
				return err
			}
			return enumerate(ctx, d, yield)
		},
		func(ctx context.Context, _ func(SurfaceRequest, SurfaceProducer) error) error {
			// The shared catalog visits these identities once, after owner
			// stages. Acquiring metadata here must not capture every body or
			// cause a second code-description walk at the end of traversal.
			_, err := inspectors(ctx)
			return err
		},
		func(ctx context.Context, yield func(SurfaceRequest, SurfaceProducer) error) error {
			d, err := wrappers(ctx)
			if err != nil {
				return err
			}
			return enumerate(ctx, d.Producer(), yield)
		},
		func(ctx context.Context, _ func(SurfaceRequest, SurfaceProducer) error) error {
			return acquireAssets(ctx)
		},
	}
	return visit(ctx, n)
}

// These are the existing directory/quality/prototype owners' finite identity
// catalogs. Enumerating them performs no product code/source capture.
func enumerateSharedProductSelections(ctx context.Context, s ProductPageSources, yield func(SurfaceRequest) error) error {
	seen := map[ProductPageArgs]bool{}
	add := func(a ProductPageArgs) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if seen[a] {
			return nil
		}
		if len(seen) >= sharedReconcileLimit {
			return fmt.Errorf("native product selection catalog exceeds bound")
		}
		seen[a] = true
		return yield(ProductPageRequest(a))
	}
	if err := s.Details.EnumerateDirectoryDetails(ctx, func(sel DirectoryDetailSelection) error {
		switch sel.Kind {
		case DirectoryStory, DirectoryCriterion, DirectoryTerm, DirectoryPersona, DirectoryFeature, DirectoryTheme:
			return add(ProductPageArgs{Kind: sel.Kind, ID: sel.ID, CriterionID: sel.CriterionID})
		}
		return nil
	}); err != nil {
		return err
	}
	for _, test := range s.Quality.TestCases {
		if err := add(ProductPageArgs{Kind: ProductTest, ID: test.Identity.ID}); err != nil {
			return err
		}
	}
	for _, prototype := range s.Prototypes.Prototypes {
		if err := add(ProductPageArgs{Kind: ProductPrototype, ID: prototype.Identity.ID}); err != nil {
			return err
		}
		for _, revision := range prototype.Revisions {
			if digest := productPrototypeDigest(revision); digest != "" {
				if err := add(ProductPageArgs{Kind: ProductPrototype, ID: prototype.Identity.ID, ContentDigest: digest}); err != nil {
					return err
				}
			}
		}
	}
	return add(ProductPageArgs{Kind: ProductDesignSystem})
}

// These reserved packages are supplied only by the accepted native shell,
// theme and font inventory. Authored/technical namespaces cannot substitute
// for the scripts and style resources of an independently ready full page.
func sharedNativeInfrastructureRequest(request SurfaceRequest) bool {
	return sharedNativeInfrastructureProvenance(request) != ""
}
func sharedNativeInfrastructureProvenance(request SurfaceRequest) AssetProvenance {
	args, ok := request.CanonicalArgs.(AssetArgs)
	if !ok || request.Kind != SurfaceAsset {
		return ""
	}
	switch args.Package {
	case "native-shell":
		return AssetNativeShell
	case "native-theme":
		return AssetNativeTheme
	case "native-font":
		return AssetNativeFont
	}
	return ""
}

// Runtime-only visitor over the existing Plan owner's raw descriptions. No
// private unit enters a public catalog, route binding or static-export edge.
// This runs independently of parent lookup, so an outer hit cannot erase a
// failed child publication obligation. Only identities and native DTOs survive
// until the selected callback ends; completed bodies are never queued here.
func visitSharedPlanEssayUnits(ctx context.Context, d *PlanDataset, yield func(context.Context, SurfaceSpec, SurfaceProducer) error) error {
	seen := map[string]bool{}
	count := 0
	for _, selection := range d.selections {
		if err := ctx.Err(); err != nil {
			return err
		}
		if selection.Plan == "" || seen[selection.Plan] || selection.Task == "" && selection.Section != "tasks" && selection.Section != "walkthrough" {
			continue
		}
		var raw planPageInputs
		if err := json.Unmarshal(d.pages[planSelectionKey(selection)], &raw); err != nil {
			return err
		}
		if raw.Plan == nil {
			continue
		}
		seen[selection.Plan] = true
		units, err := describePlanTaskEssays(ctx, raw.Plan)
		if err != nil {
			return err
		}
		for _, unit := range units {
			count++
			if count > sharedReconcileLimit {
				return fmt.Errorf("native private unit catalog exceeds finite bound")
			}
			if err := yield(ctx, unit.Spec, unit.Producer); err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}
