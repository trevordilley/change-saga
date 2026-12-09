package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

const SurfacePlanPage SurfaceKind = "plan-page"

// PlanPageArgs is the closed native page selection. Filters do not become an
// open query catalog; delivered Plans have the native two directory selections.
type PlanPageArgs struct {
	Plan, Section, Task string
	ShowDelivered       bool
}

func (a PlanPageArgs) canonicalSurfaceArgs() ([]byte, error) {
	for _, id := range []string{a.Plan, a.Task} {
		if strings.TrimSpace(id) != id || strings.ContainsAny(id, "/\\\x00\r\n") {
			return nil, fmt.Errorf("invalid Plan/Task ID")
		}
	}
	if a.Plan == "" {
		if a.Section != "" || a.Task != "" {
			return nil, fmt.Errorf("Plan index cannot select a section")
		}
	} else {
		if a.ShowDelivered {
			return nil, fmt.Errorf("delivered filter is only for the Plan index")
		}
		switch a.Section {
		case "", "assumptions", "data-model", "walkthrough", "tasks":
		default:
			return nil, fmt.Errorf("unknown Plan section")
		}
		if a.Task != "" && a.Section != "tasks" {
			return nil, fmt.Errorf("Task requires tasks section")
		}
	}
	return json.Marshal(a)
}
func PlanPageRequest(args PlanPageArgs) SurfaceRequest {
	path := plansIndexPath
	if args.Plan != "" {
		path = planHref(args.Plan)
		if args.Section != "" {
			path += "/" + args.Section
		}
		if args.Task != "" {
			path = taskHref(args.Plan, args.Task)
		}
	}
	return SurfaceRequest{Kind: SurfacePlanPage, Representation: RepresentationCore, LogicalPath: path, CanonicalArgs: args}
}

// ErrPlanPageNotFound lets route adapters retain native 404 for unknown IDs.
var ErrPlanPageNotFound = errors.New("Plan page not found")

// PlanComparisonMetadata is an already captured native comparison projection.
// nil is unavailable; a non-nil empty value is a successful native empty answer.
// Capture never starts a source comparison to manufacture this metadata.
type PlanComparisonMetadata struct {
	PlanID    string
	Failure   string
	Reviews   []planReviewLink
	Rows      []planComparisonRow
	Unplanned []planReviewSlide
}

func CapturePlanComparisonMetadata(document *saga.Saga, plan *saga.Plan, merged map[string]bool) PlanComparisonMetadata {
	reviews, rows, unplanned := planComparisonFor(document, plan, planReady(plan), merged)
	return PlanComparisonMetadata{PlanID: plan.ID, Reviews: reviews, Rows: rows, Unplanned: unplanned}
}

// PlanDataset is owned raw native family input, not a second renderer/store.
// Normal PageShellProducer and SurfacePreparer own projection and persistence.
type PlanDataset struct {
	sagaID          string
	pages           map[string][]byte
	selections      []PlanPageArgs
	reads           map[string][]SurfaceRequest
	missingMetadata map[string]string
}
type PlanPageContent struct {
	args  PlanPageArgs
	raw   []byte
	reads []SurfaceRequest
}

var _ PageShellContent = PlanPageContent{}
var _ ReadSurfaceCatalog = (*PlanDataset)(nil)

