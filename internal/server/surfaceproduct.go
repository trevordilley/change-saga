package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/livingid"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

const SurfaceProductPage SurfaceKind = "product-page"

// ProductPageArgs is a finite native detail selection. Criterion identities
// remain separate from their story; no arbitrary query/header bag is admitted.
type ProductPageArgs struct {
	Kind                           DirectoryDetailKind
	ID, CriterionID, ContentDigest string
}

const ProductTest DirectoryDetailKind = "test"
const ProductPrototype DirectoryDetailKind = "prototype"
const ProductDesignSystem DirectoryDetailKind = "design-system"

func (a ProductPageArgs) path() string {
	switch a.Kind {
	case DirectoryStory:
		return requirementStoryHref(a.ID)
	case DirectoryCriterion:
		return requirementCriterionHref(a.ID, a.CriterionID)
	case DirectoryTerm:
		return termHref(a.ID)
	case DirectoryPersona:
		return personaHref(a.ID)
	case DirectoryFeature:
		return featureHref(a.ID)
	case DirectoryTheme:
		return featureThemeHref(a.ID)
	case ProductTest:
		return testCaseHref(a.ID)
	case ProductPrototype:
		return prototypeHref(a.ID)
	case ProductDesignSystem:
		return "/design-system"
	}
	return ""
}
func (a ProductPageArgs) canonicalSurfaceArgs() ([]byte, error) {
	if a.path() == "" {
		return nil, fmt.Errorf("unsupported product detail kind")
	}
	if a.Kind == ProductDesignSystem {
		if a.ID != "" {
			return nil, fmt.Errorf("design system has no record ID")
		}
	} else if !livingid.ValidID(a.ID) {
		return nil, fmt.Errorf("invalid product record ID")
	}
	if a.CriterionID != "" && !livingid.ValidID(a.CriterionID) {
		return nil, fmt.Errorf("invalid criterion identity")
	}
	if a.ContentDigest != "" && !currentrecord.ValidDigest(a.ContentDigest) {
		return nil, fmt.Errorf("prototype requires exact content digest")
	}
	if (a.Kind == DirectoryCriterion) != (a.CriterionID != "") {
		return nil, fmt.Errorf("criterion selection requires story and criterion")
	}
	if a.ContentDigest != "" && a.Kind != ProductPrototype {
		return nil, fmt.Errorf("saved selector applies only to prototype framing")
	}
	return json.Marshal(a)
}
func ProductPageRequest(args ProductPageArgs) SurfaceRequest {
	return SurfaceRequest{Kind: SurfaceProductPage, Representation: RepresentationCore, LogicalPath: args.path(), CanonicalArgs: args}
}

// ProductPageSources are callback-scoped native inputs. Code and prototype
// callbacks capture owned byte-affecting observations before Markdown or view
// projection. The accepted directory catalog supplies shared detail identities.
type ProductPageSources struct {
	PrototypeGitSource *currentrecord.GitSource
	Document           *saga.Saga
	Records            requirements.Document
	Quality            quality.Document
	Prototypes         prototypes.Document
	Details            *DirectoryDataset
	WhiteboardMetadata requirements.WhiteboardMetadata
	// RelatedReviews must be complete and nonnil for native footnote consumers.
	// A complete index with no matches explicitly represents empty metadata.
	RelatedReviews         *relatedReviewIndex
	CaptureCode            func(context.Context, []coderef.Reference, string) (CapturedCode, error)
	CapturePrototypeSource func(context.Context, prototypes.Prototype, prototypes.Revision) (prototypeSourceInputs, error)
}
type productPlan struct {
	ID, Title string
	Stories   []string
}
type productReview struct {
	Target  string
	Reviews []relatedReviewView
}
type productItemState struct {
	Target  string
	HasCode bool
}
type productEvidenceState struct {
	Current      bool
	ID           string
	StaleReasons []string
}
type productCode struct {
	ID   string
	Code CapturedCode
}
type productPrototypeSource struct {
	Revision string
	Inputs   prototypeSourceInputs
}

// Each capture is narrowed to the selected builder's consumed native records.
// There is no pageData snapshot, rendered prose, source OID or file locator.
type productRaw struct {
	RelationObservations []capturedAppRelationObservation
	Native               productRecordInputs
	Title                string
	Metadata             requirements.WhiteboardMetadata
	MetadataStored       bool
	Document             *saga.Saga
	Records              requirements.Document
	Quality              quality.Document
	Links                []directoryCapturedLink
	Sections             []directorySectionMetadata
	Fragments            []directoryFragmentMetadata
	Plans                []productPlan
	Reviews              []productReview
	Evidence             []productEvidenceState
	Items                []productItemState
	Prototype            *prototypes.Prototype
	Annotations          []prototypes.Annotation
	PrototypeSources     []productPrototypeSource
}
type ProductPageContent struct {
	args  ProductPageArgs
	raw   []byte
	code  []productCode
	reads []SurfaceRequest
}
type ProductDataset struct {
	pages        map[ProductPageArgs]ProductPageContent
	order        []ProductPageArgs
	sections     map[string]productSectionInputs
	sectionOrder []string
	sagaID       string
}

