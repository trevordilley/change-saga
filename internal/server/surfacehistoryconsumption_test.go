package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/changeview"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/reviewstore"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestHistoryDoesNotConsumeUnrelatedInventoryWithoutWhiteboardItems(t *testing.T) {
	root, _ := directoryStructuredInventoryFixture(t)
	valid := commitServerDocumentation(t, root)
	target := "urn:change-saga:test:story:sit"
	var original SurfaceSpec
	var expected PrepareResult
	capture := func(head string) (SurfaceSpec, PrepareResult, error) {
		var spec SurfaceSpec
		var ready PrepareResult
		selection := SnapshotSelection{SagaRoot: root, SagaRevision: head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/a.git"}}
		err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
			p := NewSelectedHistorySurfaceProducer(s, mustSelectedDocument(t, s.SagaRoot), serverTemplate(t), nil)
			var err error
			spec, err = p.DescribeSurface(ctx, s.View, HistorySurfaceRequest(target))
			if err != nil {
				return err
			}
			if len(spec.OwnedInputs.(HistorySurfaceInputs).Visuals) != 0 {
				return fmt.Errorf("history keyed inventory that native status did not consume")
			}
			ready, err = (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
			return err
		})
		return spec, ready, err
	}
	var err error
	original, expected, err = capture(valid)
	if err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"visual-mismatch", "malformed-metadata"} {
		if stage == "visual-mismatch" {
			editHistoryCheckDiagram(t, root, "Unrelated visual changed")
		} else {
			writeServerFile(t, filepath.Join(root, requirements.TechnicalPath("component", "unrelated"), "current.json"), "not-json")
		}
		head := commitServerDocumentation(t, root)
		// This is an actually unread native input, rather than an omitted failure.
		if _, err := changeview.NodeHistory(context.Background(), root, target); err != nil {
			t.Fatalf("native no-whiteboard history failed at %s: %v", stage, err)
		}
		current, ready, err := capture(head)
		if err != nil {
			t.Fatal(err)
		}
		if current.InputFingerprint != original.InputFingerprint || !bytes.Equal(ready.Body, expected.Body) || ready.Status != expected.Status || ready.MediaType != expected.MediaType || !reflect.DeepEqual(ready.Headers, expected.Headers) {
			t.Fatalf("unread inventory changed native history at %s", stage)
		}
		selection := SnapshotSelection{SagaRoot: root, SagaRevision: head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/a.git"}}
		err = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
			p := NewSelectedHistorySurfaceProducer(s, mustSelectedDocument(t, s.SagaRoot), serverTemplate(t), nil)
			var checks int
			err := p.EnumerateReadSurfaces(ctx, s.View, func(row CatalogSurface) error {
				if row.Request.Kind == SurfaceAsset {
					checks++
				}
				return nil
			})
			if stage == "malformed-metadata" {
				if err == nil {
					return fmt.Errorf("explicit inventory enumeration hid malformed metadata")
				}
				return nil
			}
			if err != nil {
				return err
			}
			if checks == 0 {
				return fmt.Errorf("explicit inventory enumeration discarded its own checks")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestHistoryCanonicalCheckDeduplicationAndConflictingExpectations(t *testing.T) {
	root, _, head := historyChecksFixture(t)
	if err := ReadSelectedSnapshot(context.Background(), historyChecksSelection(root, head, head), func(ctx context.Context, s SelectedSnapshot) error {
		document := mustSelectedDocument(t, s.SagaRoot)
		p := NewSelectedHistorySurfaceProducer(s, document, serverTemplate(t), NewSelectedCoverageSurfaceProducer(s, document, serverTemplate(t)))
		spec, err := p.DescribeSurface(ctx, s.View, LayersSurfaceRequest())
		if err != nil {
			return err
		}
		input := spec.OwnedInputs.(HistorySurfaceInputs)
		if len(input.Visuals) < 2 {
			return fmt.Errorf("fixture did not consume repeated current/historical expectations")
		}
		ready, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
		if err != nil {
			return err
		}
		if len(ready.Dependencies) >= len(input.Visuals) {
			return fmt.Errorf("canonical checks were not deduplicated")
		}
		if err = historyCheckDependencies(spec, ready); err != nil {
			return err
		}
		rawBefore, _ := json.Marshal(input.Visuals)
		if _, err = p.DiscoverReadDependencies(ctx, spec, ready.Body); err != nil {
			return err
		}
		rawAfter, _ := json.Marshal(input.Visuals)
		if !bytes.Equal(rawBefore, rawAfter) {
			return fmt.Errorf("deduplication discarded or mutated distinct expected snapshot inputs")
		}
		var catalogSeen = map[string]bool{}
		if err = p.EnumerateReadSurfaces(ctx, s.View, func(row CatalogSurface) error {
			canonical, err := row.Request.canonical()
			if err != nil {
				return err
			}
			if catalogSeen[string(canonical)] {
				return fmt.Errorf("catalog repeated canonical request")
			}
			catalogSeen[string(canonical)] = true
			return nil
		}); err != nil {
			return err
		}
		// A legacy selector can name two snapshots; title is a real native render
		// input. The same selector must not overwrite a different expectation.
		first := input.Visuals[0]
		different := first
		different.Options.Title += " incompatible snapshot"
		requests, err := historyInventoryVisualRequests([]requirements.InventoryVisualInputs{first, first, different})
		if err == nil || !strings.Contains(err.Error(), "ambiguous native inventory visual selector") || len(requests) != 0 {
			return fmt.Errorf("conflicting expected snapshots silently collapsed: %v", err)
		}
		conflicted := input
		conflicted.Visuals = []requirements.InventoryVisualInputs{first, different}
		conflictingSpec, err := NewSurfaceSpec(spec.SurfaceRequest, conflicted, spec.Renderer, nil)
		if err != nil {
			return err
		}
		if _, err = p.DiscoverReadDependencies(ctx, conflictingSpec, nil); err == nil {
			return fmt.Errorf("conflicting hit dependency expectations accepted")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestReviewNativeMissingResolverPreservesDiagnosticsAndLineState(t *testing.T) {
	f := savedHistoryFixture(t)
	ctx := context.Background()
	missingRoot := t.TempDir()
	missing, err := coderesolve.New(ctx, missingRoot)
	if err == nil || missing != nil {
		if missing != nil {
			missing.Close()
		}
		t.Fatal("fixture must have a real unavailable native resolver")
	}
	document := mustSelectedDocument(t, f.root)
	review := document.FindReview("pr-7")
	// All Options.Resolver callers converge at Build. With an exact range a
	// typed nil would otherwise call currency/coverage methods on a nil pointer.
	options := reviewstate.Options{Checkout: missingRoot, SagaRoot: f.root, CapturedRange: &reviewstate.Range{BaseOID: f.base, HeadOID: f.reviewHead}}
	expected := reviewstate.Build(ctx, review, options)
	options.Resolver = missing
	actual := reviewstate.Build(ctx, review, options)
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("typed-nil resolver changed native diagnostics/currency: %+v vs %+v", actual, expected)
	}
	live := &app{root: f.root, sourceDir: missingRoot, mutationToken: "native-token"}
	request := httptest.NewRequest("GET", "/reviews/pr-7/feedback?target="+url.QueryEscape(review.Deck.Slides[0].Target), nil)
	request.SetPathValue("id", "pr-7")
	response := httptest.NewRecorder()
	live.reviewFeedbackSurface(response, request)
	if response.Code != 200 {
		t.Fatalf("native missing repository diagnostics became failure: %d %s", response.Code, response.Body)
	}
	var feedback reviewFeedback
	if err = json.Unmarshal(response.Body.Bytes(), &feedback); err != nil {
		t.Fatal(err)
	}
	options = reviewstate.Options{Checkout: missingRoot, SagaRoot: f.root, SkipCoverage: true}
	native := reviewstate.Build(ctx, review, options)
	if len(native.Diagnostics) == 0 || !reflect.DeepEqual(feedback.Report, native.Slides[0]) {
		t.Fatal("live missing-repository report changed native diagnostic/currency behavior")
	}
	for _, diagnostic := range native.Diagnostics {
		if !strings.Contains(feedback.Menu, template.HTMLEscapeString(diagnostic)) {
			t.Fatalf("native diagnostic omitted: %s", diagnostic)
		}
	}
	if !strings.Contains(feedback.Menu, `name="token" value="native-token"`) {
		t.Fatal("live defaults lost native controls")
	}
}

func TestSavedAnnotationsDoNotRequireSourceContext(t *testing.T) {
	f := newServerReviewFixture(t)
	anchor := &saga.ReviewAnchor{Type: "region", Coordinate: "normalized", Shapes: []saga.ReviewShape{{Type: "rect", X: .1, Y: .1, Width: .2, Height: .2}}}
	comment, err := reviewstore.Comment(f.root, reviewstore.Remark{Review: "pr-7", Target: "queue", Body: "Saved source-independent annotation.", Anchor: anchor, AnnotationAction: "create", Reviewer: saga.ReviewerIdentity{Kind: "human"}, Commit: f.head})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = reviewstore.Comment(f.root, reviewstore.Remark{Review: "pr-7", ReplyTo: comment.ID, Body: "Saved annotation reply.", Reviewer: saga.ReviewerIdentity{Kind: "human"}, Commit: f.head}); err != nil {
		t.Fatal(err)
	}
	head := commitServerDocumentation(t, f.root)
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}}
	var owned SurfaceSpec
	var expected PrepareResult
	if err = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		document := mustSelectedDocument(t, s.SagaRoot)
		with := NewSelectedFeedbackSurfaceProducer(s, document)
		request := ReviewAnnotationsSurfaceRequest("pr-7")
		original, err := with.DescribeSurface(ctx, s.View, request)
		if err != nil {
			return err
		}
		expected, err = (SurfacePreparer{Producer: with}).PrepareSurface(ctx, original)
		if err != nil {
			return err
		}
		without := s
		without.SourceRoot = filepath.Join(t.TempDir(), "absent-source")
		without.View.CodeResolver = nil
		without.View.OriginalSourceRepository = without.SourceRoot
		without.View.SourceCommit = ""
		without.View.AttributesIdentity = ""
		without.View.ReviewRanges = nil
		producer := NewSelectedFeedbackSurfaceProducer(without, document)
		owned, err = producer.DescribeSurface(ctx, without.View, request)
		if err != nil {
			return fmt.Errorf("annotations required unused source context: %w", err)
		}
		ready, err := (SurfacePreparer{Producer: producer}).PrepareSurface(ctx, owned)
		if err != nil {
			return err
		}
		if owned.InputFingerprint != original.InputFingerprint || !bytes.Equal(ready.Body, expected.Body) || ready.MediaType != expected.MediaType || ready.Status != expected.Status || !reflect.DeepEqual(ready.Headers, expected.Headers) {
			return fmt.Errorf("unused source context changed annotation key/body/metadata")
		}
		if !bytes.Contains(ready.Body, []byte("Saved source-independent annotation.")) || !bytes.Contains(ready.Body, []byte("Saved annotation reply.")) || !bytes.Contains(ready.Body, []byte("Dev")) {
			return fmt.Errorf("source-free annotation lost saved facts/authors")
		}
		var seeds int
		if err := producer.EnumerateReadSurfaces(ctx, without.View, func(CatalogSurface) error { seeds++; return nil }); err != nil {
			return fmt.Errorf("source-independent catalog seeds required source: %w", err)
		}
		if seeds == 0 {
			return fmt.Errorf("catalog omitted saved annotation seed")
		}
		if _, err := producer.DescribeSurface(ctx, without.View, ReviewFeedbackSurfaceRequest("pr-7", document.FindReview("pr-7").Deck.Slides[0].Target)); err == nil {
			return fmt.Errorf("source-consuming feedback silently accepted missing source")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err = os.RemoveAll(f.repo); err != nil {
		t.Fatal(err)
	}
	ready, err := (SurfacePreparer{Producer: &FeedbackSurfaceProducer{}}).PrepareSurface(context.Background(), owned)
	if err != nil || !bytes.Equal(ready.Body, expected.Body) {
		t.Fatalf("owned annotation changed after cleanup: %v", err)
	}
}
