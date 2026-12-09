package server

import (
	"context"
	"fmt"
	"time"

	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

// CapturedReviewState is an already-captured native landing fact. Unrecorded
// reviews require one from their caller; temporary files do not own ref history.
// Its LandedIn label is captured data, never a ref to resolve during preparation.
type CapturedReviewState struct {
	ID    string
	State reviewstate.State
}

func capturedReviewState(ctx context.Context, review *saga.Review, states []CapturedReviewState) (reviewstate.State, error) {
	if review.Merged != nil {
		return reviewstate.NewLandings("").Detect(ctx, review), nil
	}
	for _, saved := range states {
		if saved.ID != review.ID {
			continue
		}
		state := saved.State
		if (state.State != reviewstate.StateOpen && state.State != reviewstate.StateMerged) || (state.Source != reviewstate.StateDetected && state.Source != reviewstate.StateUnknown) || state.Source == reviewstate.StateUnknown && (state.State != reviewstate.StateOpen || state.LandedIn != "") {
			return reviewstate.State{}, fmt.Errorf("invalid captured native landing state for review %s", review.ID)
		}
		return state, nil
	}
	return reviewstate.State{}, fmt.Errorf("review %s requires an explicit captured native landing state", review.ID)
}

// Fixed consumed DTOs avoid authored storage codecs and borrowed Path/Directory
// locators. Native values are reconstructed only for the existing projections.
type savedReviewInputs struct {
	ID, Target, Title string
	Merged            *saga.ReviewMerge
	Slides            []savedFeedbackSlide
	Comments          []savedFeedbackComment
}
type savedFeedbackSlide struct {
	ID, Target, Title, Takeaway string
	ItemTargets                 []string
}
type savedFeedbackComment struct {
	ID, Target, ReplyTo, Body, State string
	Anchor                           *saga.ReviewAnchor
	AnnotationAction                 string
	CodeLine                         *saga.ReviewCodeLine
	Reviewer                         saga.ReviewerIdentity
	Commit                           string
	CreatedAt                        time.Time
}

func captureFeedbackComment(c saga.ReviewComment) savedFeedbackComment {
	return savedFeedbackComment{ID: c.ID, Target: c.Target, ReplyTo: c.ReplyTo, Body: c.Body, State: c.State, Anchor: c.Anchor, AnnotationAction: c.AnnotationAction, CodeLine: c.CodeLine, Reviewer: c.Reviewer, Commit: c.Commit, CreatedAt: c.CreatedAt}
}
func (c savedFeedbackComment) native() saga.ReviewComment {
	return saga.ReviewComment{ID: c.ID, Target: c.Target, ReplyTo: c.ReplyTo, Body: c.Body, State: c.State, Anchor: c.Anchor, AnnotationAction: c.AnnotationAction, CodeLine: c.CodeLine, Reviewer: c.Reviewer, Commit: c.Commit, CreatedAt: c.CreatedAt}
}
func captureFeedbackReview(r *saga.Review) savedReviewInputs {
	v := savedReviewInputs{ID: r.ID, Target: r.Target, Title: r.Title, Merged: r.Merged}
	if r.Deck != nil {
		for _, s := range r.Deck.Slides {
			slide := savedFeedbackSlide{ID: s.ID, Target: s.Target, Title: s.Title, Takeaway: s.Takeaway}
			for _, item := range s.Items {
				slide.ItemTargets = append(slide.ItemTargets, item.Target)
			}
			v.Slides = append(v.Slides, slide)
		}
	}
	for _, c := range r.Comments {
		v.Comments = append(v.Comments, captureFeedbackComment(c))
	}
	return v
}
func (v savedReviewInputs) native() saga.Review {
	r := saga.Review{ReviewManifest: saga.ReviewManifest{ID: v.ID, Title: v.Title, Merged: v.Merged}, Target: v.Target}
	if v.Slides != nil {
		r.Deck = &saga.Deck{}
		for _, s := range v.Slides {
			slide := &saga.Slide{SlideManifest: saga.SlideManifest{ID: s.ID, Title: s.Title, Takeaway: s.Takeaway}, Target: s.Target}
			for _, target := range s.ItemTargets {
				slide.Items = append(slide.Items, &saga.Item{Target: target})
			}
			r.Deck.Slides = append(r.Deck.Slides, slide)
		}
	}
	for _, c := range v.Comments {
		r.Comments = append(r.Comments, c.native())
	}
	return r
}

type savedFeedbackThread struct {
	Root    savedFeedbackComment
	Replies []savedFeedbackComment
	State   string
}

func captureFeedbackThread(t *reviewstate.Thread) savedFeedbackThread {
	v := savedFeedbackThread{Root: captureFeedbackComment(t.Root), State: t.State}
	for _, c := range t.Replies {
		v.Replies = append(v.Replies, captureFeedbackComment(c))
	}
	return v
}
func (v savedFeedbackThread) native() reviewstate.Thread {
	t := reviewstate.Thread{Root: v.Root.native(), State: v.State}
	for _, c := range v.Replies {
		t.Replies = append(t.Replies, c.native())
	}
	return t
}

type savedReviewReportInputs struct {
	ID, Title, Target, Base, Head string
	PullRequest                   *saga.PullRequest
	Range                         *reviewstate.Range
	Merged                        *saga.ReviewMerge
	State, StateSource, LandedIn  string
	Slides                        []reviewstate.SlideReport
	Diagnostics                   []string
}

func captureFeedbackReport(r reviewstate.Report) savedReviewReportInputs {
	return savedReviewReportInputs{ID: r.ID, Title: r.Title, Target: r.Target, Base: r.Base, Head: r.Head, PullRequest: r.PullRequest, Range: r.Range, Merged: r.Merged, State: r.State, StateSource: r.StateSource, LandedIn: r.LandedIn, Slides: r.Slides, Diagnostics: r.Diagnostics}
}
func (v savedReviewReportInputs) native() reviewstate.Report {
	return reviewstate.Report{ID: v.ID, Title: v.Title, Target: v.Target, Base: v.Base, Head: v.Head, PullRequest: v.PullRequest, Range: v.Range, Merged: v.Merged, State: v.State, StateSource: v.StateSource, LandedIn: v.LandedIn, Slides: v.Slides, Diagnostics: v.Diagnostics}
}
