package server

import (
	"context"
	"fmt"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Native owned source receipts, not reference display views. The read side owns
// selected rows/status/counts before keying; only a miss projects captions and
// diagnostic text through the same native projection as the live endpoint.
type reviewItemRaw struct {
	Review, Target     string
	AttributesIdentity string
	Reads              []reviewDiffRead
}

func captureReviewItem(ctx context.Context, s SelectedSnapshot, r *saga.Review, item *saga.Item, rng reviewstate.Range) (reviewItemRaw, error) {
	raw := reviewItemRaw{Review: r.ID, Target: item.Target}
	resolver, _, close, err := (PinnedCodeSurfaceProducer{SourceRoot: s.SourceRoot}).codeContext(ctx, s.View)
	if err != nil {
		return raw, err
	}
	defer close()
	if resolver == nil {
		return raw, fmt.Errorf("item diffs require selected resolver")
	}
	before, err := gitdiff.ComparisonIdentity(ctx, s.SourceRoot, rng.BaseOID, rng.HeadOID)
	if err != nil {
		return raw, err
	}
	found := false
	for _, v := range s.View.ReviewRanges {
		if v.ID == r.ID && v.Base == rng.BaseOID && v.Head == rng.HeadOID && v.AttributesIdentity == before {
			found = true
		}
	}
	if !found {
		return raw, fmt.Errorf("item diff range/attributes differ from selected review")
	}
	raw.AttributesIdentity = before
	native := newReviewDiffs(s.SourceRoot, nil, rng)
	provisional := false
	native.resolve = func(ctx context.Context, reference coderef.Reference, head string) coderesolve.Resolution {
		resolution := resolver.Resolve(ctx, reference, head)
		provisional = provisional || resolution.Provisional
		return resolution
	}
	for _, file := range item.Code {
		for _, reference := range file.References {
			receipt, err := native.readReference(ctx, reference)
			if err != nil {
				return raw, err
			}
			if err := ctx.Err(); err != nil {
				return raw, err
			}
			if provisional {
				return raw, fmt.Errorf("item diff resolution provisional")
			}
			// Bound owned row memory without changing native unbounded referenceDiff.
			// Omitted retains the exact native per-reference clipping count.
			raw.Reads = append(raw.Reads, receipt.bounded())
		}
	}
	after, err := gitdiff.ComparisonIdentity(ctx, s.SourceRoot, rng.BaseOID, rng.HeadOID)
	if err != nil {
		return raw, err
	}
	if after != before {
		return raw, fmt.Errorf("item diff inputs changed during capture")
	}
	return raw, ctx.Err()
}
func (raw reviewItemRaw) sourceLineCount(ctx context.Context, index int) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if raw.Reads[index].Unreadable {
		return 0, fmt.Errorf("required captured source read is unavailable")
	}
	return len(raw.Reads[index].Rows), nil
}
func (raw reviewItemRaw) diff(ctx context.Context, index int) (*reviewDiffView, error) {
	if _, err := raw.sourceLineCount(ctx, index); err != nil {
		return nil, err
	}
	return raw.Reads[index].project(ctx), nil
}
func (raw reviewItemRaw) page(ctx context.Context, offset int) (reviewItemDiffsView, error) {
	return makeReviewItemDiffsView(ctx, raw.Review, raw.Target, len(raw.Reads), offset, raw.diff)
}
func (raw reviewItemRaw) offsets(ctx context.Context) ([]int, error) {
	offsets := []int{0}
	for at := 0; at < len(raw.Reads); {
		traceReviewDiff(ctx, reviewDiffBoundary)
		next, err := reviewItemDiffPageEnd(ctx, len(raw.Reads), at, raw.sourceLineCount)
		if err != nil {
			return nil, err
		}
		at = next
		if at < len(raw.Reads) {
			offsets = append(offsets, at)
		}
	}
	return offsets, ctx.Err()
}
