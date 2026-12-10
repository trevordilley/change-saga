package fragmentcache

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Every successful test fixture is an actual TLS GET in the normalized prefix.
// The log records ordered paths/counts, including failed-chain early exits.
type sharedReadFixture struct {
	server *httptest.Server
	reader *SharedReader
	mu     sync.Mutex
	paths  []string
}

func newSharedReadFixture(t *testing.T, timeout time.Duration, handler http.HandlerFunc) *sharedReadFixture {
	t.Helper()
	f := &sharedReadFixture{}
	f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.paths = append(f.paths, r.Method+" "+r.URL.EscapedPath())
		f.mu.Unlock()
		handler(w, r)
	}))
	t.Cleanup(f.server.Close)
	var err error
	f.reader, err = NewSharedReader(SharedOptions{ReadBase: f.server.URL + "/team/project/", ReadTimeout: timeout}, f.server.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.reader.client.CloseIdleConnections)
	return f
}

func (f *sharedReadFixture) wantPaths(t *testing.T, keys ...string) {
	t.Helper()
	want := make([]string, len(keys))
	for i, key := range keys {
		want[i] = "GET /team/project/" + key
	}
	f.mu.Lock()
	got := append([]string{}, f.paths...)
	f.mu.Unlock()
	t.Logf("TLS request count=%d paths=%q", len(got), got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("requests=%q, want %q", got, want)
	}
}

func sharedReadKeys(d Descriptor) (string, string) {
	descriptor, _ := SharedDescriptorKey(d.Input)
	object, _ := SharedObjectKey(d.Output)
	return descriptor, object
}

func sharedReadServe(d Descriptor, body []byte) http.HandlerFunc {
	descriptorKey, objectKey := sharedReadKeys(d)
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/team/project/" + descriptorKey:
			w.Header().Set("Content-Type", SharedRecordMediaType)
			_ = json.NewEncoder(w).Encode(d)
		case "/team/project/" + objectKey:
			w.Header().Set("Content-Type", SharedObjectMediaType)
			_, _ = w.Write(body)
		default:
			http.NotFound(w, r)
		}
	}
}

func sharedReadLookup(r *SharedReader, d Descriptor, local SharedLocalLookup) SharedReadResult {
	return r.Lookup(context.Background(), d.Input, d.Surface, d.Renderer, local)
}

func sharedReadWantOutcome(t *testing.T, result SharedReadResult, want SharedReadOutcome) {
	t.Helper()
	if result.Outcome != want {
		t.Fatalf("outcome=%q err=%v, want %q", result.Outcome, result.Err, want)
	}
	if want != SharedReadHit && (result.Err == nil || result.PersistenceCandidate != nil || result.Fragment.Body != nil) {
		t.Fatalf("miss exposed candidate/bytes or lost diagnostic: %+v", result)
	}
}

func sharedReadWantHit(t *testing.T, result SharedReadResult, d Descriptor, body []byte, remote bool) {
	t.Helper()
	sharedReadWantOutcome(t, result, SharedReadHit)
	if result.Err != nil || !bytes.Equal(result.Fragment.Body, body) || result.Fragment.ContentType != d.ContentType || !reflect.DeepEqual(result.Fragment.Descriptor, d) {
		t.Fatalf("wrong native hit: %+v", result)
	}
	if (result.PersistenceCandidate != nil) != remote {
		t.Fatalf("candidate=%v remote=%v", result.PersistenceCandidate, remote)
	}
	if remote && !reflect.DeepEqual(result.Fragment, *result.PersistenceCandidate) {
		t.Fatal("persistence candidate differs from verified native response")
	}
}

