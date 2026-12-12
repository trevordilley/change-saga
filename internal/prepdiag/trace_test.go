package prepdiag

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestNestedAndBoundedSnapshot(t *testing.T) {
	t.Setenv("CHANGE_SAGA_PREP_DIAGNOSTIC", filepath.Join(t.TempDir(), "pass"))
	trace := NewFromEnv()
	ctx, end := Span(With(context.Background(), trace), "parent", "typed")
	child, finish := Span(ctx, "child", "")
	Block(child, "dependency", "fingerprint", "known_owner_normal_store_miss")
	Unit(child, "typed", true, true, "pending")
	time.Sleep(time.Millisecond)
	trace.Write("deadline")
	finish()
	end()
	trace.Write("complete")
	b, err := os.ReadFile(trace.path + ".complete.json")
	if err != nil {
		t.Fatal(err)
	}
	var x map[string]any
	if err = json.Unmarshal(b, &x); err != nil {
		t.Fatal(err)
	}
	p, c := trace.metrics["parent"], trace.metrics["child"]
	if p.Calls != 1 || c.Calls != 1 || p.ExclusiveNS < 0 || p.InclusiveNS != p.ExclusiveNS+c.InclusiveNS {
		t.Fatalf("nested accounting: %+v %+v", p, c)
	}
	if len(trace.active) != 0 || trace.blocks[0].Parent != "typed" || trace.units["typed"].Attempts != 1 {
		t.Fatal("lost typed state")
	}
}

func TestLiveProgressIsAnOwnedBoundedCopy(t *testing.T) {
	trace := New(filepath.Join(t.TempDir(), "pass"))
	ctx := With(t.Context(), trace)
	var ends []func()
	for range 20 {
		_, end := Span(ctx, "native_facts", "private-source-path")
		ends = append(ends, end)
	}
	Count(ctx, "cache_hit", 1)
	copy := trace.Progress()
	if len(copy.Active) != 16 || copy.Counts["cache_hit"] != 1 {
		t.Fatal(copy)
	}
	copy.Counts["cache_hit"] = 999
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 100 {
			Count(ctx, "cache_hit", 1)
		}
	})
	wg.Go(func() {
		for range 100 {
			_ = trace.Progress()
		}
	})
	wg.Wait()
	for _, end := range ends {
		end()
	}
	final := trace.Progress()
	if len(final.Active) != 0 || final.Counts["cache_hit"] != 101 {
		t.Fatal(final)
	}
	b, _ := json.Marshal(copy)
	if bytes.Contains(b, []byte("private-source-path")) {
		t.Fatal("live progress exposed an ID")
	}
}
func TestDisabled(t *testing.T) {
	t.Setenv("CHANGE_SAGA_PREP_DIAGNOSTIC", "")
	if NewFromEnv() != nil {
		t.Fatal("enabled")
	}
	ctx, end := Span(context.Background(), "x", "")
	Count(ctx, "x", 1)
	end()
	var trace *Trace
	trace.Write("complete")
}
