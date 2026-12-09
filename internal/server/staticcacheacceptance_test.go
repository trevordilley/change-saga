package server

import (
	"bytes"
	"context"
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/planstore"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// This fixture writes authored packages through the native writers. It stays
// deliberately small: cache acceptance does not repeat the 205-file closure
// fixture, and reports work counts rather than asserting a latency threshold.
type staticCacheAcceptanceFixture struct {
	Root, Repo, Cache, Revision, Base string
	Paths                             []string
	RequireHits                       bool
}

func newStaticCacheAcceptanceFixture(t *testing.T) staticCacheAcceptanceFixture {
	t.Helper()
	root, repo := termSaga(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	for _, id := range []string{"one", "two"} {
		dir := filepath.Join(serverFeatureDir(root), id+".fragment")
		writeServerJSON(t, filepath.Join(dir, "fragment.json"), saga.FragmentManifest{Version: 2, ID: id, Title: id, MediaType: "text/markdown", Entrypoint: "content.md"})
		writeServerFile(t, filepath.Join(dir, "content.md"), "# Topic\n\nA captured story. [Native record](/records/urn:change-saga:test:feature:core).\n")
		writeServerFile(t, filepath.Join(dir, "___landmarks", "mark.landmark", "landmark.json"), `{"version":2,"id":"mark","label":"Marked text","selector":{"type":"text","exact":"captured","prefix":"A ","suffix":" story."}}`)
	}
	commit := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	writeServerFile(t, filepath.Join(repo, "kinds.go"), serverKinds+"\n// Additional source context.\n")
	serverGit(t, repo, "add", "kinds.go")
	serverGit(t, repo, "commit", "-qm", "source context before selected Saga")
	digest, err := coderef.DigestRange([]byte(serverKinds), 6, 6)
	if err != nil {
		t.Fatal(err)
	}
	ref := coderef.Reference{Commit: commit, Path: "kinds.go", Start: 6, End: 6, Digest: digest, Note: "Exact declaration provenance."}
	written, err := requirements.WriteTechnical(root, "test", "component", "reader", "r1", nil, requirements.TechnicalDefinition{Name: "Reader", Explanation: "The **native reader**.", Code: []requirements.Evidence{{Reference: ref}}}, true)
	if err != nil {
		t.Fatal(err)
	}
	addServerPlan(t, root, "reuse")
	_, err = planstore.AddTask(root, "reuse", saga.TaskManifest{ID: "read", Title: "Read prepared evidence", Story: "urn:change-saga:test:story:sit", Code: []coderef.Reference{ref}}, nil, "# Native essay\n\nKeep [the record](/records/urn:change-saga:test:feature:core) and **evidence**.\n")
	if err != nil {
		t.Fatal(err)
	}
	_, err = planstore.AddTask(root, "reuse", saga.TaskManifest{ID: "peer", Title: "Keep peer evidence", Story: "urn:change-saga:test:story:sit"}, nil, "# Peer essay\n\nPreserve the **peer drawer**.\n")
	if err != nil {
		t.Fatal(err)
	}
	pin := saga.DocumentationLink{Target: written.URN, Revision: written.ContentDigest}
	board := inspectorTestBoard(t, root, "actions", ref, &pin)
	revision := commitServerDocumentation(t, root)
	paths := []string{
		"/api/fragment?" + url.Values{"target": {saga.FragmentTarget("test", "one")}}.Encode(),
		"/api/fragment?" + url.Values{"target": {saga.FragmentTarget("test", "two")}}.Encode(),
		"/plans/reuse/tasks/read",
		"/api/task-code?plan=reuse&task=read&reference=0",
		inspectorHref(TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: pin.Target, ContentDigest: pin.Revision})),
		inspectorHref(TechnicalInspectorRequest("/api/diagram-annotation", TechnicalInspectorArgs{Target: pin.Target, ContentDigest: pin.Revision})),
		inspectorHref(TechnicalUsagesRequest(pin.Target)),
		"/api/code",
		"/api/file-diff?file=kinds.go",
		"/plans/reuse/tasks",
		"/plans/reuse/walkthrough",
		"/plans/reuse/tasks/peer",
		inspectorHref(TechnicalInspectorRequest("/api/whiteboard-element", TechnicalInspectorArgs{Board: "actions", ContentDigest: whiteboardContentDigest(*board), Element: "owner"})),
		inspectorHref(TechnicalInspectorRequest("/api/whiteboard-element", TechnicalInspectorArgs{Board: "actions", ContentDigest: whiteboardContentDigest(*board), Element: "owner", Panel: "code"})),
	}
	return staticCacheAcceptanceFixture{Root: root, Repo: repo, Cache: t.TempDir(), Revision: revision, Base: commit, Paths: paths}
}

