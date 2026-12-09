package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

const SurfaceDirectoryPage SurfaceKind = "directory-page"

// DirectoryPageArgs selects only native indexes and finite feature groupings.
// Search/visibility are applied to the complete DOM by the directory controls,
// and never multiply immutable surfaces by arbitrary user strings.
type DirectoryPageArgs struct{ Path, Group string }

func (a DirectoryPageArgs) canonicalSurfaceArgs() ([]byte, error) {
	switch a.Path {
	case "/features", "/roadmap":
		if !validFeatureGrouping(a.Group) {
			return nil, fmt.Errorf("directory requires a finite feature grouping")
		}
	case "/", "/requirements", "/terms", "/personas", "/flags", "/feature-themes", "/deprecations", "/technical", "/technical/systems", "/technical/components", "/technical/erd":
		if a.Group != "" {
			return nil, fmt.Errorf("grouping applies only to features and roadmap")
		}
	default:
		return nil, fmt.Errorf("unsupported native directory %q", a.Path)
	}
	return json.Marshal(a)
}
func DirectoryPageRequest(path, group string) SurfaceRequest {
	return SurfaceRequest{Kind: SurfaceDirectoryPage, Representation: RepresentationCore, LogicalPath: path, CanonicalArgs: DirectoryPageArgs{Path: path, Group: group}}
}

// DirectoryPageSources are borrowed only during capture. These are native raw
// records, not pageData or rendered HTML. Callers supply projected requirements
// (including complete-slide links) from the same selected tree as Document.
// TermPlaces and technical item counts are metadata, resolved before lookup.
type DirectoryPageSources struct {
	Newness   *technicalNewness
	Document  *saga.Saga
	Records   requirements.Document
	Quality   quality.Document
	Inventory requirements.Inventory
	// InventoryVisuals must remain paired with Inventory from CaptureInventory;
	// they become exact native deferred-check dependencies, never pre-key renders.
	InventoryVisuals   []requirements.InventoryVisualInputs
	WhiteboardMetadata requirements.WhiteboardMetadata
	Whiteboards        []DirectoryWhiteboard
	TermPlaces         map[string][]termPlace
}

// DirectoryWhiteboard is identity/label metadata, including archived boards.
// It contains no rendered diagram, filesystem path, or resolver handle.
type DirectoryWhiteboard struct{ ID, Name, Note string }
type directoryCapturedLink struct {
	Target string
	Link   traceLink
}
type directoryTermPlaces struct {
	ID     string
	Places []termPlace
}
type directoryGateLabel struct{ Target, Title string }
type directoryPinnedName struct {
	Pin  saga.DocumentationLink
	Name string
}
type directoryItemCount struct {
	Target         string
	Total, Current int
}
type directoryFragmentMetadata struct {
	Target  string
	HasCode bool
	Slide   *saga.SlideManifest
	Items   []directoryItemMetadata
}
type directoryItemMetadata struct {
	Target  string
	HasCode bool
	Item    *saga.ItemManifest
}
type directorySectionMetadata struct {
	Target  string
	HasCode bool
}
type directoryRaw struct {
	TechnicalInline DirectoryTechnicalInlineSelection
	Newness         *directoryNewnessInputs
	LazyNarratives  []string
	PinnedNames     []directoryPinnedName
	States          directoryNativeStates
	Links           []directoryCapturedLink
	Document        *saga.Saga
	Records         requirements.Document
	Quality         quality.Document
	Inventory       requirements.Inventory
	Metadata        requirements.WhiteboardMetadata
	MetadataStored  bool
	Whiteboards     []DirectoryWhiteboard
	Places          []directoryTermPlaces
	Counts          []directoryItemCount
	GateLabels      []directoryGateLabel
	Fragments       []directoryFragmentMetadata
	Sections        []directorySectionMetadata
	// Summary owns the eager technical landing/data-model prose. Home's prose
	// stays in its native lazy descriptors and is declared as a dependency.
	Summary *directorySummaryInputs
}

