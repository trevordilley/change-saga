package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestSavedReviewConsumedDTOsSurviveSelectedPlacement(t *testing.T) {
	f := newServerReviewFixture(t)
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "main"))
	openState := reviewstate.NewLandings(f.repo).Detect(context.Background(), mustSelectedDocument(t, f.root).FindReview("pr-7"))
	if openState != (reviewstate.State{State: reviewstate.StateOpen, Source: reviewstate.StateDetected}) {
		t.Fatalf("native open fixture: %+v", openState)
	}
	serverGit(t, f.repo, "checkout", "main")
	serverGit(t, f.repo, "merge", "--no-ff", "feature/pg", "-m", "Merge pull request #7 from acme/feature/pg")
	landed := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	detectedState := reviewstate.NewLandings(f.repo).Detect(context.Background(), mustSelectedDocument(t, f.root).FindReview("pr-7"))
	if detectedState != (reviewstate.State{State: reviewstate.StateMerged, Source: reviewstate.StateDetected, LandedIn: "main"}) {
		t.Fatalf("native detected merge fixture: %+v", detectedState)
	}
	document := mustSelectedDocument(t, f.root)
	review := document.FindReview("pr-7")
	review.Merged = &saga.ReviewMerge{Base: base, Head: f.head, Landed: landed, MergedAt: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)}
	writeServerJSON(t, filepath.Join(review.Directory, saga.ReviewManifestName), review.ReviewManifest)
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Explicit recorded merge")
	recorded := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	recordedState := reviewstate.NewLandings(f.repo).Detect(context.Background(), mustSelectedDocument(t, f.root).FindReview("pr-7"))
	if recordedState != (reviewstate.State{State: reviewstate.StateMerged, Source: reviewstate.StateRecorded}) {
		t.Fatalf("native recorded merge fixture: %+v", recordedState)
	}
	// Reuse the feature and rewrite main's ref AFTER native facts were captured.
	// Native detection today is now open again, unlike the captured landed fact.
	serverGit(t, f.repo, "checkout", "feature/pg")
	writeServerFile(t, filepath.Join(f.repo, "future.txt"), "Future branch reuse\n")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Future feature reuse")
	serverGit(t, f.repo, "update-ref", "refs/heads/main", base)
	if now := reviewstate.NewLandings(f.repo).Detect(context.Background(), mustSelectedDocument(t, f.root).FindReview("pr-7")); now.State != reviewstate.StateOpen {
		t.Fatalf("future native fixture did not change: %+v", now)
	}

	for _, tc := range []struct{ name, sagaHead string }{
		{"detected-open", f.head},
		{"detected-merge", landed},
		{"recorded-merge", recorded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: tc.sagaHead, SourceRevision: f.head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, Comparison: &SelectedRange{Base: base, Head: f.head, Exact: true}, ReviewRanges: []SelectedRange{{ID: "pr-7", Base: base, Head: f.head, Exact: true}}}
			var firstKeys []fragmentcache.InputKey
			var firstResults []PrepareResult
			var firstInputs [][]byte
			var roots []string
			for capture := 0; capture < 2; capture++ {
				if err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
					roots = append(roots, s.SagaRoot)
					doc := mustSelectedDocument(t, s.SagaRoot)
					review := doc.FindReview("pr-7")
					// These fields are native locators, not authored facts consumed by this
					// family. Keep basename for native SlideDigest's source read, but make
					// every locator visibly belong to this distinct temporary placement.
					review.Path = filepath.Join(s.SagaRoot, "borrowed-review")
					for _, slide := range review.Deck.Slides {
						slide.Path = filepath.Join(s.SagaRoot, "borrowed-slide", filepath.Base(slide.Path))
						for _, item := range slide.Items {
							item.Path = filepath.Join(s.SagaRoot, "borrowed-item")
						}
					}
					feedback := NewSelectedFeedbackSurfaceProducer(s, doc)
					native, _, err := captureSavedReviewReport(ctx, s, doc, review)
					if err != nil {
						return err
					}
					if native.State != "" || native.StateSource != "" || native.LandedIn != "" {
						return fmt.Errorf("unconsumed landing state entered captured native report")
					}
					history := NewSelectedHistorySurfaceProducer(s, doc, serverTemplate(t), NewSelectedCoverageSurfaceProducer(s, doc, serverTemplate(t)))
					requests := []SurfaceRequest{LayersSurfaceRequest(), ChangeSurfaceRequest(), ReviewAnnotationsSurfaceRequest("pr-7"), ReviewFeedbackSurfaceRequest("pr-7", review.Deck.Slides[0].Target), ReviewLineThreadsSurfaceRequest("pr-7", FeedbackArgs{Target: review.Deck.Slides[0].Items[0].Target, Base: base, Head: f.head})}
					for index, request := range requests {
						var producer SurfaceProducer = feedback
						if request.Kind == SurfaceHistory {
							producer = history
						}
						preparer := SurfacePreparer{Producer: producer}
						spec, err := preparer.DescribeSurface(ctx, s.View, request)
						if err != nil {
							return err
						}
						raw, err := json.Marshal(spec.OwnedInputs)
						if err != nil {
							return err
						}
						for _, root := range []string{s.SagaRoot, s.SourceRoot} {
							encoded, _ := json.Marshal(root)
							if bytes.Contains(raw, encoded[1:len(encoded)-1]) {
								return fmt.Errorf("borrowed root escaped fixed owned DTOs: %s", raw)
							}
						}
						if bytes.Contains(raw, []byte("borrowed-review")) || bytes.Contains(raw, []byte("borrowed-slide")) || bytes.Contains(raw, []byte("borrowed-item")) {
							return fmt.Errorf("native locator escaped owned DTO")
						}
						ready, err := preparer.PrepareSurface(ctx, spec)
						if err != nil {
							return err
						}
						if capture == 0 {
							firstKeys = append(firstKeys, spec.InputFingerprint)
							firstResults = append(firstResults, ready)
							firstInputs = append(firstInputs, raw)
						} else {
							previous := firstResults[index]
							if spec.InputFingerprint != firstKeys[index] || !bytes.Equal(raw, firstInputs[index]) || !bytes.Equal(ready.Body, previous.Body) || ready.MediaType != previous.MediaType || ready.Status != previous.Status || !reflect.DeepEqual(ready.Headers, previous.Headers) {
								return fmt.Errorf("different selected placement changed keys/HTML/metadata for %s", request.LogicalPath)
							}
						}
					}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			}
			if len(roots) != 2 || roots[0] == roots[1] {
				t.Fatal("fixture did not use distinct selected placements")
			}
		})
	}
}

