package server

import (
	"context"
	"errors"
	"net/url"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/compiledsaga"
	"github.com/twentyideas/changesaga/internal/livingid"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/qualityid"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// The app-level pages: a persona, a feature, and a test case. Each is
// documentation, read-only in both modes, and links only along declared
// relations; longer paths are inferred by following those links, never
// authored. Like status, the pages report what is and is not linked and never
// pass a verdict: a missing link is stated as growth, not as a failure.

var errAppPageNotFound = errors.New("app page not found")

func personaHref(id string) string  { return "/personas/" + url.PathEscape(id) }
func featureHref(id string) string  { return "/features/" + url.PathEscape(id) }
func testCaseHref(id string) string { return "/tests/" + url.PathEscape(id) }

// appGraph is everything the app-level pages link through, loaded once per
// request.
type appGraph struct {
	readView     compiledsaga.View
	document     *saga.Saga
	requirements requirements.Document
	quality      quality.Document
	locations    map[string]manifestTargetLocation
	// targetFeature names the feature whose design or report holds a target, so a
	// link to a feature's chapter opens that feature's page.
	targetFeature map[string]string
	// inbound and outbound are the active relations by endpoint.
	inbound  map[string][]requirements.Relation
	outbound map[string][]requirements.Relation
	// files is the snapshot whiteboard labels are read from. A graph built
	// without one keeps its own: a legacy pin audit must not rescan the Saga
	// once per relation or element. That private snapshot is fingerprinted
	// only by the graph, which is built from one read of the files.
	files     *sagaFiles
	filesOnce sync.Once
}

func (graph *appGraph) whiteboard(sagaID, id string) *requirements.WhiteboardRevision {
	graph.filesOnce.Do(func() {
		if graph.files == nil {
			graph.files = &sagaFiles{root: graph.document.Root, fingerprint: "graph"}
		}
	})
	board, _ := graph.files.board(sagaID, id, "")
	return board
}

func newAppGraph(document *saga.Saga, records requirements.Document, tests quality.Document) *appGraph {
	graph := &appGraph{
		document: document, requirements: records, quality: tests,
		locations:     indexManifestTargets(document),
		targetFeature: map[string]string{},
		inbound:       map[string][]requirements.Relation{},
		outbound:      map[string][]requirements.Relation{},
	}
	graph.targetFeature = featureTargets(document)
	// Evaluate case links with their actual definition heads. Requirements-only
	// loads cannot establish the source pin's currency.
	inputs := requirements.StaleInputs{}
	heads := map[string][]string{}
	for _, test := range tests.TestCases {
		heads[test.Identity.ID] = test.RevisionHeads
	}
	inputs.SetTestCaseHeads(records.SagaID, heads)
	evaluator := requirements.NewRelationEvaluator(records)
	for _, relation := range records.Relations {
		if relation.Type == requirements.RelationVerifies && strings.Contains(relation.From, ":test-case:") {
			currency := evaluator.Evaluate(relation, inputs)
			relation.Stale = !currency.Current()
			relation.StaleReasons = nil
			for _, reason := range currency.Reasons {
				relation.StaleReasons = append(relation.StaleReasons, reason.Message)
			}
		}
		if relation.State != requirements.RelationActive {
			continue
		}
		graph.inbound[relation.To] = append(graph.inbound[relation.To], relation)
		graph.outbound[relation.From] = append(graph.outbound[relation.From], relation)
	}
	return graph
}

// featureTargets names the feature that holds each target of the app-wide tree.
// A feature's chapters, explanations, and Items render on its page, so every
// link to one opens there rather than on the app overview.
func featureTargets(document *saga.Saga) map[string]string {
	result := map[string]string{}
	var mark func(*saga.Section, string)
	mark = func(section *saga.Section, feature string) {
		if section.Target != "" {
			result[section.Target] = feature
		}
		for _, fragment := range section.Fragments {
			result[fragment.Target] = feature
			for _, landmark := range fragment.Landmarks {
				result[landmark.Target] = feature
			}
		}
		for _, child := range section.Children {
			mark(child, feature)
		}
	}
	for _, feature := range document.Features {
		for _, root := range []*saga.Section{feature.Report, feature.Design} {
			if root != nil {
				mark(root, feature.ID)
			}
		}
	}
	return result
}

// onFeaturePageHref moves an in-page anchor to the page of the feature that holds
// its target.
func onFeaturePageHref(features map[string]string, target, href string) string {
	if feature, ok := features[target]; ok && strings.HasPrefix(href, "#") {
		return featureHref(feature) + href
	}
	return href
}

// fragmentPageHref preserves the canonical page for shared data-model prose.
func fragmentPageHref(fragment *saga.Fragment) string {
	href := sagaHref(fragment.Target)
	if fragment.Path == applayout.WaysOfWorkingDir+"/"+applayout.WorkStandards {
		return definitionOfDonePath + href
	}
	for _, id := range applayout.WorkKindIDs {
		if fragment.Path == applayout.DefinitionOfDoneDir+"/"+id+".fragment" {
			return workKindPath(id) + href
		}
	}
	if pkg := strings.TrimPrefix(fragment.Path, applayout.OverviewDir+"/"); applayout.IsTechnicalDesignPart(pkg) {
		return technicalEssayHref(pkg) + href
	}
	if fragment.Path == applayout.OverviewDir+"/"+applayout.OverviewDataModel {
		return technicalPath + "/erd" + href
	}
	return href
}

// featureChapter reports the feature holding a chapter of the app-wide tree.
func (graph *appGraph) featureChapter(section *saga.Section) (string, bool) {
	feature, ok := graph.targetFeature[section.Target]
	return feature, ok
}

// traceLink is one linked record: what it is, where it opens, and, when the
// link is a relation, the relation's own rationale.
type traceLink struct {
	Preview      bool
	CodeTemplate string
	Kind         string
	Title        string
	Href         string
	Target       string
	Rationale    string
	// Relation is the relation type that makes the link, e.g. "verifies".
	Relation string
	// Note is a fact about the linked record, such as a definition's reference currency.
	Note         string
	MappingScope string
	MappingSteps []traceLink
}

// link names and places any record URN the reviewer has a page or anchor for.
func (graph *appGraph) link(urn string) traceLink {
	link := traceLink{Kind: "Record", Title: urn, Target: urn}
	parts := strings.Split(urn, ":")
	if len(parts) < 5 {
		return link
	}
	kind, id := parts[3], parts[4]
	switch kind {
	case "whiteboard":
		link.Kind, link.Title, link.Href = "Whiteboard element", id, whiteboardHref(id, "")
		if len(parts) == 7 && parts[5] == "element" {
			link.Title = parts[6]
			if revision := graph.whiteboard(parts[2], id); revision != nil {
				if e, ok := revision.Document.Element(parts[6]); ok {
					link.Title = e.Label
					link.Href = whiteboardFocusHref(link.Href, boardElementPath(revision.Document, e.ID))
				}
			}
		}
	case "story":
		story := graph.requirements.FindStory(id)
		link.Kind, link.Href, link.Title = "Story", requirementStoryHref(id), id
		if story != nil && story.CurrentRevision != nil {
			link.Title = story.CurrentRevision.Title
		}
		if len(parts) == 7 && parts[5] == "criterion" {
			link.Kind, link.Href = "Acceptance criterion", requirementCriterionHref(id, parts[6])
			if story != nil && story.CurrentRevision != nil {
				for _, criterion := range story.CurrentRevision.AcceptanceCriteria {
					if criterion.ID == parts[6] {
						link.Title = criterion.Statement
					}
				}
			}
		}
		return link
	case "test-case":
		link.Kind, link.Href, link.Title = "Test case", testCaseHref(id), id
		if testCase := graph.findTestCase(id); testCase != nil {
			if testCase.CurrentRevision != nil {
				link.Title = testCase.CurrentRevision.Title
			}
			link.Note = testCaseNote(*testCase)
		}
		return link
	case "persona":
		link.Kind, link.Href, link.Title = "Persona", personaHref(id), id
		if persona := graph.requirements.FindPersona(id); persona != nil && persona.CurrentRevision != nil {
			link.Title = persona.CurrentRevision.Name
		}
		return link
	case "feature":
		link.Kind, link.Href, link.Title = "Feature", featureHref(id), id
		if feature, ok := applayout.Find(graph.requirements.Features, id); ok {
			link.Title = feature.Title
		}
		return link
	case "term":
		link.Kind, link.Href, link.Title = "Term", termHref(id), id
		if term := graph.requirements.FindTerm(id); term != nil && term.CurrentRevision != nil {
			link.Title = term.CurrentRevision.Name
		}
		return link
	case "flag":
		link.Kind, link.Title = "Feature flag", id
		return link
	}
	location, ok := graph.locations[urn]
	if !ok {
		return link
	}
	link.Kind, link.Title = location.Kind, location.Title
	switch location.Kind {
	case "Slide", "Deck", "Item":
		if location.Kind == "Item" && location.Chapter != "" {
			link.Note = location.Chapter
		}
		link.Href = "/?view=slides" + location.Href
	default:
		if location.Kind == "Chapter" || location.Kind == "Fragment" || location.Kind == "Section" {
			link.Kind = "Design"
		}
		// The index already places a target on its own page; only an app-level
		// anchor still needs the overview.
		link.Href = location.Href
		if strings.HasPrefix(link.Href, "#") {
			link.Href = "/" + link.Href
		}
	}
	return link
}

func (graph *appGraph) findTestCase(id string) *quality.TestCase {
	for index := range graph.quality.TestCases {
		if graph.quality.TestCases[index].Identity.ID == id {
			return &graph.quality.TestCases[index]
		}
	}
	return nil
}

// testCaseNote describes the definition, never execution history.
func testCaseNote(testCase quality.TestCase) string {
	facts := []string{strings.ReplaceAll(quality.DefinitionStage(testCase), "_", " ")}
	if testCase.CurrentRevision != nil {
		for _, kind := range testCase.CurrentRevision.CoverageKinds {
			facts = append(facts, string(kind))
		}
	}
	if testCase.CurrentLifecycle != nil && testCase.CurrentLifecycle.State != quality.StateActive {
		facts = append(facts, string(testCase.CurrentLifecycle.State))
	}
	return strings.Join(facts, " · ")
}

// traceGroups sorts the relations pointing at a record into what a reader
// asks of it: its design, the slides that explain it, the tests that verify
// it, and anything else related.
type traceGroups struct {
	Design  []traceLink
	Slides  []traceLink
	Tests   []traceLink
	Related []traceLink
}

func (groups traceGroups) Empty() bool {
	return len(groups.Design)+len(groups.Slides)+len(groups.Tests)+len(groups.Related) == 0
}

func (graph *appGraph) traceTo(urn string) traceGroups {
	var groups traceGroups
	for _, relation := range graph.incoming(urn) {
		link := graph.link(relation.From)
		link.Rationale, link.Relation = relation.Rationale, string(relation.Type)
		switch {
		case relation.Type == requirements.RelationVerifies:
			groups.Tests = append(groups.Tests, link)
		case relation.Type == requirements.RelationAddresses:
			groups.Design = append(groups.Design, link)
		case relation.Type == requirements.RelationExplains:
			groups.Slides = append(groups.Slides, link)
		default:
			link.Title = link.Title + " (" + strings.ReplaceAll(string(relation.Type), "_", " ") + ")"
			groups.Related = append(groups.Related, link)
		}
	}
	return groups
}

// currentRequirementReplacements returns links only for explicit, current
// supersedes edges whose source still resolves to a non-historical requirement.
// Lifecycle prose is deliberately not searched for names or IDs.
func (graph *appGraph) currentRequirementReplacements(target string) []traceLink {
	var replacements []traceLink
	for _, relation := range graph.incoming(target) {
		if relation.Type != requirements.RelationSupersedes || relation.Stale {
			continue
		}
		lifecycle, ok := graph.currentRequirement(relation.From)
		if !ok {
			continue
		}
		link := graph.link(relation.From)
		if link.Href == "" {
			continue
		}
		link.Rationale, link.Relation, link.Note = relation.Rationale, string(relation.Type), lifecycle
		replacements = append(replacements, link)
	}
	return replacements
}

// currentRequirement verifies that an explicit replacement endpoint is still
// a current story or criterion. Retired/rejected stories and criteria removed
// from the current revision are historical, so they cannot be presented as a
// current replacement.
func (graph *appGraph) currentRequirement(urn string) (string, bool) {
	reference, err := livingid.Parse(urn)
	if err != nil || (reference.Kind != livingid.KindStory && reference.Kind != livingid.KindCriterion) {
		return "", false
	}
	storyID := reference.ID
	if reference.Kind == livingid.KindCriterion {
		storyID = reference.ParentID
	}
	story := graph.requirements.FindStory(storyID)
	if story == nil || story.CurrentRevision == nil || story.CurrentLifecycle == nil {
		return "", false
	}
	switch story.CurrentLifecycle.State {
	case requirements.StateRetired, requirements.StateRejected:
		return "", false
	}
	if reference.Kind == livingid.KindCriterion {
		found := false
		for _, criterion := range story.CurrentRevision.AcceptanceCriteria {
			if criterion.ID == reference.ID {
				found = true
				break
			}
		}
		if !found {
			return "", false
		}
	}
	return string(story.CurrentLifecycle.State), true
}

// ----- Persona -----

type personaPageView struct {
	ID          string
	Target      string
	Name        string
	Description string
	Retired     bool
	// Served are accepted stories that name the persona; Other are stories
	// that name it in any other state.
	Served []traceLink
	Other  []traceLink
	Terms  []termLinkView
}

func (graph *appGraph) personaPage(id string) (*personaPageView, error) {
	persona := graph.requirements.FindPersona(id)
	if persona == nil {
		return nil, errAppPageNotFound
	}
	urn, _ := requirements.PersonaURN(graph.requirements.SagaID, id)
	view := &personaPageView{ID: id, Target: urn, Name: id, Retired: !persona.Active()}
	if persona.CurrentRevision != nil {
		view.Name, view.Description = persona.CurrentRevision.Name, persona.CurrentRevision.Description
	}
	for _, story := range sortedStories(graph.requirements.Stories) {
		if story.CurrentRevision == nil || !contains(story.CurrentRevision.Personas, urn) {
			continue
		}
		storyURN, _ := livingid.Story(graph.requirements.SagaID, story.Identity.ID)
		link := graph.link(storyURN)
		if story.CurrentLifecycle != nil && story.CurrentLifecycle.State == requirements.StateAccepted {
			view.Served = append(view.Served, link)
			continue
		}
		link.Note = "unresolved"
		if story.CurrentLifecycle != nil {
			link.Note = string(story.CurrentLifecycle.State)
		}
		view.Other = append(view.Other, link)
	}
	for _, term := range graph.requirements.TermsNaming()[urn] {
		view.Terms = append(view.Terms, recordLink(graph.requirements, term))
	}
	return view, nil
}

func sortedStories(stories []requirements.Story) []requirements.Story {
	sorted := append([]requirements.Story(nil), stories...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Identity.CreatedAt.Equal(sorted[j].Identity.CreatedAt) {
			return sorted[i].Identity.ID < sorted[j].Identity.ID
		}
		return sorted[i].Identity.CreatedAt.Before(sorted[j].Identity.CreatedAt)
	})
	return sorted
}

