package server

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func TestSharedHostedRuntimeInternalAssetPrerequisite(t *testing.T) {
	f := newSharedHostedFixture(t)
	pkg := "urn:change-saga:app:fragment:example"
	sourceRequest := assetRequest(SurfaceAsset, "/f/example/source.json", AssetArgs{Package: pkg, File: "source.json"})
	publicRequest := assetRequest(SurfaceAsset, "/f/example/asset.txt", AssetArgs{Package: pkg, File: "asset.txt"})
	asset := func(request SurfaceRequest, body, resource string, provenance AssetProvenance, media string) CapturedAsset {
		inputs := authoredAssetInputs(media, []byte(body), AssetSourceIdentity{Path: request.CanonicalArgs.(AssetArgs).File}, provenance)
		inputs.ResourceURL = resource
		return CapturedAsset{Request: request, Inputs: inputs, ResourceURL: resource}
	}
	source := asset(sourceRequest, `{"version":1}`, "", AssetDiagramSource, "application/json")
	public := asset(publicRequest, "Native asset bytes.\n", "/f/example/asset.txt", AssetAuthoredFragment, "text/plain; charset=utf-8")
	public.Inputs.Dependencies = []SurfaceRequest{sourceRequest}
	inventory := &AssetInventory{Assets: []CapturedAsset{source, public}}
	producer := AssetSurfaceProducer{Inventory: inventory}
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: f.Root})
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Producer: producer, Store: store}
	registry := NewStaticRouteRegistry()
	results := map[string]PrepareResult{}
	specs := map[string]SurfaceSpec{}
	for _, request := range []SurfaceRequest{sourceRequest, publicRequest} {
		spec, err := p.DescribeSurface(t.Context(), CapturedViewContext{}, request)
		if err != nil {
			t.Fatal(err)
		}
		result, err := p.PrepareSurface(t.Context(), spec)
		if err != nil {
			t.Fatal(err)
		}
		if err = registry.Register(spec, producer); err != nil {
			t.Fatal(err)
		}
		results[request.LogicalPath], specs[request.LogicalPath] = result, spec
	}
	client := newHostedPublishClient()
	view := CapturedViewContext{Snapshot: f.Context, Owner: fragmentcache.CacheOwner{SagaRoot: f.Root}}
	runtime, err := newSharedHostedRuntime(t.Context(), view, &selectedNativeCatalog{capture: &staticCapture{registry: registry}, assets: inventory}, p, fragmentcache.SharedOptions{UploadBucket: "test-bucket"}, client)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.EnsurePersist(t.Context(), runtime.projection.Context, results[publicRequest.LogicalPath]); err != nil {
		t.Fatal(err)
	}
	// Withhold the source in the owning store; merely knowing its DTO is not
	// permission to publish the dependent resource as ready.
	if err = runtime.unitReady(t.Context(), view, specs[publicRequest.LogicalPath], results[publicRequest.LogicalPath]); !errors.Is(err, ErrSurfaceNotCompleted) {
		t.Fatal("uncompleted internal dependency did not gate readiness", err)
	}
	declaration, err := runtime.declaration(t.Context(), publicRequest)
	if err != nil {
		t.Fatal(err)
	}
	readyKey, _ := sharedHostedRuntimeKey(declaration.Declaration.Route.ReceiptURL)
	if _, exists := client.objects[readyKey]; exists {
		t.Fatal("missing internal dependency advertised ready")
	}
	if _, err = p.EnsurePersist(t.Context(), runtime.projection.Context, results[sourceRequest.LogicalPath]); err != nil {
		t.Fatal(err)
	}
	if err = runtime.unitReady(t.Context(), view, specs[publicRequest.LogicalPath], results[publicRequest.LogicalPath]); err != nil {
		t.Fatal("completed internal dependency remained permanently pending", err)
	}
	var ready SharedHostedReadyReceipt
	if err = json.Unmarshal(client.objects[readyKey].body, &ready); err != nil {
		t.Fatal(err)
	}
	if len(ready.Entries) != 1 || ready.Entries[0].Request.Path != publicRequest.LogicalPath || len(ready.Resources) != 1 {
		t.Fatal("source-only receipt acquired a public alias", ready)
	}
	for key := range client.objects {
		if strings.Contains(key, "/f/example/source.json") {
			t.Fatal("internal source got a public resource artifact", key)
		}
	}
	// An empty URL alone cannot promote an arbitrary missing public member into
	// the closed source/check contract.
	unknown := *inventory
	unknown.Assets = append([]CapturedAsset{}, inventory.Assets...)
	unknown.Assets[0].Inputs.Provenance = AssetAuthoredFragment
	runtime.native.assets = &unknown
	if _, _, _, err := runtime.deliveryUnits(t.Context(), specs[publicRequest.LogicalPath], results[publicRequest.LogicalPath]); !errors.Is(err, ErrSurfaceNotCompleted) {
		t.Fatal("unknown URL-less member was treated as an owned internal prerequisite", err)
	}
}
