package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"reflect"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

type countedPlanEssayProducer struct {
	SurfaceProducer
	renders map[string]int
	fail    string
}

func (p countedPlanEssayProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	task := spec.CanonicalArgs.(planTaskEssayArgs).Task
	p.renders[task]++
	if task == p.fail {
		return SurfaceResponse{Completion: SurfaceFailed, Status: 500}, errors.New("essay fixture failure")
	}
	return p.SurfaceProducer.RenderSurface(ctx, spec)
}

type countedPlanEssayContent struct {
	PlanPageContent
	renders      map[string]int
	compositions *int
	fail         string
}

func (c countedPlanEssayContent) pageContent(ctx context.Context, capability PageCapability) (*pageData, error) {
	*c.compositions++
	return c.PlanPageContent.pageContentWithEssays(ctx, capability, func(producer SurfaceProducer) SurfaceProducer {
		return countedPlanEssayProducer{SurfaceProducer: producer, renders: c.renders, fail: c.fail}
	})
}
func countedPlanEssayPages(dataset *PlanDataset, shell PageShellData, renders map[string]int, compositions *int, fail string) PageShellProducer {
	native := dataset.PageProducer(shell)
	return PageShellProducer{Capture: func(ctx context.Context, view CapturedViewContext, request SurfaceRequest, capability PageCapability) (PageShellCapture, error) {
		capture, err := native.Capture(ctx, view, request, capability)
		if err != nil {
			return capture, err
		}
		capture.Content = countedPlanEssayContent{PlanPageContent: capture.Content.(PlanPageContent), renders: renders, compositions: compositions, fail: fail}
		return capture, nil
	}}
}

type planEssayPublication struct {
	surfaceStore
	inputs   []fragmentcache.InputKey
	contexts []fragmentcache.ContextKey
	fail     bool
}

func (s *planEssayPublication) PublishContext(ctx context.Context, key fragmentcache.ContextKey, descriptor fragmentcache.Descriptor, body []byte) error {
	s.inputs = append(s.inputs, descriptor.Input)
	s.contexts = append(s.contexts, key)
	if s.fail {
		return errors.New("publication fixture failure")
	}
	if len(descriptor.Dependencies) != 0 {
		return errors.New("changed normal descriptor dependency format")
	}
	return s.surfaceStore.PublishContext(ctx, key, descriptor, body)
}

