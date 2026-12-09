package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

func preparedResponseHeader(result PrepareResult, name fragmentcache.HeaderName) string {
	for _, header := range result.Headers {
		if header.Name == name {
			return header.Value
		}
	}
	return ""
}
func TestPreparedPlanNativeResponseMetadataPersistsWithoutHeaderlessAlias(t *testing.T) {
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	addServerTask(t, fixture.root, "first", "only", "urn:change-saga:"+serverSagaID(t, fixture.root)+":story:missing")
	writeServerFile(t, filepath.Join(saga.PlanDir(fixture.root, "first"), saga.PlanTasksDir, "only"+saga.TaskSuffix, saga.TaskEssayName), "Native **Task essay**.")
	document := mustSelectedDocument(t, fixture.root)
	dataset := mustPlanDataset(t, PlanPageSources{Document: document, Stories: loadPlanStories(fixture.root, document), SagaName: filepath.Base(fixture.root)})
	reader := &app{root: fixture.root, sourceDir: fixture.repo, template: serverTemplate(t)}
	handler := newMux(reader)
	args := PlanPageArgs{Plan: "first", Section: "tasks", Task: "only"}
	path := PlanPageRequest(args).LogicalPath
	baseline := httptest.NewRecorder()
	handler.ServeHTTP(baseline, httptest.NewRequest("GET", path, nil))
	version := shellVersionAttr.FindStringSubmatch(baseline.Body.String())
	if baseline.Code != 200 || len(version) != 2 || version[1] == "" {
		t.Fatal("native Plan fixture did not provide a successful shell")
	}
	owner, cacheDir := fragmentcache.CacheOwner{SagaRoot: fixture.root}, t.TempDir()
	store, err := fragmentcache.Open(cacheDir, owner)
	if err != nil {
		t.Fatal(err)
	}
	contextKey, _ := surfaceContext("native-plan-metadata").Key()
	renders := 0
	for _, rep := range []Representation{RepresentationFull, RepresentationHXKeptShell, RepresentationHXReplacementShell, RepresentationCore} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		if rep == RepresentationHXKeptShell || rep == RepresentationHXReplacementShell {
			request.Header.Set("HX-Request", "true")
			request.Header.Set("HX-Target", "page")
			selected := version[1]
			if rep == RepresentationHXReplacementShell {
				selected = "old-shell"
			}
			request.Header.Set("X-Saga-Shell", selected)
		}
		// Core has no invented HTTP selector: it uses this same native route's
		// unconditional response policy, projecting only page-content afterward.
		nativeResponse := httptest.NewRecorder()
		handler.ServeHTTP(nativeResponse, request)
		shellData, err := reader.shell(request)
		if err != nil {
			t.Fatal(err)
		}
		shell, err := CapturePageShell(shellData, reader.sagaTheme())
		if err != nil {
			t.Fatal(err)
		}
		native := dataset.PageProducer(shell)
		headerless := PageShellProducer{Capture: func(ctx context.Context, view CapturedViewContext, page SurfaceRequest, capability PageCapability) (PageShellCapture, error) {
			capture, err := native.Capture(ctx, view, page, capability)
			capture.Shell.Response = nil
			return capture, err
		}}
		p := SurfacePreparer{Producer: planCountingProducer{PageShellProducer: headerless, renders: &renders}, Store: store}
		selection := PageShellRequest(PlanPageRequest(args), rep, PageStaticReadOnly)
		oldSpec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, selection)
		if err != nil {
			t.Fatal(err)
		}
		old, err := p.PrepareSurface(context.Background(), oldSpec)
		if err != nil {
			t.Fatal(err)
		}
		if preparedResponseHeader(old, fragmentcache.HeaderCacheControl) != "" {
			t.Fatal("legacy fixture is not headerless")
		}
		if _, err := p.EnsurePersist(context.Background(), contextKey, old); err != nil {
			t.Fatal(err)
		}
		p.Producer = planCountingProducer{PageShellProducer: native, renders: &renders}
		correctedSpec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, selection)
		if err != nil {
			t.Fatal(err)
		}
		if correctedSpec.InputFingerprint == oldSpec.InputFingerprint {
			t.Fatal("corrected response metadata aliased headerless descriptor")
		}
		before := renders
		corrected, err := p.PrepareSurface(context.Background(), correctedSpec)
		if err != nil || renders != before+1 {
			t.Fatalf("old headerless descriptor was reused: %v", err)
		}
		if _, err := p.EnsurePersist(context.Background(), contextKey, corrected); err != nil {
			t.Fatal(err)
		}
		p.Store, err = fragmentcache.Open(cacheDir, owner)
		if err != nil {
			t.Fatal(err)
		}
		hit, err := p.PrepareSurface(context.Background(), correctedSpec)
		if err != nil || renders != before+1 {
			t.Fatalf("reopened metadata hit rerendered: %v", err)
		}
		for _, result := range []PrepareResult{corrected, hit} {
			if result.Status != nativeResponse.Code || result.MediaType != nativeResponse.Header().Get("Content-Type") {
				t.Fatalf("%s native status/content-type mismatch", rep)
			}
			for _, name := range []fragmentcache.HeaderName{fragmentcache.HeaderCacheControl, fragmentcache.HeaderVary} {
				if preparedResponseHeader(result, name) != nativeResponse.Header().Get(string(name)) {
					t.Fatalf("%s native %s mismatch", rep, name)
				}
			}
			if preparedResponseHeader(result, fragmentcache.HeaderCacheControl) != fragmentcache.CacheNoStore {
				t.Fatal("missing native no-store policy")
			}
		}
	}
}

