package changeview

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func retainedFixture(t *testing.T) (string, string, string, string, string, string) {
	t.Helper()
	repo := t.TempDir()
	moveGit(t, repo, "init", "-q", "-b", "main")
	root := filepath.Join(repo, "app.saga")
	moveWrite(t, repo, "app.saga/saga.json", `{"$schema":"https://changesaga.dev/schema/v5/saga.schema.json","version":5,"id":"test","title":"Test","source":{"repository":"https://example.test/app.git"}}`)
	moveWrite(t, repo, "prototype/index.html", "<h1>old</h1>")
	moveWrite(t, repo, "source.go", "old source\n")
	definition := requirements.TechnicalDefinition{Name: "Store", Explanation: "First", Code: []requirements.Evidence{{Reference: coderef.Reference{Commit: strings.Repeat("a", 40), Path: "source.go", Start: 1, End: 1, Digest: "sha256:" + strings.Repeat("a", 64), Note: "Exact declaration"}}}}
	board := diagram.Document{Version: 1, Width: 800, Height: 500, Elements: []diagram.Element{{ID: "owner", Kind: "node", Shape: "rect", Label: "First", X: 10, Y: 10, Width: 200, Height: 100, Style: "normal"}}}
	write := func(initial bool) {
		t.Helper()
		moveWrite(t, repo, filepath.ToSlash(filepath.Join(filepath.Base(root), "saga.json")), `{"version":5,"id":"test","title":"`+definition.Explanation+`","source":{"repository":"https://example.test/app.git"}}`)
		if _, err := requirements.WriteTechnical(root, "test", "component", "store", "", nil, definition, initial); err != nil {
			t.Fatal(err)
		}
		if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "map", "", "", "Map", board); err != nil {
			t.Fatal(err)
		}
	}
	write(true)
	first := moveCommit(t, repo, "Introduce documentation")
	inv, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	technicalPin, _ := currentrecord.Digest(inv.Records[0].Revisions[0])
	saved, err := requirements.LoadWhiteboard(root, "test", "map", "")
	if err != nil {
		t.Fatal(err)
	}
	boardPin, _ := currentrecord.Digest(*saved)
	definition.Explanation = "Second"
	board.Elements[0].Label = "Second"
	write(false)
	selected := moveCommit(t, repo, "Revise documentation")
	moveGit(t, repo, "mv", "app.saga", "change.saga")
	moved := moveCommit(t, repo, "Move documentation")
	root = filepath.Join(repo, "change.saga")
	definition.Explanation = "Future"
	board.Elements[0].Label = "Future"
	write(false)
	moveWrite(t, repo, "prototype/index.html", "<h1>future</h1>")
	moveWrite(t, repo, "source.go", "future source\n")
	moveCommit(t, repo, "Future documentation")
	moveWrite(t, repo, "source.go", "dirty source\n")
	moveWrite(t, repo, "prototype/index.html", "dirty prototype")
	moveGit(t, repo, "add", "source.go")
	moveWrite(t, repo, "source.go", "dirty unstaged source\n")
	moveGit(t, repo, "config", "test.retained", "unchanged")
	return repo, first, selected, moved, technicalPin, boardPin
}

func retainedState(t *testing.T, repo string) []string {
	t.Helper()
	index := moveGit(t, repo, "rev-parse", "--git-path", "index")
	if !filepath.IsAbs(index) {
		index = filepath.Join(repo, index)
	}
	data, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	config := moveGit(t, repo, "config", "--local", "--list")
	return []string{moveGit(t, repo, "symbolic-ref", "HEAD"), moveGit(t, repo, "rev-parse", "HEAD"), moveGit(t, repo, "diff"), moveGit(t, repo, "diff", "--cached"), string(data), config}
}

