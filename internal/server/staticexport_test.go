package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
)

func TestStaticExportSelectedShellReceiptPlacementsAndNativeChrome(t *testing.T) {
	selection, repo, _ := fragmentSlideFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/app.git")
	var previous PageShellData
	var paths []string
	for range 2 {
		if err := ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
			paths = append(paths, selected.SagaRoot)
			facts, err := captureStaticExportNativeFacts(ctx, selected)
			if err != nil {
				return err
			}
			shell, err := facts.Shell(ctx, selected.View, DirectoryPageRequest("/", ""))
			if err != nil {
				return err
			}
			owner := &app{root: selected.SagaRoot, sourceDir: selected.SourceRoot, rng: gitdiff.Range{Head: selected.View.SourceCommit}, template: serverTemplate(t)}
			live, err := owner.shell(httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx))
			if err != nil {
				return err
			}
			native, err := CapturePageShell(live, owner.sagaTheme())
			if err != nil {
				return err
			}
			// Selected reading explicitly uses a content receipt rather than a
			// live checkout stat token. All other native chrome facts match.
			native.ShellVersion = shell.ShellVersion
			if !reflect.DeepEqual(native, shell) {
				t.Errorf("selected chrome differs from native chrome\nnative=%+v\nselected=%+v", native, shell)
			}
			if previous.ShellVersion != "" && !reflect.DeepEqual(previous, shell) {
				t.Error("extraction placement/mtime changed selected shell")
			}
			previous = shell
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if paths[0] == paths[1] || previous.ShellVersion == "" {
		t.Fatal("independent extraction/version not exercised")
	}
	root := t.TempDir()
	writeServerFile(t, filepath.Join(root, "overview.fragment", "content.md"), "first")
	first, err := staticExportShellReceipt(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	writeServerFile(t, filepath.Join(root, "overview.fragment", "content.md"), "other")
	second, err := staticExportShellReceipt(t.Context(), root)
	if err != nil || first == second {
		t.Fatal("consumed content did not invalidate shell receipt", err)
	}
}

func TestStaticExportColdWarmNativeCacheAndSourceFreeFiles(t *testing.T) {
	selection, repo, target := fragmentSlideFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/acme/app.git")
	native := nativeWrapper(t, selection.SagaRoot, target)
	if native.Code != 200 {
		t.Fatal(native.Code, native.Body.String())
	}
	cache := t.TempDir()
	parent := t.TempDir()
	first := filepath.Join(parent, "first")
	report, err := ExportStatic(t.Context(), selection, StaticExportOptions{Output: first, BasePath: "/repo/", CacheRoot: cache})
	if err != nil {
		t.Fatal(err)
	}
	if report.Prepared == 0 || report.Context.Snapshot.Commit != selection.SagaRevision || report.BasePath != "/repo/" {
		t.Fatal(report)
	}
	var publication struct {
		Complete bool
		Native   StaticManifest
	}
	body, err := os.ReadFile(filepath.Join(first, "manifest.json"))
	if err != nil || json.Unmarshal(body, &publication) != nil || !publication.Complete {
		t.Fatal("missing complete manifest", err)
	}
	if err = publication.Native.Validate(); err != nil {
		t.Fatal(err)
	}
	store, err := fragmentcache.Open(cache, fragmentcache.CacheOwner{SagaRoot: selection.SagaRoot})
	if err != nil {
		t.Fatal(err)
	}
	var warmed fragmentcache.Fragment
	for _, route := range publication.Native.Routes {
		if route.Request.Path != "/api/fragment" || route.Request.Query.Get("target") != target || route.Request.Representation != RepresentationCore {
			continue
		}
		for _, object := range publication.Native.Objects {
			if object.Selector == route.Selector {
				var ok bool
				warmed, ok = store.Lookup(object.Descriptor.Input, object.Descriptor.Surface, object.Descriptor.Renderer)
				if !ok {
					t.Fatal("normal native object not warmed")
				}
			}
		}
	}
	if len(warmed.Body) == 0 || !bytes.Equal(warmed.Body, native.Body.Bytes()) {
		t.Fatal("export did not warm unchanged native fragment")
	}
	second := filepath.Join(parent, "second")
	warm, err := ExportStatic(t.Context(), selection, StaticExportOptions{Output: second, BasePath: "/repo/", CacheRoot: cache})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("cold prepared=%d reused=%d; warm prepared=%d reused=%d", report.Prepared, report.Reused, warm.Prepared, warm.Reused)
	if warm.Prepared != 0 || warm.Reused == 0 {
		t.Fatalf("unchanged input rendered on warm export: %+v", warm)
	}
	if _, err = ExportStatic(t.Context(), selection, StaticExportOptions{Output: second, CacheRoot: cache}); err == nil {
		t.Fatal("existing output replaced")
	}
	if err = os.RemoveAll(first); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Lookup(warmed.Descriptor.Input, warmed.Descriptor.Surface, warmed.Descriptor.Renderer); !ok {
		t.Fatal("staging/output cleanup removed useful native cache")
	}
	if err = os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}
	// Only a headerless file host remains; no Change Saga/source process.
	server := httptest.NewServer(http.StripPrefix("/repo/", http.FileServer(http.Dir(second))))
	defer server.Close()
	for _, file := range []string{"index.html", "manifest.json", "_saga/static-navigation/index.html"} {
		response, err := http.Get(server.URL + "/repo/" + file)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != 200 {
			t.Fatalf("source-free %s: %d", file, response.StatusCode)
		}
	}
	if entries, err := filepath.Glob(filepath.Join(parent, ".*.staging-*")); err != nil || len(entries) > 0 {
		t.Fatal("staging survived", entries, err)
	}
}

