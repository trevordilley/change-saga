package server

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"
	"time"

	"github.com/twentyideas/changesaga/internal/changeview"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitexec"

	"github.com/twentyideas/changesaga/internal/prepdiag"
)

const sharedWatchInterval = 5 * time.Second

type sharedWatchSelection struct {
	Selection   SnapshotSelection
	Identity    string
	Observation string
}

// Immutable versions are published by the observer; only the owning worker
// may acknowledge a version after validating its selected inputs and facts.
type sharedWatchVersion struct {
	selection   SnapshotSelection
	observation string
	generation  uint64
}

// Instance-local seams keep tests independent of clocks, provider discovery and
// network state. Production owns exactly one preparation/publication worker.
type sharedWatchHooks struct {
	ticks            <-chan time.Time
	observe          func(context.Context) (sharedWatchSelection, error)
	prepare          func(context.Context, SnapshotSelection) error
	publish          func(context.Context, fragmentcache.SnapshotContext, fragmentcache.Descriptor, []byte) error
	publishDiscovery func(context.Context, *fragmentcache.SharedDiscoveryUnit) error
	report           func(error)
	now              func() time.Time
	// Called after native origin acceptance; derived hosting records use their
	// own immutable publisher and must return incomplete until prerequisites exist.
	unitReady      func(context.Context, CapturedViewContext, SurfaceSpec, PrepareResult) error
	selectionReady func(context.Context, CapturedViewContext) error
	// Exact native selector admission precedes owner acquisition/Describe. It
	// carries no input fingerprint or readiness claim; unitReady binds later.
	selectSurface func(context.Context, CapturedViewContext, CatalogSurface) error
	// Bounded structural native needs, from already captured identity metadata,
	// are available together before any demand owner or Describe traversal.
	declareSurfaces func(context.Context, CapturedViewContext, []CatalogSurface) error
	// Instance-local delivery factory; production uses the native runtime with
	// the lazy background SDK. Existing native-only test hooks stay native-only.
	hosted func(context.Context, CapturedViewContext, *selectedNativeCatalog, SurfacePreparer) (*sharedHostedRuntime, error)
}

