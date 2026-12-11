package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestPlanDataModelSharesFullSnapshot(t *testing.T) {
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "first")
	a, handler := reviewApp(t, fixture, gitdiff.Range{})
	before := saga.FullLoadCount()
	for range 2 {
		page := getPage(t, handler, "/plans/first/data-model")
		if !strings.Contains(page.Body.String(), "Plan first") {
			t.Fatal("the cached page lost its Plan heading")
		}
	}
	if loads := saga.FullLoadCount() - before; loads != 1 {
		t.Fatalf("two data-model pages loaded the full Saga %d times; want 1", loads)
	}
	document := a.fullDocument(context.Background())
	plan := document.FindPlan("first").PlanManifest
	plan.Title = "Changed working-tree title"
	writeServerJSON(t, filepath.Join(saga.PlanDir(fixture.root, "first"), saga.PlanManifestName), plan)
	page := getPage(t, handler, "/plans/first/data-model")
	if !strings.Contains(page.Body.String(), plan.Title) {
		t.Fatal("the next request reused the old Plan after an edit")
	}
	if loads := saga.FullLoadCount() - before; loads != 2 {
		t.Fatalf("editing the Plan caused %d full loads; want 2 total", loads)
	}
}

func TestFullSnapshotTracksFilesOutsideDocumentation(t *testing.T) {
	fixture := newServerReviewFixture(t)
	a, handler := reviewApp(t, fixture, gitdiff.Range{})
	addServerPlan(t, fixture.root, "first")
	getPage(t, handler, "/plans/first/data-model")
	files := a.sagaFiles(context.Background())
	before := saga.FullLoadCount()
	broken := filepath.Join(fixture.root, "___claims", "broken.json")
	writeServerFile(t, broken, "{")
	if a.sagaFiles(context.Background()) != files {
		t.Fatal("the fixture must edit a file omitted from the documentation key")
	}
	for range 2 {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/plans/first/data-model", nil))
		if response.Code != http.StatusInternalServerError {
			t.Fatalf("invalid full-document authoring reused cached success: %d", response.Code)
		}
	}
	if loads := saga.FullLoadCount() - before; loads != 1 {
		t.Fatalf("the same invalid files caused %d loads; want 1", loads)
	}
	if err := os.Remove(broken); err != nil {
		t.Fatal(err)
	}
	getPage(t, handler, "/plans/first/data-model")
	if loads := saga.FullLoadCount() - before; loads != 2 {
		t.Fatalf("repairing the files caused %d loads; want 2 total", loads)
	}
}

func TestConcurrentFullSnapshotReadsShareOneLoad(t *testing.T) {
	fixture := newServerReviewFixture(t)
	a, _ := reviewApp(t, fixture, gitdiff.Range{})
	before := saga.FullLoadCount()
	documents := make([]*saga.Saga, 12)
	var readers sync.WaitGroup
	for i := range documents {
		readers.Go(func() { documents[i] = a.fullDocument(context.Background()) })
	}
	readers.Wait()
	for _, document := range documents {
		if document == nil || document != documents[0] {
			t.Fatal("concurrent requests did not share one valid document")
		}
	}
	if loads := saga.FullLoadCount() - before; loads != 1 {
		t.Fatalf("concurrent readers loaded the full Saga %d times; want 1", loads)
	}
}
