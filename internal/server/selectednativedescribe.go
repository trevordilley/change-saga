package server

import (
	"context"
	"fmt"

	"github.com/twentyideas/changesaga/internal/prepdiag"
)

// The same native factory/competing-owner/registration path serves both the
// legacy finite walk and retained work. Nothing returned outlives this catalog.
func (n *selectedNativeCatalog) describeNative(ctx context.Context, request SurfaceRequest, producer SurfaceProducer) (SurfaceSpec, SurfaceProducer, error) {
	c := n.capture
	key, err := request.canonical()
	if err != nil {
		return SurfaceSpec{}, nil, err
	}
	if n.acquireRequest != nil {
		acquireCtx, end := prepdiag.Span(ctx, "native_acquisition", string(key))
		err := n.acquireRequest(acquireCtx, request)
		end()
		if err != nil {
			return SurfaceSpec{}, nil, err
		}
	}
	if err := n.registerExpectedInputs(ctx, request, string(key)); err != nil {
		return SurfaceSpec{}, nil, fmt.Errorf("native expected %s: %w", key, err)
	}
	if request.Kind == SurfaceAsset || request.Kind == SurfaceVisual {
		if owned, ok := c.registry.specs[string(key)]; ok {
			producer = owned.producer
		}
	}
	if producer == nil && request.Kind == SurfacePageShell {
		args, ok := request.CanonicalArgs.(PageShellArgs)
		if !ok {
			return SurfaceSpec{}, nil, fmt.Errorf("invalid native shell selector")
		}
		producer = c.pages[args.Page.Kind]
	}
	if producer == nil {
		if old, ok := c.registry.specs[string(key)]; ok {
			producer = old.producer
		} else if page, ok := c.pages[request.Kind]; ok {
			producer = staticCorePageProducer{page}
		} else {
			producer = c.owners[request.Kind].Producer
		}
	}
	describer := producer
	if request.Kind == surfaceStaticNative && request.LogicalPath == "/decks" {
		describer = c.registry
	}
	ctx, end := prepdiag.Span(ctx, "describe_peer_register", string(key))
	defer end()
	spec, err := describeStaticNative(ctx, c.selected.View, describer, request)
	if err == nil {
		spec, err = c.withPeerReads(ctx, spec)
	}
	if err == nil && c.nativeAbsence(spec) {
		return spec, producer, nil
	}
	if err == nil {
		err = c.registerVisuals(ctx, spec)
	}
	if err == nil {
		err = c.registry.Register(spec, producer)
		if err == nil {
			spec, err = c.registry.DescribeSurface(ctx, c.selected.View, request)
		}
	}
	return spec, producer, err
}

func (n *selectedNativeCatalog) EnumerateReadSurfaces(ctx context.Context, view CapturedViewContext, yield func(CatalogSurface) error) error {
	if n.frontier != nil {
		return n.enumerateRetainedReadSurfaces(ctx, view, yield)
	}
	return n.enumerateLegacyReadSurfaces(ctx, view, yield)
}