func TestRetainedHistoryOutsideGitAndMovedPaths(t *testing.T) {
	ctx := context.Background()
	repo, first, selected, moved, technicalPin, boardPin := retainedFixture(t)
	before := retainedState(t, repo)
	live := Location{Repo: repo, Path: "change.saga"}
	for _, test := range []struct{ head, path string }{{selected, "app.saga"}, {moved, "change.saga"}} {
		t.Run(test.path, func(t *testing.T) {
			root, err := extract(ctx, live, test.head, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Locate(ctx, root); err == nil {
				t.Fatal("fixture is still inside Git")
			}
			location := Location{Repo: repo, Path: test.path}
			for _, urn := range []string{"urn:change-saga:test:component:store", "urn:change-saga:test:whiteboard:map"} {
				history, err := NodeHistoryWithOptions(ctx, root, urn, HistoryOptions{Location: &location, SagaHead: test.head, SourceRepository: repo})
				if err != nil || history.Uncommitted || len(history.Events) != 2 || history.Events[0].Head != selected || history.Introduced == nil || history.Introduced.Head != first {
					t.Fatalf("retained history = %+v, %v", history, err)
				}
			}
			source := currentrecord.GitSource{Repository: repo, SagaPath: test.path, Commit: test.head}
			futureBoard, err := requirements.LoadWhiteboard(filepath.Join(repo, "change.saga"), "test", "map", "")
			if err != nil {
				t.Fatal(err)
			}
			futurePin, _ := currentrecord.Digest(*futureBoard)
			if _, err := requirements.LoadWhiteboardWithOptions(root, "test", "map", futurePin, requirements.LoadOptions{GitSource: &source}); err == nil {
				t.Fatal("future board pin escaped selected history bound")
			}
			missingSource := source
			missingSource.Repository = filepath.Join(t.TempDir(), "missing")
			if _, err := requirements.LoadWhiteboardWithOptions(root, "test", "map", boardPin, requirements.LoadOptions{GitSource: &missingSource}); err == nil {
				t.Fatal("missing historical board database accepted")
			}
			inv, err := requirements.LoadInventory(root, "test", source)
			if err != nil {
				t.Fatal(err)
			}
			old := inv.Pinned(requirements.DocumentationLink{Target: "urn:change-saga:test:component:store", Revision: technicalPin})
			if old == nil || old.Explanation != "First" {
				t.Fatalf("saved technical = %+v", old)
			}
			board, err := requirements.LoadResolvedWhiteboardWithOptions(root, "test", "map", boardPin, requirements.LoadOptions{GitSource: &source})
			if err != nil || board.Revision.Document.Elements[0].Label != "First" {
				t.Fatalf("saved board = %+v, %v", board, err)
			}
			pin, err := prototypes.ResolveRepoSource(ctx, repo, "prototype/index.html", "prototype", first)
			if err != nil {
				t.Fatal(err)
			}
			blob, ok := prototypes.ReadRepoFile(ctx, repo, pin, "index.html")
			if !ok || string(blob) != "<h1>old</h1>" {
				t.Fatalf("prototype = %q, %v", blob, ok)
			}
			resolver, err := coderesolve.New(ctx, repo)
			if err != nil {
				t.Fatal(err)
			}
			defer resolver.Close()
			evidence, err := resolver.Author(ctx, coderef.Location{Commit: first, Path: "source.go", Start: 1, End: 1}, "old declaration")
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := resolver.Find(ctx, evidence, first); !ok {
				t.Fatal("exact old code evidence unavailable")
			}
			doc, _, err := saga.Load(root)
			if err != nil {
				t.Fatal(err)
			}
			layers, _, err := Open(ctx, OpenOptions{SagaRoot: root, Document: doc, Checkout: repo, SourceRepository: repo, Location: &location, SagaHead: test.head, Changes: gitdiff.ChangeSet{BaseOID: first, HeadOID: test.head}})
			if err != nil || layers.Saga.Head.Commit != test.head || layers.Saga.Base.Commit != first || len(layers.Changed) != 1 {
				t.Fatalf("retained layers = %+v, %v", layers, err)
			}
			// Direct Compute callers cannot label a selected tree as live or read a
			// later Saga side outside the retained history bound.
			direct, _, err := Compute(ctx, Options{SagaRoot: root, Document: doc, Location: location, SagaHead: test.head})
			if err != nil || direct.Saga.Head.Source != SideGit || direct.Saga.Head.Commit != test.head {
				t.Fatalf("direct retained side = %+v, %v", direct.Saga.Head, err)
			}
			future := moveGit(t, repo, "rev-parse", "HEAD")
			if _, _, err := Compute(ctx, Options{SagaRoot: root, Document: doc, Location: location, SagaHead: test.head, Head: future}); err == nil {
				t.Fatal("Compute read a later Saga head")
			}
			if _, _, err := Open(ctx, OpenOptions{SagaRoot: root, Document: doc, Location: &location, SagaHead: test.head, SourceRepository: repo, Changes: gitdiff.ChangeSet{BaseOID: future, HeadOID: test.head}}); err == nil {
				t.Fatal("Open read a later Saga base")
			}
			for _, change := range layers.Changed {
				if change.After == nil || strings.Contains(change.After.Text, "Future") {
					t.Fatalf("future change leaked: %+v", change)
				}
			}
			broken := location
			broken.Repo = filepath.Join(t.TempDir(), "missing")
			if history, err := NodeHistoryWithOptions(ctx, root, "urn:change-saga:test:component:store", HistoryOptions{Location: &broken, SagaHead: test.head}); err == nil {
				t.Fatalf("missing original fabricated history: %+v", history)
			}
			if _, err := NodeHistoryWithOptions(ctx, root, "urn:change-saga:test:component:store", HistoryOptions{Location: &location, SagaHead: test.head, SourceRepository: broken.Repo}); err == nil {
				t.Fatal("missing source accepted")
			}
			if _, err := NodeHistoryWithOptions(ctx, root, "urn:change-saga:test:component:store", HistoryOptions{Location: &location, SagaHead: strings.Repeat("f", 40)}); err == nil {
				t.Fatal("missing selected commit accepted")
			}
		})
	}
	if after := retainedState(t, repo); !reflect.DeepEqual(before, after) {
		t.Fatal("original branch/files/index/config changed")
	}
	// The no-option wrapper still reports live, dirty record authoring.
	file := filepath.Join(repo, "change.saga/___whiteboards/map/current.json")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(strings.ReplaceAll(string(data), "Future", "Dirty")), 0o644); err != nil {
		t.Fatal(err)
	}
	liveHistory, err := NodeHistory(ctx, filepath.Join(repo, "change.saga"), "urn:change-saga:test:whiteboard:map")
	if err != nil || !liveHistory.Uncommitted || len(liveHistory.Events) != 3 {
		t.Fatalf("live history changed: %+v, %v", liveHistory, err)
	}
}

