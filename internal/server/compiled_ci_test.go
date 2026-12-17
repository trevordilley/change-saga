package server

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDeckViewerValidatorsWorkOverHTTP(t *testing.T) {
	root := writeAppNavSaga(t)
	server := httptest.NewServer(newMux(&app{root: root, sourceDir: root, template: serverTemplate(t)}))
	defer server.Close()
	// A recorder accepts invalid header bytes; the real transport must reject
	// an ETag containing the documentation/history key's NUL separator.
	response, err := server.Client().Get(server.URL + "/decks")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != http.StatusOK || !bytes.Contains(body, []byte("data-deck-slide")) {
		t.Fatalf("deck response %d %q: %v", response.StatusCode, body, err)
	}
	etag := response.Header.Get("ETag")
	if etag == "" || strings.ContainsRune(etag, '\x00') {
		t.Fatalf("invalid ETag %q", etag)
	}
	request, _ := http.NewRequest(http.MethodGet, server.URL+"/decks", nil)
	request.Header.Set("If-None-Match", etag)
	response, err = server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNotModified {
		t.Fatalf("unchanged decks returned %d", response.StatusCode)
	}
}

func TestContentFreshnessHasBoundedAllocations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large-evidence.json")
	contents := bytes.Repeat([]byte("evidence"), 512*1024)
	if err := os.WriteFile(path, contents, 0600); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("%x", sha256.Sum256(contents))
	if got, err := contentChangeStamp(path); err != nil || got != want {
		t.Fatalf("freshness hash %q: %v", got, err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	got, err := contentChangeStamp(path)
	runtime.ReadMemStats(&after)
	if err != nil || got != want {
		t.Fatalf("freshness hash %q: %v", got, err)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 256*1024 {
		t.Fatalf("hashing %d input bytes allocated %d bytes", len(contents), allocated)
	}
}
