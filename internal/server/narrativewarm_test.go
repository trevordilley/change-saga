package server

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

func narrativeWarmFixture(t *testing.T) (*app, *narrativeStageCounts, *fragmentcache.Store, <-chan error) {
	t.Helper()
	repo := t.TempDir()
	serverGit(t, repo, "init", "-b", "main")
	serverGit(t, repo, "config", "user.name", "Test")
	serverGit(t, repo, "config", "user.email", "test@example.test")
	root := filepath.Join(repo, "change.saga")
	writeServerFile(t, filepath.Join(root, "saga.json"), `{"version":5,"id":"warm","title":"Warm","source":{"repository":"https://example.test/warm.git"}}`)
	writeServerFeature(t, root)
	for _, id := range []string{"one", "two"} {
		dir := filepath.Join(serverFeatureDir(root), id+".fragment")
		writeServerFile(t, filepath.Join(dir, "fragment.json"), fmt.Sprintf(`{"version":2,"id":%q,"title":%q,"media_type":"text/markdown","entrypoint":"content.md"}`, id, id))
		writeServerFile(t, filepath.Join(dir, "content.md"), "# "+id+"\n\nOriginal explanation.\n")
	}
	writeServerFile(t, filepath.Join(repo, "source.go"), "package fixture\n")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-m", "two explanations")
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	counts := &narrativeStageCounts{}
	application := &app{root: root, sourceDir: repo, template: serverTemplate(t), narratives: countedNarrativePreparer(cache, counts)}
	completed := make(chan error, 32)
	application.fragmentPersistence = newFragmentPersistence(context.Background(), root, func(ctx context.Context, key fragmentcache.ContextKey, descriptor fragmentcache.Descriptor, body []byte) error {
		err := cache.PublishContext(ctx, key, descriptor, body)
		completed <- err
		return err
	}, 8, nil)
	t.Cleanup(application.fragmentPersistence.stop)
	return application, counts, cache, completed
}

func assertNarrativeWarmCounts(t *testing.T, counts *narrativeStageCounts, capture, renders int32) {
	t.Helper()
	if got := [3]int32{counts.capture.Load(), counts.markdown.Load(), counts.template.Load()}; got != [3]int32{capture, renders, renders} {
		t.Fatalf("actual capture/Markdown/template = %v, want %v", got, [3]int32{capture, renders, renders})
	}
}

func narrativeWarmStoredBytes(t *testing.T, root string) int64 {
	t.Helper()
	var total int64
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return total
}

func TestNarrativeWarmIncrementalOrdinaryReads(t *testing.T) {
	a, counts, cache, completed := narrativeWarmFixture(t)
	finish := func() {
		for range 2 {
			if err := waitNarrative(t, completed); err != nil {
				t.Fatal(err)
			}
		}
	}
	warm := func() { a.warmCaches(context.Background(), newMux(a)); finish() }
	read := func() [2][]byte {
		var bodies [2][]byte
		for i, id := range []string{"one", "two"} {
			response := httptest.NewRecorder()
			a.fragmentContent(response, fragmentRequest(saga.FragmentTarget("warm", id)))
			if response.Code != http.StatusOK {
				t.Fatalf("read %s: %d %s", id, response.Code, response.Body.String())
			}
			bodies[i] = response.Body.Bytes()
		}
		finish()
		return bodies
	}
	warm()
	assertNarrativeWarmCounts(t, counts, 4, 2)
	coldBytes := narrativeWarmStoredBytes(t, cache.Root())
	first := read()
	assertNarrativeWarmCounts(t, counts, 8, 2)
	warm()
	assertNarrativeWarmCounts(t, counts, 12, 2)
	writeServerFile(t, filepath.Join(serverFeatureDir(a.root), "one.fragment", "content.md"), "# one\n\nChanged explanation with a different length.\n")
	warm()
	assertNarrativeWarmCounts(t, counts, 16, 3)
	changed := read()
	if bytes.Equal(first[0], changed[0]) || !bytes.Equal(first[1], changed[1]) {
		t.Fatal("one body edit did not change only its own fragment")
	}
	assertNarrativeWarmCounts(t, counts, 20, 3)
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-m", "one body edit")
	writeServerFile(t, filepath.Join(a.sourceDir, "source.go"), "package fixture\n// unrelated source edit\n")
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-m", "unrelated source commit")
	warm()
	assertNarrativeWarmCounts(t, counts, 24, 3)
	if !reflect.DeepEqual(changed, read()) {
		t.Fatal("source commit changed prose bytes")
	}
	assertNarrativeWarmCounts(t, counts, 28, 3)
	t.Logf("actual capture/Markdown/template: cold warm pass 4/2/2; ordinary reads 8/2/2; unchanged pass 12/2/2; one edit pass 16/3/3; reads 20/3/3; source commit pass 24/3/3; reads 28/3/3; stored file bytes cold=%d final=%d", coldBytes, narrativeWarmStoredBytes(t, cache.Root()))
}

