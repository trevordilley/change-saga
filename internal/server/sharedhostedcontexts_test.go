package server

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func TestSharedHostedExplicitObjectNamespaceValidation(t *testing.T) {
	manifest, _, options := staticRequestFixture(t)
	options.ObjectBasePath = "/hosted/project/objects/"
	options.ObjectURL = func(d fragmentcache.Descriptor) (string, error) {
		return options.ObjectBasePath + strings.TrimPrefix(string(d.Output), "sha256:") + ".bin", nil
	}
	projection, err := (SurfacePreparer{}).PrepareStaticRequests(t.Context(), manifest, options)
	if err != nil {
		t.Fatal(err)
	}
	if projection.Config.ObjectBasePath != options.ObjectBasePath {
		t.Fatal("explicit namespace lost")
	}
	for _, entry := range projection.Config.Entries {
		if !strings.HasPrefix(entry.ObjectURL, options.ObjectBasePath) {
			t.Fatal("object was forced under view base")
		}
	}
	invalid := SurfacePreparer{Cache: narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		t.Fatal("invalid object namespace reached lookup")
		return fragmentcache.Fragment{}, false
	})}
	for _, namespace := range []string{"relative/", "https://example.test/objects/", "//objects/", "/objects/../bad/", "/objects//bad/", "/objects", "/"} {
		broken := options
		broken.ObjectBasePath = namespace
		if _, err = invalid.PrepareStaticRequests(t.Context(), manifest, broken); err == nil {
			t.Fatal("unsafe namespace accepted", namespace)
		}
	}
	broken := options
	broken.ObjectBasePath = options.BasePath + staticNavigationNamespace
	if _, err = invalid.PrepareStaticRequests(t.Context(), manifest, broken); err == nil {
		t.Fatal("object namespace can occupy trusted bootstrap")
	}
	broken = options
	broken.ObjectURL = func(fragmentcache.Descriptor) (string, error) { return options.BasePath + "objects/elsewhere.bin", nil }
	if _, err = invalid.PrepareStaticRequests(t.Context(), manifest, broken); err == nil {
		t.Fatal("explicit object root did not constrain placements")
	}
	// Omission retains the original finite output/config shape and placement rule.
	original, _, defaults := staticRequestFixture(t)
	finite, err := (SurfacePreparer{}).PrepareStaticRequests(t.Context(), original, defaults)
	if err != nil {
		t.Fatal(err)
	}
	if finite.Config.ObjectBasePath != "" || bytes.Contains(finite.Initializer.Result.Body, []byte(`"object_base_path"`)) {
		t.Fatal("default finite config changed")
	}
}

type hostedContextCase struct{ Base, Launcher, Context, Title, Receipt string }
type hostedContextFixture struct {
	A, B                         hostedContextCase
	ObjectBase                   string
	Initial, Final               map[string]staticRequestFile
	ReusedObjects, RawObjectPuts int
	LazyObject                   string
}

