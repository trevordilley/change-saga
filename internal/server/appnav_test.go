package server

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

const appNavSaga = "shop"

// appNavDeck is one loaded deck and the sidebar row makeDeckNavTree projects
// for it, with one slide row per slide ID.
func appNavDeck(id, role string, slides ...string) (*saga.Deck, *navNodeView) {
	target := saga.DeckTarget(appNavSaga, id)
	deck := &saga.Deck{DeckManifest: saga.DeckManifest{ID: id, Title: id, Role: role}, Target: target}
	row := &navNodeView{Title: id, NodeID: "nav-" + domID(target), Icon: "deck", Deck: true}
	for _, slide := range slides {
		slideTarget := saga.SlideTarget(appNavSaga, slide)
		row.Children = append(row.Children, &navNodeView{
			Title: slide, Href: "?view=slides#" + domID(slideTarget), NodeID: "nav-" + domID(slideTarget),
			Slide: &SlideReferenceView{Target: slideTarget, Title: slide},
		})
	}
	return deck, row
}

func appNavFeature(id, title string, decks ...*saga.Deck) *saga.Feature {
	report := &saga.Section{ID: id, Title: title, Target: applayout.FeatureURN(appNavSaga, id),
		Fragments: []*saga.Fragment{{ID: id + "-overview", Title: title + " overview", Target: saga.FragmentTarget(appNavSaga, id+"-overview")}},
		Children:  []*saga.Section{{Kind: "chapter", ID: id + "-notes", Title: title + " notes", Target: saga.ChapterTarget(appNavSaga, id+"-notes")}},
	}
	return &saga.Feature{ID: id, Title: title, Path: applayout.FeatureRel(id), Target: applayout.FeatureURN(appNavSaga, id), Report: report, Decks: decks}
}

func appNavPersonaURN(t *testing.T, id string) string {
	t.Helper()
	urn, err := requirements.PersonaURN(appNavSaga, id)
	if err != nil {
		t.Fatal(err)
	}
	return urn
}

func appNavPersona(id, name string, state requirements.PersonaState) requirements.Persona {
	return requirements.Persona{
		Identity:         requirements.RecordIdentity{ID: id},
		CurrentRevision:  &requirements.PersonaRevision{ID: "r1", Name: name},
		CurrentLifecycle: &requirements.PersonaEvent{ID: "e1", State: state},
	}
}

func appNavStory(feature, id string, created int64, state requirements.LifecycleState, personas ...string) requirements.Story {
	return requirements.Story{
		Feature:          feature,
		Identity:         requirements.StoryIdentity{ID: id, CreatedAt: time.Unix(created, 0)},
		CurrentRevision:  &requirements.Revision{ID: "r1", Title: id, Statement: "As a buyer, I can " + id + ".", Priority: "must", Personas: personas},
		CurrentLifecycle: &requirements.LifecycleEvent{ID: "e1", State: state},
	}
}

// appNavFixture is an app with two features: billing, which has one
// implementation deck and one story, and catalog, which has no deck and one
// story. The app has an onboarding deck, three personas, and three flags. The
// reader is on billing, so billing is the feature the sidebar opens.
func appNavFixture(t *testing.T) appNavSources {
	t.Helper()
	billingDeck, billingRow := appNavDeck("billing-flow", saga.DeckRoleChange, "charge", "refund")
	onboardingDeck, onboardingRow := appNavDeck("welcome", saga.DeckRoleOnboarding, "who-it-serves")
	billing := appNavFeature("billing", "Billing", billingDeck)
	catalog := appNavFeature("catalog", "Catalog")
	document := &saga.Saga{
		Manifest:   saga.Manifest{ID: appNavSaga},
		Section:    &saga.Section{ID: appNavSaga, Target: saga.SagaTarget(appNavSaga)},
		Decks:      []*saga.Deck{billingDeck},
		Onboarding: []*saga.Deck{onboardingDeck},
		Features:   []*saga.Feature{billing, catalog},
	}
	buyer, seller := appNavPersonaURN(t, "buyer"), appNavPersonaURN(t, "seller")
	records := requirements.Document{
		SagaID: appNavSaga,
		Personas: []requirements.Persona{
			appNavPersona("buyer", "Buyer", requirements.PersonaActive),
			appNavPersona("seller", "Seller", requirements.PersonaActive),
			appNavPersona("auditor", "Auditor", requirements.PersonaRetired),
		},
		Flags: []requirements.Flag{
			{Identity: requirements.RecordIdentity{ID: "new-checkout"}, CurrentLifecycle: &requirements.FlagEvent{ID: "e1", State: requirements.FlagOn}},
			{Identity: requirements.RecordIdentity{ID: "bulk-listing"}, CurrentLifecycle: &requirements.FlagEvent{ID: "e1", State: requirements.FlagOff}},
			{Identity: requirements.RecordIdentity{ID: "split-heads"}},
		},
		Stories: []requirements.Story{
			appNavStory("billing", "pay", 1, requirements.StateAccepted, buyer),
			// The seller's only story is proposed, so nothing accepted serves them.
			appNavStory("catalog", "list-item", 2, requirements.StateProposed, seller),
		},
	}
	page, _, err := makeRequirementsSurface(records, requirementRoute{})
	if err != nil {
		t.Fatal(err)
	}
	return appNavSources{
		document: document, requirements: records, page: page,
		decks: []*navNodeView{billingRow, onboardingRow}, pageFeature: "billing",
	}
}

