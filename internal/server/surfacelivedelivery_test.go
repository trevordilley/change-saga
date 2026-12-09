package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
)

type nativeDeliveryRecorder struct {
	*httptest.ResponseRecorder
	beforeFlush func()
}

func (w *nativeDeliveryRecorder) Flush() {
	w.beforeFlush()
	w.ResponseRecorder.Flush()
}

func TestNativePlanAndInspectorPublishOnlyAfterDelivery(t *testing.T) {
	f := newStaticCacheAcceptanceFixture(t)
	for _, path := range []string{f.Paths[2], f.Paths[4]} {
		t.Run(path, func(t *testing.T) {
			owner := &fragmentPersistence{ctx: t.Context(), accepting: true, queue: make(chan preparedNarrativeFragment, 32), pending: map[fragmentcache.ContextKey]int{}, namespace: fragmentcache.Namespace{Kind: fragmentcache.LocalNamespace, ID: "native-delivery"}}
			lookups := 0
			a := &app{root: f.Root, sourceDir: f.Repo, template: serverTemplate(t), rng: gitdiff.Range{Against: f.Base, Head: f.Revision}, fragmentPersistence: owner}
			a.narratives.cache = narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
				lookups++
				return fragmentcache.Fragment{}, false
			})
			flushed := false
			rr := &nativeDeliveryRecorder{ResponseRecorder: httptest.NewRecorder(), beforeFlush: func() {
				if len(owner.queue) != 0 {
					t.Fatal("optional publication preceded native flush")
				}
				flushed = true
			}}
			newMux(a).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
			if rr.Code != 200 || rr.Body.Len() == 0 || !flushed || lookups == 0 || len(owner.queue) == 0 {
				t.Fatalf("native delivery/owned intake: status=%d bytes=%d flushed=%t lookups=%d queued=%d", rr.Code, rr.Body.Len(), flushed, lookups, len(owner.queue))
			}
			for len(owner.queue) > 0 {
				ready := <-owner.queue
				if ready.Entry == nil || ready.Descriptor.Validate() != nil || len(ready.Body) == 0 {
					t.Fatal("optional intake lost completed owned result")
				}
			}
		})
	}
}

func TestNativeInspectorFailuresAndProvisionalRemainUncacheable(t *testing.T) {
	f := newStaticCacheAcceptanceFixture(t)
	pinURL, err := url.Parse(f.Paths[4])
	if err != nil {
		t.Fatal(err)
	}
	target := pinURL.Query().Get("target")
	missing := "sha256:" + strings.Repeat("0", 64)
	cases := []struct {
		path    string
		status  int
		message string
	}{
		{"/api/documentation?" + url.Values{"target": {target}, "content_digest": {missing}}.Encode(), 404, "The referenced definition or revision is missing. The saved link has not been replaced."},
		{"/api/documentation?target=wrong", 400, "Invalid documentation reference"},
		{f.Paths[5] + "&relationship=missing", 404, "The relationship is missing from the saved revision."},
		{"/api/whiteboard-element?board=actions&element=owner", 400, "An exact whiteboard content digest and element are required."},
		{"/api/whiteboard-element?board=actions&element=owner&content_digest=" + url.QueryEscape(missing), 409, "The whiteboard changed since this page was opened. Reload it before inspecting replacement evidence."},
		{"/api/technical-usages?target=wrong", 400, "Invalid definition reference"},
		{"/api/technical-usages?target=urn:change-saga:test:component:absent", 404, "The definition is missing."},
	}
	owner := &fragmentPersistence{ctx: t.Context(), accepting: true, queue: make(chan preparedNarrativeFragment, 32), pending: map[fragmentcache.ContextKey]int{}, namespace: fragmentcache.Namespace{Kind: fragmentcache.LocalNamespace, ID: "native-ineligible"}}
	lookups := 0
	a := &app{root: f.Root, sourceDir: filepath.Join(t.TempDir(), "missing-source"), template: serverTemplate(t), fragmentPersistence: owner}
	a.narratives.cache = narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		lookups++
		return fragmentcache.Fragment{}, false
	})
	mux := newMux(a)
	for _, tc := range cases {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rr.Code != tc.status || rr.Body.String() != tc.message+"\n" {
			t.Fatalf("native failure %s: %d %q", tc.path, rr.Code, rr.Body.String())
		}
	}
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, f.Paths[4], nil))
	if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rr.Body.String(), "unavailable") {
		t.Fatalf("provisional diagnostic was not readable: %d %s", rr.Code, rr.Body.String())
	}
	if lookups != 0 || len(owner.queue) != 0 {
		t.Fatalf("ineligible native read reached successful cache lookup/publication: lookups=%d queue=%d", lookups, len(owner.queue))
	}
}
