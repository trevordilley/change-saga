package server

import (
	"context"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/theme"
)

// Incompatibility is tested separately from the same-executable cross-commit
// promise. An alternate renderer is an expected miss, never an identity forced
// onto the exported or ordinary native read path.
func TestStaticCacheAcceptanceRendererThemeAndContextMisses(t *testing.T) {
	counts := &shellTestCounts{}
	content := shellTestContent{Raw: "Native content", Counts: counts}
	shell := shellTestCapture()
	producer := shellTestProducer(&shell, &content)
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Producer: producer, Store: store}
	ctx := context.Background()
	key, err := surfaceContext("compatibility").Key()
	if err != nil {
		t.Fatal(err)
	}
	original := describeShell(t, p, RepresentationFull, PageStaticReadOnly)
	ready, err := p.PrepareSurface(ctx, original)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.EnsurePersist(ctx, key, ready); err != nil {
		t.Fatal(err)
	}
	if _, err = p.PrepareSurface(ctx, original); err != nil || counts.renders != 1 {
		t.Fatal("matching renderer/context did not hit before native projection", err, counts.renders)
	}
	for _, variant := range []string{"theme", "context", "renderer"} {
		t.Run(variant, func(t *testing.T) {
			shell = shellTestCapture()
			var spec SurfaceSpec
			switch variant {
			case "theme":
				shell.Theme = &theme.File{Light: []theme.Override{{Name: "--bg", Value: "#fefefe"}}}
				spec = describeShell(t, p, RepresentationFull, PageStaticReadOnly)
			case "context":
				spec = describeShell(t, p, RepresentationFull, PageLiveReadOnly)
			case "renderer":
				renderer := original.Renderer
				renderer.FormatVersion++
				var err error
				spec, err = NewSurfaceSpec(original.SurfaceRequest, original.OwnedInputs, renderer, original.Dependencies)
				if err != nil {
					t.Fatal(err)
				}
			}
			if spec.InputFingerprint == original.InputFingerprint {
				t.Fatal("incompatible actual inputs alias")
			}
			before := counts.renders
			if _, err := p.PrepareSurface(ctx, spec); err != nil || counts.renders != before+1 {
				t.Fatal("incompatible actual inputs did not miss/render", err, counts.renders)
			}
		})
	}
}
