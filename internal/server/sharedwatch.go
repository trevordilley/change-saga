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
	ctx, endPublication := fragmentcache.BeginPublicationSession(ctx)
	defer endPublication()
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
			return a.prepareSharedJob(context.WithValue(ctx, sharedReconcileContextKey{}, r), selection)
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
		var policySelection *SnapshotSelection
		policyCtx, closePolicy := ctx, func() {}
		defer func() { closePolicy() }()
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
				if policySelection == nil || !reflect.DeepEqual(*policySelection, job.selection) || !gitexec.CommittedPolicyScopeSealed(policyCtx) {
					closePolicy()
					policyCtx, closePolicy = gitexec.BeginCommittedPolicyScope(ctx)
					selected := job.selection
					policySelection = &selected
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
				runCtx, cancelRun := context.WithTimeoutCause(policyCtx, sharedReconcilePassBudget, errSharedReconcilePassBudget)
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
	var settled bool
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
			settled = false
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
				settled = false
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
		if changed || !settled && !active && !now().Before(retryAt) {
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
				state := a.sharedStatus()
				settled = state.Stage == "entries-ready" && !state.BootstrapPending && state.Missing == 0 && state.Discovery != nil && state.Discovery.Enumerated && state.Discovery.Queued+state.Discovery.Waiting+state.Discovery.Failed == 0
				retryAt = now().Add(sharedReconcileVerify)
			}
		case <-ticks:
			observe()
		}
	}
}

func (a *app) sharedCommitObserver() func(context.Context) (sharedWatchSelection, error) {
	var sagaHead, sourceHead headReader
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
		} else if validSelectedOID(sourceRef) {
			sourceOID = sourceRef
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
			if validSelectedOID(a.rng.Against) {
				against = a.rng.Against
			} else {
				against, err = selectedCommit(ctx, a.sourceDir, a.rng.Against, "shared comparison selection")
			}
			if err != nil {
				return sharedWatchSelection{}, err
			}
			selection.Comparison = &SelectedRange{Base: against, Head: sourceOID}
		}
		// Publication follows selected commits. Unrelated refs, dirty files and
		// host Git settings do not invalidate a committed rendering job.
		identity := sagaOID + "\x00" + sourceOID + "\x00" + against
		return sharedWatchSelection{Selection: selection, Identity: identity, Observation: identity}, ctx.Err()
	}
}

func (a *app) prepareSharedSelection(ctx context.Context, selection SnapshotSelection) error {
	return a.prepareSharedSelectionOnce(ctx, selection, nil)
}

func (a *app) prepareSharedSelectionOnce(ctx context.Context, selection SnapshotSelection, previous *fragmentcache.ContextKey) error {
	return a.withSharedPreparation(ctx, selection, func(session *sharedPreparationSession) error {
		if previous != nil && *previous == session.key {
			return nil
		}
		err := session.prepare()
		if err == nil && previous != nil {
			*previous = session.key
		}
		return err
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
