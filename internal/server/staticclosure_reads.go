package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"path"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

func staticClosureFile(base, raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.IsAbs() || u.Host != "" || u.RawQuery != "" || u.Fragment != "" || !strings.HasPrefix(u.EscapedPath(), base) {
		return "", false
	}
	escaped := strings.TrimPrefix(u.EscapedPath(), base)
	// addURL decodes each URL path once before inserting the physical file.
	if escaped == "" || strings.Contains(escaped, "\\") || path.Clean(escaped) != escaped || strings.HasPrefix(escaped, "../") {
		return "", false
	}
	for _, part := range strings.Split(escaped, "/") {
		value, err := url.PathUnescape(part)
		if err != nil || value == "." || value == ".." || strings.ContainsAny(value, "/\\") {
			return "", false
		}
	}
	baseURL, err := url.Parse(base)
	if err != nil {
		return "", false
	}
	return strings.TrimPrefix(u.Path, baseURL.Path), true
}
func (v *staticClosureVerifier) collectExternalJSON(data []byte) {
	var value any
	if json.Unmarshal(data, &value) != nil {
		return
	}
	var walk func(any)
	walk = func(x any) {
		switch x := x.(type) {
		case string:
			u, err := url.Parse(x)
			if err == nil && (u.Scheme == "https" || u.Scheme == "http") {
				v.external[x] = true
			}
		case []any:
			for _, child := range x {
				walk(child)
			}
		case map[string]any:
			for _, child := range x {
				walk(child)
			}
		}
	}
	walk(value)
}
func closureAttrs(n *html.Node) map[string]string {
	m := map[string]string{}
	for _, a := range n.Attr {
		m[a.Key] = a.Val
	}
	return m
}
func closureText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.TrimSpace(b.String())
}
func (v *staticClosureVerifier) parseHTML(source, logical string, body []byte, native bool) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		v.issue("html", source, logical, err.Error())
		return
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if native && n.Data == "style" {
				if entry, ok := v.entries[source]; ok && entry.Request.Representation != RepresentationAsset {
					v.consumeInlineStyle(source, n)
				}
			}
			attrs := closureAttrs(n)
			for _, a := range n.Attr {
				isURL := a.Key == "href" || a.Key == "src" || a.Key == "poster" || a.Key == "hx-get" || strings.HasPrefix(a.Key, "data-") && (strings.HasSuffix(a.Key, "-href") || strings.HasSuffix(a.Key, "-url") || a.Key == "data-frame-src" || a.Key == "data-deprecation-detail")
				if isURL {
					v.reference(source, logical, a.Val, a.Key, n.Data, native)
				}
				if a.Key == "srcset" {
					for _, part := range strings.Split(a.Val, ",") {
						fields := strings.Fields(part)
						if len(fields) > 0 {
							v.reference(source, logical, fields[0], a.Key, n.Data, native)
						}
					}
				}
			}
			if native {
				// Native diagramInteractions materializes an element action strip
				// before its documentation/code controls exist in the DOM.
				if element := attrs["data-whiteboard-element"]; element != "" {
					q := url.Values{"board": {attrs["data-whiteboard-board"]}, "content_digest": {attrs["data-whiteboard-content-digest"]}, "element": {element}}
					for parent := n.Parent; parent != nil; parent = parent.Parent {
						if parent.Type == html.ElementNode {
							owner := closureAttrs(parent)
							if _, board := owner["data-whiteboard-view"]; board {
								if owner["data-whiteboard-historical"] == "true" {
									q.Set("saved", "1")
								}
								break
							}
						}
					}
					v.reference(source, logical, "/api/whiteboard-element?"+q.Encode(), "data-whiteboard-element", n.Data, true)
				}
				// File-tree links change browser state on the current page, then native
				// reviewSurfaceURL fetches this exact code surface with the chosen file.
				if _, tree := attrs["data-tree-file"]; tree && attrs["data-tree-path"] != "" && (logical == "/api/code" || strings.HasPrefix(logical, "/reviews/") && strings.HasSuffix(logical, "/code")) {
					v.reference(source, logical, logical+"?"+url.Values{"file": {attrs["data-tree-path"]}}.Encode(), "data-tree-file", n.Data, true)
				}
				// appjs builds these reads from data attributes rather than a literal URL.
				target, revision := attrs["data-documentation-target"], attrs["data-documentation-revision"]
				relationship := attrs["data-source-relationship"]
				if relationship == "" {
					relationship = attrs["data-erd-relationship"]
				}
				if attrs["data-erd-target"] != "" {
					target = attrs["data-erd-target"]
					revision = attrs["data-erd-pin"]
				}
				if target != "" && revision != "" {
					q := url.Values{"target": {target}, "content_digest": {revision}}
					if item := attrs["data-documentation-item"]; item != "" {
						q.Set("item", item)
					}
					if relationship != "" {
						q.Set("relationship", relationship)
					}
					v.reference(source, logical, "/api/documentation?"+q.Encode(), "data-documentation-target", n.Data, true)
					_, focusable := attrs["tabindex"]
					_, sourceElement := attrs["data-source-element"]
					_, diagramKind := attrs["data-diagram-kind"]
					_, frame := attrs["data-frame-path"]
					if attrs["data-whiteboard-element"] == "" && focusable && (attrs["data-binding"] == "true" || sourceElement || attrs["data-diagram-entity"] == "true" || diagramKind && !frame) {
						annotation := url.Values{"target": {target}, "content_digest": {revision}}
						if relationship != "" {
							annotation.Set("relationship", relationship)
						}
						v.reference(source, logical, "/api/diagram-annotation?"+annotation.Encode(), "data-documentation-target annotation", n.Data, true)
					}
				}
				// The related-owner drawer consumes the exact file selection, even when
				// initially hidden. Its rows are captured by the comparison owner.
				if attrs["data-file-diff-href"] != "" && attrs["data-file-path"] != "" {
					v.reference(source, logical, "/api/file-owners?"+url.Values{"file": {attrs["data-file-path"]}}.Encode(), "data-file-path", n.Data, true)
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
}
func (v *staticClosureVerifier) reference(source, logical, raw, attr, tag string, native bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "#") {
		return
	}
	u, err := url.Parse(raw)
	if err != nil {
		v.issue("url", source, raw, "invalid emitted URL")
		return
	}
	if u.Host != "" || u.IsAbs() {
		switch u.Scheme {
		case "http", "https", "mailto", "tel":
			v.external[raw] = true
			return
		case "data", "blob":
			if attr == "src" || attr == "poster" || attr == "srcset" {
				return
			}
		}
		if u.Scheme == "" && u.Host != "" {
			v.external[raw] = true
			return
		}
		v.issue("runtime-coordinate", source, raw, "nonportable runtime URL scheme")
		return
	}
	base, _ := url.Parse("https://bundle.invalid" + logical)
	resolved := base.ResolveReference(u)
	resolved.Scheme = ""
	resolved.Host = ""
	resolved.Fragment = ""
	if strings.HasPrefix(resolved.Path, v.p.BasePath+"_saga/") {
		resolved.RawQuery = ""
		v.requireFile(source, resolved.String())
		v.report.ParsedReads++
		return
	}
	if !native {
		// Entry stubs contain only packaging links/scripts. Their handoff query is
		// runtime state on the launcher, not a separate physical file coordinate.
		resolved.RawQuery = ""
		raw = resolved.String()
		if _, ok := v.fileURL(raw); ok {
			v.report.ParsedReads++
			return
		}
		// A directory entry references index.html on an ordinary static host.
		if _, ok := v.fileURL(strings.TrimSuffix(raw, "/") + "/index.html"); ok {
			v.report.ParsedReads++
			return
		}
		v.issue("local-reference", source, raw, "missing concrete packaging link/script")
		return
	}
	nativePath := resolved.EscapedPath()

	request := StaticRequest{Path: nativePath, Query: resolved.Query()}
	// Explicit URL matching still uses the native semantic key (pins, queries,
	// independent offsets, cursors), never just endpoint/path membership.
	representations := []Representation{RepresentationAsync, RepresentationCore, RepresentationInspector, RepresentationJSON, RepresentationAsset}
	if attr == "href" && (tag == "a" || tag == "area") && !strings.HasPrefix(nativePath, "/api/") {
		representations = []Representation{RepresentationFull, RepresentationAsset}
		if nativePath == "/decks" {
			representations = []Representation{RepresentationAsync}
		}
	}
	if attr == "src" || attr == "poster" || attr == "srcset" || tag == "link" {
		representations = []Representation{RepresentationAsset}
	}
	for _, representation := range representations {
		request.Representation = representation
		key, err := request.Key()
		if err != nil {
			continue
		}
		if _, ok := v.entries[key]; ok {
			v.report.ParsedReads++
			return
		}
		for _, candidate := range staticTechnicalPageFallbacks(request) {
			alternate, err := candidate.Key()
			if err == nil {
				if _, ok := v.entries[alternate]; ok {
					v.report.ParsedReads++
					return
				}
			}
		}
		for _, absence := range v.p.Native.NativeAbsences {
			a, _ := absence.Request.Key()
			if a == key {
				v.report.ParsedReads++
				return
			}
		}
	}
	for _, redirect := range v.p.Native.RecordRedirects {
		if redirect.Path == nativePath && resolved.RawQuery == "" {
			v.verifyEntry(redirect.Path)
			v.report.ParsedReads++
			return
		}
	}

	// Packaged authored resources are mapped by their exact native URL.
	for _, r := range v.p.Navigation.Resources {
		if r.ResourceURL == resolved.String() {
			v.requireFile(source, r.Path)
			v.report.ParsedReads++
			return
		}
	}
	if v.prototypeFileReference(source, resolved) {
		return
	}
	for _, capability := range v.p.Native.Unavailable {
		if strings.TrimPrefix(capability.Pattern, "GET ") == nativePath {
			v.report.ParsedReads++
			return
		}
	}
	v.issue("unowned-read", source, resolved.String(), "emitted "+attr+" read has no exact producer-owned native request, absence, redirect, package or capability disclosure")
}

