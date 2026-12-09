package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Sources are native metadata captured by its existing owner. Plan prose capture
// does not start source/review comparisons. A missing comparison is never an
// immutable empty success. Only the three views consuming it require it.
type PlanPageSources struct {
	Document     *saga.Saga
	Stories      planStories
	SagaName     string
	Comparisons  []PlanComparisonMetadata
	ModelSources []PlanModelMetadata
}
type PlanModelMetadata struct {
	PlanID  string
	Sources []PlanModelSourceMetadata
	Reads   []SurfaceRequest
}
type PlanModelSourceMetadata struct {
	Source diagram.SourceReference
	View   planModelSourceView
}
type PlanSlideInputs struct {
	Target        string
	Visual        []byte
	VisualPresent bool
	Diagram       []byte
}
type planPageInputs struct {
	Manifest     saga.Manifest
	SagaName     string
	Plans        []*saga.Plan
	Plan         *saga.Plan
	Stories      planStories
	Comparison   *PlanComparisonMetadata
	Slides       []PlanSlideInputs
	ModelSources []PlanModelSourceMetadata
}

func (raw planPageInputs) modelSource(source diagram.SourceReference) planModelSourceView {
	for _, entry := range raw.ModelSources {
		if entry.Source == source {
			return entry.View
		}
	}
	return planModelSourceView{Target: source.Target, Digest: source.Revision, State: "unresolved", Note: "The exact assessed baseline is unavailable. Nothing was substituted."}
}
func (raw planPageInputs) slideVisual(slide *saga.Slide) (bool, string, slideNotes) {
	var visual PlanSlideInputs
	for _, entry := range raw.Slides {
		if entry.Target == slide.Target {
			visual = entry
			break
		}
	}
	paper := true
	if visual.VisualPresent || slide.MediaType != "image/svg+xml" && slide.MediaType != "text/html" {
		paper = visualPaperBytes(slide.MediaType, visual.Visual)
	}
	aspect := ""
	if slide.MediaType == "image/svg+xml" && visual.VisualPresent {
		aspect = svgAspectRatio(string(visual.Visual))
	}
	var source *diagram.Document
	if len(visual.Diagram) > 0 {
		if decoded, err := diagram.Decode(visual.Diagram); err == nil {
			source = &decoded
		}
	}
	return paper, aspect, slideNotesFromSource(source, domID(slide.Target))
}

