package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/reviewstate"
)

func deprecationReadFixture(t *testing.T) (string, string, string, string) {
	t.Helper()
	root, repo := termSaga(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	board := diagram.Document{Version: 1, Width: 400, Height: 300, Elements: []diagram.Element{{ID: "old", Kind: "node", Shape: "rect", Label: "Old", Width: 100, Height: 100, Style: "normal"}}}
	if _, e := requirements.PublishWhiteboard(context.Background(), root, "test", "systems", "r1", "", "Systems", board); e != nil {
		t.Fatal(e)
	}
	target := "urn:change-saga:test:whiteboard:systems"
	targets := requirements.DeprecationTargets{Root: root, SagaID: "test"}
	pin, e := targets.Pin(target, "old")
	if e != nil {
		t.Fatal(e)
	}
	records, e := requirements.Load(root, "test")
	if e != nil {
		t.Fatal(e)
	}
	for _, scope := range []string{"content", "code"} {
		if _, e := requirements.AddDeprecation(root, "test", requirements.AddDeprecationInput{ID: scope, RevisionID: "r1", EventID: "active", DeprecationDefinition: requirements.DeprecationDefinition{Reason: "Move <script>unsafe</script> & café.", Scope: scope, Target: pin, Code: records.Terms[0].CurrentRevision.Code}}); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := requirements.SetDeprecationState(root, "test", requirements.SetDeprecationStateInput{Deprecation: "urn:change-saga:test:deprecation:content", ID: "withdraw", State: requirements.DeprecationWithdrawn, Reason: "Kept historical explanation"}); e != nil {
		t.Fatal(e)
	}
	head := commitServerDocumentation(t, root)
	return root, repo, head, target
}
func deprecationSelection(root, head string) SnapshotSelection {
	return SnapshotSelection{SagaRoot: root, SagaRevision: head, SourceRevision: head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/a.git"}}
}
func nativeDeprecationResponse(t *testing.T, a *app, args DeprecationReadArgs) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	a.deprecations(w, httptest.NewRequest("GET", "/api/deprecations?"+args.query().Encode(), nil))
	return w
}
func assertNativeDeprecationResponse(t *testing.T, got SurfaceResponse, w *httptest.ResponseRecorder) {
	t.Helper()
	wantHeaders := []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: w.Header().Get("Cache-Control")}}
	if got.Status != w.Code || got.MediaType != w.Header().Get("Content-Type") || !reflect.DeepEqual(got.Headers, wantHeaders) || !bytes.Equal(got.Body, w.Body.Bytes()) {
		t.Fatalf("native response mismatch\nstatus: %d/%d MIME: %s/%s headers: %+v/%+v\nwant %s\ngot %s", got.Status, w.Code, got.MediaType, w.Header().Get("Content-Type"), got.Headers, wantHeaders, w.Body.String(), got.Body)
	}
}
func TestPreparedDeprecationReadsNativeParityOwnedClosureAndStoreReopen(t *testing.T) {
	root, repo, head, target := deprecationReadFixture(t)
	digest := currentServerBoardPin(t, root, "systems")
	selections := []DeprecationReadArgs{
		{Target: target}, {Target: target, Compact: true}, {Target: target, Children: true, Compact: true, ContentDigest: digest},
		{Reference: head + ":kinds.go", Compact: true}, {Reference: head + ":kinds.go"}, {File: "kinds.go", Compact: true}, {File: "kinds.go"},
		{Reference: head + ":other.go"}, {Deprecation: "content", ContentDigest: digest}, {Deprecation: "missing"}, {Deprecation: "content", Compact: true}, {Target: "urn:change-saga:test:plan:ignored", Compact: true},
	}
	q, _ := url.ParseQuery("compact=1&target=" + url.QueryEscape(target) + "&target=second&children=1&file=&file=c%2Fd&content_digest=" + url.QueryEscape(digest))
	selections = append(selections, DeprecationReadArgsFromQuery(q))
	native := &app{root: root, sourceDir: repo, rng: gitdiff.Range{Head: head}, template: serverTemplate(t)}
	expected := map[string]*httptest.ResponseRecorder{}
	var dataset *DeprecationReadDataset
	var view CapturedViewContext
	var borrowed []string
	e := ReadSelectedSnapshot(context.Background(), deprecationSelection(root, head), func(ctx context.Context, s SelectedSnapshot) error {
		view = s.View
		borrowed = []string{s.SagaRoot, s.SourceRoot}
		doc := mustSelectedDocument(t, s.SagaRoot)
		var e error
		dataset, e = CaptureSelectedDeprecationReads(ctx, s, doc, selections)
		if e != nil {
			return e
		}
		return dataset.EnumerateReadSurfaces(ctx, s.View, func(row CatalogSurface) error {
			key, e := row.Request.canonical()
			if e != nil {
				return e
			}
			expected[string(key)] = nativeDeprecationResponse(t, native, row.Request.CanonicalArgs.(DeprecationReadArgs))
			return nil
		})
	})
	if e != nil {
		t.Fatal(e)
	}
	for _, root := range borrowed {
		if _, e := os.Stat(root); !os.IsNotExist(e) {
			t.Fatal("selected root survived cleanup", root)
		}
	}
	// Remove every original callback root before describe/render. Mutating the
	// caller's selector storage cannot alter captured definitions or links.
	if e := os.RemoveAll(repo); e != nil {
		t.Fatal(e)
	}
	selections[len(selections)-1].Query.Target[0] = "borrowed mutation"
	cacheRoot := t.TempDir()
	cache, e := fragmentcache.Open(cacheRoot, view.Owner)
	if e != nil {
		t.Fatal(e)
	}
	contextKey, e := view.Snapshot.Key()
	if e != nil {
		t.Fatal(e)
	}
	var renders atomic.Int32
	p := deprecationCountingProducer{SurfaceProducer: dataset, renders: &renders}
	preparer := SurfacePreparer{Producer: p, Cache: cache, Store: cache}
	var requests []SurfaceRequest
	if e = dataset.EnumerateReadSurfaces(context.Background(), view, func(row CatalogSurface) error { requests = append(requests, row.Request); return nil }); e != nil {
		t.Fatal(e)
	}
	for _, r := range requests {
		spec, e := preparer.DescribeSurface(context.Background(), view, r)
		if e != nil {
			t.Fatal(e)
		}
		ready, e := preparer.PrepareSurface(context.Background(), spec)
		if e != nil {
			t.Fatal(e)
		}
		key, _ := r.canonical()
		assertNativeDeprecationResponse(t, ready.SurfaceResponse, expected[string(key)])
		for _, dep := range ready.Dependencies {
			if _, e := preparer.DescribeSurface(context.Background(), view, dep); e != nil {
				t.Fatal("unowned declared detail read", e)
			}
		}
		if _, e = preparer.EnsurePersist(context.Background(), contextKey, ready); e != nil {
			t.Fatal(e)
		}
	}
	if renders.Load() != int32(len(requests)) {
		t.Fatal("first preparation did not use native projection")
	}
	reopened, e := fragmentcache.Open(cacheRoot, view.Owner)
	if e != nil {
		t.Fatal(e)
	}
	preparer.Cache = reopened
	preparer.Store = reopened
	before := renders.Load()
	for _, r := range requests {
		spec, e := preparer.DescribeSurface(context.Background(), view, r)
		if e != nil {
			t.Fatal(e)
		}
		ready, e := preparer.PrepareSurface(context.Background(), spec)
		if e != nil {
			t.Fatal(e)
		}
		key, _ := r.canonical()
		assertNativeDeprecationResponse(t, ready.SurfaceResponse, expected[string(key)])
	}
	if renders.Load() != before {
		t.Fatal("reopened normal owner store invoked native projection")
	}
}

