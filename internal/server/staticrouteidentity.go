package server

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// Decode only the closed native selector schemas. URL conversion remains the
// explicit NativeStaticRequest adapter, never a mapping inferred from JSON.
func decodeStaticArgs[T SurfaceArgs](raw json.RawMessage) (SurfaceArgs, error) {
	var args T
	err := json.Unmarshal(raw, &args)
	return args, err
}
func parseStaticSelector(selector string) (SurfaceRequest, error) {
	var envelope struct {
		Kind           SurfaceKind
		Representation Representation
		LogicalPath    string
		Args           json.RawMessage
	}
	if err := json.Unmarshal([]byte(selector), &envelope); err != nil {
		return SurfaceRequest{}, err
	}
	request := SurfaceRequest{Kind: envelope.Kind, Representation: envelope.Representation, LogicalPath: envelope.LogicalPath}
	var err error
	switch envelope.Kind {
	case SurfaceFragmentWrapper:
		request.CanonicalArgs, err = decodeStaticArgs[FragmentWrapperArgs](envelope.Args)
	case SurfaceDeprecationRead:
		var args DeprecationReadArgs
		err = json.Unmarshal(envelope.Args, &args)
		if err == nil {
			request.CanonicalArgs = hydrateStaticDeprecationArgs(args)
		}
	case SurfaceNarrative:
		request.CanonicalArgs, err = decodeStaticArgs[NarrativeArgs](envelope.Args)
	case SurfacePlanPage:
		request.CanonicalArgs, err = decodeStaticArgs[PlanPageArgs](envelope.Args)
	case SurfaceProductPage:
		request.CanonicalArgs, err = decodeStaticArgs[ProductPageArgs](envelope.Args)
	case SurfaceTechnicalPage:
		request.CanonicalArgs, err = decodeStaticArgs[TechnicalPageArgs](envelope.Args)
	case SurfaceDirectoryPage:
		request.CanonicalArgs, err = decodeStaticArgs[DirectoryPageArgs](envelope.Args)
	case SurfaceReviewPage, SurfaceReviewRead:
		request.CanonicalArgs, err = decodeStaticArgs[ReviewPageArgs](envelope.Args)
	case SurfaceProductSection:
		request.CanonicalArgs, err = decodeStaticArgs[ProductSectionArgs](envelope.Args)
	case SurfacePinnedCode:
		request.CanonicalArgs, err = decodeStaticArgs[PinnedCodeArgs](envelope.Args)
	case SurfaceComparison:
		request.CanonicalArgs, err = decodeStaticArgs[ComparisonArgs](envelope.Args)
	case SurfaceCoverage:
		request.CanonicalArgs, err = decodeStaticArgs[CoverageArgs](envelope.Args)
	case SurfaceHistory:
		request.CanonicalArgs, err = decodeStaticArgs[HistoryArgs](envelope.Args)
	case SurfaceFeedback:
		request.CanonicalArgs, err = decodeStaticArgs[FeedbackArgs](envelope.Args)
	case SurfaceTechnicalInspector:
		request.CanonicalArgs, err = decodeStaticArgs[TechnicalInspectorArgs](envelope.Args)
	case SurfaceAsset, SurfaceVisual:
		request.CanonicalArgs, err = decodeStaticArgs[AssetArgs](envelope.Args)
	case surfacePlanTaskEssay:
		request.CanonicalArgs, err = decodeStaticArgs[planTaskEssayArgs](envelope.Args)
	case surfaceStaticNative:
		request.CanonicalArgs, err = decodeStaticArgs[staticNativeArgs](envelope.Args)
	case SurfacePageShell:
		var shell struct {
			Page       json.RawMessage
			Capability PageCapability
		}
		if err = json.Unmarshal(envelope.Args, &shell); err == nil {
			var page SurfaceRequest
			page, err = parseStaticSelector(string(shell.Page))
			request.CanonicalArgs = PageShellArgs{Page: page, Capability: shell.Capability}
		}
	default:
		return SurfaceRequest{}, fmt.Errorf("unreviewed native selector kind %s", envelope.Kind)
	}
	if err != nil {
		return SurfaceRequest{}, err
	}
	canonical, err := request.canonical()
	if err != nil || string(canonical) != selector {
		return SurfaceRequest{}, fmt.Errorf("manifest selector is not its exact typed canonical request")
	}
	return request, nil
}
func staticNativeSurfaceIdentity(request SurfaceRequest) (fragmentcache.Surface, fragmentcache.Renderer, error) {
	canonical, err := request.canonical()
	if err != nil || !staticKnownNativeKind(request.Kind) {
		return fragmentcache.Surface{}, fragmentcache.Renderer{}, fmt.Errorf("invalid native request identity")
	}
	surface := fragmentcache.Surface{Target: string(canonical), Representation: string(request.Representation), Version: 1}
	renderer := narrativeRenderer()
	switch request.Kind {
	case SurfaceFragmentWrapper:
		renderer = fragmentWrapperRenderer()
	case SurfaceDeprecationRead:
		renderer = deprecationReadRenderer()
	case SurfaceNarrative:
		args, ok := request.CanonicalArgs.(NarrativeArgs)
		if !ok {
			return surface, renderer, fmt.Errorf("native narrative args required")
		}
		expected, _ := NarrativeSurfaceRequest(args.Target).canonical()
		if string(expected) != string(canonical) {
			return surface, renderer, fmt.Errorf("narrative selection differs from native factory")
		}
		surface = fragmentcache.Surface{Target: args.Target, Representation: "narrative-html", Version: 1}
	case SurfacePinnedCode:
		renderer = pinnedCodeRenderer()
	case SurfaceAsset, SurfaceVisual:
		renderer = assetRenderer()
	}
	return surface, renderer, nil
}
func validateStaticManifestObject(object StaticManifestObject) (SurfaceRequest, error) {
	request, err := parseStaticSelector(object.Selector)
	if err != nil {
		return request, err
	}
	surface, renderer, err := staticNativeSurfaceIdentity(request)
	if err != nil {
		return request, err
	}
	if object.ExpectedInput != object.Descriptor.Input || surface != object.Descriptor.Surface || renderer != object.Descriptor.Renderer {
		return request, fmt.Errorf("manifest descriptor is for a different native selector/surface/renderer")
	}
	for _, input := range object.ImplementationInputs {
		child, err := parseStaticSelector(input.Selector)
		if err != nil {
			return request, err
		}
		expected, renderer, err := staticNativeSurfaceIdentity(child)
		if err != nil || child.Kind != surfacePlanTaskEssay || expected != input.Surface || renderer != input.Renderer || input.ExpectedInput.Validate() != nil {
			return request, fmt.Errorf("invalid private implementation input receipt")
		}
	}
	return request, nil
}