func TestPreparedPlanEssayUnitsReuseWhileNativeOuterPagesRecompose(t *testing.T) {
	sources := planSurfaceFixture(t)
	shell := PageShellData{SagaID: "app", SagaTitle: sources.Document.Manifest.Title, ShellVersion: "essays"}
	renders := map[string]int{}
	compositions := 0
	cacheDir, owner := t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()}
	store, err := fragmentcache.Open(cacheDir, owner)
	if err != nil {
		t.Fatal(err)
	}
	publications := &planEssayPublication{surfaceStore: store}
	dataset := mustPlanDataset(t, sources)
	p := SurfacePreparer{Producer: countedPlanEssayPages(dataset, shell, renders, &compositions, ""), Store: publications}
	lookups, validations := 0, 0
	p.Cache = narrativeLookupFunc(func(input fragmentcache.InputKey, surface fragmentcache.Surface, renderer fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		lookups++
		return store.Lookup(input, surface, renderer)
	})
	p.ValidateContext = func(context.Context) error { validations++; return nil }
	contextKey, err := surfaceContext("essay-unit-owner").Key()
	if err != nil {
		t.Fatal(err)
	}
	args := PlanPageArgs{Plan: "work", Section: "tasks", Task: "middle"}
	describe := func(args PlanPageArgs, rep Representation) SurfaceSpec {
		t.Helper()
		spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, PageShellRequest(PlanPageRequest(args), rep, PageStaticReadOnly))
		if err != nil {
			t.Fatal(err)
		}
		return spec
	}
	spec := describe(args, RepresentationCore)
	if len(renders) != 0 || compositions != 0 || lookups != 0 {
		t.Fatal("Describe projected essays or page")
	}
	ready, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if compositions != 1 || !reflect.DeepEqual(renders, map[string]int{"first": 1, "middle": 1, "future": 1}) {
		t.Fatalf("initial render counts: page=%d essays=%v", compositions, renders)
	}
	if len(ready.preparedInputs) != 3 || len(publications.inputs) != 0 {
		t.Fatal("demand did not retain three owned units without writing")
	}
	if lookups != 4 || validations != 0 {
		t.Fatalf("children did not inherit caller Cache or foreground validated: lookups=%d validations=%d", lookups, validations)
	}

	for _, unit := range ready.preparedInputs {
		if _, hit := store.Lookup(unit.descriptor.Input, unit.descriptor.Surface, unit.descriptor.Renderer); hit {
			t.Fatal("essay demand synchronously published")
		}
	}
	for _, read := range ready.Dependencies {
		if read.Kind == surfacePlanTaskEssay {
			t.Fatal("internal essay unit became a public read dependency")
		}
	}
	if _, err := p.EnsurePersist(context.Background(), contextKey, ready); err != nil {
		t.Fatal(err)
	}
	if len(publications.inputs) != 4 || publications.inputs[3] != spec.InputFingerprint {
		t.Fatal("normal units were not published before outer page")
	}
	if validations != 5 {
		t.Fatal("children did not retain caller pre-persist validator")
	}

	for _, key := range publications.contexts {
		if key != contextKey {
			t.Fatal("input unit changed owner context")
		}
	}
	for _, unit := range ready.preparedInputs {
		if _, hit := store.Lookup(unit.descriptor.Input, unit.descriptor.Surface, unit.descriptor.Renderer); !hit {
			t.Fatal("normal store omitted prepared essay unit")
		}
	}
	// Reopen the same ordinary owner store; no private in-memory essay cache exists.
	p.Store, err = fragmentcache.Open(cacheDir, owner)
	if err != nil {
		t.Fatal(err)
	}
	hit, err := p.PrepareSurface(context.Background(), describe(args, RepresentationCore))
	if err != nil || !bytes.Equal(hit.Body, ready.Body) || compositions != 1 {
		t.Fatalf("outer hit recomposed: %v", err)
	}
	if len(hit.preparedInputs) != 0 {
		t.Fatal("outer hit unexpectedly prepared essay inputs")
	}
	if lookups != 5 || validations != 5 {
		t.Fatal("outer hit performed child lookups or context validation")
	}

	// B changes. Every outer consumer must update, while unchanged A is not
	// rendered again, including its two placements on A's own selected page.
	sources.Document.Plans[0].Tasks[0].Essay = "Changed B everywhere embedded."
	dataset = mustPlanDataset(t, sources)
	p.Producer = countedPlanEssayPages(dataset, shell, renders, &compositions, "")
	changedSpec := describe(args, RepresentationCore)
	if changedSpec.InputFingerprint == spec.InputFingerprint {
		t.Fatal("outer page omitted consumed B essay input")
	}
	changed, err := p.PrepareSurface(context.Background(), changedSpec)
	if err != nil {
		t.Fatal(err)
	}
	if compositions != 2 || !reflect.DeepEqual(renders, map[string]int{"first": 2, "middle": 1, "future": 1}) {
		t.Fatalf("B edit counts: page=%d essays=%v", compositions, renders)
	}
	if !bytes.Contains(changed.Body, []byte("Changed B everywhere embedded.")) || !bytes.Contains(changed.Body, []byte(`data-plan-task-row="first"`)) {
		t.Fatal("B drawer essay was hidden or stale")
	}
	if _, err := p.EnsurePersist(context.Background(), contextKey, changed); err != nil {
		t.Fatal(err)
	}
	for _, selection := range []PlanPageArgs{{Plan: "work", Section: "tasks", Task: "first"}, {Plan: "work", Section: "tasks"}, {Plan: "work", Section: "walkthrough"}} {
		result, err := p.PrepareSurface(context.Background(), describe(selection, RepresentationCore))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(result.Body, []byte(nativePlanBody(t, sources, selection))) {
			t.Fatalf("cached essay composition changed native bytes for %+v", selection)
		}
		if _, err := p.EnsurePersist(context.Background(), contextKey, result); err != nil {
			t.Fatal(err)
		}
	}
	if compositions != 5 || !reflect.DeepEqual(renders, map[string]int{"first": 2, "middle": 1, "future": 1}) {
		t.Fatalf("cross-view unit reuse: page=%d essays=%v", compositions, renders)
	}
	// Full/HX variants compose the same cached essay units without new Markdown.
	for _, rep := range []Representation{RepresentationFull, RepresentationHXKeptShell, RepresentationHXReplacementShell} {
		result, err := p.PrepareSurface(context.Background(), describe(args, rep))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.EnsurePersist(context.Background(), contextKey, result); err != nil {
			t.Fatal(err)
		}
	}
	if compositions != 8 || !reflect.DeepEqual(renders, map[string]int{"first": 2, "middle": 1, "future": 1}) {
		t.Fatalf("representation composition counts: page=%d essays=%v", compositions, renders)
	}
	// A's actual raw essay changes: exactly its own native unit rerenders.
	sources.Document.Plans[0].Tasks[1].Essay += "\n\nChanged A."
	p.Producer = countedPlanEssayPages(mustPlanDataset(t, sources), shell, renders, &compositions, "")
	own, err := p.PrepareSurface(context.Background(), describe(args, RepresentationCore))
	if err != nil {
		t.Fatal(err)
	}
	if compositions != 9 || !reflect.DeepEqual(renders, map[string]int{"first": 2, "middle": 2, "future": 1}) || !bytes.Contains(own.Body, []byte("Changed A.")) {
		t.Fatalf("A edit did not invalidate its complete unit: page=%d essays=%v", compositions, renders)
	}
}

