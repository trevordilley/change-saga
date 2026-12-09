package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func productFixture(t *testing.T) ProductPageSources {
	t.Helper()
	s := directoryFixture(t)
	st := &s.Records.Stories[0]
	st.CurrentRevision.Overview = "## Why\n\nAuthored story rationale."
	st.CurrentRevision.AcceptanceCriteria = []requirements.Criterion{{ID: "saved", Statement: "A purchase is saved.", Overview: "## Evidence\n\nThe retained purchase."}}
	st.RevisionHeads = []string{"r1", "r2"}
	st.Revisions = []requirements.Revision{*st.CurrentRevision}
	st.Events = []requirements.LifecycleEvent{*st.CurrentLifecycle}
	st.CurrentRevision.Citations = []string{"urn:change-saga:shop:citation:interview"}
	s.Records.Citations = []requirements.Citation{{ID: "interview", Title: "Buyer interview", Kind: requirements.CitationURL, Reference: "https://example.test/interview"}}
	target := "urn:change-saga:shop:story:" + st.Identity.ID + ":criterion:saved"
	test := quality.TestCase{Feature: st.Feature, Identity: quality.TestCaseIdentity{ID: "saves"}, RevisionHeads: []string{"r1"}, CurrentRevision: &quality.Revision{ID: "r1", Title: "Saves purchase", Automation: quality.AutomationAutomated, Preconditions: []string{"A cart exists"}, ExpectedResult: "Saved", Steps: []quality.Step{{ID: "submit", Action: "Submit cart", ExpectedResult: "Saved", Criteria: []string{target}}}}, Evidence: []quality.Evidence{{ID: "implementation", Role: quality.EvidenceTestImplementation, Steps: []string{"submit"}, StaleReasons: []string{"Native evidence observation"}}}}
	s.Quality = quality.Document{SagaID: appNavSaga, TestCases: []quality.TestCase{test}}
	s.Records.Relations = append(s.Records.Relations, requirements.Relation{ID: "verifies", State: requirements.RelationActive, Type: requirements.RelationVerifies, From: "urn:change-saga:shop:test-case:saves", To: target, Rationale: "Checks retained state"})
	// The native section tree contains the same feature nodes as the app loader.
	for _, f := range s.Document.Features {
		s.Document.Section.Children = append(s.Document.Section.Children, f.Report)
	}
	design := &saga.Section{ID: "system", Title: "Design system", Path: "___design-system", Target: saga.SectionTarget(appNavSaga, "system"), Children: []*saga.Section{{ID: "tokens", Kind: "chapter", Title: "Tokens", Path: "___design-system/tokens.chapter", Target: saga.ChapterTarget(appNavSaga, "tokens")}}}
	s.Document.Section.Children = append(s.Document.Section.Children, design)
	s.Document.DesignSystem = design
	retired := &s.Records.Stories[len(s.Records.Stories)-1]
	retired.CurrentLifecycle.State = requirements.StateRetired
	retired.CurrentLifecycle.Reason = "Retained historical requirement"
	retired.CurrentRevision.AcceptanceCriteria = []requirements.Criterion{{ID: "historical", Statement: "Historical criterion remains readable"}}
	s.Records.Personas[len(s.Records.Personas)-1].CurrentLifecycle.State = requirements.PersonaRetired
	s.Document.Features[0].Decks[0].Slides = []*saga.Slide{{Target: saga.SlideTarget(appNavSaga, "flow"), Items: []*saga.Item{{Target: saga.ItemTarget(appNavSaga, "flow", "has-code"), HasCode: true}}}}
	d := mustDirectoryDataset(t, s)
	return ProductPageSources{RelatedReviews: &relatedReviewIndex{}, Document: s.Document, Records: s.Records, Quality: s.Quality, Details: d, WhiteboardMetadata: s.WhiteboardMetadata, Prototypes: prototypes.Document{SagaID: appNavSaga}}
}
func mustProduct(t *testing.T, s ProductPageSources) *ProductDataset {
	t.Helper()
	d, e := CaptureProductDataset(context.Background(), s)
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func productData(t *testing.T, d *ProductDataset, a ProductPageArgs) *pageData {
	t.Helper()
	c, e := d.Content(ProductPageRequest(a))
	if e != nil {
		t.Fatal(e)
	}
	v, e := c.pageContent(context.Background(), PageStaticReadOnly)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestPreparedProductNativeDetailsAndRepresentations(t *testing.T) {
	ctx := context.Background()
	s := productFixture(t)
	d := mustProduct(t, s)
	g := newAppGraph(s.Document, s.Records, s.Quality)
	same := func(name string, got, want any) {
		t.Helper()
		gb, _ := json.Marshal(got)
		wb, _ := json.Marshal(want)
		if !bytes.Equal(gb, wb) {
			t.Fatalf("%s projection differs\ngot %s\nwant %s", name, gb, wb)
		}
	}
	for _, a := range d.order {
		t.Run(string(a.Kind)+"/"+a.ID+"/"+a.CriterionID, func(t *testing.T) {
			data := productData(t, d, a)
			switch a.Kind {
			case DirectoryStory, DirectoryCriterion:
				p, _, e := makeRequirementsSurface(s.Records, requirementRoute{active: true, storyID: a.ID, criterionID: a.CriterionID})
				if e != nil {
					t.Fatal(e)
				}
				g.decorateRequirements(p)
				for _, story := range p.Stories {
					story.Plans = plansTouching(s.Document, map[string]bool{story.Target: true})
				}
				same("requirements", data.Requirements, p)
			case DirectoryPersona:
				p, e := g.personaPage(a.ID)
				if e != nil {
					t.Fatal(e)
				}
				same("persona", data.Persona, p)
			case DirectoryFeature:
				p, e := g.featurePage(a.ID)
				if e != nil {
					t.Fatal(e)
				}
				same("feature", data.Feature, p)
			case DirectoryTheme:
				p, e := featureThemePage(s.Document, a.ID)
				if e != nil {
					t.Fatal(e)
				}
				same("theme", data.FeatureTheme, p)
			case ProductTest:
				p, e := (&app{}).testCasePage(ctx, g, a.ID)
				if e != nil {
					t.Fatal(e)
				}
				same("test", data.TestCase, p)
			case DirectoryTerm:
				titles := map[string]string{}
				for _, st := range s.Records.Stories {
					titles["urn:change-saga:shop:story:"+st.Identity.ID] = st.CurrentRevision.Title
				}
				p, e := (&app{}).makeTermsPage(ctx, s.Records, titles, a.path(), a.ID, "")
				if e != nil {
					t.Fatal(e)
				}
				same("term", data.Terms, p)
			}
			shell := PageShellData{SagaID: appNavSaga, SagaTitle: s.Document.Manifest.Title, PageTitle: pageTitle(data), ShellVersion: "owned"}
			producer := d.PageProducer(shell)
			for _, req := range PageShellRepresentations(ProductPageRequest(a), PageStaticReadOnly) {
				spec, e := producer.DescribeSurface(ctx, CapturedViewContext{}, req)
				if e != nil {
					t.Fatal(e)
				}
				actual, e := producer.RenderSurface(ctx, spec)
				if e != nil {
					t.Fatal(e)
				}
				expected, name, e := composePage(req.Representation, data)
				if e != nil {
					t.Fatal(e)
				}
				shell.apply(expected)
				var want bytes.Buffer
				tmpl, _ := newPageTemplate()
				if e = tmpl.ExecuteTemplate(&want, name, expected); e != nil {
					t.Fatal(e)
				}
				if !bytes.Equal(actual.Body, want.Bytes()) {
					t.Fatalf("%s differs from native compositor", req.Representation)
				}
			}
		})
	}
	// Every admitted directory identity, including archived/retired records, exists.
	if _, ok := d.pages[ProductPageArgs{Kind: DirectoryFeature, ID: "old"}]; !ok {
		t.Fatal("archived feature omitted")
	}
	c, _ := d.Content(ProductPageRequest(ProductPageArgs{Kind: DirectoryCriterion, ID: s.Records.Stories[0].Identity.ID, CriterionID: "saved"}))
	v, e := c.pageContent(ctx, PageStaticReadOnly)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(v.Requirements.FocusedCriterion.Overview), v.Requirements.FocusedCriterion.DOMID+"--overview") || len(v.Requirements.Story.Citations) != 1 {
		t.Fatal("criterion anchors or citations lost")
	}
}
func TestPreparedProductCacheBypassesProjectionAndTracksGraph(t *testing.T) {
	ctx := context.Background()
	s := productFixture(t)
	d := mustProduct(t, s)
	a := ProductPageArgs{Kind: DirectoryStory, ID: s.Records.Stories[0].Identity.ID}
	shell := PageShellData{SagaID: appNavSaga, ShellVersion: "same"}
	renders, discoveries := 0, 0
	wired := false
	peer := ProductSectionRequest(d.sectionOrder[0])
	base := d.PageProducerWithReads(func(context.Context, CapturedViewContext, ProductPageArgs) (PageShellData, error) { return shell, nil }, func(context.Context, CapturedViewContext, ProductPageArgs) ([]SurfaceRequest, error) {
		if wired {
			return []SurfaceRequest{peer}, nil
		}
		return nil, nil
	})
	producer := directoryCountingProducer{SurfaceProducer: base, renders: &renders, discoveries: &discoveries}
	owner := fragmentcache.CacheOwner{SagaRoot: t.TempDir()}
	cacheDir := t.TempDir()
	store, e := fragmentcache.Open(cacheDir, owner)
	if e != nil {
		t.Fatal(e)
	}
	p := SurfacePreparer{Producer: producer, Store: store}
	req := PageShellRequest(ProductPageRequest(a), RepresentationCore, PageStaticReadOnly)
	first, e := p.DescribeSurface(ctx, CapturedViewContext{SourceCommit: "old"}, req)
	if e != nil {
		t.Fatal(e)
	}
	if renders != 0 {
		t.Fatal("describe projected")
	}
	ready, e := p.PrepareSurface(ctx, first)
	if e != nil {
		t.Fatal(e)
	}
	key, _ := surfaceContext("product").Key()
	if _, e = p.EnsurePersist(ctx, key, ready); e != nil {
		t.Fatal(e)
	}
	p.Store, e = fragmentcache.Open(cacheDir, owner)
	if e != nil {
		t.Fatal(e)
	}
	wired = true
	next, e := p.DescribeSurface(ctx, CapturedViewContext{SourceCommit: "unrelated-new"}, req)
	if e != nil {
		t.Fatal(e)
	}
	if next.InputFingerprint != first.InputFingerprint {
		t.Fatal("unrelated source OID invalidated prose")
	}
	hit, e := p.PrepareSurface(ctx, next)
	if e != nil {
		t.Fatal(e)
	}
	if renders != 1 || discoveries != 2 || !bytes.Equal(hit.Body, ready.Body) || len(hit.Dependencies) != 1 {
		t.Fatal("hit projected again")
	}
	s.Records.Relations[len(s.Records.Relations)-1].Rationale = "Changed graph rationale"
	changed := mustProduct(t, s)
	spec, e := changed.PageProducer(shell).DescribeSurface(ctx, CapturedViewContext{}, req)
	if e != nil {
		t.Fatal(e)
	}
	if spec.InputFingerprint == first.InputFingerprint {
		t.Fatal("rendered graph input failed to invalidate")
	}
	for _, a := range []ProductPageArgs{{Kind: DirectoryStory, ID: "unknown"}, {Kind: DirectoryCriterion, ID: s.Records.Stories[0].Identity.ID, CriterionID: "missing"}, {Kind: ProductTest, ID: "missing"}} {
		_, e := d.Content(ProductPageRequest(a))
		sel, ok := e.(*selectionError)
		if !ok || sel.status != 404 {
			t.Fatalf("unknown %v: %v", a, e)
		}
	}
}
func TestPreparedProductSectionsUseNativeBodyAfterSourceRemoval(t *testing.T) {
	ctx := context.Background()
	s := productFixture(t)
	d := mustProduct(t, s)
	p := ProductSectionProducer{Dataset: d}
	if len(d.sectionOrder) == 0 {
		t.Fatal("missing chapters")
	}
	for _, target := range d.sectionOrder {
		spec, e := p.DescribeSurface(ctx, CapturedViewContext{}, ProductSectionRequest(target))
		if e != nil {
			t.Fatal(e)
		}
		r, e := p.RenderSurface(ctx, spec)
		if e != nil {
			t.Fatal(e)
		}
		section := findSection(s.Document, target)
		var want bytes.Buffer
		tmpl, _ := newPageTemplate()
		if e = tmpl.ExecuteTemplate(&want, "section-body", makeSectionView(section, viewScope{}.shell())); e != nil {
			t.Fatal(e)
		}
		if !bytes.Equal(r.Body, want.Bytes()) {
			t.Fatal("section body differs")
		}
		reads, e := p.DiscoverReadDependencies(ctx, spec, r.Body)
		if e != nil {
			t.Fatal(e)
		}
		for _, read := range reads {
			if a, ok := read.CanonicalArgs.(ProductSectionArgs); ok && a.Target == target {
				t.Fatal("section depends on itself")
			}
		}
	}
}
func TestPreparedProductSelectedCleanupAndRealTermCode(t *testing.T) {
	ctx := context.Background()
	root, repo := termSaga(t)
	commitServerDocumentation(t, root)
	selection := SnapshotSelection{SagaRoot: root, SagaRevision: "HEAD", Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/a.git"}}
	var d *ProductDataset
	var borrowed string
	e := ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
		borrowed = selected.SagaRoot
		dirs, e := CaptureSelectedDirectories(ctx, selected)
		if e != nil {
			return e
		}
		d, e = CaptureSelectedProductPages(ctx, selected, dirs, &relatedReviewIndex{})
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(borrowed); !os.IsNotExist(e) {
		t.Fatal("borrowed selected root survived")
	}
	a := ProductPageArgs{Kind: DirectoryTerm, ID: "testtaker"}
	v := productData(t, d, a)
	if len(v.Terms.Term.Code) != 1 || len(v.Terms.Term.Code[0].Lines) == 0 {
		t.Fatal("native term code omitted")
	}
	records, e := requirements.Load(root, "test")
	if e != nil {
		t.Fatal(e)
	}
	native, e := (&app{root: root, sourceDir: repo}).makeTermsPage(ctx, records, map[string]string{"urn:change-saga:test:story:sit": "Sit an assessment"}, a.path(), a.ID, "")
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(v.Terms, native) {
		t.Fatalf("selected native term differs: %#v %#v", v.Terms.Term, native.Term)
	}
	if e = os.RemoveAll(repo); e != nil {
		t.Fatal(e)
	}
	c, e := d.Content(ProductPageRequest(a))
	if e != nil {
		t.Fatal(e)
	}
	spec, e := d.PageProducer(PageShellData{SagaID: "test", ShellVersion: "captured"}).DescribeSurface(ctx, CapturedViewContext{}, PageShellRequest(ProductPageRequest(a), RepresentationFull, PageStaticReadOnly))
	if e != nil {
		t.Fatal(e)
	}
	r, e := d.PageProducer(PageShellData{}).RenderSurface(ctx, spec)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Contains(r.Body, []byte("KindTesttaker")) {
		t.Fatal("source-free code display missing")
	}
	if bytes.Contains(c.raw, []byte(filepath.Clean(root))) || bytes.Contains(c.raw, []byte(borrowed)) {
		t.Fatal("absolute read locator retained")
	}
}

func TestPreparedProductRealPrototypeAndQualityCapture(t *testing.T) {
	ctx := context.Background()
	root, repo := termSaga(t)
	html := t.TempDir()
	writeServerFile(t, filepath.Join(html, "index.html"), "<h1>Local prototype</h1>")
	if _, e := prototypes.AddHTML(root, "test", prototypes.AddHTMLInput{Feature: "core", ID: "local", RevisionID: "r1", Title: "Local prototype", State: prototypes.StateDraft, SourcePath: html}); e != nil {
		t.Fatal(e)
	}
	if _, e := prototypes.AddExternal(root, "test", prototypes.AddExternalInput{Feature: "core", ID: "external", RevisionID: "r1", Title: "External prototype", State: prototypes.StateRetired, URL: "https://example.test/prototype"}); e != nil {
		t.Fatal(e)
	}
	writeServerFile(t, filepath.Join(repo, "prototype", "index.html"), "<h1>Repository prototype</h1>")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "prototype source")
	source, e := prototypes.ResolveRepoSource(ctx, repo, "prototype/index.html", "prototype", "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = prototypes.AddRepo(root, "test", prototypes.AddRepoInput{Feature: "core", ID: "repository", RevisionID: "r1", Title: "Repository prototype", State: prototypes.StateReady, Source: source}); e != nil {
		t.Fatal(e)
	}
	if _, e = quality.AddTestCase(root, quality.AddTestCaseInput{Feature: "core", ID: "uses-kind", RevisionID: "r1", EventID: "active", Definition: quality.Definition{Title: "Uses exact Kind", CoverageKinds: []quality.CoverageKind{quality.CoveragePositive}, Automation: quality.AutomationAutomated, Steps: []quality.Step{{ID: "check", Action: "Read Kind", ExpectedResult: "Testtaker exists"}}, ExpectedResult: "Exact implementation"}}); e != nil {
		t.Fatal(e)
	}
	records, e := requirements.Load(root, "test")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = quality.AddEvidence(root, quality.AddEvidenceInput{ID: "implementation", TestCase: "urn:change-saga:test:test-case:uses-kind", Role: quality.EvidenceTestImplementation, Steps: []string{"check"}, Code: records.Terms[0].CurrentRevision.Code}); e != nil {
		t.Fatal(e)
	}
	commitServerDocumentation(t, root)
	sagaCommit := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	selection := SnapshotSelection{SagaRoot: root, SagaRevision: sagaCommit, SourceRevision: sagaCommit, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/a.git"}}
	capture := func() *ProductDataset {
		t.Helper()
		var d *ProductDataset
		e := ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
			dirs, e := CaptureSelectedDirectories(ctx, selected)
			if e != nil {
				return e
			}
			d, e = CaptureSelectedProductPages(ctx, selected, dirs, &relatedReviewIndex{})
			return e
		})
		if e != nil {
			t.Fatal(e)
		}
		return d
	}
	d := capture()
	nativeDoc, v, e := saga.LoadNarrative(root)
	if e != nil || !v.Valid {
		t.Fatal(e)
	}
	tests, e := quality.Load(root)
	if e != nil {
		t.Fatal(e)
	}
	for _, test := range tests.TestCases {
		productCurrentMetadataOmitted(t, "quality revision", test.CurrentRevision.ID, *test.CurrentRevision)
		productCurrentMetadataOmitted(t, "quality event", test.CurrentLifecycle.ID, *test.CurrentLifecycle)
		content, e := d.Content(ProductPageRequest(ProductPageArgs{Kind: ProductTest, ID: test.Identity.ID}))
		if e != nil {
			t.Fatal(e)
		}
		raw, e := content.decode()
		if e != nil {
			t.Fatal(e)
		}
		got := raw.Quality.TestCases[0]
		if !reflect.DeepEqual(got.CurrentRevision, test.CurrentRevision) || !reflect.DeepEqual(got.CurrentLifecycle, test.CurrentLifecycle) || !reflect.DeepEqual(got.RevisionHeads, test.RevisionHeads) || !reflect.DeepEqual(got.LifecycleHeads, test.LifecycleHeads) {
			t.Fatal("quality current metadata or heads lost")
		}
	}
	registry, e := prototypes.Load(root, "test")
	if e != nil {
		t.Fatal(e)
	}
	for _, prototype := range registry.Prototypes {
		productCurrentMetadataOmitted(t, "prototype revision", prototype.CurrentRevision.ID, *prototype.CurrentRevision)
		content, e := d.Content(ProductPageRequest(ProductPageArgs{Kind: ProductPrototype, ID: prototype.Identity.ID}))
		if e != nil {
			t.Fatal(e)
		}
		raw, e := content.decode()
		if e != nil {
			t.Fatal(e)
		}
		if !reflect.DeepEqual(raw.Prototype.CurrentRevision, prototype.CurrentRevision) || !reflect.DeepEqual(raw.Prototype.Revisions, prototype.Revisions) || !reflect.DeepEqual(raw.Prototype.RevisionHeads, prototype.RevisionHeads) {
			t.Fatal("prototype current metadata or heads lost")
		}
	}
	g := newAppGraph(nativeDoc, records, tests)
	reader := &app{root: root, sourceDir: repo}
	expected := map[string]*prototypePageView{}
	for _, id := range []string{"local", "repository", "external"} {
		want, e := reader.prototypePage(ctx, g, "test", id, "")
		if e != nil {
			t.Fatal(e)
		}
		got := productData(t, d, ProductPageArgs{Kind: ProductPrototype, ID: id}).Prototype
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s native framing differs: %+v %+v", id, got, want)
		}
		expected[id] = want
	}
	if expected["local"].FrameURL == "" || expected["repository"].Location == "" || expected["repository"].Commit == "" || expected["external"].ExternalURL == "" || expected["external"].FrameURL != "" {
		t.Fatal("source-kind framing lost")
	}
	qualityWant, e := reader.testCasePage(ctx, g, "uses-kind")
	if e != nil {
		t.Fatal(e)
	}
	qualityGot := productData(t, d, ProductPageArgs{Kind: ProductTest, ID: "uses-kind"}).TestCase
	if !reflect.DeepEqual(qualityGot, qualityWant) || len(qualityGot.Evidence) != 1 || len(qualityGot.Evidence[0].Code) == 0 {
		t.Fatal("native quality implementation details differ")
	}
	// An actual unrelated source commit retains both prose and resolved code keys.
	writeServerFile(t, filepath.Join(repo, "unrelated.txt"), "unrelated source change")
	serverGit(t, repo, "add", "unrelated.txt")
	serverGit(t, repo, "commit", "-qm", "unrelated")
	selection.SourceRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	next := capture()
	for _, a := range []ProductPageArgs{{Kind: DirectoryStory, ID: "sit"}, {Kind: DirectoryTerm, ID: "testtaker"}, {Kind: ProductTest, ID: "uses-kind"}} {
		before, _ := d.Content(ProductPageRequest(a))
		after, _ := next.Content(ProductPageRequest(a))
		b, e := NewSurfaceSpec(ProductPageRequest(a), before, narrativeRenderer(), nil)
		if e != nil {
			t.Fatal(e)
		}
		n, e := NewSurfaceSpec(ProductPageRequest(a), after, narrativeRenderer(), nil)
		if e != nil {
			t.Fatal(e)
		}
		if b.InputFingerprint != n.InputFingerprint {
			t.Fatalf("unrelated source commit invalidated %v", a)
		}
	}
	if e = os.RemoveAll(repo); e != nil {
		t.Fatal(e)
	}
	for _, a := range d.order {
		if a.Kind != ProductPrototype && a.Kind != ProductTest {
			continue
		}
		req := PageShellRequest(ProductPageRequest(a), RepresentationCore, PageStaticReadOnly)
		p := d.PageProducer(PageShellData{SagaID: "test", ShellVersion: "owned"})
		spec, e := p.DescribeSurface(ctx, CapturedViewContext{}, req)
		if e != nil {
			t.Fatal(e)
		}
		result, e := p.RenderSurface(ctx, spec)
		if e != nil {
			t.Fatal(e)
		}
		reads, e := p.DiscoverReadDependencies(ctx, spec, result.Body)
		if e != nil {
			t.Fatal(e)
		}
		if a.Kind == ProductPrototype && a.ID != "external" && len(reads) == 0 {
			t.Fatal("prototype asset dependency omitted")
		}
		if a.Kind == ProductPrototype && a.ID == "external" && bytes.Contains(result.Body, []byte("prototype-frame")) {
			t.Fatal("external prototype became an iframe")
		}
	}
}

