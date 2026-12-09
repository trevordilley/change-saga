package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

type comparisonAcquisitionCounts struct {
	mu     sync.Mutex
	counts map[string]int
}

func (c *comparisonAcquisitionCounts) observe(event comparisonAcquisition) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.counts == nil {
		c.counts = map[string]int{}
	}
	c.counts[event.kind]++
}

func (c *comparisonAcquisitionCounts) get(kind string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.counts[kind]
}

func comparisonCountContext(ctx context.Context, counts *comparisonAcquisitionCounts) context.Context {
	return context.WithValue(ctx, comparisonAcquisitionKey{}, counts.observe)
}

func selectedComparisonFixture(t *testing.T) (serverReviewFixture, SnapshotSelection, *template.Template) {
	t.Helper()
	f, _, p := comparisonFixture(t)
	writeServerFile(t, filepath.Join(f.repo, "deleted.txt"), "deleted content\n")
	writeServerFile(t, filepath.Join(f.repo, "renamed.txt"), "rename content\n")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "capture base")
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	serverGit(t, f.repo, "rm", "deleted.txt")
	serverGit(t, f.repo, "mv", "renamed.txt", "moved.txt")
	writeServerFile(t, filepath.Join(f.repo, "queue.go"), "package queue\n\nfunc Enqueue() string { return \"redis\" }\n")
	writeServerFile(t, filepath.Join(f.repo, "added.txt"), "new content\n")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "capture head")
	head := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: head,
		Repository:   fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"},
		Comparison:   &SelectedRange{Base: base, Head: head, Exact: true},
		ReviewRanges: []SelectedRange{{ID: "pr-7", Base: head, Head: base, Exact: true}}}
	return f, selection, p.Template
}

func assertComparisonParity(t *testing.T, ctx context.Context, view CapturedViewContext, old, scoped ComparisonSurfaceProducer, request SurfaceRequest) SurfaceSpec {
	t.Helper()
	want, wantErr := old.DescribeSurface(ctx, view, request)
	got, gotErr := scoped.DescribeSurface(ctx, view, request)
	if wantErr != nil || gotErr != nil {
		if fmt.Sprint(wantErr) != fmt.Sprint(gotErr) {
			t.Fatalf("error parity %+v: old=%v scoped=%v", request, wantErr, gotErr)
		}
		var a, b *selectionError
		if errors.As(wantErr, &a) != errors.As(gotErr, &b) || a != nil && a.status != b.status {
			t.Fatal("selection error status changed")
		}
		return SurfaceSpec{}
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("owned spec/fingerprint/Surface/Renderer parity changed for %+v", request)
	}
	wantReady, err := (SurfacePreparer{Producer: old}).PrepareSurface(ctx, want)
	if err != nil {
		t.Fatal(err)
	}
	gotReady, err := (SurfacePreparer{Producer: scoped}).PrepareSurface(ctx, got)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(wantReady, gotReady) {
		t.Fatalf("native body/status/headers/dependencies changed for %+v", request)
	}
	return got
}

