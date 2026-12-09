package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/twentyideas/changesaga/internal/changeview"
	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/reviewstore"
	"github.com/twentyideas/changesaga/internal/saga"
)

type eligibilityFixture struct {
	serverReviewFixture
	base, head string
	selection  SnapshotSelection
}

func newEligibilityFixture(t *testing.T) eligibilityFixture {
	t.Helper()
	f := newServerReviewFixture(t)
	if _, err := reviewstore.Decide(f.root, reviewstore.Decision{Review: "pr-7", Slide: "queue", State: saga.ApprovalApproved, Commit: f.head, Body: "A committed native decision.", Reviewer: saga.ReviewerIdentity{Kind: "human"}}); err != nil {
		t.Fatal(err)
	}
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Save decision without changing source")
	head := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "main"))
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: head, SourceRevision: head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, Comparison: &SelectedRange{Base: base, Head: head, Exact: true}, ReviewRanges: []SelectedRange{{ID: "pr-7", Base: base, Head: head, Exact: true}}}
	return eligibilityFixture{serverReviewFixture: f, base: base, head: head, selection: selection}
}
func loadEligibilityDocument(t *testing.T, root string) *saga.Saga {
	t.Helper()
	doc, v, err := saga.Load(root)
	if err != nil || !v.Valid {
		t.Fatalf("native fixture load: %v %+v", err, v)
	}
	return doc
}

// The real resolver answers every unmodified operation. Controls are confined
// to actual native currency reads, not replacement reports or fabricated facts.
type failedEligibilityResolver struct {
	reviewstate.Resolver
	mode string
}

func (r failedEligibilityResolver) Resolve(ctx context.Context, ref coderef.Reference, head string) coderesolve.Resolution {
	out := r.Resolver.Resolve(ctx, ref, head)
	switch r.mode {
	case "current-provisional":
		out.Provisional = true
	case "stale-provisional":
		out.State = coderesolve.Stale
		out.Provisional = true
		out.Reason = "controlled failed source resolve"
	case "blob":
		out.State = coderesolve.Stale
	}
	return out
}
func (r failedEligibilityResolver) Author(ctx context.Context, l coderef.Location, note string) (coderef.Reference, error) {
	if r.mode == "author" || r.mode == "blob" {
		return coderef.Reference{}, fmt.Errorf("controlled required Author failure")
	}
	return r.Resolver.Author(ctx, l, note)
}
func (r failedEligibilityResolver) Blob(ctx context.Context, commit, path string) ([]byte, bool, error) {
	if r.mode == "blob" {
		return nil, false, fmt.Errorf("controlled required Blob failure")
	}
	return r.Resolver.Blob(ctx, commit, path)
}
func (r failedEligibilityResolver) CommitExists(ctx context.Context, commit string) (bool, error) {
	if r.mode == "commit" {
		return false, fmt.Errorf("controlled required CommitExists failure")
	}
	return r.Resolver.CommitExists(ctx, commit)
}
func eligibilityControl(ctx context.Context, mode string, count *atomic.Int64) context.Context {
	return context.WithValue(ctx, reviewReportResolverKey{}, func(resolver reviewstate.Resolver) reviewstate.Resolver {
		if count != nil {
			count.Add(1)
		}
		if mode == "nil" {
			return nil
		}
		return failedEligibilityResolver{Resolver: resolver, mode: mode}
	})
}
func eligibilityOptions(f eligibilityFixture, resolver reviewstate.Resolver) reviewstate.Options {
	return reviewstate.Options{Checkout: f.repo, SagaRoot: f.root, Repository: "https://example.test/acme/app.git", Resolver: resolver, SkipCoverage: true, CapturedRange: &reviewstate.Range{BaseOID: f.base, HeadOID: f.head, Following: "feature/pg"}, CapturedState: &reviewstate.State{}}
}
func TestReviewReadEligibilityHiddenFailuresKeepNativeReadableOutput(t *testing.T) {
	f := newEligibilityFixture(t)
	doc := loadEligibilityDocument(t, f.root)
	review := doc.FindReview("pr-7")
	resolver, err := coderesolve.New(context.Background(), f.repo)
	if err != nil {
		t.Fatal(err)
	}
	defer resolver.Close()
	baseline := reviewstate.Build(context.Background(), review, eligibilityOptions(f, resolver))
	if !baseline.ReadEligible || baseline.Slides[0].Decisions[0].Currency != reviewstate.Current {
		t.Fatalf("native baseline: %+v", baseline)
	}
	for _, mode := range []string{"current-provisional", "stale-provisional", "author", "blob", "commit", "nil", "digest"} {
		t.Run(mode, func(t *testing.T) {
			var used reviewstate.Resolver = failedEligibilityResolver{Resolver: resolver, mode: mode}
			if mode == "nil" {
				used = nil
			}
			original := review.Deck.Slides[0].Directory
			if mode == "digest" {
				review.Deck.Slides[0].Directory = t.TempDir()
				defer func() { review.Deck.Slides[0].Directory = original }()
			}
			report := reviewstate.Build(context.Background(), review, eligibilityOptions(f, used))
			if report.ReadEligible {
				t.Fatalf("%s gained immutable eligibility", mode)
			}
			decision := report.Slides[0].Decisions[0]
			if mode != "nil" && mode != "commit" && decision.Currency == reviewstate.Unknown {
				t.Fatalf("fixture must expose a hidden non-Unknown %s failure", mode)
			}
			if mode == "nil" && decision.Currency != reviewstate.Unknown {
				t.Fatal("native Unknown decision changed")
			}
			encoded, err := json.Marshal(report)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(encoded, []byte("ReadEligible")) || bytes.Contains(encoded, []byte("read_eligible")) {
				t.Fatal("process-local eligibility leaked into live JSON")
			}
			input := reviewFeedbackInputs{Review: *review, Target: review.Deck.Slides[0].Target, Report: report, Token: "native-token", LocalAuthor: "Dev <dev@example.test>"}
			live, err := renderReviewFeedback(input, false)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(live.Menu, `name="token" value="native-token"`) {
				t.Fatal("native live controls became unavailable")
			}
			for _, reason := range decision.Reasons {
				if !strings.Contains(live.Menu, template.HTMLEscapeString(reason)) {
					t.Fatalf("native diagnostic was hidden: %s", reason)
				}
			}
			// Toggling only the same-owner receipt must not change any native bytes.
			input.Report.ReadEligible = true
			without, err := renderReviewFeedback(input, false)
			if err != nil {
				t.Fatal(err)
			}
			a, _ := json.Marshal(live)
			b, _ := json.Marshal(without)
			if !bytes.Equal(a, b) {
				t.Fatal("eligibility changed live feedback bytes")
			}
			if mode == "current-provisional" {
				a, _ = json.Marshal(baseline)
				b, _ = json.Marshal(report)
				if !bytes.Equal(a, b) {
					t.Fatal("Current+Provisional must be wire-identical to the native Current baseline")
				}
			}
		})
	}
}

