package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/prepdiag"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestNativeFrontierMinIOConvergenceAcceptance(t *testing.T) {
	out := hostedMinIOGuard(t)
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Minute)
	defer cancel()
	a, _, _ := watchNarrativeFixture(t)
	const stories = 24
	for i := 0; i < stories; i++ {
		id := fmt.Sprintf("generated-%02d", i)
		if _, err := requirements.AddStory(a.root, "capture", requirements.AddStoryInput{Feature: "core", ID: id, Title: "Generated story " + id, Statement: "As a reader I can open " + id, AcceptanceCriteria: []requirements.Criterion{{ID: "check-a", Statement: "First criterion for " + id}, {ID: "check-b", Statement: "Second criterion for " + id}, {ID: "check-c", Statement: "Third criterion for " + id}}}); err != nil {
			t.Fatal(err)
		}
	}
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "Branched native progressive acceptance")
	a.shared = fragmentcache.SharedOptions{UploadBucket: "change-saga-local-objects", UploadRegion: "us-east-1"}
	now := time.Now()
	state := &sharedReconcileState{now: func() time.Time { return now }}
	events := map[string]int{}
	renders := 0
	ready := map[string]int{}
	firstReady := map[string]time.Duration{}
	started := time.Now()
	ctx = context.WithValue(ctx, nativeAcquisitionObserverKey{}, func(event string) { events[event]++ })
	ctx = context.WithValue(ctx, surfaceRenderObserverKey{}, func(surfaceRenderEvent) { renders++ })
	var runtime *sharedHostedRuntime
	a.sharedWatch = &sharedWatchHooks{
		publish: func(ctx context.Context, c fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
			unit, err := fragmentcache.NewSharedPublishUnit(c, d, b)
			if err != nil {
				return err
			}
			return unit.Publish(ctx, a.shared, nil)
		},
		publishDiscovery: func(ctx context.Context, unit *fragmentcache.SharedDiscoveryUnit) error {
			return unit.Publish(ctx, a.shared, nil)
		},
		hosted: func(ctx context.Context, v CapturedViewContext, n *selectedNativeCatalog, p SurfacePreparer) (*sharedHostedRuntime, error) {
			var err error
			runtime, err = newSharedHostedRuntime(ctx, v, n, p, a.shared, nil)
			return runtime, err
		},
		unitReady: func(_ context.Context, _ CapturedViewContext, spec SurfaceSpec, _ PrepareResult) error {
			ready[spec.canonicalRequest]++
			return nil
		},
	}
	selection := watchObserved(t, a)
	var passes []map[string]any
	for pass := 0; pass < 32; pass++ {
		call := context.WithValue(ctx, sharedReconcileContextKey{}, state)
		before := time.Now()
		renderBefore := renders
		err := a.prepareSharedSelection(call, selection)
		state.finish(err)
		if err != nil && !errors.Is(err, errSharedReconcileYield) {
			t.Fatalf("pass %d: %v", pass, err)
		}
		if state.attemptCount() > sharedReconcileUnits {
			t.Fatal("increased pass bound")
		}
		if runtime == nil || state.frontier == nil {
			t.Fatal("native runtime/frontier missing")
		}
		status := state.frontier.status()
		passes = append(passes, map[string]any{"pass": pass, "elapsed_ms": time.Since(before).Milliseconds(), "attempts": state.attemptCount(), "renders": renders - renderBefore, "discovery": status})
		targets := []SurfaceRequest{
			PageShellRequest(DirectoryPageRequest("/", ""), RepresentationFull, PageStaticReadOnly),
			PageShellRequest(ProductPageRequest(ProductPageArgs{Kind: DirectoryFeature, ID: "core"}), RepresentationFull, PageStaticReadOnly),
			PageShellRequest(ProductPageRequest(ProductPageArgs{Kind: DirectoryStory, ID: "generated-00"}), RepresentationFull, PageStaticReadOnly),
			PageShellRequest(ProductPageRequest(ProductPageArgs{Kind: DirectoryCriterion, ID: "generated-00", CriterionID: "check-a"}), RepresentationFull, PageStaticReadOnly),
			PageShellRequest(ProductPageRequest(ProductPageArgs{Kind: DirectoryCriterion, ID: "generated-23", CriterionID: "check-c"}), RepresentationFull, PageStaticReadOnly),
		}
		for _, request := range targets {
			if _, ok := firstReady[request.LogicalPath]; ok {
				continue
			}
			declaration, err := runtime.declaration(ctx, request)
			if err != nil {
				t.Fatal(err)
			}
			body, _, code, err := hostedMinIOGet(ctx, declaration.Declaration.Route.ReceiptURL)
			if err != nil {
				t.Fatal(err)
			}
			if code == 404 {
				continue
			}
			if code != 200 {
				t.Fatal("unexpected receipt response", code)
			}
			var receipt SharedHostedReadyReceipt
			if err = json.Unmarshal(body, &receipt); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, entry := range receipt.Entries {
				if entry.Key == receipt.Key && entry.Descriptor.Output.Validate() == nil && entry.ExpectedInput == entry.Descriptor.Input {
					found = true
				}
			}
			if !found {
				t.Fatal("published readiness omitted native descriptor")
			}
			firstReady[request.LogicalPath] = time.Since(started)
		}
		hostedMinIOWrite(t, out, "progress.json", map[string]any{"stories": stories, "criteria": stories * 3, "passes": passes, "native_facts": events, "renders": renders, "base": runtime.projection.Requests.Config.BasePath})
		t.Logf("pass=%d native=%+v attempts=%d added_renders=%d elapsed=%s", pass, status, state.attemptCount(), renders-renderBefore, time.Since(before))
		if status.Enumerated && status.Queued+status.Failed+status.Waiting == 0 {
			hostedMinIOWrite(t, out, "complete.json", map[string]any{"stories": stories, "criteria": stories * 3, "passes": passes, "native_facts": events, "renders": renders, "base": runtime.projection.Requests.Config.BasePath, "elapsed_ms": time.Since(started).Milliseconds(), "first_ready": firstReady})
			return
		}
		if pass == 1 {
			// Drop process-local bookkeeping; next pass reloads only normal private
			// checkpoints and independently reacquires native owners/expected inputs.
			state = &sharedReconcileState{now: func() time.Time { return now }}
		}
		now = now.Add(time.Hour)
	}
	_ = os.WriteFile(filepath.Join(out, "incomplete"), []byte("bounded acceptance did not converge"), 0600)
	t.Fatal("native frontier did not converge within 32 unchanged 64-unit passes")
}