// Include file contents, modes and mtimes: a lookup must create, rewrite and
// chmod nothing, including owner/authored source files.
func sharedReadTree(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		var body []byte
		if !entry.IsDir() {
			body, err = os.ReadFile(p)
			if err != nil {
				return err
			}
		}
		files[p] = fmt.Sprintf("%v %d %x", info.Mode(), info.ModTime().UnixNano(), body)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestSharedReadLocalHitZeroHTTPAndNoMutation(t *testing.T) {
	body := []byte("<p>local owned bytes</p>")
	d := renderedDescriptor(t, identityInputs(), body)
	s, owner, _ := localStore(t)
	if err := s.Publish(contextKey(t, identityContext()), d, body); err != nil {
		t.Fatal(err)
	}
	f := newSharedReadFixture(t, time.Second, func(w http.ResponseWriter, r *http.Request) { t.Error("local hit made HTTP request") })
	before := sharedReadTree(t, s.Root())
	authored := sharedReadTree(t, owner.SagaRoot)
	// A held writer lock cannot block this normal Store.Lookup callback.
	s.mutation.Lock()
	result := sharedReadLookup(f.reader, d, s.Lookup)
	s.mutation.Unlock()
	sharedReadWantHit(t, result, d, body, false)
	if !reflect.DeepEqual(before, sharedReadTree(t, s.Root())) || !reflect.DeepEqual(authored, sharedReadTree(t, owner.SagaRoot)) {
		t.Fatal("lookup mutated cache or authored source")
	}
	// Prefetch local hit also requires no committed entry lookup.
	sharedReadWantHit(t, f.reader.Prefetch(context.Background(), identityContext(), d.Input, d.Surface, d.Renderer, s.Lookup), d, body, false)
	f.wantPaths(t)
	if err := os.RemoveAll(s.Root()); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(owner.SagaRoot); err != nil {
		t.Fatal(err)
	}
	sharedReadWantHit(t, result, d, body, false)
}

func TestSharedReadDirectInputWithoutContextNewCommitAndOwnedCandidate(t *testing.T) {
	body := []byte("<p>native ready</p>\n")
	d := renderedDescriptor(t, identityInputs(), body)
	d.Status = 201
	d.Headers = []Header{{Name: HeaderVary, Value: "HX-Request, HX-Target"}, {Name: HeaderHasMore, Value: "false"}}
	f := newSharedReadFixture(t, time.Second, sharedReadServe(d, body))
	s, owner, _ := localStore(t)
	before := sharedReadTree(t, s.Root())
	authored := sharedReadTree(t, owner.SagaRoot)
	first := sharedReadLookup(f.reader, d, s.Lookup)
	sharedReadWantHit(t, first, d, body, true)
	// A different selected commit has no context entry at the server or locally.
	// Current captured inputs stay equal: no render callback exists in this API.
	newContext := identityContext()
	newContext.Snapshot.Commit = strings.Repeat("b", 40)
	if contextKey(t, newContext) == contextKey(t, identityContext()) {
		t.Fatal("expected distinct commit contexts")
	}
	sharedReadWantHit(t, sharedReadLookup(f.reader, d, s.Lookup), d, body, true)
	descriptorKey, objectKey := sharedReadKeys(d)
	f.wantPaths(t, descriptorKey, objectKey, descriptorKey, objectKey)
	if !reflect.DeepEqual(before, sharedReadTree(t, s.Root())) || !reflect.DeepEqual(authored, sharedReadTree(t, owner.SagaRoot)) {
		t.Fatal("remote hit persisted before response")
	}
	first.Fragment.Body[0] = '!'
	first.Fragment.Descriptor.Headers[0].Value = "HX-Request"
	if !bytes.Equal(first.PersistenceCandidate.Body, body) || !reflect.DeepEqual(first.PersistenceCandidate.Descriptor, d) {
		t.Fatal("response mutation changed independent persistence candidate")
	}
	if err := os.RemoveAll(s.Root()); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(owner.SagaRoot); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.PersistenceCandidate.Body, body) {
		t.Fatal("cleanup invalidated owned candidate")
	}
}

func TestSharedReadCapturedDirtyInputsAndUnrelatedStability(t *testing.T) {
	body := []byte("native original")
	inputs := identityInputs()
	d := renderedDescriptor(t, inputs, body)
	descriptorKey, objectKey := sharedReadKeys(d)
	for _, index := range []int{0, 1} {
		t.Run(inputs.Values[index].Name, func(t *testing.T) {
			changed := identityInputs()
			changed.Values[index].Value = []byte("dirty consumed value at unchanged HEAD")
			expected := d
			expected.Input = inputKey(t, changed)
			key, _ := SharedDescriptorKey(expected.Input)
			f := newSharedReadFixture(t, time.Second, func(w http.ResponseWriter, r *http.Request) {
				// Even a misrouted old descriptor at the newly expected address misses.
				w.Header().Set("Content-Type", SharedRecordMediaType)
				_ = json.NewEncoder(w).Encode(d)
			})
			sharedReadWantOutcome(t, sharedReadLookup(f.reader, expected, nil), SharedReadIncompatible)
			f.wantPaths(t, key)
		})
	}
	f := newSharedReadFixture(t, time.Second, sharedReadServe(d, body))
	// A change to a value outside the consumed input schema cannot change its key.
	unrelated := []byte("unrelated dirty file")
	unrelated[0] = '!'
	if inputKey(t, inputs) != d.Input {
		t.Fatal("unrelated dirty content affected current input")
	}
	sharedReadWantHit(t, sharedReadLookup(f.reader, d, nil), d, body, true)
	f.wantPaths(t, descriptorKey, objectKey)
}

