package server

import (
	"context"
	"fmt"
	"mime"

	"github.com/twentyideas/changesaga/internal/fragmentcache"

	"github.com/twentyideas/changesaga/internal/prepdiag"
)

// Entry aliases can have a different containment root from the same package's
// sibling-file URLs (native review/Plan visuals are an example). Prepare each
// stylesheet/SVG with its owning capture's exact boundary and all font inputs;
// the accepted sealed receipts are then validated against the complete native
// inventory by PrepareStaticPackages. No URL-alias inference happens here.
func prepareStaticExportFonts(ctx context.Context, p SurfacePreparer, completed []PrepareResult, base string, boundaries map[string]StaticFontPackage) (StaticFontProjection, error) {
	ctx, diagEnd := prepdiag.Span(ctx, "font_projection", "")
	defer diagEnd()
	projection := StaticFontProjection{Resources: []StaticFontResource{}}
	var dependencies []PrepareResult
	var sources []PrepareResult
	for _, result := range completed {
		if !staticHTMXCompletedReceipt(result) || result.Asset == nil {
			return StaticFontProjection{}, fmt.Errorf("font preparation requires completed native assets")
		}
		media, _, err := mime.ParseMediaType(result.MediaType)
		if err != nil {
			return StaticFontProjection{}, err
		}
		if (media == "text/css" || media == "image/svg+xml") && result.Asset.ResourceURL != "" {
			sources = append(sources, result)
		} else {
			dependencies = append(dependencies, result)
		}
	}
	for _, source := range sources {
		options := StaticFontOptions{BasePath: base}
		if boundary, ok := boundaries[source.descriptor.Surface.Target]; ok {
			options.Packages = []StaticFontPackage{boundary}
		} else if source.Asset.Class != AssetNative {
			return StaticFontProjection{}, fmt.Errorf("native asset %s lacks owning containment receipt", source.Asset.ResourceURL)
		}
		inputs := append(append([]PrepareResult{}, dependencies...), source)
		part, err := p.PrepareStaticFonts(ctx, inputs, options)
		if err != nil {
			return StaticFontProjection{}, err
		}
		for _, receipt := range part.Resources {
			if receipt.sourceInput != source.descriptor.Input || receipt.sourceOutput != fragmentcache.DigestOutput(source.Body) {
				return StaticFontProjection{}, fmt.Errorf("font owner returned unrelated source receipt")
			}
			projection.Resources = append(projection.Resources, receipt)
		}
	}
	return projection, ctx.Err()
}
