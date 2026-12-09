package server

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"path"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// StaticRequest is a logical native GET, never a mutable HTTP capability.
// Query values are ordered: sorting names must not reorder repeated selectors.
type StaticRequest struct {
	Path           string         `json:"path"`
	Query          url.Values     `json:"query,omitempty"`
	Representation Representation `json:"representation"`
}

func (r StaticRequest) Key() (string, error) {
	u, err := url.Parse(r.Path)
	if err != nil || !strings.HasPrefix(r.Path, "/") || strings.HasPrefix(r.Path, "//") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", fmt.Errorf("invalid logical static path %q", r.Path)
	}
	segments := strings.Split(u.EscapedPath(), "/")
	for i, s := range segments {
		decoded, e := url.PathUnescape(s)
		if e != nil || decoded == "." || decoded == ".." || strings.ContainsAny(decoded, "\\\x00") {
			return "", fmt.Errorf("invalid static path segment")
		}
		segments[i] = strings.ReplaceAll((&url.URL{Path: decoded}).EscapedPath(), "/", "%2F")
	}
	canonical := strings.Join(segments, "/")
	if path.Clean(u.Path) != u.Path {
		return "", fmt.Errorf("noncanonical static path")
	}
	switch r.Representation {
	case RepresentationFull, RepresentationHX, RepresentationHXKeptShell, RepresentationHXReplacementShell, RepresentationAsync, RepresentationCore, RepresentationInspector, RepresentationJSON, RepresentationAsset:
	default:
		return "", fmt.Errorf("unknown static representation %q", r.Representation)
	}
	q := url.Values{}
	for k, v := range staticFirstQueryValues(r) {
		page := r.Representation == RepresentationFull || r.Representation == RepresentationHX || r.Representation == RepresentationHXKeptShell || r.Representation == RepresentationHXReplacementShell || r.Representation == RepresentationCore
		if page && !strings.HasPrefix(r.Path, "/api/") {
			switch k {
			case "view":
				if len(v) != 1 || v[0] != "saga" && v[0] != "code" && v[0] != "manifest" && v[0] != "slides" && v[0] != "change" && v[0] != "all" {
					return "", fmt.Errorf("unknown native page view")
				}
				continue
			case "mode":
				if len(v) != 1 || v[0] != "code" && v[0] != "saga" {
					return "", fmt.Errorf("unknown native page mode")
				}
				continue
			case "file", "ref":
				continue // browser state selects separately prepared lazy code
			}
		}
		// Native frame code reads this presentation hint from the URL; neither
		// fragmentFile nor plan/review visual handlers vary their response by it.
		if k == "saga_aspect" && r.Representation == RepresentationAsset && (strings.HasPrefix(r.Path, "/f/") || strings.Contains(r.Path, "/visual/")) {
			if len(v) != 1 {
				return "", fmt.Errorf("invalid native aspect hint")
			}
			aspect, e := strconv.ParseFloat(v[0], 64)
			if e != nil || aspect <= 0 || math.IsInf(aspect, 0) || math.IsNaN(aspect) {
				return "", fmt.Errorf("invalid native aspect hint")
			}
			continue
		}
		// These native visitor/cache-buster fields never select reading content.
		switch k {
		case "_", "visitor", "token":
			continue
		}
		if k == "" || len(v) == 0 {
			return "", fmt.Errorf("invalid semantic query")
		}
		q[k] = append([]string{}, v...)
	}
	if canonical == "/api/deprecations" {
		q, err = canonicalStaticDeprecationQuery(q)
		if err != nil {
			return "", err
		}
	}
	q = staticSemanticQuery(canonical, q)
	if encoded := q.Encode(); encoded != "" {
		canonical += "?" + encoded
	}
	return string(r.Representation) + " " + canonical, nil
}

func ParseStaticRequest(raw string, representation Representation) (StaticRequest, error) {
	u, err := url.Parse(raw)
	if err != nil || u.IsAbs() || u.Host != "" || u.Fragment != "" {
		return StaticRequest{}, fmt.Errorf("invalid native URL")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return StaticRequest{}, err
	}
	r := StaticRequest{Path: u.EscapedPath(), Query: q, Representation: representation}
	_, err = r.Key()
	return r, err
}

