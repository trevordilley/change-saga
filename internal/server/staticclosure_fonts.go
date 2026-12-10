package server

import (
	"fmt"
	"mime"
	"reflect"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"golang.org/x/net/html"
)

// Reopen the already verified native bytes/receipts. This never calls a producer
// or renders a projection; it supplies exact source evidence to the CSS lexer.
func (v *staticClosureVerifier) nativeResult(selector string) (PrepareResult, bool) {
	for _, entry := range v.entries {
		if entry.Selector != selector {
			continue
		}
		for _, object := range v.p.Native.Objects {
			if object.Selector != selector {
				continue
			}
			var body []byte
			var ok bool
			if entry.AssetPayload != nil {
				body, ok = entry.AssetPayload.Bytes, true
			} else {
				body, ok = v.fileURL(entry.ObjectURL)
			}
			if !ok {
				return PrepareResult{}, false
			}
			descriptor := entry.Descriptor
			return PrepareResult{SurfaceResponse: SurfaceResponse{Completion: SurfaceCompleted, Body: body, MediaType: entry.Response.MediaType, Status: entry.Response.Status, Headers: entry.Response.Headers}, Asset: object.Asset, OutputDigest: descriptor.Output, descriptor: &descriptor}, true
		}
	}
	return PrepareResult{}, false
}

func (v *staticClosureVerifier) verifyPackageFonts() {
	// HTML renditions intentionally share one isolated wrapper path. The exact
	// native input, rather than that physical path alone, selects their source.
	type deliveryKey struct {
		Path  string
		Input fragmentcache.InputKey
	}
	resources := map[deliveryKey]StaticPackageResource{}
	for _, resource := range v.p.PackageResources {
		key := deliveryKey{resource.Path, resource.NativeInput}
		if _, duplicate := resources[key]; duplicate {
			v.issue("package-source", "manifest.json", resource.Path, "duplicate sealed package delivery")
		}
		resources[key] = resource
	}
	seen := map[deliveryKey]bool{}
	for _, delivery := range v.p.Navigation.Resources {
		key := deliveryKey{delivery.Path, delivery.NativeInput}
		if seen[key] {
			v.issue("package-source", "navigation resources", delivery.Path, "duplicate exact native delivery")
		}
		seen[key] = true
		resource, ok := resources[key]
		if !ok || resource.NativeInput != delivery.NativeInput || resource.Asset.ResourceURL != delivery.ResourceURL || resource.ActiveOpenPath != delivery.ActiveOpenPath {
			v.issue("package-source", "navigation resources", delivery.Path, "delivery lacks its exact sealed package source receipt")
			continue
		}
		var source PrepareResult
		for _, object := range v.p.Native.Objects {
			if object.ExpectedInput == resource.NativeInput && object.Descriptor.Output == resource.NativeOutput && reflect.DeepEqual(object.Asset, &resource.Asset) {
				source, ok = v.nativeResult(object.Selector)
				break
			}
		}
		if source.descriptor == nil {
			v.issue("package-source", "navigation resources", resource.Path, "sealed resource differs from exact native asset/source descriptor")
			continue
		}
		media, _, _ := mime.ParseMediaType(source.MediaType)
		if media == "text/html" {
			expected := staticDocumentDeliveryPath(v.p.BasePath+strings.TrimPrefix(resource.Asset.ResourceURL, "/"), source.MediaType)
			if resource.Kind != StaticPackageDocument || resource.Path != expected || resource.ActiveOpenPath != expected {
				v.issue("package-source", "navigation resources", resource.Path, "HTML delivery differs from its native-source directory index")
			}
		}
		if media == "text/css" && source.Asset.Class == AssetNative {
			v.verifyNativeCSSFonts(resource, source)
		}
	}
	if len(resources) != len(v.p.Navigation.Resources) {
		v.issue("package-source", "manifest.json", "package_resources", "sealed package and runtime delivery inventories differ")
	}
}

