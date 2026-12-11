package server

import (
	"bytes"
	"context"
	"encoding/gob"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/prepdiag"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/snapshotcache"
	"github.com/twentyideas/changesaga/internal/store"
	"github.com/twentyideas/changesaga/internal/theme"
)

// Private native input projections, not body artifacts or hosting receipts.
// Bump when their read-only projection/codec contract changes. Generations use
// the existing disposable snapshot store beneath the normal original owner.
const nativeAcquisitionVersion = 1

type nativeAcquisitionCacheKey struct{}
type nativeAcquisitionObserverKey struct{}

func observeNativeAcquisition(ctx context.Context, event string) {
	if observe, ok := ctx.Value(nativeAcquisitionObserverKey{}).(func(string)); ok {
		observe(event)
	}
}

type nativeInventoryIdentity struct {
	Kind, Target string
	Identity     requirements.RecordIdentity
	Revisions    []string
}

// This is ONLY shell/declaration metadata. No historical inventory readers,
// source handles, producer callbacks or extracted root paths are serialized.
// Gob preserves exported read projections (including json:"-" flags/heads);
// private current-format/write markers are deliberately not a writer API.
type nativeShellMetadata struct {
	Records         requirements.Document
	Quality         quality.Document
	Inventory       []nativeInventoryIdentity
	InventoryFormat int
	Metadata        requirements.WhiteboardMetadata
	Prototypes      prototypes.Document
	Theme           *theme.File
	Receipt         string
	Documents       []whiteboardDocumentView
	BoardIDs        []string
}

type nativeObservedFacts struct {
	Landing        ReviewLandingMetadata
	Checkpoints    map[string]*checkpointReviewView
	Plans          []PlanComparisonMetadata
	Related        map[string][]relatedReviewView
	RelatedPresent bool
	Reviews        int
	Newness        *technicalNewness
	NewnessBase    map[string]map[string]bool
}

type nativeAcquisitionData struct {
	Version  int
	Receipt  string
	Metadata []byte
	Facts    nativeObservedFacts
}

type nativeAcquisitionRecord struct {
	Checksum fragmentcache.OutputDigest
	Data     json.RawMessage
}

type nativeAcquisitionMemo struct {
	cache       *snapshotcache.Store
	key         snapshotcache.Key
	selected    SelectedSnapshot // borrowed only by this callback
	observation string
}

