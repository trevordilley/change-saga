package server

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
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
	if len(renders) != 0 || compositions != 0 {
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
	producer := planTaskEssayProducer{args: args, inputs: planTaskEssayInputs{Body: "# Raw A\n\nSafe **Markdown**."}}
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
	changed.OwnedInputs = planTaskEssayInputs{Body: "changed after capture"}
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
