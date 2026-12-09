package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"path"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/twentyideas/changesaga/internal/changeview"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

const SurfaceHistory SurfaceKind = "history-change"

type HistoryArgs struct{ Target string }

func (a HistoryArgs) canonicalSurfaceArgs() ([]byte, error) { return json.Marshal(a) }
func LayersSurfaceRequest() SurfaceRequest {
	return SurfaceRequest{Kind: SurfaceHistory, Representation: RepresentationAsync, LogicalPath: "/api/layers", CanonicalArgs: HistoryArgs{}}
}
func ChangeSurfaceRequest() SurfaceRequest {
	r := LayersSurfaceRequest()
	r.LogicalPath = "/api/change"
	return r
}
func HistorySurfaceRequest(target string) SurfaceRequest {
	r := LayersSurfaceRequest()
	r.LogicalPath = "/api/history"
	r.CanonicalArgs = HistoryArgs{Target: target}
	return r
}

// These are owned native facts, before any HTML or JSON response projection.
// Hints use the original current locator and are intentionally keyed.
type HistorySurfaceInputs struct {
	Range              gitdiff.Range
	Layers             *changeview.Layers
	History            *changeview.History
	Reviews            []savedReviewReportInputs
	AttributesIdentity string
	Visuals            []requirements.InventoryVisualInputs
	Pending            bool
	Provisional        bool
	readiness          SurfaceReadiness
}

func (i HistorySurfaceInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	b, e := json.Marshal(i)
	return []fragmentcache.InputValue{{Name: "native-history-change", Value: b}}, e
}

type HistorySurfaceProducer struct {
	Selected SelectedSnapshot
	Document *saga.Saga
	Template *template.Template
	// Coverage is the accepted native comparison owner shared with coverage.
	Coverage     *CoverageSurfaceProducer
	ReviewStates []CapturedReviewState
	native       *app // ordinary demand shares the producer/store, without selected roots
}

func NewSelectedHistorySurfaceProducer(selected SelectedSnapshot, document *saga.Saga, tmpl *template.Template, coverage *CoverageSurfaceProducer, states ...CapturedReviewState) *HistorySurfaceProducer {
	return &HistorySurfaceProducer{Selected: selected, Document: document, Template: tmpl, Coverage: coverage, ReviewStates: append([]CapturedReviewState(nil), states...)}
}

var _ SurfaceProducer = (*HistorySurfaceProducer)(nil)
var _ ReadSurfaceCatalog = (*HistorySurfaceProducer)(nil)

