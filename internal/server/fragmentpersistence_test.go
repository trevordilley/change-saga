package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

type narrativeResponse struct {
	header   http.Header
	mutex    sync.Mutex
	events   []string
	writeErr error
	short    bool
	flushErr error
}

func (w *narrativeResponse) Header() http.Header { return w.header }
func (w *narrativeResponse) WriteHeader(int)     {}
func (w *narrativeResponse) Write(body []byte) (int, error) {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	w.events = append(w.events, "write")
	if w.short {
		return len(body) - 1, nil
	}
	return len(body), w.writeErr
}
func (w *narrativeResponse) FlushError() error {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	w.events = append(w.events, "flush")
	return w.flushErr
}

func TestNarrativeFragmentResponseBeforePersistenceAndFullQueue(t *testing.T) {
	document, surface, _ := producerFixture(t, true, "text/markdown", "# Topic {#topic}\n\nA captured story.\n")
	started := make(chan preparedNarrativeFragment, 4)
	release := make(chan struct{})
	response := &narrativeResponse{header: http.Header{}}
	owner := newFragmentPersistence(context.Background(), document.Root, func(ctx context.Context, key fragmentcache.ContextKey, descriptor fragmentcache.Descriptor, body []byte) error {
		response.mutex.Lock()
		events := append([]string(nil), response.events...)
		response.mutex.Unlock()
		if len(events) < 2 || events[0] != "write" || events[1] != "flush" {
			t.Errorf("persistence started before Write/Flush: %v", events)
		}
		started <- preparedNarrativeFragment{Body: body, Descriptor: descriptor, Entry: &fragmentcache.Entry{Context: key}}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-release:
			return nil
		}
	}, 1, nil)
	defer owner.stop()
	counts := &narrativeStageCounts{}
	application := &app{root: document.Root, sourceDir: document.Root, template: serverTemplate(t), narratives: countedNarrativePreparer(nil, counts), fragmentPersistence: owner}
	application.fragmentContent(response, fragmentRequest(surface.Target))
	first := waitNarrative(t, started)
	if counts.template.Load() != 1 {
		t.Fatal("cold demand did not render once")
	}
	// The writer is blocked and a second independent demand fills its queue.
	application.fragmentContent(response, fragmentRequest(surface.Target))
	if len(owner.queue) != 1 {
		t.Fatal("expected full persistence queue")
	}
	done := make(chan struct{})
	go func() { defer close(done); application.fragmentContent(response, fragmentRequest(surface.Target)) }()
	waitNarrative(t, done)
	if counts.capture.Load() != 6 || counts.markdown.Load() != 3 || counts.template.Load() != 3 {
		t.Fatalf("direct demand joined/queued behind persistence: %d/%d/%d", counts.capture.Load(), counts.markdown.Load(), counts.template.Load())
	}
	if len(owner.queue) != 1 {
		t.Fatal("full queue should skip optional save")
	}
	if len(owner.retainedContexts()) != 1 {
		t.Fatal("context ownership seam omitted current/inflight")
	}
	owner.stop() // cancels the blocked writer, drops the queue, joins.
	select {
	case <-started:
		t.Fatal("queued publication began after cancellation")
	default:
	}
	if owner.trySubmit(first) {
		t.Fatal("shutdown accepted later intake")
	}
	if len(owner.queue) != 0 {
		t.Fatal("shutdown retained queued bytes")
	}
}

func TestNarrativeFragmentFailedResponseSkipsPersistence(t *testing.T) {
	document, surface, _ := producerFixture(t, true, "text/plain", "A captured story.\n")
	for _, mode := range []string{"write", "short", "flush", "unsupported"} {
		t.Run(mode, func(t *testing.T) {
			// An owner without a consumer makes an accidental enqueue observable.
			owner := &fragmentPersistence{ctx: context.Background(), accepting: true,
				queue: make(chan preparedNarrativeFragment, 1), pending: make(map[fragmentcache.ContextKey]int),
				namespace: fragmentcache.Namespace{Kind: fragmentcache.LocalNamespace, ID: "response-test"}}
			application := &app{root: document.Root, sourceDir: document.Root, template: serverTemplate(t), fragmentPersistence: owner}
			response := &narrativeResponse{header: http.Header{}}
			switch mode {
			case "write":
				response.writeErr = io.ErrClosedPipe
			case "short":
				response.short = true
			case "flush":
				response.flushErr = io.ErrClosedPipe
			}
			if mode == "unsupported" {
				application.fragmentContent(&discardResponse{header: http.Header{}}, fragmentRequest(surface.Target))
			} else {
				application.fragmentContent(response, fragmentRequest(surface.Target))
			}
			if len(owner.queue) != 0 {
				t.Fatal("failed response queued persistence")
			}
			if mode == "write" || mode == "short" {
				if len(response.events) != 1 {
					t.Fatalf("flushed a failed write: %v", response.events)
				}
			}
		})
	}
}

