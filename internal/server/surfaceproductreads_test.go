package server

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

func productWrapperFixture(t *testing.T) (*ProductDataset, SurfaceRequest, ProductFragmentWrapperNeed) {
	t.Helper()
	s := productFixture(t)
	chapter := s.Document.Features[0].Report.Children[0]
	need := ProductFragmentWrapperNeed{Target: saga.FragmentTarget(appNavSaga, "rich-note"), MediaType: "image/svg+xml"}
	chapter.Fragments = append(chapter.Fragments, &saga.Fragment{ID: "rich-note", Title: "Rich note", Target: need.Target, MediaType: need.MediaType, Entrypoint: "preview.svg"})
	return mustProduct(t, s), ProductSectionRequest(chapter.Target), need
}
func TestProductFragmentWrapperNeedsAndCallerReads(t *testing.T) {
	ctx := context.Background()
	d, section, need := productWrapperFixture(t)
	needs, e := d.SectionFragmentWrapperNeeds(section)
	if e != nil || !reflect.DeepEqual(needs, []ProductFragmentWrapperNeed{need}) {
		t.Fatalf("native wrapper need missing: %+v %v", needs, e)
	}
	if need.LogicalPath() != "/api/fragment" {
		t.Fatal("native wrapper route changed")
	}
	native := ProductSectionProducer{Dataset: d}
	spec, e := native.DescribeSurface(ctx, CapturedViewContext{}, section)
	if e != nil {
		t.Fatal(e)
	}
	body, e := native.RenderSurface(ctx, spec)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Contains(body.Body, []byte(need.Target)) {
		t.Fatal("native nonordinary shell descriptor missing")
	}
	reads, e := native.DiscoverReadDependencies(ctx, spec, body.Body)
	if e != nil {
		t.Fatal(e)
	}
	for _, read := range reads {
		if read.LogicalPath == need.LogicalPath() {
			t.Fatal("unimplemented wrapper kind was guessed")
		}
	}
	// Use an actual supported section read to exercise declaration transport;
	// this test supplies no adapter claiming to render nonordinary wrappers.
	peer := ProductSectionRequest(d.sectionOrder[len(d.sectionOrder)-1])
	if peer.CanonicalArgs.(ProductSectionArgs) == section.CanonicalArgs.(ProductSectionArgs) {
		t.Fatal("peer fixture must be another real chapter")
	}
	wired := false
	captures, renders, discoveries := 0, 0, 0
	producer := ProductSectionProducer{Dataset: d, CaptureReads: func(ctx context.Context, view CapturedViewContext, args ProductSectionArgs, needs []ProductFragmentWrapperNeed) ([]SurfaceRequest, error) {
		captures++
		if view.SourceCommit != "selected" || args != section.CanonicalArgs.(ProductSectionArgs) || !reflect.DeepEqual(needs, []ProductFragmentWrapperNeed{need}) {
			t.Fatal("typed section context or wrapper selections changed")
		}
		if wired {
			return []SurfaceRequest{peer}, nil
		}
		return nil, ctx.Err()
	}}
	owner := fragmentcache.CacheOwner{SagaRoot: t.TempDir()}
	cacheRoot := t.TempDir()
	store, e := fragmentcache.Open(cacheRoot, owner)
	if e != nil {
		t.Fatal(e)
	}
	p := SurfacePreparer{Producer: directoryCountingProducer{SurfaceProducer: producer, renders: &renders, discoveries: &discoveries}, Store: store}
	view := CapturedViewContext{SourceCommit: "selected"}
	before, e := p.DescribeSurface(ctx, view, section)
	if e != nil {
		t.Fatal(e)
	}
	first, e := p.PrepareSurface(ctx, before)
	if e != nil {
		t.Fatal(e)
	}
	key, _ := surfaceContext("wrapper-caller-reads").Key()
	if _, e = p.EnsurePersist(ctx, key, first); e != nil {
		t.Fatal(e)
	}
	wired = true
	p.Store, e = fragmentcache.Open(cacheRoot, owner)
	if e != nil {
		t.Fatal(e)
	}
	after, e := p.DescribeSurface(ctx, view, section)
	if e != nil {
		t.Fatal(e)
	}
	if after.InputFingerprint != before.InputFingerprint {
		t.Fatal("peer declaration changed native section bytes")
	}
	hit, e := p.PrepareSurface(ctx, after)
	if e != nil {
		t.Fatal(e)
	}
	if renders != 1 || discoveries != 2 || captures != 2 || len(hit.Dependencies) != 1 || !bytes.Equal(first.Body, hit.Body) {
		t.Fatal("section cache hit lost caller reads or rendered again")
	}
	// Needs stay explicit regardless of supplemental caller declarations.
	remaining, e := d.SectionFragmentWrapperNeeds(section)
	if e != nil || !reflect.DeepEqual(remaining, needs) {
		t.Fatal("unresolved native wrappers were hidden")
	}
	args := ProductPageArgs{Kind: DirectoryFeature, ID: "billing"}
	content, e := d.Content(ProductPageRequest(args))
	if e != nil {
		t.Fatal(e)
	}
	pageNeeds, e := content.FragmentWrapperNeeds()
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, item := range pageNeeds {
		found = found || item == need
	}
	if !found {
		t.Fatal("feature page did not report native wrapper")
	}
	shell := func(context.Context, CapturedViewContext, ProductPageArgs) (PageShellData, error) {
		return PageShellData{SagaID: appNavSaga, ShellVersion: "owned"}, nil
	}
	page := d.PageProducerWithFragmentReads(shell, func(_ context.Context, v CapturedViewContext, a ProductPageArgs, reported []ProductFragmentWrapperNeed) ([]SurfaceRequest, error) {
		if a != args || !reflect.DeepEqual(reported, pageNeeds) {
			t.Fatal("typed page wrapper selections changed")
		}
		return []SurfaceRequest{peer}, nil
	})
	pageSpec, e := page.DescribeSurface(ctx, view, PageShellRequest(ProductPageRequest(args), RepresentationCore, PageStaticReadOnly))
	if e != nil || len(pageSpec.Dependencies) != 1 {
		t.Fatalf("page caller reads missing: %v", e)
	}
}
func TestProductFragmentWrapperCallerErrors(t *testing.T) {
	ctx := context.Background()
	d, section, _ := productWrapperFixture(t)
	sentinel := errors.New("peer declaration failed")
	producer := ProductSectionProducer{Dataset: d, CaptureReads: func(context.Context, CapturedViewContext, ProductSectionArgs, []ProductFragmentWrapperNeed) ([]SurfaceRequest, error) {
		return nil, sentinel
	}}
	if _, e := producer.DescribeSurface(ctx, CapturedViewContext{}, section); !errors.Is(e, sentinel) {
		t.Fatal("peer declaration error lost")
	}
	bad := section
	bad.LogicalPath = "/api/section?not-canonical=true"
	producer.CaptureReads = func(context.Context, CapturedViewContext, ProductSectionArgs, []ProductFragmentWrapperNeed) ([]SurfaceRequest, error) {
		return []SurfaceRequest{bad}, nil
	}
	if _, e := producer.DescribeSurface(ctx, CapturedViewContext{}, section); e == nil {
		t.Fatal("invalid caller read admitted")
	}
}