func planSelectionKey(args PlanPageArgs) string { data, _ := json.Marshal(args); return string(data) }
func (d *PlanDataset) Content(request SurfaceRequest) (PlanPageContent, error) {
	args, ok := request.CanonicalArgs.(PlanPageArgs)
	if !ok || request.Kind != SurfacePlanPage || request.Representation != RepresentationCore || request.LogicalPath != PlanPageRequest(args).LogicalPath {
		return PlanPageContent{}, fmt.Errorf("unsupported Plan selection")
	}
	if _, err := request.canonical(); err != nil {
		return PlanPageContent{}, err
	}
	key := planSelectionKey(args)
	if d == nil || d.pages[key] == nil {
		return PlanPageContent{}, ErrPlanPageNotFound
	}
	if reason := d.missingMetadata[key]; reason != "" {
		return PlanPageContent{}, fmt.Errorf("Plan %s: %s", args.Plan, reason)
	}
	return PlanPageContent{args: args, raw: append([]byte{}, d.pages[key]...), reads: append([]SurfaceRequest{}, d.reads[key]...)}, nil
}
func (c PlanPageContent) preparesSurfaceInputs() bool {
	return c.args.Task != "" || c.args.Section == "tasks" || c.args.Section == "walkthrough"
}
func (c PlanPageContent) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	values := []fragmentcache.InputValue{{Name: "native-plan-v1", Value: append([]byte{}, c.raw...)}}
	if !c.preparesSurfaceInputs() {
		return values, nil
	}
	var raw planPageInputs
	if err := json.Unmarshal(c.raw, &raw); err != nil {
		return nil, err
	}
	units, err := describePlanTaskEssays(context.Background(), raw.Plan)
	if err != nil {
		return nil, err
	}
	dependency, err := planTaskEssayDependencies(units)
	if err != nil {
		return nil, err
	}
	return append(values, dependency), nil
}
func (c PlanPageContent) discoverPageReads(ctx context.Context, _ []byte) ([]SurfaceRequest, error) {
	return append([]SurfaceRequest{}, c.reads...), ctx.Err()
}
func (d *PlanDataset) EnumerateReadSurfaces(ctx context.Context, _ CapturedViewContext, yield func(CatalogSurface) error) error {
	if d == nil {
		return fmt.Errorf("Plan catalog requires owned inputs")
	}
	for _, args := range d.selections {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := yield(CatalogSurface{Request: PlanPageRequest(args), Use: ReadSurfaceUtility}); err != nil {
			return err
		}
	}
	return ctx.Err()
}
func (d *PlanDataset) PageProducer(shell PageShellData) PageShellProducer {
	return d.PageProducerFor(func(context.Context, CapturedViewContext, PlanPageArgs) (PageShellData, error) { return shell, nil })
}

// The caller supplies the already captured shell for this native selection.
// No HTTP recording or opaque pageData.Reviews is captured as an input.
func (d *PlanDataset) PageProducerFor(capture func(context.Context, CapturedViewContext, PlanPageArgs) (PageShellData, error)) PageShellProducer {
	return PageShellProducer{Capture: func(ctx context.Context, view CapturedViewContext, request SurfaceRequest, _ PageCapability) (PageShellCapture, error) {
		content, err := d.Content(request)
		if err != nil {
			return PageShellCapture{}, err
		}
		if capture == nil {
			return PageShellCapture{}, fmt.Errorf("Plan requires captured native shell")
		}
		shell, err := capture(ctx, view, content.args)
		if err != nil {
			return PageShellCapture{}, err
		}
		if shell.SagaID != d.sagaID {
			return PageShellCapture{}, fmt.Errorf("Plan shell must share captured Saga identity")
		}
		// Detach navigation/theme exactly as the common capture does for live shells.
		encoded, err := json.Marshal(shell)
		if err != nil {
			return PageShellCapture{}, err
		}
		var owned PageShellData
		if err := json.Unmarshal(encoded, &owned); err != nil {
			return PageShellCapture{}, err
		}
		var raw planPageInputs
		if err := json.Unmarshal(content.raw, &raw); err != nil {
			return PageShellCapture{}, err
		}
		// inShell writes these native route headers for full and HX responses;
		// the core is the same route's read-only content projection.
		owned.Response = &PageShellResponseMetadata{Status: http.StatusOK, MediaType: "text/html; charset=utf-8", CacheControl: fragmentcache.CacheNoStore}
		owned.PlanSide, owned.ReviewSide = true, false
		owned.DeckLabel, owned.ReviewDeck = "Plan", false
		switch {
		case content.args.Plan == "":
			owned.DeckLabel, owned.PageTitle = "Plans", "Plans"
		case content.args.Task != "":
			owned.PageTitle = raw.Plan.FindTask(content.args.Task).Title
		default:
			owned.PageTitle = raw.Plan.Title
			switch content.args.Section {
			case "assumptions":
				owned.PageTitle += " assumptions and expectations"
			case "data-model":
				owned.PageTitle += " data model"
			case "tasks":
				owned.PageTitle += " work plan"
			case "walkthrough":
				owned.DeckLabel, owned.ReviewDeck = "Walkthrough", len(raw.Plan.Deck.Slides) > 0
			}
		}
		return PageShellCapture{Shell: owned, Content: content}, ctx.Err()
	}}
}