func TestPreparedPlanEssayUnitFailuresNeverPublishOuterSuccess(t *testing.T) {
	for _, kind := range []string{"render", "guard", "persist"} {
		t.Run(kind, func(t *testing.T) {
			sources := planSurfaceFixture(t)
			dataset := mustPlanDataset(t, sources)
			renders, compositions := map[string]int{}, 0
			fail := ""
			if kind == "render" {
				fail = "middle"
			}
			store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			publications := &planEssayPublication{surfaceStore: store, fail: kind == "persist"}
			p := SurfacePreparer{Producer: countedPlanEssayPages(dataset, PageShellData{SagaID: "app", ShellVersion: "fail"}, renders, &compositions, fail), Store: publications}
			if kind == "guard" {
				p.ValidateContext = func(context.Context) error { return errors.New("changed original source context") }
			}
			request := PageShellRequest(PlanPageRequest(PlanPageArgs{Plan: "work", Section: "tasks", Task: "middle"}), RepresentationCore, PageStaticReadOnly)
			spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, request)
			if err != nil {
				t.Fatal(err)
			}
			result, renderErr := p.PrepareSurface(context.Background(), spec)
			key, err := surfaceContext("failed-essay-unit").Key()
			if err != nil {
				t.Fatal(err)
			}
			_, persistErr := p.EnsurePersist(context.Background(), key, result)
			if kind == "render" && (renderErr == nil || result.descriptor != nil) {
				t.Fatal("failed child became successful outer result")
			}
			if persistErr == nil {
				t.Fatal("failed implementation input/context published success")
			}
			if _, hit := store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); hit {
				t.Fatal("failed child/context published an outer entry")
			}
			if kind != "persist" && len(publications.inputs) != 0 {
				t.Fatal("failure published prepared inputs")
			}
			if kind == "persist" && len(publications.inputs) != 1 {
				t.Fatal("failed input publication continued into outer entry")
			}
		})
	}
}

