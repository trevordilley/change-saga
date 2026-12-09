package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/reviewstore"
	"github.com/twentyideas/changesaga/internal/saga"
)

type savedSurfaceFixture struct {
	serverReviewFixture
	base, sagaHead, reviewHead, thread string
	selection                          SnapshotSelection
	states                             []CapturedReviewState
}

func savedHistoryFixture(t *testing.T) savedSurfaceFixture {
	t.Helper()
	f := newServerReviewFixture(t)
	ctx := context.Background()
	resolver, err := coderesolve.New(ctx, f.repo)
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "main"))
	line, err := reviewstate.AuthorCodeLine(ctx, resolver, reviewstate.Range{BaseOID: base, HeadOID: f.head}, "queue.go", "new", 3, 3)
	resolver.Close()
	if err != nil {
		t.Fatal(err)
	}
	comment, err := reviewstore.Comment(f.root, reviewstore.Remark{Review: "pr-7", Target: "queue/node", Body: "Preserve the original return value.", CodeLine: &line, Reviewer: saga.ReviewerIdentity{Kind: "human"}, Commit: f.head})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = reviewstore.Comment(f.root, reviewstore.Remark{Review: "pr-7", ReplyTo: comment.ID, Body: "A saved reply.", State: saga.CommentResolved, Reviewer: saga.ReviewerIdentity{Kind: "human"}, Commit: f.head}); err != nil {
		t.Fatal(err)
	}
	if _, err = reviewstore.Comment(f.root, reviewstore.Remark{Review: "pr-7", Target: "queue", Body: "Saved discussion.", Reviewer: saga.ReviewerIdentity{Kind: "human"}, Commit: f.head}); err != nil {
		t.Fatal(err)
	}
	anchor := &saga.ReviewAnchor{Type: "region", Coordinate: "normalized", Shapes: []saga.ReviewShape{{Type: "rect", X: .1, Y: .1, Width: .2, Height: .2}}}
	if _, err = reviewstore.Comment(f.root, reviewstore.Remark{Review: "pr-7", Target: "queue", Body: "Saved annotation.", Anchor: anchor, AnnotationAction: "create", Reviewer: saga.ReviewerIdentity{Kind: "human"}, Commit: f.head}); err != nil {
		t.Fatal(err)
	}
	if _, err = reviewstore.Decide(f.root, reviewstore.Decision{Review: "pr-7", Slide: "queue", State: saga.ApprovalChangesRequested, Body: "Saved decision.", Reviewer: saga.ReviewerIdentity{Kind: "human"}, Commit: f.head}); err != nil {
		t.Fatal(err)
	}
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Saved review discussion")
	writeServerFile(t, filepath.Join(f.repo, "queue.go"), "package queue\n\nfunc Enqueue() string { return \"updated\" }\n")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Selected source makes saved thread outdated")
	selected := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: selected, SourceRepository: f.repo, SourceRevision: f.head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, Comparison: &SelectedRange{Base: base, Head: f.head, Exact: true}, ReviewRanges: []SelectedRange{{ID: "pr-7", Base: base, Head: selected, Exact: true}}}
	return savedSurfaceFixture{serverReviewFixture: f, base: base, sagaHead: selected, reviewHead: selected, thread: comment.ID, selection: selection, states: nativeSavedReviewStates(t, f.root, f.repo)}
}

type failSavedRender struct {
	SurfaceProducer
	calls *int
}

func (p failSavedRender) RenderSurface(context.Context, SurfaceSpec) (SurfaceResponse, error) {
	*p.calls++
	return SurfaceResponse{}, fmt.Errorf("unexpected render on normal-store hit")
}

