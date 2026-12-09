package server

import (
	"net/http"

	"github.com/twentyideas/changesaga/internal/saga"
)

type planAssumptionLink struct{ Title, Kind, Status, Href string }
type planAssumptionView struct {
	saga.PlanAssumptionRecord
	DOMID    string
	Tasks    []planTaskLink
	PlanWide bool
}

func planAssumptionHref(planID, target string) string {
	return planHref(planID) + "/assumptions#" + domID(target)
}
func planTaskAssumptions(plan *saga.Plan, task string) []planAssumptionLink {
	result := []planAssumptionLink{}
	for _, record := range plan.AssumptionsForTask(task) {
		result = append(result, planAssumptionLink{Title: record.Title, Kind: record.Kind, Status: record.Status, Href: planAssumptionHref(plan.ID, record.Target)})
	}
	return result
}
func planRefutedAssumptions(plan *saga.Plan) []planAssumptionLink {
	result := []planAssumptionLink{}
	for _, record := range plan.AssumptionRecords() {
		if record.Status == "refuted" {
			result = append(result, planAssumptionLink{Title: record.Title, Kind: record.Kind, Status: record.Status, Href: planAssumptionHref(plan.ID, record.Target)})
		}
	}
	return result
}
func (a *app) planAssumptionsPage(w http.ResponseWriter, r *http.Request) {
	view, _, ready := a.planPageFor(w, r)
	if view == nil {
		return
	}
	fillPlanAssumptions(view, ready)

	a.inShell(w, r, "plan-assumptions", view, reviewSurfaces{deckLabel: "Plan", title: view.Plan.Title + " assumptions and expectations"})
}

func fillPlanAssumptions(view *planPageView, ready *planReadiness) {
	for _, record := range view.Plan.AssumptionRecords() {
		value := planAssumptionView{PlanAssumptionRecord: record, DOMID: domID(record.Target), PlanWide: len(record.Tasks) == 0}
		for _, task := range view.Plan.Tasks {
			if value.PlanWide {
				value.Tasks = append(value.Tasks, taskLink(view.Plan, task, ready))
				continue
			}
			for _, id := range record.Tasks {
				if task.ID == id {
					value.Tasks = append(value.Tasks, taskLink(view.Plan, task, ready))
				}
			}
		}
		if record.Kind == "initial" {
			view.InitialAssumptions = append(view.InitialAssumptions, value)
		} else {
			view.OutcomeAssumptions = append(view.OutcomeAssumptions, value)
		}
	}
}

const planAssumptionTemplates = `
{{define "plan-assumption-warnings"}}{{if .AssumptionWarnings}}<aside class="plan-assumption-warning" data-plan-assumption-warning><strong>Assumptions and Expectations require replanning or further work.</strong><ul>{{range .AssumptionWarnings}}<li><a href="{{.Href}}">{{if eq .Kind "initial"}}Assumption{{else}}Expectation{{end}}: {{.Title}}</a> · refuted</li>{{end}}</ul><p>Review the affected work and evidence before continuing. Task state and checkpoint judgments remain separate.</p></aside>{{end}}{{end}}
{{define "plan-assumption-links"}}{{if .}}<section class="plan-task-assumptions" data-task-assumptions><h3>Assumptions &amp; Expectations</h3><ul>{{range .}}<li class="{{if eq .Status "refuted"}}plan-assumption-refuted{{end}}"><a href="{{.Href}}">{{if eq .Kind "initial"}}Assumption{{else}}Expectation{{end}}: {{.Title}}</a> · {{.Status}}</li>{{end}}</ul></section>{{end}}{{end}}
{{define "plan-assumptions"}}<article class="review-surface plan-surface" data-plan="{{.Plan.ID}}" data-plan-assumptions>{{template "plan-head" .}}<h2>Assumptions &amp; Expectations</h2><p>Assumptions are premises this approach relies on. Expectations describe what should be true because the implementation is finished.</p><p>These statements come from the human drafting the Plan. Ask for their wording or explicit confirmation, help clarify scope and checks, and record their answer. Do not invent assumptions or expectations for them.</p>
{{if not .Plan.Assumptions}}{{if .Plan.Delivered}}<p data-plan-assumptions-uncollected>This delivered Plan has no recorded human input for Assumptions or Expectations. No response has been inferred or backfilled.</p>{{else}}<section class="plan-assumptions-uncollected" data-plan-assumptions-uncollected><h3>Ask the human while drafting</h3><p><strong>Assumptions:</strong> What must already be true for this approach to work? What, if false, would make us stop and rethink part or all of the Plan?</p><p><strong>Expectations:</strong> What should be true after implementation? What baseline, scope and observable checks would show it?</p><p>Neither set has been collected. Absence does not mean there are no assumptions or expectations. Ask the human to identify them or explicitly say none.</p></section>{{end}}{{else}}<section class="plan-assumption-source"><h3>Human input</h3><p class="plan-model-text" data-plan-assumptions-human-input>{{.Plan.Assumptions.HumanInput}}</p></section>
<section data-plan-assumptions-initial><h2>Assumptions</h2><p>If a premise proves false, revisit the affected Tasks and design before dependent work continues.</p>{{range .InitialAssumptions}}{{template "plan-assumption-card" .}}{{else}}<p>The human identified no Assumptions.</p>{{end}}</section>
<section data-plan-assumptions-outcome><h2>Expectations</h2><p>Check the expected consequences against the finished implementation. Done Tasks do not prove these outcomes.</p>{{range .OutcomeAssumptions}}{{template "plan-assumption-card" .}}{{else}}<p>The human identified no Expectations.</p>{{end}}</section>{{end}}</article>{{end}}
{{define "plan-assumption-card"}}<article id="{{.DOMID}}" class="plan-assumption-card {{if eq .Status "refuted"}}plan-assumption-refuted{{end}}" data-plan-assumption="{{.ID}}" data-assumption-status="{{.Status}}"><header><h3>{{.Title}}</h3><span class="plan-state {{if eq .Status "refuted"}}warn{{end}}">{{.Status}}</span></header><p class="plan-model-text">{{.Statement}}</p><dl><dt>How to check</dt><dd class="plan-model-text">{{.Check}}</dd><dt>If false</dt><dd class="plan-model-text">{{.IfFalse}}</dd>{{if .Evidence}}<dt>Observed evidence</dt><dd class="plan-model-text">{{.Evidence}}</dd>{{end}}</dl><h4>{{if .PlanWide}}Affects the whole Plan{{else}}Affected Tasks{{end}}</h4>{{if .Tasks}}<ul>{{range .Tasks}}<li><a href="{{.Href}}">{{.Title}}</a></li>{{end}}</ul>{{end}}</article>{{end}}
`

const planAssumptionStyles = `
.plan-assumption-card{border:1px solid var(--line-soft);border-radius:10px;padding:20px;margin:18px 0;scroll-margin-top:70px}
.plan-assumption-card header{display:flex;align-items:start;gap:14px;justify-content:space-between}.plan-assumption-card h3{margin-top:0}
.plan-assumption-card dt{font-weight:650;margin-top:12px}.plan-assumption-card dd{margin:5px 0 16px}
.plan-assumption-source,.plan-assumptions-uncollected{background:var(--surface);border:1px solid var(--line-soft);padding:18px;border-radius:10px;margin:18px 0}
.plan-assumption-warning{border-inline-start:4px solid var(--accent);padding:12px 18px;margin:18px 0;background:var(--surface)}
.plan-assumption-refuted{border-color:var(--accent)}.plan-task-assumptions{font:13px/1.6 var(--ui);margin:14px 0}.plan-task-assumptions h3{font-size:13px}
`