// CapturePlanDataset owns raw Plan manifests, Task essays, slide bodies/notes
// and explicit current story labels before Markdown, diagrams or templates run.
// No source root, cache owner, live graph or resolver enters these page keys.
func CapturePlanDataset(ctx context.Context, sources PlanPageSources) (*PlanDataset, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if sources.Document == nil {
		return nil, fmt.Errorf("Plan capture requires native document")
	}
	document := sources.Document
	dataset := &PlanDataset{sagaID: document.Manifest.ID, pages: map[string][]byte{}, reads: map[string][]SurfaceRequest{}, missingMetadata: map[string]string{}}
	manifest := saga.Manifest{ID: document.Manifest.ID, Title: document.Manifest.Title}
	add := func(args PlanPageArgs, raw planPageInputs, reads []SurfaceRequest, missing string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := PlanPageRequest(args).canonical(); err != nil {
			return err
		}
		raw.Manifest = manifest
		encoded, err := json.Marshal(raw)
		if err != nil {
			return err
		}
		key := planSelectionKey(args)
		dataset.pages[key], dataset.reads[key], dataset.missingMetadata[key] = encoded, append([]SurfaceRequest{}, reads...), missing
		dataset.selections = append(dataset.selections, args)
		return nil
	}
	var plans []*saga.Plan
	for _, plan := range document.Plans {
		index := &saga.Plan{PlanManifest: saga.PlanManifest{ID: plan.ID, Title: plan.Title, Reviews: plan.Reviews, DeliveredAt: plan.DeliveredAt}, Target: plan.Target}
		for _, task := range plan.Tasks {
			index.Tasks = append(index.Tasks, &saga.Task{TaskManifest: saga.TaskManifest{State: task.State, Story: task.Story}})
		}
		plans = append(plans, index)
	}
	indexStories := planStories{}
	for _, plan := range document.Plans {
		for _, target := range plan.PlanStories() {
			if info, ok := sources.Stories[target]; ok {
				indexStories[target] = info
			}
		}
	}
	for _, delivered := range []bool{false, true} {
		if err := add(PlanPageArgs{ShowDelivered: delivered}, planPageInputs{Plans: plans, Stories: indexStories}, nil, ""); err != nil {
			return nil, err
		}
	}
	for _, plan := range document.Plans {
		// Native Plan routes require a deck; Task routes remain independently valid.
		var slides []PlanSlideInputs
		if plan.Deck != nil {
			for _, slide := range plan.Deck.Slides {
				value := PlanSlideInputs{Target: slide.Target}
				data, err := os.ReadFile(filepath.Join(slide.Directory, filepath.FromSlash(slide.Entrypoint)))
				if err == nil {
					value.Visual, value.VisualPresent = append([]byte{}, data...), true
				} else if !os.IsNotExist(err) {
					return nil, fmt.Errorf("Plan slide %s: %w", slide.Target, err)
				}
				if slide.Diagram != nil {
					data, err := os.ReadFile(filepath.Join(slide.Directory, filepath.FromSlash(slide.Diagram.Source)))
					if err == nil {
						value.Diagram = append([]byte{}, data...)
					} else if !os.IsNotExist(err) {
						return nil, err
					}
				}
				slides = append(slides, value)
			}
		}
		var comparison *PlanComparisonMetadata
		for i := range sources.Comparisons {
			if sources.Comparisons[i].PlanID == plan.ID {
				if comparison != nil {
					return nil, fmt.Errorf("duplicate Plan comparison")
				}
				comparison = &sources.Comparisons[i]
			}
		}
		var model *PlanModelMetadata
		for i := range sources.ModelSources {
			if sources.ModelSources[i].PlanID == plan.ID {
				if model != nil {
					return nil, fmt.Errorf("duplicate Plan model metadata")
				}
				model = &sources.ModelSources[i]
			}
		}
		sections := []string{"", "assumptions", "data-model", "walkthrough", "tasks"}
		for _, section := range sections {
			if plan.Deck == nil {
				continue
			}
			args := PlanPageArgs{Plan: plan.ID, Section: section}
			owned, err := clonePlanForPage(plan, args)
			if err != nil {
				return nil, err
			}
			raw := planPageInputs{Plan: owned, Stories: planStoriesForPage(sources.Stories, plan, args)}
			var reads []SurfaceRequest
			missing := ""
			switch section {
			case "", "walkthrough", "tasks":
				if len(plan.Reviews) > 0 && comparison == nil {
					missing = "requires already captured native comparison metadata"
				}
				if comparison != nil && comparison.Failure != "" {
					missing = "native comparison failed: " + comparison.Failure
				}
				if comparison != nil {
					copy := *comparison
					if section != "tasks" {
						copy.Rows, copy.Unplanned = nil, nil
					}
					raw.Comparison = &copy
				}
			}
			if section == "walkthrough" {
				raw.Slides = slides
				for _, slide := range plan.Deck.Slides {
					reads = append(reads, planSlideRequest(plan, slide))
				}
			}
			if section == "" {
				// Inline essay images use the same finite native slide resources.
				for _, slide := range plan.Deck.Slides {
					if len(slide.MediaType) >= 6 && slide.MediaType[:6] == "image/" {
						reads = append(reads, planSlideRequest(plan, slide))
					}
				}
			}
			if section == "data-model" && model != nil {
				raw.ModelSources = model.Sources
				reads = append(reads, model.Reads...)
			}
			if section == "data-model" && plan.DataModel != nil && plan.DataModel.Diagram != nil {
				reads = append(reads, assetRequest(SurfaceVisual, planHref(plan.ID)+"/data-model/visual", AssetArgs{Package: plan.Target, File: "data-model.svg"}))
				for _, element := range plan.DataModel.Diagram.Elements {
					if element.Source != nil && !hasPlanModelSource(raw.ModelSources, *element.Source) {
						missing = "requires captured model source metadata"
					}
				}
			}
			if section == "tasks" || section == "walkthrough" {
				reads = append(reads, planBoardCodeRequests(plan)...)
			}
			if err := add(args, raw, reads, missing); err != nil {
				return nil, err
			}
		}
		for _, task := range plan.Tasks {
			args := PlanPageArgs{Plan: plan.ID, Section: "tasks", Task: task.ID}
			owned, err := clonePlanForPage(plan, args)
			if err != nil {
				return nil, err
			}
			if err := add(args, planPageInputs{Plan: owned, Stories: planStoriesForPage(sources.Stories, plan, args), SagaName: sources.SagaName}, planBoardCodeRequests(plan), ""); err != nil {
				return nil, err
			}
		}
	}
	return dataset, ctx.Err()
}
func hasPlanModelSource(sources []PlanModelSourceMetadata, source diagram.SourceReference) bool {
	for _, entry := range sources {
		if entry.Source == source {
			return true
		}
	}
	return false
}
func planSlideRequest(plan *saga.Plan, slide *saga.Slide) SurfaceRequest {
	return assetRequest(SurfaceAsset, planHref(plan.ID)+"/visual/"+url.PathEscape(slide.ID), AssetArgs{Package: slide.Target, File: slide.Entrypoint})
}
func planTaskCodeRequests(plan *saga.Plan, task *saga.Task) []SurfaceRequest {
	var result []SurfaceRequest
	for index := range task.Code {
		result = append(result, PinnedCodeSurfaceRequest("/api/task-code", PinnedCodeArgs{Plan: plan.ID, Task: task.ID, Reference: index}))
	}
	return result
}

