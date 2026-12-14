package server

import (
	"fmt"
	"html"
	"html/template"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// plansIndexPath is the Plans side's own page: what the team intends to do.
const plansIndexPath = "/plans"

func planHref(id string) string { return plansIndexPath + "/" + url.PathEscape(id) }

func taskHref(planID, taskID string) string {
	return planHref(planID) + "/tasks/" + url.PathEscape(taskID)
}

// plansDirectory is the Plans page's table. A delivered Plan is set aside the
// way a merged review is: hidden until a reader searches or asks for it.
func plansDirectory(document *saga.Saga, stories planStories, query string, showDelivered bool) *directoryView {
	view := &directoryView{
		ID: "plans", Title: "Plans", Action: plansIndexPath,
		Label: "Filter plans", Noun: "plan", Nouns: "plans",
		ArchivedNoun: "delivered", ShowArchived: showDelivered,
		Columns: []directoryColumn{
			{Title: "Plan", Wide: true}, {Title: "Touches"}, {Title: "Tasks done"}, {Title: "Reviews"}, {Title: "State"},
		},
		Empty:   "No plans yet.",
		Command: "change-saga plan create",
	}
	for _, plan := range document.Plans {
		done := 0
		for _, task := range plan.Tasks {
			if task.State == saga.TaskDone {
				done++
			}
		}
		state := "open"
		if plan.Delivered() {
			state = "delivered"
		}
		reviews := gapCell("none yet")
		if len(plan.Reviews) > 0 {
			reviews = textCell(strings.Join(plan.Reviews, ", "))
		}
		view.addRow(directoryRow{Key: plan.ID, Archived: plan.Delivered(), Cells: []directoryCell{
			{Text: plan.Title, Href: planHref(plan.ID), Note: plan.ID, Target: plan.Target},
			textCell(stories.touches(plan)),
			textCell(strconv.Itoa(done) + " of " + strconv.Itoa(len(plan.Tasks))),
			reviews,
			textCell(state),
		}})
	}
	view.apply(query)
	return view
}

// planStoryInfo is what a Plan's pages show of one user story.
type planStoryInfo struct {
	Target, Title, Href, Feature, FeatureTitle, FeatureHref string
	// Open says the story is not retired, so a Plan could still cover it.
	Open bool
}

// planStories resolves story URNs to what a reader needs. A Task whose story was
// removed still reads: its URN shows, and health reports it.
type planStories map[string]planStoryInfo

func loadPlanStories(files *sagaFiles, document *saga.Saga) planStories {
	stories := planStories{}
	records, err := files.records(document.Manifest.ID)
	if err != nil {
		return stories
	}
	titles := map[string]string{}
	for _, feature := range document.Features {
		titles[feature.ID] = feature.Title
	}
	for _, story := range records.Stories {
		urn := "urn:change-saga:" + document.Manifest.ID + ":story:" + story.Identity.ID
		info := planStoryInfo{Target: urn, Title: story.Identity.ID, Href: "/requirements/" + story.Identity.ID, Feature: story.Feature, FeatureTitle: titles[story.Feature], FeatureHref: featureHref(story.Feature),
			Open: story.CurrentLifecycle == nil || story.CurrentLifecycle.State != requirements.StateRetired}
		if story.CurrentRevision != nil && story.CurrentRevision.Title != "" {
			info.Title = story.CurrentRevision.Title
		}
		stories[urn] = info
	}
	return stories
}

func (stories planStories) info(urn string) planStoryInfo {
	if info, found := stories[urn]; found {
		return info
	}
	return planStoryInfo{Target: urn, Title: urn}
}

// touches says how far a Plan reaches, worked out from its Tasks.
func (stories planStories) touches(plan *saga.Plan) string {
	named := plan.PlanStories()
	features := map[string]bool{}
	for _, urn := range named {
		if feature := stories.info(urn).Feature; feature != "" {
			features[feature] = true
		}
	}
	return fmt.Sprintf("%d %s in %d %s", len(named), pluralWord(len(named), "story", "stories"), len(features), pluralWord(len(features), "feature", "features"))
}

func pluralWord(count int, one, many string) string {
	if count == 1 {
		return one
	}
	return many
}

func (a *app) planIndex(w http.ResponseWriter, r *http.Request) {
	document := a.loadReviewDocument(w)
	if document == nil {
		return
	}
	stories := loadPlanStories(a.sagaFiles(r.Context()), document)
	view := planIndexView{Directory: plansDirectory(document, stories, directoryQuery(r), directoryShowArchived(r))}
	a.inShell(w, r, "plan-index", view, reviewSurfaces{deckLabel: "Plans", title: "Plans"})
}

type planIndexView struct {
	Directory *directoryView
}

// taskStatus is how a Task reads: its state, or whether it could start now.
type taskStatus struct {
	Class, Word string
}

func statusOf(task *saga.Task, ready *planReadiness) taskStatus {
	switch {
	case task.State == saga.TaskDone:
		return taskStatus{"done", "Done"}
	case task.State == saga.TaskInProgress:
		return taskStatus{"working", "In progress"}
	case ready.can[task.ID]:
		return taskStatus{"ready", "Can start now"}
	}
	if checkpoint := ready.held[task.ID]; checkpoint != "" {
		return taskStatus{"waiting", "Held by checkpoint " + checkpoint}
	}
	return taskStatus{"waiting", "Waiting"}
}

type planTaskLink struct {
	ID, Title, Href string
	Assumptions     []planAssumptionLink
	Status          taskStatus
}

type planReadiness struct {
	can  map[string]bool
	held map[string]string
}

func planReady(plan *saga.Plan) *planReadiness {
	ready := &planReadiness{can: map[string]bool{}}
	readyNow, held := saga.TasksReadyNow(plan.Phases, plan.Manifests())
	for _, task := range readyNow {
		ready.can[task.ID] = true
	}
	ready.held = held
	return ready
}

func taskLink(plan *saga.Plan, task *saga.Task, ready *planReadiness) planTaskLink {
	return planTaskLink{ID: task.ID, Title: task.Title, Href: taskHref(plan.ID, task.ID), Status: statusOf(task, ready), Assumptions: planTaskAssumptions(plan, task.ID)}
}

type planPhaseTasks struct {
	Title string
	Tasks []planTaskRow
}

type planTaskRow struct {
	planTaskLink
	Summary  string
	Phase    string
	Story    planStoryInfo
	HasStory bool
	Sizing   string
	Unsized  bool
	Chain    []planTaskLink
	Depends  []planTaskLink
	Unblocks []planTaskLink
	Code     []taskCodeRow
	Slides   []planLink
	// Essay is only filled for a Task's own slide-out; see planTaskBoardFor.
	Essay template.HTML
}

type planReviewSlide struct {
	Review, Slide, Href string
}

// planComparisonRow is one Task beside what the Reviews did about it. It only
// reports: a person judges whether the work matches.
type planComparisonRow struct {
	Task       planTaskLink
	Delivered  []planReviewSlide
	Departures []planDeparture
}

type planDeparture struct {
	Review, Slide, Label, Body, Href string
}

type planReviewLink struct {
	ID, Title, Href string
	Merged          bool
	Missing         bool
}

type planDeckSlide struct {
	Section      string
	Slide        *saga.Slide
	DOMID        string
	Front        overviewSlideView
	VisualURL    string
	Interactive  bool
	Paper        bool
	Tasks        []planTaskRow
	Done         int
	Stories      []planStoryInfo
	Callouts     []*saga.Item
	ElementNotes []elementNoteView
	// Items are what a reader can select on the slide.
	Items []planItemView
}

// planItemView is an Item that selects a place on a slide and names a Task or a
// story. It takes the landmark markup a review's Item does, so it highlights and
// opens over the sandboxed frame the same way; what opens is the node's slide-out.
type planItemView struct {
	Item   *saga.Item
	DOMID  string
	Region *saga.LandmarkRegion
	Note   template.HTML
	// Drawer and DrawerTitle name the slide-out the Item opens.
	Drawer, DrawerTitle, Icon, Action string
	// TaskState is the named Task's state class; a story has none.
	TaskState string
	// Story is the URN of a named story, which needs a slide-out on this page.
	Story string
}

func (v planItemView) Popover() notePopoverView {
	return notePopoverView{Label: v.Item.Label, Note: v.Note}
}

func planTaskDrawer(taskID string) string { return "plan-node-task-" + taskID }

func planStoryDrawer(urn string) string { return "plan-node-story-" + domID(urn) }

type planPageView struct {
	LiveURL, LiveETag  string
	LiveOn             bool
	Plan               *saga.Plan
	Overview           *deckOverviewView
	Saga               *saga.Saga
	Slides             []planDeckSlide
	Ready              []planTaskLink
	Unsized            []planTaskLink
	Done, All          int
	Touches            string
	Reviews            []planReviewLink
	Comparison         []planComparisonRow
	Unplanned          []planReviewSlide
	Prototypes         []planLink
	TaskBoard          *planTaskBoard
	Navigation         []planSectionView
	LegacyAnchors      string
	Model              *planModelView
	InitialAssumptions []planAssumptionView
	OutcomeAssumptions []planAssumptionView
	AssumptionWarnings []planAssumptionLink
}

type planLink struct {
	Title, Href string
}

// planSectionView describes a stable sidebar destination within a Plan.
type planSectionView struct {
	Title, Href, Icon string
	Current           bool
}

func planSections(planID, current string) []planSectionView {
	base := planHref(planID)
	return []planSectionView{
		{Title: "Overview", Href: base, Icon: "list", Current: current == "overview"},
		{Title: "Assumptions & Expectations", Href: base + "/assumptions", Icon: "list", Current: current == "assumptions"},
		{Title: "Data Model", Href: base + "/data-model", Icon: "split", Current: current == "data-model"},
		{Title: "Walkthrough", Href: base + "/walkthrough", Icon: "list", Current: current == "walkthrough"},
		{Title: "Tasks & dependencies", Href: base + "/tasks", Icon: "split", Current: current == "tasks"},
	}
}

// planPageFor loads what every view of a Plan shows in its heading.
func (a *app) planPageFor(w http.ResponseWriter, r *http.Request) (*planPageView, planStories, *planReadiness) {
	return a.planPageForDocument(w, r, a.loadReviewDocument(w))
}

func (a *app) planPageForDocument(w http.ResponseWriter, r *http.Request, document *saga.Saga) (*planPageView, planStories, *planReadiness) {
	if document == nil {
		return nil, nil, nil
	}
	plan := document.FindPlan(r.PathValue("id"))
	if plan == nil || plan.Deck == nil {
		http.NotFound(w, r)
		return nil, nil, nil
	}
	stories := loadPlanStories(a.sagaFiles(r.Context()), document)
	ready := planReady(plan)
	view := &planPageView{Plan: plan, Saga: document, All: len(plan.Tasks), Touches: stories.touches(plan), Overview: planOverview(plan)}
	section := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, planHref(plan.ID)), "/")
	if section == "" {
		section = "overview"
	}
	view.Navigation = planSections(plan.ID, section)
	view.AssumptionWarnings = planRefutedAssumptions(plan)
	for _, task := range plan.Tasks {
		if task.State == saga.TaskDone {
			view.Done++
		}
		if ready.can[task.ID] {
			view.Ready = append(view.Ready, taskLink(plan, task, ready))
		}
		if task.Sizing == nil || !task.Sizing.WithinTwoDays {
			view.Unsized = append(view.Unsized, taskLink(plan, task, ready))
		}
	}
	return view, stories, ready
}