func TestSharedReadRejectsIncompatibleDescriptor(t *testing.T) {
	body := []byte("ready")
	d := renderedDescriptor(t, identityInputs(), body)
	key, _ := SharedDescriptorKey(d.Input)
	for name, mutate := range map[string]func(*Descriptor){
		"schema":                   func(d *Descriptor) { d.Version++ },
		"input":                    func(d *Descriptor) { d.Input = InputKey("input:v1:sha256:" + strings.Repeat("a", 64)) },
		"renderer":                 func(d *Descriptor) { d.Renderer.ID += "-other" },
		"renderer format":          func(d *Descriptor) { d.Renderer.FormatVersion++ },
		"surface":                  func(d *Descriptor) { d.Surface.Target += ":other" },
		"representation":           func(d *Descriptor) { d.Surface.Representation += "-stub" },
		"representation version":   func(d *Descriptor) { d.Surface.Version++ },
		"missing dependencies":     func(d *Descriptor) { d.Dependencies = nil },
		"unsupported dependencies": func(d *Descriptor) { d.Dependencies = []OutputDigest{DigestOutput([]byte("dependency"))} },
		"invalid output digest":    func(d *Descriptor) { d.Output = "bad" },
		"loading status":           func(d *Descriptor) { d.Status = 202 },
		"redirect status":          func(d *Descriptor) { d.Status = 302 },
		"unknown metadata":         func(d *Descriptor) { d.Headers = []Header{{Name: "Set-Cookie", Value: "secret"}} },
		"invalid header":           func(d *Descriptor) { d.Headers = []Header{{Name: HeaderHasMore, Value: "yes"}} },
	} {
		t.Run(name, func(t *testing.T) {
			changed := d
			mutate(&changed)
			f := newSharedReadFixture(t, time.Second, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", SharedRecordMediaType)
				_ = json.NewEncoder(w).Encode(changed)
			})
			sharedReadWantOutcome(t, sharedReadLookup(f.reader, d, nil), SharedReadIncompatible)
			f.wantPaths(t, key)
		})
	}
}

func TestSharedReadStrictRecordsAndTransportMedia(t *testing.T) {
	d := renderedDescriptor(t, identityInputs(), []byte("body"))
	record, _ := json.Marshal(d)
	key, _ := SharedDescriptorKey(d.Input)
	for _, tc := range []struct {
		name, media, encoding string
		body                  []byte
	}{
		{name: "trailing record", media: SharedRecordMediaType, body: append(bytes.Clone(record), record...)},
		{name: "unknown field", media: SharedRecordMediaType, body: append([]byte(`{"future":true,`), record[1:]...)},
		{name: "duplicate field", media: SharedRecordMediaType, body: append([]byte(`{"version":1,`), record[1:]...)},
		{name: "case insensitive field", media: SharedRecordMediaType, body: bytes.Replace(record, []byte(`"version"`), []byte(`"Version"`), 1)},
		{name: "nested duplicate", media: SharedRecordMediaType, body: bytes.Replace(record, []byte(`"surface":{`), []byte(`"surface":{"version":1,`), 1)},
		{name: "malformed", media: SharedRecordMediaType, body: []byte(`{"version":`)},
		{name: "null", media: SharedRecordMediaType, body: []byte("null")},
		{name: "non UTF8", media: SharedRecordMediaType, body: []byte{'"', 0xff, '"'}},
		{name: "missing media", body: record},
		{name: "native media as container", media: "text/html", body: record},
		{name: "malformed media", media: "application/json; charset", body: record},
		{name: "encoded", media: SharedRecordMediaType, encoding: "gzip", body: record},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSharedReadFixture(t, time.Second, func(w http.ResponseWriter, r *http.Request) {
				w.Header()["Content-Type"] = []string{tc.media}
				if tc.encoding != "" {
					w.Header().Set("Content-Encoding", tc.encoding)
				}
				_, _ = w.Write(tc.body)
			})
			sharedReadWantOutcome(t, sharedReadLookup(f.reader, d, nil), SharedReadIncompatible)
			f.wantPaths(t, key)
		})
	}
}

