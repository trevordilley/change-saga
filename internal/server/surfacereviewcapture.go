package server

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Landing is native metadata from the original review-state owner. It is
// explicit because overall landing is consumed here, unlike feedback/history.
// The assembler must capture it for this selection; this family cannot infer
// historic branch tips from arbitrary selected OIDs or follow today's refs.
// Native unknown/open is a valid fact; omission is not an open-state default.
type ReviewLandingMetadata struct {
	SagaCommit, SourceCommit string
	ReviewRanges             []CapturedRange
	States                   map[string]reviewstate.State
}
type ReviewPageSources struct {
	Document *saga.Saga
	Landing  ReviewLandingMetadata
	// Shared accepted comparison/coverage owner; nil creates the ordinary
	// selected owner. No opening comparison is started by prose-only review reads.
	Coverage *CoverageSurfaceProducer
	// Checkpoint data is native already-captured metadata for the same selection.
	// A review linked to a checkpoint requires its entry (nil is unavailable).
	Checkpoints map[string]*checkpointReviewView
}

func (m ReviewLandingMetadata) validate(s SelectedSnapshot, document *saga.Saga) error {
	if !coderef.ValidCommit(m.SagaCommit) || !coderef.ValidCommit(m.SourceCommit) {
		return fmt.Errorf("review landing facts require full object IDs")
	}
	if m.SagaCommit == "" || m.SagaCommit != s.View.SagaGitSource.Commit || m.SourceCommit != s.View.SourceCommit || !slices.Equal(m.ReviewRanges, s.View.ReviewRanges) {
		return fmt.Errorf("review landing facts must correspond to selected commits and exact review ranges")
	}

	if len(m.States) != len(document.Reviews) {
		return fmt.Errorf("review landing facts must cover exactly the consumed reviews")
	}
	ranges := map[string]bool{}
	for _, rng := range m.ReviewRanges {
		if !coderef.ValidCommit(rng.Base) || !coderef.ValidCommit(rng.Head) {
			return fmt.Errorf("review landing ranges require full object IDs")
		}
		if rng.ID == "" || ranges[rng.ID] {
			return fmt.Errorf("review landing facts require unique exact range identities")
		}
		ranges[rng.ID] = true
	}
	seen := map[string]bool{}
	for _, r := range document.Reviews {
		if r == nil || r.ID == "" || seen[r.ID] {
			return fmt.Errorf("review landing facts require unique native review identities")
		}
		seen[r.ID] = true
		if !ranges[r.ID] {
			return fmt.Errorf("review %s requires its independent exact range", r.ID)
		}
		state, ok := m.States[r.ID]
		if !ok {
			return fmt.Errorf("review %s requires captured native landing state", r.ID)
		}
		if state.State != reviewstate.StateOpen && state.State != reviewstate.StateMerged {
			return fmt.Errorf("invalid native landing state")
		}
		if state.Source != reviewstate.StateRecorded && state.Source != reviewstate.StateDetected && state.Source != reviewstate.StateUnknown {
			return fmt.Errorf("invalid native landing source")
		}

		switch state.Source {
		case reviewstate.StateRecorded:
			if r.Merged == nil || state.State != reviewstate.StateMerged || state.LandedIn != "" {
				return fmt.Errorf("recorded native landing requires authored merge and no detected ref")
			}
		case reviewstate.StateUnknown:
			if state.State != reviewstate.StateOpen || state.LandedIn != "" {
				return fmt.Errorf("unknown native landing must remain open without a ref")
			}
		case reviewstate.StateDetected:
			if state.State == reviewstate.StateMerged && state.LandedIn == "" || state.State == reviewstate.StateOpen && state.LandedIn != "" {
				return fmt.Errorf("detected native landing ref must correspond to merged state")
			}
		}
		if r.Merged != nil && (state.State != reviewstate.StateMerged || state.Source != reviewstate.StateRecorded) {
			return fmt.Errorf("recorded merge differs from captured native landing")
		}
	}
	return nil
}

