package server

import (
	"context"
	"html/template"
	"net/http"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

// The contextual board consumes every essay, including peer Task drawers.
// Native demand prepares those exact implementation units, never a page shell.
func (a *app) prepareLivePlanEssays(ctx context.Context, plan *saga.Plan) (map[string]template.HTML, []PrepareResult, error) {
	units, err := describePlanTaskEssays(ctx, plan)
	if err != nil {
		return nil, nil, err
	}
	essays := map[string]template.HTML{}
	var results []PrepareResult
	for _, unit := range units {
		ready, err := a.liveSurfacePreparer(unit.Producer).PrepareSurface(ctx, unit.Spec)
		if err != nil {
			return nil, nil, err
		}
		if ready.Completion != SurfaceCompleted || ready.descriptor == nil {
			return nil, nil, ErrSurfaceNotCompleted
		}
		essays[unit.Task] = template.HTML(ready.Body) // #nosec G203 -- native producer or verified normal-store bytes.
		results = append(results, ready)
	}
	return essays, results, ctx.Err()
}

// Track the existing compositor's successful delivery without buffering,
// replacing its HTML or adding a new response/persistence protocol.
type planEssayResponse struct {
	http.ResponseWriter
	status int
	failed bool
}

func (w *planEssayResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *planEssayResponse) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}
func (w *planEssayResponse) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(body)
	w.failed = w.failed || err != nil || n != len(body)
	return n, err
}
func (a *app) inShellWithPlanEssays(w http.ResponseWriter, r *http.Request, name string, view any, surfaces reviewSurfaces, document *saga.Saga, essays []PrepareResult) {
	response := &planEssayResponse{ResponseWriter: w}
	a.inShell(response, r, name, view, surfaces)
	if response.status == http.StatusOK && !response.failed && http.NewResponseController(response).Flush() == nil {
		a.submitNativePrepared(document, essays...)
	}
}

// Preserve the existing closed child owner and object/descriptor/entry format.
// Every submission is optional, bounded and occurs only after HTTP delivery.
func (a *app) submitNativePrepared(document *saga.Saga, results ...PrepareResult) {
	if a.fragmentPersistence == nil {
		return
	}
	key := a.fragmentPersistence.contextFor(document)
	if key == nil {
		return
	}
	var submit func(PrepareResult)
	submit = func(ready PrepareResult) {
		if ready.Completion != SurfaceCompleted || ready.descriptor == nil {
			return
		}
		for _, child := range ready.preparedInputs {
			submit(child)
		}
		descriptor := *ready.descriptor
		a.fragmentPersistence.trySubmit(preparedNarrativeFragment{Discovery: ready.discovery, DiscoveryStore: ready.discoveryStore, Body: ready.Body, ContentType: ready.MediaType, Descriptor: descriptor, Entry: &fragmentcache.Entry{Version: fragmentcache.IdentityVersion, Context: *key, Surface: descriptor.Surface, Input: descriptor.Input}})
	}
	for _, ready := range results {
		submit(ready)
	}
}