func TestHistoryFeedbackCapturedNativeParityAndReopen(t *testing.T) {
	f := savedHistoryFixture(t)
	// Move the Saga and advance its branch before capturing the earlier object.
	serverGit(t, f.repo, "mv", "app.saga", "moved.saga")
	serverGit(t, f.repo, "commit", "-qm", "Future Saga move")
	f.root = filepath.Join(f.repo, "moved.saga")
	f.root, _ = filepath.EvalSymlinks(f.root)
	f.selection.SagaRoot = f.root
	if _, err := reviewstore.Comment(f.root, reviewstore.Remark{Review: "pr-7", Target: "queue", Body: "Future comment must never appear.", Reviewer: saga.ReviewerIdentity{Kind: "human"}}); err != nil {
		t.Fatal(err)
	}
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Future saved discussion")
	future := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	writeServerFile(t, filepath.Join(f.repo, "queue.go"), "dirty working file\n")
	serverGit(t, f.repo, "add", "queue.go")
	before := []string{serverGit(t, f.repo, "status", "--porcelain"), serverGit(t, f.repo, "diff", "--cached"), serverGit(t, f.repo, "config", "--list"), serverGit(t, f.repo, "worktree", "list", "--porcelain")}
	cacheRoot := t.TempDir()
	var owner fragmentcache.CacheOwner
	var specs []SurfaceSpec
	var bodies []PrepareResult
	var producers []SurfaceProducer
	var borrowed []string
	var keys []fragmentcache.InputKey
	for capture := 0; capture < 2; capture++ {
		err := ReadSelectedSnapshot(context.Background(), f.selection, func(ctx context.Context, selected SelectedSnapshot) error {
			owner = selected.View.Owner
			borrowed = append(borrowed, selected.SagaRoot, selected.SourceRoot)
			document := mustSelectedDocument(t, selected.SagaRoot)
			coverage := NewSelectedCoverageSurfaceProducer(selected, document, serverTemplate(t))
			history := NewSelectedHistorySurfaceProducer(selected, document, serverTemplate(t), coverage, f.states...)
			feedback := NewSelectedFeedbackSurfaceProducer(selected, document, f.states...)
			cache, err := fragmentcache.Open(cacheRoot, owner)
			if err != nil {
				return err
			}
			key, err := selected.View.Snapshot.Key()
			if err != nil {
				return err
			}
			var currentKeys []fragmentcache.InputKey
			for _, producer := range []SurfaceProducer{history, feedback} {
				var requests []SurfaceRequest
				if err := producer.(ReadSurfaceCatalog).EnumerateReadSurfaces(ctx, selected.View, func(s CatalogSurface) error { requests = append(requests, s.Request); return nil }); err != nil {
					return err
				}
				if len(requests) == 0 {
					return fmt.Errorf("empty native catalog")
				}
				for _, request := range requests {
					preparer := SurfacePreparer{Producer: producer, Store: cache, ValidateContext: selected.ValidateSourceInputs}
					spec, err := preparer.DescribeSurface(ctx, selected.View, request)
					if err != nil {
						return fmt.Errorf("describe %s: %w", request.LogicalPath, err)
					}
					currentKeys = append(currentKeys, spec.InputFingerprint)
					ready, err := preparer.PrepareSurface(ctx, spec)
					if err != nil {
						return fmt.Errorf("prepare %s: %w", request.LogicalPath, err)
					}
					ready, err = preparer.EnsurePersist(ctx, key, ready)
					if err != nil {
						return err
					}
					if ready.Status != 200 || ready.Completion != SurfaceCompleted || !reflect.DeepEqual(ready.Headers, []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: "no-store"}}) {
						return fmt.Errorf("native metadata changed: %+v", ready.SurfaceResponse)
					}
					for _, path := range []string{selected.SourceRoot, selected.SagaRoot} {
						if bytes.Contains(ready.Body, []byte(path)) {
							return fmt.Errorf("extraction path escaped into %s", request.LogicalPath)
						}
					}
					if bytes.Contains(ready.Body, []byte("Future comment")) || bytes.Contains(ready.Body, []byte(future)) {
						return fmt.Errorf("moving branch leaked into saved response")
					}
					if request.Kind == SurfaceFeedback {
						raw, _ := spec.OwnedInputs.canonicalSurfaceInputs()
						if bytes.Contains(raw[0].Value, []byte("<form")) || bytes.Contains(raw[0].Value, []byte("<article")) {
							return fmt.Errorf("HTML projected before feedback key")
						}
						if request.LogicalPath == "/reviews/pr-7/feedback" {
							var out reviewFeedback
							if err := json.Unmarshal(ready.Body, &out); err != nil {
								return err
							}
							if out.Frozen || out.Snapshot != "" || strings.Contains(string(ready.Body), `"snapshot"`) {
								return fmt.Errorf("readonly capability changed saved state or retained visitor identity")
							}
							assertSavedReadonly(t, out.Menu)
							for _, thread := range out.Threads {
								assertSavedReadonly(t, thread)
							}
							if !strings.Contains(out.Menu, "Saved decision.") || !strings.Contains(out.Menu, "Dev &lt;dev@example.test&gt;") {
								return fmt.Errorf("decision/author lost: %s", out.Menu)
							}
						}
						if request.LogicalPath == "/reviews/pr-7/line-threads" {
							assertSavedReadonly(t, string(ready.Body))
							for _, fact := range []string{"Outdated", "postgres", "A saved reply.", "resolved", f.reviewHead, f.base} {
								if !strings.Contains(string(ready.Body), fact) {
									return fmt.Errorf("saved line thread lost %q: %s", fact, ready.Body)
								}
							}
						}
					}
					if request.LogicalPath == "/api/history" {
						in := spec.OwnedInputs.(HistorySurfaceInputs)
						native, err := changeview.NodeHistoryWithOptions(ctx, selected.SagaRoot, request.CanonicalArgs.(HistoryArgs).Target, selected.HistoryOptions(document))
						if err != nil {
							return err
						}
						gotJSON, _ := json.Marshal(in.History)
						wantJSON, _ := json.Marshal(native)
						if !bytes.Equal(gotJSON, wantJSON) {
							return fmt.Errorf("native bounded history differs: %s vs %s", gotJSON, wantJSON)
						}
						var expected bytes.Buffer
						if err := history.Template.ExecuteTemplate(&expected, "history-view", historyView{History: native, Saga: f.root}); err != nil {
							return err
						}
						if !bytes.Equal(expected.Bytes(), ready.Body) {
							return fmt.Errorf("native history template differs")
						}
						for _, event := range in.History.Events {
							if event.Head == future {
								return fmt.Errorf("history included later commit")
							}
							if len(event.Open) > 0 && event.Open[len(event.Open)-1] != f.root {
								return fmt.Errorf("history command borrowed extraction root")
							}
						}
					}
					if request.LogicalPath == "/api/layers" {
						in := spec.OwnedInputs.(HistorySurfaceInputs)
						a := &app{rng: in.Range, layersLoader: func(context.Context) (*changeview.Layers, error) { return in.Layers, nil }}
						recorder := httptest.NewRecorder()
						a.layersAPI(recorder, httptest.NewRequest("GET", "/api/layers", nil))
						if !bytes.Equal(recorder.Body.Bytes(), ready.Body) || recorder.Header().Get("Cache-Control") != "no-store" || recorder.Header().Get("Content-Type") != ready.MediaType {
							return fmt.Errorf("native layers metadata/body differ")
						}
					}
					if capture == 0 {
						specs = append(specs, spec)
						bodies = append(bodies, ready)
						producers = append(producers, producer)
					}
				}
			}
			if capture == 0 {
				keys = currentKeys
			} else if !reflect.DeepEqual(keys, currentKeys) {
				return fmt.Errorf("new extraction roots changed keys")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	after := []string{serverGit(t, f.repo, "status", "--porcelain"), serverGit(t, f.repo, "diff", "--cached"), serverGit(t, f.repo, "config", "--list"), serverGit(t, f.repo, "worktree", "list", "--porcelain")}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("capture changed original files/index/config/worktrees")
	}
	for _, root := range borrowed {
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Fatalf("borrowed root retained: %s %v", root, err)
		}
	}
	// Owned misses and reopened ordinary-store hits work with no source roots.
	if err := os.RemoveAll(f.repo); err != nil {
		t.Fatal(err)
	}
	cache, err := fragmentcache.Open(cacheRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	for i, spec := range specs {
		miss, err := (SurfacePreparer{Producer: producers[i]}).PrepareSurface(context.Background(), spec)
		if err != nil || !bytes.Equal(miss.Body, bodies[i].Body) {
			t.Fatalf("owned miss after root removal %s: %v", spec.LogicalPath, err)
		}
		renders := 0
		hit, err := (SurfacePreparer{Producer: failSavedRender{SurfaceProducer: producers[i], calls: &renders}, Store: cache}).PrepareSurface(context.Background(), spec)
		if err != nil || renders != 0 || !bytes.Equal(hit.Body, bodies[i].Body) || hit.MediaType != bodies[i].MediaType || hit.Status != bodies[i].Status || !reflect.DeepEqual(hit.Headers, bodies[i].Headers) {
			t.Fatalf("normal-store hit %s: %v renders=%d", spec.LogicalPath, err, renders)
		}
	}
}
func assertSavedReadonly(t *testing.T, body string) {
	t.Helper()
	for _, control := range []string{`method="post"`, `name="token"`, `data-review-token=`, `data-review-mine=`, `data-review-line-composer`, `data-review-decision-form=`, `data-review-annotation-toggle=`, `name="snapshot"`} {
		if strings.Contains(body, control) {
			t.Fatalf("readonly body retains %s", control)
		}
	}
}

func TestHistorySurfaceObservingAndRejectsUnavailableControls(t *testing.T) {
	f := newServerReviewFixture(t)
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: f.head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}}
	if err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		p := NewSelectedHistorySurfaceProducer(s, mustSelectedDocument(t, s.SagaRoot), serverTemplate(t), nil)
		for _, request := range []SurfaceRequest{LayersSurfaceRequest(), ChangeSurfaceRequest()} {
			spec, err := p.DescribeSurface(ctx, s.View, request)
			if err != nil {
				return err
			}
			ready, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
			if request.LogicalPath == "/api/change" {
				// Native observing 404 remains readable but never becomes a successful descriptor.
				if err == nil || ready.Status != 404 || ready.descriptor != nil || ready.Completion != SurfaceFailed {
					return fmt.Errorf("observing diagnostic became immutable success: %+v %v", ready, err)
				}
			} else if err != nil || !strings.Contains(string(ready.Body), `"mode":"observe"`) {
				return fmt.Errorf("observing layers: %s %v", ready.Body, err)
			}
		}
		for _, route := range []string{"/api/runtime", "/api/status", "/api/stop"} {
			request := LayersSurfaceRequest()
			request.LogicalPath = route
			if _, err := p.DescribeSurface(ctx, s.View, request); err == nil {
				return fmt.Errorf("runtime control returned fake success")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSavedFeedbackExactDependenciesAndFailures(t *testing.T) {
	f := savedHistoryFixture(t)
	var initial SurfaceSpec
	capture := func(selection SnapshotSelection, visit func(context.Context, SelectedSnapshot, *FeedbackSurfaceProducer) error) error {
		return ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
			return visit(ctx, s, NewSelectedFeedbackSurfaceProducer(s, mustSelectedDocument(t, s.SagaRoot), f.states...))
		})
	}
	request := ReviewFeedbackSurfaceRequest("pr-7", saga.ReviewSlideTarget("app", "pr-7", "queue"))
	if err := capture(f.selection, func(ctx context.Context, s SelectedSnapshot, p *FeedbackSurfaceProducer) error {
		var err error
		initial, err = p.DescribeSurface(ctx, s.View, request)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Actual saved discussion changes invalidate the same target's dependency key.
	if _, err := reviewstore.Comment(f.root, reviewstore.Remark{Review: "pr-7", Target: "queue", Body: "Another committed comment.", Reviewer: saga.ReviewerIdentity{Kind: "human"}}); err != nil {
		t.Fatal(err)
	}
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Another captured comment")
	selection := f.selection
	selection.SagaRevision = strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	if err := capture(selection, func(ctx context.Context, s SelectedSnapshot, p *FeedbackSurfaceProducer) error {
		changed, err := p.DescribeSurface(ctx, s.View, request)
		if err != nil {
			return err
		}
		if changed.InputFingerprint == initial.InputFingerprint {
			return fmt.Errorf("changed committed discussion hit")
		}
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := p.DescribeSurface(canceled, s.View, request); !errors.Is(err, context.Canceled) {
			return fmt.Errorf("cancellation lost: %v", err)
		}
		bad := ReviewLineThreadsSurfaceRequest("pr-7", FeedbackArgs{Path: "queue.go", Base: f.base, Head: f.head})
		if _, err := p.DescribeSurface(ctx, s.View, bad); err == nil {
			return fmt.Errorf("opening comparison substituted for saved review range")
		}
		old := s.View.ReviewRanges[0]
		s.View.ReviewRanges[0].Head = f.head
		s.View.ReviewRanges[0].AttributesIdentity, err = gitdiff.ComparisonIdentity(ctx, s.SourceRoot, f.base, f.head)
		if err != nil {
			return err
		}
		different := NewSelectedFeedbackSurfaceProducer(s, p.Document, p.ReviewStates...)
		ranged, err := different.DescribeSurface(ctx, s.View, request)
		if err != nil {
			return err
		}
		if ranged.InputFingerprint == changed.InputFingerprint {
			return fmt.Errorf("changed exact range hit")
		}
		s.View.ReviewRanges[0] = old
		s.View.ReviewRanges = nil
		missing := NewSelectedFeedbackSurfaceProducer(s, p.Document, p.ReviewStates...)
		if _, err := missing.DescribeSurface(ctx, s.View, request); err == nil {
			return fmt.Errorf("missing required exact range silently fell back")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// No substitution of a landed/parent object for an explicitly required one.
	unavailable := selection
	unavailable.ReviewRanges = []SelectedRange{{ID: "pr-7", Base: f.base, Head: strings.Repeat("a", 40), Exact: true}}
	if err := capture(unavailable, func(context.Context, SelectedSnapshot, *FeedbackSurfaceProducer) error { return nil }); err == nil {
		t.Fatal("missing required object accepted")
	}
}

func TestSavedFeedbackReadonlyUsesNativeProjection(t *testing.T) {
	f := savedHistoryFixture(t)
	if err := ReadSelectedSnapshot(context.Background(), f.selection, func(ctx context.Context, s SelectedSnapshot) error {
		document := mustSelectedDocument(t, s.SagaRoot)
		p := NewSelectedFeedbackSurfaceProducer(s, document, f.states...)
		target := saga.ReviewSlideTarget("app", "pr-7", "queue")
		spec, err := p.DescribeSurface(ctx, s.View, ReviewFeedbackSurfaceRequest("pr-7", target))
		if err != nil {
			return err
		}
		in := spec.OwnedInputs.(FeedbackSurfaceInputs)
		restored := in.Feedback.native()
		if restored.Review.Path != "" || restored.Review.Directory != "" || restored.Report.Path != "" {
			return fmt.Errorf("nonconsumed review locators restored")
		}
		for _, slide := range restored.Review.Deck.Slides {
			if slide.Path != "" || slide.Directory != "" {
				return fmt.Errorf("nonconsumed slide locator restored")
			}
		}

		ready, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
		if err != nil {
			return err
		}
		rawReview := document.FindReview("pr-7")
		rawReport, authors, err := captureSavedReviewReport(ctx, s, document, rawReview, f.states...)
		if err != nil {
			return err
		}
		expected, err := renderReviewFeedback(reviewFeedbackInputs{Review: *rawReview, Target: target, Report: rawReport, Authors: authors}, true)
		if err != nil {
			return err
		}
		var body bytes.Buffer
		json.NewEncoder(&body).Encode(expected.readingResponse())
		if !bytes.Equal(body.Bytes(), ready.Body) {
			return fmt.Errorf("native readonly feedback differs")
		}
		// Selected raw inputs are detached from native documents after keying.
		document.FindReview("pr-7").Comments[0].Body = "mutated after capture"
		again, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
		if err != nil || !bytes.Equal(again.Body, ready.Body) {
			return fmt.Errorf("borrowed discussion escaped capture: %v", err)
		}
		var menu bytes.Buffer
		native := in.Feedback.native()
		native.Token = "live-token"
		native.LocalAuthor = "Dev <dev@example.test>"
		native.Snapshot = "live-view"
		interactive, err := renderReviewFeedback(native, false)
		if err != nil {
			return err
		}
		menu.WriteString(interactive.Menu)
		if !strings.Contains(menu.String(), `name="token" value="live-token"`) || !strings.Contains(menu.String(), `method="post"`) {
			return fmt.Errorf("live template defaults changed")
		}
		// A faulty template does not run during DescribeSurface.
		history := NewSelectedHistorySurfaceProducer(s, document, template.Must(template.New("empty").Parse("unused")), nil)
		if _, err := history.DescribeSurface(ctx, s.View, HistorySurfaceRequest("urn:change-saga:app:feature:"+serverFeature)); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// Keep URL encoding of finite target/path selections visible to route assembly.
func TestSavedFeedbackFactoriesCanonical(t *testing.T) {
	requests := []SurfaceRequest{ReviewAnnotationsSurfaceRequest("pr-7"), ReviewFeedbackSurfaceRequest("pr-7", "urn:target"), ReviewLineThreadsSurfaceRequest("pr-7", FeedbackArgs{Path: "a b.go", Base: strings.Repeat("a", 40), Head: strings.Repeat("b", 40), Side: "old", Line: 2, End: 4, Thread: "saved"})}
	for _, request := range requests {
		if _, err := request.canonical(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := url.Parse(requests[0].LogicalPath); err != nil {
		t.Fatal(err)
	}
}

func TestHistorySurfaceOneNativeContinuation(t *testing.T) {
	f := savedHistoryFixture(t)
	if err := ReadSelectedSnapshot(context.Background(), f.selection, func(ctx context.Context, s SelectedSnapshot) error {
		doc := mustSelectedDocument(t, s.SagaRoot)
		coverage := NewSelectedCoverageSurfaceProducer(s, doc, serverTemplate(t))
		p := NewSelectedHistorySurfaceProducer(s, doc, serverTemplate(t), coverage, f.states...)
		coverage.native.cache.building = true
		coverage.native.cache.done = make(chan struct{})
		builds := 0
		original := coverage.native.comparisonLoader
		coverage.native.comparisonLoader = func(ctx context.Context) (*reviewSnapshot, error) { builds++; return original(ctx) }
		store, err := fragmentcache.Open(t.TempDir(), s.View.Owner)
		if err != nil {
			return err
		}
		preparer := SurfacePreparer{Producer: p, Store: store, ValidateContext: s.ValidateSourceInputs}
		spec, err := preparer.DescribeSurface(ctx, s.View, LayersSurfaceRequest())
		if err != nil {
			return err
		}
		pending, err := preparer.PrepareSurface(ctx, spec)
		if err != nil || pending.Completion != SurfacePending || pending.Status != 202 || pending.descriptor != nil || pending.Readiness == nil || pending.MediaType != "text/plain; charset=utf-8" || string(pending.Body) != "Building review cache\n" {
			return fmt.Errorf("native pending response: %+v %v", pending, err)
		}
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := pending.Readiness.AwaitSurface(canceled); !errors.Is(err, context.Canceled) {
			return fmt.Errorf("native continuation lost cancellation: %v", err)
		}
		// Complete the existing native owner; no scheduler or polling is introduced.
		if built := coverage.native.finishSnapshotBuild(ctx); built == nil {
			return fmt.Errorf("native build failed")
		}
		key, err := s.View.Snapshot.Key()
		if err != nil {
			return err
		}
		done, err := preparer.EnsurePersist(ctx, key, pending)
		if err != nil || done.Completion != SurfaceCompleted || done.descriptor == nil || builds != 1 {
			return fmt.Errorf("single native continuation: builds=%d completion=%v err=%v", builds, done.Completion, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestReviewPageReadingCapabilityPreservesLiveProjection(t *testing.T) {
	f := savedHistoryFixture(t)
	document := mustSelectedDocument(t, f.root)
	review := document.FindReview("pr-7")
	slide := review.Slide("queue")
	report := reviewstate.Build(context.Background(), review, reviewstate.Options{Checkout: f.repo, SagaRoot: f.root, SkipCoverage: true})
	threads := reviewstate.Threads(review.Comments)
	v := reviewPageView{Saga: document, Review: review, MutationToken: "visitor-token", Overview: makeDeckOverview(review.Deck, review.ID), Report: report, Slides: []*reviewSlideView{{Slide: slide, Snapshot: "visitor-snapshot", Mine: &reviewstate.DecisionReport{ID: "mine"}, Threads: threadViewsFor(threads, slide.Target, review.ID, "visitor-token", false), Items: []*reviewItemView{{Item: slide.Items[0], Threads: threadViewsFor(threads, slide.Items[0].Target, review.ID, "visitor-token", false)}}}}}
	readonly := v.readingProjection(nil)
	var body bytes.Buffer
	if err := reviewTemplates.ExecuteTemplate(&body, "review-page", readonly); err != nil {
		t.Fatal(err)
	}
	assertSavedReadonly(t, body.String())
	if strings.Contains(body.String(), "visitor-") || readonly.Frozen || !readonly.ReadOnly {
		t.Fatal("reading capability retained visitor identity or changed saved merge state")
	}
	a := &app{root: f.root, sourceDir: f.repo, template: serverTemplate(t), mutationToken: "visitor-token"}
	for _, partial := range []bool{false, true} {
		request := httptest.NewRequest("GET", reviewHref(review.ID), nil)
		if partial {
			request.Header.Set("HX-Request", "true")
			request.Header.Set("HX-Target", "page")
		}
		response := httptest.NewRecorder()
		a.inShell(response, request, "review-page", readonly, reviewSurfaces{reviewDeck: true, title: review.Title})
		if response.Code != 200 {
			t.Fatalf("readonly native shell partial=%v: %d %s", partial, response.Code, response.Body)
		}
		assertSavedReadonly(t, response.Body.String())
		if strings.Contains(response.Body.String(), "visitor-token") || strings.Contains(response.Body.String(), "visitor-snapshot") {
			t.Fatalf("readonly shell retained visitor fields partial=%v", partial)
		}
	}
	if v.MutationToken != "visitor-token" || v.Slides[0].Mine == nil || v.Slides[0].Snapshot != "visitor-snapshot" || v.Slides[0].Threads[0].ReadOnly {
		t.Fatal("reading projection mutated live view")
	}
}

func TestHistoryOrdinaryDemandReusesSelectedDescriptor(t *testing.T) {
	f := newServerReviewFixture(t)
	f.root, _ = filepath.EvalSymlinks(f.root)
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "main"))
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: f.head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, ReviewRanges: []SelectedRange{{ID: "pr-7", Base: base, Head: f.head, Exact: true}}}
	var selectedSpec SurfaceSpec
	var result PrepareResult
	var cache *fragmentcache.Store
	request := HistorySurfaceRequest("urn:change-saga:app:feature:" + serverFeature)
	if err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		var err error
		cache, err = fragmentcache.Open(t.TempDir(), s.View.Owner)
		if err != nil {
			return err
		}
		p := NewSelectedHistorySurfaceProducer(s, mustSelectedDocument(t, s.SagaRoot), serverTemplate(t), nil)
		preparer := SurfacePreparer{Producer: p, Store: cache}
		selectedSpec, err = preparer.DescribeSurface(ctx, s.View, request)
		if err != nil {
			return err
		}
		result, err = preparer.PrepareSurface(ctx, selectedSpec)
		if err != nil {
			return err
		}
		key, err := s.View.Snapshot.Key()
		if err != nil {
			return err
		}
		_, err = preparer.EnsurePersist(ctx, key, result)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	a := &app{root: f.root, sourceDir: f.repo, template: template.Must(template.New("must-not-render").Parse("unused")), narratives: narrativePreparer{cache: cache}}
	p := &HistorySurfaceProducer{Template: a.template, native: a}
	ordinary, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	if ordinary.InputFingerprint != selectedSpec.InputFingerprint {
		x, _ := ordinary.OwnedInputs.canonicalSurfaceInputs()
		y, _ := selectedSpec.OwnedInputs.canonicalSurfaceInputs()
		t.Fatalf("ordinary/captured native history keys differ:\n%s\n%s", x[0].Value, y[0].Value)
	}
	response := httptest.NewRecorder()
	a.historyPage(response, httptest.NewRequest("GET", "/api/history?target="+url.QueryEscape(request.CanonicalArgs.(HistoryArgs).Target), nil))
	if response.Code != 200 || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Content-Type") != result.MediaType || !bytes.Equal(response.Body.Bytes(), result.Body) {
		t.Fatalf("ordinary request did not reuse selected descriptor: %d %s", response.Code, response.Body)
	}
}

func TestHistoryCatalogIncludesIndependentNativeRecords(t *testing.T) {
	root, _ := technicalFixture(t)
	board := diagram.Document{Version: 1, Width: 800, Height: 500, Elements: []diagram.Element{{ID: "saved", Kind: "node", Shape: "rect", Label: "Independent board", X: 20, Y: 20, Width: 400, Height: 200, Style: "normal"}}}
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "independent", "", "", "Independent", board); err != nil {
		t.Fatal(err)
	}
	selected := commitServerDocumentation(t, root)
	selection := SnapshotSelection{SagaRoot: root, SagaRevision: selected, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/a.git"}}
	if err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		doc := mustSelectedDocument(t, s.SagaRoot)
		p := NewSelectedHistorySurfaceProducer(s, doc, serverTemplate(t), nil)
		seen := map[string]bool{}
		if err := p.EnumerateReadSurfaces(ctx, s.View, func(row CatalogSurface) error {
			if row.Request.LogicalPath != "/api/history" {
				return nil
			}
			target := row.Request.CanonicalArgs.(HistoryArgs).Target
			if seen[target] {
				return fmt.Errorf("duplicate native history target %s", target)
			}
			seen[target] = true
			spec, err := p.DescribeSurface(ctx, s.View, row.Request)
			if err != nil {
				return err
			}
			ready, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
			if err != nil {
				return err
			}
			if ready.Status != 200 {
				return fmt.Errorf("native catalog target failed: %s", target)
			}
			return nil
		}); err != nil {
			return err
		}
		for _, target := range []string{"urn:change-saga:test:component:store", "urn:change-saga:test:component:reader", "urn:change-saga:test:system:flags", "urn:change-saga:test:whiteboard:independent", "urn:change-saga:test:story:sit"} {
			if !seen[target] {
				return fmt.Errorf("independent committed history target omitted: %s", target)
			}
		}
		stop := errors.New("stop native history enumeration")
		calls := 0
		if err := p.EnumerateReadSurfaces(ctx, s.View, func(CatalogSurface) error { calls++; return stop }); !errors.Is(err, stop) || calls != 1 {
			return fmt.Errorf("history catalog ignored visitor stop")
		}
		other := s.View
		other.SourceCommit = strings.Repeat("f", 40)
		if _, err := p.DescribeSurface(ctx, other, HistorySurfaceRequest("urn:change-saga:test:component:store")); err == nil {
			return fmt.Errorf("mismatched selected context accepted")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestReviewFeedbackLiveEmptySnapshotWireContract(t *testing.T) {
	f := newServerReviewFixture(t)
	a := &app{root: f.root, sourceDir: t.TempDir(), mutationToken: "native-live-token"}
	request := httptest.NewRequest("GET", "/reviews/pr-7/feedback?target="+url.QueryEscape(saga.ReviewSlideTarget("app", "pr-7", "queue")), nil)
	request.SetPathValue("id", "pr-7")
	response := httptest.NewRecorder()
	a.reviewFeedbackSurface(response, request)
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"snapshot":""`) {
		t.Fatalf("native live JSON empty-range contract changed: %d %s", response.Code, response.Body)
	}
	var actual reviewFeedback
	if err := json.Unmarshal(response.Body.Bytes(), &actual); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(actual.Menu, `name="token" value="native-live-token"`) || !strings.Contains(actual.Menu, `method="post"`) {
		t.Fatal("native live controls changed when range unavailable")
	}
	live := reviewFeedback{Target: "saved", Threads: map[string]string{}}
	encoded, err := json.Marshal(live)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"snapshot":""`) {
		t.Fatalf("live empty snapshot field omitted: %s", encoded)
	}
	readonly, err := json.Marshal(live.readingResponse())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(readonly), `"snapshot"`) {
		t.Fatalf("readonly response retained visitor snapshot: %s", readonly)
	}
}

func nativeSavedReviewStates(t *testing.T, root, repo string) []CapturedReviewState {
	t.Helper()
	document := mustSelectedDocument(t, root)
	detector := reviewstate.NewLandings(repo)
	var states []CapturedReviewState
	for _, review := range document.Reviews {
		states = append(states, CapturedReviewState{ID: review.ID, State: detector.Detect(context.Background(), review)})
	}
	return states
}