func featureNavID(id string) string { return "nav-feature-" + domID(id) }

func findNavByID(nodes []*navNodeView, id string) *navNodeView {
	for _, node := range nodes {
		if node.NodeID == id {
			return node
		}
		if found := findNavByID(node.Children, id); found != nil {
			return found
		}
	}
	return nil
}

func navIDs(nodes []*navNodeView) map[string]bool {
	ids := map[string]bool{}
	var walk func([]*navNodeView)
	walk = func(nodes []*navNodeView) {
		for _, node := range nodes {
			ids[node.NodeID] = true
			walk(node.Children)
		}
	}
	walk(nodes)
	return ids
}

func topTitles(nodes []*navNodeView) string {
	var titles []string
	for _, node := range nodes {
		titles = append(titles, node.Title)
	}
	return strings.Join(titles, "|")
}

// Each sidebar shows only the destinations for its selected side.
func TestEachSideListsWhatItIsAbout(t *testing.T) {
	t.Parallel()
	sources := appNavFixture(t)
	sources.document.Reviews = []*saga.Review{
		{ReviewManifest: saga.ReviewManifest{ID: "postgres", Title: "Move the order queue to Postgres",
			PullRequest: &saga.PullRequest{Number: 1}}},
		{ReviewManifest: saga.ReviewManifest{ID: "untitled"}},
	}

	if got, want := topTitles(shownNav(makeAppNavTree(sources))), "Overview|Features|Roadmap"; got != want {
		t.Fatalf("documentation sidebar = %s, want %s", got, want)
	}

	sources.reviewSide = true
	nodes := shownNav(makeAppNavTree(sources))
	if got, want := topTitles(nodes), "Reviews"; got != want {
		t.Fatalf("review sidebar = %s, want %s", got, want)
	}
	reviews := findNav(t, nodes, "Reviews")
	if reviews.Href != reviewsIndexPath {
		t.Fatalf("Reviews header opens %q, want %q", reviews.Href, reviewsIndexPath)
	}
	// A review is a pull request, so the number is how a reader recognizes it.
	// One with neither title nor number still gets a row, named by its ID,
	// because a review a reader cannot see listed is harder to ask about.
	if got, want := topTitles(reviews.Children), "Move the order queue to Postgres #1|untitled"; got != want {
		t.Fatalf("review rows = %s, want %s", got, want)
	}
	if got, want := reviews.Children[0].Href, reviewHref("postgres"); got != want {
		t.Fatalf("review row opens %q, want %q", got, want)
	}
	if !reviews.Expanded {
		t.Fatal("Reviews is collapsed on the Review side, want it open")
	}
	if got := topTitles(shownNav(sidebarOutline(makeAppNavTree(sources)))); got != "Move the order queue to Postgres #1|untitled" {
		t.Fatalf("flattened project references leaked into Reviews: %s", got)
	}
}

func TestEveryNavigationRowHasAnIcon(t *testing.T) {
	t.Parallel()
	sources := appNavFixture(t)
	sources.pageFeature = "billing"
	var check func(t *testing.T, list string, rows []*navNodeView)
	check = func(t *testing.T, list string, rows []*navNodeView) {
		for _, row := range rows {
			if row.Slide != nil {
				continue // a thumbnail, not a row in the tree
			}
			if row.Icon == "" {
				t.Errorf("%s: row %q has no icon", list, row.Title)
			}
			check(t, row.Title, row.Children)
		}
	}
	t.Run("documentation", func(t *testing.T) { check(t, "the sidebar", makeAppNavTree(sources)) })

	sources.reviewSide = true
	sources.document.Reviews = []*saga.Review{
		{ReviewManifest: saga.ReviewManifest{ID: "postgres", Title: "Move the order queue to Postgres"}},
	}
	t.Run("review", func(t *testing.T) { check(t, "the sidebar", makeAppNavTree(sources)) })
}

// shownNav is the rows the sidebar shows: the other side's section is carried
// for later pages but hidden.
func shownNav(nodes []*navNodeView) []*navNodeView {
	var shown []*navNodeView
	for _, node := range nodes {
		if !node.Hidden {
			shown = append(shown, node)
		}
	}
	return shown
}