// DirectoryDataset contains owned serialized native inputs, never roots to
// reopen. Per-page inputs are captured before any page/Markdown projection.
type DirectoryDataset struct {
	pages       map[string][]byte
	details     []DirectoryDetailSelection
	themes      bool
	sagaID      string
	visualReads []SurfaceRequest
}
type DirectoryPageContent struct {
	args        DirectoryPageArgs
	raw         []byte
	visualReads []SurfaceRequest
}

var _ PageShellContent = DirectoryPageContent{}

func CaptureDirectoryDataset(ctx context.Context, sources DirectoryPageSources) (*DirectoryDataset, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if sources.Document == nil || sources.Document.Section == nil || sources.Document.Manifest.ID == "" {
		return nil, fmt.Errorf("directories require a validated native document")
	}
	if sources.Records.SagaID != sources.Document.Manifest.ID || sources.Inventory.SagaID != sources.Document.Manifest.ID {
		return nil, fmt.Errorf("directory sources must share Saga identity")
	}
	// Capture technical counts while native inventoryview still has its selected
	// read root. It reads authored pins, not source comparison or rendered visuals.
	counts := []directoryItemCount{}
	if len(sources.Inventory.Records) > 0 {
		usages := indexTechnicalUsages(sources.Document, sources.Inventory)
		for _, record := range sources.Inventory.Records {
			total, current := usages.itemCount(record.Target)
			counts = append(counts, directoryItemCount{Target: record.Target, Total: total, Current: current})
		}
	}
	doc := *sources.Document
	doc.Root = ""
	doc.Manifest = saga.Manifest{ID: doc.Manifest.ID, Title: doc.Manifest.Title}
	// Review/Plan page content belongs to separate producers. Technical counts
	// above already account for exact saved review Item pins.
	doc.Reviews, doc.Plans = nil, nil
	records, tests := sources.Records, sources.Quality
	records.Root, tests.Root = "", ""
	tests.Source = quality.SourceIdentity{}
	records.Features = append([]applayout.Feature{}, records.Features...)
	for i := range records.Features {
		records.Features[i].Dir = ""
	}
	tests.Features = append([]applayout.Feature{}, tests.Features...)
	for i := range tests.Features {
		tests.Features[i].Dir = ""
	}
	raw := directoryRaw{TechnicalInline: captureDirectoryTechnicalInline(sources), Newness: captureDirectoryNewness(sources.Newness), States: captureDirectoryStates(sources.Records, sources.Inventory), Document: &doc, Records: records, Quality: tests, Inventory: sources.Inventory, Metadata: sources.WhiteboardMetadata, MetadataStored: sources.WhiteboardMetadata.Stored, Whiteboards: sources.Whiteboards, Counts: counts}
	graph := newAppGraph(sources.Document, sources.Records, sources.Quality)
	report, _ := splitReportAndDeckSections(sources.Document.Section)
	for _, f := range report.Fragments {
		if _, ok := graph.targetFeature[f.Target]; ok {
			continue
		}
		if saga.IsDesignSystemPath(f.Path) || f.Path == applayout.OverviewDir+"/"+applayout.OverviewDataModel || applayout.IsTechnicalDesignPart(strings.TrimPrefix(f.Path, applayout.OverviewDir+"/")) {
			continue
		}
		if saga.IsOrdinaryNarrativeFragment(f) {
			raw.LazyNarratives = append(raw.LazyNarratives, f.Target)
		}
	}

	targets := map[string]bool{}
	for _, relation := range sources.Records.Relations {
		targets[relation.From] = true
		targets[relation.To] = true
	}
	for target := range targets {
		raw.Links = append(raw.Links, directoryCapturedLink{Target: target, Link: graph.link(target)})
	}
	sort.Slice(raw.Links, func(i, j int) bool { return raw.Links[i].Target < raw.Links[j].Target })
	for _, flag := range sources.Records.Flags {
		if flag.CurrentRevision != nil {
			for _, target := range flag.CurrentRevision.Targets {
				raw.GateLabels = append(raw.GateLabels, directoryGateLabel{Target: target, Title: graph.link(target).Title})
			}
		}
	}
	for _, r := range sources.Inventory.Records {
		if r.Kind == requirements.KindDataEntity && r.CurrentRevision != nil {
			for _, h := range r.CurrentRevision.Holders {
				raw.PinnedNames = append(raw.PinnedNames, directoryPinnedName{Pin: h.Component, Name: entityName(sources.Inventory, h.Component)})
			}
		}
	}
	for id, places := range sources.TermPlaces {
		raw.Places = append(raw.Places, directoryTermPlaces{ID: id, Places: places})
	}
	sort.Slice(raw.Places, func(i, j int) bool { return raw.Places[i].ID < raw.Places[j].ID })
	var walk func(*saga.Section)
	walk = func(s *saga.Section) {
		if s == nil {
			return
		}
		raw.Sections = append(raw.Sections, directorySectionMetadata{Target: s.Target, HasCode: s.HasCode})
		for _, f := range s.Fragments {
			meta := directoryFragmentMetadata{Target: f.Target, HasCode: f.HasCode, Slide: f.SlideMeta}
			for _, item := range f.Landmarks {
				meta.Items = append(meta.Items, directoryItemMetadata{Target: item.Target, HasCode: item.HasCode, Item: item.ItemMeta})
			}
			raw.Fragments = append(raw.Fragments, meta)
		}
		for _, c := range s.Children {
			walk(c)
		}
	}
	walk(doc.Section)
	// A JSON round-trip owns slices/pointers and discards every native private
	// filesystem locator. Special template metadata is explicitly owned above.
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var owned directoryRaw
	if err = json.Unmarshal(encoded, &owned); err != nil {
		return nil, err
	}
	stripDirectoryEvidence(&owned)
	dataset := &DirectoryDataset{pages: map[string][]byte{}, themes: len(doc.FeatureThemes) > 0, sagaID: doc.Manifest.ID}
	for _, visual := range sources.InventoryVisuals {
		request := InventoryVisualRequest(visual)
		if _, err := request.canonical(); err != nil {
			return nil, err
		}
		dataset.visualReads = append(dataset.visualReads, request)
	}
	dataset.details = directoryDetailSelections(sources)
	for _, path := range directoryPaths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		selected := owned
		if path != "/technical/erd" {
			selected.TechnicalInline = DirectoryTechnicalInlineSelection{}
		}
		if path != "/technical/systems" && path != "/technical/components" && path != "/technical/erd" {
			selected.Newness = nil
		}
		if path != "/" {
			selected.LazyNarratives = nil
		}
		// Narrow the schema by the actual native family. Never add snapshot/head
		// commits or source freshness to a table that does not consume them.
		switch path {
		case "/terms":
			selected.Document = directoryIdentityDocument(&doc)
			selected.Records = requirements.Document{SagaID: records.SagaID, Terms: owned.Records.Terms}
			selected.Quality, selected.Inventory = quality.Document{}, requirements.Inventory{}
			selected.Metadata, selected.Whiteboards, selected.Counts = requirements.WhiteboardMetadata{}, nil, nil
			selected.Sections, selected.Fragments = nil, nil
			selected.States = directoryNativeStates{Terms: owned.States.Terms}
			selected.GateLabels, selected.Links, selected.PinnedNames, selected.MetadataStored = nil, nil, nil, false
		case "/personas":
			selected.Document = directoryIdentityDocument(&doc)
			selected.Records = requirements.Document{SagaID: records.SagaID, Personas: owned.Records.Personas, Stories: owned.Records.Stories}
			selected.Quality, selected.Inventory = quality.Document{}, requirements.Inventory{}
			selected.Metadata, selected.Whiteboards, selected.Counts, selected.Places = requirements.WhiteboardMetadata{}, nil, nil, nil
			selected.Sections, selected.Fragments = nil, nil
			selected.States = directoryNativeStates{Stories: owned.States.Stories}
			selected.GateLabels, selected.Links, selected.PinnedNames, selected.MetadataStored = nil, nil, nil, false
		default:
			if path != "/terms" {
				selected.Places = nil
			}
			if !strings.HasPrefix(path, "/technical") {
				selected.Inventory, selected.Counts = requirements.Inventory{}, nil
			}
		}
		if path == "/technical" || path == "/technical/erd" {
			part := applayout.OverviewTechnicalDesign
			if path == "/technical/erd" {
				part = applayout.OverviewDataModel
			}
			if f := sources.Document.OverviewPart(part); f != nil {
				body, e := captureDirectorySummary(sources.Document.Root, doc.Manifest.ID, f)
				if e != nil {
					return nil, fmt.Errorf("capture directory summary %s: %w", path, e)
				}
				selected.Summary = body
			}
		}
		dataset.pages[path], err = json.Marshal(selected)
		if err != nil {
			return nil, err
		}
	}
	return dataset, ctx.Err()
}
func directoryIdentityDocument(doc *saga.Saga) *saga.Saga {
	return &saga.Saga{Manifest: doc.Manifest, Section: &saga.Section{Target: doc.Section.Target, Title: doc.Section.Title}}
}

