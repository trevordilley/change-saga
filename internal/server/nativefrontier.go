package server

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/preparation"
	"github.com/twentyideas/changesaga/internal/prepdiag"
)

// Native frontier retains identities/digests only. Catalogs, producers, source
// trees and body buffers stay inside the current selected callback. Delivery
// remains owned by the existing preparer/conditional publisher/hosted runtime.
type nativeFrontier struct {
	graph                  *preparation.Graph
	checkpoints            *preparation.Checkpoints
	retries                map[string]bool
	structural, enumerated bool
	active                 preparation.Work
	activeHints            []SurfaceRequest
	waiting                map[string]map[string]bool // exact delivery child -> pending parents
	waitingEdges           int
	priorityRemaining      int
}

type nativeFrontierStatus struct {
	Discovered int  `json:"discovered"`
	Queued     int  `json:"queued"`
	Waiting    int  `json:"waiting"`
	Failed     int  `json:"failed"`
	Completed  int  `json:"completed"`
	Enumerated bool `json:"enumerated"`
}

func (f *nativeFrontier) status() nativeFrontierStatus {
	s := nativeFrontierStatus{Enumerated: f.enumerated}
	for _, node := range f.graph.Snapshot().Nodes {
		s.Discovered++
		switch node.State {
		case preparation.Queued, preparation.Running:
			s.Queued++
		case preparation.Waiting:
			s.Waiting++
		case preparation.Failed:
			s.Failed++
		case preparation.Complete:
			s.Completed++
		}
	}
	return s
}

func loadNativeFrontier(ctx context.Context, cache *fragmentcache.Store, key fragmentcache.ContextKey) (*nativeFrontier, error) {
	cp, err := preparation.NewCheckpoints(cache, preparation.Limits{})
	if err != nil {
		return nil, err
	}
	g, hit, err := cp.Load(ctx, key)
	if err != nil {
		return nil, err
	}
	if hit {
		for _, record := range g.Snapshot().Nodes {
			if _, err := decodeSurfaceRequest(record.ID); err != nil {
				hit = false
				break
			}
		}
	}
	if !hit {
		g, err = preparation.New(key, preparation.Limits{})
		if err != nil {
			return nil, err
		}
	}
	f := &nativeFrontier{graph: g, checkpoints: cp, retries: map[string]bool{}, waiting: map[string]map[string]bool{}}
	for _, record := range g.Snapshot().Nodes {
		if record.State == preparation.Failed || record.Priority {
			f.retries[record.ID] = true
		}
	}
	return f, nil
}

// At most eight runnable entries jump the FIFO per pass. Priority does not
// create work or increase the existing 64-attempt preparation ceiling.
func (f *nativeFrontier) prioritize(id string) bool {
	if f.priorityRemaining > 0 && f.graph.Prioritize(id) {
		f.priorityRemaining--
		f.graph.SetPriority(id, false)
		delete(f.retries, id)
		return true
	}
	// The eight-slot share is a scheduling limit, not permission to discard a
	// known pending presentation or delivery continuation. Keep only its ID.
	if node, ok := f.graph.Node(id); ok && node.State == preparation.Queued {
		if f.retries == nil {
			f.retries = map[string]bool{}
		}
		f.retries[id] = true
		f.graph.SetPriority(id, true)
	}
	return false
}

func (f *nativeFrontier) resumePending(r *sharedReconcileState) {
	ids := make([]string, 0, len(f.retries))
	for id := range f.retries {
		ids = append(ids, id)
	}
	// Work denied its previous priority turn goes before failures that already
	// consumed one, so a permanently failing prefix cannot monopolize all eight.
	sort.Slice(ids, func(i, j int) bool {
		a, b := f.graph.Priority(ids[i]), f.graph.Priority(ids[j])
		if a != b {
			return a
		}
		return ids[i] < ids[j]
	})
	for _, id := range ids {
		if r != nil && !r.eligibleQueued(id) {
			continue
		}
		node, ok := f.graph.Node(id)
		if !ok || node.State == preparation.Complete {
			delete(f.retries, id)
			continue
		}
		if node.State == preparation.Failed {
			if err := f.graph.Retry(id); err != nil {
				continue
			}
		}
		f.prioritize(id)
	}
}

func (f *nativeFrontier) deferRunnable(work preparation.Work) {
	_ = f.graph.Release(work)
	if f.retries == nil {
		f.retries = map[string]bool{}
	}
	f.retries[work.ID] = true
	f.graph.SetPriority(work.ID, true)
}