// planPage opens the essay; the walkthrough has its own sidebar destination.
func (a *app) planPage(w http.ResponseWriter, r *http.Request) {
	view, _, ready := a.planPageFor(w, r)
	if view == nil {
		return
	}
	anchors := []string{}
	for _, slide := range view.Plan.Deck.Slides {
		anchors = append(anchors, domID(slide.Target))
		for _, item := range slide.Items {
			anchors = append(anchors, domID(item.Target))
		}
	}
	view.LegacyAnchors = strings.Join(anchors, " ")
	view.Reviews, _, _ = a.planComparison(r, view.Saga, view.Plan, ready)
	for _, prototype := range view.Plan.Prototypes {
		id := prototype[strings.LastIndex(prototype, ":")+1:]
		view.Prototypes = append(view.Prototypes, planLink{Title: id, Href: "/prototypes/" + url.PathEscape(id)})
	}
	planEssayLinks(view.Overview, view.Plan.ID)
	a.inShell(w, r, "plan-overview", view, reviewSurfaces{deckLabel: "Plan", title: view.Plan.Title})
}

func (a *app) planDataModelPage(w http.ResponseWriter, r *http.Request) {
	document := a.fullDocument(r.Context())
	if document == nil {
		http.Error(w, "The saga could not be loaded. Run change-saga validate for details.", http.StatusInternalServerError)
		return
	}
	view, _, _ := a.planPageForDocument(w, r, document)
	if view == nil {
		return
	}
	resolver := a.planModelSources(r, view.Plan, view.Saga.Manifest.ID)
	var model *planModelView
	var err error
	if resolver == nil {
		model, err = makePlanModelView(view.Plan)
	} else {
		model, err = makePlanModelView(view.Plan, resolver)
	}
	if err != nil {
		http.Error(w, "The Plan Data Model could not be opened: "+err.Error(), http.StatusInternalServerError)
		return
	}
	view.Model = model
	a.inShell(w, r, "plan-data-model", view, reviewSurfaces{deckLabel: "Plan", title: view.Plan.Title + " data model"})
}

func (a *app) planWalkthroughPage(w http.ResponseWriter, r *http.Request) {
	view, stories, ready := a.planPageFor(w, r)
	if view == nil {
		return
	}
	view.Slides = planSlides(view.Plan, stories, ready)
	view.TaskBoard = planTaskBoardFor(view.Plan, stories, ready, nil)
	// A slide can name a story no Task reaches; it still opens the board's way.
	reached := map[string]bool{}
	for _, node := range view.TaskBoard.Stories {
		reached[node.Story.Target] = true
	}
	for _, slide := range view.Slides {
		for _, item := range slide.Items {
			if item.Story != "" && !reached[item.Story] {
				reached[item.Story] = true
				view.TaskBoard.Stories = append(view.TaskBoard.Stories, planStoryNode{Story: stories.info(item.Story), DrawerID: item.Drawer})
			}
		}
	}
	for _, prototype := range view.Plan.Prototypes {
		id := prototype[strings.LastIndex(prototype, ":")+1:]
		view.Prototypes = append(view.Prototypes, planLink{Title: id, Href: "/prototypes/" + url.PathEscape(id)})
	}
	view.Reviews, _, _ = a.planComparison(r, view.Saga, view.Plan, ready)
	a.inShell(w, r, "plan-page", view, reviewSurfaces{deckLabel: "Walkthrough", title: view.Plan.Title, reviewDeck: len(view.Slides) > 0})
}

// planTasksPage is the whiteboard of a Plan's Tasks ending at its stories.
func (a *app) planTasksPage(w http.ResponseWriter, r *http.Request) {
	// Ordinary navigation uses the native page read, without an additional full
	// freshness walk. Live obtains its first validator from its own canonical
	// response, fingerprinted before that response loads the Plan.
	view := a.planTasksView(w, r, "")
	if view == nil {
		return
	}
	a.inShell(w, r, "plan-tasks", view, reviewSurfaces{deckLabel: "Plan", title: view.Plan.Title + " work plan"})
}

func planOverview(plan *saga.Plan) *deckOverviewView {
	return makeDeckOverviewWithVisualURL(plan.Deck, func(slide *saga.Slide) string {
		return planHref(plan.ID) + "/visual/" + url.PathEscape(slide.ID)
	})
}

func planSlides(plan *saga.Plan, stories planStories, ready *planReadiness) []planDeckSlide {
	var sections deckSections
	rows := planTaskRows(plan, stories, ready)
	slides := make([]planDeckSlide, 0, len(plan.Deck.Slides))
	for _, slide := range plan.Deck.Slides {
		row := planDeckSlide{
			Section: sections.next(&slide.SlideManifest), Slide: slide, DOMID: domID(slide.Target),
			Front:       overviewSlideView{Title: slide.Title, Bullets: slide.FrontBullets()},
			VisualURL:   planHref(plan.ID) + "/visual/" + url.PathEscape(slide.ID),
			Interactive: slide.MediaType == "text/html" || slide.MediaType == "image/svg+xml",
			Paper:       visualPaper(slide.MediaType, slide.Directory, slide.Entrypoint),
		}
		if slide.MediaType == "image/svg+xml" {
			if data, err := os.ReadFile(filepath.Join(slide.Directory, filepath.FromSlash(slide.Entrypoint))); err == nil {
				if aspect := svgAspectRatio(string(data)); aspect != "" {
					row.VisualURL += "?saga_aspect=" + aspect
				}
			}
		}
		notes := loadSlideNotes(slide.Directory, slide.Diagram, row.DOMID)
		bound := map[string]bool{}
		seenTasks := map[string]bool{}
		for _, item := range slide.Items {
			if item.Kind == "callout" {
				row.Callouts = append(row.Callouts, item)
			}
			if item.Record == "" {
				continue
			}
			selectable := planItemView{Item: item, DOMID: domID(item.Target), Region: item.Hotspot}
			if selectable.Region == nil && item.Selector.Type == "region" {
				selectable.Region = &saga.LandmarkRegion{X: item.Selector.X, Y: item.Selector.Y, Width: item.Selector.Width, Height: item.Selector.Height}
			}
			if task := plan.FindTask(item.Record); task != nil {
				if !seenTasks[task.ID] {
					row.Tasks = append(row.Tasks, rows[task.ID])
					seenTasks[task.ID] = true
					if task.State == saga.TaskDone {
						row.Done++
					}
				}
				status := statusOf(task, ready)
				selectable.Drawer, selectable.DrawerTitle, selectable.Icon = planTaskDrawer(task.ID), "Task", "list"
				selectable.Action, selectable.TaskState = "Open task: "+task.Title+". "+status.Word, status.Class
			} else if saga.PlanIDOf(item.Record) == "" {
				info := stories.info(item.Record)
				row.Stories = append(row.Stories, info)
				selectable.Drawer, selectable.DrawerTitle, selectable.Icon = planStoryDrawer(item.Record), "User story", "story"
				selectable.Action, selectable.Story = "Open user story: "+info.Title, item.Record
			}
			// A callout keeps its place in the slide's list, and an Item that selects
			// nothing has no place to highlight.
			if selectable.Drawer == "" || item.Kind == "callout" || (selectable.Region == nil && item.Selector.Type != "element") {
				continue
			}
			if item.Selector.Type == "element" {
				selectable.Note, bound[item.Selector.ElementID] = notes.html[item.Selector.ElementID], true
			}
			row.Items = append(row.Items, selectable)
		}
		row.ElementNotes = notes.unbound(bound)
		slides = append(slides, row)
	}
	return slides
}

// planTaskRows is everything a reader needs about each Task: where it stands,
// what it needs, what it unblocks, and how it reaches a story.
func planTaskRows(plan *saga.Plan, stories planStories, ready *planReadiness) map[string]planTaskRow {
	unblocks := saga.TaskUnblocks(plan.Manifests())
	titles := map[string]string{}
	for _, phase := range plan.Phases {
		titles[phase.ID] = phase.Title
	}
	rows := make(map[string]planTaskRow, len(plan.Tasks))
	for _, task := range plan.Tasks {
		value := planTaskRow{planTaskLink: taskLink(plan, task, ready), Summary: task.Summary, Phase: titles[task.Phase], Code: taskCodeRows(plan, task), Slides: planTaskSlides(plan, task.Target)}
		chain := taskStoryChain(plan, task)
		if last := chain[len(chain)-1]; last.Story != "" {
			value.Story, value.HasStory = stories.info(last.Story), true
		}
		for _, step := range chain[1:] {
			value.Chain = append(value.Chain, taskLink(plan, step, ready))
		}
		for _, id := range task.DependsOn {
			if dependency := plan.FindTask(id); dependency != nil {
				value.Depends = append(value.Depends, taskLink(plan, dependency, ready))
			}
		}
		for _, id := range unblocks[task.ID] {
			if dependent := plan.FindTask(id); dependent != nil {
				value.Unblocks = append(value.Unblocks, taskLink(plan, dependent, ready))
			}
		}
		switch {
		case task.Sizing == nil:
			value.Sizing, value.Unsized = "Not sized yet", true
		case task.Sizing.WithinTwoDays:
			value.Sizing = "2 days or less"
		default:
			value.Sizing, value.Unsized = "Judged larger", true
		}
		rows[task.ID] = value
	}
	return rows
}

// Walkthrough links are derived from the same Item records that expose Tasks
// on slides. Several elements can name one Task without duplicating a backlink.
func planTaskSlides(plan *saga.Plan, target string) []planLink {
	links := []planLink{}
	if plan.Deck != nil {
		for _, slide := range plan.Deck.Slides {
			for _, item := range slide.Items {
				if item.Record == target {
					links = append(links, planLink{Title: slide.Title, Href: planHref(plan.ID) + "/walkthrough#" + domID(slide.Target)})
					break
				}
			}
		}
	}
	return links
}

// planPhases orders rows by phase. A Task with no phase is listed last.
func planPhases(plan *saga.Plan, rows map[string]planTaskRow) []planPhaseTasks {
	phases := []planPhaseTasks{}
	placed := map[string]bool{}
	for _, phase := range plan.Phases {
		group := planPhaseTasks{Title: phase.Title}
		for _, task := range plan.Tasks {
			if row, found := rows[task.ID]; found && task.Phase == phase.ID {
				group.Tasks = append(group.Tasks, row)
				placed[task.ID] = true
			}
		}
		phases = append(phases, group)
	}
	rest := planPhaseTasks{Title: "No phase"}
	for _, task := range plan.Tasks {
		if row, found := rows[task.ID]; found && !placed[task.ID] {
			rest.Tasks = append(rest.Tasks, row)
		}
	}
	if len(rest.Tasks) > 0 {
		phases = append(phases, rest)
	}
	return phases
}