func (c PlanPageContent) pageContent(ctx context.Context, capability PageCapability) (*pageData, error) {
	return c.pageContentWithEssays(ctx, capability, nil)
}

func (c PlanPageContent) pageContentWithEssays(ctx context.Context, capability PageCapability, wrapEssay func(SurfaceProducer) SurfaceProducer) (*pageData, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if capability != PageStaticReadOnly && capability != PageLiveReadOnly {
		return nil, fmt.Errorf("Plan requires read-only capability")
	}
	var raw planPageInputs
	if err := json.Unmarshal(c.raw, &raw); err != nil {
		return nil, err
	}
	document := &saga.Saga{Manifest: raw.Manifest, Plans: raw.Plans}
	name := "plan-index"
	var view any
	if c.args.Plan == "" {
		view = planIndexView{Directory: plansDirectory(document, raw.Stories, "", c.args.ShowDelivered)}
	} else {
		plan := raw.Plan
		ready := planReady(plan)
		var essays map[string]template.HTML
		if c.preparesSurfaceInputs() {
			var err error
			essays, err = preparePlanTaskEssays(ctx, plan, wrapEssay)
			if err != nil {
				return nil, err
			}
		}
		if c.args.Task != "" {
			name = "task-page"
			view = makeTaskPageViewWithEssays(plan, plan.FindTask(c.args.Task), raw.Stories, ready, raw.SagaName, essays)
		} else {
			page := makePlanPageView(document, plan, raw.Stories, ready, PlanPageRequest(c.args).LogicalPath)
			view = page
			switch c.args.Section {
			case "":
				name = "plan-overview"
				fillPlanOverview(page)
				if raw.Comparison != nil {
					page.Reviews = raw.Comparison.Reviews
				}
			case "assumptions":
				name = "plan-assumptions"
				fillPlanAssumptions(page, ready)
			case "data-model":
				name = "plan-data-model"
				var err error
				page.Model, err = makePlanModelView(plan, raw.modelSource)
				if err != nil {
					return nil, err
				}
			case "walkthrough":
				name = "plan-page"
				fillPlanWalkthroughWithEssays(page, raw.Stories, ready, planSlidesWith(plan, raw.Stories, ready, raw.slideVisual), essays)
				if raw.Comparison != nil {
					page.Reviews = raw.Comparison.Reviews
				}
			case "tasks":
				name = "plan-tasks"
				page.TaskBoard = planTaskBoardWithEssays(plan, raw.Stories, ready, nil, essays)
				if raw.Comparison != nil {
					page.Reviews, page.Comparison, page.Unplanned = raw.Comparison.Reviews, raw.Comparison.Rows, raw.Comparison.Unplanned
				}
			default:
				return nil, fmt.Errorf("unknown native Plan projection")
			}
		}
	}
	body, err := renderNativeReviewBody(name, view)
	if err != nil {
		return nil, err
	}
	return &pageData{Saga: document, Reviews: body}, ctx.Err()
}

// Route adapters can use this without interpreting error text.
func planPageErrorStatus(err error) int {
	if errors.Is(err, ErrPlanPageNotFound) {
		return http.StatusNotFound
	}
	return http.StatusInternalServerError
}
