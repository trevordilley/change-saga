package livingapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/compiledsaga"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/docmarkdown"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/livingid"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/readiness"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/reviewapp"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/semanticgraph"
	"path/filepath"
	"sort"
)

type compiledMeta struct {
	SagaID   string
	Features []applayout.Feature
	Adopted  bool
}
type compiledState struct {
	Saga         *saga.Saga
	Requirements requirements.Document
	Quality      quality.Document
	Currency     []requirements.RelationCurrency
	Exceptions   []coverage.Exception
	Pins         map[string]string
	Boards       []*saga.Item
}
type rowIndex struct {
	Target, ID, Feature, State, Kind, From, To string
	Stale                                      bool
}

type compiledSession struct {
	reader *compiledsaga.Reader
	shell  session
	meta   compiledMeta
	once   sync.Once
	legacy *session
	err    error
}

// Open compiles on a miss and otherwise opens only the immutable read image.
// Close releases its map; all returned query values own their bytes.
func Open(ctx context.Context, options OpenOptions) (ReadSession, error) {
	if strings.TrimSpace(options.SagaRoot) == "" {
		return nil, appError(CodeInvalidArgument, "saga_root is required", false, nil, nil)
	}
	inputs, err := compiledsaga.Identify(ctx, options.SagaRoot, options.Source)
	if err != nil {
		code := CodeInvalidSaga
		if os.IsNotExist(err) {
			code = CodeNotFound
		}
		return nil, appError(code, "the saga inputs could not be identified", false, nil, err)
	}
	inputs.Profile = compileProfile(options)
	cache, err := compiledsaga.DefaultCache()
	if err != nil {
		return nil, appError(CodeInternal, "the compiled cache could not be opened", false, nil, err)
	}
	r, err := cache.Open(ctx, inputs, func(ctx context.Context) (compiledsaga.Model, error) {
		ctx, end := gitexec.BeginSnapshot(ctx)
		defer end()
		authored, err := openAuthored(ctx, OpenOptions{SagaRoot: inputs.Root, Snapshot: inputSnapshot(inputs), Audit: options.Audit})
		if err != nil {
			return compiledsaga.Model{}, err
		}
		model, err := compileSession(authored.(*session))
		if err != nil {
			return model, err
		}
		if inputs.Source.Head != "" {
			if err := compileSource(ctx, authored.(*session), inputs.Source, &model); err != nil {
				return model, err
			}
		}
		if options.LegacySnapshot {
			base := inputs.Source.Base
			if base == "" {
				base = inputs.Source.Head
			}
			snapshot, err := reviewapp.Snapshot(ctx, inputs.Root, gitdiff.ChangeSet{BaseOID: base, HeadOID: inputs.Source.Head})
			if err != nil {
				return model, err
			}
			data, err := compiledsaga.MarshalRecord(snapshot)
			if err != nil {
				return model, err
			}
			model.Entities = append(model.Entities, compiledsaga.Entity{ID: "$legacy-snapshot", Kind: "snapshot", Data: data})
		}
		return model, nil
	})
	if err != nil {
		return nil, err
	}
	s := &compiledSession{reader: r}
	s.shell.snapshot = inputSnapshot(inputs)
	if options.Snapshot != "" {
		s.shell.snapshot = options.Snapshot
	}
	if err := readEntity(r, "$meta", &s.meta); err != nil {
		_ = r.Close()
		return nil, err
	}
	if options.LegacySnapshot && options.Snapshot == "" {
		if err := readEntity(r, "$legacy-snapshot", &s.shell.snapshot); err != nil {
			r.Close()
			return nil, err
		}
	}
	return s, nil
}
func inputSnapshot(inputs compiledsaga.Inputs) string {
	id := inputs.Digest()
	return "sha256:" + hex.EncodeToString(id[:])
}
func (s *session) Close() error             { return nil }
func (s *compiledSession) Close() error     { return s.reader.Close() }
func (s *compiledSession) Snapshot() string { return s.shell.snapshot }
func readEntity(r *compiledsaga.Reader, id string, target any) error {
	e, ok, err := r.Lookup(id)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: missing %s", compiledsaga.ErrInvalid, id)
	}
	return compiledsaga.UnmarshalRecord(e.Data, target)
}