func (a *app) watchSharedCommits(ctx context.Context) {
	if a.shared.UploadBucket == "" {
		return
	}
	hooks := sharedWatchHooks{}
	if a.sharedWatch != nil {
		hooks = *a.sharedWatch
	}
	if hooks.observe == nil {
		hooks.observe = a.sharedCommitObserver()
	}
	r := &a.sharedReconcile
	if hooks.now != nil {
		r.now = hooks.now
	}
	var generation atomic.Uint64
	var issued atomic.Uint64
	var version atomic.Pointer[sharedWatchVersion]
	if hooks.prepare == nil {
		hooks.prepare = func(ctx context.Context, selection SnapshotSelection) error {
			return a.prepareSharedSelection(context.WithValue(ctx, sharedReconcileContextKey{}, r), selection)
		}
	}
	if hooks.report == nil {
		hooks.report = func(error) {}
	}
	ticks := hooks.ticks
	if ticks == nil {
		ticker := time.NewTicker(sharedWatchInterval)
		defer ticker.Stop()
		ticks = ticker.C
	}
	// Only a latest, unstarted selection is retained. No ready body queue and no
	// historical replay. The current worker owns its exact snapshot until done.
	type work struct {
		selection  SnapshotSelection
		generation uint64
		sequence   uint64
	}
	pending := make(chan work, 1)
	type completion struct {
		generation uint64
		err        error
	}
	completed := make(chan completion, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		var coveredGeneration, coveredSequence uint64
		for {
			select {
			case <-ctx.Done():
				return
			case job := <-pending:
				if job.generation <= coveredGeneration && job.sequence <= coveredSequence {
					continue
				}
				if ctx.Err() != nil {
					return
				}
				r.start()
				acceptedGeneration := job.generation
				r.current = func() bool { v := version.Load(); return v != nil && v.generation == acceptedGeneration }
				r.sameSelection = func() bool { v := version.Load(); return v != nil && reflect.DeepEqual(v.selection, job.selection) }
				r.acceptObservation = func(observation string) bool {
					v := version.Load()
					if v == nil || v.observation != observation || !reflect.DeepEqual(v.selection, job.selection) {
						return false
					}
					if acceptedGeneration == v.generation {
						return true
					}
					acceptedGeneration = v.generation
					prepdiag.Evidence("watch_version_validated", map[string]any{"generation": acceptedGeneration})
					return true
				}
				runCtx, cancelRun := context.WithTimeoutCause(ctx, sharedReconcilePassBudget, errSharedReconcilePassBudget)
				diagnostic := prepdiag.NewFromEnv()
				runCtx = prepdiag.With(runCtx, diagnostic)
				stopDeadline := context.AfterFunc(runCtx, func() {
					if errors.Is(context.Cause(runCtx), errSharedReconcilePassBudget) {
						diagnostic.Write("deadline")
					}
				})
				err := hooks.prepare(runCtx, job.selection)
				if errors.Is(context.Cause(runCtx), errSharedReconcilePassBudget) {
					err = errors.Join(err, context.DeadlineExceeded, errSharedReconcilePassBudget)
				}
				stopDeadline()
				cancelRun()
				r.finish(err)
				if diagnostic != nil {
					diagnostic.SetLedger(r.diagnosticLedger())
				}
				diagnostic.Write("complete")
				coveredGeneration = acceptedGeneration
				// Only notifications issued before this validated completion are
				// duplicates. A later retry of the SAME generation must resume its
				// retained frontier after a bounded yield or preparation failure.
				coveredSequence = issued.Load()
				select {
				case completed <- completion{acceptedGeneration, err}:
					if diagnostic != nil {
						return
					}
				case <-ctx.Done():
					return
				}

			}
		}
	}()
	defer func() { <-finished }()
	var latest sharedWatchSelection
	var seen bool
	var active bool
	var activeGeneration uint64
	var failures uint8
	var retryAt time.Time
	now := time.Now
	if hooks.now != nil {
		now = hooks.now
	}
	enqueue := func() {
		if !seen || active && activeGeneration == generation.Load() {
			return
		}
		select {
		case <-pending:
		default:
		}
		job := work{latest.Selection, generation.Load(), issued.Add(1)}
		select {
		case pending <- job:
			active = true
			activeGeneration = job.generation
		case <-ctx.Done():
		}
	}
	observe := func() {
		if ctx.Err() != nil {
			return
		}
		selection, err := hooks.observe(ctx)
		if err != nil {
			if ctx.Err() == nil {
				r.observationFailed()
				hooks.report(err)
			}
			return
		}
		changed := !seen || selection.Identity != latest.Identity
		if changed {
			latest = selection
			seen = true
			generation.Add(1)
			version.Store(&sharedWatchVersion{selection.Selection, selection.Observation, generation.Load()})
			prepdiag.Evidence("watch_generation", map[string]any{"generation": generation.Load(), "saga": selection.Selection.SagaRevision, "source": selection.Selection.SourceRevision})
			failures = 0
			retryAt = time.Time{}
		}
		if changed || !active && !now().Before(retryAt) {
			enqueue()
		}
	}
	observe()
	for {
		select {
		case <-ctx.Done():
			return
		case result := <-completed:
			if prepdiag.Enabled() {
				return
			}
			err := result.err
			// A newer pending selection may already be queued. Its ownership remains
			// active; the completion here belongs to the previous generation.
			if result.generation != activeGeneration {
				continue
			}

			active = false
			if errors.Is(err, errSharedReconcileYield) || errors.Is(err, errSharedReconcilePassBudget) {
				retryAt = now().Add(sharedWatchInterval)
			} else if err != nil {
				if failures < 255 {
					failures++
				}
				retryAt = now().Add(sharedRetryDelay(failures))
				if ctx.Err() == nil {
					hooks.report(err)
				}
			} else {
				failures = 0
				retryAt = now().Add(sharedReconcileVerify)
			}
		case <-ticks:
			observe()
		}
	}
}

