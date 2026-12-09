package server

import (
	"bytes"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/saga"
)

func TestNativeNestedSectionHistoryUsesOnlyAddressedTargets(t *testing.T) {
	root := filepath.Join(t.TempDir(), "nested.saga")
	writeServerFile(t, filepath.Join(root, "saga.json"), `{"version":5,"id":"nested","title":"Nested","source":{"repository":"https://example.test/app.git"}}`)
	writeServerFeature(t, root)
	writeServerFile(t, filepath.Join(serverFeatureDir(root), "summary.fragment", "fragment.json"), `{"version":2,"id":"summary","title":"Summary","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeServerFile(t, filepath.Join(serverFeatureDir(root), "summary.fragment", "content.md"), "Native feature reading.\n")
	outer := filepath.Join(serverFeatureDir(root), "outer.chapter")
	inner := filepath.Join(outer, "inner")
	writeServerFile(t, filepath.Join(outer, "chapter.json"), `{"version":2,"id":"outer","title":"Outer"}`)
	writeServerFile(t, filepath.Join(inner, "section.json"), `{"version":2,"id":"inner","title":"Inner"}`)
	writeServerFile(t, filepath.Join(inner, "deep.fragment", "fragment.json"), `{"version":2,"id":"deep","title":"Deep","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeServerFile(t, filepath.Join(inner, "deep.fragment", "content.md"), "Native nested reading.\n")
	document, validation, err := saga.LoadNarrative(root)
	if err != nil || !validation.Valid {
		t.Fatalf("admitted nested narrative: %v %+v", err, validation)
	}
	// Feature.Report is a loader-created grouping, joined into the root by its
	// children. The feature page renders its fragments through the overview
	// template; that grouping has no independently addressable history target.
	generic := document.Features[0].Report
	var addressed *saga.Section
	var visit func(*saga.Section)
	visit = func(section *saga.Section) {
		if section.Title == "Outer" {
			addressed = section
		}
		for _, child := range section.Children {
			visit(child)
		}
	}
	visit(document.Section)
	if generic == nil || generic.Target != "" || addressed == nil || addressed.Target == "" {
		t.Fatalf("fixture must contain an unaddressed grouping and native addressed chapter: %+v %+v", generic, addressed)
	}
	tmpl := serverTemplate(t)
	for _, test := range []struct {
		section            *saga.Section
		template, fragment string
	}{{generic, "overview", "summary"}, {addressed, "section", "deep"}} {
		section := test.section
		var body bytes.Buffer
		if err := tmpl.ExecuteTemplate(&body, test.template, makeSectionView(section, viewScope{})); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(body.String(), `data-history-href="/api/history?target="`) {
			t.Fatal("native section emitted an unusable empty-target history control")
		}
		want := `data-history-href="/api/history?target=` + url.QueryEscape(saga.FragmentTarget("nested", test.fragment)) + `"`
		if !strings.Contains(body.String(), want) {
			t.Fatal("nested fragment lost its supported native history control", body.String())
		}
		if section.Target != "" && !strings.Contains(body.String(), `data-history-href="/api/history?target=`+url.QueryEscape(section.Target)+`"`) {
			t.Fatal("addressed chapter lost its native history control")
		}
	}
}
