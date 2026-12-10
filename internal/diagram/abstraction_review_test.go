package diagram

import (
	"strings"
	"testing"
)

func TestAbstractionGeneralEditMetadataIngress(t *testing.T) {
	d := abstractionDoc()
	d.Elements = []Element{compositionNode("a", 10, 20)}
	before, _ := Encode(d)
	for _, raw := range []string{
		`[{"op":"update","id":"a","set":{"abstraction":null}}]`,
		`[{"op":"update","id":"a","set":{"abstraction":{"from":null}}}]`,
		`[{"op":"update","id":"a","set":{"abstraction":{"level_map":null}}}]`,
		`[{"op":"update","id":"a","set":{"abstraction":{"level_map":{"child":null}}}}]`,
		`[{"op":"add","element":{"id":"b","kind":"node","shape":"rect","x":300,"y":20,"width":100,"height":100,"style":"normal","abstraction":null}}]`,
		`[{"op":"add","element":{"id":"b","kind":"node","shape":"rect","x":300,"y":20,"width":100,"height":100,"style":"normal","abstraction":{"through":null}}}]`,
	} {
		ops, err := DecodeOperations([]byte(raw))
		if err == nil {
			_, _, err = Edit(d, ops)
		}
		if err == nil || !strings.Contains(err.Error(), "null") {
			t.Errorf("null metadata accepted or wrong diagnostic: %s: %v", raw, err)
		}
	}
	for _, raw := range []string{
		`[{"op":"update","id":"a","set":{"abstraction":{}}}]`,
		`[{"op":"add","element":{"id":"b","kind":"node","shape":"rect","x":300,"y":20,"width":100,"height":100,"style":"normal","abstraction":{}}}]`,
	} {
		ops, err := DecodeOperations([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		edited, _, err := Edit(d, ops)
		if err != nil {
			t.Fatal(err)
		}
		if edited.Elements[len(edited.Elements)-1].Abstraction != nil {
			t.Fatal("empty edit metadata was persisted")
		}
	}
	after, _ := Encode(d)
	if string(before) != string(after) {
		t.Fatal("edit changed the original document")
	}
}

func TestAbstractionEditRejectsInvalidClone(t *testing.T) {
	d := abstractionDoc()
	d.Abstraction.Version = 99
	if _, _, err := Edit(d, nil); err == nil {
		t.Fatal("invalid in-memory document silently cloned to an empty document")
	}
}

func TestAbstractionMembershipHonorsSuppressedLegacyPaint(t *testing.T) {
	d := abstractionDoc()
	a, b := compositionNode("a", 10, 20), compositionNode("b", 300, 20)
	a.Visibility = "overview"
	d.Elements = []Element{a, b, {ID: "ab", Kind: "edge", From: "a", To: "b", Style: "normal", Points: []Point{{X: 100, Y: 40}, {X: 300, Y: 40}}}}
	c, err := ResolveComposition(d, nil)
	if err != nil {
		t.Fatal("legacy adoption must remain valid", err)
	}
	scene := c.Abstraction()
	for _, path := range []string{"a", "ab"} {
		if len(findAbstraction(t, scene, path).Membership) != 0 {
			t.Errorf("suppressed %s reports effective membership", path)
		}
	}
	if len(findAbstraction(t, scene, "b").Membership) != len(d.Abstraction.Levels) {
		t.Fatal("visible membership lost")
	}
	found := false
	for _, diagnostic := range scene.Diagnostics {
		if diagnostic.Element == "ab" && strings.Contains(diagnostic.Message, "suppress") {
			found = true
		}
	}
	if !found {
		t.Error("suppressed connection has no diagnostic")
	}
	for _, level := range d.Abstraction.Levels {
		svg, err := c.Render(Options{Level: level.ID})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(svg), `id="a"`) || strings.Contains(string(svg), `id="ab"`) || !strings.Contains(string(svg), `id="b"`) {
			t.Fatal("static output disagrees with effective membership")
		}
	}
}