func (p *HistorySurfaceProducer) DescribeSurface(ctx context.Context, view CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	args, ok := request.CanonicalArgs.(HistoryArgs)
	if p == nil || !ok || request.Kind != SurfaceHistory || request.Representation != RepresentationAsync {
		return SurfaceSpec{}, fmt.Errorf("unsupported captured history surface")
	}
	if _, err := request.canonical(); err != nil {
		return SurfaceSpec{}, err
	}
	if p.native != nil {
		return p.describeLive(ctx, request, args)
	}
	if p.Document == nil {
		return SurfaceSpec{}, fmt.Errorf("history requires selected document")
	}
	if !reflect.DeepEqual(view, p.Selected.View) || view.SagaGitSource.Commit == "" {
		return SurfaceSpec{}, fmt.Errorf("history requires paired selected context")
	}
	selected := p.Selected
	if err := selected.ValidateSourceInputs(ctx); err != nil {
		return SurfaceSpec{}, err
	}
	rng := gitdiff.Range{Head: view.SourceCommit}
	if view.Snapshot.Comparison.Kind == fragmentcache.CommittedComparison {
		rng.Against, rng.Head = view.Snapshot.Comparison.Base, view.Snapshot.Comparison.Head
	}
	input := HistorySurfaceInputs{}
	switch request.LogicalPath {
	case "/api/history":
		if args.Target == "" {
			return SurfaceSpec{}, fmt.Errorf("target is required")
		}
		options := selected.HistoryOptions(p.Document)
		options.InventoryChecks = &input.Visuals
		history, err := changeview.NodeHistoryWithOptions(ctx, selected.SagaRoot, args.Target, options)
		if err != nil {
			return SurfaceSpec{}, err
		}
		input.History = &history
	case "/api/layers", "/api/change":
		input.Range, input.AttributesIdentity = rng, view.AttributesIdentity
		if args.Target != "" {
			return SurfaceSpec{}, fmt.Errorf("layers/change do not select a target")
		}
		if !rng.Observe() {
			if p.Coverage == nil || p.Coverage.Document != p.Document || p.Coverage.native.sourceDir != selected.SourceRoot {
				return SurfaceSpec{}, fmt.Errorf("history requires shared native comparison owner")
			}
			// Describe through the existing native coverage capture so readiness and
			// its effective Git context retain their accepted semantics.
			spec, err := p.Coverage.DescribeSurface(ctx, view, CoverageTotalsSurfaceRequest())
			if err != nil {
				return SurfaceSpec{}, err
			}
			native := spec.OwnedInputs.(CoverageSurfaceInputs)
			if native.Pending {
				input.Pending = true
				input.readiness = historyReadiness{Producer: p, View: view, Request: request, Native: native.readiness}
				return NewSurfaceSpec(request, input, narrativeRenderer(), nil)
			}
			if native.Provisional || native.Comparison == nil {
				return SurfaceSpec{}, fmt.Errorf("required comparison is not settled")
			}
			current := native.Comparison.snapshot()
			options := selected.ComparisonOptions(p.Document, current.changes, current.report)
			options.InventoryChecks = &input.Visuals
			layers, _, err := changeview.Open(ctx, options)
			if err != nil {
				return SurfaceSpec{}, err
			}
			input.Layers = &layers
			input.Visuals = append(input.Visuals, native.Comparison.Visuals...)
			input.AttributesIdentity = native.AttributesIdentity
			if request.LogicalPath == "/api/change" {
				for _, review := range p.Document.Reviews {
					report, _, err := captureSavedReviewReport(ctx, selected, p.Document, review, p.ReviewStates...)
					if err != nil {
						return SurfaceSpec{}, err
					}
					if matchingReview(report, layers.HeadOID) {
						input.Reviews = append(input.Reviews, captureFeedbackReport(report))
					}
				}
			}
		}
	default:
		return SurfaceSpec{}, fmt.Errorf("unsupported history route")
	}
	if err := selected.ValidateSourceInputs(ctx); err != nil {
		return SurfaceSpec{}, err
	}
	if _, err := historyInventoryVisualRequests(input.Visuals); err != nil {
		return SurfaceSpec{}, err
	}
	// Native values may refer to document slices; detach them before returning.
	data, err := json.Marshal(input)
	if err != nil {
		return SurfaceSpec{}, err
	}
	var owned HistorySurfaceInputs
	if err = json.Unmarshal(data, &owned); err != nil {
		return SurfaceSpec{}, err
	}
	return NewSurfaceSpec(request, owned, narrativeRenderer(), nil)
}

type historyReadiness struct {
	Producer *HistorySurfaceProducer
	View     CapturedViewContext
	Request  SurfaceRequest
	Native   SurfaceReadiness
}

