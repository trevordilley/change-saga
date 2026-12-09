package server

import (
	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/saga"
)

const waysOfWorkingPath = "/ways-of-working"
const standardsOfQualityPath = waysOfWorkingPath + "/standards-of-quality"

type waysOfWorkingView struct {
	Title     string
	Standards bool
	Essay     *fragmentView
	Pages     []overviewPartView
}

func waysOfWorkingPageCount(document *saga.Saga) int {
	if document.WaysOfWorking == nil {
		return 0
	}
	n := len(document.WaysOfWorking.Decks)
	if document.WaysOfWorking.Standards != nil {
		n++
	}
	return n
}
func makeWaysOfWorkingView(document *saga.Saga, standards bool, scope viewScope) *waysOfWorkingView {
	view := &waysOfWorkingView{Title: "Ways of Working", Standards: standards}
	if standards {
		view.Title = "Standards of Quality"
	}
	w := document.WaysOfWorking
	if w != nil && w.Standards != nil {
		view.Essay = makeFragmentView(w.Standards, scope.shell())
	}
	essay := overviewPartView{Title: "Standards of Quality", Href: standardsOfQualityPath, Count: "Essay", Note: "What quality means here, and the evidence behind it.", Gap: view.Essay == nil}
	view.Pages = append(view.Pages, essay)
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
