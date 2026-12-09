package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/inventoryview"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Technical design starts with an approach essay and four whiteboards.
// Existing inventory definition URLs remain readable for saved evidence pins.
const technicalPath = "/technical"

// technicalArea describes legacy inventory directories retained for saved links.
type technicalArea struct {
	Segment, Title, Lede string
	Kinds                []string
}

var technicalAreas = []technicalArea{
	{Segment: "erd", Title: "Data model", Lede: "The shared overview, ERD documents, and data entities with their fields, holders and relationships.",
		Kinds: []string{requirements.KindERD, requirements.KindERDOverlay, requirements.KindDataEntity}},
	{Segment: "systems", Title: "Systems", Lede: "How Components interact and how data flows through them.", Kinds: []string{"system"}},
	{Segment: "components", Title: "Components", Lede: "Identifiable units of logic or transformation, reused by identity across decks.", Kinds: []string{"component"}},
}

// technicalAreaOf finds an area by its path segment, or by a definition kind
// beneath it.
func technicalAreaOf(segment, kind string) (technicalArea, bool) {
	for _, area := range technicalAreas {
		if area.Segment == segment && segment != "" {
			return area, true
		}
		for _, candidate := range area.Kinds {
			if candidate == kind && kind != "" {
				return area, true
			}
		}
	}
	return technicalArea{}, false
}

func (area technicalArea) Href() string { return technicalPath + "/" + area.Segment }

var errTechnicalNotFound = errors.New("technical definition not found")

// technicalHref is a definition's canonical page. An empty revision opens the
// current definition.
func technicalHref(kind, id, revision string) string {
	href := technicalPath + "/" + url.PathEscape(kind) + "/" + url.PathEscape(id)
	if revision != "" {
		href += "?" + url.Values{"content_digest": {revision}}.Encode()
	}
	return href
}

// technicalPinHref opens the page of an exact pin.
func technicalPinHref(pin saga.DocumentationLink, inventories ...requirements.Inventory) string {
	if len(inventories) > 0 {
		canonical, err := inventories[0].CanonicalPin(pin)
		if err != nil {
			return ""
		}
		pin = canonical
	}
	kind, id, ok := technicalTargetParts(pin.Target)
	if !ok {
		return ""
	}
	revision := strings.TrimPrefix(pin.Revision, pin.Target+":revision:")
	return technicalHref(kind, id, revision)
}

func technicalTargetParts(target string) (string, string, bool) {
	parts := strings.Split(target, ":")
	if len(parts) != 5 || parts[0] != "urn" || parts[1] != "change-saga" {
		return "", "", false
	}
	return parts[3], parts[4], true
}

// technicalIntent is a revision's explicit proposal intent. Revisions that
// predate intent report unspecified; the page never infers it.
func technicalIntent(revision *requirements.TechnicalRevision) string {
	return revision.EffectiveIntent()
}

// technicalLifecycle is the record's lifecycle, or conflicted when its heads
// compete.
func technicalLifecycle(record *requirements.TechnicalRecord) string {
	if record.CurrentLifecycle == nil {
		return "conflicted"
	}
	return record.CurrentLifecycle.State
}

// ----- Reverse usages -----

// Usages come from the shared reverse index of declared links, the same
// projection the CLI's queries read. An Item that pins a definition uses it
// directly; a System, holder, relationship or ERD that pins it is an owner;
// an Item that pins such an owner uses the definition through it, and says
// so. Counts are exact unless the index stopped early, which is stated.

// maxTechnicalUsages bounds the usages listed for one definition. The count is
// always exact when the walk completed; only the listing is cut.
const maxTechnicalUsages = 200

// technicalUsage is one declared use: where it is, the exact revision it
// pinned, and whether that pin is still current.
type technicalUsage struct {
	Target  string
	Role    string
	Pin     saga.DocumentationLink
	PinHref string
	Status  string
	// Context is "Implementation" or "Review" for an Item; Feature and Review
	// name the place that holds the deck.
	Context     string
	Feature     string
	FeatureHref string
	Review      string
	ReviewHref  string
	Deck        string
	Slide       string
	Item        string
	Description string
	// Href opens the slide at the Item.
	Href string
	// Owner is the definition whose revision declares the link, for owner
	// uses; Edge is its holder role or relationship.
	Owner, OwnerHref, Edge string
	OwnerCurrent           bool
	// Via names the owners an Item reaches this definition through.
	Via []traceLink
}

// technicalUsageIndex adapts the shared reverse index to the reviewer's
// pages: titles and hrefs come from the loaded document.
type technicalUsageIndex struct {
	index     *inventoryview.Index
	inventory requirements.Inventory
	document  *saga.Saga
	locations map[string]manifestTargetLocation
	items     map[string]*saga.Item
	// titles names every deck and slide by URN.
	titles map[string]string
}

