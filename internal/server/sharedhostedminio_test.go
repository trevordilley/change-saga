package server

// Opt-in acceptance against the already running, loopback-only MinIO/nginx
// harness. Native producers and all publication bytes remain production-owned.
import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

type hostedMinIONative struct {
	Spec       SurfaceSpec   `json:"-"`
	Result     PrepareResult `json:"-"`
	Request    StaticRequest
	Descriptor fragmentcache.Descriptor
	Body       []byte
	Status     int
	Media      string
	Headers    []fragmentcache.Header
}
type hostedMinIOFixture struct {
	Base, Context, Commit, HeldPath string
	Records                         []hostedMinIONative
}

func hostedMinIOGuard(t *testing.T) string {
	t.Helper()
	if os.Getenv("CHANGE_SAGA_HOSTED_MINIO_ACCEPTANCE") != "1" {
		t.Skip("explicit local MinIO native/browser acceptance opt-in required")
	}
	for name, want := range map[string]string{"AWS_ENDPOINT_URL_S3": "http://127.0.0.1:18090", "AWS_ACCESS_KEY_ID": "changesaga-local-only", "AWS_SECRET_ACCESS_KEY": "changesaga-local-only-secret", "AWS_EC2_METADATA_DISABLED": "true", "AWS_REGION": "us-east-1", "AWS_DEFAULT_REGION": "us-east-1", "AWS_IGNORE_CONFIGURED_ENDPOINT_URLS": "false"} {
		if os.Getenv(name) != want {
			t.Fatalf("local isolation guard: %s", name)
		}
	}
	for _, name := range []string{"AWS_PROFILE", "AWS_DEFAULT_PROFILE", "AWS_SESSION_TOKEN", "AWS_WEB_IDENTITY_TOKEN_FILE", "AWS_ROLE_ARN", "AWS_ROLE_SESSION_NAME", "AWS_CONTAINER_CREDENTIALS_RELATIVE_URI", "AWS_CONTAINER_CREDENTIALS_FULL_URI"} {
		if os.Getenv(name) != "" {
			t.Fatalf("local isolation guard: %s must be empty", name)
		}
	}
	for _, name := range []string{"AWS_CONFIG_FILE", "AWS_SHARED_CREDENTIALS_FILE"} {
		b, e := os.ReadFile(os.Getenv(name))
		if e != nil || len(b) != 0 {
			t.Fatalf("%s must name an isolated empty file", name)
		}
	}
	if os.Getenv("SSL_CERT_FILE") == "" {
		t.Fatal("command-local CA required")
	}
	out := os.Getenv("CHANGE_SAGA_HOSTED_MINIO_OUTPUT")
	if !filepath.IsAbs(out) {
		t.Fatal("absolute retained evidence directory required")
	}
	if e := os.MkdirAll(out, 0755); e != nil {
		t.Fatal(e)
	}
	entries, e := os.ReadDir(out)
	if e != nil || len(entries) != 0 {
		t.Fatal("fresh empty evidence directory required before SDK discovery")
	}
	return out
}
func hostedMinIOWrite(t *testing.T, out, name string, v any) {
	t.Helper()
	b, e := json.MarshalIndent(v, "", "  ")
	if e == nil {
		e = os.WriteFile(filepath.Join(out, name+".tmp"), b, 0644)
		if e == nil {
			e = os.Rename(filepath.Join(out, name+".tmp"), filepath.Join(out, name))
		}
	}
	if e != nil {
		t.Fatal(e)
	}
}
func hostedMinIOGet(ctx context.Context, path string) ([]byte, string, int, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:18080"+path, nil)
	if e != nil {
		return nil, "", 0, e
	}
	r, e := http.DefaultClient.Do(req)
	if e != nil {
		return nil, "", 0, e
	}
	defer r.Body.Close()
	b, e := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	return b, r.Header.Get("Content-Type"), r.StatusCode, e
}
func hostedMinIOWait(ctx context.Context, out, name string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		if data, e := os.ReadFile(filepath.Join(out, "browser-failed.json")); e == nil {
			return fmt.Errorf("browser failed before %s: %s", name, data)
		}
		if _, e := os.Stat(filepath.Join(out, name)); e == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

func TestSharedHostedMinIONativeAcceptance(t *testing.T) {
	out := hostedMinIOGuard(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	for _, probe := range []struct {
		url    string
		status int
	}{{"http://127.0.0.1:18090/minio/health/live", 200}, {"http://127.0.0.1:18080/healthz", 200}, {"http://127.0.0.1:18080/current/", 503}} {
		req, _ := http.NewRequestWithContext(ctx, "GET", probe.url, nil)
		r, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatalf("existing local infrastructure unavailable: %v", e)
		}
		r.Body.Close()
		if r.StatusCode != probe.status {
			t.Fatalf("existing infrastructure %s: %d", probe.url, r.StatusCode)
		}
	}
	a, first, _ := watchNarrativeFixture(t)
	// Match the fixture's actual Git remote, retaining selected OIDs verbatim.
	a.shared = fragmentcache.SharedOptions{UploadBucket: "change-saga-local-objects", UploadRegion: "us-east-1"}
	firstRun := newHostedMinIOPrefix(ctx, true)
	defer func() {
		if firstRun.started && !firstRun.stopped {
			if e := firstRun.stop(t, out, "first"); e != nil {
				t.Error(e)
			}
		}
	}()
	var mu sync.Mutex
	var records []hostedMinIONative
	var runtime *sharedHostedRuntime
	// A recorder observes completed native envelopes; it neither renders nor
	// changes publisher behavior. First selection uses the nil SDK everywhere.
	var delegate fragmentcache.SharedPublishS3Client
	a.sharedWatch = &sharedWatchHooks{
		publish: func(ctx context.Context, c fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
			u, e := fragmentcache.NewSharedPublishUnit(c, d, b)
			if e != nil {
				return e
			}
			return u.Publish(ctx, a.shared, delegate)
		},
		hosted: func(ctx context.Context, v CapturedViewContext, n *selectedNativeCatalog, p SurfacePreparer) (*sharedHostedRuntime, error) {
			r, e := newSharedHostedRuntime(ctx, v, n, p, a.shared, delegate)
			if e == nil {
				mu.Lock()
				runtime = r
				mu.Unlock()
			}
			return r, e
		},
		unitReady: func(_ context.Context, _ CapturedViewContext, s SurfaceSpec, r PrepareResult) error {
			request, e := NativeStaticRequest(s.SurfaceRequest)
			if e != nil {
				return e
			}
			mu.Lock()
			defer mu.Unlock()
			records = append(records, hostedMinIONative{s, r, request, *r.descriptor, bytes.Clone(r.Body), r.Status, r.MediaType, append([]fragmentcache.Header{}, r.Headers...)})
			return nil
		},
	}
	selection := watchObserved(t, a)
	// The ordinary selected loader must see the portable identity used by this
	// fixture's existing origin, not a materialized worktree's local namespace.
	selection.Repository = fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/app.git"}
	selection.SourceNamespace = selection.Repository
	done := firstRun.done
	firstRun.started = true
	go func() { done <- a.prepareSharedSelection(firstRun.ctx, selection) }()
	select {
	case <-firstRun.coreHeld:
	case <-time.After(2 * time.Minute):
		t.Fatal("two-minute milestone exceeded: first native Core admission")
	case e := <-done:
		done <- e
		t.Fatalf("native preparation exited before held product: %v", e)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	mu.Lock()
	r := runtime
	initialRecords := append([]hostedMinIONative{}, records...)
	mu.Unlock()
	if r == nil {
		t.Fatal("native runtime absent")
	}
	fixture := hostedMinIOFixture{r.projection.Requests.Config.BasePath, string(r.projection.Context), selection.SagaRevision, "/features/core", initialRecords}
	hostedMinIOWrite(t, out, "initial.json", fixture)
	t.Logf("HOME-before-held native source=%s context=%s base=%s records=%d", fixture.Commit, fixture.Context, fixture.Base, len(initialRecords))
	// Verify the runtime's own immutable bootstrap through the existing gateway.
	for _, a := range r.projection.Artifacts() {
		b, media, status, e := hostedMinIOGet(ctx, a.Path)
		if e != nil || status != 200 || media != a.Result.MediaType || !bytes.Equal(b, a.Result.Body) {
			t.Fatalf("actual bootstrap mismatch %s status=%d media=%s err=%v", a.Path, status, media, e)
		}
	}
	hostedMinIOVerifyNative(t, ctx, r, initialRecords, "/")
	pendingEntry, pendingMedia, pendingStatus, e := hostedMinIOGet(ctx, fixture.Base+"features/core")
	hostedMinIOWrite(t, out, "pending-full-entry.json", map[string]any{"http": pendingStatus, "media": pendingMedia, "body": pendingEntry, "error": fmt.Sprint(e)})
	if e != nil || pendingStatus != 200 || pendingMedia != "text/html; charset=utf-8" {
		t.Fatalf("selected pending Full entry missing before Core capture: HTTP%d media=%s err=%v", pendingStatus, pendingMedia, e)
	}

	// Browser coordinates release only through local evidence files. It talks
	// exclusively to existing nginx, with its original fetch/XHR implementations.
	node := exec.CommandContext(ctx, "node", "sharedhostedminio_probe.mjs", out)
	node.Env = os.Environ()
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
	// Always cancel/reap the owned browser, including failed native assertions.
	defer func() {
		cancel()
		if browserDone == nil {
			return
		}
		select {
		case <-browserDone:
		case <-time.After(8 * time.Second):
			_ = node.Process.Kill()
		}
	}()
	if e = hostedMinIOWait(ctx, out, "release-first"); e != nil {
		t.Fatal("browser did not finish independent native/pending proof", e)
	}

	firstRun.releaseOnce.Do(func() { close(firstRun.releaseCore) })
	select {
	case <-firstRun.unrelatedHeld:
	case <-time.After(2 * time.Minute):
		t.Fatal("two-minute milestone exceeded: first native unrelated-owner admission")
	case e = <-done:
		done <- e
		t.Fatalf("native preparation exited before unrelated design-system owner: %v", e)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	mu.Lock()
	all := append([]hostedMinIONative{}, records...)
	mu.Unlock()
	hostedMinIOWrite(t, out, "native-first.json", all)
	// This signal means every required exact route was accepted through the
	// real gateway. It does not depend on completion of unrelated directories,
	// technical pages, Plans or Reviews, and does not claim a complete selection.
	accepted := hostedMinIORequiredRoutes(t, ctx, r, all)
	readyEntry, readyMedia, readyStatus, e := hostedMinIOGet(ctx, fixture.Base+"features/core")
	if e != nil || readyStatus != 200 || readyMedia != pendingMedia || !bytes.Equal(readyEntry, pendingEntry) {
		t.Fatalf("actual pending/Ready Full entry bytes or MIME changed: HTTP%d media=%s err=%v", readyStatus, readyMedia, e)
	}
	hostedMinIOWrite(t, out, "required-ready-first.json", accepted)
	if e = firstRun.stop(t, out, "first"); e != nil {
		t.Fatal(e)
	}
	fixture.Records = all
	hostedMinIOWrite(t, out, "first-ready.json", fixture)
	hostedMinIOColdReaders(t, ctx, a, selection, all, out)
	if e = hostedMinIOWait(ctx, out, "first-browsed"); e != nil {
		t.Fatal("browser did not finish original pending Full/reload and native lazy proof before second commit", e)
	}
	// A second actual Git commit changes one narrative. Both immutable views
	// must remain usable, and real SDK HEAD reuse must avoid raw-object PUTs.
	writeServerFile(t, filepath.Join(first, "content.md"), "A captured story.\n\nSECOND COMMITTED CONTEXT.\n")
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "MinIO selected second context")
	next := watchObserved(t, a)
	next.Repository = selection.Repository
	next.SourceNamespace = selection.SourceNamespace
	sdk, e := fragmentcache.NewBackgroundS3Client(ctx, a.shared)
	if e != nil {
		t.Fatal(e)
	}
	trace := &hostedMinIOTrace{client: sdk}
	delegate = trace

	mu.Lock()
	records = nil
	runtime = nil
	mu.Unlock()
	secondRun := newHostedMinIOPrefix(ctx, false)
	defer func() {
		if secondRun.started && !secondRun.stopped {
			if e := secondRun.stop(t, out, "second"); e != nil {
				t.Error(e)
			}
		}
	}()
	secondRun.started = true
	go func() { secondRun.done <- a.prepareSharedSelection(secondRun.ctx, next) }()
	select {
	case <-secondRun.unrelatedHeld:
	case <-time.After(2 * time.Minute):
		t.Fatal("two-minute milestone exceeded: second native unrelated-owner admission")
	case e = <-secondRun.done:
		secondRun.done <- e
		t.Fatalf("second native prefix exited before unrelated design-system owner: %v", e)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	mu.Lock()
	secondRuntime := runtime
	second := append([]hostedMinIONative{}, records...)
	mu.Unlock()
	hostedMinIOWrite(t, out, "native-second.json", second)
	if secondRuntime == nil {
		t.Fatal("second production runtime absent")
	}
	accepted = hostedMinIORequiredRoutes(t, ctx, secondRuntime, second)
	hostedMinIOWrite(t, out, "required-ready-second.json", accepted)
	if e = secondRun.stop(t, out, "second"); e != nil {
		t.Fatal(e)
	}
	hostedMinIOWrite(t, out, "sdk-second.json", trace.events)
	newer := hostedMinIOFixture{secondRuntime.projection.Requests.Config.BasePath, string(secondRuntime.projection.Context), next.SagaRevision, fixture.HeldPath, second}
	if newer.Context == fixture.Context || newer.Base == fixture.Base || newer.Commit == fixture.Commit {
		t.Fatal("two real commits did not isolate contexts")
	}
	rawHeads, rawPuts := 0, 0
	for _, event := range trace.events {
		if strings.Contains(event.Key, "/objects/") {
			if event.Method == "HEAD" && event.Err == "" {
				rawHeads++
			}
			if event.Method == "PUT" {
				rawPuts++
			}
		}
	}
	if rawHeads == 0 {
		t.Fatal("no actual SDK raw-object reuse observed")
	}

	var unchanged hostedMinIONative
	for _, n := range all {
		if n.Spec.Kind == SurfaceNarrative && n.Spec.Surface.Target == saga.FragmentTarget("capture", "other") {
			unchanged = n
			break
		}
	}
	same := false
	for _, n := range second {
		if n.Spec.InputFingerprint == unchanged.Spec.InputFingerprint && n.Result.OutputDigest == unchanged.Result.OutputDigest && bytes.Equal(n.Body, unchanged.Body) {
			same = true
		}
	}
	if !same {
		t.Fatal("unchanged native narrative lost input/output/byte reuse across real commits")
	}
	nativeObject, _ := fragmentcache.SharedObjectKey(unchanged.Descriptor.Output)
	hostedObject := strings.TrimPrefix(r.projection.Requests.Config.ObjectBasePath, "/") + strings.TrimPrefix(string(unchanged.Result.OutputDigest), "sha256:") + "/" + staticDocumentHash([]byte("application/octet-stream")) + ".bin"
	for _, key := range []string{nativeObject, hostedObject} {
		heads, puts := 0, 0
		for _, event := range trace.events {
			if event.Key == key {
				if event.Method == "HEAD" && event.Err == "" {
					heads++
				}
				if event.Method == "PUT" {
					puts++
				}
			}
		}
		if heads == 0 || puts != 0 {
			t.Fatalf("unchanged raw native/delivery object did not reuse actual SDK checksum HEAD without PUT: %s heads=%d puts=%d", key, heads, puts)
		}
	}
	hostedMinIOWrite(t, out, "second-ready.json", newer)
	hostedMinIOWrite(t, out, "go-evidence.json", map[string]any{"source1": fixture.Commit, "source2": newer.Commit, "context1": fixture.Context, "context2": newer.Context, "firstNativeUnits": len(all), "secondNativeUnits": len(second), "secondRawHeads": rawHeads, "secondRawPuts": rawPuts, "nilClientFirst": true, "canonicalAcceptance": false, "completeSelection": false, "unrelatedOwnerCanceled": "/design-system", "coordination": "required exact native routes accepted before ready milestone"})
	select {
	case e = <-browserDone:
		browserDone = nil
		if e != nil {
			t.Fatalf("actual nginx browser proof: %v (see %s)", e, out)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	t.Logf("two committed contexts; real SDK reused raw HEADs=%d new raw PUTs=%d; browser evidence=%s", rawHeads, rawPuts, out)
}

// Each selected prefix ends at an actual unrelated native owner, after Core's
// own full/HX variants have been visited. No catalog or native body is replaced.
type hostedMinIOPrefix struct {
	ctx                                  context.Context
	cancel                               context.CancelFunc
	coreHeld, releaseCore, unrelatedHeld chan struct{}
	releaseOnce                          sync.Once
	done                                 chan error
	started, stopped                     bool
}

func newHostedMinIOPrefix(parent context.Context, holdCore bool) *hostedMinIOPrefix {
	ctx, cancel := context.WithCancel(parent)
	p := &hostedMinIOPrefix{ctx: ctx, cancel: cancel, coreHeld: make(chan struct{}), releaseCore: make(chan struct{}), unrelatedHeld: make(chan struct{}), done: make(chan error, 1)}
	var coreOnce, unrelatedOnce atomic.Bool
	p.ctx = context.WithValue(ctx, sharedNativeCaptureHooksKey{}, &sharedNativeCaptureHooks{product: func(ctx context.Context, s SelectedSnapshot, r SurfaceRequest, related *relatedReviewIndex) (ProductPageContent, error) {
		if holdCore && r.LogicalPath == "/features/core" && coreOnce.CompareAndSwap(false, true) {
			close(p.coreHeld)
			select {
			case <-p.releaseCore:
			case <-ctx.Done():
				return ProductPageContent{}, ctx.Err()
			}
		}
		if r.LogicalPath == "/design-system" && unrelatedOnce.CompareAndSwap(false, true) {
			close(p.unrelatedHeld)
			<-ctx.Done()
			return ProductPageContent{}, ctx.Err()
		}
		return CaptureSelectedProductPage(ctx, s, r, related)
	}})
	return p
}
func (p *hostedMinIOPrefix) stop(t *testing.T, out, name string) error {
	if p.stopped {
		return nil
	}
	p.cancel()
	select {
	case err := <-p.done:
		p.stopped = true
		onlyCancellation := hostedMinIOOnlyCancellation(err)
		hostedMinIOWrite(t, out, name+"-worker-stop.json", map[string]any{"error": fmt.Sprint(err), "onlyCancellation": onlyCancellation, "unrelatedOwner": "/design-system", "completeSelection": false})
		if !onlyCancellation {
			if err == nil {
				return fmt.Errorf("%s native prefix unexpectedly completed instead of holding unrelated owner", name)
			}
			return fmt.Errorf("%s native prefix retained non-cancellation failure: %w", name, err)
		}
		return nil
	case <-time.After(10 * time.Second):
		return fmt.Errorf("%s owned native prefix did not stop", name)
	}
}

// Synchronize only the actual selectors needed by the retained browser and SDK
// assertions. Every route must name the unchanged original native envelope and
// exact delivery bytes; an incomplete prerequisite remains a hard failure.
func hostedMinIORequiredRoutes(t *testing.T, ctx context.Context, r *sharedHostedRuntime, records []hostedMinIONative) []map[string]any {
	t.Helper()
	homeAccepted := false
	core := map[Representation]bool{RepresentationFull: false, RepresentationCore: false, RepresentationHXKeptShell: false, RepresentationHXReplacementShell: false}
	targets := map[string]bool{saga.FragmentTarget("capture", "story"): false, saga.FragmentTarget("capture", "other"): false}
	var accepted []map[string]any
	for _, n := range records {
		wanted := n.Spec.Kind == SurfacePageShell && (n.Request.Path == "/features/core" || n.Request.Path == "/" && n.Request.Representation == RepresentationFull)
		if n.Spec.Kind == SurfacePageShell && n.Request.Path == "/" && n.Request.Representation == RepresentationFull {
			homeAccepted = true
		}
		if n.Spec.Kind == SurfacePageShell && n.Request.Path == "/features/core" {
			if _, ok := core[n.Request.Representation]; ok {
				core[n.Request.Representation] = true
			}
		}
		if n.Spec.Kind == SurfaceNarrative {
			if _, ok := targets[n.Spec.Surface.Target]; ok {
				wanted = true
				targets[n.Spec.Surface.Target] = true
			}
		}
		if !wanted {
			continue
		}
		declaration, e := r.declaration(ctx, n.Spec.SurfaceRequest)
		if e != nil {
			t.Fatal(e)
		}
		body, _, status, e := hostedMinIOGet(ctx, declaration.Declaration.Route.ReceiptURL)
		if e != nil || status != 200 {
			t.Fatalf("required exact native route not accepted %s HTTP%d err=%v", declaration.Declaration.Route.Key, status, e)
		}
		var receipt SharedHostedReadyReceipt
		if e = json.Unmarshal(body, &receipt); e != nil {
			t.Fatal(e)
		}
		if receipt.Context != r.projection.Context || receipt.Key != declaration.Declaration.Route.Key {
			t.Fatal("required ready identity differs", declaration.Declaration.Route.Key)
		}
		// The legacy narrative cache is intentionally header-free. Compare
		// delivery with its existing native HTTP contract (fragmentContent adds
		// no-store), while retaining exact original descriptor/body checks.
		expectedHTTP, e := staticNativeHTTPResponse(n.Spec.canonicalRequest, n.Descriptor)
		if e != nil {
			t.Fatal(e)
		}
		if n.Spec.Kind == SurfaceNarrative {
			noStore := []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: fragmentcache.CacheNoStore}}
			if len(n.Descriptor.Headers) != 0 || expectedHTTP.Policy != StaticNativeFragmentHTTPEnvelope || !reflect.DeepEqual(expectedHTTP.Headers, noStore) {
				t.Fatal("legacy narrative must keep its native cache header-free and its ordinary HTTP wrapper exactly no-store", n.Descriptor, expectedHTTP)
			}
		}
		found := false
		for _, entry := range receipt.Entries {
			if entry.Key != receipt.Key {
				continue
			}
			raw, media, status, e := hostedMinIOGet(ctx, entry.ObjectURL)
			if e != nil || status != 200 || media != "application/octet-stream" || !bytes.Equal(raw, n.Body) || !reflect.DeepEqual(entry.Descriptor, n.Descriptor) || !reflect.DeepEqual(entry.Response, expectedHTTP) {
				t.Fatalf("required exact native bytes/envelope differ %s HTTP%d media=%s err=%v bodyEqual=%t descriptorEqual=%t expectedHTTP=%+v actualHTTP=%+v", entry.Key, status, media, e, bytes.Equal(raw, n.Body), reflect.DeepEqual(entry.Descriptor, n.Descriptor), expectedHTTP, entry.Response)
			}
			accepted = append(accepted, map[string]any{"key": entry.Key, "context": receipt.Context, "input": entry.Descriptor.Input, "output": entry.Descriptor.Output, "ready": declaration.Declaration.Route.ReceiptURL, "object": entry.ObjectURL, "http": status, "nativeHTTP": expectedHTTP, "cacheDescriptorUnchanged": true})
			found = true
		}
		if !found {
			t.Fatal("required ready omitted exact native entry", receipt.Key)
		}
	}
	if !homeAccepted {
		t.Fatal("required native HOME Full absent")
	}
	for representation, found := range core {
		if !found {
			t.Fatal("required Core native representation absent", representation)
		}
	}
	for target, found := range targets {
		if !found {
			t.Fatal("required real native narrative absent", target)
		}
	}
	t.Logf("accepted exact required native routes=%d before unrelated owner cancellation", len(accepted))
	return accepted
}

func hostedMinIOVerifyNative(t *testing.T, ctx context.Context, r *sharedHostedRuntime, records []hostedMinIONative, path string) {
	t.Helper()
	verified := 0
	for _, native := range records {
		if native.Request.Path != path || native.Spec.Kind != SurfacePageShell {
			continue
		}
		declaration, e := r.declaration(ctx, native.Spec.SurfaceRequest)
		if e != nil {
			t.Fatal(e)
		}
		b, _, status, e := hostedMinIOGet(ctx, declaration.Declaration.Route.ReceiptURL)
		if e != nil || status != 200 {
			t.Fatalf("native ready %s: %d %v", path, status, e)
		}
		var receipt SharedHostedReadyReceipt
		if e = json.Unmarshal(b, &receipt); e != nil {
			t.Fatal(e)
		}
		if receipt.Context != r.projection.Context || receipt.Key != declaration.Declaration.Route.Key {
			t.Fatal("native readiness context/selector differs", path)
		}
		matched := false
		for _, entry := range receipt.Entries {
			if entry.Key != declaration.Declaration.Route.Key {
				continue
			}
			raw, media, status, e := hostedMinIOGet(ctx, entry.ObjectURL)
			if e != nil || status != 200 || media != "application/octet-stream" || !bytes.Equal(raw, native.Body) || !reflect.DeepEqual(entry.Descriptor, native.Descriptor) || entry.Response.Status != native.Status || entry.Response.MediaType != native.Media || !reflect.DeepEqual(entry.Response.Headers, native.Result.Headers) {
				t.Fatalf("native envelope/bytes changed %s %s status=%d media=%s err=%v", path, native.Request.Representation, status, media, e)
			}
			matched = true
			verified++
		}
		if !matched {
			t.Fatalf("ready receipt omitted native %s", path)
		}
	}
	if verified == 0 {
		t.Fatalf("no actual native shells verified at %s", path)
	}
	t.Logf("exact native raw bytes + descriptor/status/media/headers: %s variants=%d", path, verified)
}

type hostedMinIOReadTrace struct {
	base  http.RoundTripper
	paths []string
}

func (r *hostedMinIOReadTrace) RoundTrip(q *http.Request) (*http.Response, error) {
	r.paths = append(r.paths, q.URL.Path)
	return r.base.RoundTrip(q)
}
func hostedMinIOColdReaders(t *testing.T, ctx context.Context, a *app, selection SnapshotSelection, records []hostedMinIONative, out string) {
	t.Helper()
	ca, e := os.ReadFile(os.Getenv("SSL_CERT_FILE"))
	if e != nil {
		t.Fatal(e)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		t.Fatal("invalid command-local CA")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	defer transport.CloseIdleConnections()
	var native hostedMinIONative
	for _, n := range records {
		if n.Spec.Kind == SurfaceNarrative && n.Spec.Surface.Target == saga.FragmentTarget("capture", "other") {
			native = n
			break
		}
	}
	if native.Descriptor.Input == "" {
		t.Fatal("unchanged native narrative not captured")
	}
	var evidence []map[string]any
	for index := 0; index < 2; index++ {
		store, e := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: a.root})
		if e != nil {
			t.Fatal(e)
		}
		trace := &hostedMinIOReadTrace{base: transport}
		reader, e := fragmentcache.NewSharedReader(fragmentcache.SharedOptions{ReadBase: "https://127.0.0.1:18443/shared/", ReadTimeout: 5 * time.Second}, trace)
		if e != nil {
			t.Fatal(e)
		}
		renders := 0
		e = ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, s SelectedSnapshot) error {
			producer := NarrativeSurfaceProducer{Document: mustSelectedDocument(t, s.SagaRoot), Template: a.template}
			spec, e := producer.DescribeSurface(ctx, s.View, native.Spec.SurfaceRequest)
			if e != nil {
				return e
			}
			if spec.InputFingerprint != native.Spec.InputFingerprint {
				return fmt.Errorf("cold owner native input differs")
			}
			hitCtx := context.WithValue(ctx, surfaceRenderObserverKey{}, func(surfaceRenderEvent) { renders++ })
			result, e := (SurfacePreparer{Producer: producer, Store: store, Shared: reader}).PrepareSurface(hitCtx, spec)
			if e != nil {
				return e
			}
			if renders != 0 || !bytes.Equal(result.Body, native.Body) || !reflect.DeepEqual(*result.descriptor, native.Descriptor) {
				return fmt.Errorf("native cold shared read differs or rendered: %d", renders)
			}
			return nil
		})
		if e != nil {
			t.Fatal(e)
		}
		descriptorKey, _ := fragmentcache.SharedDescriptorKey(native.Descriptor.Input)
		objectKey, _ := fragmentcache.SharedObjectKey(native.Descriptor.Output)
		if !reflect.DeepEqual(trace.paths, []string{"/shared/" + descriptorKey, "/shared/" + objectKey}) {
			t.Fatalf("cold owner did not use direct exact input: %v", trace.paths)
		}
		evidence = append(evidence, map[string]any{"owner": index, "renders": renders, "paths": trace.paths, "input": native.Descriptor.Input})
	}
	hostedMinIOWrite(t, out, "cold-readers.json", evidence)
	t.Log("two isolated ordinary owner caches: strict CA/hostname TLS, direct native input descriptor/object GETs, observed renders=0 (explicit macOS CA transport, not default trust proof)")
}

