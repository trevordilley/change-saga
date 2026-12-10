package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/planstore"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestSharedPlanLiveKeepsPreparedEssaysAndConditionalRead(t *testing.T) {
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	_, err := planstore.AddTask(fixture.root, "first", saga.TaskManifest{ID: "essay", Title: "Keep the essay", Story: "urn:change-saga:" + serverSagaID(t, fixture.root) + ":story:missing"}, nil, "# Owned essay\n\nShared **prepared text**.\n")
	if err != nil {
		t.Fatal(err)
	}
	application, handler := reviewApp(t, fixture, gitdiff.Range{})
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: fixture.root})
	if err != nil {
		t.Fatal(err)
	}
	lookups, renders := 0, 0
	application.narratives.cache = narrativeLookupFunc(func(input fragmentcache.InputKey, surface fragmentcache.Surface, renderer fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		lookups++
		return cache.Lookup(input, surface, renderer)
	})
	owner := &fragmentPersistence{ctx: t.Context(), accepting: true, queue: make(chan preparedNarrativeFragment, 4), pending: map[fragmentcache.ContextKey]int{}, namespace: fragmentcache.Namespace{Kind: fragmentcache.LocalNamespace, ID: "merged-plan-live"}}
	application.fragmentPersistence = owner
	read := func(path, etag string) *httptest.ResponseRecorder {
		t.Helper()
		ctx := context.WithValue(t.Context(), surfaceRenderObserverKey{}, func(event surfaceRenderEvent) {
			if event.Kind == string(surfacePlanTaskEssay) {
				renders++
			}
		})
		request := httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx)
		request.Header.Set("If-None-Match", etag)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	first := read("/plans/first/tasks-state", "")
	if first.Code != http.StatusOK || !strings.Contains(first.Body.String(), "Owned essay") || renders != 1 || len(owner.queue) != 1 || !first.Flushed {
		t.Fatalf("initial Live response: status=%d renders=%d handoffs=%d flushed=%v", first.Code, renders, len(owner.queue), first.Flushed)
	}
	ready := <-owner.queue
	if _, hit := cache.Lookup(ready.Descriptor.Input, ready.Descriptor.Surface, ready.Descriptor.Renderer); hit {
		t.Fatal("HTTP preparation persisted synchronously")
	}
	if err := cache.PublishContext(t.Context(), ready.Entry.Context, ready.Descriptor, ready.Body); err != nil {
		t.Fatal(err)
	}
	before := lookups
	unchanged := read("/plans/first/tasks-state", first.Header().Get("ETag"))
	if unchanged.Code != http.StatusNotModified || unchanged.Body.Len() != 0 || lookups != before || renders != 1 || len(owner.queue) != 0 {
		t.Fatalf("conditional hit prepared essays: status=%d lookups=%d->%d renders=%d handoffs=%d", unchanged.Code, before, lookups, renders, len(owner.queue))
	}
	page := read("/plans/first/tasks?live=1", "")
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Owned essay") || !strings.Contains(page.Body.String(), "data-plan-live-url") || lookups <= before || renders != 1 || len(owner.queue) != 1 || !page.Flushed {
		t.Fatalf("native Tasks page lost prepared reuse: status=%d lookups=%d renders=%d handoffs=%d", page.Code, lookups, renders, len(owner.queue))
	}
}
