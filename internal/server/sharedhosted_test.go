package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

type sharedHostedFixture struct {
	Context      fragmentcache.SnapshotContext
	Specs        []SurfaceSpec
	Units        []SharedHostedUnit
	Pages        map[string][]SharedHostedUnit
	Assets       []SharedHostedUnit
	Lazy         SharedHostedUnit
	Root         string
	Requests     []SurfaceRequest
	PageProducer SurfaceProducer
}

// Actual owned native Plan/page-shell/asset/deprecation producers, without a
// full route-graph export. Capture runs once; every projection is detached.
func newSharedHostedFixture(t *testing.T) sharedHostedFixture {
	t.Helper()
	return newSharedHostedFixtureTitle(t, "Read the whole Plan")
}
func newSharedHostedFixtureTitle(t *testing.T, title string) sharedHostedFixture {
	t.Helper()
	return newSharedHostedFixtureCapture(t, title, false)
}
func newSharedHostedFixtureCapture(t *testing.T, title string, holdWork bool) sharedHostedFixture {
	t.Helper()
	sources := planSurfaceFixture(t)
	sources.Document.Plans[0].Title = title
	sources.Document.Plans[0].Deck.Slides = nil
	sources.Document.Plans[0].Deck.Overview = nil
	sources.Document.Plans[0].DataModel = nil
	dataset := mustPlanDataset(t, sources)
	shell := PageShellData{SagaID: "app", SagaTitle: "Hosted native fixture", ShellVersion: "hosted-native", PageTitle: "Plans", Nav: []*navNodeView{{Title: "Plans", Href: "/plans", NodeID: "nav-plans"}, {Title: "Work", Href: "/plans/work", NodeID: "nav-work"}}}
	producer := dataset.PageProducer(shell)
	fixture := sharedHostedFixture{Context: surfaceContext(""), Pages: map[string][]SharedHostedUnit{}, Root: sources.Document.Root, PageProducer: producer}
	fixture.Context.Snapshot = fragmentcache.SnapshotIdentity{Kind: fragmentcache.CommittedSnapshot, Commit: strings.Repeat("a", 40)}
	fixture.Context.SagaID = "app"
	for _, args := range []PlanPageArgs{{}, {Plan: "work"}, {Plan: "work", Section: "tasks", Task: "first"}} {
		for _, rep := range []Representation{RepresentationFull, RepresentationHXKeptShell, RepresentationHXReplacementShell} {
			request := PageShellRequest(PlanPageRequest(args), rep, PageStaticReadOnly)
			fixture.Requests = append(fixture.Requests, request)
			if holdWork && request.LogicalPath == "/plans/work" {
				continue
			}
			preparer := SurfacePreparer{Producer: producer}
			spec, err := preparer.DescribeSurface(t.Context(), CapturedViewContext{}, request)
			if err != nil {
				t.Fatal(err)
			}
			result, err := preparer.PrepareSurface(t.Context(), spec)
			if err != nil {
				t.Fatal(err)
			}
			unit := SharedHostedUnit{spec, result}
			fixture.Specs = append(fixture.Specs, spec)
			fixture.Units = append(fixture.Units, unit)
			fixture.Pages[spec.LogicalPath] = append(fixture.Pages[spec.LogicalPath], unit)
		}
	}
	writeServerFile(t, filepath.Join(sources.Document.Root, "saga.json"), `{"version":5,"id":"app","title":"Hosted native fixture","source":{"repository":"https://example.test/app.git"}}`)
	inventory, err := captureAssetInventory(t.Context(), SelectedSnapshot{SagaRoot: sources.Document.Root}, sources.Document)
	if err != nil {
		t.Fatal(err)
	}
	assetPreparer := SurfacePreparer{Producer: AssetSurfaceProducer{Inventory: inventory}}
	for _, asset := range inventory.Assets {
		if asset.Inputs.Class != AssetNative {
			continue
		}
		fixture.Requests = append(fixture.Requests, asset.Request)
		spec, err := assetPreparer.DescribeSurface(t.Context(), CapturedViewContext{}, asset.Request)
		if err != nil {
			t.Fatal(err)
		}
		result, err := assetPreparer.PrepareSurface(t.Context(), spec)
		if err != nil {
			t.Fatal(err)
		}
		unit := SharedHostedUnit{spec, result}
		fixture.Specs = append(fixture.Specs, spec)
		fixture.Units = append(fixture.Units, unit)
		fixture.Assets = append(fixture.Assets, unit)
	}
	spec, err := NewSurfaceSpec(DeprecationReadRequest(DeprecationReadArgs{Compact: true}), deprecationReadInputs{SagaID: "app"}, deprecationReadRenderer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := (SurfacePreparer{Producer: &DeprecationReadDataset{}}).PrepareSurface(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	fixture.Requests = append(fixture.Requests, spec.SurfaceRequest)
	fixture.Lazy = SharedHostedUnit{spec, result}
	fixture.Specs = append(fixture.Specs, spec)
	fixture.Units = append(fixture.Units, fixture.Lazy)
	return fixture
}
func (f sharedHostedFixture) ready(t *testing.T, p SurfacePreparer, projection SharedHostedProjection, path string) []SharedHostedReady {
	t.Helper()
	var ready []SharedHostedReady
	units := append(append([]SharedHostedUnit{}, f.Pages[path]...), f.Assets...)
	for _, unit := range f.Pages[path] {
		request, err := NativeStaticRequest(unit.Spec.SurfaceRequest)
		if err != nil {
			t.Fatal(err)
		}
		result, err := p.PrepareSharedHostedReady(t.Context(), f.Context, projection, request, SharedHostedReadyOptions{Units: units})
		if err != nil {
			t.Fatal(err)
		}
		ready = append(ready, result)
	}
	return ready
}
func TestSharedHostedPreparationReceiptsAndOwner(t *testing.T) {
	f := newSharedHostedFixture(t)
	storeRoot := t.TempDir()
	owner := fragmentcache.CacheOwner{SagaRoot: f.Root}
	store, err := fragmentcache.Open(storeRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Store: store}
	projection, err := p.PrepareSharedHosted(t.Context(), f.Context, f.Specs, "/org/repo/")
	if err != nil {
		t.Fatal(err)
	}
	if len(projection.Requests.Config.Entries) != 0 || projection.Requests.Config.Hosted == nil {
		t.Fatal("bootstrap required outputs")
	}
	for _, artifact := range projection.Artifacts() {
		if _, err = p.EnsurePersist(t.Context(), projection.Context, artifact.Result); err != nil {
			t.Fatal(err)
		}
	}
	ready := f.ready(t, p, projection, "/plans")
	for _, r := range ready {
		if _, err = p.EnsurePersist(t.Context(), projection.Context, r.Receipt.Result); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := fragmentcache.Open(storeRoot, owner)
	if err != nil {
		t.Fatal(err)
	}
	hits := 0
	p.Cache = narrativeLookupFunc(func(k fragmentcache.InputKey, s fragmentcache.Surface, r fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		value, ok := reopened.Lookup(k, s, r)
		if ok {
			hits++
		}
		return value, ok
	})
	again, err := p.PrepareSharedHosted(t.Context(), f.Context, f.Specs, "/org/repo/")
	if err != nil || hits != len(projection.Artifacts()) || !bytes.Equal(again.Navigation.Launcher.Result.Body, projection.Navigation.Launcher.Result.Body) {
		t.Fatal("normal owner reopen", err, hits)
	}
	// Source cleanup cannot invalidate detached native and bootstrap contracts.
	if err = os.RemoveAll(f.Root); err != nil {
		t.Fatal(err)
	}
	f.ready(t, p, projection, "/plans/work")
	changed := f.Context
	changed.Snapshot.Commit = strings.Repeat("b", 40)
	newer, err := p.PrepareSharedHosted(t.Context(), changed, f.Specs, "/org/repo/")
	if err != nil || newer.Context == projection.Context || newer.Navigation.Launcher.Path == projection.Navigation.Launcher.Path {
		t.Fatal("context isolation", err)
	}
	request, _ := NativeStaticRequest(f.Pages["/plans"][0].Spec.SurfaceRequest)
	if _, err = p.PrepareSharedHostedReady(t.Context(), changed, projection, request, SharedHostedReadyOptions{Units: f.Units}); err == nil {
		t.Fatal("mixed context accepted")
	}
	if _, err = p.PrepareSharedHostedReady(t.Context(), f.Context, projection, request, SharedHostedReadyOptions{Units: f.Pages["/plans"]}); err == nil {
		t.Fatal("missing mandatory shell assets advertised")
	}
	mutated := f.Units[0]
	mutated.Result.Body = append(bytes.Clone(mutated.Result.Body), ' ')
	if _, err = p.PrepareSharedHostedReady(t.Context(), f.Context, projection, request, SharedHostedReadyOptions{Units: []SharedHostedUnit{mutated}}); err == nil {
		t.Fatal("changed native body accepted")
	}
	for _, name := range []string{"pending", "status", "media", "headers", "descriptor-input", "descriptor-output", "spec-input"} {
		t.Run(name, func(t *testing.T) {
			units := append(append([]SharedHostedUnit{}, f.Pages["/plans"]...), f.Assets...)
			copy := *units[0].Result.descriptor
			units[0].Result.descriptor = &copy
			switch name {
			case "pending":
				units[0].Result.Completion = SurfacePending
			case "status":
				units[0].Result.Status = 202
			case "media":
				units[0].Result.MediaType = "text/plain"
			case "headers":
				units[0].Result.Headers = nil
			case "descriptor-input":
				copy.Input = f.Assets[0].Spec.InputFingerprint
			case "descriptor-output":
				copy.Output = fragmentcache.DigestOutput([]byte("foreign"))
			case "spec-input":
				units[0].Spec.InputFingerprint = f.Assets[0].Spec.InputFingerprint
			}
			invalid := p
			invalid.Cache = narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
				t.Fatal("invalid native receipt reached delivery lookup")
				return fragmentcache.Fragment{}, false
			})
			if _, err := invalid.PrepareSharedHostedReady(t.Context(), f.Context, projection, request, SharedHostedReadyOptions{Units: units}); err == nil {
				t.Fatal("invalid native receipt admitted")
			}
		})
	}
	bad := projection
	bad.Requests.Config.Hosted = &SharedHostedConfig{Adapter: SharedHostedAdapter, Context: projection.Context, Routes: []SharedHostedRoute{}}
	if _, err = p.PrepareSharedHostedReady(t.Context(), f.Context, bad, request, SharedHostedReadyOptions{Units: f.Units}); err == nil {
		t.Fatal("edited catalog accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = p.PrepareSharedHosted(ctx, f.Context, f.Specs, "/"); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation", err)
	}
}

func TestSharedHostedNativeStaticOriginBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set existing installed Playwright package.json")
	}
	f := newSharedHostedFixture(t)
	if err := os.RemoveAll(f.Root); err != nil {
		t.Fatal(err)
	}
	output := os.Getenv("SHARED_HOSTED_BROWSER_OUTPUT")
	if output == "" {
		output = t.TempDir()
	}
	if err := os.MkdirAll(output, 0700); err != nil {
		t.Fatal(err)
	}
	type fixtureCase struct {
		Base, Launcher            string
		Config                    StaticRequestConfig
		Files, Held               map[string]staticRequestFile
		FullKey, HeldKey, LazyKey string
	}
	fixture := struct {
		Cases []fixtureCase `json:"cases"`
	}{}
	for _, base := range []string{"/", "/repo/", "/org/repo/"} {
		p := SurfacePreparer{}
		projection, err := p.PrepareSharedHostedWithOptions(t.Context(), f.Context, f.Specs, SharedHostedOptions{BasePath: base, RecordRedirects: []StaticRecordRedirect{staticNativeRedirect("/records/example", "/plans/work", false)}})
		if err != nil {
			t.Fatal(err)
		}
		c := fixtureCase{Base: base, Launcher: projection.Navigation.Launcher.Path, Config: projection.Requests.Config, Files: map[string]staticRequestFile{}, Held: map[string]staticRequestFile{}}
		add := func(files map[string]staticRequestFile, a StaticRequestArtifact) {
			files[a.Path] = staticRequestFile{Body: a.Result.Body, MediaType: a.Result.MediaType}
		}
		for _, a := range projection.Artifacts() {
			add(c.Files, a)
		}
		for _, path := range []string{"/plans", "/plans/work", "/plans/work/tasks/first"} {
			target := c.Files
			if path == "/plans/work" {
				target = c.Held
			}
			for _, r := range f.ready(t, p, projection, path) {
				for _, a := range r.Objects {
					add(target, a)
				}
				add(target, r.Receipt)
				if r.Entry != nil {
					add(target, *r.Entry)
				}
			}
		}
		lazy, _ := NativeStaticRequest(f.Lazy.Spec.SurfaceRequest)
		r, err := p.PrepareSharedHostedReady(t.Context(), f.Context, projection, lazy, SharedHostedReadyOptions{Units: []SharedHostedUnit{f.Lazy}})
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range r.Objects {
			add(c.Files, a)
		}
		add(c.Files, r.Receipt)
		c.LazyKey, _ = lazy.Key()
		c.FullKey = "native-full /plans"
		c.HeldKey = "native-full /plans/work"
		fixture.Cases = append(fixture.Cases, c)
	}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(output, "fixture.json")
	if err = os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "node", "sharedhosted_probe.mjs", input, output)
	cmd.Env = os.Environ()
	body, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("hosted browser: %v\n%s", err, body)
	}
	t.Log(string(body))
}