func anyActive(nodes []*navNodeView) bool {
	for _, node := range nodes {
		if node.Active || anyActive(node.Children) {
			return true
		}
	}
	return false
}

// navStructure is the sidebar's rows and links without their state.
func navStructure(nodes []*navNodeView) string {
	var out strings.Builder
	var walk func([]*navNodeView, int)
	walk = func(nodes []*navNodeView, depth int) {
		for _, node := range nodes {
			fmt.Fprintf(&out, "%s%s %s %s\n", strings.Repeat(" ", depth), node.NodeID, node.Title, node.Href)
			walk(node.Children, depth+1)
		}
	}
	walk(nodes, 0)
	return out.String()
}

func TestTheReviewSideHidesReviewsWhenThereAreNone(t *testing.T) {
	t.Parallel()
	sources := appNavFixture(t)
	sources.reviewSide = true
	if got := topTitles(shownNav(makeAppNavTree(sources))); got != "" {
		t.Fatalf("empty review sidebar = %s, want no documentation rows", got)
	}
}

// The app-level list is the app's own places, then every feature as a row, with
// only the feature the reader is inside opened over its four places. Listing
// every feature expanded put this repository's own sidebar at 238 rows.
func TestAppNavigationListsAppPlacesThenEveryFeatureAsARow(t *testing.T) {
	t.Parallel()
	sources := appNavFixture(t)
	sources.pageFeature = "billing"
	nodes := makeAppNavTree(sources)
	if got, want := topTitles(nodes), "Overview|Features|Roadmap"; got != want {
		t.Fatalf("app-level list = %s, want %s", got, want)
	}
	wantIDs := []string{"nav-overview", "nav-features", "nav-roadmap"}
	for index, node := range nodes {
		if node.NodeID != wantIDs[index] {
			t.Fatalf("app place %q has node ID %q, want %q", node.Title, node.NodeID, wantIDs[index])
		}
	}
	// What describes the whole app hangs off the overview, in order, beneath
	// the overview's own prose.
	if got, want := topTitles(findNav(t, nodes, "Overview").Children),
		"Name|Quality|Personas|Onboarding|Feature flags"; got != want {
		t.Fatalf("overview parts = %s, want %s", got, want)
	}
	// Every feature is a row, in the order they were introduced.
	if got, want := topTitles(findNav(t, nodes, "Features").Children), "Billing|Catalog"; got != want {
		t.Fatalf("features section = %s, want %s", got, want)
	}
	// Only the feature being read opens; the other one is shut, one row linking
	// to its page, and nothing beneath it is current. Its places are there for
	// the pages the sidebar is kept for after this one.
	catalogRow := findNav(t, nodes, "Features", "Catalog")
	if catalogRow.Href != featureHref("catalog") || catalogRow.Expanded || !catalogRow.dormant || anyActive(catalogRow.Children) {
		t.Fatalf("a feature the reader is not in must be one shut row: %#v", catalogRow)
	}
	assertFeatureSubtree(t, findNav(t, nodes, "Features").Children, "Billing", "billing")
	// Billing's one deck is its Technical: the slides sit directly beneath.
	billing := findNav(t, nodes, "Features", "Billing", "Technical")
	if got := topTitles(billing.Children); got != "charge|refund" {
		t.Fatalf("billing Technical must list its deck's slides directly: %v", navTitles(billing.Children, 0))
	}
	// Reading the other feature moves its authored places onto it and leaves
	// Billing as a single row. Catalog has no deck, so it has no Technical
	// section.
	other := appNavFixture(t)
	other.pageFeature = "catalog"
	chosen := makeAppNavTree(other)
	assertFeatureSubtree(t, findNav(t, chosen, "Features").Children, "Catalog", "catalog")
	if billingRow := findNav(t, chosen, "Features", "Billing"); billingRow.Expanded {
		t.Fatalf("both features opened at once: %v", navTitles(chosen, 0))
	}
	// The sidebar is the same whichever feature is open: only its state moves.
	if got, want := navStructure(chosen), navStructure(nodes); got != want {
		t.Fatalf("opening another feature changed the sidebar's rows:\n%s\nwant\n%s", got, want)
	}
	if findNavByID(chosen, featureNavID("catalog")+"-implementation") != nil {
		t.Fatal("an empty feature Technical must be hidden")
	}
	// The old unprefixed places are gone: every one belongs to a feature.
	ids := navIDs(nodes)
	for _, old := range []string{"nav-product", "nav-design", "nav-implementation", "nav-requirements"} {
		if ids[old] {
			t.Fatalf("the sidebar still carries the single-change place %q", old)
		}
	}
}

