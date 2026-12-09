package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
)

func staticHTMXFixture(t *testing.T, base string) (StaticManifest, StaticRequestProjection, []StaticHTMXShell, map[string]staticRequestFile) {
	t.Helper()
	key, err := surfaceContext("htmx-fixture").Key()
	if err != nil {
		t.Fatal(err)
	}
	manifest := StaticManifest{Version: 1, Context: key, Objects: []StaticManifestObject{}, Routes: []StaticManifestRoute{}, NativeAbsences: []StaticNativeAbsence{}, RecordRedirects: []StaticRecordRedirect{staticNativeRedirect("/records/example", "/plans/work#saved", false)}}
	files := map[string]staticRequestFile{}
	var shells []StaticHTMXShell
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
		files[base+"objects/"+string(result.OutputDigest)[7:]+".html"] = staticRequestFile{Body: bytes.Clone(result.Body), MediaType: result.MediaType}
		if spec.Kind == SurfacePageShell {
			fact, err := CaptureStaticHTMXShell(spec, result)
			if err != nil {
				t.Fatal(err)
			}
			shells = append(shells, fact)
		}
	}
	for _, args := range []PlanPageArgs{{Plan: "work"}, {}} {
		content := shellTestContent{HTML: true, Raw: `<h1 id="saved">Captured native content — café 😺</h1><div id="lazy" hx-get="/api/deprecations?compact=1" hx-trigger="load" hx-target="this">Loading</div><div id="cursor" hx-get="/api/code?limit=1" hx-trigger="load" hx-target="this">Loading code</div>`, Counts: &shellTestCounts{}}
		shell := shellTestCapture()
		shell.ShellVersion = "transport-fixture"
		shell.PageTitle = "Captured target"
		shell.EmbeddedDecks = false
		producer := shellTestProducer(&shell, &content)
		for _, rep := range []Representation{RepresentationFull, RepresentationHXKeptShell, RepresentationHXReplacementShell} {
			p := SurfacePreparer{Producer: producer}
			spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, PageShellRequest(PlanPageRequest(args), rep, PageStaticReadOnly))
			if err != nil {
				t.Fatal(err)
			}
			result, err := p.PrepareSurface(context.Background(), spec)
			if err != nil {
				t.Fatal(err)
			}
			add(spec, result)
		}
	}
	// A source-free native deprecation read uses its actual renderer/envelope.
	lazy := DeprecationReadRequest(DeprecationReadArgs{Compact: true})
	spec, err := NewSurfaceSpec(lazy, deprecationReadInputs{SagaID: "shell"}, deprecationReadRenderer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := (SurfacePreparer{Producer: &DeprecationReadDataset{}}).PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	add(spec, result)
	// An owned native comparison window supplies cursor/header receipts. The
	// static host still serves plain files without these application headers.
	codeRequest := ComparisonSurfaceRequest("/api/code", ComparisonArgs{Limit: 1})
	codeInputs := ComparisonSurfaceInputs{Catalog: gitdiff.Catalog{Files: []gitdiff.FileSummary{{Path: "a.go"}, {Path: "b.go"}}}, Start: 0, End: 1, Total: 2, Next: "captured-native-cursor"}
	codeSpec, err := NewSurfaceSpec(codeRequest, codeInputs, narrativeRenderer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	codeResult, err := (SurfacePreparer{Producer: ComparisonSurfaceProducer{Template: serverTemplate(t)}}).PrepareSurface(context.Background(), codeSpec)
	if err != nil {
		t.Fatal(err)
	}
	add(codeSpec, codeResult)
	options := StaticRequestOptions{BasePath: base, ObjectURL: func(d fragmentcache.Descriptor) (string, error) {
		return base + "objects/" + string(d.Output)[7:] + ".html", nil
	}}
	requests, err := (SurfacePreparer{}).PrepareStaticRequests(context.Background(), manifest, options)
	if err != nil {
		t.Fatal(err)
	}
	return manifest, requests, shells, files
}

func TestStaticHTMXCompletedInputsNormalStoreAndIdentity(t *testing.T) {
	manifest, requests, shells, _ := staticHTMXFixture(t, "/org/repo/")
	cacheRoot, owner := t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()}
	cache, err := fragmentcache.Open(cacheRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Store: cache}
	before, _ := json.Marshal(requests.Config)
	projection, err := p.PrepareStaticHTMX(context.Background(), requests, shells)
	if err != nil {
		t.Fatal(err)
	}
	for _, artifact := range []StaticRequestArtifact{projection.Initializer, projection.Bootstrap} {
		if artifact.Result.Completion != SurfaceCompleted || artifact.Result.descriptor == nil || !strings.HasPrefix(artifact.Path, "/org/repo/"+staticHTMXNamespace) {
			t.Fatal("missing completed packaging receipt")
		}
		if _, err = p.EnsurePersist(context.Background(), manifest.Context, artifact.Result); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := fragmentcache.Open(cacheRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	hits := 0
	p.Cache = narrativeLookupFunc(func(k fragmentcache.InputKey, s fragmentcache.Surface, r fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		f, ok := reopened.Lookup(k, s, r)
		if ok {
			hits++
		}
		return f, ok
	})
	again, err := p.PrepareStaticHTMX(context.Background(), requests, shells)
	if err != nil || hits != 2 || again.Initializer.Result.OutputDigest != projection.Initializer.Result.OutputDigest {
		t.Fatal("normal store not reused", err, hits)
	}
	manifest.Context, _ = surfaceContext("unrelated-context").Key()
	again, err = p.PrepareStaticHTMX(context.Background(), requests, shells)
	if err != nil || again.Initializer.Result.descriptor.Input != projection.Initializer.Result.descriptor.Input {
		t.Fatal("whole context became packaging input", err)
	}
	_, elsewhere, elseShells, _ := staticHTMXFixture(t, "/elsewhere/")
	changed, err := p.PrepareStaticHTMX(context.Background(), elsewhere, elseShells)
	if err != nil || changed.Initializer.Result.descriptor.Input == projection.Initializer.Result.descriptor.Input || changed.Bootstrap.Result.descriptor.Input == projection.Bootstrap.Result.descriptor.Input {
		t.Fatal("prefix absent from actual input", err)
	}
	after, _ := json.Marshal(requests.Config)
	if !bytes.Equal(before, after) {
		t.Fatal("native request projection mutated")
	}
	requests.Config.Entries[0].Response.Headers = append(requests.Config.Entries[0].Response.Headers, fragmentcache.Header{Name: "Vary", Value: "HX-Request"})
	if _, err = p.PrepareStaticHTMX(context.Background(), requests, shells); err == nil {
		t.Fatal("accepted modified request projection")
	}
}

func TestStaticHTMXRejectsMissingProvisionalCanceledAndWrongShell(t *testing.T) {
	_, requests, shells, _ := staticHTMXFixture(t, "/")
	p := SurfacePreparer{Cache: narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		t.Fatal("invalid transport reached immutable lookup")
		return fragmentcache.Fragment{}, false
	})}
	if _, err := p.PrepareStaticHTMX(context.Background(), requests, nil); err == nil {
		t.Fatal("missing shell facts admitted")
	}
	wrong := append([]StaticHTMXShell{}, shells...)
	for i := range wrong {
		wrong[i].receipt = append(bytes.Clone(wrong[i].receipt), ' ')
	}
	if _, err := p.PrepareStaticHTMX(context.Background(), requests, wrong); err == nil {
		t.Fatal("foreign shell admitted")
	}
	provisional := requests
	provisional.Initializer.Result.Completion = SurfacePending
	if _, err := p.PrepareStaticHTMX(context.Background(), provisional, shells); err == nil {
		t.Fatal("provisional transport admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.PrepareStaticHTMX(ctx, requests, shells); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled preparation", err)
	}
	sources := planSurfaceFixture(t)
	producer := mustPlanDataset(t, sources).PageProducer(PageShellData{SagaID: "app", ShellVersion: "real"})
	spec, result := planPrepared(t, producer, PlanPageArgs{Plan: "work"}, RepresentationHXKeptShell)
	fact, err := CaptureStaticHTMXShell(spec, result)
	if err != nil {
		t.Fatal(err)
	}
	conflicting := append(append([]StaticHTMXShell{}, shells...), fact)
	if _, err := p.PrepareStaticHTMX(context.Background(), requests, conflicting); err == nil {
		t.Fatal("conflicting exact captures admitted")
	}
	edited := spec
	inputs := spec.OwnedInputs.(pageShellInputs)
	var shell PageShellData
	if err := json.Unmarshal(inputs.shell, &shell); err != nil {
		t.Fatal(err)
	}
	shell.ShellVersion = "edited after native input fingerprint"
	inputs.shell, _ = json.Marshal(shell)
	edited.OwnedInputs = inputs
	if _, err := CaptureStaticHTMXShell(edited, result); err == nil {
		t.Fatal("edited owned shell inputs admitted")
	}
	foreignSpec, err := NewSurfaceSpec(spec.SurfaceRequest, spec.OwnedInputs, fragmentcache.Renderer{ID: "foreign-shell-renderer", FormatVersion: 1}, spec.Dependencies)
	if err != nil {
		t.Fatal(err)
	}
	foreignResult, err := (SurfacePreparer{Producer: producer}).PrepareSurface(context.Background(), foreignSpec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CaptureStaticHTMXShell(foreignSpec, foreignResult); err == nil {
		t.Fatal("foreign page renderer admitted as native shell")
	}
	// A completed foreign renderer/metadata descriptor cannot borrow a shell
	// fact merely because its request, input and body digests match.
	foreign := requests
	encoded, _ := json.Marshal(requests.Config)
	json.Unmarshal(encoded, &foreign.Config)
	for i := range foreign.Config.Entries {
		if foreign.Config.Entries[i].Request.Representation == RepresentationHXKeptShell {
			foreign.Config.Entries[i].Descriptor.Renderer.ID = "foreign-native-renderer"
			break
		}
	}
	// Preserve the old completed projection as proof that config edits are
	// rejected, too; rebuilding unrelated native receipts is not authorized.
	if _, err := p.PrepareStaticHTMX(context.Background(), foreign, shells); err == nil {
		t.Fatal("edited native descriptor admitted")
	}
	for _, change := range []struct {
		name   string
		mutate func(*PrepareResult)
	}{
		{"body", func(r *PrepareResult) { r.Body = append(bytes.Clone(r.Body), '!') }},
		{"status", func(r *PrepareResult) { r.Status = 206 }},
		{"media", func(r *PrepareResult) { r.MediaType = "application/json" }},
		{"headers", func(r *PrepareResult) { r.Headers = nil }},
		{"pending", func(r *PrepareResult) { r.Completion = SurfacePending }},
	} {
		altered := result
		change.mutate(&altered)
		if _, err := CaptureStaticHTMXShell(spec, altered); err == nil {
			t.Fatal("changed native " + change.name + " admitted")
		}
	}
	changedSpec, changedResult := spec, result
	changedSpec.Surface.Target += "-foreign"
	changedDescriptor := *result.descriptor
	changedDescriptor.Surface = changedSpec.Surface
	changedResult.descriptor = &changedDescriptor
	if _, err := CaptureStaticHTMXShell(changedSpec, changedResult); err == nil {
		t.Fatal("matching edited spec/descriptor surface bypassed the canonical native request")
	}
	wrongInput := requests
	descriptor := *requests.Initializer.Result.descriptor
	descriptor.Input = fragmentcache.InputKey("input:v1:" + string(fragmentcache.DigestOutput([]byte("foreign owned input"))))
	wrongInput.Initializer.Result.descriptor = &descriptor
	if _, err := p.PrepareStaticHTMX(context.Background(), wrongInput, shells); err == nil {
		t.Fatal("foreign request input receipt admitted")
	}
	changedProjection := requests
	changedProjection.Config.BasePath = "/changed/"
	encoded, err := json.Marshal(changedProjection.Config)
	if err != nil {
		t.Fatal(err)
	}
	changedProjection.Initializer.Result.Body = []byte(fmt.Sprintf(staticRequestInitializer, encoded))
	changedProjection.Initializer.Result.OutputDigest = fragmentcache.DigestOutput(changedProjection.Initializer.Result.Body)
	changedDescriptor = *requests.Initializer.Result.descriptor
	changedDescriptor.Output = changedProjection.Initializer.Result.OutputDigest
	changedProjection.Initializer.Result.descriptor = &changedDescriptor
	if _, err := p.PrepareStaticHTMX(context.Background(), changedProjection, shells); err == nil {
		t.Fatal("edited configuration/body/output reused the original input receipt")
	}

}

func TestStaticHTMXRendererOwnsOnlyAdapterContract(t *testing.T) {
	before := staticHTMXRenderer()
	identity := rendererIdentity
	rendererIdentity = "unrelated-page-renderer"
	defer func() { rendererIdentity = identity }()
	if staticHTMXRenderer() != before {
		t.Fatal("unrelated native renderer affects packaging identity")
	}
	code := staticHTMXTransport
	staticHTMXTransport = append(bytes.Clone(code), ' ')
	defer func() { staticHTMXTransport = code }()
	if staticHTMXRenderer() == before {
		t.Fatal("actual adapter code absent from identity")
	}
}
