package server

// This file is a packaging projection, not a native asset renderer or route
// dispatcher. Callers supply completed, owned native results and choose the HTML
// routes. No source reads, package copying, or cache-owner discovery occur here.

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"mime"
	"net/url"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"golang.org/x/net/html/charset"
)

//go:embed staticdocument_bootstrap.js
var staticDocumentBootstrap []byte

const staticDocumentField = "__changeSagaStaticDocuments"
const staticDocumentNamespace = "_saga/static-documents/"
const staticDocumentInitializerTemplate = "globalThis." + staticDocumentField + " = %s;\n"
const staticDocumentWrapperTemplate = "<!doctype html><html><head><meta charset=\"utf-8\"><title>Isolated document</title>" +
	"<script defer src=\"%s\"></script><script defer src=\"%s\"></script></head>" +
	"<body style=\"margin:0\"><noscript>This document requires JavaScript for isolated viewing.</noscript></body></html>"

// StaticDocumentSelection selects an exact completed native asset. Paths are
// canonical escaped, root-relative logical URLs BEFORE Options.BasePath. Both
// HTML retains its native logical resource route. A URL without an HTML suffix
// is delivered through a directory index so ordinary static MIME rules work.
// SVG requires an explicitly selected .html/.htm document route. BaseURL
// is optional: it is derived from the selected captured ResourceURL, or must
// match that URL exactly if supplied. It never accepts an authored <base>.
// Current query/hash are preserved at runtime. SVG can therefore open at
// a separate HTML route while resolving resources relative to its original URL.
type StaticDocumentSelection struct {
	Asset        AssetArgs `json:"asset"`
	DocumentPath string    `json:"document_path"`
	BaseURL      string    `json:"base_url,omitempty"`
	// Exact same-owner native scheme renditions; no runtime transformation.
	Variants []AssetArgs `json:"variants,omitempty"`
}

type StaticDocumentOptions struct {
	BasePath  string                    `json:"base_path"`
	Documents []StaticDocumentSelection `json:"documents"`
	// Sealed process-local packaging receipts; native source metadata remains
	// authoritative. Exact adapted SVG/font bytes enter the inert payload key.
	Fonts []StaticFontResource `json:"-"`
}

// These are packaging classifications, never replacements for AssetMetadata on
// raw native results. The inert payload is cached but is not a published route.
type StaticDocumentArtifactKind string

const (
	StaticDocumentWrapper     StaticDocumentArtifactKind = "trusted-document-wrapper"
	StaticDocumentInitializer StaticDocumentArtifactKind = "trusted-document-initializer"
	StaticDocumentBootstrap   StaticDocumentArtifactKind = "trusted-document-bootstrap"
)

type StaticDocumentArtifact struct {
	Path   string
	Kind   StaticDocumentArtifactKind
	Result PrepareResult
}

type StaticDocumentProjection struct {
	Payload   PrepareResult
	Artifacts []StaticDocumentArtifact
}

type staticDocumentData struct {
	Asset     AssetMetadata                 `json:"asset"`
	MediaType string                        `json:"media_type"`
	BaseURL   string                        `json:"base_url"`
	Encoding  string                        `json:"encoding"`
	Bytes     []byte                        `json:"bytes"` // JSON serializer emits base64, never script syntax.
	Variants  map[string]staticDocumentData `json:"variants,omitempty"`
}

type staticDocumentPayload struct {
	Documents map[string]staticDocumentData `json:"documents"`
	Aliases   map[string]string             `json:"aliases,omitempty"`
}

