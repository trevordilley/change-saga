package server

import (
	"context"
	"github.com/twentyideas/changesaga/internal/reviewstate"
)

// Native report read control is process-local and scoped to one request. The
// ordinary and selected native report owners share this small resolver seam;
// tests can fail actual reads without replacing reports or their algorithm.
// No callback, context or eligibility receipt is stored in a portable DTO.
type reviewReportResolverKey struct{}

func reviewReportResolver(ctx context.Context, resolver reviewstate.Resolver) reviewstate.Resolver {
	if control, ok := ctx.Value(reviewReportResolverKey{}).(func(reviewstate.Resolver) reviewstate.Resolver); ok {
		return control(resolver)
	}
	return resolver
}
