package server

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestStaticRouteFreshOwningExpectationsNeverSkipExistingSelector(t *testing.T) {
	document, _, dir := narrativeInputFixture(t)
	owner := NarrativeSurfaceProducer{Document: document, Template: serverTemplate(t)}
	request := NarrativeSurfaceRequest(saga.FragmentTarget("capture", "story"))
	spec, err := owner.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	registry := NewStaticRouteRegistry()
	if err = registry.Register(spec, owner); err != nil {
		t.Fatal(err)
	}
	writeServerFile(t, filepath.Join(dir, "content.md"), "A captured story.\nChanged expectation.\n")
	capture := staticCapture{registry: registry, owners: map[SurfaceKind]StaticNativeFamily{SurfaceNarrative: {Producer: owner, Kinds: []SurfaceKind{SurfaceNarrative}}}}
	if err = capture.register(context.Background(), request); err == nil || !strings.Contains(err.Error(), "incompatible expected inputs") {
		t.Fatal("canonical presence bypassed new owning expectation conflict")
	}
	if registry.specs[spec.canonicalRequest].spec.InputFingerprint != spec.InputFingerprint {
		t.Fatal("new expectation replaced original")
	}
}

func TestStaticRoutePlanImplementationReceiptsDoNotPrepareOnOuterHits(t *testing.T) {
	sources := planSurfaceFixture(t)
	sources.Document.Plans[0].Tasks[1].Code = nil
	dataset := mustPlanDataset(t, sources)
	owner := dataset.PageProducer(PageShellData{SagaID: "app", ShellVersion: "native-plan"})
	registry := NewStaticRouteRegistry()
	capture := staticCapture{registry: registry, pages: map[SurfaceKind]PageShellProducer{SurfacePlanPage: owner}}
	request := PageShellRequest(PlanPageRequest(PlanPageArgs{Plan: "work", Section: "tasks", Task: "first"}), RepresentationCore, PageStaticReadOnly)
	if err := capture.register(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if len(registry.specs) != 1 {
		t.Fatal("private essays registered as resource surfaces", len(registry.specs))
	}
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: sources.Document.Root})
	if err != nil {
		t.Fatal(err)
	}
	publications := &planEssayPublication{surfaceStore: store}
	lookups, childLookups := 0, 0
	cache := narrativeLookupFunc(func(input fragmentcache.InputKey, surface fragmentcache.Surface, renderer fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		lookups++
		if strings.Contains(surface.Target, `"Kind":"plan-task-essay"`) {
			childLookups++
		}
		return store.Lookup(input, surface, renderer)
	})
	view := CapturedViewContext{Snapshot: surfaceContext("native-implementation-inputs")}
	cold, err := registry.Prepare(context.Background(), view, SurfacePreparer{Store: publications, Cache: cache})
	if err != nil {
		t.Fatal(err)
	}
	if len(cold.Objects) != 1 || len(cold.Objects[0].ImplementationInputs) != 3 || childLookups != 3 || len(publications.inputs) != 4 {
		t.Fatal("native miss-only input warming/receipts lost", childLookups, len(publications.inputs), cold)
	}
	if len(cold.Objects[0].Descriptor.Dependencies) != 0 {
		t.Fatal("normal descriptor dependency format changed")
	}
	for _, dependency := range cold.Objects[0].Dependencies {
		if strings.Contains(dependency, `"Kind":"plan-task-essay"`) {
			t.Fatal("private input promoted to resource edge")
		}
	}
	for _, input := range cold.Objects[0].ImplementationInputs {
		if _, ok := store.Lookup(input.ExpectedInput, input.Surface, input.Renderer); !ok {
			t.Fatal("common EnsurePersist did not warm input")
		}
	}
	previousLookups, previousChildren := lookups, childLookups
	warm, err := registry.Prepare(context.Background(), view, SurfacePreparer{Store: publications, Cache: cache})
	if err != nil {
		t.Fatal(err)
	}
	if lookups != previousLookups+1 || childLookups != previousChildren || len(warm.Objects) != 1 {
		t.Fatal("outer hit forced private child lookup/preparation")
	}
}