func TestSelectedComparisonCaptureNativeParityAndOwnedProjection(t *testing.T) {
	_, selection, tmpl := selectedComparisonFixture(t)
	var saved []SurfaceSpec
	var bodies [][]byte
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		doc := mustSelectedDocument(t, selected.SagaRoot)
		ownedCtx, scoped, close, err := NewSelectedComparisonCapture(ctx, selected, doc, tmpl)
		if err != nil {
			return err
		}
		defer close()
		old := scoped
		old.capture = nil
		// Exhaustive finite native selector enumeration, with a registration
		// Describe in the visitor, exercises the synchronous handoff too.
		err = scoped.EnumerateReadSurfaces(ownedCtx, selected.View, func(surface CatalogSurface) error {
			spec := assertComparisonParity(t, ownedCtx, selected.View, old, scoped, surface.Request)
			ready, err := scoped.RenderSurface(ownedCtx, spec)
			if err != nil {
				return err
			}
			saved, bodies = append(saved, spec), append(bodies, ready.Body)
			return nil
		})
		if err != nil {
			return err
		}
		for _, route := range []string{"/api/code", "/api/file-diff", "/reviews/pr-7/code", "/reviews/pr-7/file-diff"} {
			args := ComparisonArgs{File: "queue.go", Limit: 1}
			for {
				spec := assertComparisonParity(t, ownedCtx, selected.View, old, scoped, ComparisonSurfaceRequest(route, args))
				if spec.OwnedInputs.(ComparisonSurfaceInputs).Next == "" {
					break
				}
				args.Cursor = spec.OwnedInputs.(ComparisonSurfaceInputs).Next
			}
		}
		for _, request := range []SurfaceRequest{
			ComparisonSurfaceRequest("/api/code", ComparisonArgs{Ref: "bad"}),
			ComparisonSurfaceRequest("/api/code", ComparisonArgs{Ref: (coderef.Location{Commit: strings.Repeat("a", 40), Path: "queue.go"}).String()}),
			ComparisonSurfaceRequest("/api/code", ComparisonArgs{File: "absent"}),
			ComparisonSurfaceRequest("/api/code", ComparisonArgs{Cursor: "bad"}),
			ComparisonSurfaceRequest("/api/file-diff", ComparisonArgs{File: "absent"}),
			ComparisonSurfaceRequest("/api/file-diff", ComparisonArgs{File: "queue.go", Target: "absent"}),
			ComparisonSurfaceRequest("/reviews/missing/code", ComparisonArgs{}),
			ComparisonSurfaceRequest("/api/file-diff", ComparisonArgs{}),
		} {
			assertComparisonParity(t, ownedCtx, selected.View, old, scoped, request)
		}
		return selected.ValidateSourceInputs(ownedCtx)
	})
	if err != nil {
		t.Fatal(err)
	}
	for index, spec := range saved {
		ready, err := (ComparisonSurfaceProducer{Template: tmpl}).RenderSurface(context.Background(), spec)
		if err != nil || !bytes.Equal(ready.Body, bodies[index]) {
			t.Fatalf("source-free native projection %d: %v", index, err)
		}
	}
}

