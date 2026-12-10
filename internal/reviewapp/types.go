// Package reviewapp provides the transport-independent application boundary
// for reading a validated Change Saga and its source comparison.
package reviewapp

import (
	"context"
	"time"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/saga"
)

const (
	DefaultPageLimit     = 100
	MaxPageLimit         = 1000
	DefaultFragmentLimit = 256 << 10
	MaxFragmentLimit     = 1 << 20
)

type OpenOptions struct {
	SagaRoot  string
	SourceDir string
	// Range is how the Saga is opened: observe one commit, or compare a
	// change against its merge-base. It is never read from the Saga.
	Range gitdiff.Range
	// SummaryOnly builds the hierarchy and aggregate coverage/review counts
	// without retaining atom-level indexes used by focused query operations.
	SummaryOnly bool
}

type Session interface {
	Snapshot() string
	Overview(context.Context, OverviewQuery) (Overview, error)
	Children(context.Context, ChildrenQuery) (ChildrenPage, error)
	ReadFragment(context.Context, FragmentQuery) (FragmentContent, error)
	FragmentDiffs(context.Context, FragmentDiffQuery) (FragmentDiffs, error)
	DiffOwners(context.Context, DiffOwnerQuery) (DiffOwnership, error)
	Gaps(context.Context, GapQuery) (GapPage, error)
	Mappings(context.Context, MappingQuery) (MappingPage, error)
	Claims(context.Context, ClaimQuery) (ClaimPage, error)
	Verifications(context.Context, VerificationQuery) (VerificationPage, error)
}

type OverviewQuery struct {
	// Deck expands only this deck's report; the default is a compact directory.
	Deck string
}

