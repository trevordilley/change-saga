package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitattribution"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

const SurfaceFeedback SurfaceKind = "saved-review-feedback"

// Path/side/line and target retain the exact finite saved-thread selection.
// The ordinary native line-threads endpoint selects target OR path. Side and
// line narrow a captured saved selection without changing that live contract.
type FeedbackArgs struct {
	Target, Path, Base, Head, Side, Thread string
	Line, End                              int
}

func (a FeedbackArgs) canonicalSurfaceArgs() ([]byte, error) {
	if a.Line < 0 || a.End < 0 || a.End != 0 && a.End < a.Line || a.Side != "" && a.Side != "old" && a.Side != "new" {
		return nil, fmt.Errorf("invalid saved thread selection")
	}
	return json.Marshal(a)
}
func ReviewAnnotationsSurfaceRequest(id string) SurfaceRequest {
	return feedbackRequest(id, "annotations", FeedbackArgs{})
}
func ReviewFeedbackSurfaceRequest(id, target string) SurfaceRequest {
	return feedbackRequest(id, "feedback", FeedbackArgs{Target: target})
}
func ReviewLineThreadsSurfaceRequest(id string, args FeedbackArgs) SurfaceRequest {
	return feedbackRequest(id, "line-threads", args)
}
func feedbackRequest(id, part string, args FeedbackArgs) SurfaceRequest {
	return SurfaceRequest{Kind: SurfaceFeedback, Representation: RepresentationAsync, LogicalPath: "/reviews/" + url.PathEscape(id) + "/" + part, CanonicalArgs: args}
}
func feedbackRoute(route string) (id, part string, err error) {
	parts := strings.Split(strings.TrimPrefix(route, "/reviews/"), "/")
	if !strings.HasPrefix(route, "/reviews/") || len(parts) != 2 || parts[0] == "" {
		return "", "", fmt.Errorf("unsupported feedback route")
	}
	id, err = url.PathUnescape(parts[0])
	if err != nil {
		return "", "", err
	}
	switch parts[1] {
	case "annotations", "feedback", "line-threads":
		return id, parts[1], nil
	}
	return "", "", fmt.Errorf("unsupported feedback route")
}

type capturedLineThread struct {
	Thread savedFeedbackThread
	Line   reviewstate.LineThread
	// Raw original source is captured independently of native bounded quote HTML.
	OriginalSource []byte
}

// Saved DTO deliberately has no mutation or visitor fields. The live helper
// receives its token only after capture, outside immutable inputs.
type savedReviewFeedbackInputs struct {
	Review  savedReviewInputs
	Target  string
	Report  savedReviewReportInputs
	Authors map[string]string
}

func (i savedReviewFeedbackInputs) native() reviewFeedbackInputs {
	return reviewFeedbackInputs{Review: i.Review.native(), Target: i.Target, Report: i.Report.native(), Authors: i.Authors}
}

type FeedbackSurfaceInputs struct {
	Feedback           savedReviewFeedbackInputs
	Range              reviewstate.Range
	Lines              []capturedLineThread
	AttributesIdentity string
}

func (i FeedbackSurfaceInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	b, e := json.Marshal(i)
	return []fragmentcache.InputValue{{Name: "saved-review-facts", Value: b}}, e
}

type FeedbackSurfaceProducer struct {
	Selected SelectedSnapshot
	Document *saga.Saga
}

func NewSelectedFeedbackSurfaceProducer(selected SelectedSnapshot, document *saga.Saga) *FeedbackSurfaceProducer {
	return &FeedbackSurfaceProducer{Selected: selected, Document: document}
}

var _ SurfaceProducer = (*FeedbackSurfaceProducer)(nil)
var _ ReadSurfaceCatalog = (*FeedbackSurfaceProducer)(nil)

