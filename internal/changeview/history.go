package changeview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/livingid"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

// History is one record's past, read from Git's log of its record files: when
// it was introduced and what it replaced, and every commit that changed it,
// each with the comparison that opens it.
type History struct {
	NodeRef
	Files      []string       `json:"files"`
	Introduced *HistoryEvent  `json:"introduced,omitempty"`
	Replaced   []string       `json:"replaced"`
	Events     []HistoryEvent `json:"events"`
	// Uncommitted is set when the record's current files differ from the
	// last commit that holds them, or were never committed.
	Uncommitted bool `json:"uncommitted"`
	// Reviews are the pull request reviews that changed the record: one of
	// its commits is in the review's range or landed it, or a review Item
	// points at it. The reasoning behind today's state is one step away.
	Reviews     []ReviewLink `json:"reviews"`
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
}

// ReviewLink names one review that changed a record.
type ReviewLink struct {
	ID          string            `json:"id"`
	Title       string            `json:"title"`
	PullRequest *saga.PullRequest `json:"pull_request,omitempty"`
	// Merged is set once the review is history: its frozen range.
	Merged *saga.ReviewMerge `json:"merged,omitempty"`
	// Because says how the review changed the record.
	Because []string `json:"because"`
	// Open is the command that reports the review slide by slide.
	Open []string `json:"open"`
}

// HistoryEvent is one commit that touched the record, with the comparison
// in which it happened: the landed change's base from its ___merges record,
// or else the commit's first parent. In a companion Saga the comparison is
// between the code commits the Saga's sync cursor named before and after.
type HistoryEvent struct {
	Reason
	Against string   `json:"against,omitempty"`
	Head    string   `json:"head"`
	Open    []string `json:"open"`
}

// NodeHistory reads the history of the record urn in the Saga at root.
func NodeHistory(ctx context.Context, root, urn string) (History, error) {
	return NodeHistoryWithOptions(ctx, root, urn, HistoryOptions{})
}

// HistoryOptions separates selected authored files from original Git history.
// Location.Path is the Saga path at the full SagaHead OID. SourceRepository is
// the original code repository for companion cursor mapping, never a temp tree.
// ReviewRanges supplies captured exact source ranges for open reviews; omitted
// moving ranges are diagnosed rather than resolved from current branch tips.
type HistoryOptions struct {
	Document         *saga.Saga
	Location         *Location
	SagaHead         string
	SourceRepository string
	ReviewRanges     map[string]HistoryRange
	// OpenRoot is the retained current Saga location for native command hints,
	// separate from root's borrowed authored files and Location.Path at SagaHead.
	// Captured reads omit command hints when it is absent. Live reads use root.
	OpenRoot        string
	InventoryChecks *[]requirements.InventoryVisualInputs
}

type HistoryRange struct{ Base, Head string }

