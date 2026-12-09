package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/gitattribution"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/reviewstore"
	"github.com/twentyideas/changesaga/internal/saga"
)

// A pull request's review is the one place the reviewer offers approval and
// comments. It is a slide deck viewed against the review's base: each
// Item's code references render as the diff of the referenced lines between
// the merge-base and the pull request's head, and each slide shows every
// reviewer's decision with an out-of-date marker when the slide or its code
// changed since. The living documentation is never approvable.

type reviewIndexView struct {
	ReadOnly bool
	Saga     *saga.Saga
	Reviews  []reviewSummaryView
	// Directory is every review as one filterable table. It is the first
	// thing the page shows, because a reviewer arriving at Reviews is looking
	// for one review and not for all of them at once.
	Directory *directoryView
}

type reviewSummaryView struct {
	Report reviewstate.Report
	Href   string
	// Hidden marks a review the directory's filter ruled out, so the detail
	// beneath the table shows the same reviews the table does.
	Hidden bool
	// Matches is set when the review's head is the head this reviewer was
	// opened to compare, so its slides sit beside the living layers.
	Matches bool
	// DetailsHref, when set, is where the review's range, decisions, and
	// coverage are read after the page: the page shows at once what the
	// review is and whether it has merged, and those follow.
	DetailsHref string
}

// reviewDetailsID names the element a review's details replace.
func reviewDetailsID(id string) string { return "review-details-" + domID(id) }

type reviewPageView struct {
	ReadOnly bool // Explicit reading capability; Frozen remains the saved merge fact.
	Saga     *saga.Saga
	Review   *saga.Review
	// Plans are the Plans this review implements.
	Plans []planLink
	// Checkpoint is the Plan checkpoint this review covers, when it covers one.
	Checkpoint    *checkpointReviewView
	Report        reviewstate.Report
	Frozen        bool
	Comparing     bool
	Slides        []*reviewSlideView
	Overview      *deckOverviewView
	MutationToken string
	Notice        string
}

// reviewCoverageView is how completely the deck explains the review's range:
// the counts, every uncovered change as a diff row, and stale references.
// Like the Code view's gaps, it is reported, never a verdict.
type reviewCoverageView struct {
	Summary coverage.Summary
	Files   []reviewGapFile
	Stale   []coverage.StaleReference
}

// reviewGapFile is one file's uncovered changes.
type reviewGapFile struct {
	Path      string
	Locations []string
	Lines     []reviewDiffLine
	Events    []string
}

type reviewSlideView struct {
	SectionTitle string
	Snapshot     string
	Front        overviewSlideView
	Slide        *saga.Slide
	DOMID        string
	VisualURL    string
	Interactive  bool
	// Paper marks a visual with fixed colours; see visualPaper.
	Paper     bool
	Position  int
	Report    reviewstate.SlideReport
	OutOfDate bool
	// Mine is the browser reviewer's own live decision, which the slide's
	// controls show and let them withdraw.
	Mine    *reviewstate.DecisionReport
	Items   []*reviewItemView
	Threads []*reviewThreadView
	// ElementNotes are the noted diagram elements no Item selects.
	ElementNotes []elementNoteView
}

type reviewItemView struct {
	Selections  int
	Item        *saga.Item
	DOMID       string
	Region      *saga.LandmarkRegion
	RecordHref  string
	RecordLabel string
	RecordKind  string
	// References counts the code this Item links. Its diffs are rendered
	// only when a reviewer opens the Item, from DiffsHref: a large pull
	// request's deck would otherwise carry every diff in the page.
	References int
	DiffsHref  string
	// Lines is how many lines of the change the Item accounts for, added
	// and deleted, when the review's coverage could be read.
	Lines   *reviewstate.ItemLines
	Threads []*reviewThreadView
	// OpenLineThreads counts the open threads on code lines filed under the
	// Item; they show beside its diffs.
	OpenLineThreads int
	// About is the Item a callout explains, when it names one.
	About *reviewItemView
	// Note is the rendered note of the diagram element the Item selects.
	Note template.HTML
}

type reviewDiffView struct {
	Base, Head string
	Path       string
	Location   string
	Note       string
	Lines      []reviewDiffLine
	// Truncated counts the lines left out of a diff too long for the panel.
	Truncated int
}

type reviewDiffLine struct {
	Kind string
	Old  string
	New  string
	Text string
}

type reviewThreadView struct {
	ReadOnly        bool
	ID              string
	Target          string
	State           string
	Comments        []reviewCommentView
	Anchor          *saga.ReviewAnchor
	AnchorJSON      string
	Annotation      bool
	Deleted         bool
	ReviewID, Token string
	Frozen          bool
}

type reviewCommentView struct {
	ID        string
	Author    string
	Body      template.HTML
	CreatedAt time.Time
	State     string
}

func reviewHref(id string) string { return reviewsIndexPath + "/" + id }

// matchingReview reports whether a review's current head is the head this
// reviewer compares: the pull request it is the review of.
func matchingReview(report reviewstate.Report, headOID string) bool {
	if headOID == "" || report.Range == nil {
		return false
	}
	if report.Range.HeadOID == headOID {
		return true
	}
	return report.Merged != nil && report.Merged.Landed == headOID
}

// reviewStateCache keeps every review's state for one state of the Saga's
// files and the source repository's refs, so a page that changes neither
// asks Git nothing about reviews. Behind it the ledger keeps merges across
// runs, so even a changed state asks only about the reviews still open.
type reviewStateCache struct {
	mu     sync.Mutex
	key    string
	states map[string]reviewStateView
	// computing lets one computation run at a time: the warming at start and
	// the first request that arrives during it share one answer.
	computing sync.Mutex
}

// reviewStateView is one review's state, and whether it is the review of
// the compared head, which every list keeps in view.
type reviewStateView struct {
	reviewstate.State
	Compared bool
}

// reviewStates is every review's state, by review ID. The answer is shared;
// callers never change it.
func (a *app) reviewStates(ctx context.Context, document *saga.Saga, fingerprint string) map[string]reviewStateView {
	if len(document.Reviews) == 0 {
		return map[string]reviewStateView{}
	}
	key := ""
	if refs, ok := gitexec.RefsDigest(ctx, a.sourceDir); ok && fingerprint != "" {
		key = fingerprint + "\x00" + refs
	}
	cached := func() (map[string]reviewStateView, bool) {
		a.states.mu.Lock()
		defer a.states.mu.Unlock()
		return a.states.states, key != "" && a.states.key == key
	}
	if states, ok := cached(); ok {
		return states
	}
	a.states.computing.Lock()
	defer a.states.computing.Unlock()
	if states, ok := cached(); ok {
		return states
	}
	states := a.computeReviewStates(ctx, document)
	if key != "" && ctx.Err() == nil {
		a.states.mu.Lock()
		a.states.key, a.states.states = key, states
		a.states.mu.Unlock()
	}
	return states
}

func (a *app) computeReviewStates(ctx context.Context, document *saga.Saga) map[string]reviewStateView {
	landings := reviewstate.NewLandings(a.sourceDir).UseLedger(a.ledger)
	landings.Prepare(ctx, document.Reviews)
	head := a.comparedHead(ctx)
	states := make(map[string]reviewStateView, len(document.Reviews))
	for _, review := range document.Reviews {
		states[review.ID] = reviewStateView{State: landings.Detect(ctx, review), Compared: a.comparesReview(ctx, review, head)}
	}
	if err := a.ledger.Save(); err != nil {
		log.Printf("change-saga: the review ledger could not be saved: %v", err)
	}
	return states
}

// comparesReview reports whether review is the review of head, the head this
// reviewer was opened to compare, without resolving its range.
func (a *app) comparesReview(ctx context.Context, review *saga.Review, head string) bool {
	if head == "" {
		return false
	}
	if review.Merged != nil {
		return review.Merged.Head == head || review.Merged.Landed == head
	}
	followed, _, err := reviewstate.ResolveHead(ctx, a.sourceDir, review)
	return err == nil && followed == head
}

// mergedReviews names the reviews the sidebar sets aside: those whose change
// has merged, recorded or detected, except the compared review.
func (a *app) mergedReviews(ctx context.Context, document *saga.Saga, fingerprint string) map[string]bool {
	merged := map[string]bool{}
	for id, state := range a.reviewStates(ctx, document, fingerprint) {
		if state.Merged() && !state.Compared {
			merged[id] = true
		}
	}
	return merged
}

// reviewReports builds the slide-by-slide report of reviews against the
// source checkout. It never fails: a review whose head cannot be read is
// reported with that diagnostic.
func (a *app) reviewReports(ctx context.Context, document *saga.Saga, reviews []*saga.Review) []reviewstate.Report {
	return a.reviewReportsCovering(ctx, document, reviews, nil)
}

// reviewReportsCovering is reviewReports reading coverage only for the
// reports cover accepts, or for every report when cover is nil. Coverage is
// most of a report's cost, and a list that sets merged reviews aside need
// not read theirs: each review's own page still does.
func (a *app) reviewReportsCovering(ctx context.Context, document *saga.Saga, reviews []*saga.Review, cover func(reviewstate.Report) bool) []reviewstate.Report {
	resolver, err := coderesolve.New(ctx, a.sourceDir)
	if err == nil {
		defer resolver.Close()
	} else {
		resolver = nil
	}
	repository := document.Manifest.Source.Repository
	landings := reviewstate.NewLandings(a.sourceDir).UseLedger(a.ledger)
	build := func(review *saga.Review) reviewstate.Report {
		report := reviewstate.Build(ctx, review, reviewstate.Options{Checkout: a.sourceDir, SagaRoot: document.Root, Resolver: reviewReportResolver(ctx, resolver), Repository: repository, SkipCoverage: true, Landings: landings})
		if report.Range != nil && resolver != nil && (cover == nil || cover(report)) {
			if covered, err := a.reviewCoverageWithResolver(ctx, review, *report.Range, repository, reviewReportResolver(ctx, resolver)); err != nil {
				report.ReadEligible = false
				report.Diagnostics = append(report.Diagnostics, "the review's coverage could not be read: "+err.Error())
			} else {
				report.Coverage = covered
				// The native coverage owner returns readable provisional answers
				// without caching them. Require its settled same-owner receipt;
				// currency alone cannot establish immutable read eligibility.
				attributes, identityErr := gitdiff.ComparisonIdentity(ctx, a.sourceDir, report.Range.BaseOID, report.Range.HeadOID)
				settled, receiptErr := a.cachedReviewCoverageMatches(review, *report.Range, repository, attributes, covered)
				if identityErr != nil || receiptErr != nil || !settled {
					report.ReadEligible = false
				}
			}
		}
		return report
	}
	// Each review resolves its own range with Git, which is waiting rather
	// than work, so a few are built at once. The resolver serializes its
	// own reads.
	reports := make([]reviewstate.Report, len(reviews))
	next := make(chan int)
	var workers sync.WaitGroup
	for range min(reviewReportWorkers, len(reviews)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range next {
				reports[index] = buildRecovering(reviews[index], build)
			}
		}()
	}
	for index := range reviews {
		next <- index
	}
	close(next)
	workers.Wait()
	return reports
}

// reviewReportWorkers bounds how many reviews' reports are built at once.
const reviewReportWorkers = 4

