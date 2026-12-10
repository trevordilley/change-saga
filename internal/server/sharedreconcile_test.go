package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestSharedReconcileRetryBoundAndSupersession(t *testing.T) {
	now := time.Unix(1000, 0)
	r := &sharedReconcileState{now: func() time.Time { return now }}
	r.begin("selected")
	for i := uint8(1); i < 12; i++ {
		due, err := r.due("failed")
		if !due || err != nil {
			t.Fatal(due, err, i)
		}
		r.complete("failed", true, false, errors.New("denied"))
		r.finish(errors.New("denied"))
		r.begin("selected")
		delay := sharedRetryDelay(i)
		if delay > time.Minute {
			t.Fatal(delay)
		}
		now = now.Add(delay - time.Nanosecond)
		if due, _ := r.due("failed"); due {
			t.Fatal("early retry", i)
		}
		now = now.Add(time.Nanosecond)
	}
	r.current = func() bool { return false }
	if _, err := r.due("new"); !errors.Is(err, errSharedReconcileYield) {
		t.Fatal(err)
	}
	r.begin("new-selected")
	if len(r.units) != 0 {
		t.Fatal("retained superseded progress")
	}
}

func TestSharedReconcileFinitePassFairness(t *testing.T) {
	now := time.Unix(1000, 0)
	r := &sharedReconcileState{now: func() time.Time { return now }}
	r.begin("selected")
	for i := 0; i < sharedReconcileUnits; i++ {
		id := string(rune(i + 100))
		if due, err := r.due(id); !due || err != nil {
			t.Fatal(due, err)
		}
		r.complete(id, true, true, nil)
	}
	if _, err := r.due("unstarted"); !errors.Is(err, errSharedReconcileYield) {
		t.Fatal(err)
	}
	r.finish(errSharedReconcileYield)
	// Even after verification TTL, unstarted units get their turn first.
	now = now.Add(time.Hour)
	r.begin("selected")
	for i := 0; i < sharedReconcileUnits; i++ {
		if due, _ := r.due(string(rune(i + 100))); due {
			t.Fatal("reverification starved unstarted work")
		}
	}
	if due, err := r.due("unstarted"); !due || err != nil {
		t.Fatal(due, err)
	}
}

func TestSharedReconcilePassBudgetPreservesUnvisitedWork(t *testing.T) {
	now := time.Unix(1000, 0)
	r := &sharedReconcileState{now: func() time.Time { return now }}
	// A time-limited pass can prepare fewer than the 64-unit bound. Even when
	// every old unit's verification TTL has expired, subsequent interrupted
	// passes must reach the untouched tail before re-verifying that prefix.
	const units, perPass = 79, 11
	prepared := map[string]int{}
	for pass := 0; pass < (units+perPass-1)/perPass; pass++ {
		r.begin("selected")
		attempts := 0
		for i := 0; i < units; i++ {
			id := fmt.Sprintf("native-%03d", i)
			due, err := r.due(id)
			if err != nil {
				t.Fatal(err)
			}
			if !due {
				continue
			}
			prepared[id]++
			if prepared[id] != 1 {
				t.Fatalf("budget interruption reverified %s before reaching the tail", id)
			}
			r.complete(id, true, true, nil)
			attempts++
			if attempts == perPass {
				break
			}
		}
		r.finish(errors.Join(context.DeadlineExceeded, errSharedReconcilePassBudget))
		if r.status.LastError != "selected preparation budget exhausted" {
			t.Fatal(r.status)
		}
		now = now.Add(time.Hour)
	}
	if len(prepared) != units {
		t.Fatalf("only %d of %d native units reached", len(prepared), units)
	}
	// A genuinely completed walk starts the next verification sweep. An inner
	// publication deadline also does so: it is not the outer pass interruption.
	for _, completedWalk := range []error{nil, context.DeadlineExceeded} {
		r.finish(completedWalk)
		r.begin("selected")
		if due, err := r.due("native-000"); !due || err != nil {
			t.Fatalf("finished catalog no longer re-verifies: due=%v err=%v", due, err)
		}
		r.complete("native-000", true, true, nil)
		now = now.Add(time.Hour)
	}
}