type ChildrenQuery struct {
	Parent string `json:"parent"`
	Cursor string `json:"cursor,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

type FragmentQuery struct {
	Target string `json:"target"`
	Offset int64  `json:"offset,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

type FragmentDiffQuery struct {
	Target string `json:"target"`
	Cursor string `json:"cursor,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

// DiffOwnerQuery names a code location in the comparison, spelled
// <commit>:<path>[#L<start>[-L<end>]]: a line range selects the changed lines
// inside it and a whole file selects every changed atom of that file.
type DiffOwnerQuery struct {
	Ref    string `json:"ref"`
	Cursor string `json:"cursor,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

type GapQuery struct {
	Kind   string `json:"kind,omitempty"`
	Cursor string `json:"cursor,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

type MappingQuery struct {
	Target       string `json:"target,omitempty"`
	Sort         string `json:"sort,omitempty"`
	MinimumScore int    `json:"minimum_score,omitempty"`
	Cursor       string `json:"cursor,omitempty"`
	Limit        int    `json:"limit,omitempty"`
}

type ClaimQuery struct {
	Target string `json:"target,omitempty"`
	Status string `json:"status,omitempty"`
	Cursor string `json:"cursor,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

type VerificationQuery struct {
	Claim  string `json:"claim,omitempty"`
	Status string `json:"status,omitempty"`
	Cursor string `json:"cursor,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

type Page struct {
	Total      int     `json:"total"`
	Returned   int     `json:"returned"`
	HasMore    bool    `json:"has_more"`
	NextCursor *string `json:"next_cursor"`
}

type SagaIdentity struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type SourceSnapshot struct {
	Mode       string `json:"mode"`
	Repository string `json:"repository"`
	Base       string `json:"base"`
	Head       string `json:"head"`
	BaseOID    string `json:"base_oid"`
	HeadOID    string `json:"head_oid"`
}

type CompactDiffs struct {
	Current           int `json:"current"`
	Stale             int `json:"stale"`
	DirectCurrent     int `json:"direct_current"`
	DirectStale       int `json:"direct_stale"`
	DescendantCurrent int `json:"descendant_current"`
	DescendantStale   int `json:"descendant_stale"`
}

type Node struct {
	Kind        string         `json:"kind"`
	Target      string         `json:"target"`
	Parent      string         `json:"parent,omitempty"`
	ID          string         `json:"id"`
	Title       string         `json:"title"`
	Description string         `json:"description,omitempty"`
	Order       int            `json:"order,omitempty"`
	HasChildren bool           `json:"has_children"`
	Diffs       CompactDiffs   `json:"diffs"`
	MediaType   string         `json:"media_type,omitempty"`
	Bytes       int64          `json:"bytes,omitempty"`
	Selector    *LandmarkValue `json:"selector,omitempty"`
	ItemKind    string         `json:"item_kind,omitempty"`
	About       string         `json:"about,omitempty"`
	Body        string         `json:"body,omitempty"`
	Placement   string         `json:"placement,omitempty"`
	Leader      string         `json:"leader,omitempty"`
}

type LandmarkValue struct {
	Type      string  `json:"type"`
	ElementID string  `json:"element_id,omitempty"`
	HeadingID string  `json:"heading_id,omitempty"`
	Exact     string  `json:"exact,omitempty"`
	Prefix    string  `json:"prefix,omitempty"`
	Suffix    string  `json:"suffix,omitempty"`
	X         float64 `json:"x,omitempty"`
	Y         float64 `json:"y,omitempty"`
	Width     float64 `json:"width,omitempty"`
	Height    float64 `json:"height,omitempty"`
}

type Overview struct {
	Saga              SagaIdentity     `json:"saga"`
	Source            SourceSnapshot   `json:"source"`
	Root              Node             `json:"root"`
	WaysOfWorking     []Node           `json:"ways_of_working"`
	DefinitionOfDone  []Node           `json:"definition_of_done"`
	OverviewFragments []Node           `json:"overview_fragments"`
	Chapters          []ChapterSummary `json:"chapters"`
	Decks             []ChapterSummary `json:"decks,omitempty"`
	Coverage          CoverageSummary  `json:"coverage"`
}

type ChapterSummary struct {
	Overview *saga.DeckOverviewReport `json:"overview,omitempty"`
	Node
	ChildCount    int  `json:"child_count"`
	FragmentCount int  `json:"fragment_count"`
	OwnsCurrent   bool `json:"owns_current_diffs"`
	OwnsStale     bool `json:"owns_stale_diffs"`
}

type CoverageSummary struct {
	Complete    bool   `json:"complete"`
	Scope       string `json:"scope"`
	Total       int    `json:"total"`
	Covered     int    `json:"covered"`
	Uncovered   int    `json:"uncovered"`
	Overlapping int    `json:"overlapping"`
	Stale       int    `json:"stale"`
}

type ChildrenPage struct {
	Parent   string `json:"parent"`
	Children []Node `json:"children"`
	Page     Page   `json:"-"`
}

type FragmentChunk struct {
	Encoding   string `json:"encoding"`
	Data       string `json:"data"`
	Offset     int64  `json:"offset"`
	NextOffset *int64 `json:"next_offset"`
	Bytes      int64  `json:"bytes"`
	SHA256     string `json:"sha256"`
}

type AssetSummary struct {
	Name      string `json:"name"`
	MediaType string `json:"media_type"`
	Bytes     int64  `json:"bytes"`
}

type FragmentContent struct {
	Subtext           string             `json:"subtext,omitempty"`
	Abstract          string             `json:"abstract,omitempty"`
	Front             []string           `json:"front,omitempty"`
	Target            string             `json:"target"`
	ID                string             `json:"id"`
	Title             string             `json:"title"`
	MediaType         string             `json:"media_type"`
	Content           FragmentChunk      `json:"content"`
	Assets            []AssetSummary     `json:"assets"`
	Landmarks         []SemanticLandmark `json:"landmarks"`
	Intent            string             `json:"intent,omitempty"`
	Layout            string             `json:"layout,omitempty"`
	Section           string             `json:"section,omitempty"`
	Takeaway          string             `json:"takeaway,omitempty"`
	ReadingOrder      []string           `json:"reading_order,omitempty"`
	AuthoringSnapshot string             `json:"authoring_snapshot,omitempty"`
	AuthoringHeads    []string           `json:"authoring_heads,omitempty"`
	AuthoringConflict bool               `json:"authoring_conflict,omitempty"`
}

type SemanticLandmark struct {
	Documentation  *saga.DocumentationLink `json:"documentation,omitempty"`
	Target         string                  `json:"target"`
	ID             string                  `json:"id"`
	Label          string                  `json:"label"`
	Description    string                  `json:"description,omitempty"`
	Selector       *LandmarkValue          `json:"selector"`
	Diffs          CompactDiffs            `json:"diffs"`
	Kind           string                  `json:"kind,omitempty"`
	About          string                  `json:"about,omitempty"`
	Body           string                  `json:"body,omitempty"`
	Placement      string                  `json:"placement,omitempty"`
	Leader         string                  `json:"leader,omitempty"`
	Evidence       []saga.CodeFile         `json:"evidence,omitempty"`
	CriterionLinks []saga.CriterionLink    `json:"criterion_links,omitempty"`
}

// ResolvedSelector is one persisted code reference viewed in the comparison.
// Status is stale when the reference is current at neither side; a current
// reference may still hold no changed atoms when it explains unchanged code.
type ResolvedSelector struct {
	Reference    coderef.Reference `json:"reference"`
	Status       string            `json:"status"`
	Target       string            `json:"target"`
	EvidenceFile string            `json:"evidence_file,omitempty"`
	Atoms        []gitdiff.Atom    `json:"atoms,omitempty"`
}

type StaleSelector struct {
	Reference    coderef.Reference `json:"reference"`
	Target       string            `json:"target"`
	EvidenceFile string            `json:"evidence_file,omitempty"`
	Reason       string            `json:"reason"`
}

type FragmentDiffs struct {
	Target    string             `json:"target"`
	Selectors []ResolvedSelector `json:"selectors"`
	Atoms     []gitdiff.Atom     `json:"atoms"`
	Stale     []StaleSelector    `json:"stale"`
	Page      Page               `json:"-"`
}

type DiffOwner struct {
	Target       string         `json:"target"`
	Reference    string         `json:"reference"`
	Note         string         `json:"note,omitempty"`
	EvidenceFile string         `json:"evidence_file,omitempty"`
	Mapping      *MappingSignal `json:"mapping,omitempty"`
}

type MappingReason struct {
	Code    string `json:"code"`
	Weight  int    `json:"weight"`
	Message string `json:"message"`
}

// MappingSignal deliberately describes breadth and justification risk, not
// correctness. A high score tells an AI where to scrutinize first; it never
// turns a narrow mapping into proof that the explanation is true.
type MappingSignal struct {
	ScrutinyScore      int             `json:"scrutiny_score"`
	AtomCount          int             `json:"atom_count"`
	AtomsPerNote       float64         `json:"atoms_per_note"`
	FileCount          int             `json:"file_count"`
	TargetAtomCount    int             `json:"target_atom_count"`
	TargetFileCount    int             `json:"target_file_count"`
	StaleSelectorCount int             `json:"stale_selector_count"`
	Reasons            []MappingReason `json:"reasons"`
}

type MappingAssessment struct {
	Target             string          `json:"target"`
	TargetKind         string          `json:"target_kind"`
	EvidenceFile       string          `json:"evidence_file,omitempty"`
	Notes              []string        `json:"notes"`
	SelectorCount      int             `json:"selector_count"`
	StaleSelectorCount int             `json:"stale_selector_count"`
	AtomCount          int             `json:"atom_count"`
	AtomsPerNote       float64         `json:"atoms_per_note"`
	FileCount          int             `json:"file_count"`
	TargetAtomCount    int             `json:"target_atom_count"`
	TargetFileCount    int             `json:"target_file_count"`
	ChangesetShare     float64         `json:"changeset_share"`
	ScrutinyScore      int             `json:"scrutiny_score"`
	Reasons            []MappingReason `json:"reasons"`
}

type MappingPage struct {
	Mappings []MappingAssessment `json:"mappings"`
	// Note says why the scores cannot rank anything, when they cannot.
	Note string `json:"note,omitempty"`
	Page Page   `json:"-"`
}

type ClaimEvidence struct {
	Reference      coderef.Reference `json:"reference"`
	Status         string            `json:"status"`
	MappedToTarget bool              `json:"mapped_to_target"`
	Atoms          []gitdiff.Atom    `json:"atoms"`
}

type VerificationRecord struct {
	ID          string      `json:"id"`
	Claim       string      `json:"claim"`
	Status      string      `json:"status"`
	Method      string      `json:"method,omitempty"`
	Summary     string      `json:"summary"`
	Command     string      `json:"command,omitempty"`
	CreatedAt   time.Time   `json:"created_at"`
	Attribution Attribution `json:"attribution"`
}

type ClaimRecord struct {
	ID                 string              `json:"id"`
	Target             string              `json:"target"`
	Kind               string              `json:"kind"`
	Statement          string              `json:"statement"`
	CreatedAt          time.Time           `json:"created_at"`
	Attribution        Attribution         `json:"attribution"`
	Evidence           []ClaimEvidence     `json:"evidence"`
	VerificationStatus string              `json:"verification_status"`
	LatestVerification *VerificationRecord `json:"latest_verification,omitempty"`
}

type ClaimPage struct {
	Claims []ClaimRecord `json:"claims"`
	Page   Page          `json:"-"`
}

type VerificationPage struct {
	Verifications []VerificationRecord `json:"verifications"`
	Page          Page                 `json:"-"`
}

type OwnedAtom struct {
	Atom   gitdiff.Atom `json:"atom"`
	Owners []DiffOwner  `json:"owners"`
	// Terms are the terms whose code references contain the line: the
	// project vocabulary it defines. They never own the line for coverage.
	Terms []string `json:"terms"`
}

type DiffOwnership struct {
	Ref   string      `json:"ref"`
	Kind  string      `json:"kind"`
	Atoms []OwnedAtom `json:"atoms"`
	Page  Page        `json:"-"`
}

type Attribution struct {
	Status      string     `json:"status"`
	Commit      string     `json:"commit,omitempty"`
	Committer   *Committer `json:"committer,omitempty"`
	CommittedAt *time.Time `json:"committed_at,omitempty"`
}

type Committer struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type UncoveredGap struct {
	Atom gitdiff.Atom `json:"atom"`
}

type OverlapGap struct {
	Atom   gitdiff.Atom `json:"atom"`
	Owners []DiffOwner  `json:"owners"`
}

type Gap struct {
	Kind      string         `json:"kind"`
	Uncovered *UncoveredGap  `json:"uncovered,omitempty"`
	Stale     *StaleSelector `json:"stale,omitempty"`
	Overlap   *OverlapGap    `json:"overlap,omitempty"`
}

type GapPage struct {
	Gaps []Gap `json:"gaps"`
	Page Page  `json:"-"`
}
