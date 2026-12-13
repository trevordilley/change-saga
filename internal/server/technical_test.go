package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// technicalFixture writes a Component with two revisions and a System pinning
// its first revision, through the real inventory writer.
func technicalFixture(t *testing.T) (root, repo string) {
	t.Helper()
	root, repo = termSaga(t)
	commit := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	digest, err := coderef.DigestRange([]byte(serverKinds), 6, 6)
	if err != nil {
		t.Fatal(err)
	}
	code := []requirements.Evidence{{Reference: coderef.Reference{Commit: commit, Path: "kinds.go", Start: 6, End: 6, Digest: digest, Note: "Exact declaration provenance."}}}
	store := "urn:change-saga:test:component:store"
	reader := "urn:change-saga:test:component:reader"
	for _, id := range []string{"store", "reader"} {
		if _, err := requirements.WriteTechnical(root, "test", "component", id, "r1", nil, requirements.TechnicalDefinition{Name: strings.ToUpper(id[:1]) + id[1:], Explanation: "The " + id + " of flag values.", Code: code}, true); err != nil {
			t.Fatal(err)
		}
	}
	system := requirements.TechnicalDefinition{Name: "Flags", Explanation: "Reads flags from the store.", Code: code,
		Components:   []saga.DocumentationLink{{Target: reader, Revision: currentServerPin(t, root, reader)}, {Target: store, Revision: currentServerPin(t, root, store)}},
		Interactions: []requirements.Interaction{{ID: "read", From: reader, To: store, Description: "Reads a flag value.", Code: code}}}
	if _, err := requirements.WriteTechnical(root, "test", "system", "flags", "r1", nil, system, true); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	if _, err := requirements.WriteTechnical(root, "test", "component", "store", "r2", []string{store + ":revision:r1"}, requirements.TechnicalDefinition{Name: "FlagStore", Explanation: "The revised store.", Code: code}, false); err != nil {
		t.Fatal(err)
	}
	return root, repo
}

func technicalGet(t *testing.T, mux http.Handler, path string) (int, string) {
	t.Helper()
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	return rr.Code, rr.Body.String()
}

func TestTechnicalDesignPageListsDefinitionsWithoutInferringIntent(t *testing.T) {
	t.Parallel()
	root, repo := technicalFixture(t)
	mux := newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)})
	// The landing page names the areas and what each holds; it is not the
	// directories themselves.
	status, body := technicalGet(t, mux, "/technical")
	if status != 200 {
		t.Fatalf("technical page: %d %s", status, body)
	}
	for _, want := range []string{
		`data-technical-page="landing"`, `data-technical-essay`, `href="/technical/whiteboards/infrastructure">Infrastructure</a>`,
		`href="/technical/whiteboards/data-flows">Data flows</a>`,
		`href="/technical/erd">ERD</a>`, "Not authored yet",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("technical landing lost %s: %s", want, body)
		}
	}
	for _, unwanted := range []string{`data-technical-kind=`, `data-directory=`, `data-technical-data-model`} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("technical landing still renders %s", unwanted)
		}
	}
	status, body = technicalGet(t, mux, "/technical/systems")
	for _, want := range []string{
		`data-technical-page="systems"`, `data-technical-kind="system"`, `href="/technical/system/flags"`,
		`<span class="directory-gap">unspecified</span>`, `data-directory-target="urn:change-saga:test:system:flags"`,
		`<a href="/technical">Technical design</a><span>/</span><strong>Systems</strong>`, `action="/technical/systems"`,
	} {
		if status != 200 || !strings.Contains(body, want) {
			t.Fatalf("systems page lost %s: %d %s", want, status, body)
		}
	}
	if strings.Contains(body, `data-technical-kind="component"`) || strings.Contains(body, `technical-area-page technical-erd-page"`) {
		t.Fatal("systems page lists Components or takes the ERD page's full width")
	}
	status, body = technicalGet(t, mux, "/technical/components")
	for _, want := range []string{`data-technical-kind="component"`, `href="/technical/component/store"`, "FlagStore", `action="/technical/components"`} {
		if status != 200 || !strings.Contains(body, want) {
			t.Fatalf("components page lost %s: %d %s", want, status, body)
		}
	}
	status, body = technicalGet(t, mux, "/technical/components?q=reader")
	if status != 200 || !strings.Contains(body, `data-directory-row="store" data-directory-text=`) || !strings.Contains(body, `hidden data-directory-row="store"`) {
		t.Fatalf("server filter did not hide non-matching rows: %s", body)
	}
	status, body = technicalGet(t, mux, "/")
	if status != 200 || !strings.Contains(body, `data-overview-part="Technical design"`) || !strings.Contains(body, "Approach · ERD · Infrastructure · Data flows") {
		t.Fatalf("overview directory lost Technical design: %s", body)
	}
}