func (r historyReadiness) AwaitSurface(ctx context.Context) (SurfaceSpec, error) {
	if r.Native == nil {
		return SurfaceSpec{}, fmt.Errorf("comparison has no native readiness")
	}
	if _, err := r.Native.AwaitSurface(ctx); err != nil {
		return SurfaceSpec{}, err
	}
	return r.Producer.DescribeSurface(ctx, r.View, r.Request)
}
func (p *HistorySurfaceProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	in, ok := spec.OwnedInputs.(HistorySurfaceInputs)
	if !ok {
		return SurfaceResponse{}, fmt.Errorf("history requires owned inputs")
	}
	response := SurfaceResponse{Completion: SurfaceCompleted, Status: 200, Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: "no-store"}}}
	if in.Pending {
		response.Completion = SurfacePending
		response.Status = 202
		response.MediaType = "text/plain; charset=utf-8"
		response.Body = []byte("Building review cache\n")
		response.Headers = append(response.Headers, fragmentcache.Header{Name: fragmentcache.HeaderRetryAfter, Value: "1"})
		response.Readiness = in.readiness
		return response, nil
	}
	for _, v := range in.Visuals {
		if err := v.ValidateRendered(); err != nil {
			return SurfaceResponse{}, err
		}
	}
	var body bytes.Buffer
	switch spec.LogicalPath {
	case "/api/layers":
		response.MediaType = "application/json"
		if err := json.NewEncoder(&body).Encode(nativeLayersResponse(in.Range, in.Layers)); err != nil {
			return SurfaceResponse{}, err
		}
	case "/api/change":
		if in.Range.Observe() {
			response.Status = http.StatusNotFound
			response.MediaType = "text/plain; charset=utf-8"
			body.WriteString("Observing has no change; open the Saga with --against to compare.\n")
			break
		}
		response.MediaType = "text/html; charset=utf-8"
		v := nativeChangeView(in.Layers)
		for _, report := range in.Reviews {
			v.Reviews = append(v.Reviews, reviewSummaryView{Report: report.native(), Href: reviewHref(report.ID), Matches: true})
		}
		if err := p.Template.ExecuteTemplate(&body, "change-view", v); err != nil {
			return SurfaceResponse{}, err
		}
	case "/api/history":
		response.MediaType = "text/html; charset=utf-8"
		if in.History == nil {
			return SurfaceResponse{}, fmt.Errorf("history is unavailable")
		}
		if err := p.Template.ExecuteTemplate(&body, "history-view", historyView{History: *in.History}); err != nil {
			return SurfaceResponse{}, err
		}
	default:
		return SurfaceResponse{}, fmt.Errorf("unsupported history route")
	}
	response.Body = body.Bytes()
	if in.Provisional {
		response.Completion = SurfaceFailed
		return response, fmt.Errorf("native comparison inputs are provisional")
	}
	return response, ctx.Err()
}
func (p *HistorySurfaceProducer) DiscoverReadDependencies(ctx context.Context, spec SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	in, ok := spec.OwnedInputs.(HistorySurfaceInputs)
	if !ok {
		return nil, fmt.Errorf("history requires owned native checks")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return historyInventoryVisualRequests(in.Visuals)
}
func (p *HistorySurfaceProducer) EnumerateReadSurfaces(ctx context.Context, view CapturedViewContext, yield func(CatalogSurface) error) error {
	if p == nil || p.Document == nil || yield == nil {
		return fmt.Errorf("history requires document and visitor")
	}
	if !reflect.DeepEqual(view, p.Selected.View) {
		return fmt.Errorf("history requires paired selected context")
	}
	if err := p.Selected.ValidateSourceInputs(ctx); err != nil {
		return err
	}
	for _, r := range []SurfaceRequest{LayersSurfaceRequest(), ChangeSurfaceRequest()} {
		if err := yield(CatalogSurface{Request: r, Use: ReadSurfaceUtility}); err != nil {
			return err
		}
	}
	var checks []requirements.InventoryVisualInputs
	targets, err := changeview.HistoryTargetsWithChecks(ctx, p.Selected.SagaRoot, p.Document, &checks, view.SagaGitSource)
	if err != nil {
		return err
	}
	requests, err := historyInventoryVisualRequests(checks)
	if err != nil {
		return err
	}
	for _, request := range requests {
		if err := yield(CatalogSurface{Request: request, Use: ReadSurfaceUtility}); err != nil {
			return err
		}
	}
	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := yield(CatalogSurface{Request: HistorySurfaceRequest(target), Use: ReadSurfaceUtility}); err != nil {
			return err
		}
	}
	return p.Selected.ValidateSourceInputs(ctx)
}

func originalReviewRecord(selected SelectedSnapshot, name string) (string, error) {
	relative, err := filepath.Rel(selected.SagaRoot, name)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return "", fmt.Errorf("review record outside selected Saga")
	}
	return path.Join(selected.View.SagaGitSource.SagaPath, filepath.ToSlash(relative)), nil
}
