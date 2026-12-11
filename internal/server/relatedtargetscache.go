package server

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sync"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/prepdiag"
	"github.com/twentyideas/changesaga/internal/store"
)

// Results depend on exact source ranges and consumed documentation code, not
// the whole Saga commit. Each successful range survives an interrupted bundle
// build and can be reused by a later commit with unchanged code inputs.
type relatedTargetsCache struct {
	root, namespace string
	attributes      map[string]string
	flights         sync.Map
}
type relatedTargetsRecord struct {
	Key     string
	Targets []string
}
type relatedTargetsFlight struct {
	once    sync.Once
	targets []string
	err     error
}

func selectedRelatedTargetsCache(ctx context.Context, s SelectedSnapshot) *relatedTargetsCache {
	if !publicationSnapshot(ctx) {
		return nil
	}
	cache, _ := ctx.Value(nativeAcquisitionCacheKey{}).(*fragmentcache.Store)
	if cache == nil {
		return nil
	}
	sourceRepository := s.View.Snapshot.Repository
	if s.View.Snapshot.Source != nil {
		sourceRepository = s.View.Snapshot.Source.Repository
	}
	ns, err := json.Marshal(struct {
		Version                      int
		Repository, SourceRepository fragmentcache.Namespace
		Renderer                     fragmentcache.Renderer
	}{1, s.View.Snapshot.Repository, sourceRepository, s.View.Snapshot.Renderer})
	if err != nil {
		return nil
	}
	root, err := store.EnsureDirWithin(cache.Root(), filepath.Join(cache.Root(), "related-targets-v1"))
	if err != nil {
		return nil
	}
	attributes := map[string]string{}
	for _, r := range s.View.ReviewRanges {
		attributes[r.Base+"\x00"+r.Head] = r.AttributesIdentity
	}
	return &relatedTargetsCache{root: root, namespace: string(ns), attributes: attributes}
}
func (c *relatedTargetsCache) path(key string) string {
	return filepath.Join(c.root, string(fragmentcache.DigestOutput([]byte(c.namespace + "\x00" + key)))[len("sha256:"):]+".json")
}
func (c *relatedTargetsCache) compute(ctx context.Context, key string, load func() ([]string, error)) ([]string, error) {
	if c == nil {
		return load()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entry, _ := c.flights.LoadOrStore(key, &relatedTargetsFlight{})
	f := entry.(*relatedTargetsFlight)
	f.once.Do(func() {
		var record relatedTargetsRecord
		path := c.path(key)
		if readNativeInput(path, &record) && record.Key == key {
			f.targets = record.Targets
			prepdiag.Count(ctx, "related_range_hit", 1)
			return
		}
		prepdiag.Count(ctx, "related_range_compute", 1)
		f.targets, f.err = load()
		if f.err == nil {
			f.err = ctx.Err()
		}
		if f.err != nil {
			return
		}
		data, err := json.Marshal(relatedTargetsRecord{Key: key, Targets: f.targets})
		if err != nil {
			return
		}
		data, err = json.Marshal(nativeAcquisitionRecord{Checksum: fragmentcache.DigestOutput(data), Data: data})
		if err == nil && len(data) <= fragmentcache.MaxPreparationCheckpointBytes {
			_ = store.WriteCacheFile(path, data, 0o600, false)
		}
	})
	if f.err != nil {
		c.flights.CompareAndDelete(key, f)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return append([]string(nil), f.targets...), f.err
}
