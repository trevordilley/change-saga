package reviewapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/inventoryview"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

type targetEntry struct {
	node     Node
	children []string
	diffs    []saga.CodeFile
	fragment *saga.Fragment
	landmark *saga.Landmark
}

type selectorEntry struct {
	selector  ResolvedSelector
	stale     *StaleSelector
	reference int
}

// selectorKey is the identity coverage assigns to one persisted code reference:
// the owning target, its evidence file, and the 1-based position of the
// reference within that file.
type selectorKey struct {
	target       string
	evidenceFile string
	reference    int
}

type fragmentValue struct {
	data   []byte
	assets []AssetSummary
}

type session struct {
	snapshot        string
	document        *saga.Saga
	changes         gitdiff.ChangeSet
	report          coverage.Report
	targets         map[string]*targetEntry
	selectors       map[string][]selectorEntry
	selectorsByAtom map[string][]DiffOwner
	fragments       map[string]fragmentValue
	sourceDir       string
	summaryOnly     bool
	// indexingReview is set while a review deck is indexed, whose code
	// references are not documentation diff selectors.
	indexingReview bool
	directCurrent  map[string]int
	directStale    map[string]int
	// termCode is every current term reference viewed at the base and the
	// head, so a changed line reaches the terms that name it.
	termCode []termLocation
}

// termLocation is one term's code reference where it lies at one commit.
type termLocation struct {
	term     string
	location coderef.Location
}

func Open(ctx context.Context, options OpenOptions) (Session, error) {
	if strings.TrimSpace(options.SagaRoot) == "" {
		return nil, invalidArgument("saga_root is required")
	}
	absRoot, err := filepath.Abs(options.SagaRoot)
	if err != nil {
		return nil, invalidArgument("saga_root could not be resolved")
	}
	resolvedRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, notFound("saga", filepath.Base(filepath.Clean(options.SagaRoot)))
		}
		return nil, newError(CodeInvalidSaga, "the saga root could not be resolved safely", false, nil, err)
	}
	document, validation, err := saga.Load(resolvedRoot)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, notFound("saga", filepath.Base(filepath.Clean(options.SagaRoot)))
		}
		return nil, newError(CodeInvalidSaga, "the saga could not be loaded", false, nil, err)
	}
	if !validation.Valid {
		return nil, newError(CodeInvalidSaga, "the saga is invalid", false, map[string]any{"issues": sanitizeIssues(validation.Issues)}, nil)
	}
	sourceDir := options.SourceDir
	if strings.TrimSpace(sourceDir) == "" {
		sourceDir = document.Root
	}
	changes, err := gitdiff.ReadRange(ctx, sourceDir, document.Manifest.Source.Repository, options.Range, gitdiff.ReadOptions{})
	if err != nil {
		return nil, newError(CodeSourceUnavailable, "the source comparison is unavailable", true, nil, err)
	}
	resolver, err := coderesolve.New(ctx, sourceDir)
	if err != nil {
		return nil, newError(CodeSourceUnavailable, "the source repository is unavailable", true, nil, err)
	}
	defer resolver.Close()
	// Eligible Item selections inherit their selected lines, labeled as such.
	// An unreadable inventory inherits nothing; it never widens coverage.
	var inherited []coverage.InheritedReference
	if inventory, err := requirements.LoadInventory(document.Root, document.Manifest.ID); err == nil {
		inherited, _ = inventoryview.InheritedReferences(ctx, document, &inventory, changes.HeadOID, resolver)
	}
	var report coverage.Report
	if options.SummaryOnly {
		report = coverage.EvaluateSummaryInherited(ctx, document, inherited, validation, changes, resolver)
	} else {
		report = coverage.EvaluateInherited(ctx, document, inherited, validation, changes, resolver)
	}
	snapshot, err := buildSnapshot(ctx, document.Root, changes)
	if err != nil {
		return nil, newError(CodeInternal, "the session snapshot could not be created", false, nil, err)
	}
	if options.SummaryOnly {
		// The aggregate report and snapshot have consumed the atom data. Keeping
		// it cannot serve either operation
		// allowed to use this session mode.
		changes.Atoms = nil
		changes.SagaChanges = nil
		changes.DisplayLines = nil
	}
	s := &session{
		snapshot: snapshot, document: document, changes: changes, report: report,
		targets: map[string]*targetEntry{}, selectors: map[string][]selectorEntry{},
		selectorsByAtom: make(map[string][]DiffOwner, len(report.Ownership)), sourceDir: sourceDir,
		fragments:   map[string]fragmentValue{},
		summaryOnly: options.SummaryOnly, directCurrent: map[string]int{}, directStale: map[string]int{},
	}
	if !options.SummaryOnly {
		s.termCode = termLocations(ctx, document, changes, resolver)
	}
	if err := s.build(ctx, resolver); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *session) Snapshot() string { return s.snapshot }

func (s *session) build(ctx context.Context, resolver coverage.Resolver) error {
	s.indexSection(s.document.Section, "")
	s.indexWorkKindHierarchy()
	s.indexReviews()
	if s.summaryOnly {
		for _, target := range s.report.Targets {
			s.directCurrent[target.Target] = target.Covered
		}
		for _, stale := range s.report.StaleReferences {
			s.directStale[stale.Assignment.Target]++
		}
		s.report.StaleReferences = nil
		s.report.Targets = nil
		s.report.SagaChanges = nil
		return nil
	}
	// coverage.Report.Ownership is the single selector-resolution index. Both
	// traversal directions below are projections of it, so they cannot drift
	// from coverage's overlap and stale decisions.
	s.linkOwnership()
	s.resolveStaleSelectors()
	s.sortAtomOwners()
	return nil
}

