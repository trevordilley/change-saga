package server

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// Upload already acquires the committed inputs. Unrequested live pages/prose
// must not start a second acquisition, but an actual local request still sees
// current working-tree data, including an edit made after publication began.
func TestUploadWarmupLeavesLiveRequestsLazyAndFresh(t *testing.T) {
	a, counts, _, _ := narrativeWarmFixture(t)
	a.shared = fragmentcache.SharedOptions{UploadBucket: "test-bucket"}
	var speculative []string
	a.warmCaches(context.Background(), http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		speculative = append(speculative, r.URL.RequestURI())
	}))
	if len(speculative) != 0 || counts.capture.Load() != 0 {
		t.Fatalf("upload also warmed live pages/prose: %v, %d captures", speculative, counts.capture.Load())
	}
	handler := newMux(a)
	if body := getPlain(t, handler, "/"); !strings.Contains(body, "Warm") {
		t.Fatal("upload mode did not serve the requested live page")
	}
	writeServerFile(t, filepath.Join(a.root, "saga.json"), `{"version":5,"id":"warm","title":"Edited working title","source":{"repository":"https://example.test/warm.git"}}`)
	if body := getPlain(t, handler, "/"); !strings.Contains(body, "Edited working title") {
		t.Fatal("upload mode served a live page from before the working-tree edit")
	}
}