// PrepareStaticDocuments uses this preparer's SAME normal cache/store. It does
// not persist implicitly: callers use EnsurePersist on Payload and each Result,
// just like other completed surfaces. Native raw entries remain prefix-neutral
// and untouched. The caller must pass the complete owned package asset set so
// reserved-namespace collisions can be refused before transport copies it.
func (p SurfacePreparer) PrepareStaticDocuments(ctx context.Context, completed []PrepareResult, options StaticDocumentOptions) (StaticDocumentProjection, error) {
	if err := ctx.Err(); err != nil {
		return StaticDocumentProjection{}, err
	}
	if !staticDocumentBasePath(options.BasePath) || len(options.Documents) == 0 {
		return StaticDocumentProjection{}, fmt.Errorf("static documents require a canonical base directory and document selections")
	}
	namespace := options.BasePath + staticDocumentNamespace
	assets := map[AssetArgs][]PrepareResult{}
	requests := map[string]bool{}
	resourceOwners := map[string][]AssetArgs{}
	resourcePaths := []string{}
	for _, result := range completed {
		if err := ctx.Err(); err != nil {
			return StaticDocumentProjection{}, err
		}
		if err := validateStaticDocumentAsset(result); err != nil {
			return StaticDocumentProjection{}, err
		}
		metadata := *result.Asset
		if metadata.ResourceURL != "" {
			if !staticDocumentPath(metadata.ResourceURL) {
				return StaticDocumentProjection{}, fmt.Errorf("asset has noncanonical resource URL %q", metadata.ResourceURL)
			}
			if staticDocumentCollision(options.BasePath+strings.TrimPrefix(metadata.ResourceURL, "/"), namespace) {
				return StaticDocumentProjection{}, fmt.Errorf("authored/native resource occupies trusted static-document namespace: %s", metadata.ResourceURL)
			}
			resource := options.BasePath + strings.TrimPrefix(metadata.ResourceURL, "/")
			if len(resourceOwners[resource]) == 0 {
				resourcePaths = append(resourcePaths, resource)
			}
			resourceOwners[resource] = append(resourceOwners[resource], metadata.Selection)
		}
		// ResourceURL can be absent for generated visuals. Also reserve the package
		// member namespace, rather than trusting a basename such as payload.js.
		if staticDocumentCollision("/"+metadata.Selection.File, "/"+staticDocumentNamespace) {
			return StaticDocumentProjection{}, fmt.Errorf("package member occupies trusted static-document namespace")
		}
		// Native shell assets have both short and hashed URL aliases with the
		// same package/file identity. Keep exact request receipts for all of them.
		request := result.descriptor.Surface.Target
		if requests[request] {
			return StaticDocumentProjection{}, fmt.Errorf("duplicate completed native asset request %s", request)
		}
		requests[request] = true
		// A valid empty source is base64 "", never JSON null (atob(null) would
		// decode the string "null" into unrelated bytes).
		result.Body = append([]byte{}, result.Body...)
		result.Asset = &metadata
		assets[metadata.Selection] = append(assets[metadata.Selection], result)
	}
	fontContent, err := validateStaticDocumentFonts(assets, options.Fonts, options.BasePath)
	if err != nil {
		return StaticDocumentProjection{}, err
	}
	sort.Strings(resourcePaths)
	payload := staticDocumentPayload{Documents: map[string]staticDocumentData{}}
	routes := []string{}
	for _, selection := range options.Documents {
		if err := ctx.Err(); err != nil {
			return StaticDocumentProjection{}, err
		}
		if !staticDocumentPath(selection.DocumentPath) {
			return StaticDocumentProjection{}, fmt.Errorf("document route must be a canonical escaped path")
		}
		route := options.BasePath + strings.TrimPrefix(selection.DocumentPath, "/")
		if staticDocumentCollision(route, namespace) {
			return StaticDocumentProjection{}, fmt.Errorf("document occupies trusted static-document namespace")
		}
		// Decode ONCE for lookup only. Browser pathname remains unchanged. A
		// literal %2e in a legal filename must never become a traversal segment.
		u, _ := url.Parse(route)
		if _, exists := payload.Documents[u.Path]; exists {
			return StaticDocumentProjection{}, fmt.Errorf("duplicate static document route %s", route)
		}
		candidates := assets[selection.Asset]
		if len(candidates) == 0 {
			return StaticDocumentProjection{}, fmt.Errorf("required completed document asset is missing: %+v", selection.Asset)
		}
		if len(candidates) > 1 {
			matching := []PrepareResult{}
			for _, candidate := range candidates {
				media, _, _ := mime.ParseMediaType(candidate.MediaType)
				if selection.BaseURL != "" && selection.BaseURL == candidate.Asset.ResourceURL || selection.BaseURL == "" && media == "text/html" && selection.DocumentPath == candidate.Asset.ResourceURL {
					matching = append(matching, candidate)
				}
			}
			candidates = matching
		}
		if len(candidates) != 1 {
			return StaticDocumentProjection{}, fmt.Errorf("active document selection requires one exact native resource URL: %+v", selection.Asset)
		}
		result := candidates[0]
		resourceURL := result.Asset.ResourceURL
		if resourceURL == "" {
			return StaticDocumentProjection{}, fmt.Errorf("document %s lacks a captured resource URL for trusted base resolution", route)
		}
		if selection.BaseURL != "" && selection.BaseURL != resourceURL {
			return StaticDocumentProjection{}, fmt.Errorf("document %s base does not match selected captured resource URL %s", route, resourceURL)
		}
		base := options.BasePath + strings.TrimPrefix(resourceURL, "/")
		encoding, err := staticDocumentEncoding(result)
		if err != nil {
			return StaticDocumentProjection{}, fmt.Errorf("document %s: %w", route, err)
		}
		media, _, _ := mime.ParseMediaType(result.MediaType)
		if media == "text/html" && selection.DocumentPath != resourceURL {
			return StaticDocumentProjection{}, fmt.Errorf("HTML wrapper must retain selected captured document URL %s", resourceURL)
		}
		if media != "text/html" {
			ext := strings.ToLower(path.Ext(selection.DocumentPath))
			if ext != ".html" && ext != ".htm" {
				return StaticDocumentProjection{}, fmt.Errorf("active SVG requires a separate HTML route, not %q", selection.DocumentPath)
			}
		}
		// Only the matching active HTML source can be replaced at its own URL.
		// An SVG's separate HTML route must be free of ALL provided resources,
		// including passive/native files and other active document/scheme inputs.
		for ancestor := path.Dir(route); ancestor != "/"; ancestor = path.Dir(ancestor) {
			if len(resourceOwners[ancestor]) != 0 {
				return StaticDocumentProjection{}, fmt.Errorf("document route %s would overwrite a different provided resource directory", route)
			}
		}
		descendant := sort.SearchStrings(resourcePaths, route+"/")
		if descendant < len(resourcePaths) && strings.HasPrefix(resourcePaths[descendant], route+"/") {
			return StaticDocumentProjection{}, fmt.Errorf("document route %s would overwrite a different provided resource subtree", route)
		}
		allowedOwners := map[AssetArgs]bool{selection.Asset: true}
		for _, variant := range selection.Variants {
			allowedOwners[variant] = true
		}
		if owners := resourceOwners[route]; len(owners) != 0 {
			validOwners := len(owners) == len(allowedOwners)
			for _, owner := range owners {
				validOwners = validOwners && allowedOwners[owner]
			}
			if media != "text/html" || result.Asset.Class != AssetActive || !validOwners {
				return StaticDocumentProjection{}, fmt.Errorf("document route %s would overwrite a different provided resource", route)
			}
		}
		body := result.Body
		if media == "image/svg+xml" {
			if adapted, ok := fontContent[result.descriptor.Surface.Target]; ok {
				body = adapted
			}
		}
		data := staticDocumentData{Asset: *result.Asset, MediaType: result.MediaType, BaseURL: base, Encoding: encoding, Bytes: body}
		if len(selection.Variants) > 0 {
			data.Variants = map[string]staticDocumentData{}
			seenSchemes := map[string]bool{selection.Asset.Scheme: true}
			// Include the primary selection too: query-free native requests choose
			// the captured OS-following body when that variant was requested.
			data.Variants[selection.Asset.Scheme] = staticDocumentData{Asset: *result.Asset, MediaType: result.MediaType, BaseURL: base, Encoding: encoding, Bytes: body}
			for _, variant := range selection.Variants {
				if variant.Package != selection.Asset.Package || variant.File != selection.Asset.File || seenSchemes[variant.Scheme] {
					return StaticDocumentProjection{}, fmt.Errorf("document variants require unique same-owner native schemes")
				}
				seenSchemes[variant.Scheme] = true
				matches := []PrepareResult{}
				for _, candidate := range assets[variant] {
					if candidate.Asset.ResourceURL == resourceURL {
						matches = append(matches, candidate)
					}
				}
				if len(matches) != 1 {
					return StaticDocumentProjection{}, fmt.Errorf("missing exact native document scheme rendition")
				}
				native := matches[0]
				if !sameStaticSchemeSource(*result.Asset, *native.Asset) {
					return StaticDocumentProjection{}, fmt.Errorf("native document scheme source owner differs")
				}
				if native.MediaType != result.MediaType {
					return StaticDocumentProjection{}, fmt.Errorf("native document scheme media differs")
				}
				variantEncoding, err := staticDocumentEncoding(native)
				if err != nil {
					return StaticDocumentProjection{}, err
				}
				variantBody := native.Body
				if media == "image/svg+xml" {
					if adapted, ok := fontContent[native.descriptor.Surface.Target]; ok {
						variantBody = adapted
					}
				}
				data.Variants[variant.Scheme] = staticDocumentData{Asset: *native.Asset, MediaType: native.MediaType, BaseURL: base, Encoding: variantEncoding, Bytes: variantBody}
			}
		}
		payload.Documents[u.Path] = data
		routes = append(routes, route)
	}
	sort.Strings(routes)
	for _, route := range routes {
		descendant := sort.SearchStrings(routes, route+"/")
		if descendant < len(routes) && strings.HasPrefix(routes[descendant], route+"/") {
			return StaticDocumentProjection{}, fmt.Errorf("document artifact routes cannot occupy each other's resource subtree")
		}
	}
	// Keep the captured document/base unchanged, while giving HTML wrappers an
	// actual HTML filename. The original URL and its ordinary directory redirect
	// both select that same owned payload; no authored bytes are rewritten.
	artifactRoutes := make([]string, 0, len(routes))
	for _, route := range routes {
		u, _ := url.Parse(route)
		delivery := staticDocumentDeliveryPath(route, payload.Documents[u.Path].MediaType)
		artifactRoutes = append(artifactRoutes, delivery)
		if delivery != route {
			if payload.Aliases == nil {
				payload.Aliases = map[string]string{}
			}
			physical, _ := url.Parse(delivery)
			for _, alias := range []string{u.Path + "/", physical.Path} {
				if _, exists := payload.Documents[alias]; exists {
					return StaticDocumentProjection{}, fmt.Errorf("HTML directory alias collides with another document")
				}
				payload.Aliases[alias] = u.Path
			}
		}
	}
	producer := staticDocumentProducer{}
	projector := p
	projector.Producer = producer
	prepare := func(logical string, inputs staticDocumentInputs) (PrepareResult, error) {
		request := SurfaceRequest{Kind: "static-document-projection", Representation: RepresentationAsset, LogicalPath: logical, CanonicalArgs: staticDocumentArgs{Kind: inputs.Kind}}
		if inputs.Kind == "inert-document-data" {
			request.Representation = RepresentationJSON
		}
		spec, err := NewSurfaceSpec(request, inputs, staticDocumentRenderer(), nil)
		if err != nil {
			return PrepareResult{}, err
		}
		return projector.PrepareSurface(ctx, spec)
	}
	// Raw bytes and ownership are captured above, before any projection key.
	data, err := prepare(namespace+"documents.json", staticDocumentInputs{Kind: "inert-document-data", Payload: &payload})
	if err != nil {
		return StaticDocumentProjection{}, err
	}
	bootstrapPath := namespace + staticDocumentHash(staticDocumentBootstrap) + ".bootstrap.js"
	projection := StaticDocumentProjection{Payload: data}
	initializers := make([]string, len(routes))
	for i, route := range routes {
		u, _ := url.Parse(route)
		// The complete owned tree was validated above. A wrapper consumes only
		// its selected document, aliases and captured variants; unrelated
		// selections must not change bytes at this fixed public route.
		selected := staticDocumentPayload{Documents: map[string]staticDocumentData{u.Path: payload.Documents[u.Path]}}
		for alias, target := range payload.Aliases {
			if target == u.Path {
				if selected.Aliases == nil {
					selected.Aliases = map[string]string{}
				}
				selected.Aliases[alias] = target
			}
		}
		inert, err := json.Marshal(selected)
		if err != nil {
			return StaticDocumentProjection{}, err
		}
		initializer := staticDocumentInitializer(inert)
		initializerPath := namespace + staticDocumentHash(initializer) + ".initializer.js"
		result, err := prepare(initializerPath, staticDocumentInputs{Kind: StaticDocumentInitializer, InertData: inert})
		if err != nil {
			return StaticDocumentProjection{}, err
		}
		initializers[i] = initializerPath
		projection.Artifacts = append(projection.Artifacts, StaticDocumentArtifact{Path: initializerPath, Kind: StaticDocumentInitializer, Result: result})
	}
	bootstrap, err := prepare(bootstrapPath, staticDocumentInputs{Kind: StaticDocumentBootstrap})
	if err != nil {
		return StaticDocumentProjection{}, err
	}
	projection.Artifacts = append(projection.Artifacts, StaticDocumentArtifact{Path: bootstrapPath, Kind: StaticDocumentBootstrap, Result: bootstrap})
	for i, route := range artifactRoutes {
		result, err := prepare(route, staticDocumentInputs{Kind: StaticDocumentWrapper, InitializerPath: initializers[i], BootstrapPath: bootstrapPath})
		if err != nil {
			return StaticDocumentProjection{}, err
		}
		projection.Artifacts = append(projection.Artifacts, StaticDocumentArtifact{Path: route, Kind: StaticDocumentWrapper, Result: result})
	}
	return projection, nil
}