// sortAtomOwners gives every atom a deterministic owner order. The slices are
// sorted in place, so the map is read once per atom rather than once per
// comparison.
func (s *session) sortAtomOwners() {
	for _, owners := range s.selectorsByAtom {
		sort.SliceStable(owners, func(i, j int) bool {
			left, right := &owners[i], &owners[j]
			if left.Target != right.Target {
				return left.Target < right.Target
			}
			if left.EvidenceFile != right.EvidenceFile {
				return left.EvidenceFile < right.EvidenceFile
			}
			return left.Reference < right.Reference
		})
	}
}

// selectorIndex maps every persisted diff reference to its stored entry so that
// a coverage assignment resolves in constant time. It must be built after
// indexSection has finished appending to s.selectors: the entries are addressed
// by pointer, and a later append would move them.
func (s *session) selectorIndex() map[selectorKey]*selectorEntry {
	total := 0
	for _, entries := range s.selectors {
		total += len(entries)
	}
	index := make(map[selectorKey]*selectorEntry, total)
	for target, entries := range s.selectors {
		for i := range entries {
			key := selectorKey{target: target, evidenceFile: entries[i].selector.EvidenceFile, reference: entries[i].reference}
			// Two evidence files under one target can normalize to the same path.
			// The scan this index replaced stopped at the first such entry, so
			// duplicate identities keep resolving to the first one.
			if _, taken := index[key]; !taken {
				index[key] = &entries[i]
			}
		}
	}
	return index
}

// linkOwnership projects coverage ownership onto both traversal directions:
// selector to atoms, and atom to owning selectors.
func (s *session) linkOwnership() {
	index := s.selectorIndex()
	// Coverage repeats one raw evidence path across every atom that diff file
	// owns, so each distinct path is normalized once. There is one key per stored
	// diff file rather than per selector, so this stays small and is left unsized.
	normalized := map[string]string{}
	for i := range s.changes.Atoms {
		atom := &s.changes.Atoms[i]
		for _, assignment := range s.report.Ownership[atom.Key] {
			evidenceFile, known := normalized[assignment.EvidenceFile]
			if !known {
				evidenceFile = cleanDiagnosticPath(assignment.EvidenceFile)
				normalized[assignment.EvidenceFile] = evidenceFile
			}
			entry := index[selectorKey{target: assignment.Target, evidenceFile: evidenceFile, reference: assignment.Reference}]
			if entry == nil {
				continue
			}
			entry.selector.Atoms = append(entry.selector.Atoms, *atom)
			s.selectorsByAtom[atom.Key] = append(s.selectorsByAtom[atom.Key], DiffOwner{
				Target: assignment.Target, Reference: entry.selector.Reference.Location().String(), Note: entry.selector.Reference.Note, EvidenceFile: entry.selector.EvidenceFile,
			})
		}
	}
}

// resolveStaleSelectors marks every reference coverage reported stale, with
// coverage's reason. Every other reference is current, including one that
// holds no changed atom because it explains unchanged code.
func (s *session) resolveStaleSelectors() {
	reasons := make(map[selectorKey]string, len(s.report.StaleReferences))
	for i := range s.report.StaleReferences {
		stale := &s.report.StaleReferences[i]
		key := selectorKey{target: stale.Assignment.Target, evidenceFile: cleanDiagnosticPath(stale.Assignment.EvidenceFile), reference: stale.Assignment.Reference}
		if _, taken := reasons[key]; !taken {
			reasons[key] = stale.Reason
		}
	}
	for target, entries := range s.selectors {
		for i := range entries {
			entry := &entries[i]
			reason, stale := reasons[selectorKey{target: target, evidenceFile: entry.selector.EvidenceFile, reference: entry.reference}]
			if !stale {
				entry.selector.Status = "current"
				continue
			}
			entry.selector.Status = "stale"
			entry.stale = &StaleSelector{Reference: entry.selector.Reference, Target: target, EvidenceFile: entry.selector.EvidenceFile, Reason: reason}
		}
	}
}

// indexReviews makes every review navigable beneath the Saga's root: the
// review, its deck, its slides, and their Items. A review is not
// documentation, so its Items' code references are not indexed as diff
// selectors; review list reports the review's own coverage.
func (s *session) indexReviews() {
	root := s.targets[s.document.Section.Target]
	for _, review := range s.document.Reviews {
		if review.Deck == nil || s.targets[review.Target] != nil {
			continue
		}
		deck := saga.ProjectDeck(review.Deck)
		s.indexingReview = true
		s.indexSection(deck, review.Target)
		s.indexingReview = false
		s.targets[deck.Target].node.Kind = "review-deck"
		s.targets[review.Target] = &targetEntry{
			node:     Node{Kind: "review", Target: review.Target, Parent: s.document.Section.Target, ID: review.ID, Title: review.Title, HasChildren: true},
			children: []string{deck.Target},
		}
		if root != nil {
			root.children = append(root.children, review.Target)
			root.node.HasChildren = true
		}
	}
}

