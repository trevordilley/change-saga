package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestStaticRouteAnchorDatasetNativeParityAfterRootRemoval(t *testing.T) {
	document, _, _ := narrativeInputFixture(t)
	index, err := CaptureStaticAnchorIndex(document)
	if err != nil {
		t.Fatal(err)
	}
	if err = index.Validate(); err != nil {
		t.Fatal(err)
	}
	producer := staticNativeProducer{}
	registry := NewStaticRouteRegistry()
	if err = registry.SetAnchorIndex(index); err != nil {
		t.Fatal(err)
	}
	specs, err := captureStaticNative(context.Background(), SelectedSnapshot{SagaRoot: document.Root}, document, nil)
	if err != nil {
		t.Fatal(err)
	}
	renders := 0
	for _, spec := range specs {
		if spec.LogicalPath != "/api/locate" {
			continue
		}
		if err = registry.Register(spec, staticCountingProducer{producer, &renders}); err != nil {
			t.Fatal(err)
		}
		request, err := NativeStaticRequest(spec.SurfaceRequest)
		if err != nil {
			t.Fatal(err)
		}
		if err = registry.Bind(request, spec.SurfaceRequest); err != nil {
			t.Fatal(err)
		}
	}
	if len(index.EmittedAnchors) <= len(index.Entries) {
		t.Fatal("actual authored landmark requests not captured")
	}
	anchor := index.EmittedAnchors[len(index.EmittedAnchors)-1]
	queries := []string{"", "unknown-native-anchor", anchor, anchor + "--heading--footnote", anchor + "--" + strings.Repeat("detail--", 80) + "end"}
	native := newMux(&app{root: document.Root, template: serverTemplate(t)})
	expected := map[string]*httptest.ResponseRecorder{}
	for _, query := range queries {
		response := httptest.NewRecorder()
		native.ServeHTTP(response, httptest.NewRequest("GET", "/api/locate?anchor="+url.QueryEscape(query), nil))
		expected[query] = response
	}
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: document.Root})
	if err != nil {
		t.Fatal(err)
	}
	view := CapturedViewContext{Snapshot: surfaceContext("native-anchor-index")}
	manifest, err := registry.Prepare(context.Background(), view, SurfacePreparer{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	if manifest.AnchorIndex == nil || manifest.AnchorIndex.Rule != StaticAnchorRule || len(manifest.Objects) != len(index.EmittedAnchors) {
		t.Fatal("bounded rule/emitted native request receipt missing")
	}
	firstRenders := renders
	originalRoot := document.Root
	offline := document.Root + "-offline"
	if err = os.Rename(originalRoot, offline); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(offline, originalRoot)
	for _, query := range queries {
		request, err := ParseStaticRequest("/api/locate?anchor="+url.QueryEscape(query)+"&_=ignored&visitor=ignored", RepresentationJSON)
		if err != nil {
			t.Fatal(err)
		}
		outcome := index.Locate(query)
		baseline := expected[query]
		if outcome.Status != baseline.Code || outcome.MediaType != baseline.Header().Get("Content-Type") {
			t.Fatalf("native lookup metadata changed for %q: %+v / %d %v", query, outcome, baseline.Code, baseline.Header())
		}
		resolved, err := registry.Resolve(request)
		if baseline.Code != 200 {
			var failure *StaticAnchorLookupError
			if !errors.As(err, &failure) || failure.Status != baseline.Code || strings.TrimSpace(baseline.Body.String()) != failure.Message {
				t.Fatal("native missing/unknown status lost", query, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		spec, err := registry.DescribeSurface(context.Background(), view, resolved)
		if err != nil {
			t.Fatal(err)
		}
		ready, err := (SurfacePreparer{Producer: registry, Store: store}).PrepareSurface(context.Background(), spec)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(ready.Body, baseline.Body.Bytes()) || preparedResponseHeader(ready, fragmentcache.HeaderCacheControl) != baseline.Header().Get("Cache-Control") {
			t.Fatal("native JSON or no-store policy changed", query)
		}
	}
	repeated, err := registry.Prepare(context.Background(), view, SurfacePreparer{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	if renders != firstRenders || !reflect.DeepEqual(manifest, repeated) {
		t.Fatal("root-free cache hits projected or changed the finite dataset")
	}
	encoded, err := json.Marshal(manifest)
	if err != nil || bytes.Contains(encoded, []byte(originalRoot)) {
		t.Fatal("borrowed root escaped into anchor receipt", err)
	}
	var decoded StaticManifest
	if err = json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if err = decoded.Validate(); err != nil {
		t.Fatal(err)
	}
	decoded.AnchorIndex.Entries[0].Chapter = "changed"
	if err = decoded.Validate(); err == nil {
		t.Fatal("changed expected anchor index accepted")
	}
}

func TestStaticRouteDeckValidatorAdaptationIsExplicitAndKeyed(t *testing.T) {
	document, _, _ := narrativeInputFixture(t)
	specs, err := captureStaticNative(context.Background(), SelectedSnapshot{SagaRoot: document.Root}, document, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range specs {
		if spec.LogicalPath != "/decks" {
			continue
		}
		inputs := spec.OwnedInputs.(staticNativeInputs)
		if inputs.DeckDelivery != staticDeckDeliveryPolicy() {
			t.Fatal("native validator omission is not explicit")
		}
		ready, err := (SurfacePreparer{Producer: staticNativeProducer{}}).PrepareSurface(context.Background(), spec)
		if err != nil {
			t.Fatal(err)
		}
		if ready.Status != 200 || preparedResponseHeader(ready, fragmentcache.HeaderCacheControl) != fragmentcache.CacheNoCache {
			t.Fatal("native full200 cache policy silently replaced")
		}
		for _, header := range ready.Headers {
			if header.Name == fragmentcache.HeaderName("ETag") {
				t.Fatal("invented live validator")
			}
		}
		inputs.DeckDelivery = StaticResponsePolicy{}
		changed, err := NewSurfaceSpec(spec.SurfaceRequest, inputs, spec.Renderer, spec.Dependencies)
		if err != nil {
			t.Fatal(err)
		}
		if changed.InputFingerprint == spec.InputFingerprint {
			t.Fatal("validator adaptation was not an explicit key input")
		}
		result, err := (SurfacePreparer{Producer: staticNativeProducer{}}).PrepareSurface(context.Background(), changed)
		if err == nil || result.descriptor != nil {
			t.Fatal("unspecified delivery policy acquired native descriptor")
		}
		return
	}
	t.Fatal("native deck request missing")
}

func TestStaticRouteDeckOverviewOwnsPrivateMetadataBeforeCleanup(t *testing.T) {
	root := t.TempDir() + "/visual.saga"
	writeEmbeddedSlideFixture(t, root)
	document, validation, err := saga.LoadNarrative(root)
	if err != nil || !validation.Valid {
		t.Fatal("native deck fixture", err, validation)
	}
	deck := document.DocumentationDecks()[0]
	slide := deck.Slides[0]
	item := slide.Items[0]
	item.HasCode = true
	deck.Overview = &saga.DeckOverview{Subtext: "Owned metadata", Abstract: "Read the exact native overview", Body: "The [named Item](annotation:owner) retains code controls.", Annotations: []saga.OverviewAnnotation{{ID: "owner", Label: "Owner", Slide: slide.ID, Item: item.ID}}}
	records, err := requirements.Load(root, document.Manifest.ID)
	if err != nil {
		t.Fatal(err)
	}
	owned, err := captureStaticDeckRecords(document, records)
	if err != nil {
		t.Fatal(err)
	}
	wanted := makeDeckOverview(deck)
	offline := root + "-offline"
	if err = os.Rename(root, offline); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(offline, root)
	restored, err := decodeStaticDeckRecords(owned)
	if err != nil {
		t.Fatal(err)
	}
	actualDeck := restored.Document.DocumentationDecks()[0]
	actual := makeDeckOverview(actualDeck)
	if !reflect.DeepEqual(wanted, actual) || !actualDeck.Slides[0].Items[0].HasCode || actualDeck.Target != deck.Target {
		t.Fatal("typed native overview/private code controls changed after cleanup")
	}
	if bytes.Contains(owned, []byte(root)) {
		t.Fatal("native deck raw receipt retained borrowed root")
	}
	before := staticNativeInputs{Decks: owned, DeckDelivery: staticDeckDeliveryPolicy()}
	request := SurfaceRequest{Kind: surfaceStaticNative, Representation: RepresentationAsync, LogicalPath: "/decks", CanonicalArgs: staticNativeArgs{}}
	first, err := NewSurfaceSpec(request, before, narrativeRenderer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	actualDeck.Slides[0].Items[0].HasCode = false
	changed, err := captureStaticDeckRecords(restored.Document, restored.Records)
	if err != nil {
		t.Fatal(err)
	}
	before.Decks = changed
	next, err := NewSurfaceSpec(request, before, narrativeRenderer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if next.InputFingerprint == first.InputFingerprint {
		t.Fatal("consumed overview HasCode did not change expected input")
	}
}
