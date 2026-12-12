package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/prepdiag"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestTechnicalUsageIndexSharedBySelectedPagesAndDrawers(t *testing.T) {
	root, _ := technicalFixture(t)
	commitServerDocumentation(t, root)
	trace := prepdiag.New(filepath.Join(t.TempDir(), "profile"))
	ctx := prepdiag.With(t.Context(), trace)
	selection := technicalPreparedSelection(root)
	err := ReadPublicationSnapshot(ctx, selection, func(ctx context.Context, s SelectedSnapshot) error {
		pages, err := CaptureSelectedTechnicalPages(ctx, s)
		if err != nil {
			return err
		}
		if len(pages.pages) < 3 {
			return fmt.Errorf("fixture needs multiple technical pages")
		}
		ins, err := selectedInspectorSources(ctx, s)
		if err != nil {
			return err
		}
		for _, target := range []string{"urn:change-saga:test:component:store", "urn:change-saga:test:component:reader", "urn:change-saga:test:system:flags"} {
			if _, err = ins.capture(ctx, TechnicalUsagesRequest(target)); err != nil {
				return err
			}
		}
		if n := trace.Progress().Counts["technical_usage_index_build"]; n != 1 {
			return fmt.Errorf("rebuilt global index for sibling pages/drawers: %d", n)
		}
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if _, err = s.loadTechnicalUsageIndex(cancelled); !errors.Is(err, context.Canceled) {
			return fmt.Errorf("cached index ignored cancellation: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// A new captured snapshot owns a new index; no history reader or borrowed
	// document from the closed callback is reused just because its commit agrees.
	err = ReadPublicationSnapshot(ctx, selection, func(ctx context.Context, s SelectedSnapshot) error {
		_, err := s.loadTechnicalUsageIndex(ctx)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := trace.Progress().Counts["technical_usage_index_build"]; n != 2 {
		t.Fatal("index escaped selected callback", n)
	}
}

func TestTechnicalPageIndexExactPinsAndContentDetachment(t *testing.T) {
	d := &TechnicalPageDataset{}
	for _, pin := range []string{"first", "second"} {
		args := TechnicalPageArgs{Kind: DirectoryWhiteboardDetail, ID: "architecture", ContentDigest: pin}
		d.pages = append(d.pages, technicalCapturedPage{Request: TechnicalPageRequest(args), Content: TechnicalPageContent{args: args, raw: []byte(pin)}})
	}
	if err := d.indexRequests(); err != nil {
		t.Fatal(err)
	}
	for _, page := range d.pages {
		got, err := d.Content(page.Request)
		if err != nil || !bytes.Equal(got.raw, page.Content.raw) {
			t.Fatal("selector collapsed", got, err)
		}
		got.raw[0] = 'X'
		if page.Content.raw[0] == 'X' {
			t.Fatal("returned bytes mutate captured page")
		}
	}
	// Prototype adaptation updates content in the original request slot.
	d.pages[1].Content.raw = []byte("adapted")
	got, err := d.Content(d.pages[1].Request)
	if err != nil || string(got.raw) != "adapted" {
		t.Fatal("index retained stale copied inputs", got, err)
	}
	missing := TechnicalPageRequest(TechnicalPageArgs{Kind: DirectoryWhiteboardDetail, ID: "architecture", ContentDigest: "missing"})
	if _, err = d.Content(missing); err == nil {
		t.Fatal("unknown pin resolved to another selection")
	}
}

func benchmarkTechnicalUsageInputs(b *testing.B) (*saga.Saga, requirements.Inventory) {
	b.Helper()
	doc := &saga.Saga{Root: b.TempDir()}
	doc.Manifest.ID = "benchmark"
	deck := &saga.Deck{Target: "urn:change-saga:benchmark:deck:example"}
	deck.Title = "Example"
	slide := &saga.Slide{Target: "urn:change-saga:benchmark:slide:example"}
	slide.Title = "Example"
	deck.Slides = append(deck.Slides, slide)
	doc.Decks = append(doc.Decks, deck)
	doc.Features = append(doc.Features, &saga.Feature{ID: "feature", Decks: []*saga.Deck{deck}})
	inv := requirements.Inventory{SagaID: "benchmark"}
	for i := range 500 {
		target := fmt.Sprintf("urn:change-saga:benchmark:component:c-%03d", i)
		rev := requirements.TechnicalRevision{ID: "r1"}
		inv.Records = append(inv.Records, requirements.TechnicalRecord{Kind: "component", Target: target, Revisions: []requirements.TechnicalRevision{rev}, CurrentRevision: &rev})
		pin := saga.DocumentationLink{Target: target, Revision: requirements.ContentPin(target, "r1")}
		item := &saga.Item{Target: fmt.Sprintf("urn:change-saga:benchmark:item:i-%03d", i)}
		item.Documentation = &pin
		slide.Items = append(slide.Items, item)
	}
	return doc, inv
}

var technicalUsageBenchmarkSink technicalUsageIndex

func BenchmarkTechnicalUsageIndexReuse(b *testing.B) {
	doc, inventory := benchmarkTechnicalUsageInputs(b)
	benchmarkTechnicalUsageReuse(b, doc, inventory)
}

func benchmarkTechnicalUsageReuse(b *testing.B, doc *saga.Saga, inventory requirements.Inventory) {
	b.Run("rebuild-each-selection", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			technicalUsageBenchmarkSink = indexTechnicalUsages(doc, inventory)
		}
	})
	b.Run("reuse-selected-index", func(b *testing.B) {
		var cache technicalUsageCache
		_, _ = cache.get(b.Context(), doc, inventory)
		b.ReportAllocs()
		for b.Loop() {
			var err error
			technicalUsageBenchmarkSink, err = cache.get(b.Context(), doc, inventory)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}

// Opt-in real committed Saga measurement. It captures inputs once and measures
// index construction/reuse only; it neither publishes nor times a whole sync.
func BenchmarkTechnicalUsageIndexCommittedSaga(b *testing.B) {
	root, commit := os.Getenv("CHANGE_SAGA_BENCH_SAGA"), os.Getenv("CHANGE_SAGA_BENCH_COMMIT")
	if root == "" || commit == "" {
		b.Skip("set an exact committed Saga benchmark source")
	}
	ns := fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "github.com/trevordilley/change-saga"}
	selection := SnapshotSelection{SagaRoot: root, SagaRevision: commit, Repository: ns, SourceRepository: filepath.Dir(root), SourceRevision: commit, SourceNamespace: ns}
	err := readResolvedPublicationSnapshot(b.Context(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		doc, validation, err := s.loadNarrative(ctx)
		if err != nil {
			return err
		}
		if !validation.Valid {
			return fmt.Errorf("invalid committed narrative")
		}
		inv, err := s.loadInventory(ctx, doc.Manifest.ID)
		if err != nil {
			return err
		}
		b.Logf("committed inventory records=%d", len(inv.Inventory.Records))
		benchmarkTechnicalUsageReuse(b, doc, inv.Inventory)
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
}

func BenchmarkTechnicalPageCaptureCommittedSaga(b *testing.B) {
	root, commit := os.Getenv("CHANGE_SAGA_BENCH_SAGA"), os.Getenv("CHANGE_SAGA_BENCH_COMMIT")
	if root == "" || commit == "" {
		b.Skip("set an exact committed Saga benchmark source")
	}
	ns := fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "github.com/trevordilley/change-saga"}
	selection := SnapshotSelection{SagaRoot: root, SagaRevision: commit, Repository: ns, SourceRepository: filepath.Dir(root), SourceRevision: commit, SourceNamespace: ns}
	err := readResolvedPublicationSnapshot(b.Context(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		b.Run("capture", func(b *testing.B) {
			var trace *prepdiag.Trace
			if path := os.Getenv("CHANGE_SAGA_BENCH_TRACE"); path != "" {
				trace = prepdiag.New(path)
				ctx = prepdiag.With(ctx, trace)
			}
			var pages *TechnicalPageDataset
			b.ReportAllocs()
			for b.Loop() {
				var err error
				pages, err = CaptureSelectedTechnicalPages(ctx, s)
				if err != nil {
					b.Fatal(err)
				}
			}
			var raw bytes.Buffer
			for _, page := range pages.pages {
				key, err := page.Request.canonical()
				if err != nil {
					b.Fatal(err)
				}
				raw.Write(key)
				raw.Write(page.Content.raw)
				for _, read := range page.Content.reads {
					key, err := read.canonical()
					if err != nil {
						b.Fatal(err)
					}
					raw.Write(key)
				}
			}
			b.Logf("pages=%d raw-inputs-and-reads=%s", len(pages.pages), fragmentcache.DigestOutput(raw.Bytes()))
			if trace != nil {
				trace.Write("capture")
			}
		})
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
}

func BenchmarkTechnicalPageExactLookup(b *testing.B) {
	d := &TechnicalPageDataset{}
	for i := range 500 {
		args := TechnicalPageArgs{Kind: DirectoryTechnicalRecord, RecordKind: "component", ID: fmt.Sprintf("c-%03d", i)}
		d.pages = append(d.pages, technicalCapturedPage{Request: TechnicalPageRequest(args), Content: TechnicalPageContent{args: args, raw: []byte(`{"SagaID":"benchmark"}`)}})
	}
	request := d.pages[len(d.pages)-1].Request
	if err := d.indexRequests(); err != nil {
		b.Fatal(err)
	}
	linear := *d
	linear.byRequest = nil
	for name, dataset := range map[string]*TechnicalPageDataset{"linear-last-selection": &linear, "indexed-last-selection": d} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := dataset.Content(request); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
