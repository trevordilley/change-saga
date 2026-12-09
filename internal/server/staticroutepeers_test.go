package server

import (
	"bytes"
	"context"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
)

func TestStaticRouteAcceptedDeprecationQueryEquivalenceIsExplicit(t *testing.T) {
	pairs := [][2]string{
		{"/api/deprecations?target=urn:change-saga:app:fragment:f&children=1&deprecation=urn:change-saga:app:deprecation:d", "/api/deprecations?target=urn:change-saga:app:fragment:f&target=ignored&children=1&children=0&compact=0&compact=1&deprecation=urn:change-saga:app:deprecation:d"},
		{"/api/deprecations?compact=1&target=urn:change-saga:app:fragment:f&children=1", "/api/deprecations?compact=1&compact=0&target=urn:change-saga:app:fragment:f&children=1&deprecation=ignored"},
	}
	for _, pair := range pairs {
		first, err := ParseStaticRequest(pair[0], RepresentationAsync)
		if err != nil {
			t.Fatal(err)
		}
		second, err := ParseStaticRequest(pair[1], RepresentationAsync)
		if err != nil {
			t.Fatal(err)
		}
		a, _ := first.Key()
		b, _ := second.Key()
		if a != b {
			t.Fatal("accepted native ignored values did not canonicalize", a, b)
		}
	}
	first, _ := ParseStaticRequest("/api/deprecations?compact=1&target=urn:change-saga:app:fragment:f&children=1", RepresentationAsync)
	second, _ := ParseStaticRequest("/api/deprecations?compact=1&target=urn:change-saga:app:fragment:f&children=1&children=0", RepresentationAsync)
	a, _ := first.Key()
	b, _ := second.Key()
	if a == b {
		t.Fatal("native compact repeated link echo collapsed")
	}
	if _, err := ParseStaticRequest("/api/deprecations?target=urn:change-saga:app:fragment:f&unknown=semantic", RepresentationAsync); err == nil {
		t.Fatal("unknown native semantic key admitted")
	}
}

