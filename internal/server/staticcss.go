package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"mime"
	"net/url"
	"path"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// StaticFontPackage declares the selected native package's canonical escaped
// root URL before BasePath. It is a containment boundary, never a file locator.
type StaticFontPackage struct {
	Package string `json:"package"`
	RootURL string `json:"root_url"`
}
type StaticFontOptions struct {
	BasePath string
	Packages []StaticFontPackage
}
type StaticFontProjection struct{ Resources []StaticFontResource }

// StaticFontResource is a packaging receipt, never an AssetMetadata replacement.
// ResourceURL retains the exact captured native alias alongside Source.
// Internal check-only inputs without ResourceURL never create a projection.
type StaticFontResource struct {
	Source            AssetArgs
	ResourceURL       string
	Path              string
	Result            PrepareResult
	source            AssetMetadata
	sourceOutput      fragmentcache.OutputDigest
	sourceInput       fragmentcache.InputKey
	sourceSurface     fragmentcache.Surface
	projectionInput   fragmentcache.InputKey
	projectionPath    string
	projectionOutput  fragmentcache.OutputDigest
	projectionSurface fragmentcache.Surface
}
type staticFontDependency struct {
	Asset     AssetMetadata `json:"asset"`
	Bytes     []byte        `json:"bytes"`
	MediaType string        `json:"media_type"`
}
type staticFontInputs struct {
	Source      AssetMetadata          `json:"source"`
	Bytes       []byte                 `json:"bytes"`
	MediaType   string                 `json:"media_type"`
	BasePath    string                 `json:"base_path"`
	PackageRoot string                 `json:"package_root"`
	Fonts       []staticFontDependency `json:"fonts"`
}

func (i staticFontInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	data, err := json.Marshal(i)
	return []fragmentcache.InputValue{{Name: "static-font-projection", Value: data}}, err
}

type staticFontArgs struct {
	Source AssetArgs `json:"source"`
}

func (a staticFontArgs) canonicalSurfaceArgs() ([]byte, error) {
	if _, err := a.Source.canonicalSurfaceArgs(); err != nil {
		return nil, err
	}
	return json.Marshal(a)
}
func staticFontRenderer() fragmentcache.Renderer {
	// This output contract depends on the token/style adapter, not page chrome
	// or a whole-build Git identity. Bump explicitly for byte-affecting changes.
	return fragmentcache.Renderer{ID: "static-fonts/css-url-svg-style/2", FormatVersion: 1}
}