func staticDocumentDeliveryPath(route, mediaType string) string {
	media, _, _ := mime.ParseMediaType(mediaType)
	ext := strings.ToLower(path.Ext(route))
	if media == "text/html" && ext != ".html" && ext != ".htm" {
		return strings.TrimSuffix(route, "/") + "/index.html"
	}
	return route
}

func staticDocumentPath(value string) bool {
	u, err := url.Parse(value)
	return err == nil && strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" &&
		(&url.URL{Path: u.Path}).EscapedPath() == value && path.Clean(u.Path) == u.Path && !strings.ContainsAny(u.Path, "\\\x00\r\n")
}

func staticDocumentBasePath(value string) bool {
	return value == "/" || strings.HasSuffix(value, "/") && staticDocumentPath(strings.TrimSuffix(value, "/"))
}

// Include files occupying an ancestor of the reserved directory: publishing a
// file named _saga must not obstruct or replace the renderer-owned subtree.
func staticDocumentCollision(value, namespace string) bool {
	return strings.HasPrefix(value, namespace) || strings.HasPrefix(namespace, strings.TrimSuffix(value, "/")+"/")
}

func validateStaticDocumentAsset(result PrepareResult) error {
	if result.Completion != SurfaceCompleted || result.Status != 200 || result.Asset == nil || result.descriptor == nil ||
		result.descriptor.Renderer != assetRenderer() || result.descriptor.Surface.Representation != string(RepresentationAsset) ||
		result.OutputDigest != fragmentcache.DigestOutput(result.Body) || result.descriptor.Output != result.OutputDigest || result.descriptor.ContentType != result.MediaType {
		return fmt.Errorf("static document projection requires completed unmodified native asset results")
	}
	if err := result.descriptor.Validate(); err != nil {
		return fmt.Errorf("invalid completed native descriptor: %w", err)
	}
	status := result.descriptor.Status
	if status == 0 {
		status = 200
	}
	if status != result.Status || !slices.Equal(result.Headers, result.descriptor.Headers) {
		return fmt.Errorf("completed native response metadata changed after preparation")
	}
	if _, err := result.Asset.Selection.canonicalSurfaceArgs(); err != nil {
		return err
	}
	// Native descriptors retain the canonical typed request. Match the exact
	// selected package/file/scheme and concrete resource URL, not a filename or
	// MIME guess. Owned class/provenance remains the authoritative producer receipt
	// (the cache descriptor intentionally does not duplicate its input preimage).
	var request struct {
		Kind           SurfaceKind
		Representation Representation
		LogicalPath    string
		Args           AssetArgs
	}
	if err := json.Unmarshal([]byte(result.descriptor.Surface.Target), &request); err != nil {
		return fmt.Errorf("native asset descriptor has no typed request: %w", err)
	}
	if request.Kind != SurfaceAsset && request.Kind != SurfaceVisual || request.Representation != RepresentationAsset || request.Args != result.Asset.Selection ||
		result.Asset.ResourceURL != "" && result.Asset.ResourceURL != request.LogicalPath {
		return fmt.Errorf("completed asset metadata does not match native descriptor selection/resource URL")
	}
	canonical, err := (SurfaceRequest{Kind: request.Kind, Representation: request.Representation, LogicalPath: request.LogicalPath, CanonicalArgs: request.Args}).canonical()
	if err != nil || string(canonical) != result.descriptor.Surface.Target {
		return fmt.Errorf("native asset descriptor request is not canonical")
	}
	if result.Asset.Class != AssetNative && result.Asset.Class != authoredClass(result.MediaType) {
		return fmt.Errorf("authored asset content classification does not match its captured native media type")
	}
	_, err = (AssetSurfaceInputs{Class: result.Asset.Class, Provenance: result.Asset.Provenance}).canonicalSurfaceInputs()
	return err
}