func NodeHistoryWithOptions(ctx context.Context, root, urn string, options HistoryOptions) (History, error) {
	document := options.Document
	var sources []currentrecord.GitSource
	var retained Location
	captured := options.Location != nil || options.SagaHead != ""
	commandRoot := root
	if captured {
		commandRoot = options.OpenRoot
	}
	if captured {
		if options.Location == nil {
			return History{}, fmt.Errorf("selected history requires original Saga location")
		}
		var err error
		retained, err = retainLocation(ctx, *options.Location, options.SagaHead)
		if err != nil {
			return History{}, err
		}
		sources = []currentrecord.GitSource{{Repository: retained.Repo, SagaPath: retained.Path, Commit: options.SagaHead}}
	}
	if document == nil {
		loaded, validation, err := saga.Load(root)
		if err != nil {
			return History{}, err
		}
		if !validation.Valid {
			return History{}, fmt.Errorf("the Saga is invalid; run change-saga validate")
		}
		document = loaded
	}
	current, err := loadSnapshotWithChecks(ctx, root, document, options.InventoryChecks, sources...)
	if err != nil {
		return History{}, err
	}
	node := current.inventory.Resolve(urn)
	if node == nil {
		node = packageHistoryNode(root, document.Manifest.ID, urn)
	}
	if node == nil {
		return History{}, fmt.Errorf("no record %s in the Saga", urn)
	}
	history := History{NodeRef: refOf(node), Files: node.Files, Replaced: []string{}, Events: []HistoryEvent{}, Reviews: []ReviewLink{}}
	location := retained
	if !captured {
		location, err = Locate(ctx, root)
	}
	if err != nil {
		history.Uncommitted = true
		return history, nil
	}
	historyFiles := recordHistoryFiles(node.Files)
	paths := make([]string, 0, len(historyFiles))
	for _, file := range historyFiles {
		paths = append(paths, path.Join(location.Path, file))
	}
	commits := []commitInfo{}
	if _, err := revParse(ctx, location.Repo, firstNonEmpty(location.historyHead, "HEAD")); err == nil {
		if commits, err = recordCommits(ctx, location, historyFiles); err != nil {
			return History{}, err
		}
	} else if captured {
		return History{}, fmt.Errorf("selected Saga history is unavailable: %w", err)
	}
	if !captured {
		status, _ := gitexec.CommandContext(ctx, append([]string{"-C", location.Repo, "status", "--porcelain", "--"}, paths...)...).Output()
		history.Uncommitted = len(commits) == 0 || len(strings.TrimSpace(string(status))) > 0
	}
	sourceRepo := firstNonEmpty(options.SourceRepository, location.Repo)
	companion := false
	if captured {
		if _, _, ok := gitexec.GitDirs(ctx, sourceRepo); !ok {
			return History{}, fmt.Errorf("original source repository %s is unavailable", sourceRepo)
		}
		companion = !SameRepository(ctx, location.Repo, sourceRepo)
	}
	merges := map[string]saga.Merge{}
	for _, merge := range document.Merges {
		merges[merge.Commit] = merge
	}
	for index := len(commits) - 1; index >= 0; index-- {
		commit := commits[index]
		event := HistoryEvent{Reason: commit.Reason, Head: commit.Commit}
		event.Touched = []string{TouchedRecord}
		if merge, ok := merges[commit.Commit]; ok {
			event.Against, event.Collapsed = merge.Base, merge.Commits
		} else if parent, err := revParse(ctx, location.Repo, commit.Commit+"^1"); err == nil {
			event.Against = parent
		}
		if captured {
			if companion {
				var err error
				event.Against, event.Head, err = capturedCodeComparison(ctx, location, sourceRepo, event.Against, event.Head)
				if err != nil {
					return History{}, err
				}
			}
		} else {
			event.Against, event.Head = codeComparison(ctx, location, event.Against, event.Head)
		}
		if !captured || commandRoot != "" {
			event.Open = []string{"change-saga", "open"}
			if event.Against != "" {
				event.Open = append(event.Open, "--against", event.Against)
			}
			event.Open = append(event.Open, "--head", event.Head, commandRoot)
		}
		history.Events = append(history.Events, event)
	}
	if captured {
		reviewCommits := append([]commitInfo{}, commits...)
		for index := range reviewCommits {
			for _, event := range history.Events {
				if event.Commit == reviewCommits[index].Commit {
					reviewCommits[index].Commit = event.Head
					break
				}
			}
		}
		history.Reviews, history.Diagnostics = capturedReviewLinks(ctx, sourceRepo, commandRoot, document, node.URN, reviewCommits, options.ReviewRanges)
	} else {
		history.Reviews = reviewLinks(ctx, location.Repo, root, document, node.URN, commits)
	}
	if len(history.Events) > 0 {
		introduced := history.Events[len(history.Events)-1]
		history.Introduced = &introduced
		replaced, err := replacedAt(ctx, location, commits[0].Commit, node.URN, options.InventoryChecks)
		if err != nil {
			if captured {
				return History{}, err
			}
		} else {
			history.Replaced = replaced
		}
	}
	return history, nil
}