// Captured native report inputs replace only moving resolution and local-user
// attribution. Build remains the sole decision/currency/discussion algorithm.
func captureSavedReviewReport(ctx context.Context, selected SelectedSnapshot, document *saga.Saga, review *saga.Review) (reviewstate.Report, map[string]string, error) {
	var saved *CapturedRange
	for i := range selected.View.ReviewRanges {
		if selected.View.ReviewRanges[i].ID == review.ID {
			saved = &selected.View.ReviewRanges[i]
			break
		}
	}
	if saved == nil {
		return reviewstate.Report{}, nil, fmt.Errorf("required exact range for review %s was not captured", review.ID)
	}
	resolver, _, close, err := (PinnedCodeSurfaceProducer{SourceRoot: selected.SourceRoot}).codeContext(ctx, selected.View)
	if err != nil {
		return reviewstate.Report{}, nil, err
	}
	defer close()
	if resolver == nil {
		return reviewstate.Report{}, nil, fmt.Errorf("saved feedback requires original source resolver")
	}
	commits := []string{saved.Base, saved.Head}
	for _, approval := range review.Approvals {
		commits = append(commits, approval.Commit)
	}
	for _, comment := range review.Comments {
		if comment.CodeLine != nil {
			commits = append(commits, comment.CodeLine.Commit)
		}
	}
	if review.Deck != nil {
		for _, slide := range review.Deck.Slides {
			for _, item := range slide.Items {
				for _, file := range item.Code {
					for _, ref := range file.References {
						commits = append(commits, ref.Commit)
					}
				}
			}
		}
	}
	// Missing original pins are capture failures, never native current-source
	// substitutions. Outdated comparisons remain legitimate saved facts.
	requireBlob := func(commit, name string) error {
		_, found, err := resolver.Blob(ctx, commit, name)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || !found {
			return fmt.Errorf("required saved review source %s:%s is unavailable", commit, name)
		}
		return nil
	}
	for _, c := range review.Comments {
		if c.CodeLine != nil {
			if err := requireBlob(c.CodeLine.Commit, c.CodeLine.Path); err != nil {
				return reviewstate.Report{}, nil, err
			}
		}
	}
	if review.Deck != nil {
		for _, s := range review.Deck.Slides {
			for _, i := range s.Items {
				for _, f := range i.Code {
					for _, r := range f.References {
						if err := requireBlob(r.Commit, r.Path); err != nil {
							return reviewstate.Report{}, nil, err
						}
					}
				}
			}
		}
	}
	for _, oid := range commits {
		exists, err := resolver.CommitExists(ctx, oid)
		if ctx.Err() != nil {
			return reviewstate.Report{}, nil, ctx.Err()
		}
		if err != nil || !exists {
			return reviewstate.Report{}, nil, fmt.Errorf("required saved review object %s is unavailable", oid)
		}
	}
	identity, err := gitdiff.ComparisonIdentity(ctx, selected.SourceRoot, saved.Base, saved.Head)
	if err != nil {
		return reviewstate.Report{}, nil, err
	}
	if identity != saved.AttributesIdentity {
		return reviewstate.Report{}, nil, fmt.Errorf("saved review comparison inputs changed")
	}
	authors, err := captureReviewAuthors(ctx, selected, review)
	if err != nil {
		return reviewstate.Report{}, nil, err
	}
	rng := reviewstate.Range{BaseOID: saved.Base, HeadOID: saved.Head, Frozen: review.Merged != nil}
	if !rng.Frozen {
		rng.Following = firstNonEmptyString(review.Head, "HEAD")
	}
	// Landing is deliberately unprojected in this family. Supply an empty
	// native state to avoid detecting refs that no response consumes; the
	// owned report DTO excludes all three overall landing fields.
	state := reviewstate.State{}
	report := reviewstate.Build(ctx, review, reviewstate.Options{Checkout: selected.SourceRoot, SagaRoot: selected.SagaRoot, Repository: document.Manifest.Source.Repository, Resolver: reviewReportResolver(ctx, resolver), SkipCoverage: true, CapturedRange: &rng, CapturedState: &state, Authors: authors})
	if err := ctx.Err(); err != nil {
		return reviewstate.Report{}, nil, err
	}
	if !report.ReadEligible {
		return reviewstate.Report{}, nil, fmt.Errorf("required saved review reads are not eligible for immutable capture")
	}
	for _, line := range report.LineThreads {
		if line.Currency == reviewstate.Unknown {
			return reviewstate.Report{}, nil, fmt.Errorf("required saved line currency is unavailable: %s", line.Reason)
		}
	}
	after, err := gitdiff.ComparisonIdentity(ctx, selected.SourceRoot, saved.Base, saved.Head)
	if err != nil {
		return reviewstate.Report{}, nil, err
	}
	if after != identity {
		return reviewstate.Report{}, nil, fmt.Errorf("saved review comparison inputs changed during capture")
	}
	return report, authors, nil
}
func captureReviewAuthors(ctx context.Context, selected SelectedSnapshot, review *saga.Review) (map[string]string, error) {
	resolver := gitattribution.New(ctx, selected.View.SagaGitSource.Repository)
	authors := map[string]string{}
	capture := func(id, name string) error {
		relative, err := originalReviewRecord(selected, name)
		if err != nil {
			return err
		}
		a := resolver.ResolveAt(ctx, relative, selected.View.SagaGitSource.Commit)
		if err := ctx.Err(); err != nil {
			return err
		}
		if a.State != gitattribution.Committed {
			return fmt.Errorf("saved author for %s is unavailable: %s", id, a.State)
		}
		authors[id] = strings.TrimSpace(a.Name + " <" + a.Email + ">")
		return nil
	}
	for _, a := range review.Approvals {
		if err := capture(a.ID, a.Path); err != nil {
			return nil, err
		}
	}
	for _, c := range review.Comments {
		if err := capture(c.ID, c.Path); err != nil {
			return nil, err
		}
	}
	return authors, nil
}
func (p *FeedbackSurfaceProducer) DescribeSurface(ctx context.Context, view CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	args, ok := request.CanonicalArgs.(FeedbackArgs)
	if p == nil || p.Document == nil || !ok || request.Kind != SurfaceFeedback || request.Representation != RepresentationAsync {
		return SurfaceSpec{}, fmt.Errorf("unsupported saved feedback surface")
	}
	if _, err := request.canonical(); err != nil {
		return SurfaceSpec{}, err
	}
	if !reflect.DeepEqual(view, p.Selected.View) || view.SagaGitSource.Commit == "" {
		return SurfaceSpec{}, fmt.Errorf("feedback requires paired selected context")
	}
	id, part, err := feedbackRoute(request.LogicalPath)
	if err != nil {
		return SurfaceSpec{}, err
	}
	review := p.Document.FindReview(id)
	if review == nil {
		return SurfaceSpec{}, fmt.Errorf("review is unavailable")
	}
	input := FeedbackSurfaceInputs{Feedback: savedReviewFeedbackInputs{Review: captureFeedbackReview(review), Target: args.Target}}
	switch part {
	case "annotations":
		if args != (FeedbackArgs{}) {
			return SurfaceSpec{}, fmt.Errorf("annotations do not select a target")
		}
		input.Feedback.Authors, err = captureReviewAuthors(ctx, p.Selected, review)
	case "feedback", "line-threads":
		if err := p.Selected.ValidateSourceInputs(ctx); err != nil {
			return SurfaceSpec{}, err
		}
		var report reviewstate.Report
		report, input.Feedback.Authors, err = captureSavedReviewReport(ctx, p.Selected, p.Document, review)
		if err != nil {
			return SurfaceSpec{}, err
		}
		input.Range = *report.Range
		for _, r := range view.ReviewRanges {
			if r.ID == id {
				input.AttributesIdentity = r.AttributesIdentity
			}
		}
		if part == "feedback" {
			if args.Target == "" || args != (FeedbackArgs{Target: args.Target}) {
				return SurfaceSpec{}, fmt.Errorf("feedback requires only a target")
			}
			slide := reviewTargetSlide(review, args.Target)
			if slide == nil {
				return SurfaceSpec{}, fmt.Errorf("slide is unavailable")
			}
			input.Feedback.Target = slide.Target
			input.Feedback.Report = captureFeedbackReport(report)
		} else {
			resolver, _, close, resolveErr := (PinnedCodeSurfaceProducer{SourceRoot: p.Selected.SourceRoot}).codeContext(ctx, view)
			if resolveErr != nil {
				return SurfaceSpec{}, resolveErr
			}
			defer close()
			if args.Base != input.Range.BaseOID || args.Head != input.Range.HeadOID {
				return SurfaceSpec{}, fmt.Errorf("saved line thread range differs from exact review range")
			}
			if (args.Target == "") == (args.Path == "") {
				return SurfaceSpec{}, fmt.Errorf("name one Item target or one path")
			}
			for _, thread := range reviewstate.Threads(review.Comments) {
				anchor := thread.Root.CodeLine
				if anchor == nil || args.Target != "" && thread.Root.Target != args.Target {
					continue
				}
				if args.Thread != "" && thread.Root.ID != args.Thread {
					continue
				}
				line := reviewstate.ViewCodeLine(ctx, resolver, &input.Range, *anchor)
				line.ID, line.Target, line.State = thread.Root.ID, thread.Root.Target, thread.State
				if args.Path != "" && args.Path != anchor.Path && args.Path != line.Path {
					continue
				}
				if args.Side != "" && args.Side != anchor.Side || args.Line != 0 && args.Line != line.Start || args.End != 0 && args.End != line.End {
					continue
				}
				source, found, readErr := resolver.Blob(ctx, anchor.Commit, anchor.Path)
				if ctx.Err() != nil {
					return SurfaceSpec{}, ctx.Err()
				}
				if readErr != nil || !found {
					return SurfaceSpec{}, fmt.Errorf("required saved line source %s:%s is unavailable", anchor.Commit, anchor.Path)
				}
				input.Lines = append(input.Lines, capturedLineThread{Thread: captureFeedbackThread(thread), Line: line, OriginalSource: source})
			}
			if args.Thread != "" && len(input.Lines) != 1 {
				return SurfaceSpec{}, fmt.Errorf("saved thread does not match exact selection")
			}
		}
	}
	if err != nil {
		return SurfaceSpec{}, err
	}
	if part != "annotations" {
		if err = p.Selected.ValidateSourceInputs(ctx); err != nil {
			return SurfaceSpec{}, err
		}
	}
	if err = ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	// No visitor identity, token, projected menu or thread HTML enters this key.
	data, err := json.Marshal(input)
	if err != nil {
		return SurfaceSpec{}, err
	}
	var owned FeedbackSurfaceInputs
	if err = json.Unmarshal(data, &owned); err != nil {
		return SurfaceSpec{}, err
	}
	return NewSurfaceSpec(request, owned, narrativeRenderer(), nil)
}
func (p *FeedbackSurfaceProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	input, ok := spec.OwnedInputs.(FeedbackSurfaceInputs)
	if !ok {
		return SurfaceResponse{}, fmt.Errorf("saved feedback requires owned facts")
	}
	_, part, err := feedbackRoute(spec.LogicalPath)
	if err != nil {
		return SurfaceResponse{}, err
	}
	review := input.Feedback.Review.native()
	var body bytes.Buffer
	response := SurfaceResponse{Completion: SurfaceCompleted, Status: 200, MediaType: "application/json", Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: "no-store"}}}
	switch part {
	case "annotations":
		err = json.NewEncoder(&body).Encode(projectReviewAnnotations(&review, true, input.Feedback.Authors))
	case "feedback":
		feedback, renderErr := renderReviewFeedback(input.Feedback.native(), true)
		err = renderErr
		if err == nil {
			err = json.NewEncoder(&body).Encode(feedback.readingResponse())
		}
	case "line-threads":
		args := spec.CanonicalArgs.(FeedbackArgs)
		v := reviewLineThreadsView{ReviewID: input.Feedback.Review.ID, Target: args.Target, Head: input.Range.HeadOID, Base: input.Range.BaseOID, Frozen: input.Feedback.Review.Merged != nil, ReadOnly: true}
		for _, line := range input.Lines {
			thread := line.Thread.native()
			v.Threads = append(v.Threads, projectLineThread(&review, &thread, &input.Range, line.Line, line.OriginalSource, "", true, input.Feedback.Authors))
		}
		response.MediaType = "text/html; charset=utf-8"
		err = reviewTemplates.ExecuteTemplate(&body, "review-line-threads", v)
	}
	if err != nil {
		return SurfaceResponse{}, err
	}
	response.Body = body.Bytes()
	return response, ctx.Err()
}
func (p *FeedbackSurfaceProducer) DiscoverReadDependencies(ctx context.Context, _ SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	return nil, ctx.Err()
}
func (p *FeedbackSurfaceProducer) EnumerateReadSurfaces(ctx context.Context, view CapturedViewContext, yield func(CatalogSurface) error) error {
	if p == nil || p.Document == nil || yield == nil {
		return fmt.Errorf("saved feedback requires document and visitor")
	}
	if !reflect.DeepEqual(view, p.Selected.View) {
		return fmt.Errorf("feedback requires paired selected context")
	}
	readLines := false
	seen := map[string]bool{}
	emit := func(r SurfaceRequest) error {
		key, err := r.canonical()
		if err != nil {
			return err
		}
		if seen[string(key)] {
			return nil
		}
		seen[string(key)] = true
		return yield(CatalogSurface{Request: r, Use: ReadSurfaceUtility})
	}
	for _, review := range p.Document.Reviews {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := emit(ReviewAnnotationsSurfaceRequest(review.ID)); err != nil {
			return err
		}
		if review.Deck != nil {
			for _, slide := range review.Deck.Slides {
				for _, target := range append([]string{slide.Target}, reviewItemTargets(slide)...) {
					if err := emit(ReviewFeedbackSurfaceRequest(review.ID, target)); err != nil {
						return err
					}
				}
			}
		}
		threads := reviewstate.Threads(review.Comments)
		hasCodeLine := false
		for _, thread := range threads {
			if thread.Root.CodeLine != nil {
				hasCodeLine = true
				break
			}
		}
		if !hasCodeLine {
			continue
		}
		if !readLines {
			if err := p.Selected.ValidateSourceInputs(ctx); err != nil {
				return err
			}
		}
		report, _, err := captureSavedReviewReport(ctx, p.Selected, p.Document, review)
		if err != nil {
			return err
		}
		readLines = true
		if err := enumerateSavedLineReadSurfaces(review.ID, report, emit); err != nil {
			return err
		}
	}
	if readLines {
		return p.Selected.ValidateSourceInputs(ctx)
	}
	return ctx.Err()
}