// These receipts disclose expected native implementation inputs without
// promoting them to resource dependencies or preparing them on an outer hit.
// The common native composition context owns their miss-only preparation.
type StaticImplementationInput struct {
	Selector      string                 `json:"selector"`
	ExpectedInput fragmentcache.InputKey `json:"expected_input"`
	Surface       fragmentcache.Surface  `json:"surface"`
	Renderer      fragmentcache.Renderer `json:"renderer"`
}

func staticImplementationInputs(ctx context.Context, spec SurfaceSpec) ([]StaticImplementationInput, error) {
	shell, ok := spec.OwnedInputs.(pageShellInputs)
	if !ok {
		return nil, nil
	}
	content, ok := shell.content.(PlanPageContent)
	if !ok || !content.preparesSurfaceInputs() {
		return nil, nil
	}
	var raw planPageInputs
	if err := json.Unmarshal(content.raw, &raw); err != nil {
		return nil, err
	}
	units, err := describePlanTaskEssays(ctx, raw.Plan)
	if err != nil {
		return nil, err
	}
	receipts := make([]StaticImplementationInput, 0, len(units))
	for _, unit := range units {
		receipts = append(receipts, StaticImplementationInput{Selector: unit.Spec.canonicalRequest, ExpectedInput: unit.Spec.InputFingerprint, Surface: unit.Spec.Surface, Renderer: unit.Spec.Renderer})
	}
	return receipts, ctx.Err()
}
