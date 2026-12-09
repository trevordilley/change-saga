package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

type staticRequestFile struct {
	Body      []byte `json:"body"`
	MediaType string `json:"media_type"`
}

func staticRequestFixture(t *testing.T) (StaticManifest, map[string]staticRequestFile, StaticRequestOptions) {
	t.Helper()
	p, spec, contextKey, document := surfaceFixture(t)
	manifest := StaticManifest{Version: 1, Context: contextKey, Objects: []StaticManifestObject{}, Routes: []StaticManifestRoute{}, NativeAbsences: []StaticNativeAbsence{}, RecordRedirects: []StaticRecordRedirect{staticNativeRedirect("/records/example", "/plans/work", false)}}
	files := map[string]staticRequestFile{}
	options := StaticRequestOptions{BasePath: "/org/repo/", ObjectURL: func(d fragmentcache.Descriptor) (string, error) {
		return "/org/repo/objects/" + strings.TrimPrefix(string(d.Output), "sha256:") + ".bin", nil
	}}
	add := func(spec SurfaceSpec, result PrepareResult) {
		request, err := NativeStaticRequest(spec.SurfaceRequest)
		if err != nil {
			t.Fatal(err)
		}
		response, err := staticNativeHTTPResponse(spec.canonicalRequest, *result.descriptor)
		if err != nil {
			t.Fatal(err)
		}
		manifest.Objects = append(manifest.Objects, StaticManifestObject{Use: StaticPublicRead, Selector: spec.canonicalRequest, ExpectedInput: spec.InputFingerprint, Descriptor: *result.descriptor, Dependencies: []string{}})
		manifest.Routes = append(manifest.Routes, StaticManifestRoute{Request: request, Selector: spec.canonicalRequest, Response: response})
		path, _ := options.ObjectURL(*result.descriptor)
		files[path] = staticRequestFile{Body: bytes.Clone(result.Body), MediaType: result.MediaType}
	}
	result, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	add(spec, result)
	// Native page shell variants remain separate exact manifest entries.
	sources := planSurfaceFixture(t)
	dataset := mustPlanDataset(t, sources)
	producer := dataset.PageProducer(PageShellData{SagaID: "app", ShellVersion: "transport-fixture"})
	for _, rep := range []Representation{RepresentationFull, RepresentationHXKeptShell, RepresentationHXReplacementShell, RepresentationCore} {
		s, r := planPrepared(t, producer, PlanPageArgs{Plan: "work"}, rep)
		add(s, r)
	}
	indexSpec, indexResult := planPrepared(t, producer, PlanPageArgs{}, RepresentationCore)
	add(indexSpec, indexResult)
	// Encoded/Unicode native assets use actual owned asset producer results.
	for _, name := range []string{"café %2e !'()*+,;=@$.txt", "encoded/slash.txt"} {
		r, s := staticDocumentAsset(t, name, "text/plain; charset=utf-8", []byte("native asset "+name))
		add(s, r)
	}
	index, err := CaptureStaticAnchorIndex(document)
	if err != nil {
		t.Fatal(err)
	}
	manifest.AnchorIndex, manifest.AnchorOwnerSuffix = index, true
	for _, anchor := range index.EmittedAnchors {
		outcome := index.Locate(anchor)
		s, err := NewSurfaceSpec(nativeAnchorRequest(anchor), staticNativeInputs{Chapter: outcome.ChapterTarget, Fragment: outcome.FragmentTarget}, narrativeRenderer(), nil)
		if err != nil {
			t.Fatal(err)
		}
		r, err := (SurfacePreparer{Producer: staticNativeProducer{}}).PrepareSurface(context.Background(), s)
		if err != nil {
			t.Fatal(err)
		}
		add(s, r)
	}
	change := ChangeSurfaceRequest()
	selector, _ := change.canonical()
	input := spec.InputFingerprint // a valid expected-input receipt; no descriptor for absence
	manifest.NativeAbsences = append(manifest.NativeAbsences, staticObservingAbsence(SurfaceSpec{canonicalRequest: string(selector), InputFingerprint: input}, StaticRequest{Path: "/api/change", Representation: RepresentationAsync}))
	if err := manifest.Validate(); err != nil {
		t.Fatal(err)
	}
	return manifest, files, options
}