func TestProductFragmentWrapperReportsNativeNonordinaryMetadata(t *testing.T) {
	s := productFixture(t)
	chapter := s.Document.Features[0].Report.Children[0]
	target := saga.FragmentTarget(appNavSaga, "text-slide")
	chapter.Fragments = append(chapter.Fragments, &saga.Fragment{ID: "text-slide", Title: "Text slide", Target: target, MediaType: "text/markdown", Entrypoint: "content.md", SlideMeta: &saga.SlideManifest{ID: "text-slide", Title: "Native slide metadata"}})
	d := mustProduct(t, s)
	needs, e := d.SectionFragmentWrapperNeeds(ProductSectionRequest(chapter.Target))
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(needs, []ProductFragmentWrapperNeed{{Target: target, MediaType: "text/markdown"}}) {
		t.Fatalf("private native metadata was lost during wrapper classification: %+v", needs)
	}
	content, e := d.Content(ProductPageRequest(ProductPageArgs{Kind: DirectoryFeature, ID: "billing"}))
	if e != nil {
		t.Fatal(e)
	}
	pageNeeds, e := content.FragmentWrapperNeeds()
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, need := range pageNeeds {
		found = found || need.Target == target
	}
	if !found {
		t.Fatal("page hid native nonordinary text wrapper")
	}
}