// ----- Feature -----

type featurePageView struct {
	Plan        applayout.FeaturePlan
	Abstract    string
	ID          string
	Target      string
	Title       string
	Description string
	Summary     featureSummaryView
	Stories     []featureStoryView
	// Report is the feature's own report content; Design its technical design.
	Overview *fragmentView
	Report   *sectionView
	Design   *sectionView
	Tests    []traceLink
	Decks    []featureDeckView
	// Extends is the existing feature this Roadmap feature augments;
	// Extensions are the Roadmap features that augment this one.
	Extends    *featureLinkView
	Extensions []featureLinkView
	// Plans are the Plans with a Task naming one of this feature's stories,
	// worked out from those links.
	Plans []featureLinkView
	// RelatedReviews are the reviews that touched this feature's code. They
	// are derived, never authored, and read as a footnote.
	RelatedReviews []relatedReviewView
}

// featureSummaryView counts what is linked, as status does: covered of total,
// never a score or a verdict.
type featureSummaryView struct {
	Stories           int
	Accepted          int
	StoriesWithDesign int
	Criteria          int
	CriteriaWithTests int
	TestCases         int
	Slides            int
	Items             int
	ItemsWithCode     int
}

type featureStoryView struct {
	traceLink
	Lifecycle string
	Personas  []traceLink
	Design    int
	Criteria  int
	Tested    int
}