type hostedMinIOEvent struct{ Method, Key, Err string }
type hostedMinIOTrace struct {
	client *s3.Client
	events []hostedMinIOEvent
}

func (c *hostedMinIOTrace) record(method, key string, e error) {
	event := hostedMinIOEvent{Method: method, Key: key}
	if e != nil {
		event.Err = e.Error()
	}
	c.events = append(c.events, event)
}
func (c *hostedMinIOTrace) HeadObject(ctx context.Context, in *s3.HeadObjectInput, o ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	v, e := c.client.HeadObject(ctx, in, o...)
	c.record("HEAD", aws.ToString(in.Key), e)
	return v, e
}
func (c *hostedMinIOTrace) PutObject(ctx context.Context, in *s3.PutObjectInput, o ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	if aws.ToString(in.IfNoneMatch) != "*" {
		return nil, fmt.Errorf("actual publisher omitted conditional PUT")
	}
	v, e := c.client.PutObject(ctx, in, o...)
	c.record("PUT", aws.ToString(in.Key), e)
	return v, e
}
func (c *hostedMinIOTrace) GetObject(ctx context.Context, in *s3.GetObjectInput, o ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	v, e := c.client.GetObject(ctx, in, o...)
	c.record("GET", aws.ToString(in.Key), e)
	return v, e
}