// Check the consumed native CSS font tokens, their exact source-font receipts,
// and the already produced adaptation's identity/output. Rebuilding an input
// fingerprint is validation; no stylesheet or descriptor is rendered here.
func (v *staticClosureVerifier) verifyNativeCSSFonts(resource StaticPackageResource, source PrepareResult) {
	text, _, err := decodeStaticFontText(source.Body, source.MediaType, false)
	if err != nil {
		v.issue("css-font", resource.Path, "", err.Error())
		return
	}
	inputs := staticFontInputs{Source: *source.Asset, Bytes: source.Body, MediaType: source.MediaType, BasePath: v.p.BasePath, Fonts: []staticFontDependency{}}
	used := map[string]PrepareResult{}
	var expected []string
	_, err = staticCSSReplace(text, func(value string) (string, error) {
		if value != diagram.FontPath && value != diagram.MonoFontPath {
			expected = append(expected, value)
			return value, nil
		}
		font, ok := v.nativeFont(value)
		if !ok {
			return "", fmt.Errorf("missing exact native font receipt %s", value)
		}
		used[value] = font
		expected = append(expected, staticFontDataURL(font, value))
		return value, nil
	})
	if err != nil {
		v.issue("css-font", resource.Path, "", err.Error())
		return
	}
	if len(used) == 0 {
		return
	}
	for _, font := range used {
		inputs.Fonts = append(inputs.Fonts, staticFontDependency{Asset: *font.Asset, Bytes: font.Body, MediaType: font.MediaType})
	}
	sort.Slice(inputs.Fonts, func(i, j int) bool { return inputs.Fonts[i].Asset.ResourceURL < inputs.Fonts[j].Asset.ResourceURL })
	spec, err := NewSurfaceSpec(SurfaceRequest{Kind: "static-font-projection", Representation: RepresentationAsset, LogicalPath: resource.Path, CanonicalArgs: staticFontArgs{Source: resource.Asset.Selection}}, inputs, staticFontRenderer(), nil)
	adaptation := resource.FontAdaptation
	if err != nil || adaptation == nil || resource.Kind != StaticPackageFontCSS || adaptation.Input != spec.InputFingerprint || adaptation.Surface != spec.Surface || adaptation.Renderer != spec.Renderer {
		v.issue("css-font-receipt", resource.Path, "font_adaptation", "used native CSS fonts lack exact source/font-bound adaptation")
		return
	}
	var descriptor *fragmentcache.Descriptor
	for _, projection := range v.p.Projections {
		if projection.Path == resource.Path {
			d := projection.Descriptor
			descriptor = &d
		}
	}
	body, ok := v.fileURL(resource.Path)
	if !ok || descriptor == nil || descriptor.Input != adaptation.Input || descriptor.Output != adaptation.Output || descriptor.Surface != adaptation.Surface || descriptor.Renderer != adaptation.Renderer || fragmentcache.DigestOutput(body) != adaptation.Output {
		v.issue("css-font-output", resource.Path, "font_adaptation", "actual delivered CSS differs from exact adapted descriptor")
		return
	}
	delivered, _, err := decodeStaticFontText(body, source.MediaType, false)
	var actual []string
	if err == nil {
		_, err = staticCSSReplace(delivered, func(value string) (string, error) { actual = append(actual, value); return value, nil })
	}
	if err != nil || !reflect.DeepEqual(expected, actual) {
		v.issue("css-font-bytes", resource.Path, "@font-face src", "consumed delivery font URLs differ from exact native font bytes")
	}
	if err == nil {
		// Only src URL value spans may change. Apply the same lexer to both
		// decoded bodies and erase those values with a CSS-safe marker; every
		// remaining byte, including token wrappers, must stay exact. This
		// validates the allowed transformation without rendering a stylesheet.
		marker := func(string) (string, error) { return "__change_saga_verified_font_src__", nil }
		originalTokens, originalErr := staticCSSReplace(text, marker)
		deliveredTokens, deliveredErr := staticCSSReplace(delivered, marker)
		if originalErr != nil || deliveredErr != nil || originalTokens != deliveredTokens {
			v.issue("css-font-transform", resource.Path, "@font-face src", "delivered CSS changes bytes outside the allowed font URL value spans")
		}
	}
}

