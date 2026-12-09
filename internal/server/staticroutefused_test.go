package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

func staticOriginalNativeFacts(t *testing.T, owner *app, view CapturedViewContext) StaticCaptureFacts {
	t.Helper()
	mux := newMux(owner)
	shells := map[string]PageShellData{}
	return StaticCaptureFacts{View: view, Newness: owner.comparisonNewness(context.Background(), owner.narrativeDocument(context.Background()).Manifest), RelatedReviews: owner.relatedReviews(context.Background()), Shell: func(_ context.Context, _ CapturedViewContext, selection SurfaceRequest) (PageShellData, error) {
		request, err := NativeStaticRequest(selection)
		if err != nil {
			return PageShellData{}, err
		}
		key, err := request.Key()
		if err != nil {
			return PageShellData{}, err
		}
		if data, ok := shells[key]; ok {
			return data, nil
		}
		raw := request.Path
		if q := request.Query.Encode(); q != "" {
			raw += "?" + q
		}
		native := httptest.NewRequest(http.MethodGet, raw, nil)
		_, pattern := mux.Handler(native)
		if pattern == "" {
			return PageShellData{}, fmt.Errorf("native route missing %s", raw)
		}
		var data *pageData
		matcher := http.NewServeMux()
		matcher.HandleFunc(pattern, func(_ http.ResponseWriter, r *http.Request) { data, err = owner.shell(r) })
		matcher.ServeHTTP(httptest.NewRecorder(), native)
		if err != nil {
			return PageShellData{}, err
		}
		shell, err := CapturePageShell(data, owner.sagaTheme())
		if err == nil {
			shells[key] = shell
		}
		return shell, err
	}}
}

type staticCountedDeckProjection struct {
	FragmentWrapperDeckContent
	calls *int
}

func (c staticCountedDeckProjection) nativeDeckView(ctx context.Context, document *saga.Saga) (*sectionView, error) {
	*c.calls++
	return c.FragmentWrapperDeckContent.nativeDeckView(ctx, document)
}
func countStaticNativeProjections(captured *CapturedStaticRoutes, wrappers, decks *int) {
	for key, entry := range captured.Registry.specs {
		if producer, ok := entry.producer.(FragmentWrapperSurfaceProducer); ok {
			producer.project = func(input fragmentWrapperInputs) (*fragmentView, error) {
				*wrappers++
				return projectFragmentWrapper(input)
			}
			entry.producer = producer
		}
		if input, ok := entry.spec.OwnedInputs.(staticNativeInputs); ok && entry.spec.LogicalPath == "/decks" && input.DeckContent != nil {
			native := input.DeckContent.(FragmentWrapperDeckContent)
			input.DeckContent = staticCountedDeckProjection{native, decks}
			entry.spec.OwnedInputs = input
		}
		captured.Registry.specs[key] = entry
	}
}
func staticNativeDeckSpec(t *testing.T, captured *CapturedStaticRoutes) SurfaceSpec {
	t.Helper()
	for _, entry := range captured.Registry.specs {
		if entry.spec.LogicalPath == "/decks" {
			return entry.spec
		}
	}
	t.Fatal("owned native deck missing")
	return SurfaceSpec{}
}
func staticFusedResponse(t *testing.T, captured *CapturedStaticRoutes, store surfaceStore, request StaticRequest) fragmentcache.Fragment {
	t.Helper()
	selection, err := captured.Registry.Resolve(request)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := selection.canonical()
	spec := captured.Registry.specs[string(key)].spec
	output, ok := store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer)
	if !ok {
		t.Fatal("normal owner object missing", request)
	}
	return output
}

