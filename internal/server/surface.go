package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"

	"github.com/twentyideas/changesaga/internal/changeview"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitattribution"

	"github.com/twentyideas/changesaga/internal/prepdiag"
)

type SurfaceKind string
type Representation string

const (
	SurfaceNarrative                 SurfaceKind    = "narrative"
	RepresentationFull               Representation = "native-full"
	RepresentationHX                 Representation = "native-hx"
	RepresentationHXKeptShell        Representation = "native-hx-kept-shell"
	RepresentationHXReplacementShell Representation = "native-hx-replacement-shell"
	RepresentationAsync              Representation = "native-async"
	RepresentationCore               Representation = "read-only-core"
	RepresentationInspector          Representation = "code-inspector-html"
	RepresentationJSON               Representation = "json"
	RepresentationAsset              Representation = "asset"
)

// CapturedViewContext is process-local capture/resolution context, never a key
// preimage. Snapshot retains original namespaces and exact OIDs. Peer capture
// tasks populate these handles; a temporary tree must keep the original Owner
// and original Git/attributes context rather than discovering them there.
type CapturedViewContext struct {
	Snapshot                 fragmentcache.SnapshotContext
	Owner                    fragmentcache.CacheOwner
	OriginalSagaRepository   string
	OriginalSourceRepository string
	CodeResolver             *coderesolve.Resolver
	AttributionResolver      *gitattribution.Resolver
	AttributesIdentity       string
	// Original locators and bounded history survive extraction. File-read roots
	// belong only to the ReadSelectedSnapshot callback, never portable keys.
	SagaLocation  changeview.Location
	SagaGitSource currentrecord.GitSource
	SourceCommit  string
	ReviewRanges  []CapturedRange
}

// Family types implement these package-private methods with fixed struct
// schemas and owned values. No HTTP request, arbitrary header bag, map, file
// path to read later, live controls or mutation tokens belong in either type.
type SurfaceArgs interface {
	canonicalSurfaceArgs() ([]byte, error)
}
type SurfaceInputs interface {
	canonicalSurfaceInputs() ([]fragmentcache.InputValue, error)
}

type SurfaceRequest struct {
	Kind           SurfaceKind
	Representation Representation
	LogicalPath    string
	CanonicalArgs  SurfaceArgs
}

func (r SurfaceRequest) canonical() ([]byte, error) {
	if r.Kind == "" || r.CanonicalArgs == nil {
		return nil, fmt.Errorf("surface requires a typed family request")
	}
	switch r.Representation {
	case RepresentationFull, RepresentationHX, RepresentationHXKeptShell, RepresentationHXReplacementShell, RepresentationAsync, RepresentationCore, RepresentationInspector, RepresentationJSON, RepresentationAsset:
	default:
		return nil, fmt.Errorf("unknown surface representation %q", r.Representation)
	}
	// Keep the concrete resource URL. Necessary filename escaping is canonical;
	// redundant escapes and traversal are rejected against the decoded path.
	u, err := url.Parse(r.LogicalPath)
	if err != nil || !strings.HasPrefix(r.LogicalPath, "/") || strings.HasPrefix(r.LogicalPath, "//") ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		(&url.URL{Path: u.Path}).EscapedPath() != r.LogicalPath ||
		path.Clean(u.Path) != u.Path || strings.ContainsAny(u.Path, "\\\x00") {
		return nil, fmt.Errorf("surface path must be canonical without query or fragment")
	}
	args, err := r.CanonicalArgs.canonicalSurfaceArgs()
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		Kind           SurfaceKind
		Representation Representation
		LogicalPath    string
		Args           json.RawMessage
	}{r.Kind, r.Representation, r.LogicalPath, args})
}

type SurfaceSpec struct {
	SurfaceRequest
	OwnedInputs      SurfaceInputs
	Dependencies     []SurfaceRequest
	InputFingerprint fragmentcache.InputKey
	Surface          fragmentcache.Surface
	Renderer         fragmentcache.Renderer
	canonicalRequest string
}

