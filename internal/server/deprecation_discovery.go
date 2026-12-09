package server

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/twentyideas/changesaga/internal/deprecationview"
	"github.com/twentyideas/changesaga/internal/requirements"
)

// Discovery reads authored heads only. Target health and code provenance are
// resolved by the existing inspector when the reader opens a record.
type deprecationSummary struct {
	ID, URN, State, Scope, Reason, Preview, DetailHref string
	Targets                                            []deprecationPlace
	// Complete native search facts, including untruncated reasons and decoded
	// destination paths. Static filtering never infers them from preview HTML.
	SearchText string
	Pages      []string
}

type deprecationPlace struct {
	Target, Element, Revision, Href, Label string
}

type deprecationDirectory struct {
	Rows                                       []deprecationSummary
	Search, State, Scope, Page, Next, Previous string
	Total                                      int
}

func (row deprecationSummary) DirectoryPages() string {
	encoded, _ := json.Marshal(append([]string{}, row.Pages...))
	return string(encoded)
}

func deprecationSummaries(doc requirements.Document, selected map[string]bool) []deprecationSummary {
	rows := []deprecationSummary{}
	for _, dep := range doc.Deprecations {
		urn, _ := requirements.DeprecationURN(doc.SagaID, dep.Identity.ID)
		row := deprecationSummary{ID: dep.Identity.ID, URN: urn, State: "conflicted", DetailHref: "/api/deprecations?" + url.Values{"deprecation": {urn}}.Encode()}
		if dep.CurrentRevision != nil && dep.CurrentLifecycle != nil {
			row.State = string(dep.CurrentLifecycle.State)
		}
		matched := deprecationSummarySelected(dep, doc.SagaID, selected)
		var reasons []string
		for _, revision := range deprecationDefinitionHeads(dep, doc.SagaID) {
			if row.Scope == "" {
				row.Scope = revision.Scope
			} else if row.Scope != revision.Scope {
				row.Scope = "mixed"
			}
			reasons = append(reasons, revision.Reason)
			row.Targets = append(row.Targets, deprecationPlace{Target: revision.Target.Target, Element: revision.Target.Element, Revision: revision.Target.Revision})
		}
		if !matched {
			continue
		}
		row.Reason = strings.Join(reasons, " · ")
		preview := []rune(row.Reason)
		if len(preview) > 180 {
			preview = append(preview[:180], '…')
		}
		row.Preview = string(preview)
		rows = append(rows, row)
	}
	return rows
}

// This is the native compact selection, shared with pre-render closure capture.
func deprecationSummarySelected(dep requirements.Deprecation, sagaID string, selected map[string]bool) bool {
	if selected == nil {
		return true
	}
	for _, revision := range deprecationDefinitionHeads(dep, sagaID) {
		if selected[revision.Target.Target] {
			return true
		}
	}
	return false
}

func deprecationDefinitionHeads(dep requirements.Deprecation, sagaID string) []requirements.DeprecationRevision {
	var heads []requirements.DeprecationRevision
	for _, revision := range dep.Revisions {
		head, _ := requirements.DeprecationRevisionURN(sagaID, dep.Identity.ID, revision.ID)
		if slices.Contains(dep.RevisionHeads, head) {
			heads = append(heads, revision)
		}
	}
	return heads
}

func deprecationPlaceLink(place deprecationPlace, graph *appGraph, metadata requirements.WhiteboardMetadata) deprecationPlace {
	parts := strings.Split(place.Target, ":")
	place.Label = recordLabel(place.Target)
	if len(parts) < 5 {
		return place
	}
	kind, id := parts[3], parts[4]
	switch kind {
	case "whiteboard":
		// Named URLs retain identity even when the role owner changes.
		place.Href = whiteboardMetadataHref(metadata, id, "")
		if place.Element != "" {
			// An appearance belongs to its authored revision, not an unverified
			// element at the current head.
			revision := strings.TrimPrefix(place.Revision, place.Target+":revision:")
			place.Href = whiteboardFocusHref(whiteboardMetadataHref(metadata, id, revision), place.Element)
		}
	case "component", "system", "data-entity", "erd", "erd-overlay":
		place.Href = technicalHref(kind, id, strings.TrimPrefix(place.Revision, place.Target+":revision:"))
	default:
		if graph != nil {
			link := graph.link(place.Target)
			place.Href = link.Href
			if link.Title != "" {
				place.Label = link.Title
			}
		}
	}
	return place
}

