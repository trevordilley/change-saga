package fragmentcache

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicationBatchImmutableConflictsAndRecovery(t *testing.T) {
	s, _, _ := localStore(t)
	key := contextKey(t, identityContext())
	body := []byte("same immutable result")
	d := renderedDescriptor(t, identityInputs(), body)
	otherBody := []byte("different bytes at the same input")
	other := d
	other.Output = DigestOutput(otherBody)
	if err := s.PublishBatchContext(t.Context(), key, []Publication{{d, body}, {other, otherBody}}); err == nil {
		t.Fatal("conflicting immutable input accepted")
	}
	if _, err := os.Stat(s.entryPath(key, d.Surface)); !os.IsNotExist(err) {
		t.Fatalf("invalid batch published entry: %v", err)
	}
	if err := s.PublishBatchContext(t.Context(), key, []Publication{{d, []byte("damaged body")}}); err == nil {
		t.Fatal("bad body digest accepted")
	}
	// Failure before the descriptor cannot expose a ready entry. A later
	// publication must retry normally, rather than remembering success.
	if err := os.MkdirAll(filepath.Dir(s.objectPath(d.Output)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.objectPath(d.Output), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.PublishBatchContext(t.Context(), key, []Publication{{d, body}, {d, body}}); err == nil {
		t.Fatal("corrupt immutable object accepted")
	}
	if _, err := os.Stat(s.entryPath(key, d.Surface)); !os.IsNotExist(err) {
		t.Fatal("failed batch exposed an entry")
	}
	if err := os.Remove(s.objectPath(d.Output)); err != nil {
		t.Fatal(err)
	}
	if err := s.PublishBatchContext(t.Context(), key, []Publication{{d, body}, {d, body}}); err != nil {
		t.Fatal(err)
	}
	requireHit(t, s, d, body)
	// No durability receipt survives the writer lease: deletion after a
	// successful batch must be repaired by the next batch.
	if err := os.Remove(s.objectPath(d.Output)); err != nil {
		t.Fatal(err)
	}
	if err := s.PublishBatchContext(t.Context(), key, []Publication{{d, body}}); err != nil {
		t.Fatal(err)
	}
	requireHit(t, s, d, body)
}

func TestPublicationBatchEntryOrderAndCancellation(t *testing.T) {
	s, _, _ := localStore(t)
	key := contextKey(t, identityContext())
	body := []byte("shared output")
	inputs := identityInputs()
	a := renderedDescriptor(t, inputs, body)
	inputs.Renderer.ID += "-second"
	b := renderedDescriptor(t, inputs, body)
	values := []Publication{{a, body}, {b, body}, {a, body}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.PublishBatchContext(ctx, key, values); err != context.Canceled {
		t.Fatalf("canceled batch: %v", err)
	}
	if err := s.PublishBatchContext(t.Context(), key, values); err != nil {
		t.Fatal(err)
	}
	requireHit(t, s, a, body)
	requireHit(t, s, b, body)
	if got := readEntry(t, s, key, a.Surface); got.Input != a.Input {
		t.Fatalf("last ordered entry lost: %+v", got)
	}
}

func BenchmarkPublicationSharedDependencies(b *testing.B) {
	// Eight different enclosing fragments repeatedly retain the same child.
	// Compare ordinary durable publication with a single bounded writer lease.
	for _, batch := range []bool{false, true} {
		name := "individual"
		if batch {
			name = "batch"
		}
		b.Run(name, func(b *testing.B) {
			owner := CacheOwner{SagaRoot: filepath.Join(b.TempDir(), "owner.saga")}
			s, err := Open(b.TempDir(), owner)
			if err != nil {
				b.Fatal(err)
			}
			key, err := identityContext().Key()
			if err != nil {
				b.Fatal(err)
			}
			body := []byte(strings.Repeat("fragment ", 128))
			var values []Publication
			for i := range 8 {
				inputs := identityInputs()
				inputs.Renderer.ID += strings.Repeat("x", i)
				input, err := inputs.Fingerprint()
				if err != nil {
					b.Fatal(err)
				}
				d := Descriptor{Version: IdentityVersion, Input: input, Surface: inputs.Surface, Renderer: inputs.Renderer, ContentType: "text/html", Output: DigestOutput(body), Dependencies: []OutputDigest{}}
				if i > 0 {
					values = append(values, values[0])
				}
				values = append(values, Publication{d, body})
			}
			b.ResetTimer()
			for range b.N {
				if batch {
					if err := s.PublishBatchContext(b.Context(), key, values); err != nil {
						b.Fatal(err)
					}
				} else {
					for _, value := range values {
						if err := s.PublishContext(b.Context(), key, value.Descriptor, value.Body); err != nil {
							b.Fatal(err)
						}
					}
				}
			}
		})
	}
}