func (a *app) planComparison(r *http.Request, document *saga.Saga, plan *saga.Plan, ready *planReadiness) ([]planReviewLink, []planComparisonRow, []planReviewSlide) {
	reviews := []planReviewLink{}
	rows := make([]planComparisonRow, 0, len(plan.Tasks))
	byTask := map[string]*planComparisonRow{}
	for _, task := range plan.Tasks {
		rows = append(rows, planComparisonRow{Task: taskLink(plan, task, ready)})
	}
	for index := range rows {
		byTask[plan.FindTask(rows[index].Task.ID).Target] = &rows[index]
	}
	unplanned := []planReviewSlide{}
	merged := a.mergedReviews(r.Context(), document, a.sagaFiles(r.Context()).fingerprint)
	for _, id := range plan.Reviews {
		review := document.FindReview(id)
		if review == nil {
			reviews = append(reviews, planReviewLink{ID: id, Title: id, Missing: true})
			continue
		}
		reviews = append(reviews, planReviewLink{ID: id, Title: reviewNavTitle(review), Href: reviewHref(id), Merged: merged[id] || review.Merged != nil})
		if review.Deck == nil {
			continue
		}
		for _, slide := range review.Deck.Slides {
			named := false
			for _, item := range slide.Items {
				row := byTask[item.Record]
				if row == nil {
					continue
				}
				named = true
				href := reviewHref(id) + "#" + domID(slide.Target)
				if item.Kind == "callout" {
					row.Departures = append(row.Departures, planDeparture{Review: id, Slide: slide.Title, Label: item.Label, Body: item.Body, Href: href})
				} else {
					row.Delivered = append(row.Delivered, planReviewSlide{Review: id, Slide: slide.Title, Href: href})
				}
			}
			if !named {
				unplanned = append(unplanned, planReviewSlide{Review: id, Slide: slide.Title, Href: reviewHref(id) + "#" + domID(slide.Target)})
			}
		}
	}
	return reviews, rows, unplanned
}

// planGraph draws a Plan's Tasks, one column per step of dependencies, so a
// column's Tasks could run at the same time. It is drawn on the server, so it
// reads with no script; each Task links to its page.
// planStoryNode is a story on the Tasks whiteboard: the Tasks it takes,
// counting every Task that unblocks one naming it.
type planStoryNode struct {
	Story     planStoryInfo
	DrawerID  string
	Done, All int
	Phases    []planPhaseTasks
}

// planFeatureStories is a feature this Plan reaches, its stories with Tasks, and
// those no Task reaches.
type planFeatureStories struct {
	Feature, Href string
	Covered, All  int
	Missing       []planStoryInfo
	Stories       []planStoryNode
}

type planTaskBoard struct {
	Board   template.HTML
	Tasks   []planTaskRow
	Stories []planStoryNode
	Gaps    []planFeatureStories
	Href    string
}

// wrapWords breaks a title into at most lines lines of about width characters.
func wrapWords(title string, width, lines int) []string {
	out := []string{}
	current := ""
	for _, word := range strings.Fields(title) {
		switch {
		case current == "":
			current = word
		case len([]rune(current))+1+len([]rune(word)) <= width:
			current += " " + word
		default:
			out = append(out, current)
			current = word
		}
	}
	if current != "" {
		out = append(out, current)
	}
	if len(out) > lines {
		out = out[:lines]
		out[lines-1] += "…"
	}
	return out
}

// planTaskBoardFor builds the full board. Given a Task, it highlights that
// Task and its dependencies without hiding the rest of the Plan.
func planTaskBoardFor(plan *saga.Plan, stories planStories, ready *planReadiness, selected *saga.Task) *planTaskBoard {
	rows := planTaskRows(plan, stories, ready)
	view := &planTaskBoard{Href: planHref(plan.ID) + "/tasks"}
	if selected != nil {
		view.Href = taskHref(plan.ID, selected.ID)
	}
	for _, task := range plan.Tasks {
		row := rows[task.ID]
		if task.Essay != "" {
			row.Essay = markdown(task.Essay)
		}
		view.Tasks = append(view.Tasks, row)
	}
	// The Tasks a story takes are those naming it, and all they depend on.
	needs := map[string]map[string]bool{}
	var collect func(story string, task *saga.Task)
	collect = func(story string, task *saga.Task) {
		if needs[story][task.ID] {
			return
		}
		needs[story][task.ID] = true
		for _, id := range task.DependsOn {
			if dependency := plan.FindTask(id); dependency != nil {
				collect(story, dependency)
			}
		}
	}
	for _, task := range plan.Tasks {
		if task.Story != "" {
			if needs[task.Story] == nil {
				needs[task.Story] = map[string]bool{}
			}
			collect(task.Story, task)
		}
	}
	for _, urn := range plan.PlanStories() {
		info := stories.info(urn)
		node := planStoryNode{Story: info, DrawerID: planStoryDrawer(urn)}
		required := map[string]planTaskRow{}
		for id := range needs[urn] {
			required[id] = rows[id]
			node.All++
			if plan.FindTask(id).State == saga.TaskDone {
				node.Done++
			}
		}
		for _, phase := range planPhases(plan, required) {
			if len(phase.Tasks) > 0 {
				node.Phases = append(node.Phases, phase)
			}
		}
		view.Stories = append(view.Stories, node)
	}
	sort.SliceStable(view.Stories, func(i, j int) bool { return view.Stories[i].Story.Title < view.Stories[j].Story.Title })

	reached := map[string]bool{}
	for _, node := range view.Stories {
		reached[node.Story.Target] = true
	}
	gaps := map[string]*planFeatureStories{}
	for _, node := range view.Stories {
		if node.Story.Feature == "" {
			continue
		}
		if gaps[node.Story.Feature] == nil {
			gaps[node.Story.Feature] = &planFeatureStories{Feature: node.Story.FeatureTitle, Href: node.Story.FeatureHref}
		}
		gaps[node.Story.Feature].Stories = append(gaps[node.Story.Feature].Stories, node)
	}
	for _, info := range stories {
		gap := gaps[info.Feature]
		if gap == nil || !info.Open {
			continue
		}
		gap.All++
		if reached[info.Target] {
			gap.Covered++
		} else {
			gap.Missing = append(gap.Missing, info)
		}
	}
	for _, gap := range gaps {
		sort.Slice(gap.Missing, func(i, j int) bool { return gap.Missing[i].Title < gap.Missing[j].Title })
		view.Gaps = append(view.Gaps, *gap)
	}
	sort.Slice(view.Gaps, func(i, j int) bool { return view.Gaps[i].Feature < view.Gaps[j].Feature })
	view.Board = planBoard(plan, view.Stories, ready, selected)
	return view
}

