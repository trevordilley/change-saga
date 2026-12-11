package server

import (
	"context"
	"net/http"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// Construction is I/O-free and independent of the optional local store. Upload
// configuration alone never constructs a reader or a provider client.
func newSharedResponseReader(options fragmentcache.SharedOptions, transport http.RoundTripper) (*fragmentcache.SharedReader, error) {
	if options.ReadBase == "" {
		return nil, nil
	}
	return fragmentcache.NewSharedReader(options, transport)
}

// Only existing admitted native read units opt in here; live shells, mutation
// endpoints and provisional diagnostics keep their original execution path.
func (a *app) liveSurfacePreparer(producer SurfaceProducer) SurfacePreparer {
	return SurfacePreparer{Producer: producer, Cache: a.narratives.cache, Shared: a.narratives.shared}
}

// Lookup never holds a mutation lock or writes. Reader owns the total remote
// chain budget. Recheck under the ORIGINAL context after every remote miss:
// another request may have filled the normal cache while HTTPS was in flight.
func (p SurfacePreparer) lookupPrepared(ctx context.Context, spec SurfaceSpec) (fragmentcache.Fragment, []byte, bool) {
	cache := p.Cache
	if cache == nil && p.Store != nil {
		cache = p.Store
	}
	var local fragmentcache.SharedLocalLookup
	if cache != nil {
		local = cache.Lookup
		if hit, ok := local(spec.InputFingerprint, spec.Surface, spec.Renderer); ok {
			return hit, nil, true
		}
	}
	if p.Shared == nil {
		return fragmentcache.Fragment{}, nil, false
	}
	lookup := p.Shared.Lookup
	if p.Store != nil && retainsNativeDiscovery(p.Producer) {
		lookup = p.Shared.LookupWithDiscovery
	}
	result := lookup(ctx, spec.InputFingerprint, spec.Surface, spec.Renderer, local)
	if result.Outcome == fragmentcache.SharedReadHit {
		return result.Fragment, result.Discovery, true
	}
	if ctx.Err() == nil && local != nil {
		hit, ok := local(spec.InputFingerprint, spec.Surface, spec.Renderer)
		return hit, nil, ok
	}
	return fragmentcache.Fragment{}, nil, false
}
