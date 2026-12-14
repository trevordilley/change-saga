package server

import (
	"bytes"
	"html/template"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestWorkspaceSectionsRemainReachableWhenEmpty(t *testing.T) {
	tmpl, err := newPageTemplate()
	if err != nil {
		t.Fatal(err)
	}
	for _, renderer := range []*template.Template{tmpl, reviewTemplates} {
		for _, current := range []string{"documentation", "features", "roadmap", "plans", "review"} {
			var output bytes.Buffer
			if err := renderer.ExecuteTemplate(&output, "side-links", current); err != nil {
				t.Fatal(err)
			}
			html := output.String()
			if strings.Count(html, `aria-current="page"`) != 1 {
				t.Fatalf("%s: %s", current, html)
			}
			for _, path := range []string{"/", "/features", "/roadmap", "/plans", "/reviews"} {
				if !strings.Contains(html, `href="`+path+`"`) {
					t.Fatalf("missing %s in %s", path, current)
				}
			}
		}
	}
}

func TestPrimarySectionFollowsCanonicalFeatureOnDeepLinks(t *testing.T) {
	sources := appNavFixture(t)
	sources.document.Features[1].Plan.Status = "planned"
	cases := []struct {
		data pageData
		want string
	}{
		{pageData{Saga: sources.document}, "documentation"},
		{pageData{Saga: sources.document, PageFeature: "billing"}, "features"},
		{pageData{Saga: sources.document, PageFeature: "catalog"}, "roadmap"},
		{pageData{Saga: sources.document, Features: &directoryView{Action: "/features"}}, "features"},
		{pageData{Saga: sources.document, Features: &directoryView{Action: "/roadmap"}}, "roadmap"},
		{pageData{Saga: sources.document, ReviewSide: true}, "review"},
		{pageData{Saga: sources.document, PlanSide: true}, "plans"},
	}
	for _, tc := range cases {
		if got := tc.data.Side(); got != tc.want {
			t.Fatalf("section=%s, want %s", got, tc.want)
		}
		sources.area = tc.want
		nodes := shownNav(makeAppNavTree(sources))
		for _, node := range nodes {
			expected := map[string]string{"documentation": "Overview", "features": "Features", "roadmap": "Roadmap", "plans": "Plans", "review": "Reviews"}[tc.want]
			if node.Title != expected {
				t.Fatalf("%s leaked into %s", node.Title, tc.want)
			}
		}
	}
}

func TestPriorityGroupsSortRankedBeforeUnrankedWithoutChangingAuthoredOrder(t *testing.T) {
	sources := appNavFixture(t)
	doc := sources.document
	doc.Features = nil
	for index, id := range []string{"later", "first", "unranked", "also-first"} {
		feature := appNavFeature(id, id)
		feature.Plan.Priority = []int{3, 1, 0, 1}[index]
		doc.Features = append(doc.Features, feature)
	}
	for _, planned := range []bool{false, true} {
		for _, feature := range doc.Features {
			feature.Plan.Status = "built"
			if planned {
				feature.Plan.Status = "planned"
			}
		}
		collection := featureCollection(doc, planned)
		got := []string{}
		for _, feature := range collection.Features {
			got = append(got, feature.ID)
		}
		if strings.Join(got, "|") != "first|also-first|later|unranked" {
			t.Fatal(got)
		}
		groups := featureGroups(collection, sources.requirements, "priority")
		if len(groups) != 3 || groups[0].Title != "Priority 1" || groups[1].Title != "Priority 3" || groups[2].Title != "Unranked" || len(groups[0].Features) != 2 {
			t.Fatalf("%+v", groups)
		}
		if doc.Features[0].ID != "later" {
			t.Fatal("presentation reordered the canonical model")
		}
		graph := &appGraph{document: doc, requirements: sources.requirements}
		directory := featureCollectionDirectory(doc, graph, "", "", "priority", planned)
		if directory.Total != 4 || directory.Nouns != "features" {
			t.Fatalf("priority duplicated memberships: %+v", directory)
		}
	}
	doc.FeatureThemes = []*saga.FeatureTheme{{FeatureTheme: applayout.FeatureTheme{ID: "category", Title: "Category"}}}
	for _, path := range []string{"/features", "/roadmap", "/features/first"} {
		request := httptest.NewRequest("GET", path, nil)
		if featureCollectionGrouping(request, doc, path == "/roadmap") != "priority" {
			t.Fatalf("theme displaced priority at %s", path)
		}
	}
}