var _ PageShellContent = ProductPageContent{}
var _ ReadSurfaceCatalog = (*ProductDataset)(nil)

func CaptureProductDataset(ctx context.Context, s ProductPageSources) (*ProductDataset, error) {
	if s.Document == nil || s.Document.Section == nil || s.Details == nil || s.Document.Manifest.ID != s.Records.SagaID || s.Document.Manifest.ID != s.Quality.SagaID || s.Details.sagaID != s.Document.Manifest.ID {
		return nil, fmt.Errorf("product pages require paired native sources and accepted directory details")
	}
	if s.RelatedReviews != nil && s.RelatedReviews.incomplete {
		return nil, fmt.Errorf("complete product capture requires a complete related-review index")
	}
	d := &ProductDataset{pages: map[ProductPageArgs]ProductPageContent{}, sections: map[string]productSectionInputs{}, sagaID: s.Document.Manifest.ID}
	graph := productGraphCapture(s)
	add := func(a ProductPageArgs) error {
		if _, ok := d.pages[a]; ok {
			return nil
		}
		c, e := captureProductContentWithGraph(ctx, s, a, graph)
		if e != nil {
			return e
		}
		d.pages[a] = c
		d.order = append(d.order, a)
		return nil
	}
	if err := s.Details.EnumerateDirectoryDetails(ctx, func(sel DirectoryDetailSelection) error {
		switch sel.Kind {
		case DirectoryStory, DirectoryCriterion, DirectoryTerm, DirectoryPersona, DirectoryFeature, DirectoryTheme:
			a := ProductPageArgs{Kind: sel.Kind, ID: sel.ID, CriterionID: sel.CriterionID}
			if a.path() != sel.LogicalPath {
				return fmt.Errorf("product detail disagrees with native directory path")
			}
			return add(a)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	for _, t := range s.Quality.TestCases {
		if err := add(ProductPageArgs{Kind: ProductTest, ID: t.Identity.ID}); err != nil {
			return nil, err
		}
	}
	for _, p := range s.Prototypes.Prototypes {
		if err := add(ProductPageArgs{Kind: ProductPrototype, ID: p.Identity.ID}); err != nil {
			return nil, err
		}
		for _, rev := range p.Revisions {
			if digest := productPrototypeDigest(rev); digest != "" {
				if err := add(ProductPageArgs{Kind: ProductPrototype, ID: p.Identity.ID, ContentDigest: digest}); err != nil {
					return nil, err
				}
			}
		}
	}
	if err := add(ProductPageArgs{Kind: ProductDesignSystem}); err != nil {
		return nil, err
	}
	if err := d.captureSections(ctx, s.Document); err != nil {
		return nil, err
	}
	return d, ctx.Err()
}
func (d *ProductDataset) Content(request SurfaceRequest) (ProductPageContent, error) {
	if d == nil {
		return ProductPageContent{}, fmt.Errorf("missing product dataset")
	}
	a, ok := request.CanonicalArgs.(ProductPageArgs)
	if !ok || request.Kind != SurfaceProductPage || request.Representation != RepresentationCore || request.LogicalPath != a.path() {
		return ProductPageContent{}, fmt.Errorf("unsupported product detail selection")
	}
	if _, e := request.canonical(); e != nil {
		return ProductPageContent{}, e
	}
	c, ok := d.pages[a]
	if !ok {
		return ProductPageContent{}, &selectionError{status: 404, message: "unknown product record"}
	}
	c.raw = append([]byte{}, c.raw...)
	c.code = append([]productCode{}, c.code...)
	return c, nil
}
func (d *ProductDataset) EnumerateReadSurfaces(ctx context.Context, _ CapturedViewContext, yield func(CatalogSurface) error) error {
	if d == nil || yield == nil {
		return fmt.Errorf("product catalog requires dataset and visitor")
	}
	for _, a := range d.order {
		if e := ctx.Err(); e != nil {
			return e
		}
		if e := yield(CatalogSurface{Request: ProductPageRequest(a), Use: ReadSurfaceUtility}); e != nil {
			return e
		}
	}
	return ctx.Err()
}
func (d *ProductDataset) PageProducer(shell PageShellData) PageShellProducer {
	return d.PageProducerWithReads(func(context.Context, CapturedViewContext, ProductPageArgs) (PageShellData, error) { return shell, nil }, nil)
}

// captureReads declares only existing typed peer requests (for example totals).
// It never renders peers or begins source comparisons.
func (d *ProductDataset) PageProducerWithReads(shell func(context.Context, CapturedViewContext, ProductPageArgs) (PageShellData, error), captureReads func(context.Context, CapturedViewContext, ProductPageArgs) ([]SurfaceRequest, error)) PageShellProducer {
	return PageShellProducer{Capture: func(ctx context.Context, v CapturedViewContext, r SurfaceRequest, _ PageCapability) (PageShellCapture, error) {
		c, e := d.Content(r)
		if e != nil {
			return PageShellCapture{}, e
		}
		if shell == nil {
			return PageShellCapture{}, fmt.Errorf("product page requires native shell capture")
		}
		sh, e := shell(ctx, v, c.args)
		if e != nil {
			return PageShellCapture{}, e
		}
		if sh.SagaID != d.sagaID {
			return PageShellCapture{}, fmt.Errorf("product shell identity differs")
		}
		// Reuse the shell-only ownership boundary; no content builder runs here.
		var title productRaw
		if e = json.Unmarshal(c.raw, &title); e != nil {
			return PageShellCapture{}, e
		}
		sh.PageTitle = title.Title
		owned, e := CapturePageShell(&pageData{Saga: &saga.Saga{Manifest: saga.Manifest{ID: sh.SagaID, Title: sh.SagaTitle}}, Opening: sh.Opening, Comparing: sh.Comparing, EmbeddedDecks: sh.EmbeddedDecks, ReviewDeck: sh.ReviewDeck, ReviewSide: sh.ReviewSide, PlanSide: sh.PlanSide, DeckLabel: sh.DeckLabel, ReviewCodeHref: sh.ReviewCodeHref, ReviewCoverageHref: sh.ReviewCoverageHref, ShellVersion: sh.ShellVersion, PageTitle: sh.PageTitle, Nav: sh.Nav}, sh.Theme)
		if e != nil {
			return PageShellCapture{}, e
		}
		var reads []SurfaceRequest
		if captureReads != nil {
			reads, e = captureReads(ctx, v, c.args)
			if e != nil {
				return PageShellCapture{}, e
			}
		}
		return PageShellCapture{Shell: owned, Content: c, Dependencies: reads}, nil
	}}
}
func (c ProductPageContent) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	values := []fragmentcache.InputValue{{Name: "native-product-v1", Value: c.raw}}
	for _, code := range c.code {
		b, e := json.Marshal(code.Code.nativeRenderInputs())
		if e != nil {
			return nil, e
		}
		values = append(values, fragmentcache.InputValue{Name: "code/" + code.ID, Value: b})
	}
	return values, nil
}
func (c ProductPageContent) discoverPageReads(ctx context.Context, _ []byte) ([]SurfaceRequest, error) {
	return append([]SurfaceRequest{}, c.reads...), ctx.Err()
}
func (c ProductPageContent) decode() (productRaw, error) {
	var r productRaw
	e := json.Unmarshal(c.raw, &r)
	if e != nil {
		return r, e
	}
	r.Native.restore(&r)
	r.Metadata.Stored = r.MetadataStored
	restoreProductSections(r.Document, r.Sections, r.Fragments)
	for _, f := range r.Document.Features {
		for _, deck := range f.Decks {
			for _, slide := range deck.Slides {
				for _, item := range slide.Items {
					for _, st := range r.Items {
						if st.Target == item.Target {
							item.HasCode = st.HasCode
						}
					}
				}
			}
		}
	}
	for i := range r.Quality.TestCases {
		for j := range r.Quality.TestCases[i].Evidence {
			ev := &r.Quality.TestCases[i].Evidence[j]
			for _, st := range r.Evidence {
				if st.ID == ev.ID {
					ev.StaleReasons = st.StaleReasons
					ev.Current = st.Current
				}
			}
		}
	}
	return r, nil
}
func (c ProductPageContent) pageContent(ctx context.Context, cap PageCapability) (*pageData, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if cap != PageStaticReadOnly && cap != PageLiveReadOnly {
		return nil, fmt.Errorf("product page requires read-only capability")
	}
	r, e := c.decode()
	if e != nil {
		return nil, e
	}
	g, e := newAppGraphFromObservations(r.Document, r.Records, r.Quality, r.RelationObservations)
	if e != nil {
		return nil, e
	}
	g.capturedLinks = map[string]traceLink{}
	for _, l := range r.Links {
		g.capturedLinks[l.Target] = l.Link
	}
	data := &pageData{Saga: r.Document}
	code := func(id string, _ []coderef.Reference) []*termCodeView {
		for _, v := range c.code {
			if v.ID == id {
				return projectCapturedCode(v.Code)
			}
		}
		return nil
	}
	titles := map[string]string{}
	for _, s := range r.Records.Stories {
		if s.CurrentRevision != nil {
			titles["urn:change-saga:"+r.Records.SagaID+":story:"+s.Identity.ID] = s.CurrentRevision.Title
		}
	}
	plans := func(targets map[string]bool) []featureLinkView {
		out := []featureLinkView{}
		for _, p := range r.Plans {
			for _, s := range p.Stories {
				if targets[s] {
					out = append(out, featureLinkView{ID: p.ID, Title: p.Title, Href: planHref(p.ID)})
					break
				}
			}
		}
		return out
	}
	switch c.args.Kind {
	case DirectoryStory, DirectoryCriterion:
		data.RequirementsMode = true
		data.Requirements, _, e = makeRequirementsSurface(r.Records, requirementRoute{active: true, storyID: c.args.ID, criterionID: c.args.CriterionID})
		if e == nil {
			g.decorateRequirements(data.Requirements)
			for _, s := range data.Requirements.Stories {
				s.Plans = plans(map[string]bool{s.Target: true})
			}
		}
	case DirectoryTerm:
		data.TermsMode = true
		data.Terms, e = makeTermDetail(r.Records, titles, c.args.ID, func(refs []coderef.Reference) []*termCodeView { return code("term", refs) })
	case DirectoryPersona:
		data.Persona, e = g.personaPage(c.args.ID)
	case DirectoryFeature:
		data.Feature, e = g.featurePage(c.args.ID)
		if e == nil {
			targets := map[string]bool{}
			for _, s := range r.Records.Stories {
				if s.Feature == c.args.ID {
					targets["urn:change-saga:"+r.Records.SagaID+":story:"+s.Identity.ID] = true
				}
			}
			data.Feature.Plans = plans(targets)
		}
	case DirectoryTheme:
		data.FeatureTheme, e = featureThemePage(r.Document, c.args.ID)
	case ProductTest:
		data.TestCase, e = makeTestCasePage(g, c.args.ID, code)
	case ProductPrototype:
		pd := prototypes.Document{SagaID: r.Document.Manifest.ID, Annotations: r.Annotations, Prototypes: []prototypes.Prototype{*r.Prototype}}
		data.Prototype, e = makePrototypePage(g, pd, pd.SagaID, c.args.ID, c.args.ContentDigest, func(_ prototypes.Prototype, rev prototypes.Revision) prototypeSourceInputs {
			for _, s := range r.PrototypeSources {
				if s.Revision == rev.ID {
					return s.Inputs
				}
			}
			return prototypeSourceInputs{PackageUnavailable: true}
		}, func(target, digest string) (*prototypes.Prototype, *prototypes.Revision, error) {
			p := pd.Find(c.args.ID)
			for i := range p.Revisions {
				if productPrototypeDigest(p.Revisions[i]) == digest {
					return p, &p.Revisions[i], nil
				}
			}
			return p, nil, fmt.Errorf("saved prototype unavailable")
		})
	case ProductDesignSystem:
		data.DesignSystemMode = true
		if r.Document.DesignSystem != nil {
			data.DesignSystem = makeSectionView(r.Document.DesignSystem, viewScope{}.shell())
		}
	}
	if e != nil {
		return nil, e
	}
	index := &relatedReviewIndex{byRecord: map[string][]relatedReviewView{}}
	for _, v := range r.Reviews {
		index.byRecord[v.Target] = v.Reviews
	}
	attachRelatedReviews(index, data)
	if len(r.Records.Deprecations) > 0 {
		q := url.Values{"page": {c.args.path()}}
		data.PageDeprecations = makeDeprecationDirectoryPage(r.Records, g, r.Metadata, q, false).Total
		data.PageDeprecationsHref = "/deprecations?" + q.Encode()
	}
	data.PageTitle = pageTitle(data)
	return data, ctx.Err()
}

func productSelectedLinks(graph *appGraph, targets map[string]bool) []directoryCapturedLink {
	var out []directoryCapturedLink
	for target := range targets {
		out = append(out, directoryCapturedLink{Target: target, Link: graph.link(target)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Target < out[j].Target })
	return out
}