func lookupNativeAcquisition(ctx context.Context, selected SelectedSnapshot, doc *saga.Saga, landing ReviewLandingMetadata, merged map[string]bool, owner *app) (*nativeAcquisitionMemo, StaticCaptureFacts, bool, error) {
	cache, _ := ctx.Value(nativeAcquisitionCacheKey{}).(*fragmentcache.Store)
	if cache == nil {
		return nil, StaticCaptureFacts{}, false, nil
	}
	if err := selected.ValidateSourceInputs(ctx); err != nil {
		return nil, StaticCaptureFacts{}, false, err
	}
	observation, err := selectedNativeObservation(ctx, selected)
	if err != nil {
		return nil, StaticCaptureFacts{}, false, err
	}
	view := selected.View.Snapshot
	view.FactsReceipt = "" // before and after binding describe the same inputs
	encoded, err := json.Marshal(struct {
		Version     int
		View        fragmentcache.SnapshotContext
		Ranges      []CapturedRange
		Landing     ReviewLandingMetadata
		Observation string
	}{nativeAcquisitionVersion, view, selected.View.ReviewRanges, landing, observation})
	if err != nil {
		return nil, StaticCaptureFacts{}, false, err
	}
	// Ref/config and native landing reads are fresh. This is intentionally more
	// conservative than body keys; an irrelevant ref can miss without changing
	// any public fragment identity or weakening the strict observation guard.
	dir, err := store.EnsureDirWithin(cache.Root(), filepath.Join(cache.Root(), "native-acquisition"))
	if err != nil {
		return nil, StaticCaptureFacts{}, false, nil
	}
	derived, err := snapshotcache.Open(dir)
	if err != nil {
		return nil, StaticCaptureFacts{}, false, nil
	}
	m := &nativeAcquisitionMemo{cache: derived, key: snapshotcache.Key{Saga: selected.View.Owner.SagaRoot, Tree: fmt.Sprint(nativeAcquisitionVersion), Source: string(fragmentcache.DigestOutput(encoded))}, selected: selected, observation: observation}
	root, hit := derived.Lookup(m.key)
	if !hit {
		return m, StaticCaptureFacts{}, false, nil
	}
	var data nativeAcquisitionData
	if !readNativeInput(filepath.Join(root, "facts.json"), &data) || data.Version != nativeAcquisitionVersion {
		return m, StaticCaptureFacts{}, false, nil
	}
	var metadata nativeShellMetadata
	if gob.NewDecoder(bytes.NewReader(data.Metadata)).Decode(&metadata) != nil || metadata.Records.SagaID != doc.Manifest.ID || metadata.Quality.SagaID != doc.Manifest.ID {
		return m, StaticCaptureFacts{}, false, nil
	}
	// Rootless read projections never become the inputs of a Product/Technical
	// body owner. Those owners still capture current selected inputs normally.
	inventory := requirements.Inventory{SagaID: doc.Manifest.ID, Format: metadata.InventoryFormat}
	for _, row := range metadata.Inventory {
		r := requirements.TechnicalRecord{Kind: row.Kind, Target: row.Target, Identity: row.Identity}
		for _, id := range row.Revisions {
			r.Revisions = append(r.Revisions, requirements.TechnicalRevision{ID: id})
		}
		inventory.Records = append(inventory.Records, r)
	}
	shell := &staticExportShellOwner{owner: owner, selected: selected, document: doc, records: metadata.Records, tests: metadata.Quality, inventory: inventory, metadata: metadata.Metadata, prototypes: metadata.Prototypes, receipt: metadata.Receipt, merged: merged, theme: metadata.Theme, documents: metadata.Documents, boardIDs: metadata.BoardIDs, boards: map[string]*whiteboardView{}, boardVisual: map[string]bool{}, memo: m}
	values := data.Facts
	if values.Newness != nil {
		values.Newness.base = values.NewnessBase
	}
	var related *relatedReviewIndex
	if values.RelatedPresent {
		related = &relatedReviewIndex{byRecord: values.Related, Reviews: values.Reviews}
	}
	facts := StaticCaptureFacts{View: selected.View, Landing: landing, Checkpoints: values.Checkpoints, PlanComparisons: values.Plans, RelatedReviews: related, Newness: values.Newness, Shell: shell.capture, declarations: shell}
	receipt, err := selectedNativeFactsReceipt(selected, facts)
	if err != nil || receipt != data.Receipt {
		return m, StaticCaptureFacts{}, false, nil
	}
	current, err := selectedNativeObservation(ctx, selected)
	if err != nil {
		return nil, StaticCaptureFacts{}, false, err
	}
	if current != observation {
		return nil, StaticCaptureFacts{}, false, nil
	}
	prepdiag.Count(ctx, "native_facts_cache_hit", 1)
	observeNativeAcquisition(ctx, "reuse")
	return m, facts, true, nil
}

func detachedFeatures(features []applayout.Feature) []applayout.Feature {
	if features == nil {
		return nil
	}
	result := append([]applayout.Feature{}, features...)
	for i := range result {
		result[i].Dir = ""
	}
	return result
}

