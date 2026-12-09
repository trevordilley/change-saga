package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

func staticDirectoryManifest(t *testing.T) StaticManifest {
	t.Helper()
	sources := directoryFixture(t)
	dataset := mustDirectoryDataset(t, sources)
	producer := dataset.PageProducer(PageShellData{SagaID: sources.Document.Manifest.ID, ShellVersion: "directory-controls"})
	registry := NewStaticRouteRegistry()
	view := CapturedViewContext{Snapshot: surfaceContext("directory-controls")}
	for _, representation := range []Representation{RepresentationFull, RepresentationCore} {
		request := PageShellRequest(DirectoryPageRequest("/personas", ""), representation, PageStaticReadOnly)
		spec, err := producer.DescribeSurface(context.Background(), view, request)
		if err != nil {
			t.Fatal(err)
		}
		if err = registry.Register(spec, producer); err != nil {
			t.Fatal(err)
		}
		logical, err := NativeStaticRequest(request)
		if err != nil {
			t.Fatal(err)
		}
		if err = registry.Bind(logical, request); err != nil {
			t.Fatal(err)
		}
	}
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := registry.Prepare(context.Background(), view, SurfacePreparer{Store: cache, Cache: cache})
	if err != nil {
		t.Fatal(err)
	}
	return manifest
}

func TestStaticDirectoriesManifestProjectionAndNormalStore(t *testing.T) {
	manifest := staticDirectoryManifest(t)
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	preparer := SurfacePreparer{Store: cache, Cache: cache}
	projection, err := preparer.PrepareStaticDirectories(context.Background(), manifest, "/org/repo/")
	if err != nil {
		t.Fatal(err)
	}
	if len(projection.Config.Directories) != 2 || projection.Config.Directories[0].Path != "/personas" {
		t.Fatal("native complete directory variants missing", projection.Config)
	}
	if !strings.HasPrefix(projection.Path, "/org/repo/_saga/static-directories/") || !strings.Contains(projection.Path, strings.TrimPrefix(string(fragmentcache.DigestOutput(projection.Result.Body)), "sha256:")) {
		t.Fatal("trusted adapter lacks content-addressed placement", projection.Path)
	}
	contextKey, err := surfaceContext("directory-controls").Key()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = preparer.EnsurePersist(context.Background(), contextKey, projection.Result); err != nil {
		t.Fatal(err)
	}
	hit, err := preparer.PrepareStaticDirectories(context.Background(), manifest, "/org/repo/")
	if err != nil || !bytes.Equal(hit.Result.Body, projection.Result.Body) {
		t.Fatal("normal owner adapter hit failed", err)
	}
	other, err := preparer.PrepareStaticDirectories(context.Background(), manifest, "/other/")
	if err != nil || other.Result.descriptor.Input == projection.Result.descriptor.Input {
		t.Fatal("prefix-dependent adapter aliased", err)
	}
	manifest.Objects[0].Descriptor.Input = "invalid"
	if _, err = BuildStaticDirectoryConfig(manifest, "/org/repo/"); err == nil {
		t.Fatal("unvalidated manifest acquired a directory alias")
	}
}

type staticDirectoryBrowserCase struct {
	URL     string   `json:"url"`
	Keys    []string `json:"keys"`
	Caption string   `json:"caption,omitempty"`
}

func TestStaticDirectoriesHeaderlessBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE to installed Playwright; no install")
	}
	output := os.Getenv("STATIC_DIRECTORY_BROWSER_OUTPUT")
	if output == "" {
		output = t.TempDir()
	}
	if err := os.MkdirAll(output, 0o700); err != nil {
		t.Fatal(err)
	}
	sources := directoryFixture(t)
	// Directory search uses the complete reason, not the 180-rune preview.
	for i := range sources.Records.Deprecations[1].Revisions {
		sources.Records.Deprecations[1].Revisions[i].Reason = strings.Repeat("Long reason ", 25) + "hidden-after-preview café"
	}
	if sources.Records.Deprecations[1].CurrentRevision != nil {
		sources.Records.Deprecations[1].CurrentRevision.Reason = strings.Repeat("Long reason ", 25) + "hidden-after-preview café"
	}
	for i := 0; i < 150; i++ {
		sources.Records.Terms = append(sources.Records.Terms, requirements.Term{Identity: requirements.RecordIdentity{ID: fmt.Sprintf("bulk-%03d", i)}, CurrentRevision: &requirements.TermRevision{ID: "r1", Name: fmt.Sprintf("Bulk %03d café", i)}})
	}
	tmpl := serverTemplate(t)
	render := func(name string, value any) string {
		var body bytes.Buffer
		if err := tmpl.ExecuteTemplate(&body, name, value); err != nil {
			t.Fatal(err)
		}
		return body.String()
	}
	graph := newAppGraph(sources.Document, sources.Records, sources.Quality)
	pages := map[string]string{}
	config := StaticDirectoryConfig{Version: 1, BasePath: "/org/repo/", Directories: []StaticDirectoryRule{}}
	var cases []staticDirectoryBrowserCase
	keys := func(view *directoryView) []string {
		result := []string{}
		for _, row := range view.Rows {
			if !row.Hidden {
				result = append(result, row.Key)
			}
		}
		return result
	}
	terms := termsDirectory(sources.Records, sources.TermPlaces, "")
	pages["/terms"] = render("directory", terms)
	config.Directories = append(config.Directories, StaticDirectoryRule{Path: "/terms", Representation: RepresentationCore, Variants: []StaticDirectoryVariant{{}}})
	for _, query := range []string{"", "café", "BULK 149", "no such term", "charge", "  bulk 007  "} {
		native := termsDirectory(sources.Records, sources.TermPlaces, query)
		cases = append(cases, staticDirectoryBrowserCase{URL: "/terms?q=" + url.QueryEscape(query), Keys: keys(native), Caption: native.Caption()})
	}
	for _, path := range []string{"/features", "/roadmap"} {
		var variants []StaticDirectoryVariant
		for _, group := range []string{"all", "theme", "persona", "label", "milestone"} {
			view := completeFeatureDirectory(sources.Document, graph, group, path == "/roadmap")
			selection := path
			variant := StaticDirectoryVariant{}
			if group != "all" {
				selection += "?group=" + group
				variant.Group = group
			}
			pages[selection] = render("feature-grouping", featureGroupingView{Path: path, Mode: group, HasThemes: true}) + render("directory", view)
			variants = append(variants, variant)
			for _, query := range []string{"", "archived", "Next"} {
				for _, show := range []bool{false, true} {
					copy := *view
					copy.Rows = append([]directoryRow{}, view.Rows...)
					copy.ShowArchived = show
					copy.apply(query)
					u, _ := url.Parse(selection)
					q := u.Query()
					q.Set("q", query)
					if show {
						q.Set("archived", "show")
					}
					u.RawQuery = q.Encode()
					cases = append(cases, staticDirectoryBrowserCase{URL: u.String(), Keys: keys(&copy), Caption: copy.Caption()})
				}
			}
		}
		config.Directories = append(config.Directories, StaticDirectoryRule{Path: path, Representation: RepresentationCore, Variants: variants})
	}
	plans := &saga.Saga{}
	when := time.Unix(10, 0)
	for i := 0; i < 130; i++ {
		plan := &saga.Plan{PlanManifest: saga.PlanManifest{ID: fmt.Sprintf("plan-%03d", i), Title: fmt.Sprintf("Plan café %03d", i)}}
		if i%3 == 0 {
			plan.DeliveredAt = &when
		}
		plans.Plans = append(plans.Plans, plan)
	}
	pages["/plans"] = render("directory", plansDirectory(plans, planStories{}, "", false))
	config.Directories = append(config.Directories, StaticDirectoryRule{Path: "/plans", Representation: RepresentationCore, Variants: []StaticDirectoryVariant{{}}})
	for _, query := range []string{"", "delivered", "café", "no-result"} {
		for _, archived := range []bool{false, true} {
			view := plansDirectory(plans, planStories{}, query, archived)
			q := url.Values{"q": {query}}
			if archived {
				q.Set("archived", "show")
			}
			cases = append(cases, staticDirectoryBrowserCase{URL: "/plans?" + q.Encode(), Keys: keys(view), Caption: view.Caption()})
		}
	}
	var reviewRows []reviewSummaryView
	for i := 0; i < 130; i++ {
		state := reviewstate.StateOpen
		if i%3 == 0 {
			state = reviewstate.StateMerged
		}
		reviewRows = append(reviewRows, reviewSummaryView{Report: reviewstate.Report{ID: fmt.Sprintf("pr-%03d", i), Title: fmt.Sprintf("Review café %03d", i), State: state}, Href: fmt.Sprintf("/reviews/pr-%03d", i), Matches: i == 0})
	}
	for _, details := range []bool{false, true} {
		index := reviewIndexView{ReadOnly: true, Reviews: append([]reviewSummaryView{}, reviewRows...)}
		if !details {
			for i := range index.Reviews {
				index.Reviews[i].DetailsHref = index.Reviews[i].Href + "/summary"
			}
		}
		finishReviewIndexView(&index, "", false)
		body, err := renderNativeReviewBody("review-index", index)
		if err != nil {
			t.Fatal(err)
		}
		key := "/reviews"
		if details {
			key += "?details=all"
		}
		pages[key] = string(body)
		for _, query := range []string{"", "merged", "pr-129", "no-result"} {
			for _, archived := range []bool{false, true} {
				view := reviewsDirectory(index.Reviews, query, archived)
				q := url.Values{"q": {query}}
				if details {
					q.Set("details", "all")
				}
				if archived {
					q.Set("archived", "show")
				}
				cases = append(cases, staticDirectoryBrowserCase{URL: "/reviews?" + q.Encode(), Keys: keys(view), Caption: view.Caption()})
			}
		}
	}
	config.Directories = append(config.Directories, StaticDirectoryRule{Path: "/reviews", Representation: RepresentationCore, Variants: []StaticDirectoryVariant{{}, {DetailsAll: true}}})
	for _, segment := range []string{"systems", "components"} {
		query := func(q string) *directoryView {
			view := technicalDirectoryPage(sources.Inventory, nil, segment, q, func(string) (int, int) { return 0, 0 })
			if segment == "systems" {
				return view.Systems
			}
			return view.Components
		}
		path := "/technical/" + segment
		pages[path] = render("directory", query(""))
		config.Directories = append(config.Directories, StaticDirectoryRule{Path: path, Representation: RepresentationCore, Variants: []StaticDirectoryVariant{{}}})
		for _, q := range []string{"", "Named", "no-result"} {
			view := query(q)
			cases = append(cases, staticDirectoryBrowserCase{URL: path + "?q=" + url.QueryEscape(q), Keys: keys(view), Caption: view.Caption()})
		}
	}
	deprecations := makeDeprecationDirectoryPage(sources.Records, graph, sources.WhiteboardMetadata, url.Values{}, false)
	pages["/deprecations"] = render("deprecation-directory", deprecations)
	config.Directories = append(config.Directories, StaticDirectoryRule{Path: "/deprecations", Representation: RepresentationCore, Variants: []StaticDirectoryVariant{{}}})
	for _, raw := range []string{"", "state=withdrawn", "state=active&scope=content", "q=old-54", "q=no-result", "q=hidden-after-preview", "scope=code", "page=%2Ffeatures%2Fbilling", "page=%2Ffeatures%2Fcheckout", "state=unknown"} {
		query, _ := url.ParseQuery(raw)
		want := makeDeprecationDirectoryPage(sources.Records, graph, sources.WhiteboardMetadata, query, false)
		ids := []string{}
		for _, row := range want.Rows {
			ids = append(ids, row.ID)
		}
		cases = append(cases, staticDirectoryBrowserCase{URL: "/deprecations?" + raw, Keys: ids})
	}
	encoded, _ := json.Marshal(config)
	script := "globalThis.SagaStaticDirectories=(" + string(staticDirectoryJavaScript) + ")(" + string(encoded) + ");"
	start, end := strings.Index(appJavaScript, "  function filterDirectory(directory)"), strings.Index(appJavaScript, "  function filterTree(")
	if start < 0 || end <= start {
		t.Fatal("native directory function boundary missing")
	}
	// Execute the exact native function, not a test reimplementation of matching.
	bindings := "const staticNavigation=null,q=(s,r=document)=>r.querySelector(s),qa=(s,r=document)=>[...r.querySelectorAll(s)],within=(r,s)=>[...r.querySelectorAll(s)];\n" + appJavaScript[start:end] + "\nglobalThis.nativeDirectoryPrepare=prepareDirectories;"
	fixture := struct {
		Pages    map[string]string            `json:"pages"`
		Cases    []staticDirectoryBrowserCase `json:"cases"`
		Script   string                       `json:"script"`
		Bindings string                       `json:"bindings"`
	}{pages, cases, script, bindings}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	fixturePath := filepath.Join(output, "fixture.json")
	if err = os.WriteFile(fixturePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	probe, _ := filepath.Abs("../../e2e/support/static-directories-probe.mjs")
	command := exec.CommandContext(t.Context(), "node", probe, fixturePath, output)
	log, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("headerless native directory probe: %v\n%s", err, log)
	}
	t.Log(string(log))
}
