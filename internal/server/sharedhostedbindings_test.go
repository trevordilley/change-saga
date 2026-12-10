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

type sharedHostedUnavailableOwner struct {
	SurfaceProducer
	unavailable       bool
	failed, succeeded int
}

func (p *sharedHostedUnavailableOwner) DescribeSurface(ctx context.Context, view CapturedViewContext, r SurfaceRequest) (SurfaceSpec, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	if p.unavailable {
		p.failed++
		return SurfaceSpec{}, errors.New("declared native owner is temporarily unavailable")
	}
	spec, err := p.SurfaceProducer.DescribeSurface(ctx, view, r)
	if err == nil {
		p.succeeded++
	}
	return spec, err
}
func hostedDeclarations(t *testing.T, requests []SurfaceRequest) []SharedHostedSelection {
	t.Helper()
	out := []SharedHostedSelection{}
	for _, r := range requests {
		s, e := CaptureSharedHostedSelection(r)
		if e != nil {
			t.Fatal(e)
		}
		out = append(out, s)
	}
	return out
}
func hostedInputBindings(t *testing.T, p SurfacePreparer, c fragmentcache.SnapshotContext, projection SharedHostedProjection, units []SharedHostedUnit) []SharedHostedInputBindingProjection {
	t.Helper()
	out := []SharedHostedInputBindingProjection{}
	for _, unit := range units {
		binding, e := p.PrepareSharedHostedInputBinding(t.Context(), c, projection, unit.Spec)
		if e != nil {
			t.Fatal(e)
		}
		out = append(out, binding)
	}
	return out
}

func TestSharedHostedDeclaredInputBindingValidation(t *testing.T) {
	f := newSharedHostedFixtureCapture(t, "Read the whole Plan", true)
	if len(f.Pages["/plans/work"]) != 0 {
		t.Fatal("held owner was already described")
	}
	selections := hostedDeclarations(t, f.Requests)
	p := SurfacePreparer{}
	projection, err := p.PrepareSharedHostedSelections(t.Context(), f.Context, selections, SharedHostedOptions{BasePath: "/hosted/declared/", ObjectBasePath: "/hosted/objects/"})
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range projection.Requests.Config.Hosted.Routes {
		if ref.ExpectedInput != "" || ref.BindingURL == "" {
			t.Fatal("declaration invented an input fingerprint")
		}
	}
	unit := f.Pages["/plans"][0]
	binding, err := p.PrepareSharedHostedInputBinding(t.Context(), f.Context, projection, unit.Spec)
	if err != nil {
		t.Fatal(err)
	}
	if binding.Binding.ExpectedInput != unit.Spec.InputFingerprint {
		t.Fatal("binding changed normal owning input")
	}
	request, _ := NativeStaticRequest(unit.Spec.SurfaceRequest)
	units := append(append([]SharedHostedUnit{}, f.Pages["/plans"]...), f.Assets...)
	bindings := hostedInputBindings(t, p, f.Context, projection, units)
	if _, err = p.PrepareSharedHostedReady(t.Context(), f.Context, projection, request, SharedHostedReadyOptions{Units: units}); err == nil {
		t.Fatal("unbound input was advertised ready")
	}
	ready, err := p.PrepareSharedHostedReady(t.Context(), f.Context, projection, request, SharedHostedReadyOptions{Units: units, Bindings: bindings})
	if err != nil {
		t.Fatal(err)
	}
	if len(ready.InputBindings) != len(units) {
		t.Fatal("mandatory input-binding closure missing")
	}
	invalid := p
	invalid.Cache = narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		t.Fatal("invalid declaration/binding reached cache")
		return fragmentcache.Fragment{}, false
	})
	for _, name := range []string{"context", "selector", "renderer", "input", "body", "catalog"} {
		t.Run(name, func(t *testing.T) {
			b := bindings[0]
			switch name {
			case "context":
				b.Binding.Context = fragmentcache.ContextKey("context:v1:sha256:" + strings.Repeat("b", 64))
			case "selector":
				b.Binding.Selector = f.Assets[0].Spec.canonicalRequest
			case "renderer":
				b.Binding.Renderer.ID = "foreign"
			case "input":
				b.Binding.ExpectedInput = f.Assets[0].Spec.InputFingerprint
			case "body":
				b.Artifact.Result.Body = append(bytes.Clone(b.Artifact.Result.Body), ' ')
			case "catalog":
				b.catalogInput = f.Assets[0].Spec.InputFingerprint
			}
			bad := append([]SharedHostedInputBindingProjection{}, bindings...)
			bad[0] = b
			if _, e := invalid.PrepareSharedHostedReady(t.Context(), f.Context, projection, request, SharedHostedReadyOptions{Units: units, Bindings: bad}); e == nil {
				t.Fatal("foreign/edited input binding accepted")
			}
		})
	}
	wrong := f.Context
	wrong.Snapshot.Commit = strings.Repeat("b", 40)
	if _, err = invalid.PrepareSharedHostedInputBinding(t.Context(), wrong, projection, unit.Spec); err == nil {
		t.Fatal("foreign context bound")
	}
	spec := unit.Spec
	spec.InputFingerprint = f.Assets[0].Spec.InputFingerprint
	if _, err = invalid.PrepareSharedHostedInputBinding(t.Context(), f.Context, projection, spec); err == nil {
		t.Fatal("foreign input fingerprint bound")
	}
	spec = unit.Spec
	spec.Renderer.ID = "foreign"
	if _, err = invalid.PrepareSharedHostedInputBinding(t.Context(), f.Context, projection, spec); err == nil {
		t.Fatal("foreign renderer bound")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = p.PrepareSharedHostedInputBinding(ctx, f.Context, projection, unit.Spec); !errors.Is(err, context.Canceled) {
		t.Fatal("binding cancellation lost", err)
	}
	live := PageShellRequest(PlanPageRequest(PlanPageArgs{Plan: "work"}), RepresentationFull, PageLiveReadOnly)
	if _, err = CaptureSharedHostedSelection(live); err == nil {
		t.Fatal("live shell declared for hosted context")
	}
	edited := selections[0]
	edited.record = append(bytes.Clone(edited.record), ' ')
	if _, err = invalid.PrepareSharedHostedSelections(t.Context(), f.Context, []SharedHostedSelection{edited}, SharedHostedOptions{BasePath: "/"}); err == nil {
		t.Fatal("edited declaration reached projection")
	}
}

