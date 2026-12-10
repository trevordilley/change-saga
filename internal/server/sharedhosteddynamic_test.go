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

type hostedDynamicFixture struct {
	hostedBindingFixture
	Selected      map[string]staticRequestFile
	HeldSelection string
	LateRoutes    []SharedHostedRoute
	Lazy          hostedNativeExpected
}

func sharedHostedDynamicFixture(t *testing.T) hostedDynamicFixture {
	t.Helper()
	f := newSharedHostedFixtureCapture(t, "Read the whole Plan", true)
	owner := &sharedHostedUnavailableOwner{SurfaceProducer: f.PageProducer, unavailable: true}
	work := []SurfaceRequest{}
	for _, r := range f.Requests {
		if r.LogicalPath == "/plans/work" {
			work = append(work, r)
			spec, e := owner.DescribeSurface(t.Context(), CapturedViewContext{}, r)
			if e == nil || spec.OwnedInputs != nil {
				t.Fatal("initially failing owner supplied a spec")
			}
		}
	}
	if len(work) != 3 || owner.failed != 3 {
		t.Fatal("fixture must initially fail all native work page representations")
	}
	key, _ := f.Context.Key()
	base := "/hosted/recovery/views/" + string(key)[strings.LastIndex(string(key), ":")+1:] + "/"
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: f.Root})
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Store: cache}
	projection, err := p.PrepareSharedHostedDynamicSelections(t.Context(), f.Context, nil, SharedHostedOptions{BasePath: base, ObjectBasePath: "/hosted/recovery/objects/"})
	if err != nil {
		t.Fatal(err)
	}
	common := projection.Artifacts()
	commonBodies := map[string][]byte{}
	for _, a := range common {
		commonBodies[a.Path] = bytes.Clone(a.Result.Body)
	}
	if err = os.RemoveAll(f.Root); err != nil {
		t.Fatal(err)
	}
	for _, ref := range projection.Requests.Config.Hosted.Routes {
		if ref.Request.Path == "/plans/work" {
			t.Fatal("late selector leaked into bootstrap")
		}
	}
	client := newHostedPublishClient()
	options := fragmentcache.SharedOptions{UploadBucket: "test-bucket", UploadPrefix: "team"}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	mapper := func(path string) (string, error) { return strings.TrimPrefix(path, "/"), nil }
	persist := func(result PrepareResult) {
		if _, e := p.EnsurePersist(t.Context(), projection.Context, result); e != nil {
			t.Fatal(e)
		}
	}
	for _, a := range common {
		persist(a.Result)
	}
	bootstrap, e := NewSharedHostedBootstrapPublication(f.Context, projection, mapper)
	if e != nil {
		t.Fatal(e)
	}
	if e = bootstrap.Publish(ctx, options, client); e != nil {
		t.Fatal(e)
	}
	if len(client.objects) != len(common) {
		t.Fatal("bootstrap cannot publish without ready routes")
	}
	declarationsFor := func(units []SharedHostedUnit) []SharedHostedSelectionProjection {
		out := []SharedHostedSelectionProjection{}
		for _, unit := range units {
			selection, e := CaptureSharedHostedSelection(unit.Spec.SurfaceRequest)
			if e != nil {
				t.Fatal(e)
			}
			declaration, e := p.PrepareSharedHostedSelectionDeclaration(t.Context(), f.Context, projection, selection)
			if e != nil {
				t.Fatal(e)
			}
			out = append(out, declaration)
		}
		return out
	}
	bindingsFor := func(units []SharedHostedUnit, declarations []SharedHostedSelectionProjection) []SharedHostedInputBindingProjection {
		out := []SharedHostedInputBindingProjection{}
		for i, unit := range units {
			binding, e := p.PrepareSharedHostedDynamicInputBinding(t.Context(), f.Context, projection, declarations[i], unit.Spec)
			if e != nil {
				t.Fatal(e)
			}
			out = append(out, binding)
		}
		return out
	}
	publish := func(units []SharedHostedUnit, target StaticRequest) SharedHostedReady {
		declarations := declarationsFor(units)
		bindings := bindingsFor(units, declarations)
		for _, unit := range units {
			persist(unit.Result)
		}
		ready, e := p.PrepareSharedHostedReady(t.Context(), f.Context, projection, target, SharedHostedReadyOptions{Units: units, Bindings: bindings, Declarations: declarations})
		if e != nil {
			t.Fatal(e)
		}
		for _, a := range ready.Artifacts() {
			persist(a.Result)
		}
		publication, e := NewSharedHostedPublication(f.Context, projection, ready, mapper)
		if e != nil {
			t.Fatal(e)
		}
		if e = publication.Publish(ctx, options, client); e != nil {
			t.Fatal(e)
		}
		return ready
	}
	indexUnits := append(append([]SharedHostedUnit{}, f.Pages["/plans"]...), f.Assets...)
	for _, unit := range f.Pages["/plans"] {
		r, _ := NativeStaticRequest(unit.Spec.SurfaceRequest)
		publish(indexUnits, r)
	}
	lazyRequest, err := NativeStaticRequest(f.Lazy.Spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	publish([]SharedHostedUnit{f.Lazy}, lazyRequest)
	snapshot := func() map[string]staticRequestFile {
		out := map[string]staticRequestFile{}
		for k, o := range client.objects {
			out["/"+strings.TrimPrefix(k, "team/")] = staticRequestFile{Body: bytes.Clone(o.body), MediaType: o.media}
		}
		return out
	}
	initial := snapshot()
	var heldBinding, heldReceipt, heldSelection string
	lateRefs := []SharedHostedRoute{}
	for _, r := range work {
		selection, e := CaptureSharedHostedSelection(r)
		if e != nil {
			t.Fatal(e)
		}
		declaration, e := p.PrepareSharedHostedSelectionDeclaration(t.Context(), f.Context, projection, selection)
		if e != nil {
			t.Fatal(e)
		}
		ref := declaration.Declaration.Route
		lateRefs = append(lateRefs, ref)
		if ref.Key == "native-hx-replacement-shell /plans/work" {
			heldBinding, heldReceipt, heldSelection = ref.BindingURL, ref.ReceiptURL, declaration.Artifact.Path
		}
		persist(declaration.Artifact.Result)
		publication, e := NewSharedHostedSelectionPublication(f.Context, projection, declaration, mapper)
		if e != nil {
			t.Fatal(e)
		}
		if e = publication.Publish(ctx, options, client); e != nil {
			t.Fatal(e)
		}
	}
	selected := snapshot()
	if _, ok := initial[heldSelection]; ok {
		t.Fatal("late declaration existed in initial publication")
	}
	if _, ok := selected[heldBinding]; ok {
		t.Fatal("failed Describe advertised binding")
	}
	if _, ok := selected[heldReceipt]; ok {
		t.Fatal("failed Describe advertised readiness")
	}
	owner.unavailable = false
	native := SurfacePreparer{Producer: owner, Store: cache}
	late := []SharedHostedUnit{}
	for _, r := range work {
		spec, e := native.DescribeSurface(t.Context(), CapturedViewContext{}, r)
		if e != nil {
			t.Fatal(e)
		}
		result, e := native.PrepareSurface(t.Context(), spec)
		if e != nil {
			t.Fatal(e)
		}
		late = append(late, SharedHostedUnit{spec, result})
	}
	// Publish only validated input bindings first. Ready remains honestly absent.
	lateUnits := append(append([]SharedHostedUnit{}, late...), f.Assets...)
	lateDeclarations := declarationsFor(lateUnits)
	lateBindings := bindingsFor(lateUnits, lateDeclarations)
	for i, b := range lateBindings {
		persist(b.Artifact.Result)
		publication, e := NewSharedHostedInputBindingPublication(f.Context, projection, lateDeclarations[i], b, mapper)
		if e != nil {
			t.Fatal(e)
		}
		if e = publication.Publish(ctx, options, client); e != nil {
			t.Fatal(e)
		}
	}

	bound := snapshot()
	if _, ok := bound[heldBinding]; !ok {
		t.Fatal("reconciled owner did not bind inputs")
	}
	if _, ok := bound[heldReceipt]; ok {
		t.Fatal("input binding falsely advertised readiness")
	}
	for _, unit := range late {
		r, _ := NativeStaticRequest(unit.Spec.SurfaceRequest)
		publish(lateUnits, r)
	}
	final := snapshot()
	unchanged := true
	for path, body := range commonBodies {
		if !bytes.Equal(final[path].Body, body) {
			unchanged = false
		}
		puts := 0
		for _, k := range client.puts {
			if k == "team"+path {
				puts++
			}
		}
		if puts != 1 {
			t.Fatal("bootstrap was rewritten during reconciliation", path, puts)
		}
	}
	if !unchanged {
		t.Fatal("late owner changed immutable bootstrap")
	}
	return hostedDynamicFixture{hostedBindingFixture: hostedBindingFixture{base, projection.Navigation.Launcher.Path, string(key), base + "plans", heldBinding, heldReceipt, initial, bound, final, owner.failed, owner.succeeded, unchanged, projection.Requests.Config}, Selected: selected, HeldSelection: heldSelection, LateRoutes: lateRefs, Lazy: hostedNativeExpected{Request: lazyRequest, Body: string(f.Lazy.Result.Body), Status: f.Lazy.Result.Status, Media: f.Lazy.Result.MediaType}}
}

func TestSharedHostedDynamicOriginalLinkBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set installed Playwright package.json")
	}
	f := sharedHostedDynamicFixture(t)
	output := os.Getenv("SHARED_HOSTED_DYNAMIC_BROWSER_OUTPUT")
	if output == "" {
		output = t.TempDir()
	}
	if err := os.MkdirAll(output, 0700); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(output, "fixture.json")
	if err = os.WriteFile(input, body, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "node", "sharedhosteddynamic_probe.mjs", input, output)
	cmd.Env = os.Environ()
	log, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("dynamic browser: %v\n%s", err, log)
	}
	t.Log(string(log))
}
func TestSharedHostedDynamicLateNativeRecovery(t *testing.T) {
	f := sharedHostedDynamicFixture(t)
	if len(f.Config.Hosted.Routes) != 0 || len(f.LateRoutes) != 3 || f.FailedDescribes != 3 || f.SuccessfulDescribes != 3 || !f.BootstrapUnchanged {
		t.Fatal("late discovery/recovery was not exercised")
	}
}
func TestSharedHostedDynamicSelectionOwnership(t *testing.T) {
	f := newSharedHostedFixture(t)
	p := SurfacePreparer{}
	projection, err := p.PrepareSharedHostedDynamicSelections(t.Context(), f.Context, nil, SharedHostedOptions{BasePath: "/dynamic/", ObjectBasePath: "/objects/"})
	if err != nil {
		t.Fatal(err)
	}
	selection, err := CaptureSharedHostedSelection(f.Pages["/plans/work"][0].Spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	declaration, err := p.PrepareSharedHostedSelectionDeclaration(t.Context(), f.Context, projection, selection)
	if err != nil {
		t.Fatal(err)
	}
	unit := f.Pages["/plans/work"][0]
	binding, err := p.PrepareSharedHostedDynamicInputBinding(t.Context(), f.Context, projection, declaration, unit.Spec)
	if err != nil {
		t.Fatal(err)
	}
	if declaration.Declaration.Route.ExpectedInput != "" || binding.Binding.ExpectedInput != unit.Spec.InputFingerprint {
		t.Fatal("declaration invented or binding changed input")
	}
	mapper := func(path string) (string, error) { return strings.TrimPrefix(path, "/"), nil }
	called := false
	reject := func(d SharedHostedSelectionProjection) {
		t.Helper()
		if _, e := NewSharedHostedSelectionPublication(f.Context, projection, d, func(path string) (string, error) { called = true; return mapper(path) }); e == nil {
			t.Fatal("edited declaration accepted")
		}
	}
	for _, name := range []string{"body", "context", "key", "selector", "surface", "renderer", "url", "catalog"} {
		t.Run(name, func(t *testing.T) {
			d := declaration
			switch name {
			case "body":
				d.Artifact.Result.Body = append(bytes.Clone(d.Artifact.Result.Body), ' ')
			case "context":
				d.Declaration.Context = fragmentcache.ContextKey("context:v1:sha256:" + strings.Repeat("b", 64))
			case "key":
				d.Declaration.Route.Key = "native-full /plans"
			case "selector":
				d.Declaration.Route.Selector = f.Assets[0].Spec.canonicalRequest
			case "surface":
				d.Declaration.Route.Surface.Target = "foreign"
			case "renderer":
				d.Declaration.Route.Renderer.ID = "foreign"
			case "url":
				d.Artifact.Path = "/foreign/selection.json"
			case "catalog":
				d.catalogInput = f.Assets[0].Spec.InputFingerprint
			}
			reject(d)
		})
	}
	if called {
		t.Fatal("invalid metadata reached placement callback")
	}
	wrong := f.Context
	wrong.Snapshot.Commit = strings.Repeat("b", 40)
	if _, e := p.PrepareSharedHostedSelectionDeclaration(t.Context(), wrong, projection, selection); e == nil {
		t.Fatal("foreign context announced")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := p.PrepareSharedHostedSelectionDeclaration(ctx, f.Context, projection, selection); !errors.Is(e, context.Canceled) {
		t.Fatal("lost selection cancellation", e)
	}
	if _, e := p.PrepareSharedHostedDynamicInputBinding(ctx, f.Context, projection, declaration, unit.Spec); !errors.Is(e, context.Canceled) {
		t.Fatal("lost binding cancellation", e)
	}
	for _, base := range []string{"/bad/../prefix/", "https://foreign/", "/dynamic/?bad/"} {
		if _, e := p.PrepareSharedHostedDynamicSelections(t.Context(), f.Context, nil, SharedHostedOptions{BasePath: base}); e == nil {
			t.Fatal("bad base admitted", base)
		}
	}
	for _, r := range []SurfaceRequest{ComparisonSurfaceRequest("/api/code", ComparisonArgs{Cursor: "later", Limit: 1}), CoverageSurfaceRequest("/api/coverage", CoverageArgs{Cursor: "later", Limit: 1}), ProductSectionRequest("urn:change-saga:app:feature:demo"), nativeAnchorRequest("later--detail")} {
		s, e := CaptureSharedHostedSelection(r)
		if e != nil {
			t.Fatal(e)
		}
		d, e := p.PrepareSharedHostedSelectionDeclaration(t.Context(), f.Context, projection, s)
		if e != nil {
			t.Fatal(e)
		}
		if d.Declaration.Route.ExpectedInput != "" {
			t.Fatal("unacquired native selector invented input")
		}
	}
	// Namespace words inside an otherwise valid view prefix are ordinary path
	// segments; metadata placement must never rewrite that prefix.
	nested, e := p.PrepareSharedHostedDynamicSelections(t.Context(), f.Context, nil, SharedHostedOptions{BasePath: "/bindings/routes/selections/"})
	if e != nil {
		t.Fatal(e)
	}
	nestedSelection, e := p.PrepareSharedHostedSelectionDeclaration(t.Context(), f.Context, nested, selection)
	if e != nil {
		t.Fatal(e)
	}
	if nestedSelection.Artifact.Path != sharedHostedMetadataRoot(nested.Requests.Config)+"/selections/"+staticDocumentHash([]byte(nestedSelection.Declaration.Route.Key))+".json" {
		t.Fatal("metadata namespace rewrote valid base prefix")
	}

	unsupported := ComparisonSurfaceRequest("/plans", ComparisonArgs{})
	s, e := CaptureSharedHostedSelection(unsupported)
	if e == nil {
		if _, e = p.PrepareSharedHostedSelectionDeclaration(t.Context(), f.Context, projection, s); e == nil {
			t.Fatal("foreign native family admitted")
		}
	}
	for _, r := range projection.Requests.Config.Hosted.Admission {
		if !reflect.DeepEqual(r.QueryNames, append([]string{}, staticQueryNames(r.Pattern)...)) {
			t.Fatal("query policy differs from native authority")
		}
	}
}

func TestSharedHostedDynamicPublicationStagesAndContainers(t *testing.T) {
	f := newSharedHostedFixture(t)
	p := SurfacePreparer{}
	projection, err := p.PrepareSharedHostedDynamicSelections(t.Context(), f.Context, nil, SharedHostedOptions{BasePath: "/dynamic/", ObjectBasePath: "/raw/"})
	if err != nil {
		t.Fatal(err)
	}
	units := append(append([]SharedHostedUnit{}, f.Pages["/plans"]...), f.Assets...)
	declarations := []SharedHostedSelectionProjection{}
	bindings := []SharedHostedInputBindingProjection{}
	for _, unit := range units {
		selection, e := CaptureSharedHostedSelection(unit.Spec.SurfaceRequest)
		if e != nil {
			t.Fatal(e)
		}
		declaration, e := p.PrepareSharedHostedSelectionDeclaration(t.Context(), f.Context, projection, selection)
		if e != nil {
			t.Fatal(e)
		}
		binding, e := p.PrepareSharedHostedDynamicInputBinding(t.Context(), f.Context, projection, declaration, unit.Spec)
		if e != nil {
			t.Fatal(e)
		}
		declarations = append(declarations, declaration)
		bindings = append(bindings, binding)
	}
	request, _ := NativeStaticRequest(units[0].Spec.SurfaceRequest)
	options := SharedHostedReadyOptions{Units: units, Declarations: declarations, Bindings: bindings}
	ready, err := p.PrepareSharedHostedReady(t.Context(), f.Context, projection, request, options)
	if err != nil {
		t.Fatal(err)
	}
	var receipt SharedHostedReadyReceipt
	if err = json.Unmarshal(ready.Receipt.Result.Body, &receipt); err != nil {
		t.Fatal(err)
	}
	for _, unit := range units {
		logical, _ := NativeStaticRequest(unit.Spec.SurfaceRequest)
		key, _ := logical.Key()
		var entry *StaticRequestEntry
		for i := range receipt.Entries {
			if receipt.Entries[i].Key == key {
				entry = &receipt.Entries[i]
				break
			}
		}
		if entry == nil || !reflect.DeepEqual(entry.Descriptor, *unit.Result.descriptor) || entry.ExpectedInput != unit.Spec.InputFingerprint || entry.Response.Status != unit.Result.Status || entry.Response.MediaType != unit.Result.MediaType {
			t.Fatal("native descriptor/key/status/media changed")
		}
		found := false
		for _, a := range ready.Objects {
			if a.Path == entry.ObjectURL {
				found = true
				if !bytes.Equal(a.Result.Body, unit.Result.Body) || a.Result.OutputDigest != unit.Result.OutputDigest {
					t.Fatal("native raw body/output changed")
				}
				if unit.Result.Asset == nil {
					if a.Result.MediaType != "application/octet-stream" || a.Result.descriptor.Surface == unit.Result.descriptor.Surface {
						t.Fatal("native HTML lacks separately owned inert container receipt")
					}
				} else if a.Result.MediaType != unit.Result.MediaType {
					t.Fatal("native asset MIME changed")
				}
			}
		}
		if !found {
			t.Fatal("native object omitted")
		}
	}
	mapper := func(path string) (string, error) { return strings.TrimPrefix(path, "/"), nil }
	// A failing declaration must stop before binding, body, ready or entry.
	publication, err := NewSharedHostedPublication(f.Context, projection, ready, mapper)
	if err != nil {
		t.Fatal(err)
	}
	client := newHostedPublishClient()
	client.failKey = "team" + declarations[0].Artifact.Path
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	shared := fragmentcache.SharedOptions{UploadBucket: "test-bucket", UploadPrefix: "team"}
	if e := publication.Publish(ctx, shared, client); !errors.Is(e, fragmentcache.ErrSharedPublishRemote) {
		t.Fatal("declaration failure did not propagate", e)
	}
	for _, a := range append(append([]StaticRequestArtifact{}, ready.InputBindings...), append(ready.Objects, ready.Receipt)...) {
		if _, ok := client.objects["team"+a.Path]; ok {
			t.Fatal("published dependent object before declaration")
		}
	}
	client.failKey = ""
	if e := publication.Publish(ctx, shared, client); e != nil {
		t.Fatal(e)
	}
	positions := map[string]int{}
	for i, k := range client.puts {
		positions[k] = i
	}
	for i, d := range declarations {
		if positions["team"+d.Artifact.Path] >= positions["team"+bindings[i].Artifact.Path] {
			t.Fatal("binding preceded declaration")
		}
	}
	for _, a := range ready.Objects {
		if positions["team"+a.Path] >= positions["team"+ready.Receipt.Path] {
			t.Fatal("ready preceded raw object")
		}
	}
	if positions["team"+ready.Receipt.Path] >= positions["team"+ready.Entry.Path] {
		t.Fatal("entry preceded readiness")
	}
	changed := units[0].Spec
	foreign := newSharedHostedFixtureTitle(t, "Different native facts")
	changed = foreign.Pages["/plans"][0].Spec
	changedBinding, e := p.PrepareSharedHostedDynamicInputBinding(t.Context(), f.Context, projection, declarations[0], changed)
	if e != nil {
		t.Fatal(e)
	}
	changedPublication, e := NewSharedHostedInputBindingPublication(f.Context, projection, declarations[0], changedBinding, mapper)
	if e != nil {
		t.Fatal(e)
	}
	if e = changedPublication.Publish(ctx, shared, client); !errors.Is(e, fragmentcache.ErrSharedPublishConflict) {
		t.Fatal("changed native facts replaced old-context binding", e)
	}
	if !bytes.Equal(client.objects["team"+bindings[0].Artifact.Path].body, bindings[0].Artifact.Result.Body) {
		t.Fatal("old binding overwritten")
	}
	// Published bytes are detached before even the placement callback runs.
	selectionBody := bytes.Clone(declarations[0].Artifact.Result.Body)
	detached, e := NewSharedHostedSelectionPublication(f.Context, projection, declarations[0], func(path string) (string, error) { declarations[0].Artifact.Result.Body[0] ^= 1; return mapper(path) })
	declarations[0].Artifact.Result.Body = bytes.Clone(selectionBody)
	if e != nil {
		t.Fatal(e)
	}
	clean := newHostedPublishClient()
	if e = detached.Publish(ctx, shared, clean); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(clean.objects["team"+declarations[0].Artifact.Path].body, selectionBody) {
		t.Fatal("placement callback edited detached metadata")
	}
}

func TestSharedHostedDynamicActualNativeCursor(t *testing.T) {
	fixture, _, producer := comparisonFixture(t)
	firstSpec, first := comparisonPrepared(t, producer, "/api/file-diff", ComparisonArgs{File: "queue.go", Limit: 1})
	initial, err := CaptureSharedHostedSelection(firstSpec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	captured := surfaceContext("")
	captured.Snapshot = fragmentcache.SnapshotIdentity{Kind: fragmentcache.CommittedSnapshot, Commit: fixture.head}
	p := SurfacePreparer{}
	projection, err := p.PrepareSharedHostedDynamicSelections(t.Context(), captured, []SharedHostedSelection{initial}, SharedHostedOptions{BasePath: "/cursor/", ObjectBasePath: "/raw/"})
	if err != nil {
		t.Fatal(err)
	}
	bootstrap := bytes.Clone(projection.Requests.Initializer.Result.Body)
	needs, err := producer.DiscoverReadDependencies(t.Context(), firstSpec, first.Body)
	if err != nil {
		t.Fatal(err)
	}
	var late SurfaceRequest
	for _, need := range needs {
		if args, ok := need.CanonicalArgs.(ComparisonArgs); ok && args.Cursor != "" {
			late = need
			break
		}
	}
	if late.CanonicalArgs == nil {
		t.Fatal("native Describe did not discover an actual continuation")
	}
	selection, err := CaptureSharedHostedSelection(late)
	if err != nil {
		t.Fatal(err)
	}
	declaration, err := p.PrepareSharedHostedSelectionDeclaration(t.Context(), captured, projection, selection)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range projection.Requests.Config.Hosted.Routes {
		if ref.Key == declaration.Declaration.Route.Key {
			t.Fatal("continuation was already in frozen bootstrap")
		}
	}
	spec, result := comparisonPrepared(t, producer, late.LogicalPath, late.CanonicalArgs.(ComparisonArgs))
	binding, err := p.PrepareSharedHostedDynamicInputBinding(t.Context(), captured, projection, declaration, spec)
	if err != nil {
		t.Fatal(err)
	}
	ready, err := p.PrepareSharedHostedReady(t.Context(), captured, projection, declaration.Declaration.Route.Request, SharedHostedReadyOptions{Units: []SharedHostedUnit{{spec, result}}, Declarations: []SharedHostedSelectionProjection{declaration}, Bindings: []SharedHostedInputBindingProjection{binding}})
	if err != nil {
		t.Fatal(err)
	}
	var receipt SharedHostedReadyReceipt
	if err = json.Unmarshal(ready.Receipt.Result.Body, &receipt); err != nil {
		t.Fatal(err)
	}
	entry := receipt.Entries[0]
	if entry.Key != declaration.Declaration.Route.Key || entry.ExpectedInput != spec.InputFingerprint || !reflect.DeepEqual(entry.Descriptor, *result.descriptor) || entry.Response.Status != 200 || entry.Response.MediaType != "text/html; charset=utf-8" || !reflect.DeepEqual(entry.Response.Headers, result.Headers) {
		t.Fatal("continuation native body/envelope identity changed")
	}
	if len(result.Headers) < 3 {
		t.Fatal("native continuation pagination metadata missing")
	}
	if len(ready.Objects) != 1 || !bytes.Equal(ready.Objects[0].Result.Body, result.Body) || ready.Objects[0].Result.MediaType != "application/octet-stream" {
		t.Fatal("continuation raw container changed native bytes or exposed HTML")
	}
	if !bytes.Equal(bootstrap, projection.Requests.Initializer.Result.Body) {
		t.Fatal("late continuation changed bootstrap")
	}
}

func TestSharedHostedDynamicMetadataBoundsPreserveFinite(t *testing.T) {
	// The ordinary native asset/body/package still exists. Only advertising an
	// oversized v3 metadata record is forbidden; finite v1 keeps its old limit.
	body := []byte("<!doctype html><main>" + strings.Repeat("x", int(fragmentcache.MaxSharedRecordBytes)*3/4) + "</main>")
	raw, spec := staticDocumentAssetAt(t, "read.html", "/f/story/read.html", "text/html; charset=utf-8", body)
	inputs := spec.OwnedInputs.(AssetSurfaceInputs)
	inventory := &AssetInventory{Assets: []CapturedAsset{{Request: spec.SurfaceRequest, Inputs: inputs, ResourceURL: inputs.ResourceURL}}}
	captured := surfaceContext("")
	captured.Snapshot = fragmentcache.SnapshotIdentity{Kind: fragmentcache.CommittedSnapshot, Commit: strings.Repeat("c", 40)}
	p := SurfacePreparer{}
	const base = "/metadata/"
	packages, err := p.PrepareStaticPackages(t.Context(), inventory, []PrepareResult{raw}, StaticPackageOptions{BasePath: base})
	if err != nil {
		t.Fatal(err)
	}
	request, err := NativeStaticRequest(spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	finite, err := p.PrepareSharedHosted(t.Context(), captured, []SurfaceSpec{spec}, base)
	if err != nil {
		t.Fatal(err)
	}
	options := SharedHostedReadyOptions{Units: []SharedHostedUnit{{spec, raw}}, Packages: &packages}
	old, err := p.PrepareSharedHostedReady(t.Context(), captured, finite, request, options)
	if err != nil {
		t.Fatal("finite behavior changed", err)
	}
	if int64(len(old.Receipt.Result.Body)) <= fragmentcache.MaxSharedRecordBytes {
		t.Fatal("fixture did not exceed v3 metadata limit")
	}
	dynamic, err := p.PrepareSharedHostedDynamicSelections(t.Context(), captured, nil, SharedHostedOptions{BasePath: base})
	if err != nil {
		t.Fatal(err)
	}
	selection, err := CaptureSharedHostedSelection(spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	declaration, err := p.PrepareSharedHostedSelectionDeclaration(t.Context(), captured, dynamic, selection)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := p.PrepareSharedHostedDynamicInputBinding(t.Context(), captured, dynamic, declaration, spec)
	if err != nil {
		t.Fatal(err)
	}
	options.Declarations = []SharedHostedSelectionProjection{declaration}
	options.Bindings = []SharedHostedInputBindingProjection{binding}
	ready, err := p.PrepareSharedHostedReady(t.Context(), captured, dynamic, request, options)
	if err == nil || !strings.Contains(err.Error(), "metadata record limit") || ready.binding != "" {
		t.Fatal("oversized v3 metadata advertised", err)
	}
	large, err := CaptureSharedHostedSelection(NarrativeSurfaceRequest("urn:change-saga:app:feature:" + strings.Repeat("x", int(fragmentcache.MaxSharedRecordBytes))))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.PrepareSharedHostedDynamicSelections(t.Context(), captured, []SharedHostedSelection{large}, SharedHostedOptions{BasePath: base}); err == nil || !strings.Contains(err.Error(), "metadata record limit") {
		t.Fatal("oversized bootstrap metadata accepted", err)
	}
	if _, err = p.PrepareSharedHostedSelectionDeclaration(t.Context(), captured, dynamic, large); err == nil || !strings.Contains(err.Error(), "metadata record limit") {
		t.Fatal("oversized native selection metadata accepted", err)
	}
	if !bytes.Equal(raw.Body, body) || raw.OutputDigest != fragmentcache.DigestOutput(body) {
		t.Fatal("metadata limit changed native bytes")
	}
}
