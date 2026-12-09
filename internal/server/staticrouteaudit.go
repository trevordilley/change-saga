package server

import "strings"

// StaticRouteDisposition classifies reader utility, not HTTP safety by verb.
type StaticRouteDisposition string

const (
	StaticPrepared StaticRouteDisposition = "prepared"
	StaticAdapted  StaticRouteDisposition = "static-adapted"
	StaticOptional StaticRouteDisposition = "unavailable-diagnostic"
)

type StaticRouteAudit struct {
	Pattern     string                 `json:"pattern"`
	Disposition StaticRouteDisposition `json:"disposition"`
	Contract    string                 `json:"contract"`
}

// This explicit inventory is checked against newMux by an AST test. New GETs
// force a deliberate reading-policy decision; POSTs never enter the manifest.
func StaticNativeRouteAudit() []StaticRouteAudit {
	routes := []StaticRouteAudit{
		{"GET /requirements/{story}/criteria/{criterion}", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /requirements/{story}", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /requirements", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /terms/{term}", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /terms", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /deprecations", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /chapters/{chapter}", StaticAdapted, "302 destination; HX-Request true yields 204/HX-Redirect with native chapter anchor"},
		{"GET /personas/{persona}", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /personas", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /flags", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /design-system", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /technical/pages/{essay}", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /technical/whiteboards/{board}", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /technical/{kind}/{id}", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /technical/{area}", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /technical", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /features/{feature}", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /feature-themes", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /feature-themes/{theme}", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /features", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /roadmap", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /tests/{test}", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /prototypes/{prototype}", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /plans", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /plans/{id}", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /plans/{id}/data-model", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /plans/{id}/assumptions", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /plans/{id}/walkthrough", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /plans/{id}/tasks/{task}", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /plans/{id}/tasks", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /plans/{id}/visual/{slide}", StaticPrepared, "Native asset inventory; exact source, provenance and saga_scheme"},
		{"GET /reviews", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /reviews/{id}", StaticPrepared, "Native page selection; full, HX kept/replaced shell and core variants"},
		{"GET /reviews/{id}/summary", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /reviews/{id}/item-diffs", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /reviews/{id}/code", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /reviews/{id}/file-diff", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /reviews/{id}/coverage", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /reviews/{id}/visual/{slide}", StaticPrepared, "Native asset inventory; exact source, provenance and saga_scheme"},
		{"GET /reviews/{id}/annotations", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /reviews/{id}/feedback", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /reviews/{id}/line-threads", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /assets/{hash}/{name}", StaticPrepared, "Native asset inventory; exact source, provenance and saga_scheme"},
		{"GET /records/{urn}", StaticAdapted, "Native semantic record redirect; concrete prefixed index.html entry"},
		{"GET /decks", StaticAdapted, "Native async deck-viewer HTML; explicit static full200/no-cache policy omits live ETag/conditional304"},
		{"GET /app.js", StaticPrepared, "Native asset inventory; exact source, provenance and saga_scheme"},
		{"GET /theme.js", StaticPrepared, "Native asset inventory; exact source, provenance and saga_scheme"},
		{"GET /theme.css", StaticPrepared, "Native asset inventory; exact source, provenance and saga_scheme"},
		{"GET /theme", StaticOptional, "Optional live diagnostic; disclosed unavailable"},
		{"GET /theme/diagram.svg", StaticOptional, "Optional live diagnostic; disclosed unavailable"},
		{"GET /api/documentation", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/diagram-annotation", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/whiteboard-element", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/technical-usages", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/code", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/coverage", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/totals", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/reference-code", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/task-code", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/layers", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/change", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/history", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/coverage-file", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/coverage-target", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/file-diff", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/deprecations", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/target-code", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/file-owners", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/section", StaticPrepared, "Finite native typed selectors; exact pins, windows and response metadata"},
		{"GET /api/fragment", StaticPrepared, "Native core HTML: legacy ordinary narrative plus owned nonordinary wrapper; fixed HTTP no-store envelope"},
		{"GET /api/locate", StaticPrepared, "anchor; native JSON location with owner--detail fallback"},
		{"GET /api/runtime", StaticOptional, "Optional live diagnostic; disclosed unavailable"},
		{"GET /f/{id}/{path...}", StaticPrepared, "Native asset inventory; exact source, provenance and saga_scheme"},
		{"GET /p/{prototype}/{revision}/{path...}", StaticPrepared, "Native asset inventory; exact source, provenance and saga_scheme"},
		{"GET /_diagram/fonts/go-regular.ttf", StaticPrepared, "Native asset inventory; exact source, provenance and saga_scheme"},
		{"GET /_diagram/fonts/go-mono.ttf", StaticPrepared, "Native asset inventory; exact source, provenance and saga_scheme"},
	}
	for i := range routes {
		if names := staticQueryNames(strings.TrimPrefix(routes[i].Pattern, "GET ")); len(names) > 0 {
			routes[i].Contract += "; semantic query: " + strings.Join(names, ", ")
		}
		if strings.HasPrefix(routes[i].Pattern, "GET /api/") || strings.HasPrefix(routes[i].Pattern, "GET /reviews/{id}/") {
			routes[i].Contract += "; preserve native status, media type, Cache-Control and finite X-Change-Saga pagination headers"
		}
	}
	return routes
}
func StaticUnavailableRoutes() []StaticRouteAudit {
	var out []StaticRouteAudit
	for _, r := range StaticNativeRouteAudit() {
		if r.Disposition == StaticOptional {
			out = append(out, r)
		}
	}
	return out
}

func staticPreparedGET(logical string) bool {
	for _, route := range StaticNativeRouteAudit() {
		if route.Disposition != StaticPrepared && !(route.Disposition == StaticAdapted && route.Pattern == "GET /decks") {
			continue
		}
		pattern := strings.TrimPrefix(route.Pattern, "GET ")
		expected, actual := strings.Split(pattern, "/"), strings.Split(logical, "/")
		matches := true
		for i, part := range expected {
			if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "...}") {
				return i < len(actual)
			}
			if i >= len(actual) {
				matches = false
				break
			}
			if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
				if actual[i] == "" {
					matches = false
					break
				}
			} else if part != actual[i] {
				matches = false
				break
			}
		}
		if matches && len(expected) == len(actual) {
			return true
		}
	}
	return false
}
