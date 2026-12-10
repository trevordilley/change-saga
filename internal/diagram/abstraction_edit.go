package diagram

import (
	"encoding/json"
	"fmt"
	"reflect"
)

var abstractionOperationNames = []string{"level-add", "level-rename", "level-move", "level-remove", "range-set", "range-clear", "expand-set", "expand-clear", "level-map-set", "level-map-clear"}

// IsAbstractionOperation identifies the focused metadata-only edit vocabulary.
func IsAbstractionOperation(name string) bool {
	for _, n := range abstractionOperationNames {
		if name == n {
			return true
		}
	}
	return false
}

func validateAbstractionOperationFields(raw map[string]json.RawMessage, op string) error {
	allowed := map[string]bool{"op": true, "id": true}
	switch op {
	case "level-add", "level-move":
		allowed["before"] = true
		allowed["set"] = true
	case "level-rename", "range-set", "expand-set", "level-map-set":
		allowed["set"] = true
	}
	for key := range raw {
		if !allowed[key] {
			return fmt.Errorf("%s does not accept %q", op, key)
		}
	}
	return nil
}
func abstractionSet(raw json.RawMessage, allowed []string, out any) error {
	var fields map[string]json.RawMessage
	if err := decodeStrict(raw, &fields); err != nil || fields == nil {
		return fmt.Errorf("set must be an object")
	}
	keys := map[string]bool{}
	for _, key := range allowed {
		keys[key] = true
	}
	for key := range fields {
		if !keys[key] {
			return fmt.Errorf("unknown set field %q", key)
		}
	}
	if err := rejectNullAbstraction(raw, "set"); err != nil {
		return err
	}
	return decodeStrict(raw, out)
}
func editAbstraction(d *Document, op Operation) error {
	canonical := Operation{Op: op.Op, ID: op.ID}
	switch op.Op {
	case "level-add", "level-move":
		canonical.Before = op.Before
		canonical.Set = op.Set
	case "level-rename", "range-set", "expand-set", "level-map-set":
		canonical.Set = op.Set
	}
	if !reflect.DeepEqual(op, canonical) {
		return fmt.Errorf("%s contains unrelated operation fields", op.Op)
	}
	if !identifier.MatchString(op.ID) {
		return fmt.Errorf("id must be a stable identifier")
	}
	if isElementAbstractionOperation(op.Op) {
		return editElementAbstraction(d, op)
	}
	if op.Op == "level-add" {
		var set struct {
			Name string   `json:"name"`
			Zoom *float64 `json:"zoom"`
		}
		if err := abstractionSet(op.Set, []string{"name", "zoom"}, &set); err != nil {
			return err
		}
		if set.Name == "" || set.Zoom == nil {
			return fmt.Errorf("level-add needs set.name and set.zoom")
		}
		if d.Abstraction == nil {
			d.Abstraction = &Abstraction{Version: AbstractionVersion}
		}
		if _, ok := d.Abstraction.levelIndex(op.ID); ok {
			return fmt.Errorf("level %s already exists", op.ID)
		}
		position := len(d.Abstraction.Levels)
		if op.Before != "" {
			var ok bool
			position, ok = d.Abstraction.levelIndex(op.Before)
			if !ok {
				return fmt.Errorf("before names unknown level %s", op.Before)
			}
		}
		levels := d.Abstraction.Levels
		level := AbstractionLevel{ID: op.ID, Name: set.Name, Zoom: *set.Zoom}
		d.Abstraction.Levels = append(levels[:position], append([]AbstractionLevel{level}, levels[position:]...)...)
		return nil
	}
	if d.Abstraction == nil {
		return fmt.Errorf("drawing has no authored abstraction registry; use level-add or complete source authoring")
	}
	position, ok := d.Abstraction.levelIndex(op.ID)
	if !ok {
		return fmt.Errorf("unknown level %s", op.ID)
	}
	switch op.Op {
	case "level-rename":
		var set struct {
			Name *string `json:"name"`
		}
		if err := abstractionSet(op.Set, []string{"name"}, &set); err != nil {
			return err
		}
		if set.Name == nil {
			return fmt.Errorf("level-rename needs set.name")
		}
		d.Abstraction.Levels[position].Name = *set.Name
	case "level-move":
		var set struct {
			Zoom *float64 `json:"zoom"`
		}
		if len(op.Set) > 0 {
			if err := abstractionSet(op.Set, []string{"zoom"}, &set); err != nil {
				return err
			}
		}
		if op.Before == op.ID {
			return fmt.Errorf("before cannot name the moved level itself")
		}
		if op.Before != "" {
			if _, ok := d.Abstraction.levelIndex(op.Before); !ok {
				return fmt.Errorf("before names unknown level %s", op.Before)
			}
		}
		level := d.Abstraction.Levels[position]
		if set.Zoom != nil {
			level.Zoom = *set.Zoom
		}
		d.Abstraction.Levels = append(d.Abstraction.Levels[:position], d.Abstraction.Levels[position+1:]...)
		target := len(d.Abstraction.Levels)
		if op.Before != "" {
			target, _ = d.Abstraction.levelIndex(op.Before)
		}
		levels := d.Abstraction.Levels
		d.Abstraction.Levels = append(levels[:target], append([]AbstractionLevel{level}, levels[target:]...)...)
	case "level-remove":
		if len(d.Abstraction.Levels) == 1 {
			return fmt.Errorf("cannot remove the last level; explicitly opt out through complete source authoring")
		}
		d.Abstraction.Levels = append(d.Abstraction.Levels[:position], d.Abstraction.Levels[position+1:]...)
	}
	return nil
}

