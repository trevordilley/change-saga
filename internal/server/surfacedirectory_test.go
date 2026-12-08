package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func directoryFixture(t *testing.T) DirectoryPageSources {
	t.Helper()
	nav := appNavFixture(t)
	nav.document.Root = t.TempDir()
	nav.document.Manifest.Title = "Directory fixture"
	nav.document.Features = append(nav.document.Features, appNavFeature("old", "Archived feature"), appNavFeature("next", "Next"), appNavFeature("old-next", "Archived planned"))
	nav.document.Features[2].Plan.Archived = true
	nav.document.Features[3].Plan = applayout.FeaturePlan{Status: "planned", Priority: 1, Augments: nav.document.Features[0].Target, Milestone: "Launch", Labels: []string{"delivery"}}
	nav.document.Features[4].Plan = applayout.FeaturePlan{Status: "planned", Priority: 2, Archived: true}
	nav.document.FeatureThemes = []*saga.FeatureTheme{{FeatureTheme: applayout.FeatureTheme{ID: "reliable", Title: "Reliable", Features: []string{nav.document.Features[0].Target, nav.document.Features[2].Target, nav.document.Features[3].Target, nav.document.Features[4].Target}}, Target: applayout.FeatureThemeURN(appNavSaga, "reliable")}}
	for _, f := range nav.document.Features {
		nav.requirements.Features = append(nav.requirements.Features, applayout.Feature{FeatureManifest: applayout.FeatureManifest{ID: f.ID, Title: f.Title, Description: "Description for " + f.Title}, Dir: filepath.Join(nav.document.Root, f.ID)})
	}
	nav.requirements.Root = nav.document.Root
	nav.requirements.Terms = []requirements.Term{{Identity: requirements.RecordIdentity{ID: "charge"}, CurrentRevision: &requirements.TermRevision{ID: "r1", Name: "Charge", Definition: "A charge for a purchase.", Aliases: []string{"payment"}}, CurrentLifecycle: &requirements.TermEvent{State: requirements.TermActive}}, {Identity: requirements.RecordIdentity{ID: "conflict"}, RevisionHeads: []string{"r1", "r2"}}}
	nav.requirements.Flags[0].CurrentRevision = &requirements.FlagRevision{Description: "Gate the checkout", Targets: []string{nav.document.Features[0].Target}}
	inv := requirements.Inventory{SagaID: appNavSaga}
	for _, kind := range []string{"system", "component", requirements.KindDataEntity, requirements.KindERD, requirements.KindERDOverlay} {
		id := kind + "-one"
		target, _ := requirements.TechnicalURN(appNavSaga, kind, id)
		rev := requirements.TechnicalRevision{ID: "r1", TechnicalDefinition: requirements.TechnicalDefinition{Name: "Named " + kind, Explanation: "Explanation for " + kind}}
		inv.Records = append(inv.Records, requirements.TechnicalRecord{Kind: kind, Target: target, Identity: requirements.RecordIdentity{ID: id}, CurrentRevision: &rev, Revisions: []requirements.TechnicalRevision{rev}, CurrentLifecycle: &requirements.TechnicalEvent{State: "active"}})
	}
	entity := inv.Records[2].CurrentRevision
	entity.Holders = []requirements.Holder{{Component: saga.DocumentationLink{Target: inv.Records[1].Target, Revision: requirements.ContentPin(inv.Records[1].Target, "r1")}}}
	for i := 0; i < 55; i++ {
		r := discoveryRecord(fmt.Sprintf("old-%02d", i), "content", nav.document.Features[0].Target)
		r.RevisionHeads = []string{"urn:change-saga:" + appNavSaga + ":deprecation:" + r.Identity.ID + ":revision:r1"}
		nav.requirements.Deprecations = append(nav.requirements.Deprecations, r)
	}
	nav.requirements.Deprecations[0].CurrentLifecycle.State = requirements.DeprecationWithdrawn
	return DirectoryPageSources{Document: nav.document, Records: nav.requirements, Quality: quality.Document{SagaID: appNavSaga}, Inventory: inv, TermPlaces: map[string][]termPlace{"charge": {{Path: "source.go", Where: "source.go:12", Stale: true}}}}
}
func mustDirectoryDataset(t *testing.T, s DirectoryPageSources) *DirectoryDataset {
	t.Helper()
	d, err := CaptureDirectoryDataset(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
func directoryContent(t *testing.T, d *DirectoryDataset, path, group string) DirectoryPageContent {
	t.Helper()
	c, err := d.Content(DirectoryPageRequest(path, group))
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func directoryData(t *testing.T, d *DirectoryDataset, path, group string) *pageData {
	t.Helper()
	data, err := directoryContent(t, d, path, group).directoryContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestPreparedDirectoryNativeFamilyEquivalence(t *testing.T) {
	s := directoryFixture(t)
	d := mustDirectoryDataset(t, s)
	graph := newAppGraph(s.Document, s.Records, s.Quality)
	eq := func(name string, got, want any) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s differs from native projection\ngot: %#v\nwant: %#v", name, got, want)
		}
	}
	eq("personas", directoryData(t, d, "/personas", "").Personas, personasDirectory(s.Records, ""))
	eq("terms", directoryData(t, d, "/terms", "").Terms.Directory, termsDirectory(s.Records, s.TermPlaces, ""))
	eq("flags", directoryData(t, d, "/flags", "").Flags, flagsDirectory(graph, ""))
	eq("themes", directoryData(t, d, "/feature-themes", "").FeatureThemes, featureThemesDirectory(s.Document, ""))
	req, _, err := makeRequirementsSurface(s.Records, requirementRoute{active: true})
	if err != nil {
		t.Fatal(err)
	}
	graph.decorateRequirements(req)
	eq("requirements", directoryData(t, d, "/requirements", "").Requirements, req)
	usages := indexTechnicalUsages(s.Document, s.Inventory)
	for _, segment := range []string{"systems", "components", "erd"} {
		got := directoryData(t, d, "/technical/"+segment, "").Technical
		native := technicalDirectoryPage(s.Inventory, nil, segment, "", usages.itemCount)
		eq(segment, got, native)
	}
	all := directoryData(t, d, "/deprecations", "").Deprecations
	native := makeDeprecationDirectoryPage(s.Records, graph, s.WhiteboardMetadata, url.Values{}, false)
	eq("deprecations", all, native)
	if len(all.Rows) != 55 || all.Next != "" || all.Previous != "" || all.Rows[0].State != "withdrawn" {
		t.Fatal("prepared list truncated or lost lifecycle")
	}
	if live := makeDeprecationDirectory(s.Records, graph, s.WhiteboardMetadata, url.Values{}); len(live.Rows) != 50 || live.Next == "" {
		t.Fatal("live pagination changed")
	}
	for _, path := range []string{"/features", "/roadmap"} {
		for _, group := range []string{"all", "theme", "persona", "label", "milestone"} {
			t.Run(path+"/"+group, func(t *testing.T) {
				got := directoryData(t, d, path, group).Features
				live := featureCollectionDirectory(s.Document, graph, "", "", group, path == "/roadmap")
				if got.Total <= live.Total || got.Archived() == 0 || got.Matches() != got.Total {
					t.Fatalf("complete archive membership lost: %+v", got)
				}
				for _, row := range live.Rows {
					found := false
					for _, prepared := range got.Rows {
						if prepared.Key == row.Key {
							eq("native feature cells", prepared.Cells, row.Cells)
							found = true
							break
						}
					}
					if !found {
						t.Fatalf("lost live row %s", row.Key)
					}
				}
				original := len(got.Rows)
				got.apply("impossible-match")
				if got.Matches() != 0 {
					t.Fatal("filter did not apply")
				}
				got.apply("")
				if got.Matches() != original || len(got.Rows) != original {
					t.Fatal("clearing filter cannot reveal every captured membership")
				}
			})
		}
	}
}

func TestPreparedDirectoryCompleteDOMAndDetailCatalog(t *testing.T) {
	s := directoryFixture(t)
	d := mustDirectoryDataset(t, s)
	var details []DirectoryDetailSelection
	if err := d.EnumerateDirectoryDetails(context.Background(), func(v DirectoryDetailSelection) error { details = append(details, v); return nil }); err != nil {
		t.Fatal(err)
	}
	declared := map[string]bool{}
	for _, v := range details {
		declared[v.LogicalPath] = true
		if v.Kind == DirectoryTechnicalRecord && v.ContentDigest != "" && v.ContentDigest != "r1" {
			t.Fatalf("guessed native content selector: %+v", v)
		}
	}
	for _, f := range s.Document.Features {
		if !declared[featureHref(f.ID)] {
			t.Fatalf("missing archived/native feature %s", f.ID)
		}
	}
	shell := PageShellData{SagaID: appNavSaga, SagaTitle: s.Document.Manifest.Title, ShellVersion: "owned-shell"}
	producer := d.PageProducer(shell)
	surfaces := 0
	err := d.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(entry CatalogSurface) error {
		surfaces++
		args := entry.Request.CanonicalArgs.(DirectoryPageArgs)
		if _, err := entry.Request.canonical(); err != nil {
			return err
		}
		spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, PageShellRequest(entry.Request, RepresentationCore, PageStaticReadOnly))
		if args.Path == "/technical/erd" {
			if err == nil {
				t.Fatal("table-only ERD capture claimed a completed native page")
			}
			if directoryData(t, d, args.Path, args.Group).Technical.DataModel.Entities.Total != 1 {
				t.Fatal("independent complete table projection unavailable")
			}
			return nil
		}
		if err != nil {
			return err
		}
		response, err := producer.RenderSurface(context.Background(), spec)
		if err != nil {
			return err
		}
		body := string(response.Body)
		switch args.Path {
		case "/features":
			if !strings.Contains(body, `data-directory-archived-row`) || !strings.Contains(body, `href="/features/old"`) {
				t.Fatal("archived DOM missing")
			}
		case "/roadmap":
			if !strings.Contains(body, `href="/features/old-next"`) {
				t.Fatal("archived planned DOM missing")
			}
		case "/deprecations":
			if strings.Count(body, `data-deprecation-result=`) != 55 {
				t.Fatal("deprecation DOM is paginated")
			}
		}
		data := directoryData(t, d, args.Path, args.Group)
		for _, table := range []*directoryView{data.Personas, data.Flags, data.Features, data.FeatureThemes} {
			if table != nil {
				for _, row := range table.Rows {
					for _, cell := range row.Cells {
						if strings.HasPrefix(cell.Href, "/features/") || strings.HasPrefix(cell.Href, "/personas/") || strings.HasPrefix(cell.Href, "/feature-themes/") {
							if !declared[cell.Href] {
								t.Fatalf("undeclared detail link %s", cell.Href)
							}
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if surfaces != 21 {
		t.Fatalf("finite catalog=%d", surfaces)
	}
	count := 0
	if err := (PageShellCatalog{Pages: d, Capability: PageStaticReadOnly}).EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(CatalogSurface) error { count++; return nil }); err != nil || count != 84 {
		t.Fatalf("shell catalog=%d %v", count, err)
	}
	stop := errors.New("stop")
	visits := 0
	if err := d.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(CatalogSurface) error { visits++; return stop }); !errors.Is(err, stop) || visits != 1 {
		t.Fatal("catalog did not stop incrementally")
	}
}

type directoryCountingProducer struct {
	SurfaceProducer
	renders, discoveries *int
}

func (p directoryCountingProducer) RenderSurface(ctx context.Context, s SurfaceSpec) (SurfaceResponse, error) {
	*p.renders++
	return p.SurfaceProducer.RenderSurface(ctx, s)
}
func (p directoryCountingProducer) DiscoverReadDependencies(ctx context.Context, s SurfaceSpec, b []byte) ([]SurfaceRequest, error) {
	*p.discoveries++
	return p.SurfaceProducer.DiscoverReadDependencies(ctx, s, b)
}
func TestPreparedDirectoryOwnershipAndNormalCacheHit(t *testing.T) {
	s := directoryFixture(t)
	// A native home descriptor declares ordinary lazy prose without rendering it.
	s.Document.Section.Fragments = []*saga.Fragment{{ID: "intro", Target: saga.FragmentTarget(appNavSaga, "intro"), MediaType: "text/markdown", Entrypoint: "content.md", Directory: filepath.Join(s.Document.Root, "intro.fragment")}}
	d := mustDirectoryDataset(t, s)
	for _, raw := range d.pages {
		if bytes.Contains(raw, []byte(s.Document.Root)) {
			t.Fatal("borrowed filesystem locator entered inputs")
		}
	}
	content := directoryContent(t, d, "/terms", "")
	s.Records.Terms[0].CurrentRevision.Name = "Changed after capture"
	s.TermPlaces["charge"][0].Where = "changed.go"
	if err := os.RemoveAll(s.Document.Root); err != nil {
		t.Fatal(err)
	}
	page, err := content.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	if page.Terms.Directory.Rows[0].Cells[0].Text != "Charge" || page.Terms.Directory.Rows[0].Cells[5].Text != "source.go:12" {
		t.Fatal("capture borrowed mutable values")
	}
	cacheDir, owner := t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()}
	store, err := fragmentcache.Open(cacheDir, owner)
	if err != nil {
		t.Fatal(err)
	}
	renders, discoveries := 0, 0
	producer := directoryCountingProducer{SurfaceProducer: d.PageProducer(PageShellData{SagaID: appNavSaga, SagaTitle: "Directory fixture", ShellVersion: "owned"}), renders: &renders, discoveries: &discoveries}
	p := SurfacePreparer{Producer: producer, Store: store}
	request := PageShellRequest(DirectoryPageRequest("/", ""), RepresentationCore, PageStaticReadOnly)
	spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{SourceCommit: "unrelated-source-commit"}, request)
	if err != nil || renders != 0 {
		t.Fatalf("projection before fingerprint: %v", err)
	}
	first, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Dependencies) != 1 || first.Dependencies[0].CanonicalArgs.(NarrativeArgs).Target != saga.FragmentTarget(appNavSaga, "intro") {
		t.Fatal("lazy home dependency missing")
	}
	key, err := surfaceContext("directory").Key()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.EnsurePersist(context.Background(), key, first); err != nil {
		t.Fatal(err)
	}
	p.Store, err = fragmentcache.Open(cacheDir, owner)
	if err != nil {
		t.Fatal(err)
	}
	again, err := p.DescribeSurface(context.Background(), CapturedViewContext{SourceCommit: "another-source-commit", OriginalSagaRepository: "/other"}, request)
	if err != nil || again.InputFingerprint != spec.InputFingerprint {
		t.Fatal("unconsumed source identity entered key")
	}
	second, err := p.PrepareSurface(context.Background(), again)
	if err != nil {
		t.Fatal(err)
	}
	if renders != 1 || discoveries != 2 || !bytes.Equal(first.Body, second.Body) || len(second.Dependencies) != 1 {
		t.Fatalf("cache hit projected or skipped discovery: renders=%d discoveries=%d", renders, discoveries)
	}
	if len(second.Headers) != 1 || second.Headers[0].Value != pageVary {
		t.Fatal("native Vary lost")
	}
}

func TestPreparedDirectoryActualInputsInvalidate(t *testing.T) {
	base := directoryFixture(t)
	key := func(s DirectoryPageSources, path, group string) fragmentcache.InputKey {
		t.Helper()
		d := mustDirectoryDataset(t, s)
		c := directoryContent(t, d, path, group)
		spec, err := NewSurfaceSpec(DirectoryPageRequest(path, group), c, narrativeRenderer(), nil)
		if err != nil {
			t.Fatal(err)
		}
		return spec.InputFingerprint
	}
	for _, tc := range []struct {
		name, path, group string
		change            func(*DirectoryPageSources)
	}{
		{"record-set", "/personas", "", func(s *DirectoryPageSources) { s.Records.Personas = s.Records.Personas[:1] }},
		{"relationship", "/features", "persona", func(s *DirectoryPageSources) { s.Records.Stories[0].CurrentRevision.Personas = nil }},
		{"label", "/features", "all", func(s *DirectoryPageSources) { s.Document.Features[0].Plan.Labels = []string{"new label"} }},
		{"term-freshness", "/terms", "", func(s *DirectoryPageSources) { s.TermPlaces["charge"][0].Stale = false }},
		{"legacy-conflict", "/terms", "", func(s *DirectoryPageSources) { s.Records.Terms[1].RevisionHeads = []string{"r1"} }},
		{"inventory-count", "/technical/components", "", func(s *DirectoryPageSources) {
			s.Inventory.Records[1].CurrentRevision.Code = append(s.Inventory.Records[1].CurrentRevision.Code, requirements.Evidence{})
		}},
		{"deprecation-reason", "/deprecations", "", func(s *DirectoryPageSources) { s.Records.Deprecations[0].Revisions[0].Reason = "Changed reason" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := directoryFixture(t)
			before := key(s, tc.path, tc.group)
			tc.change(&s)
			if key(s, tc.path, tc.group) == before {
				t.Fatal("actual native input not fingerprinted")
			}
		})
	}
	first := key(base, "/terms", "")
	base.Document.Manifest.Source.Repository = "https://unrelated.example/new.git"
	base.Document.Root = t.TempDir()
	base.Records.Root = t.TempDir()
	if key(base, "/terms", "") != first {
		t.Fatal("unconsumed source locator invalidated terms")
	}
}

func TestPreparedDirectoryEmptyInvalidAndCanceledSelections(t *testing.T) {
	doc := &saga.Saga{Manifest: saga.Manifest{ID: "empty", Title: "Empty"}, Section: &saga.Section{Target: saga.SagaTarget("empty")}}
	d := mustDirectoryDataset(t, DirectoryPageSources{Document: doc, Records: requirements.Document{SagaID: "empty"}, Inventory: requirements.Inventory{SagaID: "empty"}})
	for _, path := range directoryPaths {
		group := ""
		if path == "/features" || path == "/roadmap" {
			group = "all"
		}
		if _, err := directoryContent(t, d, path, group).pageContent(context.Background(), PageStaticReadOnly); err != nil {
			t.Fatal(err)
		}
	}
	for _, request := range []SurfaceRequest{DirectoryPageRequest("/reviews", ""), DirectoryPageRequest("/plans", ""), DirectoryPageRequest("/terms", "all"), DirectoryPageRequest("/features", "search text"), DirectoryPageRequest("/features", "theme")} {
		if _, err := d.Content(request); err == nil {
			t.Fatalf("accepted unsupported selection %+v", request)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := CaptureDirectoryDataset(ctx, DirectoryPageSources{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := d.EnumerateReadSurfaces(ctx, CapturedViewContext{}, func(CatalogSurface) error { t.Fatal("canceled catalog yielded"); return nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	// Independent projections never mutate their captured source or each other.
	c := directoryContent(t, d, "/features", "all")
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, err := c.pageContent(context.Background(), PageStaticReadOnly)
			if err != nil {
				t.Error(err)
				return
			}
			p.Features.Query = "private projection"
		}()
	}
	wg.Wait()
	if directoryData(t, d, "/features", "all").Features.Query != "" {
		t.Fatal("projection mutated owned input")
	}
}

func TestPreparedDirectoryOwnsRawTechnicalSummary(t *testing.T) {
	document, _, _ := narrativeInputFixture(t)
	raw := "## Captured heading\n\n**Owned prose** and [native link](/technical/components).\n<script>unsafe()</script>\n"
	for _, part := range []struct{ path, id string }{{applayout.OverviewTechnicalDesign, "technical-summary"}, {applayout.OverviewDataModel, "model-summary"}} {
		dir := filepath.Join(document.Root, applayout.OverviewDir, part.path)
		writeServerFile(t, filepath.Join(dir, "fragment.json"), `{"version":2,"id":"`+part.id+`","title":"Native summary","media_type":"text/markdown","entrypoint":"content.md"}`)
		writeServerFile(t, filepath.Join(dir, "content.md"), raw)
	}
	document = mustSelectedDocument(t, document.Root)
	records, err := requirements.Load(document.Root, document.Manifest.ID)
	if err != nil {
		t.Fatal(err)
	}
	s := DirectoryPageSources{Document: document, Records: records, Inventory: requirements.Inventory{SagaID: document.Manifest.ID}}
	first := mustDirectoryDataset(t, s)
	before := directoryContent(t, first, "/technical", "")
	var captured directoryRaw
	if err = json.Unmarshal(before.raw, &captured); err != nil {
		t.Fatal(err)
	}
	if captured.Summary == nil || string(captured.Summary.Body) != raw || bytes.Contains(before.raw, []byte("<strong>Owned prose</strong>")) {
		t.Fatal("summary was not captured as raw owned bytes")
	}
	original, err := before.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	native := makeFragmentView(document.OverviewPart(applayout.OverviewTechnicalDesign), viewScope{})
	var ownedHTML, nativeHTML bytes.Buffer
	tmpl := serverTemplate(t)
	if err := tmpl.ExecuteTemplate(&ownedHTML, "fragment", original.Technical.Overview); err != nil {
		t.Fatal(err)
	}
	if err := tmpl.ExecuteTemplate(&nativeHTML, "fragment", native); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ownedHTML.Bytes(), nativeHTML.Bytes()) {
		t.Fatal("captured summary markup differs from native fragment projection")
	}

	path := filepath.Join(document.Root, applayout.OverviewDir, applayout.OverviewTechnicalDesign, "content.md")
	writeServerFile(t, path, "Changed summary body")
	changed := mustDirectoryDataset(t, s)
	oldSpec, _ := NewSurfaceSpec(DirectoryPageRequest("/technical", ""), before, narrativeRenderer(), nil)
	changedSpec, _ := NewSurfaceSpec(DirectoryPageRequest("/technical", ""), directoryContent(t, changed, "/technical", ""), narrativeRenderer(), nil)
	if oldSpec.InputFingerprint == changedSpec.InputFingerprint {
		t.Fatal("summary body missing from fingerprint")
	}
	if err := os.RemoveAll(document.Root); err != nil {
		t.Fatal(err)
	}
	after, err := before.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after.Technical.Overview, original.Technical.Overview) {
		t.Fatal("post-capture source edits/removal changed summary")
	}
	producer := first.PageProducer(PageShellData{SagaID: document.Manifest.ID, SagaTitle: document.Manifest.Title, ShellVersion: "owned"})
	spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, PageShellRequest(DirectoryPageRequest("/technical", ""), RepresentationCore, PageStaticReadOnly))
	if err != nil {
		t.Fatal(err)
	}
	result, err := producer.RenderSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(result.Body, []byte("<strong>Owned prose</strong>")) || bytes.Contains(result.Body, []byte("<script>")) {
		t.Fatal("summary did not use native safe Markdown renderer")
	}
}

func TestPreparedDirectorySelectedCaptureOutlivesSnapshot(t *testing.T) {
	document, _, _ := narrativeInputFixture(t)
	repo := filepath.Dir(document.Root)
	serverGit(t, repo, "init", "-q", "-b", "main")
	serverGit(t, repo, "config", "user.name", "Directory capture")
	serverGit(t, repo, "config", "user.email", "directory@example.test")
	writeServerFile(t, filepath.Join(repo, "source.txt"), "selected source")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "directory capture")
	selection := SnapshotSelection{SagaRoot: document.Root, SagaRevision: "HEAD", Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/app.git"}}
	before := serverGit(t, repo, "status", "--porcelain")
	var dataset *DirectoryDataset
	var borrowedRoot string
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		borrowedRoot = selected.SagaRoot
		var err error
		dataset, err = CaptureSelectedDirectories(ctx, selected)
		if err != nil {
			return err
		}
		if selected.View.Snapshot.Comparison.Kind != fragmentcache.NoComparison {
			t.Fatal("directory capture opened a comparison")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(borrowedRoot); !os.IsNotExist(err) {
		t.Fatal("snapshot extraction unexpectedly survived")
	}
	if got := directoryData(t, dataset, "/features", "all").Features.Total; got != 1 {
		t.Fatalf("selected directory rows=%d", got)
	}
	if serverGit(t, repo, "status", "--porcelain") != before {
		t.Fatal("directory capture modified owning checkout")
	}
	writeServerFile(t, filepath.Join(repo, "source.txt"), "unrelated code commit")
	serverGit(t, repo, "add", "source.txt")
	serverGit(t, repo, "commit", "-qm", "unrelated source change")
	var next *DirectoryDataset
	if err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		var err error
		next, err = CaptureSelectedDirectories(ctx, selected)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, path := range directoryPaths {
		if !bytes.Equal(dataset.pages[path], next.pages[path]) {
			t.Fatalf("unrelated code commit invalidated native input %s", path)
		}
	}

}

func TestPreparedDirectoryOwnsNativeNewnessAndWhiteboardMetadata(t *testing.T) {
	s := directoryFixture(t)
	target := s.Inventory.Records[1].Target
	s.Newness = &technicalNewness{Against: "main", Known: true, base: map[string]map[string]bool{target: {"r0": true}}}
	s.Whiteboards = []DirectoryWhiteboard{{ID: "notes", Name: "Authored board"}, {ID: "old-notes", Name: "Retired board"}}
	s.WhiteboardMetadata = requirements.WhiteboardMetadata{Stored: true, Roles: map[string]string{}, Boards: map[string]requirements.WhiteboardProperties{"old-notes": {Name: "Archived notes", Archived: true}}}
	d := mustDirectoryDataset(t, s)
	before := directoryData(t, d, "/technical/components", "").Technical
	usages := indexTechnicalUsages(s.Document, s.Inventory)
	native := technicalDirectoryPage(s.Inventory, s.Newness, "components", "", usages.itemCount)
	if !reflect.DeepEqual(before, native) {
		t.Fatal("captured native newness columns differ")
	}
	s.Newness.Against = "changed"
	s.Newness.base[target]["r1"] = true
	after := directoryData(t, d, "/technical/components", "").Technical
	if !reflect.DeepEqual(before, after) {
		t.Fatal("newness metadata borrowed mutable baseline")
	}
	if directoryData(t, d, "/technical", "").Technical.Newness != nil {
		t.Fatal("comparison metadata injected into landing page")
	}
	landing := directoryData(t, d, "/technical", "").Technical
	if len(landing.Whiteboards) != 2 || !landing.Whiteboards[1].Archived || landing.Whiteboards[1].Name != "Archived notes" {
		t.Fatal("archived whiteboard identity/metadata lost")
	}
	producer := d.PageProducer(PageShellData{SagaID: appNavSaga, SagaTitle: "Fixture", ShellVersion: "owned"})
	spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, PageShellRequest(DirectoryPageRequest("/technical", ""), RepresentationCore, PageStaticReadOnly))
	if err != nil {
		t.Fatal(err)
	}
	body, err := producer.RenderSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(body.Body, []byte(`data-directory-row="old-notes" data-directory-archived-row`)) {
		t.Fatal("archived whiteboard metadata missing in complete DOM")
	}
}

func TestPreparedDirectoryVisualSummaryUsesNativeMetadataAndNotes(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "summary.fragment")
	source := diagram.Document{Version: 1, Width: 300, Height: 120, Elements: []diagram.Element{
		{ID: "node", Kind: "node", Shape: "rect", Label: "System", Note: "**Bound note**", Width: 100, Height: 60, Style: "normal"},
		{ID: "other", Kind: "node", Shape: "rect", Label: "Other", Note: "Unbound *note*", X: 130, Width: 100, Height: 60, Style: "normal"},
	}}
	encoded, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	writeServerFile(t, filepath.Join(dir, "source.json"), string(encoded))
	for _, tc := range []struct{ media, body string }{{"image/svg+xml", `<svg viewBox="0 0 300 120"><rect width="100" height="60"/></svg>`}, {"text/html", `<html><style>body{color:var(--ink)}</style></html>`}, {"image/png", "owned image bytes"}, {"text/markdown", "# Summary\n\n**Owned body**"}} {
		t.Run(tc.media, func(t *testing.T) {
			writeServerFile(t, filepath.Join(dir, "body"), tc.body)
			f := &saga.Fragment{ID: "summary", Target: saga.FragmentTarget("summary", "summary"), Directory: dir, Entrypoint: "body", MediaType: tc.media, Diagram: &saga.DiagramSource{Source: "source.json"}, Landmarks: []saga.Landmark{{ID: "bound", Target: saga.LandmarkTarget("summary", "summary", "bound"), Selector: saga.LandmarkSelector{Type: "element", ElementID: "node"}}}}
			captured, err := captureDirectorySummary(root, "summary", f)
			if err != nil {
				t.Fatal(err)
			}
			if captured.Diagram.Elements[0].Note != "**Bound note**" {
				t.Fatal("notes rendered during capture")
			}
			native := makeFragmentView(f, viewScope{})
			var nativeBody, ownedBody bytes.Buffer
			tmpl := serverTemplate(t)
			if err := tmpl.ExecuteTemplate(&nativeBody, "fragment", native); err != nil {
				t.Fatal(err)
			}
			ownedFragment := *f
			ownedFragment.Directory = ""
			ownedFragment.Diagram = nil
			view := captured.view(&ownedFragment)
			if err := tmpl.ExecuteTemplate(&ownedBody, "fragment", view); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(nativeBody.Bytes(), ownedBody.Bytes()) {
				t.Fatal("visual summary departed from native markup")
			}
			if len(view.ElementNotes) != 1 || !strings.Contains(string(view.LandmarkViews[0].Note), "<strong>Bound note</strong>") {
				t.Fatal("bound/unbound notes lost")
			}
			writeServerFile(t, filepath.Join(dir, "body"), "changed source after capture")
			if again := captured.view(&ownedFragment); !reflect.DeepEqual(view, again) {
				t.Fatal("summary projection reread body")
			}
		})
	}
}

func TestPreparedDirectoryCatalogPreservesNativeSavedDeprecationSelections(t *testing.T) {
	s := directoryFixture(t)
	technical := discoveryRecord("saved-component", "content", s.Inventory.Records[1].Target)
	technical.Revisions[0].Target.Revision = s.Inventory.Records[1].Target + ":revision:older"
	board := discoveryRecord("saved-board", "content", "urn:change-saga:shop:whiteboard:notes")
	board.Revisions[0].Target.Revision = "urn:change-saga:shop:whiteboard:notes:revision:r1"
	board.Revisions[0].Target.Element = "part/element"
	s.Records.Deprecations = append(s.Records.Deprecations, technical, board)
	d := mustDirectoryDataset(t, s)
	savedTechnical, savedBoard := false, false
	expected := deprecationPlaceLink(deprecationPlace{Target: board.Revisions[0].Target.Target, Revision: board.Revisions[0].Target.Revision, Element: board.Revisions[0].Target.Element}, nil, s.WhiteboardMetadata)
	href, _ := url.Parse(expected.Href)
	if err := d.EnumerateDirectoryDetails(context.Background(), func(v DirectoryDetailSelection) error {
		if v.Kind == DirectoryTechnicalRecord && v.ID == s.Inventory.Records[1].Identity.ID && v.ContentDigest == "older" {
			savedTechnical = true
		}
		if v.Kind == DirectoryWhiteboardDetail && v.ID == "notes" && v.ContentDigest == href.Query().Get("content_digest") && v.Focus == href.Query().Get("focus") && v.LogicalPath == href.Path {
			savedBoard = true
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !savedTechnical || !savedBoard {
		t.Fatal("saved row links were absent or normalized away from native selectors")
	}
}

func TestPreparedDirectoryRestoresNativeMetadataAcrossAliasedTrees(t *testing.T) {
	s := directoryFixture(t)
	f := &saga.Fragment{ID: "pitch", Target: saga.FragmentTarget(appNavSaga, "pitch"), Path: applayout.OverviewDir + "/" + applayout.OverviewPitch, MediaType: "text/plain", Entrypoint: "content.md", HasCode: true, Landmarks: []saga.Landmark{{ID: "mark", Target: saga.LandmarkTarget(appNavSaga, "pitch", "mark"), HasCode: true, ItemMeta: &saga.ItemManifest{Kind: "callout"}}}}
	s.Document.Overview = &saga.Section{Target: saga.SectionTarget(appNavSaga, "overview"), HasCode: true, Fragments: []*saga.Fragment{f}}
	s.Document.Section.Fragments = append(s.Document.Section.Fragments, f)
	s.Document.Section.Children = append(s.Document.Section.Children, s.Document.Overview, s.Document.Features[0].Report)
	s.Document.Features[0].Report.HasCode = true
	d := mustDirectoryDataset(t, s)
	raw, err := directoryContent(t, d, "/", "").decode()
	if err != nil {
		t.Fatal(err)
	}
	if !raw.Document.Overview.HasCode || !raw.Document.Overview.Fragments[0].HasCode || !raw.Document.Overview.Fragments[0].Landmarks[0].HasCode || raw.Document.Overview.Fragments[0].Landmarks[0].ItemMeta.Kind != "callout" || !raw.Document.Features[0].Report.HasCode {
		t.Fatal("native private metadata lost in separately serialized projections")
	}
	if !directoryData(t, d, "/", "").ProjectPitch.HasCode {
		t.Fatal("home descriptor lost native linked-code metadata")
	}
}

func TestPreparedDirectoryIgnoresUnconsumedSourceEvidenceRepins(t *testing.T) {
	s := directoryFixture(t)
	reference := coderef.Reference{Commit: strings.Repeat("a", 40), Path: "source.go", Start: 1, End: 1}
	s.Records.Terms[0].CurrentRevision.Code = []coderef.Reference{reference}
	s.Inventory.Records[1].CurrentRevision.Code = []requirements.Evidence{{Reference: reference}}
	s.Records.Deprecations[0].Revisions[0].Code = []coderef.Reference{reference}
	s.Document.Features[0].Report.Code = []saga.CodeFile{{References: []coderef.Reference{reference}}}
	before := mustDirectoryDataset(t, s)
	s.Records.Terms[0].CurrentRevision.Code[0].Commit = strings.Repeat("b", 40)
	s.Inventory.Records[1].CurrentRevision.Code[0].Reference.Commit = strings.Repeat("b", 40)
	s.Records.Deprecations[0].Revisions[0].Code[0].Commit = strings.Repeat("b", 40)
	s.Document.Features[0].Report.Code[0].References[0].Commit = strings.Repeat("b", 40)
	after := mustDirectoryDataset(t, s)
	for _, path := range directoryPaths {
		if !bytes.Equal(before.pages[path], after.pages[path]) {
			t.Fatalf("unconsumed source OID entered directory fingerprint %s", path)
		}
	}
}

func TestPreparedDirectoryPairsFiniteSelectionWithNativeShell(t *testing.T) {
	s := directoryFixture(t)
	d := mustDirectoryDataset(t, s)
	calls := 0
	producer := d.PageProducerFor(func(ctx context.Context, view CapturedViewContext, args DirectoryPageArgs) (PageShellData, error) {
		calls++
		if args.Path != "/features" || args.Group != "persona" || view.SourceCommit != "selected" {
			t.Fatal("shell capture lost typed native selection/context")
		}
		return PageShellData{SagaID: appNavSaga, ShellVersion: "owned", Nav: []*navNodeView{{Title: "Persona grouping", Href: "/features", FeatureGrouping: &featureGroupingView{Path: "/features", Mode: args.Group}}}}, ctx.Err()
	})
	p := SurfacePreparer{Producer: producer}
	spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{SourceCommit: "selected"}, PageShellRequest(DirectoryPageRequest("/features", "persona"), RepresentationFull, PageStaticReadOnly))
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatal("native shell not captured before lookup")
	}
	result, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(result.Body, []byte("Persona grouping")) {
		t.Fatal("corresponding native shell lost")
	}
}