func TestSelectedComparisonCaptureConcurrentCountsAndScope(t *testing.T) {
	f, selection, tmpl := selectedComparisonFixture(t)
	counts := &comparisonAcquisitionCounts{}
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		ctx = comparisonCountContext(ctx, counts)
		doc := mustSelectedDocument(t, selected.SagaRoot)
		ownedCtx, scoped, close, err := NewSelectedComparisonCapture(ctx, selected, doc, tmpl)
		if err != nil {
			return err
		}
		defer close()
		request := ComparisonSurfaceRequest("/api/code", ComparisonArgs{File: "queue.go", Limit: 1})
		var wg sync.WaitGroup
		errs := make(chan error, 12)
		for range 12 {
			wg.Go(func() { _, err := scoped.DescribeSurface(ownedCtx, selected.View, request); errs <- err })
		}
		wg.Wait()
		for range 12 {
			if err := <-errs; err != nil {
				return err
			}
		}
		if counts.get("catalog") != 1 || counts.get("identity") != 2 {
			return fmt.Errorf("concurrent raw acquisitions: catalog=%d identity=%d", counts.get("catalog"), counts.get("identity"))
		}
		first, err := scoped.DescribeSurface(ownedCtx, selected.View, request)
		if err != nil {
			return err
		}
		// Mutating one returned catalog must not corrupt the receipt or another
		// returned spec; the owning view's mutable ranges must be detached too.
		input := first.OwnedInputs.(ComparisonSurfaceInputs)
		input.Catalog.Files[0].Path = "corrupt"
		again, err := scoped.DescribeSurface(ownedCtx, selected.View, request)
		if err != nil {
			return err
		}
		if again.OwnedInputs.(ComparisonSurfaceInputs).Catalog.Files[0].Path == "corrupt" {
			return fmt.Errorf("borrowed catalog mutation escaped")
		}
		badView := selected.View
		badView.AttributesIdentity = "wrong"
		if _, err := scoped.DescribeSurface(ownedCtx, badView, request); err == nil {
			return fmt.Errorf("wrong identity view accepted")
		}
		badView = selected.View
		badView.ReviewRanges[0].Base = strings.Repeat("f", 40)
		if _, err := scoped.DescribeSurface(ownedCtx, badView, request); err == nil {
			return fmt.Errorf("borrowed range mutation accepted")
		}
		badView.ReviewRanges[0].Base = selection.ReviewRanges[0].Base
		bad := scoped
		bad.SourceRoot = f.repo
		if _, err := bad.DescribeSurface(ownedCtx, selected.View, request); err == nil {
			return fmt.Errorf("wrong root accepted")
		}
		bad = scoped
		bad.Range.Head = strings.Repeat("f", 40)
		if _, err := bad.DescribeSurface(ownedCtx, selected.View, request); err == nil {
			return fmt.Errorf("wrong range accepted")
		}
		if _, err := scoped.DescribeSurface(ctx, selected.View, request); err == nil {
			return fmt.Errorf("missing token accepted")
		}
		if _, err := scoped.DescribeSurface(context.Background(), selected.View, request); err == nil {
			return fmt.Errorf("missing native context accepted")
		}
		wrongDeclaration := *doc
		wrongDeclaration.Manifest.Source.Repository = "https://example.test/wrong/repository.git"
		bad = scoped
		bad.Document = &wrongDeclaration
		if _, err := bad.DescribeSurface(ownedCtx, selected.View, request); err == nil {
			return fmt.Errorf("wrong declaration accepted")
		}
		missing := selected.View
		missing.ReviewRanges = nil
		if _, err := scoped.DescribeSurface(ownedCtx, missing, ComparisonSurfaceRequest("/reviews/pr-7/code", ComparisonArgs{})); err == nil {
			return fmt.Errorf("missing review reused opening range")
		}
		wrongSelected := selected
		wrongSelected.SourceRoot = f.repo
		if _, _, _, err := NewSelectedComparisonCapture(ctx, wrongSelected, doc, tmpl); err == nil {
			return fmt.Errorf("factory accepted wrong root")
		}
		wrongSelected = selected
		wrongSelected.View.SourceCommit = strings.Repeat("f", 40)
		if _, _, _, err := NewSelectedComparisonCapture(ctx, wrongSelected, doc, tmpl); err == nil {
			return fmt.Errorf("factory accepted mismatched source identity")
		}
		otherCtx, _, otherClose, err := NewSelectedComparisonCapture(ctx, selected, doc, tmpl)
		if err != nil {
			return err
		}
		defer otherClose()
		if _, err := scoped.DescribeSurface(otherCtx, selected.View, request); err == nil {
			return fmt.Errorf("other receipt token accepted")
		}
		cancelCtx, cancel := context.WithCancel(ownedCtx)
		cancel()
		if _, err := scoped.DescribeSurface(cancelCtx, selected.View, request); !errors.Is(err, context.Canceled) {
			return fmt.Errorf("cancellation lost: %v", err)
		}
		close()
		if _, err := scoped.DescribeSurface(ownedCtx, selected.View, request); err == nil {
			return fmt.Errorf("closed receipt accepted")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSelectedComparisonCaptureCancellationAndDriftDuringAcquisition(t *testing.T) {
	for _, mode := range []string{"cancel", "drift"} {
		t.Run(mode, func(t *testing.T) {
			f, selection, tmpl := selectedComparisonFixture(t)
			refusal := errors.New("expected acquisition refusal")
			err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
				ctx, p, close, err := NewSelectedComparisonCapture(ctx, selected, mustSelectedDocument(t, selected.SagaRoot), tmpl)
				if err != nil {
					return err
				}
				defer close()
				cancelCtx, cancel := context.WithCancel(ctx)
				defer cancel()
				var once sync.Once
				observe := func(event comparisonAcquisition) {
					if event.kind == "catalog" {
						once.Do(func() {
							if mode == "cancel" {
								cancel()
							} else {
								serverGit(t, f.repo, "config", "diff.scoped.binary", "true")
							}
						})
					}
				}
				acquiringCtx := context.WithValue(cancelCtx, comparisonAcquisitionKey{}, observe)
				request := ComparisonSurfaceRequest("/api/code", ComparisonArgs{})
				if spec, err := p.DescribeSurface(acquiringCtx, selected.View, request); err == nil || spec.OwnedInputs != nil {
					return fmt.Errorf("partial acquisition became a success: %v", err)
				}
				p.capture.mu.Lock()
				installed := len(p.capture.receipts)
				p.capture.mu.Unlock()
				if installed != 0 {
					return fmt.Errorf("partial receipt installed")
				}
				if mode == "cancel" {
					// A canceled request does not poison another reader's callback.
					if _, err := p.DescribeSurface(ctx, selected.View, request); err != nil {
						return err
					}
					return nil
				}
				if _, err := p.DescribeSurface(ctx, selected.View, request); !errors.Is(err, errComparisonProvisional) {
					return fmt.Errorf("drift receipt recovered silently: %v", err)
				}
				return refusal
			})
			if mode == "cancel" && err != nil || mode == "drift" && !errors.Is(err, refusal) {
				t.Fatal(err)
			}
		})
	}
}

