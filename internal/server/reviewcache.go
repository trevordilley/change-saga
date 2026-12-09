package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sync"

	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

// reviewCoverageCache keeps each review's coverage by exactly what it reads:
// the two commits of its range, the repository they are read as, the
// checkout's attribute files Git diffs them under, and the code its deck's
// Items reference. Commits never change, so an entry is
// right for as long as the review's Items are; a range that moves, or an Item
// that is edited, is a new key. Only coverage those alone decided is kept:
// not one a failed or abandoned read, or a pinned commit the repository
// lacks, had a part in.
type reviewCoverageCache struct {
	mutex   sync.Mutex
	entries map[string]*reviewstate.Coverage
	order   []string
	// reads counts coverages computed rather than found.
	reads int
}

// reviewCoverageLimit bounds the entries kept: a few per review is plenty,
// and an old range is only asked for again when its head moves back.
const reviewCoverageLimit = 128

func (a *app) reviewCoverage(ctx context.Context, review *saga.Review, rng reviewstate.Range, repository string, resolver *coderesolve.Resolver) (*reviewstate.Coverage, error) {
	return a.reviewCoverageWithResolver(ctx, review, rng, repository, resolver)
}
func (a *app) reviewCoverageWithResolver(ctx context.Context, review *saga.Review, rng reviewstate.Range, repository string, resolver coverage.Resolver) (*reviewstate.Coverage, error) {
	read := func() (*reviewstate.Coverage, error) {
		changes, err := gitdiff.ReadWithOptions(ctx, a.sourceDir, repository, rng.BaseOID, rng.HeadOID, gitdiff.ReadOptions{AllowRepositoryMismatch: true, ExactBounds: true})
		if err != nil {
			return nil, err
		}
		return reviewstate.Evaluate(ctx, review, changes, resolver), nil
	}
	top, err := gitexec.TopLevel(ctx, a.sourceDir)
	if err != nil {
		return read()
	}

	attributes, err := gitdiff.ComparisonIdentity(ctx, top, rng.BaseOID, rng.HeadOID)
	if err != nil {
		return read()
	}
	key, err := reviewCoverageKey(review, rng, repository, attributes)
	if err != nil {
		return read()
	}
	cache := &a.reviewCoverages
	cache.mutex.Lock()
	covered, ok := cache.entries[key]
	cache.mutex.Unlock()
	if ok {
		return covered, nil
	}
	changes, err := gitdiff.ReadWithOptions(ctx, a.sourceDir, repository, rng.BaseOID, rng.HeadOID, gitdiff.ReadOptions{AllowRepositoryMismatch: true, ExactBounds: true})
	if err != nil {
		return nil, err
	}
	settled := &settledResolver{resolver: resolver}
	covered = reviewstate.Evaluate(ctx, review, changes, settled)
	after, contextErr := gitdiff.ComparisonIdentity(ctx, top, rng.BaseOID, rng.HeadOID)
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	cache.reads++
	if settled.provisional.Load() || ctx.Err() != nil || contextErr != nil || after != attributes {
		return covered, nil
	}
	if cache.entries == nil {
		cache.entries = map[string]*reviewstate.Coverage{}
	}
	if _, present := cache.entries[key]; !present {
		cache.order = append(cache.order, key)
		for len(cache.order) > reviewCoverageLimit {
			delete(cache.entries, cache.order[0])
			cache.order = cache.order[1:]
		}
	}
	cache.entries[key] = covered
	return covered, nil
}

// The report returned by a live read must be the exact value accepted under
// the subsequently captured context. Merely finding another report at that key
// could mislabel an in-build drift when the new context was cached previously.
func (a *app) cachedReviewCoverageMatches(review *saga.Review, rng reviewstate.Range, repository, attributes string, covered *reviewstate.Coverage) (bool, error) {
	key, err := reviewCoverageKey(review, rng, repository, attributes)
	if err != nil {
		return false, err
	}
	a.reviewCoverages.mutex.Lock()
	defer a.reviewCoverages.mutex.Unlock()
	return covered != nil && a.reviewCoverages.entries[key] == covered, nil
}

// checkoutAttributes identifies the attribute files of dir's checkout. Git
// reads them even when diffing two commits ('binary' and '-diff' change the
// patch), so whatever is kept from such a diff is kept under them too.
func checkoutAttributes(ctx context.Context, dir string) (string, error) {
	top, err := gitexec.TopLevel(ctx, dir)
	if err != nil {
		return "", err
	}
	return gitdiff.AttributesIdentity(top), nil
}

// reviewCoverageKey names what one review's coverage reads.
func reviewCoverageKey(review *saga.Review, rng reviewstate.Range, repository, attributes string) (string, error) {
	type item struct {
		Target string          `json:"target"`
		Code   []saga.CodeFile `json:"code"`
	}
	var items []item
	if review.Deck != nil {
		for _, slide := range review.Deck.Slides {
			for _, one := range slide.Items {
				items = append(items, item{Target: one.Target, Code: one.Code})
			}
		}
	}
	encoded, err := json.Marshal(struct {
		Base, Head, Repository, Attributes string
		Items                              []item
	}{rng.BaseOID, rng.HeadOID, repository, attributes, items})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}
