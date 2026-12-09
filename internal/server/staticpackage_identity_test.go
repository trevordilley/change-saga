package server

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

type staticPackageEnvelopeLookup struct {
	narrativeLookup
	lookups, hits int
}

func (c *staticPackageEnvelopeLookup) Lookup(key fragmentcache.InputKey, surface fragmentcache.Surface, renderer fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
	hit, ok := c.narrativeLookup.Lookup(key, surface, renderer)
	if renderer == staticPackageRenderer("svg-image-envelope") {
		c.lookups++
		if ok {
			c.hits++
		}
	}
	return hit, ok
}
func staticPackageVectorResult(t *testing.T, projection StaticPackageProjection) PrepareResult {
	t.Helper()
	for _, artifact := range projection.Artifacts {
		if artifact.Kind == StaticPackageSVGPreview && strings.HasSuffix(artifact.Path, "/assets/vector.svg") {
			return artifact.Result
		}
	}
	t.Fatal("missing vector envelope")
	return PrepareResult{}
}

func TestStaticPackagesEnvelopeKeysOnlyActualSourceAndGeometry(t *testing.T) {
	ctx := context.Background()
	inventory := staticPackageFixture(t)
	native := prepareStaticPackageNative(t, inventory)
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Store: cache}
	options := StaticPackageOptions{BasePath: "/org/repo/"}
	first, err := p.PrepareStaticPackages(ctx, inventory, native, options)
	if err != nil {
		t.Fatal(err)
	}
	envelope := staticPackageVectorResult(t, first)
	key, _ := surfaceContext("envelope-actual-inputs").Key()
	if _, err := p.EnsurePersist(ctx, key, envelope); err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"native-receipt", "source-bytes", "source-geometry"} {
		t.Run(change, func(t *testing.T) {
			altered := staticPackageFixture(t)
			for i := range altered.Assets {
				asset := &altered.Assets[i]
				if !strings.HasSuffix(asset.ResourceURL, "/assets/vector.svg") {
					continue
				}
				switch change {
				case "native-receipt":
					asset.Inputs.Source.Commit = "different-valid-source-pin"
				case "source-bytes":
					asset.Inputs.Bytes = append(asset.Inputs.Bytes, '\n')
				case "source-geometry":
					asset.Inputs.Bytes = bytes.Replace(asset.Inputs.Bytes, []byte(`width="80"`), []byte(`width="81"`), 1)
				}
				asset.Inputs.Source.Digest = coderef.DigestBytes(asset.Inputs.Bytes)
			}
			lookup := &staticPackageEnvelopeLookup{narrativeLookup: cache}
			got, err := (SurfacePreparer{Cache: lookup}).PrepareStaticPackages(ctx, altered, prepareStaticPackageNative(t, altered), options)
			if err != nil {
				t.Fatal(err)
			}
			current := staticPackageVectorResult(t, got)
			same := current.descriptor.Input == envelope.descriptor.Input
			if change == "native-receipt" {
				if !same || lookup.lookups != 1 || lookup.hits != 1 || !bytes.Equal(current.Body, envelope.Body) || got.Manifest.descriptor.Input == first.Manifest.descriptor.Input {
					t.Fatal("valid provenance change invalidated same envelope or was lost from manifest")
				}
			} else if same || lookup.hits != 0 || bytes.Equal(current.Body, envelope.Body) {
				t.Fatal("actual source/geometry change reused old envelope")
			}
		})
	}
	// A direct typed-input counterfactual checks independently consumed geometry;
	// opaque metadata/base changes do not become accidental renderer inputs.
	var raw PrepareResult
	for _, candidate := range native {
		if strings.HasSuffix(candidate.Asset.ResourceURL, "/assets/vector.svg") {
			raw = candidate
		}
	}
	geometry, err := staticPackageSVGGeometry(raw)
	if err != nil {
		t.Fatal(err)
	}
	logical := "/org/repo/pkg/assets/vector.svg"
	metadata := StaticPackageResource{NativeInput: "different", NativeOutput: "different", Path: "/unrelated/metadata"}
	got, err := p.prepareStaticPackage(ctx, logical, staticPackageInputs{Kind: "svg-image-envelope", BasePath: "/unrelated/", Resource: &metadata, Source: raw.Body, Geometry: geometry})
	if err != nil || got.descriptor.Input != envelope.descriptor.Input {
		t.Fatalf("unconsumed packaging metadata entered envelope identity: %v", err)
	}
	geometry.Width = "81"
	different, err := p.prepareStaticPackage(ctx, logical, staticPackageInputs{Kind: "svg-image-envelope", Source: raw.Body, Geometry: geometry})
	if err != nil || different.descriptor.Input == envelope.descriptor.Input || bytes.Equal(different.Body, envelope.Body) {
		t.Fatalf("consumed geometry missing from input identity: %v", err)
	}
	expected := fragmentcache.Renderer{ID: "static-packages/svg-image-envelope-v2/" + staticDocumentHash([]byte(staticPackageSVGTemplate)), FormatVersion: 2}
	if staticPackageRenderer("svg-image-envelope") != expected || staticPackageRenderer("resource-manifest") != (fragmentcache.Renderer{ID: "static-packages/resource-manifest-v4", FormatVersion: 4}) {
		t.Fatal("package renderer depends on something outside explicit adapter contracts")
	}
}
