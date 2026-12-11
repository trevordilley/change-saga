package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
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

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/planstore"
	"github.com/twentyideas/changesaga/internal/saga"
)

type watchHTTPError int

func (e watchHTTPError) Error() string       { return fmt.Sprint(int(e)) }
func (e watchHTTPError) HTTPStatusCode() int { return int(e) }

type watchObject struct {
	body  []byte
	media string
}
type watchS3 struct {
	mu      sync.Mutex
	objects map[string]watchObject
	trace   []string
}

func newWatchS3() *watchS3 { return &watchS3{objects: map[string]watchObject{}} }
func watchChecksum(b []byte) string {
	s := sha256.Sum256(b)
	return base64.StdEncoding.EncodeToString(s[:])
}
func (f *watchS3) HeadObject(ctx context.Context, in *s3.HeadObjectInput, _ ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := aws.ToString(in.Key)
	f.trace = append(f.trace, "HEAD "+key)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v, ok := f.objects[key]
	if !ok {
		return nil, watchHTTPError(404)
	}
	return &s3.HeadObjectOutput{ContentLength: aws.Int64(int64(len(v.body))), ContentType: aws.String(v.media), ChecksumSHA256: aws.String(watchChecksum(v.body))}, nil
}
func (f *watchS3) PutObject(ctx context.Context, in *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := aws.ToString(in.Key)
	f.trace = append(f.trace, "PUT "+key)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if aws.ToString(in.IfNoneMatch) != "*" {
		return nil, errors.New("unconditional put")
	}
	if _, ok := f.objects[key]; ok {
		return nil, watchHTTPError(412)
	}
	b, err := io.ReadAll(in.Body)
	if err != nil {
		return nil, err
	}
	if aws.ToString(in.ChecksumSHA256) != watchChecksum(b) {
		return nil, errors.New("checksum mismatch")
	}
	f.objects[key] = watchObject{b, aws.ToString(in.ContentType)}
	return &s3.PutObjectOutput{}, nil
}
func (f *watchS3) GetObject(ctx context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := aws.ToString(in.Key)
	f.trace = append(f.trace, "GET "+key)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v, ok := f.objects[key]
	if !ok {
		return nil, watchHTTPError(404)
	}
	return &s3.GetObjectOutput{Body: io.NopCloser(bytes.NewReader(v.body)), ContentLength: aws.Int64(int64(len(v.body))), ContentType: aws.String(v.media), ChecksumSHA256: aws.String(watchChecksum(v.body))}, nil
}
func (f *watchS3) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	v, ok := f.objects[strings.TrimPrefix(r.URL.Path, "/native/")]
	f.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", v.media)
	_, _ = w.Write(v.body)
}
func (f *watchS3) publish(options fragmentcache.SharedOptions) func(context.Context, fragmentcache.SnapshotContext, fragmentcache.Descriptor, []byte) error {
	return func(ctx context.Context, c fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
		u, err := fragmentcache.NewSharedPublishUnit(c, d, b)
		if err != nil {
			return err
		}
		return u.Publish(ctx, options, f)
	}
}
func watchReceive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(30 * time.Second):
		t.Fatal("worker did not progress")
		var z T
		return z
	}
}