func makeDeprecationDirectory(doc requirements.Document, graph *appGraph, metadata requirements.WhiteboardMetadata, query url.Values) *deprecationDirectory {
	return makeDeprecationDirectoryPage(doc, graph, metadata, query, true)
}

// The prepared dataset uses the same rows and links without live pagination.
func makeDeprecationDirectoryPage(doc requirements.Document, graph *appGraph, metadata requirements.WhiteboardMetadata, query url.Values, paginate bool) *deprecationDirectory {
	view := &deprecationDirectory{Search: query.Get("q"), State: query.Get("state"), Scope: query.Get("scope"), Page: query.Get("page")}
	rows := deprecationSummaries(doc, nil)
	filtered := []deprecationSummary{}
	for _, row := range rows {
		if view.State != "" && view.State != "all" && row.State != view.State {
			continue
		}
		if view.Scope != "" && row.Scope != view.Scope && row.Scope != "mixed" {
			continue
		}
		matchedPage := view.Page == ""
		text := row.ID + " " + row.Reason
		for i, place := range row.Targets {
			place = deprecationPlaceLink(place, graph, metadata)
			row.Targets[i] = place
			text += " " + place.Target + " " + place.Label
			if href, err := url.Parse(place.Href); err == nil && href.Path != "" {
				row.Pages = append(row.Pages, href.Path)
				if href.Path == view.Page {
					matchedPage = true
				}
			}
		}
		row.SearchText = text
		if !matchedPage || !strings.Contains(strings.ToLower(text), strings.ToLower(view.Search)) {
			continue
		}
		filtered = append(filtered, row)
	}
	view.Total = len(filtered)
	if !paginate {
		view.Rows = filtered
		return view
	}
	offset, _ := strconv.Atoi(query.Get("offset"))
	if offset < 0 || offset > len(filtered) {
		offset = 0
	}
	end := min(offset+50, len(filtered))
	view.Rows = filtered[offset:end]
	link := func(offset int) string {
		q := maps.Clone(query)
		q.Set("offset", strconv.Itoa(offset))
		return "/deprecations?" + q.Encode()
	}
	if end < len(filtered) {
		view.Next = link(end)
	}
	if offset > 0 {
		view.Previous = link(max(0, offset-50))
	}
	return view
}

// compactDeprecations is embedded beside content. It contains no expanded
// prose or provenance and does not perform code resolution.
func (a *app) compactDeprecations(w http.ResponseWriter, doc requirements.Document, selected map[string]bool, query url.Values) {
	rows := compactDeprecationRows(doc, selected, query)
	writeIncrementalHeaders(w, "text/html; charset=utf-8")
	renderHTML(w, a.template, "deprecation-summary", rows, "Deprecations could not be listed.")
}

func compactDeprecationRows(doc requirements.Document, selected map[string]bool, query url.Values) []deprecationSummary {
	rows := deprecationSummaries(doc, selected)
	for i := range rows {
		q := maps.Clone(query)
		q.Del("compact")
		q.Set("deprecation", rows[i].URN)
		rows[i].DetailHref = "/api/deprecations?" + q.Encode()
	}
	return rows
}

