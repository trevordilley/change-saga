package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/planstore"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func addServerPlan(t *testing.T, root, id string) {
	t.Helper()
	if err := planstore.Create(root, saga.PlanManifest{ID: id, Title: "Plan " + id}, saga.DeckManifest{ID: id, Title: "Plan " + id, Objective: "Explain the work."}); err != nil {
		t.Fatal(err)
	}
}

func addServerTask(t *testing.T, root, plan, id, story string, unblocks ...string) {
	t.Helper()
	if _, err := planstore.AddTask(root, plan, saga.TaskManifest{ID: id, Title: "Task " + id, Story: story}, unblocks, ""); err != nil {
		t.Fatal(err)
	}
}

func TestPlanOverviewResolvesImagesBeforeRendering(t *testing.T) {
	deck := overviewFixture()
	deck.Target = saga.PlanDeckTarget("demo", "tides", "technical")
	slide := deck.Slides[0]
	slide.Target = saga.PlanSlideTarget("demo", "tides", slide.ID)
	deck.Overview = &saga.DeckOverview{Body: "![By ID](slide:flow)\n\n![By URN](slide:" + slide.Target + ")\n\n`![Literal](slide:flow)`\n\n![Missing](slide:missing)\n\n![Foreign](slide:" + saga.PlanSlideTarget("demo", "other", "flow") + ")"}
	view := planOverview(&saga.Plan{PlanManifest: saga.PlanManifest{ID: "tides"}, Deck: deck})
	body := string(view.Body)
	if strings.Count(body, `src="/plans/tides/visual/flow"`) != 2 || strings.Contains(body, `src="/f/`) {
		t.Fatalf("Plan essay images use the wrong owner's route: %s", body)
	}
	if strings.Count(body, "Unavailable essay visual.") != 2 || strings.Count(body, "<img ") != 2 || !strings.Contains(body, "![Literal](slide:flow)") {
		t.Fatalf("missing, foreign or literal images were resolved incorrectly: %s", body)
	}
}

func TestPlanEssayImagesLoadFromTheirOwnDeck(t *testing.T) {
	t.Parallel()
	fixture := newServerReviewFixture(t)
	sagaID := serverSagaID(t, fixture.root)
	for _, id := range []string{"first", "second"} {
		addServerPlan(t, fixture.root, id)
		deckTarget := saga.PlanDeckTarget(sagaID, id, id)
		slideTarget := saga.PlanSlideTarget(sagaID, id, "shared")
		deckDir := filepath.Join(saga.PlanDir(fixture.root, id), saga.PlanDeckDir)
		slideName, _ := saga.FlatSlideFilename(deckTarget, slideTarget, 0)
		asset, _ := saga.FlatSlideAssetFilename(slideName, ".svg")
		writeServerJSON(t, filepath.Join(deckDir, slideName), saga.SlideManifest{Version: saga.DeckRecordVersion, ID: "shared", DeckID: id, Title: "Shared ID", Intent: "explain", Layout: "diagram", MediaType: "image/svg+xml", Entrypoint: asset, Takeaway: "Each Plan owns its visual."})
		writeServerFile(t, filepath.Join(deckDir, asset), `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100"><text x="10" y="30">Image for `+id+`</text></svg>`)
		deckName, _ := saga.FlatDeckFilename(deckTarget, 0)
		writeServerJSON(t, filepath.Join(deckDir, deckName), saga.DeckManifest{Version: saga.DeckRecordVersion, ID: id, Title: "Plan " + id, Role: saga.DeckRolePlan, Objective: "Explain the work.", Overview: &saga.DeckOverview{Body: "![By ID](slide:shared)\n\n![By URN](slide:" + slideTarget + ")"}})
	}
	_, handler := reviewApp(t, fixture, gitdiff.Range{})
	for _, id := range []string{"first", "second"} {
		page := getPage(t, handler, "/plans/"+id).Body.String()
		path := "/plans/" + id + "/visual/shared"
		if strings.Count(page, `src="`+path+`"`) != 2 {
			t.Fatalf("Plan %s did not emit its own image URLs: %s", id, page)
		}
		visual := getPage(t, handler, path)
		if visual.Code != http.StatusOK || !strings.HasPrefix(visual.Header().Get("Content-Type"), "image/svg+xml") || !strings.Contains(visual.Body.String(), "Image for "+id) {
			t.Fatalf("Plan %s image did not load: %d %s", id, visual.Code, visual.Body.String())
		}
	}
	for _, path := range []string{"/plans/missing/visual/shared", "/plans/first/visual/missing"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusNotFound {
			t.Fatalf("missing visual %s returned %d", path, response.Code)
		}
	}
}