type featureDeckView struct {
	Href   string
	Title  string
	Role   string
	Slides []traceLink
}

func (graph *appGraph) featurePage(id string) (*featurePageView, error) {
	var feature *saga.Feature
	for _, candidate := range graph.document.Features {
		if candidate.ID == id {
			feature = candidate
		}
	}
	if feature == nil {
		return nil, errAppPageNotFound
	}
	view := &featurePageView{Plan: featurePresentationPlan(graph.document, feature.Plan), ID: feature.ID, Target: feature.Target, Title: feature.Title}
	if target := augmentedFeature(graph.document, feature.Plan.Augments); target != nil {
		view.Extends = &featureLinkView{Plan: target.Plan, ID: target.ID, Title: target.Title, Href: featureHref(target.ID)}
	}
	for _, candidate := range graph.document.Features {
		if candidate.Plan.Augments == feature.Target && !candidate.Plan.Archived {
			view.Extensions = append(view.Extensions, featureLinkView{Plan: candidate.Plan, ID: candidate.ID, Title: candidate.Title, Href: featureHref(candidate.ID)})
		}
	}
	stories := map[string]bool{}
	for _, story := range graph.requirements.Stories {
		if story.Feature == feature.ID {
			stories["urn:change-saga:"+graph.document.Manifest.ID+":story:"+story.Identity.ID] = true
		}
	}
	view.Plans = plansTouching(graph.document, stories)
	if manifest, ok := applayout.Find(graph.requirements.Features, id); ok {
		view.Description = manifest.Description
		view.Abstract = manifest.Description
	}
	scope := viewScope{}.shell()
	if feature.Report != nil && (len(feature.Report.Fragments) > 0 || len(feature.Report.Children) > 0) {
		view.Report = makeSectionView(feature.Report, scope)
		if overview := feature.Overview(); overview != nil {
			view.Overview = makeFragmentView(overview, scope)
			if overview.Abstract != "" {
				view.Abstract = overview.Abstract
			}
			remaining := view.Report.FragmentViews[:0]
			for _, fragment := range view.Report.FragmentViews {
				if fragment.Target != overview.Target {
					remaining = append(remaining, fragment)
				}
			}
			view.Report.FragmentViews = remaining
		}
	}
	if feature.Design != nil && len(feature.Design.Children)+len(feature.Design.Fragments) > 0 {
		view.Design = makeSectionView(feature.Design, scope)
	}
	sagaID := graph.requirements.SagaID
	for _, story := range sortedStories(graph.requirements.Stories) {
		if story.Feature != id {
			continue
		}
		urn, _ := livingid.Story(sagaID, story.Identity.ID)
		row := featureStoryView{traceLink: graph.link(urn), Lifecycle: "unresolved"}
		if story.CurrentLifecycle != nil {
			row.Lifecycle = string(story.CurrentLifecycle.State)
		}
		view.Summary.Stories++
		if row.Lifecycle == string(requirements.StateAccepted) {
			view.Summary.Accepted++
		}
		design := len(graph.traceTo(urn).Design)
		if revision := story.CurrentRevision; revision != nil {
			for _, persona := range revision.Personas {
				row.Personas = append(row.Personas, graph.link(persona))
			}
			for _, criterion := range revision.AcceptanceCriteria {
				criterionURN, _ := livingid.Criterion(sagaID, story.Identity.ID, criterion.ID)
				trace := graph.traceTo(criterionURN)
				design += len(trace.Design)
				row.Criteria++
				if len(trace.Tests) > 0 {
					row.Tested++
				}
			}
		}
		row.Design = design
		if design > 0 {
			view.Summary.StoriesWithDesign++
		}
		view.Summary.Criteria += row.Criteria
		view.Summary.CriteriaWithTests += row.Tested
		view.Stories = append(view.Stories, row)
	}
	for _, testCase := range graph.quality.TestCases {
		if !graph.testInFeature(testCase, id) {
			continue
		}
		urn, _ := qualityid.TestCase(sagaID, testCase.Identity.ID)
		view.Tests = append(view.Tests, graph.link(urn))
	}
	view.Summary.TestCases = len(view.Tests)
	for _, deck := range feature.Decks {
		deckView := featureDeckView{Title: deck.Title, Role: deck.Role}
		for _, slide := range deck.Slides {
			deckView.Slides = append(deckView.Slides, graph.link(slide.Target))
			view.Summary.Slides++
			for _, item := range slide.Items {
				view.Summary.Items++
				// The narrative load marks code without reading it.
				if item.HasCode || len(item.Code) > 0 {
					view.Summary.ItemsWithCode++
				}
			}
		}
		view.Decks = append(view.Decks, deckView)
	}
	return view, nil
}