func TestSelectedComparisonCaptureCountsVersusNativeAndLookupBeforeProjection(t *testing.T) {
	_, selection, tmpl := selectedComparisonFixture(t)
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		counts := &comparisonAcquisitionCounts{}
		ctx = comparisonCountContext(ctx, counts)
		ctx, p, close, err := NewSelectedComparisonCapture(ctx, selected, mustSelectedDocument(t, selected.SagaRoot), tmpl)
		if err != nil {
			return err
		}
		defer close()
		native := p
		native.capture = nil
		request := ComparisonSurfaceRequest("/api/code", ComparisonArgs{})
		for range 2 {
			if _, err := native.DescribeSurface(ctx, selected.View, request); err != nil {
				return err
			}
		}
		if counts.get("catalog") != 4 || counts.get("identity") != 4 {
			return fmt.Errorf("ordinary native acquisition behavior changed: %+v", counts.counts)
		}
		for range 2 {
			if _, err := p.DescribeSurface(ctx, selected.View, request); err != nil {
				return err
			}
		}
		if counts.get("catalog") != 5 || counts.get("identity") != 6 {
			return fmt.Errorf("scoped code reacquired catalog/identity: %+v", counts.counts)
		}
		cache, err := fragmentcache.Open(t.TempDir(), selected.View.Owner)
		if err != nil {
			return err
		}
		renders := 0
		counted := comparisonCountingProducer{p, &renders}
		preparer := SurfacePreparer{Producer: counted, Store: cache, ValidateContext: selected.ValidateSourceInputs}
		spec, err := preparer.DescribeSurface(ctx, selected.View, request)
		if err != nil {
			return err
		}
		ready, err := preparer.PrepareSurface(ctx, spec)
		if err != nil {
			return err
		}
		key, _ := selected.View.Snapshot.Key()
		if _, err = preparer.EnsurePersist(ctx, key, ready); err != nil {
			return err
		}
		counted.Template = template.Must(template.New("cannot-project").Parse("unused"))
		preparer.Producer = counted
		again, err := preparer.DescribeSurface(ctx, selected.View, request)
		if err != nil {
			return err
		}
		hit, err := preparer.PrepareSurface(ctx, again)
		if err != nil {
			return err
		}
		if renders != 1 || !bytes.Equal(hit.Body, ready.Body) || !reflect.DeepEqual(hit.Headers, ready.Headers) || !reflect.DeepEqual(hit.Dependencies, ready.Dependencies) {
			return fmt.Errorf("hit projected or changed native response")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSelectedComparisonCaptureNativeDriftAndPublicationGuard(t *testing.T) {
	for _, kind := range []string{"config-before", "attrs-before", "hook-code", "hook-file", "publication"} {
		t.Run(kind, func(t *testing.T) {
			f, selection, tmpl := selectedComparisonFixture(t)
			refusal := errors.New("expected scoped refusal")
			err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
				ctx, p, close, err := NewSelectedComparisonCapture(ctx, selected, mustSelectedDocument(t, selected.SagaRoot), tmpl)
				if err != nil {
					return err
				}
				defer close()
				request := ComparisonSurfaceRequest("/api/code", ComparisonArgs{})
				if kind == "hook-file" {
					request = ComparisonSurfaceRequest("/api/file-diff", ComparisonArgs{File: "queue.go"})
				}
				drift := func() { serverGit(t, f.repo, "config", "diff.scoped.binary", "true") }
				if kind == "attrs-before" {
					drift = func() { writeServerFile(t, filepath.Join(f.repo, ".git", "info", "attributes"), "*.go binary\n") }
				}
				if strings.HasPrefix(kind, "hook-") {
					p.afterCapture = drift
				} else if kind != "publication" {
					drift()
				}
				spec, err := p.DescribeSurface(ctx, selected.View, request)
				if kind == "publication" {
					if err != nil {
						return err
					}
					drift()
					cache, err := fragmentcache.Open(t.TempDir(), selected.View.Owner)
					if err != nil {
						return err
					}
					preparer := SurfacePreparer{Producer: p, Store: cache, ValidateContext: selected.ValidateSourceInputs}
					ready, err := preparer.PrepareSurface(ctx, spec)
					if err != nil {
						return err
					}
					key, _ := selected.View.Snapshot.Key()
					if _, err := preparer.EnsurePersist(ctx, key, ready); err == nil {
						return fmt.Errorf("drifting receipt published")
					}
					if err := selected.ValidateSourceInputs(ctx); err == nil {
						return fmt.Errorf("final drift validation bypassed")
					}
				} else if !errors.Is(err, errComparisonProvisional) {
					return fmt.Errorf("native drift was not refused: %v", err)
				}
				return refusal
			})
			if !errors.Is(err, refusal) {
				t.Fatal(err)
			}
		})
	}
}