// buildRecovering builds one review's report on a worker. A panic there
// would stop the whole server, where inside the handler it failed only the
// request, so it is logged with its stack and becomes that review's
// diagnostic instead.
func buildRecovering(review *saga.Review, build func(*saga.Review) reviewstate.Report) (report reviewstate.Report) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("change-saga: building the report of review %s panicked: %v\n%s", review.ID, recovered, debug.Stack())
			report = reviewstate.Report{
				ID: review.ID, Title: review.Title, Target: review.Target, Path: review.Path,
				PullRequest: review.PullRequest, Base: review.Base, Head: review.Head, Merged: review.Merged,
				Slides: []reviewstate.SlideReport{}, Diagnostics: []string{fmt.Sprintf("the review's report could not be built: %v", recovered)},
			}
			report.State, report.StateSource = reviewstate.StateOpen, reviewstate.StateUnknown
			if review.Merged != nil {
				report.State, report.StateSource = reviewstate.StateMerged, reviewstate.StateRecorded
			}
		}
	}()
	return build(review)
}

// comparedHead is the head commit this reviewer was opened to compare, or ""
// when it observes.
func (a *app) comparedHead(ctx context.Context) string {
	if a.rng.Observe() {
		return ""
	}
	head, err := resolveCommit(ctx, a.sourceDir, a.rng.HeadRevision())
	if err != nil {
		return ""
	}
	return head
}

func (a *app) loadReviewDocument(w http.ResponseWriter) *saga.Saga {
	document, validation, err := saga.Load(a.root)
	if err != nil || !validation.Valid {
		http.Error(w, "The saga could not be loaded. Run change-saga validate for details.", http.StatusInternalServerError)
		return nil
	}
	return document
}

// reviewItemDiffs renders the diffs of one review Item's code, fetched when
// a reviewer opens the Item. The review page itself carries none: a large
// pull request links tens of thousands of lines.
func (a *app) reviewItemDiffs(w http.ResponseWriter, r *http.Request) {
	document := a.loadReviewDocument(w)
	if document == nil {
		return
	}
	review := document.FindReview(r.PathValue("id"))
	target := r.URL.Query().Get("target")
	var item *saga.Item
	if review != nil && review.Deck != nil {
		for _, slide := range review.Deck.Slides {
			for _, candidate := range slide.Items {
				if candidate.Target == target {
					item = candidate
				}
			}
		}
	}
	if item == nil {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	view := reviewItemDiffsView{}
	var references []coderef.Reference
	for _, file := range item.Code {
		references = append(references, file.References...)
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	offset = max(0, min(offset, len(references)))
	if rng, err := reviewstate.ResolveRange(ctx, a.sourceDir, review); err == nil {
		resolver, resolveErr := coderesolve.New(ctx, a.sourceDir)
		if resolveErr == nil {
			defer resolver.Close()
		} else {
			resolver = nil
		}
		diffs := newReviewDiffs(a.sourceDir, resolver, rng)
		view, _ = makeReviewItemDiffsView(ctx, review.ID, target, len(references), offset, func(ctx context.Context, index int) (*reviewDiffView, error) {
			return diffs.referenceDiff(ctx, references[index]), nil
		})
	} else {
		view.Unreadable = err.Error()
	}
	var body bytes.Buffer
	traceReviewDiff(ctx, reviewDiffTemplateProjection)
	if err := reviewTemplates.ExecuteTemplate(&body, "review-item-diffs", view); err != nil {
		http.Error(w, "The linked code could not be rendered.", http.StatusInternalServerError)
		return
	}
	writeIncrementalHeaders(w, "text/html; charset=utf-8")
	_, _ = w.Write(body.Bytes())
}

// The native budget rule serves both raw continuation discovery and projection.
// Counts describe displayed source rows, including context/clipping markers.
func reviewItemDiffPageEnd(ctx context.Context, count, offset int, rows func(context.Context, int) (int, error)) (int, error) {
	next, lines := offset, 0
	for next < count && (next == offset || (next-offset < reviewItemDiffsPage && lines < reviewItemDiffLinesPage)) {
		displayed, err := rows(ctx, next)
		if err != nil {
			return next, err
		}
		lines += min(displayed, reviewDiffLineCap)
		next++
	}
	return next, nil
}

func makeReviewItemDiffsView(ctx context.Context, id, target string, count, offset int, read func(context.Context, int) (*reviewDiffView, error)) (reviewItemDiffsView, error) {
	traceReviewDiff(ctx, reviewDiffPageProjection)
	view := reviewItemDiffsView{}
	next, err := reviewItemDiffPageEnd(ctx, count, offset, func(ctx context.Context, index int) (int, error) {
		diff, err := read(ctx, index)
		if err != nil {
			return 0, err
		}
		if len(diff.Lines) > reviewDiffLineCap {
			diff.Truncated = len(diff.Lines) - reviewDiffLineCap
			diff.Lines = diff.Lines[:reviewDiffLineCap]
		}
		view.Diffs = append(view.Diffs, diff)
		return len(diff.Lines), nil
	})
	if err != nil {
		return view, err
	}
	if next < count {
		query := url.Values{"target": {target}, "offset": {strconv.Itoa(next)}}
		view.More = &reviewMoreDiffs{Href: reviewHref(id) + "/item-diffs?" + query.Encode(), Remaining: count - next}
	}
	return view, nil
}

type reviewItemDiffsView struct {
	Diffs      []*reviewDiffView
	More       *reviewMoreDiffs
	Unreadable string
}

// reviewMoreDiffs is the rest of an Item's references, fetched on request.
type reviewMoreDiffs struct {
	Href      string
	Remaining int
}

// A page of an Item's diffs holds at most this many references, or stops
// after the reference that reaches this many diff lines; one diff shows at
// most reviewDiffLineCap lines, and the Code Diff tab shows the whole file.
const (
	reviewItemDiffsPage     = 25
	reviewItemDiffLinesPage = 1500
	reviewDiffLineCap       = 400
)

func (a *app) reviewIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	// The index reads the in-memory outline, which holds every review and
	// its slides; only every review's details need the whole Saga.
	document := a.outlineDocument(ctx)
	if r.URL.Query().Get("details") == "all" {
		document = a.reviewDetailsDocument(ctx)
	}
	if document == nil {
		http.Error(w, "The saga could not be loaded. Run change-saga validate for details.", http.StatusInternalServerError)
		return
	}
	states := a.reviewStates(ctx, document, a.sagaFiles(ctx).fingerprint)
	view := reviewIndexView{Saga: document}
	// The page knows at once what each review is and whether it has merged,
	// so it opens showing the right reviews. Each review's range, decisions,
	// and coverage are read after, when its row is in view. A reader without
	// JavaScript, and the warming, ask for every review's details at once.
	if r.URL.Query().Get("details") == "all" {
		open := func(report reviewstate.Report) bool {
			return report.State != reviewstate.StateMerged || states[report.ID].Compared
		}
		for _, report := range a.reviewReportsCovering(ctx, document, document.Reviews, open) {
			view.Reviews = append(view.Reviews, reviewSummaryView{Report: report, Href: reviewHref(report.ID), Matches: states[report.ID].Compared})
		}
	} else {
		for _, review := range document.Reviews {
			state := states[review.ID]
			view.Reviews = append(view.Reviews, reviewSummaryView{
				Report: reviewstate.Outline(review, state.State), Href: reviewHref(review.ID),
				Matches: state.Compared, DetailsHref: reviewHref(review.ID) + "/summary",
			})
		}
	}
	finishReviewIndexView(&view, directoryQuery(r), directoryShowArchived(r))

	a.inShell(w, r, "review-index", view, reviewSurfaces{deckLabel: "Reviews", title: "Reviews"})
}

func finishReviewIndexView(view *reviewIndexView, query string, showArchived bool) {
	// Open reviews come first, in the order they always had; merged ones
	// follow, set aside until a reader searches or asks for them.
	sort.SliceStable(view.Reviews, func(i, j int) bool {
		return view.Reviews[i].Report.State != reviewstate.StateMerged && view.Reviews[j].Report.State == reviewstate.StateMerged
	})
	view.Directory = reviewsDirectory(view.Reviews, query, showArchived)
	for index, row := range view.Directory.Rows {
		view.Reviews[index].Hidden = row.Hidden
	}
}

// reviewDetailsCache keeps the whole Saga the reviews' details read, while
// every one of its files is unchanged: the index asks for each open review's
// details as its row comes into view, and a full load each time would cost
// more than the details themselves.
type reviewDetailsCache struct {
	mu       sync.Mutex
	key      string
	document *saga.Saga
}

// reviewDetailsDocument is the whole Saga, read once for each state of its
// files. The details only read it.
func (a *app) reviewDetailsDocument(ctx context.Context) *saga.Saga {
	key, keyErr := a.sagaState(ctx, true).filesKey()
	a.details.mu.Lock()
	defer a.details.mu.Unlock()
	if keyErr == nil && a.details.document != nil && a.details.key == key {
		return a.details.document
	}
	document, validation, err := saga.Load(a.root)
	if err != nil || !validation.Valid {
		return nil
	}
	if keyErr == nil {
		a.details.key, a.details.document = key, document
	}
	return document
}

// reviewSummaryUpdate is one review's details, read after the index: they
// replace its card's placeholder and its row's pending cells.
type reviewSummaryUpdate struct {
	Report                      reviewstate.Report
	DetailsID                   string
	Range, Decisions, OutOfDate directoryCell
}

// reviewSummary reads one review's range, decisions, and coverage for the
// index, which asks once the review's row is in view.
func (a *app) reviewSummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	document := a.reviewDetailsDocument(ctx)
	if document == nil {
		http.Error(w, "The saga could not be loaded. Run change-saga validate for details.", http.StatusInternalServerError)
		return
	}
	review := document.FindReview(r.PathValue("id"))
	if review == nil {
		http.NotFound(w, r)
		return
	}
	states := a.reviewStates(ctx, document, a.sagaFiles(ctx).fingerprint)
	// A merged review's coverage is read on its own page, as on the index.
	cover := func(report reviewstate.Report) bool {
		return report.State != reviewstate.StateMerged || states[report.ID].Compared
	}
	report := a.reviewReportsCovering(ctx, document, []*saga.Review{review}, cover)[0]
	update := reviewSummaryUpdate{Report: report, DetailsID: reviewDetailsID(report.ID)}
	update.Range, update.Decisions, update.OutOfDate = reviewDetailCells(report)
	var body bytes.Buffer
	if err := reviewTemplates.ExecuteTemplate(&body, "review-summary-update", update); err != nil {
		http.Error(w, "The review's details could not be rendered.", http.StatusInternalServerError)
		return
	}
	writeIncrementalHeaders(w, "text/html; charset=utf-8")
	_, _ = w.Write(body.Bytes())
}