func TestSharedReadNotFoundMissingObjectUnavailableAndCorrupt(t *testing.T) {
	body := []byte("body")
	d := renderedDescriptor(t, identityInputs(), body)
	descriptorKey, objectKey := sharedReadKeys(d)
	for _, tc := range []struct {
		name                           string
		descriptorStatus, objectStatus int
		media                          string
		body                           []byte
		want                           SharedReadOutcome
		object                         bool
	}{
		{name: "descriptor 404", descriptorStatus: 404, want: SharedReadNotFound},
		{name: "descriptor 503", descriptorStatus: 503, want: SharedReadUnavailable},
		{name: "descriptor forbidden", descriptorStatus: 403, want: SharedReadUnavailable},
		{name: "object 404", objectStatus: 404, want: SharedReadIncompatible, object: true},
		{name: "object 503", objectStatus: 503, want: SharedReadUnavailable, object: true},
		{name: "corrupt object", media: SharedObjectMediaType, body: []byte("wrong"), want: SharedReadIncompatible, object: true},
		{name: "object native media", media: d.ContentType, body: body, want: SharedReadIncompatible, object: true},
		{name: "object empty", media: SharedObjectMediaType, want: SharedReadIncompatible, object: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSharedReadFixture(t, time.Second, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/team/project/"+descriptorKey {
					if tc.descriptorStatus != 0 {
						w.WriteHeader(tc.descriptorStatus)
						return
					}
					w.Header().Set("Content-Type", SharedRecordMediaType)
					_ = json.NewEncoder(w).Encode(d)
					return
				}
				w.Header().Set("Content-Type", tc.media)
				if tc.objectStatus != 0 {
					w.WriteHeader(tc.objectStatus)
					return
				}
				_, _ = w.Write(tc.body)
			})
			sharedReadWantOutcome(t, sharedReadLookup(f.reader, d, nil), tc.want)
			if tc.object {
				f.wantPaths(t, descriptorKey, objectKey)
			} else {
				f.wantPaths(t, descriptorKey)
			}
		})
	}
}

