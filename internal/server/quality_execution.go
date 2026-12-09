package server

import (
	"context"
	"html/template"
	"net/url"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/quality"
)

type executionPageView struct {
	Title, Target string
	Feature       traceLink
	Blocks        []executionBlockView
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
		if e.Feature == feature {
			return &navNodeView{Title: "Execution", Href: executionHref(feature), NodeID: "nav-" + domID(quality.ExecutionTarget(doc.SagaID, feature)), Icon: "quality"}
		}
	}
	return nil
}
func (a *app) executionPage(ctx context.Context, graph *appGraph, feature string) (*executionPageView, error) {
	for _, e := range graph.quality.Executions {
		if e.Feature != feature {
			continue
		}
		page := &executionPageView{Title: e.Title, Target: quality.ExecutionTarget(graph.quality.SagaID, feature), Feature: graph.link("urn:change-saga:" + graph.quality.SagaID + ":feature:" + feature)}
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
				row.Mappings = append(row.Mappings, link)
			}
			page.Blocks = append(page.Blocks, row)
		}
		return page, nil
	}
	return nil, errAppPageNotFound
}

const executionTemplates = `
{{define "execution-page"}}<article class="app-page reading-page" data-quality-execution-page>
<nav class="requirements-breadcrumbs" aria-label="Execution breadcrumb">{{with .Feature}}<a href="{{.Href}}">{{.Title}}</a><span>/</span>{{end}}<span>Quality</span><span>/</span><strong>Execution</strong></nav>
<header class="page-heading"><p class="app-page-kind">Quality · Execution</p><h1>{{.Title}}</h1><p class="essay-subtext">Authored instructions for verifying canonical test cases.</p></header>
<section class="essay-abstract"><p>These instructions describe how to run verification. They contain no execution results. Suite commands may cover several human-readable cases; their exact mappings and source pins remain visible.</p></section>
<div class="essay-body">{{range .Blocks}}<section class="app-page-section" id="{{.ID}}" data-execution-block="{{.ID}}"><h2>{{.ID}}</h2><p class="app-page-kind">{{.Kind}}{{if .Cwd}} · Working directory: <code>{{.Cwd}}</code> (from source root; this block only){{end}}</p>
{{if .Prose}}<div class="fragment-markdown">{{.Prose}}</div>{{end}}{{if .Issues}}<div class="requirements-conflict" role="alert">{{range .Issues}}<p>{{.}}</p>{{end}}</div>{{end}}
{{if .Needs}}<p>Requires earlier blocks: {{range .Needs}}<a href="#{{.}}">{{.}}</a> {{end}}</p>{{end}}
{{if .Shell}}<div class="fragment-markdown"><pre><code class="language-sh">{{.Shell}}</code></pre></div>{{end}}
{{if .Mappings}}<h3>Canonical test cases</h3>{{template "trace-links" .Mappings}}{{end}}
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
