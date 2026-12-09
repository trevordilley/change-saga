package server

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// NativeStaticRequest translates the closed accepted DTO schemas to the query
// names actually read by newMux handlers. Peer native adapters supply the same
// conversion explicitly; unsupported types never acquire a guessed URL.
func NativeStaticRequest(request SurfaceRequest) (StaticRequest, error) {
	if _, err := request.canonical(); err != nil {
		return StaticRequest{}, err
	}
	out := StaticRequest{Path: request.LogicalPath, Representation: request.Representation, Query: url.Values{}}
	set := func(k, v string) {
		if v != "" {
			out.Query.Set(k, v)
		}
	}
	number := func(k string, v int) {
		if v != 0 {
			set(k, strconv.Itoa(v))
		}
	}
	inspector := func(a TechnicalInspectorArgs) {
		for k, v := range map[string]string{"target": a.Target, "content_digest": a.ContentDigest, "board": a.Board, "element": a.Element, "relationship": a.Relationship, "interaction": a.Interaction, "item": a.Item, "panel": a.Panel} {
			set(k, v)
		}
		if a.Saved {
			set("saved", "1")
		}
	}
	switch a := request.CanonicalArgs.(type) {
	case FragmentWrapperArgs:
		if request.Kind != SurfaceFragmentWrapper || request.LogicalPath != "/api/fragment" || request.Representation != RepresentationCore {
			return out, fmt.Errorf("invalid native wrapper request")
		}
		set("target", a.Target)
	case DeprecationReadArgs:
		if request.Kind != SurfaceDeprecationRead || request.LogicalPath != "/api/deprecations" || request.Representation != RepresentationAsync {
			return out, fmt.Errorf("invalid native deprecation request")
		}
		var err error
		out.Query, err = canonicalStaticDeprecationQuery(a.query())
		if err != nil {
			return out, err
		}
	case PageShellArgs:
		inner, err := NativeStaticRequest(a.Page)
		if err != nil {
			return out, err
		}
		out.Query = inner.Query
	case PlanPageArgs:
		if a.ShowDelivered {
			set("archived", "show")
		}
	case DirectoryPageArgs:
		set("group", a.Group)
	case ProductPageArgs:
		set("content_digest", a.ContentDigest)
	case TechnicalPageArgs:
		set("content_digest", a.ContentDigest)
		set("focus", a.Focus)
	case ReviewPageArgs:
		if a.DetailsAll {
			set("details", "all")
		}
		if a.ShowArchived {
			set("archived", "show")
		}
		set("target", a.Target)
		number("offset", a.Offset)
	case NarrativeArgs:
		set("target", a.Target)
	case ProductSectionArgs:
		set("target", a.Target)
	case HistoryArgs:
		set("target", a.Target)
	case ComparisonArgs:
		for k, v := range map[string]string{"file": a.File, "ref": a.Ref, "target": a.Target, "view": a.View, "cursor": a.Cursor} {
			set(k, v)
		}
		number("limit", a.Limit)
	case CoverageArgs:
		for k, v := range map[string]string{"mode": a.Mode, "scope": a.Scope, "file": a.File, "target": a.Target, "cursor": a.Cursor} {
			set(k, v)
		}
		number("limit", a.Limit)
	case TechnicalInspectorArgs:
		inspector(a)
	case PinnedCodeArgs:
		inspector(TechnicalInspectorArgs{Target: a.Target, ContentDigest: a.ContentDigest, Board: a.Board, Element: a.Element, Relationship: a.Relationship, Interaction: a.Interaction, Item: a.Item, Panel: a.Panel, Saved: a.Saved})
		set("plan", a.Plan)
		set("task", a.Task)
		if request.LogicalPath == "/api/task-code" {
			set("reference", strconv.Itoa(a.Reference))
		}
	case FeedbackArgs:
		for k, v := range map[string]string{"target": a.Target, "path": a.Path, "base": a.Base, "head": a.Head} {
			set(k, v)
		}
		// Side/line/thread narrow saved native data, but are not native endpoint
		// selectors. They must remain internal units rather than alias public GETs.
		if a.Side != "" || a.Thread != "" || a.Line != 0 || a.End != 0 {
			return out, fmt.Errorf("saved-thread refinement is an internal unit")
		}
	case AssetArgs:
		set(slideSchemeParam, a.Scheme)
	case staticNativeArgs:
		set("anchor", a.Anchor)
	default:
		return out, fmt.Errorf("native query adapter unavailable for %T", a)
	}
	if request.LogicalPath == "/api/layers" || request.Kind == SurfaceFeedback && !strings.HasSuffix(request.LogicalPath, "/line-threads") {
		out.Representation = RepresentationJSON
	}
	_, err := out.Key()
	return out, err
}

