package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/twentyideas/changesaga/internal/changeview"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Ordinary handlers capture through the same producer before lookup, and use
// the existing normal owner cache and bounded post-delivery persistence intake.
// Live feedback/polling and writes keep their existing interactive contract.
func (p *HistorySurfaceProducer) describeLive(ctx context.Context, request SurfaceRequest, args HistoryArgs) (SurfaceSpec, error) {
	a := p.native
	in := HistorySurfaceInputs{}
	switch request.LogicalPath {
	case "/api/history":
		if args.Target == "" {
			return SurfaceSpec{}, &selectionError{status: 400, message: "target is required"}
		}
		history, err := changeview.NodeHistoryWithOptions(ctx, a.root, args.Target, changeview.HistoryOptions{InventoryChecks: &in.Visuals})
		if err != nil {
			return SurfaceSpec{}, &selectionError{status: 404, message: err.Error()}
		}
		in.History = &history
	case "/api/change", "/api/layers":
		if args.Target != "" {
			return SurfaceSpec{}, fmt.Errorf("layers/change do not select a target")
		}
		in.Range = a.rng
		if !a.rng.Observe() {
			if a.layersLoader != nil {
				layers, err := a.layersLoader(ctx)
				if err != nil {
					return SurfaceSpec{}, err
				}
				if layers == nil {
					return SurfaceSpec{}, fmt.Errorf("comparison layers are unavailable")
				}
				in.Layers = layers
			} else {
				current := a.captureSnapshot(ctx)
				if current == nil {
					a.cache.mutex.Lock()
					building, done, buildErr := a.cache.building, a.cache.done, a.cache.buildErr
					a.cache.mutex.Unlock()
					if !building {
						if buildErr == nil {
							buildErr = fmt.Errorf("The saga could not be loaded.")
						}
						return SurfaceSpec{}, buildErr
					}
					in.Pending = true
					in.readiness = liveHistoryReadiness{Producer: p, Request: request, Done: done}
					return NewSurfaceSpec(request, in, narrativeRenderer(), nil)
				}
				if current.diffErr != nil {
					return SurfaceSpec{}, fmt.Errorf("The source comparison could not be loaded.")
				}
				before, err := gitdiff.ComparisonIdentity(ctx, a.sourceDir, current.changes.BaseOID, current.changes.HeadOID)
				if err != nil {
					return SurfaceSpec{}, err
				}
				resolver, resolveErr := coderesolve.New(ctx, a.sourceDir)
				if resolveErr != nil {
					return SurfaceSpec{}, resolveErr
				}
				layers, _, captureErr := changeview.Open(ctx, changeview.OpenOptions{SagaRoot: a.root, Document: current.document, Checkout: a.sourceDir, Changes: current.changes, Report: current.report, Resolver: resolver, InventoryChecks: &in.Visuals})
				resolver.Close()
				in.Layers = &layers
				err = captureErr
				if err != nil {
					return SurfaceSpec{}, fmt.Errorf("The comparison layers could not be derived: %w", err)
				}
				after, err := gitdiff.ComparisonIdentity(ctx, a.sourceDir, current.changes.BaseOID, current.changes.HeadOID)
				if err != nil {
					return SurfaceSpec{}, err
				}
				in.AttributesIdentity = before
				in.Provisional = current.provisional || current.coverageFallback || current.comparisonIdentity != before || before != after
				in.Visuals = append(in.Visuals, current.coverageVisuals...)
			}
			if request.LogicalPath == "/api/change" {
				if document, validation, err := saga.Load(a.root); err == nil && validation.Valid {
					summaries, eligible := a.reviewsForHead(ctx, document, in.Layers.HeadOID)
					for _, summary := range summaries {
						in.Reviews = append(in.Reviews, captureFeedbackReport(summary.Report))
					}
					if !eligible {
						in.Provisional = true
						return SurfaceSpec{}, &historyReadIneligible{Inputs: in}
					}
				} else {
					// Native live output formerly omitted unreadable reviews. Preserve
					// that readable output, but never label the omission immutable.
					in.Provisional = true
					return SurfaceSpec{}, &historyReadIneligible{Inputs: in}
				}
			}
		}
	default:
		return SurfaceSpec{}, fmt.Errorf("unsupported history route")
	}
	if _, err := historyInventoryVisualRequests(in.Visuals); err != nil {
		return SurfaceSpec{}, err
	}
	data, err := json.Marshal(in)
	if err != nil {
		return SurfaceSpec{}, err
	}
	var owned HistorySurfaceInputs
	if err = json.Unmarshal(data, &owned); err != nil {
		return SurfaceSpec{}, err
	}
	return NewSurfaceSpec(request, owned, narrativeRenderer(), nil)
}

