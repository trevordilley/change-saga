package server

// Packaging consumes the native capture, never a filesystem locator or a
// browser-discovered dependency graph. It owns no cache and performs no writes.

import (
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"net/url"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"

	"github.com/twentyideas/changesaga/internal/prepdiag"
)

const staticPackageNamespace = "_saga/static-packages/"

type StaticPackageOptions struct {
	BasePath string `json:"base_path"`
	// Select an existing native light/dark variant when present, otherwise the
	// unthemed selection. Every captured variant must still have a completed receipt.
	Scheme string `json:"scheme,omitempty"`
	// Additional exact native selections for themed resources. Nil preserves the
	// single-selection API; empty scheme means the native OS-following rendition.
	SchemeVariants []string `json:"scheme_variants,omitempty"`
	// Sealed adaptations from the font owner. Containment facts and generation
	// stay with that caller; this adapter never infers package roots from aliases.
	Fonts []StaticFontResource `json:"-"`
}

type StaticPackageArtifactKind string

const (
	StaticPackagePassive    StaticPackageArtifactKind = "captured-passive-resource"
	StaticPackageSVGPreview StaticPackageArtifactKind = "trusted-svg-image-envelope"
	StaticPackageDocument   StaticPackageArtifactKind = "isolated-document-artifact"
	StaticPackageFontCSS    StaticPackageArtifactKind = "font-adapted-stylesheet"
)

type StaticPackageArtifact struct {
	Path   string
	Kind   StaticPackageArtifactKind
	Result PrepareResult
}

// Resource receipts are the seam for later CSS/font and native navigation
// adapters. Paths include BasePath; Asset retains the authoritative native URL,
// selection, provenance and exact source pin. ActiveOpenPath is isolated HTML;
// PassivePreviewPath uses image mode and intentionally has no SVG interaction.
type StaticPackageResource struct {
	NativeInput        fragmentcache.InputKey       `json:"native_input"`
	NativeOutput       fragmentcache.OutputDigest   `json:"native_output"`
	Asset              AssetMetadata                `json:"asset"`
	Path               string                       `json:"path"`
	Kind               StaticPackageArtifactKind    `json:"kind"`
	PassivePreviewPath string                       `json:"passive_preview_path,omitempty"`
	ActiveOpenPath     string                       `json:"active_open_path,omitempty"`
	PreviewLabel       string                       `json:"preview_label,omitempty"`
	ActiveOpenLabel    string                       `json:"active_open_label,omitempty"`
	FontAdaptation     *StaticPackageFontAdaptation `json:"font_adaptation,omitempty"`
}

type StaticPackageFontAdaptation struct {
	Input    fragmentcache.InputKey     `json:"input"`
	Output   fragmentcache.OutputDigest `json:"output"`
	Surface  fragmentcache.Surface      `json:"surface"`
	Renderer fragmentcache.Renderer     `json:"renderer"`
}

// Internal checks have native implementation identities and owned completed
// output, but no public resource URL or document route. Keep them in metadata
// and the normal native store without inventing browser publication authority.
type StaticPackageInternalResource struct {
	NativeInput   fragmentcache.InputKey     `json:"native_input"`
	NativeOutput  fragmentcache.OutputDigest `json:"native_output"`
	NativeSurface fragmentcache.Surface      `json:"native_surface"`
	Asset         AssetMetadata              `json:"asset"`
}

type StaticPackageProjection struct {
	Artifacts         []StaticPackageArtifact
	Resources         []StaticPackageResource
	SchemeVariants    []StaticPackageResource
	InternalResources []StaticPackageInternalResource
	ExternalLinks     []ExternalAssetLink
	// Selected, validated projections. Persist their Results through the same
	// normal owner/store; SVG adaptation Results are not public raw SVG routes.
	Fonts []StaticFontResource
	// Payload is cached inert data, never a route to copy. Documents.Artifacts
	// also occur in Artifacts for transport's single collision-checked file table.
	Documents StaticDocumentProjection
	Manifest  PrepareResult
	// Process-local composition receipt; never a native cache/protocol field.
	binding fragmentcache.OutputDigest
}