// assertFeatureSubtree checks the authored places beneath the open feature.
func assertFeatureSubtree(t *testing.T, nodes []*navNodeView, title, id string) {
	t.Helper()
	feature := findNav(t, nodes, title)
	prefix := featureNavID(id)
	if feature.NodeID != prefix || !feature.Group || !feature.Expanded || feature.Href != featureHref(id) {
		t.Fatalf("feature group %q = %#v", title, feature)
	}
	want := title + " overview|" + title + " notes|Stories"
	if id == "billing" {
		want += "|Technical"
	}
	if got := topTitles(feature.Children); got != want {
		t.Fatalf("feature %s = %s, want %s", title, got, want)
	}
	places := feature.Children[2:]
	suffixes := []string{"-product"}
	if id == "billing" {
		suffixes = append(suffixes, "-implementation")
	}
	for index, suffix := range suffixes {
		if places[index].NodeID != prefix+suffix {
			t.Fatalf("feature %s place %q node ID = %q, want %q", title, places[index].Title, places[index].NodeID, prefix+suffix)
		}
	}
	if places[0].Expanded {
		t.Fatalf("feature %s: Stories must stay collapsed on arrival", title)
	}
	if id == "billing" && !places[1].Expanded {
		t.Fatalf("feature %s: Technical must open on arrival", title)
	}
}

// Every feature is a row whichever one is open, in creation order, each one
// linking to its own page. A page that belongs to no feature opens none of them,
// so the list is only ever rows.
func TestEveryFeatureIsARowAndOnlyThePagesFeatureOpens(t *testing.T) {
	t.Parallel()
	for _, open := range []string{"", "not-an-feature", "billing", "catalog"} {
		sources := appNavFixture(t)
		sources.pageFeature = open
		nodes := makeAppNavTree(sources)
		features := findNav(t, nodes, "Features")
		if got, want := topTitles(features.Children), "Billing|Catalog"; got != want {
			t.Fatalf("with %q open the features section = %s, want %s", open, got, want)
		}
		var opened []string
		for index, row := range features.Children {
			id := []string{"billing", "catalog"}[index]
			if row.NodeID != featureNavID(id) || row.Href != featureHref(id) || row.Icon != "product" {
				t.Fatalf("feature row = %#v", row)
			}
			if row.Expanded {
				opened = append(opened, id)
			}
		}
		want := []string{open}
		if open != "billing" && open != "catalog" {
			want = nil
		}
		if strings.Join(opened, "|") != strings.Join(want, "|") {
			t.Fatalf("with %q open, %v opened, want %v", open, opened, want)
		}
	}
}

func TestEmptyAppKeepsRoadmapAvailable(t *testing.T) {
	t.Parallel()
	page, _, err := makeRequirementsSurface(requirements.Document{SagaID: appNavSaga}, requirementRoute{})
	if err != nil {
		t.Fatal(err)
	}
	nodes := makeAppNavTree(appNavSources{
		document:     &saga.Saga{Manifest: saga.Manifest{ID: appNavSaga}, Section: &saga.Section{ID: appNavSaga, Target: saga.SagaTarget(appNavSaga)}},
		requirements: requirements.Document{SagaID: appNavSaga},
		page:         page,
	})
	if got, want := topTitles(nodes), "Overview|Roadmap"; got != want {
		t.Fatalf("empty app-level list = %s, want %s", got, want)
	}
	overview := findNav(t, nodes, "Overview")
	if overview.Gap || topTitles(overview.Children) != "Name|Quality" {
		t.Fatalf("overview = %#v %s", overview, topTitles(overview.Children))
	}
	if overview.Children[0].Icon == "" || overview.Icon == "" {
		t.Fatal("the remaining overview rows must have icons")
	}
}

// A persona is served only by an accepted story. A proposed story is not
// enough, and a retired persona needs no story at all.
func TestPersonaWithoutAnAcceptedStoryShowsItsGap(t *testing.T) {
	t.Parallel()
	nodes := makeAppNavTree(appNavFixture(t))
	personas := findNav(t, nodes, "Overview", "Personas")
	if personas.Gap || topTitles(personas.Children) != "Buyer|Seller|Auditor" {
		t.Fatalf("personas = %v", navTitles(personas.Children, 0))
	}
	buyer, seller, auditor := personas.Children[0], personas.Children[1], personas.Children[2]
	if buyer.Gap || buyer.Note != "" || buyer.NodeID != "nav-"+domID(appNavPersonaURN(t, "buyer")) {
		t.Fatalf("a persona an accepted story serves must carry no gap: %#v", buyer)
	}
	if !seller.Gap || seller.Note != "no accepted story serves it" {
		t.Fatalf("a persona only a proposed story serves must state its gap: %#v", seller)
	}
	if auditor.Gap || auditor.Note != "retired" {
		t.Fatalf("a retired persona is not a gap: %#v", auditor)
	}
}