// PrepareStaticFonts captures every selected CSS/SVG and actual used font before
// any projection cache lookup. The complete native inventory may be supplied:
// URL-less implementation/check entries are validated, then kept internal.
// It uses this preparer's normal original-owner
// store; callers persist Results explicitly through EnsurePersist. No filesystem
// reads, remote fetches, import traversal or native cache mutations occur here.
func (p SurfacePreparer) PrepareStaticFonts(ctx context.Context, completed []PrepareResult, options StaticFontOptions) (StaticFontProjection, error) {
	if err := ctx.Err(); err != nil {
		return StaticFontProjection{}, err
	}
	if !staticDocumentBasePath(options.BasePath) {
		return StaticFontProjection{}, fmt.Errorf("font projection requires canonical base directory")
	}
	roots := map[string]string{}
	for _, pkg := range options.Packages {
		if pkg.Package == "" || !staticDocumentBasePath(pkg.RootURL) || pkg.RootURL == "/" {
			return StaticFontProjection{}, fmt.Errorf("font package requires explicit contained root")
		}
		if _, ok := roots[pkg.Package]; ok {
			return StaticFontProjection{}, fmt.Errorf("duplicate font package %s", pkg.Package)
		}
		roots[pkg.Package] = pkg.RootURL
	}
	assets := map[string]PrepareResult{}
	byURL := map[string][]PrepareResult{}
	for _, result := range completed {
		if err := ctx.Err(); err != nil {
			return StaticFontProjection{}, err
		}
		if err := validateStaticDocumentAsset(result); err != nil {
			return StaticFontProjection{}, err
		}
		metadata := *result.Asset
		result.Asset = &metadata
		result.Body = bytes.Clone(result.Body)
		// AssetArgs can have legitimate short/hashed native URL aliases. Only
		// the exact completed canonical native request is a duplicate.
		identity := result.descriptor.Surface.Target
		if _, ok := assets[identity]; ok {
			return StaticFontProjection{}, fmt.Errorf("duplicate completed native font input request %s", identity)
		}
		assets[identity] = result
		if metadata.ResourceURL != "" {
			if !staticDocumentPath(metadata.ResourceURL) {
				return StaticFontProjection{}, fmt.Errorf("invalid font input URL")
			}
			byURL[metadata.ResourceURL] = append(byURL[metadata.ResourceURL], result)
		}
	}
	keys := []string{}
	for key := range assets {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	projection := StaticFontProjection{Resources: []StaticFontResource{}}
	projector := p
	projector.Producer = staticFontProducer{}
	for _, identity := range keys {
		source := assets[identity]
		key := source.Asset.Selection
		media, _, err := mime.ParseMediaType(source.MediaType)
		if err != nil {
			return StaticFontProjection{}, err
		}
		if media != "text/css" && media != "image/svg+xml" {
			continue
		}
		// A generated implementation/check identity is not a GET resource or a
		// publication gap. Trusted inline visuals already use host fonts.
		if source.Asset.ResourceURL == "" {
			continue
		}
		// Native trusted page chrome styles retain their normal asset contract.
		if media == "text/css" && source.Asset.Class == AssetNative {
			continue
		}
		root := roots[key.Package]
		if source.Asset.Class != AssetNative && root == "" {
			return StaticFontProjection{}, fmt.Errorf("stylesheet/SVG package %s lacks containment root", key.Package)
		}
		if source.Asset.ResourceURL != "" && root != "" && !strings.HasPrefix(source.Asset.ResourceURL, root) {
			return StaticFontProjection{}, fmt.Errorf("stylesheet/SVG URL escapes selected package root")
		}
		inputs := staticFontInputs{Source: *source.Asset, Bytes: bytes.Clone(source.Body), MediaType: source.MediaType, BasePath: options.BasePath, PackageRoot: root, Fonts: []staticFontDependency{}}
		used := map[string]bool{}
		replace := func(value string) (string, error) {
			font, ok, err := staticFontResolve(value, inputs, byURL)
			if err != nil || !ok {
				return value, err
			}
			fontIdentity := font.descriptor.Surface.Target
			if !used[fontIdentity] {
				used[fontIdentity] = true
				inputs.Fonts = append(inputs.Fonts, staticFontDependency{Asset: *font.Asset, Bytes: bytes.Clone(font.Body), MediaType: font.MediaType})
			}
			return staticFontDataURL(font, value), nil
		}
		text, encoding, err := decodeStaticFontText(inputs.Bytes, inputs.MediaType, media == "image/svg+xml")
		if err != nil {
			return StaticFontProjection{}, err
		}
		var adapted string
		if media == "text/css" {
			adapted, err = staticCSSReplace(text, replace)
		} else {
			adapted, err = staticSVGFonts(text, replace)
		}
		if err != nil {
			return StaticFontProjection{}, fmt.Errorf("%s font projection: %w", source.Asset.Selection.File, err)
		}
		if adapted == text {
			continue
		}
		if _, err = encoding.encode(adapted); err != nil {
			return StaticFontProjection{}, err
		}
		// Font order is canonical; lexical URL encounter order does not become an
		// incidental dependency ordering for equivalent captured inputs.
		sort.Slice(inputs.Fonts, func(i, j int) bool { return inputs.Fonts[i].Asset.ResourceURL < inputs.Fonts[j].Asset.ResourceURL })
		logical := source.Asset.ResourceURL
		request := SurfaceRequest{Kind: "static-font-projection", Representation: RepresentationAsset, LogicalPath: options.BasePath + strings.TrimPrefix(logical, "/"), CanonicalArgs: staticFontArgs{Source: key}}
		spec, err := NewSurfaceSpec(request, inputs, staticFontRenderer(), nil)
		if err != nil {
			return StaticFontProjection{}, err
		}
		result, err := projector.PrepareSurface(ctx, spec)
		if err != nil {
			return StaticFontProjection{}, err
		}
		published := request.LogicalPath
		projection.Resources = append(projection.Resources, StaticFontResource{Source: key, ResourceURL: source.Asset.ResourceURL, Path: published, Result: result, source: *source.Asset, sourceOutput: source.OutputDigest, sourceInput: source.descriptor.Input, sourceSurface: source.descriptor.Surface, projectionInput: spec.InputFingerprint, projectionPath: published, projectionOutput: result.OutputDigest, projectionSurface: result.descriptor.Surface})
	}
	return projection, ctx.Err()
}
func staticFontDataURL(font PrepareResult, value string) string {
	media, _, _ := mime.ParseMediaType(font.MediaType)
	u, _ := url.Parse(value)
	suffix := ""
	if u != nil && u.Fragment != "" {
		// URL fragments permit quotes/parentheses that change CSS grammar when
		// inserted into the original quoted string or unquoted url() token.
		suffix = "#" + strings.ReplaceAll(url.QueryEscape(u.Fragment), "+", "%20")
	}
	return "data:" + media + ";base64," + base64.StdEncoding.EncodeToString(font.Body) + suffix
}
func staticFontResolve(value string, inputs staticFontInputs, byURL map[string][]PrepareResult) (PrepareResult, bool, error) {
	u, err := url.Parse(value)
	if err != nil {
		return PrepareResult{}, false, fmt.Errorf("invalid font URL: %w", err)
	}
	if u.Scheme != "" || u.Host != "" || strings.HasPrefix(value, "//") || u.Path == "" {
		return PrepareResult{}, false, nil
	}
	if strings.ContainsAny(u.Path, "\\\x00\r\n\t") {
		return PrepareResult{}, false, fmt.Errorf("unsafe font path")
	}
	target := u.Path
	if !strings.HasPrefix(target, "/") {
		if inputs.Source.ResourceURL == "" {
			return PrepareResult{}, false, fmt.Errorf("relative font requires captured resource URL")
		}
		base, _ := url.Parse(inputs.Source.ResourceURL)
		target = path.Join(path.Dir(base.Path), target)
	} else {
		target = path.Clean(target)
	}
	native := target == diagram.FontPath || target == diagram.MonoFontPath
	escaped := (&url.URL{Path: target}).EscapedPath()
	if !native {
		root, _ := url.Parse(inputs.PackageRoot)
		if root == nil || inputs.PackageRoot == "" || !strings.HasPrefix(target, root.Path) {
			return PrepareResult{}, false, fmt.Errorf("font escapes selected package containment")
		}
	}
	candidates := byURL[escaped]
	var selected *PrepareResult
	for _, font := range candidates {
		if native {
			if font.Asset.Class != AssetNative || font.Asset.Provenance != AssetNativeFont {
				continue
			}
		} else if font.Asset.Selection.Package != inputs.Source.Selection.Package {
			continue
		}
		if !staticFontMedia(font.MediaType) {
			return PrepareResult{}, false, fmt.Errorf("contained font has unsupported media type %s", font.MediaType)
		}
		if selected != nil {
			return PrepareResult{}, false, fmt.Errorf("ambiguous contained font %s", escaped)
		}
		f := font
		selected = &f
	}
	if selected == nil {
		return PrepareResult{}, false, fmt.Errorf("required contained font %s is missing", escaped)
	}
	if len(selected.Body) == 0 {
		return PrepareResult{}, false, fmt.Errorf("required contained font %s is empty", escaped)
	}
	return *selected, true, nil
}
func staticFontMedia(media string) bool {
	m, _, err := mime.ParseMediaType(media)
	if err != nil {
		return false
	}
	switch m {
	case "font/ttf", "font/otf", "font/woff", "font/woff2", "application/font-woff", "application/x-font-ttf", "application/vnd.ms-fontobject":
		return true
	}
	return false
}

// staticFontContent validates the typed source/projection binding before a
// passive SVG envelope or isolated-document payload composes adapted content.
func staticFontContent(source PrepareResult, receipt StaticFontResource) ([]byte, string, error) {
	if err := validateStaticDocumentAsset(source); err != nil {
		return nil, "", err
	}
	a, _ := json.Marshal(source.Asset)
	b, _ := json.Marshal(receipt.source)
	r := receipt.Result
	if receipt.ResourceURL != source.Asset.ResourceURL || receipt.Path != receipt.projectionPath || receipt.Source != source.Asset.Selection || !bytes.Equal(a, b) || source.OutputDigest != receipt.sourceOutput || source.descriptor.Input != receipt.sourceInput || source.descriptor.Surface != receipt.sourceSurface || r.Completion != SurfaceCompleted || r.Status != 200 || r.Asset != nil || r.descriptor == nil || r.descriptor.Renderer != staticFontRenderer() || r.descriptor.Input != receipt.projectionInput || r.descriptor.Surface != receipt.projectionSurface || r.OutputDigest != receipt.projectionOutput || r.descriptor.Status != 0 || r.OutputDigest != fragmentcache.DigestOutput(r.Body) || r.descriptor.Output != r.OutputDigest || r.MediaType != source.MediaType || r.descriptor.ContentType != r.MediaType || len(r.Headers) != 0 || len(r.descriptor.Headers) != 0 {
		return nil, "", fmt.Errorf("font adaptation receipt does not match completed native source/projection")
	}
	if err := r.descriptor.Validate(); err != nil {
		return nil, "", err
	}
	return bytes.Clone(r.Body), r.MediaType, nil
}

type staticFontProducer struct{}

func (staticFontProducer) DescribeSurface(context.Context, CapturedViewContext, SurfaceRequest) (SurfaceSpec, error) {
	return SurfaceSpec{}, fmt.Errorf("font projection requires completed owned assets")
}
func (staticFontProducer) DiscoverReadDependencies(ctx context.Context, _ SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	return nil, ctx.Err()
}
func (staticFontProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	inputs, ok := spec.OwnedInputs.(staticFontInputs)
	if !ok {
		return SurfaceResponse{}, fmt.Errorf("font projection requires typed inputs")
	}
	byURL := map[string][]PrepareResult{}
	for _, dep := range inputs.Fonts {
		metadata := dep.Asset
		byURL[metadata.ResourceURL] = append(byURL[metadata.ResourceURL], PrepareResult{SurfaceResponse: SurfaceResponse{Body: dep.Bytes, MediaType: dep.MediaType}, Asset: &metadata})
	}
	media, _, _ := mime.ParseMediaType(inputs.MediaType)
	text, encoding, err := decodeStaticFontText(inputs.Bytes, inputs.MediaType, media == "image/svg+xml")
	if err != nil {
		return SurfaceResponse{}, err
	}
	replace := func(v string) (string, error) {
		font, ok, err := staticFontResolve(v, inputs, byURL)
		if err != nil || !ok {
			return v, err
		}
		return staticFontDataURL(font, v), nil
	}
	if media == "text/css" {
		text, err = staticCSSReplace(text, replace)
	} else {
		text, err = staticSVGFonts(text, replace)
	}
	if err != nil {
		return SurfaceResponse{}, err
	}
	body, err := encoding.encode(text)
	if err != nil {
		return SurfaceResponse{}, err
	}
	return SurfaceResponse{Completion: SurfaceCompleted, Status: 200, Body: body, MediaType: inputs.MediaType}, ctx.Err()
}
