package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestWaysOfWorkingNativeDirectoryAndEssay(t *testing.T) {
	for _, path := range []string{waysOfWorkingPath, definitionOfDonePath} {
		code, body := dogfoodPage(t, path)
		if code != 200 || !strings.Contains(body, `data-ways-of-working-page`) {
			t.Fatalf("%s = %d", path, code)
		}
		if path == waysOfWorkingPath {
			previous := -1
			for _, title := range []string{"Definition of Done", "Version Control Strategy", "Reviewing Work", "Releasing Work"} {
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
	for i, title := range []string{"Definition of Done", "Version Control Strategy", "Reviewing Work", "Releasing Work"} {
		if area.Children[i].Title != title || area.Children[i].Href == "" {
			t.Fatalf("page %d: %+v", i, area.Children[i])
		}
	}
	if len(area.Children[0].Children) != 3 {
		t.Fatal("work kinds are not nested beneath Definition of Done")
	}
	for i, id := range applayout.WorkKindIDs {
		title, _ := applayout.WorkKindTitle(id)
		node := area.Children[0].Children[i]
		if node.Title != title || node.Href != workKindPath(id) {
			t.Fatalf("workflow navigation: %+v", node)
		}
		code, body := dogfoodPage(t, workKindPath(id))
		if code != 200 || !strings.Contains(body, "Definition of Done") || !strings.Contains(body, title) {
			t.Fatalf("workflow page %s: %d", id, code)
		}
		if got := fragmentPageHref(doc.WaysOfWorking.WorkKind(id)); !strings.HasPrefix(got, workKindPath(id)+"#") {
			t.Fatalf("workflow record href %s", got)
		}
		fragment := doc.WaysOfWorking.WorkKind(id)
		if got := (&app{}).recordPage(context.Background(), doc, fragment.Target); got != fragmentPageHref(fragment) {
			t.Fatalf("workflow URN href %s", got)
		}
		for _, landmark := range fragment.Landmarks {
			if got := (&app{}).recordPage(context.Background(), doc, landmark.Target); !strings.HasPrefix(got, workKindPath(id)+"#") {
				t.Fatalf("workflow landmark href %s", got)
			}
		}
	}
	for _, path := range []string{definitionOfDonePath + "/notes", definitionOfDonePath + "/features/extra"} {
		if code, _ := dogfoodPage(t, path); code != 404 {
			t.Fatalf("undefined workflow route %s: %d", path, code)
		}
	}
	essay := doc.WaysOfWorking.Standards
	if got := fragmentPageHref(essay); got != definitionOfDonePath+sagaHref(essay.Target) {
		t.Fatalf("essay link %s", got)
	}
	app := &app{}
	if got := app.recordPage(context.Background(), doc, essay.Target); got != definitionOfDonePath+sagaHref(essay.Target) {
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

func TestWaysOfWorkingLegacyEssayRedirect(t *testing.T) {
	for _, partial := range []bool{false, true} {
		r := httptest.NewRequest(http.MethodGet, workStandardsPath+"?view=report", nil)
		if partial {
			r.Header.Set("HX-Request", "true")
		}
		w := httptest.NewRecorder()
		(&app{}).page(w, r)
		if partial {
			if w.Code != http.StatusNoContent || w.Header().Get("HX-Redirect") != definitionOfDonePath+"?view=report" {
				t.Fatalf("partial legacy link: %d %v", w.Code, w.Header())
			}
		} else if w.Code != http.StatusFound || w.Header().Get("Location") != definitionOfDonePath+"?view=report" {
			t.Fatalf("legacy link: %d %v", w.Code, w.Header())
		}
	}
}

func TestWaysOfWorkingOverviewWordingAndAuthoringGaps(t *testing.T) {
	empty := overviewDirectory(&saga.Saga{}, requirements.Document{}, "/")
	for _, part := range empty {
		if part.Title == "Ways of Working" {
			if !strings.Contains(part.Note, "overview set-work-standards") || !strings.Contains(part.Note, "add-deck --role ways-of-working") {
				t.Fatalf("growth guidance: %s", part.Note)
			}
		}
	}
	doc, records, _ := dogfoodRecords(t)
	for _, part := range overviewDirectory(doc, records, "/") {
		if part.Title == "Ways of Working" {
			if !strings.Contains(part.Note, "Definition of Done") || strings.Contains(strings.ToLower(part.Note), "quality standards") {
				t.Fatalf("stale directory wording: %s", part.Note)
			}
		}
	}
}

func TestWaysOfWorkingRecordLinksKeepOtherDeckRolesScoped(t *testing.T) {
	deck := func(id, role string) *saga.Deck {
		return &saga.Deck{DeckManifest: saga.DeckManifest{ID: id, Role: role}, Target: saga.DeckTarget("app", id), Slides: []*saga.Slide{{SlideManifest: saga.SlideManifest{ID: id + "-slide"}, Target: saga.SlideTarget("app", id+"-slide")}}}
	}
	implementation := deck("implementation", saga.DeckRoleChange)
	process := deck("reviewing-work", saga.DeckRoleWaysOfWorking)
	onboarding := deck("contributor-onboarding", saga.DeckRoleOnboarding)
	theme := deck("theme", saga.DeckRoleFeatureTheme)
	doc := &saga.Saga{Manifest: saga.Manifest{ID: "app"}, Decks: []*saga.Deck{implementation}, Onboarding: []*saga.Deck{onboarding}, FeatureThemes: []*saga.FeatureTheme{{Decks: []*saga.Deck{theme}}}, WaysOfWorking: &saga.WaysOfWorking{Decks: []*saga.Deck{process}}}
	app := &app{}
	for _, candidate := range []*saga.Deck{implementation, process} {
		for _, target := range []string{candidate.Target, candidate.Slides[0].Target} {
			if app.recordPage(context.Background(), doc, target) == "" {
				t.Fatalf("supported record lost its page: %s", target)
			}
		}
	}
	for _, candidate := range []*saga.Deck{onboarding, theme} {
		for _, target := range []string{candidate.Target, candidate.Slides[0].Target} {
			if got := app.recordPage(context.Background(), doc, target); got != "" {
				t.Fatalf("unrelated deck role %s gained a record route: %s", candidate.Role, got)
			}
		}
	}
}
