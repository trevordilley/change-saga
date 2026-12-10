package fragmentcache

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSnapshotContextNativeFactsReceiptPreservesEmptyEncoding(t *testing.T) {
	c := identityContext()
	encoded, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "facts_receipt") {
		t.Fatal("empty facts changed legacy encoding")
	}
	// This fixed pre-receipt struct reproduces the original context schema and
	// field order; optional extension must preserve every old empty context key.
	legacy := struct {
		Version    int              `json:"version"`
		Repository Namespace        `json:"repository"`
		SagaID     string           `json:"saga_id"`
		SagaPath   string           `json:"saga_path"`
		Snapshot   SnapshotIdentity `json:"snapshot"`
		Source     *SourceContext   `json:"source,omitempty"`
		Comparison Comparison       `json:"comparison"`
		Renderer   Renderer         `json:"renderer"`
	}{c.Version, c.Repository, c.SagaID, c.SagaPath, c.Snapshot, c.Source, c.Comparison, c.Renderer}
	old, _ := c.Key()
	if old != ContextKey(address("context", legacy)) {
		t.Fatal("legacy empty context key changed")
	}
	c.FactsReceipt = "facts:v1:sha256:" + strings.Repeat("a", 64)
	next, err := c.Key()
	if err != nil || next == old {
		t.Fatal("native facts did not refine context", err)
	}
	c.FactsReceipt = "arbitrary-ref-digest"
	if _, err = c.Key(); err == nil {
		t.Fatal("malformed receipt accepted")
	}
}