func TestSharedReadFramingAndStreamLimits(t *testing.T) {
	body := []byte("stream body")
	d := renderedDescriptor(t, identityInputs(), body)
	descriptorKey, objectKey := sharedReadKeys(d)
	for _, tc := range []struct {
		name    string
		object  bool
		framing string
		want    SharedReadOutcome
	}{
		{name: "record declared oversize", framing: "oversize", want: SharedReadIncompatible},
		{name: "object declared oversize", object: true, framing: "oversize", want: SharedReadIncompatible},
		{name: "record truncated", framing: "truncated", want: SharedReadIncompatible},
		{name: "object truncated", object: true, framing: "truncated", want: SharedReadIncompatible},
		{name: "record chunked oversize", framing: "chunked oversize", want: SharedReadIncompatible},
		{name: "object chunked oversize", object: true, framing: "chunked oversize", want: SharedReadIncompatible},
		{name: "record chunked", framing: "chunked", want: SharedReadHit},
		{name: "object chunked", object: true, framing: "chunked", want: SharedReadHit},
		{name: "record broken chunk", framing: "broken chunk", want: SharedReadIncompatible},
		{name: "object broken chunk", object: true, framing: "broken chunk", want: SharedReadIncompatible},
		{name: "record invalid length", framing: "invalid length", want: SharedReadUnavailable},
		{name: "record conflicting lengths", framing: "conflicting lengths", want: SharedReadUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSharedReadFixture(t, 4*time.Second, func(w http.ResponseWriter, r *http.Request) {
				isObject := r.URL.Path == "/team/project/"+objectKey
				if isObject != tc.object {
					sharedReadServe(d, body)(w, r)
					return
				}
				media, limit := SharedRecordMediaType, MaxSharedRecordBytes
				data, _ := json.Marshal(d)
				if isObject {
					media, limit, data = SharedObjectMediaType, MaxSharedObjectBytes, body
				}
				w.Header().Set("Content-Type", media)
				switch tc.framing {
				case "oversize":
					w.Header().Set("Content-Length", strconv.FormatInt(limit+1, 10))
					w.WriteHeader(200)
				case "truncated":
					w.Header().Set("Content-Length", strconv.Itoa(len(data)+10))
					_, _ = w.Write(data)
				case "chunked", "chunked oversize":
					w.WriteHeader(200)
					w.(http.Flusher).Flush()
					if tc.framing == "chunked" {
						_, _ = w.Write(data)
						return
					}
					block := bytes.Repeat([]byte{'x'}, 32<<10)
					for remaining := limit + 1; remaining > 0; {
						n := min(int64(len(block)), remaining)
						if _, err := w.Write(block[:n]); err != nil {
							return
						}
						remaining -= n
					}
				case "broken chunk", "invalid length", "conflicting lengths":
					conn, rw, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					defer conn.Close()
					framing := "Transfer-Encoding: chunked\r\n"
					payload := "5\r\nab"
					if tc.framing == "invalid length" {
						framing, payload = "Content-Length: nope\r\n", ""
					}
					if tc.framing == "conflicting lengths" {
						framing, payload = "Content-Length: 1\r\nContent-Length: 2\r\n", "x"
					}
					_, _ = fmt.Fprintf(rw, "HTTP/1.1 200 OK\r\nContent-Type: %s\r\n%sConnection: close\r\n\r\n%s", media, framing, payload)
					_ = rw.Flush()
				}
			})
			result := sharedReadLookup(f.reader, d, nil)
			sharedReadWantOutcome(t, result, tc.want)
			if tc.want == SharedReadHit {
				sharedReadWantHit(t, result, d, body, true)
			}
			if tc.object || tc.want == SharedReadHit {
				f.wantPaths(t, descriptorKey, objectKey)
			} else {
				f.wantPaths(t, descriptorKey)
			}
		})
	}
}

func TestSharedReadVerifiedLocalObjectAfterDescriptorAndGCRace(t *testing.T) {
	body := []byte("verified local object")
	d := renderedDescriptor(t, identityInputs(), body)
	descriptorKey, objectKey := sharedReadKeys(d)
	for _, evict := range []bool{false, true} {
		t.Run(fmt.Sprintf("evict=%v", evict), func(t *testing.T) {
			s, _, _ := localStore(t)
			if err := s.Publish(contextKey(t, identityContext()), d, body); err != nil {
				t.Fatal(err)
			}
			var calls int
			local := func(input InputKey, surface Surface, renderer Renderer) (Fragment, bool) {
				calls++
				if calls == 1 {
					return Fragment{}, false
				} // Caller already observed a miss.
				if evict {
					if err := os.Remove(s.objectPath(d.Output)); err != nil {
						t.Fatal(err)
					}
				}
				return s.Lookup(input, surface, renderer)
			}
			f := newSharedReadFixture(t, time.Second, sharedReadServe(d, body))
			// Hold the actual mutation lock throughout the shared/local read chain.
			s.mutation.Lock()
			result := sharedReadLookup(f.reader, d, local)
			s.mutation.Unlock()
			sharedReadWantHit(t, result, d, body, true)
			if evict {
				f.wantPaths(t, descriptorKey, objectKey)
			} else {
				f.wantPaths(t, descriptorKey)
			}
		})
	}
}