var directoryPaths = []string{"/", "/requirements", "/terms", "/personas", "/flags", "/features", "/roadmap", "/feature-themes", "/deprecations", "/technical", "/technical/systems", "/technical/components", "/technical/erd"}

func (d *DirectoryDataset) Content(request SurfaceRequest) (DirectoryPageContent, error) {
	args, ok := request.CanonicalArgs.(DirectoryPageArgs)
	if !ok || request.Kind != SurfaceDirectoryPage || request.Representation != RepresentationCore || args.Path != request.LogicalPath {
		return DirectoryPageContent{}, fmt.Errorf("unsupported directory selection")
	}
	if _, err := request.canonical(); err != nil {
		return DirectoryPageContent{}, err
	}
	if d == nil || d.pages[args.Path] == nil {
		return DirectoryPageContent{}, fmt.Errorf("directory dataset is unavailable")
	}
	if args.Group == "theme" && !d.themes {
		return DirectoryPageContent{}, fmt.Errorf("theme grouping is unavailable")
	}
	return DirectoryPageContent{args: args, raw: append([]byte{}, d.pages[args.Path]...), visualReads: append([]SurfaceRequest{}, d.visualReads...)}, nil
}
func (c DirectoryPageContent) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	return []fragmentcache.InputValue{{Name: "native-directory-v1", Value: append([]byte{}, c.raw...)}}, nil
}
func (c DirectoryPageContent) decode() (directoryRaw, error) {
	var raw directoryRaw
	if err := json.Unmarshal(c.raw, &raw); err != nil {
		return raw, err
	}
	raw.Metadata.Stored = raw.MetadataStored
	raw.States.restore(&raw.Records, &raw.Inventory)
	byFragment := map[string]directoryFragmentMetadata{}
	for _, f := range raw.Fragments {
		byFragment[f.Target] = f
	}
	bySection := map[string]bool{}
	for _, s := range raw.Sections {
		bySection[s.Target] = s.HasCode
	}
	var restore func(*saga.Section)
	restore = func(s *saga.Section) {
		if s == nil {
			return
		}
		s.HasCode = bySection[s.Target]
		for _, f := range s.Fragments {
			meta := byFragment[f.Target]
			f.HasCode, f.SlideMeta = meta.HasCode, meta.Slide
			for i := range f.Landmarks {
				for _, item := range meta.Items {
					if item.Target == f.Landmarks[i].Target {
						f.Landmarks[i].HasCode, f.Landmarks[i].ItemMeta = item.HasCode, item.Item
					}
				}
			}
		}
		for _, child := range s.Children {
			restore(child)
		}
	}
	restore(raw.Document.Section)
	restore(raw.Document.Overview)
	restore(raw.Document.DesignSystem)
	for _, feature := range raw.Document.Features {
		restore(feature.Report)
		restore(feature.Design)
	}
	return raw, nil
}

