package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/twentyideas/changesaga/internal/changeview"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitexec"
)

const sharedWatchInterval = 5 * time.Second

type sharedWatchSelection struct {
	Selection SnapshotSelection
	Identity  string
}

// Instance-local seams keep tests independent of clocks, provider discovery and
// network state. Production owns exactly one preparation/publication worker.
type sharedWatchHooks struct {
	ticks   <-chan time.Time
	observe func(context.Context) (sharedWatchSelection, error)
	prepare func(context.Context, SnapshotSelection) error
	publish func(context.Context, fragmentcache.SnapshotContext, fragmentcache.Descriptor, []byte) error
	report  func(error)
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
	if hooks.prepare == nil {
		var previous fragmentcache.ContextKey
		hooks.prepare = func(ctx context.Context, selection SnapshotSelection) error {
			return a.prepareSharedSelectionOnce(ctx, selection, &previous)
		}
	}
	if hooks.report == nil {
		hooks.report = func(err error) { log.Printf("change-saga: shared selected preparation incomplete: %v", err) }
	}
	ticks := hooks.ticks
	if ticks == nil {
		ticker := time.NewTicker(sharedWatchInterval)
		defer ticker.Stop()
		ticks = ticker.C
	}
	// Only a latest, unstarted selection is retained. No ready body queue and no
	// historical replay. The current worker owns its exact snapshot until done.
	pending := make(chan SnapshotSelection, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		for {
			select {
			case <-ctx.Done():
				return
			case selection := <-pending:
				if ctx.Err() != nil {
					return
				}
				if err := hooks.prepare(ctx, selection); err != nil && ctx.Err() == nil {
					hooks.report(err)
				}
			}
		}
	}()
	defer func() { <-finished }()
	var seen string
	observe := func() {
		if ctx.Err() != nil {
			return
		}
		selection, err := hooks.observe(ctx)
		if err != nil {
			if ctx.Err() == nil {
				hooks.report(err)
			}
			return
		}
		if selection.Identity == seen {
			return
		}
		seen = selection.Identity
		select {
		case <-pending:
		default:
		}
		select {
		case pending <- selection.Selection:
		case <-ctx.Done():
		}
	}
	observe()
	for {
		select {
		case <-ctx.Done():
			return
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
		sagaRefs, ok := gitexec.RefsDigest(ctx, a.root)
		if !ok {
			return sharedWatchSelection{}, fmt.Errorf("shared Saga ref observation unavailable")
		}
		sourceRefs, ok := gitexec.RefsDigest(ctx, a.sourceDir)
		if !ok {
			return sharedWatchSelection{}, fmt.Errorf("shared source ref observation unavailable")
		}
		return sharedWatchSelection{Selection: selection, Identity: sagaOID + "\x00" + sourceOID + "\x00" + against + "\x00" + sagaRefs + "\x00" + sourceRefs}, ctx.Err()
	}
}

func (a *app) prepareSharedSelection(ctx context.Context, selection SnapshotSelection) error {
	return a.prepareSharedSelectionOnce(ctx, selection, nil)
}

func (a *app) prepareSharedSelectionOnce(ctx context.Context, selection SnapshotSelection, previous *fragmentcache.ContextKey) error {
	// This accepted selection factor freezes independent saved review ranges as
	// well as the opening comparison before native producers are acquired.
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
		facts, err := captureSelectedNativeFacts(ctx, selected)
		if err != nil {
			return err
		}
		if err = bindSelectedNativeFacts(&selected, &facts); err != nil {
			return err
		}
		expectedReceipt := selected.View.Snapshot.FactsReceipt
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
				return ctx.Err()
			}
			// Retain selected files/index and original settings/history while replacing
			// only the memoized Git read session. Compare actual consumed native facts,
			// not a global refs hash in every body's key.
			fresh, end := gitexec.BeginDetached(ctx)
			defer end()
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
			observation = current
			return ctx.Err()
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
			*previous = key
		}
		store, err := fragmentcache.Default(selected.View.Owner)
		if err != nil {
			return err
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
		err = withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, producer SurfaceProducer, catalog ReadSurfaceCatalog) error {
			preparer := SurfacePreparer{Producer: producer, Store: store, Shared: a.narratives.shared, ValidateContext: validate}
			prepare := func(surface CatalogSurface) error {
				spec, err := preparer.DescribeSurface(ctx, selected.View, surface.Request)
				if err != nil {
					return err
				}
				checkCtx, completedChecks := preparer.withSurfaceInputs(ctx)
				if err := selectedNativeChecks(checkCtx, spec); err != nil {
					return err
				}
				checks, err := completedChecks()
				if err != nil {
					return err
				}
				result, err := preparer.PrepareSurface(ctx, spec)
				if err != nil {
					return err
				}
				result.preparedInputs = append(checks, result.preparedInputs...)
				result, err = preparer.EnsurePersist(ctx, key, result)
				if err != nil {
					return err
				}
				if err = validate(ctx); err != nil {
					return err
				}
				if err = ctx.Err(); err != nil {
					return err
				}
				return publish(ctx, selected.View.Snapshot, *result.descriptor, result.Body)
			}
			return catalog.EnumerateReadSurfaces(ctx, selected.View, func(surface CatalogSurface) error {
				// Failed bodies stay incomplete; cancellation of the owning selected facts
				// ends this run. Ordinary unrelated surface/upload failures do not.
				recordFailure(prepare(surface))
				return ctx.Err()
			})
		})
		if failureCount > len(failures) {
			failures = append(failures, fmt.Errorf("%d additional selected units incomplete", failureCount-len(failures)))
		}
		err = errors.Join(append(failures, err)...)

		return errors.Join(err, ctx.Err())
	})
}