func (f staticCacheAcceptanceFixture) selection() SnapshotSelection {
	s := technicalPreparedSelection(f.Root)
	s.SagaRevision = f.Revision
	s.Comparison = &SelectedRange{Base: f.Base, Head: f.Revision, Exact: true}
	return s
}

type staticCacheAcceptanceCounts struct {
	mu     sync.Mutex
	values map[string]int
}

func (c *staticCacheAcceptanceCounts) record(event surfaceRenderEvent) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.values == nil {
		c.values = map[string]int{}
	}
	key := event.Kind
	if event.Kind == string(SurfaceNarrative) {
		var request struct{ Args NarrativeArgs }
		if err := json.Unmarshal([]byte(event.CanonicalRequest), &request); err != nil {
			panic(err)
		}
		key += ":" + request.Args.Target
	}
	c.values[key]++
}

func (c *staticCacheAcceptanceCounts) snapshot() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := map[string]int{}
	for k, n := range c.values {
		v[k] = n
	}
	return v
}

// Actual common RenderSurface calls are observed via a request context, never
// by changing keys, forcing a renderer, replacing a template or replaying a
// test implementation of the native projection.
func (c *staticCacheAcceptanceCounts) context(ctx context.Context) context.Context {
	return context.WithValue(ctx, surfaceRenderObserverKey{}, func(event surfaceRenderEvent) { c.record(event) })
}

func staticCacheAcceptanceRead(t *testing.T, ctx context.Context, f staticCacheAcceptanceFixture, persistence ...*fragmentPersistence) (map[string][]byte, []fragmentcache.InputKey) {
	t.Helper()
	cache, err := fragmentcache.Open(f.Cache, fragmentcache.CacheOwner{SagaRoot: f.Root})
	if err != nil {
		t.Fatal(err)
	}
	var hits []fragmentcache.InputKey
	lookups := 0
	a := &app{root: f.Root, sourceDir: f.Repo, template: serverTemplate(t), rng: gitdiff.Range{Against: f.Base, Head: f.Revision}}
	if len(persistence) > 0 {
		a.fragmentPersistence = persistence[0]
	}
	a.narratives.cache = narrativeLookupFunc(func(k fragmentcache.InputKey, s fragmentcache.Surface, r fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		lookups++
		v, ok := cache.Lookup(k, s, r)
		if ok {
			hits = append(hits, k)
		}
		return v, ok
	})
	// Ordinary narrative preparation already exposes actual capture/render hooks;
	// it intentionally uses its established context behavior unchanged.
	stages := &narrativeStageCounts{}
	a.narratives = countedNarrativePreparer(a.narratives.cache, stages)
	render := a.narratives.render
	a.narratives.render = func(tmpl *template.Template, input saga.NarrativeFragmentInputs) ([]byte, string, error) {
		if observe, ok := ctx.Value(surfaceRenderObserverKey{}).(func(surfaceRenderEvent)); ok {
			request, err := NarrativeSurfaceRequest(input.Target).canonical()
			if err != nil {
				t.Fatal(err)
			}
			observe(surfaceRenderEvent{Kind: string(SurfaceNarrative), CanonicalRequest: string(request)})
		}
		return render(tmpl, input)
	}
	mux := newMux(a)
	bodies := map[string][]byte{}
	for _, path := range f.Paths {
		beforeLookups, beforeHits := lookups, len(hits)
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
		if rr.Code != 200 {
			t.Fatalf("ordinary %s: %d %s", path, rr.Code, rr.Body.String())
		}
		if strings.HasPrefix(path, "/api/") && rr.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("ordinary %s lost no-store", path)
		}
		if !strings.HasPrefix(rr.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("ordinary %s lost HTML media type", path)
		}
		if f.RequireHits && (lookups == beforeLookups || lookups-beforeLookups != len(hits)-beforeHits) {
			t.Fatalf("ordinary %s did not reuse every requested native unit before rendering: lookups=%d hits=%d", path, lookups-beforeLookups, len(hits)-beforeHits)
		}
		bodies[path] = append([]byte{}, rr.Body.Bytes()...)
	}
	t.Logf("ordinary narrative captures=%d actual Markdown=%d actual templates=%d", stages.capture.Load(), stages.markdown.Load(), stages.template.Load())
	return bodies, hits
}