func (a *app) reviewPage(w http.ResponseWriter, r *http.Request) {
	document := a.loadReviewDocument(w)
	if document == nil {
		return
	}
	review := document.FindReview(r.PathValue("id"))
	if review == nil || review.Deck == nil {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	report := a.reviewReports(ctx, document, []*saga.Review{review})[0]
	view := makeReviewPageView(document, review, report, reviewPageOptions{
		comparing: !a.rng.Observe(), token: a.mutationToken, notice: r.URL.Query().Get("notice"), local: reviewstate.LocalAuthor(ctx, document.Root),
		snapshot:   func(slide *saga.Slide) string { return a.reviewSnapshot(slide, report.Range) },
		visual:     nativeReviewSlideVisual,
		references: nativeReviewItemReferences,
		selections: func(item *saga.Item) int { return len(item.Selections) },
		checkpoint: func(plan *saga.Plan, phase string) *checkpointReviewView {
			return a.checkpointReview(ctx, document, plan, phase)
		},
	})
	// Opening a review gives the deck the whole review pane. Code and coverage
	// remain the same secondary surfaces implementation decks use; exact Items
	// carry reviewers to the review-range diff and affected Saga records.
	a.inShell(w, r, "review-page", view, reviewSurfaces{
		deckLabel: "Deck", reviewDeck: true, title: reviewNavTitle(review),
		codeHref: reviewHref(review.ID) + "/code", coverageHref: reviewHref(review.ID) + "/coverage",
	})
}

// Explicit native read seams let owned snapshots use the same view builder.
// Live handlers alone attach browser identity and mutation controls.
type reviewPageOptions struct {
	comparing            bool
	token, notice, local string
	snapshot             func(*saga.Slide) string
	visual               func(*saga.Slide) (bool, string, slideNotes)
	references           func(*saga.Item) int
	selections           func(*saga.Item) int
	openLines            map[string]int
	checkpoint           func(*saga.Plan, string) *checkpointReviewView
}

func nativeReviewItemReferences(item *saga.Item) int {
	count := 0
	for _, file := range item.Code {
		count += len(file.References)
	}
	return count
}
func nativeReviewSlideVisual(slide *saga.Slide) (bool, string, slideNotes) {
	aspect := ""
	if slide.MediaType == "image/svg+xml" {
		if data, err := os.ReadFile(filepath.Join(slide.Directory, filepath.FromSlash(slide.Entrypoint))); err == nil {
			aspect = svgAspectRatio(string(data))
		}
	}
	return visualPaper(slide.MediaType, slide.Directory, slide.Entrypoint), aspect, loadSlideNotes(slide.Directory, slide.Diagram, domID(slide.Target))
}
func makeReviewPageView(document *saga.Saga, review *saga.Review, report reviewstate.Report, options reviewPageOptions) reviewPageView {
	view := reviewPageView{
		Saga: document, Review: review, Report: report, Frozen: review.Merged != nil, Overview: makeDeckOverview(review.Deck, review.ID),
		Comparing: options.comparing, MutationToken: options.token, Notice: options.notice,
	}
	for _, plan := range document.Plans {
		if slices.Contains(plan.Reviews, review.ID) {
			view.Plans = append(view.Plans, planLink{Title: plan.Title, Href: planHref(plan.ID)})
		}
		for _, phase := range plan.Phases {
			if phase.IsCheckpoint() && phase.Checkpoint.Review == review.ID && view.Checkpoint == nil {
				view.Checkpoint = options.checkpoint(plan, phase.ID)
			}
		}
	}
	threads := reviewstate.Threads(review.Comments)
	lineThreads := options.openLines
	if lineThreads == nil {
		lineThreads = openLineThreads(threads)
	}
	itemLines := map[string]*reviewstate.ItemLines{}
	if report.Coverage != nil {
		for index := range report.Coverage.ItemLines {
			itemLines[report.Coverage.ItemLines[index].Target] = &report.Coverage.ItemLines[index]
		}
	}
	slideReports := map[string]reviewstate.SlideReport{}
	for _, slide := range report.Slides {
		slideReports[slide.ID] = slide
	}
	var sections deckSections
	for index, slide := range review.Deck.Slides {
		slideView := &reviewSlideView{
			SectionTitle: sections.next(&slide.SlideManifest),
			Front:        overviewSlideView{Title: slide.Title, Bullets: slide.FrontBullets()},
			Snapshot:     options.snapshot(slide), Slide: slide, DOMID: domID(slide.Target), VisualURL: reviewHref(review.ID) + "/visual/" + slide.ID,
			Interactive: slide.MediaType == "text/html" || slide.MediaType == "image/svg+xml", Position: index + 1, Report: slideReports[slide.ID],
		}
		paper, aspect, notes := options.visual(slide)
		slideView.Paper = paper
		if aspect != "" {
			slideView.VisualURL += "?saga_aspect=" + aspect
		}

		for _, decision := range slideView.Report.Decisions {
			slideView.OutOfDate = slideView.OutOfDate || decision.Currency == reviewstate.OutOfDate
		}
		slideView.Mine = ownDecision(slideView.Report, options.local)
		slideView.Threads = threadViewsFor(threads, slide.Target, review.ID, options.token, view.Frozen)
		bound := map[string]bool{}
		for _, item := range slide.Items {
			region := item.Hotspot
			if region == nil && item.Selector.Type == "region" {
				region = &saga.LandmarkRegion{X: item.Selector.X, Y: item.Selector.Y, Width: item.Selector.Width, Height: item.Selector.Height}
			}
			itemView := &reviewItemView{Selections: options.selections(item), Item: item, DOMID: domID(item.Target), Region: region, Threads: threadViewsFor(threads, item.Target, review.ID, options.token, view.Frozen), OpenLineThreads: lineThreads[item.Target]}
			if item.Selector.Type == "element" {
				itemView.Note, bound[item.Selector.ElementID] = notes.html[item.Selector.ElementID], true
			}
			if item.Record != "" {
				itemView.RecordHref, itemView.RecordLabel, itemView.RecordKind = recordHref(document, item.Record), recordLabel(item.Record), reviewRecordKind(item.Record)
			}
			if report.Range != nil {
				itemView.References = options.references(item)
				if itemView.References > 0 {
					itemView.DiffsHref = reviewHref(review.ID) + "/item-diffs?target=" + url.QueryEscape(item.Target)
					itemView.Lines = itemLines[item.Target]
				}
			}
			slideView.Items = append(slideView.Items, itemView)
		}
		byID := map[string]*reviewItemView{}
		for _, itemView := range slideView.Items {
			byID[itemView.Item.ID] = itemView
		}
		for _, itemView := range slideView.Items {
			if itemView.Item.Kind != "callout" {
				continue
			}
			itemView.About = byID[itemView.Item.About]
		}
		slideView.ElementNotes = notes.unbound(bound)
		view.Slides = append(view.Slides, slideView)
	}
	return view
}

// reviewSurfaces is what the Review side offers beside the deck: where its
// Code Diff and its coverage load from. A review's own range on a review's
// page; the comparison the reviewer was opened with on the index, which has
// no single range of its own.
type reviewSurfaces struct {
	deckLabel, codeHref, coverageHref, title string
	reviewDeck                               bool
}

// inShell renders a review surface inside the app shell, so the reviews sit
// beside the sidebar and the tabs like every other page.
func (a *app) inShell(w http.ResponseWriter, r *http.Request, name string, view any, surfaces reviewSurfaces) {
	body, err := renderNativeReviewBody(name, view)
	if err != nil {
		http.Error(w, "The review could not be rendered.", http.StatusInternalServerError)
		return
	}
	data, err := a.shell(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if surfaces.deckLabel != "" {
		data.DeckLabel = surfaces.deckLabel
	}
	data.ReviewDeck = surfaces.reviewDeck
	data.PageTitle = surfaces.title
	if surfaces.codeHref != "" || surfaces.coverageHref != "" {
		data.ReviewCodeHref, data.ReviewCoverageHref = surfaces.codeHref, surfaces.coverageHref
	}
	data.Reviews = body
	writeIncrementalHeaders(w, "text/html; charset=utf-8")
	a.renderPage(w, r, data, "The review could not be rendered.")
}

// renderNativeReviewBody is shared by live shell composition and prepared page
// families. It is called only after owned input lookup misses.
func renderNativeReviewBody(name string, view any) (template.HTML, error) {
	var body bytes.Buffer
	if err := reviewTemplates.ExecuteTemplate(&body, name, view); err != nil {
		return "", err
	}
	return template.HTML(body.String()), nil // #nosec G203 -- native templates.
}

// reviewCoverage renders every uncovered change as the diff row it is: a
// deleted line at the merge-base, an added line at the head, or a file event.
func reviewCoverage(covered *reviewstate.Coverage) *reviewCoverageView {
	view := &reviewCoverageView{Summary: covered.Summary, Stale: covered.StaleReferences}
	files := map[string]*reviewGapFile{}
	for _, file := range covered.UncoveredFiles {
		view.Files = append(view.Files, reviewGapFile{Path: file.Path, Locations: file.Locations})
	}
	for index := range view.Files {
		files[view.Files[index].Path] = &view.Files[index]
	}
	for _, atom := range covered.Uncovered {
		path := atom.Path
		if atom.Kind != "line" && atom.NewPath != "" {
			path = atom.NewPath
		}
		file := files[path]
		if file == nil {
			if file = files[atom.OldPath]; file == nil {
				continue
			}
		}
		if atom.Kind != "line" {
			file.Events = append(file.Events, coverage.DescribeAtom(atom))
			continue
		}
		line := reviewDiffLine{Kind: "add", New: strconv.Itoa(atom.Line), Text: atom.Content}
		if atom.Side == "old" {
			line = reviewDiffLine{Kind: "del", Old: strconv.Itoa(atom.Line), Text: atom.Content}
		}
		file.Lines = append(file.Lines, line)
	}
	return view
}

// threadViewsFor is the discussion of one slide or Item. Threads on code
// lines are left out: they show beside their lines in the diffs.
func threadViewsFor(threads []*reviewstate.Thread, target, reviewID, token string, frozen bool) []*reviewThreadView {
	var result []*reviewThreadView
	for _, thread := range threads {
		if thread.Root.Target != target || thread.Root.CodeLine != nil {
			continue
		}
		result = append(result, threadView(thread, reviewID, token, frozen))
	}
	return result
}

func threadView(thread *reviewstate.Thread, reviewID, token string, frozen bool) *reviewThreadView {
	view := &reviewThreadView{ID: thread.Root.ID, Target: thread.Root.Target, State: thread.State, ReviewID: reviewID, Token: token, Frozen: frozen}
	for _, comment := range append([]saga.ReviewComment{thread.Root}, thread.Replies...) {
		switch comment.AnnotationAction {
		case "create", "update":
			view.Annotation, view.Deleted, view.Anchor = true, false, comment.Anchor
		case "delete":
			view.Annotation, view.Deleted = true, true
		}
		view.Comments = append(view.Comments, reviewCommentView{ID: comment.ID, Author: reviewerSeat(comment.Reviewer), Body: markdown(comment.Body), CreatedAt: comment.CreatedAt, State: comment.State})
	}
	if view.Anchor != nil {
		if data, err := json.Marshal(view.Anchor); err == nil {
			view.AnchorJSON = string(data)
		}
	}
	return view
}

func reviewerSeat(reviewer saga.ReviewerIdentity) string {
	if reviewer.Kind == "ai" {
		return fmt.Sprintf("AI %s · %s · %s", reviewer.Name, reviewer.Agent, reviewer.Model)
	}
	return "Human"
}

// recordHref links a review Item's record into the living Saga: a report or
// deck node opens in place, a story opens its requirement page, and a term
// opens its page in the overview's vocabulary.
func recordHref(document *saga.Saga, record string) string {
	prefix := "urn:change-saga:" + document.Manifest.ID + ":"
	if planID := saga.PlanIDOf(record); planID != "" {
		if _, task, found := strings.Cut(record, ":task:"); found {
			return taskHref(planID, task)
		}
		return planHref(planID)
	}
	if id, ok := strings.CutPrefix(record, prefix+"story:"); ok {
		return "/requirements/" + id
	}
	if id, ok := strings.CutPrefix(record, prefix+"term:"); ok && !strings.Contains(id, ":") {
		return termHref(id)
	}
	return "/" + sagaHref(record)
}

func recordLabel(record string) string {
	parts := strings.Split(record, ":")
	if len(parts) < 2 {
		return record
	}
	return parts[len(parts)-2] + " " + parts[len(parts)-1]
}

func reviewRecordKind(record string) string {
	parts := strings.Split(record, ":")
	if len(parts) < 2 {
		return "Record"
	}
	switch parts[len(parts)-2] {
	case "story":
		return "Story"
	case "feature":
		return "Feature"
	case "task":
		return "Task"
	default:
		return "Record"
	}
}

// referenceDiff is the diff of one Item's code reference against the
// review's base: the hunks between the merge-base and the head that touch the
// referenced lines as they are at the head.
func (a *app) referenceDiff(ctx context.Context, resolver *coderesolve.Resolver, reference coderef.Reference, rng reviewstate.Range) *reviewDiffView {
	return newReviewDiffs(a.sourceDir, resolver, rng).referenceDiff(ctx, reference)
}

// diffLinesTouching keeps the hunks of a unified patch whose new-side range
// overlaps start..end (every hunk for a whole file, start 0).
func diffLinesTouching(patch string, start, end int) []reviewDiffLine {
	var result, hunk []reviewDiffLine
	keep := false
	oldLine, newLine := 0, 0
	flush := func() {
		if keep {
			result = append(result, hunk...)
		}
		hunk, keep = nil, false
	}
	scanner := bufio.NewScanner(strings.NewReader(patch))
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	inHunk := false
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "@@") {
			flush()
			inHunk = true
			oldStart, oldCount, newStart, newCount := parseHunkHeader(line)
			oldLine, newLine = oldStart, newStart
			last := newStart + newCount - 1
			if newCount == 0 {
				last = newStart
			}
			keep = start == 0 || (newStart <= end && last >= start) || (oldCount > 0 && newCount == 0 && newStart >= start-1 && newStart <= end)
			hunk = append(hunk, reviewDiffLine{Kind: "hunk", Text: line})
			continue
		}
		if !inHunk || strings.HasPrefix(line, "\\") {
			continue
		}
		switch {
		case strings.HasPrefix(line, "+"):
			hunk = append(hunk, reviewDiffLine{Kind: "add", New: strconv.Itoa(newLine), Text: line[1:]})
			newLine++
		case strings.HasPrefix(line, "-"):
			hunk = append(hunk, reviewDiffLine{Kind: "del", Old: strconv.Itoa(oldLine), Text: line[1:]})
			oldLine++
		case strings.HasPrefix(line, " "):
			hunk = append(hunk, reviewDiffLine{Kind: "ctx", Old: strconv.Itoa(oldLine), New: strconv.Itoa(newLine), Text: line[1:]})
			oldLine++
			newLine++
		default:
			inHunk = false
		}
	}
	flush()
	return result
}

