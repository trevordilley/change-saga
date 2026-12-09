package reviewstate

import (
	"context"
	"reflect"
	"sync/atomic"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
)

// One Build owns this receipt. Resolver operations keep their native answers;
// eligibility records failed reads independently of currency/diagnostic output.
// Atomic state also covers native coverage readers sharing the same resolver.
type readEligibility struct{ failed atomic.Bool }
type eligibilityResolver struct {
	Resolver
	reads *readEligibility
}

func resolverNil(resolver Resolver) bool {
	if resolver == nil {
		return true
	}
	value := reflect.ValueOf(resolver)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	}
	return false
}
func (r *eligibilityResolver) Resolve(ctx context.Context, reference coderef.Reference, head string) coderesolve.Resolution {
	result := r.Resolver.Resolve(ctx, reference, head)
	if result.Provisional {
		r.reads.failed.Store(true)
	}
	return result
}
func (r *eligibilityResolver) Author(ctx context.Context, location coderef.Location, note string) (coderef.Reference, error) {
	result, err := r.Resolver.Author(ctx, location, note)
	if err != nil {
		// Author also fails for an ordinary deletion. Distinguish a missing file
		// at an available commit from a failed required read, without changing the
		// native returned error or currency algorithm.
		exists, commitErr := r.Resolver.CommitExists(ctx, location.Commit)
		_, found, blobErr := r.Resolver.Blob(ctx, location.Commit, location.Path)
		if !exists || commitErr != nil || found || blobErr != nil {
			r.reads.failed.Store(true)
		}
	}
	return result, err
}
func (r *eligibilityResolver) Blob(ctx context.Context, commit, path string) ([]byte, bool, error) {
	data, found, err := r.Resolver.Blob(ctx, commit, path)
	if err != nil {
		r.reads.failed.Store(true)
	}
	return data, found, err
}
func (r *eligibilityResolver) CommitExists(ctx context.Context, commit string) (bool, error) {
	exists, err := r.Resolver.CommitExists(ctx, commit)
	if err != nil || !exists {
		r.reads.failed.Store(true)
	}
	return exists, err
}
