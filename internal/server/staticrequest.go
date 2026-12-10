package server

// Packaging-only transport configuration. Native objects, descriptors and
// expected-input keys are consumed unchanged from the completed manifest.

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

//go:embed staticrequest_transport.js
var staticRequestTransport []byte

const StaticRequestAdapter = "static-request-v1"
const staticRequestNamespace = "_saga/static-requests/"
const staticRequestInitializer = "globalThis.__changeSagaStaticRequests = %s;\n"
const staticRequestMediaType = "text/javascript; charset=utf-8"

type StaticRequestOptions struct {
	// Canonical absolute directory, including trailing slash ("/" at root).
	BasePath string
	// Optional explicit same-origin immutable object directory. Empty retains BasePath.
	ObjectBasePath string
	// The package's concrete immutable placement within its declared object base. The
	// callback is consumed before lookup, never retained as a deferred locator.
	ObjectURL func(fragmentcache.Descriptor) (string, error)
	// Actual completed public active-asset results. Their original bytes are
	// inert initializer data for preparedFetch, never public active object files.
	ActiveAssets []PrepareResult
}

type StaticRequestEntry struct {
	Key           string                     `json:"key"`
	Request       StaticRequest              `json:"request"`
	Selector      string                     `json:"selector"`
	ExpectedInput fragmentcache.InputKey     `json:"expected_input"`
	Descriptor    fragmentcache.Descriptor   `json:"descriptor"`
	Response      StaticRouteResponse        `json:"response"`
	ObjectURL     string                     `json:"object_url"`
	AssetPayload  *StaticRequestAssetPayload `json:"asset_payload,omitempty"`
}

type StaticRequestConfig struct {
	Hosted         *SharedHostedConfig  `json:"hosted,omitempty"`
	Adapter        string               `json:"adapter"`
	BasePath       string               `json:"base_path"`
	ObjectBasePath string               `json:"object_base_path,omitempty"`
	Entries        []StaticRequestEntry `json:"entries"`
	// Names come from the same native contract as StaticRequest.Key, avoiding
	// a second browser endpoint catalog. Values still retain native Get/link
	// semantics, rather than indiscriminately sorting repeated query values.
	QueryNames      map[string][]string    `json:"query_names"`
	NativeAbsences  []StaticNativeAbsence  `json:"native_absences"`
	RecordRedirects []StaticRecordRedirect `json:"record_redirects"`
	AnchorIndex     *StaticAnchorIndex     `json:"anchor_index,omitempty"`
}

type StaticRequestArtifact struct {
	Path   string
	Result PrepareResult
}

type StaticRequestProjection struct {
	Config      StaticRequestConfig
	Initializer StaticRequestArtifact
	Bootstrap   StaticRequestArtifact
}