func TestStaticRouteActualDeprecationPanelsAndVisualOwnersAfterCleanup(t *testing.T) {
	// A plain whiteboard has no inventory visual expectations. Use an actual
	// structured inventory alongside the board so native child health consumes
	// a deferred visual check, then create the annotation through its native owner.
	root, repo, _ := historyChecksFixture(t)
	target := "urn:change-saga:test:whiteboard:checks"
	targets := requirements.DeprecationTargets{Root: root, SagaID: "test"}
	pin, err := targets.Pin(target, "n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = requirements.AddDeprecation(root, "test", requirements.AddDeprecationInput{ID: "content", RevisionID: "r1", EventID: "active", DeprecationDefinition: requirements.DeprecationDefinition{Reason: "Move this node", Scope: "content", Target: pin}}); err != nil {
		t.Fatal(err)
	}
	head := commitServerDocumentation(t, root)
	selection := deprecationSelection(root, head)
	selection.SourceRepository = repo
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	owner := &app{root: root, sourceDir: repo, template: serverTemplate(t)}
	var captured *CapturedStaticRoutes
	err = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		var err error
		captured, err = CaptureStaticRoutes(ctx, selected, staticOriginalNativeFacts(t, owner, selected.View))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	type expected struct {
		Request StaticRequest
		Native  *httptest.ResponseRecorder
	}
	var responses []expected
	compact, full, checks := false, false, 0
	checkRenders := 0
	for key, entry := range captured.Registry.specs {
		if input, ok := entry.spec.OwnedInputs.(AssetSurfaceInputs); ok && input.InventoryVisual != nil {
			checks++
			entry.producer = staticCountingProducer{entry.producer, &checkRenders}
			captured.Registry.specs[key] = entry
		}
		if args, ok := entry.spec.CanonicalArgs.(DeprecationReadArgs); ok && args.Target == target && args.ContentDigest != "" {
			if args.Compact && !compact || !args.Compact && !full {
				request, err := NativeStaticRequest(entry.spec.SurfaceRequest)
				if err != nil {
					t.Fatal(err)
				}
				responses = append(responses, expected{request, nativeDeprecationResponse(t, owner, args)})
				if args.Compact {
					compact = true
				} else {
					full = true
				}
			}
		}
	}
	if !compact || !full || checks == 0 || checkRenders != 0 {
		t.Fatal("actual compact/full/check owners not captured without rendering", compact, full, checks, checkRenders)
	}
	store, err := fragmentcache.Open(t.TempDir(), captured.View.Owner)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}
	manifest, err := captured.Prepare(context.Background(), SurfacePreparer{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	if checkRenders == 0 {
		t.Fatal("actual native deferred visual owner did not prepare on miss")
	}
	for _, response := range responses {
		output := staticFusedResponse(t, captured, store, response.Request)
		if response.Native.Code != 200 || !bytes.Equal(output.Body, response.Native.Body.Bytes()) || output.ContentType != response.Native.Header().Get("Content-Type") {
			t.Fatal("actual native compact/full body policy mismatch")
		}
		if len(output.Descriptor.Headers) != 1 || output.Descriptor.Headers[0].Value != "no-store" {
			t.Fatal("native no-store metadata lost")
		}
		if response.Request.Query.Get("compact") == "" {
			equivalent := response.Request
			equivalent.Query = url.Values{}
			for name, values := range response.Request.Query {
				equivalent.Query[name] = append([]string{}, values...)
			}
			equivalent.Query["target"] = append(equivalent.Query["target"], "ignored-target")
			equivalent.Query["compact"] = []string{"0", "1"}
			if _, err = captured.Registry.Resolve(equivalent); err != nil {
				t.Fatal("native full Query.Get equivalence lost", err)
			}
		}
	}
	sawCheckDependency := false
	for _, object := range manifest.Objects {
		if strings.Contains(object.Selector, `"Kind":"deprecation-read"`) {
			for _, dependency := range object.Dependencies {
				if strings.Contains(dependency, `"Kind":"native-asset"`) {
					sawCheckDependency = true
				}
			}
		}
	}
	if !sawCheckDependency {
		t.Fatal("deprecation visual check merely cataloged without dependency edge")
	}
	before := checkRenders
	if _, err = captured.Prepare(context.Background(), SurfacePreparer{Store: store}); err != nil {
		t.Fatal(err)
	}
	if checkRenders != before {
		t.Fatal("owned deferred visual projected on normal cache hit")
	}
}

func TestStaticRouteLegacyNarrativeHTTPEnvelopeKeepsNormalIdentity(t *testing.T) {
	p, spec, _, document := surfaceFixture(t)
	native := nativeWrapper(t, document.Root, spec.CanonicalArgs.(NarrativeArgs).Target)
	registry := NewStaticRouteRegistry()
	if err := registry.Register(spec, p.Producer); err != nil {
		t.Fatal(err)
	}
	logical, err := NativeStaticRequest(spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	if err = registry.Bind(logical, spec.SurfaceRequest); err != nil {
		t.Fatal(err)
	}
	manifest, err := registry.Prepare(context.Background(), CapturedViewContext{Snapshot: surfaceContext("native-http-envelope")}, p)
	if err != nil {
		t.Fatal(err)
	}
	response := manifest.Routes[0].Response
	if response.Policy != StaticNativeFragmentHTTPEnvelope || response.Status != native.Code || response.MediaType != native.Header().Get("Content-Type") || len(response.Headers) != 1 || response.Headers[0].Value != native.Header().Get("Cache-Control") {
		t.Fatal("native ordinary HTTP policy lost", response, native.Header())
	}
	object := manifest.Objects[0]
	if object.Descriptor.Input != spec.InputFingerprint || len(object.Descriptor.Headers) != 0 || len(object.Descriptor.Dependencies) != 0 {
		t.Fatal("legacy normal cache identity/format rewritten")
	}
	manifest.Routes[0].Response.Headers = []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: fragmentcache.CacheNoCache}}
	if manifest.Validate() == nil {
		t.Fatal("arbitrary HTTP envelope admitted")
	}
}