func watchNarrativeFixture(t *testing.T) (*app, string, string) {
	t.Helper()
	doc, _, first := narrativeInputFixture(t)
	root := doc.Root
	repo := filepath.Dir(root)
	second := filepath.Join(root, "___features", "core.feature", "other.fragment")
	writeServerFile(t, filepath.Join(second, "fragment.json"), `{"version":2,"id":"other","title":"Other","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeServerFile(t, filepath.Join(second, "content.md"), "Unchanged second story.\n")
	serverGit(t, repo, "init", "-q", "-b", "main")
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/app.git")
	serverGit(t, repo, "config", "user.name", "Watch test")
	serverGit(t, repo, "config", "user.email", "watch@example.test")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "Selected stories")
	t.Setenv(fragmentcache.DirEnv, t.TempDir())
	a := &app{root: root, sourceDir: repo, template: serverTemplate(t), shared: fragmentcache.SharedOptions{UploadBucket: "test-bucket"}}
	return a, first, second
}
func watchObserved(t *testing.T, a *app) SnapshotSelection {
	t.Helper()
	s, err := a.sharedCommitObserver()(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return s.Selection
}

func TestSharedWatchIdleNativeIncrementalAndRemoteReuse(t *testing.T) {
	a, first, _ := watchNarrativeFixture(t)
	remote := newWatchS3()
	var captures []fragmentcache.SnapshotContext
	a.sharedWatch = &sharedWatchHooks{publish: func(ctx context.Context, c fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
		if d.Surface.Representation == "narrative-html" {
			captures = append(captures, c)
		}
		return remote.publish(a.shared)(ctx, c, d, b)
	}}
	counts := map[string]int{}
	narrativeCounts := map[string]int{}
	ctx := context.WithValue(t.Context(), surfaceRenderObserverKey{}, func(e surfaceRenderEvent) {
		counts[e.Input]++
		if e.Kind == string(SurfaceNarrative) {
			narrativeCounts[e.CanonicalRequest]++
		}
	})
	run := func() {
		t.Helper()
		if err := a.prepareSharedSelection(ctx, watchObserved(t, a)); err != nil {
			t.Fatal(err)
		}
	}
	run()
	if len(captures) != 2 {
		t.Fatalf("native narratives published %d", len(captures))
	}
	firstRequest, _ := NarrativeSurfaceRequest(saga.FragmentTarget("capture", "story")).canonical()
	secondRequest, _ := NarrativeSurfaceRequest(saga.FragmentTarget("capture", "other")).canonical()
	if narrativeCounts[string(firstRequest)] != 1 || narrativeCounts[string(secondRequest)] != 1 {
		t.Fatal("initial native narrative renders", narrativeCounts)
	}
	narrativeCounts = map[string]int{}
	before := map[string]int{}
	for k, v := range counts {
		before[k] = v
	}
	writeServerFile(t, filepath.Join(first, "content.md"), "A captured story.\n\nChanged paragraph.\n")
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "One story changes")
	run()
	if narrativeCounts[string(firstRequest)] != 1 || narrativeCounts[string(secondRequest)] != 0 {
		t.Fatal("one changed fragment did not render 1/0", narrativeCounts)
	}
	t.Log("changed fragment renders=1, unchanged sibling renders=0")
	var changed, unchanged int
	for k, v := range counts {
		if before[k] == 0 {
			changed += v
		} else if v == before[k] {
			unchanged++
		}
	}
	// Count native narrative renders separately: the cache keys remain the exact
	// old schema, so we can check these two fragments directly in the trace below.
	if changed == 0 || unchanged == 0 {
		t.Fatal("incremental native preparation did not reuse inputs", changed, unchanged)
	}
	last := captures[len(captures)-1]
	old := captures[0]
	oldKey, _ := old.Key()
	lastKey, _ := last.Key()
	if oldKey == lastKey {
		t.Fatal("new commit did not get new entries")
	}
	// Leave the CDN descriptors/objects intact, remove local cache entirely and
	// advance an unrelated source file. The new context entries cannot exist.
	writeServerFile(t, filepath.Join(a.sourceDir, "unrelated.txt"), "unrelated\n")
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "Unrelated source")
	t.Setenv(fragmentcache.DirEnv, t.TempDir())
	cdn := sharedResponseReader(t, 2*time.Second, remote.serve)
	a.narratives.shared = cdn.reader
	counts = map[string]int{}
	narrativeCounts = map[string]int{}
	remote.mu.Lock()
	previousKeys := map[string]bool{}
	for key := range remote.objects {
		previousKeys[key] = true
	}
	remote.trace = nil
	remote.mu.Unlock()
	run()
	if len(narrativeCounts) != 0 {
		t.Fatalf("remote unchanged prose rerendered %v", narrativeCounts)
	}
	for _, path := range cdn.requests() {
		if strings.Contains(path, "contexts/") || strings.Contains(path, "entries/") {
			t.Fatal("read required new context entry", path)
		}
	}
	remote.mu.Lock()
	defer remote.mu.Unlock()
	puts := 0
	for _, op := range remote.trace {
		if strings.HasPrefix(op, "PUT ") {
			puts++
			if previousKeys[strings.TrimPrefix(op, "PUT ")] {
				t.Fatal("unchanged record rewritten", op)
			}
		}
	}
	if puts == 0 {
		t.Fatal("missing new context entry publications")
	}
	t.Logf("remote unchanged prose: renders=0, conditional new record PUTs=%d, commit-sensitive renders=%d", puts, len(counts))
}

func TestSharedWatchDirtyPersistedBytesNeverRelabelled(t *testing.T) {
	a, first, _ := watchNarrativeFixture(t)
	selection := watchObserved(t, a)
	writeServerFile(t, filepath.Join(first, "content.md"), "A captured story.\n\nDIRTY working paragraph.\n")
	document := mustSelectedDocument(t, a.root)
	producer := NarrativeSurfaceProducer{Document: document, Template: a.template}
	request := NarrativeSurfaceRequest(saga.FragmentTarget("capture", "story"))
	spec, err := producer.DescribeSurface(t.Context(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := fragmentcache.Default(fragmentcache.CacheOwner{SagaRoot: a.root})
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Producer: producer, Store: cache}
	ready, err := p.PrepareSurface(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	local := surfaceContext("dirty-watch")
	key, _ := local.Key()
	if _, err = p.EnsurePersist(t.Context(), key, ready); err != nil {
		t.Fatal(err)
	}
	var published []byte
	var publishedInput fragmentcache.InputKey
	renders := 0
	a.sharedWatch = &sharedWatchHooks{publish: func(_ context.Context, _ fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
		if d.Surface.Target == spec.Surface.Target {
			published = append([]byte{}, b...)
			publishedInput = d.Input
		}
		return nil
	}}
	ctx := context.WithValue(t.Context(), surfaceRenderObserverKey{}, func(e surfaceRenderEvent) {
		if e.Kind == string(SurfaceNarrative) {
			renders++
		}
	})
	if err = a.prepareSharedSelection(ctx, selection); err != nil {
		t.Fatal(err)
	}
	if publishedInput == spec.InputFingerprint || bytes.Contains(published, []byte("DIRTY")) || !bytes.Contains(published, []byte("captured story")) || renders != 2 {
		t.Fatalf("dirty match: input=%s renders=%d body=%s", publishedInput, renders, published)
	}
	if data, _ := os.ReadFile(filepath.Join(first, "content.md")); !bytes.Contains(data, []byte("DIRTY")) {
		t.Fatal("worker changed authored files")
	}
}

func TestSharedWatchIdleCoalescingAndStopJoin(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	a.fresh.asked = time.Now().Add(-pollIdle - time.Hour)
	ticks := make(chan time.Time, 8)
	started := make(chan string, 4)
	released := make(chan struct{})
	observed := make(chan struct{}, 8)
	var observeCalls, prepareCalls atomic.Int32
	var current atomic.Int32
	current.Store(1)
	hooks := &sharedWatchHooks{ticks: ticks, observe: func(ctx context.Context) (sharedWatchSelection, error) {
		observeCalls.Add(1)
		n := fmt.Sprint(current.Load())
		observed <- struct{}{}
		return sharedWatchSelection{Selection: SnapshotSelection{SagaRevision: n}, Identity: n}, ctx.Err()
	}, prepare: func(ctx context.Context, s SnapshotSelection) error {
		prepareCalls.Add(1)
		started <- s.SagaRevision
		if s.SagaRevision == "1" {
			select {
			case <-released:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if s.SagaRevision == "3" {
			<-ctx.Done()
		}
		return ctx.Err()
	}, report: func(error) {}}
	a.sharedWatch = hooks
	stop := a.startWatching(t.Context())
	if got := watchReceive(t, started); got != "1" {
		t.Fatal(got)
	}
	watchReceive(t, observed)
	current.Store(2)
	ticks <- time.Now().Add(pollIdle + time.Hour)
	watchReceive(t, observed)
	current.Store(3)
	ticks <- time.Now().Add(2*pollIdle + time.Hour)
	watchReceive(t, observed)
	ticks <- time.Now()
	watchReceive(t, observed) // previous tick has enqueued selection 3
	close(released)
	if got := watchReceive(t, started); got != "3" {
		t.Fatalf("did not coalesce latest: %s", got)
	}
	stop()
	beforeReads, beforeRuns := observeCalls.Load(), prepareCalls.Load()
	ticks <- time.Now()
	time.Sleep(20 * time.Millisecond)
	if observeCalls.Load() != beforeReads || prepareCalls.Load() != beforeRuns || beforeRuns != 2 {
		t.Fatal("work continued after join")
	}
}

func TestSharedWatchUploadDisabledDoesNothing(t *testing.T) {
	a := &app{sharedWatch: &sharedWatchHooks{observe: func(context.Context) (sharedWatchSelection, error) {
		t.Fatal("disabled worker read Git")
		return sharedWatchSelection{}, nil
	}}}
	a.watchSharedCommits(t.Context())
}

func TestSharedWatchActualNativePlanCodeAssetAndFailureIsolation(t *testing.T) {
	f, _, _ := pinnedTaskFixture(t)
	fragment := filepath.Join(serverFeatureDir(f.root), "watch.fragment")
	writeServerFile(t, filepath.Join(fragment, "fragment.json"), `{"version":2,"id":"watch","title":"Watch","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeServerFile(t, filepath.Join(fragment, "content.md"), "Native shared prose.\n")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Native shared prose")
	// A second unit will be forced to fail publication; ready siblings must be
	// emitted before and after it through the actual native catalog.
	t.Setenv(fragmentcache.DirEnv, t.TempDir())
	a := &app{root: f.root, sourceDir: f.repo, shared: fragmentcache.SharedOptions{UploadBucket: "test-bucket"}}
	seen := map[string]int{}
	failed := false
	afterFailure := 0
	a.sharedWatch = &sharedWatchHooks{publish: func(_ context.Context, c fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
		seen[d.Surface.Representation]++
		if c.Snapshot.Commit == "" || c.FactsReceipt == "" {
			t.Error("missing immutable captured identity")
		}
		if !failed && d.Surface.Representation == "narrative-html" {
			failed = true
			return errors.New("fake unavailable upload")
		}
		if failed {
			afterFailure++
		}
		return nil
	}}
	err := a.prepareSharedSelection(t.Context(), watchObserved(t, a))
	if err == nil || !strings.Contains(err.Error(), "fake unavailable upload") {
		t.Fatal("lost incomplete result", err)
	}
	if !failed || afterFailure == 0 || seen[string(RepresentationCore)] == 0 || seen[string(RepresentationAsset)] == 0 {
		t.Fatalf("native families or failure isolation missing: %v after=%d", seen, afterFailure)
	}
	t.Logf("native independent units by representation=%v; after failure=%d", seen, afterFailure)
}

func TestSharedWatchObserverFixedSourceAndAgainst(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	first := watchObserved(t, a)
	a.rng = gitdiff.Range{Head: first.SourceRevision, Against: "main"}
	observe := a.sharedCommitObserver()
	before, err := observe(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	writeServerFile(t, filepath.Join(a.sourceDir, "advance.txt"), "advance")
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "Advance")
	after, err := observe(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if after.Selection.SourceRevision != before.Selection.SourceRevision || after.Selection.SagaRevision == before.Selection.SagaRevision || after.Selection.Comparison.Base == before.Selection.Comparison.Base {
		t.Fatal("fixed SHA or symbolic range drift", before, after)
	}
}

// The records keep their accepted limits/key layout, rather than a worker-owned
// transport schema. This also gives tests actual exact-input CDN lookup data.
func TestSharedWatchStartedNativeUnitKeepsExactSelection(t *testing.T) {
	a, first, _ := watchNarrativeFixture(t)
	old := watchObserved(t, a)
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	ctx := context.WithValue(t.Context(), surfaceRenderObserverKey{}, func(e surfaceRenderEvent) {
		if e.Kind == string(SurfaceNarrative) {
			once.Do(func() { close(started); <-release })
		}
	})
	var contexts []fragmentcache.SnapshotContext
	var narrativeBodies [][]byte
	a.sharedWatch = &sharedWatchHooks{publish: func(_ context.Context, c fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
		contexts = append(contexts, c)
		if d.Surface.Representation == "narrative-html" {
			narrativeBodies = append(narrativeBodies, bytes.Clone(b))
		}
		return nil
	}}
	finished := make(chan error, 1)
	go func() { finished <- a.prepareSharedSelection(ctx, old) }()
	watchReceive(t, started)
	writeServerFile(t, filepath.Join(first, "content.md"), "A captured story.\n\nNEW SELECTED CONTENT.\n")
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "Advance while old unit is held")
	next := watchObserved(t, a)
	close(release)
	if err := watchReceive(t, finished); err != nil {
		t.Fatal(err)
	}
	if len(contexts) == 0 {
		t.Fatal("old run did not publish")
	}
	for _, c := range contexts {
		if c.Snapshot.Commit != old.SagaRevision || c.Source.Snapshot.Commit != old.SourceRevision {
			t.Fatal("mixed started context", c)
		}
	}
	for _, b := range narrativeBodies {
		if bytes.Contains(b, []byte("NEW SELECTED CONTENT")) {
			t.Fatal("old unit read newer authored files")
		}
	}
	contexts = nil
	narrativeBodies = nil
	if err := a.prepareSharedSelection(t.Context(), next); err != nil {
		t.Fatal(err)
	}
	for _, c := range contexts {
		if c.Snapshot.Commit != next.SagaRevision || c.Source.Snapshot.Commit != next.SourceRevision {
			t.Fatal("mixed newer context", c)
		}
	}
	found := false
	for _, b := range narrativeBodies {
		found = found || bytes.Contains(b, []byte("NEW SELECTED CONTENT"))
	}
	if !found {
		t.Fatal("new capture omitted changed body")
	}
}

func TestSharedWatchIdleNativeEntriesWithoutRequests(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	a.fresh.asked = time.Now().Add(-pollIdle - time.Hour)
	remote := newWatchS3()
	ticks := make(chan time.Time, 4)
	completed := make(chan error, 4)
	observe := a.sharedCommitObserver()
	var observations atomic.Int32
	a.sharedWatch = &sharedWatchHooks{ticks: ticks, observe: func(ctx context.Context) (sharedWatchSelection, error) { observations.Add(1); return observe(ctx) }, prepare: func(ctx context.Context, s SnapshotSelection) error {
		err := a.prepareSharedSelection(ctx, s)
		completed <- err
		return err
	}, publish: remote.publish(a.shared), report: func(error) {}}
	ctx, cancel := context.WithCancel(t.Context())
	finished := make(chan struct{})
	go func() { defer close(finished); a.watchSharedCommits(ctx) }()
	if err := watchReceive(t, completed); err != nil {
		cancel()
		watchReceive(t, finished)
		t.Fatal(err)
	}
	remote.mu.Lock()
	firstCount := len(remote.objects)
	remote.mu.Unlock()
	writeServerFile(t, filepath.Join(a.sourceDir, "idle.txt"), "No page visits.\n")
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "Advance selected ref while idle")
	ticks <- time.Now().Add(pollIdle + time.Hour)
	if err := watchReceive(t, completed); err != nil {
		cancel()
		watchReceive(t, finished)
		t.Fatal(err)
	}
	cancel()
	watchReceive(t, finished)
	before := observations.Load()
	ticks <- time.Now()
	time.Sleep(20 * time.Millisecond)
	if observations.Load() != before {
		t.Fatal("Git observed after worker joined")
	}
	remote.mu.Lock()
	defer remote.mu.Unlock()
	contexts := map[fragmentcache.ContextKey]bool{}
	for key, obj := range remote.objects {
		if strings.HasSuffix(key, "/entry") {
			var entry fragmentcache.Entry
			if err := json.Unmarshal(obj.body, &entry); err != nil || entry.Validate() != nil {
				t.Fatal("bad entry", err)
			}
			expected, _ := fragmentcache.SharedEntryKey(entry.Context, entry.Surface)
			if key != expected {
				t.Fatal(key, expected)
			}
			contexts[entry.Context] = true
		}
	}
	if len(contexts) != 2 || len(remote.objects) <= firstCount {
		t.Fatal("idle ref change did not create exact canonical entries", len(contexts), firstCount, len(remote.objects))
	}
	t.Logf("no requests, idle past cutoff: contexts=%d, remote records=%d -> %d", len(contexts), firstCount, len(remote.objects))
}