// NewSurfaceSpec computes dependency identity without invoking a renderer.
// New native families use this fixed input schema. The narrative adapter uses
// its existing schema to retain all already published fingerprints.
func NewSurfaceSpec(request SurfaceRequest, inputs SurfaceInputs, renderer fragmentcache.Renderer, dependencies []SurfaceRequest) (SurfaceSpec, error) {
	canonical, err := request.canonical()
	if err != nil {
		return SurfaceSpec{}, err
	}
	if inputs == nil {
		return SurfaceSpec{}, fmt.Errorf("surface requires owned typed inputs")
	}
	values, err := inputs.canonicalSurfaceInputs()
	if err != nil {
		return SurfaceSpec{}, err
	}
	for _, dependency := range dependencies {
		if _, err := dependency.canonical(); err != nil {
			return SurfaceSpec{}, err
		}
	}
	surface := fragmentcache.Surface{Target: string(canonical), Representation: string(request.Representation), Version: 1}
	key, err := (fragmentcache.CapturedInputs{Version: fragmentcache.IdentityVersion, Surface: surface, Renderer: renderer, Values: values}).Fingerprint()
	if err != nil {
		return SurfaceSpec{}, err
	}
	return SurfaceSpec{SurfaceRequest: request, OwnedInputs: inputs, Dependencies: append([]SurfaceRequest{}, dependencies...), InputFingerprint: key, Surface: surface, Renderer: renderer, canonicalRequest: string(canonical)}, nil
}

type SurfaceCompletion uint8

const (
	SurfaceCompleted SurfaceCompletion = iota + 1
	SurfacePending
	SurfaceFailed
)

// SurfaceReadiness awaits the producer's existing readiness signal. It must
// return a freshly described stable spec or an error, not a transient spec to
// poll again. Batch calls it once; foreground callers return the native body.
type SurfaceReadiness interface {
	AwaitSurface(context.Context) (SurfaceSpec, error)
}

type SurfaceResponse struct {
	Completion SurfaceCompletion
	Body       []byte
	MediaType  string
	Status     int
	Headers    []fragmentcache.Header
	Readiness  SurfaceReadiness
}

// Dependencies are rediscovered on hits as well as misses, without rendering.
// This preserves finite lazy/continuation closure even when bytes come from an
// older descriptor. Family discovery uses the captured inputs/owned body only.
type SurfaceProducer interface {
	DescribeSurface(context.Context, CapturedViewContext, SurfaceRequest) (SurfaceSpec, error)
	RenderSurface(context.Context, SurfaceSpec) (SurfaceResponse, error)
	DiscoverReadDependencies(context.Context, SurfaceSpec, []byte) ([]SurfaceRequest, error)
}

type ReadSurfaceUse uint8

const (
	ReadSurfaceUtility ReadSurfaceUse = iota + 1
	ReadSurfaceDiagnostic
	ReadSurfaceUnavailableControl
)

type CatalogSurface struct {
	Request SurfaceRequest
	Use     ReadSurfaceUse
	Asset   *AssetMetadata `json:"asset,omitempty"`
}

// Returning an error from yield stops traversal. A caller can process each
// request immediately or exhaust the finite catalog for a later batch.
type ReadSurfaceCatalog interface {
	EnumerateReadSurfaces(context.Context, CapturedViewContext, func(CatalogSurface) error) error
}

type surfaceStore interface {
	narrativeLookup
	PublishContext(context.Context, fragmentcache.ContextKey, fragmentcache.Descriptor, []byte) error
}

// SurfacePreparer is shared by normal demand and explicit durable preparation.
// Store is selected once by the original cache owner, never from a temp tree.
type SurfacePreparer struct {
	Producer SurfaceProducer
	Cache    narrativeLookup
	Store    surfaceStore
	// Shared is opt-in for native read-only units after cache admission.
	// Its child deadline never replaces the caller context used to render.
	Shared *fragmentcache.SharedReader
	// Selected capture uses this guard after readiness and before publication.
	// Live demand leaves it nil. It must not render or change owned inputs.
	ValidateContext func(context.Context) error
}

type PrepareResult struct {
	SurfaceResponse
	Asset        *AssetMetadata `json:"asset,omitempty"`
	OutputDigest fragmentcache.OutputDigest
	Dependencies []SurfaceRequest
	// Only successful completed results have a descriptor. Before persistence
	// it describes actual owned bytes, not a claim that the object is durable.
	descriptor *fragmentcache.Descriptor
	// Completed implementation units embedded in this body use the same store
	// and are persisted only by the caller's EnsurePersist.
	preparedInputs []PrepareResult
	discovery      []byte
	discoveryStore *fragmentcache.Store
}

