package server

import (
	"bytes"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func staticRequestActiveAssetFixture(t *testing.T) (StaticManifest, StaticRequestOptions, PrepareResult) {
	t.Helper()
	manifest, _, options := staticRequestFixture(t)
	raw, spec := staticDocumentAsset(t, "read.svg", "image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>parent.document.body.dataset.escaped='yes'</script></svg>`))
	request, err := NativeStaticRequest(spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	response, err := staticNativeHTTPResponse(spec.canonicalRequest, *raw.descriptor)
	if err != nil {
		t.Fatal(err)
	}
	manifest.Objects = append(manifest.Objects, StaticManifestObject{Use: StaticPublicRead, Selector: spec.canonicalRequest, ExpectedInput: spec.InputFingerprint, Descriptor: *raw.descriptor, Dependencies: []string{}, Asset: raw.Asset})
	manifest.Routes = append(manifest.Routes, StaticManifestRoute{Request: request, Selector: spec.canonicalRequest, Response: response})
	options.ActiveAssets = []PrepareResult{raw}
	return manifest, options, raw
}

func TestStaticRequestsActiveAssetPayloadNormalOwnerAndOriginalIdentity(t *testing.T) {
	manifest, options, raw := staticRequestActiveAssetFixture(t)
	owner := fragmentcache.CacheOwner{SagaRoot: t.TempDir()}
	root := t.TempDir()
	store, err := fragmentcache.Open(root, owner)
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Store: store}
	projection, err := p.PrepareStaticRequests(t.Context(), manifest, options)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range projection.Config.Entries {
		if entry.AssetPayload != nil {
			found = true
			if !bytes.Equal(entry.AssetPayload.Bytes, raw.Body) || entry.Descriptor.Output != raw.OutputDigest || entry.ExpectedInput != raw.descriptor.Input {
				t.Fatal("inert delivery replaced the original native receipt")
			}
		}
	}
	if !found || bytes.Contains(projection.Initializer.Result.Body, raw.Body) {
		t.Fatal("active source was omitted or inserted as executable initializer markup")
	}
	for _, result := range []PrepareResult{raw, projection.Initializer.Result, projection.Bootstrap.Result} {
		if _, err = p.EnsurePersist(t.Context(), manifest.Context, result); err != nil {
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
	again, err := p.PrepareStaticRequests(t.Context(), manifest, options)
	if err != nil || hits != 2 || !bytes.Equal(again.Initializer.Result.Body, projection.Initializer.Result.Body) {
		t.Fatal("active transport did not reuse the normal original-owner store", err, hits)
	}
	if native, ok := reopened.Lookup(raw.descriptor.Input, raw.descriptor.Surface, raw.descriptor.Renderer); !ok || !bytes.Equal(native.Body, raw.Body) {
		t.Fatal("ordinary raw native asset was not warmed unchanged")
	}
}

func TestStaticRequestsRejectEditedActiveAssetBeforeLookup(t *testing.T) {
	manifest, options, raw := staticRequestActiveAssetFixture(t)
	p := SurfacePreparer{Cache: narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		t.Fatal("invalid active asset reached projection lookup")
		return fragmentcache.Fragment{}, false
	})}
	for _, name := range []string{"body", "metadata", "descriptor", "missing-owner", "duplicate"} {
		t.Run(name, func(t *testing.T) {
			m, o := manifest, options
			changed := cloneStaticPackageResult(raw)
			switch name {
			case "body":
				changed.Body = append(changed.Body, ' ')
			case "metadata":
				changed.Asset.Source.Commit = "different"
			case "descriptor":
				changed.Body = append(changed.Body, ' ')
				changed.OutputDigest = fragmentcache.DigestOutput(changed.Body)
				changed.descriptor.Output = changed.OutputDigest
			case "missing-owner":
				m.Objects = m.Objects[:len(m.Objects)-1]
				m.Routes = m.Routes[:len(m.Routes)-1]
			}
			o.ActiveAssets = []PrepareResult{changed}
			if name == "duplicate" {
				o.ActiveAssets = append(o.ActiveAssets, changed)
			}
			if _, err := p.PrepareStaticRequests(t.Context(), m, o); err == nil {
				t.Fatal("invalid active native receipt accepted")
			}
		})
	}
}