func indexTechnicalUsages(document *saga.Saga, inventory requirements.Inventory) technicalUsageIndex {
	usages := technicalUsageIndex{index: inventoryview.Build(document, &inventory), inventory: inventory, document: document, locations: indexManifestTargets(document), items: map[string]*saga.Item{}, titles: map[string]string{}}
	var decks []*saga.Deck
	decks = append(decks, document.Decks...)
	for _, review := range document.Reviews {
		if review.Deck != nil {
			decks = append(decks, review.Deck)
		}
	}
	for _, deck := range decks {
		usages.titles[deck.Target] = deck.Title
		for _, slide := range deck.Slides {
			usages.titles[slide.Target] = slide.Title
			for _, item := range slide.Items {
				usages.items[item.Target] = item
			}
		}
	}
	return usages
}

// technicalUsagesView is one definition's usages, bounded for display.
type technicalUsagesView struct {
	Target string
	// Total counts every declared use found; Items those that are slide
	// Items, and Current the Items whose pin is current.
	Total, Items, Current int
	Usages                []technicalUsage
	Truncated             int
	// Incomplete says the walk stopped early, so the counts are lower bounds.
	Incomplete bool
	// DepthCut says owners exist beyond the one hop listed here.
	DepthCut bool
}

func (usages technicalUsageIndex) view(target string) technicalUsagesView {
	page := usages.index.Uses(target, inventoryview.UseOptions{Depth: 1, Limit: inventoryview.MaxLimit})
	var labels []technicalUsageLabels
	for _, use := range page.Uses {
		labels = append(labels, usages.usageLabels(use))
	}
	return makeTechnicalUsagesView(target, usages.inventory, page, labels)
}

func makeTechnicalUsagesView(target string, inventory requirements.Inventory, page inventoryview.UsePage, labels []technicalUsageLabels) technicalUsagesView {
	view := technicalUsagesView{Target: target, Total: page.Total, Incomplete: page.Truncated || page.CycleCut, DepthCut: page.DepthCut}
	for i, use := range page.Uses {
		var label technicalUsageLabels
		if i < len(labels) {
			label = labels[i]
		}
		usage := makeTechnicalUsage(inventory, use, label)
		if usage.Context != "" {
			view.Items++
			if use.Direct() && use.Status == "current" {
				view.Current++
			}
		}
		if len(view.Usages) < maxTechnicalUsages {
			view.Usages = append(view.Usages, usage)
		}
	}
	view.Truncated = page.Total - len(view.Usages)
	return view
}

// itemCount is the directory's "used by Items" count: direct Item pins.
func (usages technicalUsageIndex) itemCount(target string) (int, int) {
	page := usages.index.Uses(target, inventoryview.UseOptions{Limit: inventoryview.MaxLimit, Roles: []string{inventoryview.RoleImplementationItem, inventoryview.RoleReviewItem, inventoryview.RoleWhiteboardElement}})
	current := 0
	for _, use := range page.Uses {
		if use.Status == "current" {
			current++
		}
	}
	return page.Total, current
}

type technicalUsageLabels struct {
	Deck, Slide, ItemDescription, ItemHref, Feature, Review, WhiteboardHref string
}

func (usages technicalUsageIndex) usageLabels(use inventoryview.Use) technicalUsageLabels {
	labels := technicalUsageLabels{Deck: usages.titles[use.Deck], Slide: usages.titles[use.Slide]}
	if item := usages.items[use.Item]; item != nil {
		labels.ItemDescription = item.Description
	}
	if location, ok := usages.locations[use.Item]; ok {
		labels.ItemHref = "/?view=slides" + location.Href
	}
	for _, feature := range usages.document.Features {
		if feature.ID == lastSegment(use.Feature) {
			labels.Feature = featureTitle(feature)
		}
	}
	for _, review := range usages.document.Reviews {
		if review.ID == lastSegment(use.Review) {
			labels.Review = reviewNavTitle(review)
		}
	}
	if use.Role == inventoryview.RoleWhiteboardElement {
		parts := strings.Split(use.Item, ":")
		if len(parts) == 7 {
			labels.WhiteboardHref = whiteboardHref(parts[4], "")
			if revision, err := requirements.LoadWhiteboard(usages.document.Root, parts[2], parts[4], ""); err == nil && revision != nil {
				labels.WhiteboardHref = whiteboardFocusHref(labels.WhiteboardHref, boardElementPath(revision.Document, parts[6]))
			}
		}
	}
	return labels
}
func (usages technicalUsageIndex) usage(use inventoryview.Use) technicalUsage {
	return makeTechnicalUsage(usages.inventory, use, usages.usageLabels(use))
}
func makeTechnicalUsage(inventory requirements.Inventory, use inventoryview.Use, labels technicalUsageLabels) technicalUsage {
	usage := technicalUsage{Target: use.Item, Role: use.Role, Pin: use.Pin, PinHref: technicalPinHref(use.Pin, inventory), Status: use.Status, Edge: use.Edge}
	for _, hop := range use.Path[1:] {
		usage.Via = append(usage.Via, traceLink{Title: entityName(inventory, hop), Href: technicalPinHref(hop, inventory), Target: hop.Target})
	}
	switch use.Role {
	case inventoryview.RoleWhiteboardElement:
		usage.Context, usage.Item, usage.Href = "Whiteboard", use.Label, labels.WhiteboardHref
	case inventoryview.RoleImplementationItem, inventoryview.RoleReviewItem:
		usage.Item = firstNonEmptyString(use.Label, use.ItemID)
		usage.Description, usage.Deck, usage.Slide = labels.ItemDescription, labels.Deck, labels.Slide
		if use.Role == inventoryview.RoleImplementationItem {
			usage.Context, usage.Href = "Implementation", labels.ItemHref
			if id := lastSegment(use.Feature); id != "" {
				usage.Feature, usage.FeatureHref = firstNonEmptyString(labels.Feature, id), featureHref(id)
			}
		} else {
			id := lastSegment(use.Review)
			usage.Context, usage.Review, usage.ReviewHref, usage.Href = "Review", firstNonEmptyString(labels.Review, id), reviewHref(id), reviewHref(id)+"#"+domID(use.Item)
		}
	default:
		owner := saga.DocumentationLink{Target: use.Owner, Revision: use.OwnerRevision}
		usage.Owner, usage.OwnerHref, usage.OwnerCurrent = entityName(inventory, owner), technicalPinHref(owner, inventory), use.OwnerCurrent
	}
	return usage
}

