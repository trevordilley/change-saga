package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/twentyideas/changesaga/internal/saga"
)

// DirectoryDetailKind describes existing native destinations, not a second
// routing framework. The corresponding page family owns its SurfaceRequest
// and content builder. Flags have no standalone native detail route.
type DirectoryDetailKind string

const (
	DirectoryStory            DirectoryDetailKind = "story"
	DirectoryCriterion        DirectoryDetailKind = "criterion"
	DirectoryTerm             DirectoryDetailKind = "term"
	DirectoryPersona          DirectoryDetailKind = "persona"
	DirectoryFeature          DirectoryDetailKind = "feature"
	DirectoryTheme            DirectoryDetailKind = "feature-theme"
	DirectoryTechnicalRecord  DirectoryDetailKind = "technical-record"
	DirectoryWhiteboardDetail DirectoryDetailKind = "whiteboard"
	DirectoryTechnicalEssay   DirectoryDetailKind = "technical-essay"
)

type DirectoryDetailSelection struct {
	Kind DirectoryDetailKind
	// ContentDigest preserves the native selector, including legacy revision IDs.
	RecordKind, ID, CriterionID, ContentDigest, Focus, LogicalPath string
}

func directoryDetailSelections(s DirectoryPageSources) []DirectoryDetailSelection {
	var rows []DirectoryDetailSelection
	for _, story := range s.Records.Stories {
		rows = append(rows, DirectoryDetailSelection{Kind: DirectoryStory, ID: story.Identity.ID, LogicalPath: requirementStoryHref(story.Identity.ID)})
		if story.CurrentRevision != nil {
			for _, criterion := range story.CurrentRevision.AcceptanceCriteria {
				rows = append(rows, DirectoryDetailSelection{Kind: DirectoryCriterion, ID: story.Identity.ID, CriterionID: criterion.ID, LogicalPath: requirementCriterionHref(story.Identity.ID, criterion.ID)})
			}
		}
	}
	for _, term := range s.Records.Terms {
		rows = append(rows, DirectoryDetailSelection{Kind: DirectoryTerm, ID: term.Identity.ID, LogicalPath: termHref(term.Identity.ID)})
	}
	for _, persona := range s.Records.Personas {
		rows = append(rows, DirectoryDetailSelection{Kind: DirectoryPersona, ID: persona.Identity.ID, LogicalPath: personaHref(persona.Identity.ID)})
	}
	for _, f := range s.Document.Features {
		rows = append(rows, DirectoryDetailSelection{Kind: DirectoryFeature, ID: f.ID, LogicalPath: featureHref(f.ID)})
	}
	for _, theme := range s.Document.FeatureThemes {
		rows = append(rows, DirectoryDetailSelection{Kind: DirectoryTheme, ID: theme.ID, LogicalPath: featureThemeHref(theme.ID)})
	}
	for _, record := range s.Inventory.Records {
		path := technicalHref(record.Kind, record.Identity.ID, "")
		rows = append(rows, DirectoryDetailSelection{Kind: DirectoryTechnicalRecord, RecordKind: record.Kind, ID: record.Identity.ID, LogicalPath: path})
		for _, revision := range record.Revisions {
			rows = append(rows, DirectoryDetailSelection{Kind: DirectoryTechnicalRecord, RecordKind: record.Kind, ID: record.Identity.ID, ContentDigest: revision.ID, LogicalPath: path})
		}
	}
	// Deprecation rows keep their authored saved-content links. Their selectors
	// belong to the detail families even when the current revision has changed.
	for _, dep := range s.Records.Deprecations {
		for _, revision := range dep.Revisions {
			parts := strings.Split(revision.Target.Target, ":")
			if len(parts) != 5 {
				continue
			}
			kind, id := parts[3], parts[4]
			selector := strings.TrimPrefix(revision.Target.Revision, revision.Target.Target+":revision:")
			switch kind {
			case "component", "system", "data-entity", "erd", "erd-overlay":
				rows = append(rows, DirectoryDetailSelection{Kind: DirectoryTechnicalRecord, RecordKind: kind, ID: id, ContentDigest: selector, LogicalPath: technicalHref(kind, id, "")})
			case "whiteboard":
				place := deprecationPlaceLink(deprecationPlace{Target: revision.Target.Target, Revision: revision.Target.Revision, Element: revision.Target.Element}, nil, s.WhiteboardMetadata)
				if href, err := url.Parse(place.Href); err == nil {
					rows = append(rows, DirectoryDetailSelection{Kind: DirectoryWhiteboardDetail, ID: id, ContentDigest: href.Query().Get("content_digest"), Focus: href.Query().Get("focus"), LogicalPath: href.Path})
				}
			}
		}
	}
	seenBoards := map[string]bool{}
	for _, board := range s.Whiteboards {
		seenBoards[board.ID] = true
		path := strings.SplitN(whiteboardMetadataHref(s.WhiteboardMetadata, board.ID, ""), "?", 2)[0]
		rows = append(rows, DirectoryDetailSelection{Kind: DirectoryWhiteboardDetail, ID: board.ID, LogicalPath: path})
	}
	// Native authored-gap destinations are finite pages too, even before a
	// default technical board has content. The ERD alias is already a directory.
	for _, board := range technicalDesignBoards {
		if !seenBoards[board.ID] && board.ID != "data-model" {
			rows = append(rows, DirectoryDetailSelection{Kind: DirectoryWhiteboardDetail, ID: board.ID, LogicalPath: whiteboardHref(board.ID, "")})
		}
	}

	for _, part := range technicalEssayPages(s.Document) {
		id := strings.TrimPrefix(part.Href, "/technical/pages/")
		rows = append(rows, DirectoryDetailSelection{Kind: DirectoryTechnicalEssay, ID: id, LogicalPath: part.Href})
	}
	seen := map[DirectoryDetailSelection]bool{}
	unique := make([]DirectoryDetailSelection, 0, len(rows))
	for _, row := range rows {
		if !seen[row] {
			seen[row] = true
			unique = append(unique, row)
		}
	}
	return unique
}

