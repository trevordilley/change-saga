package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

func surfaceFixture(t *testing.T) (SurfacePreparer, SurfaceSpec, fragmentcache.ContextKey, *saga.Saga) {
	t.Helper()
	document, surface, _ := narrativeInputFixture(t)
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: document.Root})
	if err != nil {
		t.Fatal(err)
	}
	producer := NarrativeSurfaceProducer{Document: document, Template: serverTemplate(t)}
	p := SurfacePreparer{Producer: producer, Store: cache}
	spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, NarrativeSurfaceRequest(surface.Target))
	if err != nil {
		t.Fatal(err)
	}
	key, err := surfaceContext("first").Key()
	if err != nil {
		t.Fatal(err)
	}
	return p, spec, key, document
}

func surfaceContext(observation string) fragmentcache.SnapshotContext {
	return fragmentcache.SnapshotContext{Version: 1, Repository: fragmentcache.Namespace{Kind: fragmentcache.LocalNamespace, ID: "original"}, SagaID: "capture", SagaPath: ".", Snapshot: fragmentcache.SnapshotIdentity{Kind: fragmentcache.LocalObservation, Observation: observation}, Comparison: fragmentcache.Comparison{Kind: fragmentcache.NoComparison}, Renderer: narrativeRenderer()}
}

func TestSurfaceCanonicalTypedArgsAndRepresentations(t *testing.T) {
	p, original, _, _ := surfaceFixture(t)
	inputs := original.OwnedInputs
	keys := map[fragmentcache.InputKey]bool{}
	for _, representation := range []Representation{RepresentationFull, RepresentationHX, RepresentationAsync, RepresentationCore, RepresentationInspector, RepresentationJSON, RepresentationAsset} {
		r := original.SurfaceRequest
		r.Representation = representation
		spec, err := NewSurfaceSpec(r, inputs, original.Renderer, nil)
		if err != nil {
			t.Fatal(err)
		}
		if keys[spec.InputFingerprint] {
			t.Fatal("semantic representations collided")
		}
		keys[spec.InputFingerprint] = true
		again, err := NewSurfaceSpec(r, inputs, original.Renderer, nil)
		if err != nil || again.InputFingerprint != spec.InputFingerprint {
			t.Fatal("unstable canonical typed request")
		}
	}
	changed := original.SurfaceRequest
	changed.CanonicalArgs = NarrativeArgs{Target: saga.FragmentTarget("capture", "other")}
	a, _ := NewSurfaceSpec(original.SurfaceRequest, inputs, original.Renderer, nil)
	b, err := NewSurfaceSpec(changed, inputs, original.Renderer, nil)
	if err != nil || a.InputFingerprint == b.InputFingerprint {
		t.Fatal("typed selection missing from key")
	}
	for _, logicalPath := range []string{"/api/fragment?target=x", "/api/fragment?", "/api/fragment#x", "/api/../fragment", "/api/%66ragment", "//host/fragment", "relative"} {
		bad := original.SurfaceRequest
		bad.LogicalPath = logicalPath
		if _, err := NewSurfaceSpec(bad, inputs, original.Renderer, nil); err == nil {
			t.Fatalf("accepted noncanonical path %q", logicalPath)
		}
	}
	for _, args := range []SurfaceArgs{nil, NarrativeArgs{Target: " "}, NarrativeArgs{Target: original.Surface.Target + "\n"}} {
		bad := original.SurfaceRequest
		bad.CanonicalArgs = args
		if _, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, bad); err == nil {
			t.Fatal("accepted invalid typed args")
		}
	}
	full := original.SurfaceRequest
	full.Representation = RepresentationFull
	if _, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, full); err == nil {
		t.Fatal("narrative body silently accepted full-page selection")
	}
}

