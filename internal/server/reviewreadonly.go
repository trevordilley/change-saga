package server

import (
	"strings"
	"time"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Reading capability is independent of a saved review's merge state. The
// defaults of the native live templates remain interactive.
func discussionViews(threads []*reviewstate.Thread, target, id, token string, frozen, readOnly bool, authors map[string]string) []*reviewThreadView {
	views := threadViewsFor(threads, target, id, token, frozen)
	for _, v := range views {
		projectThreadCapability(v, readOnly, authors)
	}
	return views
}
func projectThreadCapability(v *reviewThreadView, readOnly bool, authors map[string]string) {
	v.ReadOnly = readOnly
	if !readOnly {
		return
	}
	v.Token = ""
	for i := range v.Comments {
		if author := authors[v.Comments[i].ID]; author != "" {
			v.Comments[i].Author = author + " · " + v.Comments[i].Author
		}
	}
}

// original is captured source bytes, separate from the bounded native quote.
func projectLineThread(review *saga.Review, thread *reviewstate.Thread, rng *reviewstate.Range, line reviewstate.LineThread, original []byte, token string, readOnly bool, authors map[string]string) *reviewLineThreadView {
	v := &reviewLineThreadView{reviewThreadView: threadView(thread, review.ID, token, review.Merged != nil), Line: line}
	projectThreadCapability(v.reviewThreadView, readOnly, authors)
	if rng != nil {
		v.Head, v.Base = rng.HeadOID, rng.BaseOID
	}
	if v.Outdated() && original != nil {
		anchor := thread.Root.CodeLine
		lines := coderef.Lines(original)
		for number := anchor.Start; number <= anchor.End && number <= len(lines); number++ {
			if len(v.Original) == reviewLineOriginalCap {
				v.OriginalMore = anchor.End - number + 1
				break
			}
			v.Original = append(v.Original, referenceCodeLine{Number: number, Text: strings.TrimRight(string(lines[number-1]), "\r\n")})
		}
	}
	return v
}

type reviewAnnotationMessage struct{ Author, Body, CreatedAt string }
type reviewAnnotation struct {
	ID, Target string
	Anchor     *saga.ReviewAnchor
	Deleted    bool
	Messages   []reviewAnnotationMessage
}
type reviewAnnotationsResponse struct {
	Frozen      bool
	Annotations []reviewAnnotation
	ReadOnly    bool `json:",omitempty"`
}

func projectReviewAnnotations(review *saga.Review, readOnly bool, authors map[string]string) reviewAnnotationsResponse {
	response := reviewAnnotationsResponse{Frozen: review.Merged != nil, ReadOnly: readOnly, Annotations: []reviewAnnotation{}}
	for _, thread := range reviewstate.Threads(review.Comments) {
		if thread.Root.AnnotationAction != "create" || thread.Root.Anchor == nil {
			continue
		}
		entry := reviewAnnotation{ID: thread.Root.ID, Target: thread.Root.Target, Anchor: thread.Root.Anchor}
		for _, comment := range append([]saga.ReviewComment{thread.Root}, thread.Replies...) {
			switch comment.AnnotationAction {
			case "create", "update":
				entry.Anchor, entry.Deleted = comment.Anchor, false
			case "delete":
				entry.Deleted = true
			}
			if comment.AnnotationAction == "" || comment.AnnotationAction == "create" {
				author := reviewerSeat(comment.Reviewer)
				if readOnly && authors[comment.ID] != "" {
					author = authors[comment.ID] + " · " + author
				}
				entry.Messages = append(entry.Messages, reviewAnnotationMessage{Author: author, Body: comment.Body, CreatedAt: comment.CreatedAt.Format(time.RFC3339)})
			}
		}
		response.Annotations = append(response.Annotations, entry)
	}
	return response
}

// readingProjection applies the same capability to a native review page and
// its nested discussions, without relabelling it as merged or changing a live
// projection another caller owns. Page capture callers supply saved authors.
func (v reviewPageView) readingProjection(authors map[string]string) reviewPageView {
	v.ReadOnly, v.MutationToken = true, ""
	cloneThreads := func(threads []*reviewThreadView) []*reviewThreadView {
		var result []*reviewThreadView
		for _, thread := range threads {
			clone := *thread
			clone.Comments = append([]reviewCommentView(nil), thread.Comments...)
			projectThreadCapability(&clone, true, authors)
			result = append(result, &clone)
		}
		return result
	}
	slides := make([]*reviewSlideView, 0, len(v.Slides))
	for _, slide := range v.Slides {
		clone := *slide
		clone.Mine, clone.Snapshot = nil, ""
		clone.Threads = cloneThreads(slide.Threads)
		clone.Items = make([]*reviewItemView, 0, len(slide.Items))
		for _, item := range slide.Items {
			copy := *item
			copy.Threads = cloneThreads(item.Threads)
			clone.Items = append(clone.Items, &copy)
		}
		slides = append(slides, &clone)
	}
	v.Slides = slides
	return v
}

// The live wire contract always includes snapshot, even when unavailable.
// Captured reading responses contain no visitor authorization identity at all.
type readonlyReviewFeedbackResponse struct {
	Target  string                  `json:"target"`
	Frozen  bool                    `json:"frozen"`
	Menu    string                  `json:"menu"`
	Report  reviewstate.SlideReport `json:"report"`
	Threads map[string]string       `json:"threads"`
}

func (v reviewFeedback) readingResponse() readonlyReviewFeedbackResponse {
	return readonlyReviewFeedbackResponse{Target: v.Target, Frozen: v.Frozen, Menu: v.Menu, Report: v.Report, Threads: v.Threads}
}
