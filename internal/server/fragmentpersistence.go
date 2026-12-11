package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"sync/atomic"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/store"
)

type fragmentPublishFunc func(context.Context, fragmentcache.ContextKey, fragmentcache.Descriptor, []byte) error
type fragmentPruneFunc func(context.Context, []fragmentcache.ContextKey, int) error

// fragmentPersistence is one small best-effort owner, not a render scheduler.
// Its mutex protects only intake/context bookkeeping, never storage or HTTP.
// A blocked disk writer cannot delay demand capture, lookup or rendering.
type fragmentPersistence struct {
	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	queue     chan preparedNarrativeFragment
	publish   fragmentPublishFunc
	prune     fragmentPruneFunc
	namespace fragmentcache.Namespace
	mutex     sync.Mutex
	accepting bool
	skipped   atomic.Uint32
	document  *saga.Saga
	current   fragmentcache.ContextKey
	pending   map[fragmentcache.ContextKey]int
}

func newFragmentPersistence(ctx context.Context, originalRoot string, publish fragmentPublishFunc, capacity int, prune fragmentPruneFunc) *fragmentPersistence {
	ctx, cancel := context.WithCancel(ctx)
	digest := sha256.Sum256([]byte(originalRoot))
	p := &fragmentPersistence{
		ctx: ctx, cancel: cancel, done: make(chan struct{}), queue: make(chan preparedNarrativeFragment, capacity),
		publish: publish, prune: prune, namespace: fragmentcache.Namespace{Kind: fragmentcache.LocalNamespace, ID: hex.EncodeToString(digest[:])},
		accepting: true, pending: make(map[fragmentcache.ContextKey]int),
	}
	go p.run()
	return p
}

// contextFor labels the current live narrative as a LOCAL observation. The
// opaque identity is private discovery metadata, never a proof of clean files
// or a committed tree and never part of the render-input key. No portable
// repository configuration, HEAD lookup or source comparison is required.
func (p *fragmentPersistence) contextFor(document *saga.Saga) *fragmentcache.ContextKey {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	if !p.accepting || p.ctx.Err() != nil {
		return nil
	}
	if p.document != document {
		key, err := (fragmentcache.SnapshotContext{
			Version: fragmentcache.IdentityVersion, Repository: p.namespace,
			SagaID: document.Manifest.ID, SagaPath: ".",
			Snapshot:   fragmentcache.SnapshotIdentity{Kind: fragmentcache.LocalObservation, Observation: store.EventID(time.Now())},
			Comparison: fragmentcache.Comparison{Kind: fragmentcache.NoComparison}, Renderer: narrativeRenderer(),
		}).Key()
		if err != nil {
			return nil
		}
		p.document, p.current = document, key
	}
	key := p.current
	return &key
}

// trySubmit transfers owned values without waiting for queue capacity, writer
// locks or a speculative producer. The caller may keep/reuse its ready result;
// queue bytes and descriptor slices are independent. Full/closing intake drops
// optional data, with no synchronous persistence fallback.
func (p *fragmentPersistence) trySubmit(ready preparedNarrativeFragment) bool {
	if ready.Entry == nil || !p.mutex.TryLock() {
		p.recordSkipped()
		return false
	}
	defer p.mutex.Unlock()
	if !p.accepting || p.ctx.Err() != nil || len(p.queue) == cap(p.queue) {
		p.recordSkipped()
		return false
	}
	ready.Body = append([]byte(nil), ready.Body...)
	ready.Discovery = append([]byte(nil), ready.Discovery...)
	ready.Descriptor.Dependencies = append([]fragmentcache.OutputDigest{}, ready.Descriptor.Dependencies...)
	ready.Descriptor.Headers = append([]fragmentcache.Header(nil), ready.Descriptor.Headers...)
	entry := *ready.Entry
	ready.Entry = &entry
	select {
	case p.queue <- ready:
		p.pending[entry.Context]++
		return true
	default:
		p.recordSkipped()
		return false
	}
}

// recordSkipped is a saturating diagnostic, never a durable pending/publication
// count. It needs no intake/mutation lock and uses constant memory.
func (p *fragmentPersistence) recordSkipped() {
	for value := p.skipped.Load(); value != ^uint32(0); value = p.skipped.Load() {
		if p.skipped.CompareAndSwap(value, value+1) {
			return
		}
	}
}

// retainedContexts snapshots the current local and queued/inflight roots.
// Release this bookkeeping lock before any disk work or collector lock wait.
func (p *fragmentPersistence) retainedContexts() []fragmentcache.ContextKey {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	result := make([]fragmentcache.ContextKey, 0, len(p.pending)+1)
	if p.current != "" {
		result = append(result, p.current)
	}
	for key := range p.pending {
		if key != p.current {
			result = append(result, key)
		}
	}
	return result
}

func (p *fragmentPersistence) run() {
	defer close(p.done)
	defer func() {
		p.mutex.Lock()
		defer p.mutex.Unlock()
		p.accepting = false
		clear(p.pending)
		for {
			select {
			case <-p.queue:
			default:
				return
			}
		}
	}()
	for {
		select {
		case <-p.ctx.Done():
			return
		case ready := <-p.queue:
			if p.ctx.Err() != nil {
				return
			}
			// Always carry bytes on a hit too: GC may have removed the old object.
			err := p.publish(p.ctx, ready.Entry.Context, ready.Descriptor, ready.Body)
			if err == nil && ready.DiscoveryStore != nil && len(ready.Discovery) > 0 && p.ctx.Err() == nil {
				_ = ready.DiscoveryStore.WriteDiscovery(p.ctx, ready.Descriptor.Input, ready.Discovery)
			}
			if err == nil && p.prune != nil && p.ctx.Err() == nil {
				// Keep this publication pending through cleanup. Intake/contextFor
				// only pause for the snapshot, never disk or GC. Later submissions
				// own everything needed to republish after this snapshot.
				roots := p.retainedContexts()
				_ = p.prune(p.ctx, roots, fragmentcache.DefaultRetainedContexts)
			}
			p.mutex.Lock()
			if p.pending[ready.Entry.Context]--; p.pending[ready.Entry.Context] == 0 {
				delete(p.pending, ready.Entry.Context)
			}
			p.mutex.Unlock()
		}
	}
}

func (p *fragmentPersistence) stop() {
	p.mutex.Lock()
	p.accepting = false
	p.cancel()
	p.mutex.Unlock()
	<-p.done
}