// The full progressive attempt can fail for a derived prerequisite while its
// original native publication is already valid. Keep that independent strict
// read proof runnable against this worker's retained, actual SDK evidence.
func TestSharedHostedMinIOExistingNativeRead(t *testing.T) {
	out := hostedMinIOGuard(t)
	source := os.Getenv("CHANGE_SAGA_HOSTED_MINIO_EXISTING")
	if !filepath.IsAbs(source) {
		t.Fatal("absolute existing evidence directory required")
	}
	data, e := os.ReadFile(filepath.Join(source, "native-first.json"))
	if e != nil {
		t.Fatal(e)
	}
	var records []hostedMinIONative
	if e = json.Unmarshal(data, &records); e != nil {
		t.Fatal(e)
	}
	for index := range records {
		n := &records[index]
		if n.Descriptor.Surface.Representation == "narrative-html" {
			n.Spec = SurfaceSpec{SurfaceRequest: NarrativeSurfaceRequest(n.Descriptor.Surface.Target), Surface: n.Descriptor.Surface, InputFingerprint: n.Descriptor.Input}
		}
	}
	a, _, _ := watchNarrativeFixture(t)
	selection := watchObserved(t, a)
	selection.Repository = fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/app.git"}
	selection.SourceNamespace = selection.Repository
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	hostedMinIOColdReaders(t, ctx, a, selection, records, out)
	hostedMinIOWrite(t, out, "read-source.json", map[string]any{"retainedRealNativeEvidence": source, "freshLocalSourceCommit": selection.SagaRevision, "nativeProtocolOnly": true, "hostedLazyReady": false})
}
