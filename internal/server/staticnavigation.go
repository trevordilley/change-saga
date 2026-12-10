package server

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

//go:embed staticnavigation.js
var staticNavigationJavaScript []byte

const StaticNavigationAdapter = "static-navigation-v1"
const staticNavigationNamespace = "_saga/static-navigation/"
const staticNavigationInitializer = "globalThis.__changeSagaStaticNavigation = %s;\n"

type StaticNavigationOptions struct {
	// LauncherPath is a separate trusted packaging page, never a raw native
	// object URL. Entry stubs and htmx fallbacks carry entry-v3's handoff here.
	LauncherPath string
	Directory    *StaticDirectoryProjection
	Packages     *StaticPackageProjection
	// HostedProvider is verified against the captured request config before use.
	HostedProvider *StaticRequestArtifact
	// NativeHTML and NativeFonts are optional completed native results, bound
	// to the request catalog before lookup. They authorize exact inline-style
	// delivery adaptations; native bodies and descriptors remain unchanged.
	NativeHTML  []PrepareResult
	NativeFonts []PrepareResult
}
type StaticNavigationConfig struct {
	Adapter   string                     `json:"adapter"`
	BasePath  string                     `json:"base_path"`
	Launcher  string                     `json:"launcher"`
	Resources []StaticNavigationResource `json:"resources,omitempty"`
	Styles    []StaticNavigationStyle    `json:"styles,omitempty"`
}
type StaticNavigationProjection struct {
	Config      StaticNavigationConfig
	Initializer StaticRequestArtifact
	Bootstrap   StaticRequestArtifact
	Launcher    StaticRequestArtifact
}

