package server

import (
	"errors"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func TestSharedHostedRuntimePendingParentPriorities(t *testing.T) {
	f := newSharedHostedFixture(t)
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: f.Root})
	if err != nil {
		t.Fatal(err)
	}
	registry := NewStaticRouteRegistry()
	inventory := &AssetInventory{}
	renders := 0
	for _, unit := range f.Units {
		if err := registry.Register(unit.Spec, hostedRuntimeNoRender{&renders}); err != nil {
			t.Fatal(err)
		}
		if inputs, ok := unit.Spec.OwnedInputs.(AssetSurfaceInputs); ok {
			inventory.Assets = append(inventory.Assets, CapturedAsset{Request: unit.Spec.SurfaceRequest, Inputs: inputs, ResourceURL: inputs.ResourceURL})
		}
	}
	unused := assetRequest(SurfaceAsset, "/f/unrelated/vector.svg", AssetArgs{Package: "urn:change-saga:app:fragment:unrelated", File: "vector.svg"})
	unusedInput := authoredAssetInputs("image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"/>`), AssetSourceIdentity{Path: "vector.svg"}, AssetAuthoredFragment)
	unusedInput.ResourceURL = unused.LogicalPath
	inventory.Assets = append(inventory.Assets, CapturedAsset{Request: unused, Inputs: unusedInput, ResourceURL: unused.LogicalPath})
	native := &selectedNativeCatalog{capture: &staticCapture{registry: registry}, assets: inventory}
	client := newHostedPublishClient()
	view := CapturedViewContext{Snapshot: f.Context, Owner: fragmentcache.CacheOwner{SagaRoot: f.Root}}
	runtime, err := newSharedHostedRuntime(t.Context(), view, native, SurfacePreparer{Store: store}, fragmentcache.SharedOptions{UploadBucket: "test-bucket"}, client)
	if err != nil {
		t.Fatal(err)
	}
	parent := f.Pages["/plans"][0]
	// No native prerequisite is persisted. The owning native path must still
	// prepare it later; recording priority cannot turn a pending parent ready.
	if err = runtime.unitReady(t.Context(), view, parent.Spec, parent.Result); !errors.Is(err, ErrSurfaceNotCompleted) {
		t.Fatal("unprepared mandatory native asset did not gate readiness", err)
	}
	count := 0
	err = sharedHostedVisitMandatoryAssets([]PrepareResult{parent.Result}, func(request StaticRequest) error {
		key, err := request.Key()
		if err == nil && !native.priorityAssets[key] {
			t.Errorf("pending parent did not prioritize its exact immediate resource: %s", key)
		}
		count++
		return err
	})
	if err != nil || count == 0 || renders != 0 {
		t.Fatal("priority acquisition rendered or failed to retain actual mandatory reads", err, count, renders)
	}
	logical, err := NativeStaticRequest(unused)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := logical.Key()
	if native.priorityAssets[key] {
		t.Fatal("unrelated captured asset acquired immediate priority")
	}
	for key := range client.objects {
		if strings.Contains(key, "/routes/") {
			t.Fatal("priority metadata advertised a body before native prerequisites completed")
		}
	}
}
