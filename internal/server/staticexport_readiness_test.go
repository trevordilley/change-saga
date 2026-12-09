package server

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type staticExportPendingNative struct {
	AssetSurfaceProducer
	ready          atomic.Bool
	renders, waits atomic.Int32
	started        chan struct{}
	release        chan struct{}
	fail           bool
	noReadiness    bool
	settled        SurfaceSpec
}

func (p *staticExportPendingNative) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	p.renders.Add(1)
	if p.ready.Load() {
		if p.fail {
			return SurfaceResponse{Completion: SurfaceFailed, Status: 500, MediaType: "text/plain", Body: []byte("transient native failure")}, nil
		}
		return p.AssetSurfaceProducer.RenderSurface(ctx, spec)
	}
	response := SurfaceResponse{Completion: SurfacePending, Status: 202, MediaType: "text/plain", Body: []byte("native loading")}
	if !p.noReadiness {
		response.Readiness = p
	}
	return response, nil
}
func (p *staticExportPendingNative) AwaitSurface(ctx context.Context) (SurfaceSpec, error) {
	p.waits.Add(1)
	select {
	case p.started <- struct{}{}:
	case <-ctx.Done():
		return SurfaceSpec{}, ctx.Err()
	}
	select {
	case <-p.release:
		p.ready.Store(true)
		return p.settled, nil
	case <-ctx.Done():
		return SurfaceSpec{}, ctx.Err()
	}
}

func TestStaticExportBatchNativeReadiness(t *testing.T) {
	for _, mode := range []string{"ready", "cancel", "transient500", "input-drift", "selector-drift", "no-readiness"} {
		t.Run(mode, func(t *testing.T) {
			captured, preparer := staticExportBatchFixture(t, 1, &staticExportBatchProbe{})
			selector := captured.Registry.registered[0]
			registration := captured.Registry.specs[selector]
			original := registration.spec
			producer := &staticExportPendingNative{started: make(chan struct{}, 1), release: make(chan struct{}), settled: original, fail: mode == "transient500", noReadiness: mode == "no-readiness"}
			if mode == "input-drift" {
				inputs := original.OwnedInputs.(AssetSurfaceInputs)
				inputs.Bytes = []byte("different settled native input")
				var err error
				producer.settled, err = NewSurfaceSpec(original.SurfaceRequest, inputs, original.Renderer, original.Dependencies)
				if err != nil {
					t.Fatal(err)
				}
			}
			if mode == "selector-drift" {
				producer.settled.SurfaceRequest.LogicalPath = "/assets/different.png"
			}
			registration.producer = producer
			registration.discoveries = []staticDependencyProvider{{spec: original, producer: producer}}
			captured.Registry.specs[selector] = registration
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			type outcome struct {
				ready    map[string]PrepareResult
				manifest StaticManifest
				err      error
			}
			done := make(chan outcome, 1)
			go func() {
				ready, _, err := prepareStaticExportBatch(ctx, captured, preparer)
				if err != nil {
					done <- outcome{err: err}
					return
				}
				manifest, err := captured.Prepare(ctx, preparer)
				done <- outcome{ready: ready, manifest: manifest, err: err}
			}()
			if mode != "no-readiness" {
				select {
				case <-producer.started:
				case <-time.After(5 * time.Second):
					t.Fatal("batch did not await native readiness")
				}
				select {
				case result := <-done:
					t.Fatal("pending native result completed batch", result.err)
				default:
				}
				assertSurfaceUnpublished(t, preparer, original)
				if mode == "cancel" {
					cancel()
				} else {
					close(producer.release)
				}
			}
			var result outcome
			select {
			case result = <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("native readiness workers were not joined")
			}
			wantWaits := int32(1)
			if mode == "no-readiness" {
				wantWaits = 0
			}
			if producer.waits.Load() != wantWaits {
				t.Fatal("native readiness awaited repeatedly", producer.waits.Load())
			}
			if mode != "ready" {
				if result.err == nil || result.manifest.Version != 0 || len(result.ready) != 0 {
					t.Fatal("unsettled native read produced successful manifest", result)
				}
				if mode == "cancel" && !errors.Is(result.err, context.Canceled) {
					t.Fatal("native cancellation lost", result.err)
				}
				if strings.HasSuffix(mode, "-drift") && !strings.Contains(result.err.Error(), "frozen export expectation") {
					t.Fatal("frozen native input drift not identified", result.err)
				}
				if mode == "no-readiness" && !errors.Is(result.err, ErrSurfaceNotCompleted) {
					t.Fatal("pending without native readiness did not fail closed", result.err)
				}
				assertSurfaceUnpublished(t, preparer, original)
				if _, hit := preparer.Store.Lookup(producer.settled.InputFingerprint, producer.settled.Surface, producer.settled.Renderer); hit {
					t.Fatal("drift/error result was published")
				}
				return
			}
			if result.err != nil || result.manifest.Version != 1 || len(result.manifest.Objects) != 1 {
				t.Fatal("same-spec native readiness did not finish closure", result.err)
			}
			ready := result.ready[selector]
			if ready.Status != 200 || ready.Completion != SurfaceCompleted || string(ready.Body) != "owned image 0" || producer.renders.Load() != 2 {
				t.Fatal("batch retained provisional bytes/status", ready.Status, string(ready.Body), producer.renders.Load())
			}
			if ready.descriptor.Input != original.InputFingerprint || ready.descriptor.Surface != original.Surface || ready.descriptor.Renderer != original.Renderer {
				t.Fatal("settled native descriptor escaped frozen selection")
			}
			if ready.descriptor.Status != 0 && ready.descriptor.Status != 200 {
				t.Fatal("manifest retained transient HTTP status")
			}
			if _, hit := preparer.Store.Lookup(original.InputFingerprint, original.Surface, original.Renderer); !hit {
				t.Fatal("ready normal native object not persisted")
			}
		})
	}
}
