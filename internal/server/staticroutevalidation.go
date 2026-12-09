package server

import (
	"context"
	"fmt"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// This closed set names audited native families, including internal composition
// units. Reviewed helper families are added explicitly with their input schema;
// an arbitrary kind/producer pair is not a portable completed-body capability.
func staticKnownNativeKind(kind SurfaceKind) bool {
	switch kind {
	case SurfaceNarrative, SurfacePageShell, SurfacePlanPage, SurfaceProductPage, SurfaceTechnicalPage, SurfaceDirectoryPage, SurfaceReviewPage, SurfaceReviewRead, SurfaceProductSection, SurfacePinnedCode, SurfaceComparison, SurfaceCoverage, SurfaceHistory, SurfaceFeedback, SurfaceTechnicalInspector, SurfaceAsset, SurfaceVisual, surfacePlanTaskEssay, surfaceStaticNative:
		return true
	}
	return false
}
func validateStaticOwnedSpec(spec SurfaceSpec) error {
	inputs, args := false, false
	switch spec.Kind {
	case SurfaceNarrative:
		_, inputs = spec.OwnedInputs.(NarrativeSurfaceInputs)
		_, args = spec.CanonicalArgs.(NarrativeArgs)
	case SurfacePageShell:
		_, inputs = spec.OwnedInputs.(pageShellInputs)
		_, args = spec.CanonicalArgs.(PageShellArgs)
	case SurfacePlanPage:
		_, inputs = spec.OwnedInputs.(pageShellInputs)
		_, args = spec.CanonicalArgs.(PlanPageArgs)
	case SurfaceProductPage:
		_, inputs = spec.OwnedInputs.(pageShellInputs)
		_, args = spec.CanonicalArgs.(ProductPageArgs)
	case SurfaceTechnicalPage:
		_, inputs = spec.OwnedInputs.(pageShellInputs)
		_, args = spec.CanonicalArgs.(TechnicalPageArgs)
	case SurfaceDirectoryPage:
		_, inputs = spec.OwnedInputs.(pageShellInputs)
		_, args = spec.CanonicalArgs.(DirectoryPageArgs)
	case SurfaceReviewPage:
		_, inputs = spec.OwnedInputs.(pageShellInputs)
		_, args = spec.CanonicalArgs.(ReviewPageArgs)
	case SurfaceReviewRead:
		_, inputs = spec.OwnedInputs.(reviewReadInputs)
		_, args = spec.CanonicalArgs.(ReviewPageArgs)
	case SurfaceProductSection:
		_, inputs = spec.OwnedInputs.(productSectionInputs)
		_, args = spec.CanonicalArgs.(ProductSectionArgs)
	case SurfacePinnedCode:
		_, inputs = spec.OwnedInputs.(PinnedCodeSurfaceInputs)
		_, args = spec.CanonicalArgs.(PinnedCodeArgs)
	case SurfaceComparison:
		_, inputs = spec.OwnedInputs.(ComparisonSurfaceInputs)
		_, args = spec.CanonicalArgs.(ComparisonArgs)
	case SurfaceCoverage:
		_, inputs = spec.OwnedInputs.(CoverageSurfaceInputs)
		_, args = spec.CanonicalArgs.(CoverageArgs)
	case SurfaceHistory:
		_, inputs = spec.OwnedInputs.(HistorySurfaceInputs)
		_, args = spec.CanonicalArgs.(HistoryArgs)
	case SurfaceFeedback:
		_, inputs = spec.OwnedInputs.(FeedbackSurfaceInputs)
		_, args = spec.CanonicalArgs.(FeedbackArgs)
	case SurfaceTechnicalInspector:
		_, inputs = spec.OwnedInputs.(technicalInspectorInputs)
		_, args = spec.CanonicalArgs.(TechnicalInspectorArgs)
	case SurfaceAsset, SurfaceVisual:
		_, inputs = spec.OwnedInputs.(AssetSurfaceInputs)
		_, args = spec.CanonicalArgs.(AssetArgs)
	case surfacePlanTaskEssay:
		_, inputs = spec.OwnedInputs.(planTaskEssayInputs)
		_, args = spec.CanonicalArgs.(planTaskEssayArgs)
	case surfaceStaticNative:
		_, inputs = spec.OwnedInputs.(staticNativeInputs)
		_, args = spec.CanonicalArgs.(staticNativeArgs)
	}
	if !inputs || !args {
		return fmt.Errorf("native family %s requires its audited owning input/argument schema, got %T/%T", spec.Kind, spec.OwnedInputs, spec.CanonicalArgs)
	}
	canonical, err := spec.SurfaceRequest.canonical()
	if err != nil {
		return err
	}
	expectedSurface := fragmentcache.Surface{Target: string(canonical), Representation: string(spec.Representation), Version: 1}
	expectedRenderer := narrativeRenderer()
	switch spec.Kind {
	case SurfaceNarrative:
		request := NarrativeSurfaceRequest(spec.CanonicalArgs.(NarrativeArgs).Target)
		expectedRequest, err := request.canonical()
		if err != nil || string(expectedRequest) != string(canonical) {
			return fmt.Errorf("narrative selection differs from native factory")
		}
		expectedSurface = fragmentcache.Surface{Target: spec.CanonicalArgs.(NarrativeArgs).Target, Representation: "narrative-html", Version: 1}
	case SurfacePinnedCode:
		expectedRenderer = pinnedCodeRenderer()
	case SurfaceAsset, SurfaceVisual:
		expectedRenderer = assetRenderer()
	}
	if spec.Surface != expectedSurface || spec.Renderer != expectedRenderer {
		return fmt.Errorf("native family %s has incompatible surface/renderer identity", spec.Kind)
	}
	return nil
}
func (f StaticNativeFamily) Validate() error {
	if f.Producer == nil || len(f.Kinds) == 0 {
		return fmt.Errorf("native family requires producer and explicit kind whitelist")
	}
	seen := map[SurfaceKind]bool{}
	for _, kind := range f.Kinds {
		if !staticKnownNativeKind(kind) || seen[kind] {
			return fmt.Errorf("unreviewed or duplicate native family kind %q", kind)
		}
		seen[kind] = true
	}
	return nil
}
func staticKindIn(kind SurfaceKind, allowed []SurfaceKind) bool {
	for _, candidate := range allowed {
		if candidate == kind {
			return true
		}
	}
	return false
}
func describeStaticNative(ctx context.Context, view CapturedViewContext, producer SurfaceProducer, request SurfaceRequest) (SurfaceSpec, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	expected, err := request.canonical()
	if err != nil {
		return SurfaceSpec{}, err
	}
	if producer == nil {
		return SurfaceSpec{}, fmt.Errorf("native producer required")
	}
	spec, err := producer.DescribeSurface(ctx, view, request)
	if err != nil {
		return SurfaceSpec{}, err
	}
	actual, err := spec.SurfaceRequest.canonical()
	if err != nil || string(actual) != string(expected) || spec.canonicalRequest != string(expected) {
		return SurfaceSpec{}, fmt.Errorf("native producer described a different request than its declared selection")
	}
	spec, err = settleStaticSpec(ctx, spec)
	if err != nil {
		return SurfaceSpec{}, err
	}
	actual, err = spec.SurfaceRequest.canonical()
	if err != nil || string(actual) != string(expected) || spec.canonicalRequest != string(expected) {
		return SurfaceSpec{}, fmt.Errorf("native readiness changed selected request")
	}
	if err = validateStaticOwnedSpec(spec); err != nil {
		return SurfaceSpec{}, err
	}
	return spec, ctx.Err()
}
