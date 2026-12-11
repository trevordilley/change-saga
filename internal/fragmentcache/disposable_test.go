package fragmentcache

import (
	"os"
	"testing"
)

func TestDisposablePublicationRepairsCorruptionAndReopens(t *testing.T) {
	s, owner, base := localStore(t)
	ctx := WithDisposableWrites(t.Context())
	key := contextKey(t, identityContext())
	body := []byte("regenerable bytes")
	d := renderedDescriptor(t, identityInputs(), body)
	if err := s.PublishContext(ctx, key, d, body); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.objectPath(d.Output), []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.PublishContext(ctx, key, d, body); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(base, owner)
	if err != nil {
		t.Fatal(err)
	}
	requireHit(t, reopened, d, body)
	if err := os.Remove(s.objectPath(d.Output)); err != nil {
		t.Fatal(err)
	}
	if _, hit := reopened.Lookup(d.Input, d.Surface, d.Renderer); hit {
		t.Fatal("missing disposable bytes returned as a hit")
	}
	if err := s.PublishContext(ctx, key, d, body); err != nil {
		t.Fatal(err)
	}
	requireHit(t, reopened, d, body)
}