func (p SurfacePreparer) DescribeSurface(ctx context.Context, view CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	if p.Producer == nil {
		return SurfaceSpec{}, fmt.Errorf("surface requires producer")
	}
	if _, err := request.canonical(); err != nil {
		return SurfaceSpec{}, err
	}
	return p.Producer.DescribeSurface(ctx, view, request)
}

func (p SurfacePreparer) PrepareSurface(ctx context.Context, spec SurfaceSpec) (PrepareResult, error) {
	ctx, diagEnd := prepdiag.Span(ctx, "prepare", spec.canonicalRequest)
	defer diagEnd()
	if err := ctx.Err(); err != nil {
		return PrepareResult{}, err
	}
	if p.Producer == nil || spec.OwnedInputs == nil {
		return PrepareResult{}, fmt.Errorf("surface requires described inputs and producer")
	}
	canonical, err := spec.SurfaceRequest.canonical()
	if err != nil {
		return PrepareResult{}, err
	}
	if string(canonical) != spec.canonicalRequest {
		return PrepareResult{}, fmt.Errorf("surface request changed after description")
	}
	values, err := spec.OwnedInputs.canonicalSurfaceInputs()
	if err != nil {
		return PrepareResult{}, err
	}
	key, err := (fragmentcache.CapturedInputs{Version: fragmentcache.IdentityVersion, Surface: spec.Surface, Renderer: spec.Renderer, Values: values}).Fingerprint()
	if err != nil {
		return PrepareResult{}, err
	}
	if key != spec.InputFingerprint {
		return PrepareResult{}, fmt.Errorf("surface inputs changed after description")
	}
	var response SurfaceResponse
	var descriptor fragmentcache.Descriptor
	lookupCtx, lookupEnd := prepdiag.Span(ctx, "cache_lookup", "")
	hit, remoteDiscovery, hitOK := p.lookupPrepared(lookupCtx, spec)
	lookupEnd()
	if hitOK {
		prepdiag.Count(ctx, "cache_hit", 1)
		descriptor = hit.Descriptor
		response = SurfaceResponse{Completion: SurfaceCompleted, Body: hit.Body, MediaType: hit.ContentType, Status: descriptor.Status, Headers: descriptor.Headers}
	}
	var renderErr error
	var preparedInputs []PrepareResult
	if response.Completion == 0 {
		prepdiag.Count(ctx, "cache_miss", 1)
		if err := ctx.Err(); err != nil {
			return PrepareResult{}, err
		}
		ctx, renderEnd := prepdiag.Span(ctx, "actual_render", "")
		observeSurfaceRender(ctx, spec)
		if composition, ok := spec.OwnedInputs.(surfaceInputComposer); ok && composition.preparesSurfaceInputs() {
			renderContext, completedInputs := p.withSurfaceInputs(ctx)
			response, renderErr = p.Producer.RenderSurface(renderContext, spec)
			var inputErr error
			preparedInputs, inputErr = completedInputs()
			if renderErr == nil {
				renderErr = inputErr
			}
		} else {
			response, renderErr = p.Producer.RenderSurface(ctx, spec)
		}
		renderEnd()
	}
	if err := ctx.Err(); err != nil {
		return PrepareResult{}, err
	}
	if response.Status == 0 {
		response.Status = 200
	}
	// Always detach returned bytes/metadata, including pending and failed native
	// responses. A producer may reuse its buffers after this call.
	response.Body = append([]byte{}, response.Body...)
	response.Headers = append([]fragmentcache.Header(nil), response.Headers...)
	result := PrepareResult{SurfaceResponse: response, preparedInputs: preparedInputs}
	// Reattach owned presentation provenance on cache hits as well as misses;
	// response MIME and raw cached bytes never imply publication authority.
	if inputs, ok := spec.OwnedInputs.(assetMetadataProvider); ok {
		result.Asset = inputs.assetSurfaceMetadata(spec.SurfaceRequest)
	}
	if err := fragmentcache.ValidateResponseMetadata(response.Status, response.Headers, false); err != nil {
		result.Completion, result.Headers = SurfaceFailed, nil
		return result, err
	}
	if renderErr != nil {
		result.Completion = SurfaceFailed
		return result, renderErr
	}
	if response.Completion != SurfaceCompleted {
		if response.Completion != SurfacePending && response.Completion != SurfaceFailed {
			return result, fmt.Errorf("producer omitted completion state")
		}
		if response.Completion == SurfaceFailed {
			return result, fmt.Errorf("native surface failed with status %d", response.Status)
		}
		return result, nil
	}
	if err := fragmentcache.ValidateResponseMetadata(response.Status, response.Headers, true); err != nil {
		result.Completion = SurfaceFailed
		return result, err
	}
	dependencies, discovery, err := p.discoverPreparedReads(ctx, spec, result.Body, remoteDiscovery)
	if err != nil {
		result.Completion = SurfaceFailed
		return result, err
	}
	result.discovery, result.discoveryStore = discovery, p.discoveryStore()
	result.Dependencies = append(append([]SurfaceRequest{}, spec.Dependencies...), dependencies...)
	for _, dependency := range result.Dependencies {
		if _, err := dependency.canonical(); err != nil {
			result.Completion = SurfaceFailed
			return result, err
		}
	}
	if err := ctx.Err(); err != nil {
		return PrepareResult{}, err
	}
	result.OutputDigest = fragmentcache.DigestOutput(result.Body)
	status := result.Status
	if status == 200 {
		status = 0
	}
	descriptor = fragmentcache.Descriptor{Version: fragmentcache.IdentityVersion, Input: spec.InputFingerprint, Surface: spec.Surface, Renderer: spec.Renderer, ContentType: result.MediaType, Status: status, Headers: result.Headers, Output: result.OutputDigest, Dependencies: []fragmentcache.OutputDigest{}}
	if err := descriptor.Validate(); err != nil {
		result.Completion = SurfaceFailed
		result.OutputDigest = ""
		return result, err
	}
	result.descriptor = &descriptor
	return result, nil
}

