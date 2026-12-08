package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

type narrativeStageCounts struct{ capture, markdown, template atomic.Int32 }

func countedNarrativePreparer(cache narrativeLookup, counts *narrativeStageCounts) narrativePreparer {
	return narrativePreparer{cache: cache,
		capture: func(root, id string, fragment *saga.Fragment) (saga.NarrativeFragmentInputs, saga.Validation, error) {
			counts.capture.Add(1)
			return saga.CaptureNarrativeFragment(root, id, fragment)
		},
		render: func(tmpl *template.Template, inputs saga.NarrativeFragmentInputs) ([]byte, string, error) {
			return renderNarrativeFragmentWith(inputs, func(inputs saga.NarrativeFragmentInputs) *fragmentView {
				if inputs.MediaType == "text/markdown" {
					counts.markdown.Add(1)
				}
				return makeNarrativeFragmentView(inputs)
			}, func(body *bytes.Buffer, view *fragmentView) error {
				counts.template.Add(1)
				return tmpl.ExecuteTemplate(body, "fragment", view)
			})
		},
	}
}

func waitNarrative[T any](t *testing.T, channel <-chan T) T {
	t.Helper()
	select {
	case value := <-channel:
		return value
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for narrative persistence")
		var zero T
		return zero
	}
}

func TestNarrativeFragmentDemandIncrementalRestart(t *testing.T) {
	repo := t.TempDir()
	serverGit(t, repo, "init", "-b", "main")
	serverGit(t, repo, "config", "user.name", "Test")
	serverGit(t, repo, "config", "user.email", "test@example.test")
	root := filepath.Join(repo, "change.saga")
	// The existing Saga manifest requires a source URI; local caching does not
	// use it as a namespace and needs no Git remote or portable cache config.
	writeServerFile(t, filepath.Join(root, "saga.json"), `{"version":5,"id":"reuse","title":"Reuse","source":{"repository":"https://example.test/reuse.git"}}`)
	writeServerFeature(t, root)
	for _, id := range []string{"one", "two"} {
		dir := filepath.Join(serverFeatureDir(root), id+".fragment")
		writeServerFile(t, filepath.Join(dir, "fragment.json"), fmt.Sprintf(`{"version":2,"id":%q,"title":%q,"media_type":"text/markdown","entrypoint":"content.md"}`, id, id))
		writeServerFile(t, filepath.Join(dir, "content.md"), "# "+id+"\n\nOriginal explanation.\n")
	}
	writeServerFile(t, filepath.Join(repo, "source.go"), "package fixture\n")
	commit := func(message string) { serverGit(t, repo, "add", "."); serverGit(t, repo, "commit", "-m", message) }
	commit("two explanations")
	cacheRoot := t.TempDir()
	counts := &narrativeStageCounts{}
	completed := make(chan error, 32)
	newApplication := func() *app {
		cache, err := fragmentcache.Open(cacheRoot, fragmentcache.CacheOwner{SagaRoot: root})
		if err != nil {
			t.Fatal(err)
		}
		application := &app{root: root, sourceDir: repo, template: serverTemplate(t), narratives: countedNarrativePreparer(cache, counts)}
		application.comparisonLoader = func(context.Context) (*reviewSnapshot, error) {
			t.Error("prose started comparison")
			return nil, errors.New("unexpected comparison")
		}
		application.fragmentPersistence = newFragmentPersistence(context.Background(), root, func(ctx context.Context, key fragmentcache.ContextKey, descriptor fragmentcache.Descriptor, body []byte) error {
			err := cache.PublishContext(ctx, key, descriptor, body)
			if err != nil {
				completed <- err
			}
			return err
		}, 8, func(ctx context.Context, roots []fragmentcache.ContextKey, retain int) error {
			err := cache.PruneContext(ctx, roots, retain)
			completed <- err
			return err
		})
		t.Cleanup(application.fragmentPersistence.stop)
		return application
	}
	application := newApplication()
	request := func(id string) []byte {
		recorder := httptest.NewRecorder()
		application.fragmentContent(recorder, fragmentRequest(saga.FragmentTarget("reuse", id)))
		if recorder.Code != 200 || recorder.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("response %d: %s", recorder.Code, recorder.Body.String())
		}
		if err := waitNarrative(t, completed); err != nil {
			t.Fatal(err)
		}
		return recorder.Body.Bytes()
	}
	assertCounts := func(capture, renders int32) {
		t.Helper()
		if counts.capture.Load() != capture || counts.markdown.Load() != renders || counts.template.Load() != renders {
			t.Fatalf("actual stage counts capture/Markdown/template = %d/%d/%d, want %d/%d/%d", counts.capture.Load(), counts.markdown.Load(), counts.template.Load(), capture, renders, renders)
		}
	}
	first := request("one")
	assertCounts(2, 1)
	second := request("two")
	assertCounts(4, 2)
	if !bytes.Equal(first, request("one")) || !bytes.Equal(second, request("two")) {
		t.Fatal("repeat bytes changed")
	}
	assertCounts(8, 2)
	application.fragmentPersistence.stop()
	application = newApplication()
	if !bytes.Equal(first, request("one")) || !bytes.Equal(second, request("two")) {
		t.Fatal("restart bytes changed")
	}
	assertCounts(12, 2)
	writeServerFile(t, filepath.Join(serverFeatureDir(root), "one.fragment", "content.md"), "# one\n\nChanged explanation.\n")
	commit("change only one explanation")
	if bytes.Equal(first, request("one")) || !bytes.Equal(second, request("two")) {
		t.Fatal("incremental change affected wrong bytes")
	}
	assertCounts(16, 3)
	writeServerFile(t, filepath.Join(repo, "source.go"), "package fixture\n// unrelated source edit\n")
	commit("unrelated source change")
	request("one")
	request("two")
	assertCounts(20, 3)
	t.Log("actual captures/Markdown/templates: cold 4/2/2, repeats 8/2/2, restart 12/2/2, one body commit 16/3/3, source commit 20/3/3")
}