// lastSegment is the identity at the end of a URN.
func lastSegment(urn string) string {
	if urn == "" {
		return ""
	}
	return urn[strings.LastIndex(urn, ":")+1:]
}

// technicalRoleTitle says what kind of owner declares a link.
func technicalRoleTitle(role string) string {
	switch role {
	case inventoryview.RoleSystemMember:
		return "member of"
	case inventoryview.RoleDataHolder:
		return "holds data for"
	case inventoryview.RoleRelationship:
		return "related from"
	case inventoryview.RoleERDDirectory:
		return "listed in ERD"
	case inventoryview.RoleERDOverlay:
		return "pinned by ERD overlay"
	}
	return role
}

// ----- The Technical design pages -----

// technicalPageView is the landing page when Area is empty, and otherwise one
// area's page. Only the area being read is built.
type technicalPageView struct {
	EssayTitle     string
	Pages          []traceLink
	Whiteboard     *whiteboardView
	Whiteboards    []whiteboardDocumentView
	WhiteboardNote string
	Overview       *fragmentView
	Area           technicalArea
	// Areas are the landing page's three areas, each with what it holds.
	Areas      []technicalAreaView
	Systems    *directoryView
	Components *directoryView
	// DataModel is the shared overview, independent ERDs, and every data
	// entity.
	DataModel *technicalDataModelView
	Query     string
	// Newness is set only when comparing: what is new relative to the base.
	Newness *technicalNewness
}

// technicalAreaView is one area on the landing page. Anchor keeps the
// fragment the area had when the whole of Technical design was one page, so
// an old link to it still lands on the area.
type technicalAreaView struct {
	overviewPartView
	Segment, Anchor string
}

func technicalDirectory(id, title, lede, noun, nouns, command, action string) *directoryView {
	return &directoryView{
		ID: id, Title: title, Action: action, Lede: lede,
		Label: "Filter " + nouns, Noun: noun, Nouns: nouns,
		Columns: []directoryColumn{
			{Title: title[:len(title)-1]}, {Title: "Explanation", Wide: true},
			{Title: "Intent"}, {Title: "Lifecycle"}, {Title: "Content digest"},
			{Title: "Code references", Numeric: true}, {Title: "Used by Items", Numeric: true},
		},
		Empty:   "No " + nouns + " yet.",
		Command: command,
	}
}

// technicalLanding presents the four whiteboards and their authoring gaps.
func technicalLanding(_ requirements.Inventory) []technicalAreaView {
	var areas []technicalAreaView
	for _, board := range technicalDesignBoards {
		areas = append(areas, technicalAreaView{overviewPartView: overviewPartView{Title: board.Title, Href: whiteboardHref(board.ID, ""), Count: "Not authored yet", Note: board.Note, Gap: true}, Segment: board.ID, Anchor: "technical-" + board.ID})
	}
	return areas
}

func (a *app) technicalPage(inventory requirements.Inventory, usages technicalUsageIndex, newness *technicalNewness, segment, query string) *technicalPageView {
	if segment == "erd" {
		area, _ := technicalAreaOf(segment, "")
		return &technicalPageView{Query: query, Newness: newness, Area: area, DataModel: a.technicalDataModel(inventory, usages, newness, query)}
	}
	return technicalDirectoryPage(inventory, newness, segment, query, usages.itemCount)
}