func TestPreparedProductDemandProseDoesNotReadSource(t *testing.T) {
	ctx := context.Background()
	s := productFixture(t)
	s.CaptureCode = func(context.Context, []coderef.Reference, string) (CapturedCode, error) {
		t.Fatal("prose resolved another detail's code")
		return CapturedCode{}, nil
	}
	s.CapturePrototypeSource = func(context.Context, prototypes.Prototype, prototypes.Revision) (prototypeSourceInputs, error) {
		t.Fatal("prose read a prototype source")
		return prototypeSourceInputs{}, nil
	}
	req := ProductPageRequest(ProductPageArgs{Kind: DirectoryStory, ID: s.Records.Stories[0].Identity.ID})
	content, e := CaptureProductPage(ctx, s, req)
	if e != nil {
		t.Fatal(e)
	}
	p := PageShellProducer{Capture: func(context.Context, CapturedViewContext, SurfaceRequest, PageCapability) (PageShellCapture, error) {
		return PageShellCapture{Shell: PageShellData{SagaID: appNavSaga, ShellVersion: "owned"}, Content: content}, nil
	}}
	spec, e := p.DescribeSurface(ctx, CapturedViewContext{}, PageShellRequest(req, RepresentationCore, PageStaticReadOnly))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.RenderSurface(ctx, spec); e != nil {
		t.Fatal(e)
	}
	for _, args := range []ProductPageArgs{{Kind: DirectoryStory, ID: "missing"}, {Kind: DirectoryCriterion, ID: s.Records.Stories[0].Identity.ID, CriterionID: "missing"}} {
		_, e := CaptureProductPage(ctx, s, ProductPageRequest(args))
		if status, ok := e.(*selectionError); !ok || status.status != 404 {
			t.Fatalf("native unknown selection did not return 404: %v", e)
		}
	}
}

