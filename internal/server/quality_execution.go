package server

import (
	"context"
	"fmt"
	"html/template"
	"net/url"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/qualityid"
)

type executionPageView struct {
	Title, Target                  string
	Feature                        traceLink
	Blocks                         []executionBlockView
	Platform, Runtime, Description string
	TemplateBody                   string
	TemplateCode                   []*termCodeView
	TemplateIssues                 []string
	Implementations                []automatedEntryView
}
type executionBlockView struct {
	ID, Kind, Shell, Cwd string
	Needs                []string
	Prose                template.HTML
	Mappings             []traceLink
	Code                 []*termCodeView
	Issues               []string
}

func executionHref(feature string) string { return "/quality/execution/" + url.PathEscape(feature) }
func executionNav(doc quality.Document, feature string) *navNodeView {
	for _, e := range doc.Executions {
		if e.Bank == nil && e.Feature == feature {
			return &navNodeView{Title: "Execution", Href: executionHref(feature), NodeID: "nav-" + domID(quality.ExecutionTarget(doc.SagaID, feature)), Icon: "quality"}
		}
	}
	return nil
}
func (a *app) executionPage(ctx context.Context, graph *appGraph, feature string, bank bool) (*executionPageView, error) {
	for _, e := range graph.quality.Executions {
		if e.Key() != feature || (e.Bank != nil) != bank {
			continue
		}
		page := &executionPageView{Title: e.Title, Target: e.Target(graph.quality.SagaID), Feature: traceLink{Title: "Quality", Href: "/quality"}, Platform: e.Platform}
		if e.Bank != nil {
			page.TemplateBody = e.Bank.Template
			page.TemplateCode = a.referenceCode(ctx, e.Bank.TemplateCode, "bank template")
			page.TemplateIssues = quality.TemplateIssues(*e.Bank, func(ref coderef.Reference) bool {
				for _, code := range a.referenceCode(ctx, []coderef.Reference{ref}, "bank template") {
					if code.Stale || code.Integrity == "unavailable" {
						return false
					}
				}
				return true
			})
			page.Runtime = e.Bank.Runtime
			page.Description = e.Bank.Description
			for _, test := range e.Bank.Tests {
				entry := automatedEntryView{ID: test.ID, Title: test.Title, Level: test.Level, Selector: test.Selector, Code: a.referenceCode(ctx, test.Code, "automated test implementation"), Product: a.referenceCode(ctx, test.ImplementationUnderTest, "implementation under test")}
				for _, m := range test.Cases {
					link := graph.link(m.TestCase)
					link.Note = "Pinned definition: " + m.TestRevision
					reasons := quality.BankTestIssues(graph.quality, *e.Bank, test, m, "", func(ref coderef.Reference) bool {
						for _, code := range a.referenceCode(ctx, []coderef.Reference{ref}, "automated test implementation") {
							if code.Stale || code.Integrity == "unavailable" {
								return false
							}
						}
						return true
					})
					if len(reasons) > 0 {
						link.Note += " · " + strings.Join(reasons, "; ")
					}
					entry.Cases = append(entry.Cases, graph.qualityMappingLink(link, m))
				}
				page.Implementations = append(page.Implementations, entry)
			}
		}
		currency := a.executionCurrency(ctx, graph, e)
		for _, b := range e.Blocks {
			row := executionBlockView{ID: b.ID, Kind: b.Kind, Shell: b.Shell, Cwd: b.Cwd, Needs: b.Needs, Prose: markdownWithAnchors(b.Prose, page.Target+"-"+b.ID), Code: a.referenceCode(ctx, b.Code, "execution documentation")}
			issues := currency[b.ID]
			row.Issues = append(row.Issues, issues[""]...)
			for _, m := range b.Tests {
				link := graph.link(m.TestCase)
				link.Note = "Pinned test definition: " + m.TestRevision
				if len(issues[m.TestCase]) > 0 {
					link.Note += " · " + strings.Join(issues[m.TestCase], "; ")
				}
				row.Mappings = append(row.Mappings, graph.qualityMappingLink(link, m))
			}
			page.Blocks = append(page.Blocks, row)
		}
		return page, nil
	}
	return nil, errAppPageNotFound
}

