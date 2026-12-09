package server

import (
	"fmt"
	"slices"
)

// JSON emits base64 only. A fixed trusted initializer carries this inert data;
// authored markup is never parsed/executed on the Saga document's origin.
type StaticRequestAssetPayload struct {
	Bytes []byte `json:"bytes"`
}

func staticRequestAssetPayloads(manifest StaticManifest, results []PrepareResult) (map[string]*StaticRequestAssetPayload, error) {
	objects := map[string]StaticManifestObject{}
	for _, object := range manifest.Objects {
		objects[object.Selector] = object
	}
	public := map[string]bool{}
	for _, route := range manifest.Routes {
		if route.Request.Representation == RepresentationAsset {
			public[route.Selector] = true
		}
	}
	payloads := map[string]*StaticRequestAssetPayload{}
	for _, result := range results {
		if err := validateStaticDocumentAsset(result); err != nil {
			return nil, err
		}
		if authoredClass(result.MediaType) != AssetActive {
			return nil, fmt.Errorf("inert request payload requires an active native asset")
		}
		d := result.descriptor
		object, ok := objects[d.Surface.Target]
		if !ok || !public[object.Selector] || object.Use != StaticPublicRead || object.Asset == nil || *object.Asset != *result.Asset || object.ExpectedInput != d.Input || object.Descriptor.Output != d.Output || object.Descriptor.Surface != d.Surface || object.Descriptor.Renderer != d.Renderer || object.Descriptor.ContentType != d.ContentType || !slices.Equal(object.Descriptor.Headers, d.Headers) || !slices.Equal(object.Descriptor.Dependencies, d.Dependencies) {
			return nil, fmt.Errorf("active request payload differs from its completed native manifest owner")
		}
		if _, exists := payloads[object.Selector]; exists {
			return nil, fmt.Errorf("duplicate active request payload")
		}
		payloads[object.Selector] = &StaticRequestAssetPayload{Bytes: append([]byte{}, result.Body...)}
	}
	return payloads, nil
}
