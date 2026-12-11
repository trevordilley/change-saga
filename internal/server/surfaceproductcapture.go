package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/semanticgraph"
)

// CaptureSelectedProductPages must run in ReadSelectedSnapshot's callback.
// The accepted directory dataset is shared with its index owner, never rebuilt.
// Related review facts must be supplied by the owner of that source analysis.
func CaptureSelectedProductPages(ctx context.Context, selected SelectedSnapshot, details *DirectoryDataset, related *relatedReviewIndex) (*ProductDataset, error) {
	sources, e := selectedProductSources(ctx, selected, details, related)
	if e != nil {
		return nil, e
	}
	return CaptureProductDataset(ctx, sources)
}

// CaptureSelectedProductPage captures one demand selection without resolving
// another record's code or prototype sources. All reads stay in the callback.
func CaptureSelectedProductPage(ctx context.Context, selected SelectedSnapshot, request SurfaceRequest, related *relatedReviewIndex) (ProductPageContent, error) {
	sources, e := selectedProductSources(ctx, selected, nil, related)
	if e != nil {
		return ProductPageContent{}, e
	}
	return CaptureProductPage(ctx, sources, request)
}
func selectedProductSources(ctx context.Context, selected SelectedSnapshot, details *DirectoryDataset, related *relatedReviewIndex) (ProductPageSources, error) {
	doc, v, e := saga.LoadNarrative(selected.SagaRoot)
	if e != nil {
		return ProductPageSources{}, e
	}
	if !v.Valid {
		return ProductPageSources{}, fmt.Errorf("selected product narrative is invalid")
	}
	records, e := requirements.LoadWithOptions(selected.SagaRoot, doc.Manifest.ID, requirements.LoadOptions{GitSource: &selected.View.SagaGitSource})
	if e != nil {
		return ProductPageSources{}, e
	}
	if e = semanticgraph.ProjectSlideCriterionLinks(doc, &records); e != nil {
		return ProductPageSources{}, e
	}
	tests, e := quality.Load(selected.SagaRoot)
	if e != nil {
		return ProductPageSources{}, e
	}
	ps, e := prototypes.Load(selected.SagaRoot, doc.Manifest.ID)
	if e != nil {
		return ProductPageSources{}, e
	}
	metadata, e := requirements.LoadWhiteboardMetadata(selected.SagaRoot, doc.Manifest.ID)
	if e != nil {
		return ProductPageSources{}, e
	}
	reader := &app{root: selected.SagaRoot, sourceDir: selected.SourceRoot, rng: gitdiff.Range{Head: selected.View.SourceCommit}}
	codeProducer := PinnedCodeSurfaceProducer{Document: doc, SourceRoot: selected.SourceRoot}
	return ProductPageSources{PrototypeGitSource: &selected.View.SagaGitSource, Document: doc, Records: records, Quality: tests, Prototypes: ps, Details: details, RelatedReviews: related, WhiteboardMetadata: metadata,
		CaptureCode: func(ctx context.Context, refs []coderef.Reference, subject string) (CapturedCode, error) {
			resolver, head, close, e := codeProducer.codeContext(ctx, selected.View)
			if e != nil {
				return CapturedCode{}, e
			}
			defer close()
			return captureCode(ctx, resolver, head, refs, subject, false, false, true)
		}, CapturePrototypeSource: func(ctx context.Context, p prototypes.Prototype, r prototypes.Revision) (prototypeSourceInputs, error) {
			return reader.capturePrototypeSourceAt(ctx, ps, p, r, selected.View.SourceCommit), ctx.Err()
		},
	}, nil
}

