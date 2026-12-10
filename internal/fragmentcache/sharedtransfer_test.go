package fragmentcache

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Integration of the two accepted transport primitives, not another renderer.
func TestSharedTransferNativeRoundTrip(t *testing.T) {
	snapshot := identityContext()
	inputs := identityInputs()
	inputs.Renderer = Renderer{ID: "native-code-family", FormatVersion: 2}
	inputs.Surface.Representation = "code-inspector-html"
	body := []byte("<p>native continuation body</p>")
	descriptor := renderedDescriptor(t, inputs, body)
	descriptor.Status = http.StatusPartialContent
	descriptor.Headers = []Header{{Name: HeaderTotal, Value: "2"}, {Name: HeaderReturned, Value: "1"}, {Name: HeaderHasMore, Value: "true"}, {Name: HeaderNextCursor, Value: "exact-native-cursor"}}
	if snapshot.Renderer == descriptor.Renderer {
		t.Fatal("fixture must exercise distinct context and native producer renderers")
	}
	unit, err := NewSharedPublishUnit(snapshot, descriptor, body)
	if err != nil {
		t.Fatal(err)
	}
	origin := sharedPublishNewFake()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := unit.Publish(ctx, sharedPublishOptions(), origin); err != nil {
		t.Fatal(err)
	}
	var requestMu sync.Mutex
	var paths []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected method %s", r.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		requestMu.Lock()
		paths = append(paths, r.URL.EscapedPath())
		requestMu.Unlock()
		origin.mu.Lock()
		object, ok := origin.objects[strings.TrimPrefix(r.URL.Path, "/")]
		object.body = bytes.Clone(object.body)
		origin.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", object.media)
		w.Header().Set("Content-Length", strconv.Itoa(len(object.body)))
		_, _ = w.Write(object.body)
	}))
	defer server.Close()
	reader, err := NewSharedReader(SharedOptions{ReadBase: server.URL + "/team/project/", ReadTimeout: 2 * time.Second}, server.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	got := reader.Lookup(ctx, descriptor.Input, descriptor.Surface, descriptor.Renderer, nil)
	if got.Outcome != SharedReadHit || got.PersistenceCandidate == nil || got.Err != nil {
		t.Fatalf("published native fragment did not read: %+v", got)
	}
	if !reflect.DeepEqual(got.Fragment.Descriptor, descriptor) || !bytes.Equal(got.Fragment.Body, body) {
		t.Fatal("native status/media/headers/body changed in transport")
	}
	descriptorKey, _ := SharedDescriptorKey(descriptor.Input)
	objectKey, _ := SharedObjectKey(descriptor.Output)
	requestMu.Lock()
	firstPaths := append([]string{}, paths...)
	requestMu.Unlock()
	if !reflect.DeepEqual(firstPaths, []string{"/team/project/" + descriptorKey, "/team/project/" + objectKey}) {
		t.Fatalf("direct input lookup fetched a context entry or another namespace: %q", firstPaths)
	}
	got.Fragment.Body[0] = '!'
	if !bytes.Equal(got.PersistenceCandidate.Body, body) {
		t.Fatal("serving buffer mutation changed the persistence candidate")
	}
	local, _, _ := localStore(t)
	contextID := contextKey(t, snapshot)
	if err := local.PublishContext(ctx, contextID, got.PersistenceCandidate.Descriptor, got.PersistenceCandidate.Body); err != nil {
		t.Fatal(err)
	}
	requestMu.Lock()
	beforeLocal := len(paths)
	requestMu.Unlock()
	localHit := reader.Lookup(ctx, descriptor.Input, descriptor.Surface, descriptor.Renderer, local.Lookup)
	requestMu.Lock()
	afterLocal := len(paths)
	requestMu.Unlock()
	if localHit.Outcome != SharedReadHit || localHit.PersistenceCandidate != nil || beforeLocal != afterLocal {
		t.Fatal("verified normal-store hit performed a remote lookup")
	}
	prefetch := reader.Prefetch(ctx, snapshot, descriptor.Input, descriptor.Surface, descriptor.Renderer, nil)
	if prefetch.Outcome != SharedReadHit || !reflect.DeepEqual(prefetch.Fragment.Descriptor, descriptor) {
		t.Fatalf("valid separate producer renderer did not prefetch: %+v", prefetch)
	}
	wrong := reader.Prefetch(ctx, snapshot, descriptor.Input, descriptor.Surface, snapshot.Renderer, nil)
	if wrong.Outcome != SharedReadIncompatible {
		t.Fatalf("wrong expected native renderer was accepted: %+v", wrong)
	}
	newSnapshot := snapshot
	newSnapshot.Snapshot.Commit = strings.Repeat("b", 40)
	missing := reader.Prefetch(ctx, newSnapshot, descriptor.Input, descriptor.Surface, descriptor.Renderer, nil)
	if missing.Outcome != SharedReadNotFound {
		t.Fatalf("unpublished context entry was fabricated: %+v", missing)
	}
	unchanged := reader.Lookup(ctx, descriptor.Input, descriptor.Surface, descriptor.Renderer, nil)
	if unchanged.Outcome != SharedReadHit {
		t.Fatal("absent new-commit entry prevented unchanged-input reuse")
	}
	newUnit, err := NewSharedPublishUnit(newSnapshot, descriptor, body)
	if err != nil {
		t.Fatal(err)
	}
	if err := newUnit.Publish(ctx, sharedPublishOptions(), origin); err != nil {
		t.Fatal(err)
	}
	origin.mu.Lock()
	puts := 0
	for _, operation := range origin.trace {
		if strings.HasPrefix(operation, "PUT ") {
			puts++
		}
	}
	origin.mu.Unlock()
	if puts != 4 { // Three initial records, then only the new context entry.
		t.Fatalf("unchanged bytes/descriptors were uploaded again: %d PUTs", puts)
	}
}