func (f *nativeFrontier) enqueue(request SurfaceRequest) error {
	if sharedNativePrimaryPage(request) {
		for _, shell := range PageShellRepresentations(request, PageStaticReadOnly) {
			if err := f.enqueue(shell); err != nil {
				return err
			}
		}
		return nil
	}
	key, err := request.canonical()
	if err != nil {
		return err
	}
	return f.graph.Add(string(key))
}

// Spread useful native page delivery across current destinations before filling
// sibling HX/core variants. The reader's existing verified Full fallback handles
// pending HX; every original representation remains queued through normal owners.
func (f *nativeFrontier) seedRoots(requests []SurfaceRequest) error {
	for _, request := range requests {
		if sharedNativePrimaryPage(request) {
			request = PageShellRequest(request, RepresentationFull, PageStaticReadOnly)
		}
		if request.Kind == SurfacePageShell && request.Representation == RepresentationFull {
			if err := f.enqueue(request); err != nil {
				return err
			}
		}
	}
	for _, request := range requests {
		if err := f.enqueue(request); err != nil {
			return err
		}
	}
	return nil
}

func (f *nativeFrontier) completed(request SurfaceRequest, result PrepareResult, unitErr error) error {
	key, err := request.canonical()
	if err != nil || f.active.ID != string(key) {
		return err
	}
	record, ok := f.graph.Node(string(key))
	if !ok || record.State != preparation.Running {
		return nil
	}
	if result.Completion == SurfaceCompleted && result.OutputDigest != "" {
		var ids []string
		for _, dependency := range result.Dependencies {
			if sharedNativePrimaryPage(dependency) {
				for _, shell := range PageShellRepresentations(dependency, PageStaticReadOnly) {
					k, e := shell.canonical()
					if e != nil {
						return e
					}
					ids = append(ids, string(k))
				}
			} else {
				k, e := dependency.canonical()
				if e != nil {
					return e
				}
				ids = append(ids, string(k))
			}
		}
		if err := f.graph.LearnLazy(f.active, ids); err != nil {
			return err
		}
		// Presentation hints come from the owned native DTO, and can only
		// prioritize a dependency actually discovered from this same body.
		learned := map[string]bool{}
		for _, id := range ids {
			learned[id] = true
		}
		for _, hint := range f.activeHints {
			id, e := hint.canonical()
			if e != nil {
				return e
			}
			if learned[string(id)] {
				f.prioritize(string(id))
			}
		}
		// Normal-store completion can unblock a parent even when this child's own
		// public delivery is pending. The parent's unchanged runtime checks decide.
		for parent := range f.waiting[string(key)] {
			if f.graph.Retry(parent) == nil {
				delete(f.retries, parent)
				f.prioritize(parent)
			}
		}
		f.waitingEdges -= len(f.waiting[string(key)])
		delete(f.waiting, string(key))
	}
	if unitErr != nil {
		if err := f.graph.Fail(f.active, sharedSafeError(unitErr)); err != nil {
			return err
		}
		f.retries[string(key)] = true
		return nil
	}
	if result.Completion == SurfaceCompleted && result.OutputDigest != "" {
		return f.graph.Finish(f.active, result.OutputDigest)
	}
	return nil
}

// Only exact requests admitted by the normal current delivery closure enter
// this dependency index. An absent inventory owner is never invented here.
func (f *nativeFrontier) awaitDelivery(parent string, children []SurfaceRequest) error {
	for _, request := range children {
		id, err := request.canonical()
		if err != nil {
			return err
		}
		if string(id) == parent {
			continue
		}
		if old, ok := f.graph.Node(string(id)); ok && old.State == preparation.Complete {
			if err := f.graph.Invalidate(string(id)); err != nil {
				return err
			}
		}
		if old, ok := f.graph.Node(string(id)); ok && old.State == preparation.Failed {
			_ = f.graph.Retry(string(id))
			delete(f.retries, string(id))
		}
		if err = f.enqueue(request); err != nil {
			return err
		}
		f.prioritize(string(id))
		if f.waiting[string(id)] == nil {
			f.waiting[string(id)] = map[string]bool{}
		}
		if !f.waiting[string(id)][parent] {
			if f.waitingEdges >= 1000000 {
				return preparation.ErrLimit
			}
			f.waitingEdges++
			f.waiting[string(id)][parent] = true
		}
	}
	return nil
}