func TestTechnicalEntityPageRendersExactPin(t *testing.T) {
	t.Parallel()
	root, repo := technicalFixture(t)
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	oldPin := inventory.Find("urn:change-saga:test:system:flags").CurrentRevision.Components[1].Revision
	newPin := currentServerPin(t, root, "urn:change-saga:test:component:store")
	mux := newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)})
	status, body := technicalGet(t, mux, "/technical/component/store")
	if status != 200 || !strings.Contains(body, `data-technical-revision="`+newPin+`"`) || !strings.Contains(body, "<h1>FlagStore</h1>") || strings.Contains(body, `data-technical-pin-status`) {
		t.Fatalf("current definition: %d %s", status, body)
	}
	status, body = technicalGet(t, mux, technicalHref("component", "store", oldPin))
	for _, want := range []string{`data-technical-revision="` + oldPin + `"`, "<h1>Store</h1>", `data-technical-pin-status="stale"`, "its evidence pin is unchanged", `href="/technical/component/store">Read the current definition`, "Exact declaration provenance."} {
		if status != 200 || !strings.Contains(body, want) {
			t.Fatalf("saved revision lost %s: %d %s", want, status, body)
		}
	}
	// A System's members open their own pinned pages, not the latest revision.
	status, body = technicalGet(t, mux, "/technical/system/flags")
	if status != 200 || !strings.Contains(body, `href="`+technicalHref("component", "store", oldPin)+`"`) || strings.Contains(body, `data-documentation-target="urn:change-saga:test:component:store"`) {
		t.Fatalf("system members: %d %s", status, body)
	}
	for _, path := range []string{technicalHref("component", "store", "sha256:"+strings.Repeat("f", 64)), "/technical/component/absent", "/technical/entity/store"} {
		if status, _ := technicalGet(t, mux, path); status != 404 {
			t.Fatalf("%s: %d", path, status)
		}
	}
	if _, err := requirements.SetTechnicalState(root, "test", "component", "store", "retired", "retired", "Replaced by the remote store", []string{"urn:change-saga:test:component:store:event:active"}); err != nil {
		t.Fatal(err)
	}
	status, body = technicalGet(t, mux, "/technical/component/store")
	if status != 200 || !strings.Contains(body, `data-technical-pin-status="retired"`) || !strings.Contains(body, "Replaced by the remote store") {
		t.Fatalf("retirement hidden: %d %s", status, body)
	}
}

func TestTechnicalEntityPageNamesCompetingHeads(t *testing.T) {
	t.Parallel()
	root, repo := technicalFixture(t)
	target := "urn:change-saga:test:component:store"
	relative := requirements.TechnicalPath("component", "store")
	legacyServerTestPackage(t, root, relative, "record", target, requirements.TechnicalSchema("component", "-revision"), requirements.TechnicalSchema("component", "-event"), 5, "r1", "active")
	revisions := filepath.Join(root, relative, "revisions")
	raw, err := os.ReadFile(filepath.Join(revisions, "r1.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"r2", "r3"} {
		var value map[string]any
		json.Unmarshal(raw, &value)
		value["id"], value["parents"], value["name"] = id, []string{target + ":revision:r1"}, "Branch "+id
		b, _ := json.Marshal(value)
		writeServerFile(t, filepath.Join(revisions, id+".json"), string(b))
	}
	mux := newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)})
	status, body := technicalGet(t, mux, "/technical/component/store")
	if status != 200 || !strings.Contains(body, `data-technical-conflict`) || !strings.Contains(body, "No current content is selected") || strings.Contains(body, "data-documentation-view") {
		t.Fatalf("conflict: %d %s", status, body)
	}
	for _, head := range []string{"r2", "r3"} {
		if !strings.Contains(body, `<code>`+head+`</code>`) {
			t.Fatalf("conflict hid head %s: %s", head, body)
		}
	}
	if status, _ := technicalGet(t, mux, "/technical/component/store?revision=r3"); status != 410 {
		t.Fatal("legacy revision selector accepted", status)
	}
	status, body = technicalGet(t, mux, "/technical/components")
	if status != 200 || !strings.Contains(body, "2 competing legacy definitions") {
		t.Fatalf("directory hid the conflict: %s", body)
	}
}