func parseHunkHeader(line string) (oldStart, oldCount, newStart, newCount int) {
	fields := strings.Fields(line)
	parse := func(value string) (int, int) {
		value = strings.TrimLeft(value, "-+")
		first, second, found := strings.Cut(value, ",")
		start, _ := strconv.Atoi(first)
		count := 1
		if found {
			count, _ = strconv.Atoi(second)
		}
		return start, count
	}
	if len(fields) >= 3 {
		oldStart, oldCount = parse(fields[1])
		newStart, newCount = parse(fields[2])
	}
	return
}

// reviewVisual serves one review slide's visual with the fragment CSP.
func (a *app) reviewVisual(w http.ResponseWriter, r *http.Request) {
	document := a.loadReviewDocument(w)
	if document == nil {
		return
	}
	review := document.FindReview(r.PathValue("id"))
	if review == nil || review.Deck == nil {
		http.NotFound(w, r)
		return
	}
	slide := review.Slide(r.PathValue("slide"))
	if slide == nil {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(slide.Directory, filepath.FromSlash(slide.Entrypoint))
	if filepath.Dir(path) != filepath.Clean(slide.Directory) {
		http.Error(w, "invalid slide visual", http.StatusBadRequest)
		return
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Security-Policy", authoredContentPolicy)
	w.Header().Set("Cache-Control", "no-store")
	contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(path)))
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	serveSlideVisual(w, r, filepath.Base(path), contentType, info.ModTime(), file, a.sagaTheme())
}

// reviewMutation checks the session token and form of a review write. The
// browser reviewer records its human user's own decisions; AI reviewers
// record theirs through the CLI with their seat.
func (a *app) reviewMutation(w http.ResponseWriter, r *http.Request) (*saga.Review, string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return nil, "", false
	}
	if a.mutationToken == "" || r.PostForm.Get("token") != a.mutationToken {
		http.Error(w, "missing or invalid mutation token", http.StatusForbidden)
		return nil, "", false
	}
	document := a.loadReviewDocument(w)
	if document == nil {
		return nil, "", false
	}
	review := document.FindReview(r.PathValue("id"))
	if review == nil {
		http.NotFound(w, r)
		return nil, "", false
	}
	if review.Merged != nil {
		http.Error(w, "This review is history: its change has landed.", http.StatusConflict)
		return nil, "", false
	}
	rng, err := reviewstate.ResolveRange(r.Context(), a.sourceDir, review)
	if err != nil {
		http.Error(w, "The review's head could not be read: "+err.Error(), http.StatusConflict)
		return nil, "", false
	}
	return review, rng.HeadOID, true
}

func (a *app) reviewDecision(w http.ResponseWriter, r *http.Request) {
	review, head, ok := a.reviewMutation(w, r)
	if !ok {
		return
	}
	slide := r.PostForm.Get("slide")
	outcome, err := reviewstore.Record(a.root, reviewstore.Decision{
		CheckSnapshot: a.reviewSnapshotCheck(r, head), Review: review.ID, Slide: slide, State: r.PostForm.Get("state"),
		Reviewer: saga.ReviewerIdentity{Kind: "human"}, Commit: head, Body: r.PostForm.Get("body"),
	})
	if err != nil {
		reviewWriteError(w, err)
		return
	}
	savedTarget := slide
	if found := review.Slide(slide); found != nil {
		savedTarget = found.Target
	}
	if a.reviewSavedOutcome(w, r, review.ID, outcome.Approval.ID, savedTarget, outcome.Recorded) {
		return
	}
	target := ""
	if found := review.Slide(slide); found != nil {
		target = "#" + domID(found.Target)
	}
	http.Redirect(w, r, reviewHref(review.ID)+target, http.StatusSeeOther)
}

// ownDecision is the browser reviewer's live decision on a slide: the human
// seat recorded as the local Git user, the seat its decisions join.
func ownDecision(report reviewstate.SlideReport, local string) *reviewstate.DecisionReport {
	for index := range report.Decisions {
		decision := &report.Decisions[index]
		if decision.Reviewer.Kind == "human" && (decision.Author == "" || decision.Author == gitattribution.Unavailable || strings.EqualFold(decision.Author, local)) {
			return decision
		}
	}
	return nil
}

func (a *app) reviewComment(w http.ResponseWriter, r *http.Request) {
	review, head, ok := a.reviewMutation(w, r)
	if !ok {
		return
	}
	// A comment on code lines, or a reply in such a thread, names the range
	// its diff was shown at instead of a slide's snapshot.
	if r.PostForm.Has("head") {
		a.reviewLineComment(w, r, review)
		return
	}
	var anchor *saga.ReviewAnchor
	if source := strings.TrimSpace(r.PostForm.Get("anchor")); source != "" {
		var decoded saga.ReviewAnchor
		if err := json.Unmarshal([]byte(source), &decoded); err != nil {
			http.Error(w, "The annotation anchor is invalid.", http.StatusBadRequest)
			return
		}
		anchor = &decoded
	}
	comment, err := reviewstore.Comment(a.root, reviewstore.Remark{
		CheckSnapshot: a.reviewSnapshotCheck(r, head), Review: review.ID, Target: r.PostForm.Get("target"), ReplyTo: r.PostForm.Get("reply_to"),
		Body: r.PostForm.Get("body"), State: r.PostForm.Get("state"),
		Anchor: anchor, AnnotationAction: r.PostForm.Get("annotation_action"),
		Reviewer: saga.ReviewerIdentity{Kind: "human"}, Commit: head,
	})
	if err != nil {
		reviewWriteError(w, err)
		return
	}
	if a.reviewSaved(w, r, review.ID, comment.ID, comment.Target) {
		return
	}
	http.Redirect(w, r, reviewHref(review.ID)+"#"+domID(comment.Target), http.StatusSeeOther)
}

// reviewAnnotations returns only the visual collaboration layer. Keeping this
// projection separate lets the authored slide remain the first paint while
// preserving exact, append-only annotation records in the Saga repository.
func (a *app) reviewAnnotations(w http.ResponseWriter, r *http.Request) {
	document := a.loadReviewDocument(w)
	if document == nil {
		return
	}
	review := document.FindReview(r.PathValue("id"))
	if review == nil {
		http.NotFound(w, r)
		return
	}
	response := projectReviewAnnotations(review, false, nil)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, "The annotations could not be rendered.", http.StatusInternalServerError)
	}
}

// reviewsForHead summarizes the reviews of the compared head for the Change
// tab, which shows the living layers read-only beside them.
func (a *app) reviewsForHead(ctx context.Context, document *saga.Saga, headOID string) ([]reviewSummaryView, bool) {
	var result []reviewSummaryView
	eligible := true
	for _, report := range a.reviewReports(ctx, document, document.Reviews) {
		// Preserve read eligibility BEFORE matching can discard an unread range.
		eligible = eligible && report.ReadEligible
		if matchingReview(report, headOID) {
			result = append(result, reviewSummaryView{Report: report, Href: reviewHref(report.ID), Matches: true})
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Report.ID < result[j].Report.ID })
	return result, eligible
}

func newMutationToken() (string, error) {
	var value [32]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(value[:]), nil
}

var reviewTemplates = template.Must(template.New("reviews").Funcs(templateFuncs()).Funcs(template.FuncMap{
	"reviewState":     func(state string) string { return strings.ReplaceAll(state, "_", " ") },
	"reviewDetailsID": reviewDetailsID,
	"reviewCommentForm": func(page reviewPageView, target, label string) reviewCommentFormView {
		return reviewCommentFormView{ReviewID: page.Review.ID, Token: page.MutationToken, Target: target, Label: label, Frozen: page.Frozen, ReadOnly: page.ReadOnly}
	},
	"reviewSlideMenu": func(page reviewPageView, slide *reviewSlideView) reviewSlideMenuView {
		return reviewSlideMenuView{Page: page, Slide: slide}
	},
	"reviewer": func(decision reviewstate.DecisionReport) string {
		if decision.Reviewer.Kind == "ai" {
			return fmt.Sprintf("AI %s (%s, %s) for %s", decision.Reviewer.Name, decision.Reviewer.Agent, decision.Reviewer.Model, decision.Author)
		}
		return decision.Author
	},
}).Parse(deckSectionTemplates + essayTemplates + deprecationTemplates + sideLinksTemplate + deckOverviewTemplates + reviewTemplateSource + planTemplateSource + elementNoteTemplates + directoryTemplates + documentationTemplates + whiteboardTemplates + technicalERDTemplates + technicalSelectionTemplates + reviewLineTemplates))

