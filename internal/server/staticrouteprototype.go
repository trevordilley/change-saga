package server

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/prototypes"
)

// Capture exact prototype-page selections declared by the native technical
// composition receipt while the selected sources still exist. Asset capture
// already owns the saved package members; its human prototype page is a
// separate native read and must be captured through the existing product owner.
// This never parses HTML or manufactures an owner from an emitted URL.
func captureStaticPrototypePages(ctx context.Context, selected SelectedSnapshot, technical *TechnicalPageDataset, product *ProductDataset, related *relatedReviewIndex) error {
	requests := map[ProductPageArgs]bool{}
	var walk func(technicalPageRaw, map[ProductPageArgs]bool) error
	walk = func(raw technicalPageRaw, parent map[ProductPageArgs]bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if raw.Board != nil {
			for _, input := range raw.Board.Prototypes {
				source := input.Element.Source
				if source == nil {
					return fmt.Errorf("native prototype appearance lacks typed source pin")
				}
				parts := strings.Split(source.Target, ":")
				if len(parts) != 5 {
					return fmt.Errorf("native prototype appearance has invalid target %q", source.Target)
				}
				expected, err := prototypes.PrototypeURN(technical.sagaID, parts[4])
				if err != nil || expected != source.Target || !currentrecord.ValidDigest(source.Revision) {
					return fmt.Errorf("native prototype appearance has invalid same-Saga target %q", source.Target)
				}
				args := ProductPageArgs{Kind: ProductPrototype, ID: parts[4], ContentDigest: source.Revision}
				requests[args] = true
				parent[args] = true
			}
		}
		if raw.Single != nil {
			return walk(*raw.Single, parent)
		}
		return nil
	}
	for _, pages := range [][]technicalCapturedPage{technical.pages, technical.inlineBoards} {
		for i := range pages {
			page := &pages[i]
			var raw technicalPageRaw
			if len(page.Content.raw) == 0 && page.Content.directory != nil {
				continue
			}
			if err := json.Unmarshal(page.Content.raw, &raw); err != nil {
				return err
			}
			parent := map[ProductPageArgs]bool{}
			if err := walk(raw, parent); err != nil {
				return err
			}
			sorted := make([]ProductPageArgs, 0, len(parent))
			for args := range parent {
				sorted = append(sorted, args)
			}
			sort.Slice(sorted, func(i, j int) bool {
				return sorted[i].ID+"\x00"+sorted[i].ContentDigest < sorted[j].ID+"\x00"+sorted[j].ContentDigest
			})
			seen := map[string]bool{}
			for _, read := range page.Content.reads {
				key, err := read.canonical()
				if err != nil {
					return err
				}
				seen[string(key)] = true
			}
			for _, args := range sorted {
				read := ProductPageRequest(args)
				key, err := read.canonical()
				if err != nil {
					return err
				}
				if !seen[string(key)] {
					page.Content.reads = append(page.Content.reads, read)
					seen[string(key)] = true
				}
			}
		}
	}

	ordered := make([]ProductPageArgs, 0, len(requests))
	for request := range requests {
		ordered = append(ordered, request)
	}
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].ID+"\x00"+ordered[i].ContentDigest < ordered[j].ID+"\x00"+ordered[j].ContentDigest
	})
	for _, args := range ordered {
		if _, exists := product.pages[args]; exists {
			continue
		}
		content, err := CaptureSelectedProductPage(ctx, selected, ProductPageRequest(args), related)
		if err != nil {
			return fmt.Errorf("capture native saved prototype page %s@%s: %w", args.ID, args.ContentDigest, err)
		}
		product.pages[args] = content
		product.order = append(product.order, args)
	}
	return ctx.Err()
}
