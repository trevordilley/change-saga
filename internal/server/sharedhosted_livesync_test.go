package server

// This opt-in test uses the real five-second observer/worker, local S3 client
// and static HTTP origin. Hooks only record events or forward unchanged calls.
// This case times selected content, not complete new-view convergence; the
// separate actual CLI acceptance records full-graph and error-free-page times.
import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

type liveSyncSDKEvent struct {
	AtMS               int64 `json:"at_ms"`
	Method, Key, Error string
}
type liveSyncSDK struct {
	client *s3.Client
	mu     sync.Mutex
	events []liveSyncSDKEvent
}

func (c *liveSyncSDK) record(method, key string, err error) {
	e := liveSyncSDKEvent{AtMS: time.Now().UnixMilli(), Method: method, Key: key}
	if err != nil {
		e.Error = err.Error()
	}
	c.mu.Lock()
	c.events = append(c.events, e)
	c.mu.Unlock()
}
func (c *liveSyncSDK) HeadObject(ctx context.Context, in *s3.HeadObjectInput, o ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	v, e := c.client.HeadObject(ctx, in, o...)
	c.record("HEAD", aws.ToString(in.Key), e)
	return v, e
}
func (c *liveSyncSDK) PutObject(ctx context.Context, in *s3.PutObjectInput, o ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	if aws.ToString(in.IfNoneMatch) != "*" {
		return nil, fmt.Errorf("nonconditional PUT")
	}
	v, e := c.client.PutObject(ctx, in, o...)
	c.record("PUT", aws.ToString(in.Key), e)
	return v, e
}
func (c *liveSyncSDK) GetObject(ctx context.Context, in *s3.GetObjectInput, o ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	v, e := c.client.GetObject(ctx, in, o...)
	c.record("GET", aws.ToString(in.Key), e)
	return v, e
}

type liveSyncView struct {
	Commit    string                              `json:"commit"`
	Context   fragmentcache.ContextKey            `json:"context"`
	Base      string                              `json:"base"`
	Receipts  map[string]string                   `json:"receipts"`
	ReadyAtMS map[string]int64                    `json:"ready_at_ms"`
	Native    map[string]fragmentcache.Descriptor `json:"native"`
	Objects   map[string]string                   `json:"objects"`
}
type liveSyncObservation struct {
	Commit string `json:"commit"`
	AtMS   int64  `json:"at_ms"`
}