func (v *staticClosureVerifier) nativeFont(resourceURL string) (PrepareResult, bool) {
	for _, object := range v.p.Native.Objects {
		if object.Asset != nil && object.Asset.ResourceURL == resourceURL && object.Asset.Class == AssetNative && object.Asset.Provenance == AssetNativeFont {
			result, ok := v.nativeResult(object.Selector)
			if ok && result.MediaType == "font/ttf" && len(result.Body) > 0 {
				return result, true
			}
		}
	}
	return PrepareResult{}, false
}

func (v *staticClosureVerifier) consumeInlineStyle(source string, node *html.Node) {
	var text strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.TextNode {
			text.WriteString(child.Data)
		}
	}
	original := text.String()
	used := map[string]StaticNavigationStyleFont{}
	delivery, err := staticCSSReplace(original, func(value string) (string, error) {
		if value != diagram.FontPath && value != diagram.MonoFontPath {
			return value, nil
		}
		font, ok := v.nativeFont(value)
		if !ok {
			return "", fmt.Errorf("missing native inline font %s", value)
		}
		for _, resource := range v.p.Navigation.Resources {
			if resource.ResourceURL == value && resource.NativeInput == font.descriptor.Input && resource.Output == font.descriptor.Output && resource.ActiveOpenPath == "" && resource.Path == v.p.BasePath+strings.TrimPrefix(value, "/") {
				if _, ok := v.fileURL(resource.Path); !ok {
					return "", fmt.Errorf("missing consumed font delivery %s", resource.Path)
				}
				used[value] = StaticNavigationStyleFont{Source: StaticNavigationStyleSource{Selector: font.descriptor.Surface.Target, Descriptor: *font.descriptor}, Asset: *font.Asset, Delivery: resource}
				return resource.Path, nil
			}
		}
		return "", fmt.Errorf("missing exact consumed native font delivery %s", value)
	})
	if err != nil {
		v.issue("inline-font", source, "style", err.Error())
		return
	}
	if len(used) == 0 {
		return
	}
	entry, ok := v.entries[source]
	if !ok {
		v.issue("inline-font-source", source, "style", "consumed inline style lacks exact native parent")
		return
	}
	if v.inlineStyles == nil {
		v.inlineStyles = map[string]*StaticNavigationStyle{}
	}
	style := v.inlineStyles[original]
	if style == nil {
		style = &StaticNavigationStyle{Original: original, Delivery: delivery}
		for _, font := range used {
			style.Fonts = append(style.Fonts, font)
		}
		sort.Slice(style.Fonts, func(i, j int) bool { return style.Fonts[i].Delivery.ResourceURL < style.Fonts[j].Delivery.ResourceURL })
		v.inlineStyles[original] = style
	}
	receipt := StaticNavigationStyleSource{Selector: entry.Selector, Descriptor: entry.Descriptor}
	for _, old := range style.Sources {
		if reflect.DeepEqual(old, receipt) {
			return
		}
	}
	style.Sources = append(style.Sources, receipt)
}

func (v *staticClosureVerifier) verifyInlineFonts() {
	var expected []StaticNavigationStyle
	for _, style := range v.inlineStyles {
		sort.Slice(style.Sources, func(i, j int) bool { return style.Sources[i].Selector < style.Sources[j].Selector })
		expected = append(expected, *style)
	}
	sort.Slice(expected, func(i, j int) bool { return expected[i].Original < expected[j].Original })
	if !reflect.DeepEqual(expected, v.p.Navigation.Styles) {
		v.issue("inline-font-receipt", "manifest.json", "navigation.styles", "consumed native styles differ from exact parent/source-font/delivery receipts")
	}
}
