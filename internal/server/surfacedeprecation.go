package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"net/url"
	"strings"

	"github.com/twentyideas/changesaga/internal/deprecationview"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
)

const SurfaceDeprecationRead SurfaceKind = "deprecation-read"

// DeprecationReadQuery is the fixed admitted native query receipt. Repeated
// values retain their order; Get consumes the first, while compact detail links
// echo every admitted value except compact and the replaced deprecation ID.
type DeprecationReadQuery struct {
	Target, Reference, File, ContentDigest, Deprecation, Children, Compact []string
}
type DeprecationReadArgs struct {
	Target, Reference, File, ContentDigest, Deprecation string
	Children, Compact                                   bool
	Query                                               *DeprecationReadQuery
	unsupportedQuery                                    bool
}

// DeprecationReadArgsFromQuery preserves the admitted native Get/link semantics.
// Unknown keys mark the selection unsupported, including full-panel requests;
// they are never carried into a forward-compatible semantic input bag.
func DeprecationReadArgsFromQuery(q url.Values) DeprecationReadArgs {
	a := DeprecationReadArgs{Target: q.Get("target"), Reference: q.Get("ref"), File: q.Get("file"), ContentDigest: q.Get("content_digest"), Deprecation: q.Get("deprecation"), Children: q.Get("children") == "1", Compact: q.Get("compact") == "1"}
	a.Query = cloneDeprecationReadQuery(&DeprecationReadQuery{q["target"], q["ref"], q["file"], q["content_digest"], q["deprecation"], q["children"], q["compact"]})
	for key := range q {
		switch key {
		case "target", "ref", "file", "content_digest", "deprecation", "children", "compact":
		default:
			a.unsupportedQuery = true
		}
	}
	return a
}

// DeprecationReadRequestFromQuery is the strict static route-mapping boundary.
// The ordinary native endpoint retains its existing unknown-key behavior.
func DeprecationReadRequestFromQuery(q url.Values) (SurfaceRequest, error) {
	request := DeprecationReadRequest(DeprecationReadArgsFromQuery(q))
	_, err := request.canonical()
	if err != nil {
		return SurfaceRequest{}, err
	}
	return request, nil
}
func cloneDeprecationReadQuery(q *DeprecationReadQuery) *DeprecationReadQuery {
	if q == nil {
		return nil
	}
	clone := func(v []string) []string {
		if v == nil {
			return nil
		}
		return append([]string{}, v...)
	}
	return &DeprecationReadQuery{clone(q.Target), clone(q.Reference), clone(q.File), clone(q.ContentDigest), clone(q.Deprecation), clone(q.Children), clone(q.Compact)}
}
func (a DeprecationReadArgs) query() url.Values {
	q := url.Values{}
	if r := a.Query; r != nil {
		for _, entry := range []struct {
			name   string
			values []string
		}{{"target", r.Target}, {"ref", r.Reference}, {"file", r.File}, {"content_digest", r.ContentDigest}, {"deprecation", r.Deprecation}, {"children", r.Children}, {"compact", r.Compact}} {
			if entry.values != nil {
				q[entry.name] = append([]string{}, entry.values...)
			}
		}
		return q
	}
	for _, entry := range []struct{ name, value string }{{"target", a.Target}, {"ref", a.Reference}, {"file", a.File}, {"content_digest", a.ContentDigest}, {"deprecation", a.Deprecation}} {
		if entry.value != "" {
			q.Set(entry.name, entry.value)
		}
	}
	if a.Children {
		q.Set("children", "1")
	}
	if a.Compact {
		q.Set("compact", "1")
	}
	return q
}
func (a DeprecationReadArgs) canonicalSurfaceArgs() ([]byte, error) {
	if a.unsupportedQuery {
		return nil, fmt.Errorf("unsupported deprecation query parameter")
	}
	normalized := DeprecationReadArgsFromQuery(a.query())
	if a.Target != normalized.Target || a.Reference != normalized.Reference || a.File != normalized.File || a.ContentDigest != normalized.ContentDigest || a.Deprecation != normalized.Deprecation || a.Children != normalized.Children || a.Compact != normalized.Compact {
		return nil, fmt.Errorf("inconsistent native deprecation query receipt")
	}
	if !normalized.Compact {
		normalized.Query = nil
		if normalized.Reference != "" {
			normalized.File = ""
		}
	} else {
		// Both are removed/replaced before the native compact template emits links.
		normalized.Query.Compact = nil
		normalized.Query.Deprecation = nil
		if normalized.Reference == "" && normalized.File == "" && normalized.Target != "" {
			normalized.Deprecation = ""
		}
	}
	return json.Marshal(normalized)
}
func DeprecationReadRequest(a DeprecationReadArgs) SurfaceRequest {
	a.Query = cloneDeprecationReadQuery(a.Query)
	return SurfaceRequest{Kind: SurfaceDeprecationRead, Representation: RepresentationAsync, LogicalPath: "/api/deprecations", CanonicalArgs: a}
}