func staticDocumentEncoding(result PrepareResult) (string, error) {
	media, parameters, err := mime.ParseMediaType(result.MediaType)
	if err != nil {
		return "", err
	}
	if result.Asset.Class != AssetActive && !(result.Asset.Class == AssetNative && result.Asset.Provenance == AssetNativeRenderer) {
		return "", fmt.Errorf("asset is not classified as an active document or native rendered visual")
	}
	switch media {
	case "text/html":
		_, name, _ := charset.DetermineEncoding(result.Body, result.MediaType)
		if name == "replacement" || name == "x-user-defined" {
			return "", fmt.Errorf("unsupported HTML decoder %q; refusing raw publication", name)
		}
		return name, nil
	case "image/svg+xml":
		// XML defaults to UTF-8, unlike HTML's windows-1252 fallback. BOMs and
		// explicit XML/HTTP labels are honored without reserializing the source.
		if bytes.HasPrefix(result.Body, []byte{0xff, 0xfe, 0, 0}) || bytes.HasPrefix(result.Body, []byte{0, 0, 0xfe, 0xff}) || bytes.HasPrefix(result.Body, []byte{0, 0, 0, '<'}) || bytes.HasPrefix(result.Body, []byte{'<', 0, 0, 0}) {
			return "", fmt.Errorf("unsupported SVG UTF-32 decoder; refusing raw publication")
		}
		if bytes.HasPrefix(result.Body, []byte{0xff, 0xfe}) || bytes.HasPrefix(result.Body, []byte{'<', 0, '?', 0}) {
			return "utf-16le", nil
		}
		if bytes.HasPrefix(result.Body, []byte{0xfe, 0xff}) || bytes.HasPrefix(result.Body, []byte{0, '<', 0, '?'}) {
			return "utf-16be", nil
		}
		label := parameters["charset"]
		if label == "" {
			label = "utf-8"
			declaration := strings.TrimPrefix(string(result.Body), "\ufeff")
			if strings.HasPrefix(declaration, "<?xml ") {
				if end := strings.Index(declaration, "?>"); end >= 0 {
					// Parse only the declaration as attributes using an XML decoder;
					// do not infer encoding from arbitrary authored body text.
					label, err = staticDocumentXMLLabel(declaration[:end+2])
					if err != nil {
						return "", err
					}
				}
			}
		}
		_, name := charset.Lookup(label)
		if name == "" || name == "replacement" || name == "x-user-defined" {
			return "", fmt.Errorf("unsupported SVG encoding %q", label)
		}
		return name, nil
	default:
		return "", fmt.Errorf("unsupported active document type %q; refusing raw publication", media)
	}
}

