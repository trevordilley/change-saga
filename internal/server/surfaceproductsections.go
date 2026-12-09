package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

const SurfaceProductSection SurfaceKind = "product-section"

type ProductSectionArgs struct{ Target string }

func (a ProductSectionArgs) canonicalSurfaceArgs() ([]byte, error) {
	return NarrativeArgs{Target: a.Target}.canonicalSurfaceArgs()
}
func ProductSectionRequest(target string) SurfaceRequest {
	return SurfaceRequest{Kind: SurfaceProductSection, Representation: RepresentationCore, LogicalPath: "/api/section", CanonicalArgs: ProductSectionArgs{Target: target}}
}

type productSectionInputs struct {
	Raw   []byte
	Reads []SurfaceRequest
}

func (i productSectionInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	// v2 includes native no-store response metadata; v1 descriptors omitted it.
	return []fragmentcache.InputValue{{Name: "native-section-v2", Value: i.Raw}}, nil
}

type ProductSectionProducer struct {
	Dataset *ProductDataset
	// CaptureReads declares accepted peer requests only. Nonordinary fragment
	// HTML wrappers remain explicit caller-owned needs; asset bytes do not supply
	// the /api/fragment response. No renderer or source comparison runs here.
	CaptureReads func(context.Context, CapturedViewContext, ProductSectionArgs, []ProductFragmentWrapperNeed) ([]SurfaceRequest, error)
}

var _ SurfaceProducer = ProductSectionProducer{}
var _ ReadSurfaceCatalog = ProductSectionProducer{}