func TestFeatureFlagRowsShowTheirState(t *testing.T) {
	t.Parallel()
	nodes := makeAppNavTree(appNavFixture(t))
	flags := findNav(t, nodes, "Overview", "Feature flags")
	if flags.Gap || len(flags.Children) != 3 {
		t.Fatalf("feature flags = %v", navTitles(flags.Children, 0))
	}
	for _, want := range []struct{ id, state string }{{"new-checkout", "on"}, {"bulk-listing", "off"}, {"split-heads", "conflicted"}} {
		row := findNav(t, flags.Children, want.id)
		urn, err := requirements.FlagURN(appNavSaga, want.id)
		if err != nil {
			t.Fatal(err)
		}
		if row.Note != want.state || row.NodeID != "nav-"+domID(urn) {
			t.Fatalf("flag %s = %#v, want state %q", want.id, row, want.state)
		}
	}
}

// The onboarding deck is the app's, not a feature's: its slides sit directly
// beneath Onboarding and never under any feature's Technical.
func TestOnboardingSlidesSitUnderOnboardingAndNotUnderAnyFeature(t *testing.T) {
	t.Parallel()
	nodes := makeAppNavTree(appNavFixture(t))
	onboarding := findNav(t, nodes, "Overview", "Onboarding")
	if onboarding.Gap || topTitles(onboarding.Children) != "who-it-serves" {
		t.Fatalf("Onboarding must list its deck's slides directly: %v", navTitles(onboarding.Children, 0))
	}
	slideID := "nav-" + domID(saga.SlideTarget(appNavSaga, "who-it-serves"))
	for _, feature := range []*navNodeView{findNav(t, nodes, "Features", "Billing")} {
		if findNavByID(feature.Children, slideID) != nil {
			t.Fatalf("the onboarding slide appeared under feature %s: %v", feature.Title, navTitles(feature.Children, 0))
		}
	}
	deckID := "nav-" + domID(saga.DeckTarget(appNavSaga, "welcome"))
	if findNavByID([]*navNodeView{findNav(t, nodes, "Features", "Billing")}, deckID) != nil {
		t.Fatal("the onboarding deck appeared under a feature")
	}
	// And a feature's implementation slides stay out of Onboarding.
	if findNavByID(onboarding.Children, "nav-"+domID(saga.SlideTarget(appNavSaga, "charge"))) != nil {
		t.Fatal("an implementation slide appeared under Onboarding")
	}
}

// Each story is listed, by its title, only under the feature whose directory
// holds it.
func TestFeatureStoriesAppearDirectlyUnderThatFeaturesProduct(t *testing.T) {
	t.Parallel()
	nodes := makeAppNavTree(appNavFixture(t))
	billing := findNav(t, nodes, "Features", "Billing", "Stories")
	catalogSources := appNavFixture(t)
	catalogSources.pageFeature = "catalog"
	catalog := findNav(t, makeAppNavTree(catalogSources), "Features", "Catalog", "Stories")
	if billing.NodeID != featureNavID("billing")+"-product" || catalog.NodeID != featureNavID("catalog")+"-product" {
		t.Fatalf("product node IDs = %q, %q", billing.NodeID, catalog.NodeID)
	}
	if got := topTitles(billing.Children); got != "pay" {
		t.Fatalf("billing requirements = %s", got)
	}
	if got := topTitles(catalog.Children); got != "list-item" {
		t.Fatalf("catalog requirements = %s", got)
	}
	if billing.Gap || catalog.Gap {
		t.Fatal("a feature with a story must not show its Stories section as a gap")
	}
	// A feature with no stories omits Stories and Requirements.
	sources := appNavFixture(t)
	sources.document.Features = append(sources.document.Features, appNavFeature("search", "Search"))
	sources.pageFeature = "search"
	if findNavByID(makeAppNavTree(sources), featureNavID("search")+"-product") != nil {
		t.Fatal("a feature with no stories must hide Stories")
	}
}

