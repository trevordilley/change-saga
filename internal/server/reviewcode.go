package server

import (
	"bytes"
	"context"
	"net/http"

	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

// A review's Code Diff and its coverage are the two comparison views of the
// change it explains, and they live on the Review side: opening a review
// gives its deck, its Code Diff, and its coverage. Both are read over the
// review's own range, so they are the change under review rather than
// whatever comparison the reviewer happened to be opened with.

// reviewRange loads the review a request names together with its current
// range. It answers the request itself when either cannot be read.
func (a *app) reviewRange(w http.ResponseWriter, r *http.Request) (*saga.Saga, *saga.Review, reviewstate.Range, bool) {
	document := a.loadReviewDocument(w)
	if document == nil {
		return nil, nil, reviewstate.Range{}, false
	}
	review := document.FindReview(r.PathValue("id"))
	if review == nil {
		http.NotFound(w, r)
		return nil, nil, reviewstate.Range{}, false
	}
	rng, err := reviewstate.ResolveRange(r.Context(), a.sourceDir, review)
	if err != nil {
		http.Error(w, "The review's range could not be read: "+err.Error(), http.StatusConflict)
		return nil, nil, reviewstate.Range{}, false
	}
	return document, review, rng, true
}

// reviewCatalog is the changed-file metadata of a review's range: the same
// bounded catalog the comparison's Code Diff reads, over base..head instead.
func (a *app) reviewCatalog(ctx context.Context, document *saga.Saga, rng reviewstate.Range) (gitdiff.Catalog, error) {
	return gitdiff.ReadCatalogWithOptions(ctx, a.sourceDir, document.Manifest.Source.Repository, rng.BaseOID, rng.HeadOID, gitdiff.ReadOptions{AllowRepositoryMismatch: true})
}

// reviewCodeSurface is the review's Code Diff: every changed file of its
// range, with the selected file's hunks streamed in. It is the comparison
// Code Diff's page, given the review's catalog and its own routes back.
func (a *app) reviewCodeSurface(w http.ResponseWriter, r *http.Request) {
	document := a.loadReviewDocument(w)
	if document == nil {
		return
	}
	a.writeComparisonSurface(w, r, document)
}

// reviewFileDiffSurface streams one file's hunks from the review's range.
func (a *app) reviewFileDiffSurface(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("file") == "" {
		http.Error(w, "missing changed file", http.StatusBadRequest)
		return
	}
	document := a.loadReviewDocument(w)
	if document == nil {
		return
	}
	a.writeComparisonSurface(w, r, document)
}

// reviewCoverageSurface is how completely the review's deck explains its own
// range, on its own tab rather than crowded beside the slides.
func (a *app) reviewCoverageSurface(w http.ResponseWriter, r *http.Request) {
	document := a.loadReviewDocument(w)
	if document == nil {
		return
	}
	review := document.FindReview(r.PathValue("id"))
	if review == nil {
		http.NotFound(w, r)
		return
	}
	report := a.reviewReports(r.Context(), document, []*saga.Review{review})[0]
	view := reviewCoverageSurfaceView{Report: report}
	if report.Coverage != nil {
		view.Coverage = reviewCoverage(report.Coverage)
	}
	var body bytes.Buffer
	if err := reviewTemplates.ExecuteTemplate(&body, "review-coverage-surface", view); err != nil {
		http.Error(w, "The review's coverage could not be rendered.", http.StatusInternalServerError)
		return
	}
	writeIncrementalHeaders(w, "text/html; charset=utf-8")
	_, _ = w.Write(body.Bytes())
}

// reviewCoverageSurfaceView is the coverage tab of one review.
type reviewCoverageSurfaceView struct {
	Report   reviewstate.Report
	Coverage *reviewCoverageView
}