func sharedHostedContextFixture(t *testing.T) hostedContextFixture {
	t.Helper()
	a := newSharedHostedFixtureTitle(t, "Read the whole Plan")
	b := newSharedHostedFixtureTitle(t, "Second captured context Plan")
	b.Context.Snapshot.Commit = strings.Repeat("b", 40)
	if err := os.RemoveAll(a.Root); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(b.Root); err != nil {
		t.Fatal(err)
	}
	const objects = "/hosted/project/objects/"
	options := fragmentcache.SharedOptions{UploadBucket: "test-bucket", UploadPrefix: "team"}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	client := newHostedPublishClient()
	mapKey := func(value string) (string, error) { return strings.TrimPrefix(value, "/"), nil }
	files := func() map[string]staticRequestFile {
		out := map[string]staticRequestFile{}
		for key, object := range client.objects {
			out["/"+strings.TrimPrefix(key, "team/")] = staticRequestFile{Body: bytes.Clone(object.body), MediaType: object.media}
		}
		return out
	}
	build := func(f sharedHostedFixture, title string) (hostedContextCase, SharedHostedReady) {
		key, err := f.Context.Key()
		if err != nil {
			t.Fatal(err)
		}
		base := "/hosted/project/views/" + string(key)[strings.LastIndex(string(key), ":")+1:] + "/"
		p := SurfacePreparer{}
		projection, err := p.PrepareSharedHostedWithOptions(t.Context(), f.Context, f.Specs, SharedHostedOptions{BasePath: base, ObjectBasePath: objects})
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"/plans", "/plans/work"} {
			for _, r := range f.ready(t, p, projection, path) {
				publication, e := NewSharedHostedPublication(f.Context, projection, r, mapKey)
				if e != nil {
					t.Fatal(e)
				}
				if e = publication.Publish(ctx, options, client); e != nil {
					t.Fatal(e)
				}
			}
		}
		request, err := NativeStaticRequest(f.Lazy.Spec.SurfaceRequest)
		if err != nil {
			t.Fatal(err)
		}
		lazy, err := p.PrepareSharedHostedReady(t.Context(), f.Context, projection, request, SharedHostedReadyOptions{Units: []SharedHostedUnit{f.Lazy}})
		if err != nil {
			t.Fatal(err)
		}
		publication, err := NewSharedHostedPublication(f.Context, projection, lazy, mapKey)
		if err != nil {
			t.Fatal(err)
		}
		if err = publication.Publish(ctx, options, client); err != nil {
			t.Fatal(err)
		}
		var receipt string
		for _, ref := range projection.Requests.Config.Hosted.Routes {
			if ref.Key == "native-full /plans/work" {
				receipt = ref.ReceiptURL
			}
		}
		return hostedContextCase{base, projection.Navigation.Launcher.Path, string(key), title, receipt}, lazy
	}
	ca, lazyA := build(a, "Read the whole Plan")
	initial := files()
	oldEntry := bytes.Clone(initial[ca.Base+"plans/work/index.html"].Body)
	cb, lazyB := build(b, "Second captured context Plan")
	final := files()
	if ca.Context == cb.Context || ca.Base == cb.Base {
		t.Fatal("fixture did not capture two distinct contexts")
	}
	if !bytes.Equal(final[ca.Base+"plans/work/index.html"].Body, oldEntry) {
		t.Fatal("publishing B replaced A entry")
	}
	if lazyA.Objects[0].Path != lazyB.Objects[0].Path || lazyA.Objects[0].Result.OutputDigest != lazyB.Objects[0].Result.OutputDigest {
		t.Fatal("unchanged native body acquired per-context placement")
	}
	count := 0
	shared := map[string]int{}
	for _, key := range client.puts {
		path := "/" + strings.TrimPrefix(key, "team/")
		if strings.HasPrefix(path, objects) {
			count++
			shared[path]++
		}
	}
	for path, puts := range shared {
		if puts != 1 {
			t.Fatal("immutable raw object uploaded again", path, puts)
		}
	}
	reused := 0
	var ra, rb SharedHostedReadyReceipt
	if err := json.Unmarshal(final[ca.Receipt].Body, &ra); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(final[cb.Receipt].Body, &rb); err != nil {
		t.Fatal(err)
	}
	for _, ea := range ra.Entries {
		for _, eb := range rb.Entries {
			if ea.Request.Representation == RepresentationAsset && ea.ExpectedInput == eb.ExpectedInput && ea.Descriptor.Output == eb.Descriptor.Output {
				reused++
				if ea.ObjectURL != eb.ObjectURL {
					t.Fatal("same native object requires per-context copies")
				}
				if shared[ea.ObjectURL] != 1 {
					t.Fatal("shared raw object publication count", ea.ObjectURL)
				}
			}
		}
	}
	if reused == 0 {
		t.Fatal("fixture has no unchanged native assets")
	}
	return hostedContextFixture{ca, cb, objects, initial, final, reused, count, lazyA.Objects[0].Path}
}
func TestSharedHostedTwoContextsReuseRawObjects(t *testing.T) {
	f := sharedHostedContextFixture(t)
	t.Logf("two contexts, %d reused native asset receipts; %d raw object PUTs total; shared lazy object %s", f.ReusedObjects, f.RawObjectPuts, f.LazyObject)
}
func TestSharedHostedTwoContextStaticOriginBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set installed Playwright package.json")
	}
	fixture := sharedHostedContextFixture(t)
	output := os.Getenv("SHARED_HOSTED_CONTEXT_BROWSER_OUTPUT")
	if output == "" {
		output = t.TempDir()
	}
	if err := os.MkdirAll(output, 0700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(output, "fixture.json")
	if err = os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "node", "sharedhostedcontexts_probe.mjs", input, output)
	cmd.Env = os.Environ()
	body, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("two-context browser: %v\n%s", err, body)
	}
	t.Log(string(body))
}