// writeAppNavSaga is a two-feature app Saga on disk: Billing with its own
// implementation deck and Catalog without one, plus the app's overview and its
// onboarding deck. Both features share a creation instant, so Billing is first by
// ID and is the feature a reader arrives on.
func writeAppNavSaga(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "shop.saga")
	writeServerFile(t, filepath.Join(root, "saga.json"), `{"version":5,"id":"shop","title":"Shop","source":{"repository":"https://example.test/acme/shop.git"}}`)
	for _, feature := range []struct{ id, title string }{{"billing", "Billing"}, {"catalog", "Catalog"}} {
		dir := applayout.FeatureDir(root, feature.id)
		writeServerFile(t, filepath.Join(dir, applayout.FeatureManifestName), fmt.Sprintf(`{"$schema":%q,"version":5,"id":%q,"title":%q,"created_at":"2026-08-21T12:00:00Z"}`, applayout.FeatureSchemaURL, feature.id, feature.title))
		writeServerFile(t, filepath.Join(dir, "overview.fragment", "fragment.json"), fmt.Sprintf(`{"version":2,"id":"%s-overview","title":"%s overview","media_type":"text/markdown","entrypoint":"content.md"}`, feature.id, feature.title))
		writeServerFile(t, filepath.Join(dir, "overview.fragment", "content.md"), "# "+feature.title+"\n")
	}
	writeServerFile(t, filepath.Join(root, applayout.OverviewDir, "pitch.fragment", "fragment.json"), `{"version":2,"id":"pitch","title":"Elevator pitch","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeServerFile(t, filepath.Join(root, applayout.OverviewDir, "pitch.fragment", "content.md"), "# Shop\n")
	writeAppNavDeck(t, filepath.Join(applayout.FeatureDir(root, "billing"), saga.EmbeddedSlidesDir), "billing-flow", saga.DeckRoleChange, "charge", "")
	writeAppNavDeck(t, filepath.Join(root, applayout.OnboardingDir), "welcome", saga.DeckRoleOnboarding, "who-it-serves", "urn:change-saga:shop:feature:billing")
	return root
}

// treeDigest is every file beneath root with its bytes, so a test can say
// that reading the reviewer wrote nothing.
func treeDigest(t *testing.T, root string) string {
	t.Helper()
	var lines []string
	if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		lines = append(lines, fmt.Sprintf("%s %x", path, sha256.Sum256(body)))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

// The sidebar opens the feature of the page being read and nothing else. No
// preference is stored: nothing is written to the Saga, and nothing is written
// to the reader's browser either.
func TestTheSidebarOpensThePagesFeatureAndStoresNothing(t *testing.T) {
	t.Parallel()
	root := writeAppNavSaga(t)
	before := treeDigest(t, root)
	application := &app{root: root, sourceDir: root, template: serverTemplate(t)}
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		recorder := httptest.NewRecorder()
		newMux(application).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", path, recorder.Code)
		}
		return recorder
	}
	// Every feature is a row wherever the reader is, and only the page's feature is
	// opened if it has children. Catalog has only its essay, so it has no disclosure.
	// The app's own pages belong to no feature, so they open none.
	opens := func(body, feature string) bool {
		return strings.Contains(body, `<div class="doc-children" id="`+featureNavID(feature)+`">`)
	}
	for _, want := range []struct {
		path    string
		feature string
	}{
		{"/", ""},
		{"/terms", ""},
		{"/features", ""},
		{featureHref("billing"), "billing"},
		{featureHref("catalog"), "catalog"},
	} {
		recorder := get(want.path)
		body := recorder.Body.String()
		for _, feature := range []string{"billing", "catalog"} {
			if !strings.Contains(body, `href="`+featureHref(feature)+`"`) {
				t.Fatalf("%s does not list the feature %s", want.path, feature)
			}
			if got := opens(body, feature); got != (feature == want.feature && feature == "billing") {
				t.Fatalf("%s opens %s = %v, want %v", want.path, feature, got, feature == want.feature)
			}
		}
		// Nothing about the reading is remembered, so nothing varies by it.
		if cookies := recorder.Result().Cookies(); len(cookies) != 0 {
			t.Fatalf("%s wrote %#v", want.path, cookies)
		}
		// The answer varies only by how htmx asks for it, never by the reader.
		if vary := strings.Join(recorder.Result().Header.Values("Vary"), ", "); vary != pageVary {
			t.Fatalf("%s varies by %v", want.path, vary)
		}
	}
	if after := treeDigest(t, root); after != before {
		t.Fatal("reading the reviewer wrote to the Saga")
	}
}

// The page handler builds the app-level list from a real app Saga on disk:
// two features with their own report content, one implementation deck, and the
// onboarding deck at the app root.
func TestPageRendersTheAppLevelListFromAnAppSaga(t *testing.T) {
	t.Parallel()
	root := writeAppNavSaga(t)
	writeServerFile(t, filepath.Join(root, "saga.json"), `{"version":5,"id":"shop","title":"Shop","source":{"repository":"https://example.test/acme/shop.git"}}`)
	for _, feature := range []struct{ id, title string }{{"billing", "Billing"}, {"catalog", "Catalog"}} {
		dir := applayout.FeatureDir(root, feature.id)
		writeServerFile(t, filepath.Join(dir, applayout.FeatureManifestName), fmt.Sprintf(`{"$schema":%q,"version":5,"id":%q,"title":%q,"created_at":"2026-08-21T12:00:00Z"}`, applayout.FeatureSchemaURL, feature.id, feature.title))
		writeServerFile(t, filepath.Join(dir, "overview.fragment", "fragment.json"), fmt.Sprintf(`{"version":2,"id":"%s-overview","title":"%s overview","media_type":"text/markdown","entrypoint":"content.md"}`, feature.id, feature.title))
		writeServerFile(t, filepath.Join(dir, "overview.fragment", "content.md"), "# "+feature.title+"\n")
	}
	writeServerFile(t, filepath.Join(root, applayout.OverviewDir, "pitch.fragment", "fragment.json"), `{"version":2,"id":"pitch","title":"Elevator pitch","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeServerFile(t, filepath.Join(root, applayout.OverviewDir, "pitch.fragment", "content.md"), "# Shop\n")
	writeAppNavDeck(t, filepath.Join(applayout.FeatureDir(root, "billing"), saga.EmbeddedSlidesDir), "billing-flow", saga.DeckRoleChange, "charge", "")
	document, validation, err := saga.Load(root)
	if err != nil || !validation.Valid {
		t.Fatalf("load app saga: err=%v issues=%#v", err, validation.Issues)
	}
	if len(document.Features) != 2 || len(document.Onboarding) != 1 || len(document.Decks) != 1 {
		t.Fatalf("app saga = %d features, %d onboarding decks, %d implementation decks", len(document.Features), len(document.Onboarding), len(document.Decks))
	}

	render := func(path string) string {
		t.Helper()
		recorder := httptest.NewRecorder()
		newMux(&app{root: root, sourceDir: root, template: serverTemplate(t)}).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("GET %s = %d: %s", path, recorder.Code, recorder.Body.String())
		}
		return recorder.Body.String()
	}
	html := render("/")
	// The app's own places, then every feature as a row. On a page that belongs
	// to no feature, none of them is opened over its places.
	if !strings.Contains(html, `data-project-home href="/"`) || strings.Contains(html, `data-nav-row="nav-overview"`) {
		t.Fatal("the project title must replace the separate Overview row")
	}
	for _, id := range []string{"nav-onboarding", "nav-features"} {
		if !strings.Contains(html, `id="`+id+`"`) {
			t.Fatalf("the sidebar is missing %q", id)
		}
	}
	for _, feature := range []string{"billing", "catalog"} {
		if !strings.Contains(html, `href="`+featureHref(feature)+`"`) {
			t.Fatalf("the sidebar does not list the feature %q", feature)
		}
		if strings.Contains(html, `id="`+featureNavID(feature)+`-product"`) {
			t.Fatalf("the sidebar spends rows on %q the reader is not reading", feature)
		}
	}
	if !strings.Contains(html, `href="/features"`) {
		t.Fatal("the Features header does not open the features table")
	}
	// Opening a feature's page opens that feature, and only its authored places.
	billing := render(featureHref("billing"))
	for _, id := range []string{featureNavID("billing"), featureNavID("billing") + "-implementation"} {
		if !strings.Contains(billing, `id="`+id+`"`) {
			t.Fatalf("the feature's page is missing %q", id)
		}
	}
	if strings.Contains(billing, `id="`+featureNavID("catalog")+`-product"`) {
		t.Fatal("reading one feature opened another")
	}
	if strings.Contains(billing, `id="`+featureNavID("billing")+`-implementation" hidden`) {
		t.Fatal("the feature's Technical must open on arrival")
	}
	if strings.Contains(billing, `id="`+featureNavID("billing")+`-product"`) {
		t.Fatal("an empty Stories section must be hidden")
	}
	// Opening the other feature's page moves the whole subtree onto it.
	catalog := render(featureHref("catalog"))
	if strings.Contains(catalog, `id="`+featureNavID("catalog")+`-implementation"`) || strings.Contains(catalog, `id="`+featureNavID("billing")+`-product"`) {
		t.Fatal("opening a feature must be the only feature the sidebar opens")
	}
	// The features index lists both, and is reachable as a page of its own.
	index := render("/features")
	for _, want := range []string{`data-directory-page="features"`, `href="/features/billing"`, `href="/features/catalog"`} {
		if !strings.Contains(index, want) {
			t.Fatalf("the features index lacks %q", want)
		}
	}
	for _, note := range []string{"not written yet", "no terms yet", "no personas yet", "no design system yet", "no feature flags yet", "No implementation decks yet"} {
		if strings.Contains(html, note) || strings.Contains(catalog, note) {
			t.Fatalf("the sidebar still renders the empty-state label %q", note)
		}
	}
	// The onboarding slide renders under Onboarding, before the features. The
	// billing slide renders inside Billing's Technical on every page, and
	// is shown only where Billing is open.
	sidebarSlide := func(body, slide string) int {
		marker := `class="slide-thumbnail-hit" data-slide-thumbnail data-slide-target="` + saga.SlideTarget("shop", slide) + `"`
		if count := strings.Count(body, marker); count != 1 {
			t.Fatalf("sidebar slide %s rendered %d times", slide, count)
		}
		return strings.Index(body, marker)
	}
	onboarding, features := strings.Index(html, `id="nav-onboarding"`), strings.Index(html, `id="nav-features"`)
	if welcome := sidebarSlide(html, "who-it-serves"); welcome < onboarding || welcome > features {
		t.Fatalf("the onboarding slide is not under Onboarding: onboarding=%d slide=%d features=%d", onboarding, welcome, features)
	}
	billingChildren := `<div class="doc-children" id="` + featureNavID("billing") + `"`
	if charge, shut := sidebarSlide(html, "charge"), strings.Index(html, billingChildren+` hidden>`); shut < 0 || charge < shut {
		t.Fatal("a feature's slide is shown in the sidebar of a page outside that feature")
	}
	if charge := sidebarSlide(billing, "charge"); charge < strings.Index(billing, `id="`+featureNavID("billing")+`-implementation"`) ||
		charge < strings.Index(billing, `id="nav-features"`) {
		t.Fatal("the billing slide is not under Billing's Technical")
	}
}