// This is a same-request live fallback, not a second report/cache or a portable
// spec. Immutable intake stops before key/lookup; the handler can still render
// the already captured native diagnostics without recomputing/filtering them.
type historyReadIneligible struct{ Inputs HistorySurfaceInputs }

func (*historyReadIneligible) Error() string {
	return "required review reads are not eligible for immutable history"
}
func (e *historyReadIneligible) liveSpec(request SurfaceRequest) SurfaceSpec {
	return SurfaceSpec{SurfaceRequest: request, OwnedInputs: e.Inputs}
}

type liveHistoryReadiness struct {
	Producer *HistorySurfaceProducer
	Request  SurfaceRequest
	Done     <-chan struct{}
}

func (r liveHistoryReadiness) AwaitSurface(ctx context.Context) (SurfaceSpec, error) {
	if r.Done == nil {
		return SurfaceSpec{}, fmt.Errorf("history build has no readiness continuation")
	}
	select {
	case <-ctx.Done():
		return SurfaceSpec{}, ctx.Err()
	case <-r.Done:
	}
	state, err := r.Producer.native.snapshotState()
	if state != "ready" {
		if err == nil {
			err = fmt.Errorf("history preparation did not publish a stable report")
		}
		return SurfaceSpec{}, err
	}
	return r.Producer.DescribeSurface(ctx, CapturedViewContext{}, r.Request)
}
func (a *app) writeHistorySurface(w http.ResponseWriter, r *http.Request, request SurfaceRequest) {
	// Preserve the native observing diagnostic without requiring a Saga read.
	if request.LogicalPath == "/api/change" && a.rng.Observe() {
		http.Error(w, "Observing has no change; open the Saga with --against to compare.", 404)
		return
	}
	p := &HistorySurfaceProducer{Template: a.template, native: a}
	preparer := a.liveSurfacePreparer(p)
	spec, err := preparer.DescribeSurface(r.Context(), CapturedViewContext{}, request)
	var ready PrepareResult
	if ineligible, ok := err.(*historyReadIneligible); ok {
		ready.SurfaceResponse, err = p.RenderSurface(r.Context(), ineligible.liveSpec(request))
		if len(ready.Body) > 0 && r.Context().Err() == nil {
			err = nil
		}
	} else {
		if err != nil {
			status := 500
			if selected, ok := err.(*selectionError); ok {
				status = selected.status
			}
			http.Error(w, err.Error(), status)
			return
		}
		if spec.OwnedInputs.(HistorySurfaceInputs).Provisional {
			ready.SurfaceResponse, err = p.RenderSurface(r.Context(), spec)
			// Native live bytes remain readable, without a descriptor or lookup.
			if len(ready.Body) > 0 && r.Context().Err() == nil {
				err = nil
			}
		} else {
			ready, err = preparer.PrepareSurface(r.Context(), spec)
		}
	}
	if err != nil {
		message := "The history could not be rendered."
		if request.LogicalPath == "/api/change" {
			message = "The change could not be rendered."
		}
		http.Error(w, message, 500)
		return
	}
	w.Header().Set("Content-Type", ready.MediaType)
	for _, header := range ready.Headers {
		w.Header().Set(string(header.Name), header.Value)
	}
	w.WriteHeader(ready.Status)
	n, err := w.Write(ready.Body)
	if err == nil && n == len(ready.Body) && ready.descriptor != nil && http.NewResponseController(w).Flush() == nil && a.fragmentPersistence != nil {
		document := a.narrativeDocument(r.Context())
		if document == nil {
			return
		}
		if key := a.fragmentPersistence.contextFor(document); key != nil {
			a.fragmentPersistence.trySubmit(preparedNarrativeFragment{Discovery: ready.discovery, DiscoveryStore: ready.discoveryStore, Body: ready.Body, ContentType: ready.MediaType, Descriptor: *ready.descriptor, Entry: &fragmentcache.Entry{Version: fragmentcache.IdentityVersion, Context: *key, Surface: spec.Surface, Input: spec.InputFingerprint}})
		}
	}
}
