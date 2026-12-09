package server

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/twentyideas/changesaga/internal/changeview"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/semanticgraph"
	"github.com/twentyideas/changesaga/internal/theme"
)

// Resolve the selected document's independent native review ranges while the
// selected source/index and original object resolver are paired. Freeze every
// resolved revision before the full capture so moving refs cannot mix contexts.
func staticExportSelection(ctx context.Context, selection SnapshotSelection) (SnapshotSelection, error) {
	requestedComparison := selection.Comparison
	if requestedComparison != nil && requestedComparison.Head == "" {
		selection.Comparison = nil
	}
	err := ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
		doc, validation, err := saga.LoadNarrative(selected.SagaRoot)
		if err != nil {
			return err
		}
		if !validation.Valid {
			return fmt.Errorf("invalid selected narrative")
		}
		selection.SagaRevision = selected.View.SagaGitSource.Commit
		selection.SourceRevision = selected.View.SourceCommit
		if c := selected.View.Snapshot.Comparison; c.Kind == fragmentcache.CommittedComparison {
			selection.Comparison = &SelectedRange{Base: c.Base, Head: c.Head, Exact: true}
		}
		if requestedComparison != nil && requestedComparison.Head == "" {
			requested := *requestedComparison
			requested.Head = selected.View.SourceCommit
			captured, err := captureRange(ctx, selected.SourceRoot, requested, selectedCommitResolver(ctx))
			if err != nil {
				return err
			}
			selection.Comparison = &SelectedRange{Base: captured.Base, Head: captured.Head, Exact: true}
		}
		provided := map[string]SelectedRange{}
		for _, value := range selection.ReviewRanges {
			provided[value.ID] = value
		}
		selection.ReviewRanges = nil
		for _, review := range doc.Reviews {
			if requested, ok := provided[review.ID]; ok {
				for _, captured := range selected.View.ReviewRanges {
					if captured.ID == requested.ID {
						selection.ReviewRanges = append(selection.ReviewRanges, SelectedRange{ID: captured.ID, Base: captured.Base, Head: captured.Head, Exact: true})
					}
				}
				delete(provided, review.ID)
				continue
			}
			rng, err := reviewstate.ResolveRange(ctx, selected.SourceRoot, review)
			if err != nil {
				return fmt.Errorf("required review %s: %w", review.ID, err)
			}
			selection.ReviewRanges = append(selection.ReviewRanges, SelectedRange{ID: review.ID, Base: rng.BaseOID, Head: rng.HeadOID, Exact: true})
		}
		if len(provided) > 0 {
			return fmt.Errorf("review range supplied for a review absent from selected Saga")
		}
		return ctx.Err()
	})
	return selection, err
}