type hostedBindingFixture struct {
	Base, Launcher, Context, InitialURL, HeldBinding, HeldReceipt string
	Initial, Bound, Final                                         map[string]staticRequestFile
	FailedDescribes, SuccessfulDescribes                          int
	BootstrapUnchanged                                            bool
	Config                                                        StaticRequestConfig
}

func sharedHostedBindingFixture(t *testing.T) hostedBindingFixture {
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
	projection, err := p.PrepareSharedHostedSelections(t.Context(), f.Context, hostedDeclarations(t, f.Requests), SharedHostedOptions{BasePath: base, ObjectBasePath: "/hosted/recovery/objects/"})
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
	publish := func(units []SharedHostedUnit, target StaticRequest) SharedHostedReady {
		bindings := hostedInputBindings(t, p, f.Context, projection, units)
		for _, unit := range units {
			persist(unit.Result)
		}
		ready, e := p.PrepareSharedHostedReady(t.Context(), f.Context, projection, target, SharedHostedReadyOptions{Units: units, Bindings: bindings})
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
	snapshot := func() map[string]staticRequestFile {
		out := map[string]staticRequestFile{}
		for k, o := range client.objects {
			out["/"+strings.TrimPrefix(k, "team/")] = staticRequestFile{Body: bytes.Clone(o.body), MediaType: o.media}
		}
		return out
	}
	initial := snapshot()
	var heldBinding, heldReceipt string
	for _, ref := range projection.Requests.Config.Hosted.Routes {
		if ref.Key == "native-hx-replacement-shell /plans/work" {
			heldBinding, heldReceipt = ref.BindingURL, ref.ReceiptURL
		}
	}
	if _, ok := initial[heldBinding]; ok {
		t.Fatal("failed Describe advertised binding")
	}
	if _, ok := initial[heldReceipt]; ok {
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
	lateBindings := hostedInputBindings(t, p, f.Context, projection, lateUnits)
	for _, b := range lateBindings {
		persist(b.Artifact.Result)
		record, e := fragmentcache.NewSharedPublishRecord(strings.TrimPrefix(b.Artifact.Path, "/"), b.Artifact.Result.MediaType, b.Artifact.Result.Body)
		if e != nil {
			t.Fatal(e)
		}
		if e = record.Publish(ctx, options, client); e != nil {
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
	return hostedBindingFixture{base, projection.Navigation.Launcher.Path, string(key), base + "plans", heldBinding, heldReceipt, initial, bound, final, owner.failed, owner.succeeded, unchanged, projection.Requests.Config}
}
func TestSharedHostedDeclaredOwnerReconcilesWithoutBootstrapChange(t *testing.T) {
	f := sharedHostedBindingFixture(t)
	if f.FailedDescribes != 3 || f.SuccessfulDescribes != 3 || !f.BootstrapUnchanged {
		t.Fatal("initial native failure/reconciliation not exercised")
	}
	t.Log("same declared context/bootstrap recovered after three failed native Describe calls")
}
func TestSharedHostedDeclaredOwnerOriginalLinkBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set installed Playwright package.json")
	}
	f := sharedHostedBindingFixture(t)
	output := os.Getenv("SHARED_HOSTED_BINDING_BROWSER_OUTPUT")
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
	cmd := exec.CommandContext(t.Context(), "node", "sharedhostedbindings_probe.mjs", input, output)
	cmd.Env = os.Environ()
	log, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("binding browser: %v\n%s", err, log)
	}
	t.Log(string(log))
}

func TestSharedHostedDeclaredBindingRejectsDifferentOwnedInput(t *testing.T) {
	a := newSharedHostedFixture(t)
	b := newSharedHostedFixtureTitle(t, "Other captured facts")
	p := SurfacePreparer{}
	projection, err := p.PrepareSharedHostedSelections(t.Context(), a.Context, hostedDeclarations(t, a.Requests), SharedHostedOptions{BasePath: "/declared/"})
	if err != nil {
		t.Fatal(err)
	}
	units := append(append([]SharedHostedUnit{}, a.Pages["/plans"]...), a.Assets...)
	bindings := hostedInputBindings(t, p, a.Context, projection, units)
	first := a.Pages["/plans"][0]
	foreign := b.Pages["/plans"][0]
	if first.Spec.InputFingerprint == foreign.Spec.InputFingerprint {
		t.Fatal("fixture lacks distinct owned inputs")
	}
	wrong := append([]SharedHostedUnit{}, units...)
	wrong[0] = foreign
	request, _ := NativeStaticRequest(first.Spec.SurfaceRequest)
	if _, err = p.PrepareSharedHostedReady(t.Context(), a.Context, projection, request, SharedHostedReadyOptions{Units: wrong, Bindings: bindings}); err == nil {
		t.Fatal("different owned input bypassed exact binding")
	}
	// Even a caller attempting to reuse an old context for changed facts cannot
	// replace its already-published binding. Such facts need a new context.
	old, err := p.PrepareSharedHostedInputBinding(t.Context(), a.Context, projection, first.Spec)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := p.PrepareSharedHostedInputBinding(t.Context(), a.Context, projection, foreign.Spec)
	if err != nil {
		t.Fatal(err)
	}
	client := newHostedPublishClient()
	options := fragmentcache.SharedOptions{UploadBucket: "test-bucket", UploadPrefix: "team"}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	publish := func(binding SharedHostedInputBindingProjection) error {
		r, e := fragmentcache.NewSharedPublishRecord(strings.TrimPrefix(binding.Artifact.Path, "/"), binding.Artifact.Result.MediaType, binding.Artifact.Result.Body)
		if e != nil {
			return e
		}
		return r.Publish(ctx, options, client)
	}
	if err = publish(old); err != nil {
		t.Fatal(err)
	}
	if err = publish(changed); !errors.Is(err, fragmentcache.ErrSharedPublishConflict) {
		t.Fatal("immutable input binding drift accepted", err)
	}
	if !bytes.Equal(client.objects["team"+old.Artifact.Path].body, old.Artifact.Result.Body) {
		t.Fatal("original input binding was overwritten")
	}
}