func TestSurfaceCanonicalEscapedResourcePaths(t *testing.T) {
	request := SurfaceRequest{Kind: "asset-path-test", Representation: RepresentationAsset, CanonicalArgs: orderedSurfaceArgs{Selections: []string{"file"}}}
	seen := map[string]bool{}
	for _, filename := range []string{"ordinary.html", "a b.html", "a?b.html", "a#b.html", "a%b.html", "caf\u00e9.html", "%2e.html", "a\nb.html", "a\rb.html"} {
		request.LogicalPath = (&url.URL{Path: "/package/" + filename}).EscapedPath()
		key, err := request.canonical()
		if err != nil {
			t.Fatalf("required escaped filename %q: %v", filename, err)
		}
		if seen[string(key)] {
			t.Fatalf("escaped filename identity collision for %q", filename)
		}
		seen[string(key)] = true
		if !strings.Contains(string(key), request.LogicalPath) {
			t.Fatalf("concrete resource path missing from identity: %s", key)
		}
	}
	for _, invalid := range []string{"/package/a b.html", "/package/a?b.html", "/package/a#b.html", "/package/a%.html", "/package/%66ile.html", "/package/a%2fb.html", "/package/a%2Fb.html", "/package/%2e%2e/file", "/package/../file", "/package//file", "/package/a%00b.html", "/package/a%5Cb.html"} {
		request.LogicalPath = invalid
		if _, err := request.canonical(); err == nil {
			t.Fatalf("accepted noncanonical resource path %q", invalid)
		}
	}
}

// A separate typed family exercises the generic factory rather than relying on
// the narrative adapter's explicit legacy-key construction. Selection order is
// semantic and must survive canonicalization, including an in-place edit.
type orderedSurfaceArgs struct {
	Selections []string `json:"selections"`
}

func (a orderedSurfaceArgs) canonicalSurfaceArgs() ([]byte, error) { return json.Marshal(a) }

func TestSurfaceGenericRequestMutationRejectedBeforeLookupOrRender(t *testing.T) {
	p, narrative, _, _ := surfaceFixture(t)
	newSpec := func() SurfaceSpec {
		request := SurfaceRequest{Kind: "ordered-test", Representation: RepresentationHX, LogicalPath: "/read/selection", CanonicalArgs: orderedSurfaceArgs{Selections: []string{"first", "second"}}}
		spec, err := NewSurfaceSpec(request, narrative.OwnedInputs, narrative.Renderer, nil)
		if err != nil {
			t.Fatal(err)
		}
		return spec
	}
	original := newSpec()
	reordered := original.SurfaceRequest
	reordered.CanonicalArgs = orderedSurfaceArgs{Selections: []string{"second", "first"}}
	other, err := NewSurfaceSpec(reordered, original.OwnedInputs, original.Renderer, nil)
	if err != nil || other.InputFingerprint == original.InputFingerprint {
		t.Fatal("canonicalization erased semantic selection order")
	}
	lookups, renders := 0, 0
	p.Cache = narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		lookups++
		return fragmentcache.Fragment{}, false
	})
	p.Producer = readinessProducer{NarrativeSurfaceProducer: p.Producer.(NarrativeSurfaceProducer), render: func(context.Context, SurfaceSpec) (SurfaceResponse, error) {
		renders++
		return SurfaceResponse{}, errors.New("unexpected stale render")
	}}
	for name, mutate := range map[string]func(*SurfaceSpec){
		"kind":             func(spec *SurfaceSpec) { spec.Kind = "other-family" },
		"representation":   func(spec *SurfaceSpec) { spec.Representation = RepresentationFull },
		"path":             func(spec *SurfaceSpec) { spec.LogicalPath = "/read/other-selection" },
		"replacement-args": func(spec *SurfaceSpec) { spec.CanonicalArgs = orderedSurfaceArgs{Selections: []string{"third"}} },
		"ordered-args-in-place": func(spec *SurfaceSpec) {
			args := spec.CanonicalArgs.(orderedSurfaceArgs)
			args.Selections[0], args.Selections[1] = args.Selections[1], args.Selections[0]
		},
	} {
		t.Run(name, func(t *testing.T) {
			spec := newSpec()
			mutate(&spec)
			result, err := p.PrepareSurface(context.Background(), spec)
			if err == nil || !strings.Contains(err.Error(), "request changed after description") || result.descriptor != nil {
				t.Fatalf("accepted stale described request: %#v %v", result, err)
			}
			if lookups != 0 || renders != 0 {
				t.Fatalf("stale request reached lookup/render: %d/%d", lookups, renders)
			}
		})
	}
}

