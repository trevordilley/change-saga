package server

import (
	"strings"

	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/saga"
)

// The reviewer sidebar projects one stable information architecture:
//
//	Stories          the feature's stories and their criteria
//	Prototypes       interactive prototypes
//	UX               ux-role decks: user flows
//	UI               UI references and embeds
//	Technical        Essay on the header, Architecture and explanatory slides
//	Quality          Test Cases
//
// The first five mirror the coverage axes a criterion is designed along, so a
// reader finds each kind of design where its axis says it belongs. The order is
// fixed among the sections that have content. It is an information
// architecture, not a phase gate: it never reorders as authoring progresses,
// so it never implies waterfall.
//
// A place nothing has been authored into is omitted. The sidebar describes the
// Saga that exists; authoring and coverage surfaces are where missing work is
// made explicit.
//
// Stories and Quality open the feature's page at the section that lists what
// they hold, and Technical opens its deck essay. The other headers are
// disclosures only.

// productNavSources is everything the architecture can be filled from. Every
// field is optional: empty fields do not produce navigation rows.
type productNavSources struct {
	// prefix namespaces the architecture's node IDs, since every feature has
	// its own places. An empty prefix is "nav".
	prefix string
	// feature is the feature these places belong to, so each place's header
	// can open that feature's page at the section it names. An empty feature leaves
	// the headers as disclosures, which is what they were before a feature had
	// a page of its own.
	feature string
	// requirements is makeRequirementsNav's tree. Its stories appear directly
	// under Stories; the Requirements directory remains a separate destination.
	requirements *navNodeView
	prototypes   []*navNodeView
	// prototypeNote replaces the default empty note when the prototype
	// packages exist but could not be read.
	prototypeNote string
	uxDecks       []*navNodeView
	// uiDesign is UI references and embeds.
	// TODO: no UI design resource is recorded yet; nothing fills this.
	uiDesign []*navNodeView
	// technical is authored technical-design chapters stored under ___design.
	technical []*navNodeView
	// dataFlows is individual flow diagrams.
	// TODO: no diagram resource is recorded yet; nothing fills this.
	dataFlows []*navNodeView
	// testCases is the feature's test cases, each opening its page.
	testCases      []*navNodeView
	execution      *navNodeView
	implementation []*navNodeView
}

// makeProductNavTree projects the stable order. It reads only what has already
// been loaded plus the prototype packages, so building the whole architecture
// opens no narrative content.
func makeProductNavTree(sources productNavSources) []*navNodeView {
	prefix := sources.prefix
	if prefix == "" {
		prefix = "nav"
	}
	requirements := sources.requirements

	// Stories and Quality open the feature's page at the section that lists
	// what they hold: its stories and its test cases. The feature's page is
	// already their directory, so a second table per place would say the same
	// thing twice and go out of step the first time one of them changed.
	place := func(title, id, icon, anchor string, children []*navNodeView) *navNodeView {
		node := navPlace(title, id, icon, children)
		if sources.feature != "" {
			node.Href = featureHref(sources.feature) + anchor
		}
		return node
	}
	var navigation []*navNodeView
	if requirements != nil && len(requirements.Children) > 0 {
		navigation = append(navigation, place("Stories", prefix+"-product", "product", "#feature-product", requirements.Children))
	}
	if len(sources.prototypes) > 0 || sources.prototypeNote != "" {
		prototypes := navPlace("Prototypes", prefix+"-prototypes", "prototype", sources.prototypes)
		if len(sources.prototypes) == 0 {
			prototypes.Gap, prototypes.Note = true, sources.prototypeNote
		}
		navigation = append(navigation, prototypes)
	}
	if len(sources.uxDecks) > 0 {
		navigation = append(navigation, navPlace("UX", prefix+"-ux", "deck", sources.uxDecks))
	}
	if len(sources.uiDesign) > 0 {
		navigation = append(navigation, navPlace("UI", prefix+"-ui", "design", sources.uiDesign))
	}
	var technicalChildren []*navNodeView
	if len(sources.dataFlows) > 0 {
		technicalChildren = append(technicalChildren, navPlace("Data Flows", prefix+"-technical-data-flows", "design", sources.dataFlows))
	}
	technicalChildren = append(technicalChildren, sources.technical...)
	if technical := makeTechnicalPlace(prefix, sources.implementation, technicalChildren); technical != nil {
		navigation = append(navigation, technical)
	}
	if len(sources.testCases) > 0 || sources.execution != nil {
		children := []*navNodeView{}
		if len(sources.testCases) > 0 {
			children = append(children, navPlace("Test Cases", prefix+"-test-cases", "quality", sources.testCases))
		}
		if sources.execution != nil {
			children = append(children, sources.execution)
		}
		navigation = append(navigation, place("Quality", prefix+"-quality", "quality", "#feature-quality", children))
	}
	for _, node := range navigation {
		revealActive(node)
	}
	return navigation
}