type deprecationCountingProducer struct {
	SurfaceProducer
	renders *atomic.Int32
}

func (p deprecationCountingProducer) RenderSurface(ctx context.Context, s SurfaceSpec) (SurfaceResponse, error) {
	p.renders.Add(1)
	return p.SurfaceProducer.RenderSurface(ctx, s)
}

func TestPreparedDeprecationQueryNativeSemantics(t *testing.T) {
	cases := []struct {
		a, b  string
		equal bool
	}{
		{"compact=1&target=a&file=a+b&file=c%2Fd", "file=a%20b&file=c%2fd&target=a&compact=1", true},
		{"target=a&target=b", "target=a", true},
		{"compact=0&target=a", "target=a", true},
		{"compact=1&target=a&file=&file=x", "compact=1&target=a&file=&file=y", false},
		{"compact=1&target=a&target=b", "compact=1&target=b&target=a", false},
		{"compact=1&target=a&deprecation=ignored", "compact=1&target=a", true},
		{"compact=1&ref=exact&deprecation=x", "compact=1&ref=exact&deprecation=y", false},
		{"compact=1&target=a", "target=a", false},
		{"ref=exact&file=ignored", "ref=exact", true},
		{"compact=1&deprecation=x", "compact=1", false},
		{"compact=1&ref=exact&file=copied", "compact=1&ref=exact", false},
		{"compact=1&target=a&children=", "compact=1&target=a", false},
		{"compact=1&target=a&children=0", "compact=1&target=a", false},
		{"compact=1&target=a&children=1&children=0", "compact=1&target=a&children=1", false},
		{"compact=1&compact=0&target=a", "compact=1&target=a", true},
		{"compact=&compact=1&target=a", "target=a", true},
		{"compact=0&compact=1&target=a", "target=a", true},
		{"compact=1&ref=x&deprecation=a&deprecation=b", "compact=1&ref=x&deprecation=a", true},
		{"compact=1&target=a&content_digest=x&content_digest=y", "compact=1&target=a&content_digest=x", false},
		{"target=a&content_digest=x&content_digest=y", "target=a&content_digest=x", true},
	}
	for _, c := range cases {
		qa, _ := url.ParseQuery(c.a)
		qb, _ := url.ParseQuery(c.b)
		a, e := DeprecationReadRequest(DeprecationReadArgsFromQuery(qa)).canonical()
		if e != nil {
			t.Fatal(e)
		}
		b, e := DeprecationReadRequest(DeprecationReadArgsFromQuery(qb)).canonical()
		if e != nil {
			t.Fatal(e)
		}
		if bytes.Equal(a, b) != c.equal {
			t.Fatalf("equivalence %q / %q = %v", c.a, c.b, c.equal)
		}
	}
}

