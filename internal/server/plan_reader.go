package server

import (
	"html/template"
	"strings"
)

func planEssayLinks(view *deckOverviewView, planID string) {
	if view == nil {
		return
	}
	body := string(view.Body)
	for _, reference := range view.References {
		if reference.Problem == "" {
			body = strings.ReplaceAll(body, `href="#`+reference.DOMID+`"`, `href="`+planHref(planID)+`/walkthrough#`+reference.Anchor+`"`)
		}
	}
	view.Body = template.HTML(body) // #nosec G203 -- only generated internal destinations replace safe-rendered links.
}

const planReaderTemplates = `
{{define "plan-section-links"}}<nav class="plan-section-links" aria-label="Plan sections">{{range .Navigation}}<a class="plan-section-link" href="{{.Href}}"{{if .Current}} aria-current="page"{{end}}><svg class="i" aria-hidden="true" focusable="false"><use href="#i-{{.Icon}}"></use></svg>{{.Title}}</a>{{end}}</nav>{{end}}
{{define "plan-face-controls"}}<nav class="deck-face-controls" aria-label="Deck view"><button type="button" data-deck-face-button="front" aria-pressed="false">Front</button><button type="button" data-deck-face-button="back" aria-pressed="true">Back</button></nav>{{end}}
{{define "plan-overview"}}<article class="review-surface plan-surface" data-plan="{{.Plan.ID}}" data-plan-overview data-plan-walkthrough="{{planHref .Plan.ID}}/walkthrough" data-plan-legacy-anchors="{{.LegacyAnchors}}">{{template "plan-head" .}}
{{with .Overview}}{{template "essay-subtext" .Subtext}}{{template "essay-abstract" (essayAbstract .Abstract .Target)}}
{{if .Generated}}<p class="app-empty">An overview essay hasn’t been authored for this Plan.</p>{{else}}<div class="essay-body" data-essay-body id="{{.DOMID}}">{{.Body}}</div>{{end}}
{{if .References}}<section class="overview-references" aria-label="Essay references"><h2>Walkthrough references</h2><ul>{{range .References}}<li id="{{.DOMID}}">{{if .Problem}}<span>{{.Label}}</span><p>{{.Problem}}</p>{{else}}<a href="{{planHref $.Plan.ID}}/walkthrough#{{.Anchor}}">{{.Label}}</a><p class="plan-note">{{.Title}}</p>{{end}}</li>{{end}}</ul></section>{{end}}{{end}}
{{if .Plan.DataModel}}<p class="plan-model-summary"><a href="{{planHref .Plan.ID}}/data-model">Data Model</a> · {{len .Plan.DataModel.Changes}} planned relationship changes</p>{{else}}<p class="plan-note"><a href="{{planHref .Plan.ID}}/data-model">Data Model</a> · relationship changes haven’t been assessed.</p>{{end}}
{{if .Prototypes}}<section><h2>Prototypes</h2><ul>{{range .Prototypes}}<li><a href="{{.Href}}">{{.Title}}</a></li>{{end}}</ul></section>{{end}}
{{if .Reviews}}<section><h2>Reviews implementing this Plan</h2><ul>{{range .Reviews}}<li>{{if .Href}}<a href="{{.Href}}">{{.Title}}</a>{{else}}{{.Title}}{{end}}</li>{{end}}</ul></section>{{end}}
</article>{{end}}
{{define "plan-data-model"}}<div class="plan-model-view" data-plan="{{.Plan.ID}}" data-plan-data-model>
{{if .Model.Whiteboard}}{{template "plan-whiteboard" .Model}}{{else}}<article class="review-surface plan-surface">{{template "plan-head" .}}<h2>Data Model</h2>
{{if not .Plan.DataModel}}<p class="app-empty" data-plan-data-model-unassessed>Relationship changes haven’t been assessed for this Plan.</p>
{{else if .Plan.DataModel.Changes}}<p class="app-empty" data-plan-model-missing-visual>The Data Model whiteboard hasn’t been authored yet. Recorded relationship changes remain available below; no entities or cardinalities are inferred from their prose.</p>
{{else}}<p class="plan-model-text" data-plan-model-no-changes>{{.Plan.DataModel.Summary}}</p>{{end}}</article>{{end}}
{{if .Model.Changes}}<details class="plan-model-change-index{{if .Model.Whiteboard}} whiteboard-overlay{{else}} plan-model-index-inline{{end}}" aria-label="Recorded relationship changes"><summary>Changes <span>{{len .Model.Changes}}</span></summary><ul>{{range .Model.Changes}}<li><button type="button" data-plan-drawer="{{.Drawer}}" data-plan-drawer-title="Relationship change" data-plan-drawer-beside data-plan-model-focus="{{.Focus}}"><span class="plan-model-operation {{.Operation}}">{{if eq .Operation "create"}}Create{{else if eq .Operation "delete"}}Delete{{else}}Change{{end}}</span> {{.Relation}}</button></li>{{end}}</ul></details>{{end}}
{{range .Model.Selections}}<template id="{{.ID}}"><section class="plan-drawer" data-plan-model-selection>{{range .Sources}}{{template "plan-model-source" .}}{{end}}{{range .Changes}}{{template "plan-model-change" .}}{{end}}</section></template>{{end}}
</div>{{end}}
{{define "plan-model-source"}}<section class="plan-model-source" data-plan-model-source="{{.Target}}" data-plan-model-source-state="{{.State}}"><h2>Assessed baseline</h2><p><strong>{{.Name}}</strong> · {{.State}}</p><p class="plan-model-text"><code>{{.Digest}}</code></p>{{if .Href}}<p><a data-plan-model-definition href="{{.Href}}">View assessed definition</a></p>{{end}}{{if .ERD}}<h3>View in overall ERD</h3><ul>{{range .ERD}}<li><a data-plan-model-erd href="{{.Href}}">{{.Title}}</a></li>{{end}}</ul>{{end}}<p class="plan-note">{{.Note}}</p></section>{{end}}
{{define "plan-model-change"}}<section class="plan-model-change" data-plan-relation-change="{{.ID}}"><header><span class="plan-model-operation {{.Operation}}">{{if eq .Operation "create"}}Create{{else if eq .Operation "delete"}}Delete{{else}}Change{{end}}</span><h2>{{.Relation}}</h2></header><dl class="plan-model-diff">{{if .Before}}<div class="plan-model-before"><dt>Before</dt><dd>{{.Before}}</dd></div>{{end}}{{if .After}}<div class="plan-model-after"><dt>After</dt><dd>{{.After}}</dd></div>{{end}}</dl><h3>Why</h3><p class="plan-model-text">{{.Rationale}}</p></section>{{end}}

`