func TestSurfaceNarrativeDescribeBeforeRenderAndNormalReuse(t *testing.T) {
	p, spec, contextKey, document := surfaceFixture(t)
	producer := p.Producer.(NarrativeSurfaceProducer)
	renders := 0
	producer.render = func(tmpl *template.Template, inputs saga.NarrativeFragmentInputs) ([]byte, string, error) {
		renders++
		return renderNarrativeFragment(tmpl, inputs)
	}
	p.Producer = producer
	spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{Snapshot: surfaceContext("one"), Owner: fragmentcache.CacheOwner{SagaRoot: document.Root}}, spec.SurfaceRequest)
	if err != nil || spec.InputFingerprint.Validate() != nil || renders != 0 {
		t.Fatalf("describe rendered or omitted key: %v", err)
	}
	legacy, err := captureNarrativeInputs(document, spec.Surface.Target, spec.Surface, spec.Renderer)
	if err != nil || legacy.Key != spec.InputFingerprint {
		t.Fatal("changed narrative fingerprint schema")
	}
	ready, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if renders != 1 || ready.OutputDigest != fragmentcache.DigestOutput(ready.Body) || string(ready.OutputDigest) == string(spec.InputFingerprint) {
		t.Fatal("wrong render count or body digest")
	}
	if _, hit := p.Store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); hit {
		t.Fatal("PrepareSurface synchronously published")
	}
	if _, err := p.EnsurePersist(context.Background(), contextKey, ready); err != nil {
		t.Fatal(err)
	}
	if renders != 1 {
		t.Fatal("EnsurePersist rerendered completed result")
	}
	// A copied described spec cannot relabel partial bytes as a full page and
	// accidentally authorize a lookup in the original representation's bucket.
	changedRequest := spec
	changedRequest.Representation = RepresentationFull
	if _, err := p.PrepareSurface(context.Background(), changedRequest); err == nil || renders != 1 {
		t.Fatal("relabelled partial spec reused or rendered as a full page")
	}
	// A second checkout supplies equal typed inputs; the original store remains
	// the owner. Different snapshot/placement/attribute context cannot spoil reuse.
	otherDocument, _, _ := narrativeInputFixture(t)
	producer.Document = otherDocument
	p.Producer = producer
	second, err := p.DescribeSurface(context.Background(), CapturedViewContext{Snapshot: surfaceContext("two"), Owner: fragmentcache.CacheOwner{SagaRoot: document.Root}, OriginalSagaRepository: "/original", AttributesIdentity: "unrelated-source-attributes"}, spec.SurfaceRequest)
	if err != nil || second.InputFingerprint != spec.InputFingerprint {
		t.Fatal("checkout/context leaked into narrative key")
	}
	hit, err := p.PrepareSurface(context.Background(), second)
	if err != nil || renders != 1 || !bytes.Equal(hit.Body, ready.Body) {
		t.Fatalf("normal store reuse: %v, renders %d", err, renders)
	}
	// Existing local demand uses that same descriptor and native adapter.
	legacyReady, eligible, err := (narrativePreparer{cache: p.Store, render: producer.render}).prepareNarrativeFragment(otherDocument, spec.Surface.Target, producer.Template, &contextKey)
	if err != nil || !eligible || renders != 1 || !bytes.Equal(legacyReady.Body, ready.Body) {
		t.Fatal("local demand did not reuse shared preparation")
	}
}

func TestSurfaceOwnsBytesAndDetectsChangedInputs(t *testing.T) {
	p, spec, key, _ := surfaceFixture(t)
	producer := p.Producer.(NarrativeSurfaceProducer)
	buffer := []byte("native owned response")
	producer.render = func(*template.Template, saga.NarrativeFragmentInputs) ([]byte, string, error) {
		return buffer, "text/html", nil
	}
	p.Producer = producer
	ready, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	buffer[0] = '!'
	if string(ready.Body) != "native owned response" {
		t.Fatal("result retained producer buffer")
	}
	if _, err := p.EnsurePersist(context.Background(), key, ready); err != nil {
		t.Fatal(err)
	}
	hit, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	hit.Body[0] = '?'
	if string(ready.Body) != "native owned response" {
		t.Fatal("cache hit aliased prior result")
	}
	inputs := spec.OwnedInputs.(NarrativeSurfaceInputs)
	inputs.Fragment.Body[0] = '!'
	if _, err := p.PrepareSurface(context.Background(), spec); err == nil {
		t.Fatal("rendered a mutated capture under old input key")
	}
}

