package server

import (
	"bytes"
	"context"
	"reflect"
	"testing"
)

func TestPreparedProductCaptureSharesGraphWithoutChangingInputs(t *testing.T) {
	ctx := context.Background()
	sources := productFixture(t)
	dataset := mustProduct(t, sources)
	if len(dataset.order) < 3 || len(sources.Records.Relations) == 0 {
		t.Fatal("fixture must exercise multiple selections and native relations")
	}
	// A whole-catalog capture must retain exactly the inputs produced by an
	// independent native demand capture, including its currency observations.
	for _, args := range dataset.order {
		got := dataset.pages[args]
		want, err := captureProductContent(ctx, sources, args)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.raw, want.raw) || !reflect.DeepEqual(got.code, want.code) || !reflect.DeepEqual(got.reads, want.reads) {
			t.Fatalf("shared capture changed native owned inputs for %+v", args)
		}
		gotSpec, err := NewSurfaceSpec(ProductPageRequest(args), got, narrativeRenderer(), nil)
		if err != nil {
			t.Fatal(err)
		}
		wantSpec, err := NewSurfaceSpec(ProductPageRequest(args), want, narrativeRenderer(), nil)
		if err != nil || gotSpec.InputFingerprint != wantSpec.InputFingerprint {
			t.Fatalf("shared capture changed native key for %+v: %v", args, err)
		}
	}

	// Reuse is limited to this capture, not a global graph that survives changed
	// authored relations. Previously captured pages must remain independently owned.
	for i := range sources.Records.Relations {
		sources.Records.Relations[i].Rationale += " Changed for the next capture."
	}
	changed := mustProduct(t, sources)
	affected, unaffected := 0, 0
	for _, args := range dataset.order {
		before := dataset.pages[args]
		raw, err := before.decode()
		if err != nil {
			t.Fatal(err)
		}
		if len(raw.RelationObservations) > 0 {
			affected++
			if bytes.Equal(before.raw, changed.pages[args].raw) {
				t.Fatalf("next capture reused an old relation observation for %+v", args)
			}
		} else {
			unaffected++
			if !bytes.Equal(before.raw, changed.pages[args].raw) {
				t.Fatalf("unconsumed relation changed inputs for %+v", args)
			}
		}
	}
	if affected == 0 || unaffected == 0 {
		t.Fatalf("fixture must distinguish consumed relation inputs: affected=%d unaffected=%d", affected, unaffected)
	}
}