func TestStaticRequestsProjectionUsesCompletedNativeManifest(t *testing.T) {
	manifest, _, options := staticRequestFixture(t)
	before, _ := json.Marshal(manifest)
	projection, err := (SurfacePreparer{}).PrepareStaticRequests(context.Background(), manifest, options)
	if err != nil {
		t.Fatal(err)
	}
	if len(projection.Config.Entries) != len(manifest.Routes) {
		t.Fatal("route omitted")
	}
	for _, entry := range projection.Config.Entries {
		if entry.ExpectedInput != entry.Descriptor.Input {
			t.Fatal("native input changed")
		}
		if entry.Request.Path == "/api/fragment" && (!reflect.DeepEqual(entry.Response.Headers, []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: fragmentcache.CacheNoStore}}) || len(entry.Descriptor.Headers) != 0) {
			t.Fatal("legacy narrative envelope changed native descriptor")
		}
	}
	for _, artifact := range []StaticRequestArtifact{projection.Initializer, projection.Bootstrap} {
		if artifact.Result.Completion != SurfaceCompleted || artifact.Result.descriptor == nil || artifact.Result.OutputDigest != fragmentcache.DigestOutput(artifact.Result.Body) || !strings.HasPrefix(artifact.Path, options.BasePath+staticRequestNamespace) {
			t.Fatal("incomplete/unidentified projection")
		}
	}
	after, _ := json.Marshal(manifest)
	if !bytes.Equal(before, after) {
		t.Fatal("manifest mutated")
	}
	manifest.Routes[0].Response.Headers = []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: fragmentcache.CacheImmutable}}
	if bytes.Contains(projection.Initializer.Result.Body, []byte(fragmentcache.CacheImmutable)) {
		t.Fatal("projection retained mutable caller state")
	}
}

func TestStaticRequestsProjectionIdentityAndNormalStore(t *testing.T) {
	manifest, _, options := staticRequestFixture(t)
	p, _, _, _ := surfaceFixture(t)
	first, err := p.PrepareStaticRequests(context.Background(), manifest, options)
	if err != nil {
		t.Fatal(err)
	}
	for _, artifact := range []StaticRequestArtifact{first.Initializer, first.Bootstrap} {
		if _, err = p.EnsurePersist(context.Background(), manifest.Context, artifact.Result); err != nil {
			t.Fatal(err)
		}
	}
	hits := 0
	p.Cache = narrativeLookupFunc(func(k fragmentcache.InputKey, s fragmentcache.Surface, r fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		v, ok := p.Store.Lookup(k, s, r)
		if ok {
			hits++
		}
		return v, ok
	})
	second, err := p.PrepareStaticRequests(context.Background(), manifest, options)
	if err != nil || hits != 2 || first.Initializer.Result.OutputDigest != second.Initializer.Result.OutputDigest {
		t.Fatal("normal store not reused", err, hits)
	}
	manifest.Context, _ = surfaceContext("another-observation").Key()
	third, err := p.PrepareStaticRequests(context.Background(), manifest, options)
	if err != nil || third.Initializer.Result.descriptor.Input != first.Initializer.Result.descriptor.Input {
		t.Fatal("whole context became packaging identity", err)
	}
	options.BasePath = "/elsewhere/"
	options.ObjectURL = func(d fragmentcache.Descriptor) (string, error) {
		return "/elsewhere/objects/" + strings.TrimPrefix(string(d.Output), "sha256:") + ".bin", nil
	}
	changed, err := p.PrepareStaticRequests(context.Background(), manifest, options)
	if err != nil || changed.Initializer.Result.descriptor.Input == first.Initializer.Result.descriptor.Input || changed.Bootstrap.Result.descriptor.Input == first.Bootstrap.Result.descriptor.Input {
		t.Fatal("prefix absent from packaging identity", err)
	}
	// Completed native body changes must change the emitted config identity.
	manifest.Objects[0].Descriptor.Output = fragmentcache.DigestOutput([]byte("changed native bytes"))
	changedBody, err := p.PrepareStaticRequests(context.Background(), manifest, options)
	if err != nil || changedBody.Initializer.Result.descriptor.Input == changed.Initializer.Result.descriptor.Input {
		t.Fatal("native content absent from packaging identity", err)
	}
}

