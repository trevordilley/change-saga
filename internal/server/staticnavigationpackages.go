package server

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// Delivery paths never replace the prefix-neutral native request/descriptor.
// Images use Path; frames and explicit resource links use ActiveOpenPath when
// present. Authored relative navigation then belongs entirely to the browser.
type StaticNavigationResource struct {
	NativeInput    fragmentcache.InputKey     `json:"native_input"`
	ResourceURL    string                     `json:"resource_url"`
	Path           string                     `json:"path"`
	ActiveOpenPath string                     `json:"active_open_path,omitempty"`
	Output         fragmentcache.OutputDigest `json:"output"`
}

func staticPackageProjectionBinding(projection StaticPackageProjection) (fragmentcache.OutputDigest, error) {
	type receipt struct {
		Path       string
		Kind       StaticPackageArtifactKind
		Descriptor fragmentcache.Descriptor
		Status     int
		MediaType  string
		Headers    []fragmentcache.Header
		Output     fragmentcache.OutputDigest
	}
	receipts := make([]receipt, 0, len(projection.Artifacts)+1)
	appendReceipt := func(path string, kind StaticPackageArtifactKind, result PrepareResult) error {
		if !staticHTMXCompletedReceipt(result) {
			return fmt.Errorf("package delivery requires exact completed owning receipts")
		}
		receipts = append(receipts, receipt{path, kind, *result.descriptor, result.Status, result.MediaType, result.Headers, fragmentcache.DigestOutput(result.Body)})
		return nil
	}
	for _, artifact := range projection.Artifacts {
		if err := appendReceipt(artifact.Path, artifact.Kind, artifact.Result); err != nil {
			return "", err
		}
	}
	if err := appendReceipt("", "resource-manifest", projection.Manifest); err != nil {
		return "", err
	}
	data, err := json.Marshal(struct {
		Resources []StaticPackageResource
		Variants  []StaticPackageResource
		Internal  []StaticPackageInternalResource
		External  []ExternalAssetLink
		Receipts  []receipt
	}{projection.Resources, projection.SchemeVariants, projection.InternalResources, projection.ExternalLinks, receipts})
	if err != nil {
		return "", err
	}
	return fragmentcache.DigestOutput(data), nil
}

func staticNavigationPackageResources(requests StaticRequestConfig, projection *StaticPackageProjection) ([]StaticNavigationResource, error) {
	if projection == nil {
		return nil, nil
	}
	binding, err := staticPackageProjectionBinding(*projection)
	if err != nil || binding != projection.binding {
		return nil, fmt.Errorf("navigation requires the sealed completed package projection")
	}
	base := requests.BasePath
	inputs := staticPackageInputs{Kind: "resource-manifest", BasePath: base, Resources: projection.Resources, SchemeVariants: projection.SchemeVariants, InternalResources: projection.InternalResources, ExternalLinks: projection.ExternalLinks}
	spec, err := NewSurfaceSpec(SurfaceRequest{Kind: "static-package-projection", Representation: RepresentationJSON, LogicalPath: base + staticPackageNamespace + "resources.json", CanonicalArgs: staticPackageArgs{Kind: "resource-manifest"}}, inputs, staticPackageRenderer("resource-manifest"), nil)
	if err != nil || spec.InputFingerprint != projection.Manifest.descriptor.Input || spec.Surface != projection.Manifest.descriptor.Surface || spec.Renderer != projection.Manifest.descriptor.Renderer {
		return nil, fmt.Errorf("navigation package prefix or manifest differs")
	}
	artifacts := map[string]StaticPackageArtifact{}
	for _, artifact := range projection.Artifacts {
		for _, namespace := range []string{staticNavigationNamespace, staticRequestNamespace, "_saga/static-htmx/", "_saga/static-directories/"} {
			if staticDocumentCollision(artifact.Path, base+namespace) {
				return nil, fmt.Errorf("package artifact occupies a trusted navigation namespace")
			}
		}
		artifacts[artifact.Path] = artifact
	}
	deliveries := append(append([]StaticPackageResource{}, projection.Resources...), projection.SchemeVariants...)
	resources := make([]StaticNavigationResource, 0, len(deliveries))
	for _, resource := range deliveries {
		nativePath := base + strings.TrimPrefix(resource.Asset.ResourceURL, "/")
		if resource.Kind == StaticPackageDocument {
			nativePath = staticDocumentDeliveryPath(nativePath, "text/html")
		}
		if resource.Path != nativePath && (resource.Kind != StaticPackageSVGPreview || resource.Path != staticPackageVariantPath(base, &resource.Asset)) {
			return nil, fmt.Errorf("package resource lacks exact native delivery URL")
		}
		found := false
		for _, entry := range requests.Entries {
			if entry.Request.Representation == RepresentationAsset && entry.ExpectedInput == resource.NativeInput && entry.Descriptor.Output == resource.NativeOutput {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("package resource is absent from completed native request catalog: %s", resource.Asset.ResourceURL)
		}
		artifact, ok := artifacts[resource.Path]
		if !ok {
			return nil, fmt.Errorf("missing package delivery artifact")
		}
		if resource.ActiveOpenPath != "" {
			if _, ok := artifacts[resource.ActiveOpenPath]; !ok {
				return nil, fmt.Errorf("missing isolated document delivery artifact")
			}
		}
		resources = append(resources, StaticNavigationResource{resource.NativeInput, resource.Asset.ResourceURL, resource.Path, resource.ActiveOpenPath, artifact.Result.OutputDigest})
	}
	return resources, nil
}