// legacyState is a compatibility adapter for read surfaces that still need a
// complete domain projection. It decodes lazily from this immutable artifact,
// never from potentially changed authored files and never evaluates relations.
func (s *compiledSession) legacyState() (*session, error) {
	s.once.Do(func() {
		var state compiledState
		for _, part := range []struct {
			id    string
			value any
		}{{"saga", &state.Saga}, {"requirements", &state.Requirements}, {"quality", &state.Quality}, {"currency", &state.Currency}, {"exceptions", &state.Exceptions}, {"pins", &state.Pins}, {"boards", &state.Boards}} {
			if err := readEntity(s.reader, "$compat/"+part.id, part.value); err != nil {
				s.err = err
				return
			}
		}
		var private requirements.ReadState
		if err := readEntity(s.reader, "$private/requirements", &private); err != nil {
			s.err = err
			return
		}
		state.Requirements.RestoreReadState(private)
		state.Saga.RestoreReadTargets()
		s.legacy = &session{snapshot: s.shell.snapshot, saga: state.Saga, requirements: state.Requirements, quality: state.Quality, currency: state.Currency, exceptions: state.Exceptions, adopted: s.meta.Adopted, compiledPins: state.Pins, compiledBoards: state.Boards}
	})
	return s.legacy, s.err
}
func (s *compiledSession) Query(ctx context.Context, q Query) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if _, err := s.reader.Identity(); err != nil {
		return Result{}, err
	}
	if q.Filters.Feature != "" {
		id, ok := applayout.FeatureFromURN(s.meta.SagaID, q.Filters.Feature)
		if !ok {
			return Result{}, appError(CodeInvalidArgument, "feature must be an exact feature ID or canonical URN", false, nil, nil)
		}
		found := false
		known := []string{}
		for _, f := range s.meta.Features {
			known = append(known, f.ID)
			if f.ID == id {
				found = true
			}
		}
		if !found {
			return Result{}, appError(CodeNotFound, "feature was not found", false, map[string]any{"feature": id, "known": known}, nil)
		}
		q.Filters.Feature = id
	}
	if q.Filters.Ref == "" && q.Filters.Commit == "" {
		switch q.Operation {
		case "traceability":
			return s.indexedTrace(q)
		case "readiness":
			return s.indexedReadiness(q)
		}
	}
	if q.Operation == "relations" && (q.Filters.From != "" || q.Filters.To != "" || q.Filters.Kind != "") {
		return s.indexedRelations(q)
	}
	switch q.Operation {
	case "requirements", "personas", "relations", "citations":
		return s.queryRows(q)
	}
	legacy, err := s.legacyState()
	if err != nil {
		return Result{}, err
	}
	return legacy.Query(ctx, q)
}
func (s *compiledSession) queryRows(q Query) (Result, error) {
	first, last, err := s.reader.Range("$rows/" + q.Operation + "/")
	if err != nil {
		return Result{}, err
	}
	f := q.Filters
	var personaID string
	if q.Operation == "personas" && strings.TrimSpace(f.Persona) != "" {
		personaID, _, err = normalizeNamedRecord(s.meta.SagaID, "persona", strings.TrimSpace(f.Persona))
		if err != nil {
			return Result{}, err
		}
	}
	linked := map[string]bool{}
	if q.Operation == "citations" && f.Requirement != "" {
		urn := f.Requirement
		if livingid.ValidID(urn) {
			urn, _ = livingid.Story(s.meta.SagaID, urn)
		}
		var row Requirement
		if e, ok, eerr := s.reader.Lookup(urn); eerr != nil {
			return Result{}, eerr
		} else if ok && e.Kind == "requirement" {
			if err := compiledsaga.UnmarshalRecord(e.Data, &row); err != nil {
				return Result{}, err
			}
			if row.CurrentRevision != nil {
				for _, id := range row.CurrentRevision.Citations {
					linked[id] = true
				}
			}
		}
	}
	matches := func(h rowIndex) bool {
		switch q.Operation {
		case "requirements":
			return (f.Feature == "" || f.Feature == h.Feature) && resourceMatches(f.Requirement, h.ID, h.Target) && (f.Kind == "" || f.Kind == "story") && (f.State == "" || f.State == h.State)
		case "personas":
			return personaID == "" || personaID == h.ID
		case "citations":
			return resourceMatches(f.Citation, h.ID, h.Target) && (f.Requirement == "" || linked[h.Target])
		case "relations":
			return resourceMatches(f.Relation, h.ID, h.Target) && (f.Kind == "" || f.Kind == h.Kind) && (f.From == "" || f.From == h.From) && (f.To == "" || f.To == h.To) && (f.State == "" || f.State == h.State || f.State == "current" && h.State == "active" && !h.Stale)
		}
		return false
	}
	// The common unfiltered page uses the contiguous row range directly.
	all := false
	switch q.Operation {
	case "requirements":
		all = f.Feature == "" && f.Requirement == "" && f.State == "" && f.Kind == ""
	case "personas":
		all = personaID == ""
	case "relations":
		all = f.Relation == "" && f.Kind == "" && f.From == "" && f.To == "" && f.State == ""
	case "citations":
		all = f.Citation == "" && f.Requirement == ""
	}
	indices := []uint64{}
	if !all {
		for i := first; i < last; i++ {
			e, err := s.reader.EntityAt(i)
			if err != nil {
				return Result{}, err
			}
			var h rowIndex
			if err := compiledsaga.UnmarshalRecord(e.Data, &h); err != nil {
				return Result{}, err
			}
			if matches(h) {
				indices = append(indices, i)
			}
		}
	}
	total := len(indices)
	if all {
		total = int(last - first)
	}

	if q.Operation == "personas" && personaID != "" && len(indices) == 0 {
		return Result{}, appError(CodeNotFound, "persona was not found", false, map[string]any{"kind": "persona", "selector": strings.TrimSpace(f.Persona)}, nil)
	}
	start, end, page, err := s.shell.page(q.Operation, normalizedQueryKey(f), q.Cursor, q.Limit, total)
	if err != nil {
		return Result{}, err
	}
	reqs, personas, relations, citations := []Requirement{}, []PersonaRecord{}, []Relation{}, []Citation{}
	for at := start; at < end; at++ {
		i := first + uint64(at)
		if !all {
			i = indices[at]
		}
		idx, err := s.reader.EntityAt(i)
		if err != nil {
			return Result{}, err
		}
		var h rowIndex
		if err := compiledsaga.UnmarshalRecord(idx.Data, &h); err != nil {
			return Result{}, err
		}
		switch q.Operation {
		case "requirements":
			var row Requirement
			if err := readEntity(s.reader, h.Target, &row); err != nil {
				return Result{}, err
			}
			reqs = append(reqs, row)
		case "personas":
			var row PersonaRecord
			if err := readEntity(s.reader, h.Target, &row); err != nil {
				return Result{}, err
			}
			personas = append(personas, row)
		case "relations":
			var row Relation
			if err := readEntity(s.reader, h.Target, &row); err != nil {
				return Result{}, err
			}
			relations = append(relations, row)
		case "citations":
			var row Citation
			if err := readEntity(s.reader, h.Target, &row); err != nil {
				return Result{}, err
			}
			citations = append(citations, row)
		}
	}
	var data any
	switch q.Operation {
	case "requirements":
		data = RequirementPage{reqs}
	case "personas":
		data = PersonaPage{personas}
	case "relations":
		data = RelationPage{relations}
	case "citations":
		data = CitationPage{citations}
	}
	return Result{Data: data, Page: page}, nil
}