func TestCheckpointGatesAppearOnTheBoardAndInTheirReview(t *testing.T) {
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	for _, phase := range []saga.PlanPhase{
		{ID: "design", Title: "Design"},
		{ID: "security", Title: "Security review", Checkpoint: &saga.PlanCheckpoint{}},
		{ID: "ship", Title: "Ship"},
	} {
		if err := planstore.AddPhase(fixture.root, "first", phase, ""); err != nil {
			t.Fatal(err)
		}
	}
	story := "urn:change-saga:" + serverSagaID(t, fixture.root) + ":story:missing"
	for _, task := range []saga.TaskManifest{
		{ID: "design-work", Title: "Design the boundary", Phase: "design", Story: story},
		{ID: "ship-work", Title: "Implement the boundary", Phase: "ship", Story: story},
	} {
		if _, err := planstore.AddTask(fixture.root, "first", task, nil, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := planstore.SetExpectation(fixture.root, "first", "security", "approved", "The access design has been approved"); err != nil {
		t.Fatal(err)
	}
	if err := planstore.LinkCheckpointReview(fixture.root, "first", "pr-7", "security"); err != nil {
		t.Fatal(err)
	}
	_, handler := reviewApp(t, fixture, gitdiff.Range{})
	for _, suffix := range []string{"", "?fold=0", "?fold=1"} {
		page := getPage(t, handler, "/plans/first/tasks"+suffix).Body.String()
		for _, want := range []string{`data-plan-node="checkpoint:security"`, `data-plan-node="task:design-work"`, `data-plan-node="task:ship-work"`, "Held by checkpoint Security review"} {
			if !strings.Contains(page, want) {
				t.Errorf("board %s is missing %q", suffix, want)
			}
		}
		for _, removed := range []string{`data-plan-node="stretch:`, `data-plan-fold`, `Show every task`} {
			if strings.Contains(page, removed) {
				t.Errorf("board %s still folds Tasks: %q", suffix, removed)
			}
		}
	}
	review := getPage(t, handler, "/reviews/pr-7").Body.String()
	for _, want := range []string{`data-review-checkpoint`, `data-checkpoint-expectations`, "The access design has been approved"} {
		if !strings.Contains(review, want) {
			t.Errorf("checkpoint review is missing %q", want)
		}
	}
}

func TestPlansHaveTheirOwnSide(t *testing.T) {
	t.Parallel()
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	_, handler := reviewApp(t, fixture, gitdiff.Range{})

	page := getPage(t, handler, "/plans").Body.String()
	for _, want := range []string{
		`data-plan-index`,
		`data-directory-row="first"`,
		`class="side-tab current" href="/plans" data-side="plans" aria-current="page"`,
		`data-side="documentation"`,
		`data-side="review"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the Plans page has no %q", want)
		}
	}
}

// A Plan's essay and slides are in the viewer a review's deck uses. Nothing in a
// Plan can be deprecated, so the viewer's request for that must not fail.
func TestAPlanOpensOnItsOverviewEssay(t *testing.T) {
	t.Parallel()
	fixture := newServerReviewFixture(t)
	overview := &saga.DeckOverview{Body: "Why this work is shaped this way."}
	if err := planstore.Create(fixture.root, saga.PlanManifest{ID: "first", Title: "Plan first"}, saga.DeckManifest{ID: "first", Title: "Plan first", Objective: "Explain the work.", Overview: overview}); err != nil {
		t.Fatal(err)
	}
	if _, validation, err := saga.Load(fixture.root); err != nil || !validation.Valid {
		t.Fatalf("fixture: %v %#v", err, validation.Issues)
	}
	_, handler := reviewApp(t, fixture, gitdiff.Range{})

	page := getPage(t, handler, "/plans/first").Body.String()
	if !strings.Contains(page, `data-plan-overview`) || !strings.Contains(page, "Why this work is shaped this way.") {
		t.Errorf("the Plan's overview essay is missing:\n%s", page)
	}
	target := "urn:change-saga:" + serverSagaID(t, fixture.root) + ":plan:first:deck:first"
	if panel := getPage(t, handler, "/api/deprecations?compact=1&target="+url.QueryEscape(target)); panel.Code != http.StatusOK {
		t.Errorf("deprecations of a Plan's deck = %d, want 200", panel.Code)
	}
}

func TestPlanSectionsLiveInSidebar(t *testing.T) {
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	_, handler := reviewApp(t, fixture, gitdiff.Range{})
	for _, path := range []string{"/plans/first", "/plans/first/tasks", "/plans/first/data-model", "/plans/first/walkthrough"} {
		page := getPage(t, handler, path).Body.String()
		if strings.Contains(page, `aria-label="Plan views"`) {
			t.Fatal("Plan sections remain header tabs")
		}
		for _, href := range []string{"/plans/first", "/plans/first/tasks", "/plans/first/data-model", "/plans/first/walkthrough"} {
			if !strings.Contains(page, `href="`+href+`"`) {
				t.Fatalf("%s lacks %s", path, href)
			}
		}
	}
}

func TestPlanTasksEndAtStoriesAndSayWhatEachTakes(t *testing.T) {
	t.Parallel()
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	story := "urn:change-saga:" + serverSagaID(t, fixture.root) + ":story:missing"
	addServerTask(t, fixture.root, "first", "feature-work", story)
	addServerTask(t, fixture.root, "first", "refactor", "", "feature-work")
	_, handler := reviewApp(t, fixture, gitdiff.Range{})

	page := getPage(t, handler, "/plans/first/tasks").Body.String()
	for _, want := range []string{
		`data-whiteboard-view`,
		`data-plan-node="task:refactor"`,
		`data-plan-node="story:` + story + `"`,
		`data-plan-edge-from="task:refactor" data-plan-edge-to="task:feature-work"`,
		`data-plan-edge-from="task:feature-work" data-plan-edge-to="story:` + story + `"`,
		`0 of 2 tasks done`,
		`id="plan-node-task-refactor"`,
		`It takes these 2 tasks, 0 done.`,
		"Every task is shown.",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the Tasks view has no %q", want)
		}
	}
}

func TestATaskPageHighlightsItsChainWithoutHidingOtherTasks(t *testing.T) {
	t.Parallel()
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	story := "urn:change-saga:" + serverSagaID(t, fixture.root) + ":story:missing"
	addServerTask(t, fixture.root, "first", "feature-work", story)
	addServerTask(t, fixture.root, "first", "refactor", "", "feature-work")
	addServerTask(t, fixture.root, "first", "elsewhere", story)
	_, handler := reviewApp(t, fixture, gitdiff.Range{})

	page := getPage(t, handler, "/plans/first/tasks/refactor").Body.String()
	if !strings.Contains(page, `data-plan-node="story:`+story+`"`) {
		t.Error("the chain does not reach its story")
	}
	if !strings.Contains(page, `data-plan-node="task:elsewhere"`) {
		t.Error("a Task outside the chain was hidden")
	}
}

func TestAPlanPageReadsAsAPlanAndShowsItsTasks(t *testing.T) {
	t.Parallel()
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	story := "urn:change-saga:" + serverSagaID(t, fixture.root) + ":story:missing"
	addServerTask(t, fixture.root, "first", "feature-work", story)
	addServerTask(t, fixture.root, "first", "refactor", "", "feature-work")
	if err := planstore.UpdateTask(fixture.root, "first", "refactor", func(task *saga.TaskManifest) error {
		task.State = saga.TaskDone
		task.Sizing = &saga.TaskSizing{WithinTwoDays: true}
		return nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	_, handler := reviewApp(t, fixture, gitdiff.Range{})

	deck := getPage(t, handler, "/plans/first").Body.String()
	for _, want := range []string{"Implementation plan", "1 of 2 tasks done"} {
		if !strings.Contains(deck, want) {
			t.Errorf("the deck view has no %q", want)
		}
	}
	tasks := getPage(t, handler, "/plans/first/tasks").Body.String()
	for _, want := range []string{`data-plan-unsized`, "Not sized yet", `data-plan-ready`, "1 task can start now", `data-plan-chain`, "Leads to", "through "} {
		if !strings.Contains(tasks, want) {
			t.Errorf("the tasks view has no %q", want)
		}
	}
	if blocked := getPage(t, handler, "/plans/first/tasks/feature-work").Body.String(); !strings.Contains(blocked, `data-task-depends`) || !strings.Contains(blocked, `href="/plans/first/tasks/refactor"`) {
		t.Error("the task page does not list what it depends on")
	}
	task := getPage(t, handler, "/plans/first/tasks/refactor").Body.String()
	for _, want := range []string{
		`data-task-chain`, "No story of its own", `data-task-unblocks`, "Done",
		`class="plan-board plan-selecting"`,
		`plan-selected plan-path" data-plan-node="task:refactor"`,
		`plan-onward" data-plan-node="task:feature-work"`,
	} {
		if !strings.Contains(task, want) {
			t.Errorf("the task page has no %q", want)
		}
	}
}

func TestADeliveredPlanIsSetAsideLikeAMergedReview(t *testing.T) {
	t.Parallel()
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "open-plan")
	addServerPlan(t, fixture.root, "shipped")
	deliverServerPlan(t, fixture.root, "shipped")
	_, handler := reviewApp(t, fixture, gitdiff.Range{})

	index := getPage(t, handler, "/plans").Body.String()
	for _, want := range []string{
		`<tr data-directory-row="open-plan"`,
		`<tr hidden data-directory-row="shipped" data-directory-archived-row`,
		`Show 1 delivered`,
	} {
		if !strings.Contains(index, want) {
			t.Errorf("the Plans page has no %q", want)
		}
	}
	if shown := getPage(t, handler, "/plans?archived=show").Body.String(); strings.Contains(shown, `<tr hidden data-directory-row="shipped"`) {
		t.Error("the filter did not reveal the delivered Plan")
	}
	if page := getPage(t, handler, "/plans/shipped").Body.String(); !strings.Contains(page, "data-plan-delivered") {
		t.Error("a delivered Plan does not say so on its page")
	}
}

func TestPlanComparisonReadsWhatTheReviewsNamed(t *testing.T) {
	t.Parallel()
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	addServerTask(t, fixture.root, "first", "feature-work", "urn:change-saga:"+serverSagaID(t, fixture.root)+":story:missing")
	if err := planstore.LinkReview(fixture.root, "first", "pr-7"); err != nil {
		t.Fatal(err)
	}
	_, handler := reviewApp(t, fixture, gitdiff.Range{})

	page := getPage(t, handler, "/plans/first/tasks").Body.String()
	for _, want := range []string{`data-plan-comparison-row="feature-work"`, "Not delivered", `data-plan-unplanned`} {
		if !strings.Contains(page, want) {
			t.Errorf("the comparison has no %q", want)
		}
	}
	if review := getPage(t, handler, "/reviews/pr-7").Body.String(); !strings.Contains(review, "data-review-plan") {
		t.Error("the review does not link back to its Plan")
	}
}

// A review Item naming a Task is what says the Review delivered it.
func TestPlanComparisonShowsWhatAReviewDelivered(t *testing.T) {
	t.Parallel()
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	task := "urn:change-saga:app:plan:first:task:feature-work"
	addServerTask(t, fixture.root, "first", "feature-work", "urn:change-saga:app:story:missing")
	addServerTask(t, fixture.root, "first", "not-done-yet", "urn:change-saga:app:story:missing")
	if err := planstore.LinkReview(fixture.root, "first", "pr-7"); err != nil {
		t.Fatal(err)
	}
	item := saga.ReviewItemTarget("app", "pr-7", "queue", "node")
	itemName, err := saga.FlatItemFilename(saga.ReviewSlideTarget("app", "pr-7", "queue"), item, 0)
	if err != nil {
		t.Fatal(err)
	}
	writeServerJSON(t, filepath.Join(saga.ReviewDir(fixture.root, "pr-7"), saga.ReviewDeckDir, itemName), saga.ItemManifest{Version: saga.DeckRecordVersion, ID: "node", SlideID: "queue", Kind: "node", Label: "Enqueue", Description: "Enqueue writes to Postgres.", Selector: saga.LandmarkSelector{Type: "element", ElementID: "node"}, Record: task})
	_, handler := reviewApp(t, fixture, gitdiff.Range{})

	page := getPage(t, handler, "/plans/first/tasks").Body.String()
	row := page[strings.Index(page, `data-plan-comparison-row="feature-work"`):]
	row = row[:strings.Index(row, "</tr>")]
	if !strings.Contains(row, "Queue moves to Postgres") || strings.Contains(row, "Not delivered") {
		t.Errorf("the delivered Task's row:\n%s", row)
	}
	row = page[strings.Index(page, `data-plan-comparison-row="not-done-yet"`):]
	if row = row[:strings.Index(row, "</tr>")]; !strings.Contains(row, "Not delivered") {
		t.Errorf("the undelivered Task's row:\n%s", row)
	}
}

// The Plans a story or feature shows are worked out from Tasks, not authored.
func TestStoryAndFeaturePagesListThePlansTouchingThem(t *testing.T) {
	t.Parallel()
	fixture := newServerReviewFixture(t)
	if _, err := requirements.AddStory(fixture.root, "app", requirements.AddStoryInput{Feature: serverFeature, ID: "move-queue", RevisionID: "r1", EventID: "proposed",
		Title: "Move the queue", Statement: "As an operator, I run one store", Priority: "high", CreatedAt: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)}); err != nil {
		t.Fatal(err)
	}
	addServerPlan(t, fixture.root, "first")
	addServerPlan(t, fixture.root, "unrelated")
	addServerTask(t, fixture.root, "first", "feature-work", "urn:change-saga:app:story:move-queue")
	addServerTask(t, fixture.root, "unrelated", "other", "urn:change-saga:app:story:missing")
	_, handler := reviewApp(t, fixture, gitdiff.Range{})

	for path, marker := range map[string]string{"/requirements/move-queue": "data-story-plans", featureHref(serverFeature): "data-feature-plans"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		page := recorder.Body.String()
		if recorder.Code != http.StatusOK || !strings.Contains(page, marker) {
			t.Fatalf("%s = %d, with no %s", path, recorder.Code, marker)
		}
		section := page[strings.Index(page, marker):]
		section = section[:strings.Index(section, "</ul>")]
		if !strings.Contains(section, `href="/plans/first"`) || strings.Contains(section, `href="/plans/unrelated"`) {
			t.Errorf("%s lists:\n%s", path, section)
		}
	}
	tasks := getPage(t, handler, "/plans/first/tasks").Body.String()
	stories := tasks[strings.Index(tasks, "data-plan-stories"):]
	if stories = stories[:strings.Index(stories, "</details>")]; !strings.Contains(stories, `href="`+featureHref(serverFeature)+`"`) || !strings.Contains(stories, `href="/requirements/move-queue"`) {
		t.Errorf("stories by feature:\n%s", stories)
	}
}

