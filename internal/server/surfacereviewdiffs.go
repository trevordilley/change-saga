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

// The native view builder runs only after lookup misses. Capture computes
// continuation boundaries from owned source windows, without constructing a
// review/page/diff view or executing Markdown/templates.
func (raw reviewItemRaw) page(ctx context.Context, offset int) (reviewItemDiffsView, error) {
	return makeReviewItemDiffsView(ctx, raw.Review, raw.Target, len(raw.References), offset, raw.diff)
}
func (raw reviewItemRaw) sourceLineCount(ctx context.Context, index int) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	entry := raw.References[index]
	path, start, end := entry.Reference.Path, entry.Reference.Start, entry.Reference.End
	atHead := entry.Resolution.Current()
	if atHead {
		path, start, end = entry.Resolution.Location.Path, entry.Resolution.Location.Start, entry.Resolution.Location.End
	} else if !entry.Reference.WholeFile() {
		start, end = 0, 0
	}
	patch, ok := raw.Patches[path]
	if !ok {
		return 0, fmt.Errorf("required captured patch unavailable for %s", path)
	}
	// Reuse the native patch-window and context trimming algorithms. These
	// source rows are counted only; note/HTML/view projection remains miss-only.
	lines := diffLinesTouching(patch, start, end)
	if atHead && start > 0 {
		lines = trimDiffToRange(lines, start, end, reviewDiffContext)
	}
	return min(len(lines), reviewDiffLineCap), ctx.Err()
}
func (raw reviewItemRaw) offsets(ctx context.Context) ([]int, error) {
	offsets := []int{0}
	for at := 0; at < len(raw.References); {
		next, lines := at, 0
		for next < len(raw.References) && (next == at || (next-at < reviewItemDiffsPage && lines < reviewItemDiffLinesPage)) {
			count, err := raw.sourceLineCount(ctx, next)
			if err != nil {
				return nil, err
			}
			lines += count
			next++
		}
		at = next
		if at < len(raw.References) {
			offsets = append(offsets, at)
		}
	}
	return offsets, ctx.Err()
}