const planReaderStyles = `
.plan-model-source{border-bottom:1px solid var(--line-soft);padding-bottom:20px;margin-bottom:24px}.plan-model-source code{overflow-wrap:anywhere}
.plan-section-links{padding:8px 0;border-block:1px solid var(--line-soft);margin:10px 0}
.plan-section-links a{display:flex;align-items:center;gap:7px;padding:7px 8px;color:var(--muted);font:12px/1.45 var(--ui);text-decoration:none}
.plan-section-links a:hover{background:var(--bg-inset);color:var(--ink)}
.plan-section-links a[aria-current=page]{background:var(--sel);color:var(--accent);font-weight:600;box-shadow:inset 2px 0 var(--accent)}
.plan-model-summary{padding:12px 0;border-block:1px solid var(--line-soft)}
.plan-model-change{padding:20px 0;border-bottom:1px solid var(--line)}
.plan-model-change header{display:flex;gap:10px;align-items:baseline;flex-wrap:wrap}
.plan-model-change h2{margin:0;font-size:16px;overflow-wrap:anywhere}
.plan-model-change h3{margin:12px 0 4px;font-size:13px}
.plan-model-operation{font-size:12px;font-weight:650}
.plan-model-operation.create{color:var(--diagram-green-accent)}
.plan-model-operation.delete{color:var(--red)}
.plan-model-operation.change{color:var(--accent)}
.plan-model-diff{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,250px),1fr));gap:14px;margin:12px 0}
.plan-model-diff>div{padding:12px;border-left:3px solid var(--line);background:var(--bg-subtle);min-width:0}
.plan-model-diff .plan-model-after{border-color:var(--diagram-green-accent)}
.plan-model-diff dt{font-weight:650;font-size:12px;margin-bottom:6px}
.plan-model-diff dd{margin:0;white-space:pre-wrap;overflow-wrap:anywhere}
.plan-model-text{white-space:pre-wrap;overflow-wrap:anywhere}
.plan-task-card [data-plan-task-slides] h3{font-size:12px;margin:10px 0 4px}
.plan-model-view:has(.whiteboard-canvas){height:100%;position:relative}
.plan-model-change-index{top:20px;right:20px;width:min(330px,calc(100% - 40px));box-sizing:border-box;padding:10px 12px;z-index:2}
.plan-model-change-index summary{cursor:pointer;font-weight:600}
.plan-model-change-index summary span{color:var(--muted);font-weight:400;margin-left:4px}
.plan-model-change-index ul{padding:0;margin:8px 0 0;list-style:none;max-height:40vh;overflow:auto}
.plan-model-change-index button{display:block;width:100%;text-align:left;border:0;border-radius:5px;background:none;color:var(--ink);padding:9px 7px;font:13px/1.45 var(--ui);overflow-wrap:anywhere}
.plan-model-change-index button:hover,.plan-model-change-index button:focus-visible{background:var(--sel);outline:2px solid var(--accent);outline-offset:-2px}
.plan-model-index-inline{position:static;width:auto;max-width:100%;margin:0 24px}
.plan-model-selected{outline:2px solid var(--accent);outline-offset:5px}
@media(min-width:1001px){body:has(.diff-drawer.open.plan-node-drawer) [data-plan-data-model] .whiteboard-canvas{margin-right:440px}}
@media(max-width:1200px){.plan-model-change-index.whiteboard-overlay{top:auto;bottom:100px}}
@media(max-width:760px){.plan-model-change-index.whiteboard-overlay{right:12px;left:12px;width:auto;bottom:140px}}

`