func TestStaticRouteFusedNativeDeckWrapperDeprecationAfterCleanupAndReuse(t *testing.T) {
	selection, repo, target := fragmentSlideFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/acme/app.git")
	document := mustSelectedDocument(t, selection.SagaRoot)
	slide := document.Decks[0].Slides[0]
	targets := requirements.DeprecationTargets{Root: selection.SagaRoot, SagaID: document.Manifest.ID}
	pin, err := targets.Pin(slide.Items[0].Target, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = requirements.AddDeprecation(selection.SagaRoot, document.Manifest.ID, requirements.AddDeprecationInput{ID: "retired-item", RevisionID: "r1", EventID: "active", DeprecationDefinition: requirements.DeprecationDefinition{Scope: "content", Reason: "Use the newer path.", Target: pin}}); err != nil {
		t.Fatal(err)
	}
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "native deprecation and independent sibling asset")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	selection.SourceRepository = repo
	selection.SourceRevision = selection.SagaRevision
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	owner := &app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t)}
	nativeDeck := httptest.NewRecorder()
	newMux(owner).ServeHTTP(nativeDeck, httptest.NewRequest(http.MethodGet, "/decks", nil))
	if nativeDeck.Code != 200 || nativeDeck.Header().Get("ETag") == "" || nativeDeck.Header().Get("Cache-Control") != "no-cache" {
		t.Fatal("native deck policy not exercised", nativeDeck.Code, nativeDeck.Header())
	}
	conditional := httptest.NewRequest(http.MethodGet, "/decks", nil)
	conditional.Header.Set("If-None-Match", nativeDeck.Header().Get("ETag"))
	validated := httptest.NewRecorder()
	newMux(owner).ServeHTTP(validated, conditional)
	if validated.Code != 304 || validated.Body.Len() != 0 {
		t.Fatal("native conditional304 lost")
	}
	nativeWrapper := nativeWrapper(t, selection.SagaRoot, target)
	compactArgs := DeprecationReadArgs{Target: target, Children: true, Compact: true}
	fullArgs := DeprecationReadArgs{Target: target, Children: true, Deprecation: "urn:change-saga:visual:deprecation:retired-item"}
	nativeCompact := nativeDeprecationResponse(t, owner, compactArgs)
	nativeFull := nativeDeprecationResponse(t, owner, fullArgs)
	if !strings.Contains(nativeCompact.Body.String(), "Use the newer path") || nativeFull.Code != 200 {
		t.Fatal("real compact/full native content not exercised")
	}
	capture := func(selection SnapshotSelection, owner *app) *CapturedStaticRoutes {
		t.Helper()
		var captured *CapturedStaticRoutes
		var paths []string
		err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
			paths = []string{selected.SagaRoot, selected.SourceRoot}
			var err error
			captured, err = CaptureStaticRoutes(ctx, selected, staticOriginalNativeFacts(t, owner, selected.View))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("borrowed root survived callback", path, err)
			}
		}
		if captured.Registry.captureMissing != nil {
			t.Fatal("post-cleanup read fallback retained")
		}
		return captured
	}
	first := capture(selection, owner)
	firstDeck := staticNativeDeckSpec(t, first)
	if bytes.Contains(firstDeck.OwnedInputs.(staticNativeInputs).Decks, []byte("Safe checkout")) {
		t.Fatal("unrelated product records entered deck carrier")
	}
	// Change real unrelated authored records/prose and an unconsumed package file.
	if _, err = requirements.AddPersona(selection.SagaRoot, "visual", requirements.AddPersonaInput{ID: "observer", Name: "Observer", Description: "An unrelated persona"}); err != nil {
		t.Fatal(err)
	}
	writeServerFile(t, filepath.Join(serverFeatureDir(selection.SagaRoot), "overview.fragment", "content.md"), "# Living overview {#living-overview}\n\nUnrelated prose changed.\n")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "unrelated authored record prose and sibling asset")
	next := selection
	next.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	next.SourceRevision = next.SagaRevision
	nextOwner := &app{root: next.SagaRoot, sourceDir: repo, template: serverTemplate(t)}
	nextNative := httptest.NewRecorder()
	newMux(nextOwner).ServeHTTP(nextNative, httptest.NewRequest(http.MethodGet, "/decks", nil))
	if !bytes.Equal(nativeDeck.Body.Bytes(), nextNative.Body.Bytes()) || nativeDeck.Header().Get("ETag") == nextNative.Header().Get("ETag") {
		t.Fatal("native unrelated edit/body versus live-validator boundary not exercised")
	}
	second := capture(next, nextOwner)
	secondDeck := staticNativeDeckSpec(t, second)
	if firstDeck.InputFingerprint != secondDeck.InputFingerprint {
		t.Fatal("unrelated records/prose changed owned native deck key")
	}
	// Exactly the same native wrapper key, independently changed sibling key.
	firstWrapper, _ := first.Registry.Resolve(StaticRequest{Path: "/api/fragment", Query: url.Values{"target": {target}}, Representation: RepresentationCore})
	secondWrapper, _ := second.Registry.Resolve(StaticRequest{Path: "/api/fragment", Query: url.Values{"target": {target}}, Representation: RepresentationCore})
	fkey, _ := firstWrapper.canonical()
	skey, _ := secondWrapper.canonical()
	if first.Registry.specs[string(fkey)].spec.InputFingerprint != second.Registry.specs[string(skey)].spec.InputFingerprint {
		t.Fatal("unrelated source commit changed wrapper key")
	}
	storeDir := t.TempDir()
	store, err := fragmentcache.Open(storeDir, first.View.Owner)
	if err != nil {
		t.Fatal(err)
	}
	wrapperCalls, deckCalls := 0, 0
	countStaticNativeProjections(first, &wrapperCalls, &deckCalls)
	countStaticNativeProjections(second, &wrapperCalls, &deckCalls)
	if wrapperCalls != 0 || deckCalls != 0 {
		t.Fatal("native projection occurred before lookup")
	}
	if err = os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}
	manifest, err := first.Prepare(context.Background(), SurfacePreparer{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	if wrapperCalls == 0 || deckCalls != 1 || len(manifest.Adaptations) != 1 {
		t.Fatal("actual cold native projections/policy not exercised", wrapperCalls, deckCalls)
	}
	deckOutput := staticFusedResponse(t, first, store, StaticRequest{Path: "/decks", Representation: RepresentationAsync})
	if !bytes.Equal(deckOutput.Body, nativeDeck.Body.Bytes()) || deckOutput.Descriptor.Status != 0 || deckOutput.Descriptor.Headers[0].Value != "no-cache" {
		t.Fatal("native deck/adapted full200 response mismatch")
	}
	for _, header := range deckOutput.Descriptor.Headers {
		if strings.EqualFold(string(header.Name), "ETag") {
			t.Fatal("adapted response fabricated live ETag")
		}
	}
	wrapperOutput := staticFusedResponse(t, first, store, StaticRequest{Path: "/api/fragment", Query: url.Values{"target": {target}}, Representation: RepresentationCore})
	if !bytes.Equal(wrapperOutput.Body, nativeWrapper.Body.Bytes()) {
		t.Fatal("fused native wrapper mismatch")
	}
	for _, test := range []struct {
		Args   DeprecationReadArgs
		Native *httptest.ResponseRecorder
	}{{compactArgs, nativeCompact}, {fullArgs, nativeFull}} {
		request, err := NativeStaticRequest(DeprecationReadRequest(test.Args))
		if err != nil {
			t.Fatal(err)
		}
		output := staticFusedResponse(t, first, store, request)
		if !bytes.Equal(output.Body, test.Native.Body.Bytes()) || output.ContentType != test.Native.Header().Get("Content-Type") {
			t.Fatal("fused compact/full native parity mismatch")
		}
	}
	beforeWrapper, beforeDeck := wrapperCalls, deckCalls
	reopened, err := fragmentcache.Open(storeDir, second.View.Owner)
	if err != nil {
		t.Fatal(err)
	}
	secondManifest, err := second.Prepare(context.Background(), SurfacePreparer{Store: reopened})
	if err != nil {
		t.Fatal(err)
	}
	if wrapperCalls != beforeWrapper || deckCalls != beforeDeck {
		t.Fatal("normal owner reuse projected unchanged native deck/wrapper")
	}
	if manifest.Context == secondManifest.Context {
		t.Fatal("new exact selected snapshot context collapsed")
	}
	if len(secondManifest.Objects) < len(manifest.Objects) {
		t.Fatal("new snapshot silently dropped finite closure")
	}
	data, err := json.Marshal(secondManifest)
	if err != nil || bytes.Contains(data, []byte("saga-static-read-")) {
		t.Fatal("borrowed tree leaked into manifest", err)
	}
}

func TestStaticRouteWrapperReuseStillPreparesChangedIndependentSibling(t *testing.T) {
	selection, repo, target := fragmentWrapperFixture(t, "text/html", "page.html", `<!doctype html><p id="mark">Owned wrapper</p>`)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/app.git")
	document := mustSelectedDocument(t, selection.SagaRoot)
	fragment := findFragmentByTarget(document, target)
	sibling := filepath.Join(fragment.Directory, "unconsumed.css")
	writeServerFile(t, sibling, ".unconsumed { color: red; }\n")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "owned sibling resource")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	selection.SourceRepository = repo
	selection.SourceRevision = selection.SagaRevision
	capture := func(selection SnapshotSelection) *CapturedStaticRoutes {
		t.Helper()
		owner := &app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t)}
		var result *CapturedStaticRoutes
		err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
			var err error
			result, err = CaptureStaticRoutes(ctx, selected, staticOriginalNativeFacts(t, owner, selected.View))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	first := capture(selection)
	writeServerFile(t, sibling, ".unconsumed { color: blue; }\n")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "changed independent sibling")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	selection.SourceRevision = selection.SagaRevision
	second := capture(selection)
	wrapper := FragmentWrapperRequest(target)
	key, _ := wrapper.canonical()
	if first.Registry.specs[string(key)].spec.InputFingerprint != second.Registry.specs[string(key)].spec.InputFingerprint {
		t.Fatal("unconsumed sibling changed wrapper key")
	}
	var initialCSS, nextCSS SurfaceSpec
	for key, entry := range first.Registry.specs {
		if strings.HasSuffix(entry.spec.LogicalPath, "/unconsumed.css") {
			initialCSS = entry.spec
			nextCSS = second.Registry.specs[key].spec
		}
	}
	if initialCSS.InputFingerprint == "" || nextCSS.InputFingerprint == initialCSS.InputFingerprint {
		t.Fatal("sibling omitted or expected asset bytes aliased")
	}
	store, err := fragmentcache.Open(t.TempDir(), first.View.Owner)
	if err != nil {
		t.Fatal(err)
	}
	wrappers, decks := 0, 0
	countStaticNativeProjections(first, &wrappers, &decks)
	countStaticNativeProjections(second, &wrappers, &decks)
	if err = os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}
	if _, err = first.Prepare(context.Background(), SurfacePreparer{Store: store}); err != nil {
		t.Fatal(err)
	}
	before := wrappers
	if _, err = second.Prepare(context.Background(), SurfacePreparer{Store: store}); err != nil {
		t.Fatal(err)
	}
	if before == 0 || wrappers != before {
		t.Fatal("unchanged wrapper projected on normal hit", before, wrappers)
	}
	firstAsset, firstOK := store.Lookup(initialCSS.InputFingerprint, initialCSS.Surface, initialCSS.Renderer)
	secondAsset, secondOK := store.Lookup(nextCSS.InputFingerprint, nextCSS.Surface, nextCSS.Renderer)
	if !firstOK || !secondOK || !bytes.Contains(firstAsset.Body, []byte("red")) || !bytes.Contains(secondAsset.Body, []byte("blue")) {
		t.Fatal("independent sibling closure not persisted with both exact expectations")
	}
}

