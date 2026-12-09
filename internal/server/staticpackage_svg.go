package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"golang.org/x/net/html/charset"
	"golang.org/x/text/transform"
)

// Explicit packaging response contract: original bytes are base64 image data,
// never an outer script, XML subtree, URL or event handler. Copy only geometry.
const staticPackageSVGTemplate = `<svg xmlns="http://www.w3.org/2000/svg"%s><image x="%s" y="%s" width="%s" height="%s" href="data:image/svg+xml;charset=%s;base64,%s"/></svg>`

var staticPackageLength = regexp.MustCompile(`^(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?(?:px|em|ex|ch|rem|in|cm|mm|pt|pc|%)?$`)
var staticPackageAspectRatio = regexp.MustCompile(`^(?:defer )?(?:none|x(?:Min|Mid|Max)Y(?:Min|Mid|Max)(?: (?:meet|slice))?)$`)

type staticPackageGeometry struct {
	Width       string `json:"width,omitempty"`
	Height      string `json:"height,omitempty"`
	ViewBox     string `json:"view_box,omitempty"`
	X           string `json:"x"`
	Y           string `json:"y"`
	ImageWidth  string `json:"image_width"`
	ImageHeight string `json:"image_height"`
	Encoding    string `json:"encoding"`
	AspectRatio string `json:"aspect_ratio,omitempty"`
}

func staticPackageSVGGeometry(raw PrepareResult) (staticPackageGeometry, error) {
	geometry := staticPackageGeometry{X: "0", Y: "0", ImageWidth: "100%", ImageHeight: "100%"}
	encoding, err := staticDocumentEncoding(raw)
	if err != nil {
		return geometry, err
	}
	geometry.Encoding = encoding
	decoderEncoding, _ := charset.Lookup(encoding)
	if decoderEncoding == nil {
		return geometry, fmt.Errorf("unsupported SVG geometry encoding %s", encoding)
	}
	decoded, _, err := transform.Bytes(decoderEncoding.NewDecoder(), raw.Body)
	if err != nil {
		return geometry, fmt.Errorf("decode SVG geometry: %w", err)
	}
	decoder := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(decoded, []byte{0xef, 0xbb, 0xbf})))
	// Bytes were already decoded with the native document's exact decoder.
	decoder.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }
	for {
		token, err := decoder.Token()
		if err != nil {
			return geometry, fmt.Errorf("SVG requires a safe root geometry receipt: %w", err)
		}
		root, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if root.Name.Local != "svg" || root.Name.Space != "" && root.Name.Space != "http://www.w3.org/2000/svg" {
			return geometry, fmt.Errorf("SVG package document lacks an SVG root")
		}
		seen := map[string]bool{}
		for _, attr := range root.Attr {
			if attr.Name.Space != "" {
				continue
			}
			value := strings.TrimSpace(attr.Value)
			switch attr.Name.Local {
			case "width", "height":
				if seen[attr.Name.Local] || !staticPackageLength.MatchString(value) {
					return geometry, fmt.Errorf("unsafe SVG %s geometry", attr.Name.Local)
				}
				// Bound even syntactically numeric values: infinities are not geometry.
				number := strings.TrimRight(value, "abcdefghijklmnopqrstuvwxyz%")
				n, err := strconv.ParseFloat(number, 64)
				if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
					return geometry, fmt.Errorf("invalid SVG length")
				}
				if attr.Name.Local == "width" {
					geometry.Width = value
				} else {
					geometry.Height = value
				}
			case "viewBox":
				if seen[attr.Name.Local] {
					return geometry, fmt.Errorf("duplicate SVG viewBox")
				}
				numbers := strings.Fields(strings.ReplaceAll(value, ",", " "))
				if len(numbers) != 4 {
					return geometry, fmt.Errorf("SVG viewBox requires four finite coordinates")
				}
				for i, number := range numbers {
					n, err := strconv.ParseFloat(number, 64)
					if err != nil || math.IsInf(n, 0) || math.IsNaN(n) || i > 1 && n < 0 {
						return geometry, fmt.Errorf("invalid SVG viewBox coordinate")
					}
				}
				geometry.ViewBox = strings.Join(numbers, " ")
				geometry.X, geometry.Y, geometry.ImageWidth, geometry.ImageHeight = numbers[0], numbers[1], numbers[2], numbers[3]
			case "preserveAspectRatio":
				value = strings.Join(strings.Fields(value), " ")
				if seen[attr.Name.Local] || !staticPackageAspectRatio.MatchString(value) {
					return geometry, fmt.Errorf("unsafe SVG aspect ratio geometry")
				}
				geometry.AspectRatio = value
			default:
				continue
			}
			seen[attr.Name.Local] = true
		}
		return geometry, nil
	}
}

func staticPackageXMLAttribute(value string) string {
	var encoded bytes.Buffer
	_ = xml.EscapeText(&encoded, []byte(value))
	return encoded.String()
}