// ----- Test case -----

type testCasePageView struct {
	ID              string
	Target          string
	Title           string
	Feature         traceLink
	Lifecycle       string
	Automation      string
	Level           string
	Execution       []traceLink
	Implementations []traceLink
	CoverageKinds   []string
	Preconditions   []string
	Steps           []testStepView
	Definition      string
	ExpectedResult  string
	Conflict        bool
	Verifies        []traceLink
	Evidence        []testEvidenceView
}

type testStepView struct {
	quality.Step
	CriteriaLinks []traceLink
	EvidenceLinks []traceLink
}
type testEvidenceView struct {
	TemplateID string
	ID         string
	Role       string
	Note       string
	Steps      []traceLink
	Code       []*termCodeView
}

func (a *app) testCasePage(ctx context.Context, graph *appGraph, id string) (*testCasePageView, error) {
	testCase := graph.findTestCase(id)
	if testCase == nil {
		return nil, errAppPageNotFound
	}
	urn, _ := qualityid.TestCase(graph.requirements.SagaID, id)
	view := &testCasePageView{ID: id, Target: urn, Title: id, Lifecycle: "unresolved",
		Conflict: testCase.RevisionConflict() || testCase.LifecycleConflict()}

	if testCase.CurrentLifecycle != nil {
		view.Lifecycle = string(testCase.CurrentLifecycle.State)
	}
	if revision := testCase.CurrentRevision; revision != nil {
		view.Title, view.Automation = revision.Title, string(revision.Automation)

		for _, kind := range revision.CoverageKinds {
			view.CoverageKinds = append(view.CoverageKinds, string(kind))
		}
		view.Preconditions, view.ExpectedResult = revision.Preconditions, revision.ExpectedResult
		for _, step := range revision.Steps {
			row := testStepView{Step: step}
			for _, criterion := range step.Criteria {
				link := graph.link(criterion)
				link.Preview = true
				link.Note = "Missing case-level verifies mapping"
				for _, relation := range graph.outgoing(urn) {
					if relation.Type == requirements.RelationVerifies && relation.To == criterion {
						link.Note = ""
						if relation.Stale {
							link.Note = "Stale mapping: " + strings.Join(relation.StaleReasons, "; ")
						}
					}
				}
				row.CriteriaLinks = append(row.CriteriaLinks, link)
			}
			view.Steps = append(view.Steps, row)
		}
	}
	for _, bank := range graph.quality.Banks {
		for _, test := range bank.Tests {
			for _, m := range test.Cases {
				if m.TestCase == urn {
					link := traceLink{Title: test.Title + " · " + test.Level + " · " + bank.Platform, Href: "/quality/banks/" + bank.ID + "#test-" + test.ID, Target: quality.AutomatedTestTarget(graph.quality.SagaID, bank.ID, test.ID), Note: "Exact case pin: " + m.TestRevision}
					view.Implementations = append(view.Implementations, graph.qualityMappingLink(link, m))
				}
			}
		}
	}
	for _, e := range graph.quality.Executions {
		currency := a.executionCurrency(ctx, graph, e)
		for _, b := range e.Blocks {
			for _, m := range b.Tests {
				if m.TestCase != urn {
					continue
				}
				note := "Current execution mapping"
				if why := currency[b.ID][urn]; len(why) > 0 {
					note = "Stale execution mapping: " + strings.Join(why, "; ")
				}
				link := traceLink{Title: e.Title + " / " + b.ID, Href: executionDocumentHref(e) + "#" + b.ID, Target: e.Target(graph.quality.SagaID), Note: note}
				view.Execution = append(view.Execution, graph.qualityMappingLink(link, m))
			}
		}
	}
	view.Definition = strings.ReplaceAll(quality.DefinitionStage(*testCase), "_", " ")
	if len(view.Implementations) > 0 {
		view.Definition = "bank implementations linked; inspect each bank for exact source and mapping currency"
	}
	for _, relation := range graph.outgoing(urn) {
		if relation.Type != requirements.RelationVerifies {
			continue
		}
		link := graph.link(relation.To)
		link.Preview = true
		link.Rationale, link.Relation = relation.Rationale, string(relation.Type)
		if relation.Stale {
			link.Note = "Stale mapping: " + strings.Join(relation.StaleReasons, "; ")
		}
		view.Verifies = append(view.Verifies, link)
	}
	for _, evidence := range testCase.Evidence {
		// Superseded evidence is history; the heads are what the test
		// case points at now.
		evidenceURN, _ := qualityid.Evidence(graph.requirements.SagaID, id, evidence.ID)
		if len(testCase.EvidenceHeads) > 0 && !contains(testCase.EvidenceHeads, evidenceURN) {
			continue
		}
		if evidence.Role == quality.EvidenceExecutionArtifact {
			continue
		}
		row := testEvidenceView{ID: evidence.ID, TemplateID: "test-evidence-" + id + "-" + evidence.ID, Role: strings.ReplaceAll(string(evidence.Role), "_", " "),
			Code: a.referenceCode(ctx, evidence.Code, "test case"), Note: strings.Join(evidence.StaleReasons, "; ")}
		for _, code := range row.Code {
			if !view.Conflict && len(view.Implementations) == 0 && (code.Stale || code.Integrity == "unavailable") {
				view.Definition = "stale evidence"
			}
		}
		for _, stepID := range evidence.Steps {
			stepLink := traceLink{Title: "Step " + stepID, Note: "Only present in the pinned historical revision"}
			for _, step := range view.Steps {
				if step.ID == stepID {
					stepLink.Href, stepLink.Note = "#step-"+stepID, ""
				}
			}
			row.Steps = append(row.Steps, stepLink)
			for i := range view.Steps {
				if view.Steps[i].ID == stepID {
					view.Steps[i].EvidenceLinks = append(view.Steps[i].EvidenceLinks, traceLink{Title: row.Role, Href: "#evidence-" + evidence.ID, CodeTemplate: row.TemplateID, Target: evidenceURN, Note: row.Note})
				}
			}
		}
		view.Evidence = append(view.Evidence, row)
	}
	return view, nil
}

