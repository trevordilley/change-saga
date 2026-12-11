package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
)

// decodeSurfaceRequest rehydrates only the closed native argument types, then
// requires exact canonical round-trip bytes. No map-based producer arguments,
// future family fallback or URL normalization enters the retained frontier.
func decodeSurfaceRequest(encoded string) (SurfaceRequest, error) {
	return decodeSurfaceRequestAt([]byte(encoded), 0)
}

func decodeSurfaceRequestAt(encoded []byte, depth int) (SurfaceRequest, error) {
	if depth > 1 || len(encoded) > 8192 {
		return SurfaceRequest{}, fmt.Errorf("native request exceeds closed bounds")
	}
	var wire struct {
		Kind           SurfaceKind
		Representation Representation
		LogicalPath    string
		Args           json.RawMessage
	}
	if err := json.Unmarshal(encoded, &wire); err != nil {
		return SurfaceRequest{}, err
	}
	request := SurfaceRequest{Kind: wire.Kind, Representation: wire.Representation, LogicalPath: wire.LogicalPath}
	if wire.Kind == SurfacePageShell {
		var args struct {
			Page       json.RawMessage
			Capability PageCapability
		}
		if err := json.Unmarshal(wire.Args, &args); err != nil {
			return SurfaceRequest{}, err
		}
		page, err := decodeSurfaceRequestAt(args.Page, depth+1)
		if err != nil {
			return SurfaceRequest{}, err
		}
		request.CanonicalArgs = PageShellArgs{Page: page, Capability: args.Capability}
	} else {
		var args any
		switch wire.Kind {
		case SurfaceNarrative:
			args = &NarrativeArgs{}
		case SurfaceDirectoryPage:
			args = &DirectoryPageArgs{}
		case SurfaceProductPage:
			args = &ProductPageArgs{}
		case SurfaceTechnicalPage:
			args = &TechnicalPageArgs{}
		case SurfacePlanPage:
			args = &PlanPageArgs{}
		case SurfaceReviewPage, SurfaceReviewRead:
			args = &ReviewPageArgs{}
		case SurfaceTechnicalInspector:
			args = &TechnicalInspectorArgs{}
		case SurfacePinnedCode:
			args = &PinnedCodeArgs{}
		case SurfaceCoverage:
			args = &CoverageArgs{}
		case SurfaceComparison:
			args = &ComparisonArgs{}
		case SurfaceDeprecationRead:
			args = &DeprecationReadArgs{}
		case SurfaceHistory:
			args = &HistoryArgs{}
		case SurfaceFeedback:
			args = &FeedbackArgs{}
		case SurfaceProductSection:
			args = &ProductSectionArgs{}
		case SurfaceFragmentWrapper:
			args = &FragmentWrapperArgs{}
		case SurfaceAsset, SurfaceVisual:
			args = &AssetArgs{}
		case surfaceStaticNative:
			args = &staticNativeArgs{}
		case surfacePlanTaskEssay:
			args = &planTaskEssayArgs{}
		default:
			return SurfaceRequest{}, fmt.Errorf("unknown retained native request family")
		}
		if err := json.Unmarshal(wire.Args, args); err != nil {
			return SurfaceRequest{}, err
		}
		request.CanonicalArgs = reflect.ValueOf(args).Elem().Interface().(SurfaceArgs)
		if args, ok := request.CanonicalArgs.(DeprecationReadArgs); ok {
			request.CanonicalArgs = hydrateStaticDeprecationArgs(args)
		}
	}
	canonical, err := request.canonical()
	if err != nil {
		return SurfaceRequest{}, err
	}
	if !bytes.Equal(canonical, encoded) {
		return SurfaceRequest{}, fmt.Errorf("noncanonical retained native request")
	}
	return request, nil
}