func (n *selectedNativeCatalog) enumerateRetainedReadSurfaces(ctx context.Context, _ CapturedViewContext, yield func(CatalogSurface) error) (resultErr error) {
	f := n.frontier
	f.priorityRemaining = 8
	defer func() {
		// Even an expired pass retains only already-owned metadata. No selected
		// tree or publisher work runs in this bounded cleanup context.
		cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := f.checkpoints.Save(cleanup, f.graph); err != nil {
			resultErr = errors.Join(resultErr, err)
		}
	}()
	if err := n.initializeNative(); err != nil {
		return err
	}
	r := reconcileFrom(ctx)
	var failures []error
	recordFailure := func(err error) {
		if err != nil && len(failures) < 8 {
			failures = append(failures, err)
		}
	}
	// Native infrastructure is freshly registered in every callback. Other root
	// identities come from current native metadata, once per process/context.
	for index, stage := range n.earlyStages {
		if f.structural && index > 0 {
			continue
		}
		if err := stage(ctx, func(request SurfaceRequest, _ SurfaceProducer) error { return f.enqueue(request) }); err != nil {
			return err
		}
	}
	if !f.structural {
		needs, err := n.DeclaredSurfaces(ctx)
		if err != nil {
			return err
		}
		roots := append([]SurfaceRequest{}, n.navigationRoots...)
		for _, need := range needs {
			roots = append(roots, need.Request)
		}
		if err := f.seedRoots(roots); err != nil {
			return err
		}
		f.structural = true
	}
	if f.enumerated && f.graph.Runnable() == 0 && r != nil {
		for _, id := range r.verificationIDs() {
			if node, ok := f.graph.Node(id); ok && node.State == preparation.Complete {
				if err := f.graph.Invalidate(id); err != nil {
					return err
				}
			}
		}
	}
	f.resumePending(r)
	seen := map[string]bool{}
	drain := func() error {
		stalled := 0
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			if r != nil {
				if err := r.boundary(); err != nil {
					return err
				}
			}
			work, ok := f.graph.Claim()
			if !ok {
				return nil
			}
			if seen[work.ID] {
				f.deferRunnable(work)
				stalled++
				if stalled >= f.graph.Runnable() {
					return nil
				}
				continue
			}
			seen[work.ID] = true
			if r != nil && !r.eligibleQueued(work.ID) {
				f.deferRunnable(work)
				stalled++
				if stalled >= f.graph.Runnable() {
					return nil
				}
				continue
			}
			stalled = 0
			request, err := decodeSurfaceRequest(work.ID)
			if err != nil {
				_ = f.graph.Fail(work, sharedSafeError(err))
				f.retries[work.ID] = true
				recordFailure(err)
				continue
			}
			err = n.visitRetained(ctx, work, request, yield)
			if errors.Is(err, errSharedReconcileYield) || ctx.Err() != nil {
				return errors.Join(err, ctx.Err())
			}
			recordFailure(err)
		}
	}
	if err := drain(); err != nil {
		return errors.Join(append(failures, err)...)
	}
	if !f.enumerated {
		// The existing complete native identity factories still own finite hidden
		// selectors and continuation catalogs. Here they only extend the queue;
		// completed prefixes perform no acquisition/Describe/Render/SDK work.
		n.seedOnly = f.enqueue
		private := n.visitPrivateSurface
		n.visitPrivateSurface = func(ctx context.Context, spec SurfaceSpec, producer SurfaceProducer) error {
			if err := n.capture.registry.Register(spec, producer); err != nil {
				return err
			}
			return f.enqueue(spec.SurfaceRequest)
		}
		err := n.enumerateLegacyReadSurfaces(ctx, n.capture.selected.View, func(CatalogSurface) error { return fmt.Errorf("native identity seeding unexpectedly prepared a body") })
		n.seedOnly = nil
		n.visitPrivateSurface = private
		if errors.Is(err, errSharedReconcileYield) || ctx.Err() != nil {
			return errors.Join(append(failures, err)...)
		}
		if err == nil {
			f.enumerated = true
		} else {
			recordFailure(err)
		}
		if err := drain(); err != nil {
			return errors.Join(append(failures, err)...)
		}
	}
	return errors.Join(failures...)
}