func TestSurfaceNativeMetadataRoundTripAndDependencyFailure(t *testing.T) {
	p, spec, key, _ := surfaceFixture(t)
	native := p.Producer.(NarrativeSurfaceProducer)
	headers := []fragmentcache.Header{{Name: fragmentcache.HeaderTotal, Value: "4"}, {Name: fragmentcache.HeaderReturned, Value: "2"}, {Name: fragmentcache.HeaderHasMore, Value: "true"}, {Name: fragmentcache.HeaderNextCursor, Value: "native-cursor"}}
	renders := 0
	producer := readinessProducer{NarrativeSurfaceProducer: native, render: func(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
		renders++
		response, err := native.RenderSurface(ctx, spec)
		response.Status, response.Headers = 206, headers
		return response, err
	}}
	p.Producer = producer
	ready, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	headers[0].Value = "999"
	if ready.Headers[0].Value != "4" {
		t.Fatal("retained producer metadata")
	}
	if _, err := p.EnsurePersist(context.Background(), key, ready); err != nil {
		t.Fatal(err)
	}
	hit, err := p.PrepareSurface(context.Background(), spec)
	if err != nil || hit.Status != 206 || !reflect.DeepEqual(hit.Headers, ready.Headers) || !bytes.Equal(hit.Body, ready.Body) || renders != 1 || hit.OutputDigest != fragmentcache.DigestOutput(hit.Body) {
		t.Fatalf("native metadata/cache round trip: %#v %v", hit, err)
	}
	// A real discovery failure must remain a failure even if the body already
	// contains valid deterministic missing/stale-evidence content or was cached.
	failure := errors.New("dependency preparation failed")
	producer.discover = func(context.Context, SurfaceSpec, []byte) ([]SurfaceRequest, error) { return nil, failure }
	p.Producer = producer
	failed, err := p.PrepareSurface(context.Background(), spec)
	if !errors.Is(err, failure) || failed.Completion != SurfaceFailed || failed.descriptor != nil {
		t.Fatal("cached content masked producer dependency failure")
	}
	if _, err := p.EnsurePersist(context.Background(), key, failed); !errors.Is(err, ErrSurfaceNotCompleted) {
		t.Fatal("published result with failed dependencies")
	}
	// The miss path must leave the store entirely empty when the native bytes
	// rendered successfully but discovering their dependencies failed.
	cold, coldSpec, coldKey, _ := surfaceFixture(t)
	coldNative := cold.Producer.(NarrativeSurfaceProducer)
	cold.Producer = readinessProducer{NarrativeSurfaceProducer: coldNative, render: coldNative.RenderSurface, discover: producer.discover}
	failed, err = cold.PrepareSurface(context.Background(), coldSpec)
	if !errors.Is(err, failure) || failed.Completion != SurfaceFailed || failed.descriptor != nil {
		t.Fatal("successful render masked dependency failure on miss")
	}
	if _, err := cold.EnsurePersist(context.Background(), coldKey, failed); !errors.Is(err, ErrSurfaceNotCompleted) {
		t.Fatal("persisted result with failed dependency discovery on miss")
	}
	assertSurfaceUnpublished(t, cold, coldSpec)
}

type readinessFunc func(context.Context) (SurfaceSpec, error)

func (f readinessFunc) AwaitSurface(ctx context.Context) (SurfaceSpec, error) { return f(ctx) }

// This concrete adapter uses the native narrative template once data is ready;
// the pending/error responses model the existing async endpoint contract without
// recording HTTP or introducing a second renderer.
type readinessProducer struct {
	NarrativeSurfaceProducer
	render   func(context.Context, SurfaceSpec) (SurfaceResponse, error)
	discover func(context.Context, SurfaceSpec, []byte) ([]SurfaceRequest, error)
}

func (p readinessProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	return p.render(ctx, spec)
}
func (p readinessProducer) DiscoverReadDependencies(ctx context.Context, spec SurfaceSpec, body []byte) ([]SurfaceRequest, error) {
	if p.discover != nil {
		return p.discover(ctx, spec, body)
	}
	return p.NarrativeSurfaceProducer.DiscoverReadDependencies(ctx, spec, body)
}