// PrepareStaticNavigation consumes only completed prerequisite projections.
// The launcher verifies and adopts the unchanged native full document at run
// time. Package navigation owns writing these artifacts and routing the entry
// callback to Launcher.Path; active authored documents retain their own adapter.
func (p SurfacePreparer) PrepareStaticNavigation(ctx context.Context, requests StaticRequestProjection, htmx StaticHTMXProjection, options StaticNavigationOptions) (StaticNavigationProjection, error) {
	if err := ctx.Err(); err != nil {
		return StaticNavigationProjection{}, err
	}
	base := requests.Config.BasePath
	if !staticDocumentBasePath(base) || requests.Config.Adapter != StaticRequestAdapter || htmx.Config.Adapter != StaticHTMXAdapter {
		return StaticNavigationProjection{}, fmt.Errorf("navigation requires completed request/htmx projections")
	}
	data, err := json.Marshal(requests.Config)
	if err != nil {
		return StaticNavigationProjection{}, err
	}
	hdata, err := json.Marshal(htmx.Config.Requests)
	if err != nil || !bytes.Equal(data, hdata) {
		return StaticNavigationProjection{}, fmt.Errorf("navigation request/htmx projections differ")
	}
	// Rebuild each original owned-input receipt before any packaging lookup.
	for _, item := range []struct {
		artifact StaticRequestArtifact
		kind     string
		body     []byte
	}{
		{requests.Initializer, "initializer", []byte(fmt.Sprintf(staticRequestInitializer, data))},
		{requests.Bootstrap, "bootstrap", staticRequestTransport},
	} {
		spec, e := NewSurfaceSpec(SurfaceRequest{Kind: "static-request-projection", Representation: RepresentationAsset, LogicalPath: item.artifact.Path, CanonicalArgs: staticRequestArgs{Kind: item.kind}}, staticRequestInputs{Adapter: StaticRequestAdapter, BasePath: base, Kind: item.kind, Body: bytes.Clone(item.body)}, staticRequestRenderer(), nil)
		if e != nil || !staticNavigationReceipt(item.artifact.Result, spec, item.body) {
			return StaticNavigationProjection{}, fmt.Errorf("navigation requires exact owned completed request %s", item.kind)
		}
	}
	data, err = json.Marshal(htmx.Config)
	if err != nil {
		return StaticNavigationProjection{}, err
	}
	for _, item := range []struct {
		artifact StaticRequestArtifact
		kind     string
		body     []byte
	}{
		{htmx.Initializer, "initializer", []byte(fmt.Sprintf(staticHTMXInitializer, data))},
		{htmx.Bootstrap, "bootstrap", staticHTMXTransport},
	} {
		spec, e := NewSurfaceSpec(SurfaceRequest{Kind: "static-htmx-projection", Representation: RepresentationAsset, LogicalPath: item.artifact.Path, CanonicalArgs: staticRequestArgs{Kind: item.kind}}, staticHTMXInputs{StaticHTMXAdapter, base, item.kind, bytes.Clone(item.body)}, staticHTMXRenderer(), nil)
		if e != nil || !staticNavigationReceipt(item.artifact.Result, spec, item.body) {
			return StaticNavigationProjection{}, fmt.Errorf("navigation requires exact owned completed htmx %s", item.kind)
		}
	}
	scripts := []string{}
	if requests.Config.Hosted != nil {
		provider := options.HostedProvider
		if provider == nil || !sharedHostedProviderReceipt(base, *provider) {
			return StaticNavigationProjection{}, fmt.Errorf("hosted navigation requires owned provider bootstrap")
		}
		scripts = append(scripts, provider.Path)
	} else if options.HostedProvider != nil {
		return StaticNavigationProjection{}, fmt.Errorf("hosted provider requires explicit captured context")
	}
	scripts = append(scripts, requests.Initializer.Path, requests.Bootstrap.Path)
	if directory := options.Directory; directory != nil {
		if directory.Config.BasePath != base {
			return StaticNavigationProjection{}, fmt.Errorf("navigation directory prefix differs")
		}
		request := SurfaceRequest{Kind: "static-directory-controls", Representation: RepresentationAsset, LogicalPath: "/_saga/static-directories/controls.js", CanonicalArgs: staticDirectoryArgs{}}
		renderer := fragmentcache.Renderer{ID: "static-directory-controls/native-filter-v1/" + staticDocumentHash(staticDirectoryJavaScript), FormatVersion: 1}
		spec, e := NewSurfaceSpec(request, directory.Config, renderer, nil)
		binding, re := staticDirectoryProjectionBinding(*directory)
		expectedPath := base + "_saga/static-directories/" + strings.TrimPrefix(string(directory.Result.OutputDigest), "sha256:") + ".js"
		if e != nil || re != nil || binding != directory.binding || directory.Path != expectedPath || !staticNavigationReceipt(directory.Result, spec, directory.Result.Body) {
			return StaticNavigationProjection{}, fmt.Errorf("navigation requires exact completed directory projection")
		}
		scripts = append(scripts, directory.Path)
	}
	launcher := options.LauncherPath
	if launcher == "" {
		launcher = base + staticNavigationNamespace + "index.html"
	}
	if !staticDocumentPath(launcher) || !strings.HasPrefix(launcher, base+staticNavigationNamespace) || !strings.HasSuffix(launcher, ".html") {
		return StaticNavigationProjection{}, fmt.Errorf("navigation launcher must occupy its separate packaging namespace")
	}
	resources, err := staticNavigationPackageResources(requests.Config, options.Packages)
	if err != nil {
		return StaticNavigationProjection{}, err
	}
	config := StaticNavigationConfig{Adapter: StaticNavigationAdapter, BasePath: base, Launcher: launcher, Resources: resources}
	config.Styles, err = staticNavigationStyles(requests.Config, resources, options.Packages, options.NativeHTML, options.NativeFonts)
	if err != nil {
		return StaticNavigationProjection{}, err
	}
	data, err = json.Marshal(config)
	if err != nil {
		return StaticNavigationProjection{}, err
	}
	p.Producer = staticNavigationProducer{}
	prepare := func(kind, path string, body []byte) (StaticRequestArtifact, error) {
		if path == "" {
			path = base + staticNavigationNamespace + staticDocumentHash(body) + "." + kind + ".js"
		}
		spec, e := NewSurfaceSpec(SurfaceRequest{Kind: "static-navigation-projection", Representation: RepresentationAsset, LogicalPath: path, CanonicalArgs: staticRequestArgs{Kind: kind}}, staticNavigationInputs{StaticNavigationAdapter, base, kind, bytes.Clone(body)}, staticNavigationRenderer(), nil)
		if e != nil {
			return StaticRequestArtifact{}, e
		}
		result, e := p.PrepareSurface(ctx, spec)
		return StaticRequestArtifact{Path: path, Result: result}, e
	}
	initializer, err := prepare("initializer", "", []byte(fmt.Sprintf(staticNavigationInitializer, data)))
	if err != nil {
		return StaticNavigationProjection{}, err
	}
	bootstrap, err := prepare("bootstrap", "", staticNavigationJavaScript)
	if err != nil {
		return StaticNavigationProjection{}, err
	}
	scripts = append(scripts, initializer.Path, bootstrap.Path, htmx.Initializer.Path, htmx.Bootstrap.Path)
	var body bytes.Buffer
	if err = staticNavigationLauncherTemplate.Execute(&body, scripts); err != nil {
		return StaticNavigationProjection{}, err
	}
	page, err := prepare("launcher", launcher, body.Bytes())
	if err != nil {
		return StaticNavigationProjection{}, err
	}
	if err = ctx.Err(); err != nil {
		return StaticNavigationProjection{}, err
	}
	return StaticNavigationProjection{config, initializer, bootstrap, page}, nil
}

