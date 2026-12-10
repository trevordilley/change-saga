package server

import (
	"bytes"
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// The hosted boundary owns URL-to-key mapping. Storage receives the opaque raw
// UTF-8 key, not an URL and not a twice-unescaped native filename.
func TestSharedHostedOpaquePackageKeyMappingDecodesOnce(t *testing.T) {
	const file = "%2e%2e/café % ?#.txt"
	const base = "/hosted/project/views/opaque/"
	body := []byte("owned passive native package resource\n")
	logical := (&url.URL{Path: "/f/story/assets/" + file}).EscapedPath()
	result, spec := staticDocumentAssetAt(t, file, logical, "text/plain; charset=utf-8", body)
	inputs := spec.OwnedInputs.(AssetSurfaceInputs)
	inventory := &AssetInventory{Assets: []CapturedAsset{{Request: spec.SurfaceRequest, Inputs: inputs, ResourceURL: inputs.ResourceURL}}}
	captured := surfaceContext("")
	captured.Snapshot = fragmentcache.SnapshotIdentity{Kind: fragmentcache.CommittedSnapshot, Commit: strings.Repeat("c", 40)}
	p := SurfacePreparer{}
	projection, err := p.PrepareSharedHostedWithOptions(t.Context(), captured, []SurfaceSpec{spec}, SharedHostedOptions{BasePath: base, ObjectBasePath: "/hosted/project/objects/"})
	if err != nil {
		t.Fatal(err)
	}
	packages, err := p.PrepareStaticPackages(t.Context(), inventory, []PrepareResult{result}, StaticPackageOptions{BasePath: base})
	if err != nil {
		t.Fatal(err)
	}
	request, err := NativeStaticRequest(spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	ready, err := p.PrepareSharedHostedReady(t.Context(), captured, projection, request, SharedHostedReadyOptions{Units: []SharedHostedUnit{{spec, result}}, Packages: &packages})
	if err != nil {
		t.Fatal(err)
	}
	mapped := map[string]string{}
	publication, err := NewSharedHostedPublication(captured, projection, ready, func(path string) (string, error) {
		key, err := url.PathUnescape(strings.TrimPrefix(path, "/"))
		mapped[path] = key
		return key, err
	})
	if err != nil {
		t.Fatal(err)
	}
	client := newHostedPublishClient()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err = publication.Publish(ctx, fragmentcache.SharedOptions{UploadBucket: "test-bucket", UploadPrefix: "team"}, client); err != nil {
		t.Fatal(err)
	}
	public := base + strings.TrimPrefix(logical, "/")
	wantKey := strings.TrimPrefix(base, "/") + "f/story/assets/" + file
	if mapped[public] != wantKey {
		t.Fatalf("mapping lost opaque filename: %q != %q", mapped[public], wantKey)
	}
	object, ok := client.objects["team/"+wantKey]
	if !ok || !bytes.Equal(object.body, body) || object.media != "text/plain; charset=utf-8" {
		t.Fatal("raw UTF-8 key/body/MIME were not preserved")
	}
	if !strings.Contains(wantKey, "/%2e%2e/") || !strings.Contains(wantKey, "café % ?#") {
		t.Fatal("fixture did not exercise literal opaque characters")
	}
	if result.descriptor.Input != spec.InputFingerprint || result.OutputDigest != fragmentcache.DigestOutput(body) {
		t.Fatal("delivery mapping changed native identity/bytes")
	}
}
