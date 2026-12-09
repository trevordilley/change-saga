package requirements

import "encoding/json"

// InventoryInputs detaches the native reader's metadata and explicitly resolved
// saved content. It contains no roots, mutexes, GitSource or lazy history handle.
// Callers resolve their complete finite pin closure before capture; unresolved
// pins stay unresolved in the returned source-free Inventory.
type InventoryInputs struct {
	SagaID  string
	Format  int
	Records []InventoryRecordInputs
}

// Plain DTO aliases retain native synthesized IDs; current-record MarshalJSON
// deliberately drops those fields when writing authored content.
type TechnicalRevisionInputs TechnicalRevision
type TechnicalEventInputs TechnicalEvent

type InventoryRecordInputs struct {
	Record                        TechnicalRecord
	Revisions                     []TechnicalRevisionInputs
	Events                        []TechnicalEventInputs
	RevisionHeads, LifecycleHeads []string
	ContentDigest                 string
	CurrentRevision               *TechnicalRevisionInputs
	CurrentLifecycle              *TechnicalEventInputs
	Saved                         []InventorySavedInput
}
type InventorySavedInput struct {
	Pin      string
	Revision *TechnicalRevisionInputs
}

func (d *Inventory) CaptureInputs(pins []DocumentationLink) (InventoryInputs, error) {
	out := InventoryInputs{SagaID: d.SagaID, Format: d.Format}
	for i := range d.Records {
		r := &d.Records[i]
		input := InventoryRecordInputs{Record: *r, RevisionHeads: r.RevisionHeads, LifecycleHeads: r.LifecycleHeads}
		for _, revision := range r.Revisions {
			input.Revisions = append(input.Revisions, TechnicalRevisionInputs(revision))
		}
		for _, event := range r.Events {
			input.Events = append(input.Events, TechnicalEventInputs(event))
		}
		if r.CurrentRevision != nil {
			input.CurrentRevision = (*TechnicalRevisionInputs)(r.CurrentRevision)
		}
		if r.CurrentLifecycle != nil {
			input.CurrentLifecycle = (*TechnicalEventInputs)(r.CurrentLifecycle)
		}
		if r.CurrentRevision != nil {
			input.ContentDigest, _ = r.CurrentContentDigest()
		}
		seen := map[string]bool{}
		for _, pin := range pins {
			if pin.Target == r.Target && !seen[pin.Revision] {
				seen[pin.Revision] = true
				input.Saved = append(input.Saved, InventorySavedInput{pin.Revision, (*TechnicalRevisionInputs)(r.Revision(pin.Revision))})
			}
		}
		out.Records = append(out.Records, input)
	}
	data, err := json.Marshal(out)
	if err != nil {
		return InventoryInputs{}, err
	}
	var owned InventoryInputs
	err = json.Unmarshal(data, &owned)
	return owned, err
}

func (i InventoryInputs) Inventory() Inventory {
	d := Inventory{SagaID: i.SagaID, Format: i.Format}
	for _, input := range i.Records {
		r := input.Record
		r.Revisions, r.Events = nil, nil
		for _, revision := range input.Revisions {
			r.Revisions = append(r.Revisions, TechnicalRevision(revision))
		}
		for _, event := range input.Events {
			r.Events = append(r.Events, TechnicalEvent(event))
		}
		r.RevisionHeads, r.LifecycleHeads = input.RevisionHeads, input.LifecycleHeads
		r.CurrentRevision = (*TechnicalRevision)(input.CurrentRevision)
		r.CurrentLifecycle = (*TechnicalEvent)(input.CurrentLifecycle)
		r.contentDigest = input.ContentDigest
		// Exact aliases are separate from the authored history list.
		r.historical = map[string]*TechnicalRevision{}
		for _, saved := range input.Saved {
			r.historical[saved.Pin] = (*TechnicalRevision)(saved.Revision)
		}
		d.Records = append(d.Records, r)
	}
	return d
}