// planBoard draws the Tasks by phase, left to right, ending at the stories they
// lead to. Within a column, a node sits near what it depends on, so lines cross
// less. It is drawn here because its shape comes wholly from the records; nobody
// authors it.
func planBoard(plan *saga.Plan, stories []planStoryNode, ready *planReadiness, selected *saga.Task) template.HTML {
	if len(plan.Tasks) == 0 {
		return ""
	}
	// Selection highlights dependencies and outcomes while keeping every Task
	// visible, including independent work and work held by a checkpoint.
	path, onward := map[string]bool{}, map[string]bool{}
	drawingClass := "plan-board"
	if selected != nil {
		drawingClass += " plan-selecting"
		var before func(task *saga.Task)
		before = func(task *saga.Task) {
			for _, id := range task.DependsOn {
				if dependency := plan.FindTask(id); dependency != nil && !path["task:"+id] {
					path["task:"+id] = true
					before(dependency)
				}
			}
		}
		before(selected)
		unblocks := saga.TaskUnblocks(plan.Manifests())
		var after func(task *saga.Task)
		after = func(task *saga.Task) {
			if task.Story != "" {
				onward["story:"+task.Story] = true
			}
			for _, id := range unblocks[task.ID] {
				if dependent := plan.FindTask(id); dependent != nil && !onward["task:"+id] {
					onward["task:"+id] = true
					after(dependent)
				}
			}
		}
		after(selected)
	}
	tasks := plan.Tasks
	const (
		nodeWidth, nodeHeight = 232, 78
		gapX, gapY            = 96, 14
		margin, top           = 24, 74
		lineHeight            = 17
	)
	// Every phase and checkpoint stays visible; checkpoints never replace Tasks.
	type column struct {
		title string
		tasks []*saga.Task
		gate  *saga.PlanPhase
	}
	current := ""
	for _, phase := range plan.Phases {
		if phase.IsCheckpoint() && !phase.CheckpointPassed() {
			current = phase.ID
			break
		}
	}
	columns := []column{}
	placed := map[string]bool{}
	for _, phase := range plan.Phases {
		if phase.IsCheckpoint() {
			gate := phase
			columns = append(columns, column{title: "Checkpoint", gate: &gate})
			continue
		}
		group := column{title: phase.Title}
		for _, task := range tasks {
			if task.Phase == phase.ID {
				group.tasks = append(group.tasks, task)
				placed[task.ID] = true
			}
		}
		if len(group.tasks) > 0 {
			columns = append(columns, group)
		}
	}
	rest := column{title: "No phase"}
	for _, task := range tasks {
		if !placed[task.ID] {
			rest.tasks = append(rest.tasks, task)
		}
	}
	if len(rest.tasks) > 0 {
		columns = append(columns, rest)
	}
	type point struct{ x, y int }
	positions := map[string]point{}
	slot := func(index int) int { return top + index*(nodeHeight+gapY) }
	average := func(ids []string) float64 {
		total, count := 0.0, 0
		for _, id := range ids {
			if position, found := positions[id]; found {
				total += float64(position.y)
				count++
			}
		}
		if count == 0 {
			return float64(top)
		}
		return total / float64(count)
	}
	tallest := max(len(stories), 1)
	for x, group := range columns {
		if group.gate != nil {
			positions["checkpoint:"+group.gate.ID] = point{margin + x*(nodeWidth+gapX), slot(0)}
			continue
		}
		sort.SliceStable(group.tasks, func(i, j int) bool { return average(group.tasks[i].DependsOn) < average(group.tasks[j].DependsOn) })
		tallest = max(tallest, len(group.tasks))
		for y, task := range group.tasks {
			positions[task.ID] = point{margin + x*(nodeWidth+gapX), slot(y)}
		}
	}
	namedBy := map[string][]string{}
	for _, task := range tasks {
		if task.Story != "" {
			namedBy[task.Story] = append(namedBy[task.Story], task.ID)
		}
	}
	ordered := slices.Clone(stories)
	sort.SliceStable(ordered, func(i, j int) bool {
		return average(namedBy[ordered[i].Story.Target]) < average(namedBy[ordered[j].Story.Target])
	})
	storyX := margin + len(columns)*(nodeWidth+gapX)
	storyY := map[string]int{}
	for y, node := range ordered {
		storyY[node.Story.Target] = slot(y)
	}
	width := storyX + nodeWidth + margin
	if len(ordered) == 0 {
		width = storyX
	}
	height := slot(tallest) + margin

	selectedNode := ""
	if selected != nil {
		selectedNode = "task:" + selected.ID
	}
	mark := func(id string) string {
		switch {
		case id == selectedNode:
			return " plan-selected plan-path"
		case path[id]:
			return " plan-path"
		case onward[id]:
			return " plan-onward"
		}
		return ""
	}
	edgeMark := func(from, to string) string {
		switch {
		case selected == nil:
			return ""
		case to == selectedNode || path[to]:
			return " plan-path"
		case from == selectedNode || onward[from]:
			return " plan-onward"
		}
		return ""
	}

	var out strings.Builder
	fmt.Fprintf(&out, `<svg class="%s" data-plan-board-drawing role="group" aria-label="Tasks by phase, ending at the stories they lead to" viewBox="0 0 %d %d" xmlns="http://www.w3.org/2000/svg"><defs><marker id="plan-board-arrow" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0 0L8 4L0 8z" class="plan-board-head"/></marker></defs>`, drawingClass, width, height)
	heading := func(x int, title string) {
		class := "plan-board-band"
		if title == "User stories" {
			class += " plan-board-stories"
		}
		fmt.Fprintf(&out, `<rect class="%s" x="%d" y="%d" width="%d" height="%d" rx="12"/>`, class, x-12, 8, nodeWidth+24, height-16)
		for index, line := range wrapWords(title, 30, 2) {
			fmt.Fprintf(&out, `<text class="plan-board-phase" x="%d" y="%d">%s</text>`, x, 32+index*lineHeight, html.EscapeString(line))
		}
	}
	for x, group := range columns {
		heading(margin+x*(nodeWidth+gapX), group.title)
	}
	if len(ordered) > 0 {
		heading(storyX, "User stories")
	}
	edge := func(from, to string, start, end point) {
		startX, startY, endX, endY := start.x+nodeWidth, start.y+nodeHeight/2, end.x-2, end.y+nodeHeight/2
		middle := (startX + endX) / 2
		fmt.Fprintf(&out, `<path class="plan-board-edge%s" data-plan-edge-from="%s" data-plan-edge-to="%s" d="M%d %dC%d %d %d %d %d %d" marker-end="url(#plan-board-arrow)"/>`, edgeMark(from, to), html.EscapeString(from), html.EscapeString(to), startX, startY, middle, startY, middle, endY, endX, endY)
	}
	drawn := map[string]bool{}
	once := func(from, to string, start, end point) {
		if from == to || drawn[from+"\x00"+to] {
			return
		}
		drawn[from+"\x00"+to] = true
		edge(from, to, start, end)
	}
	for _, task := range tasks {
		for _, dependency := range task.DependsOn {
			if start, found := positions[dependency]; found {
				once("task:"+dependency, "task:"+task.ID, start, positions[task.ID])
			}
		}
		if task.Story != "" {
			once("task:"+task.ID, "story:"+task.Story, positions[task.ID], point{storyX, storyY[task.Story]})
		}
	}
	node := func(id, drawer, drawerTitle, class, label, title, detail string, at point) {
		fmt.Fprintf(&out, `<g class="plan-board-node %s" data-plan-node="%s" data-plan-drawer="%s" data-plan-drawer-title="%s" tabindex="0" role="button" aria-label="%s" transform="translate(%d %d)"><title>%s</title><rect width="%d" height="%d" rx="9"/>`,
			class+mark(id), html.EscapeString(id), html.EscapeString(drawer), html.EscapeString(drawerTitle), html.EscapeString(label), at.x, at.y, html.EscapeString(title), nodeWidth, nodeHeight)
		for index, line := range wrapWords(title, 30, 3) {
			fmt.Fprintf(&out, `<text class="plan-board-title" x="12" y="%d">%s</text>`, 21+index*lineHeight, html.EscapeString(line))
		}
		fmt.Fprintf(&out, `<text class="plan-board-state" x="12" y="%d">%s</text><text class="plan-board-glyph plan-board-check" x="%d" y="%d">✓</text><text class="plan-board-glyph plan-board-flag" x="%d" y="%d">!</text></g>`, nodeHeight-8, html.EscapeString(detail), nodeWidth-11, nodeHeight-8, nodeWidth-11, nodeHeight-8)
	}
	for _, task := range tasks {
		status := statusOf(task, ready)
		node("task:"+task.ID, planTaskDrawer(task.ID), "Task", "task "+status.Class, task.Title+": "+status.Word, task.Title, status.Word, positions[task.ID])
	}
	for _, group := range columns {
		if group.gate != nil {
			scope := saga.CheckpointScope(plan.Phases, plan.Manifests(), group.gate.ID)
			done := 0
			for _, task := range scope {
				if task.State == saga.TaskDone {
					done++
				}
			}
			class, detail := "checkpoint", strconv.Itoa(done)+" of "+strconv.Itoa(len(scope))+" tasks done"
			switch {
			case group.gate.CheckpointPassed():
				class, detail = "checkpoint passed", "Passed"
			case group.gate.ID == current:
				class += " current"
			}
			node("checkpoint:"+group.gate.ID, "", "Checkpoint", class, "Checkpoint "+group.gate.Title+": "+detail, group.gate.Title, detail, positions["checkpoint:"+group.gate.ID])
		}
	}
	for _, story := range ordered {
		detail := strconv.Itoa(story.Done) + " of " + strconv.Itoa(story.All) + " tasks done"
		class := "story"
		if story.All > 0 && story.Done == story.All {
			class += " done"
		}
		node("story:"+story.Story.Target, story.DrawerID, "User story", class, story.Story.Title+": "+detail, story.Story.Title, detail, point{storyX, storyY[story.Story.Target]})
	}
	out.WriteString(`</svg>`)
	return template.HTML(out.String())
}

type taskPageView struct {
	Assumptions []planAssumptionLink
	Plan        *saga.Plan
	Task        *saga.Task
	Status      taskStatus
	Phase       string
	Essay       template.HTML
	Story       planStoryInfo
	HasStory    bool
	Chain       []planTaskLink
	Depends     []planTaskLink
	Unblocks    []planTaskLink
	Slides      []planLink
	Code        []taskCodeRow
	Sizing      string
	Unsized     bool
	Reason      string
	DoneCmd     string
	Delivered   bool
	TaskBoard   *planTaskBoard
}

type taskCodeRow struct {
	Location, Note, Href, DOMID string
}

// taskCodeRows are a Task's references as a reader opens them, one at a time, in
// the shared code drawer.
func taskCodeRows(plan *saga.Plan, task *saga.Task) []taskCodeRow {
	rows := make([]taskCodeRow, 0, len(task.Code))
	for index, reference := range task.Code {
		query := url.Values{"plan": {plan.ID}, "task": {task.ID}, "reference": {strconv.Itoa(index)}}
		rows = append(rows, taskCodeRow{
			Location: reference.Path + ":" + strconv.Itoa(reference.Start) + "-" + strconv.Itoa(reference.End),
			Note:     reference.Note,
			Href:     "/api/task-code?" + query.Encode(),
			DOMID:    domID(task.Target + ":code:" + strconv.Itoa(index)),
		})
	}
	return rows
}

// taskCodeView is one reference of a Task, ready for the code drawer.
type taskCodeView struct {
	taskCodeRow
	Title    string
	Target   string
	Commit   string
	Observed []*termCodeView
}

// taskCode renders one of a Task's references at the commit it was pinned to, in
// the drawer slide Items and whiteboard elements use. Plans stay out of Coverage,
// so a Task's code is not among the records /api/reference-code serves. A reference
// that cannot be read still answers, with the reason in place of its lines.
func (a *app) taskCode(w http.ResponseWriter, r *http.Request) {
	document := a.narrativeDocument(r.Context())
	if document == nil {
		http.Error(w, "The Saga could not be loaded.", http.StatusInternalServerError)
		return
	}
	query := r.URL.Query()
	plan := document.FindPlan(query.Get("plan"))
	if plan == nil {
		http.Error(w, "This Plan no longer exists.", http.StatusNotFound)
		return
	}
	task := plan.FindTask(query.Get("task"))
	if task == nil {
		http.Error(w, "This Task no longer exists.", http.StatusNotFound)
		return
	}
	index, err := strconv.Atoi(query.Get("reference"))
	if err != nil || index < 0 || index >= len(task.Code) {
		http.Error(w, "This Task no longer has that code reference.", http.StatusNotFound)
		return
	}
	reference := task.Code[index]
	view := taskCodeView{
		taskCodeRow: taskCodeRows(plan, task)[index], Title: task.Title, Target: task.Target, Commit: reference.Commit,
		Observed: a.pinnedDocumentationCode(r.Context(), []requirements.Evidence{{Reference: reference}}, "task"),
	}
	writeIncrementalHeaders(w, "text/html; charset=utf-8")
	renderHTML(w, reviewTemplates, "task-code", view, "The code could not be rendered.")
}

// taskStoryChain is the shortest way a Task reaches a story: itself if it names
// one, else through the Tasks it unblocks.
func taskStoryChain(plan *saga.Plan, task *saga.Task) []*saga.Task {
	unblocks := saga.TaskUnblocks(plan.Manifests())
	type step struct {
		task *saga.Task
		path []*saga.Task
	}
	seen := map[string]bool{task.ID: true}
	queue := []step{{task, []*saga.Task{task}}}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if current.task.Story != "" {
			return current.path
		}
		for _, id := range unblocks[current.task.ID] {
			next := plan.FindTask(id)
			if next == nil || seen[id] {
				continue
			}
			seen[id] = true
			queue = append(queue, step{next, append(slices.Clone(current.path), next)})
		}
	}
	return []*saga.Task{task}
}

func (a *app) taskPage(w http.ResponseWriter, r *http.Request) {
	document := a.loadReviewDocument(w)
	if document == nil {
		return
	}
	plan := document.FindPlan(r.PathValue("id"))
	if plan == nil {
		http.NotFound(w, r)
		return
	}
	task := plan.FindTask(r.PathValue("task"))
	if task == nil {
		http.NotFound(w, r)
		return
	}
	stories := loadPlanStories(a.sagaFiles(r.Context()), document)
	ready := planReady(plan)
	view := taskPageView{Plan: plan, Task: task, Status: statusOf(task, ready), Delivered: plan.Delivered(),
		DoneCmd: "change-saga task done --task " + task.Target + " " + filepath.Base(a.root)}
	for _, phase := range plan.Phases {
		if phase.ID == task.Phase {
			view.Phase = phase.Title
		}
	}
	if task.Essay != "" {
		view.Essay = markdown(task.Essay)
	}
	chain := taskStoryChain(plan, task)
	if last := chain[len(chain)-1]; last.Story != "" {
		view.Story, view.HasStory = stories.info(last.Story), true
	}
	for _, step := range chain[1:] {
		view.Chain = append(view.Chain, taskLink(plan, step, ready))
	}
	for _, id := range task.DependsOn {
		if dependency := plan.FindTask(id); dependency != nil {
			view.Depends = append(view.Depends, taskLink(plan, dependency, ready))
		}
	}
	for _, id := range saga.TaskUnblocks(plan.Manifests())[task.ID] {
		if dependent := plan.FindTask(id); dependent != nil {
			view.Unblocks = append(view.Unblocks, taskLink(plan, dependent, ready))
		}
	}
	view.Slides = planTaskSlides(plan, task.Target)
	view.Assumptions = planTaskAssumptions(plan, task.ID)
	view.Code = taskCodeRows(plan, task)
	switch {
	case task.Sizing == nil:
		view.Sizing, view.Unsized = "Not sized yet", true
	case task.Sizing.WithinTwoDays:
		view.Sizing, view.Reason = "2 days or less", task.Sizing.Reason
	default:
		view.Sizing, view.Unsized, view.Reason = "Judged larger than 2 days", true, task.Sizing.Reason
	}
	view.TaskBoard = planTaskBoardFor(plan, stories, ready, task)
	a.inShell(w, r, "task-page", view, reviewSurfaces{deckLabel: "Plan", title: task.Title})
}