func TestPreparedProductCapturesNativeWhiteboardTraceAndFocus(t *testing.T) {
	ctx := context.Background()
	root, _ := termSaga(t)
	drawing := diagram.Document{Version: 1, Width: 500, Height: 300, Elements: []diagram.Element{{ID: "lane", Kind: "group", Shape: "section", Label: "Lane", Width: 480, Height: 280, Style: "normal"}, {ID: "owner", Kind: "node", Parent: "lane", Shape: "rect", Label: "Actual owner", X: 20, Y: 20, Width: 200, Height: 80, Style: "normal"}}}
	publish := func() {
		t.Helper()
		if _, e := requirements.PublishWhiteboard(ctx, root, "test", "architecture", "", "", "Architecture", drawing); e != nil {
			t.Fatal(e)
		}
	}
	publish()
	records, e := requirements.Load(root, "test")
	if e != nil {
		t.Fatal(e)
	}
	st := records.FindStory("sit")
	story := "urn:change-saga:test:story:sit"
	element := requirements.WhiteboardElementTarget("test", "architecture", "owner")
	if _, e = requirements.AddRelation(root, "test", requirements.AddRelationInput{Feature: "core", ID: "explains", Type: requirements.RelationExplains, From: element, To: story, ToRevision: requirements.ContentPin(story, st.CurrentRevision.ID), Rationale: "Explains the authored requirement"}); e != nil {
		t.Fatal(e)
	}
	capture := func() (ProductPageContent, *requirementsPageView) {
		t.Helper()
		records, e := requirements.Load(root, "test")
		if e != nil {
			t.Fatal(e)
		}
		doc, v, e := saga.LoadNarrative(root)
		if e != nil || !v.Valid {
			t.Fatal(e)
		}
		tests, e := quality.Load(root)
		if e != nil {
			t.Fatal(e)
		}
		g := newAppGraph(doc, records, tests)
		want, _, e := makeRequirementsSurface(records, requirementRoute{active: true, storyID: "sit"})
		if e != nil {
			t.Fatal(e)
		}
		g.decorateRequirements(want)
		for _, st := range want.Stories {
			st.Plans = plansTouching(doc, map[string]bool{st.Target: true})
		}
		content, e := CaptureProductPage(ctx, ProductPageSources{Document: doc, Records: records, Quality: tests, RelatedReviews: &relatedReviewIndex{}}, ProductPageRequest(ProductPageArgs{Kind: DirectoryStory, ID: "sit"}))
		if e != nil {
			t.Fatal(e)
		}
		return content, want
	}
	original, want := capture()
	req := ProductPageRequest(ProductPageArgs{Kind: DirectoryStory, ID: "sit"})
	before, e := NewSurfaceSpec(req, original, narrativeRenderer(), nil)
	if e != nil {
		t.Fatal(e)
	}
	drawing.Elements[1].Label = "New owner"
	publish()
	changed, _ := capture()
	after, e := NewSurfaceSpec(req, changed, narrativeRenderer(), nil)
	if e != nil {
		t.Fatal(e)
	}
	if before.InputFingerprint == after.InputFingerprint {
		t.Fatal("native board label did not invalidate graph bytes")
	}
	if e = os.RemoveAll(root); e != nil {
		t.Fatal(e)
	}
	got, e := original.pageContent(ctx, PageStaticReadOnly)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(got.Requirements, want) {
		t.Fatal("source-free graph projection differs")
	}
	trace := got.Requirements.Story.Trace.Slides
	if len(trace) != 1 || trace[0].Title != "Actual owner" || !strings.Contains(trace[0].Href, "focus=lane%2Fowner") {
		t.Fatalf("native trace label/focus lost: %+v", trace)
	}
}

