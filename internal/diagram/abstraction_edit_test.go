package diagram

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func abstractionOps(t *testing.T, raw string) []Operation {
	t.Helper()
	ops, err := DecodeOperations([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return ops
}
func TestAbstractionLevelOperations(t *testing.T) {
	d := abstractionDoc()
	before, _ := Encode(d)
	renamed, _, err := Edit(d, abstractionOps(t, `[{"op":"level-rename","id":"system","set":{"name":"Systems renamed"}}]`))
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Abstraction.Levels[1].ID != "system" || renamed.Abstraction.Levels[1].Name != "Systems renamed" {
		t.Fatal("rename changed identity")
	}
	after, _ := Encode(d)
	if string(before) != string(after) {
		t.Fatal("source mutated")
	}
	// Only the final state must have ordered anchors; both operations repair it.
	moved, _, err := Edit(d, abstractionOps(t, `[{"op":"level-move","id":"detail","before":"system","set":{"zoom":2}},{"op":"level-move","id":"system","before":"code","set":{"zoom":4}}]`))
	if err != nil {
		t.Fatal(err)
	}
	if moved.Abstraction.Levels[1].ID != "detail" || moved.Abstraction.Levels[2].ID != "system" {
		t.Fatal("move order")
	}
	legacy := sample()
	legacyBefore, _ := Encode(legacy)
	added, _, err := Edit(legacy, abstractionOps(t, `[{"op":"level-add","id":"only","set":{"name":"Only","zoom":1}}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(added.Abstraction.Levels) != 1 {
		t.Fatal("single level not authored")
	}
	legacyAfter, _ := Encode(legacy)
	if string(legacyBefore) != string(legacyAfter) {
		t.Fatal("legacy mutated")
	}
	// Remove a referenced level and repair that reference in the same array.
	d = expansionDoc()
	edited, _, err := Edit(d, abstractionOps(t, `[{"op":"level-remove","id":"system"},{"op":"update","id":"summary","set":{"abstraction":{"through":"abstract"}}}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(edited.Abstraction.Levels) != 3 {
		t.Fatal("remove failed")
	}
}
func TestAbstractionLevelOperationsAtomicFailures(t *testing.T) {
	d := expansionDoc()
	before, _ := Encode(d)
	for _, raw := range []string{
		`[{"op":"level-remove","id":"system"}]`,
		`[{"op":"level-rename","id":"system","set":{"name":""}}]`,
		`[{"op":"level-move","id":"system","before":"detail","set":{"zoom":0}}]`,
		`[{"op":"level-move","id":"system","before":"system"}]`,
		`[{"op":"level-add","id":"system","set":{"name":"Duplicate","zoom":3}}]`,
		`[{"op":"level-add","id":"new","before":"missing","set":{"name":"New","zoom":3}}]`,
		`[{"op":"level-rename","id":"missing","set":{"name":"Missing"}}]`,
		`[{"op":"level-rename","id":"system","set":{"name":null}}]`,
		`[{"op":"level-rename","id":"system","set":{"Name":"Wrong case"}}]`,
		`[{"op":"level-rename","id":"system","set":{"name":"S","zoom":3}}]`,
	} {
		_, _, err := Edit(d, abstractionOps(t, raw))
		if err == nil {
			t.Errorf("accepted %s", raw)
		}
		after, _ := Encode(d)
		if string(before) != string(after) {
			t.Fatal("failed edit changed source")
		}
	}
	for _, raw := range []string{`[{"op":"level-remove","id":"system","cascade":false}]`, `[{"op":"level-add","id":"new","dx":0,"set":{"name":"New","zoom":3}}]`, `[{"op":"level-rename","id":"system","before":"code","set":{"name":"S"}}]`} {
		if _, err := DecodeOperations([]byte(raw)); err == nil {
			t.Errorf("accepted unrelated fields %s", raw)
		}
	}
	if _, _, err := Edit(d, []Operation{{Op: "level-rename", ID: "system", DX: 2, Set: json.RawMessage(`{"name":"S"}`)}}); err == nil {
		t.Fatal("direct operations bypass strict shape")
	}
	single := abstractionDoc()
	single.Abstraction.Levels = single.Abstraction.Levels[:1]
	if _, _, err := Edit(single, []Operation{{Op: "level-remove", ID: "abstract"}}); err == nil || !strings.Contains(err.Error(), "last level") {
		t.Fatal(err)
	}
	renamed, _, err := Edit(d, abstractionOps(t, `[{"op":"level-rename","id":"abstract","set":{"name":"Changed"}}]`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(renamed.Elements, d.Elements) {
		t.Fatal("rename changed geometry or pins")
	}
}

func TestAbstractionRangeExpansionMapEdit(t *testing.T) {
	d := expansionDoc()
	before, _ := Encode(d)
	edited, _, err := Edit(d, abstractionOps(t, `[{"op":"range-set","id":"summary","set":{"through":"abstract"}},{"op":"range-set","id":"child","set":{"from":"system"}},{"op":"range-set","id":"link","set":{"from":"system"}}]`))
	if err != nil {
		t.Fatal(err)
	}
	if edited.Elements[2].Parent != d.Elements[2].Parent || edited.Elements[2].Abstraction.Expands != "summary" {
		t.Fatal("range edit changed parent or expansion")
	}
	cleared, _, err := Edit(d, abstractionOps(t, `[{"op":"expand-clear","id":"child"},{"op":"range-clear","id":"child"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Elements[2].Abstraction != nil {
		t.Fatal("empty metadata retained")
	}
	h, c := mappedFixture()
	changed, _, err := Edit(h, abstractionOps(t, `[{"op":"level-map-clear","id":"mapped"}]`))
	if err != nil {
		t.Fatal(err)
	}
	comp, err := ResolveComposition(changed, func(SourceReference) (ResolvedSource, error) { return ResolvedSource{Document: &c}, nil })
	if err != nil {
		t.Fatal(err)
	}
	if comp.Abstraction().LocalDepths(1)["mapped"] != 1 {
		t.Fatal("clear did not freeze opening level")
	}
	mapped, _, err := Edit(changed, abstractionOps(t, `[{"op":"level-map-set","id":"mapped","set":{"level_map":{"abstract":"system","system":"detail"}}}]`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(mapped, h) {
		t.Fatal("map round trip changed source")
	}
	after, _ := Encode(d)
	if string(before) != string(after) {
		t.Fatal("source changed")
	}
	// Rename plus range repair in one batch preserves references and permits an
	// intermediate graph that is invalid until the rest of the operations apply.
	_, _, err = Edit(d, abstractionOps(t, `[{"op":"range-clear","id":"summary"},{"op":"expand-clear","id":"child"},{"op":"range-clear","id":"child"}]`))
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{`[{"op":"range-set","id":"child","set":{}}]`, `[{"op":"expand-set","id":"child","set":{"expands":"missing"}}]`, `[{"op":"range-set","id":"child","set":{"from":"code","through":"abstract"}}]`, `[{"op":"level-map-set","id":"child","set":{"level_map":{"a":"abstract"}}}]`, `[{"op":"range-set","id":"child","set":{"from":null}}]`} {
		if _, _, err := Edit(d, abstractionOps(t, raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	if _, err := DecodeOperations([]byte(`[{"op":"range-clear","id":"child","set":{}}]`)); err == nil {
		t.Fatal("clear accepted set")
	}
}