func (a *app) planVisual(w http.ResponseWriter, r *http.Request) {
	document := a.loadReviewDocument(w)
	if document == nil {
		return
	}
	plan := document.FindPlan(r.PathValue("id"))
	if plan == nil || plan.Deck == nil {
		http.NotFound(w, r)
		return
	}
	slide := plan.Slide(r.PathValue("slide"))
	if slide == nil {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(slide.Directory, filepath.FromSlash(slide.Entrypoint))
	if filepath.Dir(path) != filepath.Clean(slide.Directory) {
		http.Error(w, "invalid slide visual", http.StatusBadRequest)
		return
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Security-Policy", authoredContentPolicy)
	w.Header().Set("Cache-Control", "no-store")
	contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(path)))
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	serveSlideVisual(w, r, filepath.Base(path), contentType, info.ModTime(), file, a.sagaTheme())
}

// plansTouching lists the open and delivered Plans with a Task naming one of
// stories. Nobody authors this: it comes from the Tasks' own links.
func plansTouching(document *saga.Saga, stories map[string]bool) []featureLinkView {
	links := []featureLinkView{}
	for _, plan := range document.Plans {
		for _, urn := range plan.PlanStories() {
			if stories[urn] {
				links = append(links, featureLinkView{ID: plan.ID, Title: plan.Title, Href: planHref(plan.ID)})
				break
			}
		}
	}
	return links
}

// makePlansNav lists every open Plan, as the Reviews side lists open reviews.
// Delivered Plans are set aside, with one row that counts and opens them.
func makePlansNav(document *saga.Saga) *navNodeView {
	section := navSection("Plans", plansIndexPath, "nav-plans", "list", nil)
	setAside := 0
	delivered := []*navNodeView{}
	for _, plan := range document.Plans {
		if plan.Delivered() {
			setAside++
			delivered = append(delivered, planNav(plan))
			continue
		}
		section.Children = append(section.Children, planNav(plan))
	}
	if setAside > 0 {
		section.Children = append(section.Children, &navNodeView{Title: strconv.Itoa(setAside) + " delivered", Href: plansIndexPath + "?archived=show", NodeID: "nav-plans-delivered", Icon: "list", Children: delivered})
	}
	if len(section.Children) > 0 {
		section.Expanded = true
	}
	return section
}

func planNav(plan *saga.Plan) *navNodeView {
	node := &navNodeView{Title: plan.Title, Href: planHref(plan.ID), NodeID: "nav-plan-" + domID(plan.ID), Icon: "list"}
	for _, entry := range planSections(plan.ID, "") {
		node.Children = append(node.Children, &navNodeView{Title: entry.Title, Href: entry.Href, Icon: entry.Icon, NodeID: node.NodeID + "-" + domID(entry.Href)})
	}
	return node
}