// A settled native report already owns each current/original line location.
// The standalone catalog and review-page capture share its exact selectors
// without repeating Build or ViewCodeLine, or retaining a report cache.
func enumerateSavedLineReadSurfaces(id string, report reviewstate.Report, emit func(SurfaceRequest) error) error {
	if report.Range == nil || !report.ReadEligible || emit == nil {
		return fmt.Errorf("saved line catalog requires an eligible exact native report")
	}
	for _, line := range report.LineThreads {
		args := FeedbackArgs{Base: report.Range.BaseOID, Head: report.Range.HeadOID, Target: line.Target}
		if err := emit(ReviewLineThreadsSurfaceRequest(id, args)); err != nil {
			return err
		}
		args.Target = ""
		args.Path = line.CodeLine.Path
		if err := emit(ReviewLineThreadsSurfaceRequest(id, args)); err != nil {
			return err
		}
		args.Path = line.Path
		if err := emit(ReviewLineThreadsSurfaceRequest(id, args)); err != nil {
			return err
		}
		args.Side, args.Line, args.End, args.Thread = line.CodeLine.Side, line.Start, line.End, line.ID
		if err := emit(ReviewLineThreadsSurfaceRequest(id, args)); err != nil {
			return err
		}
	}
	return nil
}

func reviewItemTargets(slide *saga.Slide) []string {
	var targets []string
	for _, item := range slide.Items {
		targets = append(targets, item.Target)
	}
	return targets
}
