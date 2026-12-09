package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/theme"
)

const (
	SurfaceAsset  SurfaceKind = "native-asset"
	SurfaceVisual SurfaceKind = "native-visual"
)

// AssetContentClass is an inventory decision, not permission to serve authored
// documents from a headerless same-origin host. Active files require the later
// isolated-document transport. No bytes are mirrored for external links.
type AssetContentClass string

const (
	AssetNative  AssetContentClass = "native"
	AssetPassive AssetContentClass = "authored-passive"
	AssetActive  AssetContentClass = "authored-active"
)

// AssetProvenance identifies the actual native producer/storage origin. It is
// independent of MIME: authored SVG and a freshly generated native SVG do not
// acquire the same publication authority merely by sharing a content type.
type AssetProvenance string

const (
	AssetNativeShell         AssetProvenance = "native-shell"
	AssetNativeTheme         AssetProvenance = "native-theme"
	AssetNativeFont          AssetProvenance = "native-font"
	AssetNativeRenderer      AssetProvenance = "native-renderer"
	AssetAuthoredFragment    AssetProvenance = "authored-fragment"
	AssetAuthoredSlide       AssetProvenance = "authored-slide"
	AssetHTMLPrototype       AssetProvenance = "authored-html-prototype"
	AssetRepositoryPrototype AssetProvenance = "pinned-repository-prototype"
	AssetInventoryVisual     AssetProvenance = "authored-inventory-visual"
	AssetDiagramSource       AssetProvenance = "authored-diagram-source"
)

// AssetMetadata survives catalog traversal, preparation, cache hits and durable
// preparation. Raw active bytes always retain their authored classification.
type AssetMetadata struct {
	Class       AssetContentClass   `json:"class"`
	Provenance  AssetProvenance     `json:"provenance"`
	Selection   AssetArgs           `json:"selection"`
	Source      AssetSourceIdentity `json:"source"`
	ResourceURL string              `json:"resource_url,omitempty"`
}

type assetMetadataProvider interface {
	assetSurfaceMetadata(SurfaceRequest) *AssetMetadata
}

type AssetArgs struct {
	Package string `json:"package"`
	File    string `json:"file"`
	Scheme  string `json:"scheme,omitempty"`
}

func (a AssetArgs) canonicalSurfaceArgs() ([]byte, error) {
	if strings.TrimSpace(a.Package) == "" || strings.TrimSpace(a.Package) != a.Package || strings.ContainsAny(a.Package, "\x00\r\n") || !validAssetRelative(a.File) {
		return nil, fmt.Errorf("asset requires an exact package and safe relative file")
	}
	if a.Scheme != "" && a.Scheme != "light" && a.Scheme != "dark" {
		return nil, fmt.Errorf("invalid asset scheme %q", a.Scheme)
	}
	return json.Marshal(a)
}

// AssetSourceIdentity records byte-affecting authored pins, never resolver or
// temporary checkout locations. Native assets have no repository pin.
type AssetSourceIdentity struct {
	RepositoryKind fragmentcache.NamespaceKind `json:"repository_kind,omitempty"`
	Repository     string                      `json:"repository,omitempty"`
	Commit         string                      `json:"commit,omitempty"`
	Object         string                      `json:"object,omitempty"`
	Path           string                      `json:"path,omitempty"`
	Digest         string                      `json:"digest,omitempty"`
}

type AssetSurfaceInputs struct {
	Provenance      AssetProvenance                     `json:"provenance"`
	ResourceURL     string                              `json:"resource_url,omitempty"`
	Headers         []fragmentcache.Header              `json:"headers,omitempty"`
	InventoryVisual *requirements.InventoryVisualInputs `json:"inventory_visual,omitempty"`
	Bytes           []byte                              `json:"bytes"`
	MediaType       string                              `json:"media_type"`
	Class           AssetContentClass                   `json:"class"`
	Source          AssetSourceIdentity                 `json:"source"`
	ThemeSource     []byte                              `json:"theme_source,omitempty"`
	FontDigests     []string                            `json:"font_digests,omitempty"`
	Theme           *theme.File                         `json:"theme,omitempty"`
	ApplySlideTheme bool                                `json:"apply_slide_theme,omitempty"`
	ThemeStylesheet bool                                `json:"theme_stylesheet,omitempty"`
	Composition     *diagram.CompositionInputs          `json:"composition,omitempty"`
	Options         diagram.Options                     `json:"options"`
	Dependencies    []SurfaceRequest                    `json:"-"`
}

func (i AssetSurfaceInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	switch i.Provenance {
	case AssetNativeShell, AssetNativeTheme, AssetNativeFont, AssetNativeRenderer:
		if i.Class != AssetNative {
			return nil, fmt.Errorf("native producer requires native asset classification")
		}
	case AssetAuthoredFragment, AssetAuthoredSlide, AssetHTMLPrototype, AssetRepositoryPrototype, AssetInventoryVisual, AssetDiagramSource:
		if i.Class != AssetActive && i.Class != AssetPassive {
			return nil, fmt.Errorf("authored asset requires explicit authored classification")
		}
	default:
		return nil, fmt.Errorf("asset requires explicit native/authored provenance")
	}
	if err := fragmentcache.ValidateResponseMetadata(200, i.Headers, true); err != nil {
		return nil, err
	}
	data, err := json.Marshal(i)
	return []fragmentcache.InputValue{{Name: "native-asset-inputs", Value: data}}, err
}

