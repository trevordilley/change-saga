package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

type hostedNativeExpected struct {
	Request StaticRequest `json:"request"`
	Body    string        `json:"body"`
	Status  int           `json:"status"`
	Media   string        `json:"media"`
	Headers http.Header   `json:"headers"`
}
type hostedNativeOutcomeFixture struct {
	Files              map[string]staticRequestFile
	Scripts            []string
	Expected           []hostedNativeExpected
	Redirects          []StaticRecordRedirect
	OutcomePaths       []string
	Base               string
	Context            fragmentcache.ContextKey
	BootstrapUnchanged bool
}

func hostedNativeOutcomesFixture(t *testing.T) hostedNativeOutcomeFixture {
	t.Helper()
	root, repo := technicalFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	technicalPreparedEssay(t, root)
	writeServerFile(t, filepath.Join(serverFeatureDir(root), "alpha.chapter", "chapter.json"), `{"version":2,"id":"alpha","title":"Alpha"}`)
	writeServerFile(t, filepath.Join(serverFeatureDir(root), "alpha.chapter", "detail.md"), "Native anchor detail.\n")
	commitServerDocumentation(t, root)
	fixture := hostedNativeOutcomeFixture{Files: map[string]staticRequestFile{}, Base: "/native/"}
	err := ReadSelectedSnapshot(t.Context(), technicalPreparedSelection(root), func(ctx context.Context, selected SelectedSnapshot) error {
		document, v, e := saga.LoadNarrative(selected.SagaRoot)
		if e != nil || !v.Valid {
			t.Fatalf("native document %v %v", e, v)
		}
		store, e := fragmentcache.Open(t.TempDir(), selected.View.Owner)
		if e != nil {
			return e
		}
		p := SurfacePreparer{Store: store}
		projection, e := p.PrepareSharedHostedDynamicSelections(ctx, selected.View.Snapshot, nil, SharedHostedOptions{BasePath: fixture.Base})
		if e != nil {
			return e
		}
		fixture.Context = projection.Context
		original := projection.Requests.Initializer.Result.Body
		client := newHostedPublishClient()
		options := fragmentcache.SharedOptions{UploadBucket: "test-bucket", UploadPrefix: "native"}
		mapper := func(path string) (string, error) { return strings.TrimPrefix(path, "/"), nil }
		persist := func(artifacts []StaticRequestArtifact) error {
			for _, a := range artifacts {
				if _, e := p.EnsurePersist(ctx, projection.Context, a.Result); e != nil {
					return e
				}
			}
			return nil
		}
		if e = persist(projection.Artifacts()); e != nil {
			return e
		}
		boot, e := NewSharedHostedBootstrapPublication(selected.View.Snapshot, projection, mapper)
		if e != nil {
			return e
		}
		if e = boot.Publish(ctx, options, client); e != nil {
			return e
		}
		fixture.Scripts = []string{projection.Provider.Path, projection.Requests.Initializer.Path, projection.Requests.Bootstrap.Path}
		native := newMux(&app{root: selected.SagaRoot, sourceDir: selected.SourceRoot, template: serverTemplate(t)})
		history := NewSelectedHistorySurfaceProducer(selected, document, serverTemplate(t), nil)
		spec, e := describeStaticNative(ctx, selected.View, history, ChangeSurfaceRequest())
		if e != nil {
			return e
		}
		selection, e := CaptureSharedHostedSelection(spec.SurfaceRequest)
		if e != nil {
			return e
		}
		declaration, e := p.PrepareSharedHostedSelectionDeclaration(ctx, selected.View.Snapshot, projection, selection)
		if e != nil {
			return e
		}
		if e = persist(declaration.Artifacts()); e != nil {
			return e
		}
		pub, e := NewSharedHostedSelectionPublication(selected.View.Snapshot, projection, declaration, mapper)
		if e != nil {
			return e
		}
		if e = pub.Publish(ctx, options, client); e != nil {
			return e
		}
		absence, e := CaptureSharedHostedObservingAbsence(ctx, selected, spec)
		if e != nil {
			return e
		}
		anchors, e := CaptureSharedHostedAnchorIndex(ctx, selected, document)
		if e != nil {
			return e
		}
		observations := []SharedHostedNativeObservation{absence, anchors}
		index, _ := CaptureStaticAnchorIndex(document)
		if len(index.Entries) == 0 {
			t.Fatal("no actual native anchors")
		}
		requests := []StaticRequest{{Path: "/api/change", Representation: RepresentationAsync}}
		queries := []string{"", "unknown-native-anchor", index.Entries[0].Anchor, index.Entries[len(index.Entries)-1].Anchor + "--heading--footnote"}
		fragmentFound := false
		for _, entry := range index.Entries {
			if entry.Fragment != "" {
				queries = append(queries, entry.Anchor, entry.Anchor+"--heading--footnote")
				fragmentFound = true
				break
			}
		}
		if !fragmentFound {
			t.Fatal("fixture lacks native fragment location")
		}
		for _, anchor := range queries {
			requests = append(requests, StaticRequest{Path: "/api/locate", Representation: RepresentationJSON, Query: url.Values{"anchor": {anchor}}})
		}

		for _, r := range requests {
			req := httptest.NewRequest("GET", r.Path+"?"+r.Query.Encode(), nil)
			response := httptest.NewRecorder()
			native.ServeHTTP(response, req)
			fixture.Expected = append(fixture.Expected, hostedNativeExpected{r, response.Body.String(), response.Code, response.Header().Get("Content-Type"), response.Header()})
		}
		aliases := []string{recordLinkPrefix + url.PathEscape("urn:change-saga:"+document.Manifest.ID+":feature:"+document.Features[0].ID), "/chapters/alpha"}
		for _, path := range aliases {
			observation, e := CaptureSharedHostedRecordRedirect(ctx, selected, document, path)
			if e != nil {
				return e
			}
			out, _ := observation.read()
			fixture.Redirects = append(fixture.Redirects, *out.Redirect)
			for _, variant := range out.Redirect.Responses {
				req := httptest.NewRequest("GET", path, nil)
				if variant.Representation == RepresentationHX {
					req.Header.Set("HX-Request", "true")
				}
				if variant.HXBoosted {
					req.Header.Set("HX-Boosted", "true")
				}
				response := httptest.NewRecorder()
				native.ServeHTTP(response, req)
				if response.Code != variant.Status || response.Header().Get("Location") != variant.Location || response.Header().Get("HX-Redirect") != variant.HXRedirect {
					t.Fatalf("actual newMux redirect mismatch %+v: %d %v", variant, response.Code, response.Header())
				}
			}
			observations = append(observations, observation)
		}
		if _, e = CaptureSharedHostedRecordRedirect(ctx, selected, document, "/chapters/missing"); e == nil {
			t.Fatal("missing alias captured")
		}
		wrong := selected
		wrong.View.Snapshot.Comparison.Kind = fragmentcache.CommittedComparison
		if _, e = CaptureSharedHostedObservingAbsence(ctx, wrong, spec); e == nil {
			t.Fatal("non-observing selection captured")
		}
		if _, e = CaptureSharedHostedObservingAbsence(ctx, selected, SurfaceSpec{}); e == nil {
			t.Fatal("pre-key failure captured")
		}
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if _, e = CaptureSharedHostedAnchorIndex(canceled, selected, document); !errors.Is(e, context.Canceled) {
			t.Fatal("canceled observation", e)
		}
		if _, e = CaptureSharedHostedRecordRedirect(canceled, selected, document, aliases[0]); !errors.Is(e, context.Canceled) {
			t.Fatal("canceled alias", e)
		}
		for _, observation := range observations {
			out, e := p.PrepareSharedHostedNativeOutcome(ctx, selected.View.Snapshot, projection, observation)
			if e != nil {
				return e
			}
			if int64(len(out.Artifact.Result.Body)) > fragmentcache.MaxSharedRecordBytes {
				t.Fatal("unbounded record")
			}
			if e = persist(out.Artifacts()); e != nil {
				return e
			}
			if out.Outcome.Kind == "redirect" {
				if out.Entry == nil || len(out.Artifacts()) != 2 {
					t.Fatal("native alias has metadata but no direct entry")
				}
				bad := out
				entry := *out.Entry
				entry.Result.Body = append(bytes.Clone(entry.Result.Body), ' ')
				bad.Entry = &entry
				calls := 0
				if _, e = NewSharedHostedNativeOutcomePublication(selected.View.Snapshot, projection, bad, func(string) (string, error) { calls++; return "bad", nil }); e == nil || calls != 0 {
					t.Fatal("edited native alias entry reached placement")
				}
			}
			calls := 0
			bad := out
			bad.Artifact.Result.Body = append(bytes.Clone(bad.Artifact.Result.Body), ' ')
			if _, e = NewSharedHostedNativeOutcomePublication(selected.View.Snapshot, projection, bad, func(string) (string, error) { calls++; return "bad", nil }); e == nil || calls != 0 {
				t.Fatal("edited outcome reached placement callback")
			}
			bad = out
			bad.Outcome.Context = fragmentcache.ContextKey("context:v1:sha256:" + strings.Repeat("b", 64))
			if _, e = NewSharedHostedNativeOutcomePublication(selected.View.Snapshot, projection, bad, func(string) (string, error) { calls++; return "bad", nil }); e == nil || calls != 0 {
				t.Fatal("foreign outcome reached placement callback")
			}
			damaged := observation
			damaged.record = append(bytes.Clone(observation.record), ' ')
			if _, e = p.PrepareSharedHostedNativeOutcome(ctx, selected.View.Snapshot, projection, damaged); e == nil {
				t.Fatal("edited observation admitted")
			}
			if _, e = p.PrepareSharedHostedNativeOutcome(canceled, selected.View.Snapshot, projection, observation); !errors.Is(e, context.Canceled) {
				t.Fatal("canceled prepare", e)
			}
			publication, e := NewSharedHostedNativeOutcomePublication(selected.View.Snapshot, projection, out, mapper)
			if e != nil {
				return e
			}
			if e = publication.Publish(ctx, options, client); e != nil {
				return e
			}
			if out.Entry != nil {
				entryKey := "native/" + strings.TrimPrefix(out.Entry.Path, "/")
				if !bytes.Equal(client.objects[entryKey].body, out.Entry.Result.Body) {
					t.Fatal("native alias direct entry was not published")
				}
				if len(client.puts) < 2 || client.puts[len(client.puts)-2] != "native/"+strings.TrimPrefix(out.Artifact.Path, "/") || client.puts[len(client.puts)-1] != entryKey {
					t.Fatal("native alias entry preceded its native redirect metadata")
				}
			}
			fixture.OutcomePaths = append(fixture.OutcomePaths, out.Artifact.Path)
		}
		if _, ok := store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); ok {
			t.Fatal("absence acquired native descriptor")
		}
		fixture.BootstrapUnchanged = bytes.Equal(original, projection.Requests.Initializer.Result.Body)
		for key, file := range client.objects {
			fixture.Files["/"+strings.TrimPrefix(key, "native/")] = staticRequestFile{Body: bytes.Clone(file.body), MediaType: file.media}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return fixture
}
func TestSharedHostedNativeOutcomesOwnedPublication(t *testing.T) {
	f := hostedNativeOutcomesFixture(t)
	if !f.BootstrapUnchanged || len(f.OutcomePaths) != 4 || len(f.Redirects) != 2 {
		t.Fatal("native outcomes incomplete")
	}
	for _, path := range f.OutcomePaths {
		if !strings.HasPrefix(path, "/native/_saga/shared-hosted/"+string(f.Context)[len(string(f.Context))-64:]+"/outcomes/") {
			t.Fatal("context placement", path)
		}
	}
}
func TestSharedHostedPendingFullEntry(t *testing.T) {
	f := newSharedHostedFixture(t)
	p := SurfacePreparer{}
	projection, e := p.PrepareSharedHostedDynamicSelections(t.Context(), f.Context, nil, SharedHostedOptions{BasePath: "/pending/"})
	if e != nil {
		t.Fatal(e)
	}
	units := append(append([]SharedHostedUnit{}, f.Pages["/plans/work"]...), f.Assets...)
	declarations := []SharedHostedSelectionProjection{}
	bindings := []SharedHostedInputBindingProjection{}
	var full SharedHostedSelectionProjection
	for _, unit := range units {
		selection, e := CaptureSharedHostedSelection(unit.Spec.SurfaceRequest)
		if e != nil {
			t.Fatal(e)
		}
		declaration, e := p.PrepareSharedHostedSelectionDeclaration(t.Context(), f.Context, projection, selection)
		if e != nil {
			t.Fatal(e)
		}
		if (declaration.Entry != nil) != (unit.Spec.Representation == RepresentationFull) {
			t.Fatal("incorrect pending entry representation")
		}
		if declaration.Entry != nil {
			full = declaration
		}
		binding, e := p.PrepareSharedHostedDynamicInputBinding(t.Context(), f.Context, projection, declaration, unit.Spec)
		if e != nil {
			t.Fatal(e)
		}
		declarations = append(declarations, declaration)
		bindings = append(bindings, binding)
	}
	if full.Entry == nil {
		t.Fatal("missing pending Full entry")
	}
	request := full.Declaration.Route.Request
	ready, e := p.PrepareSharedHostedReady(t.Context(), f.Context, projection, request, SharedHostedReadyOptions{Units: units, Declarations: declarations, Bindings: bindings})
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(ready.Entry, full.Entry) {
		t.Fatal("pending/future Ready entry is not byte/descriptor identical")
	}
	client := newHostedPublishClient()
	options := fragmentcache.SharedOptions{UploadBucket: "test-bucket", UploadPrefix: "team"}
	mapper := func(path string) (string, error) { return strings.TrimPrefix(path, "/"), nil }
	pub, e := NewSharedHostedSelectionPublication(f.Context, projection, full, mapper)
	if e != nil {
		t.Fatal(e)
	}
	if e = pub.Publish(t.Context(), options, client); e != nil {
		t.Fatal(e)
	}
	if len(client.objects) != len(projection.Artifacts())+2 {
		t.Fatal("pending entry absent")
	}
	if _, ok := client.objects["team/"+strings.TrimPrefix(full.Entry.Path, "/")]; !ok {
		t.Fatal("direct pending entry missing")
	}
	if _, ok := client.objects["team/"+strings.TrimPrefix(full.Declaration.Route.ReceiptURL, "/")]; ok {
		t.Fatal("pending declared body ready")
	}
	calls := 0
	bad := full
	copy := *full.Entry
	copy.Result.Body = append(bytes.Clone(copy.Result.Body), ' ')
	bad.Entry = &copy
	if _, e = NewSharedHostedSelectionPublication(f.Context, projection, bad, func(string) (string, error) { calls++; return "bad", nil }); e == nil || calls != 0 {
		t.Fatal("edited pending entry reached placement")
	}
	bad = full
	bad.Entry = nil
	if _, e = NewSharedHostedSelectionPublication(f.Context, projection, bad, mapper); e == nil {
		t.Fatal("unsealed missing entry admitted")
	}
	// Future Ready uses the same immutable object key/bytes; conditional publish
	// must accept it after the pending declaration already made it public.
	pub, e = NewSharedHostedPublication(f.Context, projection, ready, mapper)
	if e != nil {
		t.Fatal(e)
	}
	if e = pub.Publish(t.Context(), options, client); e != nil {
		t.Fatal(e)
	}
}
func TestSharedHostedNativeOutcomesAndPendingBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set existing Playwright package.json")
	}
	fixture := struct {
		Native  hostedNativeOutcomeFixture
		Pending hostedDynamicFixture
	}{hostedNativeOutcomesFixture(t), sharedHostedDynamicFixture(t)}
	output := os.Getenv("SHARED_HOSTED_OUTCOMES_BROWSER_OUTPUT")
	if output == "" {
		output = t.TempDir()
	}
	if e := os.MkdirAll(output, 0700); e != nil {
		t.Fatal(e)
	}
	body, e := json.Marshal(fixture)
	if e != nil {
		t.Fatal(e)
	}
	input := filepath.Join(output, "fixture.json")
	if e = os.WriteFile(input, body, 0600); e != nil {
		t.Fatal(e)
	}
	cmd := exec.CommandContext(t.Context(), "node", "sharedhostedoutcomes_probe.mjs", input, output)
	cmd.Env = os.Environ()
	log, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatalf("native outcomes browser: %v\n%s", e, log)
	}
	t.Log(string(log))
}