var _ SurfaceProducer = readinessProducer{}

func assertSurfaceUnpublished(t *testing.T, p SurfacePreparer, spec SurfaceSpec) {
	t.Helper()
	if _, hit := p.Store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); hit {
		t.Fatal("transient response published a successful descriptor")
	}
	root := p.Store.(*fragmentcache.Store).Root()
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("unexpected transient storage: %v %v", entries, err)
	}
}

func TestSurfacePendingToReadyAndCancellation(t *testing.T) {
	p, spec, key, _ := surfaceFixture(t)
	native := p.Producer.(NarrativeSurfaceProducer)
	dataReady := make(chan struct{})
	waitStarted := make(chan struct{}, 2)
	renders := 0
	producer := readinessProducer{NarrativeSurfaceProducer: native}
	producer.render = func(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
		select {
		case <-dataReady:
			renders++
			return native.RenderSurface(ctx, spec)
		default:
			return SurfaceResponse{Completion: SurfacePending, Status: 202, MediaType: "text/plain; charset=utf-8", Body: []byte("Building review cache\n"), Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderRetryAfter, Value: "1"}}, Readiness: readinessFunc(func(ctx context.Context) (SurfaceSpec, error) {
				waitStarted <- struct{}{}
				select {
				case <-ctx.Done():
					return SurfaceSpec{}, ctx.Err()
				case <-dataReady:
					return native.DescribeSurface(ctx, CapturedViewContext{}, spec.SurfaceRequest)
				}
			})}, nil
		}
	}
	p.Producer = producer
	pending, err := p.PrepareSurface(context.Background(), spec)
	if err != nil || pending.Completion != SurfacePending || pending.Status != 202 || string(pending.Body) != "Building review cache\n" || len(pending.Headers) != 1 || pending.descriptor != nil {
		t.Fatalf("lost native pending response: %#v %v", pending, err)
	}
	assertSurfaceUnpublished(t, p, spec)
	ctx, cancel := context.WithCancel(context.Background())
	canceled := make(chan error, 1)
	go func() { _, err := p.EnsurePersist(ctx, key, pending); canceled <- err }()
	waitNarrative(t, waitStarted)
	cancel()
	if err := waitNarrative(t, canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled wait: %v", err)
	}
	assertSurfaceUnpublished(t, p, spec)
	type outcome struct {
		result PrepareResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := p.EnsurePersist(context.Background(), key, pending)
		done <- outcome{result, err}
	}()
	waitNarrative(t, waitStarted)
	select {
	case <-done:
		t.Fatal("batch completed before data readiness")
	default:
	}
	// Existing preparation finishes with changed actual inputs. AwaitSurface
	// must recapture them before final lookup/render, rather than publishing the
	// initial spec or the transient loading bytes under its old fingerprint.
	dir := findFragmentByTarget(native.Document, spec.Surface.Target).Directory
	writeServerFile(t, filepath.Join(dir, "content.md"), "A captured story.\n\nNow ready.\n")
	close(dataReady)
	completed := waitNarrative(t, done)
	if completed.err != nil || completed.result.Completion != SurfaceCompleted || completed.result.Status != 200 || !strings.Contains(string(completed.result.Body), "captured story") || renders != 1 {
		t.Fatalf("ready transition: %#v %v renders %d", completed.result, completed.err, renders)
	}
	if completed.result.descriptor.Input == spec.InputFingerprint {
		t.Fatal("readiness did not capture actual final inputs")
	}
	if _, hit := p.Store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); hit {
		t.Fatal("published initial pending input")
	}
	if _, hit := p.Store.Lookup(completed.result.descriptor.Input, spec.Surface, spec.Renderer); !hit {
		t.Fatal("final result was not durable")
	}
	if _, err := p.EnsurePersist(context.Background(), key, completed.result); err != nil || renders != 1 {
		t.Fatal("republication rerendered final result")
	}
}