// Only documented native defaults are normalized; an unknown query name or
// nonempty value remains in the key and therefore fails finite lookup.
func staticSemanticQuery(path string, query url.Values) url.Values {
	out := url.Values{}
	if path == "/api/deprecations" {
		for key, values := range query {
			out[key] = append([]string{}, values...)
		}
		return out
	}
	known := map[string]bool{}
	for _, name := range staticQueryNames(path) {
		known[name] = true
	}
	for k, v := range query {
		if len(v) == 1 && known[k] && v[0] == "" {
			continue
		}
		if len(v) == 1 && (k == "group" && (path == "/features" || path == "/roadmap") && v[0] == "all" || k == "mode" && path == "/api/coverage" && v[0] == "code" || k == "offset" && strings.HasSuffix(path, "/item-diffs") && v[0] == "0") {
			continue
		}
		out[k] = append([]string{}, v...)
	}
	return out
}
func staticQueryNames(path string) []string {
	switch path {
	case "/api/documentation":
		return []string{"target", "content_digest", "relationship", "interaction", "item"}
	case "/api/diagram-annotation":
		return []string{"target", "content_digest", "relationship", "panel"}
	case "/api/whiteboard-element":
		return []string{"board", "content_digest", "element", "panel", "saved"}
	case "/api/technical-usages", "/api/reference-code", "/api/target-code", "/api/history", "/api/section", "/api/fragment":
		return []string{"target"}
	case "/api/code", "/api/file-diff":
		return []string{"file", "ref", "target", "view", "cursor", "limit"}
	case "/api/coverage":
		return []string{"mode", "scope", "cursor", "limit"}
	case "/api/coverage-file":
		return []string{"file", "cursor", "limit"}
	case "/api/coverage-target":
		return []string{"target", "cursor", "limit"}
	case "/api/file-owners":
		return []string{"file"}
	case "/api/task-code":
		return []string{"plan", "task", "reference"}
	case "/api/deprecations":
		return []string{"compact", "ref", "file", "target", "children", "content_digest", "deprecation"}
	case "/api/locate":
		return []string{"anchor"}
	case "/api/totals", "/api/layers", "/api/change", "/decks":
		return nil
	case "/features", "/roadmap":
		return []string{"group", "q", "archived"}
	case "/plans":
		return []string{"q", "archived"}
	case "/reviews":
		return []string{"q", "archived", "details"}
	case "/deprecations":
		return []string{"q", "state", "scope", "page", "offset"}
	}
	if strings.HasPrefix(path, "/reviews/") {
		switch {
		case strings.HasSuffix(path, "/item-diffs"):
			return []string{"target", "offset"}
		case strings.HasSuffix(path, "/code") || strings.HasSuffix(path, "/file-diff"):
			return []string{"file", "ref", "cursor", "limit"}
		case strings.HasSuffix(path, "/feedback"):
			return []string{"target"}
		case strings.HasSuffix(path, "/line-threads"):
			return []string{"target", "path", "base", "head"}
		case strings.Contains(path, "/visual/"):
			return []string{slideSchemeParam}
		}
	}
	if strings.HasPrefix(path, "/technical/") || strings.HasPrefix(path, "/prototypes/") {
		return []string{"content_digest", "revision", "focus", "q"}
	}
	if strings.HasPrefix(path, "/plans/") && strings.Contains(path, "/visual/") {
		return []string{slideSchemeParam}
	}
	if strings.HasPrefix(path, "/f/") || strings.HasPrefix(path, "/p/") {
		return []string{slideSchemeParam}
	}
	if path == "/requirements" || path == "/terms" || path == "/personas" || path == "/flags" || path == "/feature-themes" {
		return []string{"q", "archived"}
	}
	return nil
}