func TestPreparedPlanEssayRawDescriptionKeysAndCancellation(t *testing.T) {
	args := planTaskEssayArgs{Plan: "work", Task: "first", Target: "urn:change-saga:app:plan:work:task:first"}
	producer := planTaskEssayProducer{args: args, inputs: planTaskEssayInputs{Body: "# Raw A\n\nSafe **Markdown**.", Namespace: "heading"}}
	request := SurfaceRequest{Kind: surfacePlanTaskEssay, Representation: RepresentationCore, LogicalPath: taskHref(args.Plan, args.Task), CanonicalArgs: args}
	p := SurfacePreparer{Producer: producer}
	spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	result, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(result.Body, []byte(markdown(producer.inputs.Body))) {
		t.Fatal("essay unit used another renderer")
	}
	changed := spec
	changed.OwnedInputs = planTaskEssayInputs{Body: "changed after capture", Namespace: "heading"}
	if result, err := p.PrepareSurface(context.Background(), changed); err == nil || result.descriptor != nil {
		t.Fatal("changed raw input reused an immutable essay success")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.DescribeSurface(canceled, CapturedViewContext{}, request); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled raw capture succeeded")
	}
	if result, err := p.PrepareSurface(canceled, spec); !errors.Is(err, context.Canceled) || result.descriptor != nil {
		t.Fatal("canceled essay preparation succeeded")
	}
}

// Mark only the test producer's completed native output. Every embedded
// placement must use that prepared value; an accidental direct Markdown call
// in outer composition would lose its marker even if it produced equal HTML.
type markedPlanEssayProducer struct{ SurfaceProducer }

func (p markedPlanEssayProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	response, err := p.SurfaceProducer.RenderSurface(ctx, spec)
	if err == nil {
		response.Body = append(response.Body, []byte("<!-- essay-unit:"+spec.CanonicalArgs.(planTaskEssayArgs).Task+" -->")...)
	}
	return response, err
}

type markedPlanEssayContent struct{ PlanPageContent }

func (c markedPlanEssayContent) pageContent(ctx context.Context, capability PageCapability) (*pageData, error) {
	return c.pageContentWithEssays(ctx, capability, func(p SurfaceProducer) SurfaceProducer { return markedPlanEssayProducer{p} })
}
func TestPreparedPlanEveryEssayPlacementUsesPreparedUnit(t *testing.T) {
	sources := planSurfaceFixture(t)
	native := mustPlanDataset(t, sources).PageProducer(PageShellData{SagaID: "app", ShellVersion: "placements"})
	producer := PageShellProducer{Capture: func(ctx context.Context, view CapturedViewContext, request SurfaceRequest, capability PageCapability) (PageShellCapture, error) {
		capture, err := native.Capture(ctx, view, request, capability)
		if err != nil {
			return capture, err
		}
		capture.Content = markedPlanEssayContent{capture.Content.(PlanPageContent)}
		return capture, nil
	}}
	for _, args := range []PlanPageArgs{{Plan: "work", Section: "tasks", Task: "middle"}, {Plan: "work", Section: "tasks"}, {Plan: "work", Section: "walkthrough"}} {
		_, body := planPrepared(t, producer, args, RepresentationCore)
		for _, task := range []string{"first", "middle", "future"} {
			want := 1
			if args.Task == task {
				want++
			}
			if got := bytes.Count(body.Body, []byte("<!-- essay-unit:"+task+" -->")); got != want {
				t.Fatalf("%+v essay %s prepared placements=%d want=%d", args, task, got, want)
			}
		}
	}
}

type controlledPlanEssayProducer struct {
	SurfaceProducer
	mode     string
	cancel   context.CancelFunc
	parent   context.Context
	attempts *[]string
}