func TestSharedReadPrefetchExactCommittedEntry(t *testing.T) {
	body := []byte("committed native bytes")
	d := renderedDescriptor(t, identityInputs(), body)
	snapshot := identityContext()
	key := contextKey(t, snapshot)
	entryKey, _ := SharedEntryKey(key, d.Surface)
	descriptorKey, objectKey := sharedReadKeys(d)
	entry := Entry{Version: IdentityVersion, Context: key, Surface: d.Surface, Input: d.Input}
	for name, mutate := range map[string]func(*Entry){
		"hit":           func(e *Entry) {},
		"wrong context": func(e *Entry) { e.Context = ContextKey("context:v1:sha256:" + strings.Repeat("b", 64)) },
		"wrong surface": func(e *Entry) { e.Surface.Target += ":other" },
		"wrong input":   func(e *Entry) { e.Input = InputKey("input:v1:sha256:" + strings.Repeat("b", 64)) },
		"wrong schema":  func(e *Entry) { e.Version++ },
	} {
		t.Run(name, func(t *testing.T) {
			changed := entry
			mutate(&changed)
			f := newSharedReadFixture(t, time.Second, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/team/project/"+entryKey {
					w.Header().Set("Content-Type", SharedRecordMediaType)
					_ = json.NewEncoder(w).Encode(changed)
					return
				}
				sharedReadServe(d, body)(w, r)
			})
			result := f.reader.Prefetch(context.Background(), snapshot, d.Input, d.Surface, d.Renderer, nil)
			if name == "hit" {
				sharedReadWantHit(t, result, d, body, true)
				f.wantPaths(t, entryKey, descriptorKey, objectKey)
			} else {
				sharedReadWantOutcome(t, result, SharedReadIncompatible)
				f.wantPaths(t, entryKey)
			}
		})
	}
	f := newSharedReadFixture(t, time.Second, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	sharedReadWantOutcome(t, f.reader.Prefetch(context.Background(), snapshot, d.Input, d.Surface, d.Renderer, nil), SharedReadNotFound)
	f.wantPaths(t, entryKey)
	snapshot.Snapshot = SnapshotIdentity{Kind: LocalObservation, Observation: "dirty"}
	sharedReadWantOutcome(t, f.reader.Prefetch(context.Background(), snapshot, d.Input, d.Surface, d.Renderer, nil), SharedReadIncompatible)
	f.wantPaths(t, entryKey)
}

func TestSharedReadDeadlineHeadersBodyAndCombinedChain(t *testing.T) {
	body := []byte("bounded bytes")
	d := renderedDescriptor(t, identityInputs(), body)
	descriptorKey, objectKey := sharedReadKeys(d)
	for _, stage := range []string{"descriptor headers", "descriptor body", "object headers", "object body", "combined chain", "redirect headers", "redirect body"} {
		t.Run(stage, func(t *testing.T) {
			f := newSharedReadFixture(t, 140*time.Millisecond, func(w http.ResponseWriter, r *http.Request) {
				isObject := r.URL.Path == "/team/project/"+objectKey
				if stage == "redirect body" {
					w.Header().Set("Location", "/team/project/alias")
					w.Header().Set("Content-Length", "1024") // Small enough for http.Client's redirect drain.
					w.WriteHeader(302)
					w.(http.Flusher).Flush()
					<-r.Context().Done()
					return
				}
				if stage == "redirect headers" && r.URL.Path == "/team/project/"+descriptorKey {
					http.Redirect(w, r, "/team/project/delayed", 302)
					return
				}
				delay := (strings.HasPrefix(stage, "descriptor") && !isObject) || (strings.HasPrefix(stage, "object") && isObject) || stage == "redirect headers"
				if stage == "combined chain" {
					timer := time.NewTimer(90 * time.Millisecond)
					defer timer.Stop()
					select {
					case <-timer.C:
					case <-r.Context().Done():
						return
					}
				} else if delay {
					if strings.HasSuffix(stage, "body") {
						media := SharedRecordMediaType
						if isObject {
							media = SharedObjectMediaType
						}
						w.Header().Set("Content-Type", media)
						w.WriteHeader(200)
						w.(http.Flusher).Flush()
					}
					<-r.Context().Done()
					return
				}
				sharedReadServe(d, body)(w, r)
			})
			started := time.Now()
			result := sharedReadLookup(f.reader, d, nil)
			sharedReadWantOutcome(t, result, SharedReadUnavailable)
			if !errors.Is(result.Err, context.DeadlineExceeded) || time.Since(started) > time.Second {
				t.Fatalf("unbounded/non-deadline result: elapsed=%v err=%v", time.Since(started), result.Err)
			}
			switch {
			case strings.HasPrefix(stage, "object"), stage == "combined chain":
				f.wantPaths(t, descriptorKey, objectKey)
			case stage == "redirect headers":
				f.wantPaths(t, descriptorKey, "delayed")
			default:
				f.wantPaths(t, descriptorKey)
			}
		})
	}
}