func TestSurfaceCancellationDuringPreparationNeverPublishes(t *testing.T) {
	for _, stage := range []string{"describe", "render", "discover", "persist"} {
		t.Run(stage, func(t *testing.T) {
			p, spec, key, _ := surfaceFixture(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			native := p.Producer.(NarrativeSurfaceProducer)
			switch stage {
			case "describe":
				native.capture = func(root, id string, fragment *saga.Fragment) (saga.NarrativeFragmentInputs, saga.Validation, error) {
					inputs, validation, err := saga.CaptureNarrativeFragment(root, id, fragment)
					cancel()
					return inputs, validation, err
				}
				p.Producer = native
				if _, err := p.DescribeSurface(ctx, CapturedViewContext{}, spec.SurfaceRequest); !errors.Is(err, context.Canceled) {
					t.Fatalf("describe: %v", err)
				}
				assertSurfaceUnpublished(t, p, spec)
				return
			case "render", "discover":
				p.Producer = readinessProducer{NarrativeSurfaceProducer: native,
					render: func(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
						response, err := native.RenderSurface(ctx, spec)
						if stage == "render" {
							cancel()
						}
						return response, err
					},
					discover: func(context.Context, SurfaceSpec, []byte) ([]SurfaceRequest, error) { cancel(); return nil, nil },
				}
			}
			ready, err := p.PrepareSurface(ctx, spec)
			if stage == "persist" {
				if err != nil {
					t.Fatal(err)
				}
				cancel()
				_, err = p.EnsurePersist(ctx, key, ready)
			}
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("%s: %v", stage, err)
			}
			assertSurfaceUnpublished(t, p, spec)
		})
	}
}

func TestSurfaceNativeErrorsNeverPublish(t *testing.T) {
	for _, mode := range []string{"native-error", "render-error", "misclassified-202", "misclassified-500", "pending-without-readiness", "readiness-error", "still-pending"} {
		t.Run(mode, func(t *testing.T) {
			p, spec, key, _ := surfaceFixture(t)
			native := p.Producer.(NarrativeSurfaceProducer)
			failure := errors.New("native preparation failed")
			calls := 0
			p.Producer = readinessProducer{NarrativeSurfaceProducer: native, render: func(context.Context, SurfaceSpec) (SurfaceResponse, error) {
				calls++
				response := SurfaceResponse{Completion: SurfaceFailed, Status: 500, MediaType: "text/plain", Body: []byte("native error body\n"), Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderRetryAfter, Value: "1"}}}
				switch mode {
				case "render-error":
					return response, failure
				case "misclassified-202":
					response.Completion = SurfaceCompleted
					response.Status = 202
				case "misclassified-500":
					response.Completion = SurfaceCompleted
				case "pending-without-readiness":
					response.Completion, response.Status = SurfacePending, 202
				case "readiness-error", "still-pending":
					response.Completion = SurfacePending
					response.Status = 202
					response.Readiness = readinessFunc(func(context.Context) (SurfaceSpec, error) {
						if mode == "readiness-error" {
							return SurfaceSpec{}, failure
						}
						return spec, nil
					})
				}
				return response, nil
			}}
			result, err := p.PrepareSurface(context.Background(), spec)
			if string(result.Body) != "native error body\n" || len(result.Headers) != 1 || result.descriptor != nil {
				t.Fatal("lost native error response or acquired success descriptor")
			}
			if mode == "render-error" && !errors.Is(err, failure) {
				t.Fatal("masked producer error")
			}
			if mode == "native-error" && err == nil {
				t.Fatal("failed native response did not report an error")
			}
			if strings.HasPrefix(mode, "misclassified") && err == nil {
				t.Fatal("accepted transient status as completed")
			}
			if _, err := p.EnsurePersist(context.Background(), key, result); err == nil {
				t.Fatal("persisted noncompleted native response")
			}
			if calls > 2 {
				t.Fatal("batch polled the producer")
			}
			assertSurfaceUnpublished(t, p, spec)
		})
	}
}

