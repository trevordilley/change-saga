package currentrecord

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestRecordReadCacheSharesValidationAndOwnsReturnedBytes(t *testing.T) {
	c := recordReadCache{limit: 1024}
	var calls atomic.Int32
	decode := func(data []byte) (*Record, error) { calls.Add(1); return &Record{Content: bytes.Clone(data)}, nil }
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			v, err := c.read([]byte(`{"value":1}`), decode)
			if err != nil || string(v.Content) != `{"value":1}` {
				t.Errorf("read=%s %v", v.Content, err)
			}
			v.Content[0] = 'x'
		})
	}
	wg.Wait()
	v, err := c.read([]byte(`{"value":1}`), decode)
	if err != nil || string(v.Content) != `{"value":1}` || calls.Load() != 1 {
		t.Fatalf("shared mutable bytes or repeated validation: %s %v calls=%d", v.Content, err, calls.Load())
	}
	_, _ = c.read([]byte(`{"value":2}`), decode)
	if calls.Load() != 2 {
		t.Fatal("changed input reused old validation")
	}
}
func TestRecordReadCacheEvictsAndNeverKeepsInvalidRecords(t *testing.T) {
	c := recordReadCache{limit: 4}
	calls := 0
	decode := func(data []byte) (*Record, error) {
		calls++
		if bytes.Equal(data, []byte("bad")) {
			return nil, errors.New("invalid")
		}
		return &Record{Content: bytes.Clone(data)}, nil
	}
	for _, data := range []string{"one", "two", "one"} {
		_, _ = c.read([]byte(data), decode)
	}
	if calls != 3 || c.bytes > c.limit {
		t.Fatal("cache is unbounded or did not evict", calls, c.bytes)
	}
	for range 2 {
		if _, err := c.read([]byte("bad"), decode); err == nil {
			t.Fatal("accepted invalid record")
		}
	}
	if calls != 5 {
		t.Fatal("invalid result cached", calls)
	}
}

func TestRawDigestCacheKeepsCanonicalMeaningAndErrors(t *testing.T) {
	c := rawDigestCache{}
	calls := 0
	raw := []byte(`{"name":"value","elements":[{"id":"element"}]}`)
	load := func() (string, error) { calls++; return digestValue(json.RawMessage(raw)) }
	want, err := digestValue(json.RawMessage(raw))
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		got, err := c.digest(raw, load)
		if err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	if calls != 1 {
		t.Fatal("canonicalized unchanged bytes repeatedly", calls)
	}
	for range 2 {
		_, err := c.digest([]byte("bad"), func() (string, error) { calls++; return "", errors.New("invalid JSON") })
		if err == nil {
			t.Fatal("invalid digest accepted")
		}
	}
	if calls != 3 {
		t.Fatal("cached a failed digest", calls)
	}
}

func BenchmarkValidatedRecordRead(b *testing.B) {
	content := `{"elements":[` + strings.Repeat(`{"id":"element","label":"A node","source":{"path":"a.go","commit":"fixed"}},`, 500)
	content = strings.TrimSuffix(content, ",") + "]}"
	raw, err := json.Marshal(Record{Schema: Schema, Version: 1, Content: json.RawMessage(content)})
	if err != nil {
		b.Fatal(err)
	}
	b.Run("uncached", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := decodeRecord(raw); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("cached", func(b *testing.B) {
		c := recordReadCache{limit: 8 << 20}
		_, _ = c.read(raw, decodeRecord)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			if _, err := c.read(raw, decodeRecord); err != nil {
				b.Fatal(err)
			}
		}
	})
}
