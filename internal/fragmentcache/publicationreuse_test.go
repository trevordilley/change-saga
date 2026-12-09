package fragmentcache

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/trace"
	"sync"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/store"
)

func publicationInfo(t *testing.T, path string) os.FileInfo {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func publicationJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(data, '\n')
}

func TestPublicationReuseExactBytesMetadataAndSelection(t *testing.T) {
	s, owner, base := localStore(t)
	body := []byte("native paginated fragment\n")
	d := renderedDescriptor(t, identityInputs(), body)
	d.Status = 206
	d.Headers = []Header{{Name: HeaderTotal, Value: "12"}, {Name: HeaderReturned, Value: "4"}, {Name: HeaderHasMore, Value: "true"}, {Name: HeaderNextCursor, Value: "native-cursor"}}
	key := retentionKey(t, 0)
	if err := s.Publish(key, d, body); err != nil {
		t.Fatal(err)
	}
	paths := []string{s.objectPath(d.Output), s.descriptorPath(d.Input), s.entryPath(key, d.Surface)}
	want := [][]byte{body, publicationJSON(t, d), publicationJSON(t, Entry{Version: IdentityVersion, Context: key, Surface: d.Surface, Input: d.Input})}
	before := make([]os.FileInfo, len(paths))
	old := time.Unix(1700000000, 0)
	for n, path := range paths {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
		before[n] = publicationInfo(t, path)
	}
	reopened, err := Open(base, owner)
	if err != nil {
		t.Fatal(err)
	}
	if err := reopened.Publish(key, d, body); err != nil {
		t.Fatal(err)
	}
	for n, path := range paths {
		got, err := os.ReadFile(path)
		after := publicationInfo(t, path)
		if err != nil || !bytes.Equal(got, want[n]) || !os.SameFile(before[n], after) || before[n].Mode() != after.Mode() {
			t.Fatalf("exact publication changed inode/mode/bytes for %s: %v", path, err)
		}
		if n < 2 && !before[n].ModTime().Equal(after.ModTime()) {
			t.Fatal("immutable dependency was dirtied")
		}
		if n == 2 && !after.ModTime().After(old) {
			t.Fatal("repeated context did not refresh prune recency")
		}
	}
	requireHit(t, reopened, d, body)
	// Another context installs only its own entry; the exact dependencies keep
	// their inodes, byte encoding, and native response metadata.
	second := retentionKey(t, 1)
	if err := reopened.Publish(second, d, body); err != nil {
		t.Fatal(err)
	}
	for n, path := range paths[:2] {
		if !os.SameFile(before[n], publicationInfo(t, path)) {
			t.Fatal("new context replaced an exact dependency")
		}
	}
	if got := readEntry(t, s, second, d.Surface); got.Input != d.Input || got.Context != second {
		t.Fatalf("new context selection = %+v", got)
	}
	// Metadata changes at the same input address still replace the descriptor.
	d.Headers[0].Value = "13"
	if err := s.Publish(second, d, body); err != nil {
		t.Fatal(err)
	}
	if os.SameFile(before[1], publicationInfo(t, paths[1])) {
		t.Fatal("changed native metadata incorrectly reused descriptor")
	}
	requireHit(t, s, d, body)
	// A different input for the same surface changes the selected entry even
	// when it shares exactly the same immutable output bytes.
	changed := retentionDescriptor(t, 2, body)
	entryBefore := publicationInfo(t, s.entryPath(second, d.Surface))
	if err := s.Publish(second, changed, body); err != nil {
		t.Fatal(err)
	}
	if readEntry(t, s, second, d.Surface).Input != changed.Input || os.SameFile(entryBefore, publicationInfo(t, s.entryPath(second, d.Surface))) {
		t.Fatal("changed input selection failed to replace entry")
	}
	if !os.SameFile(before[0], publicationInfo(t, paths[0])) {
		t.Fatal("shared object was replaced")
	}
	requireHit(t, s, changed, body)
}