// Native landing detection really differs here, while the exact source range,
// authored review, decisions and discussion remain the same selected facts.
func TestSavedReviewIgnoresUnconsumedLandingMetadata(t *testing.T) {
	f := savedHistoryFixture(t)
	ctx := context.Background()
	review := mustSelectedDocument(t, f.root).FindReview("pr-7")
	open := reviewstate.NewLandings(f.repo).Detect(ctx, review)
	if open != (reviewstate.State{State: reviewstate.StateOpen, Source: reviewstate.StateDetected}) {
		t.Fatalf("native open fixture: %+v", open)
	}
	serverGit(t, f.repo, "checkout", "main")
	serverGit(t, f.repo, "merge", "--no-ff", "feature/pg", "-m", "Merge pull request #7 from acme/feature/pg")
	landed := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	merged := reviewstate.NewLandings(f.repo).Detect(ctx, review)
	if merged != (reviewstate.State{State: reviewstate.StateMerged, Source: reviewstate.StateDetected, LandedIn: "main"}) {
		t.Fatalf("native merged fixture: %+v", merged)
	}
	selection := f.selection
	selection.SourceRevision = f.reviewHead
	selection.Comparison.Head = f.reviewHead
	if err := ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, s SelectedSnapshot) error {
		doc := mustSelectedDocument(t, s.SagaRoot)
		review := doc.FindReview("pr-7")
		target := review.Deck.Slides[0].Target
		producer := NewSelectedFeedbackSurfaceProducer(s, doc)
		request := ReviewFeedbackSurfaceRequest(review.ID, target)
		spec, err := producer.DescribeSurface(ctx, s.View, request)
		if err != nil {
			return err
		}
		ready, err := (SurfacePreparer{Producer: producer}).PrepareSurface(ctx, spec)
		if err != nil {
			return err
		}
		raw, authors, err := captureSavedReviewReport(ctx, s, doc, review)
		if err != nil {
			return err
		}
		resolver, _, closeSource, err := (PinnedCodeSurfaceProducer{SourceRoot: s.SourceRoot}).codeContext(ctx, s.View)
		if err != nil {
			return err
		}
		defer closeSource()
		history := NewSelectedHistorySurfaceProducer(s, doc, serverTemplate(t), NewSelectedCoverageSurfaceProducer(s, doc, serverTemplate(t)))
		changeSpec, err := history.DescribeSurface(ctx, s.View, ChangeSurfaceRequest())
		if err != nil {
			return err
		}
		changeReady, err := (SurfacePreparer{Producer: history}).PrepareSurface(ctx, changeSpec)
		if err != nil {
			return err
		}
		if len(changeSpec.OwnedInputs.(HistorySurfaceInputs).Reviews) != 1 {
			return fmt.Errorf("fixture change omitted matching native review")
		}
		for _, state := range []reviewstate.State{open, merged} {
			native := reviewstate.Build(ctx, review, reviewstate.Options{Checkout: s.SourceRoot, SagaRoot: s.SagaRoot, Resolver: resolver, Repository: doc.Manifest.Source.Repository, SkipCoverage: true, CapturedRange: raw.Range, CapturedState: &state, Authors: authors})
			if native.State != state.State || native.StateSource != state.Source || native.LandedIn != state.LandedIn {
				return fmt.Errorf("native metadata fixture was not preserved")
			}
			input := spec.OwnedInputs.(FeedbackSurfaceInputs)
			input.Feedback.Report = captureFeedbackReport(native)
			projected, err := NewSurfaceSpec(request, input, narrativeRenderer(), nil)
			if err != nil {
				return err
			}
			actual, err := renderReviewFeedback(reviewFeedbackInputs{Review: *review, Target: target, Report: native, Authors: authors}, true)
			if err != nil {
				return err
			}
			var body bytes.Buffer
			if err := json.NewEncoder(&body).Encode(actual.readingResponse()); err != nil {
				return err
			}
			if projected.InputFingerprint != spec.InputFingerprint || !bytes.Equal(body.Bytes(), ready.Body) {
				return fmt.Errorf("unconsumed native landing changed readonly feedback key/output")
			}
			changeInput := changeSpec.OwnedInputs.(HistorySurfaceInputs)
			changeInput.Reviews = []savedReviewReportInputs{captureFeedbackReport(native)}
			projectedChange, err := NewSurfaceSpec(ChangeSurfaceRequest(), changeInput, narrativeRenderer(), nil)
			if err != nil {
				return err
			}
			view := nativeChangeView(changeInput.Layers)
			view.Reviews = append(view.Reviews, reviewSummaryView{Report: native, Href: reviewHref(native.ID), Matches: true})
			body.Reset()
			if err := history.Template.ExecuteTemplate(&body, "change-view", view); err != nil {
				return err
			}
			if projectedChange.InputFingerprint != changeSpec.InputFingerprint || !bytes.Equal(body.Bytes(), changeReady.Body) {
				return fmt.Errorf("unconsumed native landing changed Change key/output")
			}
			encoded, _ := json.Marshal(input.Feedback.Report)
			for _, field := range []string{`"State"`, `"StateSource"`, `"LandedIn"`} {
				if bytes.Contains(encoded, []byte(field)) {
					return fmt.Errorf("unconsumed landing field %s entered owned inputs", field)
				}
			}
		}
		// Authored merges remain consumed facts: the native readonly responses
		// expose Frozen, and the menu exposes the exact saved landed object.
		for _, req := range []SurfaceRequest{request, ReviewAnnotationsSurfaceRequest(review.ID), ReviewLineThreadsSurfaceRequest(review.ID, FeedbackArgs{Target: review.Deck.Slides[0].Items[0].Target, Base: f.base, Head: f.reviewHead})} {
			before, err := producer.DescribeSurface(ctx, s.View, req)
			if err != nil {
				return err
			}
			beforeReady, err := (SurfacePreparer{Producer: producer}).PrepareSurface(ctx, before)
			if err != nil {
				return err
			}
			review.Merged = &saga.ReviewMerge{Base: f.base, Head: f.reviewHead, Landed: landed, MergedAt: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)}
			after, err := producer.DescribeSurface(ctx, s.View, req)
			if err != nil {
				return err
			}
			afterReady, err := (SurfacePreparer{Producer: producer}).PrepareSurface(ctx, after)
			if err != nil {
				return err
			}
			if before.InputFingerprint == after.InputFingerprint || bytes.Equal(beforeReady.Body, afterReady.Body) {
				return fmt.Errorf("authored merge/Frozen did not change %s key/output", req.LogicalPath)
			}
			review.Merged = nil
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSavedReviewDecisionCurrencyChangesOwnedKeyAndOutput(t *testing.T) {
	f := savedHistoryFixture(t)
	request := ReviewFeedbackSurfaceRequest("pr-7", saga.ReviewSlideTarget("app", "pr-7", "queue"))
	capture := func(selection SnapshotSelection) (SurfaceSpec, PrepareResult, error) {
		var spec SurfaceSpec
		var ready PrepareResult
		err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
			producer := NewSelectedFeedbackSurfaceProducer(s, mustSelectedDocument(t, s.SagaRoot))
			var err error
			spec, err = producer.DescribeSurface(ctx, s.View, request)
			if err != nil {
				return err
			}
			ready, err = (SurfacePreparer{Producer: producer}).PrepareSurface(ctx, spec)
			return err
		})
		return spec, ready, err
	}
	before, beforeReady, err := capture(f.selection)
	if err != nil {
		t.Fatal(err)
	}
	document := mustSelectedDocument(t, f.root)
	slide := document.FindReview("pr-7").Deck.Slides[0]
	writeServerFile(t, filepath.Join(slide.Directory, slide.Entrypoint), `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><title>Changed after the decision</title><rect id="node" width="5" height="5"/></svg>`)
	selection := f.selection
	selection.SagaRevision = commitServerDocumentation(t, f.root)
	after, afterReady, err := capture(selection)
	if err != nil {
		t.Fatal(err)
	}
	beforeCurrency := before.OwnedInputs.(FeedbackSurfaceInputs).Feedback.Report.Slides[0].Decisions[0].Currency
	afterCurrency := after.OwnedInputs.(FeedbackSurfaceInputs).Feedback.Report.Slides[0].Decisions[0].Currency
	if beforeCurrency != reviewstate.Current || afterCurrency != reviewstate.OutOfDate {
		t.Fatalf("native currency after committed slide edit: %s -> %s", beforeCurrency, afterCurrency)
	}
	if before.InputFingerprint == after.InputFingerprint || bytes.Equal(beforeReady.Body, afterReady.Body) || !bytes.Contains(beforeReady.Body, []byte(`"currency":"current"`)) || !bytes.Contains(afterReady.Body, []byte(`"currency":"out_of_date"`)) {
		t.Fatal("actual native decision currency did not change key/output")
	}
}