func (s *session) indexWorkKindHierarchy() {
	w := s.document.WaysOfWorking
	if w == nil || w.Standards == nil {
		return
	}
	parent := s.targets[w.Standards.Target]
	root := s.targets[s.document.Section.Target]
	var children []string
	for _, fragment := range w.WorkKinds {
		entry := s.targets[fragment.Target]
		entry.node.Parent = parent.node.Target
		children = append(children, fragment.Target)
		for i, target := range root.children {
			if target == fragment.Target {
				root.children = append(root.children[:i], root.children[i+1:]...)
				break
			}
		}
	}
	parent.children = append(children, parent.children...)
	parent.node.HasChildren = len(parent.children) > 0
}

func (s *session) indexSection(section *saga.Section, parent string) {
	entry := &targetEntry{
		node:  Node{Kind: section.Kind, Target: section.Target, Parent: parent, ID: section.ID, Title: section.Title, Order: section.Order},
		diffs: section.Code,
	}
	s.targets[section.Target] = entry
	if !s.summaryOnly && !s.indexingReview {
		s.indexDiffs(section.Target, section.Code)
	}
	for _, fragment := range section.Fragments {
		fragmentKind := "fragment"
		if fragment.SlideMeta != nil {
			fragmentKind = "slide"
		}
		fragmentEntry := &targetEntry{
			node:  Node{Kind: fragmentKind, Target: fragment.Target, Parent: section.Target, ID: fragment.ID, Title: fragment.Title, Order: fragment.Order, MediaType: fragment.MediaType},
			diffs: fragment.Code, fragment: fragment,
		}
		if fragmentEntry.node.Title == "" {
			fragmentEntry.node.Title = fragment.ID
		}
		if data, err := readContainedFile(fragment.Directory, fragment.Entrypoint); err == nil {
			fragmentEntry.node.Bytes = int64(len(data))
			if !s.summaryOnly {
				assets, _ := listAssets(fragment)
				s.fragments[fragment.Target] = fragmentValue{data: data, assets: assets}
			}
		}
		s.targets[fragment.Target] = fragmentEntry
		if !s.summaryOnly && !s.indexingReview {
			s.indexDiffs(fragment.Target, fragment.Code)
		}
		entry.children = append(entry.children, fragment.Target)
		for i := range fragment.Landmarks {
			landmark := &fragment.Landmarks[i]
			landmarkKind := "landmark"
			if fragment.SlideMeta != nil {
				landmarkKind = "item"
			}
			landmarkEntry := &targetEntry{node: Node{
				Kind: landmarkKind, Target: landmark.Target, Parent: fragment.Target, ID: landmark.ID, Title: landmark.Label,
				Description: landmark.Description, Selector: landmarkValue(landmark.Selector),
			}, diffs: landmark.Code, landmark: landmark}
			if landmark.ItemMeta != nil {
				landmarkEntry.node.ItemKind = landmark.ItemMeta.Kind
				landmarkEntry.node.About = landmark.ItemMeta.About
				landmarkEntry.node.Body = landmark.ItemMeta.Body
				landmarkEntry.node.Placement = landmark.ItemMeta.Placement
				landmarkEntry.node.Leader = landmark.ItemMeta.Leader
			}
			s.targets[landmark.Target] = landmarkEntry
			if !s.summaryOnly && !s.indexingReview {
				s.indexDiffs(landmark.Target, landmark.Code)
			}
			fragmentEntry.children = append(fragmentEntry.children, landmark.Target)
		}
		fragmentEntry.node.HasChildren = len(fragmentEntry.children) > 0
	}
	for _, child := range section.Children {
		s.indexSection(child, section.Target)
		entry.children = append(entry.children, child.Target)
	}
	sort.SliceStable(entry.children, func(i, j int) bool {
		left, right := s.targets[entry.children[i]].node, s.targets[entry.children[j]].node
		if left.Order != right.Order {
			return left.Order < right.Order
		}
		return left.Target < right.Target
	})
	entry.node.HasChildren = len(entry.children) > 0
}

func (s *session) indexDiffs(target string, files []saga.CodeFile) {
	for _, file := range files {
		for index, reference := range file.References {
			s.selectors[target] = append(s.selectors[target], selectorEntry{selector: ResolvedSelector{
				Reference: reference, Target: target, EvidenceFile: cleanDiagnosticPath(file.Path),
			}, reference: index + 1})
		}
	}
}

func (s *session) finishNode(target string, recursive bool) Node {
	entry := s.targets[target]
	node := entry.node
	if s.summaryOnly {
		node.Diffs.DirectCurrent = s.directCurrent[target]
		node.Diffs.DirectStale = s.directStale[target]
	} else {
		for _, selector := range s.selectors[target] {
			if selector.stale != nil {
				node.Diffs.DirectStale++
			} else {
				node.Diffs.DirectCurrent += len(selector.selector.Atoms)
			}
		}
	}
	node.Diffs.Current = node.Diffs.DirectCurrent
	node.Diffs.Stale = node.Diffs.DirectStale
	for _, child := range entry.children {
		childDiffs := s.finishNode(child, false).Diffs
		node.Diffs.DescendantCurrent += childDiffs.Current
		node.Diffs.DescendantStale += childDiffs.Stale
	}
	node.Diffs.Current += node.Diffs.DescendantCurrent
	node.Diffs.Stale += node.Diffs.DescendantStale
	return node
}