func isElementAbstractionOperation(op string) bool {
	switch op {
	case "range-set", "range-clear", "expand-set", "expand-clear", "level-map-set", "level-map-clear":
		return true
	}
	return false
}
func editElementAbstraction(d *Document, op Operation) error {
	position := d.Index(op.ID)
	if position < 0 {
		return fmt.Errorf("unknown element %s", op.ID)
	}
	e := &d.Elements[position]
	clear := op.Op == "range-clear" || op.Op == "expand-clear" || op.Op == "level-map-clear"
	if clear && e.Abstraction == nil {
		return nil
	}
	if d.Abstraction == nil {
		return fmt.Errorf("%s requires a document abstraction registry", op.Op)
	}
	if e.Abstraction == nil {
		e.Abstraction = &ElementAbstraction{}
	}
	switch op.Op {
	case "range-set":
		var set struct {
			From    *string `json:"from"`
			Through *string `json:"through"`
		}
		if err := abstractionSet(op.Set, []string{"from", "through"}, &set); err != nil {
			return err
		}
		if set.From == nil && set.Through == nil {
			return fmt.Errorf("range-set needs from or through; use range-clear to span every level")
		}
		e.Abstraction.From = ""
		e.Abstraction.Through = ""
		if set.From != nil {
			if !identifier.MatchString(*set.From) {
				return fmt.Errorf("from must be a stable level ID")
			}
			e.Abstraction.From = *set.From
		}
		if set.Through != nil {
			if !identifier.MatchString(*set.Through) {
				return fmt.Errorf("through must be a stable level ID")
			}
			e.Abstraction.Through = *set.Through
		}
	case "range-clear":
		e.Abstraction.From = ""
		e.Abstraction.Through = ""
	case "expand-set":
		var set struct {
			Expands string `json:"expands"`
		}
		if err := abstractionSet(op.Set, []string{"expands"}, &set); err != nil {
			return err
		}
		if !identifier.MatchString(set.Expands) {
			return fmt.Errorf("expands must be a same-scope element ID")
		}
		e.Abstraction.Expands = set.Expands
	case "expand-clear":
		e.Abstraction.Expands = ""
	case "level-map-set":
		if e.Kind != "frame" {
			return fmt.Errorf("level-map-set requires a frame")
		}
		var set struct {
			LevelMap map[string]string `json:"level_map"`
		}
		if err := abstractionSet(op.Set, []string{"level_map"}, &set); err != nil {
			return err
		}
		if len(set.LevelMap) == 0 {
			return fmt.Errorf("level-map-set needs a nonempty complete map; use level-map-clear to freeze the source")
		}
		e.Abstraction.LevelMap = set.LevelMap
	case "level-map-clear":
		e.Abstraction.LevelMap = nil
	}
	if e.Abstraction.From == "" && e.Abstraction.Through == "" && e.Abstraction.Expands == "" && e.Abstraction.LevelMap == nil {
		e.Abstraction = nil
	}
	return nil
}