const planTemplateSource = checkpointReviewTemplates + planReaderTemplates + planAssumptionTemplates + `{{define "plan-index"}}<div class="review-surface plan-surface" data-plan-index><header class="review-top"><h1>Plans</h1><p>Turn priorities into delivery. Each plan explains how to deliver a change. Open its overview for context, then Tasks &amp; dependencies to see what can start and what is waiting.</p></header>{{template "directory" .Directory}}</div>{{end}}
{{define "plan-head"}}<header class="plan-head"><p class="plan-eyebrow">Implementation plan</p><h1>{{.Plan.Title}}</h1><p class="plan-summary">{{if .Plan.Delivered}}<span class="plan-state done" data-plan-delivered>Delivered</span> {{end}}{{.Done}} of {{.All}} tasks done. Touches {{.Touches}}.</p><nav class="plan-at-a-glance" aria-label="Plan work"><a href="{{planHref .Plan.ID}}/tasks"><strong>{{.All}}</strong><span>Tasks &amp; dependencies</span></a><a href="{{planHref .Plan.ID}}/tasks"><strong>{{len .Ready}}</strong><span>Can start now</span></a><div><strong>{{.Done}}</strong><span>Tasks done</span></div><a class="plan-work-link" href="{{planHref .Plan.ID}}/tasks">Open tasks <span aria-hidden="true">→</span></a></nav></header>{{template "plan-assumption-warnings" .}}{{end}}
{{define "plan-task-state"}}<span class="plan-state {{.Class}}">{{.Word}}</span>{{end}}
{{define "plan-task-names"}}{{range $i,$t := .}}{{if $i}}, {{end}}<a href="{{.Href}}">{{.Title}}</a>{{end}}{{end}}
{{define "plan-task-code"}}<ul class="plan-code" data-task-code-list>{{range .}}<li data-task-code-row><button type="button" class="plan-code-open" data-target-code-href="{{.Href}}" data-target-code-template="diffs-{{.DOMID}}" aria-label="Open the code at {{.Location}}" title="Open this code"><code>{{.Location}}</code></button>{{if .Note}}<span class="plan-note plan-code-note">{{.Note}}</span>{{end}}<span class="gap plan-code-note" data-task-code-error role="alert" hidden>This code could not be loaded. Select it to try again.</span></li>{{end}}</ul>{{end}}
{{define "task-code"}}<span data-target-code-response data-target-code-target="{{.Target}}" data-target-code-count="1"><button type="button" class="plan-code-open" data-open-diffs="diffs-{{.DOMID}}" aria-label="Open the code at {{.Location}}" title="Open this code"><code>{{.Location}}</code></button><template id="diffs-{{.DOMID}}"><div class="attached-code observed-code" data-attached-title="{{.Title}}" data-task-code-view><header class="attached-code-summary"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-implementation"></use></svg><span>The lines this Task pinned, at commit <code>{{printf "%.12s" .Commit}}</code></span></header>{{template "documentation-code" .Observed}}</div></template></span>{{end}}
{{define "plan-task-card"}}<article class="plan-task-card" data-plan-task-row="{{.ID}}">{{template "plan-assumption-links" .Assumptions}}<header><a class="plan-task-title" href="{{.Href}}">{{.Title}}</a>{{template "plan-task-state" .Status}}{{if .Unsized}}<span class="plan-state warn">{{.Sizing}}</span>{{end}}</header>{{if .Summary}}<p class="plan-note">{{.Summary}}</p>{{end}}<dl class="plan-task-chain" data-plan-chain>{{if .Depends}}<div><dt>Needs</dt><dd>{{template "plan-task-names" .Depends}}</dd></div>{{end}}{{if .Unblocks}}<div><dt>Unblocks</dt><dd>{{template "plan-task-names" .Unblocks}}</dd></div>{{end}}{{if .HasStory}}<div><dt>{{if .Chain}}Leads to{{else}}Story{{end}}</dt><dd><a href="{{.Story.Href}}">{{.Story.Title}}</a>{{if .Chain}} <span class="plan-note">through {{range $i,$t := .Chain}}{{if $i}} → {{end}}<a href="{{.Href}}">{{.Title}}</a>{{end}}</span>{{end}}</dd></div>{{end}}{{if .Phase}}<div data-plan-task-phase><dt>Phase</dt><dd>{{.Phase}}</dd></div>{{end}}</dl>{{if .Slides}}<section data-plan-task-slides><h3>Walkthrough slides</h3><ul>{{range .Slides}}<li><a href="{{.Href}}">{{.Title}}</a></li>{{end}}</ul></section>{{end}}{{if .Code}}<section class="plan-task-card-code" data-task-code><h3>Code that matters</h3>{{template "plan-task-code" .Code}}</section>{{end}}</article>{{end}}
{{define "plan-node-drawers"}}{{range .Tasks}}<template id="plan-node-task-{{.ID}}"><section class="plan-drawer" data-plan-node-detail="{{.ID}}">{{template "plan-task-card" .}}{{if .Essay}}<section data-plan-task-essay><h3>Essay</h3><div class="markdown">{{.Essay}}</div></section>{{end}}<p><a href="{{.Href}}">Open this task</a></p></section></template>{{end}}{{range .Stories}}<template id="{{.DrawerID}}"><section class="plan-drawer" data-plan-story-detail="{{.Story.Target}}"><h2>{{if .Story.Href}}<a href="{{.Story.Href}}">{{.Story.Title}}</a>{{else}}{{.Story.Title}}{{end}}</h2><p class="plan-note">{{if .Story.FeatureTitle}}In <a href="{{.Story.FeatureHref}}">{{.Story.FeatureTitle}}</a>. {{end}}{{if .All}}It takes these {{.All}} {{if eq .All 1}}task{{else}}tasks{{end}}, {{.Done}} done.{{else}}No Task of this Plan leads to it yet.{{end}}</p>{{range .Phases}}<h3>{{.Title}}</h3>{{range .Tasks}}{{template "plan-task-card" .}}{{end}}{{end}}</section></template>{{end}}{{end}}
{{define "plan-page"}}{{$page := .}}{{if not .Slides}}<div class="review-surface plan-surface" data-plan="{{.Plan.ID}}">{{template "plan-head" .}}<h2>Walkthrough</h2><p class="app-empty">The walkthrough hasn’t been authored yet.</p></div>{{else}}<div class="review-deck-page" data-plan="{{.Plan.ID}}" data-plan-deck><nav class="review-deck-rail slide-side" aria-label="Plan slides"><div class="review-sidebar-header"><a class="sidebar-title" href="/">{{.Saga.Manifest.Title}}</a>{{template "side-links" "plans"}}</div><div class="review-outline-scroll"><a class="review-deck-title" href="/plans">{{.Plan.Title}}</a><p class="review-deck-pr plan-rail-note">Plan, not a review. {{if .Plan.Delivered}}<span data-plan-delivered>Delivered.</span> {{end}}{{.Done}} of {{.All}} tasks done. Touches {{.Touches}}.</p>{{range .Reviews}}<p class="review-deck-pr" data-plan-review>Implemented by {{if .Href}}<a href="{{.Href}}">{{.Title}}</a>{{else}}{{.Title}}{{end}}</p>{{end}}{{range .Prototypes}}<p class="review-deck-pr" data-plan-prototype>Prototype: <a href="{{.Href}}">{{.Title}}</a></p>{{end}}{{template "plan-section-links" .}}<section class="slide-rail-deck"><h2>Walkthrough</h2><ol class="review-thumbnail-list slide-thumbnail-list">{{range $index,$slide := .Slides}}<li>{{template "slide-section-divider" .Section}}<div class="slide-thumbnail-card{{if eq $index 0}} active{{end}}" data-slide-thumbnail-card><span class="slide-thumbnail-caption"><span class="slide-thumbnail-title">{{.Slide.Title}}</span></span><button type="button" class="slide-thumbnail-hit" data-slide-thumbnail data-slide-target="{{.Slide.Target}}" aria-current="{{if eq $index 0}}true{{else}}false{{end}}" aria-label="Show slide: {{.Slide.Title}}"></button></div></li>{{end}}</ol></section></div><div class="workspace-controls-slot" data-workspace-controls-slot></div></nav><section class="deck-viewer review-deck-viewer" data-deck-viewer aria-label="{{.Plan.Title}}"><div class="deck-viewer-canvas"><div class="deck-viewer-stage">{{range $index,$slide := .Slides}}<section class="deck-viewer-slide review-deck-slide{{if eq $index 0}} active{{end}}" data-deck-slide data-deck-target="{{$page.Plan.Deck.Target}}" data-deck-role="plan" data-deck-title="{{$page.Plan.Title}}" data-slide-title="{{.Slide.Title}}" data-slide-target="{{.Slide.Target}}"{{if ne $index 0}} hidden{{end}}>{{template "slide-front" .Front}}<article class="fragment review-fragment" id="{{.DOMID}}" data-target="{{.Slide.Target}}" data-fragment-title="{{.Slide.Title}}" tabindex="0"><div class="fragment-head"><div class="fragment-actions">{{if .Tasks}}<button type="button" class="plan-slide-tasks-open" data-plan-drawer="plan-tasks-{{.DOMID}}" data-plan-drawer-title="Tasks on this slide" aria-label="Show this slide's {{len .Tasks}} tasks: {{.Done}} done" title="Tasks on this slide"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-list"></use></svg>{{.Done}} of {{len .Tasks}} tasks done</button>{{end}}<a class="permalink" href="#{{.DOMID}}" aria-label="Link to {{.Slide.Title}}" title="Copy link"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-link"></use></svg></a></div></div>{{if .Tasks}}<template id="plan-tasks-{{.DOMID}}"><section class="plan-drawer" data-plan-slide-tasks><h2>{{.Slide.Title}}</h2>{{range .Tasks}}{{template "plan-task-card" .}}{{end}}{{if .Stories}}<h3>Stories</h3><ul>{{range .Stories}}<li><a href="{{.Href}}">{{.Title}}</a></li>{{end}}</ul>{{end}}</section></template>{{end}}{{range .Items}}<span id="{{.DOMID}}" class="landmark-target" data-plan-item="{{.Item.ID}}" data-landmark-target data-landmark-anchor="{{.DOMID}}" data-landmark-type="{{.Item.Selector.Type}}" data-element-id="{{.Item.Selector.ElementID}}"{{if .TaskState}} data-plan-task-state="{{.TaskState}}"{{end}}><template data-landmark-affordance-template>{{template "plan-item-affordance" .}}</template>{{template "element-note-template" .Popover}}</span>{{end}}{{template "element-note-targets" .ElementNotes}}<div class="fragment-stage">{{if .Interactive}}<iframe class="fragment-frame" data-fragment-frame sandbox="allow-scripts" src="{{.VisualURL}}" title="{{.Slide.Title}}" data-slide-visual{{if .Paper}} data-slide-paper{{end}}></iframe>{{else}}<img class="fragment-image" src="{{.VisualURL}}" alt="{{.Slide.Title}}" data-slide-visual{{if .Paper}} data-slide-paper{{end}}>{{end}}{{range .Items}}{{if .Region}}<div class="landmark-hotspot" data-landmark-visual="{{.DOMID}}"{{if .TaskState}} data-plan-task-state="{{.TaskState}}"{{end}} data-x="{{.Region.X}}" data-y="{{.Region.Y}}" data-width="{{.Region.Width}}" data-height="{{.Region.Height}}">{{template "plan-item-affordance" .}}</div>{{end}}{{end}}</div>{{if .Callouts}}<ul class="plan-callouts">{{range .Callouts}}<li><strong>{{.Label}}</strong> {{.Body}}</li>{{end}}</ul>{{end}}</article></section>{{end}}<nav class="deck-viewer-controls" aria-label="Slide navigation"><button type="button" class="slide-step" data-slide-previous aria-label="Previous slide" title="Previous slide">‹</button><button type="button" class="slide-step" data-slide-next aria-label="Next slide" title="Next slide">›</button></nav><button type="button" class="slide-exit-presentation" data-slide-exit-presentation hidden>Exit presentation</button></div></div><footer class="deck-viewer-header" aria-live="polite"><div><strong data-current-slide-title>{{(index .Slides 0).Slide.Title}}</strong></div><span data-slide-position></span>{{template "plan-face-controls" .}}</footer></section>{{template "plan-node-drawers" .TaskBoard}}</div>{{end}}{{end}}
{{define "plan-item-affordance"}}<span class="landmark-affordance review-item-affordance" data-landmark-affordance><button type="button" class="icon-button" data-plan-drawer="{{.Drawer}}" data-plan-drawer-title="{{.DrawerTitle}}" aria-label="{{.Action}}" title="{{.Action}}"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-{{.Icon}}"></use></svg></button></span>{{end}}
{{define "plan-board"}}<section class="whiteboard plan-whiteboard" data-whiteboard-view data-plan-board data-whiteboard-id="plan-{{.Plan.ID}}" data-whiteboard-url="{{.TaskBoard.Href}}" data-whiteboard-revision="" aria-label="{{.Plan.Title}} tasks"><div hidden data-whiteboard-metadata="[]" data-whiteboard-opening=""></div><div class="whiteboard-viewport" data-whiteboard-viewport tabindex="0" role="region" aria-label="Whiteboard. Scroll or drag to pan, Control or Command plus scroll to zoom. Plus and minus zoom, zero fits the board, arrow keys pan.">{{.TaskBoard.Board}}</div><header class="whiteboard-heading whiteboard-overlay plan-board-help"><details class="whiteboard-description"><summary>How to read this</summary><div class="whiteboard-description-body"><p>Every task is shown. Each phase column contains work that can run in parallel. Checkpoints hold later work without hiding it. Arrows point at what a task unblocks, and every path ends at a user story.</p><p>Select a node for its detail. The path to it is marked, and a dashed line shows where it leads.</p><p class="whiteboard-help">Scroll or drag to pan · Ctrl/Cmd + scroll or + / − to zoom · 0 to fit</p></div></details></header><div class="whiteboard-toolbar whiteboard-overlay" role="toolbar" aria-label="Whiteboard navigation" hidden data-whiteboard-toolbar><button type="button" data-whiteboard-zoom="-1" aria-label="Zoom out whiteboard" title="Zoom out (-)">−</button><output data-whiteboard-level aria-live="polite"></output><button type="button" data-whiteboard-zoom="1" aria-label="Zoom in whiteboard" title="Zoom in (+)">+</button><button type="button" data-whiteboard-replay hidden>Replay</button><button type="button" data-whiteboard-fields hidden aria-pressed="false">Details</button><button type="button" data-whiteboard-fit title="Fit board (0)">Fit board</button><label hidden><select data-whiteboard-focus><option value="">Whole board</option></select></label><button type="button" data-whiteboard-evidence hidden>Evidence</button><span data-whiteboard-mode hidden aria-live="polite">Full board</span></div></section>{{template "plan-node-drawers" .TaskBoard}}{{end}}
{{define "plan-tasks"}}<div class="plan-tasks-view" data-plan="{{.Plan.ID}}" data-plan-tasks{{if .LiveURL}} data-plan-live-url="{{.LiveURL}}" data-plan-live-etag="{{.LiveETag}}"{{end}}><header class="plan-tasks-head"><p class="plan-eyebrow"><a href="{{planHref .Plan.ID}}">Plan overview</a> <span aria-hidden="true">/</span> Tasks &amp; dependencies</p><h1>{{.Plan.Title}}</h1>{{if .LiveURL}}<div class="plan-live-controls" data-plan-live-controls><button type="button" data-plan-live-toggle aria-pressed="{{.LiveOn}}">Live {{if .LiveOn}}on{{else}}off{{end}}</button><span class="plan-note" data-plan-live-status role="status">{{if .LiveOn}}Following this server’s Plan state{{else}}Updates paused{{end}}</span></div>{{end}}<p class="plan-note">{{len .TaskBoard.Stories}} {{if eq (len .TaskBoard.Stories) 1}}story{{else}}stories{{end}} reached by {{.All}} {{if eq .All 1}}task{{else}}tasks{{end}}, {{.Done}} done.{{range .TaskBoard.Gaps}} <a href="{{.Href}}">{{.Feature}}</a>: {{.Covered}} of {{.All}} stories have tasks{{if .Missing}} <span class="gap" data-plan-uncovered>(none yet for {{range $i,$s := .Missing}}{{if $i}}, {{end}}<a href="{{.Href}}">{{.Title}}</a>{{end}})</span>{{end}}.{{end}} Arrows show what each task unblocks. Select a task for its details, or open the task list below.</p>{{if .Ready}}<p class="plan-note" data-plan-ready><strong>{{len .Ready}} {{if eq (len .Ready) 1}}task{{else}}tasks{{end}} can start now:</strong> {{template "plan-task-names" .Ready}}.</p>{{end}}{{if .Unsized}}<p class="plan-note" data-plan-unsized><strong>{{len .Unsized}} of {{.All}} tasks are not confidently two days or less:</strong> {{template "plan-task-names" .Unsized}}.</p>{{end}}<div class="plan-tasks-sections">{{if .All}}<details class="plan-tasks-section" data-plan-task-list><summary>Task list <span class="plan-list-count">{{.All}}</span></summary><table class="plan-table"><thead><tr><th scope="col">Task</th><th scope="col">Status</th><th scope="col">Phase</th><th scope="col">Depends on</th></tr></thead><tbody>{{range .TaskBoard.Tasks}}<tr><th scope="row"><a href="{{.Href}}">{{.Title}}</a></th><td>{{template "plan-task-state" .Status}}</td><td>{{.Phase}}</td><td>{{if .Depends}}{{template "plan-task-names" .Depends}}{{else}}<span class="plan-note">No dependencies</span>{{end}}</td></tr>{{end}}</tbody></table></details>{{end}}<details class="plan-tasks-section" data-plan-stories><summary>Stories by feature</summary>{{range .TaskBoard.Gaps}}<h2><a href="{{.Href}}">{{.Feature}}</a></h2><ul>{{range .Stories}}<li><a href="{{.Story.Href}}">{{.Story.Title}}</a> <span class="plan-note">{{.Done}} of {{.All}} tasks done</span></li>{{end}}</ul>{{end}}</details><details class="plan-tasks-section" data-plan-comparison><summary>Plan vs Reviews</summary>{{if .Reviews}}<p class="plan-note">Implemented by {{range $i,$r := .Reviews}}{{if $i}}, {{end}}{{if .Href}}<a href="{{.Href}}">{{.Title}}</a>{{else}}{{.Title}}{{end}}{{if .Merged}} (merged){{end}}{{if .Missing}} (missing){{end}}{{end}}. This reports differences. It never blocks a merge, and a person still judges whether the work matches.</p><table class="plan-table"><thead><tr><th>What we said</th><th>What we did</th></tr></thead><tbody>{{range .Comparison}}<tr data-plan-comparison-row="{{.Task.ID}}"><td><a href="{{.Task.Href}}">{{.Task.Title}}</a></td><td>{{range .Delivered}}<div><a href="{{.Href}}">{{.Slide}}</a> <span class="plan-note">{{.Review}}</span></div>{{end}}{{range .Departures}}<div class="plan-departure"><span class="plan-state working">Departed</span> <a href="{{.Href}}">{{.Label}}</a> <span class="plan-note">{{.Body}}</span></div>{{end}}{{if and (not .Delivered) (not .Departures)}}<span class="plan-state waiting">Not delivered</span>{{end}}</td></tr>{{end}}</tbody></table>{{if .Unplanned}}<h3>Not in the Plan</h3><ul class="plan-unplanned" data-plan-unplanned>{{range .Unplanned}}<li><a href="{{.Href}}">{{.Slide}}</a> <span class="plan-note">{{.Review}}</span></li>{{end}}</ul>{{end}}{{else}}<p class="plan-note">No Review implements this Plan yet. Link one with <code>change-saga plan link-review --plan {{.Plan.ID}} --review ID</code>.</p>{{end}}</details></div></header>{{if not .All}}<p class="app-empty">This Plan has no tasks yet. Add the first with <code>change-saga task add --plan {{.Plan.ID}}</code>.</p>{{end}}{{template "plan-board" .}}</div>{{end}}
{{define "task-page"}}<div class="review-surface plan-surface" data-task="{{.Task.ID}}"><header class="plan-head"><p class="plan-eyebrow">Task in <a href="{{planHref .Plan.ID}}">{{.Plan.Title}}</a>{{if .Phase}}, {{.Phase}}{{end}}</p><h1>{{.Task.Title}}</h1><p>{{template "plan-task-state" .Status}} <span class="plan-state {{if .Unsized}}warn{{else}}done{{end}}">{{.Sizing}}</span></p>{{if .Reason}}<p class="plan-note">{{.Reason}}</p>{{end}}</header>{{template "plan-assumption-links" .Assumptions}}<section class="plan-task-chain-view"><div class="plan-task-board" data-plan-task-board>{{template "plan-board" .}}</div><p class="plan-note">This task's chain. <a href="{{planHref .Plan.ID}}/tasks">See the whole Plan</a>.</p></section><div class="plan-columns"><div>{{if .Essay}}<section data-task-essay><h2>Essay</h2><div class="markdown">{{.Essay}}</div></section>{{end}}{{if .Task.Summary}}<section><h2>What was done</h2><p>{{.Task.Summary}}</p></section>{{end}}{{if .Code}}<section data-task-code><h2>Code that matters</h2>{{template "plan-task-code" .Code}}</section>{{end}}{{if not .Delivered}}{{if ne .Task.State "done"}}<section><h2>Mark it done</h2><code class="plan-command">{{.DoneCmd}}</code></section>{{end}}{{end}}</div><aside class="plan-side"><h3>User story</h3>{{if .HasStory}}<p data-task-story><a href="{{.Story.Href}}">{{.Story.Title}}</a>{{if .Story.FeatureTitle}} <span class="plan-note">in <a href="{{.Story.FeatureHref}}">{{.Story.FeatureTitle}}</a></span>{{end}}</p>{{if .Chain}}<p class="plan-note">No story of its own. It leads there by unblocking:</p><ul data-task-chain>{{range .Chain}}<li><a href="{{.Href}}">{{.Title}}</a></li>{{end}}</ul>{{end}}{{else}}<p class="plan-note">None.</p>{{end}}<h3>Depends on</h3>{{if .Depends}}<ul data-task-depends>{{range .Depends}}<li><a href="{{.Href}}">{{.Title}}</a> {{template "plan-task-state" .Status}}</li>{{end}}</ul>{{else}}<p class="plan-note">Nothing: it could start any time.</p>{{end}}<h3>Unblocks</h3>{{if .Unblocks}}<ul data-task-unblocks>{{range .Unblocks}}<li><a href="{{.Href}}">{{.Title}}</a> {{template "plan-task-state" .Status}}</li>{{end}}</ul>{{else}}<p class="plan-note">Nothing is waiting on it.</p>{{end}}{{if .Slides}}<h3>Walkthrough slides</h3><ul>{{range .Slides}}<li><a href="{{.Href}}">{{.Title}}</a></li>{{end}}</ul>{{end}}</aside></div></div>{{end}}
`