// reviewTemplateSource renders the review index and one review. Plain forms
// post decisions and comments, so the page works without script.
const reviewTemplateSource = `{{define "review-readonly-notice"}}<p class="review-notice" data-review-readonly>Read-only snapshot; comments and approvals unavailable.</p>{{end}}
{{define "review-summary"}}<article class="review-summary{{if .Matches}} matching{{end}}"{{if .Hidden}} hidden{{end}} data-review-summary="{{.Report.ID}}" data-directory-linked="{{.Report.ID}}"><header><a href="{{.Href}}"><strong>{{.Report.Title}}</strong></a>{{with .Report.PullRequest}}{{if .Number}} <span class="review-pr">#{{.Number}}</span>{{end}}{{end}}{{if eq .Report.State "merged"}} <span class="review-badge merged" data-review-state-badge="merged">Merged</span>{{else}} <span class="review-badge open">open</span>{{end}}</header><div class="review-summary-details" id="{{reviewDetailsID .Report.ID}}">{{if .DetailsHref}}<p class="review-loading" role="status"><span class="surface-spinner" aria-hidden="true"></span>Loading decisions and coverage…</p>{{else}}{{template "review-summary-body" .Report}}{{end}}</div></article>{{end}}
{{define "review-summary-body"}}{{template "review-range" .}}{{with .Coverage}}<p class="coverage-totals" data-review-coverage-summary data-uncovered="{{.Summary.Uncovered}}">{{.Summary.Covered}} of {{.Summary.Total}} changed lines explained by the deck{{if .Summary.Uncovered}} · <span class="gap">{{.Summary.Uncovered}} unexplained</span>{{end}}{{if .Summary.Stale}} · <span class="gap">{{.Summary.Stale}} stale</span>{{end}}</p>{{end}}<ol class="review-slide-states">{{range .Slides}}<li data-review-slide-state="{{.ID}}"><span class="review-slide-title">{{.Title}}</span>{{range .Decisions}}<span class="review-decision-chip {{.State}}{{if eq .Currency "out_of_date"}} out-of-date{{end}}" data-decision-state="{{.State}}" data-currency="{{.Currency}}">{{reviewState .State}}{{if eq .Currency "out_of_date"}} · out of date{{end}}</span>{{else}}<span class="review-decision-chip none">no decision</span>{{end}}{{if .OpenThreads}}<span class="review-threads">{{.OpenThreads}} open {{if eq .OpenThreads 1}}thread{{else}}threads{{end}}</span>{{end}}</li>{{end}}</ol>{{end}}
{{define "review-summary-update"}}<div hx-swap-oob="innerHTML:#{{.DetailsID}}">{{template "review-summary-body" .Report}}</div><div hx-swap-oob="innerHTML:#{{.Range.ID}}">{{template "directory-cell" .Range}}</div><div hx-swap-oob="innerHTML:#{{.Decisions.ID}}">{{template "directory-cell" .Decisions}}</div><div hx-swap-oob="innerHTML:#{{.OutOfDate.ID}}">{{template "directory-cell" .OutOfDate}}</div>{{end}}
{{define "review-range"}}<p class="review-range">{{with .Range}}{{if .Frozen}}Frozen at <code>{{short .BaseOID}}</code>..<code>{{short .HeadOID}}</code>{{else}}<code>{{short .BaseOID}}</code>..<code>{{short .HeadOID}}</code> · head follows <code>{{.Following}}</code>{{end}}{{end}}{{with .Merged}} · landed as <code>{{short .Landed}}</code>{{end}}{{range .Diagnostics}}<span class="review-diagnostic">{{.}}</span>{{end}}</p>{{end}}
{{define "review-index"}}{{if .ReadOnly}}{{template "review-readonly-notice" .}}{{end}}<div class="review-surface" data-review-index><header class="review-top"><h1>Reviews</h1><p>Each pull request has one review: a slide deck explaining what the change did and why. Approvals and comments happen only here, per slide. The Saga itself is documentation.</p></header>{{template "directory" .Directory}}<noscript><p class="review-noscript">Decisions and coverage load as each review comes into view. <a href="/reviews?details=all">Show every review's decisions and coverage</a>.</p></noscript>{{if .Reviews}}<h2 class="review-detail-heading">Slide by slide</h2>{{end}}<main class="review-main">{{range .Reviews}}{{template "review-summary" .}}{{end}}</main></div>{{end}}
{{define "review-diff"}}<div data-deprecation-load hx-get="/api/deprecations?compact=1&amp;ref={{urlquery .Head}}:{{urlquery .Path}}" hx-trigger="load, saga:deprecations" hx-target="this" hx-swap="innerHTML" aria-live="polite"></div><figure class="review-diff" data-review-diff="{{.Location}}" data-review-diff-path="{{.Path}}" data-review-diff-base="{{.Base}}" data-review-diff-head="{{.Head}}"><figcaption><code>{{.Path}}</code> <span class="review-location">{{.Location}}</span></figcaption>{{if .Note}}<p class="review-note">{{.Note}}</p>{{end}}{{if .Lines}}<table><tbody>{{range .Lines}}<tr class="review-line {{.Kind}}">{{if eq .Kind "hunk"}}<td colspan="3" class="review-hunk">{{.Text}}</td>{{else}}<td class="review-lineno">{{.Old}}</td><td class="review-lineno">{{.New}}</td><td class="review-code"><code>{{if eq .Kind "add"}}+{{else if eq .Kind "del"}}-{{else}} {{end}}{{.Text}}</code></td>{{end}}</tr>{{end}}</tbody></table>{{end}}</figure>{{end}}
{{define "review-threads"}}{{range .}}<article class="review-thread {{.State}}" id="thread-{{.ID}}" data-review-thread="{{.ID}}" data-review-target="{{.Target}}" data-thread-state="{{.State}}"><header class="review-thread-head"><strong>Discussion</strong><span>{{.State}}</span></header>{{range .Comments}}<div class="review-comment" id="comment-{{.ID}}"><div class="review-comment-meta">{{.Author}} · <time datetime="{{.CreatedAt.Format "2006-01-02T15:04:05Z07:00"}}">{{.CreatedAt.Format "2006-01-02 15:04 MST"}}</time>{{if .State}} · {{.State}}{{end}}</div><div class="review-comment-body">{{.Body}}</div></div>{{end}}{{if and (not .Frozen) (not .ReadOnly)}}<details class="review-compose review-reply"><summary>Reply</summary><form hx-boost="false" class="review-comment-form" method="post" action="/reviews/{{.ReviewID}}/comment" data-review-reply-form="{{.ID}}"><input type="hidden" name="token" value="{{.Token}}"><input type="hidden" name="reply_to" value="{{.ID}}"><label><span>Reply to discussion</span><textarea name="body" required rows="3"></textarea></label><button type="submit">Reply</button></form></details>{{end}}</article>{{end}}{{end}}
{{define "review-comment-form"}}{{if and (not .Frozen) (not .ReadOnly)}}<details class="review-compose"><summary>Add comment</summary><form hx-boost="false" class="review-comment-form" method="post" action="/reviews/{{.ReviewID}}/comment" data-review-comment-form="{{.Target}}"><input type="hidden" name="token" value="{{.Token}}"><input type="hidden" name="target" value="{{.Target}}"><label><span>Comment on {{.Label}}</span><textarea name="body" required rows="3"></textarea></label><button type="submit">Comment</button></form></details>{{end}}{{end}}
{{define "review-item-diffs"}}{{if .Unreadable}}<p class="review-note">This review's range cannot be read here: {{.Unreadable}}</p>{{end}}{{range .Diffs}}{{template "review-diff" .}}{{if .Truncated}}<p class="review-note">{{.Truncated}} more lines of this diff are not shown here; the Code Diff tab shows the whole file.</p>{{end}}{{end}}{{with .More}}<div class="review-item-diffs" data-review-item-diffs-href="{{.Href}}" data-review-more-diffs><button type="button" class="review-more-diffs">Show more linked code ({{.Remaining}} more {{if eq .Remaining 1}}reference{{else}}references{{end}})</button></div>{{end}}{{end}}
{{define "review-item-panel"}}<section class="review-item-panel" data-review-item-panel="{{.Item.ID}}" data-review-target="{{.Item.Target}}"><header><p class="eyebrow">{{if eq .Item.Kind "callout"}}Surprise{{else if eq .Item.Kind "risk"}}Risk{{else}}Slide element{{end}}</p><h2>{{.Item.Label}}</h2>{{if .Item.Body}}<p class="review-callout-body">{{.Item.Body}}</p>{{end}}{{with .About}}<p class="review-callout-about">About <a href="#{{.DOMID}}">{{.Item.Label}}</a></p>{{end}}<p>{{.Item.Description}}</p></header>{{if .Note}}<div class="element-note-markdown review-item-note">{{.Note}}</div>{{end}}{{if .RecordHref}}<p class="review-record">Affected documentation: <a href="{{.RecordHref}}" data-review-record="{{.Item.Record}}">{{.RecordLabel}}</a></p>{{end}}<p class="review-line-count" data-review-line-count-for="{{.Item.Target}}"{{if not .OpenLineThreads}} hidden{{end}}><svg class="i" aria-hidden="true" focusable="false"><use href="#i-comment"></use></svg><span data-review-line-count>{{.OpenLineThreads}}</span> <span data-review-line-count-label>open line {{if eq .OpenLineThreads 1}}comment{{else}}comments{{end}}</span></p>{{if .DiffsHref}}<div class="review-item-diffs" data-review-item-diffs-href="{{.DiffsHref}}"><p class="diff-placeholder">Loading {{.References}} linked code {{if eq .References 1}}reference{{else}}references{{end}}…</p></div>{{else}}<p class="review-note">This element links no changed code.</p>{{end}}<div data-review-threads-for="{{.Item.Target}}">{{template "review-threads" .Threads}}</div></section>{{end}}
{{define "review-item-affordance"}}{{template "documentation-control" (documentationControl .Item.Documentation .Item.Target .Selections)}}<span class="landmark-affordance review-item-affordance" data-landmark-affordance>{{if and (eq .Item.Kind "callout") .References}}<span class="callout-mark" title="Surprise"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-alert"></use></svg></span>{{end}}<a class="permalink" href="#{{.DOMID}}" aria-label="Link to {{.Item.Label}}" title="Copy link"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-link"></use></svg></a>{{if .RecordHref}}<button type="button" class="icon-button story-button" data-open-stories="review-record-{{.DOMID}}" aria-label="Open affected documentation for {{.Item.Label}}" title="Affected {{.RecordKind}}"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-story"></use></svg></button>{{end}}{{if .References}}<button type="button" class="icon-button diff-button" data-open-diffs="review-item-{{.DOMID}}" aria-label="{{with .Lines}}Open linked code with {{.Added}} {{if eq .Added 1}}addition{{else}}additions{{end}} and {{.Deleted}} {{if eq .Deleted 1}}deletion{{else}}deletions{{end}}{{else}}Open {{.References}} code {{if eq .References 1}}reference{{else}}references{{end}}{{end}} for {{.Item.Label}}" title="Linked code"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-diff"></use></svg><span class="review-line-count-badge" data-review-line-count-for="{{.Item.Target}}" title="Open line comments"{{if not .OpenLineThreads}} hidden{{end}}><svg class="i" aria-hidden="true" focusable="false"><use href="#i-comment"></use></svg><span data-review-line-count>{{.OpenLineThreads}}</span></span>{{with .Lines}}<span class="diff-counts"><span class="add">+{{.Added}}</span><span class="del">−{{.Deleted}}</span></span>{{else}}<span>{{.References}}</span>{{end}}</button>{{else}}{{if eq .Item.Kind "callout"}}<button type="button" class="icon-button diff-button callout-button" data-open-diffs="review-item-{{.DOMID}}" aria-label="Open surprise: {{.Item.Label}}" title="Surprise"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-alert"></use></svg></button>{{else}}<button type="button" class="icon-button diff-button" data-open-diffs="review-item-{{.DOMID}}" aria-label="Open details for {{.Item.Label}}" title="Item details"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-more"></use></svg></button>{{end}}{{end}}</span>{{end}}
{{define "review-slide-menu"}}{{$mine := .Slide.Mine}}{{if and (not .Page.Frozen) (not .Page.ReadOnly)}}<form hx-boost="false" class="review-decision-quick" method="post" action="/reviews/{{.Page.Review.ID}}/decision" data-review-decision-form="{{.Slide.Slide.ID}}" data-review-mine="{{with $mine}}{{.State}}{{else}}none{{end}}"><input type="hidden" name="token" value="{{.Page.MutationToken}}"><input type="hidden" name="slide" value="{{.Slide.Slide.ID}}"><input type="hidden" name="snapshot" value="{{.Slide.Snapshot}}">{{if and $mine (eq $mine.State "approved") (ne $mine.Currency "out_of_date")}}<button class="review-decision-state approved" type="button" disabled data-review-approve data-review-approved title="You approved this slide at {{short $mine.Commit}}">Approved <span aria-hidden="true">✓</span></button>{{else}}<button class="review-decision approve" type="submit" name="state" value="approved" data-review-approve aria-label="Approve {{.Slide.Slide.Title}}{{if and $mine (eq $mine.State "approved")}} again{{end}}" title="{{if and $mine (eq $mine.State "approved")}}Approve again: your approval is out of date{{else}}Approve{{end}}"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-approve"></use></svg></button>{{end}}{{with $mine}}<button class="review-decision withdraw" type="submit" name="state" value="none" data-review-unapprove aria-label="{{if eq .State "approved"}}Withdraw approval of{{else}}Withdraw request for changes on{{end}} {{$.Slide.Slide.Title}}" title="{{if eq .State "approved"}}Withdraw approval{{else}}Withdraw request for changes{{end}}"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-undo"></use></svg></button>{{end}}</form>{{end}}<details class="review-slide-menu"><summary class="{{if or .Page.Frozen .Page.ReadOnly}}icon-button review-history{{else}}review-decision reject{{end}}" aria-label="{{if or .Page.Frozen .Page.ReadOnly}}Review decisions for{{else}}Request changes on{{end}} {{.Slide.Slide.Title}}" title="{{if or .Page.Frozen .Page.ReadOnly}}Review decisions{{else}}Request changes{{end}}">{{if or .Page.Frozen .Page.ReadOnly}}<svg class="i" aria-hidden="true" focusable="false"><use href="#i-clock"></use></svg>{{else}}<svg class="i" aria-hidden="true" focusable="false"><use href="#i-reject"></use></svg>{{end}}</summary><div class="review-slide-panel"><header><p class="eyebrow">Review slide</p><h2>{{.Slide.Slide.Title}}</h2><p>{{.Slide.Slide.Takeaway}}</p></header><ul class="review-decision-list">{{range .Slide.Report.Decisions}}<li class="review-decision-row {{.State}}{{if eq .Currency "out_of_date"}} out-of-date{{end}}" data-decision-state="{{.State}}" data-currency="{{.Currency}}"><strong>{{reviewState .State}}</strong> by {{reviewer .}} at <code>{{short .Commit}}</code>{{if eq .Currency "out_of_date"}} <span class="review-out-of-date" data-out-of-date>Out of date</span>{{else if eq .Currency "unknown"}} <span class="review-unknown">currency unknown</span>{{end}}{{if .Reasons}}<ul class="review-reasons">{{range .Reasons}}<li>{{.}}</li>{{end}}</ul>{{end}}{{if .Body}}<p class="review-body">{{.Body}}</p>{{end}}{{if and $mine (eq .ID $mine.ID) (not $.Page.Frozen) (not $.Page.ReadOnly)}}<form hx-boost="false" class="review-decision-withdraw" method="post" action="/reviews/{{$.Page.Review.ID}}/decision"><input type="hidden" name="token" value="{{$.Page.MutationToken}}"><input type="hidden" name="slide" value="{{$.Slide.Slide.ID}}"><input type="hidden" name="snapshot" value="{{$.Slide.Snapshot}}"><button type="submit" name="state" value="none" data-review-withdraw>{{if eq .State "approved"}}Withdraw approval{{else}}Withdraw request for changes{{end}}</button></form>{{end}}</li>{{else}}<li class="review-decision-row none">No decision yet</li>{{end}}</ul>{{if and (not .Page.Frozen) (not .Page.ReadOnly)}}<form hx-boost="false" class="review-decision-form" method="post" action="/reviews/{{.Page.Review.ID}}/decision"><input type="hidden" name="token" value="{{.Page.MutationToken}}"><input type="hidden" name="slide" value="{{.Slide.Slide.ID}}"><input type="hidden" name="snapshot" value="{{.Slide.Snapshot}}"><label><span>What needs to change?</span><textarea name="body" rows="3" required></textarea></label><div class="review-decision-buttons"><button type="submit" name="state" value="changes_requested" data-review-request-changes>Request changes</button></div></form>{{end}}<details class="review-source"><summary>Source and currency</summary>{{template "review-range" .Page.Report}}</details></div></details><details class="review-slide-comment"><summary class="icon-button review-comment" aria-label="{{if or .Page.Frozen .Page.ReadOnly}}Discussion on{{else}}Comment on{{end}} {{.Slide.Slide.Title}}" title="{{if or .Page.Frozen .Page.ReadOnly}}Discussion{{else}}Comment{{end}}"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-comment"></use></svg><span class="review-line-count-badge" data-review-line-count-for="{{.Slide.Slide.Target}}" title="Open line comments on this slide"{{if not .Slide.Report.OpenLineThreads}} hidden{{end}}><span data-review-line-count>{{.Slide.Report.OpenLineThreads}}</span></span></summary><div class="review-slide-panel"><div data-review-threads-for="{{.Slide.Slide.Target}}">{{template "review-threads" .Slide.Threads}}</div>{{template "review-comment-form" (reviewCommentForm .Page .Slide.Slide.Target .Slide.Slide.Title)}}</div></details>{{end}}
{{define "review-page"}}{{if .ReadOnly}}{{template "review-readonly-notice" .}}{{end}}{{$page := .}}{{if not .Slides}}<div class="review-surface review-empty" data-review-empty="{{.Review.ID}}"><header class="review-top"><h1>{{.Review.Title}}</h1>{{with .Review.PullRequest}}<p class="review-deck-pr">{{if .URL}}<a href="{{.URL}}">{{if .Number}}Pull request #{{.Number}}{{else}}{{.URL}}{{end}}</a>{{else}}Pull request #{{.Number}}{{end}}</p>{{end}}</header><p class="app-empty">This review has no slides yet. Publish the first with <code>change-saga apply-slide --review {{.Review.ID}} --from SLIDE.json</code>.</p><section class="deck-viewer review-empty-viewer" data-deck-viewer aria-label="{{.Review.Title}}"><div class="deck-viewer-canvas"><div class="deck-viewer-stage">{{template "deck-overview" .Overview}}</div></div><footer class="deck-viewer-header">{{template "deck-face-controls" .}}</footer></section></div>{{else}}<div class="review-deck-page" data-review="{{.Review.ID}}"{{if not .ReadOnly}} data-review-token="{{.MutationToken}}"{{end}} data-review-deck><nav class="review-deck-rail slide-side" aria-label="Review slides"><div class="review-sidebar-header"><a class="sidebar-title" href="/">{{.Saga.Manifest.Title}}</a>{{template "side-links" "review"}}</div><a class="review-deck-title" href="/reviews">{{.Review.Title}}</a>{{range .Plans}}<p class="review-deck-pr" data-review-plan>Implements <a href="{{.Href}}">{{.Title}}</a></p>{{end}}{{with .Checkpoint}}{{template "checkpoint-review-link" .}}{{end}}{{with .Review.PullRequest}}<p class="review-deck-pr">{{if .URL}}<a href="{{.URL}}">{{if .Number}}Pull request #{{.Number}}{{else}}{{.URL}}{{end}}</a>{{else}}Pull request #{{.Number}}{{end}}</p>{{end}}<section class="slide-rail-deck"><h2><a class="review-overview-link" href="#{{.Overview.DOMID}}">Review deck</a></h2><ol class="review-thumbnail-list slide-thumbnail-list">{{range $index,$slide := .Slides}}<li>{{template "slide-section-divider" .SectionTitle}}<div class="slide-thumbnail-card{{if eq $index 0}} active{{end}}" data-slide-thumbnail-card><span class="slide-thumbnail-caption"><span class="slide-thumbnail-title">{{.Slide.Title}}</span><span class="slide-thumbnail-status" role="img" data-review-state="{{range .Report.Decisions}}{{.State}}{{else}}none{{end}}" aria-label="{{range .Report.Decisions}}{{reviewState .State}}{{if eq .Currency "out_of_date"}}; out of date{{end}}{{else}}Not reviewed{{end}}{{if .Report.OpenThreads}}; {{.Report.OpenThreads}} open threads{{end}}" title="{{range .Report.Decisions}}{{reviewState .State}}{{if eq .Currency "out_of_date"}} · out of date{{end}}{{else}}Not reviewed{{end}}{{if .Report.OpenThreads}} · {{.Report.OpenThreads}} open{{end}}"></span></span><button type="button" class="slide-thumbnail-hit" data-slide-thumbnail data-slide-target="{{.Slide.Target}}" aria-current="{{if eq $index 0}}true{{else}}false{{end}}" aria-label="Show slide: {{.Slide.Title}}"></button></div></li>{{end}}</ol></section></nav><section class="deck-viewer review-deck-viewer" data-deck-viewer aria-label="{{.Review.Title}}"><div class="deck-viewer-canvas"><div class="deck-viewer-stage">{{template "deck-overview" .Overview}}{{range $index,$slide := .Slides}}<section class="deck-viewer-slide review-deck-slide{{if eq $index 0}} active{{end}}{{if .OutOfDate}} out-of-date{{end}}" data-deck-slide data-deck-target="{{$page.Review.Deck.Target}}" data-deck-role="review" data-deck-title="{{$page.Review.Title}}" data-slide-title="{{.Slide.Title}}"{{if not $page.ReadOnly}} data-review-snapshot="{{.Snapshot}}"{{end}} data-slide-target="{{.Slide.Target}}"{{if ne $index 0}} hidden{{end}}>{{template "slide-front" .Front}}<article class="fragment review-fragment" id="{{.DOMID}}" data-target="{{.Slide.Target}}" data-fragment-title="{{.Slide.Title}}" tabindex="0">{{template "deprecation-target" .Slide.Target}}<div class="fragment-head"><div class="fragment-actions">{{if .Items}}<div class="landmark-menu"><button type="button" data-landmark-menu-toggle aria-expanded="false" aria-label="Jump to a marked place" title="Marked places"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-list"></use></svg></button><div class="landmark-list" hidden>{{range .Items}}<div><a href="#{{.DOMID}}">{{.Item.Label}}</a>{{template "review-item-affordance" .}}</div>{{end}}</div></div>{{end}}<a class="permalink" href="#{{.DOMID}}" aria-label="Link to {{.Slide.Title}}" title="Copy link"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-link"></use></svg></a>{{if and (not $page.Frozen) (not $page.ReadOnly)}}<button class="icon-button annotation-tools-toggle" type="button" data-review-annotation-toggle="{{.Slide.Target}}" aria-expanded="false" aria-controls="review-annotation-toolbox" aria-label="Show annotation tools for {{.Slide.Title}}" title="Annotate"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-marker"></use></svg></button>{{end}}{{template "review-slide-menu" (reviewSlideMenu $page .)}}</div></div>{{range .Items}}<span id="{{.DOMID}}" class="landmark-target" data-review-item="{{.Item.ID}}" data-item-kind="{{.Item.Kind}}" data-landmark-target data-landmark-anchor="{{.DOMID}}" data-landmark-type="{{.Item.Selector.Type}}" data-element-id="{{.Item.Selector.ElementID}}" data-heading-id="{{.Item.Selector.HeadingID}}" data-exact="{{.Item.Selector.Exact}}" data-prefix="{{.Item.Selector.Prefix}}" data-suffix="{{.Item.Selector.Suffix}}"><template data-landmark-affordance-template>{{template "review-item-affordance" .}}</template>{{if or .Region (eq .Item.Selector.Type "element")}}{{template "element-note-template" .Popover}}{{end}}</span><template id="review-item-{{.DOMID}}">{{template "review-item-panel" .}}{{template "review-comment-form" (reviewCommentForm $page .Item.Target .Item.Label)}}</template>{{if .RecordHref}}<template id="review-record-{{.DOMID}}"><section class="story-links"><h2>Affected documentation</h2><p>This exact slide element links to the living Saga record below.</p><ul><li><strong><a href="{{.RecordHref}}" data-review-record="{{.Item.Record}}">{{.RecordLabel}}</a></strong><p>{{.Item.Description}}</p></li></ul></section></template>{{end}}{{end}}{{template "element-note-targets" .ElementNotes}}<div class="fragment-stage">{{if .Interactive}}<iframe class="fragment-frame" data-fragment-frame sandbox="allow-scripts" src="{{.VisualURL}}" title="{{.Slide.Title}}" data-slide-visual{{if .Paper}} data-slide-paper{{end}}></iframe>{{else}}<img class="fragment-image" src="{{.VisualURL}}" alt="{{.Slide.Title}}" data-slide-visual{{if .Paper}} data-slide-paper{{end}}>{{end}}{{range .Items}}{{if .Region}}<div class="landmark-hotspot{{if eq .Item.Kind "callout"}} callout-hotspot{{end}}" data-landmark-visual="{{.DOMID}}" data-x="{{.Region.X}}" data-y="{{.Region.Y}}" data-width="{{.Region.Width}}" data-height="{{.Region.Height}}">{{template "review-item-affordance" .}}</div>{{end}}{{end}}</div></article></section>{{end}}<nav class="deck-viewer-controls" aria-label="Slide navigation"><button type="button" class="slide-step" data-slide-previous aria-label="Previous slide" title="Previous slide">‹</button><button type="button" class="slide-step" data-slide-next aria-label="Next slide" title="Next slide">›</button></nav><button type="button" class="slide-exit-presentation" data-slide-exit-presentation hidden>Exit presentation</button></div></div><footer class="deck-viewer-header" aria-live="polite"><div><strong data-current-slide-title>{{(index .Slides 0).Slide.Title}}</strong></div><span data-slide-position></span>{{template "deck-face-controls" .}}</footer></section></div>{{end}}{{end}}
{{define "review-coverage-surface"}}<div data-review-surface-response="manifest"><div class="review-surface review-coverage-surface">{{template "review-range" .Report}}{{if .Coverage}}{{template "review-coverage" .Coverage}}{{else}}<p class="review-note">The review's range could not be read, so its coverage is unknown.</p>{{end}}</div></div>{{end}}
{{define "review-coverage"}}{{if .}}<aside class="review-coverage{{if .Summary.Uncovered}} has-gap{{end}}" aria-label="Coverage of the change" data-review-coverage data-total="{{.Summary.Total}}" data-covered="{{.Summary.Covered}}" data-uncovered="{{.Summary.Uncovered}}" data-stale="{{.Summary.Stale}}" data-overlapping="{{.Summary.Overlapping}}"><h2>Coverage of the change</h2><p class="coverage-totals">{{.Summary.Total}} changed {{if eq .Summary.Total 1}}line{{else}}lines{{end}} · {{.Summary.Covered}} explained by the deck{{if .Summary.Uncovered}} · <span class="gap">{{.Summary.Uncovered}} unexplained</span>{{end}}{{if .Summary.Stale}} · <span class="gap">{{.Summary.Stale}} stale {{if eq .Summary.Stale 1}}reference{{else}}references{{end}}</span>{{end}}{{if .Summary.Overlapping}} · {{.Summary.Overlapping}} explained twice{{end}}</p>{{if .Files}}<p class="review-note">No review Item explains these changes. Cover them from the Item that does: <code>change-saga cover --target &lt;review Item&gt; --path &lt;file&gt; --changed-lines</code></p>{{range .Files}}<figure class="review-diff review-gap" data-review-gap="{{.Path}}"><figcaption><code>{{.Path}}</code>{{range .Locations}} <span class="review-location">{{.}}</span>{{end}}</figcaption>{{range .Events}}<p class="review-note">{{.}}</p>{{end}}{{if .Lines}}<table><tbody>{{range .Lines}}<tr class="review-line {{.Kind}}"><td class="review-lineno">{{.Old}}</td><td class="review-lineno">{{.New}}</td><td class="review-code"><code>{{if eq .Kind "add"}}+{{else}}-{{end}}{{.Text}}</code></td></tr>{{end}}</tbody></table>{{end}}</figure>{{end}}{{else}}<p class="review-note">Every changed line of the review's range is explained by the deck.</p>{{end}}{{if .Stale}}<h3>Stale references</h3><ul class="review-reasons">{{range .Stale}}<li data-review-stale="{{.Assignment.Target}}"><code>{{.Reference.Location}}</code>: {{.Reason}}</li>{{end}}</ul>{{end}}</aside>{{end}}{{end}}`