func TestSharedWatchStopJoinsNativeUploadAndCleanup(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	beforeTrees := serverGit(t, a.sourceDir, "worktree", "list", "--porcelain")
	ticks := make(chan time.Time, 2)
	started := make(chan struct{})
	var once sync.Once
	var uploads, observations atomic.Int32
	observe := a.sharedCommitObserver()
	a.sharedWatch = &sharedWatchHooks{ticks: ticks, observe: func(ctx context.Context) (sharedWatchSelection, error) { observations.Add(1); return observe(ctx) }, publish: func(ctx context.Context, c fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
		uploads.Add(1)
		once.Do(func() { close(started) })
		// An unavailable credential/upload provider is background-only and must
		// receive server cancellation. No real provider or AWS files are consulted.
		<-ctx.Done()
		return ctx.Err()
	}, report: func(error) {}}
	ctx, cancel := context.WithCancel(t.Context())
	finished := make(chan struct{})
	go func() { defer close(finished); a.watchSharedCommits(ctx) }()
	watchReceive(t, started)
	cancel()
	watchReceive(t, finished)
	if after := serverGit(t, a.sourceDir, "worktree", "list", "--porcelain"); after != beforeTrees {
		t.Fatal("selected worktree outlived worker", beforeTrees, after)
	}
	beforeUploads, beforeObservations := uploads.Load(), observations.Load()
	ticks <- time.Now()
	time.Sleep(20 * time.Millisecond)
	if uploads.Load() != beforeUploads || observations.Load() != beforeObservations || beforeUploads != 1 {
		t.Fatal("work started after native stop/join")
	}
}

