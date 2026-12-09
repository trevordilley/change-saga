package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

const SurfaceReviewPage SurfaceKind = "review-page"
const SurfaceReviewRead SurfaceKind = "review-read"

// Closed native selection: details=all and archived=show are index selectors;
// item-diffs uses its actual target/offset contract, never a new cursor.
type ReviewPageArgs struct {
	Review, Part, Target     string
	DetailsAll, ShowArchived bool
	Offset                   int
}

func (a ReviewPageArgs) canonicalSurfaceArgs() ([]byte, error) {
	if strings.TrimSpace(a.Review) != a.Review || strings.ContainsAny(a.Review, "/\\\x00\r\n") || a.Offset < 0 {
		return nil, fmt.Errorf("invalid review selection")
	}
	if a.Review == "" {
		if a.Part != "" || a.Target != "" || a.Offset != 0 {
			return nil, fmt.Errorf("invalid review index selection")
		}
	} else {
		if a.DetailsAll || a.ShowArchived {
			return nil, fmt.Errorf("index filters on review")
		}
		switch a.Part {
		case "", "summary":
			if a.Target != "" || a.Offset != 0 {
				return nil, fmt.Errorf("invalid review page selection")
			}
		case "item-diffs":
			if a.Target == "" {
				return nil, fmt.Errorf("item target required")
			}
		default:
			return nil, fmt.Errorf("unknown review read")
		}
	}
	return json.Marshal(a)
}
func ReviewPageRequest(args ReviewPageArgs) SurfaceRequest {
	path := reviewsIndexPath
	kind, representation := SurfaceReviewPage, RepresentationCore
	if args.Review != "" {
		path += "/" + url.PathEscape(args.Review)
	}
	if args.Part != "" {
		path += "/" + args.Part
		kind, representation = SurfaceReviewRead, RepresentationAsync
	}
	return SurfaceRequest{Kind: kind, Representation: representation, LogicalPath: path, CanonicalArgs: args}
}
func reviewPageSelection(a ReviewPageArgs) string { b, _ := json.Marshal(a); return string(b) }

type ReviewDataset struct {
	sagaID     string
	pages      map[string][]byte
	reads      map[string][]SurfaceRequest
	selections []ReviewPageArgs
}
type ReviewPageContent struct {
	args  ReviewPageArgs
	raw   []byte
	reads []SurfaceRequest
}

var _ PageShellContent = ReviewPageContent{}
var _ SurfaceProducer = (*ReviewDataset)(nil)
var _ ReadSurfaceCatalog = (*ReviewDataset)(nil)

