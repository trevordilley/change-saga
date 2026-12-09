package server

// The htmx projection is packaging, never a second page renderer. Callers retain
// the native request projection and completed shell captures until this step.
import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"sort"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

//go:embed statichtmx_transport.js
var staticHTMXTransport []byte

const StaticHTMXAdapter = "static-htmx-v1"
const staticHTMXInitializer = "globalThis.__changeSagaStaticHTMX = %s;\n"
const staticHTMXNamespace = "_saga/static-htmx/"

// StaticHTMXShell can only be captured from an owned native page spec and its
// completed result. The input/output receipts bind the fact to an exact object.
type StaticHTMXShell struct {
	receipt []byte
	seal    fragmentcache.OutputDigest
}

type staticHTMXShellReceipt struct {
	Selector   string                   `json:"selector"`
	Descriptor fragmentcache.Descriptor `json:"descriptor"`
	Version    string                   `json:"version"`
}

func CaptureStaticHTMXShell(spec SurfaceSpec, result PrepareResult) (StaticHTMXShell, error) {
	inputs, ok := spec.OwnedInputs.(pageShellInputs)
	if !ok || spec.Kind != SurfacePageShell || validateStaticOwnedSpec(spec) != nil || !staticHTMXCompletedReceipt(result) {
		return StaticHTMXShell{}, fmt.Errorf("htmx shell requires an owned completed native page")
	}
	rebuilt, err := NewSurfaceSpec(spec.SurfaceRequest, inputs, spec.Renderer, spec.Dependencies)
	if err != nil || rebuilt.InputFingerprint != spec.InputFingerprint || rebuilt.canonicalRequest != spec.canonicalRequest || rebuilt.Surface != spec.Surface ||
		result.descriptor.Input != spec.InputFingerprint || result.descriptor.Surface != spec.Surface || result.descriptor.Renderer != spec.Renderer ||
		result.OutputDigest != fragmentcache.DigestOutput(result.Body) || result.descriptor.Output != result.OutputDigest {
		return StaticHTMXShell{}, fmt.Errorf("htmx shell differs from its native input/body receipt")
	}
	var shell PageShellData
	if err = json.Unmarshal(inputs.shell, &shell); err != nil {
		return StaticHTMXShell{}, err
	}
	receipt, err := json.Marshal(staticHTMXShellReceipt{Selector: spec.canonicalRequest, Descriptor: *result.descriptor, Version: shell.ShellVersion})
	if err != nil {
		return StaticHTMXShell{}, err
	}
	// Marshal detaches descriptor header/dependency slices. The preimage seal is
	// rechecked before packaging lookup, just like the native owned-input key.
	return StaticHTMXShell{receipt: receipt, seal: fragmentcache.DigestOutput(receipt)}, nil
}

// Status zero is the native descriptor's backwards-compatible HTTP 200.
// Receipt checks include metadata; matching bytes alone cannot authorize an
// unrelated body/status/media/header claim for immutable publication.
func staticHTMXCompletedReceipt(result PrepareResult) bool {
	d := result.descriptor
	if result.Completion != SurfaceCompleted || d == nil || d.Validate() != nil {
		return false
	}
	status, expected := result.Status, d.Status
	if status == 0 {
		status = 200
	}
	if expected == 0 {
		expected = 200
	}
	return status == expected && result.MediaType == d.ContentType && slices.Equal(result.Headers, d.Headers) &&
		result.OutputDigest == fragmentcache.DigestOutput(result.Body) && d.Output == result.OutputDigest
}

type StaticHTMXShellEntry struct {
	Key     string                     `json:"key"`
	Input   fragmentcache.InputKey     `json:"input"`
	Output  fragmentcache.OutputDigest `json:"output"`
	Version string                     `json:"version"`
}
type StaticHTMXConfig struct {
	Adapter  string                 `json:"adapter"`
	Requests StaticRequestConfig    `json:"requests"`
	Shells   []StaticHTMXShellEntry `json:"shells"`
}
type StaticHTMXProjection struct {
	Config      StaticHTMXConfig
	Initializer StaticRequestArtifact
	Bootstrap   StaticRequestArtifact
}

