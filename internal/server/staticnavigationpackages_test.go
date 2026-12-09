package server

import (
	"bytes"
	"context"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func staticNavigationPackageFixture(t *testing.T, base string) (StaticRequestProjection, StaticHTMXProjection, StaticPackageProjection) {
	t.Helper()
	manifest, _, shells, _ := staticHTMXFixture(t, base)
	inventory := staticPackageFixture(t)
	native := prepareStaticPackageNative(t, inventory)
	for i, asset := range inventory.Assets {
		spec, err := (AssetSurfaceProducer{Inventory: inventory}).DescribeSurface(t.Context(), CapturedViewContext{}, asset.Request)
		if err != nil {
			t.Fatal(err)
		}
		request, err := NativeStaticRequest(asset.Request)
		if err != nil {
			t.Fatal(err)
		}
		response, err := staticNativeHTTPResponse(spec.canonicalRequest, *native[i].descriptor)
		if err != nil {
			t.Fatal(err)
		}
		manifest.Objects = append(manifest.Objects, StaticManifestObject{Use: StaticPublicRead, Selector: spec.canonicalRequest, ExpectedInput: spec.InputFingerprint, Descriptor: *native[i].descriptor, Dependencies: []string{}})
		manifest.Routes = append(manifest.Routes, StaticManifestRoute{Request: request, Selector: spec.canonicalRequest, Response: response})
	}
	requests, err := (SurfacePreparer{}).PrepareStaticRequests(t.Context(), manifest, StaticRequestOptions{BasePath: base, ObjectURL: func(d fragmentcache.Descriptor) (string, error) {
		return base + "objects/" + string(d.Output)[7:] + ".bin", nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	htmx, err := (SurfacePreparer{}).PrepareStaticHTMX(t.Context(), requests, shells)
	if err != nil {
		t.Fatal(err)
	}
	packages, err := (SurfacePreparer{}).PrepareStaticPackages(t.Context(), inventory, native, StaticPackageOptions{BasePath: base})
	if err != nil {
		t.Fatal(err)
	}
	return requests, htmx, packages
}

func TestStaticNavigationPackageOwnedMappingAndReopen(t *testing.T) {
	requests, htmx, packages := staticNavigationPackageFixture(t, "/repo/")
	owner := fragmentcache.CacheOwner{SagaRoot: t.TempDir()}
	root := t.TempDir()
	store, err := fragmentcache.Open(root, owner)
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Store: store}
	contextKey, err := surfaceContext("package-navigation").Key()
	if err != nil {
		t.Fatal(err)
	}
	first, err := p.PrepareStaticNavigation(t.Context(), requests, htmx, StaticNavigationOptions{Packages: &packages})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Config.Resources) != len(packages.Resources) {
		t.Fatal("package delivery mapping omitted resources")
	}
	for _, r := range first.Config.Resources {
		if r.ResourceURL == "/pkg/assets/vector.svg" && r.ActiveOpenPath == r.Path {
			t.Fatal("active SVG was conflated with its image preview")
		}
	}
	for _, a := range []StaticRequestArtifact{first.Initializer, first.Bootstrap, first.Launcher} {
		if _, err = p.EnsurePersist(t.Context(), contextKey, a.Result); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := fragmentcache.Open(root, owner)
	if err != nil {
		t.Fatal(err)
	}
	hits := 0
	p.Cache = narrativeLookupFunc(func(k fragmentcache.InputKey, s fragmentcache.Surface, r fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		f, ok := reopened.Lookup(k, s, r)
		if ok {
			hits++
		}
		return f, ok
	})
	again, err := p.PrepareStaticNavigation(t.Context(), requests, htmx, StaticNavigationOptions{Packages: &packages})
	if err != nil || hits != 3 || !bytes.Equal(first.Initializer.Result.Body, again.Initializer.Result.Body) {
		t.Fatal("package mapping did not reuse the normal owning store", err, hits)
	}
}

func TestStaticNavigationPackageRejectsUnownedDeliveryBeforeLookup(t *testing.T) {
	requests, htmx, packages := staticNavigationPackageFixture(t, "/repo/")
	p := SurfacePreparer{Cache: narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		t.Fatal("invalid package reached navigation lookup")
		return fragmentcache.Fragment{}, false
	})}
	for _, name := range []string{"resource", "body", "receipt", "prefix", "catalog"} {
		t.Run(name, func(t *testing.T) {
			changed := packages
			changed.Resources = append([]StaticPackageResource{}, packages.Resources...)
			changed.Artifacts = append([]StaticPackageArtifact{}, packages.Artifacts...)
			r := requests
			switch name {
			case "resource":
				changed.Resources[0].ActiveOpenPath = "/repo/foreign.html"
			case "body":
				changed.Artifacts[0].Result.Body = append(bytes.Clone(changed.Artifacts[0].Result.Body), ' ')
			case "receipt":
				changed.Artifacts[0].Result = cloneStaticPackageResult(changed.Artifacts[0].Result)
				changed.Artifacts[0].Result.Body = append(changed.Artifacts[0].Result.Body, ' ')
				changed.Artifacts[0].Result.OutputDigest = fragmentcache.DigestOutput(changed.Artifacts[0].Result.Body)
				changed.Artifacts[0].Result.descriptor.Output = changed.Artifacts[0].Result.OutputDigest
			case "prefix":
				r.Config.BasePath = "/elsewhere/"
			case "catalog":
				r.Config.Entries = nil
			}
			if _, err := p.PrepareStaticNavigation(context.Background(), r, htmx, StaticNavigationOptions{Packages: &changed}); err == nil {
				t.Fatal("unowned delivery accepted")
			}
		})
	}
	_, bareRequests, bareShells, _ := staticHTMXFixture(t, "/repo/")
	bareHTMX, err := (SurfacePreparer{}).PrepareStaticHTMX(t.Context(), bareRequests, bareShells)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.PrepareStaticNavigation(t.Context(), bareRequests, bareHTMX, StaticNavigationOptions{Packages: &packages}); err == nil {
		t.Fatal("sealed foreign package absent from the completed native catalog was accepted")
	}
}