func TestTechnicalUsagesFollowItemPins(t *testing.T) {
	t.Parallel()
	target := "urn:change-saga:test:component:store"
	pin := func(revision string) *saga.DocumentationLink {
		return &saga.DocumentationLink{Target: target, Revision: "sha256:" + strings.Repeat(map[string]string{"r1": "a", "r2": "b"}[revision], 64)}
	}
	item := func(slide, id string, link *saga.DocumentationLink) *saga.Item {
		return &saga.Item{ItemManifest: saga.ItemManifest{ID: id, Label: id, Documentation: link}, Target: "urn:change-saga:test:slide:" + slide + ":item:" + id}
	}
	deck := &saga.Deck{Target: "urn:change-saga:test:deck:flags", DeckManifest: saga.DeckManifest{Title: "Flags deck"}, Slides: []*saga.Slide{
		{Target: "urn:change-saga:test:slide:read", SlideManifest: saga.SlideManifest{Title: "Reading flags"}, Items: []*saga.Item{item("read", "store", pin("r1")), item("read", "other", nil)}},
		{Target: "urn:change-saga:test:slide:write", SlideManifest: saga.SlideManifest{Title: "Writing flags"}, Items: []*saga.Item{item("write", "store", pin("r2"))}},
	}}
	review := &saga.Review{ReviewManifest: saga.ReviewManifest{ID: "pr-7", Title: "Flag storage"}, Deck: &saga.Deck{DeckManifest: saga.DeckManifest{Title: "Review"}, Slides: []*saga.Slide{
		{Target: "urn:change-saga:test:review:pr-7:slide:store", SlideManifest: saga.SlideManifest{Title: "Store"}, Items: []*saga.Item{{ItemManifest: saga.ItemManifest{ID: "store", Label: "Store", Documentation: pin("r2")}, Target: "urn:change-saga:test:review:pr-7:slide:store:item:store"}}},
	}}}
	document := &saga.Saga{Section: &saga.Section{Target: "urn:change-saga:test"}, Decks: []*saga.Deck{deck}, Reviews: []*saga.Review{review},
		Features: []*saga.Feature{{ID: "core", Title: "Core", Decks: []*saga.Deck{deck}}}}
	inventory := requirements.Inventory{SagaID: "test", Records: []requirements.TechnicalRecord{{Kind: "component", Target: target,
		Revisions:       []requirements.TechnicalRevision{{ID: "sha256-" + strings.Repeat("a", 64)}, {ID: "sha256-" + strings.Repeat("b", 64)}},
		CurrentRevision: &requirements.TechnicalRevision{ID: "sha256-" + strings.Repeat("b", 64)}, CurrentLifecycle: &requirements.TechnicalEvent{State: "active"}}}}
	view := indexTechnicalUsages(nil, document, inventory).view(target)
	if view.Total != 3 || view.Current != 2 || len(view.Usages) != 3 {
		t.Fatalf("usages: %#v", view)
	}
	first := view.Usages[0]
	if first.Status != "stale" || first.Feature != "Core" || first.Slide != "Reading flags" || first.PinHref != technicalPinHref(*pin("r1")) {
		t.Fatalf("stale implementation usage: %#v", first)
	}
	last := view.Usages[2]
	if last.Context != "Review" || last.Href != "/reviews/pr-7#"+domID("urn:change-saga:test:review:pr-7:slide:store:item:store") || last.Status != "current" {
		t.Fatalf("review usage: %#v", last)
	}
}

func TestTechnicalNewnessNeedsANamedComparison(t *testing.T) {
	t.Parallel()
	root, repo := technicalFixture(t)
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-m", "inventory on main")
	serverGit(t, repo, "checkout", "-b", "cache")
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	reader := inventory.Find("urn:change-saga:test:component:reader")
	definition := reader.CurrentRevision.TechnicalDefinition
	if _, err := requirements.WriteTechnical(root, "test", "component", "cache", "r1", nil, definition, true); err != nil {
		t.Fatal(err)
	}
	definition.Explanation = "Reads through the cache."
	if _, err := requirements.WriteTechnical(root, "test", "component", "reader", "r2", []string{reader.Target + ":revision:r1"}, definition, false); err != nil {
		t.Fatal(err)
	}
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-m", "cache")

	observing := newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)})
	if _, body := technicalGet(t, observing, "/technical/components"); strings.Contains(body, "Since ") || strings.Contains(body, "data-technical-newness") {
		t.Fatal("observing one commit claimed newness without a comparison")
	}
	comparing := newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t), rng: gitdiff.Range{Against: "main"}})
	status, body := technicalGet(t, comparing, "/technical/components")
	if status != 200 || !strings.Contains(body, `data-technical-newness="true"`) || !strings.Contains(body, "Since main") {
		t.Fatalf("comparison newness missing: %d %s", status, body)
	}
	for id, want := range map[string]string{"cache": "new", "reader": "revised", "store": "unchanged"} {
		row := body[strings.Index(body, `data-directory-row="`+id+`"`):]
		row = row[:strings.Index(row, "</tr>")]
		if !strings.HasSuffix(row, "<td>"+want+"</td>") {
			t.Fatalf("%s newness: want %s in %s", id, want, row)
		}
	}
	status, body = technicalGet(t, comparing, "/technical/component/cache")
	if status != 200 || !strings.Contains(body, `data-newness="new"`) || !strings.Contains(body, "Since main: new") {
		t.Fatalf("entity newness: %d %s", status, body)
	}
}