// technicalDirectoryPage projects tables from captured records and counts only.
// Visual composition belongs to the native live wrapper or its prepared peer.
func technicalDirectoryPage(inventory requirements.Inventory, newness *technicalNewness, segment, query string, itemCount func(string) (int, int)) *technicalPageView {
	view := &technicalPageView{Query: query, Newness: newness}
	if segment == "" {
		view.Areas = technicalLanding(inventory)
		return view
	}
	view.Area, _ = technicalAreaOf(segment, "")
	var directory *directoryView
	switch segment {
	case "erd":
		view.DataModel = technicalDataModelDirectory(inventory, newness, query, itemCount)
		return view
	case "systems":
		view.Systems = technicalDirectory("technical-systems", "Systems", view.Area.Lede, "System", "Systems", "change-saga system add", view.Area.Href())
		directory = view.Systems
	case "components":
		view.Components = technicalDirectory("technical-components", "Components", view.Area.Lede, "Component", "Components", "change-saga component add", view.Area.Href())
		directory = view.Components
	}
	if newness != nil {
		directory.Columns = append(directory.Columns, directoryColumn{Title: "Since " + newness.Against})
	}
	for index := range inventory.Records {
		record := &inventory.Records[index]
		if area, _ := technicalAreaOf("", record.Kind); area.Segment != segment || record.Kind == requirements.KindDataEntity {
			continue
		}
		name, explanation, codeCount := record.Identity.ID, "", 0
		intent := gapCell("unknown — ambiguous legacy content")
		revision := gapCell(strconv.Itoa(len(record.RevisionHeads)) + " competing legacy definitions")
		if current := record.CurrentRevision; current != nil {
			name, explanation, codeCount = current.Name, current.Explanation, len(current.Code)
			intent = textCell(technicalIntent(current))
			if intent.Text == "unspecified" {
				intent = gapCell("unspecified")
			}
			pin := requirements.ContentPin(record.Target, current.ID)
			if strings.HasPrefix(pin, "sha256:") && len(pin) == 71 {
				pin = pin[7:19]
			} else {
				pin = current.ID
			}
			revision = directoryCell{Text: pin, Href: technicalHref(record.Kind, record.Identity.ID, "")}
		}
		lifecycle := textCell(technicalLifecycle(record))
		if record.CurrentLifecycle == nil {
			lifecycle = gapCell("conflicted")
		}
		items, current := itemCount(record.Target)
		usedCell := countCell(items)
		if items > current {
			usedCell.Note = strconv.Itoa(items-current) + " not current"
		}
		cells := []directoryCell{
			{Text: name, Href: technicalHref(record.Kind, record.Identity.ID, ""), Note: record.Identity.ID, Target: record.Target},
			textCell(summarise(explanation, 140)),
			intent, lifecycle, revision, countCell(codeCount), usedCell,
		}
		if newness != nil {
			cells = append(cells, newnessCell(newness, record))
		}
		directory.addRow(directoryRow{Key: record.Identity.ID, Cells: cells})
	}
	directory.apply(query)
	return view
}

// newnessCell states one identity's newness relative to the comparison.
func newnessCell(newness *technicalNewness, record *requirements.TechnicalRecord) directoryCell {
	if !newness.Known {
		return gapCell("unknown")
	}
	return textCell(newness.Of(record))
}

// technicalOverviewPart is the overview directory's row for Technical design.
func technicalOverviewPart(_ requirements.Inventory) overviewPartView {
	return overviewPartView{Title: "Technical design", Href: technicalPath, Count: "Approach · ERD · Infrastructure · Data flows · Architecture", Note: "How the application works: the design approach and four connected whiteboards."}
}

func technicalBoardPresentation(view *technicalPageView, _ requirements.Inventory, board *whiteboardView) {
	if view == nil || board == nil || board.Visual == "" {
		return
	}
	for i := range view.Areas {
		if view.Areas[i].Segment == "data-model" {
			view.Areas[i].Count = "Whiteboard"
			view.Areas[i].Gap = false
		}
	}
}

// technicalNav keeps the four reading views visible even before authoring.
func technicalNav(_ requirements.Inventory, _ bool, board *whiteboardView) []*navNodeView {
	return technicalNavFacts(board, board != nil && board.Visual != "")
}

// Navigation consumes only section geometry/labels and native visual presence.
func technicalNavFacts(board *whiteboardView, visual bool) []*navNodeView {
	var nodes []*navNodeView
	for _, design := range technicalDesignBoards {
		href := whiteboardHref(design.ID, "")
		nodeID := "nav-whiteboard-document-" + domID(design.ID)
		var rows []*navNodeView
		if design.ID == "data-model" {
			nodeID = "nav-technical-erd"
			if board != nil && visual {
				href = board.Href
				for _, section := range board.Sections {
					rows = append(rows, &navNodeView{Title: section.Title, Href: whiteboardFocusHref(href, section.Path), NodeID: "nav-whiteboard-" + domID(section.Path), Icon: "split"})
				}
			}
		}
		nodes = append(nodes, navSection(design.Title, href, nodeID, "split", rows))
	}
	return nodes
}

// ----- One definition -----

type technicalEntityView struct {
	Kind, KindTitle, ID, Target string
	// Area is the part of Technical design the definition sits beneath.
	Area technicalArea
	Name string
	// Revision is the exact revision shown, and Requested whether a pin
	// named it rather than the current definition.
	Revision  string
	Requested bool
	Intent    string
	Lifecycle string
	// PinStatus is the shown revision's status as a pin: current, stale,
	// retired, or conflicted.
	PinStatus string
	// Heads are every competing revision head, listed when there is no
	// unique current revision.
	Heads         []technicalRevisionLink
	CurrentHref   string
	Definition    *documentationView
	ERD           *erdView
	Usages        technicalUsagesView
	History       []technicalRevisionLink
	LifecycleNote string
	// Newness is relative to the named comparison, when comparing.
	Newness, NewnessAgainst, NewnessReason string
}

type technicalRevisionLink struct {
	ID, Href string
	Current  bool
	Shown    bool
}