func TestSharedReadPrefetchUsesOneDeadlineForAllThreeGETs(t *testing.T) {
	body := []byte("three stage chain")
	d := renderedDescriptor(t, identityInputs(), body)
	snapshot := identityContext()
	contextKey := contextKey(t, snapshot)
	entryKey, _ := SharedEntryKey(contextKey, d.Surface)
	descriptorKey, objectKey := sharedReadKeys(d)
	f := newSharedReadFixture(t, 230*time.Millisecond, func(w http.ResponseWriter, r *http.Request) {
		timer := time.NewTimer(90 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-r.Context().Done():
			return
		}
		if r.URL.Path == "/team/project/"+entryKey {
			w.Header().Set("Content-Type", SharedRecordMediaType)
			_ = json.NewEncoder(w).Encode(Entry{Version: IdentityVersion, Context: contextKey, Surface: d.Surface, Input: d.Input})
			return
		}
		sharedReadServe(d, body)(w, r)
	})
	result := f.reader.Prefetch(context.Background(), snapshot, d.Input, d.Surface, d.Renderer, nil)
	sharedReadWantOutcome(t, result, SharedReadUnavailable)
	if !errors.Is(result.Err, context.DeadlineExceeded) {
		t.Fatalf("prefetch reset its budget: %v", result.Err)
	}
	f.wantPaths(t, entryKey, descriptorKey, objectKey)
}

func TestSharedReadBoundedHeadersAndUnambiguousContainer(t *testing.T) {
	d := renderedDescriptor(t, identityInputs(), []byte("body"))
	key, _ := SharedDescriptorKey(d.Input)
	for _, oversized := range []bool{false, true} {
		t.Run(fmt.Sprintf("oversized=%v", oversized), func(t *testing.T) {
			f := newSharedReadFixture(t, time.Second, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", SharedRecordMediaType)
				if oversized {
					w.Header().Set("X-Oversized", strings.Repeat("x", int(MaxSharedRecordBytes)+1))
				} else {
					w.Header().Add("Content-Type", SharedRecordMediaType)
				}
				_ = json.NewEncoder(w).Encode(d)
			})
			want := SharedReadIncompatible
			if oversized {
				want = SharedReadUnavailable
			}
			sharedReadWantOutcome(t, sharedReadLookup(f.reader, d, nil), want)
			f.wantPaths(t, key)
		})
	}
}

func TestSharedReadEmptyOutputAndUntrustedLocalCallback(t *testing.T) {
	body := []byte{}
	d := renderedDescriptor(t, identityInputs(), body)
	key, object := sharedReadKeys(d)
	f := newSharedReadFixture(t, time.Second, sharedReadServe(d, body))
	// A callback claiming a hit with damaged bytes cannot authorize the response.
	badLocal := func(InputKey, Surface, Renderer) (Fragment, bool) {
		return Fragment{Body: []byte("damaged"), ContentType: d.ContentType, Descriptor: d}, true
	}
	sharedReadWantHit(t, sharedReadLookup(f.reader, d, badLocal), d, body, true)
	f.wantPaths(t, key, object)
}

func TestSharedReadCallerCancellationAndEarlierDeadline(t *testing.T) {
	d := renderedDescriptor(t, identityInputs(), []byte("body"))
	key, _ := SharedDescriptorKey(d.Input)
	for _, mode := range []string{"cancel", "earlier deadline", "already canceled"} {
		t.Run(mode, func(t *testing.T) {
			started := make(chan struct{})
			f := newSharedReadFixture(t, time.Second, func(w http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done() })
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			want := error(context.Canceled)
			if mode == "earlier deadline" {
				var stop context.CancelFunc
				ctx, stop = context.WithTimeout(ctx, 80*time.Millisecond)
				defer stop()
				want = context.DeadlineExceeded
			}
			if mode == "already canceled" {
				cancel()
			}
			if mode == "cancel" {
				go func() { <-started; cancel() }()
			}
			result := f.reader.Lookup(ctx, d.Input, d.Surface, d.Renderer, nil)
			sharedReadWantOutcome(t, result, SharedReadUnavailable)
			if !errors.Is(result.Err, want) {
				t.Fatalf("err=%v, want %v", result.Err, want)
			}
			if mode == "already canceled" {
				f.wantPaths(t)
			} else {
				f.wantPaths(t, key)
			}
		})
	}
}