func TestStaticCacheAcceptanceExportWarmsOrdinaryAndRestart(t *testing.T) {
	f := newStaticCacheAcceptanceFixture(t)
	before := serverGit(t, f.Repo, "status", "--porcelain=v1", "--untracked-files=all")
	config := serverGit(t, f.Repo, "config", "--local", "--list")
	index, err := os.ReadFile(filepath.Join(f.Repo, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	baselineCounts := &staticCacheAcceptanceCounts{}
	baselineStart := time.Now()
	baseline, _ := staticCacheAcceptanceRead(t, baselineCounts.context(t.Context()), f)
	baselineTime := time.Since(baselineStart)
	for _, family := range []string{string(SurfaceNarrative) + ":" + saga.FragmentTarget("test", "one"), string(SurfaceNarrative) + ":" + saga.FragmentTarget("test", "two"), string(surfacePlanTaskEssay), string(SurfacePinnedCode), string(SurfaceTechnicalInspector), string(SurfaceComparison)} {
		if baselineCounts.snapshot()[family] == 0 {
			t.Fatalf("ordinary native family bypasses common producer: %s; projections=%v", family, baselineCounts.snapshot())
		}
	}
	t.Logf("ordinary cold duration=%s actual projections=%v", baselineTime, baselineCounts.snapshot())
	counts := &staticCacheAcceptanceCounts{}
	ctx := counts.context(t.Context())
	output := filepath.Join(t.TempDir(), "publication")
	start := time.Now()
	report, err := ExportStatic(ctx, f.selection(), StaticExportOptions{Output: output, BasePath: "/pages/", CacheRoot: f.Cache})
	if err != nil {
		t.Fatal(err)
	}
	coldTime, coldCounts := time.Since(start), counts.snapshot()
	var publication struct {
		Complete bool
		Native   StaticManifest
	}
	manifest, err := os.ReadFile(filepath.Join(output, "manifest.json"))
	if err != nil || json.Unmarshal(manifest, &publication) != nil || !publication.Complete {
		t.Fatal("export did not publish complete output", err)
	}
	if err := publication.Native.Validate(); err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	f.RequireHits = true
	warm, hits := staticCacheAcceptanceRead(t, ctx, f)
	warmTime := time.Since(start)
	if !reflect.DeepEqual(counts.snapshot(), coldCounts) {
		t.Fatalf("ordinary matching fragments projected after actual export: before=%v after=%v", coldCounts, counts.snapshot())
	}
	if len(hits) < len(f.Paths) {
		t.Fatalf("ordinary native lookups did not hit every fragment: %d hits for %d reads", len(hits), len(f.Paths))
	}
	exportedInputs := map[fragmentcache.InputKey]bool{}
	for _, object := range publication.Native.Objects {
		exportedInputs[object.ExpectedInput] = true
		for _, unit := range object.ImplementationInputs {
			exportedInputs[unit.ExpectedInput] = true
		}
	}
	for _, input := range hits {
		if !exportedInputs[input] {
			t.Fatalf("ordinary input %s was not warmed by selected export", input)
		}
	}
	if !reflect.DeepEqual(baseline, warm) {
		t.Fatal("export poisoned native links, landmarks/anchors, controls or HTML")
	}
	for _, path := range f.Paths[:2] {
		if !bytes.Contains(warm[path], []byte("data-landmark")) || !bytes.Contains(warm[path], []byte("/records/")) || bytes.Contains(warm[path], []byte("/pages/records/")) {
			t.Fatalf("native landmark/link contract absent for %s", path)
		}
	}
	// Deleting all publication files leaves only the ordinary bucket. The
	// subprocess uses the same executable/build identity and original roots.
	if err := os.RemoveAll(output); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	childCtx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(childCtx, os.Args[0], "-test.run=^TestStaticCacheAcceptanceReadProcess$", "-test.count=1", "-test.timeout=40s", "-test.v")
	cmd.Env = append(os.Environ(), "CHANGE_SAGA_ACCEPTANCE_CHILD="+string(payload))
	child, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("new process ordinary reading: %v\n%s", err, child)
	}
	if !bytes.Contains(child, []byte("ordinary process renders=0")) {
		t.Fatalf("missing subprocess observation: %s", child)
	}
	cache, err := fragmentcache.Open(f.Cache, fragmentcache.CacheOwner{SagaRoot: f.Root})
	if err != nil {
		t.Fatal(err)
	}
	document, validation, err := saga.LoadNarrative(f.Root)
	if err != nil || !validation.Valid {
		t.Fatal("ordinary narrative", err, validation)
	}
	producer := NarrativeSurfaceProducer{Document: document, Template: serverTemplate(t)}
	spec, err := producer.DescribeSurface(t.Context(), CapturedViewContext{}, NarrativeSurfaceRequest(saga.FragmentTarget("test", "one")))
	if err != nil {
		t.Fatal(err)
	}
	cached, ok := cache.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer)
	if !ok {
		t.Fatal("original-root ordinary object missing before corruption")
	}
	writeServerFile(t, filepath.Join(cache.Root(), "objects", strings.TrimPrefix(string(cached.Descriptor.Output), "sha256:")), "corrupt bytes")
	corruptCounts := &staticCacheAcceptanceCounts{}
	corruptFixture := f
	corruptFixture.RequireHits = false
	corruptFixture.Paths = f.Paths[:1]
	recovered, corruptHits := staticCacheAcceptanceRead(t, corruptCounts.context(t.Context()), corruptFixture)
	if len(corruptHits) != 0 || corruptCounts.snapshot()[string(SurfaceNarrative)+":"+saga.FragmentTarget("test", "one")] != 1 || !bytes.Equal(recovered[f.Paths[0]], baseline[f.Paths[0]]) {
		t.Fatalf("corrupt cache did not fall back to native projection: hits=%d counts=%v", len(corruptHits), corruptCounts.snapshot())
	}
	if got := serverGit(t, f.Repo, "status", "--porcelain=v1", "--untracked-files=all"); got != before {
		t.Fatalf("repository changed: %s", got)
	}
	if got := serverGit(t, f.Repo, "config", "--local", "--list"); got != config {
		t.Fatal("repository configuration changed")
	}
	afterIndex, err := os.ReadFile(filepath.Join(f.Repo, ".git", "index"))
	if err != nil || !bytes.Equal(index, afterIndex) {
		t.Fatal("repository index changed", err)
	}
	t.Logf("selected export prepared=%d reused=%d duration=%s actual projections=%v; ordinary warm duration=%s matching hits=%d projections=0; subprocess=%s", report.Prepared, report.Reused, coldTime, coldCounts, warmTime, len(hits), child)
}