// PrepareStaticRequests snapshots a completed, validated manifest before any
// cache lookup. It neither captures sources nor publishes implicitly; callers
// use EnsurePersist with their normal original-owner store for both results.
func (p SurfacePreparer) PrepareStaticRequests(ctx context.Context, manifest StaticManifest, options StaticRequestOptions) (StaticRequestProjection, error) {
	if err := ctx.Err(); err != nil {
		return StaticRequestProjection{}, err
	}
	if err := manifest.Validate(); err != nil {
		return StaticRequestProjection{}, err
	}
	if !staticDocumentBasePath(options.BasePath) || options.ObjectURL == nil {
		return StaticRequestProjection{}, fmt.Errorf("static requests require canonical base directory and concrete object placements")
	}
	objectBase, err := staticRequestObjectBase(options.BasePath, options.ObjectBasePath)
	if err != nil {
		return StaticRequestProjection{}, err
	}
	config := StaticRequestConfig{Adapter: StaticRequestAdapter, BasePath: options.BasePath, ObjectBasePath: options.ObjectBasePath,
		Entries: []StaticRequestEntry{}, QueryNames: map[string][]string{},
		NativeAbsences: append([]StaticNativeAbsence{}, manifest.NativeAbsences...), RecordRedirects: append([]StaticRecordRedirect{}, manifest.RecordRedirects...), AnchorIndex: manifest.AnchorIndex}
	objects := map[string]StaticManifestObject{}
	for _, object := range manifest.Objects {
		objects[object.Selector] = object
	}
	payloads, err := staticRequestAssetPayloads(manifest, options.ActiveAssets)
	if err != nil {
		return StaticRequestProjection{}, err
	}
	placements := map[string]fragmentcache.OutputDigest{}
	for _, route := range manifest.Routes {
		if err := ctx.Err(); err != nil {
			return StaticRequestProjection{}, err
		}
		object := objects[route.Selector]
		placementDescriptor := object.Descriptor
		placementDescriptor.Headers = append([]fragmentcache.Header{}, object.Descriptor.Headers...)
		placementDescriptor.Dependencies = append([]fragmentcache.OutputDigest{}, object.Descriptor.Dependencies...)
		url, err := options.ObjectURL(placementDescriptor)
		if err != nil {
			return StaticRequestProjection{}, err
		}
		if !staticDocumentPath(url) || !strings.HasPrefix(url, objectBase) || url == objectBase ||
			staticDocumentCollision(url, options.BasePath+staticRequestNamespace) {
			return StaticRequestProjection{}, fmt.Errorf("invalid concrete static object placement %q", url)
		}
		if digest, ok := placements[url]; ok && digest != object.Descriptor.Output {
			return StaticRequestProjection{}, fmt.Errorf("different immutable objects share placement %q", url)
		}
		placements[url] = object.Descriptor.Output
		key, err := route.Request.Key()
		if err != nil {
			return StaticRequestProjection{}, err
		}
		config.Entries = append(config.Entries, StaticRequestEntry{Key: key, Request: route.Request, Selector: route.Selector,
			ExpectedInput: object.ExpectedInput, Descriptor: object.Descriptor, Response: route.Response, ObjectURL: url, AssetPayload: payloads[route.Selector]})
		config.QueryNames[route.Request.Path] = append([]string{}, staticQueryNames(route.Request.Path)...)
	}
	// A headerless host publishes a file tree, so a concrete object cannot also
	// be another object's directory, even when the bytes/digest are identical.
	placementPaths := make([]string, 0, len(placements))
	for url := range placements {
		placementPaths = append(placementPaths, url)
	}
	sort.Strings(placementPaths)
	for _, url := range placementPaths {
		for cut := strings.LastIndex(url, "/"); cut > 0; cut = strings.LastIndex(url[:cut], "/") {
			if _, exists := placements[url[:cut]]; exists {
				return StaticRequestProjection{}, fmt.Errorf("static object placement %q is a file ancestor of %q", url[:cut], url)
			}
		}
	}
	for _, absence := range config.NativeAbsences {
		config.QueryNames[absence.Request.Path] = append([]string{}, staticQueryNames(absence.Request.Path)...)
	}
	if config.AnchorIndex != nil {
		config.QueryNames["/api/locate"] = staticQueryNames("/api/locate")
	}
	sort.Slice(config.Entries, func(i, j int) bool { return config.Entries[i].Key < config.Entries[j].Key })
	return p.prepareStaticRequestConfig(ctx, config)
}