type staticDependencyProvider struct {
	spec     SurfaceSpec
	producer SurfaceProducer
}
type staticRegistration struct {
	spec        SurfaceSpec
	producer    SurfaceProducer
	discoveries []staticDependencyProvider
}

// StaticRouteRegistry retains normal owned specs, with no second renderer/cache.
// A selector collision with different expected input is a capture error.
type StaticRouteRegistry struct {
	anchors        *StaticAnchorIndex
	registered     []string
	specs          map[string]staticRegistration
	routes         map[string]string
	requests       map[string]StaticRequest
	absences       map[string]StaticNativeAbsence
	captureMissing func(SurfaceRequest) error
}

func NewStaticRouteRegistry() *StaticRouteRegistry {
	return &StaticRouteRegistry{absences: map[string]StaticNativeAbsence{}, specs: map[string]staticRegistration{}, routes: map[string]string{}, requests: map[string]StaticRequest{}}
}

func (r *StaticRouteRegistry) Register(spec SurfaceSpec, producer SurfaceProducer) error {
	if err := validateStaticOwnedSpec(spec); err != nil {
		return err
	}
	canonical, err := spec.SurfaceRequest.canonical()
	if err != nil {
		return err
	}
	if producer == nil || spec.OwnedInputs == nil || spec.InputFingerprint == "" || spec.canonicalRequest != string(canonical) {
		return fmt.Errorf("static registration requires a successfully described owned spec")
	}
	values, err := spec.OwnedInputs.canonicalSurfaceInputs()
	if err != nil {
		return err
	}
	expected, err := (fragmentcache.CapturedInputs{Version: fragmentcache.IdentityVersion, Surface: spec.Surface, Renderer: spec.Renderer, Values: values}).Fingerprint()
	if err != nil || expected != spec.InputFingerprint {
		return fmt.Errorf("static registration input fingerprint mismatch (capture error: %v)", err)
	}
	key := string(canonical)
	if old, ok := r.specs[key]; ok {
		// Exact canonical owned inputs include every consumed native check. Raw
		// DTOs may also retain non-rendered receipts; those are bound to the exact
		// selected context by capture and are deliberately absent from native keys.
		previous, e := old.spec.OwnedInputs.canonicalSurfaceInputs()
		if e != nil {
			return e
		}
		if old.spec.InputFingerprint != spec.InputFingerprint || !reflect.DeepEqual(previous, values) {
			return fmt.Errorf("incompatible expected inputs for static selector %s: %s (%T) versus %s (%T); differing expected fields: %s", key, old.spec.InputFingerprint, old.spec.OwnedInputs, spec.InputFingerprint, spec.OwnedInputs, staticExpectedDifferences(previous, values))
		}
		// Equivalent native owners may declare a read directly or rediscover it
		// on a hit. Preserve their union, without selecting one expectation last.
		dependencies := map[string]SurfaceRequest{}
		for _, dependency := range append(append([]SurfaceRequest{}, old.spec.Dependencies...), spec.Dependencies...) {
			canonical, e := dependency.canonical()
			if e != nil {
				return e
			}
			dependencies[string(canonical)] = dependency
		}
		keys := make([]string, 0, len(dependencies))
		for key := range dependencies {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		old.spec.Dependencies = nil
		for _, key := range keys {
			old.spec.Dependencies = append(old.spec.Dependencies, dependencies[key])
		}
		old.discoveries = append(old.discoveries, staticDependencyProvider{spec, producer})
		r.specs[key] = old
		return nil
	}
	r.specs[key] = staticRegistration{spec: spec, producer: producer, discoveries: []staticDependencyProvider{{spec, producer}}}
	r.registered = append(r.registered, key)
	return nil
}
func (r *StaticRouteRegistry) Bind(request StaticRequest, surface SurfaceRequest) error {
	return r.BindWithAdapter(request, surface, NativeStaticRequest)
}

// BindWithAdapter admits only the explicit native family mapping. It cannot
// attach arbitrary query spellings or unsupported combinations to ready bytes.
func (r *StaticRouteRegistry) BindWithAdapter(request StaticRequest, surface SurfaceRequest, adapter func(SurfaceRequest) (StaticRequest, error)) error {
	if adapter == nil {
		return fmt.Errorf("static binding requires explicit native URL adapter")
	}
	if args, ok := surface.CanonicalArgs.(PinnedCodeArgs); ok && surface.LogicalPath == "/api/documentation" && args.Interaction == "" {
		return fmt.Errorf("common documentation code panel is an internal input; public URL requires full native inspector")
	}
	expected, err := adapter(surface)
	if err != nil {
		return err
	}
	if err = validateStaticQueryNames(expected); err != nil {
		return err
	}
	expectedKey, err := expected.Key()
	if err != nil {
		return err
	}

	key, err := request.Key()
	if err != nil {
		return err
	}
	if key != expectedKey {
		return fmt.Errorf("unsupported native semantic request: %s (expected %s)", key, expectedKey)
	}
	if !staticPreparedGET(request.Path) || request.Path != surface.LogicalPath {
		return fmt.Errorf("request is not a declared native reading GET: %s", request.Path)
	}
	if request.Representation != surface.Representation && !(request.Representation == RepresentationJSON && (surface.Kind == SurfaceHistory && surface.LogicalPath == "/api/layers" || surface.Kind == SurfaceFeedback && !strings.HasSuffix(surface.LogicalPath, "/line-threads"))) {
		return fmt.Errorf("request representation differs from native selection")
	}
	canonical, err := surface.canonical()
	if err != nil {
		return err
	}
	if _, ok := r.specs[string(canonical)]; !ok {
		return fmt.Errorf("route lacks registered owning inputs: %s", key)
	}
	if previous, ok := r.routes[key]; ok && previous != string(canonical) {
		return fmt.Errorf("ambiguous static request %s", key)
	}
	r.routes[key] = string(canonical)
	// Store the same normalized logical request that the key names. Visitor
	// fields/default spellings must not leak into the portable manifest.
	_, logical, _ := strings.Cut(key, " ")
	u, err := url.Parse(logical)
	if err != nil {
		return err
	}
	owned := StaticRequest{Path: u.EscapedPath(), Query: u.Query(), Representation: request.Representation}
	r.requests[key] = owned
	return nil
}
func (r *StaticRouteRegistry) Resolve(request StaticRequest) (SurfaceRequest, error) {
	key, err := request.Key()
	if err != nil {
		return SurfaceRequest{}, err
	}
	selector, ok := r.routes[key]
	if !ok {
		for _, candidate := range staticTechnicalPageFallbacks(request) {
			alternate, err := candidate.Key()
			if err != nil {
				continue
			}
			if selected, found := r.routes[alternate]; found {
				selector, ok, key = selected, true, alternate
				break
			}
		}
	}
	// Resolve owner--detail anchors from the same normalized first-value request
	// used for exact lookup, including ignored visitor/cache-buster fields.
	_, logical, _ := strings.Cut(key, " ")
	normalized, err := url.Parse(logical)
	if err != nil {
		return SurfaceRequest{}, err
	}
	request.Path = normalized.EscapedPath()
	request.Query = normalized.Query()
	if !ok && request.Path == "/api/locate" && request.Representation == RepresentationJSON && r.anchors != nil && (len(request.Query) == 0 || len(request.Query) == 1 && len(request.Query["anchor"]) == 1) {
		outcome := r.anchors.Locate(request.Query.Get("anchor"))
		if outcome.Status != 200 {
			return SurfaceRequest{}, &StaticAnchorLookupError{Status: outcome.Status, Message: outcome.Message}
		}
		selector = outcome.Selector
		_, ok = r.specs[selector]
	}

	if !ok {
		return SurfaceRequest{}, fmt.Errorf("unknown semantic static request %s", key)
	}
	return r.specs[selector].spec.SurfaceRequest, nil
}
func (r *StaticRouteRegistry) DescribeSurface(ctx context.Context, _ CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	key, err := request.canonical()
	if err != nil {
		return SurfaceSpec{}, err
	}
	v, ok := r.specs[string(key)]
	if !ok {
		return SurfaceSpec{}, fmt.Errorf("unregistered owning inputs for %s", key)
	}
	return v.spec, nil
}
func (r *StaticRouteRegistry) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	v, ok := r.specs[spec.canonicalRequest]
	if !ok || v.spec.InputFingerprint != spec.InputFingerprint {
		return SurfaceResponse{}, fmt.Errorf("unregistered static spec")
	}
	return v.producer.RenderSurface(ctx, spec)
}
func (r *StaticRouteRegistry) DiscoverReadDependencies(ctx context.Context, spec SurfaceSpec, body []byte) ([]SurfaceRequest, error) {
	v, ok := r.specs[spec.canonicalRequest]
	if !ok {
		return nil, fmt.Errorf("unregistered static spec")
	}
	var dependencies []SurfaceRequest
	for _, provider := range v.discoveries {
		reads, err := provider.producer.DiscoverReadDependencies(ctx, provider.spec, body)
		if err != nil {
			return nil, err
		}
		dependencies = append(dependencies, reads...)
	}
	return dependencies, ctx.Err()
}