const planStyles = planReaderStyles + planAssumptionStyles + `
/* Plans: intended work, read beside Documentation and Reviews. */
.plan-surface{max-width:1120px;margin:0 auto;padding:24px}
.plan-head h1{margin:2px 0 6px}
.plan-eyebrow{margin:0;color:var(--muted);font:600 11px var(--ui);letter-spacing:.06em;text-transform:uppercase}
.plan-at-a-glance{display:flex;align-items:center;flex-wrap:wrap;gap:20px 32px;padding:18px 0;margin:18px 0 26px;border-block:1px solid var(--line)}
.plan-at-a-glance>a,.plan-at-a-glance>div{display:grid;gap:4px;text-decoration:none;color:var(--ink)}
.plan-at-a-glance strong{font:650 24px/1.2 var(--ui);font-variant-numeric:tabular-nums;letter-spacing:-.03em}
.plan-at-a-glance span{color:var(--muted);font-size:12px}
.plan-at-a-glance>a:hover span{color:var(--accent)}
.plan-at-a-glance>.plan-work-link{display:flex;gap:12px;align-items:center;margin-left:auto;color:var(--accent);font-weight:600;padding:9px 12px;background:var(--accent-soft);border-radius:var(--radius)}
.plan-at-a-glance>.plan-work-link span{color:inherit}
.plan-tasks-section .plan-table th{font-size:12px;letter-spacing:normal;text-transform:none}
.plan-list-count{font-variant-numeric:tabular-nums;margin-left:4px}
.plan-summary{color:var(--muted);margin:0 0 12px}
.plan-state{display:inline-block;padding:1px 8px;border-radius:10px;font-size:12px;font-weight:600;white-space:nowrap}
.plan-state.done{color:var(--review-approved-ink);background:var(--review-approved-bg)}
.plan-state.ready{color:var(--accent);background:var(--accent-soft)}
.plan-state.working{color:var(--review-stale-ink);background:var(--review-stale-bg)}
.plan-state.waiting{color:var(--review-none-ink);background:var(--review-none-bg)}
.plan-state.warn{color:var(--review-changes-ink);background:var(--review-changes-bg)}
.plan-note{color:var(--muted);font-size:13px}
.plan-callout{background:var(--accent-soft);border-radius:8px;padding:9px 13px;font-size:14px}
.plan-table{border-collapse:collapse;width:100%;margin-bottom:16px}
.plan-table th{text-align:left;font-size:11px;letter-spacing:.06em;text-transform:uppercase;color:var(--muted);padding:6px 10px;border-bottom:1px solid var(--line)}
.plan-table td{padding:9px 10px;border-bottom:1px solid var(--line);vertical-align:top}
.view-tabs a.view-tab{text-decoration:none}
.plan-rail-note{margin-top:2px}
.plan-slide-tasks-open{display:inline-flex;align-items:center;gap:5px;background:var(--bg);color:var(--ink);border:1px solid var(--line);border-radius:6px;padding:3px 9px;font:600 12px var(--ui);cursor:pointer}
.plan-slide-tasks-open:hover{border-color:var(--accent)}
.plan-callouts{margin:12px 0 0;padding-left:18px;font-size:14px}
[data-deck-role="plan"] .fragment-head{top:6px}
.review-deck-slide[data-deck-role="plan"] .fragment-head::before{content:'Plan slide'}
[data-plan-deck] [data-slide-viewed-controls]{display:none}
.shell:has(.plan-tasks-view)>.content{width:100%;max-width:none;padding:0}
.plan-board-help{top:12px;left:12px;padding:4px 12px}
.plan-whiteboard [data-whiteboard-toolbar] label{display:none}
[data-plan-story-detail] [data-plan-task-phase]{display:none}
.plan-tasks-head .plan-note+.plan-note{margin-top:3px}
.plan-tasks-sections{display:flex;flex-wrap:wrap;gap:4px 18px;margin-top:4px;font-size:13px}
.plan-tasks-section summary{cursor:pointer;color:var(--muted)}
.plan-tasks-section[open]{flex-basis:100%;max-height:34vh;overflow:auto}
.plan-tasks-section h2{margin:8px 0 2px;font-size:13px}
.plan-tasks-section ul{margin:0;padding-left:16px}
.diff-drawer.plan-node-drawer{width:min(440px,92vw)}
body:has(.diff-drawer.open.plan-node-drawer) .drawer-backdrop{display:none}
/* The board makes room for a node's detail, so no node is left under it. */
body:has(.diff-drawer.open.plan-node-drawer) .plan-tasks-view,body:has(.diff-drawer.open.plan-node-drawer) .plan-task-chain-view{margin-right:min(440px,92vw)}
.plan-task-card{border:1px solid var(--line);border-radius:9px;padding:10px 13px;margin-bottom:8px;background:var(--bg)}
.plan-task-card header{display:flex;flex-wrap:wrap;align-items:center;gap:8px}
.plan-task-title{font-weight:600;margin-right:auto}
.plan-task-card .plan-note{margin:5px 0 0}
.plan-task-chain{margin:6px 0 0;font-size:13px}
.plan-task-chain>div{display:flex;gap:8px;padding:1px 0}
.plan-task-chain dt{flex:0 0 66px;color:var(--muted)}
.plan-task-chain dd{margin:0;min-width:0}
.plan-drawer{padding:14px 16px;font:14px/1.5 var(--ui)}
.plan-drawer h2{margin:0 0 8px;font-size:16px}
.plan-drawer h3{margin:14px 0 6px;font-size:12px;letter-spacing:.04em;color:var(--muted)}
.plan-tasks-view{display:flex;flex-direction:column;height:calc(100dvh - var(--top,44px));min-height:420px}
.plan-tasks-head{padding:22px 28px 16px;flex:none;max-height:55vh;overflow:auto}
.plan-live-controls{display:flex;align-items:center;gap:10px;margin:5px 0}
.plan-live-controls button{font:600 13px var(--ui);color:var(--ink);background:var(--bg-subtle);border:1px solid var(--line);border-radius:6px;padding:4px 10px;cursor:pointer}
.plan-live-controls button[aria-pressed="true"]{color:var(--accent);border-color:var(--accent);background:var(--accent-soft)}
.plan-live-controls [data-plan-live-error]{color:var(--review-stale-ink)}
.plan-tasks-head h1{margin:8px 0;font-size:22px;letter-spacing:-.02em}
.plan-tasks-head .plan-note{margin:0}
.plan-whiteboard{position:relative;flex:1;min-height:0;isolation:isolate;overflow:hidden;border-top:1px solid var(--line)}
.plan-board{font:13px var(--ui)}
.plan-task-chain-view{margin:14px 0 24px}
.plan-task-chain-view .plan-note{margin:6px 0 0}
.plan-task-board{height:min(460px,55vh);border:1px solid var(--line);border-radius:10px;overflow:hidden}
.plan-task-board .plan-whiteboard{height:100%;border-top:0}
.plan-board-band{fill:var(--bg-subtle);stroke:var(--line-soft)}
.plan-board-phase{fill:var(--muted);font-size:13px;font-weight:600}
.plan-board-edge{fill:none;stroke:var(--faint);stroke-width:1.5}
.plan-board-head{fill:var(--faint)}
.plan-board-node{cursor:pointer}
.plan-board-node rect{fill:var(--review-none-bg);stroke:var(--line);stroke-width:1}
.plan-board-node.done rect{fill:var(--review-approved-bg);stroke:var(--review-approved-ink)}
.plan-board-node.ready rect{fill:var(--accent-soft);stroke:var(--accent);stroke-width:2.5}
.plan-board-node.working rect{fill:var(--review-stale-bg);stroke:var(--review-stale-ink)}
.plan-board-stories{fill:var(--diagram-green-tint);stroke:var(--diagram-green-accent)}
.plan-board-node.story rect{fill:var(--diagram-green-sticky);stroke:var(--diagram-green-accent);stroke-width:2;rx:18px}
.plan-board-node.story .plan-board-title{fill:var(--diagram-green-ink)}
.plan-board-node:focus-visible{outline:none}
.plan-board-node:focus-visible rect{stroke:var(--accent);stroke-width:3}
.plan-board-title{fill:var(--ink);font-weight:600}
.plan-board-state{fill:var(--muted);font-size:12px;font-weight:600}
.plan-board-node.done .plan-board-state{fill:var(--review-approved-ink)}
.plan-board-node.ready .plan-board-state{fill:var(--accent)}
.plan-board-node.working .plan-board-state{fill:var(--review-stale-ink)}
.plan-selecting .plan-board-edge{opacity:.22}
.plan-selecting .plan-board-node.plan-path,.plan-selecting .plan-board-edge.plan-path,.plan-selecting .plan-board-node.plan-onward,.plan-selecting .plan-board-edge.plan-onward{opacity:1}
.plan-selecting .plan-board-edge.plan-path{stroke:var(--accent);stroke-width:2.5}
.plan-selecting .plan-board-edge.plan-onward{stroke:var(--muted);stroke-dasharray:5 4}
.plan-selecting .plan-board-node.plan-selected rect{stroke:var(--accent);stroke-width:3.5}
.plan-selecting .plan-board-node.plan-path:not(.plan-selected) rect{stroke:var(--accent);stroke-width:2}
.plan-columns{display:grid;grid-template-columns:minmax(0,1.5fr) minmax(0,1fr);gap:28px}
.plan-side{border-left:1px solid var(--line);padding-left:22px}
.plan-side h3{margin:14px 0 4px}
.plan-side ul{list-style:none;margin:0;padding:0}
.plan-side li{padding:3px 0}
.plan-code{list-style:none;padding:0}
.plan-code li{padding:6px 0;border-bottom:1px solid var(--line)}
.plan-code-open{display:block;max-width:100%;padding:0;border:0;background:none;color:var(--accent);font:inherit;text-align:left;overflow-wrap:anywhere;cursor:pointer}
.plan-code-open:hover{text-decoration:underline}
.plan-code-open[aria-busy="true"]{opacity:.6;cursor:progress}
.plan-code-open code{color:inherit;overflow-wrap:anywhere}
.plan-code-note:not([hidden]){display:block}
.plan-task-card-code h3{margin:10px 0 2px}
.plan-task-card-code .plan-code{margin:0}
.plan-task-card-code .plan-code li:last-child{border-bottom:0;padding-bottom:0}
.plan-drawer-back{display:block;margin:12px 16px 0;padding:0;border:0;background:none;color:var(--accent);font:600 13px var(--ui);cursor:pointer}
.plan-drawer-back:hover{text-decoration:underline}
/* A review deck plays its hotspots down; on a Plan slide a node invites a click. */
[data-deck-role="plan"] .landmark-hotspot:hover,[data-deck-role="plan"] .landmark-hotspot:focus-within,[data-deck-role="plan"] .landmark-hotspot.active{border-color:#d39418}
/* Over the sandboxed frame, so a done Task reads as done on its node. */
.landmark-hotspot[data-plan-task-state="done"]::before{content:'✓';position:absolute;left:-7px;top:-7px;width:16px;height:16px;box-sizing:border-box;border:1px solid var(--review-approved-ink);border-radius:50%;background:var(--review-approved-bg);color:var(--review-approved-ink);font:700 10px/14px var(--ui);text-align:center;pointer-events:none}
.plan-command{display:block;background:var(--bg-inset);border-radius:6px;padding:8px 11px;overflow:auto;white-space:pre}
@media(max-width:820px){.plan-columns{grid-template-columns:1fr}.plan-side{border-left:0;padding-left:0}}
`