func TestPreparedProductSelectedProseNeverStartsGitDiff(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX Git command trap")
	}
	ctx := context.Background()
	root, _ := termSaga(t)
	commitServerDocumentation(t, root)
	realGit, e := exec.LookPath("git")
	if e != nil {
		t.Fatal(e)
	}
	trapDir := t.TempDir()
	marker := filepath.Join(trapDir, "comparison")
	shim := filepath.Join(trapDir, "git")
	script := fmt.Sprintf("#!/bin/sh\nfor argument in \"$@\"; do\n if [ \"$argument\" = \"diff\" ]; then\n  printf comparison >> \"$PRODUCT_COMPARISON_TRAP\"\n  exit 91\n fi\ndone\nexec %q \"$@\"\n", realGit)
	if e = os.WriteFile(shim, []byte(script), 0755); e != nil {
		t.Fatal(e)
	}
	var content ProductPageContent
	selection := SnapshotSelection{SagaRoot: root, SagaRevision: "HEAD", Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/a.git"}}
	e = ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
		t.Setenv("PRODUCT_COMPARISON_TRAP", marker)
		t.Setenv("PATH", trapDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		var e error
		content, e = CaptureSelectedProductPage(ctx, selected, ProductPageRequest(ProductPageArgs{Kind: DirectoryStory, ID: "sit"}), &relatedReviewIndex{})
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = content.pageContent(ctx, PageStaticReadOnly); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("independent prepared prose started Git diff")
	}
}

