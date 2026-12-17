//go:build !darwin && !linux && !freebsd && !openbsd && !netbsd && !dragonfly

package compiledsaga

import "context"

// Independent writers can compile in parallel on portable platforms. Staging
// and atomic publication coordinate their immutable results without lock leases.
func lockCompilation(ctx context.Context, _ string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return func() {}, nil
}
