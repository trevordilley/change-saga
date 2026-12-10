package server

import (
	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/saga"
)

const waysOfWorkingPath = "/ways-of-working"
const workStandardsPath = waysOfWorkingPath + "/work-standards" // Existing essay links remain valid.
const definitionOfDonePath = waysOfWorkingPath + "/definition-of-done"

type waysOfWorkingView struct {
	Title     string
	Standards bool
	WorkKind  bool
	Essay     *fragmentView
	Pages     []overviewPartView
	WorkKinds []overviewPartView
}

func workKindPath(id string) string { return definitionOfDonePath + "/" + id }

func waysOfWorkingPageCount(document *saga.Saga) int {
	w := document.WaysOfWorking
	if w == nil {
		return 0
	}
	n := len(w.Decks)
	if w.Standards != nil || len(w.WorkKinds) > 0 {
		n++
	}
	return n
}

func makeWaysOfWorkingView(document *saga.Saga, standards bool, kind string, scope viewScope) *waysOfWorkingView {
	view := &waysOfWorkingView{Title: "Ways of Working", Standards: standards, WorkKind: kind != ""}
	w := document.WaysOfWorking
	if standards {
		view.Title = "Definition of Done"
		if w != nil && w.Standards != nil {
			view.Essay = makeFragmentView(w.Standards, scope.shell())
		}
	}
	if kind != "" {
		view.Title, _ = applayout.WorkKindTitle(kind)
		if essay := w.WorkKind(kind); essay != nil {
			view.Essay = makeFragmentView(essay, scope.shell())
		}
	}
	for _, id := range applayout.WorkKindIDs {
		title, _ := applayout.WorkKindTitle(id)
		page := overviewPartView{Title: title, Count: "Workflow essay", Note: "The workflow has not been authored yet.", Gap: true}
		if essay := w.WorkKind(id); essay != nil {
			page.Href = workKindPath(id)
			page.Note = essay.Subtext
			page.Gap = false
		}
		view.WorkKinds = append(view.WorkKinds, page)
	}
	view.Pages = append(view.Pages, overviewPartView{Title: "Definition of Done", Href: definitionOfDonePath, Count: "Overview and work kinds", Note: "How Features, Tasks and Bugs become defined work and what makes each kind done.", Gap: w == nil || (w.Standards == nil && len(w.WorkKinds) == 0)})
	for _, id := range applayout.WaysOfWorkingDeckIDs {
		title, _ := applayout.WaysOfWorkingDeckTitle(id)
		page := overviewPartView{Title: title, Count: "Slide deck", Gap: true, Note: "This process has not been authored yet."}
		if deck := w.Deck(id); deck != nil {
			page.Href = "/?view=slides#overview-" + domID(deck.Target)
			page.Gap = false
			page.Count = plural(len(deck.Slides), "slide", "slides")
			page.Note = deck.Objective
		}
		view.Pages = append(view.Pages, page)
	}
	return view
}
