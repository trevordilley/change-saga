package server

import (
	"encoding/json"

	"github.com/twentyideas/changesaga/internal/saga"
)

// Native records embed strict authored-file decoders. Their JSON is not a
// portable native snapshot: promoted decoders reject runtime members, and
// private metadata is omitted. Own every field these Plan templates consume.
// Directories and other borrowed roots are deliberately absent.
type planOwnedRecord struct {
	Manifest saga.PlanManifest
	Target   string
	Deck     *planOwnedDeck
	Tasks    []planOwnedTask
}
type planOwnedTask struct {
	Manifest      saga.TaskManifest
	Target, Essay string
}
type planOwnedDeck struct {
	Manifest saga.DeckManifest
	Target   string
	Slides   []planOwnedSlide
}
type planOwnedSlide struct {
	Manifest saga.SlideManifest
	Target   string
	Items    []planOwnedItem
}
type planOwnedItem struct {
	Manifest saga.ItemManifest
	Target   string
	Code     []saga.CodeFile
}

func ownPlanRecord(plan *saga.Plan) *planOwnedRecord {
	if plan == nil {
		return nil
	}
	result := &planOwnedRecord{Manifest: plan.PlanManifest, Target: plan.Target}
	for _, task := range plan.Tasks {
		result.Tasks = append(result.Tasks, planOwnedTask{Manifest: task.TaskManifest, Target: task.Target, Essay: task.Essay})
	}
	if plan.Deck != nil {
		result.Deck = &planOwnedDeck{Manifest: plan.Deck.DeckManifest, Target: plan.Deck.Target}
		for _, slide := range plan.Deck.Slides {
			value := planOwnedSlide{Manifest: slide.SlideManifest, Target: slide.Target}
			for _, item := range slide.Items {
				value.Items = append(value.Items, planOwnedItem{Manifest: item.ItemManifest, Target: item.Target, Code: item.Code})
			}
			result.Deck.Slides = append(result.Deck.Slides, value)
		}
	}
	return result
}
func (r *planOwnedRecord) native() *saga.Plan {
	if r == nil {
		return nil
	}
	plan := &saga.Plan{PlanManifest: r.Manifest, Target: r.Target}
	for _, task := range r.Tasks {
		plan.Tasks = append(plan.Tasks, &saga.Task{TaskManifest: task.Manifest, Target: task.Target, Essay: task.Essay})
	}
	if r.Deck != nil {
		plan.Deck = &saga.Deck{DeckManifest: r.Deck.Manifest, Target: r.Deck.Target}
		for _, slide := range r.Deck.Slides {
			value := &saga.Slide{SlideManifest: slide.Manifest, Target: slide.Target}
			for _, item := range slide.Items {
				value.Items = append(value.Items, &saga.Item{ItemManifest: item.Manifest, Target: item.Target, Code: item.Code})
			}
			plan.Deck.Slides = append(plan.Deck.Slides, value)
		}
	}
	return plan
}
func clonePlanRecord(plan *saga.Plan) (*saga.Plan, error) {
	data, err := json.Marshal(ownPlanRecord(plan))
	if err != nil {
		return nil, err
	}
	var record planOwnedRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, err
	}
	return record.native(), nil
}

type planPageWireInputs struct {
	Manifest     saga.Manifest
	SagaName     string
	Plans        []*planOwnedRecord
	Plan         *planOwnedRecord
	Stories      planStories
	Comparison   *PlanComparisonMetadata
	Slides       []PlanSlideInputs
	ModelSources []PlanModelSourceMetadata
}

func (raw planPageInputs) MarshalJSON() ([]byte, error) {
	wire := planPageWireInputs{Manifest: raw.Manifest, SagaName: raw.SagaName, Plan: ownPlanRecord(raw.Plan), Stories: raw.Stories, Comparison: raw.Comparison, Slides: raw.Slides, ModelSources: raw.ModelSources}
	for _, plan := range raw.Plans {
		wire.Plans = append(wire.Plans, ownPlanRecord(plan))
	}
	return json.Marshal(wire)
}
func (raw *planPageInputs) UnmarshalJSON(data []byte) error {
	var wire planPageWireInputs
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	*raw = planPageInputs{Manifest: wire.Manifest, SagaName: wire.SagaName, Plan: wire.Plan.native(), Stories: wire.Stories, Comparison: wire.Comparison, Slides: wire.Slides, ModelSources: wire.ModelSources}
	for _, plan := range wire.Plans {
		raw.Plans = append(raw.Plans, plan.native())
	}
	return nil
}