func (n *selectedNativeCatalog) visitRetained(ctx context.Context, work preparation.Work, request SurfaceRequest, yield func(CatalogSurface) error) (resultErr error) {
	f := n.frontier
	f.active = work
	defer func() {
		if record, ok := f.graph.Node(work.ID); ok && record.State == preparation.Running {
			_ = f.graph.Release(f.active)
		}
		f.active = preparation.Work{}
		f.activeHints = nil
	}()
	fail := func(err error) error {
		if ctx.Err() != nil || errors.Is(err, errSharedReconcileYield) {
			return err
		}
		_ = f.graph.Fail(f.active, sharedSafeError(err))
		f.retries[work.ID] = true
		if r := reconcileFrom(ctx); r != nil {
			if due, dueErr := r.dueQueued(work.ID); due && dueErr == nil {
				r.complete(work.ID, false, false, err)
			}
		}
		return err
	}
	if n.selectSurface != nil && request.Kind != surfacePlanTaskEssay {
		if err := n.selectSurface(ctx, n.capture.selected.View, CatalogSurface{Request: request, Use: ReadSurfaceUtility}); err != nil {
			return fail(err)
		}
	}
	prepdiag.Count(ctx, "frontier_describe", 1)
	spec, producer, err := n.describeNative(ctx, request, nil)
	if err != nil {
		return fail(err)
	}
	if hints, ok := spec.OwnedInputs.(interface{ initialPreparationReads() []SurfaceRequest }); ok {
		f.activeHints = hints.initialPreparationReads()
	}
	// Body-derived reads are learned once by the normal preparer, on both
	// cache hits and misses. Do not repeat an extra pre-body discovery walk.
	reads := append([]SurfaceRequest{}, spec.Dependencies...)
	deps := make([]preparation.Dependency, 0, len(reads))
	for _, read := range reads {
		if sharedNativePrimaryPage(read) {
			for _, shell := range PageShellRepresentations(read, PageStaticReadOnly) {
				key, err := shell.canonical()
				if err != nil {
					return fail(err)
				}
				deps = append(deps, preparation.Dependency{ID: string(key), Kind: preparation.Lazy})
			}
			continue
		}
		key, err := read.canonical()
		if err != nil {
			return fail(err)
		}
		deps = append(deps, preparation.Dependency{ID: string(key), Kind: preparation.Lazy})
	}
	if work.Stage == preparation.Discover {
		if err := f.graph.Describe(work, spec.InputFingerprint, deps); err != nil {
			return fail(err)
		}
	} else {
		stored, _ := f.graph.Node(work.ID)
		// Discovery is freshly checked too: an unchanged body key alone does not
		// prove that the current owner has the same lazy/continuation selectors.
		if work.Stage == preparation.Recheck {
			err = f.graph.Confirm(work, spec.InputFingerprint, deps, "")
		} else {
			expected := map[string]preparation.EdgeKind{}
			for _, d := range deps {
				expected[d.ID] = d.Kind
			}
			if stored.Input != spec.InputFingerprint || len(expected) != len(stored.Dependencies) {
				err = preparation.ErrChanged
			} else {
				for _, d := range stored.Dependencies {
					if expected[d.ID] != d.Kind {
						err = preparation.ErrChanged
						break
					}
				}
			}
			if err == nil {
				_ = f.graph.Release(work)
			}
		}
		if errors.Is(err, preparation.ErrChanged) {
			if err = f.graph.Invalidate(work.ID); err != nil {
				return err
			}
			fresh, ok := f.graph.ClaimID(work.ID)
			if !ok {
				return fmt.Errorf("native frontier lost invalidated work")
			}
			f.active = fresh
			if err = f.graph.Describe(fresh, spec.InputFingerprint, deps); err != nil {
				return fail(err)
			}
		} else if err != nil {
			return fail(err)
		}
	}
	current, ok := f.graph.ClaimID(work.ID)
	if !ok || current.Stage != preparation.Prepare {
		return fmt.Errorf("native frontier did not queue described work")
	}
	f.active = current
	if n.capture.nativeAbsence(spec) {
		if r := reconcileFrom(ctx); r != nil {
			due, err := r.dueQueued(work.ID)
			if err != nil {
				return err
			}
			if !due {
				return nil
			}
		}
		if n.observeAbsence != nil {
			if err := n.observeAbsence(ctx, spec); err != nil {
				return fail(err)
			}
		}
		if r := reconcileFrom(ctx); r != nil {
			r.complete(work.ID, false, false, nil)
		}
		return f.graph.Finish(current, fragmentcache.DigestOutput([]byte("native-absence:"+work.ID+string(spec.InputFingerprint))))
	}
	if request.Kind == surfacePlanTaskEssay && n.visitPrivateSurface != nil {
		return n.visitPrivateSurface(ctx, spec, producer)
	}
	return yield(CatalogSurface{Request: request, Use: ReadSurfaceUtility})
}