func TestPreparedDeprecationRejectsInvalidSelectionAndCancellation(t *testing.T) {
	root, _, head, target := deprecationReadFixture(t)
	e := ReadSelectedSnapshot(context.Background(), deprecationSelection(root, head), func(ctx context.Context, s SelectedSnapshot) error {
		doc := mustSelectedDocument(t, s.SagaRoot)
		for _, args := range []DeprecationReadArgs{{}, {Target: "../../../private"}, {Reference: "HEAD:kinds.go"}, {File: "../private"}, {Target: target, Children: true, ContentDigest: "sha256:" + strings.Repeat("a", 64)}} {
			if _, e := CaptureSelectedDeprecationReads(ctx, s, doc, []DeprecationReadArgs{args}); e == nil {
				return fmt.Errorf("accepted invalid or missing saved selector %+v", args)
			}
		}
		withoutResolver := s
		withoutResolver.View.CodeResolver = nil
		if d, e := CaptureSelectedDeprecationReads(ctx, withoutResolver, doc, []DeprecationReadArgs{{Reference: head + ":kinds.go", Compact: true}}); e == nil || d != nil {
			return fmt.Errorf("selected evidence fell back from missing original resolver")
		}
		cancelCtx, cancel := context.WithCancel(ctx)
		cancel()
		if _, e := CaptureSelectedDeprecationReads(cancelCtx, s, doc, []DeprecationReadArgs{{Target: target}}); e != context.Canceled {
			return fmt.Errorf("cancellation: %v", e)
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}

func TestPreparedDeprecationFingerprintConsumesNativeMetadataOnly(t *testing.T) {
	root, _, head, target := deprecationReadFixture(t)
	var dataset *DeprecationReadDataset
	e := ReadSelectedSnapshot(context.Background(), deprecationSelection(root, head), func(ctx context.Context, s SelectedSnapshot) error {
		var e error
		dataset, e = CaptureSelectedDeprecationReads(ctx, s, mustSelectedDocument(t, s.SagaRoot), []DeprecationReadArgs{{Target: target}})
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	request := DeprecationReadRequest(DeprecationReadArgs{Target: target})
	spec, e := dataset.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if e != nil {
		t.Fatal(e)
	}
	native, e := dataset.RenderSurface(context.Background(), spec)
	if e != nil {
		t.Fatal(e)
	}
	clone := func() deprecationReadInputs {
		b, e := json.Marshal(spec.OwnedInputs)
		if e != nil {
			t.Fatal(e)
		}
		var i deprecationReadInputs
		if e = json.Unmarshal(b, &i); e != nil {
			t.Fatal(e)
		}
		return i
	}
	i := clone()
	i.Facts.Records[0].Identity.RequestID = "unused identity request"
	i.Facts.Records[0].Assertions[0].Definition.RequestID = "unused revision request"
	i.Facts.Records[0].Assertions[0].Definition.Schema = "unused schema"
	i.Facts.Records[0].CurrentLifecycle.ID = "unused lifecycle ID"
	same, e := NewSurfaceSpec(request, i, spec.Renderer, spec.Dependencies)
	if e != nil {
		t.Fatal(e)
	}
	body, e := dataset.RenderSurface(context.Background(), same)
	if e != nil {
		t.Fatal(e)
	}
	if same.InputFingerprint != spec.InputFingerprint || !bytes.Equal(body.Body, native.Body) {
		t.Fatal("unused authored bookkeeping invalidated native output")
	}
	i = clone()
	i.Facts.Records[0].Assertions[0].Definition.Reason = "Changed consumed reason"
	changed, e := NewSurfaceSpec(request, i, spec.Renderer, spec.Dependencies)
	if e != nil {
		t.Fatal(e)
	}
	if changed.InputFingerprint == spec.InputFingerprint {
		t.Fatal("consumed reason did not invalidate")
	}
	// The shared preparer rehashes described expectations before a cache lookup.
	altered := spec
	altered.OwnedInputs = i
	if got, e := (SurfacePreparer{Producer: dataset}).PrepareSurface(context.Background(), altered); e == nil || got.descriptor != nil {
		t.Fatal("mutated expected inputs produced a descriptor", e)
	}
}

func TestPreparedDeprecationNativeConflictMissingStateAndTruncation(t *testing.T) {
	root, repo, _, target := deprecationReadFixture(t)
	source := filepath.Join(root, requirements.DeprecationPackagePath("code"))
	// Copy actual native current records, then use the supported legacy fixture
	// to retain simultaneous historical heads without a last-writer choice.
	for n := 0; n < 101; n++ {
		id := fmt.Sprintf("many-%03d", n)
		dest := filepath.Join(root, requirements.DeprecationPackagePath(id))
		for _, name := range []string{"deprecation.json", "current.json"} {
			b, e := os.ReadFile(filepath.Join(source, name))
			if e != nil {
				t.Fatal(e)
			}
			b = bytes.ReplaceAll(b, []byte("urn:change-saga:test:deprecation:code"), []byte("urn:change-saga:test:deprecation:"+id))
			var v map[string]any
			if e = json.Unmarshal(b, &v); e != nil {
				t.Fatal(e)
			}
			if name == "deprecation.json" {
				v["id"] = id
			}
			b, e = json.Marshal(v)
			if e != nil {
				t.Fatal(e)
			}
			writeServerFile(t, filepath.Join(dest, name), string(b))
		}
	}
	urn := "urn:change-saga:test:deprecation:code"
	legacyServerTestPackage(t, root, requirements.DeprecationPackagePath("code"), "deprecation", urn, requirements.DeprecationRevisionSchemaURL, requirements.DeprecationEventSchemaURL, 5, "r1", "active")
	path := filepath.Join(source, "revisions/r1.json")
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var revision map[string]any
	if e = json.Unmarshal(b, &revision); e != nil {
		t.Fatal(e)
	}
	revision["id"] = "r2"
	revision["parents"] = []string{urn + ":revision:r1"}
	revision["reason"] = "A competing authored scope"
	revision["scope"] = "content"
	b, e = json.Marshal(revision)
	if e != nil {
		t.Fatal(e)
	}
	writeServerFile(t, filepath.Join(source, "revisions/r2.json"), string(b))
	revision["id"] = "r3"
	revision["reason"] = "Another competing head"
	b, e = json.Marshal(revision)
	if e != nil {
		t.Fatal(e)
	}
	writeServerFile(t, filepath.Join(source, "revisions/r3.json"), string(b))
	eventPath := filepath.Join(source, "events/active.json")
	b, e = os.ReadFile(eventPath)
	if e != nil {
		t.Fatal(e)
	}
	var event map[string]any
	if e = json.Unmarshal(b, &event); e != nil {
		t.Fatal(e)
	}
	event["id"] = "withdrawn"
	event["parents"] = []string{urn + ":event:active"}
	event["state"] = "withdrawn"
	event["reason"] = "Concurrent withdrawal"
	b, e = json.Marshal(event)
	if e != nil {
		t.Fatal(e)
	}
	writeServerFile(t, filepath.Join(source, "events/withdrawn.json"), string(b))
	event["id"] = "kept"
	event["parents"] = []string{urn + ":event:withdrawn"}
	event["state"] = "active"
	b, e = json.Marshal(event)
	if e != nil {
		t.Fatal(e)
	}
	writeServerFile(t, filepath.Join(source, "events/kept.json"), string(b))
	event["id"] = "withdrawn-two"
	event["state"] = "withdrawn"
	event["parents"] = []string{urn + ":event:active"}
	b, e = json.Marshal(event)
	if e != nil {
		t.Fatal(e)
	}
	writeServerFile(t, filepath.Join(source, "events/withdrawn-two.json"), string(b))
	head := commitServerDocumentation(t, root)
	var d *DeprecationReadDataset
	args := []DeprecationReadArgs{{Target: target}, {Target: target, Compact: true}, {Deprecation: urn}}
	e = ReadSelectedSnapshot(context.Background(), deprecationSelection(root, head), func(ctx context.Context, s SelectedSnapshot) error {
		var e error
		d, e = CaptureSelectedDeprecationReads(ctx, s, mustSelectedDocument(t, s.SagaRoot), args)
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	native := &app{root: root, sourceDir: repo, template: serverTemplate(t)}
	for _, a := range args {
		spec, e := d.DescribeSurface(context.Background(), CapturedViewContext{}, DeprecationReadRequest(a))
		if e != nil {
			t.Fatal(e)
		}
		ready, e := (SurfacePreparer{Producer: d}).PrepareSurface(context.Background(), spec)
		if e != nil {
			t.Fatal(e)
		}
		assertNativeDeprecationResponse(t, ready.SurfaceResponse, nativeDeprecationResponse(t, native, a))
		if a.Deprecation != "" && !bytes.Contains(ready.Body, []byte("Deprecation has conflicting heads")) {
			t.Fatal("competing revision/lifecycle heads disappeared")
		}
		if !a.Compact && a.Target != "" && !bytes.Contains(ready.Body, []byte("Showing the first 100 annotations")) {
			t.Fatal("native truncation missing")
		}
	}
}

func TestPreparedDeprecationUsesSelectedSourceAndAttributes(t *testing.T) {
	root, repo, head, _ := deprecationReadFixture(t)
	args := DeprecationReadArgs{Reference: head + ":kinds.go", Compact: true}
	var first SurfaceSpec
	var before SurfaceResponse
	capture := func() (SurfaceSpec, SurfaceResponse, error) {
		var spec SurfaceSpec
		var response SurfaceResponse
		e := ReadSelectedSnapshot(context.Background(), deprecationSelection(root, head), func(ctx context.Context, s SelectedSnapshot) error {
			d, e := CaptureSelectedDeprecationReads(ctx, s, mustSelectedDocument(t, s.SagaRoot), []DeprecationReadArgs{args})
			if e != nil {
				return e
			}
			spec, e = d.DescribeSurface(ctx, s.View, DeprecationReadRequest(args))
			if e != nil {
				return e
			}
			response, e = d.RenderSurface(ctx, spec)
			return e
		})
		return spec, response, e
	}
	var e error
	first, before, e = capture()
	if e != nil {
		t.Fatal(e)
	}
	writeServerFile(t, filepath.Join(repo, "kinds.go"), "// later source HEAD\n"+serverKinds)
	writeServerFile(t, filepath.Join(repo, ".gitattributes"), "kinds.go -diff\n")
	serverGit(t, repo, "add", "kinds.go", ".gitattributes")
	serverGit(t, repo, "commit", "-m", "Later source and attributes")
	// Dirty/staged original attributes differ from both original HEAD and selected
	// files. The selected adapter must not use this index or rewrite it.
	writeServerFile(t, filepath.Join(repo, ".gitattributes"), "kinds.go diff=unrelated\n")
	serverGit(t, repo, "add", ".gitattributes")
	writeServerFile(t, filepath.Join(repo, ".gitattributes"), "kinds.go -diff\n*.go binary\n")
	originalStatus := serverGit(t, repo, "status", "--porcelain=v1")
	next, after, e := capture()
	if e != nil {
		t.Fatal(e)
	}
	if next.InputFingerprint != first.InputFingerprint || !bytes.Equal(before.Body, after.Body) {
		t.Fatal("moving original HEAD/index/attributes changed captured exact source")
	}
	if serverGit(t, repo, "status", "--porcelain=v1") != originalStatus {
		t.Fatal("capture changed original files/index")
	}
}

func TestPreparedDeprecationClosesActualReviewPageAndAsyncReadSeams(t *testing.T) {
	f, selection, state := reviewItemFixture(t, 40, 2, func(int) int { return 1 })
	original := mustReviewDocument(t, f.root)
	item := original.FindReview("pr-7").Deck.Slides[0].Items[0]
	targets := requirements.DeprecationTargets{Root: f.root, SagaID: original.Manifest.ID}
	pin, e := targets.Pin(item.Target, "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e := requirements.AddDeprecation(f.root, original.Manifest.ID, requirements.AddDeprecationInput{ID: "old-review", RevisionID: "r1", EventID: "active", DeprecationDefinition: requirements.DeprecationDefinition{Scope: "code", Reason: "A retained review annotation", Target: pin, Code: item.Code[0].References}}); e != nil {
		t.Fatal(e)
	}
	selection.SagaRevision = commitServerDocumentation(t, f.root)
	e = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		doc := mustReviewDocument(t, s.SagaRoot)
		reviews, e := CaptureSelectedReviewPages(ctx, s, ReviewPageSources{Document: doc, Landing: reviewLandingForTest(s, map[string]reviewstate.State{"pr-7": state})})
		if e != nil {
			return e
		}
		var selectors []DeprecationReadArgs
		var callerRequests []SurfaceRequest
		if e = reviews.EnumerateReadSurfaces(ctx, s.View, func(row CatalogSurface) error {
			needs, e := reviews.DeprecationReadNeeds(row.Request)
			if e != nil {
				return e
			}
			if len(needs) > 0 {
				callerRequests = append(callerRequests, row.Request)
			}
			for _, n := range needs {
				selectors = append(selectors, DeprecationReadArgs{Target: n.Target, Reference: n.Reference, Children: n.Children, Compact: true})
			}
			return nil
		}); e != nil {
			return e
		}
		deprecations, e := CaptureSelectedDeprecationReads(ctx, s, doc, selectors)
		if e != nil {
			return e
		}
		async := reviews.ReadProducerWithReads(func(ctx context.Context, v CapturedViewContext, _ SurfaceRequest, n []ReviewDeprecationRead) ([]SurfaceRequest, error) {
			return deprecations.ReviewReadRequests(ctx, v, n)
		})
		pages := reviews.PageProducerWithReads(func(context.Context, CapturedViewContext, ReviewPageArgs) (PageShellData, error) {
			return PageShellData{SagaID: doc.Manifest.ID, SagaTitle: doc.Manifest.Title, ShellVersion: "native-shell"}, nil
		}, func(ctx context.Context, v CapturedViewContext, _ ReviewPageArgs, n []ReviewDeprecationRead) ([]SurfaceRequest, error) {
			return deprecations.ReviewReadRequests(ctx, v, n)
		})
		var compact, full int
		preparePeer := func(r SurfaceRequest) error {
			spec, e := deprecations.DescribeSurface(ctx, s.View, r)
			if e != nil {
				return e
			}
			ready, e := (SurfacePreparer{Producer: deprecations}).PrepareSurface(ctx, spec)
			if e != nil {
				return e
			}
			if r.CanonicalArgs.(DeprecationReadArgs).Compact {
				compact++
			} else {
				full++
			}
			for _, detail := range ready.Dependencies {
				if detail.Kind == SurfaceDeprecationRead {
					spec, e := deprecations.DescribeSurface(ctx, s.View, detail)
					if e != nil {
						return e
					}
					if _, e := (SurfacePreparer{Producer: deprecations}).PrepareSurface(ctx, spec); e != nil {
						return e
					}
					full++
				}
			}
			return nil
		}
		for _, r := range callerRequests {
			var p SurfaceProducer = async
			if r.Kind == SurfaceReviewPage {
				p = pages
				r = PageShellRequest(r, RepresentationFull, PageStaticReadOnly)
			}
			spec, e := p.DescribeSurface(ctx, s.View, r)
			if e != nil {
				return e
			}
			ready, e := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
			if e != nil {
				return e
			}
			found := false
			for _, peer := range ready.Dependencies {
				if peer.Kind == SurfaceDeprecationRead {
					found = true
					if e = preparePeer(peer); e != nil {
						return e
					}
				}
			}
			if !found {
				return fmt.Errorf("actual review caller lost required deprecation read")
			}
		}
		if compact < 2 || full < 2 {
			return fmt.Errorf("actual compact/detail peer reads missing: compact=%d full=%d", compact, full)
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}

func TestPreparedDeprecationRefusesContextDriftAndTransientEvidence(t *testing.T) {
	root, repo, head, target := deprecationReadFixture(t)
	e := ReadSelectedSnapshot(context.Background(), deprecationSelection(root, head), func(ctx context.Context, s SelectedSnapshot) error {
		writeServerFile(t, filepath.Join(repo, ".git/info/attributes"), "*.go -diff\n")
		d, e := CaptureSelectedDeprecationReads(ctx, s, mustSelectedDocument(t, s.SagaRoot), []DeprecationReadArgs{{Target: target, Compact: true}})
		if e == nil || d != nil {
			return fmt.Errorf("context drift produced captured reads")
		}
		return e
	})
	if e == nil {
		t.Fatal("outer selected capture accepted context drift")
	}
	if e = os.Remove(filepath.Join(repo, ".git/info/attributes")); e != nil {
		t.Fatal(e)
	}
	records, e := requirements.Load(root, "test")
	if e != nil {
		t.Fatal(e)
	}
	reference := records.Terms[0].CurrentRevision.Code[0]
	reference.Commit = strings.Repeat("a", 40)
	targets := requirements.DeprecationTargets{Root: root, SagaID: "test"}
	pin, e := targets.Pin(target, "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = requirements.AddDeprecation(root, "test", requirements.AddDeprecationInput{ID: "unavailable-pin", RevisionID: "r1", EventID: "active", DeprecationDefinition: requirements.DeprecationDefinition{Scope: "code", Reason: "Missing original source pin", Target: pin, Code: []coderef.Reference{reference}}}); e != nil {
		t.Fatal(e)
	}
	next := commitServerDocumentation(t, root)
	selection := deprecationSelection(root, next)
	selection.SourceRevision = head
	e = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		d, e := CaptureSelectedDeprecationReads(ctx, s, mustSelectedDocument(t, s.SagaRoot), []DeprecationReadArgs{{Reference: head + ":kinds.go", Compact: true}})
		if e == nil || d != nil {
			return fmt.Errorf("transient unavailable source pin produced captured reads")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}

func TestPreparedDeprecationFileUsesNativeComparisonHeadIndependently(t *testing.T) {
	root, repo, selectedHead, _ := deprecationReadFixture(t)
	writeServerFile(t, filepath.Join(repo, "kinds.go"), strings.ReplaceAll(serverKinds, "KindTesttaker Kind = \"testtaker\"", "KindCandidate Kind = \"candidate\""))
	serverGit(t, repo, "add", "kinds.go")
	serverGit(t, repo, "commit", "-m", "Independent comparison head")
	comparisonHead := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	selection := deprecationSelection(root, selectedHead)
	selection.Comparison = &SelectedRange{Base: selectedHead, Head: comparisonHead, Exact: true}
	args := []DeprecationReadArgs{{File: "kinds.go"}, {File: "kinds.go", Compact: true}, {Reference: selectedHead + ":kinds.go"}}
	native := &app{root: root, sourceDir: repo, rng: gitdiff.Range{Against: selectedHead, Head: comparisonHead}, template: serverTemplate(t)}
	e := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		if s.View.SourceCommit != selectedHead || s.View.Snapshot.Comparison.Head != comparisonHead {
			return fmt.Errorf("fixture lost independent selected/comparison heads")
		}
		d, e := CaptureSelectedDeprecationReads(ctx, s, mustSelectedDocument(t, s.SagaRoot), args)
		if e != nil {
			return e
		}
		for _, a := range args {
			spec, e := d.DescribeSurface(ctx, s.View, DeprecationReadRequest(a))
			if e != nil {
				return e
			}
			ready, e := (SurfacePreparer{Producer: d}).PrepareSurface(ctx, spec)
			if e != nil {
				return e
			}
			assertNativeDeprecationResponse(t, ready.SurfaceResponse, nativeDeprecationResponse(t, native, a))
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}