// Most native selectors use Query.Get. Only deprecation summary links retain
// all query values in their generated detail URL; their order stays semantic.
func staticFirstQueryValues(request StaticRequest) url.Values {
	out := url.Values{}
	known := map[string]bool{}
	for _, name := range staticQueryNames(request.Path) {
		known[name] = true
	}
	page := request.Representation == RepresentationFull || request.Representation == RepresentationHX || request.Representation == RepresentationHXKeptShell || request.Representation == RepresentationHXReplacementShell || request.Representation == RepresentationCore
	if page && !strings.HasPrefix(request.Path, "/api/") {
		for _, name := range []string{"view", "mode", "file", "ref"} {
			known[name] = true
		}
	}
	if request.Representation == RepresentationAsset && (strings.HasPrefix(request.Path, "/f/") || strings.Contains(request.Path, "/visual/")) {
		known["saga_aspect"] = true
	}
	for name, values := range request.Query {
		if request.Path != "/api/deprecations" && known[name] && len(values) > 0 {
			out[name] = []string{values[0]}
		} else {
			out[name] = append([]string{}, values...)
		}
	}
	return out
}
func validateStaticQueryNames(request StaticRequest) error {
	known := map[string]bool{}
	for _, name := range staticQueryNames(request.Path) {
		known[name] = true
	}
	for name := range request.Query {
		if !known[name] {
			return fmt.Errorf("native URL adapter supplied unknown semantic query %q for %s", name, request.Path)
		}
	}
	return nil
}

// staticTechnicalPageFallbacks is lookup equivalence, never selector ownership.
// Exact bindings/keys win first. Native whiteboard focus is consumed only by
// browser navigation; native technical record digest spellings have identical
// completed full/HX/core envelopes. No inspector/code or arbitrary pin fallback.
func staticTechnicalPageFallbacks(request StaticRequest) []StaticRequest {
	switch request.Representation {
	case RepresentationFull, RepresentationHXKeptShell, RepresentationHXReplacementShell, RepresentationCore:
	default:
		return nil
	}
	parts := strings.Split(request.Path, "/")
	if len(parts) != 4 || parts[1] != "technical" || parts[3] == "" {
		return nil
	}
	whiteboard := parts[2] == "whiteboards"
	// These record kinds share the native ContentPin loader and page projection.
	record := parts[2] == "system" || parts[2] == "component"
	if !whiteboard && !record {
		return nil
	}
	clone := func() StaticRequest {
		out := request
		out.Query = url.Values{}
		for key, values := range request.Query {
			out.Query[key] = append([]string{}, values...)
		}
		return out
	}
	var out []StaticRequest
	if whiteboard && request.Query.Get("focus") != "" {
		candidate := clone()
		candidate.Query.Del("focus")
		out = append(out, candidate)
	}
	if record {
		raw := request.Query.Get("content_digest")
		prefix := ""
		switch {
		case strings.HasPrefix(raw, "sha256:"):
			prefix = "sha256-"
			raw = strings.TrimPrefix(raw, "sha256:")
		case strings.HasPrefix(raw, "sha256-"):
			prefix = "sha256:"
			raw = strings.TrimPrefix(raw, "sha256-")
		}
		valid := len(raw) == 64 && prefix != ""
		for _, c := range raw {
			valid = valid && (c >= '0' && c <= '9' || c >= 'a' && c <= 'f')
		}
		if valid {
			candidate := clone()
			candidate.Query.Set("content_digest", prefix+raw)
			out = append(out, candidate)
		}
	}
	return out
}