type narrativeLookupFunc func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool)

func (f narrativeLookupFunc) Lookup(k fragmentcache.InputKey, s fragmentcache.Surface, r fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
	return f(k, s, r)
}

func TestNarrativeFragmentPreparationBypassAndOwnedCapture(t *testing.T) {
	document, surface, dir := producerFixture(t, false, "text/markdown", "# Topic {#topic}\n\nA captured story.\n")
	counts := &narrativeStageCounts{}
	p := countedNarrativePreparer(narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		writeServerFile(t, filepath.Join(dir, "content.txt"), "# Topic {#topic}\n\nA captured story. Changed after lookup.\n")
		return fragmentcache.Fragment{}, false
	}), counts)
	result, eligible, err := p.prepareNarrativeFragment(document, surface.Target, serverTemplate(t), nil)
	if err != nil || !eligible || !bytes.Contains(result.Body, []byte("A captured story.")) || bytes.Contains(result.Body, []byte("Changed after lookup")) || result.Entry != nil {
		t.Fatalf("did not render same captured value: %t %v %s", eligible, err, result.Body)
	}
	for _, mode := range []string{"error", "unstable", "unsupported"} {
		t.Run(mode, func(t *testing.T) {
			p.cache = narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
				t.Fatal("capture bypass performed lookup")
				return fragmentcache.Fragment{}, false
			})
			calls := 0
			p.capture = func(root, id string, fragment *saga.Fragment) (saga.NarrativeFragmentInputs, saga.Validation, error) {
				calls++
				if mode == "error" || mode == "unsupported" {
					return saga.NarrativeFragmentInputs{}, saga.Validation{}, saga.ErrNarrativeCaptureUnsupported
				}
				inputs, validation, err := saga.CaptureNarrativeFragment(root, id, fragment)
				inputs.Body = []byte(fmt.Sprint(calls))
				return inputs, validation, err
			}
			ready, eligible, err := p.prepareNarrativeFragment(document, surface.Target, serverTemplate(t), nil)
			if err != nil || eligible || ready.Body != nil {
				t.Fatalf("bypass returned ready bytes: %#v %t %v", ready, eligible, err)
			}
		})
	}
}