// CaptureSelectedReviewPages runs inside ReadSelectedSnapshot's paired context.
// Owned raw DTOs survive cleanup; Describe/Render never reopen the extracted
// Saga, original Git, resolver, settings, or a borrowed rendered page.
func CaptureSelectedReviewPages(ctx context.Context, selected SelectedSnapshot, sources ReviewPageSources) (*ReviewDataset, error) {
	document := sources.Document
	if document == nil || document.Root != selected.SagaRoot || selected.View.SagaGitSource.Commit == "" {
		return nil, fmt.Errorf("review capture requires selected native document")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Reject ref-shaped/mismatched receipts before any native Git read.
	if err := sources.Landing.validate(selected, document); err != nil {
		return nil, err
	}
	if err := selected.ValidateSourceInputs(ctx); err != nil {
		return nil, err
	}
	d := &ReviewDataset{sagaID: document.Manifest.ID, pages: map[string][]byte{}, reads: map[string][]SurfaceRequest{}}
	add := func(a ReviewPageArgs, raw any, reads []SurfaceRequest) error {
		if _, err := ReviewPageRequest(a).canonical(); err != nil {
			return err
		}
		b, err := json.Marshal(raw)
		if err != nil {
			return err
		}
		key := reviewPageSelection(a)
		// Every request retains its accepted native selector. Dedup identical
		// reads when an Item action and the settled peer catalog select the same
		// response; do not reconstruct/drop path, side, or thread dimensions.
		var ownedReads []SurfaceRequest
		seen := map[string]bool{}
		for _, read := range reads {
			canonical, err := read.canonical()
			if err != nil {
				return err
			}
			key := string(canonical)
			if !seen[key] {
				seen[key] = true
				ownedReads = append(ownedReads, read)
			}
		}
		d.pages[key], d.reads[key] = b, ownedReads
		d.selections = append(d.selections, a)
		return nil
	}
	coverage := sources.Coverage
	if coverage == nil {
		coverage = NewSelectedCoverageSurfaceProducer(selected, document, nil)
	}
	if coverage.native == nil || coverage.Document == nil || coverage.Document.Root != selected.SagaRoot || coverage.native.sourceDir != selected.SourceRoot {
		return nil, fmt.Errorf("review coverage owner must share selected native document/source context")
	}

	// Preserve the actual settled peer's finite line-reading selections. The
	// catalog captures native facts only; it does not render feedback/threads.
	lineReads := map[string][]SurfaceRequest{}
	feedback := NewSelectedFeedbackSurfaceProducer(selected, document)
	if err := feedback.EnumerateReadSurfaces(ctx, selected.View, func(entry CatalogSurface) error {
		id, part, err := feedbackRoute(entry.Request.LogicalPath)
		if err != nil {
			return err
		}
		if part == "line-threads" {
			lineReads[id] = append(lineReads[id], entry.Request)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	var outlines, details []reviewPageSummary
	for _, review := range document.Reviews {
		if review.Deck != nil {
			for _, slide := range review.Deck.Slides {
				for _, item := range slide.Items {
					if item.HasCode && len(item.Code) == 0 {
						return nil, fmt.Errorf("review capture requires full native evidence for %s", item.Target)
					}
				}
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		state := sources.Landing.States[review.ID]
		// Exact captured independent range, currency and committed authors use the
		// integrated native report boundary. Landing is supplied separately because
		// that narrower family intentionally excludes it from its inputs.
		report, authors, err := captureSavedReviewReport(ctx, selected, document, review)
		if err != nil {
			return nil, err
		}

		// This family also consumes the full native currency report. Track every
		// read used by native Build so a provisional currency cannot be persisted
		// merely because native live rendering has a readable diagnostic.
		resolver, _, close, err := (PinnedCodeSurfaceProducer{SourceRoot: selected.SourceRoot}).codeContext(ctx, selected.View)
		if err != nil {
			return nil, err
		}
		report, err = buildReviewPageReport(ctx, selected, document, review, report, authors, state, resolver)
		close()
		if err != nil {
			return nil, err
		}
		for _, slide := range report.Slides {
			for _, decision := range slide.Decisions {
				if decision.Currency == reviewstate.Unknown {
					return nil, fmt.Errorf("required review decision currency unavailable: %s", decision.ID)
				}
			}
		}
		matches := false
		if selected.View.Snapshot.Comparison.Kind == fragmentcache.CommittedComparison {
			matches = matchingReview(report, selected.View.Snapshot.Comparison.Head)
		}
		outline := reviewstate.Outline(review, state)
		outlines = append(outlines, reviewPageSummary{Report: pageReport(outline), Matches: matches, DetailsHref: reviewHref(review.ID) + "/summary"})
		// Every deck consumes item-line coverage; merged summary/index omit it
		// exactly as native does unless this is the compared review.
		var covered *reviewstate.Coverage
		if review.Deck != nil || state.State != reviewstate.StateMerged || matches {
			spec, err := coverage.DescribeSurface(ctx, selected.View, CoverageSurfaceRequest(reviewHref(review.ID)+"/coverage", CoverageArgs{Review: review.ID}))
			if err != nil {
				return nil, err
			}
			raw, ok := spec.OwnedInputs.(CoverageSurfaceInputs)
			if !ok || raw.Pending || raw.Provisional || raw.Review == nil || raw.Review.Coverage == nil {
				return nil, fmt.Errorf("required review coverage not ready")
			}
			covered = raw.Review.Coverage
		}
		summary := report
		if state.State != reviewstate.StateMerged || matches {
			summary.Coverage = covered
		}
		details = append(details, reviewPageSummary{Report: summaryPageReport(summary), Matches: matches})
		summaryArgs := ReviewPageArgs{Review: review.ID, Part: "summary"}
		if err := add(summaryArgs, summaryPageReport(summary), nil); err != nil {
			return nil, err
		}
		if review.Deck == nil {
			continue
		}
		record := captureReviewPageRecord(review)
		// Raw authored visual bytes/diagram notes, before SVG/Markdown projection.
		// Validate pinned diagram bytes here and decode only to validate syntax.
		reads := append([]SurfaceRequest{}, lineReads[review.ID]...)
		for i, slide := range review.Deck.Slides {
			visual, err := readAssetFile(selected.SagaRoot, slide.Directory, slide.Entrypoint)
			if err != nil {
				return nil, err
			}
			if slide.MediaType == "text/html" || slide.MediaType == "image/svg+xml" {
				record.Deck.Slides[i].Visual = visual
			}
			if slide.Diagram != nil {
				source, err := readAssetFile(selected.SagaRoot, slide.Directory, slide.Diagram.Source)
				if err != nil {
					return nil, err
				}
				if coderef.DigestBytes(source) != slide.Diagram.SourceDigest {
					return nil, fmt.Errorf("review diagram digest mismatch")
				}
				if _, err = diagram.Decode(source); err != nil {
					return nil, err
				}
				record.Deck.Slides[i].Diagram = source
			}
			reads = append(reads, assetRequest(SurfaceAsset, reviewHref(review.ID)+"/visual/"+slide.ID, AssetArgs{Package: slide.Target, File: slide.Entrypoint}), ReviewFeedbackSurfaceRequest(review.ID, slide.Target), HistorySurfaceRequest(slide.Target))
			for _, item := range slide.Items {
				reads = append(reads, HistorySurfaceRequest(item.Target))
				if item.Record != "" {
					reads = append(reads, reviewRecordRequest(document, item.Record))
				}
				if item.Documentation != nil {
					reads = append(reads, TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: item.Documentation.Target, ContentDigest: item.Documentation.Revision, Item: item.Target}))
				}
				if nativeReviewItemReferences(item) > 0 {
					a := ReviewPageArgs{Review: review.ID, Part: "item-diffs", Target: item.Target}
					raw, err := captureReviewItem(ctx, selected, review, item, *report.Range)
					if err != nil {
						return nil, err
					}
					// Offset boundaries are native read-set selection facts, not rendered
					// HTML. They are retained so even store hits discover every continuation
					// without repeating a native projection.
					offsets, err := raw.offsets(ctx)
					if err != nil {
						return nil, err
					}
					for n, offset := range offsets {
						request := a
						request.Offset = offset
						var next []SurfaceRequest
						if n+1 < len(offsets) {
							more := a
							more.Offset = offsets[n+1]
							next = append(next, ReviewPageRequest(more))
						}
						if err := add(request, raw, next); err != nil {
							return nil, err
						}
					}
					reads = append(reads, ReviewPageRequest(a))
				}
				reads = append(reads, ReviewLineThreadsSurfaceRequest(review.ID, FeedbackArgs{Target: item.Target, Base: report.Range.BaseOID, Head: report.Range.HeadOID}), ReviewFeedbackSurfaceRequest(review.ID, item.Target))
			}
		}
		reads = append(reads, ReviewAnnotationsSurfaceRequest(review.ID), ComparisonSurfaceRequest(reviewHref(review.ID)+"/code", ComparisonArgs{}), CoverageSurfaceRequest(reviewHref(review.ID)+"/coverage", CoverageArgs{Review: review.ID}), ReviewPageRequest(ReviewPageArgs{}))
		raw := reviewPageRaw{SagaID: document.Manifest.ID, SagaTitle: document.Manifest.Title, Review: &record, Report: deckPageReport(report), Authors: reviewPageAuthors(record, authors), Comparing: selected.View.Snapshot.Comparison.Kind == fragmentcache.CommittedComparison}
		if covered != nil {
			raw.Report.Coverage = &reviewstate.Coverage{ItemLines: covered.ItemLines}
		}
		for _, plan := range document.Plans {
			if slices.Contains(plan.Reviews, review.ID) {
				raw.Plans = append(raw.Plans, planLink{Title: plan.Title, Href: planHref(plan.ID)})
				reads = append(reads, PlanPageRequest(PlanPageArgs{Plan: plan.ID}))
			}
			for _, phase := range plan.Phases {
				if phase.IsCheckpoint() && phase.Checkpoint.Review == review.ID && raw.Checkpoint == nil {
					cp := sources.Checkpoints[review.ID]
					if cp == nil || cp.Report == nil || cp.Checkpoint != phase.ID || cp.PlanHref != planHref(plan.ID) {
						return nil, fmt.Errorf("review %s requires native captured checkpoint %s", review.ID, phase.ID)
					}
					raw.Checkpoint = cp
					for _, task := range plan.Tasks {
						reads = append(reads, PlanPageRequest(PlanPageArgs{Plan: plan.ID, Section: "tasks", Task: task.ID}))
					}
				}
			}
		}
		if err := add(ReviewPageArgs{Review: review.ID}, raw, reads); err != nil {
			return nil, err
		}
	}
	for _, all := range []bool{false, true} {
		for _, archived := range []bool{false, true} {
			a := ReviewPageArgs{DetailsAll: all, ShowArchived: archived}
			summaries := outlines
			if all {
				summaries = details
			}
			reads := []SurfaceRequest{ReviewPageRequest(ReviewPageArgs{DetailsAll: true, ShowArchived: archived})}
			for _, r := range document.Reviews {
				if r.Deck != nil {
					reads = append(reads, ReviewPageRequest(ReviewPageArgs{Review: r.ID}))
				}
				if !all {
					reads = append(reads, ReviewPageRequest(ReviewPageArgs{Review: r.ID, Part: "summary"}))
				}
			}
			if err := add(a, reviewPageRaw{SagaID: document.Manifest.ID, SagaTitle: document.Manifest.Title, Reviews: summaries}, reads); err != nil {
				return nil, err
			}
		}
	}
	if err := selected.ValidateSourceInputs(ctx); err != nil {
		return nil, err
	}
	return d, ctx.Err()
}
func summaryPageReport(report reviewstate.Report) reviewPageReport {
	out := pageReport(report)
	if out.Coverage != nil {
		out.Coverage = &reviewstate.Coverage{Summary: out.Coverage.Summary}
	}
	// Summary templates consume only title/ID, decision state/currency and the
	// open discussion count. Full decision attribution belongs to deck reading.
	out.Slides = append([]reviewstate.SlideReport{}, out.Slides...)
	for i := range out.Slides {
		slide := out.Slides[i]
		slide.Target = ""
		slide.Comments = 0
		slide.OpenLineThreads = 0
		slide.Callouts = nil
		slide.Decisions = append([]reviewstate.DecisionReport{}, slide.Decisions...)
		for j, d := range slide.Decisions {
			slide.Decisions[j] = reviewstate.DecisionReport{State: d.State, Currency: d.Currency}
		}
		out.Slides[i] = slide
	}
	return out
}

func reviewPageAuthors(record reviewPageRecord, all map[string]string) map[string]string {
	out := map[string]string{}
	for _, c := range record.Comments {
		if a := all[c.ID]; a != "" {
			out[c.ID] = a
		}
	}
	return out
}
func deckPageReport(report reviewstate.Report) reviewPageReport {
	out := pageReport(report)
	// Deck menus consume exact range/currency and attributed latest decisions;
	// summary-only identity/landing values are excluded from deck body inputs.
	out.ID, out.Title, out.Target = "", "", ""
	out.PullRequest = nil
	out.State = ""
	out.Slides = append([]reviewstate.SlideReport{}, out.Slides...)
	for i := range out.Slides {
		out.Slides[i].Title = ""
		out.Slides[i].Target = ""
		out.Slides[i].Comments = 0
		out.Slides[i].Callouts = nil
	}
	return out
}