// appGraph applies only the captured native trace metadata; live graphs still
// use the unchanged nil-map fallback in appGraph.link.
func (raw directoryRaw) appGraph() *appGraph {
	graph := newAppGraph(raw.Document, raw.Records, raw.Quality)
	graph.capturedLinks = map[string]traceLink{}
	for _, link := range raw.Links {
		graph.capturedLinks[link.Target] = link.Link
	}
	return graph
}

func (c DirectoryPageContent) directoryContent(ctx context.Context, capability PageCapability) (*pageData, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if capability != PageStaticReadOnly && capability != PageLiveReadOnly {
		return nil, fmt.Errorf("directory requires read-only capability")
	}
	raw, err := c.decode()
	if err != nil {
		return nil, err
	}
	graph := raw.appGraph()
	// No graph.whiteboard call can occur here: flag gate labels were captured
	// while the native graph still owned its selected read root.
	data := &pageData{Saga: raw.Document}
	switch c.args.Path {
	case "/terms":
		places := map[string][]termPlace{}
		for _, p := range raw.Places {
			places[p.ID] = p.Places
		}
		data.TermsMode = true
		data.Terms = &termsPageView{Active: true, Index: true, Directory: termsDirectory(raw.Records, places, "")}
	case "/personas":
		data.Personas = personasDirectory(raw.Records, "")
	case "/flags":
		data.Flags = flagsDirectoryWithLinks(raw.Records, func(target string) traceLink {
			for _, label := range raw.GateLabels {
				if label.Target == target {
					return traceLink{Title: label.Title}
				}
			}
			return traceLink{Title: target}
		}, "")
	case "/features", "/roadmap":
		data.FeatureGrouping = c.args.Group
		data.Features = completeFeatureDirectory(raw.Document, graph, c.args.Group, c.args.Path == "/roadmap")
	case "/feature-themes":
		data.FeatureThemes = featureThemesDirectory(raw.Document, "")
	case "/deprecations":
		data.Deprecations = makeDeprecationDirectoryPage(raw.Records, graph, raw.Metadata, url.Values{}, false)
	case "/requirements":
		data.Requirements, _, err = makeRequirementsSurface(raw.Records, requirementRoute{active: true})
		if err != nil {
			return nil, err
		}
		data.RequirementsMode = true
		graph.decorateRequirements(data.Requirements)
	case "/":
		report, _ := splitReportAndDeckSections(raw.Document.Section)
		appReport := *report
		appReport.Children, appReport.Fragments = nil, nil
		for _, f := range report.Fragments {
			if _, ok := graph.targetFeature[f.Target]; ok {
				continue
			}
			if saga.IsDesignSystemPath(f.Path) || f.Path == applayout.OverviewDir+"/"+applayout.OverviewDataModel || applayout.IsTechnicalDesignPart(strings.TrimPrefix(f.Path, applayout.OverviewDir+"/")) || f.Path == applayout.OverviewDir+"/"+applayout.OverviewPitch || f.Path == applayout.OverviewDir+"/"+applayout.OverviewDescription {
				continue
			}
			appReport.Fragments = append(appReport.Fragments, f)
		}
		for _, child := range report.Children {
			if _, ok := graph.featureChapter(child); !ok && !saga.IsDesignSystemPath(child.Path) {
				appReport.Children = append(appReport.Children, child)
			}
		}
		data.Root = makeSectionView(&appReport, viewScope{}.shell())
		if f := raw.Document.OverviewPart(applayout.OverviewPitch); f != nil {
			data.ProjectPitch = makeFragmentViewBase(f, viewScope{}.shell())
		}
		if f := raw.Document.OverviewPart(applayout.OverviewDescription); f != nil {
			data.ProjectAbstract = makeFragmentViewBase(f, viewScope{}.shell())
		}
		data.OverviewParts = append(overviewDirectory(raw.Document, raw.Records, onboardingHref(raw.Document)), technicalOverviewPart(raw.Inventory))
	case "/technical", "/technical/systems", "/technical/components", "/technical/erd":
		count := func(target string) (int, int) {
			for _, v := range raw.Counts {
				if v.Target == target {
					return v.Total, v.Current
				}
			}
			return 0, 0
		}
		segment := strings.TrimPrefix(c.args.Path, "/technical")
		segment = strings.TrimPrefix(segment, "/")
		newness := raw.Newness.native()
		data.Technical = technicalDirectoryPage(raw.Inventory, newness, segment, "", count)
		if segment == "erd" {
			data.Technical.DataModel = technicalDataModelDirectoryWithNames(raw.Inventory, newness, "", count, func(pin saga.DocumentationLink) string {
				for _, n := range raw.PinnedNames {
					if n.Pin == pin {
						return n.Name
					}
				}
				return pin.Target
			})
		}
		if segment == "" {
			data.Technical.Pages = technicalEssayPages(raw.Document)
		}
		if raw.Summary != nil {
			var f *saga.Fragment
			part := applayout.OverviewTechnicalDesign
			if segment == "erd" {
				part = applayout.OverviewDataModel
			}
			f = raw.Document.OverviewPart(part)
			if f == nil {
				return nil, fmt.Errorf("missing captured directory summary metadata")
			}
			view := raw.Summary.view(f)
			if segment == "erd" {
				data.Technical.DataModel.Overview = view
			} else {
				data.Technical.Overview = view
			}
		}
		if segment == "" {
			applyWhiteboardRoles(data.Technical, technicalNav(raw.Inventory, false, nil), directoryWhiteboardDocuments(raw), raw.Metadata)
		}
	default:
		return nil, fmt.Errorf("unsupported directory projection")
	}
	if c.args.Path != "/deprecations" && len(raw.Records.Deprecations) > 0 {
		query := url.Values{"page": {c.args.Path}}
		data.PageDeprecations = makeDeprecationDirectoryPage(raw.Records, graph, raw.Metadata, query, false).Total
		data.PageDeprecationsHref = "/deprecations?" + query.Encode()
	}
	data.PageTitle = pageTitle(data)
	return data, ctx.Err()
}