func (a *app) technicalEntityPage(ctx context.Context, inventory requirements.Inventory, usages technicalUsageIndex, kind, id, revisionID string) (*technicalEntityView, error) {
	return makeTechnicalEntityPage(inventory, kind, id, revisionID, usages.view, func(record *requirements.TechnicalRecord, revision *requirements.TechnicalRevision, pin saga.DocumentationLink) documentationView {
		return a.documentationView(ctx, inventory, record, revision, pin)
	}, func(record *requirements.TechnicalRecord, revision *requirements.TechnicalRevision) *erdView {
		return a.makeERDView(inventory, record, revision)
	})
}

func makeTechnicalEntityPage(inventory requirements.Inventory, kind, id, revisionID string, usages func(string) technicalUsagesView, buildDefinition func(*requirements.TechnicalRecord, *requirements.TechnicalRevision, saga.DocumentationLink) documentationView, erd func(*requirements.TechnicalRecord, *requirements.TechnicalRevision) *erdView) (*technicalEntityView, error) {
	target, err := requirements.TechnicalURN(inventory.SagaID, kind, id)
	if err != nil {
		return nil, errTechnicalNotFound
	}
	record := inventory.Find(target)
	if record == nil {
		return nil, errTechnicalNotFound
	}
	view := &technicalEntityView{Kind: kind, KindTitle: technicalKindTitle(kind), ID: id, Target: target, Name: id, Lifecycle: technicalLifecycle(record), Requested: revisionID != ""}
	view.Area, _ = technicalAreaOf("", kind)
	current := ""
	if record.CurrentRevision != nil {
		current = record.CurrentRevision.ID
		view.CurrentHref = technicalHref(kind, id, "")
	}
	if revisionID == "" {
		revisionID = current
	}
	for _, head := range record.RevisionHeads {
		headID := strings.TrimPrefix(head, target+":revision:")
		view.Heads = append(view.Heads, technicalRevisionLink{ID: headID, Href: technicalHref(kind, id, headID), Shown: headID == revisionID})
	}
	for _, revision := range record.Revisions {
		view.History = append(view.History, technicalRevisionLink{ID: revision.ID, Href: technicalHref(kind, id, revision.ID), Current: revision.ID == current, Shown: revision.ID == revisionID})
	}
	view.Usages = usages(target)
	if record.CurrentLifecycle != nil && record.CurrentLifecycle.Reason != "" {
		view.LifecycleNote = record.CurrentLifecycle.Reason
	}
	if revisionID == "" {
		// Competing heads and no pin: name them all and choose none.
		return view, nil
	}
	revision := record.Revision(requirements.ContentPin(target, revisionID))
	if revision == nil {
		return nil, errTechnicalNotFound
	}
	pin := saga.DocumentationLink{Target: target, Revision: requirements.ContentPin(target, revisionID)}
	view.Revision, view.Name, view.Intent = pin.Revision, revision.Name, technicalIntent(revision)
	view.PinStatus = inventory.LinkStatus(pin)
	if kind == requirements.KindERD || kind == requirements.KindERDOverlay {
		view.Intent = ""
		view.ERD = erd(record, revision)
		return view, nil
	}
	definition := buildDefinition(record, revision, pin)
	definition.OnPage = true
	view.Definition = &definition
	return view, nil
}

func technicalKindTitle(kind string) string {
	switch kind {
	case requirements.KindDataEntity:
		return "Data entity"
	case requirements.KindERD:
		return "ERD"
	case requirements.KindERDOverlay:
		return "ERD overlay"
	}
	return strings.ToUpper(kind[:1]) + kind[1:]
}