func (s *session) Overview(ctx context.Context, query OverviewQuery) (Overview, error) {
	if err := ctx.Err(); err != nil {
		return Overview{}, err
	}
	if query.Deck != "" {
		if err := s.validateTargetArgument(query.Deck); err != nil {
			return Overview{}, err
		}
	}
	root := s.document.Section
	result := Overview{
		Saga:              SagaIdentity{ID: s.document.Manifest.ID, Title: s.document.Manifest.Title},
		Source:            SourceSnapshot{Mode: s.changes.Mode, Repository: s.changes.Repository, Base: s.changes.Base, Head: s.changes.Head, BaseOID: s.changes.BaseOID, HeadOID: s.changes.HeadOID},
		Root:              s.finishNode(root.Target, false),
		WaysOfWorking:     []Node{},
		DefinitionOfDone:  []Node{},
		OverviewFragments: []Node{},
		Chapters:          []ChapterSummary{},
		Coverage: CoverageSummary{Complete: s.report.Complete, Scope: "mapping_only", Total: s.report.Summary.Total, Covered: s.report.Summary.Covered,
			Uncovered: s.report.Summary.Uncovered, Overlapping: s.report.Summary.Overlapping, Stale: s.report.Summary.Stale},
	}
	processEssays := map[string]bool{}
	if w := s.document.WaysOfWorking; w != nil {
		for _, essay := range w.Essays() {
			processEssays[essay.Target] = true
		}
		for _, fragment := range w.WorkKinds {
			result.DefinitionOfDone = append(result.DefinitionOfDone, s.finishNode(fragment.Target, false))
		}
		if w.Standards != nil {
			result.WaysOfWorking = append(result.WaysOfWorking, s.finishNode(w.Standards.Target, false))
		}
		for _, deck := range w.Decks {
			result.WaysOfWorking = append(result.WaysOfWorking, s.finishNode(deck.Target, true))
		}
	}
	for _, fragment := range root.Fragments {
		if !processEssays[fragment.Target] {
			result.OverviewFragments = append(result.OverviewFragments, s.finishNode(fragment.Target, false))
		}
	}
	for _, child := range root.Children {
		if child.Kind != "chapter" && child.Kind != "deck" {
			continue
		}
		node := s.finishNode(child.Target, true)
		summary := ChapterSummary{Node: node, ChildCount: len(child.Children), FragmentCount: len(child.Fragments), OwnsCurrent: node.Diffs.Current > 0, OwnsStale: node.Diffs.Stale > 0}
		if child.Kind == "deck" {
			result.Decks = append(result.Decks, summary)
		} else {
			result.Chapters = append(result.Chapters, summary)
		}
	}
	// Review and onboarding decks are independent destinations, even when they
	// are outside the implementation hierarchy shown above.
	seen := map[string]bool{}
	for _, deck := range result.Decks {
		seen[deck.Target] = true
	}
	extra := s.document.DocumentationDecks()
	for _, review := range s.document.Reviews {
		if review.Deck != nil {
			extra = append(extra, review.Deck)
		}
	}
	for _, deck := range extra {
		if seen[deck.Target] {
			continue
		}
		node := s.finishNode(deck.Target, true)
		result.Decks = append(result.Decks, ChapterSummary{Node: node, FragmentCount: len(deck.Slides), OwnsCurrent: node.Diffs.Current > 0, OwnsStale: node.Diffs.Stale > 0})
	}
	if query.Deck != "" {
		for _, deck := range append(append([]*saga.Deck{}, s.document.Decks...), extra...) {
			if deck.Target != query.Deck {
				continue
			}
			for i := range result.Decks {
				if result.Decks[i].Target == query.Deck {
					report := deck.OverviewReport()
					result.Decks[i].Overview = &report
					return result, nil
				}
			}
		}
		return Overview{}, notFound("deck", query.Deck)
	}
	return result, nil
}

func (s *session) Children(ctx context.Context, query ChildrenQuery) (ChildrenPage, error) {
	if err := ctx.Err(); err != nil {
		return ChildrenPage{}, err
	}
	if err := s.validateTargetArgument(query.Parent); err != nil {
		return ChildrenPage{}, err
	}
	entry := s.targets[query.Parent]
	if entry == nil {
		return ChildrenPage{}, notFound("target", query.Parent)
	}
	start, end, page, err := s.page("children", query.Parent, query.Cursor, query.Limit, len(entry.children))
	if err != nil {
		return ChildrenPage{}, err
	}
	result := ChildrenPage{Parent: query.Parent, Children: []Node{}, Page: page}
	for _, target := range entry.children[start:end] {
		result.Children = append(result.Children, s.finishNode(target, false))
	}
	return result, nil
}