type staticExportBatchProbe struct {
	SurfaceProducer
	active, max, calls atomic.Int32
	started            chan struct{}
	gate               <-chan struct{}
	fail               bool
}

func (p *staticExportBatchProbe) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	p.calls.Add(1)
	active := p.active.Add(1)
	defer p.active.Add(-1)
	for old := p.max.Load(); active > old; old = p.max.Load() {
		if p.max.CompareAndSwap(old, active) {
			break
		}
	}
	if p.started != nil {
		select {
		case p.started <- struct{}{}:
		case <-ctx.Done():
			return SurfaceResponse{}, ctx.Err()
		}
	}
	if p.gate != nil {
		select {
		case <-p.gate:
		case <-ctx.Done():
			return SurfaceResponse{}, ctx.Err()
		}
	}
	if p.fail {
		return SurfaceResponse{}, errors.New("owned batch failure")
	}
	return p.SurfaceProducer.RenderSurface(ctx, spec)
}

func staticExportBatchFixture(t *testing.T, count int, probe *staticExportBatchProbe) (*CapturedStaticRoutes, SurfacePreparer) {
	t.Helper()
	registry := NewStaticRouteRegistry()
	for i := range count {
		asset := CapturedAsset{Request: assetRequest(SurfaceAsset, fmt.Sprintf("/assets/fixture-%d.png", i), AssetArgs{Package: "batch", File: fmt.Sprintf("%d.png", i)}), Inputs: AssetSurfaceInputs{Class: AssetPassive, Provenance: AssetAuthoredFragment, Bytes: []byte(fmt.Sprintf("owned image %d", i)), MediaType: "image/png"}}
		owner := AssetSurfaceProducer{Inventory: &AssetInventory{Assets: []CapturedAsset{asset}}}
		spec, err := owner.DescribeSurface(t.Context(), CapturedViewContext{}, asset.Request)
		if err != nil {
			t.Fatal(err)
		}
		if err = registry.Register(spec, probe); err != nil {
			t.Fatal(err)
		}
	}
	probe.SurfaceProducer = AssetSurfaceProducer{}
	view := CapturedViewContext{Owner: fragmentcache.CacheOwner{SagaRoot: t.TempDir()}, Snapshot: fragmentcache.SnapshotContext{Version: 1, Repository: fragmentcache.Namespace{Kind: fragmentcache.LocalNamespace, ID: "batch"}, SagaID: "batch", SagaPath: "batch.saga", Snapshot: fragmentcache.SnapshotIdentity{Kind: fragmentcache.CommittedSnapshot, Commit: strings.Repeat("a", 40)}, Comparison: fragmentcache.Comparison{Kind: fragmentcache.NoComparison}, Renderer: narrativeRenderer()}}
	store, err := fragmentcache.Open(t.TempDir(), view.Owner)
	if err != nil {
		t.Fatal(err)
	}
	return &CapturedStaticRoutes{Registry: registry, View: view}, SurfacePreparer{Store: store, Producer: registry}
}

