package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

var _ StaticDeckContent = FragmentWrapperDeckContent{}

func TestFragmentWrapperDeckNarrativeCodePresenceAndReadClosure(t *testing.T) {
	repo := t.TempDir()
	root := filepath.Join(repo, "visual.saga")
	writeEmbeddedSlideFixture(t, root)
	serverGit(t, repo, "init", "-q", "-b", "main")
	serverGit(t, repo, "config", "user.name", "Native deck test")
	serverGit(t, repo, "config", "user.email", "deck@example.test")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "native legacy deck")
	selection := SnapshotSelection{SagaRoot: root, SagaRevision: strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD")), Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}}
	document, validation, err := saga.LoadNarrative(selection.SagaRoot)
	if err != nil || !validation.Valid {
		t.Fatal(err, validation)
	}
	deck := document.Decks[0]
	item := deck.Slides[0].Items[0]
	writeServerFile(t, filepath.Join(repo, "implementation.go"), "package implementation\n")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "source evidence for native deck overview")
	head := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	resolver, err := coderesolve.New(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	reference, err := resolver.Author(context.Background(), coderef.Location{Commit: head, Path: "implementation.go", Start: 1, End: 1}, "Implementation evidence.")
	resolver.Close()
	if err != nil {
		t.Fatal(err)
	}
	writeServerJSON(t, filepath.Join(item.Directory, saga.FlatEvidenceFilename(item.Target, "implementation")), saga.CodeFile{Version: saga.CurrentVersion, References: []coderef.Reference{reference}})
	deck.Overview = &saga.DeckOverview{Body: "[Inspect this Item](annotation:implementation)", Annotations: []saga.OverviewAnnotation{{ID: "implementation", Label: "Implementation", Slide: deck.Slides[0].ID, Item: item.ID}}}
	writeServerJSON(t, filepath.Join(selection.SagaRoot, deck.Path), deck.DeckManifest)
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "native overview with lazy code evidence")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	document, validation, err = saga.LoadNarrative(selection.SagaRoot)
	if err != nil || !validation.Valid {
		t.Fatal(err, validation)
	}
	item = document.Decks[0].Slides[0].Items[0]
	if !item.HasCode || len(item.Code) != 0 {
		t.Fatal("fixture must use native narrative code presence without loading evidence")
	}
	native := httptest.NewRecorder()
	newMux(&app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t)}).ServeHTTP(native, httptest.NewRequest(http.MethodGet, "/decks", nil))
	if native.Code != 200 || !strings.Contains(native.Body.String(), "Linked code loads when opened.") {
		t.Fatalf("native lazy overview was not exercised: %d %s", native.Code, native.Body.String())
	}
	var content FragmentWrapperDeckContent
	var caller saga.Saga
	err = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		assets, err := CaptureAssetInventory(ctx, selected)
		if err != nil {
			return err
		}
		dataset, err := CaptureSelectedFragmentWrappers(ctx, selected, assets)
		if err != nil {
			return err
		}
		document, validation, err := saga.LoadNarrative(selected.SagaRoot)
		if err != nil || !validation.Valid {
			t.Fatal(err, validation)
		}
		content, err = dataset.DeckContent(ctx, document)
		if err != nil {
			return err
		}
		data, err := json.Marshal(document)
		if err != nil {
			return err
		}
		return json.Unmarshal(data, &caller)
	})
	if err != nil {
		t.Fatal(err)
	}
	if caller.Decks[0].Slides[0].Items[0].HasCode {
		t.Fatal("authored JSON unexpectedly retained the private native bit")
	}
	if err = os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}
	reads, err := content.nativeDeckReads(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	history, code, asset := false, false, false
	for _, read := range reads {
		key, err := read.canonical()
		if err != nil || seen[string(key)] {
			t.Fatal("invalid or duplicate owned native read", err)
		}
		seen[string(key)] = true
		history = history || read.Kind == SurfaceHistory
		code = code || read.Kind == SurfacePinnedCode && read.LogicalPath == "/api/target-code"
		asset = asset || read.Kind == SurfaceAsset
	}
	if !history || !code || !asset {
		t.Fatal("owned deck omitted native history, lazy code or asset reads")
	}
	view, err := content.nativeDeckView(context.Background(), &caller)
	if err != nil {
		t.Fatal(err)
	}
	var actual bytes.Buffer
	if err = serverTemplate(t).ExecuteTemplate(&actual, "deck-viewer", view); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actual.Bytes(), native.Body.Bytes()) {
		t.Fatalf("detached native deck changed code presence\nnative: %s\nowned: %s", native.Body.String(), actual.String())
	}
	missing := content
	missing.items = nil
	if _, err = missing.canonicalSurfaceInputs(); err == nil {
		t.Fatal("missing private Item metadata acquired an input key")
	}
	changed := content
	changed.items = append([]fragmentWrapperDeckItem{}, content.items...)
	changed.items[0].HasCode = !changed.items[0].HasCode
	if _, err = changed.canonicalSurfaceInputs(); err == nil {
		t.Fatal("private Item metadata contradicted its captured landmark")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = content.nativeDeckReads(ctx); err == nil {
		t.Fatal("canceled deck read discovery succeeded")
	}
}