func TestNarrativeFragmentDamagedObjectsAndCleanError(t *testing.T) {
	document, surface, _ := producerFixture(t, true, "text/markdown", "# Topic {#topic}\n\nA captured story.\n")
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: document.Root})
	if err != nil {
		t.Fatal(err)
	}
	counts := &narrativeStageCounts{}
	p := countedNarrativePreparer(cache, counts)
	owner := newFragmentPersistence(context.Background(), document.Root, cache.PublishContext, 2, nil)
	defer owner.stop()
	key := owner.contextFor(document)
	first, _, err := p.prepareNarrativeFragment(document, surface.Target, serverTemplate(t), key)
	if err != nil {
		t.Fatal(err)
	}
	if err := cache.Publish(*key, first.Descriptor, first.Body); err != nil {
		t.Fatal(err)
	}
	object := filepath.Join(cache.Root(), "objects", strings.TrimPrefix(string(first.Descriptor.Output), "sha256:"))
	for _, mode := range []string{"corrupt", "missing", "unavailable"} {
		switch mode {
		case "corrupt":
			if err := os.WriteFile(object, []byte("damaged"), 0600); err != nil {
				t.Fatal(err)
			}
		case "missing":
			if err := os.Remove(object); err != nil {
				t.Fatal(err)
			}
		case "unavailable":
			if err := os.RemoveAll(cache.Root()); err != nil {
				t.Fatal(err)
			}
		}
		ready, eligible, err := p.prepareNarrativeFragment(document, surface.Target, serverTemplate(t), key)
		if err != nil || !eligible || !bytes.Equal(first.Body, ready.Body) {
			t.Fatalf("%s cache failed request: %t %v", mode, eligible, err)
		}
	}
	if counts.template.Load() != 4 {
		t.Fatalf("fallback templates = %d", counts.template.Load())
	}
	bad := template.Must(template.New("bad").Funcs(template.FuncMap{"fail": func() (string, error) { return "", errors.New("producer failure") }}).Parse(`{{define "fragment"}}partial{{fail}}{{end}}`))
	application := &app{root: document.Root, sourceDir: document.Root, template: bad, narratives: p, fragmentPersistence: owner}
	recorder := httptest.NewRecorder()
	application.fragmentContent(recorder, fragmentRequest(surface.Target))
	if recorder.Code != 500 || bytes.Contains(recorder.Body.Bytes(), []byte("partial")) || len(owner.queue) != 0 {
		t.Fatalf("producer failure leaked success: %d %s", recorder.Code, recorder.Body.String())
	}
}

func TestNarrativeFragmentCaptureBypassKeepsLiveResponse(t *testing.T) {
	document, surface, _ := producerFixture(t, true, "text/plain", "A captured story.\n")
	application := &app{root: document.Root, sourceDir: document.Root, template: serverTemplate(t), narratives: narrativePreparer{
		cache: narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
			t.Fatal("failed capture looked up cache")
			return fragmentcache.Fragment{}, false
		}),
		capture: func(string, string, *saga.Fragment) (saga.NarrativeFragmentInputs, saga.Validation, error) {
			return saga.NarrativeFragmentInputs{}, saga.Validation{}, errors.New("unstable capture")
		},
		render: func(*template.Template, saga.NarrativeFragmentInputs) ([]byte, string, error) {
			t.Fatal("failed capture used captured producer")
			return nil, "", nil
		},
	}}
	recorder := httptest.NewRecorder()
	application.fragmentContent(recorder, fragmentRequest(surface.Target))
	if recorder.Code != 200 || !strings.Contains(recorder.Body.String(), "A captured story.") || recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("live fallback failed: %d %s", recorder.Code, recorder.Body.String())
	}
	missing := httptest.NewRecorder()
	application.fragmentContent(missing, fragmentRequest("urn:change-saga:producer:fragment:missing"))
	if missing.Code != 404 {
		t.Fatalf("missing fragment status = %d", missing.Code)
	}
}

func TestNarrativeFragmentListenOptionalCacheFailure(t *testing.T) {
	root := validServerSaga(t)
	cacheRoot := t.TempDir()
	t.Setenv(fragmentcache.DirEnv, cacheRoot)
	// Review generations can still open; only the optional fragments child fails.
	writeServerFile(t, filepath.Join(cacheRoot, "fragments"), "not a directory")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- ListenManaged(ctx, root, root, "127.0.0.1:0", false, io.Discard, ManagedOptions{OnReady: func(address string) error { ready <- address; return nil }})
	}()
	address := waitNarrative(t, ready)
	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Get(address + "/api/fragment?target=" + url.QueryEscape("urn:change-saga:test:fragment:overview"))
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != 200 || !bytes.Contains(body, []byte("Story")) {
		t.Fatalf("optional cache failure blocked native reader: %d %s %v", response.StatusCode, body, err)
	}
	cancel()
	if err := waitNarrative(t, done); err != nil {
		t.Fatal(err)
	}
}
