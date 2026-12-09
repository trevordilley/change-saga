package server

import (
	"context"
	"fmt"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Native live report builders tolerate provisional reads as diagnostics. Full
// immutable pages require every consumed currency read to be settled. This
// wrapper changes no algorithm/default or other family's capture contract.
type reviewPageResolver struct {
	reviewstate.Resolver
	provisional bool
}

func (r *reviewPageResolver) Resolve(ctx context.Context, ref coderef.Reference, head string) coderesolve.Resolution {
	out := r.Resolver.Resolve(ctx, ref, head)
	r.provisional = r.provisional || out.Provisional
	return out
}
func (r *reviewPageResolver) Author(ctx context.Context, location coderef.Location, note string) (coderef.Reference, error) {
	out, err := r.Resolver.Author(ctx, location, note)
	if err != nil {
		// A file absent at one endpoint is an ordinary native deletion, while an
		// error authoring a file that exists is a failed required read.
		_, found, readErr := r.Resolver.Blob(ctx, location.Commit, location.Path)
		r.provisional = r.provisional || found || readErr != nil
	}
	return out, err
}
func (r *reviewPageResolver) Blob(ctx context.Context, commit, path string) ([]byte, bool, error) {
	data, found, err := r.Resolver.Blob(ctx, commit, path)
	r.provisional = r.provisional || err != nil
	return data, found, err
}
func (r *reviewPageResolver) CommitExists(ctx context.Context, commit string) (bool, error) {
	found, err := r.Resolver.CommitExists(ctx, commit)
	r.provisional = r.provisional || err != nil || !found
	return found, err
}
func buildReviewPageReport(ctx context.Context, s SelectedSnapshot, document *saga.Saga, review *saga.Review, validated reviewstate.Report, authors map[string]string, state reviewstate.State, resolver reviewstate.Resolver) (reviewstate.Report, error) {
	if resolver == nil || validated.Range == nil {
		return reviewstate.Report{}, fmt.Errorf("review page requires exact native source context")
	}
	if review.Deck != nil {
		for _, slide := range review.Deck.Slides {
			if _, err := saga.SlideDigest(slide); err != nil {
				return reviewstate.Report{}, fmt.Errorf("required exact review slide is unavailable: %w", err)
			}
		}
	}
	checked := &reviewPageResolver{Resolver: resolver}
	report := reviewstate.Build(ctx, review, reviewstate.Options{Checkout: s.SourceRoot, SagaRoot: s.SagaRoot, Repository: document.Manifest.Source.Repository, Resolver: checked, SkipCoverage: true, CapturedRange: validated.Range, CapturedState: &state, Authors: authors})
	if err := ctx.Err(); err != nil {
		return reviewstate.Report{}, err
	}
	if checked.provisional {
		return reviewstate.Report{}, fmt.Errorf("required review page currency read is provisional")
	}
	return report, nil
}