func TestNarrativeWarmEligibilityAndDataOrder(t *testing.T) {
	document, _, _ := producerFixture(t, true, "text/plain", "A captured story.\n")
	a := &app{root: document.Root, sourceDir: document.Root, template: serverTemplate(t)}
	files := a.sagaFiles(context.Background())
	document = files.narrative()
	ordinary := findFragmentByTarget(document, saga.FragmentTarget("producer", "explanation"))
	// Catalog-only unsupported entries must never enter capture. The producer
	// separately rechecks freshly loaded metadata for the selected ordinary one.
	for _, kind := range []string{"slide", "diagram", "item", "svg"} {
		fragment := *ordinary
		fragment.Target += "-" + kind
		switch kind {
		case "slide":
			fragment.SlideMeta = &saga.SlideManifest{}
		case "diagram":
			fragment.Diagram = &saga.DiagramSource{}
		case "item":
			fragment.Landmarks = []saga.Landmark{{ItemMeta: &saga.ItemManifest{}}}
		case "svg":
			fragment.MediaType = "image/svg+xml"
		}
		document.Section.Fragments = append(document.Section.Fragments, &fragment)
	}
	counts := &narrativeStageCounts{}
	a.narratives = countedNarrativePreparer(nil, counts)
	completed := make(chan error, 1)
	a.fragmentPersistence = newFragmentPersistence(context.Background(), a.root, func(context.Context, fragmentcache.ContextKey, fragmentcache.Descriptor, []byte) error {
		completed <- nil
		return nil
	}, 8, nil)
	defer a.fragmentPersistence.stop()
	var paths []string
	a.warmCaches(context.Background(), http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.RequestURI())
		if counts.capture.Load() != 0 {
			t.Fatal("prose warming preceded useful data warming")
		}
	}))
	waitNarrative(t, completed)
	if !reflect.DeepEqual(paths, []string{"/requirements", "/reviews?details=all", "/terms"}) {
		t.Fatalf("data warm paths = %v", paths)
	}
	if counts.capture.Load() != 2 || counts.markdown.Load() != 0 || counts.template.Load() != 1 {
		t.Fatalf("plain prose eligibility counts = %d/%d/%d", counts.capture.Load(), counts.markdown.Load(), counts.template.Load())
	}
}

func TestNarrativeWarmChecksOnceWithoutExtendingDemandActivity(t *testing.T) {
	a, counts, _, completed := narrativeWarmFixture(t)
	// Seed a stale catalog, then pass an old request context. The warmer must
	// explicitly refresh once while leaving foreground activity unchanged.
	oldArrival := time.Now().Add(-time.Hour)
	a.checkedSince(context.Background(), oldArrival, false, false)
	a.fresh.mutex.Lock()
	a.fresh.asked = oldArrival
	checks := a.fresh.checks
	a.fresh.mutex.Unlock()
	writeServerFile(t, filepath.Join(serverFeatureDir(a.root), "one.fragment", "content.md"), "# one\n\nChanged before this pass started.\n")
	a.warmNarrativeFragments(context.WithValue(context.Background(), arrivalKey{}, oldArrival))
	for range 2 {
		if err := waitNarrative(t, completed); err != nil {
			t.Fatal(err)
		}
	}
	assertNarrativeWarmCounts(t, counts, 4, 2)
	a.fresh.mutex.Lock()
	defer a.fresh.mutex.Unlock()
	if a.fresh.checks != checks+1 || !a.fresh.asked.Equal(oldArrival) {
		t.Fatalf("speculative freshness: checks delta=%d, asked=%s (want one check, unchanged %s)", a.fresh.checks-checks, a.fresh.asked, oldArrival)
	}
}

func TestNarrativeWarmAbandonsSupersededCatalog(t *testing.T) {
	for _, editAt := range []string{"before-capture", "after-lookup"} {
		t.Run(editAt, func(t *testing.T) { narrativeWarmSupersession(t, editAt) })
	}
}