func staticPackageSVGEnvelope(source []byte, geometry staticPackageGeometry) []byte {
	var attributes strings.Builder
	for _, attr := range []struct{ name, value string }{{"width", geometry.Width}, {"height", geometry.Height}, {"viewBox", geometry.ViewBox}, {"preserveAspectRatio", geometry.AspectRatio}} {
		if attr.value != "" {
			fmt.Fprintf(&attributes, ` %s="%s"`, attr.name, staticPackageXMLAttribute(attr.value))
		}
	}
	return []byte(fmt.Sprintf(staticPackageSVGTemplate, attributes.String(), staticPackageXMLAttribute(geometry.X), staticPackageXMLAttribute(geometry.Y), staticPackageXMLAttribute(geometry.ImageWidth), staticPackageXMLAttribute(geometry.ImageHeight), staticPackageXMLAttribute(geometry.Encoding), base64.StdEncoding.EncodeToString(source)))
}

type staticPackageArgs struct {
	Kind string `json:"kind"`
}

func (a staticPackageArgs) canonicalSurfaceArgs() ([]byte, error) { return json.Marshal(a) }

type staticPackageInputs struct {
	Kind              string                          `json:"kind"`
	BasePath          string                          `json:"base_path"`
	Resource          *StaticPackageResource          `json:"resource,omitempty"`
	Source            []byte                          `json:"source,omitempty"`
	MediaType         string                          `json:"media_type,omitempty"`
	Geometry          staticPackageGeometry           `json:"geometry"`
	Resources         []StaticPackageResource         `json:"resources,omitempty"`
	SchemeVariants    []StaticPackageResource         `json:"scheme_variants,omitempty"`
	InternalResources []StaticPackageInternalResource `json:"internal_checks,omitempty"`
	ExternalLinks     []ExternalAssetLink             `json:"external_links,omitempty"`
}

func (i staticPackageInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	if i.Kind == "svg-image-envelope" {
		// Native receipts were validated by the package adapter. This body uses
		// only actual image bytes and safe geometry, independent of provenance,
		// page chrome, build identity and other publication metadata.
		data, err := json.Marshal(struct {
			Source   []byte                `json:"source"`
			Geometry staticPackageGeometry `json:"geometry"`
		}{i.Source, i.Geometry})
		return []fragmentcache.InputValue{{Name: "static-svg-image-envelope", Value: data}}, err
	}
	data, err := json.Marshal(i)
	return []fragmentcache.InputValue{{Name: "static-package-projection", Value: data}}, err
}
func staticPackageRenderer(kind string) fragmentcache.Renderer {
	if kind == "resource-manifest" {
		return fragmentcache.Renderer{ID: "static-packages/resource-manifest-v4", FormatVersion: 4}
	}
	return fragmentcache.Renderer{ID: "static-packages/svg-image-envelope-v2/" + staticDocumentHash([]byte(staticPackageSVGTemplate)), FormatVersion: 2}
}
func (p SurfacePreparer) prepareStaticPackage(ctx context.Context, logical string, inputs staticPackageInputs) (PrepareResult, error) {
	request := SurfaceRequest{Kind: "static-package-projection", Representation: RepresentationAsset, LogicalPath: logical, CanonicalArgs: staticPackageArgs{Kind: inputs.Kind}}
	if inputs.Kind == "resource-manifest" {
		request.Representation = RepresentationJSON
	}
	spec, err := NewSurfaceSpec(request, inputs, staticPackageRenderer(inputs.Kind), nil)
	if err != nil {
		return PrepareResult{}, err
	}
	projector := p
	projector.Producer = staticPackageProducer{}
	return projector.PrepareSurface(ctx, spec)
}

type staticPackageProducer struct{}

func (staticPackageProducer) DescribeSurface(context.Context, CapturedViewContext, SurfaceRequest) (SurfaceSpec, error) {
	return SurfaceSpec{}, fmt.Errorf("static packages require owned completed native receipts")
}
func (staticPackageProducer) DiscoverReadDependencies(ctx context.Context, _ SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	return nil, ctx.Err()
}
func (staticPackageProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	inputs, ok := spec.OwnedInputs.(staticPackageInputs)
	if !ok {
		return SurfaceResponse{}, fmt.Errorf("static package requires typed projection inputs")
	}
	var body []byte
	media := "image/svg+xml"
	switch inputs.Kind {
	case "svg-image-envelope":
		body = staticPackageSVGEnvelope(inputs.Source, inputs.Geometry)
	case "resource-manifest":
		media = "application/json"
		var err error
		body, err = json.Marshal(struct {
			Resources         []StaticPackageResource         `json:"resources"`
			SchemeVariants    []StaticPackageResource         `json:"scheme_variants,omitempty"`
			InternalResources []StaticPackageInternalResource `json:"internal_checks"`
			ExternalLinks     []ExternalAssetLink             `json:"external_linkouts"`
		}{inputs.Resources, inputs.SchemeVariants, inputs.InternalResources, inputs.ExternalLinks})
		if err != nil {
			return SurfaceResponse{}, err
		}
	default:
		return SurfaceResponse{}, fmt.Errorf("unsupported package projection %q", inputs.Kind)
	}
	return SurfaceResponse{Completion: SurfaceCompleted, Status: 200, MediaType: media, Body: body}, nil
}
