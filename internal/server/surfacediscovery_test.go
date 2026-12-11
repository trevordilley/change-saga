package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestSurfaceDiscoveryNativeWarmReuseAndCorruptionFallback(t *testing.T) {
	p, spec, key, _ := surfaceFixture(t)
	counts := map[string]int{}
	renders := 0
	ctx := context.WithValue(t.Context(), surfaceDiscoveryObserverKey{}, func(event string) { counts[event]++ })
	ctx = context.WithValue(ctx, surfaceRenderObserverKey{}, func(surfaceRenderEvent) { renders++ })
	first, err := p.PrepareSurface(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.EnsurePersist(ctx, key, first); err != nil {
		t.Fatal(err)
	}
	second, err := p.PrepareSurface(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Body, second.Body) || counts["capture"] != 1 || counts["reuse"] != 1 || renders != 1 {
		t.Fatal(counts, renders)
	}
	// A graph/index record cannot supply native bytes or bypass their own lookup.
	cache := p.Store.(*fragmentcache.Store)
	if err = cache.WriteDiscovery(ctx, spec.InputFingerprint, []byte("corrupt")); err != nil {
		t.Fatal(err)
	}
	if _, err = p.PrepareSurface(ctx, spec); err != nil {
		t.Fatal(err)
	}
	if counts["capture"] != 2 || counts["reuse"] != 1 || renders != 1 {
		t.Fatal(counts, renders)
	}
	t.Log("warm native request: zero additional renders/discovery calls; corrupt metadata falls back to owning native discovery")
}

func TestSurfaceDiscoveryAcrossCommitsReusesOnlyUnchangedInputs(t *testing.T) {
	a, first, _ := watchNarrativeFixture(t)
	counts := map[string]int{}
	renders := map[string]int{}
	inputs := map[string]fragmentcache.InputKey{}
	ctx := context.WithValue(t.Context(), surfaceDiscoveryObserverKey{}, func(event string) { counts[event]++ })
	ctx = context.WithValue(ctx, surfaceRenderObserverKey{}, func(event surfaceRenderEvent) { renders[event.CanonicalRequest]++ })
	prepare := func() {
		selection, err := resolveSelectedNativeSelection(ctx, watchObserved(t, a))
		if err != nil {
			t.Fatal(err)
		}
		err = ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
			document, _, err := saga.LoadNarrative(selected.SagaRoot)
			if err != nil {
				return err
			}
			cache, err := fragmentcache.Default(selected.View.Owner)
			if err != nil {
				return err
			}
			p := SurfacePreparer{Store: cache, Producer: NarrativeSurfaceProducer{Document: document, Template: a.template}}
			key, err := selected.View.Snapshot.Key()
			if err != nil {
				return err
			}
			for _, id := range []string{"story", "other"} {
				request := NarrativeSurfaceRequest(saga.FragmentTarget(document.Manifest.ID, id))
				spec, err := p.DescribeSurface(ctx, selected.View, request)
				if err != nil {
					return err
				}
				result, err := p.PrepareSurface(ctx, spec)
				if err != nil {
					return err
				}
				if _, err = p.EnsurePersist(ctx, key, result); err != nil {
					return err
				}
				if old, ok := inputs[id]; ok && (id == "other") != (old == spec.InputFingerprint) {
					t.Fatal("wrong consumed-input invalidation", id)
				}
				inputs[id] = spec.InputFingerprint
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	prepare()
	writeServerFile(t, filepath.Join(first, "content.md"), "A captured story.\n\nChanged first fragment in the next commit.\n")
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "Change one native fragment")
	prepare()
	if counts["capture"] != 3 || counts["reuse"] != 1 {
		t.Fatal(counts)
	}
	for id, count := range renders {
		if strings.Contains(id, ":other") && count != 1 {
			t.Fatal("unaffected branch rerendered", count)
		}
	}
	t.Log("two actual commits: changed fragment recaptured/rendered; unaffected native input reused its body and discovery")
}

func TestSurfaceDiscoveryChunkRejectsMismatchedOwnershipAndInvalidRequests(t *testing.T) {
	p, spec, _, _ := surfaceFixture(t)
	result, err := p.PrepareSurface(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	data := encodeSurfaceDiscovery(spec, result.Body, []SurfaceRequest{NarrativeSurfaceRequest("urn:change-saga:app:story:child")})
	if _, err = decodeSurfaceDiscovery(data, spec, result.Body); err != nil {
		t.Fatal(err)
	}
	var chunk surfaceDiscovery
	if err = json.Unmarshal(data, &chunk); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*surfaceDiscovery){
		func(c *surfaceDiscovery) { c.Version++ },
		func(c *surfaceDiscovery) {
			c.Input = fragmentcache.InputKey("input:v1:sha256:" + strings.Repeat("a", 64))
		},
		func(c *surfaceDiscovery) { c.Output = fragmentcache.DigestOutput([]byte("different body")) },
		func(c *surfaceDiscovery) { c.Requests = []string{`{"Kind":"future"}`} },
		func(c *surfaceDiscovery) { c.Requests = append(c.Requests, c.Requests[0]) },
	} {
		candidate := chunk
		candidate.Requests = append([]string{}, chunk.Requests...)
		mutate(&candidate)
		bytes, _ := json.Marshal(candidate)
		if _, err = decodeSurfaceDiscovery(bytes, spec, result.Body); err == nil {
			t.Fatal("accepted mismatched chunk", string(bytes))
		}
	}
}

func TestSurfaceDiscoveryIndependentReaderImportsPartialNativeWork(t *testing.T) {
	p, spec, _, _ := surfaceFixture(t)
	ready, err := p.PrepareSurface(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	captured := surfaceContext("")
	captured.Snapshot = fragmentcache.SnapshotIdentity{Kind: fragmentcache.CommittedSnapshot, Commit: strings.Repeat("a", 40)}
	remote := newWatchS3()
	raw, err := fragmentcache.NewSharedPublishUnit(captured, *ready.descriptor, ready.Body)
	if err != nil {
		t.Fatal(err)
	}
	if err = raw.Publish(t.Context(), fragmentcache.SharedOptions{UploadBucket: "test-bucket"}, remote); err != nil {
		t.Fatal(err)
	}
	chunk, err := fragmentcache.NewSharedDiscoveryUnit(captured, *ready.descriptor, ready.discovery)
	if err != nil {
		t.Fatal(err)
	}
	if err = chunk.Publish(t.Context(), fragmentcache.SharedOptions{UploadBucket: "test-bucket"}, remote); err != nil {
		t.Fatal(err)
	}
	// A different local owner begins empty. It captures the exact current native
	// request, imports bounded metadata only after normal descriptor/body checks,
	// and never needs the rest of A's Saga or a complete site manifest.
	b, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	cdn := sharedResponseReader(t, time.Second, remote.serve)
	p.Store = b
	p.Shared = cdn.reader
	events := map[string]int{}
	renders := 0
	ctx := context.WithValue(t.Context(), surfaceDiscoveryObserverKey{}, func(event string) { events[event]++ })
	ctx = context.WithValue(ctx, surfaceRenderObserverKey{}, func(surfaceRenderEvent) { renders++ })
	current, err := p.DescribeSurface(ctx, CapturedViewContext{}, spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := p.PrepareSurface(ctx, current)
	if err != nil {
		t.Fatal(err)
	}
	if events["shared"] != 1 || events["capture"] != 0 || renders != 0 || !bytes.Equal(imported.Body, ready.Body) {
		t.Fatal(events, renders)
	}
	key, err := captured.Key()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.EnsurePersist(ctx, key, imported); err != nil {
		t.Fatal(err)
	}
	p.Shared = nil
	if _, err = p.PrepareSurface(ctx, current); err != nil {
		t.Fatal(err)
	}
	if events["reuse"] != 1 || renders != 0 {
		t.Fatal("import did not become useful offline", events, renders)
	}
	t.Logf("independent B: %d TLS GETs, zero rendering/discovery, then ordinary local-only reuse", len(cdn.requests()))
}

func TestSurfaceDiscoveryForegroundDoesNotWaitForOptionalRemoteMetadata(t *testing.T) {
	p, spec, _, _ := surfaceFixture(t)
	ready, err := p.PrepareSurface(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	var metadata atomic.Int32
	cdn := sharedResponseReader(t, time.Second, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "discovery") {
			metadata.Add(1)
			<-r.Context().Done()
			return
		}
		sharedResponseArtifacts(w, r, ready)
	})
	// Foreground readers use Cache; durable selected background preparation uses
	// Store. Good native bytes never wait for a second optional metadata chain.
	p.Cache = p.Store
	p.Store = nil
	p.Shared = cdn.reader
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err = p.PrepareSurface(ctx, spec); err != nil {
		t.Fatal(err)
	}
	if metadata.Load() != 0 || time.Since(start) >= 500*time.Millisecond {
		t.Fatal("foreground waited for optional discovery")
	}
}