// testCaseNav lists one feature's test cases for Quality > Test Cases.
func testCaseNav(document quality.Document, feature string) []*navNodeView {
	var nodes []*navNodeView
	for _, testCase := range document.TestCases {
		if feature != "" && testCase.Feature != feature {
			continue
		}
		urn, _ := qualityid.TestCase(document.SagaID, testCase.Identity.ID)
		title := testCase.Identity.ID
		if testCase.CurrentRevision != nil && strings.TrimSpace(testCase.CurrentRevision.Title) != "" {
			title = testCase.CurrentRevision.Title
		}
		node := &navNodeView{Title: title, Href: testCaseHref(testCase.Identity.ID), NodeID: "nav-" + domID(urn), Icon: "quality"}
		if testCase.CurrentLifecycle != nil && testCase.CurrentLifecycle.State != quality.StateActive {
			node.Note = string(testCase.CurrentLifecycle.State)
		}
		nodes = append(nodes, node)
	}
	return nodes
}

// decorateRequirements adds the links a story page shows: the story's feature,
// personas, and citations, and what links to it and to each criterion.
func (graph *appGraph) decorateRequirements(page *requirementsPageView) {
	for _, view := range page.Stories {
		if view.Feature != "" {
			view.FeatureLink = graph.link(applayout.FeatureURN(graph.requirements.SagaID, view.Feature))
		}
	}
	if page.Overview {
		for _, feature := range graph.requirements.Features {
			group := requirementGroupView{Feature: graph.link(applayout.FeatureURN(graph.requirements.SagaID, feature.ID)), Description: feature.Description}
			for _, story := range page.Stories {
				if story.Feature == feature.ID {
					group.Stories = append(group.Stories, story)
				}
			}
			if len(group.Stories) > 0 {
				page.Groups = append(page.Groups, group)
			}
		}
	}
	view := page.Story
	if view == nil {
		return
	}
	if story := graph.requirements.FindStory(view.ID); story != nil && story.CurrentRevision != nil {
		for _, persona := range story.CurrentRevision.Personas {
			view.Personas = append(view.Personas, graph.link(persona))
		}
		for _, cited := range story.CurrentRevision.Citations {
			view.Citations = append(view.Citations, graph.citation(cited))
		}
	}
	view.Trace = graph.traceTo(view.Target)
	if view.Historical != nil {
		view.Historical.Replacements = graph.currentRequirementReplacements(view.Target)
	}
	for _, criterion := range view.Criteria {
		criterion.Trace = graph.traceTo(criterion.Target)
		if criterion.Historical != nil {
			criterion.Historical.Replacements = graph.currentRequirementReplacements(criterion.Target)
		}
	}
}