func staticDocumentHash(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func staticDocumentXMLLabel(declaration string) (string, error) {
	var attributes struct {
		Encoding string `xml:"encoding,attr"`
	}
	data := "<declaration" + strings.TrimSuffix(strings.TrimPrefix(declaration, "<?xml"), "?>") + "/>"
	if err := xml.Unmarshal([]byte(data), &attributes); err != nil {
		return "", fmt.Errorf("unsupported SVG declaration: %w", err)
	}
	if attributes.Encoding == "" {
		return "utf-8", nil
	}
	return attributes.Encoding, nil
}

func staticDocumentInitializer(inertJSON []byte) []byte {
	return []byte(fmt.Sprintf(staticDocumentInitializerTemplate, inertJSON))
}

func staticDocumentRenderer() fragmentcache.Renderer {
	code := append(bytes.Clone(staticDocumentBootstrap), []byte("\x00"+staticDocumentWrapperTemplate+"\x00"+staticDocumentInitializerTemplate)...)
	return fragmentcache.Renderer{ID: "static-documents/" + rendererIdentity + "/" + staticDocumentHash(code), FormatVersion: 4}
}

type staticDocumentArgs struct {
	Kind StaticDocumentArtifactKind `json:"kind"`
}

func (a staticDocumentArgs) canonicalSurfaceArgs() ([]byte, error) { return json.Marshal(a) }

type staticDocumentInputs struct {
	Kind            StaticDocumentArtifactKind `json:"kind"`
	Payload         *staticDocumentPayload     `json:"payload,omitempty"`
	InertData       []byte                     `json:"inert_data,omitempty"`
	InitializerPath string                     `json:"initializer_path,omitempty"`
	BootstrapPath   string                     `json:"bootstrap_path,omitempty"`
}

func (i staticDocumentInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	data, err := json.Marshal(i)
	return []fragmentcache.InputValue{{Name: "static-document-projection", Value: data}}, err
}

type staticDocumentProducer struct{}

func (staticDocumentProducer) DescribeSurface(context.Context, CapturedViewContext, SurfaceRequest) (SurfaceSpec, error) {
	return SurfaceSpec{}, fmt.Errorf("static documents require completed owned assets and explicit selections")
}

func (staticDocumentProducer) DiscoverReadDependencies(ctx context.Context, _ SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	return nil, ctx.Err()
}

func (staticDocumentProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	inputs, ok := spec.OwnedInputs.(staticDocumentInputs)
	if !ok {
		return SurfaceResponse{}, fmt.Errorf("static document requires typed projection inputs")
	}
	var data []byte
	media := "text/javascript; charset=utf-8"
	switch inputs.Kind {
	case "inert-document-data":
		var err error
		data, err = json.Marshal(inputs.Payload)
		if err != nil {
			return SurfaceResponse{}, err
		}
		media = "application/json"
	case StaticDocumentInitializer:
		// Re-serialize before generating trusted JavaScript, even for cached JSON.
		// Never splice an arbitrary caller string into executable script syntax.
		var payload staticDocumentPayload
		if err := json.Unmarshal(inputs.InertData, &payload); err != nil {
			return SurfaceResponse{}, err
		}
		inert, err := json.Marshal(payload)
		if err != nil {
			return SurfaceResponse{}, err
		}
		data = staticDocumentInitializer(inert)
	case StaticDocumentBootstrap:
		data = bytes.Clone(staticDocumentBootstrap)
	case StaticDocumentWrapper:
		media = "text/html; charset=utf-8"
		data = []byte(fmt.Sprintf(staticDocumentWrapperTemplate, html.EscapeString(inputs.InitializerPath), html.EscapeString(inputs.BootstrapPath)))
	default:
		return SurfaceResponse{}, fmt.Errorf("unsupported static document projection %q", inputs.Kind)
	}
	return SurfaceResponse{Completion: SurfaceCompleted, Status: 200, Body: data, MediaType: media}, nil
}

// Scheme selection can change native rendition bytes, never the source owner or
// pin. Compare the full metadata so future owner fields are also bound by default.
func sameStaticSchemeSource(primary, variant AssetMetadata) bool {
	primary.Selection.Scheme = ""
	variant.Selection.Scheme = ""
	return primary == variant
}