func TestSharedHostedCapturedNativeMetadata(t *testing.T) {
	_, _, _, document := surfaceFixture(t)
	index, err := CaptureStaticAnchorIndex(document)
	if err != nil {
		t.Fatal(err)
	}
	captured := surfaceContext("")
	captured.SagaID = document.Manifest.ID
	captured.Snapshot = fragmentcache.SnapshotIdentity{Kind: fragmentcache.CommittedSnapshot, Commit: strings.Repeat("c", 40)}
	specs := []SurfaceSpec{}
	units := []SharedHostedUnit{}
	for _, entry := range index.Entries {
		outcome := index.Locate(entry.Anchor)
		spec, err := NewSurfaceSpec(nativeAnchorRequest(entry.Anchor), staticNativeInputs{Chapter: outcome.ChapterTarget, Fragment: outcome.FragmentTarget}, narrativeRenderer(), nil)
		if err != nil {
			t.Fatal(err)
		}
		result, err := (SurfacePreparer{Producer: staticNativeProducer{}}).PrepareSurface(t.Context(), spec)
		if err != nil {
			t.Fatal(err)
		}
		specs = append(specs, spec)
		units = append(units, SharedHostedUnit{spec, result})
	}
	if len(specs) == 0 {
		t.Fatal("native anchor fixture must contain locations")
	}
	p := SurfacePreparer{}
	options := SharedHostedOptions{BasePath: "/repo/", AnchorIndex: index, RecordRedirects: []StaticRecordRedirect{staticNativeRedirect("/records/example", "/plans/work", false)}}
	projection, err := p.PrepareSharedHostedWithOptions(t.Context(), captured, specs, options)
	if err != nil {
		t.Fatal(err)
	}
	if projection.Requests.Config.AnchorIndex == nil || len(projection.Requests.Config.RecordRedirects) != 1 {
		t.Fatal("native metadata omitted")
	}
	request, err := NativeStaticRequest(specs[0].SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.PrepareSharedHostedReady(t.Context(), captured, projection, request, SharedHostedReadyOptions{Units: []SharedHostedUnit{units[0]}}); err != nil {
		t.Fatal(err)
	}
	invalid := p
	invalid.Cache = narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		t.Fatal("invalid metadata reached delivery lookup")
		return fragmentcache.Fragment{}, false
	})
	options.RecordRedirects = append(options.RecordRedirects, options.RecordRedirects[0])
	if _, err = invalid.PrepareSharedHostedWithOptions(t.Context(), captured, specs, options); err == nil {
		t.Fatal("duplicate native redirects accepted")
	}
	options.RecordRedirects = nil
	other := captured
	other.SagaID = "another"
	if _, err = invalid.PrepareSharedHostedWithOptions(t.Context(), other, specs, options); err == nil {
		t.Fatal("foreign Saga anchor metadata accepted")
	}
}
