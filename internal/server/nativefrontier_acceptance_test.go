package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
)

func TestNativeFrontierMinIOConvergenceAcceptance(t *testing.T) {
	out := hostedMinIOGuard(t)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Minute)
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
