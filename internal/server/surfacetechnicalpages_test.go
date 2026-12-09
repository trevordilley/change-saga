package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/testfixture"
)

func technicalPreparedSelection(root string) SnapshotSelection {
	return SnapshotSelection{SagaRoot: root, SagaRevision: "HEAD", Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/a.git"}}
}
func captureTechnicalTest(t *testing.T, root string) (*TechnicalPageDataset, *DirectoryDataset, string) {
	t.Helper()
	var pages *TechnicalPageDataset
	var directories *DirectoryDataset
	var borrowed string
	err := ReadSelectedSnapshot(context.Background(), technicalPreparedSelection(root), func(ctx context.Context, selected SelectedSnapshot) error {
		borrowed = selected.SagaRoot
		var err error
		pages, err = CaptureSelectedTechnicalPages(ctx, selected)
		if err != nil {
			return err
		}
		directories, err = CaptureSelectedDirectories(ctx, selected)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(borrowed); !os.IsNotExist(err) {
		t.Fatal("borrowed selected tree survived", err)
	}
	return pages, directories, borrowed
}
func technicalPreparedEssay(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "___overview", "technical-design-reliability.fragment")
	writeServerFile(t, filepath.Join(dir, "fragment.json"), `{"version":2,"id":"technical-reliability","title":"Reliability","subtext":"Independent prose","abstract":"Saved intent","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeServerFile(t, filepath.Join(dir, "content.md"), "# Retry policy\n\nKeep the **exact saved** work.")
}
func technicalNativeProjection(t *testing.T, root, repo string, args TechnicalPageArgs) *pageData {
	t.Helper()
	document, _, err := saga.LoadNarrative(root)
	if err != nil {
		t.Fatal(err)
	}
	route := appRoute{kind: "technical-entity", id: args.RecordKind, sub: args.ID}
	if args.Kind == DirectoryWhiteboardDetail {
		route = appRoute{kind: "whiteboard", id: args.ID}
	}
	if args.Kind == DirectoryTechnicalEssay {
		route = appRoute{kind: "technical-essay", id: args.ID}
	}
	technical, entity, err := (&app{root: root, sourceDir: repo}).technicalShell(context.Background(), document, route, url.Values{"content_digest": {args.ContentDigest}})
	if err != nil {
		t.Fatal(err)
	}
	return &pageData{Technical: technical, TechnicalEntity: entity}
}
func TestPreparedTechnicalPagesNativeEquivalenceAndOwnedLifetime(t *testing.T) {
	root, repo := technicalFixture(t)
	technicalPreparedEssay(t, root)
	doc := diagram.Document{Version: 1, Width: 800, Height: 400, Elements: []diagram.Element{{ID: "service", Kind: "node", Shape: "rect", Label: "Service", Width: 200, Height: 100, Note: "Native **note**", Style: "normal"}}}
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "architecture", "r1", "", "Architecture", doc); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	args := []TechnicalPageArgs{{Kind: DirectoryTechnicalRecord, RecordKind: "system", ID: "flags"}, {Kind: DirectoryTechnicalEssay, ID: "reliability"}, {Kind: DirectoryWhiteboardDetail, ID: "architecture"}}
	native := map[TechnicalPageArgs]*pageData{}
	for _, arg := range args {
		native[arg] = technicalNativeProjection(t, root, repo, arg)
	}
	pages, _, borrowed := captureTechnicalTest(t, root)
	// Both original sources and borrowed trees can disappear before projection.
	offline := repo + "-offline"
	if err := os.Rename(repo, offline); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(offline, repo)
	shell := PageShellData{SagaID: "test", SagaTitle: "Assessments", ShellVersion: "owned", PageTitle: "Selected"}
	producer := pages.PageProducer(shell)
	for _, arg := range args {
		content, err := pages.Content(TechnicalPageRequest(arg))
		if err != nil {
			t.Fatal(err)
		}
		values, err := content.canonicalSurfaceInputs()
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range values {
			if bytes.Contains(value.Value, []byte(borrowed)) || bytes.Contains(value.Value, []byte(repo)) {
				t.Fatal("temporary/original locator escaped into inputs")
			}
		}
		for _, request := range PageShellRepresentations(TechnicalPageRequest(arg), PageStaticReadOnly) {
			spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
			if err != nil {
				t.Fatal(err)
			}
			got, err := producer.RenderSurface(context.Background(), spec)
			if err != nil {
				t.Fatalf("%+v %s: %v", arg, request.Representation, err)
			}
			data := *native[arg]
			expectedShell := shell
			expectedShell.PageTitle = pageTitle(&data)
			expectedShell.apply(&data)
			view, name, err := composePage(request.Representation, &data)
			if err != nil {
				t.Fatal(err)
			}
			var expected bytes.Buffer
			if err := serverTemplate(t).ExecuteTemplate(&expected, name, view); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Body, expected.Bytes()) {
				t.Fatalf("native mismatch for %+v %s\n%s", arg, request.Representation, firstTechnicalDifference(got.Body, expected.Bytes()))
			}
		}
	}
}
func firstTechnicalDifference(a, b []byte) string {
	for i := 0; i < min(len(a), len(b)); i++ {
		if a[i] != b[i] {
			return fmt.Sprintf("at %d got %q want %q", i, a[max(0, i-60):min(len(a), i+160)], b[max(0, i-60):min(len(b), i+160)])
		}
	}
	return fmt.Sprintf("length got %d want %d", len(a), len(b))
}

func TestPreparedTechnicalDirectoryRealInlineAndSinglePredicate(t *testing.T) {
	root, repo := termSaga(t)
	if _, err := testfixture.WriteERDWhiteboardFixture(context.Background(), root, repo); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	nativeInventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	document, _, err := saga.LoadNarrative(root)
	if err != nil {
		t.Fatal(err)
	}
	native := (&app{root: root, sourceDir: repo}).technicalDataModel(nativeInventory, indexTechnicalUsages(document, nativeInventory), nil, "")
	pages, directories, _ := captureTechnicalTest(t, root)
	directory := directoryContent(t, directories, "/technical/erd", "")
	selected, err := directory.TechnicalInlineSelection()
	if err != nil {
		t.Fatal(err)
	}
	if selected.WhiteboardID == "" {
		t.Fatal("fixture lost role selection")
	}
	inline, err := pages.InlineContent(selected)
	if err != nil {
		t.Fatal(err)
	}
	joined, err := directory.WithTechnicalInline(inline)
	if err != nil {
		t.Fatal(err)
	}
	data, err := joined.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	if data.Technical.DataModel.Whiteboard.Visual != native.Whiteboard.Visual {
		t.Fatal("inline composition diverged from native board")
	}
	if data.Technical.DataModel.Entities == nil {
		t.Fatal("complete native directory lost")
	}
	// Selecting one ERD despite multiple total records must be refused.
	for _, record := range nativeInventory.Records {
		if record.Kind == requirements.KindERD {
			_, err := pages.InlineContent(DirectoryTechnicalInlineSelection{SingleTarget: record.Target, SingleRevision: record.CurrentRevision.ID})
			if err == nil {
				t.Fatal("multiple total ERD records accepted as sole current")
			}
			break
		}
	}
	producer := directories.PageProducerWithInline(func(context.Context, CapturedViewContext, DirectoryPageArgs) (PageShellData, error) {
		return PageShellData{SagaID: "test", ShellVersion: "owned"}, nil
	}, func(_ context.Context, _ CapturedViewContext, _ DirectoryPageArgs, s DirectoryTechnicalInlineSelection) (PageShellContent, error) {
		return pages.InlineContent(s)
	})
	for _, request := range PageShellRepresentations(DirectoryPageRequest("/technical/erd", ""), PageStaticReadOnly) {
		spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := producer.RenderSurface(context.Background(), spec); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPreparedTechnicalEssayIndependentReuseAndNormalStoreRestart(t *testing.T) {
	root, repo := termSaga(t)
	technicalPreparedEssay(t, root)
	commitServerDocumentation(t, root)
	pages, _, _ := captureTechnicalTest(t, root)
	args := TechnicalPageArgs{Kind: DirectoryTechnicalEssay, ID: "reliability"}
	shell := PageShellData{SagaID: "test", ShellVersion: "owned"}
	request := PageShellRequest(TechnicalPageRequest(args), RepresentationFull, PageStaticReadOnly)
	renders, discoveries := 0, 0
	base := pages.PageProducer(shell)
	producer := PageShellProducer{Capture: func(ctx context.Context, view CapturedViewContext, request SurfaceRequest, capability PageCapability) (PageShellCapture, error) {
		capture, err := base.Capture(ctx, view, request, capability)
		capture.Content = technicalCountedContent{PageShellContent: capture.Content, renders: &renders, discoveries: &discoveries}
		return capture, err
	}}
	spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	owner := fragmentcache.CacheOwner{SagaRoot: root}
	cache := t.TempDir()
	store, err := fragmentcache.Open(cache, owner)
	if err != nil {
		t.Fatal(err)
	}
	preparer := SurfacePreparer{Producer: producer, Store: store}
	ready, err := preparer.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	key, err := surfaceContext("technical-selected").Key()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = preparer.EnsurePersist(context.Background(), key, ready); err != nil {
		t.Fatal(err)
	}
	store, err = fragmentcache.Open(cache, owner)
	if err != nil {
		t.Fatal(err)
	}
	preparer.Store = store
	hit, err := preparer.PrepareSurface(context.Background(), spec)
	if err != nil || !bytes.Equal(hit.Body, ready.Body) || renders != 1 || discoveries != 2 {
		t.Fatalf("normal-owner durable hit projected: %v renders=%d discoveries=%d", err, renders, discoveries)
	}
	writeServerFile(t, filepath.Join(repo, "unrelated.txt"), "unrelated source commit")
	commitServerDocumentation(t, root)
	next, _, _ := captureTechnicalTest(t, root)
	nextSpec, err := next.PageProducer(shell).DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	if spec.InputFingerprint != nextSpec.InputFingerprint {
		t.Fatal("independent essay followed unrelated source commit")
	}
	dir := filepath.Join(root, "___overview", "technical-design-reliability.fragment")
	writeServerFile(t, filepath.Join(dir, "content.md"), "Changed authored essay")
	commitServerDocumentation(t, root)
	changed, _, _ := captureTechnicalTest(t, root)
	changedSpec, err := changed.PageProducer(shell).DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	if spec.InputFingerprint == changedSpec.InputFingerprint {
		t.Fatal("changed raw essay did not invalidate")
	}
}

func TestPreparedTechnicalMissingPinAndFiniteCatalog(t *testing.T) {
	root, _ := technicalFixture(t)
	commitServerDocumentation(t, root)
	pages, _, _ := captureTechnicalTest(t, root)
	foundSaved, foundGap := false, false
	err := pages.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(surface CatalogSurface) error {
		a := surface.Request.CanonicalArgs.(TechnicalPageArgs)
		foundSaved = foundSaved || a.Kind == DirectoryTechnicalRecord && a.ContentDigest != ""
		foundGap = foundGap || a.Kind == DirectoryWhiteboardDetail && a.ID == "infrastructure"
		return nil
	})
	if err != nil || !foundSaved || !foundGap {
		t.Fatal("finite current/saved/gap catalog incomplete", err)
	}
	content, err := pages.Content(TechnicalPageRequest(TechnicalPageArgs{Kind: DirectoryTechnicalRecord, RecordKind: "component", ID: "store"}))
	if err != nil {
		t.Fatal(err)
	}
	var raw technicalPageRaw
	if err := json.Unmarshal(content.raw, &raw); err != nil {
		t.Fatal(err)
	}
	missing := TechnicalPageArgs{Kind: DirectoryTechnicalRecord, RecordKind: "component", ID: "store", ContentDigest: "sha256:" + strings.Repeat("f", 64)}
	if _, err := projectTechnicalPage(context.Background(), missing, raw); err == nil {
		t.Fatal("missing saved definition fell back to current")
	}
}

// The wrapper observes the real native page projection and discovery methods;
// it supplies no alternate input, rendering or preparation implementation.
type technicalCountedContent struct {
	PageShellContent
	renders, discoveries *int
}

func (c technicalCountedContent) pageContent(ctx context.Context, capability PageCapability) (*pageData, error) {
	*c.renders++
	return c.PageShellContent.pageContent(ctx, capability)
}
func (c technicalCountedContent) discoverPageReads(ctx context.Context, body []byte) ([]SurfaceRequest, error) {
	*c.discoveries++
	return c.PageShellContent.discoverPageReads(ctx, body)
}

func TestPreparedTechnicalSavedImportedBoardUsesOriginalHistoryAfterCleanup(t *testing.T) {
	root, repo := termSaga(t)
	if _, err := testfixture.WriteERDWhiteboardFixture(context.Background(), root, repo); err != nil {
		t.Fatal(err)
	}
	original, err := requirements.LoadWhiteboard(root, "test", "data-model", "")
	if err != nil || original == nil {
		t.Fatal(err)
	}
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "architecture", "r1", "", "Original imported board", original.Document); err != nil {
		t.Fatal(err)
	}
	target := "urn:change-saga:test:whiteboard:architecture"
	targets := requirements.DeprecationTargets{Root: root, SagaID: "test"}
	pin, err := targets.Pin(target, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := requirements.AddDeprecation(root, "test", requirements.AddDeprecationInput{ID: "old-board", RevisionID: "r1", EventID: "active", DeprecationDefinition: requirements.DeprecationDefinition{Reason: "Read the original composition", Scope: "content", Target: pin}}); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	replacement := diagram.Document{Version: 1, Width: 400, Height: 200, Elements: []diagram.Element{{ID: "replacement", Kind: "node", Shape: "rect", Label: "New", Width: 200, Height: 100, Style: "normal"}}}
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "architecture", "r2", "", "Replacement board", replacement); err != nil {
		t.Fatal(err)
	}
	selectedOID := commitServerDocumentation(t, root)
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	selector := pin.ContentDigest
	if selector == "" {
		selector = pin.Revision
	}
	expected := (&app{root: root, sourceDir: repo}).makeNamedWhiteboardView(inventory, "architecture", selector)
	var content TechnicalPageContent
	var borrowed string
	var missing TechnicalPageContent
	err = ReadSelectedSnapshot(context.Background(), technicalPreparedSelection(root), func(ctx context.Context, selected SelectedSnapshot) error {
		borrowed = selected.SagaRoot
		if selected.View.SagaGitSource.Commit != selectedOID {
			t.Fatal("unbounded original history")
		}
		pages, err := CaptureSelectedTechnicalPages(ctx, selected)
		if err != nil {
			return err
		}
		found := false
		for _, page := range pages.pages {
			a := page.Content.args
			if a.Kind == DirectoryWhiteboardDetail && a.ID == "architecture" && a.ContentDigest == selector {
				content = page.Content
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("reachable exact saved board pin omitted: %s", selector)
		}
		document, _, err := saga.LoadNarrative(selected.SagaRoot)
		if err != nil {
			return err
		}
		captured, err := requirements.CaptureInventory(selected.SagaRoot, "test", selected.View.SagaGitSource)
		if err != nil {
			return err
		}
		metadata, err := requirements.LoadWhiteboardMetadata(selected.SagaRoot, "test")
		if err != nil {
			return err
		}
		sources := technicalCaptureSources{selected: selected, document: document, inventory: captured, metadata: metadata, boards: []DirectoryWhiteboard{{ID: "architecture"}}}
		missing, err = sources.capture(ctx, TechnicalPageArgs{Kind: DirectoryWhiteboardDetail, ID: "architecture", ContentDigest: "sha256:" + strings.Repeat("f", 64)})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(borrowed); !os.IsNotExist(err) {
		t.Fatal("borrowed root survived")
	}
	offline := repo + "-offline"
	if err := os.Rename(repo, offline); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(offline, repo)
	got, err := content.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	if got.Technical.Whiteboard.Name != "Original imported board" || !got.Technical.Whiteboard.Historical || got.Technical.Whiteboard.Visual != expected.Visual {
		t.Fatal("saved imported board followed newer content or lost native source presentation")
	}
	if _, err := missing.pageContent(context.Background(), PageStaticReadOnly); err == nil {
		t.Fatal("missing saved board became successful current content or gap")
	}
	values, err := content.canonicalSurfaceInputs()
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range values {
		if bytes.Contains(value.Value, []byte(repo)) || bytes.Contains(value.Value, []byte(borrowed)) {
			t.Fatal("history locator leaked into key")
		}
	}
}

func TestPreparedTechnicalSoleERDAndOptionalBoardGap(t *testing.T) {
	root, repo := termSaga(t)
	if _, err := testfixture.WriteInventoryFixture(context.Background(), root, repo); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	pages, directories, _ := captureTechnicalTest(t, root)
	directory := directoryContent(t, directories, "/technical/erd", "")
	selection, err := directory.TechnicalInlineSelection()
	if err != nil {
		t.Fatal(err)
	}
	if selection.SingleTarget == "" || selection.WhiteboardID != "" {
		t.Fatalf("sole active ERD selection lost: %+v", selection)
	}
	inline, err := pages.InlineContent(selection)
	if err != nil {
		t.Fatal(err)
	}
	joined, err := directory.WithTechnicalInline(inline)
	if err != nil {
		t.Fatal(err)
	}
	got, err := joined.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	if got.Technical.DataModel.Single == nil || got.Technical.DataModel.Single.Visual == "" {
		t.Fatal("native sole ERD omitted")
	}
	// A selected broken board retains its native note and complete directory.
	raw := technicalPageRaw{SagaID: "test", Inline: DirectoryTechnicalInlineSelection{WhiteboardID: "broken"}, Board: &technicalBoardInputs{ID: "broken", Note: "The whiteboard could not be opened: saved source is missing."}}
	nativeInputs, err := requirements.CaptureInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	raw.Inventory, err = nativeInputs.Inventory.CaptureInputs(technicalDefinitionPins(&nativeInputs.Inventory))
	if err != nil {
		t.Fatal(err)
	}
	bytes, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	sources := directoryFixture(t)
	// Use actual selected native technical records; the directory family owns
	// both the native table and the unchanged all-records single predicate.
	document, _, err := saga.LoadNarrative(root)
	if err != nil {
		t.Fatal(err)
	}
	records, err := requirements.Load(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	sources.Document, sources.Records, sources.Inventory = document, records, nativeInputs.Inventory
	sources.Quality.SagaID = "test"
	sources.WhiteboardMetadata = requirements.WhiteboardMetadata{Roles: map[string]string{"erd": "broken"}}
	sources.Whiteboards = []DirectoryWhiteboard{{ID: "broken", Note: "This whiteboard could not be opened."}}
	dataset, err := CaptureDirectoryDataset(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	content := directoryContent(t, dataset, "/technical/erd", "")
	chosen, err := content.TechnicalInlineSelection()
	if err != nil {
		t.Fatal(err)
	}
	// Retain the real sole-ERD member as well as the optional broken canvas.
	nativeInline, err := pages.InlineContent(DirectoryTechnicalInlineSelection{SingleTarget: chosen.SingleTarget, SingleRevision: chosen.SingleRevision})
	if err != nil {
		t.Fatal(err)
	}
	var single technicalPageRaw
	if err = json.Unmarshal(nativeInline.(TechnicalPageContent).raw, &single); err != nil {
		t.Fatal(err)
	}
	raw.Single, raw.Inline = single.Single, chosen
	bytes, err = json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	complete, err := content.WithTechnicalInline(TechnicalPageContent{raw: bytes})
	if err != nil {
		t.Fatal(err)
	}
	view, err := complete.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	if view.Technical.DataModel.Whiteboard.Note == "" || view.Technical.DataModel.Entities == nil || view.Technical.DataModel.Single == nil {
		t.Fatal("optional canvas gap erased native reading composition")
	}
}

func TestPreparedTechnicalPrototypePackagesAndDependencyRediscovery(t *testing.T) {
	selection, repoRoot, _ := selectedAssetsFixture(t)
	registry, err := prototypes.Load(selection.SagaRoot, "capture")
	if err != nil {
		t.Fatal(err)
	}
	repoDigest, err := currentrecord.Digest(*registry.Find("repo").CurrentRevision)
	if err != nil {
		t.Fatal(err)
	}
	board, err := requirements.LoadWhiteboard(selection.SagaRoot, "capture", "architecture", "")
	if err != nil {
		t.Fatal(err)
	}
	doc := board.Document
	doc.Height = 1400
	doc.Elements = append(doc.Elements, diagram.Element{ID: "repo-app", Kind: "prototype", Label: "Try repository", X: 40, Y: 700, Width: 700, Height: 500, Style: "primary", Source: &diagram.SourceReference{Target: "urn:change-saga:capture:prototype:repo", Revision: repoDigest}})
	if _, err := requirements.PublishWhiteboard(context.Background(), selection.SagaRoot, "capture", "architecture", "", "", "Architecture", doc); err != nil {
		t.Fatal(err)
	}
	serverGit(t, repoRoot, "add", filepath.Base(selection.SagaRoot))
	serverGit(t, repoRoot, "commit", "--only", "-qm", "include exact repo prototype in board", filepath.Base(selection.SagaRoot))
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repoRoot, "rev-parse", "HEAD"))
	var pages *TechnicalPageDataset
	err = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		var err error
		pages, err = CaptureSelectedTechnicalPages(ctx, selected)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	inventory, err := pages.AssetInventory()
	if err != nil {
		t.Fatal(err)
	}
	producer := AssetSurfaceProducer{Inventory: inventory}
	content, err := pages.Content(TechnicalPageRequest(TechnicalPageArgs{Kind: DirectoryWhiteboardDetail, ID: "architecture"}))
	if err != nil {
		t.Fatal(err)
	}
	data, err := content.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	deps, err := content.discoverPageReads(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	depKeys := map[string]bool{}
	for _, dep := range deps {
		key, _ := dep.canonical()
		depKeys[string(key)] = true
	}
	html, repo, unused := false, false, false
	for _, asset := range inventory.Assets {
		if asset.Inputs.Provenance != AssetHTMLPrototype && asset.Inputs.Provenance != AssetRepositoryPrototype {
			continue
		}
		spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, asset.Request)
		if err != nil {
			t.Fatal(err)
		}
		response, err := producer.RenderSurface(context.Background(), spec)
		if err != nil || !bytes.Equal(response.Body, asset.Inputs.Bytes) {
			t.Fatal("source-free native package asset failed", err)
		}
		key, _ := asset.Request.canonical()
		if !depKeys[string(key)] {
			t.Fatal("complete package member missing from lazy dependency declarations", asset.ResourceURL)
		}
		html = html || asset.Inputs.Provenance == AssetHTMLPrototype
		repo = repo || asset.Inputs.Provenance == AssetRepositoryPrototype
		unused = unused || strings.HasSuffix(asset.Request.LogicalPath, "unused.js")
		if strings.Contains(asset.Inputs.MediaType, "text/html") && asset.Inputs.Class != AssetActive {
			t.Fatal("active authored HTML lost native classification")
		}
	}
	if !html || !repo || !unused || len(data.Technical.Whiteboard.Prototypes) == 0 {
		t.Fatal("native prototype package closure incomplete")
	}
	next, err := content.discoverPageReads(context.Background(), []byte("cached native body"))
	if err != nil || len(next) != len(deps) {
		t.Fatal("cache-hit dependency rediscovery changed", err)
	}
}

func TestPreparedTechnicalLegacySelectorRetiredAndArchivedCatalog(t *testing.T) {
	root, repo := technicalFixture(t)
	target := "urn:change-saga:test:component:store"
	board := diagram.Document{Version: 1, Width: 400, Height: 200, Elements: []diagram.Element{{ID: "old", Kind: "node", Shape: "rect", Label: "Old", Width: 200, Height: 100, Style: "normal"}}}
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "archive", "", "", "Archived board", board); err != nil {
		t.Fatal(err)
	}
	if _, err := requirements.UpdateWhiteboardMetadata(context.Background(), root, "test", requirements.WhiteboardMetadataWrite{Operation: "archive", ID: "archive"}); err != nil {
		t.Fatal(err)
	}
	if _, err := requirements.SetTechnicalState(root, "test", "system", "flags", "retired", "retired", "Replaced for this fixture", nil); err != nil {
		t.Fatal(err)
	}
	legacyServerTestPackage(t, root, requirements.TechnicalPath("component", "store"), "record", target, requirements.TechnicalSchema("component", "-revision"), requirements.TechnicalSchema("component", "-event"), 5, "r1", "active")
	commitServerDocumentation(t, root)
	pages, _, _ := captureTechnicalTest(t, root)
	args := TechnicalPageArgs{Kind: DirectoryTechnicalRecord, RecordKind: "component", ID: "store", ContentDigest: "r1"}
	content, err := pages.Content(TechnicalPageRequest(args))
	if err != nil {
		t.Fatal(err)
	}
	actual, err := content.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	expected := technicalNativeProjection(t, root, repo, args)
	left, _ := json.Marshal(expected.TechnicalEntity)
	right, _ := json.Marshal(actual.TechnicalEntity)
	if !bytes.Equal(left, right) {
		t.Fatalf("legacy selector projection changed\n%s", firstTechnicalDifference(left, right))
	}
	retired, err := pages.Content(TechnicalPageRequest(TechnicalPageArgs{Kind: DirectoryTechnicalRecord, RecordKind: "system", ID: "flags"}))
	if err != nil {
		t.Fatal(err)
	}
	view, err := retired.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	if view.TechnicalEntity.Lifecycle != "retired" || view.TechnicalEntity.LifecycleNote != "Replaced for this fixture" {
		t.Fatal("native retirement facts omitted")
	}
	found := false
	err = pages.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(surface CatalogSurface) error {
		a := surface.Request.CanonicalArgs.(TechnicalPageArgs)
		found = found || a.Kind == DirectoryWhiteboardDetail && a.ID == "archive"
		return nil
	})
	if err != nil || !found {
		t.Fatal("archived direct route omitted", err)
	}
}

func TestPreparedTechnicalActualBrokenBoardCapturePreservesDirectoryGap(t *testing.T) {
	root, repo := termSaga(t)
	if _, err := testfixture.WriteERDWhiteboardFixture(context.Background(), root, repo); err != nil {
		t.Fatal(err)
	}
	writeServerFile(t, serverBoardCurrentPath(root, "data-model"), `{}`)
	commitServerDocumentation(t, root)
	var pages *TechnicalPageDataset
	var directories *DirectoryDataset
	err := ReadSelectedSnapshot(context.Background(), technicalPreparedSelection(root), func(ctx context.Context, selected SelectedSnapshot) error {
		var err error
		pages, err = CaptureSelectedTechnicalPages(ctx, selected)
		if err != nil {
			return err
		}
		document, _, err := saga.LoadNarrative(selected.SagaRoot)
		if err != nil {
			return err
		}
		records, err := requirements.LoadWithOptions(selected.SagaRoot, "test", requirements.LoadOptions{GitSource: &selected.View.SagaGitSource})
		if err != nil {
			return err
		}
		captured, err := requirements.CaptureInventory(selected.SagaRoot, "test", selected.View.SagaGitSource)
		if err != nil {
			return err
		}
		metadata, err := requirements.LoadWhiteboardMetadata(selected.SagaRoot, "test")
		if err != nil {
			return err
		}
		// Native discovery represents the broken optional document by identity and
		// note; it never removes the still-readable technical directory.
		directories, err = CaptureDirectoryDataset(ctx, DirectoryPageSources{Document: document, Records: records, Quality: quality.Document{SagaID: "test"}, Inventory: captured.Inventory, InventoryVisuals: captured.Visuals, WhiteboardMetadata: metadata, Whiteboards: []DirectoryWhiteboard{{ID: "data-model", Name: "data-model", Note: "This whiteboard could not be opened."}}})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	content := directoryContent(t, directories, "/technical/erd", "")
	selection, err := content.TechnicalInlineSelection()
	if err != nil {
		t.Fatal(err)
	}
	inline, err := pages.InlineContent(selection)
	if err != nil {
		t.Fatal(err)
	}
	joined, err := content.WithTechnicalInline(inline)
	if err != nil {
		t.Fatal(err)
	}
	data, err := joined.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	model := data.Technical.DataModel
	if model.Whiteboard == nil || model.Whiteboard.Note == "" || model.Entities == nil || len(model.Documents) == 0 {
		t.Fatal("actual native gap hid the directory or source documents")
	}
	if strings.Contains(model.Whiteboard.Note, repo) || strings.Contains(model.Whiteboard.Note, "/tmp/") {
		t.Fatal("borrowed diagnostic locator escaped")
	}
}

func TestPreparedTechnicalWhiteboardFingerprintConsumesChangedContent(t *testing.T) {
	root, repo := termSaga(t)
	doc := diagram.Document{Version: 1, Width: 400, Height: 200, Elements: []diagram.Element{{ID: "node", Kind: "node", Shape: "rect", Label: "First", Width: 200, Height: 100, Style: "normal"}}}
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "architecture", "", "", "Architecture", doc); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	capture := func() fragmentcache.InputKey {
		pages, _, _ := captureTechnicalTest(t, root)
		producer := pages.PageProducer(PageShellData{SagaID: "test", ShellVersion: "owned"})
		request := PageShellRequest(TechnicalPageRequest(TechnicalPageArgs{Kind: DirectoryWhiteboardDetail, ID: "architecture"}), RepresentationFull, PageStaticReadOnly)
		spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
		if err != nil {
			t.Fatal(err)
		}
		return spec.InputFingerprint
	}
	before := capture()
	writeServerFile(t, filepath.Join(repo, "unrelated.go"), "package unrelated\n")
	commitServerDocumentation(t, root)
	if capture() != before {
		t.Fatal("source-independent board followed unrelated source commit")
	}
	doc.Elements[0].Label = "Changed"
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "architecture", "", "", "Architecture", doc); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	if capture() == before {
		t.Fatal("changed native board raw inputs reused older bytes")
	}
}
func TestPreparedTechnicalDeclaredBaselineAndReplacementPins(t *testing.T) {
	target := "urn:change-saga:test:component:store"
	digest := "sha256:" + strings.Repeat("a", 64)
	pins := technicalRevisionPins(requirements.TechnicalRevision{TechnicalDefinition: requirements.TechnicalDefinition{Baseline: digest}}, target)
	if len(pins) != 1 || pins[0] != (saga.DocumentationLink{Target: target, Revision: digest}) {
		t.Fatal("declared baseline pin omitted")
	}
	sources := DirectoryPageSources{Document: &saga.Saga{Manifest: saga.Manifest{ID: "test"}}, Records: requirements.Document{Deprecations: []requirements.Deprecation{{Revisions: []requirements.DeprecationRevision{{Target: requirements.DeprecationTarget{Target: "urn:change-saga:test:whiteboard:architecture", ContentDigest: digest, Element: "section/old"}, Replacement: &requirements.DeprecationTarget{Target: target, ContentDigest: digest}}}}}}}
	board, replacement := false, false
	for _, selection := range technicalDetailSelections(sources) {
		board = board || selection.Kind == DirectoryWhiteboardDetail && selection.ContentDigest == digest && selection.Focus == "section/old"
		replacement = replacement || selection.Kind == DirectoryTechnicalRecord && selection.ID == "store" && selection.ContentDigest == digest
	}
	if !board || !replacement {
		t.Fatal("exact target/focus or replacement pin omitted")
	}
}

func TestPreparedTechnicalERDAliasUsesNativeDirectoryAndExactSavedBoard(t *testing.T) {
	root, repo := termSaga(t)
	if _, err := testfixture.WriteERDWhiteboardFixture(context.Background(), root, repo); err != nil {
		t.Fatal(err)
	}
	targets := requirements.DeprecationTargets{Root: root, SagaID: "test"}
	pin, err := targets.Pin("urn:change-saga:test:whiteboard:data-model", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := requirements.AddDeprecation(root, "test", requirements.AddDeprecationInput{ID: "old-model", RevisionID: "r1", EventID: "active", DeprecationDefinition: requirements.DeprecationDefinition{Reason: "Keep original model readable", Scope: "content", Target: pin}}); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	board, err := requirements.LoadWhiteboard(root, "test", "data-model", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "data-model", "", "", "Renamed model", board.Document); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	pages, _, _ := captureTechnicalTest(t, root)
	document, _, err := saga.LoadNarrative(root)
	if err != nil {
		t.Fatal(err)
	}
	shell := PageShellData{SagaID: "test", SagaTitle: "Assessments", ShellVersion: "owned"}
	for _, selector := range []string{"", firstNonEmptyString(pin.ContentDigest, pin.Revision)} {
		args := TechnicalPageArgs{Kind: DirectoryWhiteboardDetail, ID: "data-model", ContentDigest: selector}
		technical, entity, err := (&app{root: root, sourceDir: repo}).technicalShell(context.Background(), document, appRoute{kind: "technical-area", id: "erd"}, url.Values{"content_digest": {selector}})
		if err != nil {
			t.Fatal(err)
		}
		expected := &pageData{Technical: technical, TechnicalEntity: entity}
		expectedShell := shell
		expectedShell.PageTitle = pageTitle(expected)
		expectedShell.apply(expected)
		producer := pages.PageProducer(shell)
		for _, request := range PageShellRepresentations(TechnicalPageRequest(args), PageStaticReadOnly) {
			spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
			if err != nil {
				t.Fatal(err)
			}
			actual, err := producer.RenderSurface(context.Background(), spec)
			if err != nil {
				t.Fatal(err)
			}
			data, name, err := composePage(request.Representation, expected)
			if err != nil {
				t.Fatal(err)
			}
			var want bytes.Buffer
			if err := serverTemplate(t).ExecuteTemplate(&want, name, data); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(actual.Body, want.Bytes()) {
				t.Fatalf("ERD alias %q %s diverged: %s", selector, request.Representation, firstTechnicalDifference(actual.Body, want.Bytes()))
			}
		}
	}

	// Saved alias recovery must not require a surviving current board package.
	if err := os.RemoveAll(filepath.Join(root, requirements.WhiteboardDir, "data-model")); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	recovered, _, _ := captureTechnicalTest(t, root)
	savedArgs := TechnicalPageArgs{Kind: DirectoryWhiteboardDetail, ID: "data-model", ContentDigest: firstNonEmptyString(pin.ContentDigest, pin.Revision)}
	saved, err := recovered.Content(TechnicalPageRequest(savedArgs))
	if err != nil {
		t.Fatal(err)
	}
	restored, err := saved.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Technical.DataModel.Whiteboard == nil || !restored.Technical.DataModel.Whiteboard.Historical || restored.Technical.DataModel.Whiteboard.Visual == "" {
		t.Fatal("saved alias required a newer/current board package")
	}
	if err := pages.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(surface CatalogSurface) error {
		a := surface.Request.CanonicalArgs.(TechnicalPageArgs)
		if surface.Request.LogicalPath == "/technical/erd" && a.ContentDigest == "" {
			t.Fatal("technical catalog duplicated current directory route")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestPreparedTechnicalOverlayFallbackKeepsSavedVisualAndMissingDiagnostic(t *testing.T) {
	root, repo, pins := dataModelFixture(t)
	baselinePin := pins["erd"]
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	baseline := inventory.Pinned(baselinePin)
	oldVisual := *baseline.Visual
	if _, err := requirements.WriteTechnicalRevision(context.Background(), root, "test", requirements.TechnicalWrite{Kind: requirements.KindERDOverlay, ID: "baseline-only", Create: true, Definition: requirements.TechnicalDefinition{Name: "Baseline only", Explanation: "Read the exact saved drawing", ERD: &baselinePin, Pins: []saga.DocumentationLink{pins["job-r2"]}}}); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	currentBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 200"><g id="report"><rect width="300" height="100"/><text x="10" y="40">CURRENT ARTWORK</text></g></svg>`)
	digest := coderef.DigestBytes(currentBytes)
	next := baseline.TechnicalDefinition
	next.Name = "Current model"
	next.Visual = &requirements.Visual{Path: "assets/" + strings.TrimPrefix(digest, "sha256:") + ".svg", MediaType: "image/svg+xml", Digest: digest}
	if _, err := requirements.WriteTechnicalRevision(context.Background(), root, "test", requirements.TechnicalWrite{Kind: requirements.KindERD, ID: "application", Definition: next, Visual: currentBytes}); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	inventory, err = requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	overlay := inventory.Find("urn:change-saga:test:erd-overlay:baseline-only")
	if overlay.CurrentRevision.Visual != nil {
		t.Fatal("fixture did not use the native baseline fallback")
	}
	expected := (&app{root: root, sourceDir: repo}).makeERDView(inventory, overlay, overlay.CurrentRevision)
	args := TechnicalPageArgs{Kind: DirectoryTechnicalRecord, RecordKind: requirements.KindERDOverlay, ID: "baseline-only"}
	pages, _, _ := captureTechnicalTest(t, root)
	captured, err := pages.Content(TechnicalPageRequest(args))
	if err != nil {
		t.Fatal(err)
	}
	assets, err := pages.AssetInventory()
	if err != nil {
		t.Fatal(err)
	}
	savedCheck := false
	for _, asset := range assets.Assets {
		if check := asset.Inputs.InventoryVisual; check != nil && check.Target == baselinePin.Target && check.Visual == oldVisual {
			savedCheck = true
		}
	}
	if !savedCheck {
		t.Fatal("saved baseline lost its deferred native visual check")
	}
	oldPath := filepath.Join(root, requirements.TechnicalPath(requirements.KindERD, "application"), filepath.FromSlash(oldVisual.Path))
	if err = os.Remove(oldPath); err != nil {
		t.Fatal(err)
	}
	commitServerDocumentation(t, root)
	missingPages, _, _ := captureTechnicalTest(t, root)
	missing, err := missingPages.Content(TechnicalPageRequest(args))
	if err != nil {
		t.Fatal(err)
	}
	offline := repo + "-offline"
	if err = os.Rename(repo, offline); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(offline, repo)
	view, err := captured.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	if view.TechnicalEntity.ERD.Visual != expected.Visual || strings.Contains(string(view.TechnicalEntity.ERD.Visual), "CURRENT ARTWORK") {
		t.Fatal("overlay selected the current drawing instead of its exact saved baseline")
	}
	gap, err := missing.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	if gap.TechnicalEntity.ERD.Visual != "" || len(gap.TechnicalEntity.ERD.Directory) == 0 {
		t.Fatal("missing saved baseline selected newer drawing or hid the native directory")
	}
	note := gap.TechnicalEntity.ERD.VisualNote
	if !strings.Contains(note, "The authored diagram is unavailable:") || !strings.Contains(note, oldVisual.Path) || !strings.Contains(note, "The directory below still lists every entity.") {
		t.Fatalf("native missing-visual diagnostic was discarded: %s", note)
	}
	if strings.Contains(note, root) || strings.Contains(note, repo) {
		t.Fatal("diagnostic retained an absolute source locator")
	}
}
