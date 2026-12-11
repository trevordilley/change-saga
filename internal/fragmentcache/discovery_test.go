package fragmentcache

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiscoveryStoreLockFreeBoundedAndNotAnArtifactRoot(t *testing.T) {
	cache, owner, base := localStore(t)
	descriptor, body := discoveryNativeFragment(t)
	data := []byte(`{"metadata":"only"}`)
	if err := cache.WriteDiscovery(t.Context(), descriptor.Input, data); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(base, owner)
	if err != nil {
		t.Fatal(err)
	}
	cache.mutation.Lock()
	got, hit, err := reopened.ReadDiscovery(t.Context(), descriptor.Input)
	cache.mutation.Unlock()
	if err != nil || !hit || !bytes.Equal(got, data) {
		t.Fatal(hit, err)
	}
	if _, hit := cache.Lookup(descriptor.Input, descriptor.Surface, descriptor.Renderer); hit {
		t.Fatal("metadata installed artifact")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err = cache.WriteDiscovery(ctx, descriptor.Input, []byte("replace")); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err = cache.WriteDiscovery(t.Context(), descriptor.Input, bytes.Repeat([]byte("a"), MaxDiscoveryBytes+1)); err == nil {
		t.Fatal("unbounded record")
	}
	key := retentionKey(t, 1)
	if err = cache.PublishContext(t.Context(), key, descriptor, body); err != nil {
		t.Fatal(err)
	}
	if err = cache.PruneContext(t.Context(), []ContextKey{key}, 1); err != nil {
		t.Fatal(err)
	}
	if _, hit, _ = cache.ReadDiscovery(t.Context(), descriptor.Input); !hit {
		t.Fatal("live metadata prematurely collected")
	}
	if err = cache.PublishContext(t.Context(), retentionKey(t, 2), descriptor, body); err != nil {
		t.Fatal(err)
	}
	// An unrelated unreferenced record is metadata only and cannot pin an object.
	orphan := InputKey("input:v1:sha256:" + strings.Repeat("a", 64))
	if err = cache.WriteDiscovery(t.Context(), orphan, data); err != nil {
		t.Fatal(err)
	}
	if err = cache.PruneContext(t.Context(), []ContextKey{key}, 1); err != nil {
		t.Fatal(err)
	}
	if _, hit, _ = cache.ReadDiscovery(t.Context(), orphan); hit {
		t.Fatal("orphan metadata leaked through collection")
	}
}

func TestDiscoveryStoreRefusesEscapingMetadata(t *testing.T) {
	cache, _, _ := localStore(t)
	descriptor, _ := discoveryNativeFragment(t)
	outside := t.TempDir()
	data := []byte(`{"outside":true}`)
	name := strings.TrimPrefix(string(descriptor.Input), "input:v1:sha256:") + ".json"
	if err := os.WriteFile(filepath.Join(outside, name), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(cache.Root(), "discovery")); err != nil {
		t.Fatal(err)
	}
	if _, hit, _ := cache.ReadDiscovery(t.Context(), descriptor.Input); hit {
		t.Fatal("read escaped metadata")
	}
	if err := cache.WriteDiscovery(t.Context(), descriptor.Input, data); err == nil {
		t.Fatal("write escaped metadata")
	}
}

func discoveryNativeFragment(t *testing.T) (Descriptor, []byte) {
	body := []byte("verified native body")
	return renderedDescriptor(t, identityInputs(), body), body
}
