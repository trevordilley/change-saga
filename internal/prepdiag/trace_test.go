package prepdiag

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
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
