package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/planstore"
	"github.com/twentyideas/changesaga/internal/saga"
)

func liveRead(handler http.Handler, path, etag string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Header.Set("If-None-Match", etag)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func TestPlanLiveReadsCanonicalWorkingTreeAndSkipsUnchangedRendering(t *testing.T) {
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	story := "urn:change-saga:" + serverSagaID(t, fixture.root) + ":story:missing"
	// A Task named live remains a normal Task route, never an update endpoint.
	addServerTask(t, fixture.root, "first", "live", story)
	addServerTask(t, fixture.root, "first", "other", story)
	_, handler := reviewApp(t, fixture, gitdiff.Range{})
	path := "/plans/first/tasks-state"
	first := liveRead(handler, path, "")
	etag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || etag == "" || !strings.Contains(first.Body.String(), `data-plan-live-url="`+path+`"`) {
		t.Fatalf("first update = %d, %v", first.Code, first.Header())
	}
	if response := getPage(t, handler, "/plans/first/tasks/live"); !strings.Contains(response.Body.String(), `data-task="live"`) {
		t.Fatal("Live claimed an existing Task URL")
	}
	// The validator answers unchanged state with an empty response.
	unchanged := liveRead(handler, path, etag)
	if unchanged.Code != http.StatusNotModified || unchanged.Body.Len() != 0 || unchanged.Header().Get("ETag") != etag {
		t.Fatalf("unchanged = %d %s", unchanged.Code, unchanged.Body.String())
	}
	if err := planstore.UpdateTask(fixture.root, "first", "live", func(task *saga.TaskManifest) error {
		task.Title, task.State = "Operator changed title", saga.TaskInProgress
		task.DependsOn = []string{"other"}
		return nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	changed := liveRead(handler, path, etag)
	if changed.Code != http.StatusOK || changed.Header().Get("ETag") == etag {
		t.Fatalf("working-tree edit was not detected: %d %v", changed.Code, changed.Header())
	}
	for _, want := range []string{"Operator changed title", "In progress", `data-plan-edge-from="task:other" data-plan-edge-to="task:live"`} {
		if !strings.Contains(changed.Body.String(), want) {
			t.Errorf("canonical update missing %q", want)
		}
	}
	// Malformed authoring is not acknowledged or substituted with old success.
	writeServerFile(t, filepath.Join(saga.PlanDir(fixture.root, "first"), "tasks", "live.task", "task.json"), "{")
	invalid := liveRead(handler, path, changed.Header().Get("ETag"))
	if invalid.Code != http.StatusInternalServerError || invalid.Header().Get("ETag") != "" {
		t.Fatalf("invalid authoring = %d %v", invalid.Code, invalid.Header())
	}
}

func TestPlanLivePreservesCheckpointAuthorityAndAllTasks(t *testing.T) {
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	for _, phase := range []saga.PlanPhase{{ID: "design", Title: "Design"}, {ID: "gate", Title: "Human assessment", Checkpoint: &saga.PlanCheckpoint{}}, {ID: "build", Title: "Build"}} {
		if err := planstore.AddPhase(fixture.root, "first", phase, ""); err != nil {
			t.Fatal(err)
		}
	}
	story := "urn:change-saga:" + serverSagaID(t, fixture.root) + ":story:missing"
	for _, task := range []saga.TaskManifest{{ID: "design", Title: "Design", Phase: "design", Story: story}, {ID: "build", Title: "Build", Phase: "build", Story: story}} {
		if _, err := planstore.AddTask(fixture.root, "first", task, nil, ""); err != nil {
			t.Fatal(err)
		}
	}
	_, handler := reviewApp(t, fixture, gitdiff.Range{})
	first := liveRead(handler, "/plans/first/tasks-state", "")
	if err := planstore.UpdateTask(fixture.root, "first", "design", func(task *saga.TaskManifest) error { task.State = saga.TaskDone; return nil }, nil); err != nil {
		t.Fatal(err)
	}
	updated := liveRead(handler, "/plans/first/tasks-state", first.Header().Get("ETag"))
	for _, want := range []string{`data-plan-node="task:design"`, `data-plan-node="task:build"`, `data-plan-node="checkpoint:gate"`, "Held by checkpoint Human assessment"} {
		if !strings.Contains(updated.Body.String(), want) {
			t.Errorf("update lost %q", want)
		}
	}
	plan := loadServerPlanForAssessment(t, fixture.root, "first")
	if plan.Phases[1].Checkpoint.Passed != nil {
		t.Fatal("reading passed a checkpoint")
	}
}

func TestPlanLiveIsExplicitAndUnavailableForPinnedOrDeliveredViews(t *testing.T) {
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	_, handler := reviewApp(t, fixture, gitdiff.Range{})
	for _, query := range []string{"", "?live=1"} {
		body := getPage(t, handler, "/plans/first/tasks"+query).Body.String()
		want := `data-plan-live-toggle aria-pressed="false"`
		if query != "" {
			want = `data-plan-live-toggle aria-pressed="true"`
		}
		if !strings.Contains(body, want) {
			t.Fatalf("missing explicit mode %q", want)
		}
	}
	for _, query := range []string{"?revision=old", "?content_digest=old"} {
		if body := getPage(t, handler, "/plans/first/tasks"+query).Body.String(); strings.Contains(body, "data-plan-live-toggle") {
			t.Fatal("historical selector advertised Live")
		}
		if response := liveRead(handler, "/plans/first/tasks-state"+query, ""); response.Code != http.StatusGone {
			t.Fatal(response.Code)
		}
	}
	_, pinned := reviewApp(t, fixture, gitdiff.Range{Head: fixture.head})
	if body := getPage(t, pinned, "/plans/first/tasks?live=1").Body.String(); strings.Contains(body, "data-plan-live-toggle") {
		t.Fatal("pinned view advertised Live")
	}
	if response := liveRead(pinned, "/plans/first/tasks-state", ""); response.Code != http.StatusGone {
		t.Fatal(response.Code)
	}
	plan := loadServerPlanForAssessment(t, fixture.root, "first")
	now := time.Now().UTC()
	plan.DeliveredAt = &now
	writeServerJSON(t, filepath.Join(plan.Directory, saga.PlanManifestName), plan.PlanManifest)
	if body := getPage(t, handler, "/plans/first/tasks?live=1").Body.String(); strings.Contains(body, "data-plan-live-toggle") {
		t.Fatal("delivered view advertised Live")
	}
	// A viewer already following receives the final canonical state, with no
	// Live capability, so it can stop without retaining the previous state.
	if response := liveRead(handler, "/plans/first/tasks-state", ""); response.Code != http.StatusOK || strings.Contains(response.Body.String(), "data-plan-live-url") {
		t.Fatal("delivered update did not revoke Live capability")
	}
}
