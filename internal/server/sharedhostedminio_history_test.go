package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// The first typed history need is intercepted before its normal owner is
// acquired or Describe can read an old tree. This does not reorder the catalog:
// HOME must already have reached actual MinIO through the default nil SDK.
func TestSharedHostedMinIOHOMEBeforeHeldHistory(t *testing.T) {
	out := hostedMinIOGuard(t)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	a, _, _ := watchNarrativeFixture(t)
	a.shared = fragmentcache.SharedOptions{UploadBucket: "change-saga-local-objects", UploadRegion: "us-east-1"}
	selection := watchObserved(t, a)
	selection.Repository = fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/app.git"}
	selection.SourceNamespace = selection.Repository
	held := make(chan SurfaceRequest, 1)
	var once atomic.Bool
	var mu sync.Mutex
	var runtime *sharedHostedRuntime
	var homes []hostedMinIONative
	a.sharedWatch = &sharedWatchHooks{
		// The normal shared publisher is intentionally not overridden.
		hosted: func(ctx context.Context, v CapturedViewContext, n *selectedNativeCatalog, p SurfacePreparer) (*sharedHostedRuntime, error) {
			r, e := newSharedHostedRuntime(ctx, v, n, p, a.shared, nil)
			if e == nil {
				mu.Lock()
				runtime = r
				mu.Unlock()
			}
			return r, e
		},
		selectSurface: func(ctx context.Context, _ CapturedViewContext, s CatalogSurface) error {
			if s.Request.Kind == SurfaceHistory && s.Request.LogicalPath == "/api/history" && once.CompareAndSwap(false, true) {
				held <- s.Request
				<-ctx.Done()
				return ctx.Err()
			}
			return nil
		},
		unitReady: func(_ context.Context, _ CapturedViewContext, s SurfaceSpec, r PrepareResult) error {
			if s.Kind != SurfacePageShell || s.LogicalPath != "/" {
				return nil
			}
			request, e := NativeStaticRequest(s.SurfaceRequest)
			if e != nil {
				return e
			}
			mu.Lock()
			homes = append(homes, hostedMinIONative{s, r, request, *r.descriptor, bytes.Clone(r.Body), r.Status, r.MediaType, append([]fragmentcache.Header{}, r.Headers...)})
			mu.Unlock()
			return nil
		},
	}
	done := make(chan error, 1)
	go func() { done <- a.prepareSharedSelection(ctx, selection) }()
	// Always reap the one owned preparation call, including a missing HOME. Any
	// real shared failure remains visible; cancellation is never a blanket pass.
	defer func() {
		cancel()
		select {
		case e := <-done:
			hostedMinIOWrite(t, out, "history-worker-result.json", map[string]any{"error": fmt.Sprint(e), "onlyCancellation": hostedMinIOOnlyCancellation(e)})
			if !hostedMinIOOnlyCancellation(e) {
				t.Errorf("native held-history run retained non-cancellation failure: %v", e)
			}
		case <-time.After(10 * time.Second):
			t.Error("owned native history worker did not stop")
		}
	}()
	var request SurfaceRequest
	select {
	case request = <-held:
	case e := <-done:
		done <- e
		t.Fatalf("native worker exited before first history admission: %v", e)
	case <-ctx.Done():
		t.Fatal("native history admission deadline", ctx.Err())
	}
	mu.Lock()
	r := runtime
	nativeHomes := append([]hostedMinIONative{}, homes...)
	mu.Unlock()
	if r == nil {
		t.Fatal("production runtime missing before first native history admission")
	}
	fixture := hostedMinIOFixture{r.projection.Requests.Config.BasePath, string(r.projection.Context), selection.SagaRevision, "/api/history", nativeHomes}
	hostedMinIOWrite(t, out, "initial.json", fixture)
	body, media, status, e := hostedMinIOGet(ctx, fixture.Base)
	selector, _ := request.canonical()
	hostedMinIOWrite(t, out, "history-held.json", map[string]any{"sourceCommit": selection.SagaRevision, "context": fixture.Context, "base": fixture.Base, "heldNativeSelector": string(selector), "heldBeforeAcquireAndDescribe": true, "homeStatus": status, "homeMedia": media, "homeNativeUnits": len(nativeHomes), "homeTransportError": fmt.Sprint(e), "homeBody": body})
	if e != nil || status != 200 {
		t.Fatalf("HOME unavailable before first held history owner: HTTP %d err=%v selector=%s", status, e, selector)
	}
	for _, artifact := range r.projection.Artifacts() {
		actual, media, status, e := hostedMinIOGet(ctx, artifact.Path)
		if e != nil || status != 200 || media != artifact.Result.MediaType || !bytes.Equal(actual, artifact.Result.Body) {
			t.Fatalf("mandatory native HOME bootstrap differs before history: %s HTTP%d media=%s err=%v", artifact.Path, status, media, e)
		}
	}
	hostedMinIOVerifyNative(t, ctx, r, nativeHomes, "/")
	// Browser sees only the existing storage gateway while the actual history
	// owner remains held. It cannot cause history acquisition through a backend.
	node := exec.CommandContext(ctx, "node", "sharedhostedminio_probe.mjs", out, "history-home")
	node.Env = os.Environ()
	node.Cancel = func() error { return node.Process.Signal(os.Interrupt) }
	node.WaitDelay = 8 * time.Second
	log, e := os.Create(filepath.Join(out, "browser.log"))
	if e != nil {
		t.Fatal(e)
	}
	defer log.Close()
	node.Stdout = log
	node.Stderr = log
	if e = node.Run(); e != nil {
		t.Fatalf("actual HOME-before-held-history browser: %v", e)
	}
	t.Logf("native HOME browsed before first history acquisition/Describe; source=%s context=%s", selection.SagaRevision, fixture.Context)
}

func hostedMinIOOnlyCancellation(err error) bool {
	if err == nil {
		return false
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		children := joined.Unwrap()
		if len(children) == 0 {
			return false
		}
		for _, child := range children {
			if !hostedMinIOOnlyCancellation(child) {
				return false
			}
		}
		return true
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		return hostedMinIOOnlyCancellation(wrapped.Unwrap())
	}
	return errors.Is(err, context.Canceled)
}