func TestSelectedComparisonCapture205NativeAcquisitionBound(t *testing.T) {
	f, _, p := comparisonFixture(t)
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "committed selected narrative")
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	for i := range 205 {
		writeServerFile(t, filepath.Join(f.repo, fmt.Sprintf("tree/f%03d.txt", i)), "new\n")
	}
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "205 changed product files")
	head := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: head,
		Repository:   fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"},
		Comparison:   &SelectedRange{Base: base, Head: head, Exact: true},
		ReviewRanges: []SelectedRange{{ID: "pr-7", Base: base, Head: head, Exact: true}}}
	counts := &comparisonAcquisitionCounts{}
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		ctx = comparisonCountContext(ctx, counts)
		started := time.Now()
		ctx, producer, close, err := NewSelectedComparisonCapture(ctx, selected, mustSelectedDocument(t, selected.SagaRoot), p.Template)
		if err != nil {
			return err
		}
		defer close()
		catalog, _, err := producer.captureCatalog(ctx, selected.View, "")
		if err != nil {
			return err
		}
		if len(catalog.Files) != 205 {
			return fmt.Errorf("fixture changed %d files, want exactly 205", len(catalog.Files))
		}
		captureTime := time.Since(started)
		started = time.Now()
		// Impossible templates prove enumeration/registration do not project.
		producer.Template = template.Must(template.New("no-native-pages").Parse("unused"))
		reads, code, files := 0, 0, 0
		err = producer.EnumerateReadSurfaces(ctx, selected.View, func(surface CatalogSurface) error {
			spec, err := producer.DescribeSurface(ctx, selected.View, surface.Request)
			if err != nil {
				return err
			}
			input := spec.OwnedInputs.(ComparisonSurfaceInputs)
			if len(input.Catalog.Files) != 205 {
				return fmt.Errorf("incomplete catalog")
			}
			_, fileBody, _ := comparisonRoute(surface.Request.LogicalPath)
			if fileBody {
				files++
			} else {
				code++
			}
			reads++
			return nil
		})
		if err != nil {
			return err
		}
		// All opening+review code variants/windows and native diff limits/views
		// remain present. Same exact range shares one raw acquisition.
		if code != 2*(1+5*205)*5 || files != 4*205 {
			return fmt.Errorf("selector/window count changed: code=%d files=%d", code, files)
		}
		if counts.get("catalog") != 1 || counts.get("identity") != 2+2*files {
			return fmt.Errorf("raw acquisition bound: catalog=%d identity=%d reads=%d", counts.get("catalog"), counts.get("identity"), reads)
		}
		t.Logf("205 files: capture=%s enumerate+registration=%s reads=%d catalogs=%d identities=%d (2 capture + 2 per native file read)", captureTime, time.Since(started), reads, counts.get("catalog"), counts.get("identity"))
		return selected.ValidateSourceInputs(ctx)
	})
	if err != nil {
		t.Fatal(err)
	}
}