// planJavaScript opens a slide's Tasks or a whiteboard node's detail in the
// shared drawer, and marks a node's path on the Tasks whiteboard: everything
// that must come before it, and more faintly where it leads.
const planJavaScript = `
  let planDrawerShown = null;
  document.addEventListener('whiteboard:activate', event => {
    const opener = event.target.closest?.('[data-plan-model-element][data-plan-drawer]');
    if (!opener) return;
    const board = opener.closest('[data-whiteboard-view]');
    qa('[data-plan-model-element]', board).forEach(node => node.classList.toggle('plan-model-selected', node === opener));
    openPlanDrawer(opener);
  });
  function openPlanDrawer(opener) {
    const template = document.getElementById(opener.dataset.planDrawer);
    if (!template) return;
    // Focus returns to what first opened the drawer, not to a control inside it.
    const returnOpener = opener.closest('.diff-drawer') ? drawerOpener : notePopover?.contains(opener) ? noteOwner : opener;
    restoreDrawerContent();
    const body = q('.drawer-body');
    body?.append(template.content.cloneNode(true));
    highlightCode(body);
    configureDrawer('reference', opener.dataset.planDrawerTitle || 'Plan');
    // A node's detail sits beside the board, so its path stays in view and the
    // next node can be selected without closing it first.
    const beside = opener.matches('[data-plan-node],[data-plan-drawer-beside]');
    q('.diff-drawer')?.classList.toggle('plan-node-drawer', beside);
    planDrawerShown = {id: opener.dataset.planDrawer, title: opener.dataset.planDrawerTitle || 'Plan', beside};
    showDrawer(returnOpener);
  }
  // Code opened from a Task's slide-out takes its place, so it offers the way back.
  function planDrawerBack() {
    if (!planDrawerShown || !q('.diff-drawer.open .drawer-body > .plan-drawer')) return null;
    const back = document.createElement('button');
    back.type = 'button';
    back.className = 'plan-drawer-back';
    back.dataset.planDrawer = planDrawerShown.id;
    back.dataset.planDrawerTitle = planDrawerShown.title;
    if (planDrawerShown.beside) back.dataset.planDrawerBeside = 'true';
    back.textContent = '← Back to ' + planDrawerShown.title.toLowerCase();
    return back;
  }
  function openPlanEssay(root) {
    const overview = q('[data-plan-overview]', root);
    if (!overview || !location.hash) return;
    let anchor;
    try { anchor = decodeURIComponent(location.hash.slice(1)); } catch { return; }
    if ((overview.dataset.planLegacyAnchors || '').split(' ').includes(anchor)) {
      location.replace(overview.dataset.planWalkthrough + location.hash);
    }
  }
  let planPressed = null;
  document.addEventListener('pointerdown', event => { planPressed = {x: event.clientX, y: event.clientY}; }, true);
  function clearPlanPath(drawing) {
    drawing.classList.remove('plan-selecting');
    qa('.plan-path,.plan-onward,.plan-selected', drawing).forEach(element => element.classList.remove('plan-path', 'plan-onward', 'plan-selected'));
  }
  function markPlanPath(node) {
    const drawing = node.closest('[data-plan-board-drawing]');
    if (!drawing) return;
    clearPlanPath(drawing);
    const edges = qa('[data-plan-edge-from]', drawing);
    const walk = (start, here, there, mark) => {
      const seen = new Set([start]), queue = [start];
      while (queue.length) {
        const current = queue.shift();
        for (const edge of edges) {
          if (edge.dataset[here] !== current) continue;
          edge.classList.add(mark);
          const next = edge.dataset[there];
          if (!seen.has(next)) { seen.add(next); queue.push(next); }
        }
      }
      for (const id of seen) qa('[data-plan-node]', drawing).find(row => row.dataset.planNode === id)?.classList.add(mark);
    };
    walk(node.dataset.planNode, 'planEdgeFrom', 'planEdgeTo', 'plan-onward');
    walk(node.dataset.planNode, 'planEdgeTo', 'planEdgeFrom', 'plan-path');
    node.classList.remove('plan-onward');
    node.classList.add('plan-selected');
    drawing.classList.add('plan-selecting');
  }
  document.addEventListener('click', event => {
    const opener = event.target.closest?.('[data-plan-drawer]');
    if (opener) {
      event.preventDefault();
      if (opener.dataset.planModelFocus) {
        const board = q('[data-whiteboard-view]', opener.closest('[data-plan-data-model]'));
        const focus = board && q('[data-whiteboard-focus]', board);
        if (focus && [...focus.options].some(option => option.value === opener.dataset.planModelFocus)) {
          focus.value = opener.dataset.planModelFocus; focus.dispatchEvent(new Event('change'));
        }
      }
      if (opener.matches('[data-plan-node]')) markPlanPath(opener);
      openPlanDrawer(opener);
      return;
    }
    // Dragging the board to pan is not a click on its background.
    const drawing = event.target.closest?.('[data-plan-board-drawing]');
    if (drawing && planPressed && Math.hypot(event.clientX - planPressed.x, event.clientY - planPressed.y) < 5) {
      clearPlanPath(drawing);
      if (q('.diff-drawer.open.plan-node-drawer')) closeDrawer();
    }
  });
  document.addEventListener('keydown', event => {
    if (event.key !== 'Enter' && event.key !== ' ') return;
    const node = event.target.closest?.('[data-plan-node]');
    if (!node) return;
    event.preventDefault();
    markPlanPath(node);
    openPlanDrawer(node);
  });
`

const checkpointBoardStyles = `.plan-node.checkpoint rect{stroke-dasharray:5 3;stroke:var(--accent)}
.plan-node.checkpoint.passed rect{stroke-dasharray:none}`
