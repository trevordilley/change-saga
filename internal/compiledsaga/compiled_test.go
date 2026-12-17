package compiledsaga

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
)

func testModel() Model {
	return Model{Entities: []Entity{{ID: "a", Kind: "requirement", Data: []byte(`{"a":1}`)}, {ID: "b", Kind: "item"}, {ID: "c", Kind: "evidence"}}, Edges: []Edge{{From: "b", To: "a", Type: "explains"}, {From: "b", To: "c", Type: "evidence"}}, Locations: []Location{{Path: "x.go", Commit: "rev", Start: 3, End: 9, Owner: "b", Evidence: "c"}, {Path: "x.go", Commit: "rev", Start: 0, End: 0, Owner: "a", Evidence: "c"}}}
}
func TestDeterministicIndexedReader(t *testing.T) {
	m := testModel()
	data, err := Encode(m, [32]byte{})
	if err != nil {
		t.Fatal(err)
	}
	m.Entities[0], m.Entities[2] = m.Entities[2], m.Entities[0]
	m.Edges[0], m.Edges[1] = m.Edges[1], m.Edges[0]
	m.Locations[0], m.Locations[1] = m.Locations[1], m.Locations[0]
	again, err := Encode(m, [32]byte{})
	if err != nil || !bytes.Equal(data, again) {
		t.Fatalf("determinism: %v", err)
	}
	path := filepath.Join(t.TempDir(), "image")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, mapped := range []bool{false, true} {
		var r *Reader
		if mapped {
			r, err = Open(path)
		} else {
			r, err = FromBytes(bytes.Clone(data))
		}
		if err != nil {
			t.Fatal(err)
		}
		e, ok, err := r.Lookup("a")
		if err != nil || !ok || e.Kind != "requirement" {
			t.Fatalf("lookup: %+v %v", e, err)
		}
		out, err := r.Relationships("b", false, "")
		if err != nil || len(out) != 2 {
			t.Fatalf("out: %v %v", out, err)
		}
		in, err := r.Relationships("a", true, "explains")
		if err != nil || len(in) != 1 || in[0].From != "b" {
			t.Fatalf("in: %v %v", in, err)
		}
		typed, err := r.RelationshipsByType("evidence")
		if err != nil || len(typed) != 1 {
			t.Fatalf("typed: %v %v", typed, err)
		}
		for _, q := range []struct {
			a, b uint32
			n    int
		}{{0, 0, 2}, {2, 2, 1}, {9, 12, 2}, {10, 12, 1}} {
			loc, err := r.DocumentationAt("x.go", "rev", q.a, q.b)
			if err != nil || len(loc) != q.n {
				t.Fatalf("location %v: %+v %v", q, loc, err)
			}
		}
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
		if string(e.Data) != `{"a":1}` {
			t.Fatal("returned data did not survive close")
		}
		if _, _, err := r.Lookup("a"); !errors.Is(err, ErrClosed) {
			t.Fatal(err)
		}
	}
}
func TestCorruptionRejectedWithoutPanic(t *testing.T) {
	data, _ := Encode(testModel(), [32]byte{})
	for n := 0; n < len(data); n++ {
		if _, err := FromBytes(data[:n]); err == nil {
			t.Fatalf("accepted truncation %d", n)
		}
	}
	for _, at := range []int{0, 8, 12, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88, 96, 104, 112, 120, 152, 184, 200, len(data) - 1} {
		bad := bytes.Clone(data)
		bad[at] ^= 255
		if _, err := FromBytes(bad); err == nil {
			t.Fatalf("accepted corruption at %d", at)
		}
	}
	// Recompute checksum to exercise structural validators, not just hashing.
	for _, at := range []int{192, 192 + 32, 192 + 40, 192 + 64*3, 192 + 64*3 + 8} {
		bad := bytes.Clone(data)
		le.PutUint32(bad[at:], ^uint32(0))
		sum := imageChecksum(bad)
		copy(bad[152:184], sum[:])
		if _, err := FromBytes(bad); err == nil {
			t.Fatalf("accepted malformed record %d", at)
		}
	}
}
func TestCacheImmutableConcurrentAndRepair(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "saga.json"), []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	inputs, err := Identify(ctx, root, SourceContext{})
	if err != nil {
		t.Fatal(err)
	}
	cache, err := OpenCache(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var builds atomic.Int32
	compile := func(context.Context) (Model, error) { builds.Add(1); return testModel(), nil }
	var wg sync.WaitGroup
	failures := make(chan error, 12)
	for range 12 {
		wg.Go(func() {
			r, err := cache.Open(ctx, inputs, compile)
			if err == nil {
				_, _, err = r.Lookup("a")
				_ = r.Close()
			}
			failures <- err
		})
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	if builds.Load() != 1 {
		t.Fatalf("builds %d", builds.Load())
	}
	held, err := cache.Open(ctx, inputs, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	path, _, err := cache.Inspect(inputs)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate corruption by replacing the inode, never truncating an active map.
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	repaired, err := cache.Open(ctx, inputs, compile)
	if err != nil {
		t.Fatal(err)
	}
	defer repaired.Close()
	if _, ok, err := held.Lookup("a"); err != nil || !ok {
		t.Fatalf("old reader after repair: %v", err)
	}
	if err := cache.Discard(inputs); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := repaired.Lookup("b"); err != nil || !ok {
		t.Fatalf("reader after unlink: %v", err)
	}
}
func TestDirtyIdentityAndCompilationRace(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	path := filepath.Join(root, "saga.json")
	os.WriteFile(path, []byte("one"), 0600)
	a, err := Identify(ctx, root, SourceContext{})
	if err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	os.WriteFile(path, []byte("two"), 0600)
	os.Chtimes(path, info.ModTime(), info.ModTime())
	b, err := Identify(ctx, root, SourceContext{})
	if err != nil || a.Digest() == b.Digest() {
		t.Fatalf("same-length dirty edit: %v", err)
	}
	cache, _ := OpenCache(t.TempDir())
	_, err = cache.Open(ctx, b, func(context.Context) (Model, error) { os.WriteFile(path, []byte("tri"), 0600); return testModel(), nil })
	if !errors.Is(err, ErrInputsChanged) {
		t.Fatalf("race: %v", err)
	}
	if _, _, err := cache.Inspect(b); !os.IsNotExist(err) {
		t.Fatalf("published changing inputs: %v", err)
	}
}
func TestRecordPreservesDerivedFields(t *testing.T) {
	type inner struct {
		Heads []string `json:"-"`
		Stale bool     `json:"-"`
	}
	type record struct {
		Value inner
		Map   map[string][]int
		Nil   []string
	}
	original := record{Value: inner{Heads: []string{"a"}, Stale: true}, Map: map[string][]int{"b": {2}, "a": {1}}}
	data, err := MarshalRecord(original)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := MarshalRecord(original)
	if !bytes.Equal(data, again) {
		t.Fatal("record non-determinism")
	}
	var copy record
	if err := UnmarshalRecord(data, &copy); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(original, copy) {
		t.Fatalf("record lost state %+v", copy)
	}
}
func FuzzReader(f *testing.F) {
	b, _ := Encode(testModel(), [32]byte{})
	f.Add(b)
	f.Add([]byte("SAGAMAP1"))
	f.Fuzz(func(t *testing.T, b []byte) {
		r, err := FromBytes(b)
		if err != nil {
			return
		}
		defer r.Close()
		r.Lookup("a")
		r.Relationships("b", false, "")
		r.RelationshipsByType("explains")
		r.DocumentationAt("x.go", "rev", 1, 100)
	})
}

func TestConcurrentReaderClose(t *testing.T) {
	data, err := Encode(testModel(), [32]byte{})
	if err != nil {
		t.Fatal(err)
	}
	r, err := FromBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	fail := make(chan error, 8)
	for range 8 {
		wg.Go(func() {
			for range 100 {
				_, _, err := r.Lookup("a")
				if err != nil && !errors.Is(err, ErrClosed) {
					fail <- err
					return
				}
			}
		})
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	close(fail)
	for err := range fail {
		t.Fatal(err)
	}
}