func (p ProductSectionProducer) DescribeSurface(ctx context.Context, view CapturedViewContext, r SurfaceRequest) (SurfaceSpec, error) {
	if e := ctx.Err(); e != nil {
		return SurfaceSpec{}, e
	}
	a, ok := r.CanonicalArgs.(ProductSectionArgs)
	if !ok || r.Kind != SurfaceProductSection || r.Representation != RepresentationCore || r.LogicalPath != "/api/section" {
		return SurfaceSpec{}, fmt.Errorf("unsupported native section selection")
	}
	if p.Dataset == nil {
		return SurfaceSpec{}, fmt.Errorf("missing product dataset")
	}
	i, ok := p.Dataset.sections[a.Target]
	if !ok {
		return SurfaceSpec{}, &selectionError{status: 404, message: "unknown section"}
	}
	var reads []SurfaceRequest
	if p.CaptureReads != nil {
		needs, e := i.fragmentWrapperNeeds()
		if e != nil {
			return SurfaceSpec{}, e
		}
		reads, e = p.CaptureReads(ctx, view, a, needs)
		if e != nil {
			return SurfaceSpec{}, e
		}
	}
	return NewSurfaceSpec(r, i, narrativeRenderer(), reads)
}
func (p ProductSectionProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if e := ctx.Err(); e != nil {
		return SurfaceResponse{}, e
	}
	i, ok := spec.OwnedInputs.(productSectionInputs)
	if !ok || spec.Kind != SurfaceProductSection || spec.Representation != RepresentationCore {
		return SurfaceResponse{}, fmt.Errorf("invalid section inputs")
	}
	var r productRaw
	if e := json.Unmarshal(i.Raw, &r); e != nil {
		return SurfaceResponse{}, e
	}
	restoreProductSections(r.Document, r.Sections, r.Fragments)
	tmpl, e := newPageTemplate()
	if e != nil {
		return SurfaceResponse{}, e
	}
	var body bytes.Buffer
	if e = tmpl.ExecuteTemplate(&body, "section-body", makeSectionView(r.Document.Section, viewScope{}.shell())); e != nil {
		return SurfaceResponse{}, e
	}
	if e = validateImmutablePage(ctx, body.Bytes()); e != nil {
		return SurfaceResponse{}, e
	}
	return SurfaceResponse{Completion: SurfaceCompleted, Body: body.Bytes(), Status: 200, MediaType: "text/html; charset=utf-8", Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: fragmentcache.CacheNoStore}}}, ctx.Err()
}
func (p ProductSectionProducer) DiscoverReadDependencies(ctx context.Context, spec SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	i, ok := spec.OwnedInputs.(productSectionInputs)
	if !ok {
		return nil, fmt.Errorf("invalid section inputs")
	}
	return append([]SurfaceRequest{}, i.Reads...), ctx.Err()
}
func (p ProductSectionProducer) EnumerateReadSurfaces(ctx context.Context, _ CapturedViewContext, yield func(CatalogSurface) error) error {
	if p.Dataset == nil {
		return fmt.Errorf("missing product dataset")
	}
	for _, t := range p.Dataset.sectionOrder {
		if e := ctx.Err(); e != nil {
			return e
		}
		if e := yield(CatalogSurface{Request: ProductSectionRequest(t), Use: ReadSurfaceUtility}); e != nil {
			return e
		}
	}
	return ctx.Err()
}
func (d *ProductDataset) captureSections(ctx context.Context, document *saga.Saga) error {
	var walk func(*saga.Section) error
	walk = func(s *saga.Section) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		if s.Kind == "chapter" {
			doc := &saga.Saga{Manifest: saga.Manifest{ID: document.Manifest.ID}, Section: s}
			secs, frags := captureProductSections(doc)
			raw, e := json.Marshal(productRaw{Document: doc, Sections: secs, Fragments: frags})
			if e != nil {
				return e
			}
			reads := productNarrativeReads(doc)
			kept := reads[:0]
			for _, read := range reads {
				if a, ok := read.CanonicalArgs.(ProductSectionArgs); ok && a.Target == s.Target {
					continue
				}
				kept = append(kept, read)
			}
			d.sections[s.Target] = productSectionInputs{Raw: raw, Reads: kept}
			d.sectionOrder = append(d.sectionOrder, s.Target)
		}
		for _, child := range s.Children {
			if e := walk(child); e != nil {
				return e
			}
		}
		return nil
	}
	return walk(document.Section)
}
func productWalkSections(doc *saga.Saga, visit func(*saga.Section)) {
	var walk func(*saga.Section)
	walk = func(s *saga.Section) {
		if s == nil {
			return
		}
		visit(s)
		for _, child := range s.Children {
			walk(child)
		}
	}
	walk(doc.Section)
	walk(doc.Overview)
	walk(doc.DesignSystem)
	for _, f := range doc.Features {
		walk(f.Report)
		walk(f.Design)
	}
}
func captureProductSections(doc *saga.Saga) ([]directorySectionMetadata, []directoryFragmentMetadata) {
	var sections []directorySectionMetadata
	var fragments []directoryFragmentMetadata
	seen := map[string]bool{}
	productWalkSections(doc, func(s *saga.Section) {
		if seen[s.Target] {
			return
		}
		seen[s.Target] = true
		sections = append(sections, directorySectionMetadata{Target: s.Target, HasCode: s.HasCode})
		for _, f := range s.Fragments {
			m := directoryFragmentMetadata{Target: f.Target, HasCode: f.HasCode, Slide: f.SlideMeta}
			for _, item := range f.Landmarks {
				m.Items = append(m.Items, directoryItemMetadata{Target: item.Target, HasCode: item.HasCode, Item: item.ItemMeta})
			}
			fragments = append(fragments, m)
		}
	})
	return sections, fragments
}
func restoreProductSections(doc *saga.Saga, sections []directorySectionMetadata, fragments []directoryFragmentMetadata) {
	sm := map[string]bool{}
	fm := map[string]directoryFragmentMetadata{}
	for _, s := range sections {
		sm[s.Target] = s.HasCode
	}
	for _, f := range fragments {
		fm[f.Target] = f
	}
	productWalkSections(doc, func(s *saga.Section) {
		s.HasCode = sm[s.Target]
		for _, f := range s.Fragments {
			m := fm[f.Target]
			f.HasCode, f.SlideMeta = m.HasCode, m.Slide
			for i := range f.Landmarks {
				for _, item := range m.Items {
					if item.Target == f.Landmarks[i].Target {
						f.Landmarks[i].HasCode, f.Landmarks[i].ItemMeta = item.HasCode, item.Item
					}
				}
			}
		}
	})
}
func productNarrativeReads(doc *saga.Saga) []SurfaceRequest {
	var out []SurfaceRequest
	seen := map[string]bool{}
	add := func(key string, r SurfaceRequest) {
		if !seen[key] {
			seen[key] = true
			out = append(out, r)
		}
	}
	productWalkSections(doc, func(s *saga.Section) {
		if s.Kind == "chapter" {
			add("section:"+s.Target, ProductSectionRequest(s.Target))
		}
		if s.HasCode || len(s.Code) > 0 {
			add("code:"+s.Target, PinnedCodeSurfaceRequest("/api/target-code", PinnedCodeArgs{Target: s.Target}))
		}
		for _, f := range s.Fragments {
			if saga.IsOrdinaryNarrativeFragment(f) {
				add("fragment:"+f.Target, NarrativeSurfaceRequest(f.Target))
			}
		}
	})
	return out
}
func sortProductReviews(reviews []productReview) {
	sort.Slice(reviews, func(i, j int) bool { return reviews[i].Target < reviews[j].Target })
}