// CaptureProductPage owns one actual native detail input before projection.
// It does not require or rebuild index tables and cannot start a comparison.
func CaptureProductPage(ctx context.Context, s ProductPageSources, request SurfaceRequest) (ProductPageContent, error) {
	return captureProductPageWithGraph(ctx, s, request, productGraphCapture(s))
}
func captureProductPageWithGraph(ctx context.Context, s ProductPageSources, request SurfaceRequest, captureGraph func() (*appGraph, map[string]capturedAppRelationObservation)) (ProductPageContent, error) {
	a, ok := request.CanonicalArgs.(ProductPageArgs)
	if !ok || request.Kind != SurfaceProductPage || request.Representation != RepresentationCore || request.LogicalPath != a.path() {
		return ProductPageContent{}, fmt.Errorf("unsupported product detail selection")
	}
	if _, e := request.canonical(); e != nil {
		return ProductPageContent{}, e
	}
	if s.Document == nil || s.Document.Section == nil || s.Records.SagaID != s.Document.Manifest.ID || s.Quality.SagaID != s.Document.Manifest.ID {
		return ProductPageContent{}, fmt.Errorf("product page requires paired native sources")
	}
	content, e := captureProductContentWithGraph(ctx, s, a, captureGraph)
	if errors.Is(e, errRequirementNotFound) || errors.Is(e, errTermNotFound) || errors.Is(e, errAppPageNotFound) {
		return ProductPageContent{}, &selectionError{status: 404, message: "unknown product record"}
	}
	return content, e
}

// All pages in one capture observe the same native sources. Build their shared
// graph and currency receipts once, while the selected readers are alive. Only
// each page's consumed observations enter its owned inputs; the graph itself
// never escapes capture or becomes a process-wide cache.
func productGraphCapture(s ProductPageSources) func() (*appGraph, map[string]capturedAppRelationObservation) {
	return sync.OnceValues(func() (*appGraph, map[string]capturedAppRelationObservation) {
		graph, observations := captureAppGraph(s.Document, s.Records, s.Quality)
		byID := make(map[string]capturedAppRelationObservation, len(observations))
		for _, observation := range observations {
			byID[observation.Input.Relation.ID] = observation
		}
		return graph, byID
	})
}

func captureProductContent(ctx context.Context, s ProductPageSources, a ProductPageArgs) (ProductPageContent, error) {
	return captureProductContentWithGraph(ctx, s, a, productGraphCapture(s))
}