func staticNavigationReceipt(result PrepareResult, spec SurfaceSpec, body []byte) bool {
	return staticHTMXCompletedReceipt(result) && result.Status == 200 && result.MediaType == staticRequestMediaType && len(result.Headers) == 0 && len(result.descriptor.Dependencies) == 0 && len(result.Dependencies) == 0 && bytes.Equal(result.Body, body) && result.descriptor.Input == spec.InputFingerprint && result.descriptor.Surface == spec.Surface && result.descriptor.Renderer == spec.Renderer
}

const staticNavigationLauncherHTML = `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Opening prepared Saga</title>{{range .}}<script src="{{.}}" defer></script>{{end}}</head><body><p role="status">Opening prepared Saga…</p></body></html>`

var staticNavigationLauncherTemplate = template.Must(template.New("native-launcher").Parse(staticNavigationLauncherHTML))

type staticNavigationInputs struct {
	Adapter, BasePath, Kind string
	Body                    []byte
}

func (i staticNavigationInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	data, err := json.Marshal(i)
	return []fragmentcache.InputValue{{Name: "static-navigation-projection", Value: data}}, err
}
func staticNavigationRenderer() fragmentcache.Renderer {
	code := append(bytes.Clone(staticNavigationJavaScript), []byte("\x00"+StaticNavigationAdapter+"\x00"+staticNavigationInitializer+"\x00"+staticNavigationLauncherHTML+"\x00"+staticRequestMediaType+"\x00text/html; charset=utf-8\x00200")...)
	return fragmentcache.Renderer{ID: "static-navigation/" + StaticNavigationAdapter + "/" + staticDocumentHash(code), FormatVersion: 1}
}

type staticNavigationProducer struct{}

func (staticNavigationProducer) DescribeSurface(context.Context, CapturedViewContext, SurfaceRequest) (SurfaceSpec, error) {
	return SurfaceSpec{}, fmt.Errorf("navigation requires completed prerequisite projections")
}
func (staticNavigationProducer) DiscoverReadDependencies(ctx context.Context, _ SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	return nil, ctx.Err()
}
func (staticNavigationProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	inputs, ok := spec.OwnedInputs.(staticNavigationInputs)
	if !ok || inputs.Adapter != StaticNavigationAdapter || !staticDocumentBasePath(inputs.BasePath) || inputs.Kind != "initializer" && inputs.Kind != "bootstrap" && inputs.Kind != "launcher" {
		return SurfaceResponse{}, fmt.Errorf("navigation requires owned typed projection inputs")
	}
	media := staticRequestMediaType
	if inputs.Kind == "launcher" {
		media = "text/html; charset=utf-8"
	}
	return SurfaceResponse{Completion: SurfaceCompleted, Status: 200, MediaType: media, Body: bytes.Clone(inputs.Body)}, nil
}
