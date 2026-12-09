package server

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/twentyideas/changesaga/internal/saga"
	"strings"
)

// ReviewDeprecationRead is an actual native /api/deprecations selection. The
// compact endpoint has no accepted producer yet. Retain this explicit seam for
// route-manifest assembly, rather than substituting directory HTML or inventing
// a future SurfaceKind. These needs do not assert dependency closure.
type ReviewDeprecationRead struct {
	Target, Reference string
	Children          bool
}

func (ReviewDeprecationRead) LogicalPath() string { return "/api/deprecations" }
func (ReviewDeprecationRead) Compact() bool       { return true }
func (c ReviewPageContent) DeprecationReadNeeds() ([]ReviewDeprecationRead, error) {
	var raw reviewPageRaw
	if err := json.Unmarshal(c.raw, &raw); err != nil {
		return nil, err
	}
	var needs []ReviewDeprecationRead
	if raw.Review != nil && raw.Review.Deck != nil {
		for _, s := range raw.Review.Deck.Slides {
			needs = append(needs, ReviewDeprecationRead{Target: s.Target, Children: true})
		}
	}
	return needs, nil
}
func (d *ReviewDataset) DeprecationReadNeeds(request SurfaceRequest) ([]ReviewDeprecationRead, error) {
	if request.Kind == SurfaceReviewPage {
		c, err := d.Content(request)
		if err != nil {
			return nil, err
		}
		return c.DeprecationReadNeeds()
	}
	spec, err := d.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		return nil, err
	}
	a := request.CanonicalArgs.(ReviewPageArgs)
	if a.Part != "item-diffs" {
		return nil, nil
	}
	var raw reviewItemRaw
	if err := json.Unmarshal(spec.OwnedInputs.(reviewReadInputs).Raw, &raw); err != nil {
		return nil, err
	}
	var needs []ReviewDeprecationRead
	seen := map[string]bool{}
	// All finite referenced paths are known without rendering a diff or parsing
	// HTML. More than one offset may share a compact read; the assembler dedups.
	for _, entry := range raw.References {
		path := entry.Reference.Path
		if entry.Resolution.Current() {
			path = entry.Resolution.Location.Path
		}
		reference := raw.Range.HeadOID + ":" + path
		if !seen[reference] {
			seen[reference] = true
			needs = append(needs, ReviewDeprecationRead{Reference: reference})
		}
	}
	return needs, nil
}

// Capture a peer's real request at the read seam after it exists. Native bytes
// stay unchanged; dependency registration works on both cache hits and misses.
func (d *ReviewDataset) PageProducerWithReads(capture func(context.Context, CapturedViewContext, ReviewPageArgs) (PageShellData, error), reads func(context.Context, CapturedViewContext, ReviewPageArgs, []ReviewDeprecationRead) ([]SurfaceRequest, error)) PageShellProducer {
	producer := d.PageProducerFor(capture)
	base := producer.Capture
	producer.Capture = func(ctx context.Context, view CapturedViewContext, request SurfaceRequest, capability PageCapability) (PageShellCapture, error) {
		captured, err := base(ctx, view, request, capability)
		if err != nil {
			return PageShellCapture{}, err
		}
		if reads == nil {
			return captured, nil
		}
		content, ok := captured.Content.(ReviewPageContent)
		if !ok {
			return PageShellCapture{}, fmt.Errorf("invalid native review content")
		}
		needs, err := content.DeprecationReadNeeds()
		if err != nil {
			return PageShellCapture{}, err
		}
		peer, err := reads(ctx, view, content.args, needs)
		if err != nil {
			return PageShellCapture{}, err
		}
		for _, request := range peer {
			if _, err := request.canonical(); err != nil {
				return PageShellCapture{}, err
			}
		}
		captured.Dependencies = append(captured.Dependencies, peer...)
		return captured, ctx.Err()
	}
	return producer
}

// Async caller-read composition follows the same seam as page shells. The
// returned producer owns no second cache and delegates native body projection.
func (d *ReviewDataset) ReadProducerWithReads(capture func(context.Context, CapturedViewContext, SurfaceRequest, []ReviewDeprecationRead) ([]SurfaceRequest, error)) SurfaceProducer {
	return reviewReadProducer{ReviewDataset: d, capture: capture}
}

type reviewReadProducer struct {
	*ReviewDataset
	capture func(context.Context, CapturedViewContext, SurfaceRequest, []ReviewDeprecationRead) ([]SurfaceRequest, error)
}

func (p reviewReadProducer) DescribeSurface(ctx context.Context, view CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	spec, err := p.ReviewDataset.DescribeSurface(ctx, view, request)
	if err != nil {
		return SurfaceSpec{}, err
	}
	if p.capture == nil {
		return spec, nil
	}
	needs, err := p.DeprecationReadNeeds(request)
	if err != nil {
		return SurfaceSpec{}, err
	}
	reads, err := p.capture(ctx, view, request, needs)
	if err != nil {
		return SurfaceSpec{}, err
	}
	return NewSurfaceSpec(request, spec.OwnedInputs, spec.Renderer, append(spec.Dependencies, reads...))
}

func reviewRecordRequest(document *saga.Saga, record string) SurfaceRequest {
	if plan := saga.PlanIDOf(record); plan != "" {
		a := PlanPageArgs{Plan: plan}
		if _, task, ok := strings.Cut(record, ":task:"); ok {
			a.Section, a.Task = "tasks", task
		}
		return PlanPageRequest(a)
	}
	prefix := "urn:change-saga:" + document.Manifest.ID + ":"
	if id, ok := strings.CutPrefix(record, prefix+"story:"); ok {
		return ProductPageRequest(ProductPageArgs{Kind: DirectoryStory, ID: id})
	}
	if id, ok := strings.CutPrefix(record, prefix+"term:"); ok && !strings.Contains(id, ":") {
		return ProductPageRequest(ProductPageArgs{Kind: DirectoryTerm, ID: id})
	}
	// The native fallback is a root-page anchor, not an invented detail route.
	return DirectoryPageRequest("/", "")
}
