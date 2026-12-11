package server

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/preparation"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Each pass owns a new extracted checkout/catalog. Only request identities and
// verified digests survive. A small bound must reach new work without calling
// the acquisition owner again for previously completed requests.
func TestNativeFrontierResumesWithoutAcquiringCompletedPrefix(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	selection, err := resolveSelectedNativeSelection(t.Context(), watchObserved(t, a))
	if err != nil {
		t.Fatal(err)
	}
	var frontier *nativeFrontier
	completed := map[string]bool{}
	acquisitions := map[string]int{}
	for pass := 0; pass < 3; pass++ {
		units := 0
		err := ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
			cache, err := fragmentcache.Default(selected.View.Owner)
			if err != nil {
				return err
			}
			ctx = context.WithValue(ctx, nativeAcquisitionCacheKey{}, cache)
			facts, err := captureSelectedNativeFacts(ctx, selected)
			if err != nil {
				return err
			}
			if err = bindSelectedNativeFacts(&selected, &facts); err != nil {
				return err
			}
			key, err := selected.View.Snapshot.Key()
			if err != nil {
				return err
			}
			if frontier == nil {
				frontier, err = loadNativeFrontier(ctx, cache, key)
				if err != nil {
					return err
				}
			}
			return withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, producer SurfaceProducer, catalog ReadSurfaceCatalog) error {
				n := producer.(*selectedNativeCatalog)
				n.frontier = frontier
				acquire := n.acquireRequest
				n.acquireRequest = func(ctx context.Context, request SurfaceRequest) error {
					id, _ := request.canonical()
					if completed[string(id)] {
						return fmt.Errorf("completed prefix acquired again: %s", id)
					}
					acquisitions[string(id)]++
					return acquire(ctx, request)
				}
				preparer := SurfacePreparer{Producer: producer, Store: cache}
				return catalog.EnumerateReadSurfaces(ctx, selected.View, func(surface CatalogSurface) error {
					if units == 4 {
						return errSharedReconcileYield
					}
					spec, err := preparer.DescribeSurface(ctx, selected.View, surface.Request)
					if err != nil {
						return err
					}
					result, err := preparer.PrepareSurface(ctx, spec)
					if err != nil {
						return err
					}
					if err := frontier.completed(surface.Request, result, nil); err != nil {
						return err
					}
					id, _ := surface.Request.canonical()
					record, _ := frontier.graph.Node(string(id))
					if record.State != preparation.Complete {
						return fmt.Errorf("native body did not settle graph: %+v", record)
					}
					completed[string(id)] = true
					units++
					return nil
				})
			})
		})
		if !errors.Is(err, errSharedReconcileYield) || units != 4 {
			t.Fatalf("pass %d: units=%d err=%v", pass, units, err)
		}
	}
	if len(completed) != 12 {
		t.Fatal("did not advance the retained frontier", len(completed))
	}
	// Every ID is rehydrated into its closed concrete arguments, including the
	// declarations not yet acquired. Checkpoint bytes retain no live owner.
	for _, node := range frontier.graph.Snapshot().Nodes {
		if _, err := decodeSurfaceRequest(node.ID); err != nil {
			t.Fatalf("%s: %v", node.ID, err)
		}
	}
	t.Logf("12 native bodies in three new selected callbacks; %d distinct acquisition identities", len(acquisitions))
}

func TestNativeFrontierPublisherKeepsBoundAndUnvisitedTail(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	remote := newWatchS3()
	seen := map[string]int{}
	a.sharedWatch = &sharedWatchHooks{publish: remote.publish(a.shared), unitReady: func(_ context.Context, _ CapturedViewContext, spec SurfaceSpec, _ PrepareResult) error {
		seen[spec.canonicalRequest]++
		return nil
	}}
	now := time.Now()
	r := &sharedReconcileState{now: func() time.Time { return now }}
	ctx := context.WithValue(t.Context(), sharedReconcileContextKey{}, r)
	selection := watchObserved(t, a)
	for pass := 0; pass < 2; pass++ {
		err := a.prepareSharedSelection(ctx, selection)
		if err != nil && !errors.Is(err, errSharedReconcileYield) {
			t.Fatal(err)
		}
		if r.attemptCount() > sharedReconcileUnits {
			t.Fatal("native queue exceeded existing pass ceiling", r.attemptCount())
		}
		if r.frontier == nil {
			t.Fatal("publisher did not install retained frontier")
		}
		r.finish(err)
		now = now.Add(time.Hour)
	}
	if len(seen) < sharedReconcileUnits {
		t.Fatalf("only %d native public units reached", len(seen))
	}
	for id, count := range seen {
		if count != 1 {
			t.Fatalf("revisited completed prefix %s %d times", id, count)
		}
	}
}

