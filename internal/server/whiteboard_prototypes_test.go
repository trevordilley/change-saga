package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/requirements"
)

func TestWhiteboardPrototypeExactSourcesAndCanonicalPage(t *testing.T) {
	root, repo := termSaga(t)
	// Content-addressed prototype assets under t.TempDir can exceed Git for
	// Windows' legacy path limit. Keep this setting local to the fixture.
	serverGit(t, root, "config", "core.longpaths", "true")
	source := filepath.Join(t.TempDir(), "index.html")
	writeServerFile(t, source, `<!doctype html><button id="try">Original</button>`)
	target := "urn:change-saga:test:prototype:demo"
	if _, err := prototypes.AddHTML(root, "test", prototypes.AddHTMLInput{Feature: "core", ID: "demo", Title: "Original prototype", State: prototypes.StateReady, SourcePath: source}); err != nil {
		t.Fatal(err)
	}
	registry, err := prototypes.Load(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	revision := *registry.Find("demo").CurrentRevision
	digest, _ := currentrecord.Digest(revision)
	requirementsDoc, err := requirements.Load(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	storyPin, _ := currentrecord.Digest(*requirementsDoc.FindStory("sit").CurrentRevision)
	if _, err := prototypes.AddAnnotation(root, "test", prototypes.AddAnnotationInput{ID: "demo-story", Prototype: target, Target: "urn:change-saga:test:story:sit", Rationale: "Try the assessment flow", PrototypeRevision: digest, StoryRevision: storyPin, Selector: prototypes.Selector{Kind: prototypes.SelectorElement, ElementID: "try"}}); err != nil {
		t.Fatal(err)
	}
	doc := diagram.Document{Version: 1, Width: 1400, Height: 900, Elements: []diagram.Element{{ID: "demo", Kind: "prototype", Label: "Try assessment", Summary: "A working assessment preview", X: 100, Y: 200, Width: 800, Height: 550, Style: "primary", Source: &diagram.SourceReference{Target: target, Revision: digest}}}}
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "architecture", "", "", "Architecture", doc); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	writeServerFile(t, source, `<!doctype html><button>Replacement</button>`)
	if _, err := prototypes.Revise(root, "test", prototypes.ReviseInput{Prototype: target, Title: "Replacement", State: prototypes.StateRetired, HTMLSourcePath: source}); err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		recorder := httptest.NewRecorder()
		newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)}).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		return recorder
	}
	board := get("/technical/whiteboards/architecture")
	for _, want := range []string{`data-whiteboard-prototype="demo"`, `data-prototype-state="Retired"`, `Navigate canvas`, `Open prototype`, `Stale reference`, digest} {
		if !strings.Contains(board.Body.String(), want) {
			t.Fatalf("board missing %s: %s", want, board.Body.String())
		}
	}
	if strings.Contains(board.Body.String(), `<iframe`) || strings.Contains(board.Body.String(), `data-prototype-activate`) {
		t.Fatal("board must load frames by viewport without activation controls")
	}
	href := prototypeHref("demo") + "?" + url.Values{"content_digest": {digest}}.Encode()
	page := get(href)
	if page.Code != 200 || !strings.Contains(page.Body.String(), "Original prototype") || !strings.Contains(page.Body.String(), "Try the assessment flow") || !strings.Contains(page.Body.String(), "retired") {
		t.Fatalf("canonical saved page lost content, annotation or state: %d %s", page.Code, page.Body.String())
	}
	file := get(prototypeFileHref("demo", revision.ID, revision.Source.Entrypoint))
	if file.Code != 200 || !strings.Contains(file.Body.String(), "Original") || strings.Contains(file.Body.String(), "Replacement") {
		t.Fatalf("source substituted: %d %s", file.Code, file.Body.String())
	}
	if !strings.HasPrefix(file.Header().Get("Content-Security-Policy"), "sandbox allow-scripts;") {
		t.Fatal("resource lost sandbox")
	}
	if got := get(prototypeFileHref("demo", revision.ID, "html/../../saga.json")); got.Code == 200 {
		t.Fatal("resource escaped package")
	}
	missing := get(prototypeHref("demo") + "?content_digest=sha256:" + strings.Repeat("f", 64))
	if missing.Code != 200 || !strings.Contains(missing.Body.String(), "Nothing was substituted") || strings.Contains(missing.Body.String(), `<iframe`) {
		t.Fatal("missing saved pin fell back to current")
	}
	os.RemoveAll(filepath.Join(root, "___features/core.feature/___requirements/prototypes/demo.prototype"))
	board = get("/technical/whiteboards/architecture")
	if board.Code != 200 || !strings.Contains(board.Body.String(), "Missing saved prototype source") || strings.Contains(board.Body.String(), `type="button" data-prototype-activate`) {
		t.Fatal("missing source erased board or retained play", board.Code)
	}
}