func compileSession(s *session) (compiledsaga.Model, error) {
	var model compiledsaga.Model
	boards, err := requirements.CurrentWhiteboardItems(s.saga.Root, s.saga.Manifest.ID)
	if err != nil {
		return model, err
	}
	if boards == nil {
		boards = []*saga.Item{}
	}
	s.compiledBoards = boards
	seen := map[string]bool{}
	positions := map[string]int{}
	add := func(id, kind string, value any) error {
		if seen[id] {
			at := positions[id]
			if model.Entities[at].Kind == "section" && kind != "section" {
				data, err := compiledsaga.MarshalRecord(value)
				if err != nil {
					return err
				}
				model.Entities[at].Kind = kind
				model.Entities[at].Data = data
			}
			return nil
		}
		data, err := compiledsaga.MarshalRecord(value)
		if err != nil {
			return err
		}
		seen[id] = true
		positions[id] = len(model.Entities)
		model.Entities = append(model.Entities, compiledsaga.Entity{ID: id, Kind: kind, Data: data})
		return nil
	}
	addRow := func(operation string, index int, h rowIndex) error {
		return add(fmt.Sprintf("$rows/%s/%010d", operation, index), "row-index", h)
	}
	for i, row := range s.requirementRows(Filters{}) {
		state := "conflicted"
		if row.CurrentLifecycle != nil {
			state = string(row.CurrentLifecycle.State)
		}
		if err := add(row.Requirement, "requirement", row); err != nil {
			return model, err
		}
		if err := addRow("requirements", i, rowIndex{Target: row.Requirement, ID: row.ID, Feature: row.Feature, State: state}); err != nil {
			return model, err
		}
		if row.CurrentRevision != nil {
			for _, c := range row.CurrentRevision.AcceptanceCriteria {
				id, _ := livingid.Criterion(s.requirements.SagaID, row.ID, c.ID)
				if err := add(id, "criterion", c); err != nil {
					return model, err
				}
				model.Edges = append(model.Edges, compiledsaga.Edge{From: row.Requirement, To: id, Type: "contains"})
			}
		}
	}
	personas, err := s.personaRows(Filters{})
	if err != nil {
		return model, err
	}
	for i, row := range personas {
		if err := add(row.Persona, "persona", row); err != nil {
			return model, err
		}
		if err := addRow("personas", i, rowIndex{Target: row.Persona, ID: row.ID, State: row.State}); err != nil {
			return model, err
		}
	}
	for i, row := range s.citationRows(Filters{}) {
		if err := add(row.URN, "citation", row); err != nil {
			return model, err
		}
		if err := addRow("citations", i, rowIndex{Target: row.URN, ID: row.ID}); err != nil {
			return model, err
		}
	}
	for i, row := range s.relationRows(Filters{}) {
		if err := add(row.URN, "relation", row); err != nil {
			return model, err
		}
		state := string(row.State)
		if row.Stale {
			state = "stale"
		}
		if err := addRow("relations", i, rowIndex{Target: row.URN, ID: row.ID, State: state, Kind: string(row.Type), From: row.From, To: row.To, Stale: row.Stale}); err != nil {
			return model, err
		}
		data, err := compiledsaga.MarshalRecord(row)
		if err != nil {
			return model, err
		}
		model.Edges = append(model.Edges, compiledsaga.Edge{From: row.From, To: row.To, Type: string(row.Type), Data: data})
	}
	// Technical/documentation containment and direct evidence share the same
	// graph tables. The existing loader and coverage walker own their meaning.
	var walkSection func(*saga.Section) error
	walkSection = func(section *saga.Section) error {
		if section == nil {
			return nil
		}
		copy := *section
		copy.Children = nil
		copy.Fragments = nil
		if err := add(section.Target, "section", copy); err != nil {
			return err
		}
		for _, child := range section.Children {
			model.Edges = append(model.Edges, compiledsaga.Edge{From: section.Target, To: child.Target, Type: "contains"})
			if err := walkSection(child); err != nil {
				return err
			}
		}
		for _, fragment := range section.Fragments {
			if err := add("$fragment/"+fragment.Target, "fragment-view", fragment); err != nil {
				return err
			}
			if fragment.Entrypoint != "" && !seen["$asset/"+fragment.Target] {
				body, err := os.ReadFile(filepath.Join(fragment.Directory, filepath.FromSlash(fragment.Entrypoint)))
				if err != nil {
					return err
				}
				seen["$asset/"+fragment.Target] = true
				positions["$asset/"+fragment.Target] = len(model.Entities)
				model.Entities = append(model.Entities, compiledsaga.Entity{ID: "$asset/" + fragment.Target, Kind: "asset", Data: body})
				if fragment.MediaType == "text/markdown" {
					model.Entities = append(model.Entities, compiledsaga.Entity{ID: "$html/" + fragment.Target, Kind: "rendered-markdown", Data: []byte(docmarkdown.Render(string(body), docmarkdown.DOMID(fragment.Target)))})
				}
			}
			if err := add(fragment.Target, "fragment", fragment); err != nil {
				return err
			}
			model.Edges = append(model.Edges, compiledsaga.Edge{From: section.Target, To: fragment.Target, Type: "contains"})
			for _, landmark := range fragment.Landmarks {
				if err := add(landmark.Target, "landmark", landmark); err != nil {
					return err
				}
				model.Edges = append(model.Edges, compiledsaga.Edge{From: fragment.Target, To: landmark.Target, Type: "contains"})
			}
		}
		return nil
	}
	if err := walkSection(s.saga.Section); err != nil {
		return model, err
	}
	if err := add(saga.SagaTarget(s.requirements.SagaID), "saga", s.saga.Manifest); err != nil {
		return model, err
	}
	for _, feature := range s.saga.Features {
		model.Edges = append(model.Edges, compiledsaga.Edge{From: saga.SagaTarget(s.requirements.SagaID), To: feature.Target, Type: "contains"})
		for _, part := range []*saga.Section{feature.Report, feature.Design} {
			if part != nil && part.Target == "" {
				copy := *part
				copy.Target = feature.Target
				part = &copy
			}
			if part != nil {
				if err := walkSection(part); err != nil {
					return model, err
				}
				if part.Target != feature.Target {
					model.Edges = append(model.Edges, compiledsaga.Edge{From: feature.Target, To: part.Target, Type: "contains"})
				}
			}
		}
		for _, deck := range feature.Decks {
			model.Edges = append(model.Edges, compiledsaga.Edge{From: feature.Target, To: deck.Target, Type: "contains"})
		}
		copy := *feature
		copy.Report = nil
		copy.Design = nil
		copy.Decks = nil
		if err := add(feature.Target, "feature", copy); err != nil {
			return model, err
		}
	}
	decks := s.saga.DocumentationDecks()
	for _, review := range s.saga.Reviews {
		if review.Deck != nil {
			decks = append(decks, review.Deck)
		}
	}
	for _, deck := range decks {
		copy := *deck
		copy.Slides = nil
		if err := add(deck.Target, "deck", copy); err != nil {
			return model, err
		}
		for _, slide := range deck.Slides {
			copy := *slide
			copy.Items = nil
			if err := add(slide.Target, "slide", copy); err != nil {
				return model, err
			}
			model.Edges = append(model.Edges, compiledsaga.Edge{From: deck.Target, To: slide.Target, Type: "contains"})
			for _, item := range slide.Items {
				if err := add(item.Target, "item", item); err != nil {
					return model, err
				}
				model.Edges = append(model.Edges, compiledsaga.Edge{From: slide.Target, To: item.Target, Type: "contains"})
				if item.Documentation != nil {
					model.Edges = append(model.Edges, compiledsaga.Edge{From: item.Target, To: item.Documentation.Target, Type: "documentation"})
				}
			}
		}
	}
	sourceCommits := map[string]bool{}
	var evidenceErr error
	coverage.WalkDocumentCode(s.saga, func(owner string, files []saga.CodeFile) {
		for _, file := range files {
			for ordinal, ref := range file.References {
				sourceCommits[ref.Commit] = true
				sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d\x00%s\x00%s", owner, file.Path, ordinal, ref.Key(), ref.Note)))
				id := "$evidence/" + hex.EncodeToString(sum[:])
				if err := add(id, "evidence", ref); err != nil {
					evidenceErr = err
				}
				model.Edges = append(model.Edges, compiledsaga.Edge{From: owner, To: id, Type: "evidence"})
				model.Locations = append(model.Locations, compiledsaga.Location{Path: ref.Path, Commit: ref.Commit, Start: uint32(ref.Start), End: uint32(ref.End), Owner: owner, Evidence: id})
			}
		}
	})
	if evidenceErr != nil {
		return model, evidenceErr
	}
	for _, review := range s.saga.Reviews {
		for _, revision := range []string{review.Base, review.Head} {
			if coderef.ValidCommit(revision) {
				sourceCommits[revision] = true
			}
		}
	}
	commits := make([]string, 0, len(sourceCommits))
	for commit := range sourceCommits {
		commits = append(commits, commit)
	}
	sort.Strings(commits)
	if err := add("$source-commits", "source-dependencies", commits); err != nil {
		return model, err
	}

	for _, claim := range s.saga.Claims {
		if err := add("urn:change-saga:"+s.requirements.SagaID+":claim:"+claim.ID, "claim", claim); err != nil {
			return model, err
		}
	}
	for _, v := range s.saga.Verifications {
		if err := add("urn:change-saga:"+s.requirements.SagaID+":verification:"+v.ID, "verification", v); err != nil {
			return model, err
		}
	}
	for _, tc := range s.quality.TestCases {
		if err := add("urn:change-saga:"+s.requirements.SagaID+":test-case:"+tc.Identity.ID, "test-case", tc); err != nil {
			return model, err
		}
	}
	for _, term := range s.requirements.Terms {
		id, _ := requirements.TermURN(s.requirements.SagaID, term.Identity.ID)
		if err := add(id, "term", term); err != nil {
			return model, err
		}
	}
	for id, digest := range s.designDigests {
		if seen[id] {
			continue
		}
		ref, err := livingid.Parse(id)
		if err != nil || ref.Kind != livingid.KindDesign {
			continue
		}
		target := ""
		switch ref.DesignKind {
		case livingid.DesignFragment:
			target = saga.FragmentTarget(ref.SagaID, ref.ID)
		case livingid.DesignChapter:
			target = saga.ChapterTarget(ref.SagaID, ref.ID)
		case livingid.DesignSection:
			target = saga.SectionTarget(ref.SagaID, ref.ID)
		case livingid.DesignLandmark:
			target = saga.LandmarkTarget(ref.SagaID, ref.ParentID, ref.ID)
		}
		if err := add(id, "design", struct{ Target, ContentDigest string }{target, digest}); err != nil {
			return model, err
		}
		if target != "" {
			model.Edges = append(model.Edges, compiledsaga.Edge{From: id, To: target, Type: "aliases"})
		}
	}
	// Unresolved or external endpoints remain explicit placeholders; compiling
	// an edge never invents an entity or marks an unresolved endpoint current.
	for _, edge := range model.Edges {
		for _, id := range []string{edge.From, edge.To} {
			if !seen[id] {
				if err := add(id, "unresolved", nil); err != nil {
					return model, err
				}
			}
		}
	}
	pins := map[string]string{}
	for _, row := range s.requirementRows(Filters{}) {
		if row.CurrentRevision != nil {
			pins[requirements.ContentPin(row.Requirement, row.CurrentRevision.ID)] = row.ContentDigest
		}
	}
	for _, row := range personas {
		if row.CurrentRevision != nil {
			pins[requirements.ContentPin(row.Persona, row.CurrentRevision.ID)] = row.ContentDigest
		}
	}
	for _, tc := range s.quality.TestCases {
		if tc.CurrentRevision != nil {
			target := "urn:change-saga:" + s.requirements.SagaID + ":test-case:" + tc.Identity.ID
			pins[requirements.ContentPin(target, tc.CurrentRevision.ID)] = s.currentContentPin(target, tc.CurrentRevision)
		}
	}
	if err := add("$meta", "metadata", compiledMeta{SagaID: s.requirements.SagaID, Features: s.requirements.Features, Adopted: s.adopted}); err != nil {
		return model, err
	}

	for _, part := range []struct {
		id    string
		value any
	}{{"saga", s.saga}, {"requirements", s.requirements}, {"quality", s.quality}, {"currency", s.currency}, {"exceptions", s.exceptions}, {"pins", pins}, {"boards", boards}, {"validation", s.validation}} {
		if err := add("$compat/"+part.id, "compatibility", part.value); err != nil {
			return model, err
		}
	}
	narrative, validation, err := saga.LoadNarrative(s.saga.Root)
	if err != nil {
		return model, err
	}
	if !validation.Valid {
		return model, fmt.Errorf("invalid narrative")
	}
	raw, err := requirements.Load(s.saga.Root, s.saga.Manifest.ID)
	if err != nil {
		return model, err
	}
	if err := add("$private/requirements", "read-state", s.requirements.ReadState()); err != nil {
		return model, err
	}
	if err := add("$render/narrative", "compatibility", narrative); err != nil {
		return model, err
	}
	if err := add("$render/requirements", "compatibility", raw); err != nil {
		return model, err
	}
	projected := raw
	projected.Relations = append([]requirements.Relation(nil), raw.Relations...)
	if err := semanticgraph.ProjectSlideCriterionLinksWith(narrative, &projected, func() ([]*saga.Item, error) { return boards, nil }); err != nil {
		return model, err
	}
	if err := add("$render/projected", "compatibility", projected); err != nil {
		return model, err
	}
	serverInputs := requirements.StaleInputs{}
	serverInputs.SetTestCaseHeads(raw.SagaID, revisionHeads(s.quality))
	evaluator := requirements.NewRelationEvaluator(projected)
	for _, relation := range projected.Relations {
		if relation.Type == requirements.RelationVerifies && strings.Contains(relation.From, ":test-case:") {
			currency := evaluator.Evaluate(relation, serverInputs)
			relation.Stale = !currency.Current()
			relation.StaleReasons = nil
			for _, reason := range currency.Reasons {
				relation.StaleReasons = append(relation.StaleReasons, reason.Message)
			}
		}
		if relation.State != requirements.RelationActive {
			continue
		}
		data, err := compiledsaga.MarshalRecord(relation)
		if err != nil {
			return model, err
		}
		model.Edges = append(model.Edges, compiledsaga.Edge{From: "$render-node/" + relation.From, To: "$render-node/" + relation.To, Type: "render/" + string(relation.Type), Data: data})
	}
	// Endpoints introduced by the renderer's compatibility projection use the
	// same explicit unresolved entities as the canonical relation projection.
	for _, edge := range model.Edges {
		for _, id := range []string{edge.From, edge.To} {
			if !seen[id] {
				if err := add(id, "unresolved", nil); err != nil {
					return model, err
				}
			}
		}
	}

	inputs, traces := s.criterionInputs(Filters{})
	projection := readiness.Evaluate(inputs)
	results := map[string]readiness.CriterionResult{}
	for _, r := range projection.Criteria {
		results[r.Criterion] = r
	}
	features := map[string]string{}
	for _, story := range s.requirements.Stories {
		urn, _ := livingid.Story(s.requirements.SagaID, story.Identity.ID)
		features[urn] = story.Feature
	}
	for i, trace := range traces {
		r := results[trace.Criterion]
		trace.Delivered = r.Delivered
		trace.Blockers = r.Blockers
		trace.Evidence = r.Evidence
		if err := add("$trace/"+trace.Criterion, "traceability", compiledCriterion{Trace: trace, Result: r}); err != nil {
			return model, err
		}
		if err := addRow("traceability", i, rowIndex{Target: trace.Criterion, ID: trace.Story[strings.LastIndex(trace.Story, ":")+1:], From: trace.Story, Feature: features[trace.Story], Kind: trace.Criterion[strings.LastIndex(trace.Criterion, ":")+1:]}); err != nil {
			return model, err
		}
	}
	if err := add("$unlinked", "unlinked-evidence", s.unlinkedReviewEvidence(Filters{})); err != nil {
		return model, err
	}
	return model, nil
}