// Capture native metadata before any page projection, inside the selected
// callback. Nothing returned from CaptureStaticRoutes retains this owner or its
// roots: shell callbacks are consumed there and serialized by native producers.
func captureStaticExportNativeFacts(ctx context.Context, selected SelectedSnapshot) (StaticCaptureFacts, error) {
	doc, validation, err := saga.LoadNarrative(selected.SagaRoot)
	if err != nil {
		return StaticCaptureFacts{}, err
	}
	if !validation.Valid {
		return StaticCaptureFacts{}, fmt.Errorf("invalid selected narrative")
	}
	rng := gitdiff.Range{Head: selected.View.SourceCommit}
	if c := selected.View.Snapshot.Comparison; c.Kind == fragmentcache.CommittedComparison {
		rng.Against, rng.Head = c.Base, c.Head
	}
	owner := &app{root: selected.SagaRoot, sourceDir: selected.SourceRoot, rng: rng}
	options := requirements.LoadOptions{GitSource: &selected.View.SagaGitSource}
	records, err := requirements.LoadWithOptions(selected.SagaRoot, doc.Manifest.ID, options)
	if err != nil {
		return StaticCaptureFacts{}, err
	}
	if err = semanticgraph.ProjectSlideCriterionLinks(doc, &records); err != nil {
		return StaticCaptureFacts{}, err
	}
	tests, err := quality.Load(selected.SagaRoot)
	if err != nil {
		return StaticCaptureFacts{}, err
	}
	inventory, err := requirements.CaptureInventory(selected.SagaRoot, doc.Manifest.ID, selected.View.SagaGitSource)
	if err != nil {
		return StaticCaptureFacts{}, err
	}
	metadata, err := requirements.LoadWhiteboardMetadata(selected.SagaRoot, doc.Manifest.ID)
	if err != nil {
		return StaticCaptureFacts{}, err
	}
	prototypeDocument, err := prototypes.LoadWithOptions(selected.SagaRoot, doc.Manifest.ID, prototypes.LoadOptions{RepositoryRoot: selected.SourceRoot})
	if err != nil {
		return StaticCaptureFacts{}, err
	}
	themeFile, err := theme.Load(selected.SagaRoot)
	if err != nil {
		return StaticCaptureFacts{}, err
	}
	receipt, err := staticExportShellReceipt(ctx, selected.SagaRoot)
	if err != nil {
		return StaticCaptureFacts{}, err
	}
	landing := ReviewLandingMetadata{SagaCommit: selected.View.SagaGitSource.Commit, SourceCommit: selected.View.SourceCommit, ReviewRanges: append([]CapturedRange{}, selected.View.ReviewRanges...), States: map[string]reviewstate.State{}}
	// Landing is the original native owner's read of this selected document.
	// Its record locator is the original selected Saga path, not extraction.
	landingOwner := &app{root: filepath.Join(selected.View.OriginalSagaRepository, filepath.FromSlash(selected.View.SagaGitSource.SagaPath)), sourceDir: selected.View.OriginalSourceRepository, rng: rng, ledger: reviewstate.OpenLedger(ctx, selected.View.OriginalSourceRepository)}
	landingDoc := *doc
	landingDoc.Reviews = nil
	for _, review := range doc.Reviews {
		copy := *review
		relative, err := filepath.Rel(selected.SagaRoot, review.Directory)
		if err != nil {
			return StaticCaptureFacts{}, err
		}
		copy.Directory = filepath.Join(landingOwner.root, relative)
		if copy.Head == "" || copy.Head == "HEAD" {
			copy.Head = selected.View.SourceCommit
		}
		landingDoc.Reviews = append(landingDoc.Reviews, &copy)
	}
	states := landingOwner.computeReviewStates(ctx, &landingDoc)
	merged := map[string]bool{}
	for id, state := range states {
		landing.States[id] = state.State
		if state.Merged() && !state.Compared {
			merged[id] = true
		}
	}
	checkpoints := map[string]*checkpointReviewView{}
	var plans []PlanComparisonMetadata
	for _, plan := range doc.Plans {
		plans = append(plans, CapturePlanComparisonMetadata(doc, plan, merged))
		for _, phase := range plan.Phases {
			if phase.IsCheckpoint() && phase.Checkpoint.Review != "" {
				checkpoints[phase.Checkpoint.Review] = owner.checkpointReview(ctx, doc, plan, phase.ID)
				if checkpoints[phase.Checkpoint.Review] == nil {
					return StaticCaptureFacts{}, fmt.Errorf("checkpoint %s requires readable native facts", phase.ID)
				}
			}
		}
	}
	full := doc
	if len(doc.Reviews) > 0 {
		full, validation, err = saga.Load(selected.SagaRoot)
		if err != nil {
			return StaticCaptureFacts{}, err
		}
		if !validation.Valid {
			return StaticCaptureFacts{}, fmt.Errorf("invalid selected review evidence")
		}
	}
	ranges := map[string]CapturedRange{}
	for _, value := range selected.View.ReviewRanges {
		ranges[value.ID] = value
	}
	relatedResolver, _, closeRelated, err := (PinnedCodeSurfaceProducer{SourceRoot: selected.SourceRoot, Range: rng}).codeContext(ctx, selected.View)
	if err != nil {
		return StaticCaptureFacts{}, err
	}
	defer closeRelated()
	related := buildRelatedReviewsUsing(ctx, selected.SourceRoot, full, records, relatedResolver, map[string][]string{}, func(_ context.Context, _ string, review *saga.Review) (reviewstate.Range, error) {
		value, ok := ranges[review.ID]
		if !ok {
			return reviewstate.Range{}, fmt.Errorf("missing captured review range %s", review.ID)
		}
		return reviewstate.Range{BaseOID: value.Base, HeadOID: value.Head, Frozen: review.Merged != nil}, nil
	}, true)
	if related.incomplete {
		return StaticCaptureFacts{}, fmt.Errorf("native related-review intersections are incomplete")
	}
	historyRoot := filepath.Join(selected.SourceRoot, filepath.FromSlash(selected.View.SagaGitSource.SagaPath))
	if !changeview.SameRepository(ctx, selected.View.OriginalSagaRepository, selected.View.OriginalSourceRepository) {
		historyRoot = landingOwner.root
	}
	newness := owner.comparisonNewnessAt(ctx, doc.Manifest, historyRoot)
	shell := &staticExportShellOwner{owner: owner, selected: selected, document: doc, records: records, tests: tests, inventory: inventory.Inventory, metadata: metadata, prototypes: prototypeDocument, receipt: receipt, merged: merged, theme: themeFile, boards: map[string]*whiteboardView{}, boardVisual: map[string]bool{}}
	shell.documents, err = shell.whiteboardDocuments()
	if err != nil {
		return StaticCaptureFacts{}, err
	}
	return StaticCaptureFacts{View: selected.View, Landing: landing, Checkpoints: checkpoints, PlanComparisons: plans, RelatedReviews: related, Newness: newness, Shell: shell.capture}, selected.ValidateSourceInputs(ctx)
}