func TestNarrativeFragmentQueueOwnsHitAndProtectsPendingContext(t *testing.T) {
	document, surface, _ := producerFixture(t, true, "text/markdown", "# Topic {#topic}\n\nA captured story.\n")
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: document.Root})
	if err != nil {
		t.Fatal(err)
	}
	publishStarted := make(chan struct{}, 1)
	release := make(chan struct{})
	completed := make(chan error, 2)
	owner := newFragmentPersistence(context.Background(), document.Root, func(ctx context.Context, key fragmentcache.ContextKey, descriptor fragmentcache.Descriptor, body []byte) error {
		publishStarted <- struct{}{}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-release:
		}
		err := cache.PublishContext(ctx, key, descriptor, body)
		completed <- err
		return err
	}, 1, nil)
	defer owner.stop()
	contextKey := owner.contextFor(document)
	counts := &narrativeStageCounts{}
	p := countedNarrativePreparer(cache, counts)
	ready, _, err := p.prepareNarrativeFragment(document, surface.Target, serverTemplate(t), contextKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := cache.Publish(*contextKey, ready.Descriptor, ready.Body); err != nil {
		t.Fatal(err)
	}
	// A different local observation can reuse old bytes without rendering.
	newer := *document
	newKey := owner.contextFor(&newer)
	hit, _, err := p.prepareNarrativeFragment(document, surface.Target, serverTemplate(t), newKey)
	if err != nil || counts.template.Load() != 1 || hit.Entry.Context == *contextKey {
		t.Fatalf("new context hit rendered: %v", err)
	}
	if !owner.trySubmit(hit) {
		t.Fatal("could not enqueue hit")
	}
	waitNarrative(t, publishStarted)
	original := append([]byte(nil), hit.Body...)
	hit.Body[0] = '!'
	hit.Entry.Context = *contextKey
	// Real cleanup wins after the verified lookup but before the queued hit
	// publishes. A different input rooted in the retained context evicts the
	// queued input's descriptor and object; the queue owns both for restoration.
	other := ready.Descriptor
	other.Input = fragmentcache.InputKey("input:v1:sha256:" + strings.Repeat("a", 64))
	otherBody := []byte("another retained fragment")
	other.Output = fragmentcache.DigestOutput(otherBody)
	if err := cache.Publish(*newKey, other, otherBody); err != nil {
		t.Fatal(err)
	}
	if err := cache.PruneContext(context.Background(), []fragmentcache.ContextKey{*newKey}, 1); err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.Lookup(ready.Descriptor.Input, ready.Descriptor.Surface, ready.Descriptor.Renderer); ok {
		t.Fatal("cleanup did not evict the queued input")
	}
	owner.contextFor(document)
	if len(owner.retainedContexts()) != 2 {
		t.Fatal("pending previous context was not protected")
	}
	close(release)
	if err := waitNarrative(t, completed); err != nil {
		t.Fatal(err)
	}
	restored, ok := cache.Lookup(ready.Descriptor.Input, ready.Descriptor.Surface, ready.Descriptor.Renderer)
	if !ok || !bytes.Equal(original, restored.Body) {
		t.Fatal("hit republication did not own bytes")
	}
}

func TestNarrativeFragmentShutdownCancelsWriter(t *testing.T) {
	document, surface, _ := producerFixture(t, true, "text/plain", "A captured story.\n")
	started := make(chan struct{})
	owner := newFragmentPersistence(context.Background(), document.Root, func(ctx context.Context, _ fragmentcache.ContextKey, _ fragmentcache.Descriptor, _ []byte) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}, 1, nil)
	key := owner.contextFor(document)
	ready, _, err := (narrativePreparer{}).prepareNarrativeFragment(document, surface.Target, serverTemplate(t), key)
	if err != nil {
		t.Fatal(err)
	}
	if !owner.trySubmit(ready) {
		t.Fatal("intake failed")
	}
	waitNarrative(t, started)
	done := make(chan struct{})
	go func() { owner.stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("shutdown did not cancel and join writer")
	}
	if owner.trySubmit(ready) {
		t.Fatal("accepted after shutdown")
	}
}