func (p controlledPlanEssayProducer) DescribeSurface(ctx context.Context, view CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	spec, err := p.SurfaceProducer.DescribeSurface(ctx, view, request)
	if err == nil && p.mode == "config" {
		renderer := spec.Renderer
		renderer.FormatVersion++
		return NewSurfaceSpec(spec.SurfaceRequest, spec.OwnedInputs, renderer, spec.Dependencies)
	}
	return spec, err
}
func (p controlledPlanEssayProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	task := spec.CanonicalArgs.(planTaskEssayArgs).Task
	*p.attempts = append(*p.attempts, task)
	if ctx != p.parent {
		return SurfaceResponse{}, errors.New("child lost exact parent render context")
	}
	if task == "middle" {
		if p.mode == "pending" {
			return SurfaceResponse{Completion: SurfacePending, Status: 202, Body: []byte("not a completed essay")}, nil
		}
		if p.mode == "cancel" {
			p.cancel()
		}
	}
	return p.SurfaceProducer.RenderSurface(ctx, spec)
}

type controlledPlanEssayContent struct {
	PlanPageContent
	mode     string
	cancel   context.CancelFunc
	attempts *[]string
}

func (c controlledPlanEssayContent) pageContent(ctx context.Context, capability PageCapability) (*pageData, error) {
	return c.pageContentWithEssays(ctx, capability, func(p SurfaceProducer) SurfaceProducer {
		return controlledPlanEssayProducer{SurfaceProducer: p, mode: c.mode, cancel: c.cancel, parent: ctx, attempts: c.attempts}
	})
}
func TestPreparedPlanChildPendingCancellationAndConfigDriftRefuseParent(t *testing.T) {
	for _, mode := range []string{"pending", "cancel", "config"} {
		t.Run(mode, func(t *testing.T) {
			sources := planSurfaceFixture(t)
			native := mustPlanDataset(t, sources).PageProducer(PageShellData{SagaID: "app", ShellVersion: "child-control"})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var attempts []string
			producer := PageShellProducer{Capture: func(ctx context.Context, view CapturedViewContext, request SurfaceRequest, capability PageCapability) (PageShellCapture, error) {
				capture, err := native.Capture(ctx, view, request, capability)
				if err != nil {
					return capture, err
				}
				capture.Content = controlledPlanEssayContent{PlanPageContent: capture.Content.(PlanPageContent), mode: mode, cancel: cancel, attempts: &attempts}
				return capture, nil
			}}
			store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			publications := &planEssayPublication{surfaceStore: store}
			p := SurfacePreparer{Producer: producer, Store: publications}
			request := PageShellRequest(PlanPageRequest(PlanPageArgs{Plan: "work", Section: "tasks", Task: "middle"}), RepresentationCore, PageStaticReadOnly)
			spec, err := p.DescribeSurface(ctx, CapturedViewContext{}, request)
			if err != nil {
				t.Fatal(err)
			}
			if len(attempts) != 0 {
				t.Fatal("Describe rendered child input")
			}
			ready, err := p.PrepareSurface(ctx, spec)
			if err == nil || ready.Completion == SurfaceCompleted || ready.descriptor != nil {
				t.Fatal("failed/pending/canceled child produced completed parent descriptor")
			}
			if mode == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatalf("parent lost cancellation: %v", err)
			}
			want := []string{"first", "middle"}
			if mode == "config" {
				want = nil
			}
			if !reflect.DeepEqual(attempts, want) {
				t.Fatalf("unexpected child work before refusal: %v", attempts)
			}
			key, _ := surfaceContext("child-control").Key()
			if _, err := p.EnsurePersist(context.Background(), key, ready); err == nil || len(publications.inputs) != 0 {
				t.Fatal("failed parent published child or parent entries")
			}
			if _, hit := store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); hit {
				t.Fatal("failed parent became a cache success")
			}
		})
	}
}