func TestATaskPageShowsItsEssay(t *testing.T) {
	t.Parallel()
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	if _, err := planstore.AddTask(fixture.root, "first", saga.TaskManifest{ID: "feature-work", Title: "Task", Story: "urn:change-saga:app:story:missing"}, nil, "Why this comes first."); err != nil {
		t.Fatal(err)
	}
	_, handler := reviewApp(t, fixture, gitdiff.Range{})
	if page := getPage(t, handler, "/plans/first/tasks/feature-work").Body.String(); !strings.Contains(page, "data-task-essay") || !strings.Contains(page, "Why this comes first.") {
		t.Error("the Task page does not show its essay")
	}
}

func serverSagaID(t *testing.T, root string) string {
	t.Helper()
	manifest, err := saga.ReadManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	return manifest.ID
}

func deliverServerPlan(t *testing.T, root, id string) {
	t.Helper()
	addServerTask(t, root, id, "only", "urn:change-saga:"+serverSagaID(t, root)+":story:missing")
	if err := planstore.UpdateTask(root, id, "only", func(task *saga.TaskManifest) error { task.State = saga.TaskDone; return nil }, nil); err != nil {
		t.Fatal(err)
	}
	if err := planstore.LinkReview(root, id, "pr-7"); err != nil {
		t.Fatal(err)
	}
	if err := planstore.Deliver(root, id, func(*saga.Review) bool { return true }); err != nil {
		t.Fatal(err)
	}
}

