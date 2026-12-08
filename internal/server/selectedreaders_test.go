package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/changeview"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/requirements"
)

func TestSelectedReadersLinkedOriginalWorktrees(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()
	serverGit(t, repo, "init", "-q", "-b", "main")
	serverGit(t, repo, "config", "user.name", "Selected reader")
	serverGit(t, repo, "config", "user.email", "selected@example.test")
	root := filepath.Join(repo, "app.saga")
	writeServerFile(t, filepath.Join(root, "saga.json"), `{"version":5,"id":"test","title":"Test","source":{"repository":"https://example.test/app.git"}}`)
	writeServerFile(t, filepath.Join(repo, "prototype/index.html"), "old prototype")
	board := diagram.Document{Version: 1, Width: 800, Height: 500, Elements: []diagram.Element{{ID: "n", Kind: "node", Shape: "rect", Label: "First", X: 1, Y: 1, Width: 500, Height: 100, Style: "normal"}}}
	if _, err := requirements.PublishWhiteboard(ctx, root, "test", "map", "", "", "Map", board); err != nil {
		t.Fatal(err)
	}
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "First")
	first := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	board.Elements[0].Label = "Selected"
	if _, err := requirements.PublishWhiteboard(ctx, root, "test", "map", "", "", "Map", board); err != nil {
		t.Fatal(err)
	}
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "Selected")
	old := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	linked := filepath.Join(t.TempDir(), "source")
	serverGit(t, repo, "worktree", "add", "--detach", linked, first)
	// Different original checkout HEADs and temp file roots must not imply a
	// companion Saga or require a sync cursor / separate source namespace.
	serverGit(t, repo, "mv", "app.saga", "moved.saga")
	serverGit(t, repo, "commit", "-qm", "Move Saga after selected history")
	root = filepath.Join(repo, "moved.saga")
	board.Elements[0].Label = "Future"
	if _, err := requirements.PublishWhiteboard(ctx, root, "test", "map", "", "", "Map", board); err != nil {
		t.Fatal(err)
	}
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "Future")
	writeServerFile(t, filepath.Join(repo, "prototype/index.html"), "dirty original")
	serverGit(t, repo, "add", "prototype/index.html")
	writeServerFile(t, filepath.Join(linked, "prototype/index.html"), "dirty linked")
	serverGit(t, linked, "config", "test.retained", "original")
	state := func() []string {
		t.Helper()
		result := []string{}
		for _, dir := range []string{repo, linked} {
			index := strings.TrimSpace(serverGit(t, dir, "rev-parse", "--git-path", "index"))
			if !filepath.IsAbs(index) {
				index = filepath.Join(dir, index)
			}
			data, err := os.ReadFile(index)
			if err != nil {
				t.Fatal(err)
			}
			result = append(result, string(data), serverGit(t, dir, "rev-parse", "HEAD"), serverGit(t, dir, "diff"), serverGit(t, dir, "diff", "--cached"), serverGit(t, dir, "config", "--list"))
		}
		return result
	}
	originalRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	before := state()
	selection := SnapshotSelection{SagaRoot: root, SagaRevision: old, SourceRepository: linked, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/app.git"}}
	var firstHistory string
	var extractionRoots []string
	for i := 0; i < 2; i++ {
		err := ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
			if selected.View.SourceCommit != old || selected.View.Snapshot.Source.Repository != selection.Repository {
				t.Fatalf("linked original classified companion: %+v", selected.View)
			}
			if !changeview.SameRepository(ctx, repo, linked) || !changeview.SameRepository(ctx, repo, selected.SourceRoot) {
				t.Fatal("repository identity changed under temp paths")
			}
			extractionRoots = append(extractionRoots, selected.SagaRoot)
			doc := mustSelectedDocument(t, selected.SagaRoot)
			historyOptions := selected.HistoryOptions(doc)
			if historyOptions.OpenRoot != originalRoot || historyOptions.Location.Path != "app.saga" {
				t.Fatalf("selected/current locators mixed: %+v", historyOptions)
			}
			history, err := changeview.NodeHistoryWithOptions(ctx, selected.SagaRoot, "urn:change-saga:test:whiteboard:map", historyOptions)
			if err != nil || history.Uncommitted || len(history.Events) != 2 || history.Events[0].Head != old {
				t.Fatalf("selected history = %+v, %v", history, err)
			}
			if history.Introduced == nil || history.Introduced.Head != first || !reflect.DeepEqual(history.Introduced.Open, history.Events[len(history.Events)-1].Open) {
				t.Fatalf("introduced command lost retained location: %+v", history.Introduced)
			}
			encoded, err := json.Marshal(history)
			if err != nil {
				t.Fatal(err)
			}
			for _, borrowed := range []string{selected.SagaRoot, selected.SourceRoot} {
				quoted, err := json.Marshal(borrowed)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(encoded), string(quoted[1:len(quoted)-1])) {
					t.Fatalf("borrowed path escaped history: %s", encoded)
				}
			}
			if len(history.Events[0].Open) == 0 || history.Events[0].Open[len(history.Events[0].Open)-1] != originalRoot {
				t.Fatalf("history command lost current original location: %s", encoded)
			}
			if i == 0 {
				firstHistory = string(encoded)
			} else if firstHistory != string(encoded) {
				t.Fatalf("new extraction placement changed returned history:\n%s\n%s", firstHistory, encoded)
			}

			layers, _, err := changeview.Open(ctx, selected.ComparisonOptions(doc, gitdiff.ChangeSet{BaseOID: first, HeadOID: old}, coverage.Report{}))
			if err != nil || layers.Saga.Base.Commit != first || layers.Saga.Head.Commit != old {
				t.Fatalf("linked layers = %+v, %v", layers, err)
			}
			pin, err := prototypes.ResolveRepoSource(ctx, selected.View.OriginalSourceRepository, "prototype/index.html", "prototype", old)
			if err != nil {
				t.Fatal(err)
			}
			blob, ok := prototypes.ReadRepoFile(ctx, selected.View.OriginalSourceRepository, pin, "index.html")
			if !ok || string(blob) != "old prototype" {
				t.Fatalf("prototype = %q", blob)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(extractionRoots) != 2 || extractionRoots[0] == extractionRoots[1] {
		t.Fatalf("fixture reused extraction root: %v", extractionRoots)
	}
	if !reflect.DeepEqual(before, state()) {
		t.Fatal("original branch/files/index/config changed")
	}
}