func TestNarrativeFragmentPreparationErrorNoBody(t *testing.T) {
	document, surface, _ := producerFixture(t, true, "text/plain", "A captured story.\n")
	failure := errors.New("producer")
	p := narrativePreparer{render: func(*template.Template, saga.NarrativeFragmentInputs) ([]byte, string, error) {
		return []byte("partial"), "text/html", failure
	}}
	ready, eligible, err := p.prepareNarrativeFragment(document, surface.Target, serverTemplate(t), nil)
	if !errors.Is(err, failure) || !eligible || ready.Body != nil {
		t.Fatalf("producer failure exposed body: %#v %t %v", ready, eligible, err)
	}
}

// Speculative preparation may duplicate demand work, but never owns demand's
// producer slot. There is no shared render queue or singleflight to join.
func TestNarrativeFragmentDemandIndependentOfSpeculativePreparation(t *testing.T) {
	document, surface, _ := producerFixture(t, true, "text/markdown", "# Topic {#topic}\n\nA captured story.\n")
	tmpl := serverTemplate(t)
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	p := narrativePreparer{render: func(tmpl *template.Template, inputs saga.NarrativeFragmentInputs) ([]byte, string, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		return renderNarrativeFragment(tmpl, inputs)
	}}
	speculative := make(chan error, 1)
	go func() {
		_, _, err := p.prepareNarrativeFragment(document, surface.Target, tmpl, nil)
		speculative <- err
	}()
	waitNarrative(t, started)
	demand := make(chan error, 1)
	go func() { _, _, err := p.prepareNarrativeFragment(document, surface.Target, tmpl, nil); demand <- err }()
	if err := waitNarrative(t, demand); err != nil {
		t.Error(err)
	}
	close(release)
	if err := waitNarrative(t, speculative); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("independent producer invocations = %d", calls.Load())
	}
}

func TestNarrativeFragmentRetentionRootsAndForeground(t *testing.T) {
	document, surface, _ := producerFixture(t, true, "text/plain", "A captured story.\n")
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: document.Root})
	if err != nil {
		t.Fatal(err)
	}
	publishing, releasePublish := make(chan struct{}), make(chan struct{})
	collecting, releasePrune := make(chan []fragmentcache.ContextKey, 1), make(chan struct{})
	completed := make(chan error, 4)
	var publications, collections atomic.Int32
	owner := newFragmentPersistence(context.Background(), document.Root, func(ctx context.Context, key fragmentcache.ContextKey, descriptor fragmentcache.Descriptor, body []byte) error {
		if publications.Add(1) == 1 {
			close(publishing)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-releasePublish:
			}
		}
		return cache.PublishContext(ctx, key, descriptor, body)
	}, 2, func(ctx context.Context, roots []fragmentcache.ContextKey, retain int) error {
		if retain != fragmentcache.DefaultRetainedContexts {
			t.Errorf("retention target = %d", retain)
		}
		if collections.Add(1) == 1 {
			collecting <- roots
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-releasePrune:
			}
		}
		err := cache.PruneContext(ctx, roots, retain)
		completed <- err
		return err
	})
	defer owner.stop()
	first := owner.contextFor(document)
	ready, _, err := (narrativePreparer{}).prepareNarrativeFragment(document, surface.Target, serverTemplate(t), first)
	if err != nil {
		t.Fatal(err)
	}
	if !owner.trySubmit(ready) {
		t.Fatal("first intake failed")
	}
	waitNarrative(t, publishing)
	secondDoc := *document
	second := owner.contextFor(&secondDoc)
	secondReady := ready
	secondEntry := *ready.Entry
	secondEntry.Context = *second
	secondReady.Entry = &secondEntry
	if !owner.trySubmit(secondReady) {
		t.Fatal("queued intake failed")
	}
	currentDoc := *document
	current := owner.contextFor(&currentDoc)
	close(releasePublish)
	roots := waitNarrative(t, collecting)
	for _, key := range []fragmentcache.ContextKey{*first, *second, *current} {
		found := false
		for _, root := range roots {
			found = found || root == key
		}
		if !found {
			t.Fatalf("snapshot omitted current, queued or inflight root %s: %v", key, roots)
		}
	}
	// Snapshot is already taken and cleanup is blocked. Foreground contextFor
	// and intake must still finish. This later queue payload may republish after
	// any eviction performed using the earlier snapshot.
	foreground := make(chan bool, 1)
	go func() {
		latest := *document
		key := owner.contextFor(&latest)
		entry := *ready.Entry
		entry.Context = *key
		later := ready
		later.Entry = &entry
		foreground <- owner.trySubmit(later)
	}()
	if !waitNarrative(t, foreground) {
		t.Fatal("blocked cleanup prevented foreground intake")
	}
	close(releasePrune)
	for i := 0; i < 3; i++ {
		if err := waitNarrative(t, completed); err != nil {
			t.Fatal(err)
		}
	}
	if publications.Load() != 3 || collections.Load() != 3 {
		t.Fatal("successful publications did not trigger background cleanup")
	}
}

