package server

import "context"

// A request-scoped miss observer receives immutable identity strings only. It
// cannot mutate captured inputs or influence lookup, rendering or persistence.
// Nested preparation inherits this context through the existing composition.
type surfaceRenderObserverKey struct{}
type surfaceRenderEvent struct {
	Kind, Path, Representation, CanonicalRequest, Input string
}

func observeSurfaceRender(ctx context.Context, spec SurfaceSpec) {
	if observe, ok := ctx.Value(surfaceRenderObserverKey{}).(func(surfaceRenderEvent)); ok {
		observe(surfaceRenderEvent{Kind: string(spec.Kind), Path: spec.LogicalPath, Representation: string(spec.Representation), CanonicalRequest: spec.canonicalRequest, Input: string(spec.InputFingerprint)})
	}
}
