package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

type hostedRuntimeNoRender struct{ renders *int }

func (hostedRuntimeNoRender) DescribeSurface(context.Context, CapturedViewContext, SurfaceRequest) (SurfaceSpec, error) {
	return SurfaceSpec{}, errors.New("runtime delivery cannot acquire native inputs")
}
func (p hostedRuntimeNoRender) RenderSurface(context.Context, SurfaceSpec) (SurfaceResponse, error) {
	*p.renders++
	return SurfaceResponse{}, errors.New("runtime delivery cannot render native bodies")
}
func (hostedRuntimeNoRender) DiscoverReadDependencies(context.Context, SurfaceSpec, []byte) ([]SurfaceRequest, error) {
	return nil, nil
}

func TestSharedHostedRuntimeBootstrapAndIndependentReadyUnits(t *testing.T) {
	f := newSharedHostedFixture(t)
	key, err := f.Context.Key()
	if err != nil {
		t.Fatal(err)
	}
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: f.Root})
	if err != nil {
		t.Fatal(err)
	}
	registry := NewStaticRouteRegistry()
	inventory := &AssetInventory{Assets: []CapturedAsset{}, FontPackages: map[string]StaticFontPackage{}}
	renders := 0
	for _, unit := range f.Units {
		if err := registry.Register(unit.Spec, hostedRuntimeNoRender{&renders}); err != nil {
			t.Fatal(err)
		}
		if inputs, ok := unit.Spec.OwnedInputs.(AssetSurfaceInputs); ok {
			inventory.Assets = append(inventory.Assets, CapturedAsset{Request: unit.Spec.SurfaceRequest, Inputs: inputs, ResourceURL: inputs.ResourceURL})
		}
		if unit.Spec.LogicalPath == "/plans/work" {
			continue
		}
		if _, err = (SurfacePreparer{Store: store}).EnsurePersist(t.Context(), key, unit.Result); err != nil {
			t.Fatal(err)
		}
	}
	native := &selectedNativeCatalog{capture: &staticCapture{registry: registry}, assets: inventory}
	client := newHostedPublishClient()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	view := CapturedViewContext{Snapshot: f.Context, Owner: fragmentcache.CacheOwner{SagaRoot: f.Root}}
	validations := 0
	validate := func(context.Context) error { validations++; return nil }
	runtime, err := newSharedHostedRuntime(ctx, view, native, SurfacePreparer{Store: store, ValidateContext: validate}, fragmentcache.SharedOptions{UploadBucket: "test-bucket"}, client)
	if err != nil {
		t.Fatal(err)
	}
	if validations != 1 {
		t.Fatal("detached bootstrap artifacts repeated native source acquisition instead of one pre-publication guard", validations)
	}
	if len(runtime.projection.Requests.Config.Entries) != 0 || len(runtime.projection.Requests.Config.Hosted.Routes) != 0 {
		t.Fatal("bootstrap pretended the incomplete graph had native outputs")
	}
	for _, artifact := range runtime.projection.Artifacts() {
		key, _ := sharedHostedRuntimeKey(artifact.Path)
		if !bytes.Equal(client.objects[key].body, artifact.Result.Body) {
			t.Fatal("bootstrap was not accepted independently", artifact.Path)
		}
	}
	held := f.Pages["/plans/work"][0]
	if err = runtime.selectSurface(ctx, view, CatalogSurface{Request: held.Spec.SurfaceRequest, Use: ReadSurfaceUtility}); err != nil {
		t.Fatal(err)
	}
	declaration, err := runtime.declaration(ctx, held.Spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	heldReadyKey, _ := sharedHostedRuntimeKey(declaration.Declaration.Route.ReceiptURL)
	if _, ok := client.objects[heldReadyKey]; ok {
		t.Fatal("selection declaration advertised an uncompleted native body")
	}
	for _, unit := range f.Pages["/plans"] {
		if err = runtime.unitReady(ctx, view, unit.Spec, unit.Result); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := client.objects[heldReadyKey]; ok {
		t.Fatal("unrelated ready page advertised the held route")
	}
	page := f.Pages["/plans"][0]
	readyDeclaration, err := runtime.declaration(ctx, page.Spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	readyKey, _ := sharedHostedRuntimeKey(readyDeclaration.Declaration.Route.ReceiptURL)
	var receipt SharedHostedReadyReceipt
	if err = json.Unmarshal(client.objects[readyKey].body, &receipt); err != nil || receipt.Key != readyDeclaration.Declaration.Route.Key {
		t.Fatal("ready route did not publish its exact native envelope", err)
	}
	for _, entry := range receipt.Entries {
		if entry.Key == receipt.Key {
			objectKey, _ := sharedHostedRuntimeKey(entry.ObjectURL)
			object := client.objects[objectKey]
			if object.media != "application/octet-stream" || !bytes.Equal(object.body, page.Result.Body) || entry.Response.MediaType != page.Result.MediaType {
				t.Fatal("native HTML container/native response envelope conflated")
			}
		}
	}
	// No output or input acquisition can be triggered by delivery's lookup.
	if _, err = runtime.completed(ctx, held.Spec); !errors.Is(err, ErrSurfaceNotCompleted) || renders != 0 {
		t.Fatal("missing held body rendered during delivery", err, renders)
	}
	if _, err = (SurfacePreparer{Store: store}).EnsurePersist(ctx, key, held.Result); err != nil {
		t.Fatal(err)
	}
	// A prerequisite failure must leave the original held receipt absent.
	for path := range client.objects {
		if strings.Contains(path, "/objects/") && client.objects[path].media == "text/css; charset=utf-8" {
			client.failKey = path
			break
		}
	}
	if client.failKey == "" {
		t.Fatal("fixture did not include actual native stylesheet delivery")
	}
	if err = runtime.unitReady(ctx, view, held.Spec, held.Result); err == nil {
		t.Fatal("failed mandatory stylesheet still advertised ready route")
	}
	if _, ok := client.objects[heldReadyKey]; ok {
		t.Fatal("receipt was published before prerequisite acceptance")
	}
	client.failKey = ""
	if err = runtime.unitReady(ctx, view, held.Spec, held.Result); err != nil {
		t.Fatal("same original declaration did not recover", err)
	}
	if _, ok := client.objects[heldReadyKey]; !ok || renders != 0 {
		t.Fatal("native cache-only recovery missing", renders)
	}
	denied := newHostedPublishClient()
	_, err = newSharedHostedRuntime(ctx, view, native, SurfacePreparer{Store: store, ValidateContext: func(context.Context) error { return errors.New("captured native facts changed") }}, fragmentcache.SharedOptions{UploadBucket: "test-bucket"}, denied)
	if err == nil || len(denied.objects) != 0 {
		t.Fatal("final native fact guard did not prevent origin advertisement", err, len(denied.objects))
	}
}

func TestSharedHostedRuntimeContextAndNativePrivateUnits(t *testing.T) {
	context := newSharedHostedFixture(t).Context
	base, objects, err := sharedHostedRuntimePaths(context)
	if err != nil {
		t.Fatal(err)
	}
	context.Snapshot.Commit = strings.Repeat("b", 40)
	newer, sameObjects, err := sharedHostedRuntimePaths(context)
	if err != nil || newer == base || objects != sameObjects {
		t.Fatal("context-specific launcher or shared raw object namespace lost", err)
	}
	for _, request := range []SurfaceRequest{PlanPageRequest(PlanPageArgs{}), {Kind: surfacePlanTaskEssay, LogicalPath: "/plans/work/tasks/first"}, PinnedCodeSurfaceRequest("/api/documentation", PinnedCodeArgs{})} {
		if sharedHostedRuntimePublic(request) {
			t.Fatal("private native unit gained a public alias", request.Kind)
		}
	}
	if !sharedHostedRuntimePublic(PageShellRequest(PlanPageRequest(PlanPageArgs{}), RepresentationFull, PageStaticReadOnly)) {
		t.Fatal("ordinary native shell not publicly admitted")
	}
	for _, path := range []string{"https://example.test/hosted/a", "/other/a", "/hosted/a?query=1", "/hosted/a#fragment"} {
		if _, err := sharedHostedRuntimeKey(path); err == nil {
			t.Fatal("invalid delivery authority accepted", path)
		}
	}
}

func TestSharedHostedRuntimeNativeWorkerBeforeHeldOwner(t *testing.T) {
	for _, family := range []string{"product", "history"} {
		t.Run(family, func(t *testing.T) {
			a, _, _ := watchNarrativeFixture(t)
			client := newHostedPublishClient()
			held := make(chan struct{})
			var once atomic.Bool
			hooks := &sharedNativeCaptureHooks{}
			if family == "product" {
				hooks.product = func(ctx context.Context, _ SelectedSnapshot, _ SurfaceRequest, _ *relatedReviewIndex) (ProductPageContent, error) {
					if once.CompareAndSwap(false, true) {
						close(held)
					}
					<-ctx.Done()
					return ProductPageContent{}, ctx.Err()
				}
			}
			ctx, cancel := context.WithCancel(context.WithValue(t.Context(), sharedNativeCaptureHooksKey{}, hooks))
			defer cancel()
			if family == "history" {
				ctx = context.WithValue(ctx, surfaceRenderObserverKey{}, func(event surfaceRenderEvent) {
					if event.Kind == string(SurfaceHistory) && once.CompareAndSwap(false, true) {
						close(held)
						<-ctx.Done()
					}
				})
			}
			var runtime *sharedHostedRuntime
			a.sharedWatch = &sharedWatchHooks{
				unitReady: func(_ context.Context, _ CapturedViewContext, spec SurfaceSpec, _ PrepareResult) error {
					t.Logf("native accepted before delivery: %s %s", spec.Kind, spec.LogicalPath)
					return nil
				},
				publish: func(ctx context.Context, snapshot fragmentcache.SnapshotContext, descriptor fragmentcache.Descriptor, body []byte) error {
					unit, err := fragmentcache.NewSharedPublishUnit(snapshot, descriptor, body)
					if err != nil {
						return err
					}
					return unit.Publish(ctx, a.shared, client)
				},
				hosted: func(ctx context.Context, view CapturedViewContext, native *selectedNativeCatalog, preparer SurfacePreparer) (*sharedHostedRuntime, error) {
					var err error
					runtime, err = newSharedHostedRuntime(ctx, view, native, preparer, a.shared, client)
					return runtime, err
				},
			}
			done := make(chan error, 1)
			selection := watchObserved(t, a)
			go func() { done <- a.prepareSharedSelection(ctx, selection) }()
			select {
			case <-held:
			case err := <-done:
				t.Fatal("native worker exited before held owner", err)
			case <-time.After(60 * time.Second):
				cancel()
				err := watchReceive(t, done)
				t.Fatal("native worker did not reach held owner within bounded delivery fixture", err)
			}
			if runtime == nil {
				cancel()
				watchReceive(t, done)
				t.Fatal("actual native worker never initialized hosted delivery")
			}
			base := runtime.projection.Requests.Config.BasePath
			entryKey, _ := sharedHostedRuntimeKey(base + "index.html")
			if _, exists := client.objects[entryKey]; !exists {
				cancel()
				watchReceive(t, done)
				t.Fatal("native HOME was not independently browsable before held " + family)
			}
			for _, artifact := range runtime.projection.Artifacts() {
				key, _ := sharedHostedRuntimeKey(artifact.Path)
				if _, exists := client.objects[key]; !exists {
					t.Error("missing actual native bootstrap prerequisite", artifact.Path)
				}
			}
			cancel()
			if err := watchReceive(t, done); !errors.Is(err, context.Canceled) {
				t.Fatal("held selected owner lost its original cancellation", err)
			}
		})
	}
}