// reviewCommentFormView carries what a comment form needs from its page.
type reviewCommentFormView struct {
	ReadOnly                       bool
	ReviewID, Token, Target, Label string
	Frozen                         bool
}

type reviewSlideMenuView struct {
	Page  reviewPageView
	Slide *reviewSlideView
}

const reviewStyles = `
.review-surface{max-width:1560px;margin:0 auto;font:15px/1.5 var(--ui)}
.review-top{padding:0 4px}.review-top h1{margin:8px 0 2px}.review-range code{font-size:12px}.review-diagnostic{display:block;color:var(--review-stale-ink)}
.review-summary{border:1px solid var(--line,#ddd);border-radius:10px;padding:12px 16px;margin:12px 0}
.review-summary.matching{border-color:var(--accent)}.review-loading{display:flex;align-items:center;gap:8px;margin:8px 0 0;color:var(--muted);font-size:13px}.review-loading .surface-spinner,.directory-pending .surface-spinner{width:12px;height:12px}.directory-pending{display:inline-flex;vertical-align:middle}.review-badge{font-size:12px;padding:1px 8px;border-radius:9px;background:var(--review-none-bg);color:var(--review-none-ink)}.review-badge.merged{background:var(--bg-inset);color:var(--muted);border:1px solid var(--line)}
.review-slide-states{list-style:none;padding:0}.review-slide-states li{display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin:4px 0}
/* Every decision state reads through the review- tokens, so it stays legible in dark mode and custom themes. */
.review-decision-chip{font-size:12px;padding:1px 8px;border-radius:9px;background:var(--review-none-bg);color:var(--review-none-ink)}.review-decision-chip.approved{background:var(--review-approved-bg);color:var(--review-approved-ink)}
.review-decision-chip.changes_requested{background:var(--review-changes-bg);color:var(--review-changes-ink)}.review-decision-chip.out-of-date{outline:2px dashed var(--review-stale-ink)}
.review-out-of-date{font-size:12px;font-weight:700;color:var(--review-stale-ink);background:var(--review-stale-bg);border-radius:9px;padding:1px 8px}
.review-reasons{font-size:13px;color:var(--review-stale-ink)}
.review-decision-form textarea,.review-comment-form textarea{width:100%;box-sizing:border-box}
.review-decision-buttons{display:flex;gap:6px;flex-wrap:wrap;margin-top:6px}
.review-diff{margin:8px 0;overflow-x:auto}.review-diff table{border-collapse:collapse;width:100%;font:12px/1.4 var(--mono)}
.review-surface{min-width:0}
.review-line.add{background:var(--add-bg)}.review-line.del{background:var(--del-bg)}.review-hunk{color:var(--muted);background:var(--bg-subtle)}
.review-lineno{width:3em;text-align:right;color:#8b949e;padding-right:6px}.review-code code{white-space:pre}
.review-thread{border-left:3px solid var(--accent);padding:8px 0 8px 12px;margin:12px 0;background:var(--bg-subtle)}.review-thread.resolved{border-color:var(--muted);opacity:.8}.review-thread-head{display:flex;justify-content:space-between;gap:12px;text-transform:capitalize}.review-thread-head span{font-size:12px;color:var(--muted,#666)}.review-comment+.review-comment{border-top:1px solid var(--line,#ddd);margin-top:8px;padding-top:8px}.review-comment-meta{font-size:12px;color:var(--muted,#666)}.review-comment-body>:first-child{margin-top:2px}.review-comment-body>:last-child{margin-bottom:2px}.review-compose{margin-top:10px}.review-comment-form{margin-top:8px;max-width:680px}.review-comment-form button{margin-top:6px}
.review-coverage{border:1px solid var(--line,#ddd);border-radius:12px;padding:12px 16px;margin:24px 0}
.review-coverage.has-gap{border-color:var(--warning-line)}.review-coverage h2{margin:0 0 4px;font-size:17px}
.review-coverage .gap,.review-summary .gap{color:var(--review-stale-ink);font-weight:600}.review-gap figcaption{display:flex;flex-wrap:wrap;gap:4px 8px}
/* A pull-request review is the implementation-deck renderer with review data. */
.review-deck-shell.slide-mode{grid-template-columns:minmax(0,1fr)}
.review-deck-shell.slide-mode>.sidebar{display:none}
.review-deck-shell.slide-mode{height:calc(100vh - var(--top));min-height:0;overflow:hidden;background:#111}
.review-deck-shell.slide-mode>.content{width:100%;height:100%;padding:0;overflow:hidden}
.review-deck-shell.slide-mode #view-saga{height:100%}
.slide-present[hidden]{display:none}
.review-deck-page{display:grid;grid-template-columns:var(--sidebar-width) minmax(0,1fr);width:100%;height:100%;min-height:0;background:#111;font:13px/1.55 var(--ui)}
.review-deck-rail{height:100%;min-height:0;overflow:auto;padding:0 10px 32px;background:var(--bg-subtle);border-right:1px solid var(--line);counter-reset:slide-thumbnail}
.review-sidebar-header{position:sticky;top:0;z-index:4;display:flow-root;margin:0 -10px 12px;background:var(--bg-subtle)}
.review-deck-title{display:block;margin:0 10px 12px;color:var(--ink);font-weight:600;line-height:1.4;text-decoration:none;overflow-wrap:anywhere}.review-deck-title:hover{color:var(--accent)}
.review-deck-pr{margin:0 0 12px 22px;color:var(--faint);font-size:10.5px;overflow-wrap:anywhere}.review-deck-rail .slide-rail-deck>h2{margin:9px 0 7px 22px;color:var(--faint);font:600 11px/1.4 var(--ui);letter-spacing:.045em;text-transform:uppercase}
.review-thumbnail-list{margin:0;padding:0;list-style:none}.review-thumbnail-list .slide-thumbnail-card{min-width:0}
.slide-thumbnail-status{position:relative;z-index:3;display:grid;place-items:center;width:16px;height:16px;flex:none;border:1px solid var(--line);border-radius:50%;background:var(--bg);color:var(--faint);font:700 10px/1 var(--ui);pointer-events:none}.slide-thumbnail-status::before{content:'·'}.slide-thumbnail-status[data-review-state=approved]{border-color:var(--review-approved-ink);background:var(--review-approved-bg);color:var(--review-approved-ink)}.slide-thumbnail-status[data-review-state=approved]::before{content:'✓'}.slide-thumbnail-status[data-review-state=changes_requested]{border-color:var(--review-changes-ink);background:var(--review-changes-bg);color:var(--review-changes-ink)}.slide-thumbnail-status[data-review-state=changes_requested]::before{content:'!'}
.review-deck-viewer{min-width:0}
.review-deck-slide .fragment-head::before{content:'Review slide'}
.review-deck-slide.out-of-date .fragment-head::before{content:'Review slide · decision out of date';color:var(--review-stale-ink)}
.review-deck-slide .fragment-actions{display:flex;align-items:center;gap:2px}.review-deck-slide .fragment-actions>.permalink,.review-deck-slide .fragment-actions>.landmark-menu{opacity:.55}.review-deck-slide .fragment-actions:hover>.permalink,.review-deck-slide .fragment-actions:focus-within>.permalink,.review-deck-slide .fragment-actions:hover>.landmark-menu,.review-deck-slide .fragment-actions:focus-within>.landmark-menu{opacity:1}
.review-decision-quick{display:inline-flex;gap:2px}.review-decision{display:grid;place-items:center;width:25px;height:23px;padding:0;border:0;border-radius:5px}.review-decision .i{width:15px;height:15px}.review-decision.approve{background:var(--review-approved-bg);color:var(--review-approved-ink)}.review-decision.reject{background:var(--review-changes-bg);color:var(--review-changes-ink)}.review-decision.withdraw{background:var(--review-none-bg);color:var(--review-none-ink)}.review-decision:hover:not(:disabled){box-shadow:inset 0 0 0 1px currentColor}
.review-decision-state{display:inline-flex;align-items:center;gap:4px;height:23px;padding:0 8px;border:0;border-radius:5px;background:var(--review-approved-bg);color:var(--review-approved-ink);font:600 12px/1 var(--ui);white-space:nowrap}.review-decision-state:disabled{opacity:1;cursor:default}.review-decision-withdraw{display:inline;margin-left:6px}
.review-slide-menu,.review-slide-comment{position:relative}.review-slide-menu>summary,.review-slide-comment>summary{list-style:none}.review-slide-menu>summary::-webkit-details-marker,.review-slide-comment>summary::-webkit-details-marker{display:none}.review-slide-comment>summary{display:grid;place-items:center;width:25px;height:23px;padding:0;color:var(--faint)}
.review-slide-panel{position:absolute;z-index:30;right:0;top:calc(100% + 6px);width:min(430px,82vw);max-height:min(680px,calc(100vh - var(--top) - 100px));overflow:auto;padding:14px 16px;background:var(--bg);border:1px solid var(--line);border-radius:8px;box-shadow:var(--shadow);color:var(--ink);text-shadow:none}.review-slide-panel h2{margin:2px 0;font-size:18px}.review-slide-panel header>p:last-child{margin:4px 0 12px;color:var(--muted)}
.review-decision-list{list-style:none;margin:0 0 10px;padding:0}.review-decision-row{margin:6px 0}.review-decision-form{padding-top:10px;border-top:1px solid var(--line)}
.review-deck-slide .landmark-hotspot{border-color:transparent;background:transparent}
.review-item-affordance{gap:1px;padding:1px}.review-item-affordance .icon-button,.review-item-affordance .permalink{display:inline-flex;align-items:center;justify-content:center;min-width:24px;height:24px;padding:2px 4px;border:0;background:transparent;color:var(--muted);font:10px var(--mono)}.review-item-affordance .icon-button:hover,.review-item-affordance .permalink:hover{background:var(--bg-inset);color:var(--ink)}.review-item-affordance .diff-button span{margin-left:1px}
.review-item-panel{padding:16px}.review-item-panel h2{margin:2px 0}.review-item-panel header>p:last-child{color:var(--muted)}.review-callout-body{margin:6px 0;padding:8px 10px;border-left:3px solid var(--warning-line);background:var(--warning-bg)}.review-callout-about{color:var(--muted);font-size:.9em}
.review-source{margin-top:12px}.review-source summary,.review-compose summary{cursor:pointer;color:var(--accent);font-weight:600}.review-source .review-range{margin:8px 0 0;padding:8px 10px;border:1px solid var(--line);background:var(--bg-subtle)}
.review-annotation-layer{position:absolute;z-index:6;inset:0;pointer-events:none}.review-annotation-layer.drawing{pointer-events:auto;cursor:crosshair;touch-action:none;background:#0969da08}.review-annotation{position:absolute;inset:0;pointer-events:none}.review-annotation-svg{position:absolute;inset:0;width:100%;height:100%;overflow:visible}.review-annotation-svg>*{pointer-events:visiblePainted;cursor:grab}.review-annotation-svg>*:active{cursor:grabbing}.review-annotation.selected .review-annotation-svg>*{filter:drop-shadow(0 0 4px #fff);stroke-dasharray:10 7}.review-sticky-note{position:absolute;width:18%;min-height:12%;padding:10px;border:1px solid #7a5b13;border-radius:3px;box-shadow:0 4px 12px #0003;color:#2b210b;text-align:left;transform:translate(-8%,-8%);pointer-events:auto;cursor:move}.review-annotation-bubble{position:absolute;z-index:16;pointer-events:auto;transform:translate(-30%,-70%)}.review-annotation-bubble>summary{display:inline-flex;align-items:center;justify-content:center;width:25px;height:21px;border:1px solid var(--line);border-radius:11px;background:var(--bg);color:var(--muted);box-shadow:var(--shadow);font:700 11px var(--mono);list-style:none;cursor:pointer}.review-annotation-bubble>summary::-webkit-details-marker{display:none}.review-annotation-discussion{position:absolute;right:0;top:26px;width:min(360px,80vw);max-height:360px;overflow:auto;padding:12px;background:var(--bg);border:1px solid var(--line);border-radius:8px;box-shadow:var(--shadow);color:var(--ink)}.review-annotation-message+.review-annotation-message{margin-top:8px;padding-top:8px;border-top:1px solid var(--line)}.review-annotation-message small{color:var(--muted)}.review-annotation-message p{margin:3px 0}.review-annotation-reply textarea{width:100%}
.review-annotation-draft{position:absolute;z-index:2;inset:0;width:100%;height:100%;overflow:visible;pointer-events:none}.review-annotation-draft>*{stroke-dasharray:7 5}
.review-annotation-resize-handle{position:absolute;z-index:18;width:18px;height:18px;padding:0;border:2px solid #fff;border-radius:50%;background:var(--accent);box-shadow:var(--shadow);transform:translate(-50%,-50%);pointer-events:auto;cursor:nwse-resize}.review-annotation-resize-handle::after{content:'';display:block;width:5px;height:5px;margin:auto;border-right:1px solid #fff;border-bottom:1px solid #fff}
.annotation-tools-toggle{color:var(--faint)}.annotation-tools-toggle[aria-expanded=true]{background:var(--accent-soft);color:var(--accent)}
.review-annotation-toolbox{position:absolute;z-index:50;top:calc(100% + 5px);right:0;display:flex;align-items:center;gap:1px;max-width:min(620px,calc(100vw - 32px));padding:4px;background:var(--bg);color:var(--ink);border:1px solid var(--line);border-radius:9px;box-shadow:var(--shadow)}.review-annotation-toolbox[hidden]{display:none}.review-annotation-toolbox button{display:grid;place-items:center;width:28px;height:28px;padding:0;border:0;border-radius:var(--radius);background:transparent;color:var(--muted)}.review-annotation-toolbox button:hover{background:var(--bg-inset);color:var(--ink)}.review-annotation-toolbox button[aria-pressed=true]{background:var(--accent-soft);color:var(--accent)}.review-annotation-toolbox button:disabled{opacity:.35;cursor:not-allowed}.review-annotation-toolbox input[type=color]{width:18px;height:18px;padding:0;border:0;background:transparent;cursor:pointer}.review-annotation-toolbox .tool-divider{width:1px;height:18px;margin:0 3px;background:var(--line)}.review-annotation-toolbox [data-selection]{display:flex;align-items:center;gap:1px;padding-left:3px;border-left:1px solid var(--line)}.review-annotation-toolbox [data-selection][hidden]{display:none}
.review-annotation-compose{position:fixed;z-index:70;left:12px;top:12px;width:min(360px,calc(100vw - 24px));overflow:auto;padding:14px;border:1px solid var(--line);border-radius:9px;background:var(--bg);box-shadow:var(--shadow)}.review-annotation-compose[hidden]{display:none}.review-annotation-compose textarea{width:100%}.review-annotation-compose>div{display:flex;justify-content:flex-end;gap:6px;margin-top:6px}
.review-annotation-status{position:fixed;z-index:75;right:18px;bottom:18px;max-width:min(520px,calc(100vw - 24px));margin:0;padding:7px 11px;border:1px solid var(--line);border-radius:7px;background:var(--bg);box-shadow:var(--shadow);color:var(--ink);font:600 12px var(--ui)}.review-annotation-status.failed{border-color:var(--warning-line)}.review-annotation-status[hidden]{display:none}
body.presentation-mode .review-deck-page{grid-template-columns:minmax(0,1fr)}body.presentation-mode .review-deck-rail,body.presentation-mode .review-annotation-layer,body.presentation-mode .review-sticky-note,body.presentation-mode .review-annotation-bubble{display:none}
@media(max-width:780px){.review-deck-page{grid-template-columns:min(210px,42vw) minmax(0,1fr)}.review-deck-rail{padding:0 6px 24px}.review-sidebar-header{margin-inline:-6px}.review-sticky-note{width:28%;min-width:88px;padding:5px;font-size:10px}.review-annotation-discussion{position:fixed;left:8px;right:8px;top:auto;bottom:58px;width:auto;max-height:45vh}.review-annotation-toolbox{right:0;overflow-x:auto;justify-content:flex-start;max-width:min(620px,calc(100vw - 8px))}.review-slide-panel{position:fixed;right:8px;top:calc(var(--top) + 8px);width:calc(100vw - 16px);max-height:calc(100vh - var(--top) - 16px)}}
`
