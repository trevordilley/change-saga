package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/prepdiag"
)

type surfaceDiscoveryObserverKey struct{}

func observeSurfaceDiscovery(ctx context.Context, event string) {
	if observe, ok := ctx.Value(surfaceDiscoveryObserverKey{}).(func(string)); ok {
		observe(event)
	}
}

// A versioned immutable discovery chunk belongs to an exact native input and
// output. It carries typed logical references only, never native body authority.
type surfaceDiscovery struct {
	Version  int                        `json:"version"`
	Input    fragmentcache.InputKey     `json:"input"`
	Output   fragmentcache.OutputDigest `json:"output"`
	Surface  fragmentcache.Surface      `json:"surface"`
	Renderer fragmentcache.Renderer     `json:"renderer"`
	Requests []string                   `json:"requests"`
}

func encodeSurfaceDiscovery(spec SurfaceSpec, body []byte, reads []SurfaceRequest) []byte {
	if len(reads) > 4096 {
		return nil
	}
	chunk := surfaceDiscovery{Version: 1, Input: spec.InputFingerprint, Output: fragmentcache.DigestOutput(body), Surface: spec.Surface, Renderer: spec.Renderer, Requests: []string{}}
	seen := map[string]bool{}
	for _, read := range reads {
		id, err := read.canonical()
		if err != nil {
			return nil
		}
		if _, err = decodeSurfaceRequest(string(id)); err != nil {
			return nil
		}
		if !seen[string(id)] {
			chunk.Requests = append(chunk.Requests, string(id))
			seen[string(id)] = true
		}
	}
	sort.Strings(chunk.Requests)
	data, err := json.Marshal(chunk)
	if err != nil || len(data) > fragmentcache.MaxDiscoveryBytes {
		return nil
	}
	return data
}
func decodeSurfaceDiscovery(data []byte, spec SurfaceSpec, body []byte) ([]SurfaceRequest, error) {
	if len(data) > fragmentcache.MaxDiscoveryBytes {
		return nil, fmt.Errorf("discovery exceeds bounds")
	}
	var chunk surfaceDiscovery
	if err := json.Unmarshal(data, &chunk); err != nil {
		return nil, err
	}
	canonical, _ := json.Marshal(chunk)
	if !bytes.Equal(canonical, data) || chunk.Version != 1 || chunk.Input != spec.InputFingerprint || chunk.Output != fragmentcache.DigestOutput(body) || chunk.Surface != spec.Surface || chunk.Renderer != spec.Renderer || len(chunk.Requests) > 4096 {
		return nil, fmt.Errorf("discovery does not match current verified native input/output")
	}
	reads := make([]SurfaceRequest, 0, len(chunk.Requests))
	seen := map[string]bool{}
	for _, id := range chunk.Requests {
		if seen[id] {
			return nil, fmt.Errorf("duplicate discovery reference")
		}
		seen[id] = true
		read, err := decodeSurfaceRequest(id)
		if err != nil {
			return nil, err
		}
		reads = append(reads, read)
	}
	return reads, nil
}
func (p SurfacePreparer) discoveryStore() *fragmentcache.Store {
	if store, ok := p.Store.(*fragmentcache.Store); ok {
		return store
	}
	if store, ok := p.Cache.(*fragmentcache.Store); ok {
		return store
	}
	return nil
}
func (p SurfacePreparer) discoverPreparedReads(ctx context.Context, spec SurfaceSpec, body []byte, remote []byte) ([]SurfaceRequest, []byte, error) {
	cache := p.discoveryStore()
	if !retainsNativeDiscovery(p.Producer) {
		cache = nil
	}
	if cache != nil {
		if data, hit, err := cache.ReadDiscovery(ctx, spec.InputFingerprint); err == nil && hit {
			if reads, err := decodeSurfaceDiscovery(data, spec, body); err == nil {
				prepdiag.Count(ctx, "discovery_cache_hit", 1)
				observeSurfaceDiscovery(ctx, "reuse")
				return reads, data, nil
			}
		}
	}
	if retainsNativeDiscovery(p.Producer) && len(remote) > 0 {
		if reads, err := decodeSurfaceDiscovery(remote, spec, body); err == nil {
			observeSurfaceDiscovery(ctx, "shared")
			prepdiag.Count(ctx, "discovery_shared_hit", 1)
			return reads, remote, nil
		}
	}
	prepdiag.Count(ctx, "discovery_capture", 1)
	observeSurfaceDiscovery(ctx, "capture")
	reads, err := p.Producer.DiscoverReadDependencies(ctx, spec, body)
	if err != nil {
		return nil, nil, err
	}
	if !retainsNativeDiscovery(p.Producer) {
		return reads, nil, nil
	}
	return reads, encodeSurfaceDiscovery(spec, body, reads), nil
}

// Only audited native adapters whose discovery consumes owned spec inputs and
// body bytes opt in. A replacement/custom producer retains its existing calls.
func retainsNativeDiscovery(producer SurfaceProducer) bool {
	switch producer.(type) {
	case NarrativeSurfaceProducer, PageShellProducer, staticCorePageProducer,
		ProductSectionProducer, AssetSurfaceProducer, FragmentWrapperSurfaceProducer,
		*CoverageSurfaceProducer, *HistorySurfaceProducer, PinnedCodeSurfaceProducer,
		*DeprecationReadDataset, TechnicalInspectorSurfaceProducer, planTaskEssayProducer,
		reviewReadProducer, staticNativeProducer, *selectedNativeCatalog, *StaticRouteRegistry:
		return true
	}
	return false
}