type contextExactSurfaceProducer struct {
	SurfaceProducer
	expected context.Context
	renders  *int
}

func (p contextExactSurfaceProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	*p.renders++
	if ctx != p.expected {
		return SurfaceResponse{}, errors.New("ordinary producer context changed without composition hook")
	}
	return p.SurfaceProducer.RenderSurface(ctx, spec)
}
func TestSurfaceOrdinaryProducerKeepsExactCallerContext(t *testing.T) {
	p, spec, _, _ := surfaceFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	renders := 0
	p.Producer = contextExactSurfaceProducer{SurfaceProducer: p.Producer, expected: ctx, renders: &renders}
	if _, err := p.PrepareSurface(ctx, spec); err != nil || renders != 1 {
		t.Fatalf("ordinary producer behavior changed: %v", err)
	}
}

type essayDependencyTestContent struct {
	PlanPageContent
	values       []fragmentcache.InputValue
	compositions *int
}

func (c essayDependencyTestContent) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	return c.values, nil
}
func (c essayDependencyTestContent) pageContent(ctx context.Context, capability PageCapability) (*pageData, error) {
	if c.compositions != nil {
		*c.compositions++
	}
	return c.PlanPageContent.pageContent(ctx, capability)
}

type essayInputVersionTest struct{ planTaskEssayInputs }