// technicalShell serves the pages' routes inside the app shell.
func (a *app) technicalShell(ctx context.Context, document *saga.Saga, route appRoute, query url.Values) (*technicalPageView, *technicalEntityView, error) {
	inventory, err := requirements.LoadInventory(a.root, document.Manifest.ID)
	if err != nil {
		return nil, nil, err
	}
	if route.kind == "whiteboard" {
		ids, listErr := requirements.ListWhiteboardIDs(a.root)
		if listErr != nil {
			return nil, nil, listErr
		}
		found := false
		for _, id := range ids {
			found = found || id == route.id
		}
		if !found {
			if design, ok := technicalDesignBoardOf(route.id); ok && query.Get("content_digest") == "" {
				return &technicalPageView{Whiteboard: &whiteboardView{ID: design.ID, Name: design.Title, Href: whiteboardHref(design.ID, ""), Note: "This whiteboard has not been authored yet. " + design.Note}}, nil, nil
			}
			return nil, nil, errTechnicalNotFound
		}
		if query.Get("content_digest") != "" {
			if _, err := requirements.LoadWhiteboard(a.root, document.Manifest.ID, route.id, query.Get("content_digest")); err != nil {
				return nil, nil, errTechnicalNotFound
			}
		}
		board := a.makeNamedWhiteboardView(inventory, route.id, query.Get("content_digest"))
		if board == nil {
			return nil, nil, errTechnicalNotFound
		}
		return &technicalPageView{Whiteboard: board}, nil, nil
	}
	if route.kind == "technical" || route.kind == "technical-essay" {
		view := a.technicalPage(inventory, technicalUsageIndex{}, nil, "", "")
		pkg := applayout.OverviewTechnicalDesign
		if route.kind == "technical-essay" {
			pkg = "technical-design-" + route.id + ".fragment"
			view.Areas = nil
		}
		if fragment := document.OverviewPart(pkg); fragment != nil {
			view.Overview = makeFragmentView(fragment, viewScope{})
			if route.kind == "technical-essay" {
				view.EssayTitle = fragment.Title
			}
		} else if route.kind == "technical-essay" {
			return nil, nil, errTechnicalNotFound
		}
		view.Pages = technicalEssayPages(document)
		return view, nil, nil
	}

	usages := indexTechnicalUsages(document, inventory)
	newness := a.comparisonNewness(ctx, document.Manifest)
	if route.kind == "technical-area" {
		view := a.technicalPage(inventory, usages, newness, route.id, query.Get("q"))
		if view.DataModel != nil {
			if revision := query.Get("content_digest"); revision != "" {
				if board, err := requirements.LoadWhiteboard(a.root, document.Manifest.ID, "data-model", revision); err != nil || board == nil {
					return nil, nil, errTechnicalNotFound
				}
				view.DataModel.Whiteboard = a.makeNamedWhiteboardView(inventory, "data-model", revision)
			}
			if fragment := document.OverviewPart(applayout.OverviewDataModel); fragment != nil {
				view.DataModel.Overview = makeFragmentView(fragment, viewScope{})
			}
		}
		return view, nil, nil
	}
	entity, err := a.technicalEntityPage(ctx, inventory, usages, route.id, route.sub, query.Get("content_digest"))
	if entity != nil && newness != nil {
		entity.NewnessAgainst, entity.NewnessReason = newness.Against, newness.Reason
		entity.Newness = newness.Of(inventory.Find(entity.Target))
	}
	return nil, entity, err
}