func (c ReviewPageContent) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	return []fragmentcache.InputValue{{Name: "native-review-reading-v1", Value: append([]byte{}, c.raw...)}}, nil
}
func (c ReviewPageContent) discoverPageReads(ctx context.Context, _ []byte) ([]SurfaceRequest, error) {
	return append([]SurfaceRequest{}, c.reads...), ctx.Err()
}
func (d *ReviewDataset) Content(request SurfaceRequest) (ReviewPageContent, error) {
	a, ok := request.CanonicalArgs.(ReviewPageArgs)
	if !ok || a.Part != "" || request.Kind != SurfaceReviewPage || request.Representation != RepresentationCore || request.LogicalPath != ReviewPageRequest(a).LogicalPath {
		return ReviewPageContent{}, fmt.Errorf("unsupported review page")
	}
	if _, err := request.canonical(); err != nil {
		return ReviewPageContent{}, err
	}
	if d == nil || d.pages[reviewPageSelection(a)] == nil {
		return ReviewPageContent{}, fmt.Errorf("review page not found")
	}
	return ReviewPageContent{args: a, raw: append([]byte{}, d.pages[reviewPageSelection(a)]...), reads: append([]SurfaceRequest{}, d.reads[reviewPageSelection(a)]...)}, nil
}
func (c ReviewPageContent) pageContent(ctx context.Context, capability PageCapability) (*pageData, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if capability != PageStaticReadOnly && capability != PageLiveReadOnly {
		return nil, fmt.Errorf("review requires readonly capability")
	}
	var raw reviewPageRaw
	if err := json.Unmarshal(c.raw, &raw); err != nil {
		return nil, err
	}
	document := &saga.Saga{Manifest: saga.Manifest{ID: raw.SagaID, Title: raw.SagaTitle}}
	name := "review-index"
	var view any
	if c.args.Review == "" {
		index := reviewIndexView{Saga: document, ReadOnly: true}
		for _, summary := range raw.Reviews {
			r := summary.Report.native()
			index.Reviews = append(index.Reviews, reviewSummaryView{Report: r, Href: reviewHref(r.ID), Matches: summary.Matches, DetailsHref: summary.DetailsHref})
		}
		finishReviewIndexView(&index, "", c.args.ShowArchived)
		view = index
	} else {
		if raw.Review == nil || raw.Review.Deck == nil {
			return nil, fmt.Errorf("review deck missing")
		}
		review := raw.Review.native()
		v := makeReviewPageView(document, review, raw.Report.native(), reviewPageOptions{
			openLines: raw.Review.OpenLineCounts,
			selections: func(item *saga.Item) int {
				for _, s := range raw.Review.Deck.Slides {
					for _, i := range s.Items {
						if i.Target == item.Target {
							return i.Selections
						}
					}
				}
				return 0
			},
			references: func(item *saga.Item) int {
				for _, s := range raw.Review.Deck.Slides {
					for _, i := range s.Items {
						if i.Target == item.Target {
							return i.References
						}
					}
				}
				return 0
			},
			comparing: raw.Comparing, snapshot: func(*saga.Slide) string { return "" }, checkpoint: func(*saga.Plan, string) *checkpointReviewView { return nil },
			visual: func(s *saga.Slide) (bool, string, slideNotes) {
				for _, saved := range raw.Review.Deck.Slides {
					if saved.Target == s.Target {
						aspect := ""
						if s.MediaType == "image/svg+xml" {
							aspect = svgAspectRatio(string(saved.Visual))
						}
						var source *diagram.Document
						if len(saved.Diagram) > 0 {
							decoded, err := diagram.Decode(saved.Diagram)
							if err == nil {
								source = &decoded
							}
						}
						return visualPaperBytes(s.MediaType, saved.Visual), aspect, slideNotesFromSource(source, domID(s.Target))
					}
				}
				return true, "", slideNotesFromSource(nil, domID(s.Target))
			},
		}).readingProjection(raw.Authors)
		v.Plans, v.Checkpoint = raw.Plans, raw.Checkpoint
		name, view = "review-page", v
	}
	body, err := renderNativeReviewBody(name, view)
	if err != nil {
		return nil, err
	}
	return &pageData{Saga: document, Reviews: body}, ctx.Err()
}
func (d *ReviewDataset) PageProducer(shell PageShellData) PageShellProducer {
	return d.PageProducerFor(func(context.Context, CapturedViewContext, ReviewPageArgs) (PageShellData, error) { return shell, nil })
}
func (d *ReviewDataset) PageProducerFor(capture func(context.Context, CapturedViewContext, ReviewPageArgs) (PageShellData, error)) PageShellProducer {
	return PageShellProducer{Capture: func(ctx context.Context, view CapturedViewContext, request SurfaceRequest, _ PageCapability) (PageShellCapture, error) {
		content, err := d.Content(request)
		if err != nil {
			return PageShellCapture{}, err
		}
		if capture == nil {
			return PageShellCapture{}, fmt.Errorf("review requires native captured shell")
		}
		shell, err := capture(ctx, view, content.args)
		if err != nil {
			return PageShellCapture{}, err
		}
		if shell.SagaID != d.sagaID {
			return PageShellCapture{}, fmt.Errorf("review shell identity mismatch")
		}
		var raw reviewPageRaw
		if err = json.Unmarshal(content.raw, &raw); err != nil {
			return PageShellCapture{}, err
		}
		shell.Response = &PageShellResponseMetadata{Status: http.StatusOK, MediaType: "text/html; charset=utf-8", CacheControl: fragmentcache.CacheNoStore}
		shell.ReviewSide, shell.PlanSide = true, false
		shell.ReviewDeck, shell.DeckLabel, shell.PageTitle = false, "Reviews", "Reviews"
		if raw.Review != nil {
			shell.ReviewDeck, shell.DeckLabel, shell.PageTitle = true, "Deck", reviewNavTitle(raw.Review.native())
			shell.ReviewCodeHref, shell.ReviewCoverageHref = reviewHref(content.args.Review)+"/code", reviewHref(content.args.Review)+"/coverage"
		}
		b, err := json.Marshal(shell)
		if err != nil {
			return PageShellCapture{}, err
		}
		var owned PageShellData
		if err = json.Unmarshal(b, &owned); err != nil {
			return PageShellCapture{}, err
		}
		return PageShellCapture{Shell: owned, Content: content}, ctx.Err()
	}}
}