const executionTemplates = `
{{define "quality-mapping-links"}}<ul class="trace-links">{{range .}}<li data-trace-target="{{.Target}}">{{if .Href}}<a href="{{.Href}}">{{.Title}}</a>{{else}}<span>{{.Title}}</span>{{end}}{{if .Kind}} <small class="trace-kind">{{.Kind}}</small>{{end}}{{if .Note}} <small class="trace-note">{{.Note}}</small>{{end}}{{if .MappingScope}}<p class="trace-note" data-mapping-scope>{{.MappingScope}}</p>{{end}}{{if .MappingSteps}}{{template "trace-links" .MappingSteps}}{{end}}</li>{{end}}</ul>{{end}}

{{define "execution-page"}}<article class="app-page reading-page" data-quality-execution-page>
<nav class="requirements-breadcrumbs" aria-label="Execution breadcrumb"><a href="/quality">Quality</a><span>/</span><a href="/quality/automated-testing">Automated testing</a><span>/</span><strong>{{.Title}}</strong></nav>
<header class="page-heading"><p class="app-page-kind">Quality · Automated testing</p><h1>{{.Title}}</h1><p class="essay-subtext">Authored instructions for verifying canonical test cases.</p></header>
<section class="essay-abstract"><p>These instructions describe how to run verification. They contain no execution results. Suite commands may cover several human-readable cases; their exact mappings and source pins remain visible.</p></section>
{{if .Platform}}<p>Platform: <strong>{{.Platform}}</strong>{{if .Runtime}} · Runtime: {{.Runtime}}{{end}}</p>{{end}}{{if .Description}}<p>{{.Description}}</p>{{end}}
<div class="essay-body">{{if .TemplateBody}}<section class="app-page-section" data-bank-template><h2>Output template</h2><p><code>quality exec</code> interpolates the selected tests into this authored template. The bank supplies every output byte; no output format or shell wrapper is chosen by the CLI.</p><div class="fragment-markdown"><pre><code>{{.TemplateBody}}</code></pre></div>{{range .TemplateIssues}}<p class="requirements-conflict">{{.}}</p>{{end}}{{if .TemplateCode}}<details class="reading-details"><summary>Exact template dependencies</summary>{{template "reference-code" .TemplateCode}}</details>{{end}}</section>{{else}}<p>No output template authored; execution documentation remains readable.</p>{{end}}{{if .Implementations}}<section class="app-page-section"><h2>Automated implementations</h2>{{range .Implementations}}<section id="test-{{.ID}}"><h3>{{.Title}}</h3><p><code>{{.ID}}</code> · {{.Level}}</p>{{if .Selector}}<p>Runner selector: <code>{{.Selector}}</code></p>{{end}}{{template "quality-mapping-links" .Cases}}<details class="reading-details"><summary>Exact implementation evidence</summary>{{if .Code}}<h4>Exact test implementation</h4>{{template "reference-code" .Code}}{{end}}{{if .Product}}<h4>Implementation under test</h4>{{template "reference-code" .Product}}{{end}}</details></section>{{end}}</section>{{end}}{{range .Blocks}}<section class="app-page-section" id="{{.ID}}" data-execution-block="{{.ID}}"><h2>{{.ID}}</h2><p class="app-page-kind">{{.Kind}}{{if .Cwd}} · Working directory: <code>{{.Cwd}}</code> (from source root; this block only){{end}}</p>
{{if .Prose}}<div class="fragment-markdown">{{.Prose}}</div>{{end}}{{if .Issues}}<div class="requirements-conflict" role="alert">{{range .Issues}}<p>{{.}}</p>{{end}}</div>{{end}}
{{if .Needs}}<p>Requires earlier blocks: {{range .Needs}}<a href="#{{.}}">{{.}}</a> {{end}}</p>{{end}}
{{if .Shell}}<div class="fragment-markdown"><pre><code class="language-sh">{{.Shell}}</code></pre></div>{{end}}
{{if .Mappings}}<h3>Canonical test cases</h3>{{template "quality-mapping-links" .Mappings}}{{end}}
{{if .Code}}<h3>Exact execution dependencies</h3>{{template "reference-code" .Code}}{{end}}
</section>{{end}}</div></article>{{end}}
`

func (a *app) executionCurrency(ctx context.Context, graph *appGraph, e quality.Execution) map[string]map[string][]string {
	return quality.ExecutionCurrency(graph.quality, e, func(ref coderef.Reference) bool {
		for _, code := range a.referenceCode(ctx, []coderef.Reference{ref}, "execution documentation") {
			if code.Stale || code.Integrity == "unavailable" {
				return false
			}
		}
		return true
	})
}

type automatedEntryView struct {
	ID, Title, Level, Selector string
	Cases                      []traceLink
	Code, Product              []*termCodeView
}

func executionDocumentHref(e quality.Execution) string {
	if e.Bank != nil {
		return "/quality/banks/" + url.PathEscape(e.ID)
	}
	return executionHref(e.Feature)
}

// Mapping scope is authored metadata, independent of code/source currency.
// A missing current step stays named without a misleading current anchor.
func (graph *appGraph) qualityMappingLink(link traceLink, mapping quality.ExecutionMapping) traceLink {
	if len(mapping.Steps) == 0 {
		link.MappingScope = "Whole case (all steps)"
		return link
	}
	link.MappingScope = "Mapped steps"
	ref, err := qualityid.Parse(mapping.TestCase)
	if err != nil {
		return link
	}
	canonical := graph.findTestCase(ref.ID)
	known := 0
	for _, id := range mapping.Steps {
		urn, _ := qualityid.Step(ref.SagaID, ref.ID, id)
		step := traceLink{Title: id, Target: urn, Note: "Not present in the current definition"}
		if canonical != nil && canonical.CurrentRevision != nil {
			for _, current := range canonical.CurrentRevision.Steps {
				if current.ID == id {
					step.Href = testCaseHref(ref.ID) + "#step-" + url.PathEscape(id)
					step.Note = ""
					known++
				}
			}
		}
		link.MappingSteps = append(link.MappingSteps, step)
	}
	if canonical != nil && canonical.CurrentRevision != nil {
		link.MappingScope = fmt.Sprintf("Mapped steps (%d of %d current steps)", known, len(canonical.CurrentRevision.Steps))
		if known < len(mapping.Steps) {
			link.MappingScope += fmt.Sprintf(" · %d missing step IDs", len(mapping.Steps)-known)
		}
	}
	return link
}
