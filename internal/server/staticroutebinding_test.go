package server

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func TestStaticManifestBindsNativeAndLegacyDescriptorSurfaces(t *testing.T) {
	p, spec, _, _ := surfaceFixture(t)
	registry := NewStaticRouteRegistry()
	if err := registry.Register(spec, p.Producer); err != nil {
		t.Fatal(err)
	}
	logical, err := NativeStaticRequest(spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	if err = registry.Bind(logical, spec.SurfaceRequest); err != nil {
		t.Fatal(err)
	}
	manifest, err := registry.Prepare(context.Background(), CapturedViewContext{Snapshot: surfaceContext("binding")}, p)
	if err != nil {
		t.Fatal(err)
	}
	if err = manifest.Validate(); err != nil {
		t.Fatal("published legacy narrative identity must remain valid", err)
	}
	for _, change := range []func(*StaticManifestObject){
		func(o *StaticManifestObject) { o.Descriptor.Surface.Target += ":other" },
		func(o *StaticManifestObject) { o.Descriptor.Surface.Representation = string(RepresentationJSON) },
		func(o *StaticManifestObject) {
			o.Selector = string(mustStaticRequestCanonical(t, NarrativeSurfaceRequest("urn:change-saga:test:fragment:other")))
		},
	} {
		bad := manifest
		bad.Objects = append([]StaticManifestObject{}, manifest.Objects...)
		bad.Routes = append([]StaticManifestRoute{}, manifest.Routes...)
		change(&bad.Objects[0])
		// Keep the public route independently valid for the changed selector so
		// public/internal or query validation cannot mask the descriptor mismatch.
		var selection struct{ Args json.RawMessage }
		if err = json.Unmarshal([]byte(bad.Objects[0].Selector), &selection); err != nil {
			t.Fatal(err)
		}
		var args NarrativeArgs
		if err = json.Unmarshal(selection.Args, &args); err != nil {
			t.Fatal(err)
		}
		bad.Routes[0].Request, err = NativeStaticRequest(NarrativeSurfaceRequest(args.Target))
		if err != nil {
			t.Fatal(err)
		}
		bad.Routes[0].Selector = bad.Objects[0].Selector
		if err = bad.Objects[0].Descriptor.Validate(); err != nil {
			t.Fatal("test must retain an independently valid descriptor", err)
		}
		if err = bad.Validate(); err == nil {
			t.Fatal("manifest accepted a descriptor belonging to another selection")
		}
	}
	bad := manifest
	bad.Routes = append([]StaticManifestRoute{}, manifest.Routes...)
	bad.Routes[0].Request.Representation = RepresentationJSON
	if err = bad.Validate(); err == nil {
		t.Fatal("route representation aliased a legacy HTML descriptor")
	}
}

func mustStaticRequestCanonical(t *testing.T, request SurfaceRequest) []byte {
	t.Helper()
	b, err := request.canonical()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type staticFinalContextStore struct {
	surfaceStore
	changed *bool
}

func (s staticFinalContextStore) PublishContext(ctx context.Context, key fragmentcache.ContextKey, descriptor fragmentcache.Descriptor, body []byte) error {
	if err := s.surfaceStore.PublishContext(ctx, key, descriptor, body); err != nil {
		return err
	}
	*s.changed = true
	return nil
}

func TestStaticManifestRevalidatesAfterFinalPublication(t *testing.T) {
	p, spec, _, _ := surfaceFixture(t)
	registry := NewStaticRouteRegistry()
	if err := registry.Register(spec, p.Producer); err != nil {
		t.Fatal(err)
	}
	changed := false
	store := p.Store
	p.Store = staticFinalContextStore{surfaceStore: store, changed: &changed}
	drift := errors.New("selection changed after final publication")
	p.ValidateContext = func(context.Context) error {
		if changed {
			return drift
		}
		return nil
	}
	manifest, err := registry.Prepare(context.Background(), CapturedViewContext{Snapshot: surfaceContext("final-check")}, p)
	if !errors.Is(err, drift) || len(manifest.Objects) != 0 {
		t.Fatal("drifting selection produced a complete manifest", err)
	}
	if _, ok := store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); !ok {
		t.Fatal("successful normal cache warming must remain available")
	}
}

func TestStaticRoutePlanEssaysRemainPrivateCompositionInputs(t *testing.T) {
	dataset := mustPlanDataset(t, planSurfaceFixture(t))
	pages := dataset.PageProducer(PageShellData{SagaID: "app", SagaTitle: "Native Plan fixture", ShellVersion: "static-private-inputs"})
	view := CapturedViewContext{Snapshot: surfaceContext("plan-private-inputs")}
	registry := NewStaticRouteRegistry()
	capture := staticCapture{registry: registry, selected: SelectedSnapshot{View: view}, pages: map[SurfaceKind]PageShellProducer{SurfacePlanPage: pages}}
	request := PageShellRequest(PlanPageRequest(PlanPageArgs{Plan: "work", Section: "tasks", Task: "middle"}), RepresentationCore, PageStaticReadOnly)
	if err := capture.register(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if len(registry.specs) != 1 {
		t.Fatal("embedded essays acquired external registrations", len(registry.specs))
	}
	spec, err := registry.DescribeSurface(context.Background(), view, request)
	if err != nil {
		t.Fatal(err)
	}
	for _, dependency := range spec.Dependencies {
		if dependency.Kind == surfacePlanTaskEssay {
			t.Fatal("private essay became an external dependency")
		}
	}
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	lookups := 0
	p := SurfacePreparer{Producer: registry, Store: store, Cache: narrativeLookupFunc(func(key fragmentcache.InputKey, surface fragmentcache.Surface, renderer fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		lookups++
		return store.Lookup(key, surface, renderer)
	})}
	ready, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(ready.preparedInputs) != 3 {
		t.Fatal("normal parent preparation lost its three embedded essays")
	}
	key, err := view.Snapshot.Key()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.EnsurePersist(context.Background(), key, ready); err != nil {
		t.Fatal(err)
	}
	lookups = 0
	hit, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if lookups != 1 || len(hit.preparedInputs) != 0 {
		t.Fatal("outer hit prepared or looked up private children", lookups, len(hit.preparedInputs))
	}
}
