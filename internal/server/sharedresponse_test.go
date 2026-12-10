package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/store"
)

// Every fake serves the accepted native records over controlled TLS. It never
// constructs a context entry; request logs prove demand directly addresses input.
type sharedResponseCDN struct {
	reader *fragmentcache.SharedReader
	mu     sync.Mutex
	paths  []string
}

func sharedResponseReader(t *testing.T, timeout time.Duration, serve http.HandlerFunc) *sharedResponseCDN {
	t.Helper()
	cdn := &sharedResponseCDN{}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cdn.mu.Lock()
		cdn.paths = append(cdn.paths, r.URL.Path)
		cdn.mu.Unlock()
		serve(w, r)
	}))
	t.Cleanup(server.Close)
	var err error
	cdn.reader, err = newSharedResponseReader(fragmentcache.SharedOptions{ReadBase: server.URL + "/native/", ReadTimeout: timeout}, server.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	return cdn
}
func (c *sharedResponseCDN) requests() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string{}, c.paths...)
}
func sharedResponseArtifacts(w http.ResponseWriter, r *http.Request, ready PrepareResult) {
	descriptorKey, _ := fragmentcache.SharedDescriptorKey(ready.descriptor.Input)
	objectKey, _ := fragmentcache.SharedObjectKey(ready.descriptor.Output)
	switch r.URL.Path {
	case "/native/" + descriptorKey:
		w.Header().Set("Content-Type", fragmentcache.SharedRecordMediaType)
		_ = json.NewEncoder(w).Encode(ready.descriptor)
	case "/native/" + objectKey:
		w.Header().Set("Content-Type", fragmentcache.SharedObjectMediaType)
		_, _ = w.Write(ready.Body)
	default:
		http.NotFound(w, r)
	}
}
func sharedResponseSeed(t *testing.T) (SurfacePreparer, SurfaceSpec, fragmentcache.ContextKey, PrepareResult) {
	t.Helper()
	p, spec, key, _ := surfaceFixture(t)
	native := p.Producer.(NarrativeSurfaceProducer)
	p.Producer = readinessProducer{NarrativeSurfaceProducer: native, render: func(ctx context.Context, s SurfaceSpec) (SurfaceResponse, error) {
		response, err := native.RenderSurface(ctx, s)
		response.Status = 206
		response.Headers = []fragmentcache.Header{{Name: fragmentcache.HeaderTotal, Value: "3"}, {Name: fragmentcache.HeaderReturned, Value: "1"}, {Name: fragmentcache.HeaderHasMore, Value: "true"}, {Name: fragmentcache.HeaderNextCursor, Value: "native"}}
		return response, err
	}}
	ready, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	return p, spec, key, ready
}

