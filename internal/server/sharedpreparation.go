package server

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/prepdiag"
)

// sharedPreparationSession owns one open committed snapshot and its lazy native
// families. Passes consume it serially inside withSharedPreparation; no source
// handle or producer is reusable after that callback closes.
type sharedPreparationSession struct {
	app           *app
	ctx           context.Context
	selected      SelectedSnapshot
	key           fragmentcache.ContextKey
	store         *fragmentcache.Store
	producer      SurfaceProducer
	catalog       ReadSurfaceCatalog
	open          bool
	failedCapture atomic.Bool
}

type sharedPreparationSessionKey struct{}

// Failed acquisition is retryable only in a fresh owner/snapshot. Delivery
// waits do not discard successful native captures from the current job.
func invalidateSharedPreparation(ctx context.Context) {
	if s, ok := ctx.Value(sharedPreparationSessionKey{}).(*sharedPreparationSession); ok {
		s.failedCapture.Store(true)
	}
}

func (a *app) withSharedPreparation(ctx context.Context, selection SnapshotSelection, visit func(*sharedPreparationSession) error) error {
	ctx, diagEnd := prepdiag.Span(ctx, "preparation_session", "")
	defer diagEnd()
	ctx, endPublication := fragmentcache.BeginPublicationSession(ctx)
	defer endPublication()
	ctx, closePolicy := gitexec.BeginCommittedPolicyScope(ctx)
	defer closePolicy()
	ctx = context.WithValue(fragmentcache.WithDisposableWrites(ctx), publicationSnapshotKey{}, true)
	return readResolvedPublicationSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
		ctx, cancelCapture := context.WithCancel(ctx)
		defer cancelCapture()
		store, err := fragmentcache.Default(selected.View.Owner)
		if err != nil {
			return err
		}
		ctx = context.WithValue(ctx, nativeAcquisitionCacheKey{}, store)
		facts, err := captureSelectedNativeFacts(ctx, selected)
		if err != nil {
			return err
		}
		if err = bindSelectedNativeFacts(&selected, &facts); err != nil {
			return err
		}
		key, err := selected.View.Snapshot.Key()
		if err != nil {
			return err
		}
		return withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, producer SurfaceProducer, catalog ReadSurfaceCatalog) error {
			session := &sharedPreparationSession{app: a, ctx: ctx, selected: selected, key: key, store: store, producer: producer, catalog: catalog, open: true}
			prepdiag.Count(ctx, "preparation_session_open", 1)
			session.ctx = context.WithValue(ctx, sharedPreparationSessionKey{}, session)
			defer func() {
				session.open = false
				session.ctx = nil
				session.selected = SelectedSnapshot{}
				session.store = nil
				session.producer = nil
				session.catalog = nil
			}()
			return visit(session)
		})
	})
}