type staticExportShellOwner struct {
	owner       *app
	selected    SelectedSnapshot
	document    *saga.Saga
	records     requirements.Document
	tests       quality.Document
	inventory   requirements.Inventory
	metadata    requirements.WhiteboardMetadata
	prototypes  prototypes.Document
	receipt     string
	merged      map[string]bool
	theme       *theme.File
	documents   []whiteboardDocumentView
	boards      map[string]*whiteboardView
	boardVisual map[string]bool
}

func (s *staticExportShellOwner) whiteboardDocuments() ([]whiteboardDocumentView, error) {
	ids, err := requirements.ListWhiteboardIDs(s.selected.SagaRoot)
	if err != nil {
		return nil, err
	}
	var documents []whiteboardDocumentView
	for _, id := range ids {
		if s.metadata.Boards[id].Archived {
			continue
		}
		row := whiteboardDocumentView{ID: id, Name: id, Role: s.metadata.Role(id), Href: whiteboardMetadataHref(s.metadata, id, "")}
		revision, err := requirements.LoadWhiteboardWithOptions(s.selected.SagaRoot, s.document.Manifest.ID, id, "", requirements.LoadOptions{GitSource: &s.selected.View.SagaGitSource})
		if err != nil {
			row.Note = "This whiteboard could not be opened."
		} else if revision != nil {
			row.Name = revision.Name
		}
		if name := s.metadata.Boards[id].Name; name != "" {
			row.Name = name
		}
		documents = append(documents, row)
	}
	return documents, nil
}

// Only native navigation-consumed whiteboard identity/section facts are read.
// Composition description does no SVG, Markdown, prototype or evidence render.
func (s *staticExportShellOwner) board(id, selector string) (*whiteboardView, bool, error) {
	if id == "" {
		return nil, false, nil
	}
	key := id + "\x00" + selector
	if board, ok := s.boards[key]; ok {
		return board, s.boardVisual[key], nil
	}
	board := &whiteboardView{ID: id, Href: whiteboardMetadataHref(s.metadata, id, selector)}
	s.boards[key] = board
	revision, inputs, err := requirements.LoadWhiteboardCompositionWithOptions(s.selected.SagaRoot, s.document.Manifest.ID, id, selector, requirements.LoadOptions{GitSource: &s.selected.View.SagaGitSource})
	if err != nil || revision == nil {
		return board, false, nil
	}
	composition, err := inputs.Resolve()
	if err != nil {
		return nil, false, err
	}
	description, err := composition.Describe("")
	if err != nil {
		return nil, false, err
	}
	board.Name = revision.Name
	if selector == "" && s.metadata.Boards[id].Name != "" {
		board.Name = s.metadata.Boards[id].Name
	}
	for _, item := range description.Elements {
		if item.Element.Kind == "group" && item.Element.Shape == "section" && item.Bounds != nil {
			title := item.Element.Label
			if title == "" {
				title = item.Element.ID
			}
			board.Sections = append(board.Sections, whiteboardSectionView{Path: item.Path, Title: title})
		}
	}
	s.boardVisual[key] = true
	return board, true, nil
}

// The actual native mux supplies path variables, but no page handler runs.
// This is route selection for shell facts, not HTTP recording/body capture.
func (s *staticExportShellOwner) capture(ctx context.Context, _ CapturedViewContext, selection SurfaceRequest) (PageShellData, error) {
	logical, err := NativeStaticRequest(selection)
	if err != nil {
		return PageShellData{}, err
	}
	u, err := url.Parse(logical.Path)
	if err != nil {
		return PageShellData{}, err
	}
	u.RawQuery = logical.Query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return PageShellData{}, err
	}
	_, pattern := newMux(s.owner).Handler(request)
	if pattern == "" {
		return PageShellData{}, fmt.Errorf("native shell route missing %s", logical.Path)
	}
	var shell PageShellData
	matcher := http.NewServeMux()
	matcher.HandleFunc(pattern, func(_ http.ResponseWriter, r *http.Request) { shell, err = s.captureRequest(r) })
	matcher.ServeHTTP(staticExportNoResponse{}, request)
	return shell, err
}

