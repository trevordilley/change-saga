package server

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// This is the committed v1 section contract, whose descriptors omitted the
// native cache policy. Seed it in the normal store to exercise migration.
type productSectionV1Inputs struct{ productSectionInputs }

func (i productSectionV1Inputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	return []fragmentcache.InputValue{{Name: "native-section-v1", Value: i.Raw}}, nil
}
func TestPreparedProductSectionResponseMetadata(t *testing.T) {
	ctx := context.Background()
	root := validServerSaga(t)
	writeServerFile(t, filepath.Join(serverFeatureDir(root), "alpha.chapter", "chapter.json"), `{"version":2,"id":"alpha","title":"Alpha"}`)
	writeServerFile(t, filepath.Join(serverFeatureDir(root), "alpha.chapter", "note.fragment", "fragment.json"), `{"version":2,"id":"note","title":"Note","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeServerFile(t, filepath.Join(serverFeatureDir(root), "alpha.chapter", "note.fragment", "content.md"), "Deferred authored note\n")
	target := saga.ChapterTarget("test", "alpha")
	native := httptest.NewRecorder()
	newMux(&app{root: root, sourceDir: root, template: serverTemplate(t)}).ServeHTTP(native, httptest.NewRequest(http.MethodGet, "/api/section?target="+url.QueryEscape(target), nil))
	if native.Code != http.StatusOK || native.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("native section metadata: %d %v", native.Code, native.Header())
	}
	doc, validation, e := saga.LoadNarrative(root)
	if e != nil || !validation.Valid {
		t.Fatal(e)
	}
	records, e := requirements.Load(root, doc.Manifest.ID)
	if e != nil {
		t.Fatal(e)
	}
	tests, e := quality.Load(root)
	if e != nil {
		t.Fatal(e)
	}
	dirs := mustDirectoryDataset(t, DirectoryPageSources{Document: doc, Records: records, Quality: tests, Inventory: requirements.Inventory{SagaID: doc.Manifest.ID}})
	d := mustProduct(t, ProductPageSources{Document: doc, Records: records, Quality: tests, Details: dirs, RelatedReviews: &relatedReviewIndex{}})
	renders, discoveries := 0, 0
	producer := directoryCountingProducer{SurfaceProducer: ProductSectionProducer{Dataset: d}, renders: &renders, discoveries: &discoveries}
	owner := fragmentcache.CacheOwner{SagaRoot: root}
	cacheRoot := t.TempDir()
	store, e := fragmentcache.Open(cacheRoot, owner)
	if e != nil {
		t.Fatal(e)
	}
	p := SurfacePreparer{Producer: producer, Store: store}
	request := ProductSectionRequest(target)
	spec, e := p.DescribeSurface(ctx, CapturedViewContext{}, request)
	if e != nil {
		t.Fatal(e)
	}
	legacy, e := NewSurfaceSpec(request, productSectionV1Inputs{spec.OwnedInputs.(productSectionInputs)}, spec.Renderer, nil)
	if e != nil {
		t.Fatal(e)
	}
	if legacy.InputFingerprint == spec.InputFingerprint {
		t.Fatal("headerless v1 descriptor aliases corrected section contract")
	}
	key, e := surfaceContext("section-response-metadata").Key()
	if e != nil {
		t.Fatal(e)
	}
	old := fragmentcache.Descriptor{Version: fragmentcache.IdentityVersion, Input: legacy.InputFingerprint, Surface: legacy.Surface, Renderer: legacy.Renderer, ContentType: native.Header().Get("Content-Type"), Output: fragmentcache.DigestOutput(native.Body.Bytes()), Dependencies: []fragmentcache.OutputDigest{}}
	if e = store.PublishContext(ctx, key, old, native.Body.Bytes()); e != nil {
		t.Fatal(e)
	}
	first, e := p.PrepareSurface(ctx, spec)
	if e != nil {
		t.Fatal(e)
	}
	expected := []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: native.Header().Get("Cache-Control")}}
	check := func(result PrepareResult) {
		t.Helper()
		if result.Status != native.Code || result.MediaType != native.Header().Get("Content-Type") || !reflect.DeepEqual(result.Headers, expected) || result.descriptor == nil || !reflect.DeepEqual(result.descriptor.Headers, expected) || !bytes.Equal(result.Body, native.Body.Bytes()) {
			t.Fatal("prepared section response/descriptor differs from native metadata or body")
		}
	}
	check(first)
	if renders != 1 {
		t.Fatal("corrected section reused headerless v1 descriptor")
	}
	if _, e = p.EnsurePersist(ctx, key, first); e != nil {
		t.Fatal(e)
	}
	p.Store, e = fragmentcache.Open(cacheRoot, owner)
	if e != nil {
		t.Fatal(e)
	}
	hit, e := p.PrepareSurface(ctx, spec)
	if e != nil {
		t.Fatal(e)
	}
	check(hit)
	if renders != 1 || discoveries != 2 {
		t.Fatal("normal-store metadata round trip projected again")
	}
}
