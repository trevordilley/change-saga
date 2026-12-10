package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// This exercises the existing callback explicitly; it does not install or
// claim automatic retry scheduling. A mandatory font gates the parent. Native
// background SVG frames remain deferred, independently prepared child units.
func TestSharedReconcileDecksHostedPendingResourceRetry(t *testing.T) {
	selection, repo, nativeBody := sharedDecksFixture(t)
	if !bytes.Contains(nativeBody.Body.Bytes(), []byte("data-frame-src=")) {
		t.Fatal("native fixture lacks deferred frame")
	}
	client := newHostedPublishClient()
	productCalls, parentRenders, peers, visualResources := 0, 0, 0, 0
	ctx := context.WithValue(t.Context(), sharedNativeCaptureHooksKey{}, &sharedNativeCaptureHooks{product: func(context.Context, SelectedSnapshot, SurfaceRequest, *relatedReviewIndex) (ProductPageContent, error) {
		productCalls++
		return ProductPageContent{}, fmt.Errorf("unrelated product must not gate deck resources")
	}})
	stop := errors.New("native parent and independent deferred visual accepted")
	err := ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
		facts, err := captureSelectedNativeFacts(ctx, selected)
		if err != nil {
			return err
		}
		if err = bindSelectedNativeFacts(&selected, &facts); err != nil {
			return err
		}
		store, err := fragmentcache.Open(t.TempDir(), selected.View.Owner)
		if err != nil {
			return err
		}
		key, err := selected.View.Snapshot.Key()
		if err != nil {
			return err
		}
		return withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, producer SurfaceProducer, catalog ReadSurfaceCatalog) error {
			n := producer.(*selectedNativeCatalog)
			p := SurfacePreparer{Producer: producer, Store: store}
			runtime, err := newSharedHostedRuntime(ctx, selected.View, n, p, fragmentcache.SharedOptions{UploadBucket: "test-bucket"}, client)
			if err != nil {
				return err
			}
			traceReady := func(label string, spec SurfaceSpec, result PrepareResult) error {
				_, _, _, deliveryErr := runtime.deliveryUnits(ctx, spec, result)
				if err := runtime.unitReady(ctx, selected.View, spec, result); err != nil {
					stage := "after deliveryUnits: fonts/packages/Ready"
					if deliveryErr != nil {
						stage = "deliveryUnits"
					}
					return fmt.Errorf("%s path=%s stage=%s: %w", label, spec.LogicalPath, stage, err)
				}
				return nil
			}

			n.selectSurface = runtime.selectSurface
			ctx = context.WithValue(ctx, surfaceRenderObserverKey{}, func(event surfaceRenderEvent) {
				if event.Path == "/decks" {
					parentRenders++
				}
			})
			var fontSpec, visualSpec SurfaceSpec
			var fontResult PrepareResult
			var parentReadyBody []byte
			parentReceipt, visualReceipt := "", ""
			homeReady, parentReady := false, false
			receiptKey := func(request SurfaceRequest) (string, error) {
				d, e := runtime.declaration(ctx, request)
				if e != nil {
					return "", e
				}
				return sharedHostedRuntimeKey(d.Declaration.Route.ReceiptURL)
			}
			return catalog.EnumerateReadSurfaces(ctx, selected.View, func(surface CatalogSurface) error {
				if surface.Request.Kind != SurfaceAsset && surface.Request.Kind != SurfaceVisual && surface.Request.Kind != SurfaceDeprecationRead && surface.Request.LogicalPath != "/decks" && !(surface.Request.Kind == SurfacePageShell && surface.Request.LogicalPath == "/") {
					return nil
				}
				spec, e := producer.DescribeSurface(ctx, selected.View, surface.Request)
				if e != nil {
					return e
				}
				checkCtx, completedChecks := p.withSurfaceInputs(ctx)
				if e = selectedNativeChecks(checkCtx, spec); e != nil {
					return e
				}
				checks, e := completedChecks()
				if e != nil {
					return e
				}
				result, e := p.PrepareSurface(ctx, spec)
				if e != nil {
					return e
				}
				result.preparedInputs = append(checks, result.preparedInputs...)
				if _, e = p.EnsurePersist(ctx, key, result); e != nil {
					return fmt.Errorf("normal EnsurePersist %s: %w", spec.LogicalPath, e)
				}
				if result.Asset != nil && result.Asset.Provenance == AssetNativeFont && fontSpec.Kind == "" {
					fontSpec = spec
					fontResult = result
				}
				if spec.Kind == SurfacePageShell && spec.LogicalPath == "/" {
					if e = traceReady("normal callback", spec, result); e != nil {
						return e
					}
					if homeReady {
						return nil
					} // GC the real font once, after initial Full HOME only.
					if spec.Representation != RepresentationFull {
						return fmt.Errorf("initial HOME was not native Full")
					}
					homeReady = true
					if fontSpec.Kind == "" {
						return fmt.Errorf("HOME fixture lacks actual native font")
					}
					// Model normal-store GC of one actual mandatory prerequisite after HOME
					// acceptance. Restore only through original-owner EnsurePersist below.
					descriptor := filepath.Join(store.Root(), "descriptors", strings.TrimPrefix(string(fontSpec.InputFingerprint), "input:v1:sha256:")+".json")
					if e = os.Remove(descriptor); e != nil {
						return e
					}
					if _, e = runtime.completed(ctx, fontSpec); !errors.Is(e, ErrSurfaceNotCompleted) {
						return fmt.Errorf("font was not actually withheld: %v", e)
					}
					return nil
				}
				if spec.LogicalPath == "/decks" {
					if !homeReady {
						return fmt.Errorf("deck preceded actual HOME hosted Ready")
					}
					if !bytes.Equal(result.Body, nativeBody.Body.Bytes()) {
						return fmt.Errorf("native deck bytes changed")
					}
					parentReceipt, e = receiptKey(spec.SurfaceRequest)
					if e != nil {
						return e
					}
					if e = traceReady("normal callback", spec, result); !errors.Is(e, ErrSurfaceNotCompleted) {
						return fmt.Errorf("missing mandatory native font must leave parent pending: %v", e)
					}
					if _, ok := client.objects[parentReceipt]; ok {
						return fmt.Errorf("missing mandatory font falsely advertised parent Ready")
					}
					if _, e = p.EnsurePersist(ctx, key, fontResult); e != nil {
						return fmt.Errorf("font restore EnsurePersist: %w", e)
					}
					cached, e := runtime.completed(ctx, spec)
					if e != nil {
						return fmt.Errorf("parent cache after font restore: %w", e)
					}
					if e = traceReady("parent cached retry", spec, cached); e != nil {
						return e
					}
					record, ok := client.objects[parentReceipt]
					if !ok {
						return fmt.Errorf("font release retry lacks actual parent Ready")
					}
					parentReadyBody = bytes.Clone(record.body)
					var ready SharedHostedReadyReceipt
					if e = json.Unmarshal(record.body, &ready); e != nil {
						return e
					}
					if ready.Key != "native-async /decks" || ready.Context != key {
						return fmt.Errorf("foreign parent Ready")
					}
					parentFound, fontFound := false, false
					for _, entry := range ready.Entries {
						if strings.HasPrefix(entry.Request.Path, "/f/") {
							return fmt.Errorf("deferred visual was promoted into mandatory parent closure")
						}
						if entry.ExpectedInput == fontSpec.InputFingerprint {
							fontFound = true
						}
						if entry.Key == ready.Key {
							parentFound = true
							path, e := sharedHostedRuntimeKey(entry.ObjectURL)
							if e != nil {
								return e
							}
							raw := client.objects[path]
							if raw.media != "application/octet-stream" || !bytes.Equal(raw.body, nativeBody.Body.Bytes()) || entry.ExpectedInput != spec.InputFingerprint || entry.Descriptor.Output != result.OutputDigest || entry.Response.MediaType != result.MediaType || entry.Response.Status != result.Status {
								return fmt.Errorf("Ready changed exact native deck bytes/identity/envelope")
							}
						}
					}
					for _, resource := range ready.Resources {
						if strings.HasPrefix(resource.ResourceURL, "/f/") {
							return fmt.Errorf("parent included deferred SVG resource")
						}
					}
					if !parentFound || !fontFound || parentRenders != 1 {
						return fmt.Errorf("parent Ready omitted mandatory font or rerendered")
					}
					parentReady = true
					return nil
				}
				if spec.Kind == SurfaceDeprecationRead {
					peers++
				}
				if e = traceReady("normal callback", spec, result); e != nil && !errors.Is(e, ErrSurfaceNotCompleted) {
					return e
				}
				if result.Asset != nil && strings.HasPrefix(result.Asset.ResourceURL, "/f/") && result.MediaType == "image/svg+xml" && spec.CanonicalArgs.(AssetArgs).Scheme == "" {
					if !parentReady {
						return fmt.Errorf("deferred frame gated actual parent Ready")
					}
					if !bytes.Contains(result.Body, []byte("<svg")) {
						return fmt.Errorf("not an actual native SVG")
					}
					logical, e := NativeStaticRequest(spec.SurfaceRequest)
					if e != nil {
						return e
					}
					response := httptest.NewRecorder()
					newMux(&app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t)}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, logical.Path+"?"+logical.Query.Encode(), nil))
					if response.Code != 200 || !bytes.Equal(result.Body, response.Body.Bytes()) || response.Header().Get("Content-Type") != result.MediaType {
						return fmt.Errorf("actual SVG bytes/MIME changed")
					}
					visualSpec = spec
					visualReceipt, e = receiptKey(spec.SurfaceRequest)
					if e != nil {
						return e
					}
				}
				if visualReceipt == "" {
					return nil
				}
				cached, e := runtime.completed(ctx, visualSpec)
				if e != nil {
					return fmt.Errorf("deferred child cache: %w", e)
				}
				e = traceReady("deferred child cached retry", visualSpec, cached)
				if errors.Is(e, ErrSurfaceNotCompleted) {
					return nil
				}
				if e != nil {
					return e
				}
				record, ok := client.objects[visualReceipt]
				if !ok {
					return fmt.Errorf("deferred child retry lacks actual Ready")
				}
				var ready SharedHostedReadyReceipt
				if e = json.Unmarshal(record.body, &ready); e != nil {
					return e
				}
				childFound := false
				visualResources = 0 // Count this verified receipt, not repeated explicit retry checks.
				for _, entry := range ready.Entries {
					if entry.Key == ready.Key {
						childFound = true
						if entry.ExpectedInput != visualSpec.InputFingerprint || entry.Descriptor.Output != cached.OutputDigest || entry.Response.MediaType != "image/svg+xml" || entry.AssetPayload == nil || !bytes.Equal(entry.AssetPayload.Bytes, cached.Body) {
							return fmt.Errorf("deferred SVG Ready changed native receipt/inert bytes")
						}
					}
					for _, resource := range ready.Resources {
						if resource.NativeInput == entry.ExpectedInput && strings.HasPrefix(resource.ResourceURL, "/f/") {
							path, e := sharedHostedRuntimeKey(resource.Path)
							if e != nil {
								return e
							}
							artifact, ok := client.objects[path]
							if !ok || artifact.media != "image/svg+xml" || len(artifact.body) == 0 || fragmentcache.DigestOutput(artifact.body) != resource.Output {
								return fmt.Errorf("actual SVG package MIME/digest not accepted before child Ready")
							}
							visualResources++
						}
					}
				}
				if !childFound || visualResources == 0 || parentRenders != 1 || !bytes.Equal(client.objects[parentReceipt].body, parentReadyBody) {
					return fmt.Errorf("deferred child lost resource closure or mutated/rerendered parent: child=%v resources=%d renders=%d unchanged=%v", childFound, visualResources, parentRenders, bytes.Equal(client.objects[parentReceipt].body, parentReadyBody))
				}
				// An independent child can be Ready before its lazy peer read.
				// Continue the unchanged traversal until the real peer is also
				// processed; never claim it ready solely from the child receipt.
				if peers == 0 {
					return nil
				}
				return stop
			})
		})
	})
	if !errors.Is(err, stop) {
		t.Fatal("hosted deck resource boundary", err)
	}
	if productCalls != 0 {
		t.Fatal("unrelated product capture gated independent parent/child", productCalls)
	}
	t.Logf("HOME Ready -> real font GC leaves deck pending -> original-owner font restore + explicit cached retry accepts exact parent; independent deferred SVG Ready has %d actual resources, peers=%d, parent renders=%d, unrelated product captures=%d", visualResources, peers, parentRenders, productCalls)
}