func TestSharedHostedMinIOAutomaticCommitSync(t *testing.T) {
	out := hostedMinIOGuard(t)
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Fatal("installed Playwright package required")
	}
	a, first, _ := watchNarrativeFixture(t)
	a.shared = fragmentcache.SharedOptions{UploadBucket: "change-saga-local-objects", UploadRegion: "us-east-1"}
	ctx, cancel := context.WithTimeout(t.Context(), 16*time.Minute)
	defer cancel()
	sdk, err := fragmentcache.NewBackgroundS3Client(ctx, a.shared)
	if err != nil {
		t.Fatal(err)
	}
	trace := &liveSyncSDK{client: sdk}
	changed := NarrativeSurfaceRequest(saga.FragmentTarget("capture", "story"))
	unchanged := NarrativeSurfaceRequest(saga.FragmentTarget("capture", "other"))
	feature := PageShellRequest(ProductPageRequest(ProductPageArgs{Kind: DirectoryFeature, ID: "core"}), RepresentationFull, PageStaticReadOnly)
	requests := map[string]SurfaceRequest{"changed": changed, "unchanged": unchanged, "feature": feature}
	ids := map[string]string{}
	for name, request := range requests {
		id, e := request.canonical()
		if e != nil {
			t.Fatal(e)
		}
		ids[string(id)] = name
	}
	var mu sync.Mutex
	views := map[string]liveSyncView{}
	bodies := map[string]map[string][]byte{}
	renders := map[string]int{}
	var observed []liveSyncObservation
	var reports []string
	defer func() {
		mu.Lock()
		defer mu.Unlock()
		trace.mu.Lock()
		defer trace.mu.Unlock()
		hostedMinIOWrite(t, out, "watcher-events.json", map[string]any{"observed": observed, "renders": renders, "reports": reports, "sdk": trace.events})
	}()
	observe := a.sharedCommitObserver()
	a.sharedWatch = &sharedWatchHooks{
		observe: func(ctx context.Context) (sharedWatchSelection, error) {
			s, e := observe(ctx)
			if e == nil {
				mu.Lock()
				if len(observed) == 0 || observed[len(observed)-1].Commit != s.Selection.SagaRevision {
					observed = append(observed, liveSyncObservation{s.Selection.SagaRevision, time.Now().UnixMilli()})
				}
				mu.Unlock()
			}
			return s, e
		},
		publish: func(ctx context.Context, c fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
			u, e := fragmentcache.NewSharedPublishUnit(c, d, b)
			if e != nil {
				return e
			}
			return u.Publish(ctx, a.shared, trace)
		},
		publishDiscovery: func(ctx context.Context, u *fragmentcache.SharedDiscoveryUnit) error {
			return u.Publish(ctx, a.shared, trace)
		},
		hosted: func(ctx context.Context, v CapturedViewContext, n *selectedNativeCatalog, p SurfacePreparer) (*sharedHostedRuntime, error) {
			r, e := newSharedHostedRuntime(ctx, v, n, p, a.shared, trace)
			if e != nil {
				return nil, e
			}
			view := liveSyncView{Commit: v.Snapshot.Snapshot.Commit, Context: r.projection.Context, Base: r.projection.Requests.Config.BasePath, Receipts: map[string]string{}, ReadyAtMS: map[string]int64{}, Native: map[string]fragmentcache.Descriptor{}, Objects: map[string]string{}}
			for name, request := range requests {
				d, e := r.declaration(ctx, request)
				if e != nil {
					return nil, e
				}
				view.Receipts[name] = d.Declaration.Route.ReceiptURL
			}
			mu.Lock()
			if _, ok := views[view.Commit]; !ok {
				views[view.Commit] = view
			}
			mu.Unlock()
			return r, nil
		},
		unitReady: func(_ context.Context, v CapturedViewContext, s SurfaceSpec, r PrepareResult) error {
			name := ids[s.canonicalRequest]
			if name == "" {
				return nil
			}
			mu.Lock()
			defer mu.Unlock()
			view := views[v.Snapshot.Snapshot.Commit]
			view.Native[name] = *r.descriptor
			views[view.Commit] = view
			if bodies[view.Commit] == nil {
				bodies[view.Commit] = map[string][]byte{}
			}
			bodies[view.Commit][name] = bytes.Clone(r.Body)
			return nil
		},
		report: func(e error) {
			if e != nil {
				mu.Lock()
				if len(reports) < 32 {
					reports = append(reports, e.Error())
				}
				mu.Unlock()
			}
		},
	}
	ctx = context.WithValue(ctx, surfaceRenderObserverKey{}, func(e surfaceRenderEvent) {
		if e.Kind == string(SurfaceNarrative) {
			mu.Lock()
			renders[e.CanonicalRequest]++
			mu.Unlock()
		}
	})
	done := make(chan struct{})
	go func() { defer close(done); a.watchSharedCommits(ctx) }()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Error("owned watcher did not join")
		}
	}()
	wait := func(label string, condition func() (bool, error)) {
		t.Helper()
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			if failure, err := os.ReadFile(filepath.Join(out, "browser-failed")); err == nil {
				t.Fatalf("browser failed during %s: %s", label, failure)
			}
			ok, e := condition()
			if e != nil {
				t.Fatalf("%s: %v", label, e)
			}
			if ok {
				return
			}
			select {
			case <-ctx.Done():
				t.Fatalf("%s: %v", label, ctx.Err())
			case <-ticker.C:
			}
		}
	}
	ready := func(commit string) (bool, error) {
		mu.Lock()
		view, ok := views[commit]
		mu.Unlock()
		if !ok {
			return false, nil
		}
		for name, url := range view.Receipts {
			mu.Lock()
			_, accepted := views[commit].ReadyAtMS[name]
			native, published := views[commit].Native[name]
			expected := bytes.Clone(bodies[commit][name])
			mu.Unlock()
			if accepted {
				continue
			}
			if !published {
				continue
			}
			b, _, status, e := hostedMinIOGet(ctx, url)
			if e != nil {
				return false, e
			}
			if status == 404 {
				continue
			}
			if status != 200 {
				return false, fmt.Errorf("receipt HTTP%d", status)
			}
			var receipt SharedHostedReadyReceipt
			if e = json.Unmarshal(b, &receipt); e != nil {
				return false, e
			}
			found := false
			request, e := NativeStaticRequest(requests[name])
			if e != nil {
				return false, e
			}
			key, e := request.Key()
			if e != nil {
				return false, e
			}
			for _, entry := range receipt.Entries {
				if entry.Key == key {
					if entry.ExpectedInput != native.Input || entry.Descriptor.Output != native.Output {
						return false, fmt.Errorf("native identity mismatch")
					}
					body, _, code, e := hostedMinIOGet(ctx, entry.ObjectURL)
					if e != nil {
						return false, e
					}
					if code != 200 || !bytes.Equal(body, expected) || fragmentcache.DigestOutput(body) != native.Output {
						return false, fmt.Errorf("published native bytes mismatch")
					}
					mu.Lock()
					v := views[commit]
					v.ReadyAtMS[name] = time.Now().UnixMilli()
					v.Objects[name] = entry.ObjectURL
					views[commit] = v
					mu.Unlock()
					found = true
					break
				}
			}
			if !found {
				return false, fmt.Errorf("receipt omitted exact request")
			}
		}
		mu.Lock()
		complete := len(views[commit].ReadyAtMS) == len(requests)
		mu.Unlock()
		return complete, nil
	}
	setupStart := time.Now()
	initial := strings.TrimSpace(serverGit(t, a.sourceDir, "rev-parse", "HEAD"))
	wait("initial actual receipts", func() (bool, error) { return ready(initial) })
	t.Logf("initial required receipts observed after %s", time.Since(setupStart))
	// Warm-update measurement starts with the small fixture's entire initial
	// graph settled, so it is not an update queued behind first-time backfill.
	wait("initial graph settled", func() (bool, error) {
		a.sharedReconcile.mu.Lock()
		defer a.sharedReconcile.mu.Unlock()
		s := a.sharedReconcile.status
		return s.Discovery != nil && s.Discovery.Enumerated && s.Discovery.Queued+s.Discovery.Waiting+s.Discovery.Failed == 0 && s.Missing == 0, nil
	})
	t.Logf("initial graph settled after %s", time.Since(setupStart))
	mu.Lock()
	baseline := views[initial]
	mu.Unlock()
	hostedMinIOWrite(t, out, "baseline.json", baseline)
	node := exec.CommandContext(ctx, "node", "sharedhosted_livesync_probe.mjs", out)
	node.Cancel = func() error { return node.Process.Signal(os.Interrupt) }
	node.WaitDelay = 8 * time.Second
	log, e := os.Create(filepath.Join(out, "browser.log"))
	if e != nil {
		t.Fatal(e)
	}
	defer log.Close()
	node.Stdout = log
	node.Stderr = log
	if e = node.Start(); e != nil {
		t.Fatal(e)
	}
	browserDone := make(chan error, 1)
	go func() { browserDone <- node.Wait() }()
	defer func() {
		cancel()
		if browserDone != nil {
			select {
			case <-browserDone:
			case <-time.After(8 * time.Second):
				_ = node.Process.Kill()
			}
		}
	}()
	wait("baseline browser", func() (bool, error) { _, e := os.Stat(filepath.Join(out, "baseline-browsed")); return e == nil, nil })
	marker := fmt.Sprintf("LIVE SYNC COMMITTED EDIT %d", time.Now().UnixNano())
	writeServerFile(t, filepath.Join(first, "content.md"), "A captured story.\n\n"+marker+"\n")
	// An uncommitted edit must not create a new published commit selection.
	dirtyAt := time.Now().UnixMilli()
	timer := time.NewTimer(2*sharedWatchInterval + 500*time.Millisecond)
	select {
	case <-timer.C:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	mu.Lock()
	dirtyViews := len(views)
	dirtyObservations := len(observed)
	mu.Unlock()
	if dirtyViews != 1 || dirtyObservations != 1 {
		t.Fatal("uncommitted edit advanced committed selection")
	}
	started := time.Now().UnixMilli()
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "Automatic live synchronization proof")
	committed := time.Now().UnixMilli()
	t.Logf("created real update commit; automatic watcher timing starts now")
	next := strings.TrimSpace(serverGit(t, a.sourceDir, "rev-parse", "HEAD"))
	if next == initial {
		t.Fatal("commit did not advance")
	}
	hostedMinIOWrite(t, out, "commit.json", map[string]any{"dirty_at_ms": dirtyAt, "dirty_control_ms": started - dirtyAt, "commit_started_ms": started, "commit_finished_ms": committed, "old_commit": initial, "new_commit": next, "marker": marker})
	wait("automatically detected new commit and exact receipts", func() (bool, error) { return ready(next) })
	mu.Lock()
	newer := views[next]
	snapshotRenders := map[string]int{}
	for k, v := range renders {
		snapshotRenders[k] = v
	}
	observationSnapshot := append([]liveSyncObservation{}, observed...)
	mu.Unlock()
	if newer.Context == baseline.Context || newer.Base == baseline.Base {
		t.Fatal("new commit reused immutable view")
	}
	if baseline.Native["unchanged"].Input != newer.Native["unchanged"].Input || baseline.Native["unchanged"].Output != newer.Native["unchanged"].Output || baseline.Objects["unchanged"] != newer.Objects["unchanged"] {
		t.Fatal("unaffected fragment lost exact input/object reuse")
	}
	if baseline.Native["changed"].Input == newer.Native["changed"].Input || baseline.Native["changed"].Output == newer.Native["changed"].Output {
		t.Fatal("committed edit did not change native output")
	}
	if snapshotRenders[string(mustCanonicalLiveSync(t, changed))] != 2 || snapshotRenders[string(mustCanonicalLiveSync(t, unchanged))] != 1 {
		t.Fatalf("changed/unchanged render counts: %v", snapshotRenders)
	}
	hostedMinIOWrite(t, out, "new-view.json", newer)
	select {
	case e := <-browserDone:
		browserDone = nil
		if e != nil {
			t.Fatalf("browser failed: %v (browser.log)", e)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	// Stop the actual watcher before inspecting its completed SDK event ledger.
	cancel()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("watcher did not stop")
	}
	nativeKey, e := fragmentcache.SharedObjectKey(newer.Native["unchanged"].Output)
	if e != nil {
		t.Fatal(e)
	}
	changedKey, e := fragmentcache.SharedObjectKey(newer.Native["changed"].Output)
	if e != nil {
		t.Fatal(e)
	}
	puts := map[string]int{}
	heads := map[string]int{}
	trace.mu.Lock()
	for _, e := range trace.events {
		if e.AtMS >= committed && e.Error == "" {
			if e.Method == "PUT" {
				puts[e.Key]++
			}
			if e.Method == "HEAD" {
				heads[e.Key]++
			}
		}
	}
	trace.mu.Unlock()
	if puts[nativeKey] != 0 || puts[strings.TrimPrefix(newer.Objects["unchanged"], "/")] != 0 {
		t.Fatal("unchanged native or hosted object was uploaded again")
	}
	if heads[nativeKey] == 0 || puts[changedKey] != 1 {
		t.Fatalf("actual native SDK reuse/change proof missing: heads=%d changedPUTs=%d", heads[nativeKey], puts[changedKey])
	}
	var browser map[string]any
	b, e := os.ReadFile(filepath.Join(out, "browser-evidence.json"))
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(b, &browser); e != nil {
		t.Fatal(e)
	}
	var detected int64
	for _, o := range observationSnapshot {
		if o.Commit == next {
			detected = o.AtMS
			break
		}
	}
	if detected == 0 {
		t.Fatal("new commit not observed by normal watcher")
	}
	summary := map[string]any{"complete_new_view_claimed": false, "new_view_pending_alerts": browser["new_view_pending_alerts"], "passed": true, "watch_interval_ms": sharedWatchInterval.Milliseconds(), "commit_finished_ms": committed, "detected_ms_after_commit": detected - committed, "changed_fragment_ready_ms_after_commit": newer.ReadyAtMS["changed"] - committed, "unchanged_fragment_ready_ms_after_commit": newer.ReadyAtMS["unchanged"] - committed, "page_ready_ms_after_commit": newer.ReadyAtMS["feature"] - committed, "initial": baseline, "new": newer, "browser": browser, "unchanged_native_puts": puts[nativeKey], "unchanged_hosted_puts": puts[strings.TrimPrefix(newer.Objects["unchanged"], "/")], "changed_native_puts": puts[changedKey], "changed_renders_total": 2, "unchanged_renders_total": 1, "dirty_edit_not_published": true, "fixture_scope": "small two-fragment Saga; warm initial graph, real five-second watcher and existing local MinIO/nginx; no live large-Saga latency guarantee"}
	hostedMinIOWrite(t, out, "summary.json", summary)
	t.Logf("commit detection=%dms changedReady=%dms pageReady=%dms; changed native renders=1, unchanged=0 after commit", detected-committed, newer.ReadyAtMS["changed"]-committed, newer.ReadyAtMS["feature"]-committed)
	if b, e := exec.Command("git", "-C", a.sourceDir, "bundle", "create", filepath.Join(out, "fixture.bundle"), "--all").CombinedOutput(); e != nil {
		t.Fatalf("retain fixture commits: %v %s", e, b)
	}
}

func mustCanonicalLiveSync(t *testing.T, r SurfaceRequest) string {
	t.Helper()
	id, e := r.canonical()
	if e != nil {
		t.Fatal(e)
	}
	return string(id)
}