func TestSharedStatusOriginIsNotCDNVisibility(t *testing.T) {
	a := &app{shared: fragmentcache.SharedOptions{UploadBucket: "test"}, fragmentPersistence: &fragmentPersistence{}}
	a.fragmentPersistence.recordSkipped()
	r := &a.sharedReconcile
	r.begin("selected")
	r.complete("native-ready-hosting-pending", true, true, errors.New("https://secret.test/?signed=secret provider credentials"))
	r.finish(errors.New("https://secret.test/?signed=secret provider credentials"))
	w := httptest.NewRecorder()
	a.runtimeStatus(w, httptest.NewRequest("GET", "/api/runtime", nil))
	var status struct {
		Shared sharedReconcileStatus `json:"shared"`
		Cache  string                `json:"cache"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	s := status.Shared
	if s.LocalReady != 1 || s.OriginAccepted != 1 || s.Missing != 1 || s.ReadSourceVisibility != "unobserved" || s.SkippedHandoffs != 1 || s.Stage != "incomplete" {
		t.Fatal(s)
	}
	if strings.Contains(w.Body.String(), "secret") || strings.Contains(w.Body.String(), "credentials") {
		t.Fatal("unsafe error", w.Body)
	}
}

func TestSharedReconcileUnchangedSelectionRetriesWithoutForeground(t *testing.T) {
	ticks := make(chan time.Time, 16)
	runs := make(chan int32, 16)
	reports := make(chan error, 16)
	observed := make(chan struct{}, 16)
	var now atomic.Int64
	now.Store(1000)
	var calls atomic.Int32
	a := &app{shared: fragmentcache.SharedOptions{UploadBucket: "test"}}
	a.sharedWatch = &sharedWatchHooks{ticks: ticks, now: func() time.Time { return time.Unix(now.Load(), 0) }, observe: func(context.Context) (sharedWatchSelection, error) {
		observed <- struct{}{}
		return sharedWatchSelection{Identity: "same"}, nil
	}, prepare: func(ctx context.Context, _ SnapshotSelection) error {
		n := calls.Add(1)
		runs <- n
		return errors.New("denied")
	}, report: func(err error) { reports <- err }}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); a.watchSharedCommits(ctx) }()
	watchReceive(t, runs)
	watchReceive(t, reports)
	watchReceive(t, observed)
	for _, at := range []int64{1004, 1005, 1014, 1015, 1034, 1035} {
		now.Store(at)
		ticks <- time.Unix(at, 0)
		watchReceive(t, observed)
		if at == 1005 || at == 1015 || at == 1035 {
			watchReceive(t, runs)
			watchReceive(t, reports)
		}
	}
	cancel()
	watchReceive(t, done)
	if calls.Load() != 4 {
		t.Fatal("unbounded or suppressed retries", calls.Load())
	}
	ticks <- time.Now()
	if a.fragmentPersistence != nil {
		t.Fatal("reconciliation depended on foreground intake")
	}
}

// This is an actual owner acquisition failure in a valid committed native
// selection, before the runtime visitor. No fake producer replaces the owner.
func TestSharedReconcileNativeOwnerFailureStillPublishesProse(t *testing.T) {
	a, first, _ := watchNarrativeFixture(t)
	// Native asset admission rejects reserved package paths. Narrative/global
	// native facts remain valid and independent prose can still be prepared.
	writeServerFile(t, filepath.Join(first, "assets/___secret/private.css"), "reserved")
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "Invalid native asset package with valid prose")
	published := 0
	a.sharedWatch = &sharedWatchHooks{publish: func(_ context.Context, _ fragmentcache.SnapshotContext, d fragmentcache.Descriptor, _ []byte) error {
		if d.Surface.Representation == "narrative-html" {
			published++
		}
		return nil
	}}
	selection := watchObserved(t, a)
	err := a.prepareSharedSelection(t.Context(), selection)
	if err == nil || !strings.Contains(err.Error(), "capture native assets") || published != 2 {
		t.Fatalf("owner failure lost independent prose: published=%d err=%v", published, err)
	}
	// The strict exporter capture must still reject the incomplete graph.
	selection, err = resolveSelectedNativeSelection(t.Context(), selection)
	if err != nil {
		t.Fatal(err)
	}
	err = ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		facts, err := captureSelectedNativeFacts(ctx, s)
		if err != nil {
			return err
		}
		_, err = CaptureStaticRoutes(ctx, s, facts)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "capture native assets") {
		t.Fatal("strict capture accepted incomplete owner", err)
	}
	t.Logf("actual asset-owner acquisition failed; independently published prose=%d", published)
}

// SDK failures happen after destination mutation as well as before an entry.
// Retrying a fresh process must verify each surviving predecessor in order.
type reconcileFaultS3 struct {
	*watchS3
	fault   string
	tripped bool
}

func (f *reconcileFaultS3) PutObject(ctx context.Context, in *s3.PutObjectInput, opts ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	out, err := f.watchS3.PutObject(ctx, in, opts...)
	key := aws.ToString(in.Key)
	if err == nil && !f.tripped && ((f.fault == "after-object" && strings.HasPrefix(key, "objects/")) || (f.fault == "after-descriptor" && strings.HasSuffix(key, "/descriptor"))) {
		f.tripped = true
		return nil, errors.New("interrupted after accepted write")
	}
	return out, err
}
func (f *reconcileFaultS3) HeadObject(ctx context.Context, in *s3.HeadObjectInput, opts ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	if !f.tripped && f.fault == "before-entry" && strings.HasSuffix(aws.ToString(in.Key), "/entry") {
		f.tripped = true
		return nil, errors.New("interrupted before entry")
	}
	return f.watchS3.HeadObject(ctx, in, opts...)
}

func reconcileNativeProse(t *testing.T, a *app, visit func(context.Context, CapturedViewContext, SurfacePreparer, SurfaceSpec) error) {
	t.Helper()
	selection := watchObserved(t, a)
	err := ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		doc, validation, err := saga.LoadNarrative(s.SagaRoot)
		if err != nil {
			return err
		}
		if !validation.Valid {
			return errors.New("invalid fixture")
		}
		store, err := fragmentcache.Default(s.View.Owner)
		if err != nil {
			return err
		}
		producer := NarrativeSurfaceProducer{Document: doc, Template: a.template}
		p := SurfacePreparer{Producer: producer, Store: store}
		spec, err := p.DescribeSurface(ctx, s.View, NarrativeSurfaceRequest(saga.FragmentTarget("capture", "story")))
		if err != nil {
			return err
		}
		return visit(ctx, s.View, p, spec)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSharedReconcileInterruptedNativePublicationRestart(t *testing.T) {
	for _, stage := range []string{"after-object", "after-descriptor", "before-entry"} {
		t.Run(stage, func(t *testing.T) {
			a, _, _ := watchNarrativeFixture(t)
			remote := &reconcileFaultS3{watchS3: newWatchS3(), fault: stage}
			reconcileNativeProse(t, a, func(ctx context.Context, v CapturedViewContext, p SurfacePreparer, spec SurfaceSpec) error {
				key, _ := v.Snapshot.Key()
				result, err := p.PrepareSurface(ctx, spec)
				if err != nil {
					return err
				}
				result, err = p.EnsurePersist(ctx, key, result)
				if err != nil {
					return err
				}
				unit, err := fragmentcache.NewSharedPublishUnit(v.Snapshot, *result.descriptor, result.Body)
				if err != nil {
					return err
				}
				if err = unit.Publish(ctx, a.shared, remote); err == nil {
					return errors.New("fault did not interrupt publication")
				}
				entryKey, _ := fragmentcache.SharedEntryKey(key, spec.Surface)
				remote.mu.Lock()
				_, entryExists := remote.objects[entryKey]
				remote.mu.Unlock()
				if entryExists {
					return errors.New("entry became ready before predecessor confirmation")
				}
				if !remote.tripped {
					return errors.New("fault not exercised")
				}
				return nil
			})
			// Fresh app, fresh selection and preparer; no in-memory reconciliation state
			// survives. Disposable normal cache avoids an unchanged native render.
			restarted := &app{root: a.root, sourceDir: a.sourceDir, template: a.template, shared: a.shared}
			reconcileNativeProse(t, restarted, func(ctx context.Context, v CapturedViewContext, p SurfacePreparer, spec SurfaceSpec) error {
				renders := 0
				ctx = context.WithValue(ctx, surfaceRenderObserverKey{}, func(surfaceRenderEvent) { renders++ })
				result, err := p.PrepareSurface(ctx, spec)
				if err != nil {
					return err
				}
				if renders != 0 {
					return errors.New("restart rerendered an unchanged native unit")
				}
				key, _ := v.Snapshot.Key()
				result, err = p.EnsurePersist(ctx, key, result)
				if err != nil {
					return err
				}
				unit, err := fragmentcache.NewSharedPublishUnit(v.Snapshot, *result.descriptor, result.Body)
				if err != nil {
					return err
				}
				remote.mu.Lock()
				remote.trace = nil
				remote.mu.Unlock()
				if err = unit.Publish(ctx, a.shared, remote); err != nil {
					return err
				}
				objectKey, _ := fragmentcache.SharedObjectKey(result.OutputDigest)
				descriptorKey, _ := fragmentcache.SharedDescriptorKey(spec.InputFingerprint)
				entryKey, _ := fragmentcache.SharedEntryKey(key, spec.Surface)
				remote.mu.Lock()
				trace := append([]string(nil), remote.trace...)
				entry := remote.objects[entryKey]
				remote.mu.Unlock()
				ordered := strings.Join(trace, "\n")
				oi, di, ei := strings.Index(ordered, "HEAD "+objectKey), strings.Index(ordered, "HEAD "+descriptorKey), strings.Index(ordered, "PUT "+entryKey)
				if oi < 0 || di <= oi || ei <= di || len(entry.body) == 0 {
					return fmt.Errorf("wrong repair order: %v", trace)
				}
				for _, event := range trace {
					if event == "PUT "+objectKey || stage != "after-object" && event == "PUT "+descriptorKey {
						return fmt.Errorf("surviving immutable record overwritten: %s", event)
					}
				}
				for key := range remote.objects {
					if strings.Contains(key, "manifest") {
						return errors.New("runtime emitted complete manifest")
					}
				}
				t.Logf("%s restart: zero renders, predecessor HEADs precede repaired entry, trace=%v", stage, trace)
				return nil
			})
		})
	}
}

func TestSharedReconcileNativeGCBeforeAndAfterOwnership(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	reconcileNativeProse(t, a, func(ctx context.Context, v CapturedViewContext, p SurfacePreparer, spec SurfaceSpec) error {
		key, _ := v.Snapshot.Key()
		result, err := p.PrepareSurface(ctx, spec)
		if err != nil {
			return err
		}
		if _, err = p.EnsurePersist(ctx, key, result); err != nil {
			return err
		}
		// Prune through the actual locked GC with a distinct retained context and
		// actual sibling prose. Describing the first unit does not pin local files.
		sibling, err := p.DescribeSurface(ctx, v, NarrativeSurfaceRequest(saga.FragmentTarget("capture", "other")))
		if err != nil {
			return err
		}
		newer := v.Snapshot
		newer.Snapshot.Commit = strings.Repeat("e", 40)
		newKey, _ := newer.Key()
		other, err := p.PrepareSurface(ctx, sibling)
		if err != nil {
			return err
		}
		if _, err = p.EnsurePersist(ctx, newKey, other); err != nil {
			return err
		}
		if err = p.Store.(*fragmentcache.Store).PruneContext(ctx, []fragmentcache.ContextKey{newKey}, 1); err != nil {
			return err
		}
		if _, hit := p.Store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); hit {
			return errors.New("GC did not evict unowned candidate")
		}
		renders := 0
		ctx = context.WithValue(ctx, surfaceRenderObserverKey{}, func(surfaceRenderEvent) { renders++ })
		result, err = p.PrepareSurface(ctx, spec)
		if err != nil {
			return err
		}
		if renders != 1 {
			return fmt.Errorf("GC miss did not rederive native bytes: %d", renders)
		}
		result, err = p.EnsurePersist(ctx, key, result)
		if err != nil {
			return err
		}
		unit, err := fragmentcache.NewSharedPublishUnit(v.Snapshot, *result.descriptor, result.Body)
		if err != nil {
			return err
		}
		if err = p.Store.(*fragmentcache.Store).PruneContext(ctx, []fragmentcache.ContextKey{newKey}, 1); err != nil {
			return err
		}
		if _, hit := p.Store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); hit {
			return errors.New("GC did not evict after ownership")
		}
		remote := newWatchS3()
		if err = unit.Publish(ctx, a.shared, remote); err != nil {
			return err
		}
		entryKey, _ := fragmentcache.SharedEntryKey(key, spec.Surface)
		if len(remote.objects[entryKey].body) == 0 {
			return errors.New("owned upload bytes depended on evicted cache")
		}
		t.Log("before ownership: GC miss rederived once; after ownership: conditional upload succeeded without cache files")
		return nil
	})
}

func TestSharedReconcileNativeDeniedUploadAndHostedRetryAfterDroppedHandoff(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	remote := newWatchS3()
	now := time.Unix(1000, 0)
	r := &a.sharedReconcile
	r.now = func() time.Time { return now }
	ctx := context.WithValue(t.Context(), sharedReconcileContextKey{}, r)
	selection := watchObserved(t, a)
	var storyInput fragmentcache.InputKey
	denied, hostingPending := true, true
	storyCalls, hostedCalls := 0, 0
	a.fragmentPersistence = &fragmentPersistence{ctx: ctx, accepting: true, queue: make(chan preparedNarrativeFragment, 1), pending: map[fragmentcache.ContextKey]int{}}
	a.fragmentPersistence.queue <- preparedNarrativeFragment{}
	a.sharedWatch = &sharedWatchHooks{selectionReady: func(context.Context, CapturedViewContext) error {
		if denied {
			return errors.New("bootstrap prerequisites unavailable")
		}
		return nil
	}, publish: func(ctx context.Context, c fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
		if d.Surface.Representation == "narrative-html" && storyInput == "" {
			storyInput = d.Input
		}
		if d.Input == storyInput {
			storyCalls++
			key, _ := c.Key()
			entry := fragmentcache.Entry{Version: fragmentcache.IdentityVersion, Context: key, Surface: d.Surface, Input: d.Input}
			if a.fragmentPersistence.trySubmit(preparedNarrativeFragment{Entry: &entry, Descriptor: d, Body: b}) {
				t.Error("full intake accepted handoff")
			}
			if denied {
				return fragmentcache.ErrSharedPublishRemote
			}
		}
		return remote.publish(a.shared)(ctx, c, d, b)
	}, unitReady: func(_ context.Context, _ CapturedViewContext, spec SurfaceSpec, _ PrepareResult) error {
		if spec.InputFingerprint == storyInput {
			hostedCalls++
			if hostingPending {
				return errors.New("required derived receipt not ready")
			}
		}
		return nil
	}}
	run := func() error { err := a.prepareSharedSelection(ctx, selection); r.finish(err); return err }
	if err := run(); err == nil || storyCalls != 1 || hostedCalls != 0 {
		t.Fatal("denied unit was lost or marked hosted-ready", err, storyCalls, hostedCalls)
	}
	if !a.sharedStatus().BootstrapPending {
		t.Fatal("bootstrap failure not pending")
	}
	denied = false
	now = now.Add(sharedWatchInterval)
	if err := run(); err == nil || storyCalls != 2 || hostedCalls != 1 {
		t.Fatal("same context did not retry missing origin/hosting", err, storyCalls, hostedCalls)
	}
	status := a.sharedStatus()
	if status.OriginAccepted == 0 || status.ReadSourceVisibility != "unobserved" || status.Missing == 0 {
		t.Fatal(status)
	}
	// Its origin is accepted, but failed derived readiness remains retryable.
	hostingPending = false
	now = now.Add(2 * sharedWatchInterval)
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if storyCalls != 3 || hostedCalls != 2 || a.fragmentPersistence.skipped.Load() != 3 {
		t.Fatal(storyCalls, hostedCalls, a.fragmentPersistence.skipped.Load())
	}
	status = a.sharedStatus()
	if status.Missing != 0 {
		t.Fatal(status)
	}
	for key := range remote.objects {
		if strings.Contains(key, "manifest") {
			t.Fatal("runtime wrote complete manifest", key)
		}
	}
	t.Logf("unchanged selected context: denied upload recovered, hosted readiness retried, skipped handoffs=%d", a.fragmentPersistence.skipped.Load())
}

func TestSharedReconcileLatestNativeSelectionBetweenUnitsAndStopJoin(t *testing.T) {
	a, first, second := watchNarrativeFixture(t)
	treePaths := func(porcelain string) string {
		var paths []string
		for _, line := range strings.Split(porcelain, "\n") {
			if strings.HasPrefix(line, "worktree ") {
				paths = append(paths, line)
			}
		}
		return strings.Join(paths, "\n")
	}
	beforeTrees := treePaths(serverGit(t, a.sourceDir, "worktree", "list", "--porcelain"))
	ticks := make(chan time.Time, 4)
	observed := make(chan struct{}, 4)
	started := make(chan fragmentcache.SnapshotContext, 2)
	release := make(chan struct{})
	var firstUnit atomic.Bool
	var reads, uploads atomic.Int32
	observe := a.sharedCommitObserver()
	a.sharedWatch = &sharedWatchHooks{ticks: ticks, observe: func(ctx context.Context) (sharedWatchSelection, error) {
		s, err := observe(ctx)
		reads.Add(1)
		observed <- struct{}{}
		return s, err
	}, publish: func(ctx context.Context, c fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
		// Infrastructure now precedes prose. Hold the actual narrative whose
		// source changes below; immutable theme/font bytes cannot carry that edit.
		if d.Surface.Representation != "narrative-html" {
			return nil
		}
		uploads.Add(1)
		started <- c
		if firstUnit.CompareAndSwap(false, true) {
			if strings.Contains(string(b), "NEW SELECTED") {
				t.Error("old unit borrowed newer bytes")
			}
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if !strings.Contains(string(b), "NEW SELECTED") {
			t.Error("new context borrowed old bytes")
		}
		<-ctx.Done()
		return ctx.Err()
	}, report: func(err error) { t.Logf("native lifecycle returned: %v", err) }}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); a.watchSharedCommits(ctx) }()
	defer func() { cancel(); watchReceive(t, done) }()
	old := watchReceive(t, started)
	watchReceive(t, observed)
	writeServerFile(t, filepath.Join(first, "content.md"), "A captured story.\n\nNEW SELECTED first story.\n")
	writeServerFile(t, filepath.Join(second, "content.md"), "NEW SELECTED second story.\n")
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "Advance while old publication owns bytes")
	ticks <- time.Now()
	watchReceive(t, observed)
	ticks <- time.Now()
	watchReceive(t, observed) // previous observation has coalesced the newer selection
	close(release)
	newer := watchReceive(t, started)
	if old.Snapshot.Commit == newer.Snapshot.Commit || old.Source.Snapshot.Commit == newer.Source.Snapshot.Commit {
		t.Fatal("selection not replaced", old, newer)
	}
	cancel()
	watchReceive(t, done)
	if uploads.Load() != 2 {
		t.Fatal("superseded unstarted units continued", uploads.Load())
	}
	if after := treePaths(serverGit(t, a.sourceDir, "worktree", "list", "--porcelain")); after != beforeTrees {
		t.Fatal("selected acquisition outlived shutdown", beforeTrees, after)
	}
	beforeReads := reads.Load()
	ticks <- time.Now()
	time.Sleep(20 * time.Millisecond)
	if reads.Load() != beforeReads || uploads.Load() != 2 {
		t.Fatal("work after join")
	}
	t.Log("one started old unit retained identity; unstarted old units yielded; new upload canceled and joined")
}

func TestSharedStatusCredentialAndConflictFailuresAreSeparate(t *testing.T) {
	a := &app{shared: fragmentcache.SharedOptions{UploadBucket: "test"}}
	r := &a.sharedReconcile
	r.begin("selected")
	for id, err := range map[string]error{"credentials": fragmentcache.ErrSharedUploadCredentials, "upload": fragmentcache.ErrSharedPublishRemote, "conflict": fragmentcache.ErrSharedPublishConflict} {
		if due, _ := r.due(id); !due {
			t.Fatal(id)
		}
		r.complete(id, true, false, err)
	}
	r.finish(fragmentcache.ErrSharedPublishConflict)
	s := a.sharedStatus()
	if s.CredentialFailures != 1 || s.UploadFailures != 1 || s.PublicationConflicts != 1 || s.OriginAccepted != 0 || s.Missing != 3 || s.LastError != "immutable publication conflict" {
		t.Fatal(s)
	}
	disabled := &app{}
	w := httptest.NewRecorder()
	disabled.runtimeStatus(w, httptest.NewRequest("GET", "/api/runtime", nil))
	if strings.Contains(w.Body.String(), "shared") {
		t.Fatal("unconfigured runtime changed optional fields", w.Body.String())
	}
}

func TestSharedReconcileNativeHTTPSReuseMissingNewContextAndConvergence(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	remote := newWatchS3()
	reconcileNativeProse(t, a, func(ctx context.Context, v CapturedViewContext, p SurfacePreparer, spec SurfaceSpec) error {
		key, _ := v.Snapshot.Key()
		result, err := p.PrepareSurface(ctx, spec)
		if err != nil {
			return err
		}
		result, err = p.EnsurePersist(ctx, key, result)
		if err != nil {
			return err
		}
		unit, err := fragmentcache.NewSharedPublishUnit(v.Snapshot, *result.descriptor, result.Body)
		if err != nil {
			return err
		}
		return unit.Publish(ctx, a.shared, remote)
	})
	// No local map/object and no entry for the next selected context. Only exact
	// expected-input descriptors and owned objects from the prior selection exist.
	writeServerFile(t, filepath.Join(a.sourceDir, "unrelated.txt"), "unrelated source\n")
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "New context unchanged prose")
	t.Setenv(fragmentcache.DirEnv, t.TempDir())
	cdn := sharedResponseReader(t, 2*time.Second, remote.serve)
	reconcileNativeProse(t, a, func(ctx context.Context, v CapturedViewContext, p SurfacePreparer, spec SurfaceSpec) error {
		p.Shared = cdn.reader
		renders := 0
		ctx = context.WithValue(ctx, surfaceRenderObserverKey{}, func(surfaceRenderEvent) { renders++ })
		result, err := p.PrepareSurface(ctx, spec)
		if err != nil {
			return err
		}
		if renders != 0 {
			return fmt.Errorf("HTTPS exact-input reuse rendered %d times", renders)
		}
		for _, request := range cdn.requests() {
			if strings.Contains(request, "contexts/") {
				return fmt.Errorf("expected-input reuse fetched a context entry: %s", request)
			}
		}
		key, _ := v.Snapshot.Key()
		entryKey, _ := fragmentcache.SharedEntryKey(key, spec.Surface)
		if _, exists := remote.objects[entryKey]; exists {
			return errors.New("new context entry existed before reconciliation")
		}
		result, err = p.EnsurePersist(ctx, key, result)
		if err != nil {
			return err
		}
		unit, err := fragmentcache.NewSharedPublishUnit(v.Snapshot, *result.descriptor, result.Body)
		if err != nil {
			return err
		}
		before := map[string]watchObject{}
		for key, value := range remote.objects {
			before[key] = value
		}
		errs := make(chan error, 2)
		for i := 0; i < 2; i++ {
			go func() { errs <- unit.Publish(ctx, a.shared, remote) }()
		}
		for i := 0; i < 2; i++ {
			if err := <-errs; err != nil {
				return err
			}
		}
		for key, value := range before {
			if string(remote.objects[key].body) != string(value.body) {
				return fmt.Errorf("immutable predecessor overwritten: %s", key)
			}
		}
		if len(remote.objects[entryKey].body) == 0 {
			return errors.New("concurrent publishers did not repair missing entry")
		}
		if len(cdn.requests()) != 2 {
			return fmt.Errorf("unexpected HTTPS reads: %v", cdn.requests())
		}
		t.Logf("trusted TLS direct-input descriptor/object reuse: renders=0, requests=%v; two conditional publishers converged", cdn.requests())
		return nil
	})
}

func TestSharedStatusAcquisitionAndObservationErrors(t *testing.T) {
	a := &app{shared: fragmentcache.SharedOptions{UploadBucket: "test"}}
	r := &a.sharedReconcile
	r.start()
	r.finish(errors.New("invalid selected native facts secret"))
	if s := a.sharedStatus(); s.Stage != "error" || strings.Contains(s.LastError, "secret") {
		t.Fatal(s)
	}
	r.begin("selected")
	r.finish(nil)
	if s := a.sharedStatus(); s.Stage != "entries-ready" {
		t.Fatal(s)
	}
	r.observationFailed()
	if s := a.sharedStatus(); s.Stage != "error" || s.LastError != "selected context observation unavailable" {
		t.Fatal(s)
	}
}