func narrativeWarmSupersession(t *testing.T, editAt string) {
	a, counts, _, completed := narrativeWarmFixture(t)
	var captured saga.NarrativeFragmentInputs
	edit := func() {
		writeServerFile(t, filepath.Join(serverFeatureDir(a.root), "one.fragment", "content.md"), "# one\n\nSuperseding explanation changed during enumeration.\n")
		// Advance the same observer the independent native watcher uses. The
		// pass must stop after this observation, without doing its own walk.
		a.checkedSince(context.Background(), time.Now(), false, false)
	}
	a.narratives.cache = narrativeLookupFunc(func(key fragmentcache.InputKey, surface fragmentcache.Surface, renderer fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		want, err := narrativeInputKey(captured, surface, renderer)
		if err != nil || key != want {
			t.Error("lookup key was not paired with captured inputs")
		}
		if editAt == "after-lookup" {
			// Both captures have finished. This edit must not change the owned
			// DTO rendered with that key, or publish under the old catalog.
			edit()
		}
		return fragmentcache.Fragment{}, false
	})
	capture := a.narratives.capture
	a.narratives.capture = func(root, id string, fragment *saga.Fragment) (saga.NarrativeFragmentInputs, saga.Validation, error) {
		if editAt == "before-capture" && counts.capture.Load() == 0 {
			// A newly captured value has a coherent new key, but still must not
			// be stamped with the catalog's superseded local observation.
			edit()
		}
		inputs, validation, err := capture(root, id, fragment)
		captured = inputs
		return inputs, validation, err
	}
	render := a.narratives.render
	a.narratives.render = func(tmpl *template.Template, inputs saga.NarrativeFragmentInputs) ([]byte, string, error) {
		want := "Original explanation"
		if editAt == "before-capture" {
			want = "Superseding explanation"
		}
		if !bytes.Contains(inputs.Body, []byte(want)) {
			t.Error("producer did not receive the owned DTO paired with its key")
		}
		return render(tmpl, inputs)
	}
	a.warmNarrativeFragments(context.Background())
	assertNarrativeWarmCounts(t, counts, 2, 1)
	a.fragmentPersistence.stop()
	select {
	case <-completed:
		t.Fatal("superseded catalog published an entry")
	default:
	}
}

func TestNarrativeWarmFullQueueDoesNotDelayDemand(t *testing.T) {
	a, counts, _, _ := narrativeWarmFixture(t)
	a.fragmentPersistence.stop()
	blocked := make(chan struct{})
	owner := newFragmentPersistence(context.Background(), a.root, func(ctx context.Context, _ fragmentcache.ContextKey, _ fragmentcache.Descriptor, _ []byte) error {
		close(blocked)
		<-ctx.Done()
		return ctx.Err()
	}, 1, nil)
	defer owner.stop()
	a.fragmentPersistence = owner
	document := a.sagaFiles(context.Background()).narrative()
	ready, eligible, err := (narrativePreparer{}).prepareNarrativeFragment(document, saga.FragmentTarget("warm", "one"), a.template, owner.contextFor(document))
	if err != nil || !eligible || !owner.trySubmit(ready) {
		t.Fatalf("prime writer: %t %v", eligible, err)
	}
	waitNarrative(t, blocked)
	if !owner.trySubmit(ready) {
		t.Fatal("could not fill blocked writer's queue")
	}
	warmed := make(chan struct{})
	go func() { a.warmNarrativeFragments(context.Background()); close(warmed) }()
	demand := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		response := httptest.NewRecorder()
		a.fragmentContent(response, fragmentRequest(saga.FragmentTarget("warm", "one")))
		demand <- response
	}()
	response := waitNarrative(t, demand)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte("Original explanation")) {
		t.Fatalf("demand failed with saturated speculative writes: %d %s", response.Code, response.Body.String())
	}
	waitNarrative(t, warmed)
	assertNarrativeWarmCounts(t, counts, 4, 2)
	if len(owner.queue) != 1 {
		t.Fatal("saturated warm pass changed bounded queue")
	}
}

func TestNarrativeWarmCanceledWatcherJoinsBeforeLaterCapture(t *testing.T) {
	a, counts, _, completed := narrativeWarmFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started, release := make(chan struct{}), make(chan struct{})
	capture := a.narratives.capture
	a.narratives.capture = func(root, id string, fragment *saga.Fragment) (saga.NarrativeFragmentInputs, saga.Validation, error) {
		inputs, validation, err := capture(root, id, fragment)
		close(started)
		<-release
		return inputs, validation, err
	}
	var lookups atomic.Int32
	a.narratives.cache = narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		lookups.Add(1)
		return fragmentcache.Fragment{}, false
	})
	stop := a.startWatching(ctx)
	waitNarrative(t, started)
	cancel()
	joined := make(chan struct{})
	go func() { stop(); close(joined) }()
	select {
	case <-joined:
		t.Fatal("watcher returned before its active capture")
	default:
	}
	close(release)
	waitNarrative(t, joined)
	assertNarrativeWarmCounts(t, counts, 1, 0)
	if lookups.Load() != 0 {
		t.Fatal("canceled warm pass read the cache")
	}
	a.warmCaches(ctx, newMux(a))
	assertNarrativeWarmCounts(t, counts, 1, 0)
	select {
	case <-completed:
		t.Fatal("canceled warm pass submitted persistence")
	default:
	}
}

func TestNarrativeWarmUnavailablePersistenceSkipsPreparation(t *testing.T) {
	a, counts, _, _ := narrativeWarmFixture(t)
	owner := a.fragmentPersistence
	a.fragmentPersistence = nil
	a.warmNarrativeFragments(context.Background())
	a.fragmentPersistence = owner
	owner.stop()
	a.warmNarrativeFragments(context.Background())
	assertNarrativeWarmCounts(t, counts, 0, 0)
}
