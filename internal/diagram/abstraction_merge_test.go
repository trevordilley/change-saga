package diagram

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func mergeDocument(t *testing.T, name string) Document {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "abstraction-merge", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
func TestAbstractionMergeCompatibleContributions(t *testing.T) {
	base, ours, theirs, merged, child := mergeDocument(t, "base"), mergeDocument(t, "ours"), mergeDocument(t, "theirs"), mergeDocument(t, "merged"), mergeDocument(t, "child")
	for _, d := range []Document{base, ours, theirs, merged} {
		if err := d.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	if merged.Abstraction.Levels[2] != ours.Abstraction.Levels[2] || merged.Elements[3].Note != ours.Elements[3].Note {
		t.Fatal("lost ours")
	}
	if !reflect.DeepEqual(merged.Elements[4:], theirs.Elements[4:]) {
		t.Fatal("lost theirs")
	}
	for i, e := range base.Elements {
		if merged.Elements[i].ID != e.ID || !reflect.DeepEqual(merged.Elements[i].Source, e.Source) {
			t.Fatal("changed stable identity/pin")
		}
	}
	before, _ := Encode(merged)
	comp, err := ResolveComposition(merged, func(ref SourceReference) (ResolvedSource, error) {
		if ref != *base.Elements[1].Source {
			t.Fatal("followed a replacement pin")
		}
		return ResolvedSource{Document: &child}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(findAbstraction(t, comp.Abstraction(), "detail-link").Membership, []string{"detail", "code"}) {
		t.Fatal("lost endpoint-limited membership")
	}
	for _, level := range merged.Abstraction.Levels {
		if _, err := comp.Render(Options{Level: level.ID}); err != nil {
			t.Fatal(err)
		}
	}
	after, _ := Encode(merged)
	if !bytes.Equal(before, after) {
		t.Fatal("inspection/render changed merged inputs")
	}
}
func TestAbstractionMergeStructuralConflictAndUnresolvedMeaning(t *testing.T) {
	removed := mergeDocument(t, "removed")
	if err := removed.Validate(); err != nil {
		t.Fatal(err)
	}
	invalid := mergeDocument(t, "invalid-merge")
	if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "unknown level") {
		t.Fatalf("removal/range conflict not exposed: %v", err)
	}
	ours, theirs := mergeDocument(t, "ours"), mergeDocument(t, "conflicting-name")
	for _, d := range []Document{ours, theirs} {
		if err := d.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	a, b := ours.Abstraction.Levels[2], theirs.Abstraction.Levels[2]
	if a.ID != b.ID || a.Name == b.Name {
		t.Fatal("fixture lost competing meanings on the same stable ID")
	}
	// Both are structurally valid. No merged winner is manufactured for this case;
	// the recorded reconciliation exercise must ask for the intended meaning.
	if _, err := os.Stat(filepath.Join("testdata", "abstraction-merge", "resolved-name.json")); !os.IsNotExist(err) {
		t.Fatal("semantic conflict was silently resolved")
	}
}

func TestAbstractionMergeMapAdjacencyOrderAndBoundsConflicts(t *testing.T) {
	base := mergeDocument(t, "base")
	for _, tc := range []struct {
		name      string
		edit      func(*Document)
		reference string
	}{
		{"order", func(d *Document) {
			d.Abstraction.Levels[1], d.Abstraction.Levels[2] = d.Abstraction.Levels[2], d.Abstraction.Levels[1]
		}, "zoom"},
		{"adjacency", func(d *Document) { d.Elements[0].Abstraction.Through = "system" }, "mapped"},
		{"map", func(d *Document) { d.Elements[1].Abstraction.LevelMap["system"] = "abstract" }, "level_map"},
		{"bounds", func(d *Document) { d.Elements[1].Width = 500 }, "mapped"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := clone(base)
			if err != nil {
				t.Fatal(err)
			}
			tc.edit(&d)
			err = d.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.reference) {
				t.Fatalf("missing affected reference %q: %v", tc.reference, err)
			}
		})
	}
}