// writeAppNavDeck writes a one-slide, one-Item deck bundle into dir. An
// onboarding Item carries a record URN instead of code evidence.
func writeAppNavDeck(t *testing.T, dir, id, role, slide, record string) {
	t.Helper()
	bundle := filepath.Join(dir, id+saga.EmbeddedDeckSuffix)
	deckTarget := saga.DeckTarget("shop", id)
	deckName, _ := saga.FlatDeckFilename(deckTarget, 0)
	writeServerFile(t, filepath.Join(bundle, deckName), fmt.Sprintf(`{"version":4,"id":%q,"title":%q,"role":%q,"rank":0,"objective":"Explain %s."}`, id, id, role, id))
	slideTarget := saga.SlideTarget("shop", slide)
	slideName, _ := saga.FlatSlideFilename(deckTarget, slideTarget, 0)
	assetName, _ := saga.FlatSlideAssetFilename(slideName, ".svg")
	writeServerFile(t, filepath.Join(bundle, slideName), fmt.Sprintf(`{"version":4,"id":%q,"deck":%q,"title":%q,"rank":0,"intent":"explain","layout":"diagram","media_type":"image/svg+xml","entrypoint":%q,"takeaway":"It is explicit.","reading_order":["%s-point"]}`, slide, id, slide, assetName, slide))
	writeServerFile(t, filepath.Join(bundle, assetName), fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1280 720"><text id="%s-point">%s</text></svg>`, slide, slide))
	itemTarget := saga.ItemTarget("shop", slide, slide+"-point")
	itemName, _ := saga.FlatItemFilename(slideTarget, itemTarget, 0)
	recordField := ""
	if record != "" {
		recordField = fmt.Sprintf(`,"record":%q`, record)
	}
	writeServerFile(t, filepath.Join(bundle, itemName), fmt.Sprintf(`{"version":4,"id":"%s-point","slide":%q,"rank":0,"kind":"callout","label":"Point","description":"The point.","selector":{"type":"element","element_id":"%s-point"},"body":"The point of %s."%s}`, slide, slide, slide, slide, recordField))
}

// An archived feature leaves the Features list and its directory, while its
// page stays reachable with an archived notice.
func TestArchivedFeatureLeavesFeatureLists(t *testing.T) {
	t.Parallel()
	sources := appNavFixture(t)
	sources.document.Features[1].Plan.Archived = true
	sources.document.Features[1].Plan.ArchivedReason = "Changing with the Swarm work"
	nodes := makeAppNavTree(sources)
	if findNavByID(nodes, featureNavID("catalog")) != nil {
		t.Fatal("an archived feature must not appear in the sidebar")
	}
	if findNavByID(nodes, featureNavID("billing")) == nil {
		t.Fatal("an active feature must stay in the sidebar")
	}
	if got := featureCollection(sources.document, false).Features; len(got) != 1 || got[0].ID != "billing" {
		t.Fatalf("the Features directory must drop the archived feature: %v", got)
	}
	tmpl, err := newPageTemplate()
	if err != nil {
		t.Fatal(err)
	}
	var rendered strings.Builder
	view := &featurePageView{ID: "catalog", Title: "Catalog", Plan: sources.document.Features[1].Plan}
	if err := tmpl.ExecuteTemplate(&rendered, "feature-page", view); err != nil {
		t.Fatal(err)
	}
	if html := rendered.String(); !strings.Contains(html, "data-feature-archived") || !strings.Contains(html, "Changing with the Swarm work") || !strings.Contains(html, "feature restore --feature catalog") {
		t.Fatalf("the archived feature page must say it is archived: %s", html)
	}
}