// PrepareStaticHTMX consumes an already prepared request projection. No source
// recapture or temporary cache owner is possible here. Persist both artifacts
// with the caller's ordinary EnsurePersist. Shell facts are required for every
// kept/replacement entry; a guessed current DOM version is not capture evidence.
func (p SurfacePreparer) PrepareStaticHTMX(ctx context.Context, requests StaticRequestProjection, shells []StaticHTMXShell) (StaticHTMXProjection, error) {
	if err := ctx.Err(); err != nil {
		return StaticHTMXProjection{}, err
	}
	encoded, err := json.Marshal(requests.Config)
	if err != nil {
		return StaticHTMXProjection{}, err
	}
	if requests.Config.Adapter != StaticRequestAdapter || !staticDocumentBasePath(requests.Config.BasePath) ||
		!bytes.Equal(requests.Initializer.Result.Body, []byte(fmt.Sprintf(staticRequestInitializer, encoded))) ||
		!bytes.Equal(requests.Bootstrap.Result.Body, staticRequestTransport) {
		return StaticHTMXProjection{}, fmt.Errorf("htmx requires the completed native request projection")
	}
	for _, artifact := range []StaticRequestArtifact{requests.Initializer, requests.Bootstrap} {
		r := artifact.Result
		if !staticHTMXCompletedReceipt(r) {
			return StaticHTMXProjection{}, fmt.Errorf("htmx requires completed request artifact receipts")
		}
		kind := "initializer"
		if artifact.Path == requests.Bootstrap.Path {
			kind = "bootstrap"
		}
		body := r.Body
		spec, err := NewSurfaceSpec(SurfaceRequest{Kind: "static-request-projection", Representation: RepresentationAsset, LogicalPath: artifact.Path, CanonicalArgs: staticRequestArgs{Kind: kind}}, staticRequestInputs{Adapter: StaticRequestAdapter, BasePath: requests.Config.BasePath, Kind: kind, Body: bytes.Clone(body)}, staticRequestRenderer(), nil)
		if err != nil || spec.InputFingerprint != r.descriptor.Input || spec.Surface != r.descriptor.Surface || spec.Renderer != r.descriptor.Renderer {
			return StaticHTMXProjection{}, fmt.Errorf("htmx request artifact differs from its owned input receipt")
		}
	}
	facts := map[string]staticHTMXShellReceipt{}
	factData := map[string][]byte{}
	for _, shell := range shells {
		if len(shell.receipt) == 0 || fragmentcache.DigestOutput(shell.receipt) != shell.seal {
			return StaticHTMXProjection{}, fmt.Errorf("edited or missing captured htmx shell receipt")
		}
		var fact staticHTMXShellReceipt
		if err := json.Unmarshal(shell.receipt, &fact); err != nil || fact.Selector == "" || fact.Descriptor.Validate() != nil {
			return StaticHTMXProjection{}, fmt.Errorf("invalid captured htmx shell receipt")
		}
		if prior, exists := factData[fact.Selector]; exists && !bytes.Equal(prior, shell.receipt) {
			return StaticHTMXProjection{}, fmt.Errorf("conflicting htmx shell facts")
		}
		facts[fact.Selector], factData[fact.Selector] = fact, shell.receipt
	}
	shellVersions := map[string]string{}
	config := StaticHTMXConfig{Adapter: StaticHTMXAdapter, Requests: requests.Config, Shells: []StaticHTMXShellEntry{}}
	for _, entry := range config.Requests.Entries {
		if entry.Request.Representation != RepresentationHXKeptShell && entry.Request.Representation != RepresentationHXReplacementShell {
			continue
		}
		fact, ok := facts[entry.Selector]
		capturedDescriptor, _ := json.Marshal(fact.Descriptor)
		requestedDescriptor, _ := json.Marshal(entry.Descriptor)
		if !ok || fact.Descriptor.Input != entry.ExpectedInput || !bytes.Equal(capturedDescriptor, requestedDescriptor) || entry.Request.Representation == RepresentationHXKeptShell && fact.Version == "" {
			return StaticHTMXProjection{}, fmt.Errorf("missing exact captured htmx shell for %s", entry.Key)
		}
		variant := entry.Request
		variant.Representation = RepresentationHX
		variantKey, err := variant.Key()
		if err != nil {
			return StaticHTMXProjection{}, err
		}
		if prior, exists := shellVersions[variantKey]; exists && prior != fact.Version {
			return StaticHTMXProjection{}, fmt.Errorf("conflicting htmx shell variant versions")
		}
		shellVersions[variantKey] = fact.Version
		config.Shells = append(config.Shells, StaticHTMXShellEntry{entry.Key, fact.Descriptor.Input, fact.Descriptor.Output, fact.Version})
	}
	sort.Slice(config.Shells, func(i, j int) bool { return config.Shells[i].Key < config.Shells[j].Key })
	encoded, err = json.Marshal(config)
	if err != nil {
		return StaticHTMXProjection{}, err
	}
	// Detach nested request receipts before constructing any lookup preimage.
	if err = json.Unmarshal(encoded, &config); err != nil {
		return StaticHTMXProjection{}, err
	}
	p.Producer = staticHTMXProducer{}
	prepare := func(kind string, body []byte) (StaticRequestArtifact, error) {
		path := config.Requests.BasePath + staticHTMXNamespace + string(fragmentcache.DigestOutput(body))[7:] + "." + kind + ".js"
		inputs := staticHTMXInputs{StaticHTMXAdapter, config.Requests.BasePath, kind, bytes.Clone(body)}
		spec, err := NewSurfaceSpec(SurfaceRequest{Kind: "static-htmx-projection", Representation: RepresentationAsset, LogicalPath: path, CanonicalArgs: staticRequestArgs{Kind: kind}}, inputs, staticHTMXRenderer(), nil)
		if err != nil {
			return StaticRequestArtifact{}, err
		}
		result, err := p.PrepareSurface(ctx, spec)
		return StaticRequestArtifact{Path: path, Result: result}, err
	}
	initializer, err := prepare("initializer", []byte(fmt.Sprintf(staticHTMXInitializer, encoded)))
	if err != nil {
		return StaticHTMXProjection{}, err
	}
	bootstrap, err := prepare("bootstrap", staticHTMXTransport)
	if err != nil {
		return StaticHTMXProjection{}, err
	}
	if err = ctx.Err(); err != nil {
		return StaticHTMXProjection{}, err
	}
	return StaticHTMXProjection{config, initializer, bootstrap}, nil
}