func TestNativeFrontierDeliveryWakeIsScopedToKnownPrerequisites(t *testing.T) {
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	key := fragmentcache.ContextKey("context:v1:sha256:" + strings.Repeat("a", 64))
	f, err := loadNativeFrontier(t.Context(), store, key)
	if err != nil {
		t.Fatal(err)
	}
	parent := NarrativeSurfaceRequest("urn:change-saga:app:story:one")
	unrelated := NarrativeSurfaceRequest("urn:change-saga:app:story:two")
	child := assetRequest(SurfaceAsset, "/app.js", AssetArgs{Package: "native-shell", File: "app.js"})
	input := fragmentcache.InputKey("input:v1:sha256:" + strings.Repeat("b", 64))
	for _, req := range []SurfaceRequest{parent, unrelated} {
		if err = f.enqueue(req); err != nil {
			t.Fatal(err)
		}
		id, _ := req.canonical()
		w, _ := f.graph.ClaimID(string(id))
		if err = f.graph.Describe(w, input, nil); err != nil {
			t.Fatal(err)
		}
		w, _ = f.graph.ClaimID(string(id))
		if err = f.graph.Fail(w, "selected units awaiting retry"); err != nil {
			t.Fatal(err)
		}
		f.retries[string(id)] = true
	}
	parentID, _ := parent.canonical()
	if err = f.awaitDelivery(string(parentID), []SurfaceRequest{child}); err != nil {
		t.Fatal(err)
	}
	w, ok := f.graph.Claim()
	if !ok {
		t.Fatal("missing required child")
	}
	if err = f.graph.Describe(w, input, nil); err != nil {
		t.Fatal(err)
	}
	w, ok = f.graph.ClaimID(w.ID)
	if !ok {
		t.Fatal("missing prepared child")
	}
	f.active = w
	if err = f.completed(child, PrepareResult{SurfaceResponse: SurfaceResponse{Completion: SurfaceCompleted}, OutputDigest: fragmentcache.DigestOutput([]byte("native child"))}, nil); err != nil {
		t.Fatal(err)
	}
	w, ok = f.graph.Claim()
	if !ok || w.ID != string(parentID) {
		t.Fatal("exact waiting parent was not woken", w)
	}
	id, _ := unrelated.canonical()
	record, _ := f.graph.Node(string(id))
	if record.State != preparation.Failed {
		t.Fatal("unrelated failure was retried")
	}
}

