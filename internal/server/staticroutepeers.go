package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Canonical args deliberately discard native nonconsumed compact/deprecation
// arrays. Rehydrate only those fixed selectors to use the accepted query factory.
func hydrateStaticDeprecationArgs(a DeprecationReadArgs) DeprecationReadArgs {
	if a.Query != nil {
		a.Query = cloneDeprecationReadQuery(a.Query)
		if a.Compact {
			a.Query.Compact = []string{"1"}
		}
		if a.Deprecation != "" {
			a.Query.Deprecation = []string{a.Deprecation}
		}
	}
	return a
}
func canonicalStaticDeprecationQuery(q url.Values) (url.Values, error) {
	request, err := DeprecationReadRequestFromQuery(q)
	if err != nil {
		return nil, err
	}
	encoded, err := request.CanonicalArgs.canonicalSurfaceArgs()
	if err != nil {
		return nil, err
	}
	var args DeprecationReadArgs
	if err = json.Unmarshal(encoded, &args); err != nil {
		return nil, err
	}
	args = hydrateStaticDeprecationArgs(args)
	// The accepted factory must still recognize this exact fixed receipt.
	if _, err = args.canonicalSurfaceArgs(); err != nil {
		return nil, err
	}
	return args.query(), nil
}

// Capture each finite native selector once, retaining all owning input/check
// DTOs. No rendering, HTML crawl or independently completed body enters capture.
func (c *staticCapture) ensureDeprecation(ctx context.Context, args DeprecationReadArgs) (SurfaceRequest, error) {
	request := DeprecationReadRequest(args)
	key, err := request.canonical()
	if err != nil {
		return SurfaceRequest{}, err
	}
	if c.deprecationInputs == nil || c.document == nil {
		return SurfaceRequest{}, fmt.Errorf("native deprecation owner was not installed")
	}
	if c.deprecationCaptured[string(key)] {
		return request, ctx.Err()
	}
	captured, err := CaptureSelectedDeprecationReads(ctx, c.selected, c.document, []DeprecationReadArgs{args})
	if err != nil {
		return SurfaceRequest{}, err
	}
	checks, err := captured.ExpectedInventoryVisualInputs()
	if err != nil {
		return SurfaceRequest{}, err
	}
	if err = c.addVisuals(ctx, checks); err != nil {
		return SurfaceRequest{}, err
	}
	for _, row := range captured.reads {
		spec, err := describeStaticNative(ctx, c.selected.View, captured, row.Request)
		if err != nil {
			return SurfaceRequest{}, err
		}
		if err = c.registry.Register(spec, captured); err != nil {
			return SurfaceRequest{}, err
		}
		logical, err := NativeStaticRequest(row.Request)
		if err != nil {
			return SurfaceRequest{}, err
		}
		if err = c.registry.Bind(logical, row.Request); err != nil {
			return SurfaceRequest{}, err
		}
		rowKey, err := row.Request.canonical()
		if err != nil {
			return SurfaceRequest{}, err
		}
		if !c.deprecationCaptured[string(rowKey)] {
			c.deprecationInputs.reads = append(c.deprecationInputs.reads, row)
		}
		c.deprecationCaptured[string(rowKey)] = true
	}
	c.deprecationCaptured[string(key)] = true
	return request, ctx.Err()
}