func (s *sharedPreparationSession) prepare() error {
	if !s.open {
		return fmt.Errorf("preparation session is closed")
	}
	if err := s.ctx.Err(); err != nil {
		return err
	}
	if s.failedCapture.Load() {
		return fmt.Errorf("failed native capture requires a new preparation session")
	}
	ctx, end := prepdiag.Span(s.ctx, "preparation_pass", "")
	defer end()
	prepdiag.Count(ctx, "preparation_pass", 1)
	a, selected, key, store, producer, catalog := s.app, s.selected, s.key, s.store, s.producer, s.catalog
	// Per-pass callbacks must not chain on the retained catalog across retries.
	if native, ok := catalog.(*selectedNativeCatalog); ok {
		selectSurface, observeAbsence, visitPrivate := native.selectSurface, native.observeAbsence, native.visitPrivateSurface
		defer func() {
			native.selectSurface, native.observeAbsence, native.visitPrivateSurface = selectSurface, observeAbsence, visitPrivate
		}()
	}
	reconcile := reconcileFrom(ctx)
	validate := func(ctx context.Context) error { return ctx.Err() }
	// These objects/settings are fixed for this job. A newer observation is
	// a queued job, not evidence that the current commit became invalid.
	if reconcile != nil && reconcile.current != nil {
		originalCurrent := reconcile.current
		reconcile.current = func() bool { return ctx.Err() == nil }
		defer func() { reconcile.current = originalCurrent }()
	}
	if reconcile != nil {
		reconcile.begin(key)
	}
	publish := func(ctx context.Context, captured fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
		unit, err := fragmentcache.NewSharedPublishUnit(captured, d, b)
		if err != nil {
			return err
		}
		return unit.Publish(ctx, a.shared, nil)
	}
	if a.sharedWatch != nil && a.sharedWatch.publish != nil {
		publish = a.sharedWatch.publish
	}

	var failures []error
	failureCount := 0
	recordFailure := func(err error) {
		if err != nil {
			failureCount++
			if len(failures) < 8 {
				failures = append(failures, err)
			}
		}
	}
	if a.sharedWatch != nil && a.sharedWatch.selectionReady != nil {
		bootstrapErr := a.sharedWatch.selectionReady(ctx, selected.View)
		recordFailure(bootstrapErr)
		if reconcile != nil {
			reconcile.bootstrap(bootstrapErr)
		}
	}
	err := func() error {
		if a.sharedWatch != nil {
			if native, ok := catalog.(*selectedNativeCatalog); ok {
				native.selectSurface = a.sharedWatch.selectSurface
				if a.sharedWatch.declareSurfaces != nil {
					needs, declarationErr := native.DeclaredSurfaces(ctx)
					if declarationErr == nil {
						declarationErr = a.sharedWatch.declareSurfaces(ctx, selected.View, needs)
					}
					recordFailure(declarationErr)
					if reconcile != nil && declarationErr != nil {
						reconcile.bootstrap(declarationErr)
					}
				}
			}
		}
		preparer := SurfacePreparer{Producer: producer, Store: store, Shared: a.narratives.shared, ValidateContext: validate}
		var hosted *sharedHostedRuntime
		var hostedErr error
		if native, ok := catalog.(*selectedNativeCatalog); ok && (a.sharedWatch == nil || a.sharedWatch.hosted != nil) {
			factory := func(ctx context.Context, view CapturedViewContext, native *selectedNativeCatalog, preparer SurfacePreparer) (*sharedHostedRuntime, error) {
				return newSharedHostedRuntime(ctx, view, native, preparer, a.shared, nil)
			}
			if a.sharedWatch != nil {
				factory = a.sharedWatch.hosted
			}
			hosted, hostedErr = factory(ctx, selected.View, native, preparer)
			recordFailure(hostedErr)
			if reconcile != nil {
				reconcile.bootstrap(hostedErr)
				if hosted != nil {
					reconcile.hostedPath(hosted.projection.Requests.Config.BasePath)
				}
			}
			if hosted != nil {
				anchorErr := hosted.anchors(ctx)
				recordFailure(anchorErr)
				if reconcile != nil {
					reconcile.bootstrap(anchorErr)
				}
				native.observeAbsence = hosted.observingAbsence
				previousSelection := native.selectSurface
				native.selectSurface = func(ctx context.Context, view CapturedViewContext, surface CatalogSurface) error {
					var previousErr error
					if previousSelection != nil {
						previousErr = previousSelection(ctx, view, surface)
					}
					return errors.Join(previousErr, hosted.selectSurface(ctx, view, surface))
				}
			}
		}
		if native, ok := catalog.(*selectedNativeCatalog); ok && reconcile != nil {
			if reconcile.frontier == nil {
				frontier, err := loadNativeFrontier(ctx, store, key)
				if err != nil {
					return err
				}
				reconcile.frontier = frontier
			}
			native.frontier = reconcile.frontier
		}
		prepare := func(surface CatalogSurface, owner SurfaceProducer, described *SurfaceSpec, public bool) (unitErr error) {
			unitPreparer := preparer
			if owner != nil {
				unitPreparer.Producer = owner
			}
			id, err := surface.Request.canonical()
			if err != nil {
				return err
			}
			ctx, unitEnd := prepdiag.Span(ctx, "due_check_and_prepare", string(id))
			defer unitEnd()
			local, origin := false, false
			var prepared PrepareResult
			trackedDue := false
			defer func() {
				if native, ok := catalog.(*selectedNativeCatalog); ok && native.frontier != nil {
					unitErr = errors.Join(unitErr, native.frontier.completed(surface.Request, prepared, unitErr))
				}
				if trackedDue {
					reconcile.complete(string(id), local, origin, unitErr)
					prepdiag.Unit(ctx, string(id), local, origin, sharedSafeError(unitErr))
				}
			}()
			if reconcile != nil {
				var due bool
				request := surface.Request
				earlyHTML := request.Kind == surfaceStaticNative && request.LogicalPath == "/decks" ||
					request.Kind == SurfacePageShell && request.LogicalPath == "/" && request.Representation == RepresentationFull || sharedProductNavigationRequest(request)
				if native, ok := catalog.(*selectedNativeCatalog); ok && native.frontier != nil {
					due, err = reconcile.dueQueued(string(id))
				} else if public && earlyHTML {
					due, err = reconcile.dueDelivery(string(id))
				} else {
					due, err = reconcile.due(string(id))
				}
				if err != nil {
					return err
				}
				if !due {
					prepdiag.Count(ctx, "skipped", 1)
					return nil
				}
				prepdiag.Count(ctx, "due", 1)
				trackedDue = true
			}
			var spec SurfaceSpec
			if described != nil {
				spec = *described
			} else {
				spec, err = unitPreparer.DescribeSurface(ctx, selected.View, surface.Request)
				if err != nil {
					return err
				}
			}
			checkCtx, completedChecks := unitPreparer.withSurfaceInputs(ctx)
			if err := selectedNativeChecks(checkCtx, spec); err != nil {
				return err
			}
			checks, err := completedChecks()
			if err != nil {
				return err
			}
			result, err := unitPreparer.PrepareSurface(ctx, spec)
			if err != nil {
				return err
			}
			result.preparedInputs = append(checks, result.preparedInputs...)
			result, err = unitPreparer.EnsurePersist(ctx, key, result)
			if err != nil {
				return err
			}
			if err = validate(ctx); err != nil {
				return err
			}
			if err = ctx.Err(); err != nil {
				return err
			}
			local = true
			prepared = result
			if err := publish(ctx, selected.View.Snapshot, *result.descriptor, result.Body); err != nil {
				return err
			}
			origin = true
			// Optional discovery transfer follows native origin acceptance;
			// hosted Ready below still uses only its normal prerequisites.
			if len(result.discovery) > 0 && (a.sharedWatch == nil || a.sharedWatch.publishDiscovery != nil) {
				defer func() {
					if err := validate(ctx); err != nil {
						unitErr = errors.Join(unitErr, err)
						return
					}
					chunk, err := fragmentcache.NewSharedDiscoveryUnit(selected.View.Snapshot, *result.descriptor, result.discovery)
					if err == nil {
						if a.sharedWatch != nil {
							err = a.sharedWatch.publishDiscovery(ctx, chunk)
						} else {
							err = chunk.Publish(ctx, a.shared, nil)
						}
					}
					unitErr = errors.Join(unitErr, err)
				}()
			}
			if public {
				var readyErr error
				if a.sharedWatch != nil && a.sharedWatch.unitReady != nil {
					readyErr = a.sharedWatch.unitReady(ctx, selected.View, spec, result)
				}
				if hosted != nil {
					return errors.Join(readyErr, hosted.unitReady(ctx, selected.View, spec, result))
				}
				return errors.Join(readyErr, hostedErr)
			}
			return nil
		}
		if native, ok := catalog.(*selectedNativeCatalog); ok {
			native.visitPrivateSurface = func(ctx context.Context, spec SurfaceSpec, owner SurfaceProducer) error {
				err := prepare(CatalogSurface{Request: spec.SurfaceRequest}, owner, &spec, false)
				if errors.Is(err, errSharedReconcileYield) {
					return err
				}
				recordFailure(err)
				if native.frontier != nil {
					return err
				}
				return ctx.Err()
			}
		}
		return catalog.EnumerateReadSurfaces(ctx, selected.View, func(surface CatalogSurface) error {
			// Failed bodies stay incomplete; cancellation of the owning selected facts
			// ends this run. Ordinary unrelated surface/upload failures do not.
			err := prepare(surface, nil, nil, true)
			if errors.Is(err, errSharedReconcileYield) {
				return err
			}
			recordFailure(err)
			if native, ok := catalog.(*selectedNativeCatalog); ok && native.frontier != nil {
				return err
			}
			return ctx.Err()
		})
	}()
	if failureCount > len(failures) {
		failures = append(failures, fmt.Errorf("%d additional selected units incomplete", failureCount-len(failures)))
	}
	err = errors.Join(append(failures, err)...)

	if err == nil && reconcile != nil && reconcile.incomplete() {
		err = ErrSurfaceNotCompleted
	}
	return errors.Join(err, ctx.Err())
}

// A background job can process successive bounded chunks with its current
// owners. New selections still take over at a chunk boundary, and the worker's
// existing outer deadline/cancellation owns the entire open session.
func (a *app) prepareSharedJob(ctx context.Context, selection SnapshotSelection) error {
	r := reconcileFrom(ctx)
	if r == nil {
		return a.prepareSharedSelection(ctx, selection)
	}
	return a.withSharedPreparation(ctx, selection, func(s *sharedPreparationSession) error {
		for {
			err := s.prepare()
			if ctx.Err() != nil || s.failedCapture.Load() || !errors.Is(err, errSharedReconcileYield) || r.attemptCount() < sharedReconcileUnits || prepdiag.Enabled() || r.sameSelection != nil && !r.sameSelection() {
				return err
			}
			r.finish(err)
			r.start()
		}
	})
}
