package server

import (
	"fmt"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

const StaticNativeFragmentHTTPEnvelope = "native-fragment-http-envelope-v1"
const StaticNativeDescriptorHTTPEnvelope = "native-descriptor-http-envelope-v1"

// Response is the finite native HTTP envelope. Legacy narrative cache objects
// intentionally retain their published header-free format; fragmentContent adds
// no-store outside that cache. Transport must use this receipt without changing
// native object bytes, input identity or normal publication ownership.
type StaticRouteResponse struct {
	Policy    string                 `json:"policy"`
	Status    int                    `json:"status"`
	MediaType string                 `json:"media_type"`
	Headers   []fragmentcache.Header `json:"headers"`
}

func staticNativeHTTPResponse(selector string, descriptor fragmentcache.Descriptor) (StaticRouteResponse, error) {
	selection, err := parseStaticSelector(selector)
	if err != nil {
		return StaticRouteResponse{}, err
	}
	response := StaticRouteResponse{Policy: StaticNativeDescriptorHTTPEnvelope, Status: descriptor.Status, MediaType: descriptor.ContentType, Headers: append([]fragmentcache.Header{}, descriptor.Headers...)}
	if response.Status == 0 {
		response.Status = 200
	}
	if selection.Kind == SurfaceNarrative {
		if selection.LogicalPath != "/api/fragment" || selection.Representation != RepresentationCore {
			return StaticRouteResponse{}, fmt.Errorf("unknown native narrative HTTP envelope")
		}
		if (descriptor.Status != 0 && descriptor.Status != 200) || descriptor.ContentType != "text/html; charset=utf-8" || len(descriptor.Headers) != 0 {
			return StaticRouteResponse{}, fmt.Errorf("legacy narrative object differs from its native header-free HTML format")
		}
		response.Status = 200
		response.MediaType = "text/html; charset=utf-8"
		response.Policy = StaticNativeFragmentHTTPEnvelope
		response.Headers = []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: fragmentcache.CacheNoStore}}
	}
	if err := fragmentcache.ValidateResponseMetadata(response.Status, response.Headers, true); err != nil {
		return StaticRouteResponse{}, err
	}
	return response, nil
}