func captureProductContentWithGraph(ctx context.Context, s ProductPageSources, a ProductPageArgs, captureGraph func() (*appGraph, map[string]capturedAppRelationObservation)) (ProductPageContent, error) {
	if e := ctx.Err(); e != nil {
		return ProductPageContent{}, e
	}
	if _, e := a.canonicalSurfaceArgs(); e != nil {
		return ProductPageContent{}, e
	}
	id := s.Document.Manifest.ID
	r := productRaw{Document: &saga.Saga{Manifest: saga.Manifest{ID: id, Title: s.Document.Manifest.Title}, Classifications: s.Document.Classifications, Section: &saga.Section{}}, Records: requirements.Document{SagaID: id}, Quality: quality.Document{SagaID: id}}
	if a.Kind != DirectoryFeature && a.Kind != DirectoryTheme {
		r.Document.Classifications = applayout.Classifications{}
	}
	c := ProductPageContent{args: a}
	targets := map[string]bool{}
	relationTargets := map[string]bool{}
	reviewTargets := map[string]bool{}
	storyTarget := func(st requirements.Story) string { return "urn:change-saga:" + id + ":story:" + st.Identity.ID }
	addStory := func(st requirements.Story) {
		r.Records.Stories = append(r.Records.Stories, st)
		targets[storyTarget(st)] = true
	}
	addCriteria := func(st requirements.Story) {
		relationTargets[storyTarget(st)] = true
		if st.CurrentRevision != nil {
			for _, ac := range st.CurrentRevision.AcceptanceCriteria {
				relationTargets[storyTarget(st)+":criterion:"+ac.ID] = true
			}
		}
	}
	addCode := func(key string, refs []coderef.Reference, subject string) error {
		if len(refs) == 0 {
			return nil
		}
		if s.CaptureCode == nil {
			return fmt.Errorf("product detail %s requires owned native code capture", a.path())
		}
		value, e := s.CaptureCode(ctx, refs, subject)
		if e != nil {
			return e
		}
		if value.Provisional {
			return ErrPinnedCodeProvisional
		}
		c.code = append(c.code, productCode{ID: key, Code: value})
		return nil
	}
	// Feature metadata provides names, lifecycle presentation and extension links;
	// only the selected feature retains narrative/deck descriptors.
	addFeatures := func() {
		for _, f := range s.Document.Features {
			value := &saga.Feature{ID: f.ID, Title: f.Title, Target: f.Target, Plan: f.Plan}
			if a.Kind == DirectoryFeature && f.ID == a.ID {
				*value = *f
			}
			r.Document.Features = append(r.Document.Features, value)
		}
	}
	switch a.Kind {
	case DirectoryStory, DirectoryCriterion:
		// Native story ordinals and total counts depend on the complete story set.
		r.Records.Stories = s.Records.Stories
		r.Records.Features = s.Records.Features
		r.Records.Terms = s.Records.Terms
		r.Records.Citations = s.Records.Citations
		st := s.Records.FindStory(a.ID)
		if st == nil {
			return c, errRequirementNotFound
		}
		if a.Kind == DirectoryCriterion {
			found := false
			if st.CurrentRevision != nil {
				for _, ac := range st.CurrentRevision.AcceptanceCriteria {
					found = found || ac.ID == a.CriterionID
				}
			}
			if !found {
				return c, errRequirementNotFound
			}
		}
		addCriteria(*st)
		reviewTargets[storyTarget(*st)] = true
		if st.CurrentRevision != nil {
			targets[applayout.FeatureURN(id, st.Feature)] = true
			for _, p := range st.CurrentRevision.Personas {
				targets[p] = true
			}
			for _, ac := range st.CurrentRevision.AcceptanceCriteria {
				reviewTargets[storyTarget(*st)+":criterion:"+ac.ID] = true
			}
		}
	case DirectoryPersona:
		p := s.Records.FindPersona(a.ID)
		if p == nil {
			return c, errAppPageNotFound
		}
		r.Records.Personas = []requirements.Persona{*p}
		r.Records.Terms = s.Records.Terms
		target, _ := requirements.PersonaURN(id, a.ID)
		for _, st := range s.Records.Stories {
			if st.CurrentRevision != nil && contains(st.CurrentRevision.Personas, target) {
				addStory(st)
			}
		}
	case DirectoryTerm:
		t := s.Records.FindTerm(a.ID)
		if t == nil {
			return c, errTermNotFound
		}
		r.Records.Terms = []requirements.Term{*t}
		if t.CurrentRevision != nil {
			for _, other := range s.Records.Terms {
				urn, _ := requirements.TermURN(id, other.Identity.ID)
				if other.Identity.ID != t.Identity.ID && contains(t.CurrentRevision.Records, urn) {
					r.Records.Terms = append(r.Records.Terms, other)
				}
			}
		}
		r.Records.Personas = s.Records.Personas
		r.Records.Features = s.Records.Features
		if rev := t.CurrentRevision; rev != nil {
			for _, st := range s.Records.Stories {
				if contains(rev.Stories, storyTarget(st)) {
					addStory(st)
				}
			}
			if e := addCode("term", rev.Code, "term"); e != nil {
				return c, e
			}
		}
	case DirectoryFeature:
		addFeatures()
		r.Records.Features = s.Records.Features
		found := false
		for _, f := range s.Document.Features {
			if f.ID == a.ID {
				found = true
				reviewTargets[f.Target] = true
				for _, d := range f.Decks {
					for _, slide := range d.Slides {
						targets[slide.Target] = true
					}
				}
			}
		}
		if !found {
			return c, errAppPageNotFound
		}
		for _, st := range s.Records.Stories {
			if st.Feature == a.ID {
				addStory(st)
				addCriteria(st)
				if st.CurrentRevision != nil {
					for _, p := range st.CurrentRevision.Personas {
						targets[p] = true
					}
				}
			}
		}
		for _, t := range s.Quality.TestCases {
			if t.Feature == a.ID {
				r.Quality.TestCases = append(r.Quality.TestCases, t)
				targets["urn:change-saga:"+id+":test-case:"+t.Identity.ID] = true
			}
		}
	case DirectoryTheme:
		addFeatures()
		theme := s.Document.FindFeatureTheme(a.ID)
		if theme == nil {
			return c, errAppPageNotFound
		}
		r.Document.FeatureThemes = []*saga.FeatureTheme{theme}
	case ProductTest:
		g, _ := captureGraph()
		t := g.findTestCase(a.ID)
		if t == nil {
			return c, errAppPageNotFound
		}
		r.Quality.TestCases = []quality.TestCase{*t}
		target := "urn:change-saga:" + id + ":test-case:" + a.ID
		relationTargets[target] = true
		targets[applayout.FeatureURN(id, t.Feature)] = true
		if t.CurrentRevision != nil {
			for _, step := range t.CurrentRevision.Steps {
				for _, ac := range step.Criteria {
					targets[ac] = true
				}
			}
		}
		for _, ev := range t.Evidence {
			urn := "urn:change-saga:" + id + ":test-case:" + a.ID + ":evidence:" + ev.ID
			if ev.Role == quality.EvidenceExecutionArtifact || len(t.EvidenceHeads) > 0 && !contains(t.EvidenceHeads, urn) {
				continue
			}
			r.Evidence = append(r.Evidence, productEvidenceState{ID: ev.ID, StaleReasons: ev.StaleReasons, Current: ev.Current})
			if e := addCode(ev.ID, ev.Code, "test case"); e != nil {
				return c, e
			}
		}
	case ProductPrototype:
		p := s.Prototypes.Find(a.ID)
		if p == nil {
			return c, errAppPageNotFound
		}
		if a.ContentDigest != "" {
			target := "urn:change-saga:" + id + ":prototype:" + a.ID
			if s.PrototypeGitSource != nil {
				saved, _, err := s.Prototypes.ResolvePinAt(target, a.ContentDigest, *s.PrototypeGitSource)
				if err == nil {
					p = saved
				}
			} else {
				saved, _, err := s.Prototypes.ResolvePin(target, a.ContentDigest)
				if err == nil {
					p = saved
				}
			}
		}
		value := *p
		r.Prototype = &value
		targets[applayout.FeatureURN(id, p.Feature)] = true
		target := "urn:change-saga:" + id + ":prototype:" + a.ID
		for _, ann := range s.Prototypes.Annotations {
			if ann.Prototype == target {
				r.Annotations = append(r.Annotations, ann)
				targets[ann.Target] = true
			}
		}
		for _, rev := range p.Revisions {
			if s.CapturePrototypeSource == nil {
				return c, fmt.Errorf("prototype framing requires native source capture")
			}
			v, e := s.CapturePrototypeSource(ctx, *p, rev)
			if e != nil {
				return c, e
			}
			r.PrototypeSources = append(r.PrototypeSources, productPrototypeSource{Revision: rev.ID, Inputs: v})
		}
	case ProductDesignSystem:
		report, _ := splitReportAndDeckSections(s.Document.Section)
		root := *report
		root.Children, root.Fragments = nil, nil
		for _, f := range report.Fragments {
			if saga.IsDesignSystemPath(f.Path) {
				root.Fragments = append(root.Fragments, f)
			}
		}
		for _, ch := range report.Children {
			if saga.IsDesignSystemPath(ch.Path) {
				root.Children = append(root.Children, ch)
			}
		}
		if len(root.Children)+len(root.Fragments) > 0 {
			r.Document.DesignSystem = &root
		}
	}
	// Footnotes belong only to an existing feature, story or criterion. A nil
	// index cannot establish that reviewed code has no intersections, while a
	// complete native index with no matching record is a legitimate empty result.
	if len(reviewTargets) > 0 {
		if s.RelatedReviews == nil {
			return c, fmt.Errorf("product detail requires already captured related-review metadata")
		}
		if s.RelatedReviews != nil && s.RelatedReviews.incomplete {
			return c, fmt.Errorf("product detail requires a complete related-review index")
		}
	}
	// Only relations read by this builder are retained. Link metadata is captured
	// against the real graph, including board labels and nested focus paths.
	for _, rel := range s.Records.Relations {
		take := relationTargets[rel.To]
		if a.Kind == ProductTest {
			take = relationTargets[rel.From]
		}
		if (a.Kind == DirectoryStory || a.Kind == DirectoryCriterion) && rel.Type == requirements.RelationSupersedes && relationTargets[rel.From] {
			take = true
		}
		if take {
			r.Records.Relations = append(r.Records.Relations, rel)
			targets[rel.From], targets[rel.To] = true, true
		}
	}
	graph, byID := captureGraph()
	for _, relation := range r.Records.Relations {
		observation, ok := byID[relation.ID]
		if !ok {
			return c, fmt.Errorf("missing native relation observation %q", relation.ID)
		}
		r.RelationObservations = append(r.RelationObservations, observation)
	}

	for _, p := range s.Document.Plans {
		for _, target := range p.PlanStories() {
			matched := a.Kind == DirectoryStory || a.Kind == DirectoryCriterion
			if matched {
				matched = reviewTargets[target]
			} else if a.Kind == DirectoryFeature {
				for _, st := range r.Records.Stories {
					if storyTarget(st) == target {
						matched = true
						break
					}
				}
			}
			if matched {
				r.Plans = append(r.Plans, productPlan{ID: p.ID, Title: p.Title, Stories: p.PlanStories()})
				break
			}
		}
	}
	if a.Kind != DirectoryStory && a.Kind != DirectoryCriterion && a.Kind != DirectoryFeature {
		r.Plans = nil
	}
	for target := range reviewTargets {
		r.Reviews = append(r.Reviews, productReview{Target: target, Reviews: s.RelatedReviews.For(target)})
	}
	sortProductReviews(r.Reviews)
	r.Records.Deprecations = s.Records.Deprecations
	r.Metadata, r.MetadataStored = s.WhiteboardMetadata, s.WhiteboardMetadata.Stored
	for _, dep := range s.Records.Deprecations {
		for _, rev := range dep.Revisions {
			targets[rev.Target.Target] = true
		}
	}
	r.Links = productSelectedLinks(graph, targets)
	r.Title = productPageTitle(r, a)
	r.Sections, r.Fragments = captureProductSections(r.Document)
	for _, f := range r.Document.Features {
		for _, deck := range f.Decks {
			for _, slide := range deck.Slides {
				for _, item := range slide.Items {
					r.Items = append(r.Items, productItemState{Target: item.Target, HasCode: item.HasCode})
				}
			}
		}
	}
	// Strip all absolute locators and unconsumed source/run bodies after owning
	// metadata; the native graph can only use captured links during projection.
	r.Records.Root = ""
	r.Records.Features = append([]applayout.Feature{}, r.Records.Features...)
	for i := range r.Records.Features {
		r.Records.Features[i].Dir = ""
	}
	r.Quality.Root = ""
	r.Quality.Source = quality.SourceIdentity{}
	r.Quality.Features = nil
	r.Quality.Policies = nil
	r.Quality.PolicySets = nil
	r.Quality.TestCases = append([]quality.TestCase{}, r.Quality.TestCases...)
	for i := range r.Quality.TestCases {
		t := &r.Quality.TestCases[i]
		t.Runs = nil
		t.HeadRun = nil
		t.CurrentRun = nil
		if a.Kind != ProductTest || t.Identity.ID != a.ID {
			*t = quality.TestCase{Identity: t.Identity, Feature: t.Feature, RevisionHeads: t.RevisionHeads}
		}
	}
	r.Native = captureProductRecords(r)
	encoded, e := json.Marshal(r)
	if e != nil {
		return c, e
	}
	c.raw = encoded
	c.reads = productNarrativeReads(r.Document)
	if r.Prototype != nil {
		for _, rev := range r.Prototype.Revisions {
			selected := a.ContentDigest == "" && r.Prototype.CurrentRevision != nil && rev.ID == r.Prototype.CurrentRevision.ID || a.ContentDigest != "" && productPrototypeDigest(rev) == a.ContentDigest
			if !selected {
				continue
			}
			for _, source := range r.PrototypeSources {
				if source.Revision != rev.ID || source.Inputs.PackageUnavailable || source.Inputs.RepoUnavailable {
					continue
				}
				entry := rev.Source.Entrypoint
				if rev.Source.Kind == prototypes.SourceRepo {
					entry = rev.Source.RepoEntry()
				}
				if rev.Source.Kind == prototypes.SourceHTML || rev.Source.Kind == prototypes.SourceRepo {
					c.reads = append(c.reads, assetRequest(SurfaceAsset, prototypeFileHref(a.ID, rev.ID, entry), AssetArgs{Package: "urn:change-saga:" + id + ":prototype:" + a.ID + ":" + rev.ID, File: entry}))
				}
			}
		}
	}
	// Detach captured code too; a caller may reuse its resolver capture buffers.
	b, e := json.Marshal(c.code)
	if e != nil {
		return c, e
	}
	e = json.Unmarshal(b, &c.code)
	return c, e
}