func (m *nativeAcquisitionMemo) save(ctx context.Context, facts StaticCaptureFacts) {
	if m == nil || ctx.Err() != nil || facts.declarations == nil || facts.RelatedReviews == nil || facts.RelatedReviews.incomplete || facts.Newness != nil && !facts.Newness.Known {
		return
	}
	s := facts.declarations
	meta := nativeShellMetadata{Records: s.records, Quality: s.tests, Metadata: s.metadata, Prototypes: s.prototypes, InventoryFormat: s.inventory.Format, Theme: s.theme, Receipt: s.receipt, Documents: s.documents, BoardIDs: s.boardIDs}
	meta.Records.Root, meta.Quality.Root, meta.Prototypes.Root = "", "", ""
	meta.Records.Features = detachedFeatures(meta.Records.Features)
	meta.Quality.Features = detachedFeatures(meta.Quality.Features)
	meta.Prototypes.Features = detachedFeatures(meta.Prototypes.Features)
	for _, record := range s.inventory.Records {
		row := nativeInventoryIdentity{Kind: record.Kind, Target: record.Target, Identity: record.Identity}
		for _, revision := range record.Revisions {
			row.Revisions = append(row.Revisions, revision.ID)
		}
		meta.Inventory = append(meta.Inventory, row)
	}
	var metadata bytes.Buffer
	if gob.NewEncoder(&metadata).Encode(meta) != nil {
		return
	}
	receipt, err := selectedNativeFactsReceipt(m.selected, facts)
	if err != nil {
		return
	}
	values := nativeObservedFacts{Landing: facts.Landing, Checkpoints: facts.Checkpoints, Plans: facts.PlanComparisons, Related: facts.RelatedReviews.byRecord, RelatedPresent: true, Reviews: facts.RelatedReviews.Reviews, Newness: facts.Newness}
	if facts.Newness != nil {
		values.NewnessBase = facts.Newness.base
	}
	data := nativeAcquisitionData{Version: nativeAcquisitionVersion, Receipt: receipt, Metadata: metadata.Bytes(), Facts: values}
	encoded, err := json.Marshal(data)
	if err != nil || len(encoded) > fragmentcache.MaxPreparationCheckpointBytes {
		return
	}
	// Even diagnostic strings must not retain an expired checkout as a locator.
	if bytes.Contains(encoded, []byte(m.selected.SagaRoot)) || bytes.Contains(encoded, []byte(m.selected.SourceRoot)) || bytes.Contains(metadata.Bytes(), []byte(m.selected.SagaRoot)) || bytes.Contains(metadata.Bytes(), []byte(m.selected.SourceRoot)) {
		return
	}
	if err := m.selected.ValidateSourceInputs(ctx); err != nil {
		return
	}
	observation, err := selectedNativeObservation(ctx, m.selected)
	if err != nil || observation != m.observation || ctx.Err() != nil {
		return
	}
	root, _, err := m.cache.Build(m.key, func(dir string) error { return writeNativeInput(filepath.Join(dir, "facts.json"), encoded) })
	if err != nil {
		return
	}
	// Repair a damaged disposable record, without replacing public immutable
	// objects. GOB encoding order is not an artifact or public input identity.
	var check nativeAcquisitionData
	if !readNativeInput(filepath.Join(root, "facts.json"), &check) {
		_ = writeNativeInput(filepath.Join(root, "facts.json"), encoded)
	}
	_ = m.cache.PrunePublished(m.key, fragmentcache.DefaultRetainedContexts)
}

func readNativeInput(path string, target any) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > fragmentcache.MaxPreparationCheckpointBytes {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	body, err := io.ReadAll(io.LimitReader(f, fragmentcache.MaxPreparationCheckpointBytes+1))
	if err != nil || len(body) > fragmentcache.MaxPreparationCheckpointBytes {
		return false
	}
	var record nativeAcquisitionRecord
	if json.Unmarshal(body, &record) != nil || fragmentcache.DigestOutput(record.Data) != record.Checksum {
		return false
	}
	return json.Unmarshal(record.Data, target) == nil
}

func writeNativeInput(path string, data []byte) error {
	encoded, err := json.Marshal(nativeAcquisitionRecord{Checksum: fragmentcache.DigestOutput(data), Data: data})
	if err != nil {
		return err
	}
	if len(encoded) > fragmentcache.MaxPreparationCheckpointBytes {
		return fmt.Errorf("native acquisition record exceeds bound")
	}
	return store.WriteFile(path, encoded, 0o600, false)
}

type nativeBoardNavigation struct {
	ID, Name, Href string
	Sections       []whiteboardSectionView
}

func (m *nativeAcquisitionMemo) boardPath(key string) string {
	if m == nil {
		return ""
	}
	dir, ok := m.cache.Lookup(m.key)
	if !ok {
		return ""
	}
	return filepath.Join(dir, "board-"+string(fragmentcache.DigestOutput([]byte(key)))[len("sha256:"):]+".json")
}
func (m *nativeAcquisitionMemo) board(key string) (*whiteboardView, bool, bool) {
	path := m.boardPath(key)
	if path == "" {
		return nil, false, false
	}
	var v nativeBoardNavigation
	if !readNativeInput(path, &v) {
		return nil, false, false
	}
	return &whiteboardView{ID: v.ID, Name: v.Name, Href: v.Href, Sections: v.Sections}, true, true
}
func (m *nativeAcquisitionMemo) saveBoard(ctx context.Context, key string, v *whiteboardView) {
	if m == nil || ctx.Err() != nil {
		return
	}
	path := m.boardPath(key)
	if path == "" {
		return
	}
	data, err := json.Marshal(nativeBoardNavigation{ID: v.ID, Name: v.Name, Href: v.Href, Sections: v.Sections})
	if err != nil {
		return
	}
	_ = writeNativeInput(path, data)
}
