package server

import (
	"context"
	"errors"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"os"
	"path/filepath"
	"testing"
)

func TestPersistCompletedBatchRetainsNativeBytesAndReadiness(t *testing.T) {
	p, spec, key, _ := surfaceFixture(t)
	ready, err := p.PrepareSurface(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	// Shared child results commonly occur in several adapter artifacts.
	parent := ready
	parent.preparedInputs = []PrepareResult{ready, ready}
	denied := errors.New("selected inputs changed")
	p.ValidateContext = func(_ context.Context) error { return denied }
	if err := p.persistCompletedBatch(t.Context(), key, []PrepareResult{parent}); !errors.Is(err, denied) {
		t.Fatalf("changed input boundary accepted: %v", err)
	}
	if _, hit := p.Store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); hit {
		t.Fatal("failed selected input validation published a body")
	}
	p.ValidateContext = nil
	if err := p.persistCompletedBatch(t.Context(), key, []PrepareResult{parent, parent}); err != nil {
		t.Fatal(err)
	}
	got, hit := p.Store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer)
	if !hit || string(got.Body) != string(ready.Body) || got.Descriptor.Output != ready.OutputDigest {
		t.Fatal("batched persistence changed native bytes/descriptor")
	}
	// A subsequent group still consults the store; it has no unbounded
	// success ledger that could hide pruning or incomplete publication.
	store := p.Store.(*fragmentcache.Store)
	objects, err := filepath.Glob(filepath.Join(store.Root(), "objects", "*"))
	if err != nil || len(objects) != 1 {
		t.Fatalf("objects: %v %v", objects, err)
	}
	if err := os.Remove(objects[0]); err != nil {
		t.Fatal(err)
	}
	if err := p.persistCompletedBatch(t.Context(), key, []PrepareResult{parent}); err != nil {
		t.Fatal(err)
	}
	if _, hit := p.Store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); !hit {
		t.Fatal("pruned body was not restored")
	}
	if err := p.persistCompletedBatch(t.Context(), key, []PrepareResult{{SurfaceResponse: SurfaceResponse{Completion: SurfacePending}}}); !errors.Is(err, ErrSurfaceNotCompleted) {
		t.Fatalf("pending body gained readiness: %v", err)
	}
}