func TestSharedResponseLookupOrdering(t *testing.T) {
	for _, mode := range []string{"local-hung-cdn", "remote-absent-context", "remote-no-store", "new-commit", "missing", "bad-body", "wrong-surface", "wrong-renderer", "slow", "missing-fill", "bad-fill", "slow-fill"} {
		t.Run(mode, func(t *testing.T) {
			p, spec, key, seed := sharedResponseSeed(t)
			native := p.Producer.(readinessProducer)
			var renders, discoveries, misses int
			p.Producer = readinessProducer{NarrativeSurfaceProducer: native.NarrativeSurfaceProducer, render: func(ctx context.Context, s SurfaceSpec) (SurfaceResponse, error) {
				renders++
				if ctx.Err() != nil {
					t.Error("ordinary producer inherited expired shared budget")
				}
				return native.RenderSurface(ctx, s)
			}, discover: func(ctx context.Context, s SurfaceSpec, b []byte) ([]SurfaceRequest, error) {
				discoveries++
				if !bytes.Equal(b, seed.Body) {
					t.Error("discovery did not receive verified native bytes")
				}
				return []SurfaceRequest{spec.SurfaceRequest}, nil
			}}
			fill := func() {
				if err := p.Store.PublishContext(context.Background(), key, *seed.descriptor, seed.Body); err != nil {
					t.Error(err)
				}
			}
			if mode == "local-hung-cdn" {
				fill()
			}
			if mode == "remote-no-store" {
				p.Store = nil
			}
			cdn := sharedResponseReader(t, 40*time.Millisecond, func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(mode, "fill") && (mode != "bad-fill" || strings.Contains(r.URL.Path, "objects/")) {
					fill()
				}
				switch mode {
				case "local-hung-cdn", "slow", "slow-fill":
					<-r.Context().Done()
				case "missing", "missing-fill":
					http.NotFound(w, r)
				case "bad-body", "bad-fill":
					if strings.Contains(r.URL.Path, "objects/") {
						w.Header().Set("Content-Type", fragmentcache.SharedObjectMediaType)
						_, _ = w.Write([]byte("broken"))
					} else {
						sharedResponseArtifacts(w, r, seed)
					}
				case "wrong-surface", "wrong-renderer":
					wrong := *seed.descriptor
					if mode == "wrong-surface" {
						wrong.Surface.Representation = "wrong"
					} else {
						wrong.Renderer.ID = "wrong"
					}
					w.Header().Set("Content-Type", fragmentcache.SharedRecordMediaType)
					_ = json.NewEncoder(w).Encode(wrong)
				default:
					sharedResponseArtifacts(w, r, seed)
				}
			})
			p.Shared = cdn.reader
			if mode == "new-commit" {
				next, err := p.DescribeSurface(context.Background(), CapturedViewContext{Snapshot: surfaceContext("new-commit-no-entry")}, spec.SurfaceRequest)
				if err != nil || next.InputFingerprint != spec.InputFingerprint {
					t.Fatal("unchanged input was bound to a context", err)
				}
				spec = next
			}
			ctx := context.WithValue(context.Background(), surfaceRenderObserverKey{}, func(event surfaceRenderEvent) {
				misses++
				if event.Input != string(spec.InputFingerprint) {
					t.Error("miss observer identity")
				}
			})
			ready, err := p.PrepareSurface(ctx, spec)
			if err != nil || ready.Status != seed.Status || ready.MediaType != seed.MediaType || !reflect.DeepEqual(ready.Headers, seed.Headers) || !bytes.Equal(ready.Body, seed.Body) || ready.OutputDigest != seed.OutputDigest {
				t.Fatalf("native parity: %v %+v", err, ready)
			}
			wantRenders := 1
			if mode == "local-hung-cdn" || mode == "remote-absent-context" || mode == "remote-no-store" || mode == "new-commit" || strings.Contains(mode, "fill") {
				wantRenders = 0
			}
			if renders != wantRenders || misses != wantRenders || discoveries != 1 || len(ready.Dependencies) != 1 || len(ready.descriptor.Dependencies) != 0 {
				t.Fatalf("render/discovery/observer = %d/%d/%d, wanted renders %d", renders, discoveries, misses, wantRenders)
			}
			paths := cdn.requests()
			if mode == "local-hung-cdn" && len(paths) != 0 {
				t.Fatal("local hit used HTTPS", paths)
			}
			for _, path := range paths {
				if strings.Contains(path, "entries/") || strings.Contains(path, "contexts/") {
					t.Fatal("demand fetched context", paths)
				}
			}
			if mode == "remote-absent-context" || mode == "remote-no-store" || mode == "new-commit" {
				if len(paths) != 2 {
					t.Fatal("remote chain", paths)
				}
				if p.Store != nil {
					if _, ok := p.Store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); ok {
						t.Fatal("remote read wrote foreground cache")
					}
				}
			}
			t.Logf("GET %v; renders=%d discoveries=%d miss-observer=%d", paths, renders, discoveries, misses)
		})
	}
}

func TestSharedResponseRequestCancellation(t *testing.T) {
	p, spec, _, _ := sharedResponseSeed(t)
	native := p.Producer.(readinessProducer)
	var renders atomic.Int32
	p.Producer = readinessProducer{NarrativeSurfaceProducer: native.NarrativeSurfaceProducer, render: func(ctx context.Context, s SurfaceSpec) (SurfaceResponse, error) {
		renders.Add(1)
		return native.RenderSurface(ctx, s)
	}}
	started := make(chan struct{})
	cdn := sharedResponseReader(t, time.Second, func(w http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done() })
	p.Shared = cdn.reader
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	go func() { _, err := p.PrepareSurface(ctx, spec); finished <- err }()
	waitNarrative(t, started)
	cancel()
	if err := waitNarrative(t, finished); !errors.Is(err, context.Canceled) || renders.Load() != 0 {
		t.Fatalf("request cancellation rendered: %v %d", err, renders.Load())
	}
	// A cancelled HTTP narrative must not enter the old background wrapper/fallback.
	document := native.Document
	counts := &narrativeStageCounts{}
	preparer := countedNarrativePreparer(nil, counts)
	preparer.shared = cdn.reader
	_, eligible, err := preparer.prepareNarrativeFragmentContext(ctx, document, spec.Surface.Target, native.Template, nil)
	if !eligible || !errors.Is(err, context.Canceled) || counts.template.Load() != 0 {
		t.Fatal("narrative cancellation lost", err)
	}
}

