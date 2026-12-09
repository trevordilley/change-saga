package server

import (
	"context"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestWaysOfWorkingNativeDirectoryAndEssay(t *testing.T) {
	for _, path := range []string{waysOfWorkingPath, standardsOfQualityPath} {
		code, body := dogfoodPage(t, path)
		if code != 200 || !strings.Contains(body, `data-ways-of-working-page`) {
			t.Fatalf("%s = %d", path, code)
		}
		if path == waysOfWorkingPath {
			previous := -1
			for _, title := range []string{"Standards of Quality", "Version Control Strategy", "Reviewing Work", "Releasing Work"} {
				at := strings.Index(body, `data-ways-of-working-part="`+title+`"`)
				if at < previous || at < 0 {
					t.Fatalf("ordered page %s missing", title)
				}
				previous = at
			}
		} else if !strings.Contains(body, `data-essay-abstract`) {
			t.Fatal("standards has no authored essay")
		}
	}
	body := dogfoodOK(t, "/")
	if !strings.Contains(body, `data-overview-part="Ways of Working"`) {
		t.Fatal("overview omitted the area")
	}
}

func TestWaysOfWorkingNavAndEvidenceLinks(t *testing.T) {
	doc, records, tests := dogfoodRecords(t)
	if doc.WaysOfWorking == nil {
		t.Fatal("repository's first instance is missing")
	}
	_, slideRoot := splitReportAndDeckSections(doc.Section)
	sources := appNavFixture(t)
	sources.document, sources.requirements, sources.quality, sources.decks = doc, records, tests, makeDeckNavTree(slideRoot)
	nodes := makeAppNavTree(sources)
	area := findNav(t, nodes, "Overview", "Ways of Working")
	if area.Href != waysOfWorkingPath || len(area.Children) != 4 {
		t.Fatalf("area: %+v", area)
	}
	for i, title := range []string{"Standards of Quality", "Version Control Strategy", "Reviewing Work", "Releasing Work"} {
		if area.Children[i].Title != title || area.Children[i].Href == "" {
			t.Fatalf("page %d: %+v", i, area.Children[i])
		}
	}
	essay := doc.WaysOfWorking.Standards
	if got := fragmentPageHref(essay); got != standardsOfQualityPath+sagaHref(essay.Target) {
		t.Fatalf("essay link %s", got)
	}
	app := &app{}
	if got := app.recordPage(context.Background(), doc, essay.Target); got != standardsOfQualityPath+sagaHref(essay.Target) {
		t.Fatalf("record essay link %s", got)
	}
	for _, deck := range doc.WaysOfWorking.Decks {
		if got := app.recordPage(context.Background(), doc, deck.Target); got != "/?view=slides#overview-"+domID(deck.Target) {
			t.Fatalf("record deck link %s", got)
		}
	}
	if len(essay.Landmarks) < 2 {
		t.Fatal("standards needs narrow evidence landmarks")
	}
	for _, deck := range doc.WaysOfWorking.Decks {
		if deck.Role != saga.DeckRoleWaysOfWorking || applayout.FeatureOfPath(deck.Path) != "" {
			t.Fatal("process guidance is a fabricated feature")
		}
		if len(deck.Slides) == 0 {
			t.Fatal("empty deck")
		}
		if report := deck.OverviewReport(); len(report.UncoveredSlides) > 0 {
			t.Fatalf("uncited slides: %+v", report)
		}
	}
}