func TestStaticExportBatchCapOverlapWarmAndJoinedCancellation(t *testing.T) {
	previous := runtime.GOMAXPROCS(8)
	defer runtime.GOMAXPROCS(previous)
	gate := make(chan struct{})
	probe := &staticExportBatchProbe{gate: gate, started: make(chan struct{}, 12)}
	captured, p := staticExportBatchFixture(t, 12, probe)
	done := make(chan error, 1)
	go func() { _, _, err := prepareStaticExportBatch(t.Context(), captured, p); done <- err }()
	for range 4 {
		select {
		case <-probe.started:
		case <-time.After(10 * time.Second):
			t.Fatal("independent native work did not overlap")
		}
	}
	if probe.active.Load() != 4 {
		t.Fatal("batch did not reach native overlap", probe.active.Load())
	}
	close(gate)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if probe.max.Load() != 4 || probe.calls.Load() != 12 || probe.active.Load() != 0 {
		t.Fatal("batch cap/join", probe.max.Load(), probe.calls.Load(), probe.active.Load())
	}
	failing := &staticExportBatchProbe{fail: true}
	failed, failedPreparer := staticExportBatchFixture(t, 12, failing)
	if _, _, err := prepareStaticExportBatch(t.Context(), failed, failedPreparer); err == nil || !strings.Contains(err.Error(), "owned batch failure") {
		t.Fatal("batch failure cause lost", err)
	}
	if failing.active.Load() != 0 || failing.calls.Load() > 4 {
		t.Fatal("failed batch left active or started queued work", failing.active.Load(), failing.calls.Load())
	}
	_, counts, err := prepareStaticExportBatch(t.Context(), captured, p)
	if err != nil || counts.Prepared != 0 || counts.Reused != 12 || probe.calls.Load() != 12 {
		t.Fatal("warm batch rerendered", counts, err, probe.calls.Load())
	}
	blocked := make(chan struct{})
	probe = &staticExportBatchProbe{gate: blocked, started: make(chan struct{}, 12)}
	captured, p = staticExportBatchFixture(t, 12, probe)
	ctx, cancel := context.WithCancel(t.Context())
	go func() { _, _, err := prepareStaticExportBatch(ctx, captured, p); done <- err }()
	for range 4 {
		<-probe.started
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal("batch cancellation lost", err)
	}
	if probe.active.Load() != 0 || probe.calls.Load() != 4 {
		t.Fatal("canceled workers not joined or queued renders started", probe.active.Load(), probe.calls.Load())
	}
}