// Every native board keeps all peer code controls in its drawers, including
// a selected Task page. Their source bodies remain with the pinned-code owner.
func planBoardCodeRequests(plan *saga.Plan) []SurfaceRequest {
	var reads []SurfaceRequest
	for _, task := range plan.Tasks {
		reads = append(reads, planTaskCodeRequests(plan, task)...)
	}
	return reads
}

func planStoriesForPage(stories planStories, plan *saga.Plan, args PlanPageArgs) planStories {
	result := planStories{}
	features := map[string]bool{}
	for _, target := range plan.PlanStories() {
		if info, ok := stories[target]; ok {
			result[target] = info
			features[info.Feature] = true
		}
	}
	if args.Task == "" && (args.Section == "tasks" || args.Section == "walkthrough") {
		for target, info := range stories {
			if features[info.Feature] {
				result[target] = info
			}
		}
		if args.Section == "walkthrough" {
			for _, slide := range plan.Deck.Slides {
				for _, item := range slide.Items {
					if info, ok := stories[item.Record]; ok {
						result[item.Record] = info
					}
				}
			}
		}
	}
	return result
}

// Keep every input consumed by native board drawers, including all Task essays.
// Remove only fields that this page projection never displays.
func clonePlanForPage(plan *saga.Plan, args PlanPageArgs) (*saga.Plan, error) {
	copy, err := clonePlanRecord(plan)
	if err != nil {
		return nil, err
	}
	owned := *copy
	owned.Path = ""
	for _, task := range owned.Tasks {
		task.Path = ""
		// Page templates consume reference labels and indices; the independent
		// pinned-code dependency owns exact source commits, digests and bytes.
		for i, ref := range task.Code {
			task.Code[i] = coderef.Reference{Path: ref.Path, Start: ref.Start, End: ref.End, Note: ref.Note}
		}
		if args.Task == "" && args.Section != "tasks" && args.Section != "walkthrough" {
			task.TaskManifest = saga.TaskManifest{ID: task.ID, Title: task.Title, Phase: task.Phase, Story: task.Story, DependsOn: task.DependsOn, State: task.State}
			task.Essay = ""
		}
	}
	if args.Task != "" {
		owned.PlanManifest = saga.PlanManifest{ID: plan.ID, Title: plan.Title, Phases: plan.Phases, DeliveredAt: plan.DeliveredAt, Assumptions: plan.Assumptions}
		// Drawer backlinks consume slide title/target and every Task Item record.
		if plan.Deck != nil {
			owned.Deck = &saga.Deck{}
			for _, slide := range plan.Deck.Slides {
				var items []*saga.Item
				for _, item := range slide.Items {
					if plan.FindTask(item.Record) != nil {
						items = append(items, &saga.Item{ItemManifest: saga.ItemManifest{Record: item.Record}})
					}
				}
				if len(items) > 0 {
					owned.Deck.Slides = append(owned.Deck.Slides, &saga.Slide{SlideManifest: saga.SlideManifest{Title: slide.Title}, Target: slide.Target, Items: items})
				}
			}
		}
	} else if args.Section == "assumptions" || args.Section == "data-model" {
		owned.Deck = &saga.Deck{}
	}
	return &owned, nil
}

