package diagram

import (
	"bytes"
	"fmt"
	"testing"
)

func TestCompositionOwnedInputsRetainNestedOpaqueNativeBytes(t *testing.T) {
	leaf := SourceReference{Target: "urn:test:leaf", Revision: "leaf-pin"}
	nested := SourceReference{Target: "urn:test:nested", Revision: "nested-pin"}
	opaque := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="10 20 200 100"><rect x="10" y="20" width="200" height="100"/></svg>`)
	child := Document{Version: 1, Width: 400, Height: 250, Elements: []Element{{ID: "leaf", Kind: "frame", Style: "normal", X: 20, Y: 20, Width: 300, Height: 180, Source: &leaf}}}
	doc := Document{Version: 1, Width: 800, Height: 500, Elements: []Element{{ID: "nested", Kind: "frame", Style: "normal", X: 20, Y: 20, Width: 700, Height: 400, Source: &nested}}}
	composition, err := ResolveComposition(doc, func(ref SourceReference) (ResolvedSource, error) {
		switch ref {
		case nested:
			return ResolvedSource{Document: &child}, nil
		case leaf:
			return ResolvedSource{SVG: opaque}, nil
		default:
			return ResolvedSource{}, fmt.Errorf("missing source")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	expected, err := composition.Render(Options{Title: "Owned"})
	if err != nil {
		t.Fatal(err)
	}
	captured, err := composition.CaptureInputs()
	if err != nil {
		t.Fatal(err)
	}
	if len(captured.Sources) != 2 {
		t.Fatal("lost nested source")
	}
	// Mutate both the caller inputs and resolved native source tree. The DTO
	// must retain original source bytes, including non-zero opaque origins.
	opaque[0] = 'X'
	child.Elements = nil
	doc.Elements = nil
	for key, source := range composition.sources {
		if len(source.SVG) > 0 {
			source.SVG[0] = 'X'
		}
		if source.Document != nil {
			source.Document.Elements = nil
		}
		composition.sources[key] = source
	}
	restored, err := captured.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	actual, err := restored.Render(Options{Title: "Owned"})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actual, expected) {
		t.Fatal("owned composition changed native render bytes")
	}
}