// pinTaskCode gives a Task a reference to the fixture's real code, and a second
// whose commit does not exist.
func pinTaskCode(t *testing.T, fixture serverReviewFixture, plan, task string) {
	t.Helper()
	resolver, err := coderesolve.New(context.Background(), fixture.repo)
	if err != nil {
		t.Fatal(err)
	}
	defer resolver.Close()
	reference, err := resolver.Author(context.Background(), coderef.Location{Commit: fixture.head, Path: "queue.go", Start: 3, End: 3}, "Where the queue is chosen")
	if err != nil {
		t.Fatal(err)
	}
	lost := reference
	lost.Commit, lost.Note = strings.Repeat("a", 40), "A commit that was never fetched"
	if err := planstore.UpdateTask(fixture.root, plan, task, func(manifest *saga.TaskManifest) error {
		manifest.Code = []coderef.Reference{reference, lost}
		return nil
	}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestATaskReferenceOpensItsPinnedLinesOrSaysWhyItCannot(t *testing.T) {
	t.Parallel()
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	addServerTask(t, fixture.root, "first", "work", "urn:change-saga:app:story:missing")
	pinTaskCode(t, fixture, "first", "work")
	_, handler := reviewApp(t, fixture, gitdiff.Range{})

	href := "/api/task-code?plan=first&amp;reference=0&amp;task=work"
	for _, path := range []string{"/plans/first/tasks/work", "/plans/first/tasks"} {
		page := getPage(t, handler, path).Body.String()
		if !strings.Contains(page, `data-target-code-href="`+href+`"`) || !strings.Contains(page, "Where the queue is chosen") {
			t.Errorf("%s does not offer the reference as a control", path)
		}
	}

	code := getPage(t, handler, "/api/task-code?plan=first&task=work&reference=0").Body.String()
	for _, want := range []string{`data-target-code-response`, `data-open-diffs="diffs-`, `data-attached-title="Task work"`, "Where the queue is chosen", `postgres`, `class="referenced"`, fixture.head[:12]} {
		if !strings.Contains(code, want) {
			t.Errorf("the code drawer has no %q:\n%s", want, code)
		}
	}

	lost := getPage(t, handler, "/api/task-code?plan=first&task=work&reference=1").Body.String()
	for _, want := range []string{"A commit that was never fetched", "could not be read from this checkout", `data-evidence-integrity="unavailable"`} {
		if !strings.Contains(lost, want) {
			t.Errorf("an unreadable reference does not say %q:\n%s", want, lost)
		}
	}
	if strings.Contains(lost, `class="referenced"`) {
		t.Errorf("an unreadable reference still shows lines:\n%s", lost)
	}

	for _, path := range []string{
		"/api/task-code?plan=gone&task=work&reference=0",
		"/api/task-code?plan=first&task=gone&reference=0",
		"/api/task-code?plan=first&task=work&reference=2",
		"/api/task-code?plan=first&task=work&reference=x",
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, recorder.Code)
		}
	}
}

