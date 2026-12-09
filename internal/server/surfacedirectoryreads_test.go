package server

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestPreparedDirectoryCallerTypedReadsAttachOnCacheHits(t *testing.T) {
	document, _, _ := narrativeInputFixture(t)
	records, err := requirements.Load(document.Root, document.Manifest.ID)
	if err != nil {
		t.Fatal(err)
	}
	d := mustDirectoryDataset(t, DirectoryPageSources{Document: document, Records: records, Inventory: requirements.Inventory{SagaID: document.Manifest.ID}})
	// A real supported native request and real fixture target exercise the seam.
	// Coverage supplies its actual request later; this test invents no such kind.
	dependency := NarrativeSurfaceRequest(saga.FragmentTarget(document.Manifest.ID, "story"))
	if findFragmentByTarget(document, dependency.CanonicalArgs.(NarrativeArgs).Target) == nil {
		t.Fatal("dependency fixture target missing")
	}
	wired, readCaptures := false, 0
	renders, discoveries := 0, 0
	producer := d.PageProducerWithReads(func(context.Context, CapturedViewContext, DirectoryPageArgs) (PageShellData, error) {
		return PageShellData{SagaID: document.Manifest.ID, SagaTitle: document.Manifest.Title, ShellVersion: "owned"}, nil
	}, nil, func(ctx context.Context, view CapturedViewContext, args DirectoryPageArgs) ([]SurfaceRequest, error) {
		readCaptures++
		if args.Path != "/" || args.Group != "" || view.SourceCommit != "selected" {
			t.Fatal("typed directory selection/context lost")
		}
		if !wired {
			return nil, ctx.Err()
		}
		return []SurfaceRequest{dependency}, ctx.Err()
	})
	counted := directoryCountingProducer{SurfaceProducer: producer, renders: &renders, discoveries: &discoveries}
	cacheDir, owner := t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()}
	store, err := fragmentcache.Open(cacheDir, owner)
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Producer: counted, Store: store}
	request := PageShellRequest(DirectoryPageRequest("/", ""), RepresentationCore, PageStaticReadOnly)
	view := CapturedViewContext{SourceCommit: "selected"}
	before, err := p.DescribeSurface(context.Background(), view, request)
	if err != nil {
		t.Fatal(err)
	}
	if renders != 0 || len(before.Dependencies) != 0 {
		t.Fatal("unresolved peer wiring rendered or guessed a dependency")
	}
	first, err := p.PrepareSurface(context.Background(), before)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(first.Body, []byte(`data-totals-href="/api/totals"`)) {
		t.Fatal("native lazy totals control was replaced")
	}
	key, err := surfaceContext("caller-reads").Key()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.EnsurePersist(context.Background(), key, first); err != nil {
		t.Fatal(err)
	}
	p.Store, err = fragmentcache.Open(cacheDir, owner)
	if err != nil {
		t.Fatal(err)
	}
	wired = true
	after, err := p.DescribeSurface(context.Background(), view, request)
	if err != nil {
		t.Fatal(err)
	}
	if after.InputFingerprint != before.InputFingerprint || len(after.Dependencies) != 1 || renders != 1 {
		t.Fatal("read declarations changed native page bytes or projected before lookup")
	}
	hit, err := p.PrepareSurface(context.Background(), after)
	if err != nil {
		t.Fatal(err)
	}
	if renders != 1 || discoveries != 2 || readCaptures != 2 || len(hit.Dependencies) != 1 || !bytes.Equal(first.Body, hit.Body) {
		t.Fatal("cache hit failed to attach current caller declarations without rendering")
	}
	got, _ := hit.Dependencies[0].canonical()
	want, _ := dependency.canonical()
	if !bytes.Equal(got, want) {
		t.Fatal("caller dependency selection changed")
	}
}

func TestPreparedDirectoryCallerReadErrorsFailBeforePreparation(t *testing.T) {
	d := mustDirectoryDataset(t, directoryFixture(t))
	sentinel := errors.New("peer read capture failed")
	for _, invalid := range []bool{false, true} {
		renders, discoveries := 0, 0
		producer := d.PageProducerWithReads(func(context.Context, CapturedViewContext, DirectoryPageArgs) (PageShellData, error) {
			return PageShellData{SagaID: appNavSaga, ShellVersion: "owned"}, nil
		}, nil, func(context.Context, CapturedViewContext, DirectoryPageArgs) ([]SurfaceRequest, error) {
			if !invalid {
				return nil, sentinel
			}
			request := NarrativeSurfaceRequest(saga.FragmentTarget(appNavSaga, "known"))
			request.LogicalPath = "/api/fragment?not-canonical=1"
			return []SurfaceRequest{request}, nil
		})
		p := SurfacePreparer{Producer: directoryCountingProducer{SurfaceProducer: producer, renders: &renders, discoveries: &discoveries}}
		_, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, PageShellRequest(DirectoryPageRequest("/features", "all"), RepresentationFull, PageStaticReadOnly))
		if err == nil || renders != 0 || discoveries != 0 {
			t.Fatal("failed or invalid peer declaration reached preparation")
		}
		if !invalid && !errors.Is(err, sentinel) {
			t.Fatal("peer error was hidden")
		}
	}
}