func (s *session) ReadFragment(ctx context.Context, query FragmentQuery) (FragmentContent, error) {
	if err := ctx.Err(); err != nil {
		return FragmentContent{}, err
	}
	if err := s.validateTargetArgument(query.Target); err != nil {
		return FragmentContent{}, err
	}
	entry := s.targets[query.Target]
	if entry == nil {
		return FragmentContent{}, notFound("fragment", query.Target)
	}
	if entry.fragment == nil {
		return FragmentContent{}, invalidArgument("target must identify a fragment")
	}
	if query.Offset < 0 {
		return FragmentContent{}, invalidArgument("offset must not be negative")
	}
	limit := query.Limit
	if limit == 0 {
		limit = DefaultFragmentLimit
	}
	if limit < 1 || limit > MaxFragmentLimit {
		return FragmentContent{}, invalidArgument(fmt.Sprintf("limit must be between 1 and %d", MaxFragmentLimit))
	}
	value, ok := s.fragments[query.Target]
	if !ok {
		return FragmentContent{}, newError(CodeUnsafePath, "the fragment entrypoint cannot be read safely", false, nil, nil)
	}
	if query.Offset > int64(len(value.data)) {
		return FragmentContent{}, invalidArgument("offset exceeds fragment size")
	}
	end := query.Offset + int64(limit)
	if end > int64(len(value.data)) {
		end = int64(len(value.data))
	}
	part := value.data[query.Offset:end]
	encoding := "base64"
	data := base64.StdEncoding.EncodeToString(part)
	if strings.HasPrefix(entry.fragment.MediaType, "text/") {
		if !utf8.Valid(value.data) {
			return FragmentContent{}, newError(CodeUnsupportedMedia, "text fragment content must be valid UTF-8", false, map[string]any{"media_type": entry.fragment.MediaType}, nil)
		}
		if query.Offset < int64(len(value.data)) && !utf8.RuneStart(value.data[query.Offset]) {
			return FragmentContent{}, invalidArgument("offset must be on a UTF-8 character boundary")
		}
		for end < int64(len(value.data)) && end > query.Offset && !utf8.RuneStart(value.data[end]) {
			end--
		}
		if end == query.Offset && end < int64(len(value.data)) {
			return FragmentContent{}, invalidArgument("limit is too small to contain the next UTF-8 character")
		}
		part = value.data[query.Offset:end]
		encoding, data = "utf-8", string(part)
	}
	digest := sha256.Sum256(value.data)
	chunk := FragmentChunk{Encoding: encoding, Data: data, Offset: query.Offset, Bytes: int64(len(value.data)), SHA256: "sha256:" + hex.EncodeToString(digest[:])}
	if end < int64(len(value.data)) {
		next := end
		chunk.NextOffset = &next
	}
	landmarks := []SemanticLandmark{}
	for _, child := range entry.children {
		landmark := s.targets[child]
		if landmark == nil || (landmark.node.Kind != "landmark" && landmark.node.Kind != "item") {
			continue
		}
		finished := s.finishNode(child, false)
		row := SemanticLandmark{
			Target: child, ID: finished.ID, Label: finished.Title, Description: finished.Description,
			Selector: finished.Selector, Diffs: finished.Diffs, Kind: finished.ItemKind, About: finished.About,
			Body: finished.Body, Placement: finished.Placement, Leader: finished.Leader,
		}
		if entry.fragment.SlideMeta != nil {
			if landmark.landmark.ItemMeta != nil {
				row.Documentation = landmark.landmark.ItemMeta.Documentation
			}
			row.Evidence = append([]saga.CodeFile{}, landmark.landmark.Code...)
			row.CriterionLinks = append([]saga.CriterionLink{}, landmark.landmark.CriterionLinks...)
		}
		landmarks = append(landmarks, row)
	}
	result := FragmentContent{Subtext: entry.fragment.Subtext, Abstract: entry.fragment.Abstract, Target: query.Target, ID: entry.fragment.ID, Title: entry.node.Title, MediaType: entry.fragment.MediaType, Content: chunk, Assets: append([]AssetSummary{}, value.assets...), Landmarks: landmarks}
	if entry.fragment.SlideMeta != nil {
		result.Intent = entry.fragment.SlideMeta.Intent
		result.Layout = entry.fragment.SlideMeta.Layout
		result.Section = entry.fragment.SlideMeta.Section
		result.Takeaway = entry.fragment.SlideMeta.Takeaway
		result.Front = append([]string(nil), entry.fragment.SlideMeta.Front...)
		result.ReadingOrder = append([]string(nil), entry.fragment.SlideMeta.ReadingOrder...)
		result.AuthoringSnapshot = entry.fragment.AuthoringSnapshot
		result.AuthoringHeads = append([]string(nil), entry.fragment.AuthoringHeads...)
		result.AuthoringConflict = entry.fragment.AuthoringConflict
	}
	return result, nil
}

func (s *session) FragmentDiffs(ctx context.Context, query FragmentDiffQuery) (FragmentDiffs, error) {
	if err := ctx.Err(); err != nil {
		return FragmentDiffs{}, err
	}
	if err := s.validateTargetArgument(query.Target); err != nil {
		return FragmentDiffs{}, err
	}
	if s.targets[query.Target] == nil {
		return FragmentDiffs{}, notFound("target", query.Target)
	}
	selectors := s.selectors[query.Target]
	start, end, page, err := s.page("fragment-diffs", query.Target, query.Cursor, query.Limit, len(selectors))
	if err != nil {
		return FragmentDiffs{}, err
	}
	result := FragmentDiffs{Target: query.Target, Selectors: []ResolvedSelector{}, Atoms: []gitdiff.Atom{}, Stale: []StaleSelector{}, Page: page}
	seen := map[string]bool{}
	for _, entry := range selectors[start:end] {
		result.Selectors = append(result.Selectors, entry.selector)
		if entry.stale != nil {
			result.Stale = append(result.Stale, *entry.stale)
		}
		for _, atom := range entry.selector.Atoms {
			if !seen[atom.Key] {
				result.Atoms = append(result.Atoms, atom)
				seen[atom.Key] = true
			}
		}
	}
	sortAtoms(result.Atoms)
	return result, nil
}

