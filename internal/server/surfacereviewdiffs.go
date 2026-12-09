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

// Original reference plus exact native resolution/patch is raw typed input.
// No source handles, rendered diff HTML, or absolute process locator is owned.
type reviewItemReference struct {
	Reference  coderef.Reference
	Resolution coderesolve.Resolution
}
type reviewItemRaw struct {
	Review, Target     string
	Range              reviewstate.Range
	AttributesIdentity string
	References         []reviewItemReference
	Patches            map[string]string
}

func captureReviewItem(ctx context.Context, s SelectedSnapshot, r *saga.Review, item *saga.Item, rng reviewstate.Range) (reviewItemRaw, error) {
	raw := reviewItemRaw{Review: r.ID, Target: item.Target, Range: rng, Patches: map[string]string{}}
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
	for _, file := range item.Code {
		for _, ref := range file.References {
			resolution := resolver.Resolve(ctx, ref, rng.HeadOID)
			if err := ctx.Err(); err != nil {
				return raw, err
			}
			if resolution.Provisional {
				return raw, fmt.Errorf("item diff resolution provisional")
			}
			path := ref.Path
			if resolution.Current() {
				path = resolution.Location.Path
			}
			if _, ok := raw.Patches[path]; !ok {
				patch, err := gitdiff.FileDiff(ctx, s.SourceRoot, rng.BaseOID, rng.HeadOID, path)
				if err != nil {
					return raw, err
				}
				raw.Patches[path] = patch
			}
			raw.References = append(raw.References, reviewItemReference{Reference: ref, Resolution: resolution})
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
func (raw reviewItemRaw) diff(ctx context.Context, index int) (*reviewDiffView, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entry := raw.References[index]
	native := &reviewDiffs{rng: raw.Range, rootResolved: true, patches: raw.Patches,
		resolve: func(context.Context, coderef.Reference, string) coderesolve.Resolution { return entry.Resolution },
		fileDiff: func(context.Context, string, string, string, ...string) (string, error) {
			return "", fmt.Errorf("required captured patch unavailable")
		},
	}
	return native.referenceDiff(ctx, entry.Reference), nil
}

// This is the native page selection, shared by boundary discovery and render.
// No Markdown/template/visual rendering participates in capture or keying.
func (raw reviewItemRaw) page(ctx context.Context, offset int) (reviewItemDiffsView, error) {
	return makeReviewItemDiffsView(ctx, raw.Review, raw.Target, len(raw.References), offset, raw.diff)
}
func (raw reviewItemRaw) offsets(ctx context.Context) ([]int, error) {
	offsets := []int{0}
	at := 0
	for at < len(raw.References) {
		view, err := raw.page(ctx, at)
		if err != nil {
			return nil, err
		}
		at += len(view.Diffs)
		if view.More == nil {
			break
		}
		offsets = append(offsets, at)
	}
	return offsets, ctx.Err()
}
