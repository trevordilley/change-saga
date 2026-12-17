package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/pprof"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/livingapp"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/snapshotcache"
)

func TestCompiledRenderingMatchesAuthored(t *testing.T) {
	t.Setenv(snapshotcache.DirEnv, t.TempDir())
	root := validServerSaga(t)
	handler := func() http.Handler { return newMux(&app{root: root, sourceDir: root, template: serverTemplate(t)}) }
	get := func(h http.Handler, path string) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatalf("%s: HTTP %d %s", path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	paths := []string{"/", "/features", "/features/" + serverFeature, "/requirements", "/personas", "/api/fragment?target=urn:change-saga:test:fragment:overview"}
	want := map[string]string{}
	authored := handler()
	for _, p := range paths {
		want[p] = get(authored, p)
	}
	s, err := livingapp.Open(context.Background(), livingapp.OpenOptions{SagaRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	before := saga.FullLoadCount()
	compiled := handler()
	for _, p := range paths {
		got := get(compiled, p)
		if got != want[p] {
			t.Fatalf("rendered %s differs after opening compiled data", p)
		}
	}
	if saga.FullLoadCount() != before {
		t.Fatal("warm compiled renderer reloaded the authored Saga")
	}
}

func BenchmarkFeaturePageCompiled(b *testing.B) {
	if _, err := os.Stat(filepath.Join(dogfoodSaga, "saga.json")); err != nil {
		b.Skip("repository Saga absent")
	}
	s, err := livingapp.Open(context.Background(), livingapp.OpenOptions{SagaRoot: dogfoodSaga})
	if err != nil {
		b.Fatal(err)
	}
	s.Close()
	// Compile the source-related navigation image before measuring a fresh app.
	// Its initial cost is reported separately from warm first-page rendering.
	started := time.Now()
	measureGet(b, measureHandler(b), benchmarkFeaturePath)
	b.Logf("initial related-navigation compilation/page: %s", time.Since(started))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		b.StopTimer()
		handler := measureHandler(b)
		b.StartTimer()
		if _, code, _ := measureGet(b, handler, benchmarkFeaturePath); code != http.StatusOK {
			b.Fatalf("HTTP %d", code)
		}
	}
}

type preparedCoverageProbe struct{ planned, warmed, resolved int }

func (p *preparedCoverageProbe) PrepareReferences(refs []coderef.Reference, _ ...string) {
	p.planned += len(refs)
}
func (p *preparedCoverageProbe) WarmReferences(context.Context) { p.warmed++ }
func (p *preparedCoverageProbe) Resolve(_ context.Context, ref coderef.Reference, view string) coderesolve.Resolution {
	p.resolved++
	loc := ref.Location()
	loc.Commit = view
	return coderesolve.Resolution{State: coderesolve.Current, Location: loc}
}
func TestSettledResolverPreservesPreparedCoverage(t *testing.T) {
	probe := &preparedCoverageProbe{}
	resolver := &settledResolver{resolver: probe}
	report := coverage.EvaluateTargets(context.Background(), func(visit func(string, []saga.CodeFile)) {
		visit("owner", []saga.CodeFile{{References: []coderef.Reference{{Commit: "pin", Path: "source.go", Start: 1, End: 1}}}})
	}, saga.Validation{Valid: true}, gitdiff.ChangeSet{BaseOID: "view", HeadOID: "view"}, resolver)
	if probe.planned != 1 || probe.warmed != 1 || probe.resolved != 1 || len(report.StaleReferences) != 0 {
		t.Fatalf("bounded planning lost through currency wrapper: %+v report=%+v", probe, report)
	}
}

func TestCompiledRelatedNavigationReusesAcrossApplications(t *testing.T) {
	t.Setenv(snapshotcache.DirEnv, t.TempDir())
	fixture := newServerReviewFixture(t)
	documentTheFixture(t, fixture)
	ctx := context.Background()
	baseline := (&app{root: fixture.root, sourceDir: fixture.repo}).relatedReviews(ctx)
	target := "urn:change-saga:app:story:place-an-order"
	want := baseline.For(target)
	if len(want) == 0 {
		t.Fatal("fixture must reach a related review")
	}
	s, err := livingapp.Open(ctx, livingapp.OpenOptions{SagaRoot: fixture.root})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	first, err := (&app{root: fixture.root, sourceDir: fixture.repo}).compiledRelatedReviews(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.For(target), want) {
		t.Fatal("compiled navigation differs")
	}
	before := saga.FullLoadCount()
	second, err := (&app{root: fixture.root, sourceDir: fixture.repo}).compiledRelatedReviews(ctx)
	if err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	if !reflect.DeepEqual(second.For(target), want) || saga.FullLoadCount() != before {
		t.Fatal("new application rebuilt source/semantic projection")
	}
	oldID, _ := second.image.Identity()
	serverGit(t, fixture.repo, "tag", "new-ref")
	changed, err := (&app{root: fixture.root, sourceDir: fixture.repo}).compiledRelatedReviews(ctx)
	if err != nil {
		t.Fatal(err)
	}
	newID, _ := changed.image.Identity()
	if oldID == newID {
		t.Fatal("review range ref context was omitted from identity")
	}
}

func BenchmarkWarmCompiledRoot(b *testing.B) {
	s, err := livingapp.Open(context.Background(), livingapp.OpenOptions{SagaRoot: dogfoodSaga})
	if err != nil {
		b.Fatal(err)
	}
	s.Close()
	handler := measureHandler(b)
	measureGet(b, handler, "/")
	b.ReportAllocs()
	b.ResetTimer()
	pprof.Do(context.Background(), pprof.Labels("phase", "warm-ui"), func(context.Context) {
		for b.Loop() {
			if _, code, _ := measureGet(b, handler, "/"); code != 200 {
				b.Fatal(code)
			}
		}
	})
}

func TestCompiledAppGraphReusedUntilAuthoredEdit(t *testing.T) {
	t.Setenv(snapshotcache.DirEnv, t.TempDir())
	root := validServerSaga(t)
	session, err := livingapp.Open(context.Background(), livingapp.OpenOptions{SagaRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	session.Close()
	a := &app{root: root, sourceDir: root, template: serverTemplate(t)}
	handler := newMux(a)
	get := func() {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		if w.Code != 200 {
			t.Fatalf("HTTP %d: %s", w.Code, w.Body)
		}
	}
	get()
	first := a.files.current.graph
	if first == nil || first.readView == nil {
		t.Fatal("compiled graph was not retained")
	}
	runtime.GC()
	get()
	if a.files.current.graph != first {
		t.Fatal("unchanged request rebuilt graph")
	}
	path := filepath.Join(serverFeatureDir(root), "overview.fragment", "content.md")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# Other\n"), 0600); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(path, info.ModTime(), info.ModTime())
	get()
	if a.files.current.graph == first {
		t.Fatal("authored edit retained previous graph")
	}
}