func writeRetainedCursor(t *testing.T, repo, dir, commit string) {
	t.Helper()
	data, err := json.Marshal(saga.Cursor{Version: saga.CursorVersion, Commit: commit})
	if err != nil {
		t.Fatal(err)
	}
	moveWrite(t, repo, dir+"/"+saga.CursorName, string(data))
}

func TestRetainedCompanionHistoryAndCursorLayers(t *testing.T) {
	ctx := context.Background()
	source := t.TempDir()
	moveGit(t, source, "init", "-q", "-b", "main")
	moveWrite(t, source, "app.go", "first\n")
	first := moveCommit(t, source, "First source")
	moveWrite(t, source, "app.go", "second\n")
	second := moveCommit(t, source, "Second source")
	moveWrite(t, source, "app.go", "future\n")
	future := moveCommit(t, source, "Future source")
	repo := t.TempDir()
	moveGit(t, repo, "init", "-q", "-b", "main")
	moveWrite(t, repo, "app.saga/saga.json", `{"version":5,"id":"test","title":"Test","source":{"repository":"https://example.test/app.git"}}`)
	board := diagram.Document{Version: 1, Width: 800, Height: 500, Elements: []diagram.Element{{ID: "n", Kind: "node", Shape: "rect", Label: "First", X: 1, Y: 1, Width: 500, Height: 100, Style: "normal"}}}
	root := filepath.Join(repo, "app.saga")
	if _, err := requirements.PublishWhiteboard(ctx, root, "test", "map", "", "", "Map", board); err != nil {
		t.Fatal(err)
	}
	writeRetainedCursor(t, repo, "app.saga", first)
	sagaFirst := moveCommit(t, repo, "First Saga")
	board.Elements[0].Label = "Second"
	if _, err := requirements.PublishWhiteboard(ctx, root, "test", "map", "", "", "Map", board); err != nil {
		t.Fatal(err)
	}
	writeRetainedCursor(t, repo, "app.saga", second)
	selected := moveCommit(t, repo, "Second Saga")
	// A later authored edit at the same cursor is the selected authored head.
	board.Elements[0].Label = "Selected unchanged cursor"
	if _, err := requirements.PublishWhiteboard(ctx, root, "test", "map", "", "", "Map", board); err != nil {
		t.Fatal(err)
	}
	selected = moveCommit(t, repo, "Selected Saga")
	writeRetainedCursor(t, repo, "app.saga", future)
	moveCommit(t, repo, "Future Saga")
	writeRetainedCursor(t, repo, "app.saga", future)
	location := Location{Repo: repo, Path: "app.saga"}
	archive, err := extract(ctx, location, selected, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	history, err := NodeHistoryWithOptions(ctx, archive, "urn:change-saga:test:whiteboard:map", HistoryOptions{Location: &location, SagaHead: selected, SourceRepository: source})
	if err != nil || len(history.Events) != 3 || history.Events[0].Head != second || history.Events[2].Head != first {
		t.Fatalf("companion history = %+v, %v", history, err)
	}
	cursors, err := CursorHistoryAt(ctx, location, selected)
	if err != nil || len(cursors) != 2 || cursors[0].Cursor != second {
		t.Fatalf("bounded cursors = %+v, %v", cursors, err)
	}
	doc, _, err := saga.Load(archive)
	if err != nil {
		t.Fatal(err)
	}
	layers, _, err := Open(ctx, OpenOptions{SagaRoot: archive, Document: doc, Checkout: source, SourceRepository: source, Location: &location, SagaHead: selected, Changes: gitdiff.ChangeSet{BaseOID: first, HeadOID: second}})
	if err != nil || layers.Saga.Base.Commit != sagaFirst || layers.Saga.Head.Commit != selected {
		t.Fatalf("companion layers = %+v, %v", layers, err)
	}
	_, _, err = Open(ctx, OpenOptions{SagaRoot: archive, Document: doc, Checkout: source, SourceRepository: source, Location: &location, SagaHead: selected, Changes: gitdiff.ChangeSet{BaseOID: first, HeadOID: future}})
	if err == nil {
		t.Fatal("future cursor mapping leaked")
	}
	// Missing current mapping is an error even when future history supplies one.
	moveGit(t, repo, "rm", "app.saga/"+saga.CursorName)
	board.Elements[0].Label = "Missing cursor"
	if _, err := requirements.PublishWhiteboard(ctx, root, "test", "map", "", "", "Map", board); err != nil {
		t.Fatal(err)
	}
	missing := moveCommit(t, repo, "Remove cursor")
	badRoot, err := extract(ctx, location, missing, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NodeHistoryWithOptions(ctx, badRoot, "urn:change-saga:test:whiteboard:map", HistoryOptions{Location: &location, SagaHead: missing, SourceRepository: source}); err == nil {
		t.Fatal("missing event cursor fabricated comparison")
	}
}

func TestRetainedReviewLinksUseCapturedExactRanges(t *testing.T) {
	ctx := context.Background()
	repo, first, selected, _, _, _ := retainedFixture(t)
	urn := "urn:change-saga:test:component:store"
	itemDeck := &saga.Deck{Slides: []*saga.Slide{{SlideManifest: saga.SlideManifest{ID: "why"}, Items: []*saga.Item{{ItemManifest: saga.ItemManifest{Record: urn}}}}}}
	document := &saga.Saga{Reviews: []*saga.Review{
		{ReviewManifest: saga.ReviewManifest{ID: "moving", Title: "Moving", Base: first}},
		{ReviewManifest: saga.ReviewManifest{ID: "captured", Title: "Captured", Base: "main"}},
		{ReviewManifest: saga.ReviewManifest{ID: "frozen", Title: "Frozen", Merged: &saga.ReviewMerge{Base: first, Head: selected, Landed: selected}}},
		{ReviewManifest: saga.ReviewManifest{ID: "missing", Title: "Missing", Merged: &saga.ReviewMerge{Base: first, Head: strings.Repeat("f", 40), Landed: selected}}, Deck: itemDeck},
	}}
	before, _ := json.Marshal(document)
	touched := []commitInfo{{Reason: Reason{Commit: selected}}}
	links, diagnostics := capturedReviewLinks(ctx, repo, "selected.saga", document, urn, touched, map[string]HistoryRange{"captured": {Base: first, Head: selected}})
	if len(links) != 3 || links[0].ID != "captured" || links[0].Merged != nil || links[1].ID != "frozen" || links[2].ID != "missing" || len(diagnostics) != 2 {
		t.Fatalf("captured review links = %+v, %+v", links, diagnostics)
	}
	if got := strings.Join(links[2].Because, " | "); strings.Contains(got, "changed in") || !strings.Contains(got, "points at it") {
		t.Fatalf("missing exact range substituted landed/parent: %s", got)
	}
	after, _ := json.Marshal(document)
	if string(before) != string(after) {
		t.Fatal("review provenance mutated by read")
	}
	// Live range resolution still follows today's branch through the wrapper.
	if live := reviewLinks(ctx, repo, "live.saga", document, urn, touched); len(live) == 0 || live[0].ID != "moving" {
		t.Fatal("native review links disappeared")
	}
}

func TestRetainedHistoryAtFirstSagaCreationAndCommandLocation(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()
	moveGit(t, repo, "init", "-q", "-b", "main")
	moveWrite(t, repo, "source.go", "source before documentation\n")
	parent := moveCommit(t, repo, "Source before Saga")
	root := filepath.Join(repo, "app.saga")
	moveWrite(t, repo, "app.saga/saga.json", `{"version":5,"id":"test","title":"Test","source":{"repository":"https://example.test/app.git"}}`)
	board := diagram.Document{Version: 1, Width: 800, Height: 500, Elements: []diagram.Element{{ID: "n", Kind: "node", Shape: "rect", Label: "First", X: 1, Y: 1, Width: 500, Height: 100, Style: "normal"}}}
	if _, err := requirements.PublishWhiteboard(ctx, root, "test", "map", "", "", "Map", board); err != nil {
		t.Fatal(err)
	}
	first := moveCommit(t, repo, "First Saga and record")
	location := Location{Repo: repo, Path: "app.saga"}
	archive, err := extract(ctx, location, first, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	doc, validation, err := saga.Load(archive)
	if err != nil || !validation.Valid {
		t.Fatalf("archive load: %v, %+v", err, validation)
	}
	doc.Reviews = []*saga.Review{{ReviewManifest: saga.ReviewManifest{ID: "first", Title: "First review", Merged: &saga.ReviewMerge{Base: parent, Head: first, Landed: first}}}}
	options := HistoryOptions{Document: doc, Location: &location, SagaHead: first, SourceRepository: repo, OpenRoot: root}
	history, err := NodeHistoryWithOptions(ctx, archive, "urn:change-saga:test:whiteboard:map", options)
	if err != nil || len(history.Events) != 1 || history.Uncommitted || history.Introduced == nil || history.Introduced.Head != first || len(history.Replaced) != 0 {
		t.Fatalf("first Saga history: %+v, %v", history, err)
	}
	if len(history.Reviews) != 1 || len(history.Events[0].Open) == 0 || history.Events[0].Open[len(history.Events[0].Open)-1] != root || history.Reviews[0].Open[len(history.Reviews[0].Open)-1] != root {
		t.Fatalf("retained command location: %+v", history)
	}
	encoded, err := json.Marshal(history)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), archive) {
		t.Fatalf("borrowed root escaped: %s", encoded)
	}
	options.OpenRoot = ""
	portable, err := NodeHistoryWithOptions(ctx, archive, "urn:change-saga:test:whiteboard:map", options)
	if err != nil || len(portable.Events[0].Open) != 0 || len(portable.Reviews[0].Open) != 0 {
		t.Fatalf("captured hints without retained location: %+v, %v", portable, err)
	}
	encoded, err = json.Marshal(portable)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), archive) {
		t.Fatalf("borrowed root escaped without hint: %s", encoded)
	}
	live, err := NodeHistory(ctx, root, "urn:change-saga:test:whiteboard:map")
	if err != nil || live.Events[0].Open[len(live.Events[0].Open)-1] != root {
		t.Fatalf("live command changed: %+v, %v", live, err)
	}
	// The absent parent Saga above is valid; an actual inability to allocate
	// the replacement reader's temporary directory is a captured read failure.
	missingTemp := filepath.Join(t.TempDir(), "missing")
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, missingTemp)
	}
	_, err = NodeHistoryWithOptions(ctx, archive, "urn:change-saga:test:whiteboard:map", options)
	var pathError *os.PathError
	if !errors.As(err, &pathError) || !strings.HasPrefix(pathError.Path, missingTemp) || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("captured history did not propagate MkdirTemp failure: %v", err)
	}
}