// Complete feature projections retain the native grouping, priorities, labels
// and counts, adding archived members to their owning collection. Live
// featureCollection continues to omit them. Archive state survives grouping.
func completeFeatureDirectory(document *saga.Saga, graph *appGraph, mode string, planned bool) *directoryView {
	collection := *document
	collection.Features = nil
	archived := map[string]bool{}
	for _, feature := range document.Features {
		if feature.Plan.Planned() == planned {
			collection.Features = append(collection.Features, feature)
			archived[feature.ID] = feature.Plan.Archived
		}
	}
	if planned {
		sort.SliceStable(collection.Features, func(i, j int) bool {
			return applayout.PriorityBefore(collection.Features[i].Plan.Priority, collection.Features[j].Plan.Priority)
		})
	}
	view := groupedFeaturesDirectory(&collection, graph, "", "", mode, planned)
	view.ArchivedNoun = "archived"
	view.ShowArchived = true
	for i := range view.Rows {
		row := &view.Rows[i]
		// The native feature link supplies identity even when grouping prefixes Key.
		matched := false
		for _, cell := range row.Cells {
			for id, old := range archived {
				if cell.Href == featureHref(id) {
					row.Archived = old
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
	}
	view.apply("")
	return view
}
func directoryWhiteboardDocuments(raw directoryRaw) []whiteboardDocumentView {
	var docs []whiteboardDocumentView
	for _, b := range raw.Whiteboards {
		name := b.Name
		if name == "" {
			name = b.ID
		}
		if v := raw.Metadata.Boards[b.ID].Name; v != "" {
			name = v
		}
		docs = append(docs, whiteboardDocumentView{ID: b.ID, Name: name, Note: b.Note, Role: raw.Metadata.Role(b.ID), Archived: raw.Metadata.Boards[b.ID].Archived, Href: whiteboardMetadataHref(raw.Metadata, b.ID, "")})
	}
	return docs
}