func codeDeprecationSummaries(doc requirements.Document, records []deprecationview.Record, query url.Values) []deprecationSummary {
	allowed := map[string]bool{}
	for _, row := range records {
		allowed[row.Identity.ID] = true
	}
	summaries := compactDeprecationRows(doc, nil, query)
	compact := summaries[:0]
	for _, row := range summaries {
		if allowed[row.ID] {
			compact = append(compact, row)
		}
	}
	return compact
}

const deprecationDiscoveryTemplates = `
{{define "deprecation-summary"}}{{if .}}<div class="deprecation-summary" data-deprecation-summary><button type="button" class="deprecation-badge" data-deprecation-list aria-label="Deprecations on this content">Deprecations · {{len .}}</button><div hidden data-deprecation-entries>{{range .}}<div data-deprecation-entry data-deprecation-id="{{.URN}}" data-deprecation-state="{{.State}}" data-deprecation-href="{{.DetailHref}}" data-deprecation-preview="{{.Preview}}">{{range .Targets}}<span data-deprecation-anchor="{{domID .Target}}" data-deprecation-target="{{.Target}}" data-deprecation-element="{{.Element}}" data-deprecation-revision="{{.Revision}}"></span>{{end}}<button type="button" class="deprecation-entry-button" data-deprecation-detail="{{.DetailHref}}">{{.Preview}}</button><small>{{.Scope}} · {{.State}}</small></div>{{end}}</div></div>{{end}}{{end}}
{{define "deprecation-directory"}}<article class="deprecation-directory reading-surface"><header class="page-heading"><h1>Deprecations</h1><p>Recorded reasons to stop using content or specific code. Open a record for its current health, replacement and history.</p></header><form method="get" action="/deprecations" class="deprecation-filters"><label>Search <input type="search" aria-label="Search" name="q" value="{{.Search}}" placeholder="Reason or target"></label><label>State <select name="state" aria-label="State"><option value="all">All states</option><option value="active"{{if eq .State "active"}} selected{{end}}>Active</option><option value="withdrawn"{{if eq .State "withdrawn"}} selected{{end}}>Withdrawn</option><option value="conflicted"{{if eq .State "conflicted"}} selected{{end}}>Conflicted</option></select></label><label>Scope <select name="scope" aria-label="Scope"><option value="">Content and code</option><option value="content"{{if eq .Scope "content"}} selected{{end}}>Content</option><option value="code"{{if eq .Scope "code"}} selected{{end}}>Code</option></select></label>{{if .Page}}<input type="hidden" name="page" value="{{.Page}}">{{end}}<button type="submit">Filter</button></form><p data-deprecation-page{{if not .Page}} hidden{{end}}><span data-deprecation-page-label>On {{.Page}}</span> · <a href="/deprecations" data-deprecation-page-clear>Show the whole Saga</a></p><p role="status" data-deprecation-count>{{.Total}} recorded {{if eq .Total 1}}deprecation{{else}}deprecations{{end}}</p><ul class="deprecation-results">{{range .Rows}}<li data-deprecation-result="{{.ID}}" data-deprecation-state="{{.State}}" data-deprecation-scope="{{.Scope}}" data-deprecation-search="{{.SearchText}}" data-deprecation-pages="{{.DirectoryPages}}"><button type="button" class="deprecation-entry-button" data-deprecation-detail="{{.DetailHref}}">{{.Preview}}</button><p>{{.Scope}} · {{.State}}</p>{{range .Targets}}<p>{{if .Href}}<a href="{{.Href}}">Show {{.Label}}{{if .Element}} · {{.Element}}{{end}}</a>{{else}}Target no longer available: <code>{{.Target}}</code>{{end}}</p>{{end}}</li>{{end}}<li data-deprecation-none{{if .Rows}} hidden{{end}}>No recorded deprecations match these filters.</li></ul><nav aria-label="Deprecation pages">{{if .Previous}}<a href="{{.Previous}}">Previous</a>{{end}} {{if .Next}}<a href="{{.Next}}">Next</a>{{end}}</nav></article>{{end}}
`