func TestSharedResponseConsumedLiveInputs(t *testing.T) {
	document, surface, dir := narrativeInputFixture(t)
	repo := filepath.Dir(document.Root)
	serverGit(t, repo, "init", "-b", "main")
	serverGit(t, repo, "config", "user.name", "Test")
	serverGit(t, repo, "config", "user.email", "test@example.test")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-m", "original")
	head := serverGit(t, repo, "rev-parse", "HEAD")
	p := SurfacePreparer{Producer: NarrativeSurfaceProducer{Document: document, Template: serverTemplate(t)}}
	spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, NarrativeSurfaceRequest(surface.Target))
	if err != nil {
		t.Fatal(err)
	}
	seed, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	cdn := sharedResponseReader(t, time.Second, func(w http.ResponseWriter, r *http.Request) {
		// Deliberately offer the OLD native descriptor even for a dirty expected key.
		if strings.Contains(r.URL.Path, "descriptor") {
			w.Header().Set("Content-Type", fragmentcache.SharedRecordMediaType)
			_ = json.NewEncoder(w).Encode(seed.descriptor)
		} else {
			sharedResponseArtifacts(w, r, seed)
		}
	})
	for _, mode := range []string{"unchanged-new-commit", "unrelated", "dirty-body", "dirty-metadata"} {
		t.Run(mode, func(t *testing.T) {
			if mode == "unchanged-new-commit" {
				writeServerFile(t, filepath.Join(repo, "unrelated.txt"), "new commit")
				serverGit(t, repo, "add", ".")
				serverGit(t, repo, "commit", "-m", "unrelated")
				head = serverGit(t, repo, "rev-parse", "HEAD")
			}
			if mode == "unrelated" {
				writeServerFile(t, filepath.Join(repo, "unrelated.txt"), "dirty unrelated")
			}
			if mode == "dirty-body" {
				writeServerFile(t, filepath.Join(dir, "content.md"), "A captured story. Extra prose.\n")
			}
			if mode == "dirty-metadata" {
				writeServerFile(t, filepath.Join(dir, "content.md"), "A captured story.\n")
				writeServerFile(t, filepath.Join(dir, "fragment.json"), `{"version":2,"id":"story","title":"Changed title","media_type":"text/markdown","entrypoint":"content.md"}`)
			}
			current, validation, err := saga.LoadNarrative(document.Root)
			if err != nil || !validation.Valid {
				t.Fatal(err, validation)
			}
			counts := &narrativeStageCounts{}
			n := countedNarrativePreparer(nil, counts)
			n.shared = cdn.reader
			ready, eligible, err := n.prepareNarrativeFragmentContext(context.Background(), current, surface.Target, serverTemplate(t), nil)
			if err != nil || !eligible {
				t.Fatal(err)
			}
			changed := strings.HasPrefix(mode, "dirty-")
			if (ready.Descriptor.Input != spec.InputFingerprint) != changed || (counts.template.Load() == 1) != changed {
				t.Fatalf("identity/render mismatch %s renders %d", ready.Descriptor.Input, counts.template.Load())
			}
			if serverGit(t, repo, "rev-parse", "HEAD") != head {
				t.Fatal("request changed HEAD")
			}
		})
	}
}