func (c *staticCapture) withPeerReads(ctx context.Context, spec SurfaceSpec) (SurfaceSpec, error) {
	if c.deprecationInputs == nil {
		return spec, nil
	} // standalone registry composition, not full native assembly
	var selections []DeprecationReadArgs
	addTarget := func(target string) {
		if target != "" {
			selections = append(selections, DeprecationReadArgs{Target: target, Children: true, Compact: true})
		}
	}
	addCode := func(code CapturedCode) {
		for _, ref := range code.References {
			if ref.LocationLabel != "" {
				selections = append(selections, DeprecationReadArgs{Reference: ref.LocationLabel, Compact: true})
			}
		}
	}
	addPin := func(pin PinnedCodeSurfaceInputs) {
		if pin.Comparison == nil {
			addCode(pin.Code)
		}
		if pin.Selections != nil {
			for _, selected := range pin.Selections.Selected {
				addCode(selected)
			}
		}
	}
	var content func(PageShellContent) error
	content = func(value PageShellContent) error {
		switch value := value.(type) {
		case directoryInlineContent:
			return content(value.inline)
		case ProductPageContent:
			for _, code := range value.code {
				addCode(code.Code)
			}
		case TechnicalPageContent:
			if value.args.Kind == DirectoryTechnicalRecord {
				target, err := requirements.TechnicalURN(c.document.Manifest.ID, value.args.RecordKind, value.args.ID)
				if err != nil {
					return err
				}
				addTarget(target)
			}
			if value.directory != nil {
				composed, err := value.directoryComposition()
				if err != nil {
					return err
				}
				return content(composed)
			}
			{
				var raw technicalPageRaw
				if err := json.Unmarshal(value.raw, &raw); err != nil {
					return err
				}
				addCode(raw.Code)
				if raw.Board != nil && !raw.Board.Unresolved && raw.Board.Revision != nil {
					target, err := requirements.WhiteboardURN(c.document.Manifest.ID, raw.Board.ID)
					if err != nil {
						return err
					}
					selections = append(selections, DeprecationReadArgs{Target: target, Children: true, Compact: true, ContentDigest: whiteboardContentDigest(*raw.Board.Revision)})
				}
				if raw.Essay != nil {
					addTarget(raw.Essay.Target)
				}
			}
		}
		return nil
	}
	switch input := spec.OwnedInputs.(type) {
	case NarrativeSurfaceInputs:
		addTarget(input.Fragment.Target)
		spec.Dependencies = append(spec.Dependencies, HistorySurfaceRequest(input.Fragment.Target))
		if input.Fragment.HasCode {
			spec.Dependencies = append(spec.Dependencies, PinnedCodeSurfaceRequest("/api/target-code", PinnedCodeArgs{Target: input.Fragment.Target}))
		}
		for _, landmark := range input.Fragment.Landmarks {
			if landmark.HasCode {
				spec.Dependencies = append(spec.Dependencies, PinnedCodeSurfaceRequest("/api/target-code", PinnedCodeArgs{Target: landmark.Target}))
			}
		}
	case fragmentWrapperInputs:
		addTarget(input.Fragment.Target)
	case PinnedCodeSurfaceInputs:
		addPin(input)
	case technicalInspectorInputs:
		addPin(input.Code)
		addCode(input.Evidence)
	case pageShellInputs:
		if err := content(input.content); err != nil {
			return SurfaceSpec{}, err
		}
	case staticNativeInputs:
		if spec.LogicalPath == "/decks" {
			var document saga.Saga
			if err := json.Unmarshal(input.Decks, &document); err != nil {
				return SurfaceSpec{}, err
			}
			for _, deck := range document.DocumentationDecks() {
				addTarget(deck.Target)
				for _, slide := range deck.Slides {
					addTarget(slide.Target)
				}
			}
		}
	}
	// Native reference-code and review-file wrapper locations are captured fields,
	// never extracted from rendered tables or arbitrary links.
	if input, ok := spec.OwnedInputs.(ComparisonSurfaceInputs); ok && strings.HasSuffix(spec.LogicalPath, "/file-diff") && input.SelectedPath != "" {
		args := spec.CanonicalArgs.(ComparisonArgs)
		selection := DeprecationReadArgs{Reference: args.Ref, Compact: true}
		if args.Ref == "" {
			selection.File = input.SelectedPath
		}
		selections = append(selections, selection)
	}
	// Code-page wrappers render the catalog's native selected-file reference,
	// even when the browser's opening ref was an older or renamed selection.
	if input, ok := spec.OwnedInputs.(ComparisonSurfaceInputs); ok && input.SelectedPath != "" && !strings.HasSuffix(spec.LogicalPath, "/file-diff") {
		selections = append(selections, DeprecationReadArgs{Reference: fileLocation(input.Catalog.BaseOID, input.Catalog.HeadOID, input.SelectedPath, false), Compact: true})
	}
	for _, selection := range selections {
		request, err := c.ensureDeprecation(ctx, selection)
		if err != nil {
			return SurfaceSpec{}, err
		}
		spec.Dependencies = append(spec.Dependencies, request)
	}
	return spec, ctx.Err()
}