func (graph *appGraph) citation(urn string) citationView {
	view := citationView{Title: urn, Reference: urn}
	for _, citation := range graph.requirements.Citations {
		target, _ := livingid.Citation(graph.requirements.SagaID, citation.ID)
		if target != urn {
			continue
		}
		view = citationView{Title: citation.Title, Kind: strings.ReplaceAll(string(citation.Kind), "_", " "), Reference: citation.Reference}
		if strings.HasPrefix(citation.Reference, "https://") || strings.HasPrefix(citation.Reference, "http://") {
			view.Href = citation.Reference
		}
	}
	return view
}

// newIndexedAppGraph keeps the renderer's existing domain projections while
// taking relationship adjacency/currency directly from compiled indexes.
func newIndexedAppGraph(document *saga.Saga, records requirements.Document, tests quality.Document, view compiledsaga.View) *appGraph {
	if view == nil {
		return newAppGraph(document, records, tests)
	}
	return &appGraph{document: document, requirements: records, quality: tests, locations: indexManifestTargets(document), targetFeature: featureTargets(document), readView: view}
}
func (graph *appGraph) related(target string, incoming bool) []requirements.Relation {
	defer runtime.KeepAlive(graph)
	if graph.readView == nil {
		if incoming {
			return graph.inbound[target]
		}
		return graph.outbound[target]
	}
	edges, err := graph.readView.Relationships("$render-node/"+target, incoming, "")
	if err != nil {
		return nil
	}
	rows := []requirements.Relation{}
	for _, edge := range edges {
		if !strings.HasPrefix(edge.Type, "render/") {
			continue
		}
		var row requirements.Relation
		if compiledsaga.UnmarshalRecord(edge.Data, &row) != nil {
			return nil
		}
		rows = append(rows, row)
	}
	// Render traces retain the authored relation-ID order.
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}
func (graph *appGraph) incoming(target string) []requirements.Relation {
	return graph.related(target, true)
}
func (graph *appGraph) outgoing(target string) []requirements.Relation {
	return graph.related(target, false)
}
