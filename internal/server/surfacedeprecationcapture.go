package server

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/deprecationview"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// CaptureSelectedDeprecationReads owns the finite actual native selectors and
// expands compact detail links without templates, Markdown or HTML scraping.
// No comparison is started. Source resolution uses the paired selected index,
// attributes and file tree with original lifetime-owned object resolution.
func CaptureSelectedDeprecationReads(ctx context.Context, selected SelectedSnapshot, document *saga.Saga, selections []DeprecationReadArgs) (*DeprecationReadDataset, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if document == nil || document.Root != selected.SagaRoot || selected.View.SagaGitSource.Commit == "" {
		return nil, fmt.Errorf("deprecation capture requires the selected native document")
	}
	records, e := requirements.LoadWithOptions(selected.SagaRoot, document.Manifest.ID, requirements.LoadOptions{GitSource: &selected.View.SagaGitSource})
	if e != nil {
		return nil, e
	}
	return captureSelectedDeprecationReadsWithRecords(ctx, selected, document, selections, records)
}

// The selected callback may retain this owned requirements projection for
// sibling selectors. It never survives the callback or substitutes for fresh
// source/attribute checks performed by the selected owner.
func captureSelectedDeprecationReadsWithRecords(ctx context.Context, selected SelectedSnapshot, document *saga.Saga, selections []DeprecationReadArgs, records requirements.Document) (*DeprecationReadDataset, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if document == nil || document.Root != selected.SagaRoot || selected.View.SagaGitSource.Commit == "" || records.SagaID != document.Manifest.ID {
		return nil, fmt.Errorf("deprecation capture requires the selected native document")
	}
	dataset := &DeprecationReadDataset{}
	seen := map[string]bool{}
	for len(selections) > 0 {
		if len(seen) > 100000 {
			return nil, fmt.Errorf("deprecation read closure exceeds native bound")
		}
		a := selections[0]
		selections = selections[1:]
		request := DeprecationReadRequest(a)
		key, e := request.canonical()
		if e != nil {
			return nil, e
		}
		if seen[string(key)] {
			continue
		}
		seen[string(key)] = true
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		input, ids, e := captureSelectedDeprecationRead(ctx, selected, document, records, a)
		if e != nil {
			return nil, e
		}
		if a.Compact && !input.EmptyPlan {
			for _, id := range ids {
				urn, _ := requirements.DeprecationURN(document.Manifest.ID, id)
				q := a.query()
				q.Del("compact")
				q.Set("deprecation", urn)
				detail := DeprecationReadArgsFromQuery(q)
				selections = append(selections, detail)
			}
		}
		deprecationNativeDiagnostics(&input, selected)
		raw, e := json.Marshal(input)
		if e != nil {
			return nil, e
		}
		dataset.reads = append(dataset.reads, capturedDeprecationRead{Request: request, Raw: raw})
	}
	if _, e := dataset.ExpectedInventoryVisualInputs(); e != nil {
		return nil, e
	}
	return dataset, ctx.Err()
}

