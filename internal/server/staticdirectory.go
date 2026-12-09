package server

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

//go:embed staticdirectory.js
var staticDirectoryJavaScript []byte

type StaticDirectoryVariant struct {
	Group      string `json:"group"`
	DetailsAll bool   `json:"details_all"`
}

type StaticDirectoryRule struct {
	Path           string                   `json:"path"`
	Representation Representation           `json:"representation"`
	Variants       []StaticDirectoryVariant `json:"variants"`
}

type StaticDirectoryConfig struct {
	Version     int                   `json:"version"`
	BasePath    string                `json:"base_path"`
	Directories []StaticDirectoryRule `json:"directories"`
}

type StaticDirectoryProjection struct {
	Config  StaticDirectoryConfig
	Path    string
	Result  PrepareResult
	binding fragmentcache.OutputDigest
}

// The composition receipt binds the completed owner's exact output and config.
// Consumers can validate it without invoking the child renderer again.
func staticDirectoryProjectionBinding(projection StaticDirectoryProjection) (fragmentcache.OutputDigest, error) {
	if projection.Result.descriptor == nil || projection.Result.Completion != SurfaceCompleted {
		return "", fmt.Errorf("directory projection requires a completed owning descriptor")
	}
	data, err := json.Marshal(struct {
		Config     StaticDirectoryConfig
		Path       string
		Descriptor fragmentcache.Descriptor
		Status     int
		MediaType  string
		Headers    []fragmentcache.Header
		Body       fragmentcache.OutputDigest
	}{projection.Config, projection.Path, *projection.Result.descriptor, projection.Result.Status, projection.Result.MediaType, projection.Result.Headers, fragmentcache.DigestOutput(projection.Result.Body)})
	if err != nil {
		return "", err
	}
	return fragmentcache.DigestOutput(data), nil
}

// Only these native directory models retain all rows in their prepared DOM.
// Arbitrary record/detail pages cannot acquire a query-dropping alias.
func staticDirectoryPath(path string) bool {
	switch path {
	case "/terms", "/personas", "/flags", "/feature-themes", "/features", "/roadmap", "/deprecations", "/technical", "/technical/systems", "/technical/components", "/technical/erd":
		return true
	}
	return false
}

func BuildStaticDirectoryConfig(manifest StaticManifest, basePath string) (StaticDirectoryConfig, error) {
	if err := manifest.Validate(); err != nil {
		return StaticDirectoryConfig{}, err
	}
	if !staticDocumentBasePath(basePath) {
		return StaticDirectoryConfig{}, fmt.Errorf("directory controls require a canonical base directory")
	}
	config := StaticDirectoryConfig{Version: 1, BasePath: basePath, Directories: []StaticDirectoryRule{}}
	rules := map[string]*StaticDirectoryRule{}
	for _, route := range manifest.Routes {
		request, err := parseStaticSelector(route.Selector)
		if err != nil {
			return StaticDirectoryConfig{}, err
		}
		if shell, ok := request.CanonicalArgs.(PageShellArgs); ok {
			request = shell.Page
		}
		var variant StaticDirectoryVariant
		admit := false
		switch args := request.CanonicalArgs.(type) {
		case DirectoryPageArgs:
			admit = staticDirectoryPath(args.Path)
			variant.Group = args.Group
			if variant.Group == "all" {
				variant.Group = ""
			}
		case PlanPageArgs:
			// Use the native default checkbox/hidden-row variant; all rows remain.
			admit = args.Plan == "" && !args.ShowDelivered
		case ReviewPageArgs:
			admit = args.Review == "" && !args.ShowArchived
			variant.DetailsAll = args.DetailsAll
		}
		if !admit {
			continue
		}
		key := route.Request.Path + "\x00" + string(route.Request.Representation)
		rule := rules[key]
		if rule == nil {
			rule = &StaticDirectoryRule{Path: route.Request.Path, Representation: route.Request.Representation}
			rules[key] = rule
		}
		found := false
		for _, existing := range rule.Variants {
			found = found || existing == variant
		}
		if !found {
			rule.Variants = append(rule.Variants, variant)
		}
	}
	keys := make([]string, 0, len(rules))
	for key := range rules {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		rule := rules[key]
		sort.Slice(rule.Variants, func(i, j int) bool {
			if rule.Variants[i].Group != rule.Variants[j].Group {
				return rule.Variants[i].Group < rule.Variants[j].Group
			}
			return !rule.Variants[i].DetailsAll && rule.Variants[j].DetailsAll
		})
		config.Directories = append(config.Directories, *rule)
	}
	return config, nil
}

type staticDirectoryArgs struct{}

func (staticDirectoryArgs) canonicalSurfaceArgs() ([]byte, error) { return []byte("{}"), nil }

func (config StaticDirectoryConfig) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	encoded, err := json.Marshal(config)
	return []fragmentcache.InputValue{{Name: "native-directory-controls-v1", Value: encoded}}, err
}

type staticDirectoryProducer struct{}

func (staticDirectoryProducer) DescribeSurface(context.Context, CapturedViewContext, SurfaceRequest) (SurfaceSpec, error) {
	return SurfaceSpec{}, fmt.Errorf("directory controls require a validated completed manifest")
}
func (staticDirectoryProducer) DiscoverReadDependencies(ctx context.Context, _ SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	return nil, ctx.Err()
}
func (staticDirectoryProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	config, ok := spec.OwnedInputs.(StaticDirectoryConfig)
	if !ok {
		return SurfaceResponse{}, fmt.Errorf("directory controls require typed configuration")
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		return SurfaceResponse{}, err
	}
	body := append([]byte("globalThis.SagaStaticDirectories=("), staticDirectoryJavaScript...)
	body = append(body, []byte(")("+string(encoded)+");\n")...)
	return SurfaceResponse{Completion: SurfaceCompleted, Status: 200, MediaType: "text/javascript; charset=utf-8", Body: body}, nil
}

// This packages a native DOM adapter. It never alters native page descriptors,
// reads a source tree or writes implicitly; callers persist Result normally.
func (p SurfacePreparer) PrepareStaticDirectories(ctx context.Context, manifest StaticManifest, basePath string) (StaticDirectoryProjection, error) {
	config, err := BuildStaticDirectoryConfig(manifest, basePath)
	if err != nil {
		return StaticDirectoryProjection{}, err
	}
	request := SurfaceRequest{Kind: "static-directory-controls", Representation: RepresentationAsset, LogicalPath: "/_saga/static-directories/controls.js", CanonicalArgs: staticDirectoryArgs{}}
	renderer := fragmentcache.Renderer{ID: "static-directory-controls/native-filter-v1/" + staticDocumentHash(staticDirectoryJavaScript), FormatVersion: 1}
	spec, err := NewSurfaceSpec(request, config, renderer, nil)
	if err != nil {
		return StaticDirectoryProjection{}, err
	}
	p.Producer = staticDirectoryProducer{}
	result, err := p.PrepareSurface(ctx, spec)
	if err != nil {
		return StaticDirectoryProjection{}, err
	}
	publication := basePath + "_saga/static-directories/" + strings.TrimPrefix(string(result.OutputDigest), "sha256:") + ".js"
	projection := StaticDirectoryProjection{Config: config, Path: publication, Result: result}
	projection.binding, err = staticDirectoryProjectionBinding(projection)
	if err != nil {
		return StaticDirectoryProjection{}, err
	}
	return projection, nil
}