func TestStaticCacheAcceptanceReadProcess(t *testing.T) {
	payload := os.Getenv("CHANGE_SAGA_ACCEPTANCE_CHILD")
	if payload == "" {
		t.Skip("launched by export acceptance parent")
	}
	var f staticCacheAcceptanceFixture
	if err := json.Unmarshal([]byte(payload), &f); err != nil {
		t.Fatal(err)
	}
	counts := &staticCacheAcceptanceCounts{}
	_, hits := staticCacheAcceptanceRead(t, counts.context(t.Context()), f)
	if len(counts.snapshot()) != 0 || len(hits) < len(f.Paths) {
		t.Fatalf("new process matching reads: counts=%v hits=%d", counts.snapshot(), len(hits))
	}
	t.Logf("ordinary process renders=0 hits=%d renderer=%s", len(hits), narrativeRenderer().ID)
}

// The initial selected export is followed by the newer ordinary snapshot in
// the same binary. No second export may conceal an incremental read miss.
func TestStaticCacheAcceptanceUnchangedNarrativeAcrossCommits(t *testing.T) {
	f := newStaticCacheAcceptanceFixture(t)
	ctx := (&staticCacheAcceptanceCounts{}).context(t.Context())
	_, err := ExportStatic(ctx, f.selection(), StaticExportOptions{Output: filepath.Join(t.TempDir(), "selected-a"), CacheRoot: f.Cache})
	if err != nil {
		t.Fatal(err)
	}
	baseline, _ := staticCacheAcceptanceRead(t, t.Context(), f)
	writeServerFile(t, filepath.Join(serverFeatureDir(f.Root), "one.fragment", "content.md"), "# Topic\n\nA captured story. Changed explanation. [Native record](/records/urn:change-saga:test:feature:core).\n")
	f.Revision = commitServerDocumentation(t, f.Root)
	f.Paths = f.Paths[:2]
	counts := &staticCacheAcceptanceCounts{}
	bodies, hits := staticCacheAcceptanceRead(t, counts.context(t.Context()), f)
	want := map[string]int{string(SurfaceNarrative) + ":" + saga.FragmentTarget("test", "one"): 1}
	if !reflect.DeepEqual(counts.snapshot(), want) || len(hits) != 1 {
		t.Fatalf("unchanged unit failed before-render reuse: projections=%v hits=%d", counts.snapshot(), len(hits))
	}
	if bytes.Equal(bodies[f.Paths[0]], baseline[f.Paths[0]]) || !bytes.Equal(bodies[f.Paths[1]], baseline[f.Paths[1]]) {
		t.Fatal("wrong narrative changed across commits")
	}
	t.Logf("two selected Saga commits: changed projections=1 unchanged projections=0 native cache hits=%d; same renderer=%s", len(hits), narrativeRenderer().ID)
}