func (s *session) DiffOwners(ctx context.Context, query DiffOwnerQuery) (DiffOwnership, error) {
	if err := ctx.Err(); err != nil {
		return DiffOwnership{}, err
	}
	location, err := coderef.ParseLocation(query.Ref)
	if err != nil {
		return DiffOwnership{}, invalidArgument("ref must be a code location <commit>:<path>[#L<start>[-L<end>]]")
	}
	// Diff ownership is about a comparison's changed lines. Observing has
	// none, so say what to do instead of reporting the line missing.
	if s.changes.Mode == gitdiff.ModeObserve {
		return DiffOwnership{}, invalidArgument("diff-owners reads a comparison's changed lines; pass --against REV, or find what references any line with query traceability --ref or query terms --ref")
	}
	if location.Commit != s.changes.BaseOID && location.Commit != s.changes.HeadOID {
		return DiffOwnership{}, newError(CodeNotFound, "ref's commit is neither the comparison's base "+s.changes.BaseOID+" nor its head "+s.changes.HeadOID, false, map[string]any{"kind": "ref", "id": query.Ref}, nil)
	}
	var atoms []gitdiff.Atom
	for _, atom := range s.changes.Atoms {
		if location.Contains(s.changes.Location(atom)) {
			atoms = append(atoms, atom)
		}
	}
	if len(atoms) == 0 {
		return DiffOwnership{}, newError(CodeNotFound, "ref holds no line this comparison changed; find what references an unchanged line with query traceability --ref", false, map[string]any{"kind": "ref", "id": query.Ref}, nil)
	}
	sortAtoms(atoms)
	start, end, page, pageErr := s.page("diff-owners", query.Ref, query.Cursor, query.Limit, len(atoms))
	if pageErr != nil {
		return DiffOwnership{}, pageErr
	}
	kind := "line"
	if location.WholeFile() {
		kind = "file"
	}
	result := DiffOwnership{Ref: query.Ref, Kind: kind, Atoms: []OwnedAtom{}, Page: page}
	signals := s.mappingSignalIndex()
	for _, atom := range atoms[start:end] {
		owners := append([]DiffOwner{}, s.selectorsByAtom[atom.Key]...)
		for index := range owners {
			if signal, ok := signals[owners[index].Target+"\x00"+owners[index].EvidenceFile]; ok {
				copy := signal
				owners[index].Mapping = &copy
			}
		}
		owned := OwnedAtom{Atom: atom, Owners: owners, Terms: s.termsAt(s.changes.Location(atom))}
		result.Atoms = append(result.Atoms, owned)
	}
	return result, nil
}

func (s *session) Gaps(ctx context.Context, query GapQuery) (GapPage, error) {
	if err := ctx.Err(); err != nil {
		return GapPage{}, err
	}
	if query.Kind != "" && query.Kind != "uncovered" && query.Kind != "stale" && query.Kind != "overlap" {
		return GapPage{}, invalidArgument("kind must be uncovered, stale, or overlap")
	}
	var gaps []Gap
	if query.Kind == "" || query.Kind == "uncovered" {
		atoms := append([]gitdiff.Atom(nil), s.report.Uncovered...)
		sortAtoms(atoms)
		for _, atom := range atoms {
			gaps = append(gaps, Gap{Kind: "uncovered", Uncovered: &UncoveredGap{Atom: atom}})
		}
	}
	if query.Kind == "" || query.Kind == "stale" {
		var stale []StaleSelector
		for _, selectors := range s.selectors {
			for _, selector := range selectors {
				if selector.stale != nil {
					stale = append(stale, *selector.stale)
				}
			}
		}
		sort.SliceStable(stale, func(i, j int) bool {
			if stale[i].Target != stale[j].Target {
				return stale[i].Target < stale[j].Target
			}
			if stale[i].EvidenceFile != stale[j].EvidenceFile {
				return stale[i].EvidenceFile < stale[j].EvidenceFile
			}
			return stale[i].Reference.Key() < stale[j].Reference.Key()
		})
		for i := range stale {
			value := stale[i]
			gaps = append(gaps, Gap{Kind: "stale", Stale: &value})
		}
	}
	if query.Kind == "" || query.Kind == "overlap" {
		overlaps := append([]coverage.Overlap(nil), s.report.Overlaps...)
		sort.SliceStable(overlaps, func(i, j int) bool { return atomLess(overlaps[i].Atom, overlaps[j].Atom) })
		for _, overlap := range overlaps {
			owners := append([]DiffOwner(nil), s.selectorsByAtom[overlap.Atom.Key]...)
			gaps = append(gaps, Gap{Kind: "overlap", Overlap: &OverlapGap{Atom: overlap.Atom, Owners: owners}})
		}
	}
	start, end, page, err := s.page("gaps", query.Kind, query.Cursor, query.Limit, len(gaps))
	if err != nil {
		return GapPage{}, err
	}
	return GapPage{Gaps: append([]Gap{}, gaps[start:end]...), Page: page}, nil
}