// Current digest variants are finite saved selections, never caller strings.
func productPrototypeDigest(r prototypes.Revision) string { d, _ := currentrecord.Digest(r); return d }

// Product titles select raw native labels; no prose is rendered here.
func productPageTitle(r productRaw, a ProductPageArgs) string {
	switch a.Kind {
	case DirectoryStory, DirectoryCriterion:
		st := r.Records.FindStory(a.ID)
		title := a.ID
		if st != nil && st.CurrentRevision != nil {
			title = st.CurrentRevision.Title
			if a.Kind == DirectoryCriterion {
				for i, ac := range st.CurrentRevision.AcceptanceCriteria {
					if ac.ID == a.CriterionID {
						return fmt.Sprintf("AC %02d · %s", i+1, title)
					}
				}
			}
		}
		return title
	case DirectoryTerm:
		if t := r.Records.FindTerm(a.ID); t != nil && t.CurrentRevision != nil {
			return t.CurrentRevision.Name
		}
	case DirectoryPersona:
		if p := r.Records.FindPersona(a.ID); p != nil && p.CurrentRevision != nil {
			return p.CurrentRevision.Name
		}
	case DirectoryFeature:
		for _, f := range r.Document.Features {
			if f.ID == a.ID {
				return f.Title
			}
		}
	case DirectoryTheme:
		if t := r.Document.FindFeatureTheme(a.ID); t != nil {
			return t.Title
		}
	case ProductTest:
		for _, t := range r.Quality.TestCases {
			if t.Identity.ID == a.ID && t.CurrentRevision != nil {
				return t.CurrentRevision.Title
			}
		}
	case ProductPrototype:
		if r.Prototype != nil {
			if a.ContentDigest != "" {
				for _, rev := range r.Prototype.Revisions {
					if productPrototypeDigest(rev) == a.ContentDigest {
						return rev.Title
					}
				}
			}
			if r.Prototype.CurrentRevision != nil {
				return r.Prototype.CurrentRevision.Title
			}
		}
	case ProductDesignSystem:
		return "Design system"
	}
	return a.ID
}
