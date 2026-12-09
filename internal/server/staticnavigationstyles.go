package server

// Inline native styles are a delivery-DOM adaptation, never a native renderer
// or a source read. The completed parent body and every used font must belong
// to the exact request catalog that the launcher has already verified.
import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime"
	"reflect"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"golang.org/x/net/html"
)

type StaticNavigationStyleSource struct {
	Selector   string                   `json:"selector"`
	Descriptor fragmentcache.Descriptor `json:"descriptor"`
}

type StaticNavigationStyleFont struct {
	Source   StaticNavigationStyleSource `json:"source"`
	Asset    AssetMetadata               `json:"asset"`
	Delivery StaticNavigationResource    `json:"delivery"`
}

type StaticNavigationStyle struct {
	Original string                        `json:"original"`
	Delivery string                        `json:"delivery"`
	Sources  []StaticNavigationStyleSource `json:"sources"`
	Fonts    []StaticNavigationStyleFont   `json:"fonts"`
}

func staticNavigationNativeEntry(config StaticRequestConfig, result PrepareResult) (StaticRequestEntry, error) {
	if !staticHTMXCompletedReceipt(result) {
		return StaticRequestEntry{}, fmt.Errorf("navigation style requires exact completed native body receipt")
	}
	for _, entry := range config.Entries {
		// Legacy narrative descriptors retain their native URN target. The
		// request catalog separately binds that descriptor to its typed selector.
		if entry.ExpectedInput == result.descriptor.Input && reflect.DeepEqual(entry.Descriptor, *result.descriptor) {
			return entry, nil
		}
	}
	return StaticRequestEntry{}, fmt.Errorf("navigation style parent is absent from the completed native request catalog")
}

func staticNavigationStyles(config StaticRequestConfig, resources []StaticNavigationResource, packages *StaticPackageProjection, sources, fonts []PrepareResult) ([]StaticNavigationStyle, error) {
	fontReceipts := map[string]StaticNavigationStyleFont{}
	for _, font := range fonts {
		entry, err := staticNavigationNativeEntry(config, font)
		if err != nil {
			return nil, err
		}
		if err = validateStaticDocumentAsset(font); err != nil {
			return nil, err
		}
		asset := font.Asset
		if entry.Request.Representation != RepresentationAsset || asset.Class != AssetNative || asset.Provenance != AssetNativeFont ||
			(entry.Request.Path != diagram.FontPath && entry.Request.Path != diagram.MonoFontPath) || asset.ResourceURL != entry.Request.Path || font.MediaType != "font/ttf" {
			return nil, fmt.Errorf("navigation style requires captured native diagram font")
		}
		var delivery *StaticNavigationResource
		for i := range resources {
			r := &resources[i]
			if r.ResourceURL == entry.Request.Path && r.NativeInput == entry.ExpectedInput && r.Output == entry.Descriptor.Output && r.ActiveOpenPath == "" {
				delivery = r
				break
			}
		}
		if delivery == nil {
			return nil, fmt.Errorf("navigation style font lacks exact completed package delivery: %s", entry.Request.Path)
		}
		// The package projection was sealed before this call. Bind the native
		// asset classification/provenance to that captured owner too, instead
		// of trusting mutable result metadata independently of its descriptor.
		owned := false
		if packages != nil {
			for _, packaged := range packages.Resources {
				if packaged.NativeInput == entry.ExpectedInput && packaged.NativeOutput == entry.Descriptor.Output && reflect.DeepEqual(packaged.Asset, *asset) {
					owned = true
					break
				}
			}
		}
		if !owned {
			return nil, fmt.Errorf("navigation style font metadata differs from its sealed package owner")
		}
		receipt := StaticNavigationStyleFont{Source: StaticNavigationStyleSource{entry.Selector, entry.Descriptor}, Asset: *asset, Delivery: *delivery}
		if old, exists := fontReceipts[entry.Request.Path]; exists && !reflect.DeepEqual(old, receipt) {
			return nil, fmt.Errorf("ambiguous navigation style font receipt")
		}
		fontReceipts[entry.Request.Path] = receipt
	}
	styles := map[string]*StaticNavigationStyle{}
	for _, source := range sources {
		entry, err := staticNavigationNativeEntry(config, source)
		if err != nil {
			return nil, err
		}
		media, _, err := mime.ParseMediaType(source.MediaType)
		if err != nil || media != "text/html" || entry.Request.Representation == RepresentationAsset || source.Asset != nil {
			return nil, fmt.Errorf("navigation style source requires native HTML, never an authored asset")
		}
		document, err := html.Parse(bytes.NewReader(source.Body))
		if err != nil {
			return nil, err
		}
		var visit func(*html.Node) error
		visit = func(node *html.Node) error {
			if node.Type == html.ElementNode && node.Data == "style" {
				var text strings.Builder
				for child := node.FirstChild; child != nil; child = child.NextSibling {
					if child.Type == html.TextNode {
						text.WriteString(child.Data)
					}
				}
				original := text.String()
				used := map[string]StaticNavigationStyleFont{}
				adapted, err := staticCSSReplace(original, func(value string) (string, error) {
					if value != diagram.FontPath && value != diagram.MonoFontPath {
						return value, nil
					}
					font, ok := fontReceipts[value]
					if !ok {
						return "", fmt.Errorf("missing required captured native inline font receipt: %s", value)
					}
					used[value] = font
					return font.Delivery.Path, nil
				})
				if err != nil {
					return err
				}
				// At the root prefix the URL may already be exact. Retain the
				// evidence even then, so required receipts are never bypassed.
				if len(used) > 0 {
					style := styles[original]
					if style == nil {
						style = &StaticNavigationStyle{Original: original, Delivery: adapted}
						for _, font := range used {
							style.Fonts = append(style.Fonts, font)
						}
						sort.Slice(style.Fonts, func(i, j int) bool { return style.Fonts[i].Delivery.ResourceURL < style.Fonts[j].Delivery.ResourceURL })
						styles[original] = style
					}
					receipt := StaticNavigationStyleSource{entry.Selector, entry.Descriptor}
					found := false
					for _, old := range style.Sources {
						found = found || reflect.DeepEqual(old, receipt)
					}
					if !found {
						style.Sources = append(style.Sources, receipt)
					}
				}
			}
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				if err := visit(child); err != nil {
					return err
				}
			}
			return nil
		}
		if err := visit(document); err != nil {
			return nil, err
		}
	}
	var out []StaticNavigationStyle
	for _, style := range styles {
		sort.Slice(style.Sources, func(i, j int) bool { return style.Sources[i].Selector < style.Sources[j].Selector })
		out = append(out, *style)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Original < out[j].Original })
	// Detach every receipt from the caller before it enters the derived key.
	data, err := json.Marshal(out)
	if err == nil {
		err = json.Unmarshal(data, &out)
	}
	return out, err
}