func (i essayInputVersionTest) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	values, err := i.planTaskEssayInputs.canonicalSurfaceInputs()
	if err == nil {
		values[0].Name = "native-task-essay-v2"
	}
	return values, err
}
func TestPreparedPlanOuterIdentityIncludesChildRendererConfigAndInputVersion(t *testing.T) {
	sources := planSurfaceFixture(t)
	dataset := mustPlanDataset(t, sources)
	args := PlanPageArgs{Plan: "work", Section: "tasks", Task: "middle"}
	producer := dataset.PageProducer(PageShellData{SagaID: "app", ShellVersion: "child-identity"})
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Producer: producer, Store: store}
	request := PageShellRequest(PlanPageRequest(args), RepresentationCore, PageStaticReadOnly)
	outer, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	warm, err := p.PrepareSurface(context.Background(), outer)
	if err != nil {
		t.Fatal(err)
	}
	contextKey, _ := surfaceContext("child-contract").Key()
	if _, err := p.EnsurePersist(context.Background(), contextKey, warm); err != nil {
		t.Fatal(err)
	}
	inputs := outer.OwnedInputs.(pageShellInputs)
	content := inputs.content.(PlanPageContent)
	values, err := content.canonicalSurfaceInputs()
	if err != nil {
		t.Fatal(err)
	}
	units, err := describePlanTaskEssays(context.Background(), sources.Document.Plans[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 2 {
		t.Fatal("outer inputs omitted expected essay specifications")
	}
	for _, unit := range units {
		if !bytes.Contains(values[1].Value, []byte(unit.Spec.InputFingerprint)) {
			t.Fatal("outer input omitted child fingerprint")
		}
	}
	for _, change := range []string{"renderer", "config", "input-version"} {
		t.Run(change, func(t *testing.T) {
			changed := append([]planTaskEssayUnit{}, units...)
			unit := changed[0].Spec
			renderer, raw := unit.Renderer, unit.OwnedInputs
			switch change {
			case "renderer":
				renderer.FormatVersion++
			case "config":
				config := raw.(planTaskEssayInputs)
				config.Namespace = "future-native-heading-config"
				raw = config
			case "input-version":
				raw = essayInputVersionTest{raw.(planTaskEssayInputs)}
			}
			unit, err = NewSurfaceSpec(unit.SurfaceRequest, raw, renderer, nil)
			if err != nil {
				t.Fatal(err)
			}
			changed[0].Spec = unit
			dependency, err := planTaskEssayDependencies(changed)
			if err != nil {
				t.Fatal(err)
			}
			// Only the expected child specification changes; authored outer bytes stay exact.
			compositions := 0
			altered := pageShellInputs{shell: inputs.shell, content: essayDependencyTestContent{PlanPageContent: content, values: []fragmentcache.InputValue{values[0], dependency}, compositions: &compositions}}
			next, err := NewSurfaceSpec(outer.SurfaceRequest, altered, outer.Renderer, outer.Dependencies)
			if err != nil {
				t.Fatal(err)
			}
			if next.InputFingerprint == outer.InputFingerprint {
				t.Fatalf("child %s change left stale outer identity", change)
			}
			if _, err := p.PrepareSurface(context.Background(), next); err != nil || compositions != 1 {
				t.Fatalf("child %s contract change returned an old outer cache hit: %v", change, err)
			}

		})
	}
}

// Exercise the engine invariant independently of a well-behaved family: even
// a composer that ignores a child error must not publish completed parent bytes.
type ignoredChildFailureContent struct {
	PlanPageContent
	mode string
}

func (c ignoredChildFailureContent) pageContent(ctx context.Context, capability PageCapability) (*pageData, error) {
	var raw planPageInputs
	if err := json.Unmarshal(c.raw, &raw); err != nil {
		return nil, err
	}
	units, err := describePlanTaskEssays(ctx, raw.Plan)
	if err != nil {
		return nil, err
	}
	unit := units[1]
	childContext := ctx
	if c.mode == "cancel" {
		var cancel context.CancelFunc
		childContext, cancel = context.WithCancel(ctx)
		cancel()
	}
	var producer SurfaceProducer = unit.Producer
	if c.mode == "failed" {
		producer = countedPlanEssayProducer{SurfaceProducer: producer, renders: map[string]int{}, fail: unit.Task}
	}
	if c.mode == "pending" {
		producer = controlledPlanEssayProducer{SurfaceProducer: producer, mode: "pending", parent: ctx, attempts: &[]string{}}
	}
	_, _ = prepareSurfaceInput(childContext, producer, unit.Spec)
	return &pageData{Saga: &saga.Saga{Manifest: raw.Manifest}, Reviews: template.HTML("<p>Native foreground diagnostic remains available.</p>")}, nil
}
func TestSurfaceIgnoredChildFailureCannotCompleteParent(t *testing.T) {
	for _, mode := range []string{"failed", "pending", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			native := mustPlanDataset(t, planSurfaceFixture(t)).PageProducer(PageShellData{SagaID: "app", ShellVersion: "ignored-child"})
			producer := PageShellProducer{Capture: func(ctx context.Context, view CapturedViewContext, request SurfaceRequest, capability PageCapability) (PageShellCapture, error) {
				capture, err := native.Capture(ctx, view, request, capability)
				if err != nil {
					return capture, err
				}
				capture.Content = ignoredChildFailureContent{PlanPageContent: capture.Content.(PlanPageContent), mode: mode}
				return capture, nil
			}}
			store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			publications := &planEssayPublication{surfaceStore: store}
			p := SurfacePreparer{Producer: producer, Store: publications}
			request := PageShellRequest(PlanPageRequest(PlanPageArgs{Plan: "work", Section: "tasks", Task: "middle"}), RepresentationCore, PageStaticReadOnly)
			spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, request)
			if err != nil {
				t.Fatal(err)
			}
			ready, err := p.PrepareSurface(context.Background(), spec)
			if err == nil || ready.Completion != SurfaceFailed || ready.descriptor != nil {
				t.Fatal("ignored child error became a completed parent descriptor")
			}
			if !bytes.Contains(ready.Body, []byte("Native foreground diagnostic remains available.")) {
				t.Fatal("child failure discarded native foreground bytes")
			}
			key, _ := surfaceContext("ignored-child").Key()
			if _, err := p.EnsurePersist(context.Background(), key, ready); err == nil || len(publications.inputs) != 0 {
				t.Fatal("ignored child failure published entries")
			}
		})
	}
}