// Technical definitions and boards load independently of the narrative index.
// Their current packages still have ordinary Git history, including deleted
// legacy members; no semantic version index is needed to expose it.
func packageHistoryNode(root, sagaID, urn string) *Node {
	if absolute, err := filepath.Abs(root); err == nil {
		root = absolute
	}
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	parts := strings.Split(urn, ":")
	if len(parts) != 5 || parts[0] != "urn" || parts[1] != "change-saga" || parts[2] != sagaID || !livingid.ValidID(parts[4]) {
		return nil
	}
	kind, id := parts[3], parts[4]
	dir := ""
	switch kind {
	case "component", "system", "data-entity", "erd", "erd-overlay":
		dir = requirements.TechnicalPath(kind, id)
	case "deprecation":
		dir = "___deprecations/" + id + ".deprecation"
	case "whiteboard":
		dir = requirements.WhiteboardDir + "/" + id
	default:
		return nil
	}
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(dir)))
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	builder := inventoryBuilder{root: root}
	return &Node{URN: urn, Kind: kind, Title: id, Files: builder.tree(dir)}
}

// codeComparison maps a Saga comparison to the code comparison that opens
// it. In the code repository they are the same commits; a companion Saga's
// commits name code commits through their sync cursors.
func codeComparison(ctx context.Context, location Location, against, head string) (string, string) {
	cursorAt := func(commit string) string {
		if commit == "" {
			return ""
		}
		at, exists := sagaPathAt(ctx, location, commit)
		if !exists {
			return ""
		}
		data, err := gitexec.CommandContext(ctx, "-C", location.Repo, "show", commit+":"+path.Join(at, saga.CursorName)).Output()
		if err != nil {
			return ""
		}
		var cursor saga.Cursor
		if json.Unmarshal(data, &cursor) != nil || saga.ValidateCursor(cursor) != nil {
			return ""
		}
		return cursor.Commit
	}
	if headCursor := cursorAt(head); headCursor != "" {
		return cursorAt(against), headCursor
	}
	return against, head
}