type driftDuringEssayPublication struct {
	surfaceStore
	remaining int
	valid     *bool
	published []fragmentcache.InputKey
}

func (s *driftDuringEssayPublication) PublishContext(ctx context.Context, key fragmentcache.ContextKey, descriptor fragmentcache.Descriptor, body []byte) error {
	if err := s.surfaceStore.PublishContext(ctx, key, descriptor, body); err != nil {
		return err
	}
	s.published = append(s.published, descriptor.Input)
	s.remaining--
	if s.remaining == 0 {
		*s.valid = false
	}
	return nil
}
func TestSurfaceRevalidatesSelectedContextAfterChildPublication(t *testing.T) {
	sources := planSurfaceFixture(t)
	dataset := mustPlanDataset(t, sources)
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	valid := true
	publisher := &driftDuringEssayPublication{surfaceStore: store, remaining: 3, valid: &valid}
	drift := errors.New("original selected context changed during final child publication")
	p := SurfacePreparer{Producer: dataset.PageProducer(PageShellData{SagaID: "app", ShellVersion: "drift"}), Store: publisher, ValidateContext: func(context.Context) error {
		if !valid {
			return drift
		}
		return nil
	}}
	request := PageShellRequest(PlanPageRequest(PlanPageArgs{Plan: "work", Section: "tasks", Task: "middle"}), RepresentationCore, PageStaticReadOnly)
	spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	ready, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(ready.preparedInputs) != 3 {
		t.Fatal("drift fixture did not prepare all child units")
	}
	key, _ := surfaceContext("post-child-drift").Key()
	if _, err := p.EnsurePersist(context.Background(), key, ready); !errors.Is(err, drift) {
		t.Fatalf("outer publication missed final context drift: %v", err)
	}
	if len(publisher.published) != 3 {
		t.Fatal("context drift published outer entry")
	}
	for _, unit := range ready.preparedInputs {
		if _, hit := store.Lookup(unit.descriptor.Input, unit.descriptor.Surface, unit.descriptor.Renderer); !hit {
			t.Fatal("expected completed child was not published")
		}
	}
	if _, hit := store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); hit {
		t.Fatal("outer became immutable success after selected context drift")
	}
}
