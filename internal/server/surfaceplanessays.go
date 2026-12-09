package server

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Internal implementation unit at its existing Task logical selection. This
// kind is not a public HTTP route and is never added to the read catalog.
const surfacePlanTaskEssay SurfaceKind = "plan-task-essay"

type planTaskEssayArgs struct{ Plan, Task, Target string }

func (a planTaskEssayArgs) canonicalSurfaceArgs() ([]byte, error) {
	if a.Plan == "" || a.Task == "" {
		return nil, fmt.Errorf("essay requires a Plan and Task")
	}
	if _, err := (PlanPageArgs{Plan: a.Plan, Section: "tasks", Task: a.Task}).canonicalSurfaceArgs(); err != nil {
		return nil, err
	}
	if _, err := (NarrativeArgs{Target: a.Target}).canonicalSurfaceArgs(); err != nil {
		return nil, err
	}
	return json.Marshal(a)
}

type planTaskEssayInputs struct{ Body, Namespace string }

func (i planTaskEssayInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	if i.Namespace == "" {
		return nil, fmt.Errorf("Task essay requires native heading configuration")
	}
	data, err := json.Marshal(i)
	return []fragmentcache.InputValue{{Name: "native-task-essay-v1", Value: data}}, err
}

type planTaskEssayProducer struct {
	args   planTaskEssayArgs
	inputs planTaskEssayInputs
}

var _ SurfaceProducer = planTaskEssayProducer{}

func (p planTaskEssayProducer) DescribeSurface(ctx context.Context, _ CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	args, ok := request.CanonicalArgs.(planTaskEssayArgs)
	if !ok || args != p.args || request.Kind != surfacePlanTaskEssay || request.Representation != RepresentationCore || request.LogicalPath != taskHref(args.Plan, args.Task) {
		return SurfaceSpec{}, fmt.Errorf("unsupported owned Task essay selection")
	}
	return NewSurfaceSpec(request, p.inputs, narrativeRenderer(), nil)
}

func (planTaskEssayProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	input, ok := spec.OwnedInputs.(planTaskEssayInputs)
	args, typed := spec.CanonicalArgs.(planTaskEssayArgs)
	if !ok || !typed || spec.Kind != surfacePlanTaskEssay || spec.Representation != RepresentationCore || spec.LogicalPath != taskHref(args.Plan, args.Task) {
		return SurfaceResponse{}, fmt.Errorf("invalid native Task essay inputs")
	}
	body := markdownWithAnchors(input.Body, input.Namespace)
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	return SurfaceResponse{Completion: SurfaceCompleted, Body: []byte(body), MediaType: "text/html; charset=utf-8", Status: 200}, nil
}
func (planTaskEssayProducer) DiscoverReadDependencies(ctx context.Context, _ SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	return []SurfaceRequest{}, ctx.Err()
}

// These descriptions are pure and complete before either parent or child
// lookup. A parent keys the expected input fingerprints, never rendered bytes.
type planTaskEssayUnit struct {
	Task     string
	Producer planTaskEssayProducer
	Spec     SurfaceSpec
}

func describePlanTaskEssays(ctx context.Context, plan *saga.Plan) ([]planTaskEssayUnit, error) {
	units := []planTaskEssayUnit{}
	for _, task := range plan.Tasks {
		if task.Essay == "" {
			continue
		}
		args := planTaskEssayArgs{Plan: plan.ID, Task: task.ID, Target: task.Target}
		producer := planTaskEssayProducer{args: args, inputs: planTaskEssayInputs{Body: task.Essay, Namespace: "heading"}}
		request := SurfaceRequest{Kind: surfacePlanTaskEssay, Representation: RepresentationCore, LogicalPath: taskHref(plan.ID, task.ID), CanonicalArgs: args}
		spec, err := producer.DescribeSurface(ctx, CapturedViewContext{}, request)
		if err != nil {
			return nil, err
		}
		units = append(units, planTaskEssayUnit{Task: task.ID, Producer: producer, Spec: spec})
	}
	return units, ctx.Err()
}
func planTaskEssayDependencies(units []planTaskEssayUnit) (fragmentcache.InputValue, error) {
	type dependency struct {
		Task          string
		ExpectedInput fragmentcache.InputKey
	}
	deps := []dependency{}
	for _, unit := range units {
		deps = append(deps, dependency{Task: unit.Task, ExpectedInput: unit.Spec.InputFingerprint})
	}
	data, err := json.Marshal(deps)
	return fragmentcache.InputValue{Name: "native-task-essay-units-v1", Value: data}, err
}
func preparePlanTaskEssays(ctx context.Context, plan *saga.Plan, wrap func(SurfaceProducer) SurfaceProducer) (map[string]template.HTML, error) {
	units, err := describePlanTaskEssays(ctx, plan)
	if err != nil {
		return nil, err
	}
	essays := map[string]template.HTML{}
	for _, unit := range units {
		var producer SurfaceProducer = unit.Producer
		if wrap != nil {
			producer = wrap(producer)
		}
		spec, err := producer.DescribeSurface(ctx, CapturedViewContext{}, unit.Spec.SurfaceRequest)
		if err != nil {
			return nil, err
		}
		if spec.InputFingerprint != unit.Spec.InputFingerprint {
			return nil, fmt.Errorf("Task essay %s differs from described parent dependency", unit.Task)
		}
		ready, err := prepareSurfaceInput(ctx, producer, spec)
		if err != nil {
			return nil, err
		}
		if ready.Completion != SurfaceCompleted {
			return nil, ErrSurfaceNotCompleted
		}
		essays[unit.Task] = template.HTML(ready.Body) // #nosec G203 -- native Markdown producer/verified normal-store object.
	}
	return essays, ctx.Err()
}

func planTaskEssayHTML(task *saga.Task, essays map[string]template.HTML) template.HTML {
	if essays == nil {
		return markdown(task.Essay)
	}
	return essays[task.ID]
}