func TestSurfaceCatalogIncrementalAndDependencyDiscoveryOnHit(t *testing.T) {
	p, spec, key, _ := surfaceFixture(t)
	native := p.Producer.(NarrativeSurfaceProducer)
	stop := errors.New("stop after ready entry")
	visited := 0
	err := native.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(entry CatalogSurface) error {
		visited++
		if entry.Use != ReadSurfaceUtility {
			t.Fatal("wrong catalog classification")
		}
		described, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, entry.Request)
		if err != nil {
			return err
		}
		ready, err := p.PrepareSurface(context.Background(), described)
		if err != nil {
			return err
		}
		if _, err := p.EnsurePersist(context.Background(), key, ready); err != nil {
			return err
		}
		return stop
	})
	if !errors.Is(err, stop) || visited != 1 {
		t.Fatal("catalog did not yield an independently ready surface")
	}
	discoveries := 0
	dependency := spec.SurfaceRequest
	dependency.Representation = RepresentationInspector
	p.Producer = readinessProducer{NarrativeSurfaceProducer: native,
		render: func(context.Context, SurfaceSpec) (SurfaceResponse, error) {
			t.Fatal("cache hit rendered")
			return SurfaceResponse{}, nil
		},
		discover: func(context.Context, SurfaceSpec, []byte) ([]SurfaceRequest, error) {
			discoveries++
			return []SurfaceRequest{dependency}, nil
		},
	}
	hit, err := p.PrepareSurface(context.Background(), spec)
	if err != nil || discoveries != 1 || !reflect.DeepEqual(hit.Dependencies, []SurfaceRequest{dependency}) {
		t.Fatalf("lost finite dependencies on hit: %v %#v", err, hit.Dependencies)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := native.EnumerateReadSurfaces(ctx, CapturedViewContext{}, func(CatalogSurface) error { t.Fatal("enumerated after cancellation"); return nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	// Store still belongs to the original owner and has only derived directories.
	if _, err := os.Stat(filepath.Join(p.Store.(*fragmentcache.Store).Root(), "descriptors")); err != nil {
		t.Fatal(err)
	}
}

func TestSurfaceContextGuardAfterReadinessBeforePublication(t *testing.T) {
	p, spec, key, _ := surfaceFixture(t)
	native := p.Producer.(NarrativeSurfaceProducer)
	ready := false
	failure := errors.New("captured source environment changed")
	p.Producer = readinessProducer{NarrativeSurfaceProducer: native, render: func(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
		if ready {
			return native.RenderSurface(ctx, spec)
		}
		return SurfaceResponse{Completion: SurfacePending, Status: 202, Readiness: readinessFunc(func(ctx context.Context) (SurfaceSpec, error) {
			ready = true
			return spec, nil
		})}, nil
	}}
	p.ValidateContext = func(context.Context) error {
		if !ready {
			t.Fatal("guard ran before data readiness")
		}
		return failure
	}
	pending, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.EnsurePersist(context.Background(), key, pending); !errors.Is(err, failure) {
		t.Fatalf("changed context published: %v", err)
	}
	assertSurfaceUnpublished(t, p, spec)
}

func TestSurfaceCanonicalNativeEscapedResourcePaths(t *testing.T) {
	p, spec, _, _ := surfaceFixture(t)
	for _, logicalPath := range []string{
		"/f/story/assets/name%3F%23%25.svg",
		"/p/demo/current/html/nested/with%20space.css",
		"/p/demo/current/html/literal%252e%252e.css",
	} {
		request := spec.SurfaceRequest
		request.LogicalPath = logicalPath
		if _, err := NewSurfaceSpec(request, spec.OwnedInputs, spec.Renderer, nil); err != nil {
			t.Fatalf("rejected canonical native resource %q: %v", logicalPath, err)
		}
	}
	for _, logicalPath := range []string{
		"/f/story/assets/%2e%2e/secret",
		"/f/story/assets/%2E%2E/secret",
		"/f/story/assets/name%2fsecret.css",
		"/f/story/assets/name%2Fsecret.css",
		"/f/story/assets/name%3f.css",
		"/f/story/assets/%66ile.css",
		"/%2Fhost/file",
		"/f/story/assets/file%5Csecret.css",
		"/f/story/assets/file%00.css",
		"/f/story/assets/file.css?query=1",
		"/f/story/assets/file.css#fragment",
	} {
		request := spec.SurfaceRequest
		request.LogicalPath = logicalPath
		if _, err := NewSurfaceSpec(request, spec.OwnedInputs, spec.Renderer, nil); err == nil {
			t.Fatalf("accepted noncanonical/unsafe resource %q", logicalPath)
		}
	}
	// Existing ordinary native/narrative selections keep identical identities.
	again, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, spec.SurfaceRequest)
	if err != nil || again.InputFingerprint != spec.InputFingerprint {
		t.Fatal("ordinary narrative identity changed", err)
	}
}