// The native /p file handler selects bytes by the exact prototype revision and
// file path, not the document's query. Authored pages retain that query/hash for
// their own navigation. Only an already captured prototype package receipt can
// authorize this lookup; native API selectors and other asset families keep
// their existing exact query contracts.
func (v *staticClosureVerifier) prototypeFileReference(source string, resolved *url.URL) bool {
	target := *resolved
	target.RawQuery, target.ForceQuery = "", false
	if !strings.HasPrefix(target.EscapedPath(), "/p/") {
		return false
	}
	for _, resource := range v.p.PackageResources {
		if resource.Asset.Provenance != AssetHTMLPrototype && resource.Asset.Provenance != AssetRepositoryPrototype {
			continue
		}
		if resource.Asset.ResourceURL != target.String() || resource.NativeInput == "" {
			continue
		}
		for _, delivery := range v.p.Navigation.Resources {
			if delivery.NativeInput == resource.NativeInput && delivery.ResourceURL == resource.Asset.ResourceURL && delivery.Path == resource.Path {
				v.requireFile(source, delivery.Path)
				v.report.ParsedReads++
				return true
			}
		}
	}
	return false
}

func closureCursor(raw string) (pageCursor, bool) {
	data, err := base64.RawURLEncoding.DecodeString(raw)
	var c pageCursor
	if err != nil || json.Unmarshal(data, &c) != nil || c.Version != 1 || c.Offset < 0 || c.Checksum != pageCursorChecksum(c) {
		return c, false
	}
	return c, true
}
func (v *staticClosureVerifier) verifyContinuation(e StaticRequestEntry, body []byte) {
	headers := map[string]string{}
	for _, h := range e.Response.Headers {
		headers[string(h.Name)] = h.Value
	}
	next := headers["X-Change-Saga-Next-Cursor"]
	hasMore := headers["X-Change-Saga-Has-More"]
	totalRaw, returnedRaw := headers["X-Change-Saga-Total"], headers["X-Change-Saga-Returned"]
	if strings.HasPrefix(e.Response.MediaType, "text/html") {
		doc, _ := html.Parse(bytes.NewReader(body))
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode {
				a := closureAttrs(n)
				if _, paged := a["data-next-cursor"]; paged {
					if a["data-next-cursor"] != next || a["data-has-more"] != hasMore || a["data-returned"] != returnedRaw {
						v.issue("continuation-binding", e.Key, next, "body/header native window metadata differs")
					}
				}
			}
			for child := n.FirstChild; child != nil; child = child.NextSibling {
				walk(child)
			}
		}
		walk(doc)
	}
	if next == "" && hasMore == "" && totalRaw == "" && returnedRaw == "" {
		return
	}
	total, totalErr := strconv.Atoi(totalRaw)
	returned, returnedErr := strconv.Atoi(returnedRaw)
	start := 0
	var current pageCursor
	valid := true
	if raw := e.Request.Query.Get("cursor"); raw != "" {
		current, valid = closureCursor(raw)
		start = current.Offset
	}
	if totalErr != nil || returnedErr != nil || total < 0 || returned < 0 || !valid || start > total || start+returned > total || (hasMore != "true" && hasMore != "false") {
		v.issue("continuation-window", e.Key, next, "native total/returned/current cursor metadata is invalid")
		return
	}
	if next == "" {
		if hasMore != "false" || start+returned != total {
			v.issue("continuation-terminal", e.Key, "", "terminal native window does not reconstruct total rows")
		}
		return
	}
	cursor, valid := closureCursor(next)
	if !valid || hasMore != "true" || returned <= 0 || cursor.Offset != start+returned || cursor.Offset >= total || current.Key != "" && current.Key != cursor.Key {
		v.issue("continuation-window", e.Key, next, "native cursor/count ordering is inconsistent")
	}
	q := url.Values{}
	for key, values := range e.Request.Query {
		q[key] = append([]string{}, values...)
	}
	q.Set("cursor", next)
	request := e.Request
	request.Query = q
	key, err := request.Key()
	following, ok := v.entries[key]
	if err != nil || !ok || key == e.Key {
		v.issue("missing-continuation", e.Key, key, "native next cursor lacks exact completed read")
		return
	}
	followingHeaders := map[string]string{}
	for _, h := range following.Response.Headers {
		followingHeaders[string(h.Name)] = h.Value
	}
	if followingHeaders["X-Change-Saga-Total"] != totalRaw || followingHeaders["X-Change-Saga-Returned"] == "" || followingHeaders["X-Change-Saga-Has-More"] == "" {
		v.issue("continuation-count", e.Key, key, "continuation changed native total or omitted window metadata")
	}
}

func (v *staticClosureVerifier) verifyEntry(logical string) {
	name, err := staticEntryFile(logical)
	if err != nil {
		v.issue("native-entry", "manifest.json", logical, err.Error())
		return
	}
	body, ok := v.files[name]
	if !ok {
		v.issue("native-entry", logical, name, "native navigation lacks concrete headerless entry")
		return
	}
	doc, _ := html.Parse(bytes.NewReader(body))
	found := false
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "body" {
			a := closureAttrs(n)
			if a["data-saga-static-entry"] == logical && a["data-saga-static-prefix"] == strings.TrimSuffix(v.p.BasePath, "/") {
				found = true
				v.reference(name, v.p.BasePath+name, a["data-saga-static-object"], "data-saga-static-object", "body", false)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if !found {
		v.issue("native-entry", logical, name, "entry handoff differs from native path/prefix")
	}
}