func landmarkValue(value saga.LandmarkSelector) *LandmarkValue {
	return &LandmarkValue{Type: value.Type, ElementID: value.ElementID, HeadingID: value.HeadingID, Exact: value.Exact, Prefix: value.Prefix, Suffix: value.Suffix, X: value.X, Y: value.Y, Width: value.Width, Height: value.Height}
}

func cleanDiagnosticPath(value string) string {
	if value == "" || diagnosticPathIsAbs(value) {
		return ""
	}
	return filepath.ToSlash(filepath.Clean(value))
}

// Diagnostic paths can originate from a saga written on a different operating
// system than the reviewer. Redact every portable absolute form instead of
// relying only on the host-specific filepath.IsAbs interpretation.
func diagnosticPathIsAbs(value string) bool {
	if filepath.IsAbs(value) {
		return true
	}
	portable := strings.ReplaceAll(value, `\`, "/")
	if strings.HasPrefix(portable, "/") {
		return true
	}
	return len(portable) >= 3 && portable[1] == ':' && portable[2] == '/' &&
		((portable[0] >= 'a' && portable[0] <= 'z') || (portable[0] >= 'A' && portable[0] <= 'Z'))
}

func (s *session) validateTargetArgument(value string) error {
	if strings.TrimSpace(value) == "" || !strings.HasPrefix(value, "urn:change-saga:") {
		return invalidArgument("target must be a Change Saga target URN")
	}
	return nil
}

func sanitizeIssues(issues []saga.Issue) []saga.Issue {
	result := make([]saga.Issue, len(issues))
	copy(result, issues)
	for i := range result {
		result[i].Path = cleanDiagnosticPath(result[i].Path)
		if result[i].Path == "" {
			result[i].Path = "."
		}
	}
	return result
}

func atomFilePath(atom gitdiff.Atom) string {
	if atom.Event == "rename" && atom.NewPath != "" {
		return atom.NewPath
	}
	if atom.Path != "" {
		return atom.Path
	}
	if atom.NewPath != "" {
		return atom.NewPath
	}
	return atom.OldPath
}

func sortAtoms(atoms []gitdiff.Atom) {
	sort.SliceStable(atoms, func(i, j int) bool { return atomLess(atoms[i], atoms[j]) })
}

func atomLess(left, right gitdiff.Atom) bool {
	leftPath, rightPath := atomFilePath(left), atomFilePath(right)
	if leftPath != rightPath {
		return leftPath < rightPath
	}
	if left.Side != right.Side {
		return left.Side < right.Side
	}
	if left.Line != right.Line {
		return left.Line < right.Line
	}
	return left.Key < right.Key
}

func readContainedFile(root, name string) ([]byte, error) {
	rel := filepath.Clean(filepath.FromSlash(name))
	if rel == "." || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("unsafe relative path")
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	realPath, err := filepath.EvalSymlinks(filepath.Join(root, rel))
	if err != nil {
		return nil, err
	}
	contained, err := filepath.Rel(realRoot, realPath)
	if err != nil || contained == ".." || strings.HasPrefix(contained, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("path escapes fragment")
	}
	info, err := os.Stat(realPath)
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("fragment content must be a regular file")
	}
	return os.ReadFile(realPath)
}

func listAssets(fragment *saga.Fragment) ([]AssetSummary, error) {
	var assets []AssetSummary
	err := filepath.WalkDir(fragment.Directory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(fragment.Directory, path)
		if relErr != nil {
			return relErr
		}
		if rel == "." {
			return nil
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		for _, part := range parts {
			if strings.HasPrefix(part, "___") {
				if entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		if entry.Type()&os.ModeSymlink != 0 {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() || filepath.ToSlash(rel) == fragment.Entrypoint || filepath.Base(rel) == "fragment.json" {
			return nil
		}
		info, infoErr := entry.Info()
		if infoErr != nil || !info.Mode().IsRegular() {
			return infoErr
		}
		mediaType := assetMediaType(filepath.Ext(rel))
		assets = append(assets, AssetSummary{Name: filepath.ToSlash(rel), MediaType: mediaType, Bytes: info.Size()})
		return nil
	})
	sort.SliceStable(assets, func(i, j int) bool { return assets[i].Name < assets[j].Name })
	return assets, err
}

func assetMediaType(extension string) string {
	switch strings.ToLower(extension) {
	case ".md", ".markdown":
		return "text/markdown"
	case ".txt":
		return "text/plain"
	case ".html", ".htm":
		return "text/html"
	case ".css":
		return "text/css"
	case ".js", ".mjs":
		return "text/javascript"
	case ".json":
		return "application/json"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".avif":
		return "image/avif"
	case ".ico":
		return "image/x-icon"
	case ".pdf":
		return "application/pdf"
	default:
		return "application/octet-stream"
	}
}

// Snapshot identifies the Saga tree and the comparison a query read, the same
// value every query envelope carries, so an operation answered outside a
// session still reports it.
func Snapshot(ctx context.Context, root string, changes gitdiff.ChangeSet) (string, error) {
	return buildSnapshot(ctx, root, changes)
}

func buildSnapshot(ctx context.Context, root string, changes gitdiff.ChangeSet) (string, error) {
	hash := sha256.New()
	_, _ = fmt.Fprintf(hash, "change-saga-reviewapp-v1\x00%s\x00%s\x00", changes.BaseOID, changes.HeadOID)
	if output, err := gitexec.RepoOutput(ctx, root, "rev-parse", "--verify", "HEAD"); err == nil {
		_, _ = hash.Write(bytesTrimSpace(output))
		_, _ = hash.Write([]byte{0})
	}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if entry.IsDir() && entry.Name() == ".git" {
			return filepath.SkipDir
		}
		_, _ = hash.Write([]byte(filepath.ToSlash(rel)))
		_, _ = hash.Write([]byte{0})
		if entry.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			_, _ = hash.Write([]byte("symlink\x00" + target + "\x00"))
			return nil
		}
		if entry.IsDir() {
			_, _ = hash.Write([]byte("dir\x00"))
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			_, _ = hash.Write([]byte("special\x00"))
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		_, _ = hash.Write([]byte("file\x00"))
		_, _ = hash.Write(data)
		_, _ = hash.Write([]byte{0})
		return nil
	})
	if err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil)), nil
}

func bytesTrimSpace(value []byte) []byte { return []byte(strings.TrimSpace(string(value))) }

type cursorToken struct {
	Version   int    `json:"v"`
	Operation string `json:"op"`
	Key       string `json:"key"`
	Snapshot  string `json:"snapshot"`
	Offset    int    `json:"offset"`
	Checksum  string `json:"checksum"`
}

func cursorChecksum(token cursorToken) string {
	token.Checksum = ""
	data, _ := json.Marshal(token)
	digest := sha256.Sum256(append([]byte("change-saga-cursor-v1\x00"), data...))
	return hex.EncodeToString(digest[:])
}

func (s *session) page(operation, key, cursor string, limit, total int) (int, int, Page, error) {
	if limit == 0 {
		limit = DefaultPageLimit
	}
	if limit < 1 || limit > MaxPageLimit {
		return 0, 0, Page{}, invalidArgument(fmt.Sprintf("limit must be between 1 and %d", MaxPageLimit))
	}
	start := 0
	if cursor != "" {
		data, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil {
			return 0, 0, Page{}, invalidArgument("cursor is invalid")
		}
		var token cursorToken
		unmarshalErr := json.Unmarshal(data, &token)
		canonical, marshalErr := json.Marshal(token)
		if unmarshalErr != nil || marshalErr != nil || !bytes.Equal(data, canonical) || len(token.Checksum) != sha256.Size*2 ||
			subtle.ConstantTimeCompare([]byte(token.Checksum), []byte(cursorChecksum(token))) != 1 ||
			token.Version != 1 || token.Operation != operation || token.Key != key {
			return 0, 0, Page{}, invalidArgument("cursor does not apply to this query")
		}
		if token.Snapshot != s.snapshot {
			return 0, 0, Page{}, newError(CodeStaleSnapshot, "the cursor belongs to a different snapshot", true, map[string]any{"expected": token.Snapshot, "actual": s.snapshot}, nil)
		}
		if token.Offset < 0 || token.Offset > total {
			return 0, 0, Page{}, invalidArgument("cursor does not apply to this query")
		}
		start = token.Offset
	}
	end := start + limit
	if end > total {
		end = total
	}
	page := Page{Total: total, Returned: end - start, HasMore: end < total}
	if end < total {
		token := cursorToken{Version: 1, Operation: operation, Key: key, Snapshot: s.snapshot, Offset: end}
		token.Checksum = cursorChecksum(token)
		data, _ := json.Marshal(token)
		next := base64.RawURLEncoding.EncodeToString(data)
		page.NextCursor = &next
	}
	return start, end, page, nil
}

// termLocations resolves every current term reference at both sides of the
// comparison. A Saga whose living records cannot be loaded has no terms here;
// status reports why.
func termLocations(ctx context.Context, document *saga.Saga, changes gitdiff.ChangeSet, resolver coverage.Resolver) []termLocation {
	vocabulary, err := requirements.Load(document.Root, document.Manifest.ID)
	if err != nil {
		return nil
	}
	var result []termLocation
	for _, term := range vocabulary.Terms {
		if term.CurrentRevision == nil {
			continue
		}
		urn, _ := requirements.TermURN(document.Manifest.ID, term.Identity.ID)
		for _, reference := range term.CurrentRevision.Code {
			for _, commit := range uniqueCommits(changes.BaseOID, changes.HeadOID) {
				if at := resolver.Resolve(ctx, reference, commit); at.Current() {
					result = append(result, termLocation{term: urn, location: at.Location})
				}
			}
		}
	}
	return result
}

func uniqueCommits(base, head string) []string {
	if base == head || base == "" {
		return []string{head}
	}
	return []string{base, head}
}

// termsAt returns the terms whose code contains location, in URN order.
func (s *session) termsAt(location coderef.Location) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, value := range s.termCode {
		if !seen[value.term] && value.location.Contains(location) {
			seen[value.term] = true
			result = append(result, value.term)
		}
	}
	sort.Strings(result)
	return result
}
