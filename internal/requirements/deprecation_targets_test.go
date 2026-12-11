package requirements

import (
	"strings"
	"testing"
)

// A caller that already holds the inventory, such as the server's snapshot,
// supplies it: technical targets read it once and never load it again.
func TestDeprecationTargetsReadWhatTheCallerHolds(t *testing.T) {
	reads := 0
	targets := DeprecationTargets{Root: t.TempDir(), SagaID: "test", Inventory: func() (Inventory, error) {
		reads++
		return Inventory{SagaID: "test"}, nil
	}}
	for range 2 {
		if health := targets.Observe(DeprecationTarget{Target: "urn:change-saga:test:data-entity:gone", ContentDigest: "sha256:" + strings.Repeat("a", 64)}); health.Status != "missing" {
			t.Fatalf("health = %+v", health)
		}
	}
	if code, err := targets.RelatedCode("urn:change-saga:test:data-entity:gone"); err != nil || code != nil {
		t.Fatalf("related code = %v, %v", code, err)
	}
	if reads != 1 {
		t.Fatalf("the held inventory was read %d times, want once", reads)
	}
}
