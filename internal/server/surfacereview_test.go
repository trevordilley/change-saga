package server

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/reviewstore"
	"github.com/twentyideas/changesaga/internal/saga"
	"time"
)

func mustReviewDocument(t *testing.T, root string) *saga.Saga {
	t.Helper()
	doc, validation, err := saga.Load(root)
	if err != nil || !validation.Valid {
		t.Fatalf("native review document: %v %+v", err, validation)
	}
	return doc
}
func reviewLandingForTest(s SelectedSnapshot, states map[string]reviewstate.State) ReviewLandingMetadata {
	return ReviewLandingMetadata{SagaCommit: s.View.SagaGitSource.Commit, SourceCommit: s.View.SourceCommit, ReviewRanges: append([]CapturedRange{}, s.View.ReviewRanges...), States: states}
}
func nativeReadingReview(t *testing.T, a *app, doc *saga.Saga, id string, authors map[string]string) string {
	t.Helper()
	review := doc.FindReview(id)
	report := a.reviewReports(context.Background(), doc, []*saga.Review{review})[0]
	v := makeReviewPageView(doc, review, report, reviewPageOptions{comparing: !a.rng.Observe(), snapshot: func(*saga.Slide) string { return "" }, visual: nativeReviewSlideVisual, references: nativeReviewItemReferences, selections: func(i *saga.Item) int { return len(i.Selections) }, checkpoint: func(p *saga.Plan, id string) *checkpointReviewView {
		return a.checkpointReview(context.Background(), doc, p, id)
	}}).readingProjection(authors)
	body, err := renderNativeReviewBody("review-page", v)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}