func TestSharedResponseFlushBeforeNormalImportAndHeldMutation(t *testing.T) {
	p, spec, _, seed := sharedResponseSeed(t)
	native := p.Producer.(readinessProducer)
	cache := p.Store.(*fragmentcache.Store)
	counts := &narrativeStageCounts{}
	narrative := countedNarrativePreparer(cache, counts)
	cdn := sharedResponseReader(t, time.Second, func(w http.ResponseWriter, r *http.Request) { sharedResponseArtifacts(w, r, seed) })
	narrative.shared = cdn.reader
	locked, release, lockDone := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		lockDone <- store.WithSagaLock(cache.Root(), 2*time.Second, func() error { close(locked); <-release; return nil })
	}()
	waitNarrative(t, locked)
	var unlock sync.Once
	defer func() {
		unlock.Do(func() { close(release) })
		if err := waitNarrative(t, lockDone); err != nil {
			t.Error(err)
		}
	}()
	first := httptest.NewRecorder()
	started := make(chan preparedNarrativeFragment, 4)
	published := make(chan error, 4)
	var calls atomic.Int32
	owner := newFragmentPersistence(context.Background(), native.Document.Root, func(ctx context.Context, key fragmentcache.ContextKey, d fragmentcache.Descriptor, b []byte) error {
		if calls.Add(1) == 1 && !first.Flushed {
			t.Error("disk writer started before response Flush")
		}
		started <- preparedNarrativeFragment{Body: append([]byte{}, b...), Descriptor: d, Entry: &fragmentcache.Entry{Context: key}}
		err := cache.PublishContext(ctx, key, d, b)
		published <- err
		return err
	}, 1, cache.PruneContext)
	defer owner.stop()
	application := &app{root: native.Document.Root, sourceDir: native.Document.Root, template: native.Template, narratives: narrative, fragmentPersistence: owner}
	application.comparisonLoader = func(context.Context) (*reviewSnapshot, error) {
		t.Error("shared prose loaded source comparison")
		return nil, errors.New("unexpected comparison")
	}
	application.fragmentContent(first, fragmentRequest(spec.Surface.Target))
	offered := waitNarrative(t, started)
	if first.Code != seed.Status || first.Header().Get("Content-Type") != seed.MediaType || !bytes.Equal(first.Body.Bytes(), seed.Body) || !first.Flushed || counts.template.Load() != 0 {
		t.Fatal("remote native response parity or zero-render failed")
	}
	for _, h := range seed.Headers {
		if first.Header().Get(string(h.Name)) != h.Value {
			t.Fatal("lost native finite header", h)
		}
	}
	if !bytes.Equal(offered.Body, seed.Body) || offered.Entry.Context != owner.current || owner.namespace.Kind != fragmentcache.LocalNamespace {
		t.Fatal("remote import lost owned live identity")
	}
	// The real normal-store writer is waiting for the cross-process cache lock.
	// Foreground remote demand still completes and fills the single optional slot.
	for i := 0; i < 2; i++ {
		finished := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			w := httptest.NewRecorder()
			application.fragmentContent(w, fragmentRequest(spec.Surface.Target))
			finished <- w
		}()
		if w := waitNarrative(t, finished); !w.Flushed || w.Code != 206 {
			t.Fatal("foreground blocked/changed while mutation lock held")
		}
	}
	if owner.skipped.Load() != 1 || len(owner.queue) != 1 {
		t.Fatalf("full intake skip=%d queue=%d", owner.skipped.Load(), len(owner.queue))
	}
	if _, ok := cache.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); ok {
		t.Fatal("foreground published while mutation was locked")
	}
	unlock.Do(func() { close(release) })
	for i := 0; i < 2; i++ {
		if err := waitNarrative(t, published); err != nil {
			t.Fatal(err)
		}
	}
	hit, ok := cache.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer)
	if !ok || !bytes.Equal(hit.Body, seed.Body) || !reflect.DeepEqual(hit.Descriptor, *seed.descriptor) {
		t.Fatal("normal store did not verify imported native bytes")
	}
	// Neither HEAD nor the demand candidate supplied a committed context. The
	// only entries created by the normal writer carry the owner's LOCAL key.
	entries := 0
	err := filepath.WalkDir(filepath.Join(cache.Root(), "entries"), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var entry fragmentcache.Entry
		if err = json.Unmarshal(data, &entry); err != nil {
			return err
		}
		entries++
		if entry.Context != owner.current {
			t.Error("live bytes acquired another context")
		}
		return nil
	})
	if err != nil || entries != 1 {
		t.Fatal("live entry publication", entries, err)
	}
	before := len(cdn.requests())
	application.fragmentContent(httptest.NewRecorder(), fragmentRequest(spec.Surface.Target))
	if len(cdn.requests()) != before || counts.template.Load() != 0 {
		t.Fatal("imported local bytes did not bypass HTTPS/render")
	}
	t.Logf("Write+Flush preceded normal import; held cache lock allowed three responses, one full-intake skip; context=%s", owner.current)
}