type staticHTMXInputs struct {
	Adapter, BasePath, Kind string
	Body                    []byte
}

func (i staticHTMXInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	data, err := json.Marshal(i)
	return []fragmentcache.InputValue{{Name: "static-htmx-projection", Value: data}}, err
}
func staticHTMXRenderer() fragmentcache.Renderer {
	code := append(bytes.Clone(staticHTMXTransport), []byte("\x00"+StaticHTMXAdapter+"\x00"+staticHTMXInitializer+"\x00"+staticRequestMediaType)...)
	return fragmentcache.Renderer{ID: "static-htmx/" + StaticHTMXAdapter + "/" + string(fragmentcache.DigestOutput(code))[7:], FormatVersion: 1}
}

type staticHTMXProducer struct{}

func (staticHTMXProducer) DescribeSurface(context.Context, CapturedViewContext, SurfaceRequest) (SurfaceSpec, error) {
	return SurfaceSpec{}, fmt.Errorf("htmx requires a completed native request projection")
}
func (staticHTMXProducer) DiscoverReadDependencies(ctx context.Context, _ SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	return nil, ctx.Err()
}
func (staticHTMXProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	inputs, ok := spec.OwnedInputs.(staticHTMXInputs)
	if !ok || inputs.Adapter != StaticHTMXAdapter || !staticDocumentBasePath(inputs.BasePath) || (inputs.Kind != "initializer" && inputs.Kind != "bootstrap") {
		return SurfaceResponse{}, fmt.Errorf("htmx requires owned typed adapter inputs")
	}
	return SurfaceResponse{Completion: SurfaceCompleted, Status: 200, MediaType: staticRequestMediaType, Body: bytes.Clone(inputs.Body)}, nil
}