// Counts successful native store operations; invalid capture must not even
// consult a matching, previously published entry.
type eligibilityStore struct {
	*fragmentcache.Store
	lookups, publishes atomic.Int64
}

func (s *eligibilityStore) Lookup(key fragmentcache.InputKey, surface fragmentcache.Surface, renderer fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
	s.lookups.Add(1)
	return s.Store.Lookup(key, surface, renderer)
}
func (s *eligibilityStore) PublishContext(ctx context.Context, key fragmentcache.ContextKey, d fragmentcache.Descriptor, body []byte) error {
	s.publishes.Add(1)
	return s.Store.PublishContext(ctx, key, d, body)
}
func TestReviewReadEligibilitySelectedFeedbackAndChangeRefuseCachedLookupAndPublication(t *testing.T) {
	f := newEligibilityFixture(t)
	err := ReadSelectedSnapshot(context.Background(), f.selection, func(ctx context.Context, s SelectedSnapshot) error {
		doc := loadEligibilityDocument(t, s.SagaRoot)
		opened, err := fragmentcache.Open(t.TempDir(), s.View.Owner)
		if err != nil {
			return err
		}
		store := &eligibilityStore{Store: opened}
		key, err := s.View.Snapshot.Key()
		if err != nil {
			return err
		}
		coverage := NewSelectedCoverageSurfaceProducer(s, doc, serverTemplate(t))
		feedback := NewSelectedFeedbackSurfaceProducer(s, doc)
		history := NewSelectedHistorySurfaceProducer(s, doc, serverTemplate(t), coverage)
		for _, entry := range []struct {
			producer SurfaceProducer
			request  SurfaceRequest
		}{{feedback, ReviewFeedbackSurfaceRequest("pr-7", doc.FindReview("pr-7").Deck.Slides[0].Target)}, {history, ChangeSurfaceRequest()}} {
			preparer := SurfacePreparer{Producer: entry.producer, Store: store, ValidateContext: s.ValidateSourceInputs}
			spec, err := preparer.DescribeSurface(ctx, s.View, entry.request)
			if err != nil {
				return err
			}
			ready, err := preparer.PrepareSurface(ctx, spec)
			if err != nil {
				return err
			}
			if _, err = preparer.EnsurePersist(ctx, key, ready); err != nil {
				return err
			}
			if _, found := store.Store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); !found {
				return fmt.Errorf("valid baseline did not publish")
			}
			for _, mode := range []string{"current-provisional", "stale-provisional", "author", "blob", "commit", "nil", "digest"} {
				beforeLookup, beforePublish := store.lookups.Load(), store.publishes.Load()
				original := doc.FindReview("pr-7").Deck.Slides[0].Directory
				if mode == "digest" {
					doc.FindReview("pr-7").Deck.Slides[0].Directory = t.TempDir()
				}
				var builds atomic.Int64
				badCtx := eligibilityControl(ctx, mode, &builds)
				rejected, err := preparer.DescribeSurface(badCtx, s.View, entry.request)
				doc.FindReview("pr-7").Deck.Slides[0].Directory = original
				if err == nil || rejected.OwnedInputs != nil || builds.Load() != 1 {
					return fmt.Errorf("selected %s %s accepted bad reads or recomputed reports: builds=%d err=%v", entry.request.LogicalPath, mode, builds.Load(), err)
				}
				failed, err := preparer.PrepareSurface(badCtx, rejected)
				if err == nil || failed.descriptor != nil || failed.Completion == SurfaceCompleted {
					return fmt.Errorf("failed capture gained successful descriptor")
				}
				if _, err = preparer.EnsurePersist(badCtx, key, failed); err != ErrSurfaceNotCompleted {
					return fmt.Errorf("failed capture allowed persistence: %v", err)
				}
				if store.lookups.Load() != beforeLookup || store.publishes.Load() != beforePublish {
					return fmt.Errorf("invalid current capture hit/published a cached entry")
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReviewReadEligibilityOrdinaryChangePreservesFailureBeforeFilteringAndLiveBytes(t *testing.T) {
	f := newEligibilityFixture(t)
	storeBase, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: f.root})
	if err != nil {
		t.Fatal(err)
	}
	store := &eligibilityStore{Store: storeBase}
	a := &app{root: f.root, sourceDir: f.repo, rng: gitdiff.Range{Against: f.base, Head: f.head}, template: serverTemplate(t), layersLoader: func(context.Context) (*changeview.Layers, error) {
		return &changeview.Layers{BaseOID: f.base, HeadOID: f.head}, nil
	}, narratives: narrativePreparer{cache: store}}
	p := &HistorySurfaceProducer{Template: a.template, native: a}
	request := ChangeSurfaceRequest()
	preparer := SurfacePreparer{Producer: p, Store: store}
	spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	ready, err := preparer.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	var key fragmentcache.ContextKey
	// Use a real selected context key with this same normal owner.
	if err = ReadSelectedSnapshot(context.Background(), f.selection, func(_ context.Context, s SelectedSnapshot) error {
		var err error
		key, err = s.View.Snapshot.Key()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = preparer.EnsurePersist(context.Background(), key, ready); err != nil {
		t.Fatal(err)
	}
	beforeLookup, beforePublish := store.lookups.Load(), store.publishes.Load()
	badCtx := eligibilityControl(context.Background(), "current-provisional", nil)
	rejected, err := preparer.DescribeSurface(badCtx, CapturedViewContext{}, request)
	ineligible, ok := err.(*historyReadIneligible)
	if !ok || rejected.OwnedInputs != nil {
		t.Fatalf("ordinary history accepted hidden Current failure: %v", err)
	}
	live, err := p.RenderSurface(badCtx, ineligible.liveSpec(request))
	if err == nil || live.Completion != SurfaceFailed || !bytes.Equal(live.Body, ready.Body) {
		t.Fatal("native live bytes changed or gained completion")
	}
	failed := PrepareResult{SurfaceResponse: live}
	if _, err = preparer.EnsurePersist(badCtx, key, failed); err != ErrSurfaceNotCompleted {
		t.Fatalf("ordinary invalid capture published: %v", err)
	}
	response := httptest.NewRecorder()
	a.writeHistorySurface(response, httptest.NewRequest("GET", "/api/change", nil).WithContext(badCtx), request)
	if response.Code != 200 || !bytes.Equal(response.Body.Bytes(), ready.Body) || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("live ordinary Change changed readable contract: %d %s", response.Code, response.Body)
	}
	if store.lookups.Load() != beforeLookup || store.publishes.Load() != beforePublish {
		t.Fatal("ordinary failed capture consulted/published cached baseline")
	}
	// A failed report whose range is absent from the selected summaries must
	// still poison immutable intake; filtering cannot turn it into empty success.
	a.layersLoader = func(context.Context) (*changeview.Layers, error) {
		return &changeview.Layers{BaseOID: f.base, HeadOID: f.base}, nil
	}
	_, err = p.DescribeSurface(badCtx, CapturedViewContext{}, request)
	filtered, ok := err.(*historyReadIneligible)
	if !ok || len(filtered.Inputs.Reviews) != 0 {
		t.Fatalf("matching-summary filter erased read failure: %v", err)
	}
}

// Coverage can fail even when there is no saved decision that would exercise
// currency. Its native owner must retain settled-read eligibility separately.
func TestReviewReadEligibilityOrdinaryCoverageWithoutDecisions(t *testing.T) {
	f := newServerReviewFixture(t)
	doc := loadEligibilityDocument(t, f.root)
	a := &app{root: f.root, sourceDir: f.repo}
	ctx := eligibilityControl(context.Background(), "current-provisional", nil)
	reports := a.reviewReports(ctx, doc, doc.Reviews)
	if len(reports) != 1 || len(reports[0].Slides[0].Decisions) != 0 || reports[0].Coverage == nil || reports[0].ReadEligible {
		t.Fatalf("unsettled native coverage gained eligibility without decisions: %+v", reports)
	}
	// The same native owner succeeds on a fresh settled read; no failed answer
	// was promoted to its cache or treated as a currency verdict.
	reports = a.reviewReports(context.Background(), doc, doc.Reviews)
	if len(reports) != 1 || reports[0].Coverage == nil || !reports[0].ReadEligible {
		t.Fatalf("settled native coverage lost eligibility: %+v", reports)
	}
}

func TestReviewReadEligibilityTypedNilAndConcurrentNativeBuilds(t *testing.T) {
	f := newEligibilityFixture(t)
	doc := loadEligibilityDocument(t, f.root)
	review := doc.FindReview("pr-7")
	var missing *coderesolve.Resolver
	if report := reviewstate.Build(context.Background(), review, eligibilityOptions(f, missing)); report.ReadEligible || report.Slides[0].Decisions[0].Currency != reviewstate.Unknown {
		t.Fatal("typed nil lost native Unknown/unready contract")
	}
	resolver, err := coderesolve.New(context.Background(), f.repo)
	if err != nil {
		t.Fatal(err)
	}
	defer resolver.Close()
	var wg sync.WaitGroup
	failures := make(chan string, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			options := eligibilityOptions(f, resolver)
			options.SkipCoverage = false
			report := reviewstate.Build(context.Background(), review, options)
			if !report.ReadEligible || report.Coverage == nil {
				failures <- fmt.Sprintf("concurrent native report/coverage lost eligibility: %+v", report)
			}
		}()
	}
	wg.Wait()
	close(failures)
	for message := range failures {
		t.Error(message)
	}
}

func TestReviewReadEligibilityPreservesRealDeletionAndStaleFacts(t *testing.T) {
	f := newEligibilityFixture(t)
	writeServerFile(t, filepath.Join(f.repo, "queue.go"), "package queue\n\nfunc Enqueue() string { return \"changed-after-decision\" }\n")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Change source after decision")
	newer := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	resolver, err := coderesolve.New(context.Background(), f.repo)
	if err != nil {
		t.Fatal(err)
	}
	reference, err := resolver.Author(context.Background(), coderef.Location{Commit: newer, Path: "queue.go", Start: 3, End: 3}, "")
	resolver.Close()
	if err != nil {
		t.Fatal(err)
	}
	doc := loadEligibilityDocument(t, f.root)
	review := doc.FindReview("pr-7")
	item := review.Deck.Slides[0].Items[0]
	writeServerJSON(t, filepath.Join(review.Deck.Directory, saga.FlatEvidenceFilename(item.Target, "queue")), saga.CodeFile{Version: saga.CurrentVersion, References: []coderef.Reference{reference}})
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Valid newer reference makes saved decision stale")
	for _, deleted := range []bool{false, true} {
		if deleted {
			if err = os.Remove(filepath.Join(f.repo, "queue.go")); err != nil {
				t.Fatal(err)
			}
			serverGit(t, f.repo, "add", ".")
			serverGit(t, f.repo, "commit", "-qm", "Actually delete the changed file")
		}
		f.head = strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
		f.selection.SagaRevision, f.selection.SourceRevision = f.head, f.head
		f.selection.Comparison.Head = f.head
		f.selection.ReviewRanges[0].Head = f.head
		err := ReadSelectedSnapshot(context.Background(), f.selection, func(ctx context.Context, s SelectedSnapshot) error {
			doc := loadEligibilityDocument(t, s.SagaRoot)
			report, _, err := captureSavedReviewReport(ctx, s, doc, doc.FindReview("pr-7"))
			if err != nil {
				return err
			}
			if !report.ReadEligible || report.Slides[0].Decisions[0].Currency != reviewstate.OutOfDate {
				return fmt.Errorf("genuine stale/deleted fact lost eligibility")
			}
			p := NewSelectedFeedbackSurfaceProducer(s, doc)
			spec, err := p.DescribeSurface(ctx, s.View, ReviewFeedbackSurfaceRequest("pr-7", doc.FindReview("pr-7").Deck.Slides[0].Target))
			if err != nil {
				return err
			}
			ready, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
			if err != nil || ready.descriptor == nil {
				return fmt.Errorf("real stale/deletion could not prepare: %v", err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