func TestSharedReadRedirectBoundaries(t *testing.T) {
	body := []byte("body")
	d := renderedDescriptor(t, identityInputs(), body)
	key, object := sharedReadKeys(d)
	var escaped atomic.Int32
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { escaped.Add(1) }))
	defer other.Close()
	for name, location := range map[string]string{
		"foreign host":   other.URL + "/team/project/stolen",
		"http downgrade": "http://example.invalid/team/project/stolen",
		"outside prefix": "/elsewhere/object",
		"prefix sibling": "/team/project-sibling/object",
		"dot escape":     "/team/project/../elsewhere/object",
		"encoded slash":  "/team/project/%2felsewhere",
		"encoded dot":    "/team/project/%2e%2e/elsewhere",
		"query":          "/team/project/alias?other=1",
		"fragment":       "/team/project/alias#other",
		"userinfo":       "https://user@example.invalid/team/project/alias",
		"loop":           "/team/project/loop",
		"allowed":        "/team/project/alias",
	} {
		t.Run(name, func(t *testing.T) {
			f := newSharedReadFixture(t, time.Second, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/team/project/"+key || name == "loop" {
					w.Header().Set("Location", location)
					w.WriteHeader(302)
					return
				}
				if r.URL.Path == "/team/project/alias" {
					w.Header().Set("Content-Type", SharedRecordMediaType)
					_ = json.NewEncoder(w).Encode(d)
					return
				}
				sharedReadServe(d, body)(w, r)
			})
			result := sharedReadLookup(f.reader, d, nil)
			if name == "allowed" {
				sharedReadWantHit(t, result, d, body, true)
				f.wantPaths(t, key, "alias", object)
			} else {
				sharedReadWantOutcome(t, result, SharedReadUnavailable)
				keys := []string{key}
				if name == "loop" {
					for range 9 {
						keys = append(keys, "loop")
					}
				}
				f.wantPaths(t, keys...)
			}
		})
	}
	if escaped.Load() != 0 {
		t.Fatal("redirect escaped configured TLS origin")
	}
}

func TestSharedReadNormalizationAndInvalidExpectations(t *testing.T) {
	d := renderedDescriptor(t, identityInputs(), []byte("body"))
	f := newSharedReadFixture(t, time.Second, sharedReadServe(d, []byte("body")))
	for _, base := range []string{"http://example.com/", f.server.URL + "/team/%2fproject", f.server.URL + "/team/%2e%2e/project", f.server.URL + "/team/project?query=1"} {
		if _, err := NewSharedReader(SharedOptions{ReadBase: base}, f.server.Client().Transport); err == nil {
			t.Fatalf("injected transport bypassed normalization: %s", base)
		}
	}
	for name, mutate := range map[string]func(*Descriptor){
		"input": func(d *Descriptor) { d.Input = "bad" }, "surface": func(d *Descriptor) { d.Surface.Version = 0 }, "renderer": func(d *Descriptor) { d.Renderer.ID = "" },
	} {
		t.Run(name, func(t *testing.T) {
			bad := d
			mutate(&bad)
			sharedReadWantOutcome(t, sharedReadLookup(f.reader, bad, nil), SharedReadIncompatible)
		})
	}
	f.wantPaths(t)
	// A normalized configured prefix may itself contain ordinary escaped UTF-8.
	escapedReader, err := NewSharedReader(SharedOptions{ReadBase: f.server.URL + "/team/a%20b/"}, f.server.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	u := *escapedReader.base
	u.Path += "objects/sha256:" + strings.Repeat("a", 64)
	if !escapedReader.contains(&u) {
		t.Fatal("normalized escaped prefix cannot address a safe object")
	}
	disabled, err := NewSharedReader(SharedOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sharedReadWantOutcome(t, sharedReadLookup(disabled, d, nil), SharedReadUnavailable)
	local := func(InputKey, Surface, Renderer) (Fragment, bool) {
		return Fragment{Body: []byte("body"), ContentType: d.ContentType, Descriptor: d}, true
	}
	sharedReadWantHit(t, sharedReadLookup(disabled, d, local), d, []byte("body"), false)
}

// Compile-time guard that ordinary Store.Lookup is the intended lock-free API.
var _ SharedLocalLookup = (*Store)(nil).Lookup