func TestPublicationReuseVisiblePartialAndRefusal(t *testing.T) {
	for _, stop := range []string{"object", "descriptor", "entry"} {
		t.Run(stop, func(t *testing.T) {
			s, _, _ := localStore(t)
			body := []byte("visible does not imply durable")
			d := renderedDescriptor(t, identityInputs(), body)
			key := retentionKey(t, 0)
			paths := []string{s.objectPath(d.Output), s.descriptorPath(d.Input), s.entryPath(key, d.Surface)}
			values := [][]byte{body, publicationJSON(t, d), publicationJSON(t, Entry{Version: IdentityVersion, Context: key, Surface: d.Surface, Input: d.Input})}
			// Seed visible exact records with ordinary unsynced writes. There is
			// deliberately no durable flag or assumption based on Lookup/entry.
			for n, path := range paths {
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				mode := os.FileMode(0o644)
				if n == 0 {
					mode = 0o600
				}
				if err := os.WriteFile(path, values[n], mode); err != nil {
					t.Fatal(err)
				}
			}
			stage := map[string]int{"object": 0, "descriptor": 1, "entry": 2}[stop]
			if err := os.Remove(paths[stage]); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(paths[stage], 0o700); err != nil {
				t.Fatal(err)
			}
			entryBefore := publicationInfo(t, paths[2])
			if err := s.Publish(key, d, body); err == nil {
				t.Fatal("visible partial records bypassed failed publication")
			}
			if stage != 2 && !entryBefore.ModTime().Equal(publicationInfo(t, paths[2]).ModTime()) {
				t.Fatal("entry refreshed despite failed dependency")
			}
			if err := os.Remove(paths[stage]); err != nil {
				t.Fatal(err)
			}
			if err := s.Publish(key, d, body); err != nil {
				t.Fatal(err)
			}
			requireHit(t, s, d, body)
		})
	}
	// Exact symlink targets must not turn the immutable object name into a hit
	// for publication. Descriptor/entry symlinks retain atomic replacement.
	for _, kind := range []string{"object", "descriptor", "entry"} {
		t.Run("symlink-"+kind, func(t *testing.T) {
			s, _, _ := localStore(t)
			body := []byte("exact symlink target")
			d := renderedDescriptor(t, identityInputs(), body)
			key := retentionKey(t, 0)
			if err := s.Publish(key, d, body); err != nil {
				t.Fatal(err)
			}
			path := map[string]string{"object": s.objectPath(d.Output), "descriptor": s.descriptorPath(d.Input), "entry": s.entryPath(key, d.Surface)}[kind]
			target := filepath.Join(t.TempDir(), "target")
			if err := os.Rename(path, target); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
			before := publicationInfo(t, target)
			err := s.Publish(key, d, body)
			if kind == "object" {
				if err == nil || err.Error() != "existing fragment object is corrupt" {
					t.Fatalf("symlink object publication = %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			} else if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
				t.Fatalf("mutable symlink was not atomically replaced: %v", err)
			}
			if !before.ModTime().Equal(publicationInfo(t, target).ModTime()) {
				t.Fatal("publication changed symlink target")
			}
		})
	}
}

func TestPublicationReuseNativeSyncFailuresAndCancellation(t *testing.T) {
	for _, mode := range []string{"closed-file", "missing-parent", "refresh-missing-path", "canceled"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "record")
			file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			if _, err := file.Write([]byte("exact but not yet synced")); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			refresh := false
			switch mode {
			case "closed-file":
				if err := file.Close(); err != nil {
					t.Fatal(err)
				}
			case "missing-parent":
				// A verified, still-open real file survives the loss of its
				// original parent path; syncing only the handle cannot suffice.
				if err := os.Rename(filepath.Dir(path), filepath.Dir(path)+"-moved"); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(path) + "-moved") })
			case "refresh-missing-path":
				path += "-absent"
				refresh = true
			case "canceled":
				cancel()
			}
			err = syncPublicationFile(ctx, path, file, refresh)
			if err == nil {
				t.Fatal("native failure became durable success")
			}
			if mode == "missing-parent" {
				published, durable, known := store.PublicationStatus(err)
				if !published || durable || !known || !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("visible nondurable status = %v, %v, %v: %v", published, durable, known, err)
				}
			}
			if mode == "canceled" && !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation = %v", err)
			}
		})
	}
}

func TestPublicationReuseCanceledHitDoesNotRefreshEntry(t *testing.T) {
	for _, mode := range []string{"in-process", "advisory"} {
		t.Run(mode, func(t *testing.T) {
			s, _, _ := localStore(t)
			body := []byte("ready bytes still require publication locks and syncs")
			d := renderedDescriptor(t, identityInputs(), body)
			key := publishRetention(t, s, 0, d, body)
			path := s.entryPath(key, d.Surface)
			before := publicationInfo(t, path)
			var release func()
			if mode == "in-process" {
				s.mutation.Lock()
				release = s.mutation.Unlock
			} else {
				// Separate memory models another process, while still taking
				// the real native directory lock around an exact-hit publication.
				s = &Store{root: s.root, mutation: &sync.Mutex{}}
				entered, unlock := make(chan struct{}), make(chan struct{})
				done := make(chan error, 1)
				go func() {
					done <- store.WithSagaLock(s.root, time.Second, func() error { close(entered); <-unlock; return nil })
				}()
				select {
				case <-entered:
				case <-time.After(time.Second):
					t.Fatal("advisory lock acquisition timed out")
				}
				release = func() {
					close(unlock)
					if err := <-done; err != nil {
						t.Error(err)
					}
				}
			}
			defer release()
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
			defer cancel()
			if err := s.PublishContext(ctx, key, d, body); !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("canceled exact hit = %v", err)
			}
			if after := publicationInfo(t, path); !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
				t.Fatal("canceled hit refreshed entry")
			}
			requireHit(t, s, d, body) // Ordinary reader behavior remains available.
		})
	}
}