type staticExportNoResponse struct{}

func (staticExportNoResponse) Header() http.Header { return http.Header{} }
func (staticExportNoResponse) Write([]byte) (int, error) {
	return 0, fmt.Errorf("shell facts must not write a response")
}
func (staticExportNoResponse) WriteHeader(int) {}

func (s *staticExportShellOwner) captureRequest(r *http.Request) (PageShellData, error) {
	route, ok := routeOf(r)
	if !ok {
		return PageShellData{}, errAppPageNotFound
	}
	page, _, err := makeRequirementsSurfaceUsing(s.records, requirementRoute{active: isRequirementsPath(r.URL.Path), storyID: r.PathValue("story"), criterionID: r.PathValue("criterion")}, makeRequirementStoryFacts)
	if err != nil {
		return PageShellData{}, err
	}
	merged := s.merged
	if id, found := strings.CutPrefix(r.URL.Path, reviewsIndexPath+"/"); found && merged[id] {
		merged = map[string]bool{}
		for other := range s.merged {
			merged[other] = other != id
		}
	}
	data := &pageData{Saga: s.document, Requirements: page, RequirementsMode: page.Active, ShellVersion: shellVersionFrom(s.receipt, s.selected.View.SourceCommit, merged), Opening: openingLabel(s.owner.rng), Comparing: !s.owner.rng.Observe(), EmbeddedDecks: len(s.document.DocumentationDecks()) > 0, ReviewSide: route.kind == "reviews", PlanSide: route.kind == "plans", DeckLabel: "Reviews"}
	if data.ReviewSide && data.Comparing {
		data.ReviewCodeHref, data.ReviewCoverageHref = "/api/code", "/api/coverage"
	}
	data.TermsMode = route.kind == "terms"
	if data.TermsMode {
		data.Terms = &termsPageView{}
		if id := r.PathValue("term"); id != "" {
			data.Terms.Term = &termView{ID: id}
		}
	}
	data.PageFeature = pageFeature(route, page, s.tests)
	if route.kind == "prototype" {
		for _, prototype := range s.prototypes.Prototypes {
			if prototype.Identity.ID == route.id {
				data.PageFeature = prototype.Feature
			}
		}
	}
	data.FeatureGrouping = featureGrouping(r, s.document)
	roadmapGrouping := featureCollectionGrouping(r, s.document, true)
	current, visual, err := s.board(s.metadata.Roles["erd"], "")
	if err != nil {
		return PageShellData{}, err
	}
	var selected *whiteboardView
	if route.kind == "whiteboard" {
		selected, _, err = s.board(route.id, r.URL.Query().Get("content_digest"))
	}
	if route.kind == "technical-area" && route.id == "erd" {
		selected = current
		if selector := r.URL.Query().Get("content_digest"); selector != "" {
			selected, visual, err = s.board("data-model", selector)
		}
	}
	if err != nil {
		return PageShellData{}, err
	}
	navBoard := current
	if selected != nil {
		data.Technical = &technicalPageView{Whiteboard: selected}
		if route.kind == "technical-area" && r.URL.Query().Get("content_digest") != "" {
			navBoard = selected
		}
	}
	technicalRows := technicalNavFacts(navBoard, visual)
	applyWhiteboardRoles(data.Technical, technicalRows, s.documents, s.metadata)
	overviewActive := ""
	switch {
	case data.TermsMode && data.Terms.Term != nil:
		overviewActive = data.Terms.Term.ID
	case data.TermsMode:
		overviewActive = "/terms"
	case route.kind != "overview":
		overviewActive = "-"
	}
	_, slideRoot := splitReportAndDeckSections(s.document.Section)
	finishNativeShellNavigation(data, r, route, appNavSources{document: s.document, requirements: s.records, page: page, quality: s.tests, prototypes: s.prototypes, decks: makeDeckNavTree(slideRoot), overviewActive: overviewActive, pageFeature: data.PageFeature, featureGrouping: data.FeatureGrouping, roadmapGrouping: roadmapGrouping, reviewSide: data.ReviewSide, planSide: data.PlanSide, mergedReviews: merged, technical: technicalRows})
	return CapturePageShell(data, s.theme)
}
