package server

import (
	"fmt"
	"strings"
)

// Validate every supplied receipt before document lookup/projection, including
// linked stylesheet receipts not themselves active document selections. This is
// a typed packaging composition, not permission to alter a native result.
func validateStaticDocumentFonts(assets map[AssetArgs][]PrepareResult, fonts []StaticFontResource, basePath string) (map[string][]byte, error) {
	content := map[string][]byte{}
	for _, receipt := range fonts {
		var source *PrepareResult
		for _, candidate := range assets[receipt.Source] {
			if candidate.Asset.ResourceURL == receipt.ResourceURL && candidate.descriptor.Surface == receipt.sourceSurface {
				if source != nil {
					return nil, fmt.Errorf("ambiguous native font adaptation source")
				}
				copy := candidate
				source = &copy
			}
		}
		if source == nil || receipt.ResourceURL == "" {
			return nil, fmt.Errorf("font adaptation lacks exact completed native source/resource URL")
		}
		key := source.descriptor.Surface.Target
		if _, exists := content[key]; exists {
			return nil, fmt.Errorf("duplicate document font adaptation receipt")
		}
		if receipt.Path != basePath+strings.TrimPrefix(source.Asset.ResourceURL, "/") {
			return nil, fmt.Errorf("font adaptation publication prefix differs from document package")
		}
		body, media, err := staticFontContent(*source, receipt)
		if err != nil {
			return nil, err
		}
		if media != source.MediaType {
			return nil, fmt.Errorf("font adaptation changed native document media")
		}
		content[key] = body
	}
	return content, nil
}
