package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func fragmentWrapperFixture(t *testing.T, media, file, body string) (SnapshotSelection, string, string) {
	t.Helper()
	doc, _, dir := narrativeInputFixture(t)
	writeServerJSON(t, filepath.Join(dir, "fragment.json"), map[string]any{"version": 2, "id": "story", "title": "Owned visual", "media_type": media, "entrypoint": file})
	writeServerFile(t, filepath.Join(dir, file), body)
	writeServerFile(t, filepath.Join(dir, "___landmarks/mark.landmark/landmark.json"), `{"version":2,"id":"mark","label":"Marked region","selector":{"type":"region","x":0.1,"y":0.2,"width":0.3,"height":0.4}}`)
	if media == "text/html" {
		writeServerFile(t, filepath.Join(dir, "___landmarks/mark.landmark/landmark.json"), `{"version":2,"id":"mark","label":"Marked element","selector":{"type":"element","element_id":"mark"},"hotspot":{"x":0.1,"y":0.2,"width":0.3,"height":0.4}}`)
	} else if !strings.HasPrefix(media, "image/") {
		if e := os.RemoveAll(filepath.Join(dir, "___landmarks")); e != nil {
			t.Fatal(e)
		}
	}
	repo := filepath.Dir(doc.Root)
	serverGit(t, repo, "init", "-q", "-b", "main")
	serverGit(t, repo, "config", "user.name", "Wrapper test")
	serverGit(t, repo, "config", "user.email", "wrapper@example.test")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "selected wrappers")
	return SnapshotSelection{SagaRoot: doc.Root, SagaRevision: strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD")), Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/app.git"}}, repo, saga.FragmentTarget("capture", "story")
}
func captureWrapperFixture(t *testing.T, selection SnapshotSelection) (*FragmentWrapperDataset, CapturedViewContext) {
	t.Helper()
	var d *FragmentWrapperDataset
	var view CapturedViewContext
	e := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		view = s.View
		assets, e := CaptureAssetInventory(ctx, s)
		if e != nil {
			return e
		}
		d, e = CaptureSelectedFragmentWrappers(ctx, s, assets)
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	return d, view
}
func nativeWrapper(t *testing.T, root, target string) *httptest.ResponseRecorder {
	t.Helper()
	native := httptest.NewRecorder()
	newMux(&app{root: root, sourceDir: filepath.Dir(root), template: serverTemplate(t)}).ServeHTTP(native, httptest.NewRequest(http.MethodGet, "/api/fragment?target="+url.QueryEscape(target), nil))
	return native
}
func TestFragmentWrapperNativeMediaOwnershipAndReopen(t *testing.T) {
	cases := []struct{ media, file, body string }{
		{"image/svg+xml", "drawing.svg", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 200"><rect id="box" width="40" height="30"/></svg>`},
		{"text/html", "page.html", `<!doctype html><style>p{color:var(--text)}</style><p id="mark">Owned HTML</p>`},
		{"image/png", "drawing.png", "native raster bytes"},
	}
	for _, c := range cases {
		t.Run(c.media, func(t *testing.T) {
			selection, repo, target := fragmentWrapperFixture(t, c.media, c.file, c.body)
			native := nativeWrapper(t, selection.SagaRoot, target)
			if native.Code != 200 {
				t.Fatalf("native failed: %d %s", native.Code, native.Body.String())
			}
			d, view := captureWrapperFixture(t, selection)
			producer := d.Producer()
			projects := 0
			producer.project = func(i fragmentWrapperInputs) (*fragmentView, error) { projects++; return projectFragmentWrapper(i) }
			renders, discovers := 0, 0
			counted := directoryCountingProducer{SurfaceProducer: producer, renders: &renders, discoveries: &discovers}
			cacheRoot := t.TempDir()
			store, e := fragmentcache.Open(cacheRoot, view.Owner)
			if e != nil {
				t.Fatal(e)
			}
			p := SurfacePreparer{Producer: counted, Store: store}
			spec, e := p.DescribeSurface(context.Background(), view, FragmentWrapperRequest(target))
			if e != nil {
				t.Fatal(e)
			}
			// Caller-owned metadata cannot mutate captured specs or the detached dataset.
			detached, e := d.AssetInventory()
			if e != nil {
				t.Fatal(e)
			}
			if len(detached.Assets) == 0 {
				t.Fatal("required actual asset inputs were lost")
			}
			for n := range detached.Assets {
				detached.Assets[n].Inputs.Bytes = []byte("mutation")
			}
			if e = os.RemoveAll(repo); e != nil {
				t.Fatal(e)
			}
			ready, e := p.PrepareSurface(context.Background(), spec)
			if e != nil {
				t.Fatal(e)
			}
			if ready.Status != native.Code || ready.MediaType != native.Header().Get("Content-Type") || !bytes.Equal(ready.Body, native.Body.Bytes()) || len(ready.Headers) != 1 || ready.Headers[0].Value != native.Header().Get("Cache-Control") {
				t.Fatalf("native wrapper parity lost: %v\n%s\n%s", ready.Headers, ready.Body, native.Body.String())
			}
			if e = validateImmutablePage(context.Background(), ready.Body); e != nil {
				t.Fatalf("native fragment read-only control contract: %v", e)
			}
			if len(ready.Dependencies) == 0 || projects != 1 {
				t.Fatal("wrapper did not project once with actual typed dependencies")
			}
			contextKey, e := view.Snapshot.Key()
			if e != nil {
				t.Fatal(e)
			}
			if _, e = p.EnsurePersist(context.Background(), contextKey, ready); e != nil {
				t.Fatal(e)
			}
			reopened, e := fragmentcache.Open(cacheRoot, view.Owner)
			if e != nil {
				t.Fatal(e)
			}
			producer.project = func(fragmentWrapperInputs) (*fragmentView, error) {
				t.Fatal("hit invoked native projection")
				return nil, nil
			}
			counted.SurfaceProducer = producer
			hitPreparer := SurfacePreparer{Producer: counted, Cache: reopened}
			again, e := hitPreparer.DescribeSurface(context.Background(), view, FragmentWrapperRequest(target))
			if e != nil {
				t.Fatal(e)
			}
			hit, e := hitPreparer.PrepareSurface(context.Background(), again)
			if e != nil {
				t.Fatal(e)
			}
			if renders != 1 || discovers != 2 || !bytes.Equal(hit.Body, ready.Body) || !reflect.DeepEqual(hit.Dependencies, ready.Dependencies) || !reflect.DeepEqual(hit.Headers, ready.Headers) {
				t.Fatal("same original-owner store reopen failed")
			}
			owned, e := d.AssetInventory()
			if e != nil {
				t.Fatal(e)
			}
			assetProducer := AssetSurfaceProducer{Inventory: owned}
			for _, read := range hit.Dependencies {
				if read.Kind != SurfaceAsset {
					continue
				}
				assetSpec, e := assetProducer.DescribeSurface(context.Background(), view, read)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = (SurfacePreparer{Producer: assetProducer}).PrepareSurface(context.Background(), assetSpec); e != nil {
					t.Fatal(e)
				}
			}
			// Missing selections and ordinary prose are never aliased into this family.
			if _, e = producer.DescribeSurface(context.Background(), view, FragmentWrapperRequest("urn:change-saga:capture:fragment:missing")); e == nil {
				t.Fatal("missing wrapper accepted")
			}
			requests, e := d.RequestsForNeeds([]ProductFragmentWrapperNeed{{Target: target, MediaType: c.media}})
			if e != nil || len(requests) != 1 {
				t.Fatal("actual typed wrapper needs unresolved", e)
			}
			if _, e = d.RequestsForNeeds([]ProductFragmentWrapperNeed{{Target: target, MediaType: "other"}}); e == nil {
				t.Fatal("media mismatch accepted")
			}
		})
	}
}

func TestFragmentWrapperInputKeysAndRequestRefusal(t *testing.T) {
	selection, _, target := fragmentWrapperFixture(t, "image/svg+xml", "drawing.svg", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100"></svg>`)
	d, view := captureWrapperFixture(t, selection)
	p := d.Producer()
	spec, e := p.DescribeSurface(context.Background(), view, FragmentWrapperRequest(target))
	if e != nil {
		t.Fatal(e)
	}
	changes := map[string]func(*fragmentWrapperInputs){
		"body":     func(i *fragmentWrapperInputs) { i.Body = append(i.Body, ' ') },
		"title":    func(i *fragmentWrapperInputs) { i.Fragment.Title += " changed" },
		"notes":    func(i *fragmentWrapperInputs) { i.Notes = []byte(`{"version":1}`) },
		"has code": func(i *fragmentWrapperInputs) { i.HasCode = true },
		"landmark": func(i *fragmentWrapperInputs) { i.Landmarks[0].Landmark.Label += " changed" },
		"hotspot":  func(i *fragmentWrapperInputs) { i.Landmarks[0].Landmark.Selector.X += .01 },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(spec.OwnedInputs)
			var i fragmentWrapperInputs
			if e = json.Unmarshal(raw, &i); e != nil {
				t.Fatal(e)
			}
			change(&i)
			changed, e := NewSurfaceSpec(spec.SurfaceRequest, i, spec.Renderer, nil)
			if e != nil || changed.InputFingerprint == spec.InputFingerprint {
				t.Fatal("consumed inputs absent from key", e)
			}
		})
	}
	other := view
	other.Owner.SagaRoot = "/gone/elsewhere"
	other.OriginalSagaRepository = "/gone"
	other.SourceCommit = "another commit"
	unchanged, e := p.DescribeSurface(context.Background(), other, FragmentWrapperRequest(target))
	if e != nil || unchanged.InputFingerprint != spec.InputFingerprint {
		t.Fatal("unconsumed roots/context changed key", e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = p.DescribeSurface(ctx, view, FragmentWrapperRequest(target)); !errors.Is(e, context.Canceled) {
		t.Fatal("cancellation ignored", e)
	}
	if _, e = p.RenderSurface(ctx, spec); !errors.Is(e, context.Canceled) {
		t.Fatal("render cancellation ignored", e)
	}
	for _, bad := range []SurfaceRequest{NarrativeSurfaceRequest(target), {Kind: SurfaceFragmentWrapper, Representation: RepresentationFull, LogicalPath: "/api/fragment", CanonicalArgs: FragmentWrapperArgs{Target: target}}, {Kind: SurfaceFragmentWrapper, Representation: RepresentationCore, LogicalPath: "/api/fragment", CanonicalArgs: FragmentWrapperArgs{Target: "bad"}}} {
		if _, e = p.DescribeSurface(context.Background(), view, bad); e == nil {
			t.Fatal("unsupported request accepted")
		}
	}
}

func TestFragmentWrapperCaptureRejectsMissingReceiptsDriftAndCancellation(t *testing.T) {
	selection, _, target := fragmentWrapperFixture(t, "image/svg+xml", "drawing.svg", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100"></svg>`)
	e := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		assets, e := CaptureAssetInventory(ctx, s)
		if e != nil {
			return e
		}
		if _, e = CaptureSelectedFragmentWrappers(ctx, s, nil); e == nil {
			return errors.New("missing receipts accepted")
		}
		var selectedAsset int
		for n, a := range assets.Assets {
			if a.Request.CanonicalArgs.(AssetArgs).Package == target && a.Request.CanonicalArgs.(AssetArgs).File == "drawing.svg" {
				selectedAsset = n
				break
			}
		}
		original := assets.Assets[selectedAsset]
		assets.Assets[selectedAsset].ResourceURL = ""
		if _, e = CaptureSelectedFragmentWrappers(ctx, s, assets); e == nil {
			return errors.New("invented resource URL accepted")
		}
		assets.Assets[selectedAsset] = original
		assets.Assets[selectedAsset].Inputs.Bytes = []byte("drifted asset receipt")
		if _, e = CaptureSelectedFragmentWrappers(ctx, s, assets); e == nil {
			return errors.New("mismatched asset bytes accepted")
		}
		assets.Assets[selectedAsset] = original
		// Saga identity remains bound; unconsumed source attributes do not.
		bad := s
		bad.View.Snapshot.SagaID = "different-saga"
		if _, e = CaptureSelectedFragmentWrappers(ctx, bad, assets); e == nil {
			return errors.New("mismatched Saga selection accepted")
		}
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if _, e = CaptureSelectedFragmentWrappers(canceled, s, assets); !errors.Is(e, context.Canceled) {
			return errors.New("capture cancellation ignored")
		}
		assets.Assets = assets.Assets[:0]
		if _, e = CaptureSelectedFragmentWrappers(ctx, s, assets); e == nil {
			return errors.New("missing required selection accepted")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}

func TestFragmentWrapperUnrelatedCommitReuseAndChangedBytes(t *testing.T) {
	selection, repo, target := fragmentWrapperFixture(t, "image/svg+xml", "drawing.svg", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100"><path fill="red"/></svg>`)
	capture := func() SurfaceSpec {
		d, view := captureWrapperFixture(t, selection)
		s, e := d.Producer().DescribeSurface(context.Background(), view, FragmentWrapperRequest(target))
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	first := capture()
	writeServerFile(t, filepath.Join(repo, "unrelated.txt"), "unrelated new source")
	writeServerFile(t, filepath.Join(selection.SagaRoot, "___features/core.feature/story.fragment/unused.css"), "an unconsumed sibling asset")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "unrelated source")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	second := capture()
	if second.InputFingerprint != first.InputFingerprint {
		t.Fatal("unrelated source commit invalidated wrapper")
	}
	doc, v, e := saga.LoadNarrative(selection.SagaRoot)
	if e != nil || !v.Valid {
		t.Fatal(e)
	}
	f := findFragmentByTarget(doc, target)
	writeServerFile(t, filepath.Join(f.Directory, f.Entrypoint), `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100"><path fill="tan"/></svg>`)
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "changed consumed bytes")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	third := capture()
	if third.InputFingerprint == first.InputFingerprint {
		t.Fatal("equal-length consumed bytes failed to invalidate wrapper")
	}
}

func TestFragmentWrapperOwnedVisualChecksAndInputDriftRefuseDescriptors(t *testing.T) {
	selection, _, target := fragmentWrapperFixture(t, "image/svg+xml", "drawing.svg", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100"></svg>`)
	d, view := captureWrapperFixture(t, selection)
	p := d.Producer()
	spec, e := p.DescribeSurface(context.Background(), view, FragmentWrapperRequest(target))
	if e != nil {
		t.Fatal(e)
	}
	// These owned expected checks use the accepted native visual type and asset
	// producer request. They cannot become an unkeyed post-capture callback.
	i := spec.OwnedInputs.(fragmentWrapperInputs)
	visual := requirements.InventoryVisualInputs{Target: "urn:change-saga:capture:component:box", Revision: "saved", Kind: "component", ID: "box", Visual: requirements.Visual{Path: "visual.svg", MediaType: "image/svg+xml", Digest: coderef.DigestBytes([]byte("expected"))}, Bytes: []byte("different")}
	request := InventoryVisualRequest(visual)
	args := request.CanonicalArgs.(AssetArgs)
	i.Assets = append(i.Assets, fragmentWrapperAsset{Kind: request.Kind, Path: request.LogicalPath, Args: args, Inputs: AssetSurfaceInputs{MediaType: "image/svg+xml", Class: AssetActive, Provenance: AssetInventoryVisual, InventoryVisual: &visual}})
	reads, e := i.reads()
	if e != nil {
		t.Fatal(e)
	}
	checked, e := NewSurfaceSpec(spec.SurfaceRequest, i, spec.Renderer, reads)
	if e != nil {
		t.Fatal(e)
	}
	if checked.InputFingerprint == spec.InputFingerprint {
		t.Fatal("expected check omitted from parent fingerprint")
	}
	result, e := (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), checked)
	if e == nil || result.descriptor != nil {
		t.Fatal("mismatched native visual produced descriptor")
	}
	altered := spec.OwnedInputs.(fragmentWrapperInputs)
	altered.Body = append(altered.Body, ' ')
	spec.OwnedInputs = altered
	result, e = (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), spec)
	if e == nil || result.descriptor != nil {
		t.Fatal("post-description input drift produced descriptor")
	}
}

func TestFragmentWrapperConcurrentDetachedDescribeAndRender(t *testing.T) {
	selection, repo, target := fragmentWrapperFixture(t, "image/svg+xml", "drawing.svg", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100"></svg>`)
	d, view := captureWrapperFixture(t, selection)
	if e := os.RemoveAll(repo); e != nil {
		t.Fatal(e)
	}
	p := d.Producer()
	spec, e := p.DescribeSurface(context.Background(), view, FragmentWrapperRequest(target))
	if e != nil {
		t.Fatal(e)
	}
	expected, e := (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), spec)
	if e != nil {
		t.Fatal(e)
	}
	failures := make(chan error, 4)
	var tasks sync.WaitGroup
	for n := 0; n < 4; n++ {
		tasks.Add(1)
		go func() {
			defer tasks.Done()
			spec, e := p.DescribeSurface(context.Background(), view, FragmentWrapperRequest(target))
			if e != nil {
				failures <- e
				return
			}
			result, e := (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), spec)
			if e != nil {
				failures <- e
				return
			}
			if !bytes.Equal(result.Body, expected.Body) {
				failures <- errors.New("concurrent detached native output changed")
			}
		}()
	}
	tasks.Wait()
	close(failures)
	for e := range failures {
		t.Error(e)
	}
}

func TestFragmentWrapperNativeCallerReadsAndFailures(t *testing.T) {
	selection, _, target := fragmentWrapperFixture(t, "image/png", "drawing.png", "native raster bytes")
	d, view := captureWrapperFixture(t, selection)
	p := d.Producer()
	calls := 0
	peer := HistorySurfaceRequest(target)
	p.CaptureReads = func(ctx context.Context, v CapturedViewContext, a FragmentWrapperArgs) ([]SurfaceRequest, error) {
		calls++
		if v.SourceCommit != view.SourceCommit || a.Target != target {
			t.Fatal("caller-read selection/context changed")
		}
		return []SurfaceRequest{peer}, ctx.Err()
	}
	spec, e := p.DescribeSurface(context.Background(), view, FragmentWrapperRequest(target))
	if e != nil || calls != 1 {
		t.Fatal("native caller read not captured", e)
	}
	found := false
	wanted, _ := peer.canonical()
	for _, read := range spec.Dependencies {
		actual, _ := read.canonical()
		if bytes.Equal(actual, wanted) {
			found = true
		}
	}
	if !found {
		t.Fatal("accepted typed caller read dropped")
	}
	p.CaptureReads = func(context.Context, CapturedViewContext, FragmentWrapperArgs) ([]SurfaceRequest, error) {
		return nil, errors.New("required peer unavailable")
	}
	if _, e = p.DescribeSurface(context.Background(), view, FragmentWrapperRequest(target)); e == nil {
		t.Fatal("required caller error hidden")
	}
}

func TestFragmentWrapperLeavesOrdinaryNarrativeIdentityAndRendering(t *testing.T) {
	selection, _, target := fragmentWrapperFixture(t, "text/markdown", "body.md", "# Owned prose {#owned}\n\nOrdinary body.\n")
	e := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		doc, v, e := saga.LoadNarrative(s.SagaRoot)
		if e != nil || !v.Valid {
			return fmt.Errorf("ordinary fixture invalid: %v", e)
		}
		p := NarrativeSurfaceProducer{Document: doc, Template: serverTemplate(t)}
		before, e := p.DescribeSurface(ctx, s.View, NarrativeSurfaceRequest(target))
		if e != nil {
			return e
		}
		first, e := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, before)
		if e != nil {
			return e
		}
		assets, e := CaptureAssetInventory(ctx, s)
		if e != nil {
			return e
		}
		d, e := CaptureSelectedFragmentWrappers(ctx, s, assets)
		if e != nil {
			return e
		}
		count := 0
		if e = d.Producer().EnumerateReadSurfaces(ctx, s.View, func(CatalogSurface) error { count++; return nil }); e != nil {
			return e
		}
		if count != 0 {
			return errors.New("ordinary prose appeared in wrapper catalog")
		}
		if _, e = d.Producer().DescribeSurface(ctx, s.View, FragmentWrapperRequest(target)); e == nil {
			return errors.New("ordinary prose accepted as wrapper")
		}
		after, e := p.DescribeSurface(ctx, s.View, NarrativeSurfaceRequest(target))
		if e != nil {
			return e
		}
		second, e := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, after)
		if e != nil {
			return e
		}
		if before.InputFingerprint != after.InputFingerprint || before.Surface != after.Surface || before.Renderer != after.Renderer || !bytes.Equal(first.Body, second.Body) {
			return errors.New("ordinary native identity/rendering changed")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}

func TestFragmentWrapperNativeTemplateFailureAndUnknownSelection(t *testing.T) {
	selection, _, target := fragmentWrapperFixture(t, "image/png", "drawing.png", "native raster bytes")
	bad := template.Must(template.New("failure").Funcs(template.FuncMap{"fail": func() (string, error) { return "", errors.New("template failed") }}).Parse(`{{define "fragment"}}discard this partial{{fail}}{{end}}`))
	native := httptest.NewRecorder()
	newMux(&app{root: selection.SagaRoot, sourceDir: filepath.Dir(selection.SagaRoot), template: bad}).ServeHTTP(native, httptest.NewRequest(http.MethodGet, "/api/fragment?target="+url.QueryEscape(target), nil))
	d, view := captureWrapperFixture(t, selection)
	p := d.Producer()
	p.Template = bad
	spec, e := p.DescribeSurface(context.Background(), view, FragmentWrapperRequest(target))
	if e != nil {
		t.Fatal(e)
	}
	failed, e := (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), spec)
	if e == nil || failed.descriptor != nil || failed.Status != native.Code || failed.MediaType != native.Header().Get("Content-Type") || !bytes.Equal(failed.Body, native.Body.Bytes()) {
		t.Fatalf("native render error distinction lost: %v %d %d %s", e, failed.Status, native.Code, failed.Body)
	}
	for _, header := range failed.Headers {
		if native.Header().Get(string(header.Name)) != header.Value {
			t.Fatal("native failure header lost", header)
		}
	}
	unknown := "urn:change-saga:capture:fragment:missing"
	native = nativeWrapper(t, selection.SagaRoot, unknown)
	_, e = p.DescribeSurface(context.Background(), view, FragmentWrapperRequest(unknown))
	var selectionError *selectionError
	if !errors.As(e, &selectionError) || selectionError.status != native.Code || selectionError.Error()+"\n" != native.Body.String() {
		t.Fatal("native unknown fragment distinction lost", e, native.Code)
	}
}