func TestNarrativeFragmentRetentionKeepsNewestContexts(t *testing.T) {
	document, surface, _ := producerFixture(t, true, "text/plain", "A captured story.\n")
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: document.Root})
	if err != nil {
		t.Fatal(err)
	}
	completed := make(chan error, 1)
	owner := newFragmentPersistence(context.Background(), document.Root, cache.PublishContext, 1, func(ctx context.Context, roots []fragmentcache.ContextKey, retain int) error {
		err := cache.PruneContext(ctx, roots, retain)
		completed <- err
		return err
	})
	defer owner.stop()
	var keys []fragmentcache.ContextKey
	var ready preparedNarrativeFragment
	for i := 0; i < 6; i++ {
		observation := *document
		key := owner.contextFor(&observation)
		keys = append(keys, *key)
		ready, _, err = (narrativePreparer{cache: cache}).prepareNarrativeFragment(document, surface.Target, serverTemplate(t), key)
		if err != nil || !owner.trySubmit(ready) {
			t.Fatalf("publication %d: %v", i, err)
		}
		if err := waitNarrative(t, completed); err != nil {
			t.Fatal(err)
		}
	}
	owner.stop()
	contexts, err := os.ReadDir(filepath.Join(cache.Root(), "entries"))
	if err != nil || len(contexts) != fragmentcache.DefaultRetainedContexts {
		t.Fatalf("retained contexts = %d, %v", len(contexts), err)
	}
	for i, key := range keys {
		_, err := os.Stat(filepath.Join(cache.Root(), "entries", strings.TrimPrefix(string(key), "context:v1:sha256:")))
		if (err == nil) != (i >= 3) {
			t.Fatalf("context %d retained = %v: %v", i, err == nil, err)
		}
	}
	if got, ok := cache.Lookup(ready.Descriptor.Input, ready.Descriptor.Surface, ready.Descriptor.Renderer); !ok || !bytes.Equal(got.Body, ready.Body) {
		t.Fatal("shared narrative evicted with an older context")
	}
}

func TestNarrativeFragmentRetentionFailureAndShutdown(t *testing.T) {
	document, surface, _ := producerFixture(t, true, "text/plain", "A captured story.\n")
	for _, fail := range []bool{true, false} {
		t.Run(fmt.Sprint("publication failure=", fail), func(t *testing.T) {
			started := make(chan struct{})
			var publications, collections atomic.Int32
			owner := newFragmentPersistence(context.Background(), document.Root, func(context.Context, fragmentcache.ContextKey, fragmentcache.Descriptor, []byte) error {
				publications.Add(1)
				if fail {
					close(started)
					return errors.New("publication failed")
				}
				return nil
			}, 1, func(ctx context.Context, _ []fragmentcache.ContextKey, _ int) error {
				collections.Add(1)
				close(started)
				<-ctx.Done()
				return ctx.Err()
			})
			defer owner.stop()
			key := owner.contextFor(document)
			ready, _, err := (narrativePreparer{}).prepareNarrativeFragment(document, surface.Target, serverTemplate(t), key)
			if err != nil || !owner.trySubmit(ready) {
				t.Fatal("could not enqueue", err)
			}
			waitNarrative(t, started)
			if !fail && !owner.trySubmit(ready) {
				t.Fatal("could not queue behind collector")
			}
			done := make(chan struct{})
			go func() { owner.stop(); close(done) }()
			waitNarrative(t, done)
			wantCollections := int32(1)
			if fail {
				wantCollections = 0
			}
			if publications.Load() != 1 || collections.Load() != wantCollections || len(owner.queue) != 0 {
				t.Fatalf("later work after failure/shutdown: publishes=%d prunes=%d queued=%d", publications.Load(), collections.Load(), len(owner.queue))
			}
			if owner.trySubmit(ready) || owner.contextFor(document) != nil {
				t.Fatal("accepted intake/context after collector shutdown")
			}
		})
	}
}
