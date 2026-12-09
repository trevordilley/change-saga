package server

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/twentyideas/changesaga/internal/saga"
)

// ProductFragmentWrapperNeed identifies a native nonordinary fragment HTML
// wrapper that this family does not produce. It is not a SurfaceRequest and
// invents no producer kind. The route-manifest composition owner resolves it
// through an accepted peer adapter; authored asset bytes are a separate read.
type ProductFragmentWrapperNeed struct{ Target, MediaType string }

func (ProductFragmentWrapperNeed) LogicalPath() string { return "/api/fragment" }

// FragmentWrapperNeeds reports the remaining wrapper selections from owned
// metadata only. Ordinary narrative dependencies alone do not establish full
// native fragment closure for this page.
func (c ProductPageContent) FragmentWrapperNeeds() ([]ProductFragmentWrapperNeed, error) {
	var raw struct{ Document *saga.Saga }
	if e := json.Unmarshal(c.raw, &raw); e != nil {
		return nil, e
	}
	return productFragmentWrapperNeeds(raw.Document, c.reads)
}
func (i productSectionInputs) fragmentWrapperNeeds() ([]ProductFragmentWrapperNeed, error) {
	var raw struct{ Document *saga.Saga }
	if e := json.Unmarshal(i.Raw, &raw); e != nil {
		return nil, e
	}
	return productFragmentWrapperNeeds(raw.Document, i.Reads)
}
func productFragmentWrapperNeeds(document *saga.Saga, reads []SurfaceRequest) ([]ProductFragmentWrapperNeed, error) {
	if document == nil || document.Section == nil {
		return nil, fmt.Errorf("fragment wrapper needs require owned native metadata")
	}
	// Capture selected these ordinary native requests before authored JSON
	// could omit private slide/diagram/Item metadata. Preserve that selection
	// rather than reclassifying detached fragments by MIME alone.
	ordinary := map[string]bool{}
	for _, read := range reads {
		if args, ok := read.CanonicalArgs.(NarrativeArgs); ok && read.Kind == SurfaceNarrative {
			ordinary[args.Target] = true
		}
	}
	var needs []ProductFragmentWrapperNeed
	seen := map[string]bool{}
	productWalkSections(document, func(s *saga.Section) {
		for _, f := range s.Fragments {
			if !ordinary[f.Target] && !seen[f.Target] {
				seen[f.Target] = true
				needs = append(needs, ProductFragmentWrapperNeed{Target: f.Target, MediaType: f.MediaType})
			}
		}
	})
	return needs, nil
}

func (d *ProductDataset) SectionFragmentWrapperNeeds(request SurfaceRequest) ([]ProductFragmentWrapperNeed, error) {
	args, ok := request.CanonicalArgs.(ProductSectionArgs)
	if !ok || request.Kind != SurfaceProductSection || request.Representation != RepresentationCore || request.LogicalPath != "/api/section" {
		return nil, fmt.Errorf("unsupported native section selection")
	}
	if _, e := request.canonical(); e != nil {
		return nil, e
	}
	if d == nil {
		return nil, fmt.Errorf("missing product dataset")
	}
	input, ok := d.sections[args.Target]
	if !ok {
		return nil, &selectionError{status: 404, message: "unknown section"}
	}
	return input.fragmentWrapperNeeds()
}

// PageProducerWithFragmentReads extends the existing typed caller-read seam
// with explicit nonordinary wrapper needs. A nil adapter leaves those needs
// reportable and unresolved; it never substitutes an asset or guesses a kind.
func (d *ProductDataset) PageProducerWithFragmentReads(shell func(context.Context, CapturedViewContext, ProductPageArgs) (PageShellData, error), captureReads func(context.Context, CapturedViewContext, ProductPageArgs, []ProductFragmentWrapperNeed) ([]SurfaceRequest, error)) PageShellProducer {
	if captureReads == nil {
		return d.PageProducerWithReads(shell, nil)
	}
	return d.PageProducerWithReads(shell, func(ctx context.Context, view CapturedViewContext, args ProductPageArgs) ([]SurfaceRequest, error) {
		content, e := d.Content(ProductPageRequest(args))
		if e != nil {
			return nil, e
		}
		needs, e := content.FragmentWrapperNeeds()
		if e != nil {
			return nil, e
		}
		return captureReads(ctx, view, args, needs)
	})
}