type StaticObjectUse string

const (
	StaticPublicRead    StaticObjectUse = "public-read"
	StaticInternalInput StaticObjectUse = "internal-input"
)

type StaticManifestObject struct {
	ExpectedInput        fragmentcache.InputKey      `json:"expected_input"`
	ImplementationInputs []StaticImplementationInput `json:"implementation_inputs,omitempty"`
	Use                  StaticObjectUse             `json:"use"`
	Selector             string                      `json:"selector"`
	Descriptor           fragmentcache.Descriptor    `json:"descriptor"`
	Dependencies         []string                    `json:"dependencies"`
	Asset                *AssetMetadata              `json:"asset,omitempty"`
}
type StaticManifestRoute struct {
	Response StaticRouteResponse `json:"response"`
	Request  StaticRequest       `json:"request"`
	Selector string              `json:"selector"`
}
type StaticNativeAbsence struct {
	Mode          fragmentcache.ComparisonKind `json:"mode"`
	MediaType     string                       `json:"media_type"`
	Headers       []fragmentcache.Header       `json:"headers"`
	Body          string                       `json:"body"`
	Selector      string                       `json:"selector"`
	Request       StaticRequest                `json:"request"`
	ExpectedInput fragmentcache.InputKey       `json:"expected_input"`
	Status        int                          `json:"status"`
	Reason        string                       `json:"reason"`
}
type StaticManifest struct {
	AnchorIndex       *StaticAnchorIndex         `json:"anchor_index,omitempty"`
	Adaptations       []StaticResponseAdaptation `json:"adaptations,omitempty"`
	ExternalLinks     []ExternalAssetLink        `json:"external_links"`
	NativeAbsences    []StaticNativeAbsence      `json:"native_absences"`
	AnchorOwnerSuffix bool                       `json:"anchor_owner_suffix"`
	RecordRedirects   []StaticRecordRedirect     `json:"record_redirects"`
	Version           int                        `json:"version"`
	Context           fragmentcache.ContextKey   `json:"context"`
	Objects           []StaticManifestObject     `json:"objects"`
	Routes            []StaticManifestRoute      `json:"routes"`
	Unavailable       []StaticRouteAudit         `json:"unavailable"`
}

