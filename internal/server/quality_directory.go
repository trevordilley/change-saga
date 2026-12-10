package server

import (
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/qualityid"
	"github.com/twentyideas/changesaga/internal/requirements"
	"strings"
)

func projectQualityNav(doc quality.Document, activeCase string) *navNodeView {
	banks := []*navNodeView{}
	for _, e := range doc.Executions {
		title := e.Title
		if e.Platform != "" {
			title += " · " + e.Platform
		}
		banks = append(banks, &navNodeView{Title: title, Href: executionDocumentHref(e), NodeID: "nav-" + domID(e.Target(doc.SagaID)), Icon: "quality"})
	}
	cases := []*navNodeView{}
	// The searchable directory holds the bank. The sidebar shows only the open
	// case, rather than expanding hundreds of unrelated scenarios on every page.
	if activeCase != "" {
		for _, row := range testCaseNav(doc, "") {
			if row.Href == testCaseHref(activeCase) {
				cases = append(cases, row)
				break
			}
		}
	}
	return navSection("Quality", "/quality", "nav-quality", "quality", []*navNodeView{
		navSection("Test cases", "/quality/test-cases", "nav-test-cases", "quality", cases),
		navSection("Automated testing", "/quality/automated-testing", "nav-automated-testing", "quality", banks),
	})
}
func (g *appGraph) testInFeature(test quality.TestCase, feature string) bool {
	urn, _ := qualityid.TestCase(g.quality.SagaID, test.Identity.ID)
	for _, r := range g.outbound[urn] {
		if r.Type != requirements.RelationVerifies {
			continue
		}
		for _, story := range g.requirements.Stories {
			su := "urn:change-saga:" + g.quality.SagaID + ":story:" + story.Identity.ID
			if story.Feature == feature && (r.To == su || strings.HasPrefix(r.To, su+":criterion:")) {
				return true
			}
		}
	}
	return false
}
func qualityDirectory(g *appGraph, path, query, feature string) *directoryView {
	d := &directoryView{ID: "quality-directory", Title: "Quality", Lede: "Project-wide canonical test cases and platform-specific automated test banks. These are authored definitions and instructions, not run results.", Action: path, Query: query, Label: "Filter quality", Noun: "section", Nouns: "sections", Columns: []directoryColumn{{Title: "Name", Wide: true}, {Title: "Scope"}}, Empty: "No records in this section."}
	switch path {
	case "/quality/test-cases":
		d.Title = "Test cases"
		d.Noun = "case"
		d.Nouns = "cases"
		d.Command = "quality test-case add"
		d.Columns = []directoryColumn{{Title: "Case", Wide: true}, {Title: "Lifecycle"}}
		for _, test := range g.quality.TestCases {
			if feature != "" && !g.testInFeature(test, feature) {
				continue
			}
			title := test.Identity.ID
			if test.CurrentRevision != nil {
				title = test.CurrentRevision.Title
			}
			state := "unresolved"
			if test.CurrentLifecycle != nil {
				state = string(test.CurrentLifecycle.State)
			}
			d.Rows = append(d.Rows, directoryRow{Key: test.Identity.ID, Cells: []directoryCell{linkCell(title, testCaseHref(test.Identity.ID)), textCell(state)}})
		}
	case "/quality/automated-testing":
		d.Title = "Automated testing"
		d.Noun = "entry"
		d.Nouns = "entries"
		d.Command = "quality bank set --from bank.json"
		d.Columns = []directoryColumn{{Title: "Test bank / legacy guide", Wide: true}, {Title: "Platform / runtime"}}
		for _, e := range g.quality.Executions {
			context := "Legacy execution guide; platform unclassified"
			if e.Bank != nil {
				context = e.Platform
				if e.Bank.Runtime != "" {
					context += " / " + e.Bank.Runtime
				}
			}
			d.Rows = append(d.Rows, directoryRow{Key: e.Target(g.quality.SagaID), Cells: []directoryCell{linkCell(e.Title, executionDocumentHref(e)), textCell(context)}})
		}
	default:
		d.Rows = []directoryRow{{Key: "cases", Cells: []directoryCell{linkCell("Test cases", "/quality/test-cases"), textCell("Human-readable behavior shared across stories and platforms")}}, {Key: "banks", Cells: []directoryCell{linkCell("Automated testing", "/quality/automated-testing"), textCell("Platform-specific implementations, suites and runner instructions")}}}
	}
	rows := d.Rows
	d.Rows = nil
	for _, row := range rows {
		d.addRow(row)
	}
	d.apply(query)
	return d
}