func TestStaticRequestsRendererOwnsOnlyTransportContract(t *testing.T) {
	before := staticRequestRenderer()
	originalPageRenderer := rendererIdentity
	rendererIdentity = originalPageRenderer + "/unrelated-page-vcs-change"
	defer func() { rendererIdentity = originalPageRenderer }()
	if staticRequestRenderer() != before {
		t.Fatal("unrelated page renderer/VCS changed transport renderer identity")
	}
	originalBootstrap := staticRequestTransport
	staticRequestTransport = append(bytes.Clone(originalBootstrap), '\n')
	defer func() { staticRequestTransport = originalBootstrap }()
	if staticRequestRenderer() == before {
		t.Fatal("exact bootstrap code is absent from transport renderer identity")
	}
}

func TestStaticRequestsRootAndEmptyOptionalReceipts(t *testing.T) {
	manifest, _, _ := staticRequestFixture(t)
	manifest.NativeAbsences, manifest.RecordRedirects = nil, nil
	projection, err := (SurfacePreparer{}).PrepareStaticRequests(context.Background(), manifest, StaticRequestOptions{BasePath: "/", ObjectURL: func(d fragmentcache.Descriptor) (string, error) {
		return "/objects/" + strings.TrimPrefix(string(d.Output), "sha256:") + ".bin", nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if projection.Config.NativeAbsences == nil || projection.Config.RecordRedirects == nil || !strings.HasPrefix(projection.Initializer.Path, "/_saga/static-requests/") {
		t.Fatal("root prefix/empty optional receipts are not portable")
	}
}

func TestStaticRequestsRejectBeforeLookup(t *testing.T) {
	for _, name := range []string{"missing-placement", "bad-base", "external", "outside-prefix", "query", "fragment", "collision", "ancestor-first", "descendant-first", "ancestor-same-digest", "reserved", "missing-input", "missing-object", "wrong-envelope", "canceled"} {
		t.Run(name, func(t *testing.T) {
			m, _, o := staticRequestFixture(t)
			ctx := context.Background()
			switch name {
			case "missing-placement":
				o.ObjectURL = nil
			case "bad-base":
				o.BasePath = "/org/repo"
			case "external":
				o.ObjectURL = func(fragmentcache.Descriptor) (string, error) { return "https://external.test/object", nil }
			case "outside-prefix":
				o.ObjectURL = func(fragmentcache.Descriptor) (string, error) { return "/outside/object", nil }
			case "query":
				o.ObjectURL = func(fragmentcache.Descriptor) (string, error) { return "/org/repo/object?q=1", nil }
			case "fragment":
				o.ObjectURL = func(fragmentcache.Descriptor) (string, error) { return "/org/repo/object#part", nil }
			case "collision":
				o.ObjectURL = func(fragmentcache.Descriptor) (string, error) { return "/org/repo/object", nil }
			case "ancestor-first", "descendant-first", "ancestor-same-digest":
				if name == "ancestor-same-digest" {
					m.Objects[1].Descriptor.Output = m.Objects[0].Descriptor.Output
				}
				originalPlacement := o.ObjectURL
				calls := 0
				o.ObjectURL = func(d fragmentcache.Descriptor) (string, error) {
					calls++
					if calls > 2 {
						return originalPlacement(d)
					}
					descendant := calls == 2
					if name == "descendant-first" {
						descendant = !descendant
					}
					if descendant {
						return "/org/repo/objects/tree/child", nil
					}
					return "/org/repo/objects/tree", nil
				}
			case "reserved":
				o.ObjectURL = func(fragmentcache.Descriptor) (string, error) { return "/org/repo/_saga/static-requests/object", nil }
			case "missing-input":
				m.Objects[0].ExpectedInput = ""
			case "missing-object":
				m.Objects = m.Objects[1:]
			case "wrong-envelope":
				m.Routes[0].Response.Status = 409
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			lookups := 0
			p := SurfacePreparer{Cache: narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
				lookups++
				return fragmentcache.Fragment{}, false
			})}
			got, err := p.PrepareStaticRequests(ctx, m, o)
			if err == nil || lookups != 0 || got.Initializer.Result.descriptor != nil {
				t.Fatal("invalid inputs reached lookup/output", err, lookups)
			}
			if name == "canceled" && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			if (strings.HasPrefix(name, "ancestor-") || name == "descendant-first") && !strings.Contains(err.Error(), "file ancestor") {
				t.Fatal("file tree collision did not fail at placement validation", err)
			}
		})
	}
}

func TestStaticRequestsHeaderlessBrowser(t *testing.T) {
	if os.Getenv("STATIC_REQUEST_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set STATIC_REQUEST_PLAYWRIGHT_PACKAGE to installed Playwright package.json (no install)")
	}
	m, files, options := staticRequestFixture(t)
	projection, err := (SurfacePreparer{}).PrepareStaticRequests(context.Background(), m, options)
	if err != nil {
		t.Fatal(err)
	}
	directories, err := (SurfacePreparer{}).PrepareStaticDirectories(context.Background(), m, options.BasePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []StaticRequestArtifact{projection.Initializer, projection.Bootstrap} {
		files[a.Path] = staticRequestFile{Body: a.Result.Body, MediaType: a.Result.MediaType}
	}
	// Cross-language canonicalization expectations come from the actual Go Key
	// implementation, including native defaults, repeats and deprecation links.
	type canonicalCase struct {
		URL            string         `json:"url"`
		Representation Representation `json:"representation"`
		Key            string         `json:"key,omitempty"`
		Invalid        bool           `json:"invalid,omitempty"`
	}
	cases := []canonicalCase{}
	for _, raw := range []string{"/plans/work?view=code&mode=saga&file=a&ref=b&_=4", "/features?group=all&group=persona", "/api/coverage?mode=code&cursor=caf%C3%A9+%21%27%28%29%2A&cursor=second", "/api/example?part=a%2Fb&part=c&target=%F0%9F%98%BA", "/api/example?part=c&part=a%2Fb", "/api/%63overage?mode=code&cursor=one&cursor=two", "/plans/%77ork?view=saga&view=code", "/api/deprecations?target=one&target=two&children=0&compact=1&compact=0&deprecation=ignored", "/api/deprecations?ref=one&ref=two&file=ignored&children=1&compact=0&deprecation=keep", "/pkg/caf%C3%A9%20%252e%20%21%27%28%29%2A+,;=@$.txt", "/a%2Fb", "/a%2F%2Fb", "/a/../b", "/a/%2e%2e/b", "/a//b", "/a/", "/a?bad=%zz", "/a?bad=a;b", "/plans/work?view=bad"} {
		entry := canonicalCase{URL: raw, Representation: RepresentationFull}
		r, e := ParseStaticRequest(raw, entry.Representation)
		if e == nil {
			entry.Key, e = r.Key()
		}
		entry.Invalid = e != nil
		cases = append(cases, entry)
	}
	// Also exercise all exact admitted native keys and Unicode paths.
	for _, entry := range projection.Config.Entries {
		raw := entry.Request.Path
		if q := entry.Request.Query.Encode(); q != "" {
			raw += "?" + q
		}
		cases = append(cases, canonicalCase{URL: raw, Representation: entry.Request.Representation, Key: entry.Key})
	}
	output := os.Getenv("STATIC_REQUEST_BROWSER_OUTPUT")
	if output == "" {
		output = t.TempDir()
	}
	if err = os.MkdirAll(output, 0700); err != nil {
		t.Fatal(err)
	}
	queryNames := map[string][]string{}
	for _, c := range cases {
		path, _, _ := strings.Cut(c.URL, "?")
		r, err := ParseStaticRequest(path, RepresentationFull)
		if err == nil {
			key, _ := r.Key()
			_, canonical, _ := strings.Cut(key, " ")
			queryNames[canonical] = append([]string{}, staticQueryNames(canonical)...)
		}
	}
	fixture := struct {
		Config      StaticRequestConfig          `json:"config"`
		Files       map[string]staticRequestFile `json:"files"`
		Initializer string                       `json:"initializer"`
		Bootstrap   string                       `json:"bootstrap"`
		Cases       []canonicalCase              `json:"cases"`
		QueryNames  map[string][]string          `json:"query_names"`
		Directories string                       `json:"directories"`
	}{projection.Config, files, projection.Initializer.Path, projection.Bootstrap.Path, cases, queryNames, string(directories.Result.Body)}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(output, "fixture.json")
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	probe, err := filepath.Abs("../../e2e/support/static-request-probe.mjs")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), "node", probe, file, output)
	log, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("headerless transport probe: %v\n%s", err, log)
	}
	t.Log(string(log))
}