func (a *app) sharedCommitObserver() func(context.Context) (sharedWatchSelection, error) {
	var sagaHead, sourceHead headReader
	var previousSaga, previousSource gitexec.RefStateEvidence
	return func(ctx context.Context) (sharedWatchSelection, error) {
		ctx, end := gitexec.BeginDetached(ctx)
		defer end()
		sagaOID := sagaHead.head(ctx, a.root)
		if !validSelectedOID(sagaOID) {
			return sharedWatchSelection{}, fmt.Errorf("shared preparation requires a committed Saga HEAD")
		}
		sourceRef := a.rng.HeadRevision()
		sourceOID := ""
		var err error
		if sourceRef == "HEAD" {
			sourceOID = sourceHead.head(ctx, a.sourceDir)
		} else {
			sourceOID, err = selectedCommit(ctx, a.sourceDir, sourceRef, "shared source selection")
		}
		if err != nil {
			return sharedWatchSelection{}, err
		}
		if !validSelectedOID(sourceOID) {
			return sharedWatchSelection{}, fmt.Errorf("shared preparation requires a committed source selection")
		}
		repository, err := localSharedWatchNamespace(a.root)
		if err != nil {
			return sharedWatchSelection{}, err
		}
		sourceNamespace, err := localSharedWatchNamespace(a.sourceDir)
		if err != nil {
			return sharedWatchSelection{}, err
		}
		selection := SnapshotSelection{SagaRoot: a.root, SagaRevision: sagaOID, Repository: repository, SourceRepository: a.sourceDir, SourceNamespace: sourceNamespace, SourceRevision: sourceOID}
		// In one repository the ordinary selected loader's Saga namespace is the
		// truthful owner convention, just as CLI export; separate roots stay explicit.
		if changeview.SameRepository(ctx, a.root, a.sourceDir) {
			selection.SourceNamespace = selection.Repository
		}
		against := ""
		if a.rng.Against != "" {
			against, err = selectedCommit(ctx, a.sourceDir, a.rng.Against, "shared comparison selection")
			if err != nil {
				return sharedWatchSelection{}, err
			}
			selection.Comparison = &SelectedRange{Base: against, Head: sourceOID}
		}
		readRefs := func(repo, role string, previous *gitexec.RefStateEvidence) (string, bool) {
			if !prepdiag.Enabled() {
				return gitexec.RefsDigest(ctx, repo)
			}
			actual, ok := gitexec.ReadRefStateEvidence(ctx, repo)
			if ok && actual.Digest != previous.Digest {
				changes := map[string]any{}
				for path, value := range actual.Inputs {
					if value != previous.Inputs[path] && len(changes) < 64 {
						changes[path] = map[string]string{"before": previous.Inputs[path], "after": value}
					}
				}
				for path, value := range previous.Inputs {
					if _, exists := actual.Inputs[path]; !exists && len(changes) < 64 {
						changes[path] = map[string]string{"before": value, "after": "removed"}
					}
				}
				prepdiag.Evidence("ref_state", map[string]any{"role": role, "before": previous.Digest, "after": actual.Digest, "changes": changes, "input_count": len(actual.Inputs), "initial": previous.Digest == ""})
				*previous = actual
			}
			return actual.Digest, ok
		}
		sagaRefs, ok := readRefs(a.root, "saga", &previousSaga)
		if !ok {
			return sharedWatchSelection{}, fmt.Errorf("shared Saga ref observation unavailable")
		}
		sourceRefs, ok := readRefs(a.sourceDir, "source", &previousSource)
		if !ok {
			return sharedWatchSelection{}, fmt.Errorf("shared source ref observation unavailable")
		}
		return sharedWatchSelection{Selection: selection, Identity: sagaOID + "\x00" + sourceOID + "\x00" + against + "\x00" + sagaRefs + "\x00" + sourceRefs, Observation: sagaRefs + "\x00" + sourceRefs}, ctx.Err()
	}
}

func (a *app) prepareSharedSelection(ctx context.Context, selection SnapshotSelection) error {
	return a.prepareSharedSelectionOnce(ctx, selection, nil)
}