func TestRetainedRequestCodecRejectsUnknownAndNoncanonicalInputs(t *testing.T) {
	request := PageShellRequest(ProductPageRequest(ProductPageArgs{Kind: DirectoryCriterion, ID: "story", CriterionID: "media"}), RepresentationFull, PageStaticReadOnly)
	encoded, err := request.canonical()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeSurfaceRequest(string(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := decoded.CanonicalArgs.(PageShellArgs).Page.CanonicalArgs.(ProductPageArgs); !ok {
		t.Fatal("lost native argument ownership")
	}
	for _, bad := range []string{" " + string(encoded), string(encoded) + " ", `{"Kind":"future","Representation":"native-full","LogicalPath":"/","Args":{}}`, `{"Kind":"page-shell","Representation":"native-full","LogicalPath":"/","Args":{"Page":null}}`} {
		if _, err := decodeSurfaceRequest(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestNativeFrontierActualHostedFontCompletionWakesParent(t *testing.T) {
	fixture := newSharedHostedFixture(t)
	key, err := fixture.Context.Key()
	if err != nil {
		t.Fatal(err)
	}
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: fixture.Root})
	if err != nil {
		t.Fatal(err)
	}
	f, err := loadNativeFrontier(t.Context(), store, key)
	if err != nil {
		t.Fatal(err)
	}
	registry := NewStaticRouteRegistry()
	inventory := &AssetInventory{Assets: []CapturedAsset{}, FontPackages: map[string]StaticFontPackage{}}
	var held SharedHostedUnit
	for _, unit := range fixture.Units {
		if err = registry.Register(unit.Spec, hostedRuntimeNoRender{new(int)}); err != nil {
			t.Fatal(err)
		}
		if inputs, ok := unit.Spec.OwnedInputs.(AssetSurfaceInputs); ok {
			inventory.Assets = append(inventory.Assets, CapturedAsset{Request: unit.Spec.SurfaceRequest, Inputs: inputs, ResourceURL: inputs.ResourceURL})
			if inputs.Provenance == AssetNativeFont && held.Spec.InputFingerprint == "" {
				held = unit
				continue
			}
		}
		if _, err = (SurfacePreparer{Store: store}).EnsurePersist(t.Context(), key, unit.Result); err != nil {
			t.Fatal(err)
		}
	}
	if held.Spec.InputFingerprint == "" {
		t.Fatal("no real mandatory font")
	}
	native := &selectedNativeCatalog{capture: &staticCapture{registry: registry}, assets: inventory, frontier: f}
	client := newHostedPublishClient()
	view := CapturedViewContext{Snapshot: fixture.Context, Owner: fragmentcache.CacheOwner{SagaRoot: fixture.Root}}
	runtime, err := newSharedHostedRuntime(t.Context(), view, native, SurfacePreparer{Store: store}, fragmentcache.SharedOptions{UploadBucket: "test-bucket"}, client)
	if err != nil {
		t.Fatal(err)
	}
	parent := fixture.Pages["/plans"][0]
	if err = f.enqueue(parent.Spec.SurfaceRequest); err != nil {
		t.Fatal(err)
	}
	id, _ := parent.Spec.SurfaceRequest.canonical()
	w, _ := f.graph.ClaimID(string(id))
	if err = f.graph.Describe(w, parent.Spec.InputFingerprint, nil); err != nil {
		t.Fatal(err)
	}
	f.active, _ = f.graph.ClaimID(string(id))
	err = runtime.unitReady(t.Context(), view, parent.Spec, parent.Result)
	if !errors.Is(err, ErrSurfaceNotCompleted) {
		t.Fatal("unprepared font did not block Ready", err)
	}
	if err = f.completed(parent.Spec.SurfaceRequest, parent.Result, err); err != nil {
		t.Fatal(err)
	}
	declaration, err := runtime.declaration(t.Context(), parent.Spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	receiptKey, _ := sharedHostedRuntimeKey(declaration.Declaration.Route.ReceiptURL)
	if _, exists := client.objects[receiptKey]; exists {
		t.Fatal("parent advertised before exact prerequisite")
	}
	childID, _ := held.Spec.SurfaceRequest.canonical()
	w, ok := f.graph.ClaimID(string(childID))
	if !ok {
		t.Fatal("actual closure did not queue the known font")
	}
	if err = f.graph.Describe(w, held.Spec.InputFingerprint, nil); err != nil {
		t.Fatal(err)
	}
	f.active, _ = f.graph.ClaimID(string(childID))
	if _, err = (SurfacePreparer{Store: store}).EnsurePersist(t.Context(), key, held.Result); err != nil {
		t.Fatal(err)
	}
	if err = f.completed(held.Spec.SurfaceRequest, held.Result, nil); err != nil {
		t.Fatal(err)
	}
	f.active, ok = f.graph.ClaimID(string(id))
	if !ok {
		t.Fatal("actual native font failed to wake its parent")
	}
	if err = runtime.unitReady(t.Context(), view, parent.Spec, parent.Result); err != nil {
		t.Fatal(err)
	}
	if _, exists := client.objects[receiptKey]; !exists {
		t.Fatal("exact original parent did not become Ready")
	}
	if err = f.completed(parent.Spec.SurfaceRequest, parent.Result, nil); err != nil {
		t.Fatal(err)
	}
}

func TestNativeFrontierBoundedPriorityDoesNotStarveUntouchedWork(t *testing.T) {
	key := fragmentcache.ContextKey("context:v1:sha256:" + strings.Repeat("a", 64))
	graph, err := preparation.New(key, preparation.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	f := &nativeFrontier{graph: graph, priorityRemaining: 8}
	var failed []string
	for i := 0; i < 128; i++ {
		id := fmt.Sprintf("retry-%03d", i)
		if err = graph.Add(id); err != nil {
			t.Fatal(err)
		}
		w, _ := graph.ClaimID(id)
		if err = graph.Fail(w, "owner unavailable"); err != nil {
			t.Fatal(err)
		}
		failed = append(failed, id)
	}
	for i := 0; i < 64; i++ {
		if err = graph.Add(fmt.Sprintf("fresh-%03d", i)); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range failed {
		if err = graph.Retry(id); err != nil {
			t.Fatal(err)
		}
		f.prioritize(id)
	}
	fresh := 0
	for i := 0; i < 64; i++ {
		w, ok := graph.Claim()
		if !ok {
			t.Fatal("missing runnable work")
		}
		if strings.HasPrefix(w.ID, "fresh-") {
			fresh++
		}
	}
	if fresh != 56 {
		t.Fatalf("retry cohort starved untouched FIFO work: %d fresh", fresh)
	}
}

func TestNativeInitialResourceHintUsesAuthoredEntrypoint(t *testing.T) {
	source := fragmentWrapperAsset{Kind: SurfaceAsset, Path: "/f/deck/source.json", Args: AssetArgs{Package: "deck", File: "source.json"}}
	font := fragmentWrapperAsset{Kind: SurfaceAsset, Path: "/fonts/native.woff2", Args: AssetArgs{Package: "native", File: "native.woff2"}, Inputs: AssetSurfaceInputs{ResourceURL: "/fonts/native.woff2"}}
	entry := fragmentWrapperAsset{Kind: SurfaceAsset, Path: "/f/deck/slide.svg", Args: AssetArgs{Package: "deck", File: "slide.svg"}, Inputs: AssetSurfaceInputs{ResourceURL: "/f/deck/slide.svg"}}
	owned := fragmentWrapperInputs{Fragment: saga.Fragment{Entrypoint: "slide.svg"}, Assets: []fragmentWrapperAsset{source, font, entry}}
	hints := owned.initialPreparationReads()
	if len(hints) != 1 || hints[0].LogicalPath != entry.Path {
		t.Fatal("internal source/font displaced authored frame", hints)
	}
}

func TestNativeInitialResourceHintFollowsSelectedDeckRatherThanStorageOrder(t *testing.T) {
	makeFragment := func(target, file string) fragmentWrapperInputs {
		path := "/f/" + target + "/" + file
		return fragmentWrapperInputs{Fragment: saga.Fragment{Target: target, Entrypoint: file}, Assets: []fragmentWrapperAsset{{Kind: SurfaceAsset, Path: path, Args: AssetArgs{Package: target, File: file}, Inputs: AssetSurfaceInputs{ResourceURL: path}}}}
	}
	other := makeFragment("implementation-slide", "other.svg")
	first := makeFragment("initial-slide", "first.svg")
	owned := FragmentWrapperDeckContent{fragments: []fragmentWrapperInputs{other, first}, initialTargets: []string{"initial-deck", "initial-slide"}}
	hints := owned.initialPreparationReads()
	if len(hints) != 3 || hints[0].LogicalPath != "/f/initial-slide/first.svg" {
		t.Fatal("storage order displaced the selected initial slide", hints)
	}
}

func TestNativeInitialResourceTargetsPreferNativeOnboardingRole(t *testing.T) {
	implementation := &saga.Deck{Target: "implementation", Slides: []*saga.Slide{{Target: "implementation-slide"}}}
	onboarding := &saga.Deck{Target: "onboarding", Slides: []*saga.Slide{{Target: "onboarding-slide"}}}
	document := &saga.Saga{Decks: []*saga.Deck{implementation}, Onboarding: []*saga.Deck{onboarding}}
	targets := fragmentDeckInitialTargets(document)
	if len(targets) != 2 || targets[0] != onboarding.Target || targets[1] != onboarding.Slides[0].Target {
		t.Fatal("native Onboarding entry displaced by implementation deck", targets)
	}
	document.Onboarding = nil
	targets = fragmentDeckInitialTargets(document)
	if len(targets) != 2 || targets[0] != implementation.Target {
		t.Fatal("ordinary first deck fallback changed", targets)
	}
}

func TestNativeFrontierRetainsNinthPriorityContinuationAcrossPasses(t *testing.T) {
	key := fragmentcache.ContextKey("context:v1:sha256:" + strings.Repeat("a", 64))
	graph, err := preparation.New(key, preparation.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	f := &nativeFrontier{graph: graph, retries: map[string]bool{}, priorityRemaining: 8}
	for i := 0; i < 9; i++ {
		id := fmt.Sprintf("pending-%02d", i)
		if err := graph.Add(id); err != nil {
			t.Fatal(err)
		}
		w, _ := graph.ClaimID(id)
		if err := graph.Fail(w, "awaiting native input"); err != nil {
			t.Fatal(err)
		}
		f.retries[id] = true
	}
	for i := 0; i < 100; i++ {
		if err := graph.Add(fmt.Sprintf("fresh-%03d", i)); err != nil {
			t.Fatal(err)
		}
	}
	f.resumePending(nil)
	if !f.retries["pending-08"] {
		t.Fatal("ninth continuation was discarded when the priority share filled")
	}
	for i := 0; i < 8; i++ {
		w, ok := graph.Claim()
		if !ok || !strings.HasPrefix(w.ID, "pending-") {
			t.Fatal("missing bounded retry", w)
		}
		if err := graph.Fail(w, "held for test"); err != nil {
			t.Fatal(err)
		}
		f.retries[w.ID] = true
	}
	w, _ := graph.Claim()
	if !strings.HasPrefix(w.ID, "fresh-") {
		t.Fatal("retry priority starved fresh work", w)
	}
	f.priorityRemaining = 8
	f.resumePending(nil)
	var deferred preparation.Work
	for i := 0; i < 8; i++ {
		next, ok := graph.Claim()
		if !ok {
			t.Fatal("missing next priority turn")
		}
		if next.ID == "pending-08" {
			deferred = next
		}
	}
	if deferred.ID == "" {
		t.Fatal("deferred continuation fell behind fresh inventory on the next pass")
	}
	w = deferred
	// A parent awakened after already being visited cannot run twice in this
	// pass; its deferred claim must retain a priority turn in the next pass.
	f.deferRunnable(w)
	if !f.retries[w.ID] {
		t.Fatal("same-pass wake lost its next continuation")
	}
	f.priorityRemaining = 8
	f.resumePending(nil)
	next, _ := graph.Claim()
	if next.ID != w.ID {
		t.Fatal("same-pass deferred wake was stranded", next)
	}
}

func TestNativeFrontierSpreadsFullPageReadinessBeforeSiblingVariants(t *testing.T) {
	key := fragmentcache.ContextKey("context:v1:sha256:" + strings.Repeat("a", 64))
	graph, err := preparation.New(key, preparation.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	f := &nativeFrontier{graph: graph}
	var roots []SurfaceRequest
	for i := 0; i < 80; i++ {
		roots = append(roots, ProductPageRequest(ProductPageArgs{Kind: DirectoryStory, ID: fmt.Sprintf("story-%03d", i)}))
	}
	if err := f.seedRoots(roots); err != nil {
		t.Fatal(err)
	}
	expected := map[string]bool{}
	for _, root := range roots {
		for _, r := range PageShellRepresentations(root, PageStaticReadOnly) {
			id, _ := r.canonical()
			expected[string(id)] = true
		}
	}
	if graph.Runnable() != len(expected) {
		t.Fatal("a native representation was dropped", graph.Runnable(), len(expected))
	}
	for i := 0; i < 80; i++ {
		w, ok := graph.Claim()
		if !ok {
			t.Fatal("missing full destination")
		}
		r, err := decodeSurfaceRequest(w.ID)
		if err != nil {
			t.Fatal(err)
		}
		if r.Representation != RepresentationFull {
			t.Fatal("a sibling variant delayed an untouched Full destination", r)
		}
		delete(expected, w.ID)
	}
	for graph.Runnable() > 0 {
		w, _ := graph.Claim()
		if !expected[w.ID] {
			t.Fatal("unknown or duplicated representation", w)
		}
		delete(expected, w.ID)
	}
	if len(expected) != 0 {
		t.Fatal("native variants lost", len(expected))
	}
}
