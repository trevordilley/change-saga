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

type planTaskEssayInputs struct{ Body string }

func (i planTaskEssayInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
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
	body := markdown(input.Body)
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	return SurfaceResponse{Completion: SurfaceCompleted, Body: []byte(body), MediaType: "text/html; charset=utf-8", Status: 200}, nil
}
func (planTaskEssayProducer) DiscoverReadDependencies(ctx context.Context, _ SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	return []SurfaceRequest{}, ctx.Err()
}

func preparePlanTaskEssays(ctx context.Context, plan *saga.Plan, wrap func(SurfaceProducer) SurfaceProducer) (map[string]template.HTML, error) {
	essays := map[string]template.HTML{}
	for _, task := range plan.Tasks {
		if task.Essay == "" {
			continue
		}
		args := planTaskEssayArgs{Plan: plan.ID, Task: task.ID, Target: task.Target}
		var producer SurfaceProducer = planTaskEssayProducer{args: args, inputs: planTaskEssayInputs{Body: task.Essay}}
		if wrap != nil {
			producer = wrap(producer)
		}
		request := SurfaceRequest{Kind: surfacePlanTaskEssay, Representation: RepresentationCore, LogicalPath: taskHref(plan.ID, task.ID), CanonicalArgs: args}
		spec, err := producer.DescribeSurface(ctx, CapturedViewContext{}, request)
		if err != nil {
			return nil, err
		}
		ready, err := prepareSurfaceInput(ctx, producer, spec)
		if err != nil {
			return nil, err
		}
		if ready.Completion != SurfaceCompleted {
			return nil, ErrSurfaceNotCompleted
		}
		essays[task.ID] = template.HTML(ready.Body) // #nosec G203 -- native Markdown producer/verified normal-store object.
	}
	return essays, ctx.Err()
}
func planTaskEssayHTML(task *saga.Task, essays map[string]template.HTML) template.HTML {
	if essays == nil {
		return markdown(task.Essay)
	}
	return essays[task.ID]
}
