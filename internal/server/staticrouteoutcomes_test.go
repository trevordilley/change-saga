package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestStaticRouteNativeAbsenceOptionalDiagnosticAndRequiredFailure(t *testing.T) {
	root, repo := technicalFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	technicalPreparedEssay(t, root)
	commitServerDocumentation(t, root)
	err := ReadSelectedSnapshot(context.Background(), technicalPreparedSelection(root), func(ctx context.Context, selected SelectedSnapshot) error {
		document, v, err := saga.LoadNarrative(selected.SagaRoot)
		if err != nil || !v.Valid {
			t.Fatalf("native document: %v %v", err, v)
		}
		registry := NewStaticRouteRegistry()
		capture := staticCapture{registry: registry, selected: selected}
		history := NewSelectedHistorySurfaceProducer(selected, document, serverTemplate(t), nil)
		spec, err := describeStaticNative(ctx, selected.View, history, ChangeSurfaceRequest())
		if err != nil {
			return err
		}
		if !capture.nativeAbsence(spec) {
			t.Fatal("native observing change was not recorded")
		}
		absence := registry.absences[spec.canonicalRequest]
		if err := absence.Validate(); err != nil {
			t.Fatal(err)
		}
		native := httptest.NewRecorder()
		newMux(&app{}).ServeHTTP(native, httptest.NewRequest(http.MethodGet, "/api/change", nil))
		if absence.Status != native.Code || absence.MediaType != native.Header().Get("Content-Type") || absence.Body != native.Body.String() {
			t.Fatal("native absence response differs", native.Code, native.Header(), native.Body.String())
		}
		for _, header := range absence.Headers {
			if native.Header().Get(string(header.Name)) != header.Value {
				t.Fatal("native absence header differs")
			}
		}
		changed := absence
		changed.Request.Path = "/api/history"
		if changed.Validate() == nil {
			t.Fatal("arbitrary 404 admitted as observing absence")
		}
		wrongMode := capture
		wrongMode.selected.View.Snapshot.Comparison.Kind = fragmentcache.CommittedComparison
		if wrongMode.nativeAbsence(spec) {
			t.Fatal("comparison selection admitted observing absence")
		}
		if capture.nativeAbsence(SurfaceSpec{}) {
			t.Fatal("pre-key failure admitted as absence")
		}
		pins := PinnedCodeSurfaceProducer{Document: document, Template: serverTemplate(t), SourceRoot: selected.SourceRoot}
		failed, err := pins.DescribeSurface(ctx, selected.View, PinnedCodeSurfaceRequest("/api/documentation", PinnedCodeArgs{Target: "urn:change-saga:test:component:store", ContentDigest: "sha256:" + strings.Repeat("b", 64)}))
		if err == nil || failed.InputFingerprint != "" || capture.nativeAbsence(failed) {
			t.Fatal("missing required saved pin became absence", err)
		}
		panel, err := pins.DescribeSurface(ctx, selected.View, PinnedCodeSurfaceRequest("/api/documentation", PinnedCodeArgs{Target: "urn:change-saga:test:component:store", ContentDigest: currentServerPin(t, selected.SagaRoot, "urn:change-saga:test:component:store")}))
		if err != nil {
			return err
		}
		internal := NewStaticRouteRegistry()
		if err = internal.Register(panel, pins); err != nil {
			return err
		}
		logical, err := NativeStaticRequest(panel.SurfaceRequest)
		if err != nil {
			return err
		}
		if err = internal.Bind(logical, panel.SurfaceRequest); err == nil {
			t.Fatal("internal common code panel gained competing public inspector alias")
		}
		store, err := fragmentcache.Open(t.TempDir(), selected.View.Owner)
		if err != nil {
			return err
		}
		manifest, err := registry.Prepare(ctx, selected.View, SurfacePreparer{Store: store})
		if err != nil {
			return err
		}
		if len(manifest.NativeAbsences) != 1 || len(manifest.Objects) != 0 || len(manifest.Unavailable) != 3 {
			t.Fatal("native outcomes conflated", manifest)
		}
		if _, ok := store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); ok {
			t.Fatal("absence acquired normal descriptor")
		}
		narrative := NarrativeSurfaceProducer{Document: document, Template: serverTemplate(t)}
		var request SurfaceRequest
		productWalkSections(document, func(section *saga.Section) {
			for _, f := range section.Fragments {
				if request.Kind == "" && saga.IsOrdinaryNarrativeFragment(f) {
					request = NarrativeSurfaceRequest(f.Target)
				}
			}
		})
		ordinary, err := narrative.DescribeSurface(ctx, selected.View, request)
		if err != nil {
			return err
		}
		ordinary.Dependencies = []SurfaceRequest{NarrativeSurfaceRequest("urn:change-saga:test:fragment:missing-required")}
		if err = registry.Register(ordinary, narrative); err != nil {
			return err
		}
		broken, err := registry.Prepare(ctx, selected.View, SurfacePreparer{Store: store})
		if err == nil || broken.Version != 0 || len(registry.absences) != 1 {
			t.Fatal("unresolved required read became completed manifest/absence", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestStaticRouteNativeRedirectRepresentations(t *testing.T) {
	root, repo := termSaga(t)
	writeServerFile(t, filepath.Join(serverFeatureDir(root), "alpha.chapter", "chapter.json"), `{"version":2,"id":"alpha","title":"Alpha"}`)
	owner := &app{root: root, sourceDir: repo, template: serverTemplate(t)}
	document := owner.narrativeDocument(context.Background())
	if document == nil {
		t.Fatal("native document missing")
	}
	target := featureHref(serverFeature) + "#" + domID(saga.ChapterTarget("test", "alpha"))
	chapter := staticNativeRedirect("/chapters/alpha", target, true)
	urn := "urn:change-saga:test:feature:" + serverFeature
	record := staticNativeRedirect(recordLinkPrefix+url.PathEscape(urn), owner.recordPage(context.Background(), document, urn), false)
	mux := newMux(owner)
	for _, redirect := range []StaticRecordRedirect{chapter, record} {
		if err := redirect.Validate(); err != nil {
			t.Fatal(err)
		}
		for _, variant := range redirect.Responses {
			req := httptest.NewRequest(http.MethodGet, redirect.Path, nil)
			if variant.Representation == RepresentationHX {
				req.Header.Set("HX-Request", "true")
			}
			if variant.HXBoosted {
				req.Header.Set("HX-Boosted", "true")
			}
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, req)
			if response.Code != variant.Status || response.Header().Get("Location") != variant.Location || response.Header().Get("HX-Redirect") != variant.HXRedirect {
				t.Fatalf("native alias variant lost: %+v got %d %v", variant, response.Code, response.Header())
			}
		}
		invalid := redirect
		invalid.Responses = append([]StaticRedirectResponse{}, redirect.Responses...)
		invalid.Responses[0].Location = "/wrong"
		if invalid.Validate() == nil {
			t.Fatal("changed redirect metadata admitted")
		}
	}
	// Every alias remains a redirect contract, never a competing rendered page.
	if chapter.Status != 302 || chapter.HXStatus != 204 || !strings.Contains(chapter.Responses[1].HXRedirect, "#") {
		t.Fatal("chapter fragment/representations lost")
	}
	if reflect.DeepEqual(chapter.Responses, record.Responses) {
		t.Fatal("record and chapter native variants collapsed")
	}
}
