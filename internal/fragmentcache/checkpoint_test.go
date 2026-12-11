package fragmentcache

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestPreparationCheckpointOriginalOwnerIsolationAndNoArtifactInstallation(t *testing.T) {
	s, owner, base := localStore(t)
	key := retentionKey(t, 1)
	data := []byte(`{"metadata":"only"}`)
	if err := s.WritePreparationCheckpoint(context.Background(), key, data); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(base, owner)
	if err != nil {
		t.Fatal(err)
	}
	got, hit, err := reopened.ReadPreparationCheckpoint(context.Background(), key)
	if err != nil || !hit || !bytes.Equal(got, data) {
		t.Fatalf("reopen = %q %v %v", got, hit, err)
	}
	otherOwner := CacheOwner{SagaRoot: filepath.Join(t.TempDir(), "other.saga")}
	if err := os.Mkdir(otherOwner.SagaRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	other, err := Open(base, otherOwner)
	if err != nil {
		t.Fatal(err)
	}
	if _, hit, err := other.ReadPreparationCheckpoint(context.Background(), key); hit || err != nil {
		t.Fatal("other original owner inherited private progress")
	}
	for _, name := range []string{"entries", "descriptors", "objects"} {
		if _, err := os.Stat(filepath.Join(s.Root(), name)); !os.IsNotExist(err) {
			t.Fatalf("checkpoint installed %s: %v", name, err)
		}
	}
	info, err := os.Stat(s.checkpointPath(key))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatal("checkpoint is not private")
	}
}

func TestPreparationCheckpointConcurrentWritersAndLockFreeReaders(t *testing.T) {
	s, owner, base := localStore(t)
	other, err := Open(base, owner)
	if err != nil {
		t.Fatal(err)
	}
	key := retentionKey(t, 1)
	values := [][]byte{[]byte(`{"writer":1,"data":"` + string(bytes.Repeat([]byte("a"), 8000)) + `"}`), []byte(`{"writer":2,"data":"` + string(bytes.Repeat([]byte("b"), 8000)) + `"}`)}
	if err := s.WritePreparationCheckpoint(context.Background(), key, values[0]); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i, handle := range []*Store{s, other} {
		wg.Add(1)
		go func(i int, handle *Store) {
			defer wg.Done()
			for n := 0; n < 12; n++ {
				if err := handle.WritePreparationCheckpoint(context.Background(), key, values[i]); err != nil {
					t.Error(err)
					return
				}
			}
		}(i, handle)
	}
	for n := 0; n < 100; n++ {
		got, hit, err := s.ReadPreparationCheckpoint(context.Background(), key)
		if err != nil || !hit || !json.Valid(got) || !bytes.Equal(got, values[0]) && !bytes.Equal(got, values[1]) {
			t.Fatalf("torn read: hit=%v err=%v", hit, err)
		}
	}
	wg.Wait()
	// Reads also finish while another writer holds the normal bucket lock.
	s.mutation.Lock()
	defer s.mutation.Unlock()
	got, hit, err := other.ReadPreparationCheckpoint(context.Background(), key)
	if err != nil || !hit || !json.Valid(got) {
		t.Fatal("read depended on mutation lock")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := other.WritePreparationCheckpoint(ctx, key, []byte("replacement")); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled save = %v", err)
	}
	after, _, _ := other.ReadPreparationCheckpoint(context.Background(), key)
	if !bytes.Equal(got, after) {
		t.Fatal("canceled writer replaced last good record")
	}
}

func TestPreparationCheckpointRejectsEscapingPathsAndOversizedFiles(t *testing.T) {
	for _, kind := range []string{"directory symlink", "file symlink", "file directory", "oversized"} {
		t.Run(kind, func(t *testing.T) {
			s, owner, _ := localStore(t)
			key := retentionKey(t, 1)
			dir := filepath.Join(s.Root(), "preparation")
			if kind == "directory symlink" {
				if err := os.Symlink(owner.SagaRoot, dir); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Mkdir(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				switch kind {
				case "file symlink":
					if err := os.Symlink(filepath.Join(owner.SagaRoot, "untouched.json"), s.checkpointPath(key)); err != nil {
						t.Fatal(err)
					}
				case "file directory":
					if err := os.Mkdir(s.checkpointPath(key), 0o700); err != nil {
						t.Fatal(err)
					}
				case "oversized":
					f, err := os.Create(s.checkpointPath(key))
					if err != nil {
						t.Fatal(err)
					}
					if err := f.Truncate(MaxPreparationCheckpointBytes + 1); err != nil {
						t.Fatal(err)
					}
					f.Close()
				}
			}
			if _, hit, err := s.ReadPreparationCheckpoint(context.Background(), key); hit || err != nil {
				t.Fatalf("unsafe read = %v %v", hit, err)
			}
			if kind != "oversized" {
				if err := s.WritePreparationCheckpoint(context.Background(), key, []byte("{}")); err == nil {
					t.Fatal("wrote through unsafe path")
				}
			}
			files, err := os.ReadDir(owner.SagaRoot)
			if err != nil || len(files) != 0 {
				t.Fatal("touched authored Saga")
			}
		})
	}
	s, _, _ := localStore(t)
	for _, key := range []ContextKey{"../../authored", ""} {
		if err := s.WritePreparationCheckpoint(context.Background(), key, []byte("{}")); err == nil {
			t.Fatal("unsafe context accepted")
		}
	}
	if err := s.WritePreparationCheckpoint(context.Background(), retentionKey(t, 1), nil); err == nil {
		t.Fatal("empty checkpoint accepted")
	}
	if err := s.WritePreparationCheckpoint(context.Background(), retentionKey(t, 1), make([]byte, MaxPreparationCheckpointBytes+1)); err == nil {
		t.Fatal("oversized checkpoint accepted")
	}
}

func TestPreparationCheckpointRetentionBeforeAnyReadyEntry(t *testing.T) {
	s, _, _ := localStore(t)
	keys := []ContextKey{retentionKey(t, 0), retentionKey(t, 1), retentionKey(t, 2), retentionKey(t, 3)}
	for i, key := range keys {
		if err := s.WritePreparationCheckpoint(context.Background(), key, []byte(`{"discovered":"partial"}`)); err != nil {
			t.Fatal(err)
		}
		stamp := time.Unix(1700000000+int64(i), 0)
		if err := os.Chtimes(s.checkpointPath(key), stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(s.Root(), "preparation")
	unknown := filepath.Join(dir, "future-format")
	if err := os.Mkdir(unknown, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(unknown, "leave-alone"), []byte("unknown"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.PruneContext(context.Background(), []ContextKey{keys[0]}, 2); err != nil {
		t.Fatal(err)
	}
	for i, key := range keys {
		_, hit, err := s.ReadPreparationCheckpoint(context.Background(), key)
		if err != nil || hit != (i == 0 || i == 3) {
			t.Fatalf("context %d retained=%v err=%v", i, hit, err)
		}
	}
	if _, err := os.Stat(filepath.Join(unknown, "leave-alone")); err != nil {
		t.Fatal("pruned unknown format")
	}
}
