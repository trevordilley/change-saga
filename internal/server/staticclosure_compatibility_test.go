package server

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// Optional read-only probe before a retained-fixture replay. Renderer identity
// is the actual current binary's native identity; nothing overrides it to force
// a warm hit. Incompatibility is a valid reason to require native preparation.
func TestStaticClosureRetainedNativeRendererCompatibility(t *testing.T) {
	cache := os.Getenv("STATIC_CLOSURE_RETAINED_CACHE")
	if cache == "" {
		t.Skip("explicit retained native cache required")
	}
	identities := map[string]int{}
	comparisonCount, incompatible := 0, 0
	err := filepath.WalkDir(cache, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Base(filepath.Dir(name)) != "descriptors" || !strings.HasSuffix(name, ".json") {
			return err
		}
		body, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		var descriptor fragmentcache.Descriptor
		if err = json.Unmarshal(body, &descriptor); err != nil {
			return err
		}
		if err = descriptor.Validate(); err != nil {
			return err
		}
		identities[descriptor.Renderer.ID]++
		request, err := parseStaticSelector(descriptor.Surface.Target)
		if err == nil && request.Kind == SurfaceComparison {
			comparisonCount++
			if descriptor.Renderer != narrativeRenderer() {
				incompatible++
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(identities))
	for name := range identities {
		names = append(names, name)
	}
	sort.Strings(names)
	t.Logf("actual current native renderer=%+v preserved comparison descriptors=%d incompatible=%d", narrativeRenderer(), comparisonCount, incompatible)
	for _, name := range names {
		t.Logf("preserved renderer=%s descriptors=%d", name, identities[name])
	}
	if comparisonCount == 0 {
		t.Fatal("retained native comparison evidence absent")
	}
	if incompatible > 0 {
		t.Fatal("preserved comparison renderer differs; ordinary native preparation is required, no forced warm identity")
	}
}