type reviewReadInputs struct {
	Response PageShellResponseMetadata
	Raw      []byte
	Reads    []SurfaceRequest `json:"-"`
}

func (i reviewReadInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	encoded, err := json.Marshal(struct {
		Raw      []byte
		Response PageShellResponseMetadata
	}{i.Raw, i.Response})
	return []fragmentcache.InputValue{{Name: "native-review-read-v1", Value: encoded}}, err
}
func (d *ReviewDataset) DescribeSurface(ctx context.Context, _ CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	if d == nil {
		return SurfaceSpec{}, fmt.Errorf("review reads require captured dataset")
	}
	a, ok := request.CanonicalArgs.(ReviewPageArgs)
	if !ok || request.Kind != SurfaceReviewRead || request.Representation != RepresentationAsync || request.LogicalPath != ReviewPageRequest(a).LogicalPath {
		return SurfaceSpec{}, fmt.Errorf("unsupported review read")
	}
	if _, err := request.canonical(); err != nil {
		return SurfaceSpec{}, err
	}
	key := reviewPageSelection(a)
	raw := d.pages[key]
	if raw == nil {
		return SurfaceSpec{}, fmt.Errorf("review read not found")
	}
	return NewSurfaceSpec(request, reviewReadInputs{Response: PageShellResponseMetadata{Status: 200, MediaType: "text/html; charset=utf-8", CacheControl: fragmentcache.CacheNoStore}, Raw: append([]byte{}, raw...), Reads: append([]SurfaceRequest{}, d.reads[key]...)}, narrativeRenderer(), nil)
}
func (d *ReviewDataset) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	a, ok := spec.CanonicalArgs.(ReviewPageArgs)
	input, valid := spec.OwnedInputs.(reviewReadInputs)
	if !ok || !valid || spec.Kind != SurfaceReviewRead {
		return SurfaceResponse{}, fmt.Errorf("invalid review read inputs")
	}
	var body bytes.Buffer
	if a.Part == "summary" {
		var raw reviewPageReport
		if err := json.Unmarshal(input.Raw, &raw); err != nil {
			return SurfaceResponse{}, err
		}
		report := raw.native()
		update := reviewSummaryUpdate{Report: report, DetailsID: reviewDetailsID(report.ID)}
		update.Range, update.Decisions, update.OutOfDate = reviewDetailCells(report)
		if err := reviewTemplates.ExecuteTemplate(&body, "review-summary-update", update); err != nil {
			return SurfaceResponse{}, err
		}
	} else {
		var raw reviewItemRaw
		if err := json.Unmarshal(input.Raw, &raw); err != nil {
			return SurfaceResponse{}, err
		}
		v, err := raw.page(ctx, a.Offset)
		if err != nil {
			return SurfaceResponse{}, err
		}
		traceReviewDiff(ctx, reviewDiffTemplateProjection)
		if err = reviewTemplates.ExecuteTemplate(&body, "review-item-diffs", v); err != nil {
			return SurfaceResponse{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	if input.Response != (PageShellResponseMetadata{Status: 200, MediaType: "text/html; charset=utf-8", CacheControl: fragmentcache.CacheNoStore}) {
		return SurfaceResponse{}, fmt.Errorf("invalid native review response metadata")
	}
	return SurfaceResponse{Completion: SurfaceCompleted, Body: body.Bytes(), Status: input.Response.Status, MediaType: input.Response.MediaType, Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: input.Response.CacheControl}}}, nil
}
func (d *ReviewDataset) DiscoverReadDependencies(ctx context.Context, spec SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	input, ok := spec.OwnedInputs.(reviewReadInputs)
	if !ok {
		return nil, fmt.Errorf("invalid review reads")
	}
	return append([]SurfaceRequest{}, input.Reads...), ctx.Err()
}