func TestStaticCacheAcceptanceNormalResponseAndExplicitDurabilityFailure(t *testing.T) {
	f := newStaticCacheAcceptanceFixture(t)
	baseline, _ := staticCacheAcceptanceRead(t, t.Context(), f)
	cache, err := fragmentcache.Open(f.Cache, fragmentcache.CacheOwner{SagaRoot: f.Root})
	if err != nil {
		t.Fatal(err)
	}
	// A real filesystem failure, independent of permission bits/root privileges:
	// objects is a regular file, so normal publication cannot create children.
	writeServerFile(t, filepath.Join(cache.Root(), "objects"), "blocked cache storage")
	failures := make(chan error, 32)
	owner := newFragmentPersistence(t.Context(), f.Root, func(ctx context.Context, key fragmentcache.ContextKey, descriptor fragmentcache.Descriptor, body []byte) error {
		err := cache.PublishContext(ctx, key, descriptor, body)
		failures <- err
		return err
	}, 16, nil)
	got, _ := staticCacheAcceptanceRead(t, t.Context(), f, owner)
	if !reflect.DeepEqual(baseline, got) {
		t.Fatal("failed optional publication changed ordinary response")
	}
	if err := waitNarrative(t, failures); err == nil {
		t.Fatal("fixture did not exercise actual cache persistence failure")
	}
	owner.stop()
	// A full intake has no consumer. Normal HTTP must drop optional publication
	// and finish; it may neither wait for capacity nor persist synchronously.
	full := &fragmentPersistence{ctx: t.Context(), accepting: true, queue: make(chan preparedNarrativeFragment, 1), pending: map[fragmentcache.ContextKey]int{}, namespace: fragmentcache.Namespace{Kind: fragmentcache.LocalNamespace, ID: "full-intake"}}
	full.queue <- preparedNarrativeFragment{}
	got, _ = staticCacheAcceptanceRead(t, t.Context(), f, full)
	if len(full.queue) != 1 || !reflect.DeepEqual(baseline, got) {
		t.Fatal("full optional handoff queue changed native response")
	}
	output := filepath.Join(t.TempDir(), "incomplete")
	report, err := ExportStatic(t.Context(), f.selection(), StaticExportOptions{Output: output, CacheRoot: f.Cache})
	if err == nil || report.Output != "" {
		t.Fatalf("explicit export reported complete durable output on storage failure: %+v %v", report, err)
	}
	if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
		t.Fatalf("failed export published output: %v", statErr)
	}
	if stages, globErr := filepath.Glob(filepath.Join(filepath.Dir(output), ".*.staging-*")); globErr != nil || len(stages) != 0 {
		t.Fatalf("failed export left staging: %v %v", stages, globErr)
	}
	t.Logf("ordinary bytes/status/media/no-store independent of actual failed persistence and full intake; explicit export failed without complete output: %v", err)
}