func TestStaticExportOutputCollisionCancellationAndRequiredPin(t *testing.T) {
	selection, repo, _, _ := selectedFixture(t)
	inside := filepath.Join(repo, "site")
	if _, err := ExportStatic(t.Context(), selection, StaticExportOptions{Output: inside}); err == nil {
		t.Fatal("authored repository accepted as output")
	}
	if _, err := ExportStatic(t.Context(), selection, StaticExportOptions{Output: filepath.Join(t.TempDir(), "site"), CacheRoot: filepath.Join(repo, "cache")}); err == nil {
		t.Fatal("fragment cache entered authored Git repository")
	}
	parent := t.TempDir()
	selection.RequiredSourceCommits = []string{strings.Repeat("b", 40)}
	output := filepath.Join(parent, "missing-pin")
	if report, err := ExportStatic(t.Context(), selection, StaticExportOptions{Output: output, CacheRoot: t.TempDir()}); err == nil || report.Output != "" {
		t.Fatal("missing pin succeeded", report, err)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatal("failed export published output", err)
	}
	files := staticExportFiles{}
	if err := files.add("one", []byte("one"), fragmentcache.DigestOutput([]byte("one"))); err != nil {
		t.Fatal(err)
	}
	if err := files.add("one/child", nil, fragmentcache.DigestOutput(nil)); err == nil {
		t.Fatal("file ancestor collision accepted")
	}
	if err := files.add("one", []byte("different"), fragmentcache.DigestOutput([]byte("different"))); err == nil {
		t.Fatal("different bytes collided")
	}
	if err := files.add("manifest.json", []byte(`{"complete":true}`), fragmentcache.DigestOutput([]byte(`{"complete":true}`))); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	output = filepath.Join(parent, "interrupted")
	if err := files.publish(ctx, output); !errors.Is(err, context.Canceled) {
		t.Fatal("interrupted publish succeeded", err)
	}
	if _, err := os.Stat(filepath.Join(output, "manifest.json")); !os.IsNotExist(err) {
		t.Fatal("interruption exposed complete manifest")
	}
}

func TestStaticExportInterruptedAfterNativeCacheWarming(t *testing.T) {
	selection, repo, _ := fragmentSlideFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/acme/app.git")
	cache := t.TempDir()
	store, err := fragmentcache.Open(cache, fragmentcache.CacheOwner{SagaRoot: selection.SagaRoot})
	if err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "interrupted")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	type outcome struct {
		report StaticExportReport
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		report, err := ExportStatic(ctx, selection, StaticExportOptions{Output: output, CacheRoot: cache})
		done <- outcome{report, err}
	}()
	timer := time.NewTimer(45 * time.Second)
	defer timer.Stop()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	var descriptors []string
	observed := false
	for !observed {
		select {
		case result := <-done:
			t.Fatalf("export finished before interruption: %+v %v", result.report, result.err)
		case <-timer.C:
			t.Fatal("native cache warming not observed")
		case <-tick.C:
			descriptors, err = filepath.Glob(filepath.Join(store.Root(), "descriptors", "*.json"))
			if err != nil {
				t.Fatal(err)
			}
			if len(descriptors) > 0 {
				cancel()
				observed = true
			}
		}
	}
	result := <-done
	if !errors.Is(result.err, context.Canceled) || result.report.Output != "" {
		t.Fatal("interrupted export falsely succeeded", result)
	}
	if _, err := os.Stat(filepath.Join(output, "manifest.json")); !os.IsNotExist(err) {
		t.Fatal("interruption exposed completed manifest", err)
	}
	valid := false
	for _, file := range descriptors {
		body, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var d fragmentcache.Descriptor
		if json.Unmarshal(body, &d) != nil {
			continue
		}
		if _, ok := store.Lookup(d.Input, d.Surface, d.Renderer); ok {
			valid = true
			break
		}
	}
	if !valid {
		t.Fatal("interruption discarded already warmed valid normal objects")
	}
}

func TestStaticExportPublicationPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix publication permission bits")
	}
	parent := t.TempDir()
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	files := staticExportFiles{}
	for name, body := range map[string]string{"assets/native.txt": "native body", "manifest.json": `{"complete":true}`} {
		if err := files.add(name, []byte(body), fragmentcache.DigestOutput([]byte(body))); err != nil {
			t.Fatal(err)
		}
	}
	output := filepath.Join(parent, "site")
	if err := files.publish(t.Context(), output); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]os.FileMode{output: 0755, filepath.Join(output, "assets"): 0755, filepath.Join(output, "assets/native.txt"): 0644, filepath.Join(output, "manifest.json"): 0644, parent: 0700, cache.Root(): 0700} {
		info, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s mode=%o want=%o", name, info.Mode().Perm(), want)
		}
	}
}