func TestSharedWatchNativeCatalogSurfaceFailureAndYieldStop(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	selection, err := resolveSelectedNativeSelection(t.Context(), watchObserved(t, a))
	if err != nil {
		t.Fatal(err)
	}
	err = ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		facts, err := captureSelectedNativeFacts(ctx, selected)
		if err != nil {
			return err
		}
		if err = bindSelectedNativeFacts(&selected, &facts); err != nil {
			return err
		}
		return withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, producer SurfaceProducer, catalog ReadSurfaceCatalog) error {
			native := producer.(*selectedNativeCatalog)
			for i, family := range native.families {
				if prose, ok := family.Producer.(NarrativeSurfaceProducer); ok {
					prose.render = func(tmpl *template.Template, input saga.NarrativeFragmentInputs) ([]byte, string, error) {
						if input.Target == saga.FragmentTarget("capture", "story") {
							return nil, "", errors.New("injected native body failure")
						}
						return renderNarrativeFragment(tmpl, input)
					}
					native.families[i].Producer = prose
				}
			}
			store, err := fragmentcache.Default(selected.View.Owner)
			if err != nil {
				return err
			}
			key, _ := selected.View.Snapshot.Key()
			preparer := SurfacePreparer{Producer: producer, Store: store}
			failures, readyAfterFailure := 0, 0
			err = catalog.EnumerateReadSurfaces(ctx, selected.View, func(surface CatalogSurface) error {
				spec, err := preparer.DescribeSurface(ctx, selected.View, surface.Request)
				if err != nil {
					return err
				}
				result, err := preparer.PrepareSurface(ctx, spec)
				if err != nil {
					if !strings.Contains(err.Error(), "injected native body failure") {
						return err
					}
					failures++
					if result.descriptor != nil {
						t.Error("failed body acquired descriptor")
					}
					return nil
				}
				if _, err = preparer.EnsurePersist(ctx, key, result); err != nil {
					return err
				}
				unit, err := fragmentcache.NewSharedPublishUnit(selected.View.Snapshot, *result.descriptor, result.Body)
				if err != nil {
					return err
				}
				if unit == nil {
					t.Fatal("ready sibling did not own publication")
				}
				if failures > 0 {
					readyAfterFailure++
				}
				return nil
			})
			if err != nil {
				return err
			}
			if failures != 1 || readyAfterFailure == 0 {
				return fmt.Errorf("native failure blocked siblings: failures=%d later=%d", failures, readyAfterFailure)
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	// A normal catalog caller can stop after one unit without rendering or
	// describing a complete site. The factory preserves that standard contract.
	stopErr := errors.New("caller finished one unit")
	err = ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		facts, err := captureSelectedNativeFacts(ctx, selected)
		if err != nil {
			return err
		}
		count := 0
		err = withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, _ SurfaceProducer, catalog ReadSurfaceCatalog) error {
			return catalog.EnumerateReadSurfaces(ctx, selected.View, func(CatalogSurface) error { count++; return stopErr })
		})
		if count != 1 {
			return fmt.Errorf("catalog ignored stop after %d units", count)
		}
		return err
	})
	if !errors.Is(err, stopErr) {
		t.Fatal("catalog failed stop contract", err)
	}
}