func (a *app) prepareSharedSelectionOnce(ctx context.Context, selection SnapshotSelection, previous *fragmentcache.ContextKey) error {
	ctx, diagEnd := prepdiag.Span(ctx, "selection_and_catalog", "")
	defer diagEnd()
	// This accepted selection factor freezes independent saved review ranges as
	// well as the opening comparison before native producers are acquired.
	requestedSelection := selection
	selection, err := resolveSelectedNativeSelection(ctx, selection)
	if err != nil {
		return err
	}
	return ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
		ctx, cancelCapture := context.WithCancel(ctx)
		defer cancelCapture()
		observation, err := selectedNativeObservation(ctx, selected)
		if err != nil {
			return err
		}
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
		expectedReceipt := selected.View.Snapshot.FactsReceipt
		reconcile := reconcileFrom(ctx)
		confirmObservation := func() {
			if reconcile != nil && reconcile.acceptObservation != nil {
				reconcile.acceptObservation(observation)
			}
		}
		validate := func(ctx context.Context) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := selected.ValidateSourceInputs(ctx); err != nil {
				cancelCapture()
				return err
			}
			current, err := selectedNativeObservation(ctx, selected)
			if err != nil {
				return err
			}
			if current == observation {
				confirmObservation()
				return ctx.Err()
			}
			// Retain selected files/index and original settings/history while replacing
			// only the memoized Git read session. Compare actual consumed native facts,
			// not a global refs hash in every body's key.
			fresh, end := gitexec.BeginDetached(ctx)
			defer end()
			// A followed saved review ref may have moved while opening commits stayed
			// fixed. Re-resolve every originally requested range before retaining facts.
			currentSelection, err := resolveSelectedNativeSelection(fresh, requestedSelection)
			if err != nil {
				cancelCapture()
				return err
			}
			if !reflect.DeepEqual(currentSelection, selection) {
				cancelCapture()
				return fmt.Errorf("owned native observations changed during selected preparation: selected review ranges changed")
			}
			actual, err := captureSelectedNativeFacts(fresh, selected)
			if err != nil {
				return err
			}
			receipt, err := selectedNativeFactsReceipt(selected, actual)
			if err != nil {
				return err
			}
			after, err := selectedNativeObservation(ctx, selected)
			if err != nil {
				return err
			}
			if after != current || receipt != expectedReceipt {
				cancelCapture()
				return fmt.Errorf("owned native observations changed during selected preparation")
			}
			prepdiag.Evidence("native_facts_equivalent", map[string]any{"before": observation, "after": current, "receipt": receipt})
			observation = current
			confirmObservation()
			return ctx.Err()
		}
		// This bridge is borrowed only by this callback. A changed observer version
		// may continue only after the existing strict validator has acknowledged
		// that exact version. A different requested selection still yields promptly.
		if reconcile != nil && reconcile.current != nil && reconcile.sameSelection != nil {
			originalCurrent := reconcile.current
			reconcile.current = func() bool {
				if originalCurrent() {
					return true
				}
				if !reconcile.sameSelection() {
					return false
				}
				if err := validate(ctx); err != nil {
					return false
				}
				return originalCurrent()
			}
			defer func() { reconcile.current = originalCurrent }()
		}
		if err = validate(ctx); err != nil {
			return err
		}
		key, err := selected.View.Snapshot.Key()
		if err != nil {
			return err
		}
		// A conservative refs signal can change without changing this selected
		// native context. Reobserve the facts, but acquire/render/publish families
		// only for an actual context change. Repair of an incomplete same context
		// belongs to reconciliation, not repeated unconsumed-ref notifications.
		if previous != nil {
			if *previous == key {
				return nil
			}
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
		err = withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, producer SurfaceProducer, catalog ReadSurfaceCatalog) error {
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
		})
		if failureCount > len(failures) {
			failures = append(failures, fmt.Errorf("%d additional selected units incomplete", failureCount-len(failures)))
		}
		err = errors.Join(append(failures, err)...)

		if err == nil && reconcile != nil && reconcile.incomplete() {
			err = ErrSurfaceNotCompleted
		}
		if err == nil && previous != nil {
			*previous = key
		}
		return errors.Join(err, ctx.Err())
	})
}

// Independent navigation roots can retry hosted delivery after their normal
// native bytes were accepted; they do not need an unrelated full sweep first.
func sharedProductNavigationRequest(request SurfaceRequest) bool {
	if request.Kind != SurfacePageShell {
		return false
	}
	shell, ok := request.CanonicalArgs.(PageShellArgs)
	if !ok || shell.Page.Kind != SurfaceProductPage {
		return false
	}
	args, ok := shell.Page.CanonicalArgs.(ProductPageArgs)
	return ok && (args.Kind == DirectoryFeature || args.Kind == DirectoryStory || args.Kind == DirectoryCriterion)
}
