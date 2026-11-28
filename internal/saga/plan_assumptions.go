package saga

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// PlanAssumptions records the human's premises and expected consequences. Nil
// means not collected; explicit empty arrays mean the human identified none.
// HumanInput is an authored reference to that conversation, not proof of approval.
type PlanAssumptions struct {
	HumanInput string           `json:"human_input"`
	Initial    []PlanAssumption `json:"initial"`
	Outcome    []PlanAssumption `json:"outcome"`
}

type PlanAssumption struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Statement string   `json:"statement"`
	Tasks     []string `json:"tasks,omitempty"`
	Check     string   `json:"check"`
	IfFalse   string   `json:"if_false"`
	Status    string   `json:"status,omitempty"`
	Evidence  string   `json:"evidence,omitempty"`
}

type PlanAssumptionRecord struct {
	PlanAssumption
	Kind   string `json:"kind"`
	Target string `json:"target"`
}

// The authored-record decoder rejects derived fields. Decode the query projection
// separately so embedding it does not accidentally reject its own kind/target.
func (record *PlanAssumptionRecord) UnmarshalJSON(data []byte) error {
	type fields PlanAssumption
	var wire struct {
		fields
		Kind   string `json:"kind"`
		Target string `json:"target"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&wire); err != nil {
		return err
	}
	*record = PlanAssumptionRecord{PlanAssumption: PlanAssumption(wire.fields), Kind: wire.Kind, Target: wire.Target}
	return nil
}

func (value *PlanAssumptions) UnmarshalJSON(data []byte) error {
	type plain PlanAssumptions
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode((*plain)(value)); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for _, name := range []string{"human_input", "initial", "outcome"} {
		if raw, ok := fields[name]; !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return fmt.Errorf("assumptions require explicit %s; ask the human, including whether none apply", name)
		}
	}
	return nil
}

func (value *PlanAssumption) UnmarshalJSON(data []byte) error {
	type plain PlanAssumption
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode((*plain)(value)); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for name, raw := range fields {
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return fmt.Errorf("assumption %s must not be null", name)
		}
	}
	return nil
}

func ValidatePlanAssumptions(value *PlanAssumptions) error {
	if value == nil {
		return nil
	}
	if strings.TrimSpace(value.HumanInput) == "" || utf8.RuneCountInString(value.HumanInput) > 4000 {
		return fmt.Errorf("assumptions need human_input naming where the human supplied or confirmed this set (1 to 4000 characters)")
	}
	if value.Initial == nil || value.Outcome == nil {
		return fmt.Errorf("assumptions need initial and outcome arrays, including [] when the human explicitly identifies none")
	}
	seen := map[string]bool{}
	for _, group := range [][]PlanAssumption{value.Initial, value.Outcome} {
		if len(group) > 200 {
			return fmt.Errorf("an assumption set may contain at most 200 records")
		}
		for _, record := range group {
			if !ValidID(record.ID) || seen[record.ID] {
				return fmt.Errorf("assumption %q needs an ID unique across both sets", record.ID)
			}
			seen[record.ID] = true
			for _, field := range []struct {
				name, text string
				limit      int
			}{{"title", record.Title, 240}, {"statement", record.Statement, 8000}, {"check", record.Check, 8000}, {"if_false", record.IfFalse, 4000}} {
				if strings.TrimSpace(field.text) == "" || utf8.RuneCountInString(field.text) > field.limit {
					return fmt.Errorf("assumption %s needs %s of 1 to %d characters", record.ID, field.name, field.limit)
				}
			}
			tasks := map[string]bool{}
			if len(record.Tasks) > 1000 {
				return fmt.Errorf("assumption %s names too many Tasks", record.ID)
			}
			for _, id := range record.Tasks {
				if !ValidID(id) || tasks[id] {
					return fmt.Errorf("assumption %s needs unique Task IDs of this Plan", record.ID)
				}
				tasks[id] = true
			}
			switch record.Status {
			case "", "unverified":
			case "supported", "refuted":
				if strings.TrimSpace(record.Evidence) == "" {
					return fmt.Errorf("assumption %s needs evidence for its %s assessment", record.ID, record.Status)
				}
			default:
				return fmt.Errorf("assumption %s status must be unverified, supported or refuted", record.ID)
			}
			if utf8.RuneCountInString(record.Evidence) > 16000 {
				return fmt.Errorf("assumption %s evidence exceeds 16000 characters", record.ID)
			}
		}
	}
	return nil
}

func ValidatePlanAssumptionTasks(value *PlanAssumptions, tasks []TaskManifest) error {
	if value == nil {
		return nil
	}
	known := map[string]bool{}
	for _, task := range tasks {
		known[task.ID] = true
	}
	for _, group := range [][]PlanAssumption{value.Initial, value.Outcome} {
		for _, record := range group {
			for _, id := range record.Tasks {
				if !known[id] {
					return fmt.Errorf("assumption %s names Task %s, which is not in this Plan", record.ID, id)
				}
			}
		}
	}
	return nil
}

func (plan *Plan) AssumptionRecords() []PlanAssumptionRecord {
	result := []PlanAssumptionRecord{}
	if plan.Assumptions == nil {
		return result
	}
	for _, group := range []struct {
		kind   string
		values []PlanAssumption
	}{{"initial", plan.Assumptions.Initial}, {"outcome", plan.Assumptions.Outcome}} {
		for _, record := range group.values {
			if record.Status == "" {
				record.Status = "unverified"
			}
			result = append(result, PlanAssumptionRecord{PlanAssumption: record, Kind: group.kind, Target: plan.Target + ":assumption:" + record.ID})
		}
	}
	return result
}

func (plan *Plan) AssumptionsForTask(id string) []PlanAssumptionRecord {
	result := []PlanAssumptionRecord{}
	for _, record := range plan.AssumptionRecords() {
		if len(record.Tasks) == 0 || slices.Contains(record.Tasks, id) {
			result = append(result, record)
		}
	}
	return result
}
