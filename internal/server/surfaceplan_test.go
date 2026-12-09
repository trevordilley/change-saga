package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/testfixture"
)

func planSurfaceFixture(t *testing.T) PlanPageSources {
	t.Helper()
	root := t.TempDir()
	story := "urn:change-saga:app:story:read"
	plan := &saga.Plan{PlanManifest: saga.PlanManifest{ID: "work", Title: "Read the whole Plan", Phases: []saga.PlanPhase{
		{ID: "build", Title: "Build"},
		{ID: "local-ready", Title: "Local ready", Checkpoint: &saga.PlanCheckpoint{Passed: &saga.CheckpointPass{By: "Human", Reason: "Explicit human pass", At: time.Unix(10, 0)}}},
		{ID: "prepare", Title: "Prepare"},
		{ID: "publication-ready", Title: "Publication ready", Checkpoint: &saga.PlanCheckpoint{Expectations: []saga.CheckpointExpectation{{ID: "human", Statement: "A person judges publication"}}}},
		{ID: "publish", Title: "Publish"},
	}}, Target: saga.PlanTarget("app", "work")}
	for i, id := range []string{"first", "middle", "future"} {
		task := &saga.Task{TaskManifest: saga.TaskManifest{ID: id, Title: "Task " + id, State: saga.TaskPlanned, Sizing: &saga.TaskSizing{WithinTwoDays: true, Reason: "Bounded native work"}}, Target: saga.TaskTarget("app", "work", id), Essay: "# " + id + "\n\nOwned **Task essay**."}
		task.Phase = []string{"build", "prepare", "publish"}[i]
		if i > 0 {
			task.DependsOn = []string{[]string{"first", "middle"}[i-1]}
		}
		if i == 0 {
			task.State = saga.TaskDone
		}
		if i == 1 {
			task.State = saga.TaskInProgress
		}
		if i == 2 {
			task.Story = story
		}
		plan.Tasks = append(plan.Tasks, task)
	}
	plan.Tasks[1].Code = []coderef.Reference{{Path: "native.go", Start: 4, End: 8, Note: "Saved exact source", Commit: strings.Repeat("a", 40), Digest: "sha256:" + strings.Repeat("b", 64)}}
	plan.Assumptions = &saga.PlanAssumptions{HumanInput: "Human's exact response\nkept verbatim", Initial: []saga.PlanAssumption{{ID: "premise", Title: "A premise", Statement: "Exact <human> wording & punctuation.\nSecond line.", Check: "Observe exact bytes", IfFalse: "Replan", Tasks: []string{"middle"}, Status: "unverified"}}, Outcome: []saga.PlanAssumption{{ID: "result", Title: "Expected result", Statement: "No outcome is proved by done Tasks.", Check: "Human scope", IfFalse: "Further work", Status: "unverified"}}}
	source := diagram.New()
	source.Elements = []diagram.Element{{ID: "box", Kind: "node", Shape: "rect", Label: "Owned visual", X: 30, Y: 40, Width: 300, Height: 120, Style: "normal", Note: "A **native note**."}, {ID: "other", Kind: "node", Shape: "rect", Label: "Other", X: 400, Y: 40, Width: 250, Height: 120, Style: "normal", Note: "Unbound note"}}
	encoded, _ := json.Marshal(source)
	writeServerFile(t, filepath.Join(root, "source.json"), string(encoded))
	writeServerFile(t, filepath.Join(root, "visual.svg"), `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 800 400"><rect id="box" width="300" height="120"/></svg>`)
	slide := &saga.Slide{SlideManifest: saga.SlideManifest{ID: "flow", Title: "How work reaches its story", MediaType: "image/svg+xml", Entrypoint: "visual.svg", Takeaway: "Every Task stays visible."}, Directory: root, Target: saga.PlanSlideTarget("app", "work", "flow"), Diagram: &saga.DiagramSource{Source: "source.json", SourceDigest: coderef.DigestBytes(encoded)}}
	slide.Items = []*saga.Item{{ItemManifest: saga.ItemManifest{ID: "middle", Label: "Prepare work", Record: plan.Tasks[1].Target, Selector: saga.LandmarkSelector{Type: "element", ElementID: "box"}}, Target: saga.PlanItemTarget("app", "work", "flow", "middle")}}
	slide.Items = append(slide.Items, &saga.Item{ItemManifest: saga.ItemManifest{ID: "region", Label: "Saved region", Record: plan.Tasks[2].Target, Selector: saga.LandmarkSelector{Type: "region", X: 12, Y: 23, Width: 34, Height: 45}}, Target: saga.PlanItemTarget("app", "work", "flow", "region")})
	plan.Deck = &saga.Deck{DeckManifest: saga.DeckManifest{ID: "work", Title: plan.Title, Objective: "Read all intended work", Overview: &saga.DeckOverview{Body: "# Overview\n\n![Visual](slide:flow)\n\nSee the walkthrough.", Annotations: []saga.OverviewAnnotation{{ID: "flow", Label: "The work", Slide: "flow"}}}}, Target: saga.PlanDeckTarget("app", "work", "work"), Slides: []*saga.Slide{slide}}
	model := diagram.New()
	model.Elements = []diagram.Element{{ID: "entity", Kind: "node", Shape: "rect", Label: "Account", X: 30, Y: 30, Width: 300, Height: 120, Style: "normal"}}
	plan.DataModel = &saga.PlanDataModel{Summary: "No relationship changes.", Changes: []saga.PlanDataRelationChange{}, Diagram: &model}
	document := &saga.Saga{Manifest: saga.Manifest{ID: "app", Title: "Native Plan fixture"}, Root: root, Plans: []*saga.Plan{plan}}
	stories := planStories{story: {Target: story, Title: "Read all intended work", Href: "/requirements/read", Feature: "reader", FeatureTitle: "Reader", FeatureHref: "/features/reader", Open: true}, "urn:change-saga:app:story:gap": {Target: "urn:change-saga:app:story:gap", Title: "Unreached story", Feature: "reader", FeatureTitle: "Reader", Open: true}}
	return PlanPageSources{Document: document, Stories: stories, SagaName: "change.saga"}
}
func mustPlanDataset(t *testing.T, sources PlanPageSources) *PlanDataset {
	t.Helper()
	d, err := CapturePlanDataset(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
func planPrepared(t *testing.T, producer SurfaceProducer, args PlanPageArgs, rep Representation) (SurfaceSpec, PrepareResult) {
	t.Helper()
	p := SurfacePreparer{Producer: producer}
	spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, PageShellRequest(PlanPageRequest(args), rep, PageStaticReadOnly))
	if err != nil {
		t.Fatal(err)
	}
	result, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	return spec, result
}
func nativePlanBody(t *testing.T, s PlanPageSources, args PlanPageArgs) string {
	t.Helper()
	plan := s.Document.FindPlan(args.Plan)
	if args.Plan == "" {
		body, err := renderNativeReviewBody("plan-index", planIndexView{Directory: plansDirectory(s.Document, s.Stories, "", args.ShowDelivered)})
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	ready := planReady(plan)
	if args.Task != "" {
		body, err := renderNativeReviewBody("task-page", makeTaskPageView(plan, plan.FindTask(args.Task), s.Stories, ready, s.SagaName))
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	view := makePlanPageView(s.Document, plan, s.Stories, ready, PlanPageRequest(args).LogicalPath)
	reviews, rows, unplanned := planComparisonFor(s.Document, plan, ready, nil)
	name := ""
	switch args.Section {
	case "":
		name = "plan-overview"
		fillPlanOverview(view)
		view.Reviews = reviews
	case "assumptions":
		name = "plan-assumptions"
		fillPlanAssumptions(view, ready)
	case "data-model":
		name = "plan-data-model"
		var err error
		view.Model, err = makePlanModelView(plan)
		if err != nil {
			t.Fatal(err)
		}
	case "walkthrough":
		name = "plan-page"
		fillPlanWalkthrough(view, s.Stories, ready, planSlides(plan, s.Stories, ready))
		view.Reviews = reviews
	case "tasks":
		name = "plan-tasks"
		view.TaskBoard = planTaskBoardFor(plan, s.Stories, ready, nil)
		view.Reviews, view.Comparison, view.Unplanned = reviews, rows, unplanned
	}
	body, err := renderNativeReviewBody(name, view)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestPreparedPlanNativeRepresentationsAndOwnedInputs(t *testing.T) {
	sources := planSurfaceFixture(t)
	dataset := mustPlanDataset(t, sources)
	shell := PageShellData{SagaID: "app", SagaTitle: sources.Document.Manifest.Title, ShellVersion: "owned", Nav: []*navNodeView{{Title: "Plans", Href: "/plans"}}}
	producer := dataset.PageProducer(shell)
	for _, args := range dataset.selections {
		request := PlanPageRequest(args)
		coreBody := nativePlanBody(t, sources, args)
		for _, rep := range []Representation{RepresentationFull, RepresentationHXKeptShell, RepresentationHXReplacementShell, RepresentationCore} {
			spec, result := planPrepared(t, producer, args, rep)
			inputs := spec.OwnedInputs.(pageShellInputs)
			var ownedShell PageShellData
			if err := json.Unmarshal(inputs.shell, &ownedShell); err != nil {
				t.Fatal(err)
			}
			// Native renderPage is the ordinary full/HX path, using its own selectors.
			data := &pageData{Saga: sources.Document, Reviews: template.HTML(coreBody)}
			ownedShell.apply(data)
			var expected bytes.Buffer
			if rep == RepresentationCore {
				native, _, err := composePage(rep, data)
				if err != nil {
					t.Fatal(err)
				}
				if err := serverTemplate(t).ExecuteTemplate(&expected, "page-content", native); err != nil {
					t.Fatal(err)
				}
			} else {
				req := httptest.NewRequest("GET", request.LogicalPath, nil)
				if rep != RepresentationFull {
					req.Header.Set("HX-Request", "true")
					req.Header.Set("HX-Target", "page")
					if rep == RepresentationHXKeptShell {
						req.Header.Set("X-Saga-Shell", ownedShell.ShellVersion)
					}
				}
				recorder := httptest.NewRecorder()
				(&app{template: serverTemplate(t)}).renderPage(recorder, req, data, "failure")
				expected.Write(recorder.Body.Bytes())
			}
			if !bytes.Equal(result.Body, expected.Bytes()) {
				t.Fatalf("%+v %s differs from native composition (got %d expected %d)", args, rep, len(result.Body), expected.Len())
			}
		}
	}
	// Described owned input remains usable after source files and caller objects go.
	args := PlanPageArgs{Plan: "work", Section: "walkthrough"}
	spec, _ := planPrepared(t, producer, args, RepresentationCore)
	before, err := producer.RenderSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	content, err := dataset.Content(PlanPageRequest(args))
	if err != nil {
		t.Fatal(err)
	}
	var owned planPageInputs
	if err := json.Unmarshal(content.raw, &owned); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(owned.Plan.Deck.Slides[0].Items[1].Selector, sources.Document.Plans[0].Deck.Slides[0].Items[1].Selector) {
		t.Fatal("saved region selector changed")
	}
	writeServerFile(t, filepath.Join(sources.Document.Root, "source.json"), `{"version":1,"width":800,"height":400,"elements":[]}`)
	next := mustPlanDataset(t, sources)
	nextSpec, _ := planPrepared(t, next.PageProducer(shell), args, RepresentationCore)
	if nextSpec.InputFingerprint == spec.InputFingerprint {
		t.Fatal("edited native diagram notes did not invalidate walkthrough")
	}

	sources.Document.Plans[0].Tasks[1].Essay = "mutated caller"
	if err := os.RemoveAll(sources.Document.Root); err != nil {
		t.Fatal(err)
	}
	after, err := producer.RenderSurface(context.Background(), spec)
	if err != nil || !bytes.Equal(before.Body, after.Body) {
		t.Fatalf("render retained source root: %v", err)
	}
	for _, want := range []string{"native note", "Unbound note", `/plans/work/visual/flow?saga_aspect=`, `data-plan-task-row="future"`, `Held by checkpoint Publication ready`, `data-plan-item="middle"`} {
		if !bytes.Contains(after.Body, []byte(want)) {
			t.Fatalf("missing %q", want)
		}
	}
}

type planCountingProducer struct {
	PageShellProducer
	renders *int
}

func (p planCountingProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	*p.renders++
	return p.PageShellProducer.RenderSurface(ctx, spec)
}

func TestPreparedPlanTaskNormalStoreSkipsProjection(t *testing.T) {
	sources := planSurfaceFixture(t)
	args := PlanPageArgs{Plan: "work", Section: "tasks", Task: "middle"}
	shell := PageShellData{SagaID: "app", SagaTitle: "Native fixture", ShellVersion: "stable"}
	renders := 0
	dataset := mustPlanDataset(t, sources)
	producer := planCountingProducer{dataset.PageProducer(shell), &renders}
	cacheDir := t.TempDir()
	owner := fragmentcache.CacheOwner{SagaRoot: t.TempDir()}
	store, err := fragmentcache.Open(cacheDir, owner)
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Producer: producer, Store: store}
	contextKey, err := surfaceContext("plan").Key()
	if err != nil {
		t.Fatal(err)
	}
	keys := map[Representation]fragmentcache.InputKey{}
	for _, request := range PageShellRepresentations(PlanPageRequest(args), PageStaticReadOnly) {
		spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, request)
		if err != nil {
			t.Fatal(err)
		}
		if renders != len(keys) {
			t.Fatal("Describe executed native projection")
		}
		result, err := p.PrepareSurface(context.Background(), spec)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.EnsurePersist(context.Background(), contextKey, result); err != nil {
			t.Fatal(err)
		}
		keys[request.Representation] = spec.InputFingerprint
	}
	if renders != 4 {
		t.Fatalf("native renders=%d", renders)
	}
	// Reopened normal store must hit without repeating native projection.
	changed := mustPlanDataset(t, sources)
	p.Producer = planCountingProducer{changed.PageProducer(shell), &renders}
	p.Store, err = fragmentcache.Open(cacheDir, owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, request := range PageShellRepresentations(PlanPageRequest(args), PageStaticReadOnly) {
		spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{OriginalSourceRepository: "different locator"}, request)
		if err != nil {
			t.Fatal(err)
		}
		if spec.InputFingerprint != keys[request.Representation] {
			t.Fatal("unchanged native Task inputs invalidated selected Task")
		}
		hit, err := p.PrepareSurface(context.Background(), spec)
		if err != nil || hit.Completion != SurfaceCompleted {
			t.Fatalf("normal store hit: %v", err)
		}
		if len(hit.Dependencies) != 1 || hit.Dependencies[0].LogicalPath != "/api/task-code" {
			t.Fatal("hit lost exact pinned Task-code dependency")
		}
	}
	if renders != 4 {
		t.Fatalf("reopened hit rerendered %d times", renders-4)
	}
	original := keys[RepresentationCore]
	// These changes alter actual surrounding native board or selected essay bytes.
	for _, edit := range []func(){
		func() { sources.Document.Plans[0].Tasks[0].Essay = "Changed embedded peer essay" },
		func() { sources.Document.Plans[0].Tasks[0].Title = "Changed surrounding label" },
		func() { sources.Document.Plans[0].Tasks[0].State = saga.TaskInProgress },
		func() { sources.Document.Plans[0].Tasks[1].Essay += "\nRelevant selected essay" },
		func() {
			sources.Stories["urn:change-saga:app:story:read"] = planStoryInfo{Target: "urn:change-saga:app:story:read", Title: "Changed story label", Feature: "reader"}
		},
	} {
		edit()
		next := mustPlanDataset(t, sources)
		spec, result := planPrepared(t, next.PageProducer(shell), args, RepresentationCore)
		if spec.InputFingerprint == original {
			t.Fatal("relevant native input did not invalidate key")
		}
		original = spec.InputFingerprint
		if len(result.Body) == 0 {
			t.Fatal("missing native bytes")
		}
	}
}

func TestPreparedPlanComparisonsAreExplicitAndViewScoped(t *testing.T) {
	sources := planSurfaceFixture(t)
	plan := sources.Document.Plans[0]
	plan.Reviews = []string{"missing-review"}
	missing := mustPlanDataset(t, sources)
	for _, section := range []string{"", "tasks", "walkthrough"} {
		if _, err := missing.Content(PlanPageRequest(PlanPageArgs{Plan: plan.ID, Section: section})); err == nil {
			t.Fatalf("%s manufactured empty comparison success", section)
		}
	}
	for _, args := range []PlanPageArgs{{Plan: plan.ID, Section: "assumptions"}, {Plan: plan.ID, Section: "tasks", Task: "middle"}, {}} {
		if _, err := missing.Content(PlanPageRequest(args)); err != nil {
			t.Fatalf("independent prose required comparison: %v", err)
		}
	}
	metadata := CapturePlanComparisonMetadata(sources.Document, plan, nil)
	sources.Comparisons = []PlanComparisonMetadata{metadata}
	dataset := mustPlanDataset(t, sources)
	shell := PageShellData{SagaID: "app", ShellVersion: "native"}
	oldOverview, overview := planPrepared(t, dataset.PageProducer(shell), PlanPageArgs{Plan: plan.ID}, RepresentationCore)
	if !bytes.Contains(overview.Body, []byte("missing-review")) {
		t.Fatal("native missing-review metadata omitted")
	}
	oldTasks, _ := planPrepared(t, dataset.PageProducer(shell), PlanPageArgs{Plan: plan.ID, Section: "tasks"}, RepresentationCore)
	// Task comparison rows are consumed only on the work-plan view.
	sources.Comparisons[0].Rows[0].Departures = []planDeparture{{Label: "A departure", Body: "An independent captured fact"}}
	next := mustPlanDataset(t, sources)
	nextOverview, _ := planPrepared(t, next.PageProducer(shell), PlanPageArgs{Plan: plan.ID}, RepresentationCore)
	nextTasks, taskBody := planPrepared(t, next.PageProducer(shell), PlanPageArgs{Plan: plan.ID, Section: "tasks"}, RepresentationCore)
	if oldOverview.InputFingerprint != nextOverview.InputFingerprint {
		t.Fatal("unconsumed comparison rows invalidated overview")
	}
	if oldTasks.InputFingerprint == nextTasks.InputFingerprint || !bytes.Contains(taskBody.Body, []byte("An independent captured fact")) {
		t.Fatal("consumed comparison rows did not invalidate work plan")
	}
	sources.Comparisons = []PlanComparisonMetadata{{PlanID: plan.ID, Failure: "native comparison is unavailable"}}
	if _, err := mustPlanDataset(t, sources).Content(PlanPageRequest(PlanPageArgs{Plan: plan.ID})); err == nil {
		t.Fatal("failed required comparison became immutable success")
	}
	sources.Comparisons = []PlanComparisonMetadata{{PlanID: plan.ID}}
	if _, err := mustPlanDataset(t, sources).Content(PlanPageRequest(PlanPageArgs{Plan: plan.ID})); err != nil {
		t.Fatal("explicit native empty projection confused with unavailable", err)
	}
}

func TestPreparedPlanFiniteSelectionsAndNotFound(t *testing.T) {
	sources := planSurfaceFixture(t)
	dataset := mustPlanDataset(t, sources)
	count := 0
	err := dataset.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(value CatalogSurface) error { count++; _, err := dataset.Content(value.Request); return err })
	if err != nil || count != 10 {
		t.Fatalf("finite catalog: %d %v", count, err)
	}
	sentinel := errors.New("stop")
	count = 0
	if err := dataset.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(CatalogSurface) error { count++; return sentinel }); !errors.Is(err, sentinel) || count != 1 {
		t.Fatal("catalog ignored yield stop")
	}
	for _, args := range []PlanPageArgs{{Plan: "absent"}, {Plan: "work", Section: "tasks", Task: "absent"}} {
		_, err := dataset.Content(PlanPageRequest(args))
		if !errors.Is(err, ErrPlanPageNotFound) || planPageErrorStatus(err) != http.StatusNotFound {
			t.Fatalf("unknown ID lost 404: %v", err)
		}
	}
	for _, args := range []PlanPageArgs{{Plan: "work", Section: "invented"}, {Task: "middle"}, {Plan: "../work"}, {Plan: "work", Task: "middle"}, {Plan: "work", ShowDelivered: true}} {
		if _, err := dataset.Content(PlanPageRequest(args)); err == nil {
			t.Fatalf("accepted unsupported %+v", args)
		}
	}
	content, err := dataset.Content(PlanPageRequest(PlanPageArgs{Plan: "work", Section: "walkthrough"}))
	if err != nil {
		t.Fatal(err)
	}
	reads, err := content.discoverPageReads(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(reads) != 2 {
		t.Fatalf("walkthrough should declare native slide + Task code: %d", len(reads))
	}
	for _, read := range reads {
		if _, err := read.canonical(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPreparedPlanCommittedCorpusPreservesEveryTaskAndHumanStatement(t *testing.T) {
	root, err := filepath.Abs("../../change.saga")
	if err != nil {
		t.Fatal(err)
	}
	document, validation, err := saga.LoadNarrative(root)
	if err != nil || !validation.Valid {
		t.Fatalf("committed corpus: %v %+v", err, validation.Issues)
	}
	plan := document.FindPlan("static-saga-views")
	if plan == nil {
		t.Fatal("missing corpus Plan")
	}
	if len(plan.Tasks) != 42 || len(plan.AssumptionRecords()) != 13 {
		t.Fatalf("expected complete corpus (42 Tasks,13 statements), got %d,%d", len(plan.Tasks), len(plan.AssumptionRecords()))
	}
	before, _ := json.Marshal(plan)
	sources := PlanPageSources{Document: &saga.Saga{Manifest: document.Manifest, Plans: []*saga.Plan{plan}}, Stories: loadPlanStories(root, document), SagaName: "change.saga"}
	for _, p := range sources.Document.Plans {
		sources.Comparisons = append(sources.Comparisons, CapturePlanComparisonMetadata(document, p, nil))
	}
	var dataset *PlanDataset
	selection := SnapshotSelection{SagaRoot: root, SagaRevision: "HEAD", Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/corpus.git"}}
	if err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		var err error
		dataset, err = CaptureSelectedPlans(ctx, selected, sources.Comparisons...)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	producer := dataset.PageProducer(PageShellData{SagaID: document.Manifest.ID, SagaTitle: document.Manifest.Title, ShellVersion: "corpus"})
	tasks := map[string]bool{}
	for _, args := range dataset.selections {
		if args.Plan != plan.ID {
			continue
		}
		content, err := dataset.Content(PlanPageRequest(args))
		if err != nil {
			t.Fatal(err)
		}
		if args.Task != "" {
			tasks[args.Task] = true
			var raw planPageInputs
			if err := json.Unmarshal(content.raw, &raw); err != nil {
				t.Fatal(err)
			}
			task := plan.FindTask(args.Task)
			if raw.Plan.FindTask(args.Task).Essay != task.Essay {
				t.Fatal("Task essay bytes changed")
			}
			_, body := planPrepared(t, producer, args, RepresentationCore)
			if !bytes.Contains(body.Body, []byte(`data-task="`+task.ID+`"`)) {
				t.Fatal("direct Task selection failed")
			}
		}
	}
	if len(tasks) != 42 {
		t.Fatalf("catalog hid Tasks: %d", len(tasks))
	}
	var preparedTaskRoutes int
	catalog := PageShellCatalog{Pages: dataset, Capability: PageStaticReadOnly}
	if err := catalog.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(value CatalogSurface) error {
		args := value.Request.CanonicalArgs.(PageShellArgs).Page.CanonicalArgs.(PlanPageArgs)
		if args.Plan == plan.ID && args.Task != "" {
			preparedTaskRoutes++
		}
		return nil
	}); err != nil || preparedTaskRoutes != 42*4 {
		t.Fatalf("finite Task representations=%d: %v", preparedTaskRoutes, err)
	}
	content, err := dataset.Content(PlanPageRequest(PlanPageArgs{Plan: plan.ID, Section: "assumptions"}))
	if err != nil {
		t.Fatal(err)
	}
	var raw planPageInputs
	if err := json.Unmarshal(content.raw, &raw); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(raw.Plan.Assumptions, plan.Assumptions) {
		t.Fatal("human statements/provenance/state were not byte-preserved")
	}
	if !reflect.DeepEqual(raw.Plan.Phases, plan.Phases) {
		t.Fatal("true checkpoint state changed")
	}
	for _, phase := range raw.Plan.Phases {
		if phase.ID == "local-ready" && !phase.CheckpointPassed() {
			t.Fatal("lost human local-ready pass")
		}
		if phase.ID == "publication-ready" && phase.CheckpointPassed() {
			t.Fatal("invented publication-ready pass")
		}
	}

	_, body := planPrepared(t, producer, PlanPageArgs{Plan: plan.ID, Section: "assumptions"}, RepresentationCore)
	for _, record := range plan.AssumptionRecords() {
		if record.Status != "unverified" {
			t.Fatal("unexpected assessed corpus")
		}
		if !bytes.Contains(body.Body, []byte(html.EscapeString(record.Statement))) {
			t.Fatalf("missing human wording %s", record.ID)
		}
	}
	_, board := planPrepared(t, producer, PlanPageArgs{Plan: plan.ID, Section: "tasks"}, RepresentationCore)
	for _, task := range plan.Tasks {
		if !bytes.Contains(board.Body, []byte(`data-plan-node="task:`+task.ID+`"`)) {
			t.Fatalf("gated Task hidden: %s", task.ID)
		}
	}
	_, walkthrough := planPrepared(t, producer, PlanPageArgs{Plan: plan.ID, Section: "walkthrough"}, RepresentationCore)
	for _, slide := range plan.Deck.Slides {
		if !bytes.Contains(walkthrough.Body, []byte(planHref(plan.ID)+"/visual/"+slide.ID)) {
			t.Fatalf("missing slide %s", slide.ID)
		}
	}
	after, _ := json.Marshal(plan)
	if !bytes.Equal(before, after) {
		t.Fatal("capture/render changed authored Plan state")
	}
}

func TestPreparedPlanSelectedCaptureOutlivesRootAndIgnoresSourceChanges(t *testing.T) {
	document, _, _ := narrativeInputFixture(t)
	repo := filepath.Dir(document.Root)
	serverGit(t, repo, "init", "-q", "-b", "main")
	serverGit(t, repo, "config", "user.name", "Plan capture")
	serverGit(t, repo, "config", "user.email", "plan@example.test")
	addServerPlan(t, document.Root, "work")
	addServerTask(t, document.Root, "work", "first", "urn:change-saga:capture:story:missing")
	writeServerFile(t, filepath.Join(repo, "source.txt"), "selected source")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "selected Plan")
	selection := SnapshotSelection{SagaRoot: document.Root, SagaRevision: "HEAD", Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/app.git"}}
	var dataset *PlanDataset
	var borrowed string
	capture := func(ctx context.Context, selected SelectedSnapshot) error {
		borrowed = selected.SagaRoot
		// An independent prose capture must not need source comparisons or resolvers.
		selected.SourceRoot = "/unavailable-source-root"
		selected.View.CodeResolver = nil
		var err error
		dataset, err = CaptureSelectedPlans(ctx, selected)
		return err
	}
	if err := ReadSelectedSnapshot(context.Background(), selection, capture); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(borrowed); !os.IsNotExist(err) {
		t.Fatal("selected root was not cleaned")
	}
	args := PlanPageArgs{Plan: "work", Section: "tasks", Task: "first"}
	shell := PageShellData{SagaID: "capture", ShellVersion: "selected"}
	oldSpec, oldBody := planPrepared(t, dataset.PageProducer(shell), args, RepresentationCore)
	if !bytes.Contains(oldBody.Body, []byte("Task first")) {
		t.Fatal("post-cleanup native Task render failed")
	}
	writeServerFile(t, filepath.Join(repo, "source.txt"), "unrelated source update")
	serverGit(t, repo, "add", "source.txt")
	serverGit(t, repo, "commit", "-qm", "source only")
	if err := ReadSelectedSnapshot(context.Background(), selection, capture); err != nil {
		t.Fatal(err)
	}
	nextSpec, nextBody := planPrepared(t, dataset.PageProducer(shell), args, RepresentationCore)
	if oldSpec.InputFingerprint != nextSpec.InputFingerprint || !bytes.Equal(oldBody.Body, nextBody.Body) {
		t.Fatal("unrelated source commit invalidated independent Plan prose")
	}
}

func TestPreparedPlanSelectedModelOwnsExactCurrentAndSavedPins(t *testing.T) {
	root, repo := termSaga(t)
	pins, err := testfixture.WriteERDWhiteboardFixture(context.Background(), root, repo)
	if err != nil {
		t.Fatal(err)
	}
	addServerPlan(t, root, "baseline")
	document, _, err := saga.LoadNarrative(root)
	if err != nil {
		t.Fatal(err)
	}
	plan := document.FindPlan("baseline")
	pin := pins["local-edit"]
	model := diagram.New()
	model.Elements = []diagram.Element{{ID: "entity", Kind: "node", Shape: "rect", Label: "Display label is not identity", X: 20, Y: 20, Width: 400, Height: 160, Style: "normal", Source: &diagram.SourceReference{Target: pin.Target, Revision: pin.Revision}}}
	plan.DataModel = &saga.PlanDataModel{Summary: "Read the exact assessed baseline.", Changes: []saga.PlanDataRelationChange{}, Diagram: &model}
	writeServerJSON(t, filepath.Join(plan.Directory, saga.PlanManifestName), plan.PlanManifest)
	commitServerDocumentation(t, root)
	original := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	selection := SnapshotSelection{SagaRoot: root, SagaRevision: original, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/model.git"}}
	capture := func() (PlanPageContent, *PlanDataset) {
		t.Helper()
		var dataset *PlanDataset
		var borrowed string
		err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
			borrowed = selected.SagaRoot
			var err error
			dataset, err = CaptureSelectedPlans(ctx, selected)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(borrowed); !os.IsNotExist(err) {
			t.Fatal("borrowed model root survived")
		}
		content, err := dataset.Content(PlanPageRequest(PlanPageArgs{Plan: "baseline", Section: "data-model"}))
		if err != nil {
			t.Fatal(err)
		}
		return content, dataset
	}
	first, dataset := capture()
	var raw planPageInputs
	if err := json.Unmarshal(first.raw, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw.ModelSources) != 1 || raw.ModelSources[0].View.Name != "Local edit" || raw.ModelSources[0].View.State != "current" || len(raw.ModelSources[0].View.ERD) != 1 {
		t.Fatalf("lost current native fields/pin navigation: %+v", raw.ModelSources)
	}
	shell := PageShellData{SagaID: "test", ShellVersion: "model"}
	spec, body := planPrepared(t, dataset.PageProducer(shell), PlanPageArgs{Plan: "baseline", Section: "data-model"}, RepresentationCore)
	for _, want := range []string{`data-plan-model-source-state="current"`, "focus=local%2Flocal-edit", "View assessed definition", pin.Revision} {
		if !bytes.Contains(body.Body, []byte(want)) {
			t.Fatalf("missing exact model metadata %q", want)
		}
	}
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	definition := inventory.Pinned(pin).TechnicalDefinition
	definition.Name = "New current definition"
	resolver, err := coderesolve.New(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	defer resolver.Close()
	if _, err := requirements.WriteTechnicalRevision(context.Background(), root, "test", requirements.TechnicalWrite{Kind: requirements.KindDataEntity, ID: "local-edit", RevisionID: "later", Parents: []string{pin.Revision}, Definition: definition, Repository: document.Manifest.Source.Repository, Resolver: resolver}); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	// Original selected model is independent of current files and future history.
	again, _ := capture()
	if !bytes.Equal(first.raw, again.raw) {
		t.Fatal("future current entity changed original selected model")
	}
	selection.SagaRevision = "HEAD"
	next, nextDataset := capture()
	var nextRaw planPageInputs
	if err := json.Unmarshal(next.raw, &nextRaw); err != nil {
		t.Fatal(err)
	}
	if nextRaw.ModelSources[0].View.State != "stale" || nextRaw.ModelSources[0].View.Name != "Local edit" {
		t.Fatalf("saved baseline substituted current value: %+v", nextRaw.ModelSources[0])
	}
	nextSpec, nextBody := planPrepared(t, nextDataset.PageProducer(shell), PlanPageArgs{Plan: "baseline", Section: "data-model"}, RepresentationCore)
	if spec.InputFingerprint == nextSpec.InputFingerprint || !bytes.Contains(nextBody.Body, []byte(`data-plan-model-source-state="stale"`)) {
		t.Fatal("relevant current metadata did not invalidate model")
	}
}

func TestPreparedPlanMissingModelMetadataDoesNotBlockIndependentEssays(t *testing.T) {
	sources := planSurfaceFixture(t)
	source := diagram.SourceReference{Target: "urn:change-saga:app:data-entity:missing", Revision: "sha256:" + strings.Repeat("a", 64)}
	sources.Document.Plans[0].DataModel.Diagram.Elements[0].Source = &source
	dataset := mustPlanDataset(t, sources)
	if _, err := dataset.Content(PlanPageRequest(PlanPageArgs{Plan: "work", Section: "data-model"})); err == nil {
		t.Fatal("absent model metadata became immutable success")
	}
	for _, args := range []PlanPageArgs{{Plan: "work"}, {Plan: "work", Section: "tasks", Task: "middle"}, {Plan: "work", Section: "assumptions"}} {
		if _, err := dataset.Content(PlanPageRequest(args)); err != nil {
			t.Fatalf("independent prose required model metadata: %v", err)
		}
	}
	sources.ModelSources = []PlanModelMetadata{{PlanID: "work", Sources: []PlanModelSourceMetadata{{Source: source, View: planModelSourceView{Target: source.Target, Digest: source.Revision, Name: source.Target, State: "unresolved", Note: "The exact assessed baseline is unavailable. Nothing was substituted."}}}}}
	diagnostic := mustPlanDataset(t, sources)
	_, body := planPrepared(t, diagnostic.PageProducer(PageShellData{SagaID: "app", ShellVersion: "model"}), PlanPageArgs{Plan: "work", Section: "data-model"}, RepresentationCore)
	if !bytes.Contains(body.Body, []byte(`data-plan-model-source-state="unresolved"`)) {
		t.Fatal("native unresolved metadata was hidden")
	}
}

func TestPreparedPlanSelectedTaskDeclaresEveryPeerCodeDrawer(t *testing.T) {
	sources := planSurfaceFixture(t)
	plan := sources.Document.Plans[0]
	plan.Tasks[0].Code = append([]coderef.Reference{}, plan.Tasks[1].Code...)
	plan.Tasks[0].Code[0].Note = "Peer exact source"
	args := PlanPageArgs{Plan: plan.ID, Section: "tasks", Task: "middle"}
	shell := PageShellData{SagaID: "app", ShellVersion: "code"}
	first := mustPlanDataset(t, sources)
	spec, body := planPrepared(t, first.PageProducer(shell), args, RepresentationCore)
	owners := map[string]bool{}
	for _, read := range body.Dependencies {
		if read.Kind == SurfacePinnedCode {
			owners[read.CanonicalArgs.(PinnedCodeArgs).Task] = true
		}
	}
	if len(owners) != 2 || !owners["first"] || !owners["middle"] {
		t.Fatalf("embedded code owners were not declared: %+v", owners)
	}
	if !bytes.Contains(body.Body, []byte("Peer exact source")) {
		t.Fatal("native peer code row was hidden")
	}
	// A source pin edit changes the independent drawer capture, not its page
	// label. A displayed note edit changes the native page's input bytes.
	plan.Tasks[0].Code[0].Commit = strings.Repeat("c", 40)
	plan.Tasks[0].Code[0].Digest = "sha256:" + strings.Repeat("d", 64)
	repinned := mustPlanDataset(t, sources)
	nextSpec, nextBody := planPrepared(t, repinned.PageProducer(shell), args, RepresentationCore)
	if spec.InputFingerprint != nextSpec.InputFingerprint || !bytes.Equal(body.Body, nextBody.Body) {
		t.Fatal("unrendered source pin invalidated page bytes")
	}
	plan.Tasks[0].Code[0].Note = "Changed peer label"
	changed := mustPlanDataset(t, sources)
	changedSpec, changedBody := planPrepared(t, changed.PageProducer(shell), args, RepresentationCore)
	if spec.InputFingerprint == changedSpec.InputFingerprint || !bytes.Contains(changedBody.Body, []byte("Changed peer label")) {
		t.Fatal("rendered peer reference label did not invalidate page")
	}
}