func TestStaticRouteOrdinaryLandmarkCodeControlHasOwnedDependencyAfterCleanup(t *testing.T) {
	document, _, dir := narrativeInputFixture(t)
	repo := filepath.Dir(document.Root)
	serverGit(t, repo, "init", "-q", "-b", "main")
	serverGit(t, repo, "config", "user.name", "Native landmark")
	serverGit(t, repo, "config", "user.email", "landmark@example.test")
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/app.git")
	source := []byte("package proof\n")
	writeServerFile(t, filepath.Join(repo, "proof.go"), string(source))
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "native landmark source")
	sourceOID := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	digest, err := coderef.DigestRange(source, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	writeServerJSON(t, filepath.Join(dir, "___landmarks", "mark.landmark", saga.CodeDirName, "implementation.json"), saga.CodeFile{Version: saga.CurrentVersion, References: []coderef.Reference{{Commit: sourceOID, Path: "proof.go", Start: 1, End: 1, Digest: digest}}})
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "native landmark evidence")
	head := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	selection := SnapshotSelection{SagaRoot: document.Root, SagaRevision: head, SourceRepository: repo, SourceRevision: head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/app.git"}}
	owner := &app{root: document.Root, sourceDir: repo, template: serverTemplate(t)}
	target := saga.FragmentTarget("capture", "story")
	landmark := saga.LandmarkTarget("capture", "story", "mark")
	native := nativeWrapper(t, document.Root, target)
	if native.Code != 200 || !strings.Contains(native.Body.String(), "target="+url.QueryEscape(landmark)) {
		t.Fatal("native landmark target-code control not exercised", native.Code, native.Body.String())
	}
	var captured *CapturedStaticRoutes
	var ordinary SurfaceSpec
	err = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		doc := mustSelectedDocument(t, selected.SagaRoot)
		var err error
		ordinary, err = (NarrativeSurfaceProducer{Document: doc, Template: serverTemplate(t)}).DescribeSurface(ctx, selected.View, NarrativeSurfaceRequest(target))
		if err != nil {
			return err
		}
		input := ordinary.OwnedInputs.(NarrativeSurfaceInputs)
		if input.Fragment.HasCode || !input.Fragment.Landmarks[0].HasCode {
			return fmt.Errorf("fixture must have landmark-only code")
		}
		captured, err = CaptureStaticRoutes(ctx, selected, staticOriginalNativeFacts(t, owner, selected.View))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	key, _ := NarrativeSurfaceRequest(target).canonical()
	registered := captured.Registry.specs[string(key)].spec
	if registered.InputFingerprint != ordinary.InputFingerprint {
		t.Fatal("peer read changed legacy narrative identity")
	}
	required := PinnedCodeSurfaceRequest("/api/target-code", PinnedCodeArgs{Target: landmark})
	requiredKey, _ := required.canonical()
	found := false
	for _, read := range registered.Dependencies {
		key, _ := read.canonical()
		if string(key) == string(requiredKey) {
			found = true
		}
	}
	if !found {
		t.Fatal("landmark owner merely cataloged without consuming narrative dependency")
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
	bound := false
	for _, object := range manifest.Objects {
		if object.Selector == string(key) {
			for _, dependency := range object.Dependencies {
				if dependency == string(requiredKey) {
					bound = true
				}
			}
		}
	}
	if !bound {
		t.Fatal("landmark request absent from manifest narrative dependencies")
	}
	logical, err := NativeStaticRequest(required)
	if err != nil {
		t.Fatal(err)
	}
	output := staticFusedResponse(t, captured, store, logical)
	if !bytes.Contains(output.Body, []byte("proof")) {
		t.Fatal("owned landmark source rows not prepared after cleanup")
	}
}

func TestStaticRouteSavedReviewUsesOriginalNativeLandingFactsAfterCleanup(t *testing.T) {
	f := savedHistoryFixture(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	owner, _ := reviewApp(t, f.serverReviewFixture, gitdiff.Range{Against: f.base, Head: f.head})
	original := owner.narrativeDocument(context.Background())
	if original == nil || len(original.Reviews) == 0 {
		t.Fatal("actual native review document missing")
	}
	nativeStates := owner.reviewStates(context.Background(), original, owner.sagaFiles(context.Background()).fingerprint)
	if len(nativeStates) != len(original.Reviews) {
		t.Fatal("actual native landing owner was incomplete")
	}
	// A generated overview emits a deck-level deprecation loader even when no
	// authored overview exists. Capture its native response alongside slides,
	// then require each exact request in the prepared closure after cleanup.
	var deprecationReads []struct {
		request StaticRequest
		native  *httptest.ResponseRecorder
	}
	deck := original.FindReview("pr-7").Deck
	targets := []string{deck.Target}
	for _, slide := range deck.Slides {
		targets = append(targets, slide.Target)
	}
	for _, target := range targets {
		request, err := NativeStaticRequest(DeprecationReadRequest(DeprecationReadArgs{Target: target, Children: true, Compact: true}))
		if err != nil {
			t.Fatal(err)
		}
		native := httptest.NewRecorder()
		newMux(owner).ServeHTTP(native, httptest.NewRequest(http.MethodGet, request.Path+"?"+request.Query.Encode(), nil))
		deprecationReads = append(deprecationReads, struct {
			request StaticRequest
			native  *httptest.ResponseRecorder
		}{request, native})
	}
	var captured *CapturedStaticRoutes
	err := ReadSelectedSnapshot(context.Background(), f.selection, func(ctx context.Context, selected SelectedSnapshot) error {
		facts := staticOriginalNativeFacts(t, owner, selected.View)
		states := map[string]reviewstate.State{}
		for id, state := range nativeStates {
			states[id] = state.State
		}
		facts.Landing = ReviewLandingMetadata{SagaCommit: selected.View.SagaGitSource.Commit, SourceCommit: selected.View.SourceCommit, ReviewRanges: append([]CapturedRange{}, selected.View.ReviewRanges...), States: states}
		var err error
		captured, err = CaptureStaticRoutes(ctx, selected, facts)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	store, err := fragmentcache.Open(t.TempDir(), captured.View.Owner)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.RemoveAll(f.repo); err != nil {
		t.Fatal(err)
	}
	manifest, err := captured.Prepare(context.Background(), SurfacePreparer{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, route := range manifest.Routes {
		paths[route.Request.Path] = true
	}
	for _, path := range []string{"/reviews/pr-7", "/reviews/pr-7/summary", "/reviews/pr-7/item-diffs", "/reviews/pr-7/feedback", "/reviews/pr-7/code", "/reviews/pr-7/coverage", "/api/deprecations"} {
		if !paths[path] {
			t.Fatal("required saved native read missing", path)
		}
	}
	if len(manifest.NativeAbsences) != 0 {
		t.Fatal("comparison-selected saved review acquired observing absence")
	}
	for _, read := range deprecationReads {
		prepared := staticFusedResponse(t, captured, store, read.request)
		status := prepared.Descriptor.Status
		if status == 0 {
			status = http.StatusOK // Native descriptor's backwards-compatible default.
		}
		if status != read.native.Code || prepared.ContentType != read.native.Header().Get("Content-Type") || !bytes.Equal(prepared.Body, read.native.Body.Bytes()) {
			t.Fatalf("native deck/slide deprecation read lost after cleanup: %v; prepared %d %q %q; native %d %q %q", read.request, status, prepared.ContentType, prepared.Body, read.native.Code, read.native.Header().Get("Content-Type"), read.native.Body.Bytes())
		}
		for _, header := range prepared.Descriptor.Headers {
			if read.native.Header().Get(string(header.Name)) != header.Value {
				t.Fatal("native deprecation response metadata changed", header)
			}
		}
	}
	if _, err = captured.Prepare(context.Background(), SurfacePreparer{Store: store}); err != nil {
		t.Fatal(err)
	}
}