// Raw summary definitions preserve authored heads rather than directory rows.
// requirements.Deprecation's authored serializer deliberately omits heads.
type deprecationReadDefinition struct {
	Identity         requirements.RecordIdentity
	Revisions        []deprecationview.DeprecationRevisionInput
	RevisionHeads    []string
	CurrentRevision  *deprecationview.DeprecationRevisionInput
	CurrentLifecycle *deprecationview.DeprecationEventInput
}

func (i deprecationReadDefinition) native() requirements.Deprecation {
	out := requirements.Deprecation{Identity: i.Identity, RevisionHeads: i.RevisionHeads, CurrentRevision: (*requirements.DeprecationRevision)(i.CurrentRevision), CurrentLifecycle: (*requirements.DeprecationEvent)(i.CurrentLifecycle)}
	for _, r := range i.Revisions {
		out.Revisions = append(out.Revisions, requirements.DeprecationRevision(r))
	}
	return out
}

type deprecationReadInputs struct {
	SagaID                string
	Definitions           []deprecationReadDefinition
	Facts                 deprecationview.Inputs
	Code, EmptyPlan, Full bool
	Visuals               []requirements.InventoryVisualInputs
	Compositions          []requirements.DeprecationCompositionInputs
	TargetReadFailures    []requirements.DeprecationTargetReadFailure
}

func (i deprecationReadInputs) document() requirements.Document {
	d := requirements.Document{SagaID: i.SagaID}
	for _, row := range i.Definitions {
		d.Deprecations = append(d.Deprecations, row.native())
	}
	return d
}

type capturedDeprecationRead struct {
	Request SurfaceRequest
	Raw     []byte
}

// DeprecationReadDataset is finite and source-free. It is captured with the
// selected context, then uses the caller's normal SurfacePreparer and store.
type DeprecationReadDataset struct {
	reads []capturedDeprecationRead
}

var nativeDeprecationReadTemplates = template.Must(template.New("deprecations").Funcs(templateFuncs()).Parse(deprecationTemplates + deprecationDiscoveryTemplates))