// Both finite exports and progressive delivery use the same owned transport.
func (p SurfacePreparer) prepareStaticRequestConfig(ctx context.Context, config StaticRequestConfig) (StaticRequestProjection, error) {
	base := config.BasePath
	// Detach every slice/map, descriptor, response and anchor receipt. This exact
	// typed value is the preimage; the context/whole commit is not a key input.
	data, err := json.Marshal(config)
	if err != nil {
		return StaticRequestProjection{}, err
	}
	if err = json.Unmarshal(data, &config); err != nil {
		return StaticRequestProjection{}, err
	}
	projector := p
	projector.Producer = staticRequestProducer{}
	prepare := func(kind string, body []byte) (StaticRequestArtifact, error) {
		path := base + staticRequestNamespace + string(fragmentcache.DigestOutput(body))[7:] + "." + kind + ".js"
		args := staticRequestArgs{Kind: kind}
		inputs := staticRequestInputs{Adapter: StaticRequestAdapter, BasePath: base, Kind: kind, Body: bytes.Clone(body)}
		spec, err := NewSurfaceSpec(SurfaceRequest{Kind: "static-request-projection", Representation: RepresentationAsset, LogicalPath: path, CanonicalArgs: args}, inputs, staticRequestRenderer(), nil)
		if err != nil {
			return StaticRequestArtifact{}, err
		}
		result, err := projector.PrepareSurface(ctx, spec)
		return StaticRequestArtifact{Path: path, Result: result}, err
	}
	initializer, err := prepare("initializer", []byte(fmt.Sprintf(staticRequestInitializer, data)))
	if err != nil {
		return StaticRequestProjection{}, err
	}
	bootstrap, err := prepare("bootstrap", staticRequestTransport)
	if err != nil {
		return StaticRequestProjection{}, err
	}
	if err := ctx.Err(); err != nil {
		return StaticRequestProjection{}, err
	}
	return StaticRequestProjection{Config: config, Initializer: initializer, Bootstrap: bootstrap}, nil
}

// The optional object root is a canonical same-origin path, never an URL or
// permission to occupy a trusted bootstrap namespace. The empty/default mode
// retains the original finite-export prefix contract.
func staticRequestObjectBase(base, objects string) (string, error) {
	if !staticDocumentBasePath(base) {
		return "", fmt.Errorf("invalid static view base")
	}
	if objects == "" {
		return base, nil
	}
	if !staticDocumentBasePath(objects) {
		return "", fmt.Errorf("invalid same-origin static object directory")
	}
	if objects != base {
		for _, namespace := range []string{staticRequestNamespace, staticNavigationNamespace, staticHTMXNamespace, "_saga/static-directories/"} {
			if staticDocumentCollision(objects, base+namespace) {
				return "", fmt.Errorf("object directory overlaps trusted bootstrap namespace")
			}
		}
	}
	return objects, nil
}

type staticRequestArgs struct {
	Kind string `json:"kind"`
}

func (a staticRequestArgs) canonicalSurfaceArgs() ([]byte, error) { return json.Marshal(a) }

type staticRequestInputs struct {
	Adapter  string `json:"adapter"`
	BasePath string `json:"base_path"`
	Kind     string `json:"kind"`
	Body     []byte `json:"body"`
}

func (i staticRequestInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	data, err := json.Marshal(i)
	return []fragmentcache.InputValue{{Name: "static-request-projection", Value: data}}, err
}
func staticRequestRenderer() fragmentcache.Renderer {
	code := append(bytes.Clone(staticRequestTransport), []byte("\x00"+StaticRequestAdapter+"\x00"+staticRequestInitializer+"\x00"+staticRequestMediaType)...)
	return fragmentcache.Renderer{ID: "static-requests/" + StaticRequestAdapter + "/" + string(fragmentcache.DigestOutput(code))[7:], FormatVersion: 1}
}

type staticRequestProducer struct{}

func (staticRequestProducer) DescribeSurface(context.Context, CapturedViewContext, SurfaceRequest) (SurfaceSpec, error) {
	return SurfaceSpec{}, fmt.Errorf("static request transport requires a completed owned manifest")
}
func (staticRequestProducer) DiscoverReadDependencies(ctx context.Context, _ SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	return nil, ctx.Err()
}
func (staticRequestProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	inputs, ok := spec.OwnedInputs.(staticRequestInputs)
	if !ok || inputs.Adapter != StaticRequestAdapter || !staticDocumentBasePath(inputs.BasePath) || (inputs.Kind != "initializer" && inputs.Kind != "bootstrap") {
		return SurfaceResponse{}, fmt.Errorf("static request transport requires typed projection inputs")
	}
	return SurfaceResponse{Completion: SurfaceCompleted, Status: 200, MediaType: staticRequestMediaType, Body: bytes.Clone(inputs.Body)}, nil
}