func (i AssetSurfaceInputs) assetSurfaceMetadata(request SurfaceRequest) *AssetMetadata {
	args, ok := request.CanonicalArgs.(AssetArgs)
	if !ok {
		return nil
	}
	return &AssetMetadata{Class: i.Class, Provenance: i.Provenance, Selection: args, Source: i.Source, ResourceURL: i.ResourceURL}
}

type CapturedAsset struct {
	Request SurfaceRequest
	Inputs  AssetSurfaceInputs
	// ResourceURL is the canonical escaped native resource URL. Generated
	// inline visuals have a logical identity, not a new live route.
	ResourceURL string
}

type ExternalAssetLink struct {
	Target, Revision, URL, EmbedURL string
	Allowlist                       *prototypes.ProviderAllowlist
}

// AssetInventory is finite and completely owned. Capture must finish inside a
// selected callback; describe, cache lookup and render can run after it closes.
// Asset bodies are source bytes, never a claimed safe static deployment.
type AssetInventory struct {
	// FontPackages are containment roots emitted by the owning native capture.
	FontPackages  map[string]StaticFontPackage
	Assets        []CapturedAsset
	ExternalLinks []ExternalAssetLink
}

type AssetSurfaceProducer struct{ Inventory *AssetInventory }

var _ SurfaceProducer = AssetSurfaceProducer{}
var _ ReadSurfaceCatalog = AssetSurfaceProducer{}

func assetRenderer() fragmentcache.Renderer {
	return fragmentcache.Renderer{ID: "native-assets/" + rendererIdentity + "/" + diagram.Renderer, FormatVersion: 1}
}

func (p AssetSurfaceProducer) DescribeSurface(ctx context.Context, _ CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	if p.Inventory == nil {
		return SurfaceSpec{}, fmt.Errorf("asset producer requires captured inventory")
	}
	if request.Kind != SurfaceAsset && request.Kind != SurfaceVisual || request.Representation != RepresentationAsset {
		return SurfaceSpec{}, fmt.Errorf("unsupported asset representation")
	}
	if _, ok := request.CanonicalArgs.(AssetArgs); !ok {
		return SurfaceSpec{}, fmt.Errorf("asset requires typed args")
	}
	key, err := request.canonical()
	if err != nil {
		return SurfaceSpec{}, err
	}
	for _, asset := range p.Inventory.Assets {
		if err := ctx.Err(); err != nil {
			return SurfaceSpec{}, err
		}
		candidate, err := asset.Request.canonical()
		if err != nil {
			return SurfaceSpec{}, err
		}
		if string(candidate) != string(key) {
			continue
		}
		// Deep detach so mutation of the inventory cannot change a described spec.
		data, err := json.Marshal(asset.Inputs)
		if err != nil {
			return SurfaceSpec{}, err
		}
		var inputs AssetSurfaceInputs
		if err := json.Unmarshal(data, &inputs); err != nil {
			return SurfaceSpec{}, err
		}
		deps := append([]SurfaceRequest{}, asset.Inputs.Dependencies...)
		return NewSurfaceSpec(request, inputs, assetRenderer(), deps)
	}
	return SurfaceSpec{}, fmt.Errorf("required asset %s (%s) is absent from captured inventory", request.LogicalPath, string(key))
}

func (p AssetSurfaceProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	inputs, ok := spec.OwnedInputs.(AssetSurfaceInputs)
	args, typed := spec.CanonicalArgs.(AssetArgs)
	if !ok || !typed || spec.Kind != SurfaceAsset && spec.Kind != SurfaceVisual {
		return SurfaceResponse{}, fmt.Errorf("invalid captured asset inputs")
	}
	if inputs.InventoryVisual != nil {
		if err := inputs.InventoryVisual.ValidateRendered(); err != nil {
			return SurfaceResponse{}, err
		}
	}
	data := append([]byte{}, inputs.Bytes...)
	if inputs.InventoryVisual != nil {
		data = append([]byte{}, inputs.InventoryVisual.Bytes...)
	}
	if inputs.Composition != nil {
		composition, err := inputs.Composition.Resolve()
		if err != nil {
			return SurfaceResponse{}, err
		}
		data, err = composition.Render(inputs.Options)
		if err != nil {
			return SurfaceResponse{}, err
		}
	}
	if inputs.ThemeStylesheet {
		data = []byte(inputs.Theme.OverrideCSS())
	}
	if inputs.ApplySlideTheme {
		data = injectSlideStyle(data, inputs.MediaType, slideVisualStyle(args.Scheme, inputs.Theme))
	}
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	return SurfaceResponse{Completion: SurfaceCompleted, Body: data, MediaType: inputs.MediaType, Status: 200, Headers: append([]fragmentcache.Header(nil), inputs.Headers...)}, nil
}

func (p AssetSurfaceProducer) DiscoverReadDependencies(ctx context.Context, _ SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	// All finite logical dependencies are described from the captured package,
	// including files that no browser request or CSS parser happened to observe.
	return []SurfaceRequest{}, ctx.Err()
}
func (p AssetSurfaceProducer) EnumerateReadSurfaces(ctx context.Context, _ CapturedViewContext, yield func(CatalogSurface) error) error {
	if p.Inventory == nil {
		return fmt.Errorf("asset catalog requires captured inventory")
	}
	for _, asset := range p.Inventory.Assets {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := yield(CatalogSurface{Request: asset.Request, Use: ReadSurfaceUtility, Asset: asset.Inputs.assetSurfaceMetadata(asset.Request)}); err != nil {
			return err
		}
	}
	// Theme previews and /api/runtime are diagnostic and deliberately omitted.
	// runtime-stop is a mutation and is never an asset/read surface.
	return nil
}