func TestNativeFrontierMinIODeckFirstUseAcceptance(t *testing.T) {
	out := hostedMinIOGuard(t)
	selection, repo, _ := sharedDecksFixture(t)
	a := &app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t), shared: fragmentcache.SharedOptions{UploadBucket: "change-saga-local-objects", UploadRegion: "us-east-1"}}
	now := time.Now()
	state := &sharedReconcileState{now: func() time.Time { return now }}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	// Separate native acquisition, discovery, render, persistence and SDK work
	// in the cold SVG fixture; the generated-story convergence has its own scope.
	t.Setenv("CHANGE_SAGA_PREP_DIAGNOSTIC", filepath.Join(out, "cold-deck"))
	trace := prepdiag.NewFromEnv()
	ctx = prepdiag.With(ctx, trace)
	renderKinds := map[string]int{}
	factEvents := map[string]int{}
	ctx = context.WithValue(ctx, surfaceRenderObserverKey{}, func(e surfaceRenderEvent) { renderKinds[e.Kind]++ })
	ctx = context.WithValue(ctx, nativeAcquisitionObserverKey{}, func(event string) { factEvents[event]++ })
	defer func() { trace.SetLedger(state.diagnosticLedger()); trace.Write("fixture-complete") }()
	var runtime *sharedHostedRuntime
	var asset SharedHostedUnit
	a.sharedWatch = &sharedWatchHooks{
		publish: func(ctx context.Context, c fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
			unit, err := fragmentcache.NewSharedPublishUnit(c, d, b)
			if err != nil {
				return err
			}
			return unit.Publish(ctx, a.shared, nil)
		},
		publishDiscovery: func(ctx context.Context, unit *fragmentcache.SharedDiscoveryUnit) error {
			return unit.Publish(ctx, a.shared, nil)
		},
		hosted: func(ctx context.Context, v CapturedViewContext, n *selectedNativeCatalog, p SurfacePreparer) (*sharedHostedRuntime, error) {
			var err error
			runtime, err = newSharedHostedRuntime(ctx, v, n, p, a.shared, nil)
			return runtime, err
		},
		unitReady: func(_ context.Context, _ CapturedViewContext, spec SurfaceSpec, result PrepareResult) error {
			if result.Asset != nil && result.MediaType == "image/svg+xml" && strings.HasPrefix(result.Asset.ResourceURL, "/f/") && spec.CanonicalArgs.(AssetArgs).Scheme == "" {
				asset = SharedHostedUnit{spec, result}
			}
			return nil
		},
	}
	start := time.Now()
	var firstReady map[string]any
	for pass := 0; pass < 8; pass++ {
		call := context.WithValue(ctx, sharedReconcileContextKey{}, state)
		err := a.prepareSharedSelection(call, selection)
		state.finish(err)
		hostedMinIOWrite(t, out, "deck-counts.json", map[string]any{"scope": "cold native SVG fixture across bounded passes", "render_kinds": renderKinds, "native_facts": factEvents})
		if state.frontier != nil {
			hostedMinIOWrite(t, out, "deck-progress.json", state.frontier.graph.Snapshot())
		}
		if err != nil && !errors.Is(err, errSharedReconcileYield) && !errors.Is(err, ErrSurfaceNotCompleted) {
			t.Fatal(err)
		}
		if asset.Result.OutputDigest != "" {
			declaration, err := runtime.declaration(ctx, asset.Spec.SurfaceRequest)
			if err != nil {
				t.Fatal(err)
			}
			body, _, status, err := hostedMinIOGet(ctx, declaration.Declaration.Route.ReceiptURL)
			if err != nil {
				t.Fatal(err)
			}
			if status == 200 {
				var receipt SharedHostedReadyReceipt
				if err = json.Unmarshal(body, &receipt); err != nil {
					t.Fatal(err)
				}
				matched := false
				for _, entry := range receipt.Entries {
					if entry.ExpectedInput == asset.Spec.InputFingerprint && entry.Descriptor.Output == asset.Result.OutputDigest {
						matched = true
					}
				}
				if !matched {
					t.Fatal("native SVG receipt changed its input/output")
				}
				if firstReady == nil {
					if pass > 1 {
						t.Fatal("owned first-presentation resource waited beyond two bounded fixture passes")
					}
					firstReady = map[string]any{"base": runtime.projection.Requests.Config.BasePath, "target": saga.SlideTarget("visual", "change"), "passes": pass + 1, "elapsed_ms": time.Since(start).Milliseconds(), "discovery": state.frontier.status(), "native_input": asset.Spec.InputFingerprint, "native_output": asset.Result.OutputDigest}
					hostedMinIOWrite(t, out, "deck-first-ready.json", firstReady)
				}
				status := state.frontier.status()
				if status.Enumerated && status.Queued+status.Waiting+status.Failed == 0 {
					hostedMinIOWrite(t, out, "deck-complete.json", map[string]any{"base": runtime.projection.Requests.Config.BasePath, "target": saga.SlideTarget("visual", "change"), "passes": pass + 1, "elapsed_ms": time.Since(start).Milliseconds(), "discovery": status, "first_ready": firstReady})

					return
				}
			}
			if status != 404 && status != 200 {
				t.Fatal("unexpected native frame receipt", status)
			}
		}
		now = now.Add(time.Hour)
	}
	t.Fatal("native deck frontier did not settle within eight bounded passes")
}