func captureSelectedDeprecationRead(ctx context.Context, selected SelectedSnapshot, document *saga.Saga, records requirements.Document, a DeprecationReadArgs) (deprecationReadInputs, []string, error) {
	input := deprecationReadInputs{SagaID: document.Manifest.ID, Code: a.File != "" || a.Reference != "", Full: !a.Compact}
	if a.Target == "" && !input.Code && a.Deprecation == "" {
		return input, nil, &selectionError{status: 400, message: "requires target, ref or file"}
	}
	if deprecationPlanTarget(document.Manifest.ID, a.Target) {
		input.EmptyPlan = true
		return input, nil, nil
	}
	if a.Target != "" {
		if _, e := requirements.DeprecationTargetKind(document.Manifest.ID, a.Target); e != nil {
			return input, nil, &selectionError{status: 400, message: "invalid target"}
		}
	}
	var closureErr error
	selectedTargets := deprecationTargetSelection(document, document.Manifest.ID, a.Target, a.Children, nil, func(id string) []string {
		targets, visuals, compositions, e := captureDeprecationBoardChildren(ctx, selected, document.Manifest.ID, id, a.ContentDigest)
		closureErr = e
		input.Visuals = append(input.Visuals, visuals...)
		input.Compositions = append(input.Compositions, compositions...)
		return targets
	})
	if closureErr != nil {
		return input, nil, closureErr
	}
	var ids []string
	if a.Compact && !input.Code {
		for _, dep := range records.Deprecations {
			if deprecationSummarySelected(dep, records.SagaID, selectedTargets) {
				ids = append(ids, dep.Identity.ID)
			}
		}
	} else {
		filter := deprecationview.Filter{ID: a.Deprecation}
		var resolver deprecationview.Resolver
		head := ""
		close := func() {}
		if input.Code {
			if e := selected.ValidateSourceInputs(ctx); e != nil {
				return input, nil, e
			}
			if selected.View.CodeResolver == nil {
				return input, nil, fmt.Errorf("selected deprecation evidence requires its original object resolver")
			}
			native, h, c, e := (PinnedCodeSurfaceProducer{SourceRoot: selected.SourceRoot}).codeContext(ctx, selected.View)
			if e != nil {
				return input, nil, e
			}
			head, close = h, c
			if selected.View.Snapshot.Comparison.Kind == fragmentcache.CommittedComparison {
				head = selected.View.Snapshot.Comparison.Head
			}
			defer close()
			location := coderef.Location{Commit: head, Path: a.File}
			if a.Reference != "" {
				var e error
				location, e = coderef.ParseLocation(a.Reference)
				if e != nil {
					return input, nil, &selectionError{status: 400, message: "invalid exact reference"}
				}
			}
			if e := location.Validate(); e != nil {
				return input, nil, &selectionError{status: 400, message: "invalid code location"}
			}
			exists, e := selected.View.CodeResolver.CommitExists(ctx, location.Commit)
			if e != nil || !exists {
				return input, nil, fmt.Errorf("required exact deprecation source commit is unavailable")
			}
			filter.Ref = &location
			settled := &settledResolver{resolver: native}
			resolver = settled
		}
		doc := records
		if !input.Code && a.Deprecation == "" {
			// ContentSnapshot selects whole records by current candidates. Preserve all
			// competing assertions whenever any selected target matches.
			doc.Deprecations = nil
			for _, dep := range records.Deprecations {
				if deprecationSummarySelected(dep, records.SagaID, selectedTargets) {
					doc.Deprecations = append(doc.Deprecations, dep)
				}
			}
		}
		targets := requirements.NewDeprecationTargetCaptureContext(ctx, selected.SagaRoot, document.Manifest.ID, selected.View.SagaGitSource)
		input.Facts = deprecationview.CaptureInputs(ctx, doc, head, resolver, filter, targets)
		observed, e := targets.Inputs()
		if e != nil {
			return input, nil, e
		}
		input.Visuals = append(input.Visuals, observed.Visuals...)
		input.Compositions = append(input.Compositions, observed.Compositions...)
		input.TargetReadFailures = append(input.TargetReadFailures, observed.Failures...)
		if settled, ok := resolver.(*settledResolver); ok && settled.provisional.Load() {
			return input, nil, fmt.Errorf("required deprecation evidence resolution is provisional")
		}
		if e := ctx.Err(); e != nil {
			return input, nil, e
		}
		ids = deprecationview.SelectedIDs(input.Facts)
	}
	if a.Compact {
		for _, dep := range records.Deprecations {
			if slices.Contains(ids, dep.Identity.ID) {
				input.Definitions = append(input.Definitions, captureDeprecationDefinition(records.SagaID, dep))
			}
		}
	}
	if input.Code {
		if e := selected.ValidateSourceInputs(ctx); e != nil {
			return input, nil, e
		}
	}
	return input, ids, nil
}
func captureDeprecationDefinition(sagaID string, dep requirements.Deprecation) deprecationReadDefinition {
	row := deprecationReadDefinition{Identity: dep.Identity, RevisionHeads: dep.RevisionHeads, CurrentRevision: (*deprecationview.DeprecationRevisionInput)(dep.CurrentRevision), CurrentLifecycle: (*deprecationview.DeprecationEventInput)(dep.CurrentLifecycle)}
	for _, rev := range deprecationDefinitionHeads(dep, sagaID) {
		row.Revisions = append(row.Revisions, deprecationview.DeprecationRevisionInput(rev))
	}
	return row
}

func captureDeprecationBoardChildren(ctx context.Context, selected SelectedSnapshot, sagaID, id, digest string) ([]string, []requirements.InventoryVisualInputs, []requirements.DeprecationCompositionInputs, error) {
	options := requirements.LoadOptions{GitSource: &selected.View.SagaGitSource}
	revision, e := requirements.LoadWhiteboardWithOptions(selected.SagaRoot, sagaID, id, digest, options)
	if e := ctx.Err(); e != nil {
		return nil, nil, nil, e
	}
	if e != nil || revision == nil {
		if digest != "" {
			return nil, nil, nil, fmt.Errorf("required saved deprecation whiteboard %s at %s is unavailable", id, digest)
		}
		return nil, nil, nil, nil
	}
	_, composition, e := requirements.LoadWhiteboardCompositionWithOptions(selected.SagaRoot, sagaID, id, digest, options)
	if e != nil {
		return nil, nil, nil, e
	}
	inventory, e := requirements.CaptureInventory(selected.SagaRoot, sagaID, selected.View.SagaGitSource)
	if e != nil {
		return nil, nil, nil, e
	}
	visuals := append([]requirements.InventoryVisualInputs{}, inventory.Visuals...)
	// Composition includes exact source pins, including historical and nested
	// definitions. Resolve those pins against the original bounded Git source.
	for _, source := range composition.Sources {
		pin := saga.DocumentationLink{Target: source.Reference.Target, Revision: source.Reference.Revision}
		revision := inventory.Inventory.Pinned(pin)
		if revision == nil {
			return nil, nil, nil, fmt.Errorf("required saved deprecation source %s is unavailable", pin.Revision)
		}
		if revision.Visual != nil {
			visual, e := requirements.CaptureInventoryVisual(selected.SagaRoot, &inventory.Inventory, pin.Target, pin.Revision)
			if e != nil {
				return nil, nil, nil, e
			}
			visuals = append(visuals, visual)
		}
	}
	targets, e := deprecationCompositionTargets(composition)
	return targets, visuals, []requirements.DeprecationCompositionInputs{{CompositionInputs: composition, Options: diagram.Options{Title: revision.Name}}}, e
}
func deprecationCompositionTargets(inputs diagram.CompositionInputs) ([]string, error) {
	composition, e := inputs.Resolve()
	if e != nil {
		return nil, e
	}
	description, e := composition.Describe("")
	if e != nil {
		return nil, e
	}
	var targets []string
	for _, instance := range append(description.Elements, description.Connections...) {
		if instance.Source != nil {
			targets = append(targets, instance.Source.Target)
		}
	}
	return targets, nil
}