func deprecationReadRenderer() fragmentcache.Renderer {
	return fragmentcache.Renderer{ID: "native-deprecation-read/" + rendererIdentity, FormatVersion: 1}
}
func (d *DeprecationReadDataset) DescribeSurface(ctx context.Context, _ CapturedViewContext, r SurfaceRequest) (SurfaceSpec, error) {
	if e := ctx.Err(); e != nil {
		return SurfaceSpec{}, e
	}
	if r.Kind != SurfaceDeprecationRead || r.LogicalPath != "/api/deprecations" || r.Representation != RepresentationAsync {
		return SurfaceSpec{}, fmt.Errorf("unsupported deprecation read")
	}
	if _, ok := r.CanonicalArgs.(DeprecationReadArgs); !ok {
		return SurfaceSpec{}, fmt.Errorf("deprecation read requires typed arguments")
	}
	key, e := r.canonical()
	if e != nil {
		return SurfaceSpec{}, e
	}
	for _, row := range d.reads {
		k, e := row.Request.canonical()
		if e != nil {
			return SurfaceSpec{}, e
		}
		if bytes.Equal(k, key) {
			var i deprecationReadInputs
			if e = json.Unmarshal(row.Raw, &i); e != nil {
				return SurfaceSpec{}, e
			}
			return NewSurfaceSpec(r, i, deprecationReadRenderer(), nil)
		}
	}
	return SurfaceSpec{}, fmt.Errorf("deprecation read was not captured")
}
func (d *DeprecationReadDataset) RenderSurface(ctx context.Context, s SurfaceSpec) (SurfaceResponse, error) {
	if e := ctx.Err(); e != nil {
		return SurfaceResponse{}, e
	}
	i, ok := s.OwnedInputs.(deprecationReadInputs)
	a, typed := s.CanonicalArgs.(DeprecationReadArgs)
	if !ok || !typed || s.Kind != SurfaceDeprecationRead || i.Full == a.Compact {
		return SurfaceResponse{}, fmt.Errorf("invalid deprecation read inputs")
	}
	if e := preparePinnedInventoryVisuals(ctx, i.Visuals); e != nil {
		return SurfaceResponse{}, e
	}
	for _, input := range i.Compositions {
		if e := ctx.Err(); e != nil {
			return SurfaceResponse{}, e
		}
		composition, e := input.Resolve()
		if e != nil {
			return SurfaceResponse{}, e
		}
		if _, e = composition.Render(input.Options); e != nil {
			return SurfaceResponse{}, e
		}
	}
	t := nativeDeprecationReadTemplates
	var data any
	name := "deprecation-panel"
	if i.EmptyPlan {
		data = deprecationPanel{Code: i.Code}
	} else if a.Compact && !i.Code {
		name = "deprecation-summary"
		data = compactDeprecationRows(i.document(), nil, a.query())
	} else {
		records := deprecationview.RecordsFromInputs(i.Facts)
		if a.Compact {
			name = "deprecation-summary"
			data = codeDeprecationSummaries(i.document(), records, a.query())
		} else {
			data = projectDeprecationPanel(records, i.Code, a.ContentDigest)
		}
	}
	var b bytes.Buffer
	if e := t.ExecuteTemplate(&b, name, data); e != nil {
		return SurfaceResponse{}, e
	}
	if e := ctx.Err(); e != nil {
		return SurfaceResponse{}, e
	}
	return SurfaceResponse{Completion: SurfaceCompleted, Body: b.Bytes(), MediaType: "text/html; charset=utf-8", Status: 200, Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: fragmentcache.CacheNoStore}}}, nil
}
func (d *DeprecationReadDataset) DiscoverReadDependencies(ctx context.Context, s SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	i, ok := s.OwnedInputs.(deprecationReadInputs)
	if !ok {
		return nil, fmt.Errorf("invalid deprecation dependency inputs")
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	a, ok := s.CanonicalArgs.(DeprecationReadArgs)
	if !ok {
		return nil, fmt.Errorf("invalid deprecation dependency selector")
	}
	var reads []SurfaceRequest
	if a.Compact && !i.EmptyPlan {
		for _, definition := range i.Definitions {
			urn, _ := requirements.DeprecationURN(i.SagaID, definition.Identity.ID)
			q := a.query()
			q.Del("compact")
			q.Set("deprecation", urn)
			reads = append(reads, DeprecationReadRequest(DeprecationReadArgsFromQuery(q)))
		}
	}
	visuals, e := historyInventoryVisualRequests(i.Visuals)
	if e != nil {
		return nil, e
	}
	return append(reads, visuals...), nil
}
func (d *DeprecationReadDataset) EnumerateReadSurfaces(ctx context.Context, _ CapturedViewContext, yield func(CatalogSurface) error) error {
	for _, r := range d.reads {
		if e := ctx.Err(); e != nil {
			return e
		}
		if e := yield(CatalogSurface{Request: DeprecationReadRequest(r.Request.CanonicalArgs.(DeprecationReadArgs)), Use: ReadSurfaceUtility}); e != nil {
			return e
		}
	}
	return nil
}

// ExpectedInventoryVisualInputs supplies actual captured check bytes to the
// assembler's existing asset owner. Conflicting selectors refuse assembly.
func (d *DeprecationReadDataset) ExpectedInventoryVisualInputs() ([]requirements.InventoryVisualInputs, error) {
	var all []requirements.InventoryVisualInputs
	for _, r := range d.reads {
		var i deprecationReadInputs
		if e := json.Unmarshal(r.Raw, &i); e != nil {
			return nil, e
		}
		all = append(all, i.Visuals...)
	}
	if _, e := historyInventoryVisualRequests(all); e != nil {
		return nil, e
	}
	return all, nil
}

// ReviewReadRequests closes the accepted review page/async caller-read seams.
// Every returned request must already be in this captured finite dataset.
func (d *DeprecationReadDataset) ReviewReadRequests(ctx context.Context, view CapturedViewContext, needs []ReviewDeprecationRead) ([]SurfaceRequest, error) {
	var requests []SurfaceRequest
	for _, n := range needs {
		r := DeprecationReadRequest(DeprecationReadArgs{Target: n.Target, Reference: n.Reference, Children: n.Children, Compact: true})
		if _, e := d.DescribeSurface(ctx, view, r); e != nil {
			return nil, e
		}
		requests = append(requests, r)
	}
	return requests, nil
}

var _ SurfaceProducer = (*DeprecationReadDataset)(nil)
var _ ReadSurfaceCatalog = (*DeprecationReadDataset)(nil)

// Keep the explicit plan exclusion identical to the native handler.
func deprecationPlanTarget(sagaID, target string) bool {
	return strings.HasPrefix(target, "urn:change-saga:"+sagaID+":plan:")
}
