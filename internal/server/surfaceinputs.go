package server

import (
	"context"
	"sync"
)

// Implementation inputs use the enclosing preparer's normal lookup/store and
// original owner. They are embedded in the returned body, not public endpoints
// or external descriptor dependency objects. Demand performs no writes; caller
// EnsurePersist publishes units with the same object/descriptor/entry format.
// Only owned input families declaring composition receive the render scope.
// Ordinary producers retain the caller's exact context and execution path.
type surfaceInputComposer interface{ preparesSurfaceInputs() bool }

type surfaceInputPrepare func(context.Context, SurfaceProducer, SurfaceSpec) (PrepareResult, error)
type surfaceInputContextKey struct{}

func (p SurfacePreparer) withSurfaceInputs(ctx context.Context) (context.Context, func() ([]PrepareResult, error)) {
	var mu sync.Mutex
	var inputs []PrepareResult
	var failure error
	prepare := surfaceInputPrepare(func(ctx context.Context, producer SurfaceProducer, spec SurfaceSpec) (PrepareResult, error) {
		child := p
		child.Producer = producer
		ready, err := child.PrepareSurface(ctx, spec)
		if err == nil && (ready.Completion != SurfaceCompleted || ready.descriptor == nil) {
			err = ErrSurfaceNotCompleted
		}
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			if failure == nil {
				failure = err
			}
			return ready, err
		}
		inputs = append(inputs, ready)
		return ready, nil
	})
	return context.WithValue(ctx, surfaceInputContextKey{}, prepare), func() ([]PrepareResult, error) {
		mu.Lock()
		defer mu.Unlock()
		return append([]PrepareResult{}, inputs...), failure
	}
}

// A direct producer render has no owning cache/persistence request; it still
// uses the same native producer/preparer and returns identical owned bytes.
func prepareSurfaceInput(ctx context.Context, producer SurfaceProducer, spec SurfaceSpec) (PrepareResult, error) {
	if prepare, ok := ctx.Value(surfaceInputContextKey{}).(surfaceInputPrepare); ok {
		return prepare(ctx, producer, spec)
	}
	return (SurfacePreparer{Producer: producer}).PrepareSurface(ctx, spec)
}