func TestAPlanSlidesNodesOpenTheirTaskOrStory(t *testing.T) {
	t.Parallel()
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	story := "urn:change-saga:app:story:reached"
	unreached := "urn:change-saga:app:story:unreached"
	addServerTask(t, fixture.root, "first", "work", story)
	if err := planstore.UpdateTask(fixture.root, "first", "work", func(task *saga.TaskManifest) error {
		task.State = saga.TaskDone
		return nil
	}, &[]string{"The **essay** of the work."}[0]); err != nil {
		t.Fatal(err)
	}
	pinTaskCode(t, fixture, "first", "work")

	deckDir := filepath.Join(saga.PlanDir(fixture.root, "first"), saga.PlanDeckDir)
	deck, slide := saga.PlanDeckTarget("app", "first", "first"), saga.PlanSlideTarget("app", "first", "nodes")
	slideName, _ := saga.FlatSlideFilename(deck, slide, 0)
	asset, _ := saga.FlatSlideAssetFilename(slideName, ".svg")
	writeServerJSON(t, filepath.Join(deckDir, slideName), saga.SlideManifest{Version: saga.DeckRecordVersion, ID: "nodes", DeckID: "first", Title: "Nodes", Intent: "explain", Layout: "diagram", MediaType: "image/svg+xml", Entrypoint: asset, Takeaway: "Each node is work.", ReadingOrder: []string{"task-node", "story-node", "region", "surprise"}})
	writeServerFile(t, filepath.Join(deckDir, asset), `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect id="task-node" width="5" height="5"/><rect id="story-node" x="5" width="5" height="5"/></svg>`)
	addItem := func(id, kind, body, record string, selector saga.LandmarkSelector) {
		name, _ := saga.FlatItemFilename(slide, saga.PlanItemTarget("app", "first", "nodes", id), 0)
		writeServerJSON(t, filepath.Join(deckDir, name), saga.ItemManifest{Version: saga.DeckRecordVersion, ID: id, SlideID: "nodes", Kind: kind, Label: id, Description: id + ".", Body: body, Selector: selector, Record: record})
	}
	task := saga.TaskTarget("app", "first", "work")
	addItem("task-node", "node", "", task, saga.LandmarkSelector{Type: "element", ElementID: "task-node"})
	addItem("story-node", "node", "", unreached, saga.LandmarkSelector{Type: "element", ElementID: "story-node"})
	addItem("region", "node", "", story, saga.LandmarkSelector{Type: "region", X: .1, Y: .1, Width: .2, Height: .2})
	addItem("surprise", "callout", "It went another way.", task, saga.LandmarkSelector{Type: "element", ElementID: "task-node"})
	if _, validation, err := saga.Load(fixture.root); err != nil || !validation.Valid {
		t.Fatalf("fixture: %v %#v", err, validation.Issues)
	}
	_, handler := reviewApp(t, fixture, gitdiff.Range{})

	page := getPage(t, handler, "/plans/first/walkthrough").Body.String()
	for _, want := range []string{
		// The Task's node, and its done state on the node.
		`data-plan-item="task-node" data-landmark-target`, `data-element-id="task-node" data-plan-task-state="done"`,
		`data-plan-drawer="plan-node-task-work" data-plan-drawer-title="Task"`, `Open task: Task work. Done`,
		// The Task's slide-out on this page, with what a reader asks of it.
		`id="plan-node-task-work"`, `data-plan-task-essay`, `<strong>essay</strong>`, `data-target-code-href="/api/task-code?plan=first&amp;reference=0&amp;task=work"`, "Open this task",
		// A story opens the board's way, reached by a Task or not.
		`data-plan-item="story-node"`, `id="` + planStoryDrawer(story) + `"`, `id="` + planStoryDrawer(unreached) + `"`, "No Task of this Plan leads to it yet.", "It takes these 1 task, 1 done.",
		// A region draws its hotspot on the server.
		`class="landmark-hotspot" data-landmark-visual="` + domID(saga.PlanItemTarget("app", "first", "nodes", "region")) + `"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the Plan page has no %q", want)
		}
	}
	if strings.Contains(page, `data-plan-item="surprise"`) {
		t.Error("a callout keeps its place in the list instead of taking a node's hotspot")
	}
}

func TestPlanReferencesDeduplicateTasksAndExposeEverySlide(t *testing.T) {
	target := saga.TaskTarget("app", "p", "a")
	plan := &saga.Plan{PlanManifest: saga.PlanManifest{ID: "p"}, Target: saga.PlanTarget("app", "p"), Tasks: []*saga.Task{{TaskManifest: saga.TaskManifest{ID: "a", Title: "A", State: saga.TaskDone}, Target: target}}, Deck: &saga.Deck{}}
	for _, id := range []string{"first", "second"} {
		plan.Deck.Slides = append(plan.Deck.Slides, &saga.Slide{SlideManifest: saga.SlideManifest{ID: id, Title: id, MediaType: "text/plain"}, Target: saga.PlanSlideTarget("app", "p", id), Items: []*saga.Item{{ItemManifest: saga.ItemManifest{ID: "one", Record: target}}, {ItemManifest: saga.ItemManifest{ID: "two", Record: target}}}})
	}
	rows := planSlides(plan, planStories{}, planReady(plan))
	for _, row := range rows {
		if len(row.Tasks) != 1 || row.Done != 1 || len(row.Tasks[0].Slides) != 2 {
			t.Fatalf("duplicate Task counts or missing reverse links: %+v", row)
		}
		for _, link := range row.Tasks[0].Slides {
			if !strings.HasPrefix(link.Href, "/plans/p/walkthrough#") {
				t.Fatal(link.Href)
			}
		}
	}
}

func TestPlanDataModelDistinguishesUnassessedAndExplicitNoChanges(t *testing.T) {
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	_, handler := reviewApp(t, fixture, gitdiff.Range{})
	page := getPage(t, handler, "/plans/first/data-model").Body.String()
	if !strings.Contains(page, "data-plan-data-model-unassessed") {
		t.Fatal("unassessed Plan claims no changes")
	}
	plan := loadServerPlanForAssessment(t, fixture.root, "first")
	plan.DataModel = &saga.PlanDataModel{Summary: "Only presentation changes.", Changes: []saga.PlanDataRelationChange{}}
	writeServerJSON(t, filepath.Join(plan.Directory, saga.PlanManifestName), plan.PlanManifest)
	_, handler = reviewApp(t, fixture, gitdiff.Range{})
	page = getPage(t, handler, "/plans/first/data-model").Body.String()
	if strings.Contains(page, "data-plan-data-model-unassessed") || !strings.Contains(page, "Only presentation changes.") {
		t.Fatal("explicit no-change assessment was lost")
	}
	plan.DataModel.Changes = []saga.PlanDataRelationChange{
		{ID: "a", Operation: "create", Relation: "Owner", After: "Account owns Project", Rationale: "Keep ownership explicit."},
		{ID: "b", Operation: "change", Relation: "Membership", Before: "One member", After: "Several members", Rationale: "Allow collaboration."},
		{ID: "c", Operation: "delete", Relation: "Legacy ownership", Before: "Old association", Rationale: "<script>unsafe()</script>"},
	}
	writeServerJSON(t, filepath.Join(plan.Directory, saga.PlanManifestName), plan.PlanManifest)
	_, handler = reviewApp(t, fixture, gitdiff.Range{})
	page = getPage(t, handler, "/plans/first/data-model").Body.String()
	for _, want := range []string{">Create<", ">Change<", ">Delete<", "Account owns Project", "One member", "Several members", "&lt;script&gt;"} {
		if !strings.Contains(page, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if strings.Contains(page, "<script>unsafe()") {
		t.Fatal("authored rationale rendered as executable HTML")
	}
}

func loadServerPlanForAssessment(t *testing.T, root, id string) *saga.Plan {
	t.Helper()
	document, validation, err := saga.Load(root)
	if err != nil || !validation.Valid {
		t.Fatalf("%v %+v", err, validation)
	}
	return document.FindPlan(id)
}