// PrepareStaticPackages requires the complete finite captured inventory and an
// exact completed result for every member, including unrequested theme variants.
// Validate all receipts/paths before preparing any packaging output. Native
// results and keys are unchanged; callers persist native and projected results
// with their normal original-owner preparer's EnsurePersist.
func (p SurfacePreparer) PrepareStaticPackages(ctx context.Context, inventory *AssetInventory, completed []PrepareResult, options StaticPackageOptions) (StaticPackageProjection, error) {
	ctx, diagEnd := prepdiag.Span(ctx, "packaging", "")
	defer diagEnd()
	fail := func(err error) (StaticPackageProjection, error) { return StaticPackageProjection{}, err }
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if inventory == nil || !staticDocumentBasePath(options.BasePath) || options.Scheme != "" && options.Scheme != "light" && options.Scheme != "dark" {
		return fail(fmt.Errorf("static packages require a captured inventory, canonical base directory and native scheme"))
	}
	requestedSchemes := map[string]bool{}
	for _, scheme := range options.SchemeVariants {
		if scheme != "" && scheme != "light" && scheme != "dark" || requestedSchemes[scheme] {
			return fail(fmt.Errorf("scheme variants require unique finite native schemes"))
		}
		requestedSchemes[scheme] = true
	}
	if len(completed) != len(inventory.Assets) {
		return fail(fmt.Errorf("every captured package member requires exactly one completed native receipt"))
	}
	results := make(map[string]PrepareResult, len(completed))
	for _, result := range completed {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		if err := validateStaticDocumentAsset(result); err != nil {
			return fail(err)
		}
		key := result.descriptor.Surface.Target
		if _, exists := results[key]; exists {
			return fail(fmt.Errorf("duplicate completed native package request %s", key))
		}
		results[key] = result
	}
	groups := map[string][]PrepareResult{}
	themedResources := map[string]bool{}
	internal := []StaticPackageInternalResource{}
	seen := map[string]bool{}
	for _, asset := range inventory.Assets {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		args, ok := asset.Request.CanonicalArgs.(AssetArgs)
		key, err := asset.Request.canonical()
		if !ok || err != nil || seen[string(key)] {
			return fail(fmt.Errorf("captured package requires unique typed native selections"))
		}
		seen[string(key)] = true
		result, exists := results[string(key)]
		if !exists {
			return fail(fmt.Errorf("missing captured package member %+v", args))
		}
		// Recompute the native descriptor's input identity from actual owned capture,
		// without rendering or doing a lookup. This also checks source/provenance that
		// the public descriptor intentionally does not duplicate in its preimage.
		producer := AssetSurfaceProducer{Inventory: &AssetInventory{Assets: []CapturedAsset{asset}}}
		spec, err := producer.DescribeSurface(ctx, CapturedViewContext{}, asset.Request)
		if err != nil {
			return fail(err)
		}
		expected := asset.Inputs.assetSurfaceMetadata(asset.Request)
		if result.descriptor.Input != spec.InputFingerprint || result.descriptor.Surface != spec.Surface || result.descriptor.Renderer != spec.Renderer ||
			!reflect.DeepEqual(result.Asset, expected) || result.MediaType != asset.Inputs.MediaType || !slices.Equal(result.Headers, asset.Inputs.Headers) || asset.ResourceURL != asset.Inputs.ResourceURL {
			return fail(fmt.Errorf("completed native receipt differs from captured package member %+v", args))
		}
		resource := asset.ResourceURL
		if resource == "" && (asset.Request.Kind == SurfaceVisual || asset.Inputs.InventoryVisual != nil || asset.Inputs.Provenance == AssetDiagramSource) {
			internal = append(internal, StaticPackageInternalResource{NativeInput: result.descriptor.Input, NativeOutput: result.OutputDigest, NativeSurface: result.descriptor.Surface, Asset: *result.Asset})
			continue
		}
		if !staticDocumentPath(resource) || resource == "/" {
			return fail(fmt.Errorf("package member %+v lacks a producer-owned canonical resource URL", args))
		}
		for _, namespace := range []string{staticDocumentNamespace, staticPackageNamespace} {
			decoded, _ := url.PathUnescape(resource)
			if staticDocumentCollision(decoded, "/"+namespace) || staticDocumentCollision("/"+args.File, "/"+namespace) {
				return fail(fmt.Errorf("captured package member occupies trusted packaging namespace: %s", resource))
			}
		}
		groups[resource] = append(groups[resource], result)
		themedResources[resource] = themedResources[resource] || asset.Inputs.ApplySlideTheme
	}
	fontContent, fontReceipts, err := validateStaticPackageFonts(completed, options.Fonts, options.BasePath)
	if err != nil {
		return fail(err)
	}
	paths := make([]string, 0, len(groups))
	for resource := range groups {
		paths = append(paths, resource)
	}
	sort.Strings(paths)
	sort.Slice(internal, func(i, j int) bool { return internal[i].NativeSurface.Target < internal[j].NativeSurface.Target })
	selected := make([]PrepareResult, 0, len(paths))
	var deliveries []StaticPackageResource
	projection := StaticPackageProjection{Resources: []StaticPackageResource{}, Artifacts: []StaticPackageArtifact{}, InternalResources: internal}
	// Detach external provider policy as well as strings; these remain link-outs.
	external, err := json.Marshal(inventory.ExternalLinks)
	if err != nil {
		return fail(err)
	}
	if err := json.Unmarshal(external, &projection.ExternalLinks); err != nil {
		return fail(err)
	}
	documents := StaticDocumentOptions{BasePath: options.BasePath}
	for _, resource := range paths {
		variants := groups[resource]
		base := *variants[0].Asset
		var chosen *PrepareResult
		seenSchemes := map[string]bool{}
		for i := range variants {
			args := variants[i].Asset.Selection
			if seenSchemes[args.Scheme] {
				return fail(fmt.Errorf("duplicate native scheme owner at %s", resource))
			}
			seenSchemes[args.Scheme] = true
			if !sameStaticSchemeSource(base, *variants[i].Asset) {
				return fail(fmt.Errorf("different native resource owners collide at %s", resource))
			}
			if args.Scheme == options.Scheme {
				chosen = &variants[i]
			}
		}
		if chosen == nil {
			for i := range variants {
				if variants[i].Asset.Selection.Scheme == "" {
					chosen = &variants[i]
				}
			}
		}
		if chosen == nil {
			return fail(fmt.Errorf("resource %s has no selected native scheme variant", resource))
		}
		choices := []PrepareResult{*chosen}
		variantSelections := []AssetArgs{}
		if themedResources[resource] {
			for _, scheme := range []string{"", "light", "dark"} {
				if !requestedSchemes[scheme] || scheme == chosen.Asset.Selection.Scheme {
					continue
				}
				var found *PrepareResult
				for i := range variants {
					if variants[i].Asset.Selection.Scheme == scheme {
						found = &variants[i]
					}
				}
				if found == nil {
					return fail(fmt.Errorf("resource %s lacks required native scheme %q", resource, scheme))
				}
				choices = append(choices, *found)
				variantSelections = append(variantSelections, found.Asset.Selection)
			}
		}
		for choiceIndex, choice := range choices {
			raw := cloneStaticPackageResult(choice)
			selected = append(selected, raw)
			entry := StaticPackageResource{NativeInput: raw.descriptor.Input, NativeOutput: raw.OutputDigest, Asset: *raw.Asset, Path: options.BasePath + strings.TrimPrefix(resource, "/"), Kind: StaticPackagePassive}
			media, _, err := mime.ParseMediaType(raw.MediaType)
			if err != nil {
				return fail(err)
			}
			if receipt, ok := fontReceipts[raw.descriptor.Surface.Target]; ok {
				if media != "text/css" && media != "image/svg+xml" {
					return fail(fmt.Errorf("unsupported font adaptation source media %s", media))
				}
				projection.Fonts = append(projection.Fonts, receipt)
				documents.Fonts = append(documents.Fonts, receipt)
				entry.FontAdaptation = &StaticPackageFontAdaptation{Input: receipt.Result.descriptor.Input, Output: receipt.Result.OutputDigest, Surface: receipt.Result.descriptor.Surface, Renderer: receipt.Result.descriptor.Renderer}
				if media == "text/css" {
					entry.Kind = StaticPackageFontCSS
				}
			}
			switch media {
			case "text/html":
				if _, err := staticDocumentEncoding(raw); err != nil {
					return fail(err)
				}
				entry.Path = staticDocumentDeliveryPath(entry.Path, raw.MediaType)
				entry.Kind, entry.ActiveOpenPath = StaticPackageDocument, entry.Path
				if choiceIndex == 0 {
					documents.Documents = append(documents.Documents, StaticDocumentSelection{Asset: raw.Asset.Selection, DocumentPath: resource, BaseURL: resource, Variants: variantSelections})
				}
			case "image/svg+xml":
				if _, err := staticPackageSVGGeometry(raw); err != nil {
					return fail(err)
				}
				entry.Kind, entry.PassivePreviewPath = StaticPackageSVGPreview, entry.Path
				entry.PreviewLabel, entry.ActiveOpenLabel = "Passive image preview", "Open interactive visual"
				identity, _ := json.Marshal(struct {
					Asset       AssetArgs `json:"asset"`
					ResourceURL string    `json:"resource_url"`
				}{chosen.Asset.Selection, resource})
				active := "/" + staticPackageNamespace + staticDocumentHash(identity) + ".html"
				entry.ActiveOpenPath = options.BasePath + strings.TrimPrefix(active, "/")
				if choiceIndex == 0 {
					documents.Documents = append(documents.Documents, StaticDocumentSelection{Asset: raw.Asset.Selection, DocumentPath: active, BaseURL: resource, Variants: variantSelections})
				}
				// Synthetic native visual URLs can lack an SVG suffix. Give
				// passive images a real SVG filename on a plain static host.
				if choiceIndex > 0 || !strings.HasSuffix(strings.ToLower(resource), ".svg") {
					entry.Path = staticPackageVariantPath(options.BasePath, raw.Asset)
					entry.PassivePreviewPath = entry.Path
				}
			default:
				if raw.Asset.Class == AssetActive || authoredClass(raw.MediaType) == AssetActive {
					return fail(fmt.Errorf("unsupported active package document %s (%s)", resource, media))
				}
			}
			if choiceIndex == 0 {
				projection.Resources = append(projection.Resources, entry)
			} else {
				projection.SchemeVariants = append(projection.SchemeVariants, entry)
			}
			deliveries = append(deliveries, entry)
		}
	}
	// Check decoded path topology, not merely escaped string prefixes. A literal
	// percent remains literal after this single decoding, like transport lookup.
	publishPaths := []string{}
	pathOwners := map[string]string{}
	for _, entry := range deliveries {
		for _, name := range []string{entry.Path, entry.ActiveOpenPath} {
			if name == "" {
				continue
			}
			if owner, exists := pathOwners[name]; exists {
				if owner != entry.Asset.ResourceURL {
					return fail(fmt.Errorf("package delivery path has different native owners"))
				}
				continue
			}
			pathOwners[name] = entry.Asset.ResourceURL
			publishPaths = append(publishPaths, name)
		}
	}
	if err := staticPackagePaths(publishPaths); err != nil {
		return fail(err)
	}
	if len(documents.Documents) > 0 {
		projection.Documents, err = p.PrepareStaticDocuments(ctx, selected, documents)
		if err != nil {
			return fail(err)
		}
		for _, artifact := range projection.Documents.Artifacts {
			projection.Artifacts = append(projection.Artifacts, StaticPackageArtifact{Path: artifact.Path, Kind: StaticPackageDocument, Result: artifact.Result})
		}
	}
	for i, raw := range selected {
		entry := deliveries[i]
		if entry.Kind == StaticPackageDocument {
			continue
		}
		result := raw
		if entry.Kind == StaticPackageFontCSS {
			result = cloneStaticPackageResult(fontReceipts[raw.descriptor.Surface.Target].Result)
		}
		if entry.Kind == StaticPackageSVGPreview {
			geometry, _ := staticPackageSVGGeometry(raw)
			content := raw.Body
			if adapted, ok := fontContent[raw.descriptor.Surface.Target]; ok {
				content = adapted
			}
			inputs := staticPackageInputs{Kind: "svg-image-envelope", BasePath: options.BasePath, Resource: &entry, Source: content, Geometry: geometry, MediaType: raw.MediaType}
			result, err = p.prepareStaticPackage(ctx, entry.Path, inputs)
			if err != nil {
				return fail(err)
			}
		}
		projection.Artifacts = append(projection.Artifacts, StaticPackageArtifact{Path: entry.Path, Kind: entry.Kind, Result: result})
	}
	sort.Slice(projection.Artifacts, func(i, j int) bool { return projection.Artifacts[i].Path < projection.Artifacts[j].Path })
	publishPaths = publishPaths[:0]
	for _, artifact := range projection.Artifacts {
		publishPaths = append(publishPaths, artifact.Path)
	}
	if err := staticPackagePaths(publishPaths); err != nil {
		return fail(err)
	}
	projection.Manifest, err = p.prepareStaticPackage(ctx, options.BasePath+staticPackageNamespace+"resources.json", staticPackageInputs{Kind: "resource-manifest", BasePath: options.BasePath, Resources: projection.Resources, SchemeVariants: projection.SchemeVariants, InternalResources: projection.InternalResources, ExternalLinks: projection.ExternalLinks})
	if err != nil {
		return fail(err)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	projection.binding, err = staticPackageProjectionBinding(projection)
	if err != nil {
		return fail(err)
	}
	return projection, nil
}

func staticPackagePaths(paths []string) error {
	decoded := make([]string, 0, len(paths))
	for _, value := range paths {
		if !staticDocumentPath(value) {
			return fmt.Errorf("invalid static package path %q", value)
		}
		name, _ := url.PathUnescape(value)
		decoded = append(decoded, name)
	}
	sort.Strings(decoded)
	for i, name := range decoded {
		if i > 0 && decoded[i-1] == name {
			return fmt.Errorf("static package path collision: %s", name)
		}
		child := sort.SearchStrings(decoded, name+"/")
		if child < len(decoded) && strings.HasPrefix(decoded[child], name+"/") {
			return fmt.Errorf("static package file/subtree collision: %s", name)
		}
	}
	return nil
}

func cloneStaticPackageResult(result PrepareResult) PrepareResult {
	result.Body = append([]byte{}, result.Body...)
	result.Headers = slices.Clone(result.Headers)
	result.Dependencies = slices.Clone(result.Dependencies)
	if result.Asset != nil {
		metadata := *result.Asset
		result.Asset = &metadata
	}
	if result.descriptor != nil {
		descriptor := *result.descriptor
		descriptor.Headers = slices.Clone(descriptor.Headers)
		descriptor.Dependencies = slices.Clone(descriptor.Dependencies)
		result.descriptor = &descriptor
	}
	return result
}

// Extra passive images need distinct concrete paths on a query-insensitive host.
// Their names bind the exact native selection; changed bytes enter envelope keys.
func staticPackageVariantPath(base string, asset *AssetMetadata) string {
	identity, _ := json.Marshal(struct {
		Asset       AssetArgs
		ResourceURL string
	}{asset.Selection, asset.ResourceURL})
	return base + staticPackageNamespace + staticDocumentHash(identity) + ".svg"
}