// CaptureSelectedPlans pairs original GitSource with callback-scoped files. It
// owns exact baseline metadata before extracted roots disappear; rendering owns
// no file access and never rediscovers history from a temporary directory.
func CaptureSelectedPlans(ctx context.Context, selected SelectedSnapshot, comparisons ...PlanComparisonMetadata) (*PlanDataset, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	document, validation, err := saga.LoadNarrative(selected.SagaRoot)
	if err != nil {
		return nil, err
	}
	if !validation.Valid {
		return nil, fmt.Errorf("selected Plan narrative is invalid")
	}
	options := requirements.LoadOptions{GitSource: &selected.View.SagaGitSource}
	records, err := requirements.LoadWithOptions(selected.SagaRoot, document.Manifest.ID, options)
	if err != nil {
		return nil, err
	}
	sources := PlanPageSources{Document: document, Stories: planStoriesFrom(document, records), SagaName: filepath.Base(selected.View.Owner.SagaRoot), Comparisons: comparisons}
	var inventory *requirements.InventoryCapture
	var inventoryErr error
	for _, plan := range document.Plans {
		if plan.DataModel == nil || plan.DataModel.Diagram == nil {
			continue
		}
		hasSources := false
		for _, element := range plan.DataModel.Diagram.Elements {
			hasSources = hasSources || element.Source != nil
		}
		if !hasSources {
			continue
		}
		if inventory == nil && inventoryErr == nil {
			captured, e := requirements.CaptureInventory(selected.SagaRoot, document.Manifest.ID, selected.View.SagaGitSource)
			inventoryErr = e
			inventory = &captured
		}
		resolve := planModelSourceResolver(selected.SagaRoot, document.Manifest.ID, inventory.Inventory, inventoryErr, options)
		metadata := PlanModelMetadata{PlanID: plan.ID}
		for _, element := range plan.DataModel.Diagram.Elements {
			if element.Source == nil || hasPlanModelSource(metadata.Sources, *element.Source) {
				continue
			}
			metadata.Sources = append(metadata.Sources, PlanModelSourceMetadata{Source: *element.Source, View: resolve(*element.Source)})

		}
		// The native inventory success used by this resolver includes its full
		// deferred consistency closure. Validation stays with the asset owner.
		for _, visual := range inventory.Visuals {
			metadata.Reads = append(metadata.Reads, InventoryVisualRequest(visual))
		}
		sources.ModelSources = append(sources.ModelSources, metadata)
	}
	return CapturePlanDataset(ctx, sources)
}