func TestStaticRouteManifestRejectsUnrelatedValidDescriptorAndRoute(t *testing.T) {
	sources := planSurfaceFixture(t)
	units, err := describePlanTaskEssays(context.Background(), sources.Document.Plans[0])
	if err != nil {
		t.Fatal(err)
	}
	registry := NewStaticRouteRegistry()
	for _, unit := range units[:2] {
		if err = registry.Register(unit.Spec, unit.Producer); err != nil {
			t.Fatal(err)
		}
	}
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: sources.Document.Root})
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := registry.Prepare(context.Background(), CapturedViewContext{Snapshot: surfaceContext("manifest-identity")}, SurfacePreparer{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	if err = manifest.Objects[1].Descriptor.Validate(); err != nil {
		t.Fatal(err)
	}
	original := manifest.Objects[0].Descriptor
	for _, unit := range units {
		if unit.Spec.canonicalRequest != manifest.Objects[0].Selector {
			continue
		}
		changed := unit.Producer
		changed.inputs.Body += " Different valid owned expectation."
		spec, err := changed.DescribeSurface(context.Background(), CapturedViewContext{}, unit.Spec.SurfaceRequest)
		if err != nil {
			t.Fatal(err)
		}
		ready, err := (SurfacePreparer{Producer: changed}).PrepareSurface(context.Background(), spec)
		if err != nil {
			t.Fatal(err)
		}
		if err = ready.descriptor.Validate(); err != nil {
			t.Fatal(err)
		}
		manifest.Objects[0].Descriptor = *ready.descriptor
		if manifest.Validate() == nil {
			t.Fatal("same selector descriptor with wrong expected input admitted")
		}
		manifest.Objects[0].Descriptor = original
	}
	manifest.Objects[0].Descriptor = manifest.Objects[1].Descriptor
	if manifest.Validate() == nil {
		t.Fatal("valid descriptor for another selector admitted")
	}
	p, spec, _, _ := surfaceFixture(t)
	registry = NewStaticRouteRegistry()
	if err = registry.Register(spec, p.Producer); err != nil {
		t.Fatal(err)
	}
	logical, err := NativeStaticRequest(spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	if err = registry.Bind(logical, spec.SurfaceRequest); err != nil {
		t.Fatal(err)
	}
	manifest, err = registry.Prepare(context.Background(), CapturedViewContext{Snapshot: surfaceContext("manifest-route-identity")}, p)
	if err != nil {
		t.Fatal(err)
	}
	manifest.Routes[0].Request.Query.Set("target", "urn:change-saga:capture:fragment:another")
	if manifest.Validate() == nil {
		t.Fatal("valid native route mapped to wrong selector")
	}
}

func TestStaticRouteFinalOriginalContextRecheckKeepsValidWarming(t *testing.T) {
	p, spec, _, _ := surfaceFixture(t)
	registry := NewStaticRouteRegistry()
	if err := registry.Register(spec, p.Producer); err != nil {
		t.Fatal(err)
	}
	published := false
	store := &staticRecordingStore{surfaceStore: p.Store, before: func() error { published = true; return nil }}
	manifest, err := registry.Prepare(context.Background(), CapturedViewContext{Snapshot: surfaceContext("final-original-context")}, SurfacePreparer{Store: store, ValidateContext: func(context.Context) error {
		if published {
			return errors.New("original selected context changed after publication")
		}
		return nil
	}})
	if err == nil || manifest.Version != 0 || !published {
		t.Fatal("final original context was not rechecked", err)
	}
	if _, ok := store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); !ok {
		t.Fatal("valid individual warming was rolled back")
	}
}

func TestStaticRouteEntryHandoffRetainsNativeRequestQueryAndHash(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable; entry JS execution not verified")
	}
	cases := []struct{ Current, Logical, Target, Request, Hash string }{
		{"https://example.test/project/plans/work/index.html?archived=show&part=one&part=two#task-a", "/plans/work", "/project/objects/hash.html", "/plans/work?archived=show&part=one&part=two#task-a", "#task-a"},
		{"https://example.test/project/features/caf%C3%A9/index.html?q=a%20b#detail", "/features/caf%C3%A9", "/project/objects/other.html", "/features/caf%C3%A9?q=a%20b#detail", "#detail"},
		{"https://example.test/project/records/urn:change-saga:test:plan:work?x=1#original", "/records/urn:change-saga:test:plan:work", "/project/plans/work/index.html#saved", "/records/urn:change-saga:test:plan:work?x=1#original", "#saved"},
		{"https://example.test/project/plans/work/index.html?__saga_static_request=%2Frecords%2Furn%3Atest%3Fq%3Da%23saved#saved", "/plans/work", "/project/objects/hash.html", "/records/urn:test?q=a#saved", "#saved"},
	}
	for _, test := range cases {
		input, _ := json.Marshal(test)
		js := `const x=JSON.parse(process.argv[1]); let destination; global.document={body:{dataset:{sagaStaticEntry:x.Logical,sagaStaticObject:x.Target}}}; global.location={href:x.Current,replace:value=>destination=value}; ` + staticEntryHandoffScript + `;const result=new URL(destination);if(result.searchParams.get('__saga_static_request')!==x.Request||result.hash!==x.Hash)throw new Error('lost native context '+destination);if(result.origin!=='https://example.test')throw new Error('wrong host');`
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		output, err := exec.CommandContext(ctx, node, "-e", js, string(input)).CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("actual handoff JS: %v %s", err, output)
		}
	}
}