func TestPreparedProductRelatedReviewMetadataCompleteness(t *testing.T) {
	ctx := context.Background()
	s := productFixture(t)
	s.Document.Reviews = []*saga.Review{{}}
	story := s.Records.Stories[0]
	storyTarget := "urn:change-saga:" + s.Document.Manifest.ID + ":story:" + story.Identity.ID
	consumers := []ProductPageArgs{{Kind: DirectoryStory, ID: story.Identity.ID}, {Kind: DirectoryCriterion, ID: story.Identity.ID, CriterionID: "saved"}, {Kind: DirectoryFeature, ID: story.Feature}}
	independent := []ProductPageArgs{{Kind: DirectoryTerm, ID: "charge"}, {Kind: DirectoryPersona, ID: s.Records.Personas[0].Identity.ID}, {Kind: DirectoryTheme, ID: "reliable"}, {Kind: ProductTest, ID: "saves"}, {Kind: ProductDesignSystem}}
	for _, index := range []*relatedReviewIndex{nil, {incomplete: true}} {
		s.RelatedReviews = index
		for _, args := range consumers {
			if _, e := CaptureProductPage(ctx, s, ProductPageRequest(args)); e == nil {
				t.Fatalf("%s accepted missing/incomplete footnotes", args.Kind)
			}
		}
		for _, args := range independent {
			if _, e := CaptureProductPage(ctx, s, ProductPageRequest(args)); e != nil {
				t.Fatalf("independent %s required footnotes: %v", args.Kind, e)
			}
		}
		if _, e := CaptureProductDataset(ctx, s); e == nil {
			t.Fatal("complete capture accepted missing/incomplete footnotes")
		}
	}
	// A complete native index can report no intersections even with reviews.
	s.RelatedReviews = &relatedReviewIndex{Reviews: 1, byRecord: map[string][]relatedReviewView{}}
	d := mustProduct(t, s)
	for _, args := range consumers {
		data := productData(t, d, args)
		if data.Feature != nil && len(data.Feature.RelatedReviews) != 0 {
			t.Fatal("empty native feature index changed")
		}
		if data.Requirements != nil && len(data.Requirements.Story.RelatedReviews) != 0 {
			t.Fatal("empty native story index changed")
		}
	}
	// Preserve each independent native intersection rather than broadening a
	// story's review set to all criteria or its feature's review set to stories.
	criterionTarget := storyTarget + ":criterion:saved"
	featureTarget := "urn:change-saga:" + s.Document.Manifest.ID + ":feature:" + story.Feature
	footnote := func(id string) []relatedReviewView {
		return []relatedReviewView{{ID: id, Title: id + " native title", Href: "/reviews/" + id, Number: 42, Merged: true}}
	}
	index := &relatedReviewIndex{Reviews: 3, byRecord: map[string][]relatedReviewView{storyTarget: footnote("story-review"), criterionTarget: footnote("criterion-review"), featureTarget: footnote("feature-review")}}
	s.RelatedReviews = index
	storyContent, e := CaptureProductPage(ctx, s, ProductPageRequest(consumers[0]))
	if e != nil {
		t.Fatal(e)
	}
	featureContent, e := CaptureProductPage(ctx, s, ProductPageRequest(consumers[2]))
	if e != nil {
		t.Fatal(e)
	}
	for target := range index.byRecord {
		index.byRecord[target][0].Title = "Changed borrowed index"
	}
	storyData, e := storyContent.pageContent(ctx, PageStaticReadOnly)
	if e != nil {
		t.Fatal(e)
	}
	featureData, e := featureContent.pageContent(ctx, PageStaticReadOnly)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(storyData.Requirements.Story.RelatedReviews, footnote("story-review")) || !reflect.DeepEqual(storyData.Requirements.Story.Criteria[0].RelatedReviews, footnote("criterion-review")) || !reflect.DeepEqual(featureData.Feature.RelatedReviews, footnote("feature-review")) {
		t.Fatal("owned native per-record footnotes changed or broadened")
	}
	// Explicit complete capture also rejects a flagged index when no reviews
	// happen to be registered in this document; incompleteness is not emptiness.
	s.Document.Reviews = nil
	s.RelatedReviews = nil
	if _, e := CaptureProductPage(ctx, s, ProductPageRequest(consumers[0])); e == nil {
		t.Fatal("missing metadata inferred as an empty index")
	}
	s.RelatedReviews = &relatedReviewIndex{incomplete: true}
	if _, e = CaptureProductDataset(ctx, s); e == nil {
		t.Fatal("incomplete supplied index treated as empty")
	}
}