// Prepare requires every expected owning DTO to be registered. It walks only
// explicit native dependencies (including continuations), never HTML or links.
// Capture must finish before this registry is used after selected-tree cleanup.
func (r *StaticRouteRegistry) Prepare(ctx context.Context, view CapturedViewContext, preparer SurfacePreparer) (StaticManifest, error) {
	if err := ctx.Err(); err != nil {
		return StaticManifest{}, err
	}
	if preparer.ValidateContext != nil {
		if err := preparer.ValidateContext(ctx); err != nil {
			return StaticManifest{}, err
		}
	}
	anchorIndex, err := cloneStaticAnchorIndex(r.anchors)
	if err != nil {
		return StaticManifest{}, err
	}
	key, err := view.Snapshot.Key()
	if err != nil {
		return StaticManifest{}, err
	}
	preparer.Producer = r
	manifest := StaticManifest{AnchorIndex: anchorIndex, AnchorOwnerSuffix: r.anchors != nil, Version: 1, Context: key, Objects: []StaticManifestObject{}, Routes: []StaticManifestRoute{}, Unavailable: StaticUnavailableRoutes()}
	selectors := append([]string{}, r.registered...)
	sort.Strings(selectors)
	ready := map[string]PrepareResult{}
	objects := map[string]StaticManifestObject{}
	processed := map[string]int{}
	queued := map[string]bool{}
	for _, selector := range selectors {
		queued[selector] = true
	}
	for index := 0; index < len(selectors); index++ {
		if index >= 100000 {
			return StaticManifest{}, fmt.Errorf("native registration closure exceeds finite bound")
		}
		selector := selectors[index]
		delete(queued, selector)
		registration := r.specs[selector]
		processed[selector] = len(registration.discoveries)
		spec := registration.spec
		result, e := preparer.PrepareSurface(ctx, spec)
		if e != nil {
			return StaticManifest{}, fmt.Errorf("prepare %s: %w", selector, e)
		}
		if result.Completion != SurfaceCompleted || result.descriptor == nil {
			return StaticManifest{}, ErrSurfaceNotCompleted
		}
		ready[selector] = result

		implementationInputs, e := staticImplementationInputs(ctx, spec)
		if e != nil {
			return StaticManifest{}, e
		}
		object := StaticManifestObject{ExpectedInput: spec.InputFingerprint, ImplementationInputs: implementationInputs, Selector: selector, Descriptor: *result.descriptor, Dependencies: []string{}, Asset: result.Asset}
		for _, dependency := range result.Dependencies {
			canonical, e := dependency.canonical()
			if e != nil {
				return StaticManifest{}, e
			}
			if _, ok := r.specs[string(canonical)]; !ok && r.absences[string(canonical)].Status == 0 {
				if r.captureMissing == nil {
					return StaticManifest{}, fmt.Errorf("missing registered dependency of %s: %s", selector, canonical)
				}
				if e = r.captureMissing(dependency); e != nil {
					return StaticManifest{}, e
				}
				if _, ok := r.specs[string(canonical)]; !ok && r.absences[string(canonical)].Status == 0 {
					return StaticManifest{}, fmt.Errorf("capture omitted owning dependency %s", canonical)
				}
			}
			object.Dependencies = append(object.Dependencies, string(canonical))
		}
		sort.Strings(object.Dependencies)
		object.Dependencies = compactStaticStrings(object.Dependencies)
		objects[selector] = object
		// A later dependency capture may register another equivalent provider
		// for an already prepared selector. Recheck that provider's entire read
		// contract before publishing; an earlier result cannot certify it.
		var dirty []string
		for _, candidate := range r.registered {
			if processed[candidate] != len(r.specs[candidate].discoveries) && !queued[candidate] {
				dirty = append(dirty, candidate)
				queued[candidate] = true
			}
		}
		sort.Strings(dirty)
		selectors = append(selectors, dirty...)
	}
	for _, object := range objects {
		manifest.Objects = append(manifest.Objects, object)
		spec := r.specs[object.Selector].spec
		if input, ok := spec.OwnedInputs.(staticNativeInputs); ok && spec.LogicalPath == "/decks" {
			manifest.Adaptations = append(manifest.Adaptations, StaticResponseAdaptation{Selector: object.Selector, Policy: input.DeckDelivery})
		}
	}
	for _, absence := range r.absences {
		manifest.NativeAbsences = append(manifest.NativeAbsences, absence)
	}
	sort.Slice(manifest.Adaptations, func(i, j int) bool { return manifest.Adaptations[i].Selector < manifest.Adaptations[j].Selector })
	sort.Slice(manifest.NativeAbsences, func(i, j int) bool { return manifest.NativeAbsences[i].Selector < manifest.NativeAbsences[j].Selector })
	sort.Slice(manifest.Objects, func(i, j int) bool { return manifest.Objects[i].Selector < manifest.Objects[j].Selector })
	keys := make([]string, 0, len(r.routes))
	for k := range r.routes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		response, err := staticNativeHTTPResponse(r.routes[k], objects[r.routes[k]].Descriptor)
		if err != nil {
			return StaticManifest{}, err
		}
		manifest.Routes = append(manifest.Routes, StaticManifestRoute{Request: r.requests[k], Selector: r.routes[k], Response: response})
	}
	public := map[string]bool{}
	for _, route := range manifest.Routes {
		public[route.Selector] = true
	}
	for i := range manifest.Objects {
		manifest.Objects[i].Use = StaticInternalInput
		if public[manifest.Objects[i].Selector] {
			manifest.Objects[i].Use = StaticPublicRead
		}
	}
	if err := ctx.Err(); err != nil {
		return StaticManifest{}, err
	}
	if err := manifest.Validate(); err != nil {
		return StaticManifest{}, err
	}
	// No native entry/object is published until every owning input, declared and
	// discovered read, response contract and selected context has been checked.
	if preparer.ValidateContext != nil {
		if err := preparer.ValidateContext(ctx); err != nil {
			return StaticManifest{}, err
		}
	}
	for _, object := range manifest.Objects {
		if _, err := preparer.EnsurePersist(ctx, key, ready[object.Selector]); err != nil {
			return StaticManifest{}, err
		}
	}
	// Publication can outlive the last individual context check. Valid normal
	// cache warming remains useful, but only a current selection yields a manifest.
	if preparer.ValidateContext != nil {
		if err := preparer.ValidateContext(ctx); err != nil {
			return StaticManifest{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return StaticManifest{}, err
	}
	return manifest, nil
}
func compactStaticStrings(values []string) []string {
	out := values[:0]
	for _, v := range values {
		if len(out) == 0 || out[len(out)-1] != v {
			out = append(out, v)
		}
	}
	return out
}

// Validate verifies the expected finite graph without reading a checkout or
// treating route enumeration alone as proof that owning inputs were captured.
func (m StaticManifest) Validate() error {
	if m.Version != 1 {
		return fmt.Errorf("unsupported static manifest version")
	}
	if err := m.Context.Validate(); err != nil {
		return err
	}
	for _, redirect := range m.RecordRedirects {
		if err := redirect.Validate(); err != nil {
			return err
		}
	}
	expected := map[string]bool{}
	ownedObjects := map[string]StaticManifestObject{}
	for _, object := range m.Objects {
		if object.Use != StaticInternalInput && object.Use != StaticPublicRead {
			return fmt.Errorf("native object lacks explicit public/internal use")
		}
		if object.Selector == "" || expected[object.Selector] {
			return fmt.Errorf("duplicate/empty static object selector")
		}
		expected[object.Selector] = true
		ownedObjects[object.Selector] = object
		if err := object.Descriptor.Validate(); err != nil {
			return err
		}
		if _, err := validateStaticManifestObject(object); err != nil {
			return err
		}
	}
	for _, absence := range m.NativeAbsences {
		if expected[absence.Selector] || absence.Selector == "" || absence.Validate() != nil {
			return fmt.Errorf("invalid native absence")
		}
		if err := absence.ExpectedInput.Validate(); err != nil {
			return err
		}
		expected[absence.Selector] = true
	}
	for _, object := range m.Objects {
		for _, dependency := range object.Dependencies {
			if !expected[dependency] {
				return fmt.Errorf("missing expected static dependency %s", dependency)
			}
		}
	}
	if m.AnchorIndex != nil {
		if err := m.AnchorIndex.Validate(); err != nil {
			return err
		}
		for _, entry := range m.AnchorIndex.Entries {
			if !expected[entry.Selector] {
				return fmt.Errorf("native anchor index lacks owning expected object %s", entry.Anchor)
			}
		}
	}
	public := map[string]bool{}
	routes := map[string]bool{}
	for _, route := range m.Routes {
		key, err := route.Request.Key()
		if err != nil {
			return err
		}
		if routes[key] || !expected[route.Selector] {
			return fmt.Errorf("ambiguous/unowned static route %s", key)
		}
		if route.Request.Path == "/api/locate" && m.AnchorIndex == nil {
			return fmt.Errorf("native locate route lacks fixed anchor index and suffix rule")
		}
		object, ok := ownedObjects[route.Selector]
		if !ok {
			return fmt.Errorf("normal native route lacks an owned descriptor")
		}
		expectedResponse, err := staticNativeHTTPResponse(route.Selector, object.Descriptor)
		if err != nil || !reflect.DeepEqual(route.Response, expectedResponse) {
			return fmt.Errorf("route differs from its finite native HTTP envelope")
		}
		request, err := parseStaticSelector(route.Selector)
		if err != nil {
			return err
		}
		logical, err := NativeStaticRequest(request)
		if err != nil {
			return err
		}
		expectedKey, err := logical.Key()
		if err != nil || key != expectedKey {
			return fmt.Errorf("route identity differs from owning native selector")
		}
		routes[key] = true
		public[route.Selector] = true
	}
	for _, object := range m.Objects {
		if (object.Use == StaticPublicRead) != public[object.Selector] {
			return fmt.Errorf("native object public/internal use differs from route index")
		}
	}
	if m.AnchorIndex != nil {
		for _, anchor := range m.AnchorIndex.EmittedAnchors {
			logical, err := NativeStaticRequest(nativeAnchorRequest(anchor))
			if err != nil {
				return err
			}
			key, err := logical.Key()
			if err != nil {
				return err
			}
			if !routes[key] {
				return fmt.Errorf("native emitted anchor request is missing: %s", anchor)
			}
		}
	}
	if m.AnchorOwnerSuffix != (m.AnchorIndex != nil) {
		return fmt.Errorf("anchor suffix rule requires captured finite dataset")
	}
	adapted := map[string]bool{}
	for _, adaptation := range m.Adaptations {
		if adapted[adaptation.Selector] || !expected[adaptation.Selector] || adaptation.Policy != staticDeckDeliveryPolicy() {
			return fmt.Errorf("invalid static response adaptation")
		}
		adapted[adaptation.Selector] = true
	}
	for _, route := range m.Routes {
		if route.Request.Path == "/decks" && !adapted[route.Selector] {
			return fmt.Errorf("deck full200 delivery lacks explicit validator adaptation")
		}
	}
	return nil
}

func staticExpectedDifferences(before, after []fragmentcache.InputValue) string {
	var differences []string
	var walk func(string, any, any)
	walk = func(path string, a, b any) {
		if len(differences) >= 12 || reflect.DeepEqual(a, b) {
			return
		}
		if ma, ok := a.(map[string]any); ok {
			if mb, ok := b.(map[string]any); ok {
				keys := map[string]bool{}
				for k := range ma {
					keys[k] = true
				}
				for k := range mb {
					keys[k] = true
				}
				var ordered []string
				for k := range keys {
					ordered = append(ordered, k)
				}
				sort.Strings(ordered)
				for _, k := range ordered {
					walk(path+"/"+k, ma[k], mb[k])
				}
				return
			}
		}
		if aa, ok := a.([]any); ok {
			if ab, ok := b.([]any); ok && len(aa) == len(ab) {
				for i := range aa {
					walk(fmt.Sprintf("%s/%d", path, i), aa[i], ab[i])
				}
				return
			}
		}
		differences = append(differences, path)
	}
	previous := map[string][]byte{}
	for _, v := range before {
		previous[v.Name] = v.Value
	}
	for _, v := range after {
		old := previous[v.Name]
		if reflect.DeepEqual(old, v.Value) {
			continue
		}
		var a, b any
		if json.Unmarshal(old, &a) == nil && json.Unmarshal(v.Value, &b) == nil {
			walk(v.Name, a, b)
		} else {
			differences = append(differences, v.Name)
		}
	}
	return strings.Join(differences, ", ")
}