func TestSharedWatchRetainsCapturedNativeFactsAfterLiveRefMoves(t *testing.T) {
	f := newServerReviewFixture(t)
	addServerPlan(t, f.root, "first")
	addServerTask(t, f.root, "first", "work", "urn:change-saga:app:story:missing")
	if err := planstore.LinkReview(f.root, "first", "pr-7"); err != nil {
		t.Fatal(err)
	}
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Selected Plan native guard")
	t.Setenv(fragmentcache.DirEnv, t.TempDir())
	a := &app{root: f.root, sourceDir: f.repo, shared: fragmentcache.SharedOptions{UploadBucket: "test-bucket"}}

	var once sync.Once
	changed := false
	ctx := context.WithValue(t.Context(), surfaceRenderObserverKey{}, func(e surfaceRenderEvent) {
		if e.Kind == string(SurfacePageShell) && strings.Contains(e.CanonicalRequest, `"Kind":"plan-page"`) {
			once.Do(func() {
				base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "main"))
				head := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
				landed := strings.TrimSpace(serverGit(t, f.repo, "commit-tree", head+"^{tree}", "-p", base, "-p", f.head, "-m", "Merge pull request #7"))
				serverGit(t, f.repo, "update-ref", "refs/heads/main", landed)
				changed = true
			})
		}
	})
	planPublications := 0
	var beforeReceipt string
	a.sharedWatch = &sharedWatchHooks{selectionReady: func(_ context.Context, view CapturedViewContext) error {
		beforeReceipt = view.Snapshot.FactsReceipt
		return nil
	}, publish: func(_ context.Context, captured fragmentcache.SnapshotContext, d fragmentcache.Descriptor, _ []byte) error {
		if beforeReceipt == "" || captured.FactsReceipt != beforeReceipt {
			return fmt.Errorf("job changed captured native facts")
		}
		if strings.Contains(d.Surface.Target, `"Kind":"plan-page"`) {
			planPublications++
		}
		return nil
	}}
	err := a.prepareSharedSelection(ctx, watchObserved(t, a))
	if !changed {
		t.Fatal("native Plan producer did not run")
	}

	if err != nil || planPublications == 0 {
		t.Fatal("live ref move discarded committed native work", err, planPublications)
	}
}
