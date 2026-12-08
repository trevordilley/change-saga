package fragmentcache

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/store"
)

func retentionKey(t *testing.T, n int) ContextKey {
	t.Helper()
	c := identityContext()
	c.Snapshot = SnapshotIdentity{Kind: LocalObservation, Observation: fmt.Sprint(n)}
	return contextKey(t, c)
}

func retentionDescriptor(t *testing.T, n int, body []byte) Descriptor {
	t.Helper()
	i := identityInputs()
	i.Values[0].Value = []byte(fmt.Sprint(n))
	return renderedDescriptor(t, i, body)
}

func publishRetention(t *testing.T, s *Store, n int, d Descriptor, body []byte) ContextKey {
	t.Helper()
	key := retentionKey(t, n)
	if err := s.Publish(key, d, body); err != nil {
		t.Fatal(err)
	}
	// Fix publication recency for deterministic ordering without sleeps or
	// depending on the filesystem clock's precision.
	stamp := time.Unix(1700000000+int64(n), 0)
	if err := os.Chtimes(s.entryPath(key, d.Surface), stamp, stamp); err != nil {
		t.Fatal(err)
	}
	return key
}

func assertRetainedGraph(t *testing.T, s *Store, contexts []ContextKey, descriptors []Descriptor) {
	t.Helper()
	want := map[string]bool{}
	objects := map[string]bool{}
	for _, key := range contexts {
		want["entries/"+string(key)[len("context:v1:sha256:"):]] = true
	}
	for _, d := range descriptors {
		want["descriptors/"+filepath.Base(s.descriptorPath(d.Input))] = true
		objects[filepath.Base(s.objectPath(d.Output))] = true
		for _, dependency := range d.Dependencies {
			objects[filepath.Base(s.objectPath(dependency))] = true
		}
	}
	for name := range objects {
		want["objects/"+name] = true
	}
	got := map[string]bool{}
	var objectBytes, recordBytes int64
	for _, dir := range []string{"entries", "descriptors", "objects"} {
		files, err := os.ReadDir(filepath.Join(s.Root(), dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			got[dir+"/"+file.Name()] = true
		}
		if err := filepath.WalkDir(filepath.Join(s.Root(), dir), func(path string, file os.DirEntry, err error) error {
			if err != nil || file.IsDir() {
				return err
			}
			info, err := file.Info()
			if err != nil {
				return err
			}
			recordBytes += info.Size()
			if dir == "objects" {
				objectBytes += info.Size()
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("retained graph = %v, want %v", got, want)
	}
	t.Logf("fixture retained contexts=%d descriptors=%d objects=%d output bytes=%d total record bytes=%d", len(contexts), len(descriptors), len(objects), objectBytes, recordBytes)
}

func TestPruneRetentionReachableGraph(t *testing.T) {
	s, _, _ := localStore(t)
	a, b, c, d, e := []byte("alpha"), []byte("bravo shared"), []byte("charlie"), []byte("delta"), []byte("echo")
	first, second, third := retentionDescriptor(t, 0, a), retentionDescriptor(t, 1, b), retentionDescriptor(t, 2, b)
	fourth, fifth, sixth := retentionDescriptor(t, 3, c), retentionDescriptor(t, 4, d), retentionDescriptor(t, 5, e)
	k0 := publishRetention(t, s, 0, first, a)
	k1 := publishRetention(t, s, 1, first, a) // Two contexts share one descriptor.
	k2 := publishRetention(t, s, 2, second, b)
	k3 := publishRetention(t, s, 3, third, b) // Two descriptors share one object.
	k4 := publishRetention(t, s, 4, fourth, c)
	assertRetainedGraph(t, s, []ContextKey{k0, k1, k2, k3, k4}, []Descriptor{first, second, third, fourth})
	if err := s.PruneContext(context.Background(), []ContextKey{k0}, DefaultRetainedContexts); err != nil {
		t.Fatal(err)
	}
	// The old protected map beats recency. Losing one reference to each shared
	// value preserves both, while second's now-unreferenced metadata is gone.
	assertRetainedGraph(t, s, []ContextKey{k0, k3, k4}, []Descriptor{first, third, fourth})
	k5 := publishRetention(t, s, 5, fifth, d)
	if err := s.PruneContext(context.Background(), nil, DefaultRetainedContexts); err != nil {
		t.Fatal(err)
	}
	assertRetainedGraph(t, s, []ContextKey{k3, k4, k5}, []Descriptor{third, fourth, fifth})
	k6 := publishRetention(t, s, 6, sixth, e)
	if err := s.PruneContext(context.Background(), nil, DefaultRetainedContexts); err != nil {
		t.Fatal(err)
	}
	assertRetainedGraph(t, s, []ContextKey{k4, k5, k6}, []Descriptor{fourth, fifth, sixth})
	// Live server roots can temporarily exceed the default target.
	if err := s.PruneContext(context.Background(), []ContextKey{k4, k5, k6}, 1); err != nil {
		t.Fatal(err)
	}
	assertRetainedGraph(t, s, []ContextKey{k4, k5, k6}, []Descriptor{fourth, fifth, sixth})
}

func TestPruneLookupMissAndOwnedRepublication(t *testing.T) {
	s, _, _ := localStore(t)
	body := []byte("owned answer")
	d := retentionDescriptor(t, 0, body)
	key := publishRetention(t, s, 0, d, body)
	owned := requireHit(t, s, d, body)
	// Use the actual private read boundary used by Lookup, with a real prune
	// between descriptor read and object open, rather than synthetic deletion.
	descriptor, ok := s.readDescriptor(d.Input)
	if !ok {
		t.Fatal("missing descriptor")
	}
	newBody := []byte("new context")
	newDescriptor := retentionDescriptor(t, 1, newBody)
	publishRetention(t, s, 1, newDescriptor, newBody)
	if err := s.PruneContext(context.Background(), nil, 1); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.readOutput(descriptor); ok {
		t.Fatal("prune between descriptor and object did not miss")
	}
	if _, ok := s.Lookup(d.Input, d.Surface, d.Renderer); ok {
		t.Fatal("orphan descriptor survived pruning")
	}
	if !bytes.Equal(owned.Body, body) || !reflect.DeepEqual(owned.Descriptor, d) {
		t.Fatal("eviction changed owned lookup result")
	}
	if err := s.Publish(key, owned.Descriptor, owned.Body); err != nil {
		t.Fatal(err)
	}
	requireHit(t, s, d, body)
}

func TestPruneConcurrentPublicationLocksWholeMarkSweep(t *testing.T) {
	for _, lock := range []string{"shared mutex", "bucket directory"} {
		t.Run(lock, func(t *testing.T) {
			s, owner, base := localStore(t)
			other, err := Open(base, owner)
			if err != nil {
				t.Fatal(err)
			}
			if other.mutation != s.mutation {
				t.Fatal("separate store handle bypasses shared mutex")
			}
			if lock == "bucket directory" {
				// Model another process's independent in-memory mutex. The real
				// filesystem lock must still serialize this writer on s.Root().
				other = &Store{root: s.Root(), mutation: &sync.Mutex{}}
			}
			body := []byte("ready")
			d := retentionDescriptor(t, 0, body)
			key := publishRetention(t, s, 0, d, body)
			marked, release := make(chan struct{}), make(chan struct{})
			defer close(release)
			pruned := make(chan error, 1)
			go func() {
				pruned <- s.mutateContext(context.Background(), func() error {
					marks, err := s.retireAndMark(context.Background(), nil, 1)
					if err != nil {
						return err
					}
					close(marked)
					<-release
					return s.sweep(context.Background(), marks)
				})
			}()
			select {
			case <-marked:
			case err := <-pruned:
				t.Fatalf("mark failed: %v", err)
			case <-time.After(time.Second):
				t.Fatal("mark timed out")
			}
			pendingBody := []byte("published after mark")
			pending := retentionDescriptor(t, 1, pendingBody)
			published := make(chan error, 1)
			go func() { published <- other.Publish(key, pending, pendingBody) }()
			select {
			case err := <-published:
				t.Fatalf("writer entered between mark/sweep via %s: %v", lock, err)
			case <-time.After(40 * time.Millisecond):
			}
			if _, err := os.Stat(s.objectPath(pending.Output)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("writer touched disk before collector released %s: %v", lock, err)
			}
			requireHit(t, s, d, body) // Reader never joins the collector's lock.
			release <- struct{}{}
			if err := <-pruned; err != nil {
				t.Fatal(err)
			}
			if err := <-published; err != nil {
				t.Fatal(err)
			}
			requireHit(t, s, pending, pendingBody)
		})
	}
}

func TestPruneDeclaredDependenciesAndInvalidEntries(t *testing.T) {
	s, _, _ := localStore(t)
	body, dependency := []byte("answer"), []byte("declared dependency")
	d := retentionDescriptor(t, 0, body)
	key := publishRetention(t, s, 0, d, body)
	// The narrative publisher still rejects nonempty dependency lists. Seed a
	// schema-valid future descriptor to check GC's explicit direct-edge marking.
	d.Dependencies = []OutputDigest{DigestOutput(dependency)}
	if err := store.WriteJSON(s.descriptorPath(d.Input), d, false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.objectPath(d.Dependencies[0]), dependency, 0o600); err != nil {
		t.Fatal(err)
	}
	orphanBody := []byte("unrooted input index")
	orphan := retentionDescriptor(t, 1, orphanBody)
	if err := s.Publish(key, orphan, orphanBody); err != nil {
		t.Fatal(err)
	}
	// Restore the live entry and add a structurally valid entry with the wrong
	// context. That entry must not keep the input-descriptor index immortal.
	if err := s.writeEntry(Entry{Version: IdentityVersion, Context: key, Surface: d.Surface, Input: d.Input}); err != nil {
		t.Fatal(err)
	}
	invalidSurface := orphan.Surface
	invalidSurface.Target += "/invalid"
	wrong := Entry{Version: IdentityVersion, Context: retentionKey(t, 9), Surface: invalidSurface, Input: orphan.Input}
	if err := store.WriteJSON(s.entryPath(key, invalidSurface), wrong, false); err != nil {
		t.Fatal(err)
	}
	if err := s.PruneContext(context.Background(), nil, 1); err != nil {
		t.Fatal(err)
	}
	assertRetainedGraph(t, s, []ContextKey{key}, []Descriptor{d})
}

func TestPruneCancellation(t *testing.T) {
	s, _, _ := localStore(t)
	body := []byte("cancelled collector")
	d := retentionDescriptor(t, 0, body)
	publishRetention(t, s, 0, d, body)
	for _, lock := range []string{"shared mutex", "bucket directory"} {
		t.Run(lock, func(t *testing.T) {
			held, release := make(chan struct{}), make(chan struct{})
			finished := make(chan error, 1)
			go func() {
				if lock == "shared mutex" {
					s.mutation.Lock()
					defer s.mutation.Unlock()
					close(held)
					<-release
					finished <- nil
				} else {
					finished <- store.WithSagaLock(s.Root(), time.Second, func() error { close(held); <-release; return nil })
				}
			}()
			<-held
			ctx, cancel := context.WithCancel(context.Background())
			pruned := make(chan error, 1)
			go func() { pruned <- s.PruneContext(ctx, nil, 1) }()
			select {
			case err := <-pruned:
				t.Fatalf("collector bypassed held lock: %v", err)
			case <-time.After(30 * time.Millisecond):
			}
			cancel()
			select {
			case err := <-pruned:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("cancelled lock wait = %v", err)
				}
			case <-time.After(time.Second):
				t.Fatal("collector ignored cancellation while waiting for lock")
			}
			close(release)
			if err := <-finished; err != nil {
				t.Fatal(err)
			}
		})
	}
	// Cancel after the real mark phase and before sweep. Existing orphans are
	// allowed after cancellation, and the collector must release both locks.
	if err := os.Remove(s.entryPath(retentionKey(t, 0), d.Surface)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	err := s.mutateContext(ctx, func() error {
		marks, err := s.retireAndMark(ctx, nil, 1)
		if err != nil {
			return err
		}
		cancel()
		return s.sweep(ctx, marks)
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled sweep = %v", err)
	}
	requireHit(t, s, d, body)
	if err := s.PruneContext(context.Background(), nil, 1); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Lookup(d.Input, d.Surface, d.Renderer); ok {
		t.Fatal("orphan survived resumed cleanup")
	}
}

func TestPrunePreservesAuthoredUnrelatedAndDirectorySymlinks(t *testing.T) {
	s, owner, base := localStore(t)
	for _, path := range []string{filepath.Join(owner.SagaRoot, "saga.json"), filepath.Join(owner.SagaRoot, "nested", "essay.md"), filepath.Join(base, "comparisons", "generation.json"), filepath.Join(s.Root(), "publications", "future.json")} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("preserve "+path), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	authored := treeState(t, owner.SagaRoot)
	comparison := treeState(t, filepath.Join(base, "comparisons"))
	publication := treeState(t, filepath.Join(s.Root(), "publications"))
	body := []byte("old answer")
	d := retentionDescriptor(t, 0, body)
	oldKey := publishRetention(t, s, 0, d, body)
	newBody := []byte("new answer")
	publishRetention(t, s, 1, retentionDescriptor(t, 1, newBody), newBody)
	// Unknown files and nested directories in a retired context are preserved.
	oldDir := filepath.Dir(s.entryPath(oldKey, d.Surface))
	if err := os.WriteFile(filepath.Join(oldDir, "future.json"), []byte("future"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(owner.SagaRoot, filepath.Join(oldDir, "future-dir")); err != nil {
		t.Fatal(err)
	}
	// Directory recency must not override the older installed entry recency.
	stamp := time.Now().Add(time.Hour)
	if err := os.Chtimes(oldDir, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	// A canonical-looking context directory symlink must never be traversed.
	linkKey := retentionKey(t, 99)
	if err := os.Symlink(owner.SagaRoot, filepath.Dir(s.entryPath(linkKey, d.Surface))); err != nil {
		t.Fatal(err)
	}
	if err := s.PruneContext(context.Background(), nil, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.entryPath(oldKey, d.Surface)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("retired entry survived: %v", err)
	}
	if _, err := os.Stat(filepath.Join(oldDir, "future.json")); err != nil {
		t.Fatal("future file was removed", err)
	}
	for _, dir := range []string{"objects", "descriptors", "entries"} {
		t.Run(dir, func(t *testing.T) {
			path := filepath.Join(s.Root(), dir)
			if err := os.Rename(path, path+"-saved"); err != nil {
				t.Fatal(err)
			}
			defer os.Rename(path+"-saved", path)
			if err := os.Symlink(owner.SagaRoot, path); err != nil {
				t.Fatal(err)
			}
			defer os.Remove(path)
			if err := s.PruneContext(context.Background(), nil, 1); err == nil {
				t.Fatal("collector followed known directory symlink")
			}
		})
	}
	if !reflect.DeepEqual(authored, treeState(t, owner.SagaRoot)) || !reflect.DeepEqual(comparison, treeState(t, filepath.Join(base, "comparisons"))) || !reflect.DeepEqual(publication, treeState(t, filepath.Join(s.Root(), "publications"))) {
		t.Fatal("cleanup changed authored or unrelated data")
	}
}

func TestPruneRetentionCountsOnlyValidPublishedEntries(t *testing.T) {
	for _, protectInvalid := range []bool{false, true} {
		t.Run(fmt.Sprint("protect invalid=", protectInvalid), func(t *testing.T) {
			s, _, _ := localStore(t)
			oldBody, newBody := []byte("older valid"), []byte("newer valid")
			oldDescriptor, newDescriptor := retentionDescriptor(t, 0, oldBody), retentionDescriptor(t, 1, newBody)
			oldKey := publishRetention(t, s, 0, oldDescriptor, oldBody)
			newKey := publishRetention(t, s, 1, newDescriptor, newBody)
			invalidKey := retentionKey(t, 2)
			invalidSurface := oldDescriptor.Surface
			invalidSurface.Target += "/invalid"
			// A new malformed file in the old context must not refresh recency.
			// A context containing only malformed/misfiled entries uses no ready
			// history slot, including when that context is protected.
			for _, key := range []ContextKey{oldKey, invalidKey} {
				path := s.entryPath(key, invalidSurface)
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(`{"version":`), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			misfiled := Entry{Version: IdentityVersion, Context: newKey, Surface: oldDescriptor.Surface, Input: newDescriptor.Input}
			if err := store.WriteJSON(s.entryPath(invalidKey, oldDescriptor.Surface), misfiled, false); err != nil {
				t.Fatal(err)
			}
			// Empty/failed-staging directories are not ready history either.
			for _, n := range []int{3, 4} {
				dir := filepath.Dir(s.entryPath(retentionKey(t, n), oldDescriptor.Surface))
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				if n == 4 {
					if err := os.WriteFile(filepath.Join(dir, ".change-saga-write-incomplete"), []byte("staging"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			var pins []ContextKey
			if protectInvalid {
				pins = append(pins, invalidKey)
			}
			if err := s.PruneContext(context.Background(), pins, 1); err != nil {
				t.Fatal(err)
			}
			readEntry(t, s, newKey, newDescriptor.Surface)
			requireHit(t, s, newDescriptor, newBody)
			if _, ok := s.Lookup(oldDescriptor.Input, oldDescriptor.Surface, oldDescriptor.Renderer); ok {
				t.Fatal("invalid recency or history count evicted newer valid context")
			}
			if _, err := os.Stat(s.entryPath(oldKey, oldDescriptor.Surface)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("old valid entry was not retired: %v", err)
			}
			_, err := os.Stat(s.entryPath(invalidKey, invalidSurface))
			if (err == nil) != protectInvalid {
				t.Fatalf("invalid-only context protected=%v, stat=%v", protectInvalid, err)
			}
			stage := filepath.Join(filepath.Dir(s.entryPath(retentionKey(t, 4), oldDescriptor.Surface)), ".change-saga-write-incomplete")
			if data, err := os.ReadFile(stage); err != nil || string(data) != "staging" {
				t.Fatalf("unknown staging file changed: %q, %v", data, err)
			}
		})
	}
}