// makeTechnicalPlace builds Technical, or nil when there is neither a deck nor
// architecture to put in it.
func makeTechnicalPlace(prefix string, decks, architectureChildren []*navNodeView) *navNodeView {
	// Technical is the one place that opens on arrival, and it opens all
	// the way to the slides. The deck that explains the change is what a
	// reviewer came for, so the sidebar shows what is actually there instead of
	// a row to click first. Everything else stays shut: short rows read as
	// one architecture, where open ones read as a wall.
	if len(decks) == 0 && len(architectureChildren) == 0 {
		return nil
	}
	implementation := navPlace("Technical", prefix+"-implementation", "implementation", decks)
	implementation.Href = deckEntryHref(decks)
	// Technical is the deck. With the one deck a Saga normally has, its
	// slides sit directly beneath the section instead of under a deck row that
	// only restates the section and costs a click. Several decks keep their
	// rows, since the reader then needs to know which deck a slide belongs to.
	if len(implementation.Children) == 1 && implementation.Children[0].Deck {
		implementation.Children = implementation.Children[0].Children
	}
	implementation.Expanded = true
	for _, deck := range implementation.Children {
		deck.Expanded = len(deck.Children) > 0
	}
	// The header opens the essay; architecture and slides sit beneath it.
	if len(architectureChildren) > 0 {
		architecture := navPlace("Architecture", prefix+"-technical", "implementation", architectureChildren)
		implementation.Children = append([]*navNodeView{architecture}, implementation.Children...)
	}
	return implementation
}

// navPlace is one filled row of the architecture. Empty places are filtered by
// the caller before they reach the rendered tree.
func navPlace(title, id, icon string, children []*navNodeView) *navNodeView {
	return &navNodeView{
		Title: title, NodeID: id, Icon: icon, Group: true,
		Children: children,
	}
}

// revealActive opens the places containing the current page. A collapsed place
// hides its children outright, so without this, opening a story would collapse
// the sidebar around the very row the reader is on.
func revealActive(node *navNodeView) bool {
	if node.dormant {
		return false
	}
	revealed := node.Active
	for _, child := range node.Children {
		if revealActive(child) {
			revealed = true
		}
	}
	if revealed {
		node.Expanded = true
	}
	return revealed
}

// makePrototypeNav lists the prototypes that exist, each opening its page.
func makePrototypeNav(document prototypes.Document) []*navNodeView {
	var nodes []*navNodeView
	for _, prototype := range document.Prototypes {
		title := prototype.Identity.ID
		if prototype.CurrentRevision != nil && strings.TrimSpace(prototype.CurrentRevision.Title) != "" {
			title = strings.TrimSpace(prototype.CurrentRevision.Title)
		}
		target, err := prototypes.PrototypeURN(document.SagaID, prototype.Identity.ID)
		if err != nil {
			target = prototype.Identity.ID
		}
		nodes = append(nodes, &navNodeView{Title: title, Href: prototypeHref(prototype.Identity.ID), NodeID: "nav-" + domID(target), Icon: "prototype"})
	}
	return nodes
}

// designSection reports whether a section was loaded from ___design. The saga
// loader joins design packages into the report hierarchy, and their retained
// on-disk path is the only recorded signal that a chapter is technical design
// rather than narrative.
func designSection(section *saga.Section) bool {
	return saga.IsDesignPath(section.Path)
}

// makeDesignChapterNav projects the ___design chapters into Architecture. Which
// of ERD, System, or Data Flows a chapter satisfies is not recorded, so the
// chapter keeps its authored title and claims none of them.
func makeDesignChapterNav(root *saga.Section) []*navNodeView {
	if root == nil {
		return nil
	}
	var nodes []*navNodeView
	for _, child := range root.Children {
		if child.Kind != "chapter" || !designSection(child) {
			continue
		}
		nodes = append(nodes, makeChapterNav(child))
	}
	return nodes
}

// splitDeckNavByRole folds the decks that used to occupy their own top-level
// sidebar path into UX and Technical.
//
// Technical is where a deck belongs unless it says otherwise. The slide
// deck that explains the change is the core artifact of a Change Saga, and an
// embedded report deck must carry role "change": internal/saga validation
// rejects any other role, because the report itself is the overview. So a deck
// arriving here without a design role is not one whose role went unrecorded —
// it is the implementation deck, named by the only role it is allowed to have.
//
// "ux" is the one role that moves a deck out of Technical: a feature's UX
// flows, authored with `add-deck --feature ID --role ux`.
func splitDeckNavByRole(nodes []*navNodeView, decks []*saga.Deck) (ux, implementation []*navNodeView) {
	roles := make(map[string]string, len(decks))
	for _, deck := range decks {
		roles["nav-"+domID(deck.Target)] = deck.Role
	}
	for _, node := range nodes {
		if roles[node.NodeID] == "ux" {
			ux = append(ux, node)
			continue
		}
		implementation = append(implementation, node)
	}
	return ux, implementation
}

// spliceProductNav puts the authored architecture immediately below the report
// overview. Narrative chapters follow it: their number varies with what was
// written, so anything placed after them would move.
func spliceProductNav(narrative, product []*navNodeView) []*navNodeView {
	if len(narrative) == 0 {
		return product
	}
	navigation := make([]*navNodeView, 0, len(narrative)+len(product))
	navigation = append(navigation, narrative[0])
	navigation = append(navigation, product...)
	return append(navigation, narrative[1:]...)
}

// prototypeNav reads the prototype packages for the sidebar. The packages are
// a small bounded directory scan that opens no prototype content, and an
// unreadable one degrades to a stated gap: a broken package is a thing the
// reviewer should be told about, not a reason the report fails to render.
func (a *app) prototypeNav(sagaID string) ([]*navNodeView, string) {
	document, note := a.prototypeDocument(sagaID)
	return makePrototypeNav(document), note
}

// prototypeDocument reads the prototype packages, or reports why it could not.
func (a *app) prototypeDocument(sagaID string) (prototypes.Document, string) {
	document, err := prototypes.Load(a.root, sagaID)
	if err != nil {
		return prototypes.Document{SagaID: sagaID}, "could not be read; run change-saga validate"
	}
	return document, ""
}
