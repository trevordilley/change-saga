package server

import (
	"context"
	"fmt"

	"github.com/twentyideas/changesaga/internal/saga"
)

// DeclaredSurfaces enumerates structural native needs from the original facts
// owner's metadata, without acquiring page bodies, source code, Describe inputs
// or renderers. It is not a complete dependency closure: native continuation
// selectors and deeper peer reads remain incremental selectSurface admissions.
func (n *selectedNativeCatalog) DeclaredSurfaces(ctx context.Context) ([]CatalogSurface, error) {
	owner := n.declarationOwner
	if owner == nil || owner.document == nil || owner.document.Manifest.ID != n.capture.selected.View.Snapshot.SagaID || owner.selected.SagaRoot != n.capture.selected.SagaRoot || owner.selected.SourceRoot != n.capture.selected.SourceRoot {
		return nil, fmt.Errorf("native declarations require the exact captured identity metadata")
	}
	var needs []CatalogSurface
	seen := map[string]bool{}
	addOne := func(request SurfaceRequest) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		canonical, err := request.canonical()
		if err != nil {
			return err
		}
		key := string(canonical)
		if seen[key] {
			return nil
		}
		if len(seen) >= sharedReconcileLimit {
			return fmt.Errorf("native declaration catalog exceeds finite bound")
		}
		seen[key] = true
		needs = append(needs, CatalogSurface{Request: request, Use: ReadSurfaceUtility})
		return nil
	}
	add := func(request SurfaceRequest) error {
		if sharedNativePrimaryPage(request) {
			for _, shell := range PageShellRepresentations(request, PageStaticReadOnly) {
				if err := addOne(shell); err != nil {
					return err
				}
			}
			return nil
		}
		return addOne(request)
	}
	visit := func(surface CatalogSurface) error {
		if surface.Use != ReadSurfaceUtility {
			return nil
		}
		return add(surface.Request)
	}
	doc := owner.document
	// These normal native catalogs depend on document identity alone. Their
	// metadata views contain no captured page/body inputs and cannot render.
	if err := (NarrativeSurfaceProducer{Document: doc}).EnumerateReadSurfaces(ctx, n.capture.selected.View, visit); err != nil {
		return nil, err
	}
	var err error
	var boards []DirectoryWhiteboard
	for _, id := range owner.boardIDs {
		boards = append(boards, DirectoryWhiteboard{ID: id})
	}
	sources := DirectoryPageSources{Document: doc, Records: owner.records, Quality: owner.tests, Inventory: owner.inventory, WhiteboardMetadata: owner.metadata, Whiteboards: boards}
	identities := &DirectoryDataset{details: directoryDetailSelections(sources), themes: len(doc.FeatureThemes) > 0, sagaID: doc.Manifest.ID}
	if err := identities.EnumerateReadSurfaces(ctx, n.capture.selected.View, visit); err != nil {
		return nil, err
	}
	products := ProductPageSources{Document: doc, Records: owner.records, Quality: owner.tests, Prototypes: owner.prototypes, Details: identities}
	if err := enumerateSharedProductSelections(ctx, products, add); err != nil {
		return nil, err
	}
	// Existing technical identity selection and typed factory preserve role
	// aliases, saved selectors and focus without capturing technical page inputs.
	for _, selection := range technicalDetailSelections(sources) {
		switch selection.Kind {
		case DirectoryTechnicalRecord, DirectoryTechnicalEssay, DirectoryWhiteboardDetail:
		default:
			continue
		}
		args := TechnicalPageArgs{Kind: selection.Kind, RecordKind: selection.RecordKind, ID: selection.ID, ContentDigest: selection.ContentDigest, Focus: selection.Focus}
		if selection.LogicalPath != "" && selection.LogicalPath != args.path() {
			args.Path = selection.LogicalPath
		}
		request := TechnicalPageRequest(args)
		if request.LogicalPath == "/technical/erd" && args.Kind == DirectoryWhiteboardDetail && args.ContentDigest == "" {
			continue
		}
		if err := add(request); err != nil {
			return nil, err
		}
	}
	// Plan identity selectors are structural; their content/evidence/model source
	// acquisitions remain in the existing native owner after this callback.
	for _, delivered := range []bool{false, true} {
		if err := add(PlanPageRequest(PlanPageArgs{ShowDelivered: delivered})); err != nil {
			return nil, err
		}
	}
	for _, plan := range doc.Plans {
		if plan.Deck != nil {
			for _, section := range []string{"", "assumptions", "data-model", "walkthrough", "tasks"} {
				if err := add(PlanPageRequest(PlanPageArgs{Plan: plan.ID, Section: section})); err != nil {
					return nil, err
				}
			}
		}
		for _, task := range plan.Tasks {
			if err := add(PlanPageRequest(PlanPageArgs{Plan: plan.ID, Section: "tasks", Task: task.ID})); err != nil {
				return nil, err
			}
		}
	}
	for _, all := range []bool{false, true} {
		for _, archived := range []bool{false, true} {
			if err := add(ReviewPageRequest(ReviewPageArgs{DetailsAll: all, ShowArchived: archived})); err != nil {
				return nil, err
			}
		}
	}
	for _, review := range doc.Reviews {
		if err := add(ReviewPageRequest(ReviewPageArgs{Review: review.ID, Part: "summary"})); err != nil {
			return nil, err
		}
		if review.Deck != nil {
			if err := add(ReviewPageRequest(ReviewPageArgs{Review: review.ID})); err != nil {
				return nil, err
			}
		}
	}
	// Reuse native metadata-only narrative/section and fragment selectors. No
	// fragment wrapper owner or authored resource bytes are acquired here.
	for _, request := range productNarrativeReads(doc) {
		if err := add(request); err != nil {
			return nil, err
		}
	}
	productWalkSections(doc, func(section *saga.Section) {
		if err != nil {
			return
		}
		for _, fragment := range section.Fragments {
			if !saga.IsOrdinaryNarrativeFragment(fragment) {
				err = add(FragmentWrapperRequest(fragment.Target))
				if err != nil {
					return
				}
			}
		}
	})
	if err != nil {
		return nil, err
	}
	return needs, ctx.Err()
}