// LoadCachedRecord consumes an already-compiled image without putting a bounded
// documentation shell onto the compiler's expensive path. A miss lets existing
// renderers retain their lazy authored loader. Full read sessions use Open.
func LoadCachedRecord(ctx context.Context, root, part string, target any) error {
	r, err := openCachedReader(ctx, root)
	if err != nil {
		return err
	}
	defer r.Close()
	id := "$render/" + part
	if part == "saga" || part == "quality" || part == "validation" {
		id = "$compat/" + part
	}
	if err := readEntity(r, id, target); err != nil {
		return err
	}
	if d, ok := target.(*requirements.Document); ok {
		var private requirements.ReadState
		if err := readEntity(r, "$private/requirements", &private); err != nil {
			return err
		}
		d.RestoreReadState(private)
	}
	if d, ok := target.(**saga.Saga); ok {
		(*d).RestoreReadTargets()
	}
	return nil
}

// ReadView exposes indexed navigation/evidence access without a compatibility
// projection. Its lifetime is owned by this session's Close.
func (s *compiledSession) ReadView() compiledsaga.View { return s.reader }

func CompiledInputs(ctx context.Context, options OpenOptions) (compiledsaga.Inputs, error) {
	inputs, err := compiledsaga.Identify(ctx, options.SagaRoot, options.Source)
	inputs.Profile = compileProfile(options)
	return inputs, err
}