var ErrSurfaceNotCompleted = errors.New("surface is not completed")

// EnsurePersist never renders a completed result twice. For pending results it
// awaits existing data readiness once, then prepares the stable spec through the
// same lookup/producer and publishes using the normal object->descriptor->entry
// transaction. It creates no scheduler and never changes the store owner.
func (p SurfacePreparer) EnsurePersist(ctx context.Context, contextKey fragmentcache.ContextKey, ready PrepareResult) (PrepareResult, error) {
	ctx, diagEnd := prepdiag.Span(ctx, "store_persist", "")
	defer diagEnd()
	if err := ctx.Err(); err != nil {
		return ready, err
	}
	if ready.Completion == SurfacePending && ready.Readiness != nil {
		spec, err := ready.Readiness.AwaitSurface(ctx)
		if err != nil {
			return ready, err
		}
		ready, err = p.PrepareSurface(ctx, spec)
		if err != nil {
			return ready, err
		}
	}
	if ready.Completion != SurfaceCompleted || ready.descriptor == nil {
		return ready, ErrSurfaceNotCompleted
	}
	if p.Store == nil {
		return ready, fmt.Errorf("surface has no owning store")
	}
	if p.ValidateContext != nil {
		if err := p.ValidateContext(ctx); err != nil {
			return ready, err
		}
	}
	for _, input := range ready.preparedInputs {
		if _, err := p.EnsurePersist(ctx, contextKey, input); err != nil {
			return ready, err
		}
	}
	// Input publication can take time; the original selected context must
	// still be valid immediately before publishing the enclosing response.
	if len(ready.preparedInputs) > 0 && p.ValidateContext != nil {
		if err := p.ValidateContext(ctx); err != nil {
			return ready, err
		}
	}
	if err := p.Store.PublishContext(ctx, contextKey, *ready.descriptor, ready.Body); err != nil {
		return ready, err
	}
	if cache := p.discoveryStore(); cache != nil && len(ready.discovery) > 0 {
		_ = cache.WriteDiscovery(ctx, ready.descriptor.Input, ready.discovery)
	}
	return ready, nil
}
