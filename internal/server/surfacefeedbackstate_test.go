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

func TestSavedReviewLandingFactsAndConsumedDTOsSurviveSelectedPlacement(t *testing.T) {
	f := newServerReviewFixture(t)
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "main"))
	openStates := nativeSavedReviewStates(t, f.root, f.repo)
	if openStates[0].State != (reviewstate.State{State: reviewstate.StateOpen, Source: reviewstate.StateDetected}) {
		t.Fatalf("native open fixture: %+v", openStates)
	}
	serverGit(t, f.repo, "checkout", "main")
	serverGit(t, f.repo, "merge", "--no-ff", "feature/pg", "-m", "Merge pull request #7 from acme/feature/pg")
	landed := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	detectedStates := nativeSavedReviewStates(t, f.root, f.repo)
	if detectedStates[0].State != (reviewstate.State{State: reviewstate.StateMerged, Source: reviewstate.StateDetected, LandedIn: "main"}) {
		t.Fatalf("native detected merge fixture: %+v", detectedStates)
	}
	document := mustSelectedDocument(t, f.root)
	review := document.FindReview("pr-7")
	review.Merged = &saga.ReviewMerge{Base: base, Head: f.head, Landed: landed, MergedAt: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)}
	writeServerJSON(t, filepath.Join(review.Directory, saga.ReviewManifestName), review.ReviewManifest)
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Explicit recorded merge")
	recorded := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	recordedStates := nativeSavedReviewStates(t, f.root, f.repo)
	if recordedStates[0].State != (reviewstate.State{State: reviewstate.StateMerged, Source: reviewstate.StateRecorded}) {
		t.Fatalf("native recorded merge fixture: %+v", recordedStates)
	}
	// Reuse the feature and rewrite main's ref AFTER native facts were captured.
	// Native detection today is now open again, unlike the captured landed fact.
	serverGit(t, f.repo, "checkout", "feature/pg")
	writeServerFile(t, filepath.Join(f.repo, "future.txt"), "Future branch reuse\n")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Future feature reuse")
	serverGit(t, f.repo, "update-ref", "refs/heads/main", base)
	if now := nativeSavedReviewStates(t, f.root, f.repo); now[0].State.State != reviewstate.StateOpen {
		t.Fatalf("future native fixture did not change: %+v", now)
	}

	for _, tc := range []struct {
		name, sagaHead string
		states         []CapturedReviewState
		want           reviewstate.State
	}{
		{"detected-open", f.head, openStates, openStates[0].State},
		{"detected-merge", landed, detectedStates, detectedStates[0].State},
		// Authored recorded merge wins even over supplied earlier detected-open.
		{"recorded-merge", recorded, openStates, recordedStates[0].State},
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
					feedback := NewSelectedFeedbackSurfaceProducer(s, doc, tc.states...)
					native, _, err := captureSavedReviewReport(ctx, s, doc, review, tc.states...)
					if err != nil {
						return err
					}
					if (reviewstate.State{State: native.State, Source: native.StateSource, LandedIn: native.LandedIn}) != tc.want {
						return fmt.Errorf("captured native landing facts were relabelled: %+v", native)
					}
					if review.Merged == nil {
						absent := NewSelectedFeedbackSurfaceProducer(s, doc)
						if _, err := absent.DescribeSurface(ctx, s.View, ReviewFeedbackSurfaceRequest("pr-7", review.Deck.Slides[0].Target)); err == nil {
							return fmt.Errorf("uncaptured native landing state was synthesized")
						}
					}
					history := NewSelectedHistorySurfaceProducer(s, doc, serverTemplate(t), NewSelectedCoverageSurfaceProducer(s, doc, serverTemplate(t)), tc.states...)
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
						if request.LogicalPath == "/api/change" {
							owned := spec.OwnedInputs.(HistorySurfaceInputs)
							if len(owned.Reviews) != 1 || owned.Reviews[0].State != tc.want.State || owned.Reviews[0].StateSource != tc.want.Source || owned.Reviews[0].LandedIn != tc.want.LandedIn {
								return fmt.Errorf("Change dropped captured landing metadata: %+v", owned.Reviews)
							}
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