func TestPreparedReviewNativeParityOwnedReopenAndIndependentRange(t *testing.T) {
	f := savedHistoryFixture(t)
	original := mustReviewDocument(t, f.root)
	states := map[string]reviewstate.State{"pr-7": reviewstate.NewLandings(f.repo).Detect(context.Background(), original.FindReview("pr-7"))}
	cacheRoot := t.TempDir()
	var firstSpecs []SurfaceSpec
	var firstResults []PrepareResult
	var firstProducer []SurfaceProducer
	var firstKeys []fragmentcache.InputKey
	var roots []string
	var savedView CapturedViewContext
	var dataset *ReviewDataset
	for capture := 0; capture < 2; capture++ {
		err := ReadSelectedSnapshot(context.Background(), f.selection, func(ctx context.Context, s SelectedSnapshot) error {
			savedView = s.View
			roots = append(roots, s.SagaRoot, s.SourceRoot)
			doc := mustReviewDocument(t, s.SagaRoot)
			d, err := CaptureSelectedReviewPages(ctx, s, ReviewPageSources{Document: doc, Landing: reviewLandingForTest(s, states)})
			if err != nil {
				return err
			}
			dataset = d
			cache, err := fragmentcache.Open(cacheRoot, s.View.Owner)
			if err != nil {
				return err
			}
			contextKey, err := s.View.Snapshot.Key()
			if err != nil {
				return err
			}
			nativeApp := &app{root: f.root, sourceDir: f.repo, rng: gitdiff.Range{Against: f.base, Head: f.head}}
			_, authors, err := captureSavedReviewReport(ctx, s, doc, doc.FindReview("pr-7"))
			if err != nil {
				return err
			}
			expected := nativeReadingReview(t, nativeApp, original, "pr-7", authors)
			c, err := d.Content(ReviewPageRequest(ReviewPageArgs{Review: "pr-7"}))
			if err != nil {
				return err
			}
			projected, err := c.pageContent(ctx, PageStaticReadOnly)
			if err != nil {
				return err
			}
			if string(projected.Reviews) != expected {
				return fmt.Errorf("native readonly deck differs from owned reconstruction\nwant: %s\ngot: %s", expected, projected.Reviews)
			}
			for _, want := range []string{"Saved decision.", "Saved discussion.", "out_of_date", "dev@example.test", "Read-only snapshot", "Explain the move.", "PR 7"} {
				if !strings.Contains(string(projected.Reviews), want) {
					return fmt.Errorf("deck lost %q", want)
				}
			}
			if !strings.Contains(string(projected.Reviews), f.reviewHead[:7]) || strings.Contains(string(projected.Reviews), "Frozen at") {
				return fmt.Errorf("independent review range or open/frozen state lost")
			}
			for _, all := range []bool{false, true} {
				args := ReviewPageArgs{DetailsAll: all}
				content, err := d.Content(ReviewPageRequest(args))
				if err != nil {
					return err
				}
				page, err := content.pageContent(ctx, PageStaticReadOnly)
				if err != nil {
					return err
				}
				native := reviewIndexView{Saga: original, ReadOnly: true}
				review := original.FindReview("pr-7")
				report := reviewstate.Outline(review, states[review.ID])
				href := reviewHref(review.ID) + "/summary"
				if all {
					report = nativeApp.reviewReports(ctx, original, []*saga.Review{review})[0]
					href = ""
				}
				native.Reviews = []reviewSummaryView{{Report: report, Href: reviewHref(review.ID), DetailsHref: href}}
				native.Directory = reviewsDirectory(native.Reviews, "", false)
				for i, row := range native.Directory.Rows {
					native.Reviews[i].Hidden = row.Hidden
				}
				want, err := renderNativeReviewBody("review-index", native)
				if err != nil {
					return err
				}
				if page.Reviews != want {
					return fmt.Errorf("native details=%v review index differs", all)
				}
			}
			shell := PageShellData{SagaID: "app", SagaTitle: "App", ShellVersion: "captured-shell", Comparing: true}
			pages := d.PageProducer(shell)
			var selections []SurfaceRequest
			if err := d.EnumerateReadSurfaces(ctx, s.View, func(c CatalogSurface) error {
				if c.Request.Kind == SurfaceReviewRead {
					selections = append(selections, c.Request)
				} else {
					selections = append(selections, PageShellRepresentations(c.Request, PageStaticReadOnly)...)
				}
				return nil
			}); err != nil {
				return err
			}
			var keys []fragmentcache.InputKey
			for i, request := range selections {
				var producer SurfaceProducer = d
				if request.Kind == SurfacePageShell {
					producer = pages
				}
				preparer := SurfacePreparer{Producer: producer, Store: cache, ValidateContext: s.ValidateSourceInputs}
				spec, err := preparer.DescribeSurface(ctx, s.View, request)
				if err != nil {
					return err
				}
				values, err := spec.OwnedInputs.canonicalSurfaceInputs()
				if err != nil {
					return err
				}
				for _, value := range values {
					for _, root := range []string{s.SagaRoot, s.SourceRoot, f.repo} {
						if bytes.Contains(value.Value, []byte(root)) {
							return fmt.Errorf("borrowed locator escaped owned inputs")
						}
					}
				}
				ready, err := preparer.PrepareSurface(ctx, spec)
				if err != nil {
					return err
				}
				if ready.Status != 200 || ready.MediaType != "text/html; charset=utf-8" {
					return fmt.Errorf("native metadata lost")
				}
				if !slicesContainHeader(ready.Headers, fragmentcache.HeaderCacheControl, "no-store") {
					return fmt.Errorf("native no-store missing")
				}
				if request.Kind == SurfacePageShell && !slicesContainHeader(ready.Headers, fragmentcache.HeaderVary, pageVary) {
					return fmt.Errorf("native Vary missing")
				}
				assertSavedReadonly(t, string(ready.Body))
				for _, bad := range []string{"data-review-token", "data-review-mine", "data-review-snapshot", "review-token"} {
					if strings.Contains(string(ready.Body), bad) {
						return fmt.Errorf("visitor capability escaped: %s", bad)
					}
				}
				if _, err = preparer.EnsurePersist(ctx, contextKey, ready); err != nil {
					return err
				}
				if capture == 0 {
					firstSpecs = append(firstSpecs, spec)
					firstResults = append(firstResults, ready)
					firstProducer = append(firstProducer, producer)
				} else {
					if !bytes.Equal(firstResults[i].Body, ready.Body) || !reflect.DeepEqual(firstResults[i].Headers, ready.Headers) {
						return fmt.Errorf("temporary placements changed bytes/metadata")
					}
					calls := 0
					hit := SurfacePreparer{Producer: failSavedRender{SurfaceProducer: producer, calls: &calls}, Store: cache}
					reread, err := hit.PrepareSurface(ctx, spec)
					if err != nil || calls != 0 || !bytes.Equal(reread.Body, ready.Body) || !reflect.DeepEqual(reread.Dependencies, ready.Dependencies) {
						return fmt.Errorf("reopened normal store rerendered or lost finite reads: %v", err)
					}
				}
				keys = append(keys, spec.InputFingerprint)
			}
			if capture == 0 {
				firstKeys = keys
			} else if !reflect.DeepEqual(firstKeys, keys) {
				return fmt.Errorf("temporary placement changed actual fingerprints")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, root := range roots {
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Fatal("selected root survived", root)
		}
	}
	// Both extracted trees and the original repositories are now unavailable.
	offline := f.repo + "-offline"
	if err := os.Rename(f.repo, offline); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(offline, f.repo)
	for i, spec := range firstSpecs {
		got, err := (SurfacePreparer{Producer: firstProducer[i]}).PrepareSurface(context.Background(), spec)
		if err != nil || !bytes.Equal(got.Body, firstResults[i].Body) || !reflect.DeepEqual(got.Headers, firstResults[i].Headers) {
			t.Fatalf("source-free render differs: %v", err)
		}
	}
	if dataset == nil || savedView.Owner.SagaRoot == "" {
		t.Fatal("normal original owner missing")
	}
}
func slicesContainHeader(headers []fragmentcache.Header, name fragmentcache.HeaderName, value string) bool {
	for _, h := range headers {
		if h.Name == name && h.Value == value {
			return true
		}
	}
	return false
}

func TestPreparedReviewItemOffsetsAndNativeDiffParity(t *testing.T) {
	t.Run("reference-budget", func(t *testing.T) { testPreparedReviewItemOffsets(t, 58, 58, 1, []int{0, 25, 50}) })
	t.Run("line-budget-and-cap", func(t *testing.T) { testPreparedReviewItemOffsets(t, 2000, 10, 1500, []int{0, 4, 8}) })
	t.Run("mixed-source-windows", func(t *testing.T) { testPreparedReviewItemSpans(t, 2000, 30, mixedReviewSpan, []int{0, 10, 22}) })
}
func reviewItemFixture(t *testing.T, lines, count int, span func(int) int) (serverReviewFixture, SnapshotSelection, reviewstate.State) {
	t.Helper()
	f := newServerReviewFixture(t)
	doc := mustReviewDocument(t, f.root)
	review := doc.FindReview("pr-7")
	item := review.Deck.Slides[0].Items[0]
	// Distinct valid exact source references exercise native 25/25/8 paging.
	source := "package queue\n\nfunc Enqueue() string { return \"postgres\" }\n"
	for i := 0; i < lines; i++ {
		source += "// linked line " + strconv.Itoa(i) + "\n"
	}
	writeServerFile(t, filepath.Join(f.repo, "queue.go"), source)
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Source lines for linked evidence")
	sourceCommit := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	resolver, err := coderesolve.New(context.Background(), f.repo)
	if err != nil {
		t.Fatal(err)
	}
	var refs []coderef.Reference
	for i := 0; i < count; i++ {
		ref, err := resolver.Author(context.Background(), coderef.Location{Commit: sourceCommit, Path: "queue.go", Start: 4 + i, End: 3 + i + span(i)}, "")
		if err != nil {
			t.Fatal(err)
		}
		refs = append(refs, ref)
	}
	resolver.Close()
	evidence := filepath.Join(review.Deck.Directory, saga.FlatEvidenceFilename(item.Target, "queue"))
	writeServerJSON(t, evidence, saga.CodeFile{Version: saga.CurrentVersion, References: refs})
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Many linked references")
	selectedCommit := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "main"))
	doc = mustReviewDocument(t, f.root)
	state := reviewstate.NewLandings(f.repo).Detect(context.Background(), doc.FindReview("pr-7"))
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: selectedCommit, SourceRevision: selectedCommit, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, ReviewRanges: []SelectedRange{{ID: "pr-7", Base: base, Head: selectedCommit, Exact: true}}}

	return f, selection, state
}
func testPreparedReviewItemOffsets(t *testing.T, lines, count, span int, wantOffsets []int) {
	testPreparedReviewItemSpans(t, lines, count, func(int) int { return span }, wantOffsets)
}
func testPreparedReviewItemSpans(t *testing.T, lines, count int, span func(int) int, wantOffsets []int) {
	f, selection, state := reviewItemFixture(t, lines, count, span)
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		doc := mustReviewDocument(t, s.SagaRoot)
		d, err := CaptureSelectedReviewPages(ctx, s, ReviewPageSources{Document: doc, Landing: reviewLandingForTest(s, map[string]reviewstate.State{"pr-7": state})})
		if err != nil {
			return err
		}
		_, handler := reviewApp(t, f, gitdiff.Range{})
		var offsets []int
		err = d.EnumerateReadSurfaces(ctx, s.View, func(c CatalogSurface) error {
			args := c.Request.CanonicalArgs.(ReviewPageArgs)
			if args.Part != "item-diffs" {
				return nil
			}
			offsets = append(offsets, args.Offset)
			spec, err := d.DescribeSurface(ctx, s.View, c.Request)
			if err != nil {
				return err
			}
			result, err := (SurfacePreparer{Producer: d}).PrepareSurface(ctx, spec)
			if err != nil {
				return err
			}
			q := url.Values{"target": {args.Target}}
			if args.Offset > 0 {
				q.Set("offset", strconv.Itoa(args.Offset))
			}
			native := getPage(t, handler, reviewHref(args.Review)+"/item-diffs?"+q.Encode())
			if !bytes.Equal(native.Body.Bytes(), result.Body) || native.Header().Get("Content-Type") != result.MediaType {
				return fmt.Errorf("native item offset %d differs", args.Offset)
			}
			deps, err := d.DiscoverReadDependencies(ctx, spec, result.Body)
			if err != nil {
				return err
			}
			position := len(offsets) - 1
			if position+1 < len(wantOffsets) {
				if len(deps) != 1 || deps[0].CanonicalArgs.(ReviewPageArgs).Offset != wantOffsets[position+1] {
					return fmt.Errorf("native continuation missing at %d", args.Offset)
				}
			} else if len(deps) != 0 {
				return fmt.Errorf("invented continuation")
			}

			return nil
		})
		if err == nil && !reflect.DeepEqual(offsets, wantOffsets) {
			return fmt.Errorf("native offsets %v, want %v", offsets, wantOffsets)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPreparedReviewRefusesMissingRangeObjectCancelAndDrift(t *testing.T) {
	f := savedHistoryFixture(t)
	state := reviewstate.NewLandings(f.repo).Detect(context.Background(), mustReviewDocument(t, f.root).FindReview("pr-7"))
	for _, which := range []string{"metadata", "range", "object", "cancel", "drift", "outline", "missing-state", "extra-state", "duplicate-review", "duplicate-range", "invalid-source", "non-oid"} {
		t.Run(which, func(t *testing.T) {
			err := ReadSelectedSnapshot(context.Background(), f.selection, func(ctx context.Context, s SelectedSnapshot) error {
				doc := mustReviewDocument(t, s.SagaRoot)
				metadata := reviewLandingForTest(s, map[string]reviewstate.State{"pr-7": state})
				switch which {
				case "metadata":
					metadata.SagaCommit = strings.Repeat("0", 40)
				case "range":
					s.View.ReviewRanges = nil
					metadata.ReviewRanges = nil
				case "non-oid":
					s.View.SourceCommit = "HEAD"
					metadata.SourceCommit = "HEAD"
				case "missing-state":
					metadata.States = map[string]reviewstate.State{}
				case "extra-state":
					metadata.States["unrelated"] = state
				case "duplicate-review":
					doc.Reviews = append(doc.Reviews, doc.Reviews[0])
					metadata.States["unrelated"] = state
				case "duplicate-range":
					s.View.ReviewRanges = append(s.View.ReviewRanges, s.View.ReviewRanges[0])
					metadata.ReviewRanges = append([]CapturedRange{}, s.View.ReviewRanges...)
				case "invalid-source":
					metadata.States["pr-7"] = reviewstate.State{State: reviewstate.StateOpen, Source: "unverified"}
				case "object":
					doc.FindReview("pr-7").Approvals[0].Commit = strings.Repeat("0", 40)
				case "outline":
					doc = mustSelectedDocument(t, s.SagaRoot)
				case "cancel":
					cancelled, cancel := context.WithCancel(ctx)
					cancel()
					ctx = cancelled
				case "drift":
					writeServerFile(t, filepath.Join(f.repo, ".git", "info", "attributes"), "queue.go -diff\n")
					defer os.Remove(filepath.Join(f.repo, ".git", "info", "attributes"))
				}
				d, err := CaptureSelectedReviewPages(ctx, s, ReviewPageSources{Document: doc, Landing: metadata})
				if err == nil || d != nil {
					return fmt.Errorf("immutable success for %s", which)
				}
				if which == "non-oid" && !strings.Contains(err.Error(), "full object IDs") {
					return fmt.Errorf("non-OID receipt reached source access before validation: %v", err)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPreparedReviewLandingFactIdentityAndNativeFrozenSeparation(t *testing.T) {
	f := newMergedReviewFixture(t)
	selectedCommit := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "main"))
	original := mustReviewDocument(t, f.root)
	native := reviewstate.NewLandings(f.repo)
	states := map[string]reviewstate.State{}
	var ranges []SelectedRange
	for _, r := range original.Reviews {
		states[r.ID] = native.Detect(context.Background(), r)
		rng, err := reviewstate.ResolveRange(context.Background(), f.repo, r)
		if err != nil {
			t.Fatal(err)
		}
		ranges = append(ranges, SelectedRange{ID: r.ID, Base: rng.BaseOID, Head: rng.HeadOID, Exact: true})
	}
	if states["pr-7"].State != reviewstate.StateMerged || original.FindReview("pr-7").Merged != nil {
		t.Fatal("fixture must distinguish detected merge from authored freeze")
	}
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: selectedCommit, SourceRevision: selectedCommit, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, Comparison: &SelectedRange{Base: base, Head: selectedCommit, Exact: true}, ReviewRanges: ranges}
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		doc := mustReviewDocument(t, s.SagaRoot)
		d, err := CaptureSelectedReviewPages(ctx, s, ReviewPageSources{Document: doc, Landing: reviewLandingForTest(s, states)})
		if err != nil {
			return err
		}
		content, err := d.Content(ReviewPageRequest(ReviewPageArgs{DetailsAll: true}))
		if err != nil {
			return err
		}
		v, err := content.pageContent(ctx, PageStaticReadOnly)
		if err != nil {
			return err
		}
		if !strings.Contains(string(v.Reviews), `data-review-state-badge="merged"`) || !strings.Contains(string(v.Reviews), `data-directory-archived-row`) {
			return fmt.Errorf("native merged state missing")
		}
		deck, _ := d.Content(ReviewPageRequest(ReviewPageArgs{Review: "pr-7"}))
		page, err := deck.pageContent(ctx, PageStaticReadOnly)
		if err != nil {
			return err
		}
		if strings.Contains(string(page.Reviews), "Frozen at") {
			return fmt.Errorf("detected merge was falsely frozen")
		}
		before, _ := content.canonicalSurfaceInputs()
		// Counterfactual native fact checks identity sensitivity only; never writes
		// authored data or represents this test fact as a real observed merge.
		changed := map[string]reviewstate.State{}
		for id, state := range states {
			changed[id] = state
		}
		changed["pr-7"] = reviewstate.State{State: reviewstate.StateOpen, Source: reviewstate.StateDetected}
		other, err := CaptureSelectedReviewPages(ctx, s, ReviewPageSources{Document: doc, Landing: reviewLandingForTest(s, changed)})
		if err != nil {
			return err
		}
		c, _ := other.Content(ReviewPageRequest(ReviewPageArgs{DetailsAll: true}))
		after, _ := c.canonicalSurfaceInputs()
		if reflect.DeepEqual(before, after) {
			return fmt.Errorf("consumed landing state omitted from identity")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPreparedReviewCurrentOutdatedFrozenAndResponseContract(t *testing.T) {
	f := savedHistoryFixture(t)
	selection := f.selection
	selection.ReviewRanges[0].Head = f.head
	capture := func() (SurfaceSpec, PrepareResult) {
		t.Helper()
		original := mustReviewDocument(t, f.root)
		state := reviewstate.NewLandings(f.repo).Detect(context.Background(), original.FindReview("pr-7"))
		var spec SurfaceSpec
		var ready PrepareResult
		err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
			doc := mustReviewDocument(t, s.SagaRoot)
			dataset, err := CaptureSelectedReviewPages(ctx, s, ReviewPageSources{Document: doc, Landing: reviewLandingForTest(s, map[string]reviewstate.State{"pr-7": state})})
			if err != nil {
				return err
			}
			page := ReviewPageRequest(ReviewPageArgs{Review: "pr-7"})
			content, err := dataset.Content(page)
			if err != nil {
				return err
			}
			needs, err := content.DeprecationReadNeeds()
			deck := doc.FindReview("pr-7").Deck
			if err != nil || len(needs) != 2 || needs[0].Target != deck.Target || needs[1].Target != deck.Slides[0].Target || !needs[0].Children || !needs[1].Children {
				return fmt.Errorf("native compact deck/slide read seam lost: %+v %v", needs, err)
			}
			producer := dataset.PageProducer(PageShellData{SagaID: "app", SagaTitle: "App", ShellVersion: "native-shell"})
			request := PageShellRequest(page, RepresentationFull, PageStaticReadOnly)
			spec, err = producer.DescribeSurface(ctx, s.View, request)
			if err != nil {
				return err
			}
			ready, err = (SurfacePreparer{Producer: producer}).PrepareSurface(ctx, spec)
			if err != nil {
				return err
			}
			// Correct no-store policy is in the preimage; a saved legacy headerless
			// response can never alias the corrected contract's descriptor.
			legacy := producer
			captured := legacy.Capture
			legacy.Capture = func(ctx context.Context, v CapturedViewContext, r SurfaceRequest, c PageCapability) (PageShellCapture, error) {
				out, err := captured(ctx, v, r, c)
				out.Shell.Response = nil
				return out, err
			}
			before, err := legacy.DescribeSurface(ctx, s.View, request)
			if err != nil {
				return err
			}
			if before.InputFingerprint == spec.InputFingerprint {
				return fmt.Errorf("headerless legacy contract aliased native no-store")
			}
			failing := dataset.PageProducerWithReads(func(context.Context, CapturedViewContext, ReviewPageArgs) (PageShellData, error) {
				return PageShellData{SagaID: "app", ShellVersion: "native-shell"}, nil
			}, func(context.Context, CapturedViewContext, ReviewPageArgs, []ReviewDeprecationRead) ([]SurfaceRequest, error) {
				return nil, fmt.Errorf("compact adapter unavailable")
			})
			if _, err = failing.DescribeSurface(ctx, s.View, request); err == nil {
				return fmt.Errorf("missing required caller read became immutable success")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return spec, ready
	}
	current, currentBody := capture()
	if !bytes.Contains(currentBody.Body, []byte(`data-currency="current"`)) {
		t.Fatal("current decision lost")
	}
	doc := mustReviewDocument(t, f.root)
	slide := doc.FindReview("pr-7").Deck.Slides[0]
	writeServerFile(t, filepath.Join(slide.Directory, slide.Entrypoint), `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><title>Updated after saved decision</title><rect id="node" width="5" height="5"/></svg>`)
	selection.SagaRevision = commitServerDocumentation(t, f.root)
	stale, staleBody := capture()
	if current.InputFingerprint == stale.InputFingerprint || bytes.Equal(currentBody.Body, staleBody.Body) || !bytes.Contains(staleBody.Body, []byte(`data-currency="out_of_date"`)) {
		t.Fatal("native outdated decision failed to change key/bytes")
	}
	if err := reviewstore.Freeze(f.root, "pr-7", saga.ReviewMerge{Base: f.base, Head: f.head, Landed: f.reviewHead, MergedAt: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)}); err != nil {
		t.Fatal(err)
	}
	selection.SagaRevision = commitServerDocumentation(t, f.root)
	frozen, frozenBody := capture()
	if frozen.InputFingerprint == stale.InputFingerprint || !bytes.Contains(frozenBody.Body, []byte("Frozen at")) || !bytes.Contains(frozenBody.Body, []byte("landed as")) {
		t.Fatal("authored freeze lost its distinct native identity")
	}
	assertSavedReadonly(t, string(frozenBody.Body))
}

func TestPreparedReviewUsesOneNativeReportForPagesAndLineSelectors(t *testing.T) {
	f := savedHistoryFixture(t)
	err := ReadSelectedSnapshot(context.Background(), f.selection, func(ctx context.Context, s SelectedSnapshot) error {
		doc := mustReviewDocument(t, s.SagaRoot)
		var builds atomic.Int64
		ctx = eligibilityControl(ctx, "", &builds)
		d, err := CaptureSelectedReviewPages(ctx, s, ReviewPageSources{Document: doc, Landing: reviewLandingForTest(s, map[string]reviewstate.State{"pr-7": {State: reviewstate.StateOpen, Source: reviewstate.StateDetected}})})
		if err != nil {
			return err
		}
		if builds.Load() != 1 {
			return fmt.Errorf("full page/line capture repeated native report Build: %d", builds.Load())
		}
		lineRead := false
		for _, requests := range d.reads {
			for _, request := range requests {
				if request.Kind == SurfaceFeedback && strings.HasSuffix(request.LogicalPath, "/line-threads") {
					lineRead = true
				}
			}
		}
		if !lineRead {
			return fmt.Errorf("one-report capture lost actual line-reading dependencies")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPreparedReviewRejectsProvisionalCurrencyEvenWhenNativeLabelsItOutdated(t *testing.T) {
	f := savedHistoryFixture(t)
	err := ReadSelectedSnapshot(context.Background(), f.selection, func(ctx context.Context, s SelectedSnapshot) error {
		doc := mustReviewDocument(t, s.SagaRoot)
		var builds atomic.Int64
		ctx = eligibilityControl(ctx, "current-provisional", &builds)
		d, err := CaptureSelectedReviewPages(ctx, s, ReviewPageSources{Document: doc, Landing: reviewLandingForTest(s, map[string]reviewstate.State{"pr-7": {State: reviewstate.StateOpen, Source: reviewstate.StateDetected}})})
		if err == nil || d != nil || builds.Load() != 1 || !strings.Contains(err.Error(), "not eligible") {
			return fmt.Errorf("native provisional currency became immutable success or repeated Build: %d %v", builds.Load(), err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPreparedReviewOffsetCaptureRequiresOwnedSourcePatch(t *testing.T) {
	reference := coderef.Reference{Commit: strings.Repeat("a", 40), Path: "queue.go", Start: 1, End: 1}
	native := newReviewDiffs("", nil, reviewstate.Range{})
	native.rootResolved = true
	native.fileDiff = func(context.Context, string, string, string, ...string) (string, error) {
		return "", fmt.Errorf("source unavailable")
	}
	receipt, err := native.readReference(context.Background(), reference)
	if err == nil || !receipt.Unreadable {
		t.Fatal("missing native source patch became a raw success")
	}
	raw := reviewItemRaw{Reads: []reviewDiffRead{receipt}}
	if _, err := raw.offsets(context.Background()); err == nil {
		t.Fatal("failed raw receipt became an immutable finite success")
	}
	native.patches[reference.Path] = ""
	receipt, err = native.readReference(context.Background(), reference)
	if err != nil {
		t.Fatal(err)
	}
	raw.Reads = []reviewDiffRead{receipt.bounded()}
	if offsets, err := raw.offsets(context.Background()); err != nil || !reflect.DeepEqual(offsets, []int{0}) {
		t.Fatalf("owned empty source patch should remain ordinary: %v %v", offsets, err)
	}
}

func TestPreparedReviewUnconsumedLandingProvenanceKeepsKeyAndBytes(t *testing.T) {
	f := newServerReviewFixture(t)
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "main"))
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: f.head, SourceRevision: f.head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, ReviewRanges: []SelectedRange{{ID: "pr-7", Base: base, Head: f.head, Exact: true}}}
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		doc := mustReviewDocument(t, s.SagaRoot)
		// Counterfactual receipt sensitivity check only: both native provenance
		// enums are valid, but neither is presented as a new observed landing fact.
		var before []fragmentcache.InputKey
		var bodies [][]byte
		for i, source := range []string{reviewstate.StateDetected, reviewstate.StateUnknown} {
			states := map[string]reviewstate.State{"pr-7": {State: reviewstate.StateOpen, Source: source}}
			d, err := CaptureSelectedReviewPages(ctx, s, ReviewPageSources{Document: doc, Landing: reviewLandingForTest(s, states)})
			if err != nil {
				return err
			}
			p := d.PageProducer(PageShellData{SagaID: "app", SagaTitle: "App", ShellVersion: "captured-shell"})
			for j, a := range []ReviewPageArgs{{}, {DetailsAll: true}, {Review: "pr-7"}} {
				request := PageShellRequest(ReviewPageRequest(a), RepresentationCore, PageStaticReadOnly)
				spec, err := p.DescribeSurface(ctx, s.View, request)
				if err != nil {
					return err
				}
				ready, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
				if err != nil {
					return err
				}
				if i == 0 {
					before = append(before, spec.InputFingerprint)
					bodies = append(bodies, ready.Body)
				} else if before[j] != spec.InputFingerprint || !bytes.Equal(bodies[j], ready.Body) {
					return fmt.Errorf("unconsumed landing provenance invalidated %s", request.LogicalPath)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPreparedReviewLandingReceiptNativeCombinations(t *testing.T) {
	cases := []struct {
		name, state, source, landed string
		recorded, valid             bool
	}{
		{"unknown-open", reviewstate.StateOpen, reviewstate.StateUnknown, "", false, true},
		{"detected-open", reviewstate.StateOpen, reviewstate.StateDetected, "", false, true},
		{"detected-merged", reviewstate.StateMerged, reviewstate.StateDetected, "main", false, true},
		{"recorded-merged", reviewstate.StateMerged, reviewstate.StateRecorded, "", true, true},
		{"unrecorded-cannot-be-recorded", reviewstate.StateMerged, reviewstate.StateRecorded, "", false, false},
		{"unknown-cannot-be-merged", reviewstate.StateMerged, reviewstate.StateUnknown, "", false, false},
		{"unknown-has-no-ref", reviewstate.StateOpen, reviewstate.StateUnknown, "main", false, false},
		{"detected-open-has-no-ref", reviewstate.StateOpen, reviewstate.StateDetected, "main", false, false},
		{"detected-merged-needs-ref", reviewstate.StateMerged, reviewstate.StateDetected, "", false, false},
		{"recorded-has-no-detected-ref", reviewstate.StateMerged, reviewstate.StateRecorded, "main", true, false},
		{"recorded-wins-over-detection", reviewstate.StateMerged, reviewstate.StateDetected, "main", true, false},
		{"recorded-wins-over-unknown", reviewstate.StateOpen, reviewstate.StateUnknown, "", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := SelectedSnapshot{}
			s.View.SagaGitSource.Commit = strings.Repeat("a", 40)
			s.View.SourceCommit = strings.Repeat("b", 40)
			s.View.ReviewRanges = []CapturedRange{{ID: "pr-7", Base: strings.Repeat("c", 40), Head: s.View.SourceCommit}}
			review := &saga.Review{ReviewManifest: saga.ReviewManifest{ID: "pr-7"}}
			if tc.recorded {
				review.Merged = &saga.ReviewMerge{Base: s.View.ReviewRanges[0].Base, Head: s.View.SourceCommit, Landed: s.View.SourceCommit}
			}
			before := review.Merged
			doc := &saga.Saga{Reviews: []*saga.Review{review}}
			receipt := reviewLandingForTest(s, map[string]reviewstate.State{"pr-7": {State: tc.state, Source: tc.source, LandedIn: tc.landed}})
			err := receipt.validate(s, doc)
			if (err == nil) != tc.valid {
				t.Fatalf("native state combination accepted=%v, want %v: %v", err == nil, tc.valid, err)
			}
			if review.Merged != before {
				t.Fatal("receipt validation replaced the authored merge fact")
			}
		})
	}
}

func TestPreparedReviewDeclaredFeedbackReadsPrepareThroughNativeOwner(t *testing.T) {
	f := savedHistoryFixture(t)
	original := mustReviewDocument(t, f.root)
	state := reviewstate.NewLandings(f.repo).Detect(context.Background(), original.FindReview("pr-7"))
	err := ReadSelectedSnapshot(context.Background(), f.selection, func(ctx context.Context, s SelectedSnapshot) error {
		doc := mustReviewDocument(t, s.SagaRoot)
		d, err := CaptureSelectedReviewPages(ctx, s, ReviewPageSources{Document: doc, Landing: reviewLandingForTest(s, map[string]reviewstate.State{"pr-7": state})})
		if err != nil {
			return err
		}
		content, err := d.Content(ReviewPageRequest(ReviewPageArgs{Review: "pr-7"}))
		if err != nil {
			return err
		}
		reads, err := content.discoverPageReads(ctx, nil)
		if err != nil {
			return err
		}
		_, authors, err := captureSavedReviewReport(ctx, s, doc, doc.FindReview("pr-7"))
		if err != nil {
			return err
		}
		native := nativeReadingReview(t, &app{root: f.root, sourceDir: f.repo, rng: gitdiff.Range{Against: f.base, Head: f.head}}, original, "pr-7", authors)
		for _, marker := range []string{"data-open-history", "data-history-target", "/api/history"} {
			if strings.Contains(native, marker) {
				return fmt.Errorf("native review acquired a history control requiring an owning read: %s", marker)
			}
		}
		visual := false
		for _, request := range reads {
			if request.Kind == SurfaceHistory && strings.Contains(request.CanonicalArgs.(HistoryArgs).Target, ":review:") {
				return fmt.Errorf("review declared a nonemitted slide/Item history read")
			}
			visual = visual || request.Kind == SurfaceAsset && strings.Contains(request.LogicalPath, "/visual/")
		}
		if !visual {
			return fmt.Errorf("native review visual dependency was lost")
		}
		feedback := NewSelectedFeedbackSurfaceProducer(s, doc)
		declared := map[string]bool{}
		target, path, specific := false, false, false
		for _, request := range reads {
			if request.Kind != SurfaceFeedback {
				continue
			}
			canonical, err := request.canonical()
			if err != nil {
				return err
			}
			key := string(canonical)
			if declared[key] {
				return fmt.Errorf("duplicate declared native feedback read")
			}
			declared[key] = true
			spec, err := feedback.DescribeSurface(ctx, s.View, request)
			if err != nil {
				return fmt.Errorf("owning feedback producer rejected declared %s: %w", request.LogicalPath, err)
			}
			ready, err := (SurfacePreparer{Producer: feedback}).PrepareSurface(ctx, spec)
			if err != nil {
				return err
			}
			if ready.Completion != SurfaceCompleted || ready.Status != 200 || !slicesContainHeader(ready.Headers, fragmentcache.HeaderCacheControl, "no-store") {
				return fmt.Errorf("declared feedback read did not prepare its native metadata")
			}
			assertSavedReadonly(t, string(ready.Body))
			_, part, err := feedbackRoute(request.LogicalPath)
			if err != nil {
				return err
			}
			if part == "line-threads" {
				args := request.CanonicalArgs.(FeedbackArgs)
				rng := s.View.ReviewRanges[0]
				if args.Base != rng.Base || args.Head != rng.Head || args.Head == s.View.SourceCommit {
					return fmt.Errorf("declared line read lost its independent exact review range")
				}
				target = target || args.Target != ""
				path = path || args.Path != ""
				specific = specific || args.Side != "" && args.Line > 0 && args.End >= args.Line && args.Thread != ""
			}
		}
		if !target || !path || !specific {
			return fmt.Errorf("settled native target/path/side/thread variants were dropped")
		}
		return feedback.EnumerateReadSurfaces(ctx, s.View, func(entry CatalogSurface) error {
			_, part, err := feedbackRoute(entry.Request.LogicalPath)
			if err != nil {
				return err
			}
			if part != "line-threads" {
				return nil
			}
			key, err := entry.Request.canonical()
			if err != nil {
				return err
			}
			if !declared[string(key)] {
				return fmt.Errorf("native settled line-thread catalog read is not declared by the review page")
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

func mixedReviewSpan(i int) int {
	if i%3 == 0 {
		return 1500
	}
	return 1
}

type reviewDiffCounts struct{ raw, boundaries, views, pages, templates atomic.Int64 }

func (c *reviewDiffCounts) observe(stage string) {
	switch stage {
	case reviewDiffRawRead:
		c.raw.Add(1)
	case reviewDiffBoundary:
		c.boundaries.Add(1)
	case reviewDiffProjection:
		c.views.Add(1)
	case reviewDiffPageProjection:
		c.pages.Add(1)
	case reviewDiffTemplateProjection:
		c.templates.Add(1)
	}
}
func (c *reviewDiffCounts) noProjection() bool {
	return c.views.Load() == 0 && c.pages.Load() == 0 && c.templates.Load() == 0
}
func TestPreparedReviewRecaptureHitDoesNotProjectDiffViewsForBoundaries(t *testing.T) {
	f, selection, state := reviewItemFixture(t, 2000, 30, mixedReviewSpan)
	cacheRoot := t.TempDir()
	var keys []fragmentcache.InputKey
	var bodies []PrepareResult
	for pass := 0; pass < 2; pass++ {
		err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
			if s.View.Owner.SagaRoot != f.root {
				return fmt.Errorf("temporary capture replaced the original normal-store owner")
			}
			counts := &reviewDiffCounts{}
			ctx = context.WithValue(ctx, reviewDiffTraceKey{}, counts.observe)
			doc := mustReviewDocument(t, s.SagaRoot)
			d, err := CaptureSelectedReviewPages(ctx, s, ReviewPageSources{Document: doc, Landing: reviewLandingForTest(s, map[string]reviewstate.State{"pr-7": state})})
			if err != nil {
				return err
			}
			if counts.raw.Load() != 30 || counts.boundaries.Load() != 3 || !counts.noProjection() {
				return fmt.Errorf("capture raw=%d boundaries=%d views=%d pages=%d templates=%d", counts.raw.Load(), counts.boundaries.Load(), counts.views.Load(), counts.pages.Load(), counts.templates.Load())
			}
			store, err := fragmentcache.Open(cacheRoot, s.View.Owner)
			if err != nil {
				return err
			}
			contextKey, err := s.View.Snapshot.Key()
			if err != nil {
				return err
			}
			index := 0
			err = d.EnumerateReadSurfaces(ctx, s.View, func(entry CatalogSurface) error {
				args := entry.Request.CanonicalArgs.(ReviewPageArgs)
				if args.Part != "item-diffs" {
					return nil
				}
				spec, err := d.DescribeSurface(ctx, s.View, entry.Request)
				if err != nil {
					return err
				}
				if pass == 1 && !counts.noProjection() {
					return fmt.Errorf("recapture/description projected views before lookup")
				}
				calls := 0
				var producer SurfaceProducer = d
				if pass == 1 {
					producer = failSavedRender{SurfaceProducer: d, calls: &calls}
				}
				preparer := SurfacePreparer{Producer: producer, Store: store, ValidateContext: s.ValidateSourceInputs}
				ready, err := preparer.PrepareSurface(ctx, spec)
				if err != nil {
					return err
				}
				if pass == 0 {
					keys = append(keys, spec.InputFingerprint)
					bodies = append(bodies, ready)
					if _, err = preparer.EnsurePersist(ctx, contextKey, ready); err != nil {
						return err
					}
				} else {
					if calls != 0 || !counts.noProjection() || keys[index] != spec.InputFingerprint || !bytes.Equal(bodies[index].Body, ready.Body) || !reflect.DeepEqual(bodies[index].Headers, ready.Headers) || !reflect.DeepEqual(bodies[index].Dependencies, ready.Dependencies) {
						return fmt.Errorf("normal-store hit projected or changed native continuations/bytes/metadata")
					}
				}
				if !bytes.Contains(ready.Body, []byte("⋯")) || !bytes.Contains(ready.Body, []byte("more lines of this diff")) {
					return fmt.Errorf("native clipping marker or omitted-line count was lost")
				}
				index++
				return nil
			})
			if err != nil {
				return err
			}
			if index != 3 || counts.raw.Load() != 30 || counts.boundaries.Load() != 3 {
				return fmt.Errorf("normal lookup repeated raw parsing/boundary discovery")
			}
			if pass == 0 && (counts.views.Load() != 30 || counts.pages.Load() != 3 || counts.templates.Load() != 3) {
				return fmt.Errorf("cold projection counters views=%d pages=%d templates=%d", counts.views.Load(), counts.pages.Load(), counts.templates.Load())
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