func TestPublicationReusePruneRecencyAndConcurrentWriters(t *testing.T) {
	s, owner, base := localStore(t)
	body := []byte("shared ready bytes")
	d := retentionDescriptor(t, 0, body)
	old := publishRetention(t, s, 0, d, body)
	other := publishRetention(t, s, 1, d, body)
	if err := s.Publish(old, d, body); err != nil {
		t.Fatal(err)
	}
	if err := s.PruneContext(context.Background(), nil, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.entryPath(other, d.Surface)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old context refresh did not affect prune selection: %v", err)
	}
	readEntry(t, s, old, d.Surface)
	reopened, err := Open(base, owner)
	if err != nil {
		t.Fatal(err)
	}
	// Concurrent exact publications and collectors use the native mutex and
	// directory lock. The pinned entry must always retain its dependency graph.
	errs := make(chan error, 3)
	var writers sync.WaitGroup
	for n := 0; n < 3; n++ {
		writers.Add(1)
		go func(n int) {
			defer writers.Done()
			for i := 0; i < 5; i++ {
				var err error
				if n == 2 {
					err = s.PruneContext(context.Background(), []ContextKey{old}, 1)
				} else {
					err = reopened.Publish(old, d, body)
				}
				if err != nil {
					errs <- err
					return
				}
			}
		}(n)
	}
	writers.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	requireHit(t, s, d, body)
	readEntry(t, s, old, d.Surface)
}

// This is the previous publication algorithm, confined to a modest native
// fixture so the before/after write cost remains reproducible without export.
func previousPublication(t *testing.T, s *Store, key ContextKey, d Descriptor, body []byte) {
	t.Helper()
	err := s.mutate(func() error {
		if err := store.WriteFile(s.objectPath(d.Output), body, 0o600, true); err != nil {
			if !errors.Is(err, os.ErrExist) {
				return err
			}
			existing, err := os.ReadFile(s.objectPath(d.Output))
			if err != nil {
				return err
			}
			if DigestOutput(existing) != d.Output {
				return os.ErrInvalid
			}
		}
		if err := store.WriteJSON(s.descriptorPath(d.Input), d, false); err != nil {
			return err
		}
		return store.WriteJSON(s.entryPath(key, d.Surface), Entry{Version: IdentityVersion, Context: key, Surface: d.Surface, Input: d.Input}, false)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPublicationReuseNativeReplacementCounts(t *testing.T) {
	for _, algorithm := range []string{"previous", "reuse"} {
		t.Run(algorithm, func(t *testing.T) {
			s, _, _ := localStore(t)
			body := bytes.Repeat([]byte("native fragment\n"), 256)
			d := renderedDescriptor(t, identityInputs(), body)
			key := retentionKey(t, 0)
			if err := s.Publish(key, d, body); err != nil {
				t.Fatal(err)
			}
			const publications = 8
			replacements, preserved := 0, 0
			region := trace.StartRegion(context.Background(), "publication-count-"+algorithm)
			for i := 0; i < publications; i++ {
				paths := []string{s.descriptorPath(d.Input), s.entryPath(key, d.Surface)}
				before := []os.FileInfo{publicationInfo(t, paths[0]), publicationInfo(t, paths[1])}
				if algorithm == "previous" {
					previousPublication(t, s, key, d, body)
				} else if err := s.Publish(key, d, body); err != nil {
					t.Fatal(err)
				}
				for n, path := range paths {
					if os.SameFile(before[n], publicationInfo(t, path)) {
						preserved++
					} else {
						replacements++
					}
				}
			}
			region.End()
			wantReplacements := 0
			if algorithm == "previous" {
				wantReplacements = 2 * publications
			}
			if replacements != wantReplacements || preserved != 2*publications-wantReplacements {
				t.Fatalf("replacement/preservation count = %d/%d", replacements, preserved)
			}
			t.Logf("%s: %d repeated publications, %d bytes/object; observed descriptor+entry inode replacements=%d, preserved=%d (%s)", algorithm, publications, len(body), replacements, preserved, runtime.GOOS)
			requireHit(t, s, d, body)
		})
	}
}

func TestPublicationReuseMismatchedJSONAndPermissions(t *testing.T) {
	s, _, _ := localStore(t)
	body := []byte("exact native body")
	d := renderedDescriptor(t, identityInputs(), body)
	key := retentionKey(t, 0)
	if err := s.Publish(key, d, body); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{s.descriptorPath(d.Input), s.entryPath(key, d.Surface)} {
		if err := os.WriteFile(path, []byte("corrupt JSON"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Publish(key, d, body); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(requireHit(t, s, d, body).Descriptor, d) || readEntry(t, s, key, d.Surface).Input != d.Input {
		t.Fatal("mismatched records were not restored")
	}
	if runtime.GOOS != "windows" {
		path := s.descriptorPath(d.Input)
		if err := os.Chmod(path, 0o600); err != nil {
			t.Fatal(err)
		}
		before := publicationInfo(t, path)
		if err := s.Publish(key, d, body); err != nil {
			t.Fatal(err)
		}
		if after := publicationInfo(t, path); after.Mode().Perm() != 0o644 || os.SameFile(before, after) {
			t.Fatal("exact bytes bypassed native JSON permission restoration")
		}
	}
}