// replacedAt pairs the Saga just before the introducing commit with the Saga
// at it and returns what the record replaced there.
func replacedAt(ctx context.Context, location Location, introduced, urn string, checks *[]requirements.InventoryVisualInputs) ([]string, error) {
	replaced := []string{}
	parent, err := revParse(ctx, location.Repo, introduced+"^1")
	if err != nil {
		if location.historyHead != "" {
			parents, readErr := gitexec.Output(ctx, "-C", location.Repo, "rev-list", "--parents", "-n", "1", introduced)
			if readErr != nil {
				return nil, readErr
			}
			if len(strings.Fields(string(parents))) != 1 {
				return nil, err
			}
		}
		return replaced, nil
	}
	temp, err := os.MkdirTemp("", "change-saga-history-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(temp)
	load := func(commit, dir string) (*Inventory, error) {
		root, err := extract(ctx, location, commit, temp+"/"+dir)
		if errors.Is(err, errAbsent) {
			return &Inventory{Nodes: map[string]*Node{}}, nil
		}
		if err != nil {
			return nil, err
		}
		at, err := loadHistoricalSnapshotWithChecks(ctx, root, location, commit, checks)
		if err != nil {
			return nil, err
		}
		return at.inventory, nil
	}
	before, err := load(parent, "before")
	if err != nil {
		return nil, err
	}
	after, err := load(introduced, "after")
	if err != nil {
		return nil, err
	}
	changes := diff(before, after)
	pair(changes, before, after)
	for _, change := range changes {
		if change.URN != urn || change.Pair == nil {
			continue
		}
		if change.Pair.With != "" {
			replaced = append(replaced, change.Pair.With)
		} else {
			replaced = append(replaced, change.Pair.Candidates...)
		}
	}
	return replaced, nil
}

// reviewLinks finds the reviews that changed a record: a commit that touched
// it lies in the review's range or is the commit the review landed as, or an
// Item of the review deck points at it.
func reviewLinks(ctx context.Context, repo, root string, document *saga.Saga, urn string, commits []commitInfo) []ReviewLink {
	return readReviewLinks(ctx, repo, root, document, urn, commits, nil)
}

// A range reader lets retained history reuse native review matching without
// resolving moving refs or changing authored review merge state.
func readReviewLinks(ctx context.Context, repo, root string, document *saga.Saga, urn string, commits []commitInfo, rangeAt func(*saga.Review) HistoryRange) []ReviewLink {
	links := []ReviewLink{}
	touched := map[string]bool{}
	for _, commit := range commits {
		touched[commit.Commit] = true
	}
	for _, review := range document.Reviews {
		var because []string
		base, head := "", ""
		if review.Merged != nil {
			if touched[review.Merged.Landed] {
				because = append(because, "landed as "+shortCommit(review.Merged.Landed))
			}
		}
		if rangeAt != nil {
			rng := rangeAt(review)
			base, head = rng.Base, rng.Head
		} else if review.Merged != nil {
			base, head = review.Merged.Base, review.Merged.Head
		} else if rng, err := reviewstate.ResolveRange(ctx, repo, review); err == nil {
			base, head = rng.BaseOID, rng.HeadOID
		}
		if base != "" && head != "" {
			if output, err := gitexec.CommandContext(ctx, "-C", repo, "rev-list", base+".."+head, "--").Output(); err == nil {
				for _, commit := range strings.Fields(string(output)) {
					if touched[commit] {
						because = append(because, "changed in "+shortCommit(commit))
					}
				}
			}
		}
		if review.Deck != nil {
			for _, slide := range review.Deck.Slides {
				for _, item := range slide.Items {
					if item.Record == urn {
						because = append(because, "slide "+slide.ID+" points at it")
					}
				}
			}
		}
		if len(because) == 0 {
			continue
		}
		var open []string
		if root != "" || rangeAt == nil {
			open = []string{"change-saga", "review", "list", "--review", review.ID, root}
		}
		links = append(links, ReviewLink{
			ID: review.ID, Title: review.Title, PullRequest: review.PullRequest, Merged: review.Merged, Because: because,
			Open: open,
		})
	}
	return links
}

func shortCommit(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

// A companion history event must name the source commits recorded at both
// Saga sides. It cannot silently substitute Saga OIDs for absent mappings.
func capturedCodeComparison(ctx context.Context, location Location, sourceRepo, against, head string) (string, string, error) {
	cursorAt := func(commit string) (string, error) {
		if commit == "" {
			return "", nil
		}
		at, exists, err := selectedPathAt(ctx, location, commit)
		if err != nil {
			return "", err
		}
		if !exists {
			return "", nil
		}
		data, err := gitexec.Output(ctx, "-C", location.Repo, "show", commit+":"+path.Join(at, saga.CursorName))
		if err != nil {
			return "", fmt.Errorf("selected companion cursor at %s is unavailable: %w", commit, err)
		}
		var cursor saga.Cursor
		if err := json.Unmarshal(data, &cursor); err != nil {
			return "", err
		}
		if err := saga.ValidateCursor(cursor); err != nil {
			return "", err
		}
		if _, err := revParse(ctx, sourceRepo, cursor.Commit); err != nil {
			return "", fmt.Errorf("selected companion source cursor %s is unavailable: %w", cursor.Commit, err)
		}
		return cursor.Commit, nil
	}
	from, err := cursorAt(against)
	if err != nil {
		return "", "", err
	}
	to, err := cursorAt(head)
	if err != nil {
		return "", "", err
	}
	if to == "" {
		return "", "", fmt.Errorf("selected companion history has no cursor at %s", head)
	}
	return from, to, nil
}

func capturedReviewLinks(ctx context.Context, repo, root string, document *saga.Saga, urn string, commits []commitInfo, ranges map[string]HistoryRange) ([]ReviewLink, []Diagnostic) {
	diagnostics := []Diagnostic{}
	immutable := map[string]HistoryRange{}
	for _, review := range document.Reviews {
		rng, supplied := ranges[review.ID]
		if !supplied && review.Merged != nil {
			rng, supplied = HistoryRange{Base: review.Merged.Base, Head: review.Merged.Head}, true
		}
		if supplied && gitexec.IsObjectName(rng.Base) && gitexec.IsObjectName(rng.Head) {
			if _, err := revParse(ctx, repo, rng.Base); err == nil {
				if _, err := revParse(ctx, repo, rng.Head); err == nil {
					immutable[review.ID] = rng
					continue
				}
			}
		}
		diagnostics = append(diagnostics, Diagnostic{Code: "review_history_range_unavailable", Message: "review " + review.ID + " has no available captured exact range; saved Item and landed links remain"})
	}
	links := readReviewLinks(ctx, repo, root, document, urn, commits, func(review *saga.Review) HistoryRange { return immutable[review.ID] })
	return links, diagnostics
}