// technicalUsagesPage is the drawer's lazily loaded usage list for one
// definition: every Item that pins it, at whichever revision it pinned.
func (a *app) technicalUsagesPage(w http.ResponseWriter, r *http.Request) {
	if a.writeLiveTechnicalInspector(w, r) {
		return
	}
	document := a.narrativeDocument(r.Context())
	if document == nil {
		http.Error(w, "The saga could not be loaded. Run change-saga validate for details.", http.StatusInternalServerError)
		return
	}
	target := r.URL.Query().Get("target")
	if _, _, ok := technicalTargetParts(target); !ok || !strings.HasPrefix(target, "urn:change-saga:"+document.Manifest.ID+":") {
		http.Error(w, "Invalid definition reference", http.StatusBadRequest)
		return
	}
	inventory, err := requirements.LoadInventory(a.root, document.Manifest.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if inventory.Find(target) == nil {
		http.Error(w, "The definition is missing.", http.StatusNotFound)
		return
	}
	writeIncrementalHeaders(w, "text/html; charset=utf-8")
	renderHTML(w, a.template, "technical-usages", indexTechnicalUsages(document, inventory).view(target), "The usages could not be rendered.")
}

const technicalTemplates = `
{{define "technical-usages"}}<div class="technical-usages" data-technical-usages="{{.Target}}">{{if .Usages}}<p class="technical-usage-count">{{if .Incomplete}}At least {{end}}{{.Items}} {{if eq .Items 1}}slide Item uses{{else}}slide Items use{{end}} this definition{{if lt .Current .Items}}; {{.Current}} pin its current content directly{{end}}. {{.Total}} declared {{if eq .Total 1}}use{{else}}uses{{end}} in all{{if .Incomplete}}; the reverse index stopped early, so these are lower bounds{{end}}.</p><ul class="trace-links technical-usage-list">{{range .Usages}}<li data-technical-usage="{{if .Target}}{{.Target}}{{else}}{{.Owner}}{{end}}" data-usage-role="{{.Role}}" data-usage-status="{{.Status}}">{{if .Context}}{{if .Href}}<a href="{{.Href}}" data-usage-item="{{.Target}}">{{.Item}}</a>{{else}}<span>{{.Item}}</span>{{end}} <small class="trace-kind">{{.Context}} Item</small><small class="trace-note">{{if .Feature}}<a href="{{.FeatureHref}}">{{.Feature}}</a> · {{end}}{{if .Review}}<a href="{{.ReviewHref}}">{{.Review}}</a> · {{end}}{{.Deck}} · {{.Slide}}</small>{{else}}<small class="trace-kind">{{roleTitle .Role}}</small> <a href="{{.OwnerHref}}">{{.Owner}}</a>{{if .Edge}} <small class="trace-note">{{.Edge}}</small>{{end}}{{if not .OwnerCurrent}} <small class="gap">earlier committed content</small>{{end}}{{end}}<small class="technical-pin">pins <a href="{{.PinHref}}"><code>{{.Pin.Revision}}</code></a>{{if ne .Status "current"}} · <span class="gap">{{.Status}}</span>{{end}}</small>{{if .Via}}<small class="technical-via">through {{range $i, $v := .Via}}{{if $i}} → {{end}}<a href="{{$v.Href}}">{{$v.Title}}</a>{{end}}</small>{{end}}{{if .Description}}<p class="trace-rationale">{{.Description}}</p>{{end}}</li>{{end}}</ul>{{if .Truncated}}<p class="gap" role="status">{{.Truncated}} more uses are not listed here.</p>{{end}}{{if .DepthCut}}<p class="term-empty">Owners further up are not listed here; open an owner to follow it.</p>{{end}}{{else}}<p class="term-empty">{{if .Incomplete}}The reverse index stopped before finding a use; this is unknown, not unused.{{else}}No declared use: no slide Item, System, holder, relationship or ERD pins this definition.{{end}}</p>{{end}}</div>{{end}}

{{define "technical-newness"}}{{with .}}<p class="technical-newness" data-technical-newness="{{.Known}}">Compared against <code>{{.Against}}</code>: “new” means the identity did not exist at the comparison's base{{if not .Known}}. The base inventory is unknown: {{.Reason}}{{end}}.</p>{{end}}{{end}}

{{define "technical-page"}}{{if .Whiteboard}}{{if .Whiteboard.Visual}}{{template "erd-whiteboard" .}}{{else}}<section class="app-page"><h1>{{.Whiteboard.Name}}</h1><p class="gap" data-whiteboard-note>{{.Whiteboard.Note}}</p></section>{{end}}{{else if .Area.Segment}}{{template "technical-area-page" .}}{{else}}<section class="app-page technical-page" data-technical-page="landing"><nav class="requirements-breadcrumbs" aria-label="Technical design breadcrumb"><a href="/">Project</a><span>/</span><strong>Technical design</strong></nav><header class="page-heading"><h1>{{if .EssayTitle}}{{.EssayTitle}}{{else}}Technical design{{end}}</h1>{{if and .Overview .Overview.Subtext}}{{template "essay-subtext" .Overview.Subtext}}{{else}}{{template "essay-subtext" "How the application works, from its data model to its key services."}}{{end}}</header>
{{with .Overview}}{{template "essay-abstract" (essayAbstract .Abstract .Target)}}{{end}}
<section class="app-page-section essay-body" data-essay-body data-technical-essay>{{with .Overview}}{{template "fragment" .}}{{else}}<h2>General approach</h2><p class="app-empty">The technical-design essay has not been written yet. Explain the application's approach and key decisions, and link to the four whiteboards below.</p>{{end}}</section>
{{if .Pages}}<section class="app-page-section" data-technical-supporting-pages><h2>Further reading</h2>{{template "trace-links" .Pages}}</section>{{end}}
<ul class="overview-parts technical-areas" aria-label="Technical design areas">{{range .Areas}}<li class="overview-part{{if .Gap}} gap{{end}}" id="{{.Anchor}}" data-technical-area="{{.Segment}}"><a class="overview-part-link" href="{{.Href}}">{{.Title}}</a><span class="overview-part-count">{{.Count}}</span><p class="overview-part-note">{{.Note}}</p></li>{{end}}</ul>
{{if .Whiteboards}}<section class="app-page-section" data-technical-whiteboards><h2>Supporting whiteboards</h2><ul>{{range .Whiteboards}}<li{{if .Archived}} data-directory-row="{{.ID}}" data-directory-archived-row{{end}}><a href="{{.Href}}">{{.Name}}</a>{{with .Note}} <span class="gap">{{.}}</span>{{end}}</li>{{end}}</ul></section>{{end}}{{with .WhiteboardNote}}<p class="gap">{{.}}</p>{{end}}
</section>{{end}}{{end}}

{{define "technical-area-page"}}{{if and .DataModel .DataModel.Whiteboard .DataModel.Whiteboard.Visual}}{{template "erd-whiteboard" .DataModel}}{{else}}<section class="app-page technical-page technical-area-page{{if .DataModel}} technical-erd-page{{end}}" data-technical-page="{{.Area.Segment}}"><nav class="requirements-breadcrumbs" aria-label="{{.Area.Title}} breadcrumb"><a href="/">Project</a><span>/</span><a href="/technical">Technical design</a><span>/</span><strong>{{.Area.Title}}</strong></nav><header class="page-heading"><p class="app-page-kind">Technical design</p><h1>{{.Area.Title}}</h1>{{template "technical-newness" .Newness}}<p class="app-lede">{{.Area.Lede}}</p></header>
{{with .Systems}}<div data-technical-kind="system">{{template "directory" .}}</div>{{end}}{{with .Components}}<div data-technical-kind="component">{{template "directory" .}}</div>{{end}}
{{with .DataModel}}<div data-technical-data-model><section class="app-page-section essay-body" data-essay-body data-technical-data-model-overview>{{with .Overview}}{{template "fragment" .}}{{else}}<p class="app-empty">The data-model essay has not been written yet.</p>{{end}}</section>
{{with .Whiteboard}}<p class="gap" role="status" data-whiteboard-note>{{.Note}}</p>{{end}}

{{template "technical-data-model-directory" .}}</div>{{end}}
</section>{{end}}{{end}}

{{define "technical-data-model-directory"}}<section class="app-page-section" data-technical-erd-documents><h2>ERD documents</h2>{{if .Documents}}{{template "trace-links" .Documents}}{{else}}<p class="app-empty">No ERD is authored yet. The data entities below remain readable without one.</p>{{end}}</section>
{{if not (and .Whiteboard .Whiteboard.Visual)}}{{with .Single}}<section class="app-page-section" data-technical-single-erd><h2>{{.Name}}</h2><p class="app-lede">{{.Explanation}}</p><p class="documentation-page-link"><a href="/technical/erd/{{.ID}}">Read the definition and where it is used</a></p>{{template "erd-view" .}}</section>{{end}}{{end}}

{{if .Overlays}}<section class="app-page-section" data-technical-erd-views><h2>Proposed changes</h2><p class="term-empty">Overlays propose changes over an exact ERD content digest.</p>{{template "trace-links" .Overlays}}</section>{{end}}<section class="app-page-section" data-technical-entities><h2>All data entities</h2>{{template "directory" .Entities}}</section>{{end}}

{{define "technical-entity-page"}}<section class="app-page technical-entity-page{{if .ERD}} technical-erd-page{{end}}" data-technical-entity="{{.Target}}"{{if .Revision}} data-technical-revision="{{.Revision}}"{{end}}><nav class="requirements-breadcrumbs" aria-label="Definition breadcrumb"><a href="/">Project</a><span>/</span><a href="/technical">Technical design</a><span>/</span>{{with .Area.Segment}}<a href="/technical/{{.}}">{{$.Area.Title}}</a><span>/</span>{{end}}<strong>{{.Name}}</strong></nav>
{{template "deprecation-target" .Target}}<header class="requirement-story-hero"><div><p class="app-page-kind">{{.KindTitle}}</p><h1>{{.Name}}</h1><p class="technical-facts"><span data-technical-fact="content-digest">Content digest <code>{{if .Revision}}{{.Revision}}{{else}}none chosen{{end}}</code></span>{{if not .ERD}}<span data-technical-fact="intent">Intent: {{if eq .Intent "unspecified"}}<span class="gap">unspecified</span>{{else if .Intent}}{{.Intent}}{{else}}<span class="gap">unknown</span>{{end}}</span>{{end}}{{if .NewnessAgainst}}<span data-technical-fact="newness" data-newness="{{.Newness}}">Since {{.NewnessAgainst}}: {{if eq .Newness "unknown"}}<span class="gap" title="{{.NewnessReason}}">unknown</span>{{else}}{{.Newness}}{{end}}</span>{{end}}<span data-technical-fact="lifecycle">Lifecycle: {{if eq .Lifecycle "conflicted"}}<span class="gap">conflicted</span>{{else}}{{.Lifecycle}}{{end}}</span></p>
{{if and .Revision (ne .PinStatus "current")}}<p role="status" class="gap" data-technical-pin-status="{{.PinStatus}}">{{if .Requested}}You are reading saved content <code>{{.Revision}}</code>. It is {{.PinStatus}}; its evidence pin is unchanged.{{else}}This definition is {{.PinStatus}}.{{end}}{{if and .CurrentHref .Requested}} <a href="{{.CurrentHref}}">Read the current definition</a>{{end}}</p>{{end}}
{{if gt (len .Heads) 1}}<div role="status" class="gap" data-technical-conflict><p>This definition has {{len .Heads}} competing legacy definitions. No current content is selected. Preserve the source files in Git and explicitly combine or select their content before normalization.</p><ul>{{range .Heads}}<li><code>{{.ID}}</code></li>{{end}}</ul></div>{{end}}
{{if .LifecycleNote}}<p class="term-state">{{.LifecycleNote}}</p>{{end}}</div></header>
{{with .Definition}}{{template "documentation" .}}{{end}}{{with .ERD}}<p class="documentation-prose">{{.Explanation}}</p>{{template "erd-view" .}}{{end}}
<section class="app-page-section" data-technical-used-by><h2>Used by</h2>{{template "technical-usages" .Usages}}</section>

</section>{{end}}
`

const technicalStyles = `
.technical-entity-page .documentation-explanation{max-width:100%;overflow-x:auto}
.technical-page .directory-table{min-width:640px}
.technical-page .directory-filter{flex-wrap:wrap}
.technical-areas{margin-top:8px}
.technical-areas .overview-part:target{outline:2px solid var(--accent);outline-offset:2px}
.technical-facts{display:flex;flex-wrap:wrap;gap:4px 18px;margin:6px 0 0;color:var(--muted);font:13px var(--ui)}
.technical-facts code{color:var(--ink);overflow-wrap:anywhere}
.technical-facts>span{min-width:0;overflow-wrap:anywhere}
.technical-usage-list small{display:inline-block;margin-right:8px}
.technical-pin{max-width:100%;overflow-wrap:anywhere}
.technical-pin code{font-size:11px;white-space:normal;overflow-wrap:anywhere}
.technical-history{list-style:none;padding:0;display:flex;flex-wrap:wrap;gap:6px 16px}
.technical-entity-page [data-technical-conflict] ul{margin:4px 0 0}
.technical-entity-page .documentation-members{list-style:none}
.documentation-page-link{margin:4px 0 12px;font:500 13px var(--ui)}
`