// EnumerateDirectoryDetails never captures files, builds page projections or
// guesses future page-family requests. It includes archived/retired records.
func (d *DirectoryDataset) EnumerateDirectoryDetails(ctx context.Context, yield func(DirectoryDetailSelection) error) error {
	if d == nil || yield == nil {
		return fmt.Errorf("directory details require dataset and visitor")
	}
	for _, detail := range d.details {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := yield(detail); err != nil {
			return err
		}
	}
	return ctx.Err()
}
func (d *DirectoryDataset) EnumerateReadSurfaces(ctx context.Context, _ CapturedViewContext, yield func(CatalogSurface) error) error {
	if d == nil || yield == nil {
		return fmt.Errorf("directory catalog requires dataset and visitor")
	}
	for _, path := range directoryPaths {
		groups := []string{""}
		if path == "/features" || path == "/roadmap" {
			groups = []string{"all", "persona", "label", "milestone"}
			if d.themes {
				groups = append(groups, "theme")
			}
		}
		for _, group := range groups {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := yield(CatalogSurface{Request: DirectoryPageRequest(path, group), Use: ReadSurfaceUtility}); err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}

var _ ReadSurfaceCatalog = (*DirectoryDataset)(nil)

// PageProducer composes owned family inputs through the shared native
// PageShellProducer. The caller supplies its already captured native shell;
// no live app or header bag is retained, and no HTTP recording is performed.
func (d *DirectoryDataset) PageProducer(shell PageShellData) PageShellProducer {
	return d.PageProducerFor(func(context.Context, CapturedViewContext, DirectoryPageArgs) (PageShellData, error) {
		return shell, nil
	})
}

// PageProducerFor pairs every directory/group selection with its corresponding
// native captured shell. Use PageShellCatalog{Pages:d, Capability:...} to feed
// all representations through the same producer and normal SurfacePreparer.
func (d *DirectoryDataset) PageProducerFor(capture func(context.Context, CapturedViewContext, DirectoryPageArgs) (PageShellData, error)) PageShellProducer {
	return d.PageProducerWithInline(capture, nil)
}

// PageProducerWithInline composes peer-owned raw native inline content through
// the same PageShellContent/SurfaceSpec path as complete directory inputs.
func (d *DirectoryDataset) PageProducerWithInline(capture func(context.Context, CapturedViewContext, DirectoryPageArgs) (PageShellData, error), captureInline func(context.Context, CapturedViewContext, DirectoryPageArgs, DirectoryTechnicalInlineSelection) (PageShellContent, error)) PageShellProducer {
	return d.PageProducerWithReads(capture, captureInline, nil)
}

// PageProducerWithReads attaches existing typed peer requests through the
// settled PageShellCapture/SurfaceSpec dependency path. The coverage family
// supplies totals/coverage requests once available; nil leaves that wiring
// explicitly unresolved while preserving native lazy controls. This callback
// captures declarations only, never starts a comparison or renders a producer.
func (d *DirectoryDataset) PageProducerWithReads(capture func(context.Context, CapturedViewContext, DirectoryPageArgs) (PageShellData, error), captureInline func(context.Context, CapturedViewContext, DirectoryPageArgs, DirectoryTechnicalInlineSelection) (PageShellContent, error), captureReads func(context.Context, CapturedViewContext, DirectoryPageArgs) ([]SurfaceRequest, error)) PageShellProducer {
	return PageShellProducer{Capture: func(ctx context.Context, view CapturedViewContext, request SurfaceRequest, _ PageCapability) (PageShellCapture, error) {
		if err := ctx.Err(); err != nil {
			return PageShellCapture{}, err
		}
		content, err := d.Content(request)
		if err != nil {
			return PageShellCapture{}, err
		}
		var pageContent PageShellContent = content
		selection, err := content.TechnicalInlineSelection()
		if err != nil {
			return PageShellCapture{}, err
		}
		if selection.Required() {
			if captureInline == nil {
				return PageShellCapture{}, fmt.Errorf("native technical directory requires peer-owned inline capture")
			}
			inline, err := captureInline(ctx, view, content.args, selection)
			if err != nil {
				return PageShellCapture{}, err
			}
			pageContent, err = content.WithTechnicalInline(inline)
			if err != nil {
				return PageShellCapture{}, err
			}
		}
		if capture == nil {
			return PageShellCapture{}, fmt.Errorf("directory producer requires native shell capture")
		}
		shell, err := capture(ctx, view, content.args)
		if err != nil {
			return PageShellCapture{}, err
		}
		if shell.SagaID != d.sagaID {
			return PageShellCapture{}, fmt.Errorf("directory shell must share the captured Saga identity")
		}
		// CapturePageShell owns nested nav/theme data without template execution.
		owned, err := CapturePageShell(&pageData{Saga: &saga.Saga{Manifest: saga.Manifest{ID: shell.SagaID, Title: shell.SagaTitle}}, Opening: shell.Opening, Comparing: shell.Comparing, EmbeddedDecks: shell.EmbeddedDecks, ReviewDeck: shell.ReviewDeck, ReviewSide: shell.ReviewSide, PlanSide: shell.PlanSide, DeckLabel: shell.DeckLabel, ReviewCodeHref: shell.ReviewCodeHref, ReviewCoverageHref: shell.ReviewCoverageHref, ShellVersion: shell.ShellVersion, PageTitle: shell.PageTitle, Nav: shell.Nav}, shell.Theme)
		if err != nil {
			return PageShellCapture{}, err
		}
		owned.PageTitle = directoryPageTitle(content.args.Path)
		var selectGroup func([]*navNodeView)
		selectGroup = func(nodes []*navNodeView) {
			for _, node := range nodes {
				if node.FeatureGrouping != nil && node.FeatureGrouping.Action() == content.args.Path {
					node.FeatureGrouping.Mode = content.args.Group
				}
				selectGroup(node.Children)
			}
		}
		selectGroup(owned.Nav)
		var dependencies []SurfaceRequest
		if captureReads != nil {
			dependencies, err = captureReads(ctx, view, content.args)
			if err != nil {
				return PageShellCapture{}, err
			}
		}
		return PageShellCapture{Shell: owned, Content: pageContent, Dependencies: dependencies}, nil
	}}
}
func (c DirectoryPageContent) discoverPageReads(ctx context.Context, _ []byte) ([]SurfaceRequest, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Discovery consumes only captured dependency identities, on hits and misses.
	// It never reconstructs a graph, family projection, Markdown or templates.
	var raw struct{ LazyNarratives []string }
	if err := json.Unmarshal(c.raw, &raw); err != nil {
		return nil, err
	}
	deps := append([]SurfaceRequest{}, c.visualReads...)
	for _, target := range raw.LazyNarratives {
		deps = append(deps, NarrativeSurfaceRequest(target))
	}
	return deps, ctx.Err()
}

func directoryPageTitle(path string) string {
	switch path {
	case "/requirements":
		return "Requirements"
	case "/terms":
		return "Terms and vocabulary"
	case "/personas":
		return "Personas"
	case "/flags":
		return "Feature flags"
	case "/feature-themes":
		return "Product themes"
	case "/features":
		return "Features"
	case "/roadmap":
		return "Roadmap"
	case "/deprecations":
		return "Deprecations"
	case "/technical":
		return "Technical design"
	case "/technical/components":
		return "Components"
	case "/technical/systems":
		return "Systems"
	case "/technical/erd":
		return "Data model"
	}
	return ""
}