func compileProfile(options OpenOptions) string {
	p := fmt.Sprintf("living-v1;audit=%t", options.Audit)
	if options.LegacySnapshot {
		p += ";legacy-snapshot=true"
	}
	return p
}

type CompiledFragment struct {
	Fragment   *saga.Fragment
	Body, HTML []byte
}

// LoadCachedFragment decodes exactly one fragment and copies its content from
// the image. Neither the complete narrative nor the semantic graph is restored.
func LoadCachedFragment(ctx context.Context, root, target string) (CompiledFragment, error) {
	r, err := openCachedReader(ctx, root)
	if err != nil {
		return CompiledFragment{}, err
	}
	defer r.Close()
	var value CompiledFragment
	if err := readEntity(r, "$fragment/"+target, &value.Fragment); err != nil {
		return value, err
	}
	body, ok, err := r.Lookup("$asset/" + target)
	if err != nil {
		return value, err
	}
	if !ok {
		return value, os.ErrNotExist
	}
	value.Body = body.Data
	if value.Fragment.MediaType == "text/markdown" {
		html, ok, err := r.Lookup("$html/" + target)
		if err != nil {
			return value, err
		}
		if !ok {
			return value, os.ErrNotExist
		}
		value.HTML = html.Data
	}
	return value, nil
}

// OpenCachedView provides the indexed read boundary without a compatibility
// materialization. The caller owns Close; a miss is os.ErrNotExist.
func OpenCachedView(ctx context.Context, root string) (compiledsaga.View, error) {
	r, err := openCachedReader(ctx, root)
	if err != nil {
		return nil, err
	}
	return r, nil
}
func openCachedReader(ctx context.Context, root string) (*compiledsaga.Reader, error) {
	cache, err := compiledsaga.DefaultCache()
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if !cache.HasSaga(abs) {
		return nil, os.ErrNotExist
	}
	inputs, err := CompiledInputs(ctx, OpenOptions{SagaRoot: abs})
	if err != nil {
		return nil, err
	}
	return cache.OpenExisting(inputs)
}