func TestSharedResponseRemoteImportConcurrentGC(t *testing.T) {
	p, spec, key, seed := sharedResponseSeed(t)
	cdn := sharedResponseReader(t, time.Second, func(w http.ResponseWriter, r *http.Request) { sharedResponseArtifacts(w, r, seed) })
	p.Shared = cdn.reader
	ready, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	cache := p.Store.(*fragmentcache.Store)
	otherKey, err := surfaceContext("gc-other").Key()
	if err != nil {
		t.Fatal(err)
	}
	other := *ready.descriptor
	other.Input = fragmentcache.InputKey("input:v1:sha256:" + strings.Repeat("b", 64))
	otherBody := []byte("unrelated cache output")
	other.Output = fragmentcache.DigestOutput(otherBody)
	if err := cache.PublishContext(context.Background(), key, *ready.descriptor, ready.Body); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 2)
	go func() {
		for i := 0; i < 12; i++ {
			if err := cache.PublishContext(context.Background(), key, *ready.descriptor, ready.Body); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	go func() {
		for i := 0; i < 12; i++ {
			if err := cache.PublishContext(context.Background(), otherKey, other, otherBody); err != nil {
				done <- err
				return
			}
			if err := cache.PruneContext(context.Background(), nil, 1); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	hits, misses := 0, 0
	for i := 0; i < 60; i++ {
		hit, ok := cache.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer)
		if !ok {
			misses++
			continue
		}
		hits++
		if fragmentcache.DigestOutput(hit.Body) != hit.Descriptor.Output || !bytes.Equal(hit.Body, seed.Body) {
			t.Fatal("GC exposed partial import")
		}
	}
	for i := 0; i < 2; i++ {
		if err := waitNarrative(t, done); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(ready.Body, seed.Body) {
		t.Fatal("GC invalidated owned remote response")
	}
	t.Logf("GC/import concurrent lookup: verified hits=%d normal misses=%d", hits, misses)
}

func TestSharedResponseIntakeSkipBounded(t *testing.T) {
	owner := &fragmentPersistence{ctx: context.Background(), accepting: true, queue: make(chan preparedNarrativeFragment, 1), pending: map[fragmentcache.ContextKey]int{}}
	ready := preparedNarrativeFragment{Entry: &fragmentcache.Entry{Context: "owned"}}
	if !owner.trySubmit(ready) || owner.trySubmit(ready) || owner.skipped.Load() != 1 {
		t.Fatal("full intake did not count optional drop")
	}
	owner.mutex.Lock()
	finished := make(chan bool, 1)
	go func() { finished <- owner.trySubmit(ready) }()
	if waitNarrative(t, finished) {
		t.Fatal("busy intake accepted")
	}
	owner.mutex.Unlock()
	owner.accepting = false
	if owner.trySubmit(ready) || owner.skipped.Load() != 3 {
		t.Fatal("closed intake not counted")
	}
	owner.skipped.Store(^uint32(0) - 1)
	for i := 0; i < 3; i++ {
		owner.trySubmit(ready)
	}
	if owner.skipped.Load() != ^uint32(0) {
		t.Fatal("skip counter wrapped")
	}
}

func TestSharedResponseChildEssaysInheritReadAndCancellation(t *testing.T) {
	sources := planSurfaceFixture(t)
	units, err := describePlanTaskEssays(context.Background(), sources.Document.Plans[0])
	if err != nil {
		t.Fatal(err)
	}
	artifacts := map[string]PrepareResult{}
	for _, unit := range units {
		ready, err := (SurfacePreparer{Producer: unit.Producer}).PrepareSurface(context.Background(), unit.Spec)
		if err != nil {
			t.Fatal(err)
		}
		descriptor, _ := fragmentcache.SharedDescriptorKey(ready.descriptor.Input)
		object, _ := fragmentcache.SharedObjectKey(ready.descriptor.Output)
		artifacts["/native/"+descriptor], artifacts["/native/"+object] = ready, ready
	}
	for _, mode := range []string{"remote-children", "cancel-child"} {
		t.Run(mode, func(t *testing.T) {
			renders := map[string]int{}
			compositions := 0
			dataset := mustPlanDataset(t, sources)
			producer := countedPlanEssayPages(dataset, PageShellData{SagaID: "app", SagaTitle: "App", ShellVersion: "live"}, renders, &compositions, "")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cdn := sharedResponseReader(t, time.Second, func(w http.ResponseWriter, r *http.Request) {
				ready, ok := artifacts[r.URL.Path]
				if !ok {
					http.NotFound(w, r)
					return
				} // outer page misses once and composes native children
				if mode == "cancel-child" {
					cancel()
					<-r.Context().Done()
					return
				}
				sharedResponseArtifacts(w, r, ready)
			})
			p := SurfacePreparer{Producer: producer, Shared: cdn.reader}
			spec, err := p.DescribeSurface(ctx, CapturedViewContext{}, PageShellRequest(PlanPageRequest(PlanPageArgs{Plan: "work", Section: "tasks", Task: "middle"}), RepresentationCore, PageStaticReadOnly))
			if err != nil {
				t.Fatal(err)
			}
			var events []surfaceRenderEvent
			ctx = context.WithValue(ctx, surfaceRenderObserverKey{}, func(e surfaceRenderEvent) { events = append(events, e) })
			ready, err := p.PrepareSurface(ctx, spec)
			if mode == "cancel-child" {
				if !errors.Is(err, context.Canceled) || len(renders) != 0 {
					t.Fatal("child did not inherit cancellation", err, renders)
				}
			} else {
				if err != nil || len(renders) != 0 || compositions != 1 || len(ready.preparedInputs) != len(units) || len(events) != 1 {
					t.Fatalf("child shared configuration lost: %v render=%v compositions=%d inputs=%d misses=%v", err, renders, compositions, len(ready.preparedInputs), events)
				}
				// Actual live board essay entry point opts in independently of page shells.
				app := &app{narratives: narrativePreparer{shared: cdn.reader}}
				essays, prepared, err := app.prepareLivePlanEssays(ctx, sources.Document.Plans[0])
				if err != nil || len(essays) != len(units) || len(prepared) != len(units) {
					t.Fatal("live essays did not share native reader", err)
				}
			}
			t.Logf("mode=%s GET=%v native child renders=%v", mode, cdn.requests(), renders)
		})
	}
}

type sharedResponseTransport func(*http.Request) (*http.Response, error)

func (f sharedResponseTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestSharedResponseReadinessIsIOFree(t *testing.T) {
	var calls atomic.Int32
	transport := sharedResponseTransport(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, errors.New("unexpected readiness I/O")
	})
	for _, options := range []fragmentcache.SharedOptions{{}, {UploadBucket: "test-bucket"}, {ReadBase: "https://unavailable.invalid/native/"}} {
		reader, err := newSharedResponseReader(options, transport)
		if err != nil || (reader != nil) != (options.ReadBase != "") {
			t.Fatal("reader config", options, err)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("configuration issued HTTP")
	}
	// Read construction is outside optional-store initialization in the actual
	// startup path; failure to open fragments must still permit ready shutdown.
	root := validServerSaga(t)
	cacheRoot := t.TempDir()
	t.Setenv(fragmentcache.DirEnv, cacheRoot)
	writeServerFile(t, filepath.Join(cacheRoot, "fragments"), "not a directory")
	original := http.DefaultTransport
	http.DefaultTransport = transport
	defer func() { http.DefaultTransport = original }()
	for _, options := range []fragmentcache.SharedOptions{{}, {UploadBucket: "test-bucket"}, {ReadBase: "https://unavailable.invalid/native/"}} {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		ready := make(chan struct{}, 1)
		go func() {
			done <- ListenManaged(ctx, root, root, "127.0.0.1:0", false, io.Discard, ManagedOptions{Shared: options, OnReady: func(string) error { ready <- struct{}{}; cancel(); return nil }})
		}()
		waitNarrative(t, ready)
		if err := waitNarrative(t, done); err != nil {
			t.Fatal(err)
		}
		cancel()
	}
	if calls.Load() != 0 {
		t.Fatal("startup/readiness invoked HTTP")
	}
}

// Keep successful remote bytes out of persistence after native delivery fails.
func TestSharedResponseFailedDeliveryDropsCandidate(t *testing.T) {
	p, spec, _, seed := sharedResponseSeed(t)
	native := p.Producer.(readinessProducer)
	cdn := sharedResponseReader(t, time.Second, func(w http.ResponseWriter, r *http.Request) { sharedResponseArtifacts(w, r, seed) })
	for _, mode := range []string{"write", "short", "flush", "unsupported"} {
		t.Run(mode, func(t *testing.T) {
			owner := &fragmentPersistence{ctx: context.Background(), accepting: true, queue: make(chan preparedNarrativeFragment, 1), pending: map[fragmentcache.ContextKey]int{}, namespace: fragmentcache.Namespace{Kind: fragmentcache.LocalNamespace, ID: "delivery"}}
			app := &app{root: native.Document.Root, sourceDir: native.Document.Root, template: native.Template, narratives: narrativePreparer{shared: cdn.reader}, fragmentPersistence: owner}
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
				app.fragmentContent(&discardResponse{header: http.Header{}}, fragmentRequest(spec.Surface.Target))
			} else {
				app.fragmentContent(response, fragmentRequest(spec.Surface.Target))
			}
			if len(owner.queue) != 0 {
				t.Fatal("failed response imported remote candidate")
			}
		})
	}
}

func TestSharedResponseKeepsNativeShellsControlsAndUnsupportedRoutes(t *testing.T) {
	cdn := sharedResponseReader(t, time.Second, func(w http.ResponseWriter, r *http.Request) {
		t.Error("unadmitted route reached shared reader", r.URL.Path)
		http.NotFound(w, r)
	})
	root := writeAppNavSaga(t)
	baseline := newMux(&app{root: root, sourceDir: root, template: serverTemplate(t), mutationToken: "native-live-token"})
	configured := newMux(&app{root: root, sourceDir: root, template: serverTemplate(t), mutationToken: "native-live-token", narratives: narrativePreparer{shared: cdn.reader}})
	for _, path := range []string{"/", featureHref("billing"), "/personas", "/missing", "/api/fragment?target=unknown"} {
		for _, mode := range []string{"full", "hx-kept", "hx-replaced"} {
			t.Run(path+"/"+mode, func(t *testing.T) {
				held := "stale-shell"
				if mode == "hx-kept" {
					full := httptest.NewRecorder()
					baseline.ServeHTTP(full, httptest.NewRequest("GET", path, nil))
					match := shellVersionAttr.FindStringSubmatch(full.Body.String())
					if len(match) > 1 {
						held = match[1]
					}
				}
				request := func() *http.Request {
					r := httptest.NewRequest("GET", path, nil)
					if mode != "full" {
						r.Header.Set("HX-Request", "true")
						r.Header.Set("HX-Target", "page")
						r.Header.Set("X-Saga-Shell", held)
					}
					return r
				}
				a, b := httptest.NewRecorder(), httptest.NewRecorder()
				baseline.ServeHTTP(a, request())
				configured.ServeHTTP(b, request())
				if a.Code != b.Code || !reflect.DeepEqual(a.Header(), b.Header()) || !bytes.Equal(a.Body.Bytes(), b.Body.Bytes()) {
					t.Fatal("shared config changed native shell/error response")
				}
			})
		}
	}
	// Visitor-specific live feedback is deliberately outside immutable read units.
	fixture := newServerReviewFixture(t)
	app := &app{root: fixture.root, sourceDir: t.TempDir(), mutationToken: "native-live-token", narratives: narrativePreparer{shared: cdn.reader}}
	r := httptest.NewRequest("GET", "/reviews/pr-7/feedback?target=urn:change-saga:app:review:pr-7:slide:queue", nil)
	r.SetPathValue("id", "pr-7")
	response := httptest.NewRecorder()
	app.reviewFeedbackSurface(response, r)
	var feedback reviewFeedback
	if err := json.Unmarshal(response.Body.Bytes(), &feedback); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(feedback.Menu, `name="token" value="native-live-token"`) || !strings.Contains(feedback.Menu, `method="post"`) {
		t.Fatal("shared config removed live mutation controls")
	}
	// A rejected mutation request must keep its native error and never read CDN.
	handler := newMux(app)
	mutation := httptest.NewRequest("POST", "/reviews/pr-7/comment", strings.NewReader("token=wrong"))
	mutation.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rejected := httptest.NewRecorder()
	handler.ServeHTTP(rejected, mutation)
	if rejected.Code != http.StatusForbidden {
		t.Fatalf("mutation authorization changed: %d %s", rejected.Code, rejected.Body)
	}
	if len(cdn.requests()) != 0 {
		t.Fatal("shell/control/error route paid remote lookup", cdn.requests())
	}
}
