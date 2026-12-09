package server

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"golang.org/x/net/html"
)

// StaticClosureNativeLimit is a narrowly typed receipt for the existing native
// target-only technical-usages contract. This does not waive missing supported
// reads, introduce a continuation, or claim all underlying uses were emitted.
type StaticClosureNativeLimit struct {
	Selector     string                     `json:"selector"`
	Output       fragmentcache.OutputDigest `json:"output"`
	Target       string                     `json:"target"`
	Depth        int                        `json:"depth"`
	QueryLimit   int                        `json:"query_limit"`
	DisplayLimit int                        `json:"display_limit"`
	Total        int                        `json:"total"`
	Captured     int                        `json:"captured"`
	Displayed    int                        `json:"displayed"`
	Truncated    bool                       `json:"truncated"`
	CycleCut     bool                       `json:"cycle_cut"`
	DepthCut     bool                       `json:"depth_cut"`
}

func staticClosureNativeLimits(c *CapturedStaticRoutes, ready map[string]PrepareResult) []StaticClosureNativeLimit {
	limits := []StaticClosureNativeLimit{}
	for _, selector := range c.Registry.registered {
		spec := c.Registry.specs[selector].spec
		input, ok := spec.OwnedInputs.(technicalInspectorInputs)
		if !ok || spec.LogicalPath != "/api/technical-usages" {
			continue
		}
		args, ok := spec.CanonicalArgs.(TechnicalInspectorArgs)
		if !ok {
			continue
		}
		limits = append(limits, StaticClosureNativeLimit{Selector: selector, Output: ready[selector].OutputDigest, Target: args.Target, Depth: 1, QueryLimit: 500, DisplayLimit: maxTechnicalUsages, Total: input.Uses.Total, Captured: len(input.Uses.Uses), Displayed: min(len(input.Uses.Uses), maxTechnicalUsages), Truncated: input.Uses.Truncated, CycleCut: input.Uses.CycleCut, DepthCut: input.Uses.DepthCut})
	}
	sort.Slice(limits, func(i, j int) bool { return limits[i].Selector < limits[j].Selector })
	return limits
}
func (v *staticClosureVerifier) verifyNativeLimits() {
	limits := map[string]StaticClosureNativeLimit{}
	for _, limit := range v.p.NativeLimits {
		if _, ok := limits[limit.Selector]; ok {
			v.issue("native-limit", "manifest.json", limit.Selector, "duplicate known native limit")
		}
		limits[limit.Selector] = limit
	}
	for _, e := range v.entries {
		if e.Request.Path != "/api/technical-usages" {
			continue
		}
		limit, ok := limits[e.Selector]
		delete(limits, e.Selector)
		request, err := parseStaticSelector(e.Selector)
		args, typed := request.CanonicalArgs.(TechnicalInspectorArgs)
		if !ok || err != nil || !typed || args != (TechnicalInspectorArgs{Target: limit.Target}) || request.Kind != SurfaceTechnicalInspector || limit.Target != e.Request.Query.Get("target") || limit.Output != e.Descriptor.Output || limit.Depth != 1 || limit.QueryLimit != 500 || limit.DisplayLimit != maxTechnicalUsages || limit.Total < 0 || limit.Captured < 0 || limit.Captured > 500 || limit.Captured > limit.Total || limit.Displayed != min(limit.Captured, maxTechnicalUsages) {
			v.issue("native-limit", e.Key, e.Selector, "missing/invalid exact native target-only depth1/index500/display200 receipt")
			continue
		}
		body, _ := v.fileURL(e.ObjectURL)
		doc, _ := html.Parse(bytes.NewReader(body))
		rows := 0
		var diagnostics []string
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode {
				a := closureAttrs(n)
				if n.Data == "li" && a["data-technical-usage"] != "" {
					rows++
				}
				if n.Data == "p" {
					diagnostics = append(diagnostics, closureText(n))
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
		if rows != limit.Displayed {
			v.issue("native-limit", e.Key, e.ObjectURL, "native emitted usage count differs from typed limit receipt")
		}
		text := strings.Join(diagnostics, "\n")
		reportedOmitted := 0
		for _, text := range diagnostics {
			if strings.HasSuffix(text, " more uses are not listed here.") {
				count, err := strconv.Atoi(strings.TrimSuffix(text, " more uses are not listed here."))
				if err != nil {
					reportedOmitted = -1
				} else {
					reportedOmitted = count
				}
			}
		}
		if reportedOmitted != limit.Total-limit.Displayed {
			v.issue("native-limit", e.Key, e.ObjectURL, "native omitted-row diagnostic count differs from typed limit receipt")
		}
		lowerBound := strings.Contains(text, "these are lower bounds") || strings.Contains(text, "this is unknown, not unused.")
		if lowerBound != (limit.Truncated || limit.CycleCut) {
			v.issue("native-limit", e.Key, e.ObjectURL, "native lower-bound disclosure differs from typed cutoff flags")
		}
		if strings.Contains(text, "Owners further up are not listed here; open an owner to follow it.") != limit.DepthCut {
			v.issue("native-limit", e.Key, e.ObjectURL, "native depth disclosure differs from typed cutoff flag")
		}

		if omitted := limit.Total - limit.Displayed; omitted > 0 && !strings.Contains(text, fmt.Sprintf("%d more uses are not listed here.", omitted)) {
			v.issue("native-limit", e.Key, e.ObjectURL, "native omitted-row diagnostic was lost")
		}
		if limit.Truncated || limit.CycleCut {
			if !strings.Contains(text, "these are lower bounds") && !strings.Contains(text, "this is unknown, not unused.") {
				v.issue("native-limit", e.Key, e.ObjectURL, "native incomplete-index diagnostic was lost")
			}
		}
		if limit.DepthCut && !strings.Contains(text, "Owners further up are not listed here; open an owner to follow it.") {
			v.issue("native-limit", e.Key, e.ObjectURL, "native depth diagnostic was lost")
		}
	}
	for selector := range limits {
		v.issue("native-limit", "manifest.json", selector, "limit receipt does not name an emitted native usage read")
	}
	v.report.NativeLimits = append([]StaticClosureNativeLimit{}, v.p.NativeLimits...)
}
