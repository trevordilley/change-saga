package fragmentcache

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type SharedReadOutcome string

const (
	SharedReadHit          SharedReadOutcome = "hit"
	SharedReadNotFound     SharedReadOutcome = "not-found"
	SharedReadIncompatible SharedReadOutcome = "incompatible"
	SharedReadUnavailable  SharedReadOutcome = "unavailable"
)

// SharedLocalLookup can be Store.Lookup. It must return verified, owned bytes
// without taking mutation locks or writing. A miss (including a GC race) allows
// the normal bounded remote chain to proceed.
type SharedLocalLookup func(InputKey, Surface, Renderer) (Fragment, bool)

// SharedReadResult never changes cache files. On a remote hit the candidate is
// the native verified descriptor and body for later owner-scoped persistence.
// Fragment and PersistenceCandidate own independent byte/header slices. Local
// hits need no persistence candidate. Err explains a miss, never a native HTTP
// response status; callers retain their ordinary local generation fallback.
type SharedReadResult struct {
	Discovery            []byte
	Outcome              SharedReadOutcome
	Fragment             Fragment
	PersistenceCandidate *Fragment
	Err                  error
}

// SharedReader reads exact native artifacts within one configured HTTPS
// namespace. It does not discover inputs, render, materialize trees or persist.
// A constructed reader is safe for concurrent lookups.
type SharedReader struct {
	base    *url.URL
	timeout time.Duration
	client  *http.Client
}

// NewSharedReader always normalizes options, including with an injected TLS
// test transport. It owns redirect policy and cancellation rather than using
// an injected client's cookies, retries or redirect behavior. A nil transport
// uses a private clone of http.DefaultTransport. A supplied *http.Transport is
// also cloned, with automatic decompression disabled and bounded headers.
func NewSharedReader(options SharedOptions, transport http.RoundTripper) (*SharedReader, error) {
	options, err := NormalizeSharedOptions(options)
	if err != nil {
		return nil, err
	}
	r := &SharedReader{timeout: options.ReadTimeout}
	if options.ReadBase != "" {
		r.base, _ = url.Parse(options.ReadBase) // Normalization validated it.
	}
	if transport == nil {
		transport = http.DefaultTransport
	}
	if original, ok := transport.(*http.Transport); ok {
		cloned := original.Clone()
		cloned.DisableCompression = true
		cloned.MaxResponseHeaderBytes = MaxSharedRecordBytes
		transport = cloned
	}
	r.client = &http.Client{Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 || !r.contains(req.URL) {
			return fmt.Errorf("shared redirect exceeds namespace or hop limit")
		}
		return nil
	}}
	return r, nil
}

// Lookup uses CURRENT captured input identity, native surface and renderer.
// It checks local bytes first, then directly addresses the full InputKey: no
// context entry or complete manifest is involved, even for dirty observations.
func (r *SharedReader) Lookup(ctx context.Context, input InputKey, surface Surface, renderer Renderer, local SharedLocalLookup) SharedReadResult {
	if err := sharedExpected(input, surface, renderer); err != nil {
		return sharedMiss(SharedReadIncompatible, err)
	}
	if result, ok := sharedLocal(input, surface, renderer, local); ok {
		return result
	}
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	return r.lookup(ctx, input, surface, renderer, local)
}

// Prefetch additionally requires the exact supplied committed context/surface
// entry to name the expected input. This does not prove the caller captured an
// immutable tree, nor authorize serving a different current live input. Local
// matching bytes still bypass HTTP. All remote stages share the same deadline.
// The expected renderer belongs to this native producer, independently of the
// snapshot's view renderer.
func (r *SharedReader) Prefetch(ctx context.Context, snapshot SnapshotContext, input InputKey, surface Surface, renderer Renderer, local SharedLocalLookup) SharedReadResult {
	key, err := snapshot.Key()
	if err != nil {
		return sharedMiss(SharedReadIncompatible, err)
	}
	if snapshot.Snapshot.Kind != CommittedSnapshot {
		return sharedMiss(SharedReadIncompatible, fmt.Errorf("shared prefetch requires a committed context"))
	}
	if err := sharedExpected(input, surface, renderer); err != nil {
		return sharedMiss(SharedReadIncompatible, err)
	}
	if result, ok := sharedLocal(input, surface, renderer, local); ok {
		return result
	}
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	entryKey, _ := SharedEntryKey(key, surface)
	data, outcome, err := r.get(ctx, entryKey, SharedRecordMediaType, MaxSharedRecordBytes)
	if err != nil {
		return sharedMiss(outcome, err)
	}
	var entry Entry
	if err := sharedDecode(data, &entry); err != nil {
		return sharedMiss(SharedReadIncompatible, err)
	}
	if err := entry.Validate(); err != nil {
		return sharedMiss(SharedReadIncompatible, err)
	}
	if entry.Context != key || entry.Surface != surface || entry.Input != input {
		return sharedMiss(SharedReadIncompatible, fmt.Errorf("shared entry does not match expected context, surface and input"))
	}
	return r.lookup(ctx, input, surface, renderer, local)
}

func (r *SharedReader) lookup(ctx context.Context, input InputKey, surface Surface, renderer Renderer, local SharedLocalLookup) SharedReadResult {
	key, _ := SharedDescriptorKey(input)
	data, outcome, err := r.get(ctx, key, SharedRecordMediaType, MaxSharedRecordBytes)
	if err != nil {
		return sharedMiss(outcome, err)
	}
	var descriptor Descriptor
	if err := sharedDecode(data, &descriptor); err != nil {
		return sharedMiss(SharedReadIncompatible, err)
	}
	if err := supportedDescriptor(descriptor); err != nil {
		return sharedMiss(SharedReadIncompatible, err)
	}
	if descriptor.Input != input || descriptor.Surface != surface || descriptor.Renderer != renderer {
		return sharedMiss(SharedReadIncompatible, fmt.Errorf("shared descriptor does not match expected input, surface and renderer"))
	}
	// The callback may find bytes prepared while the descriptor was in flight.
	// Only its verified matching output is reusable; remote metadata remains
	// authoritative for this candidate. No raw object path or writer lock leaks.
	var body []byte
	if local != nil {
		if found, ok := local(input, surface, renderer); ok && sharedFragmentMatches(found, input, surface, renderer) && found.Descriptor.Output == descriptor.Output {
			body = bytes.Clone(found.Body)
		}
	}
	if body == nil {
		objectKey, _ := SharedObjectKey(descriptor.Output)
		body, outcome, err = r.get(ctx, objectKey, SharedObjectMediaType, MaxSharedObjectBytes)
		if err != nil {
			if outcome == SharedReadNotFound {
				outcome = SharedReadIncompatible // Descriptor names an absent required object.
			}
			return sharedMiss(outcome, err)
		}
	}
	if err := ctx.Err(); err != nil {
		return sharedMiss(SharedReadUnavailable, err)
	}
	if DigestOutput(body) != descriptor.Output {
		return sharedMiss(SharedReadIncompatible, fmt.Errorf("shared object digest mismatch"))
	}
	fragment := Fragment{Body: body, ContentType: descriptor.ContentType, Descriptor: descriptor}
	candidate := sharedClone(fragment)
	if err := ctx.Err(); err != nil {
		return sharedMiss(SharedReadUnavailable, err)
	}
	return SharedReadResult{Outcome: SharedReadHit, Fragment: fragment, PersistenceCandidate: &candidate}
}

func sharedExpected(input InputKey, surface Surface, renderer Renderer) error {
	if err := input.Validate(); err != nil {
		return err
	}
	if err := surface.Validate(); err != nil {
		return err
	}
	return renderer.Validate()
}

func sharedFragmentMatches(fragment Fragment, input InputKey, surface Surface, renderer Renderer) bool {
	d := fragment.Descriptor
	return supportedDescriptor(d) == nil && d.Input == input && d.Surface == surface && d.Renderer == renderer && fragment.ContentType == d.ContentType && DigestOutput(fragment.Body) == d.Output
}

func sharedLocal(input InputKey, surface Surface, renderer Renderer, local SharedLocalLookup) (SharedReadResult, bool) {
	if local != nil {
		if fragment, ok := local(input, surface, renderer); ok && sharedFragmentMatches(fragment, input, surface, renderer) {
			return SharedReadResult{Outcome: SharedReadHit, Fragment: sharedClone(fragment)}, true
		}
	}
	return SharedReadResult{}, false
}

func sharedClone(fragment Fragment) Fragment {
	fragment.Body = bytes.Clone(fragment.Body)
	fragment.Descriptor.Headers = slices.Clone(fragment.Descriptor.Headers)
	fragment.Descriptor.Dependencies = slices.Clone(fragment.Descriptor.Dependencies)
	return fragment
}

func sharedMiss(outcome SharedReadOutcome, err error) SharedReadResult {
	return SharedReadResult{Outcome: outcome, Err: err}
}

func sharedDecode(data []byte, target any) error {
	if !utf8.Valid(data) {
		return fmt.Errorf("shared record is not UTF-8")
	}
	// encoding/json otherwise accepts duplicate and case-insensitive member
	// names. Reject that ambiguity before decoding the existing native structs;
	// native validation below remains the sole supported record contract.
	if err := sharedJSONMembers(data); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("shared record contains trailing data")
	}
	return nil
}

func sharedJSONMembers(data []byte) error {
	type object struct {
		names map[string]bool // nil for an array
		value bool
	}
	var stack []object
	decoder := json.NewDecoder(bytes.NewReader(data))
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if delim, ok := token.(json.Delim); ok {
			if delim == '}' || delim == ']' {
				stack = stack[:len(stack)-1] // Token validates balanced delimiters.
				continue
			}
			if len(stack) > 0 {
				stack[len(stack)-1].value = false // A container consumes its parent's value.
			}
			next := object{}
			if delim == '{' {
				next.names = map[string]bool{}
			}
			stack = append(stack, next)
			continue
		}
		if len(stack) == 0 || stack[len(stack)-1].names == nil {
			continue
		}
		current := &stack[len(stack)-1]
		if !current.value {
			name := token.(string) // Token validates object member syntax.
			if name != strings.ToLower(name) || current.names[name] {
				return fmt.Errorf("shared record has noncanonical or duplicate member %q", name)
			}
			current.names[name] = true
		}
		current.value = !current.value
	}
}

func (r *SharedReader) contains(u *url.URL) bool {
	if r.base == nil || u.Scheme != "https" || !strings.EqualFold(u.Host, r.base.Host) || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(u.Path, "\\\x00\r\n") {
		return false
	}
	// Never allow encoded separators/dot segments to change routing at a CDN
	// or origin. Normalized literal paths must stay inside the exact prefix.
	escaped := strings.ToLower(u.EscapedPath())
	if strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") || path.Clean(u.Path) != u.Path {
		return false
	}
	return strings.HasPrefix(u.Path, r.base.Path)
}

func (r *SharedReader) get(ctx context.Context, key, mediaType string, limit int64) ([]byte, SharedReadOutcome, error) {
	if r.base == nil {
		return nil, SharedReadUnavailable, fmt.Errorf("shared reads are disabled")
	}
	u := *r.base
	u.Path += key
	if !r.contains(&u) {
		return nil, SharedReadIncompatible, fmt.Errorf("shared key escapes configured namespace")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, SharedReadIncompatible, err
	}
	req.Header.Set("Accept", mediaType)
	req.Header.Set("Accept-Encoding", "identity")
	response, err := r.client.Do(req)
	if err != nil {
		return nil, SharedReadUnavailable, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil, SharedReadNotFound, fmt.Errorf("shared artifact not found")
	}
	if response.StatusCode != http.StatusOK {
		return nil, SharedReadUnavailable, fmt.Errorf("shared transport status %d", response.StatusCode)
	}
	actualType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || len(response.Header.Values("Content-Type")) != 1 || actualType != mediaType || response.Uncompressed || (response.Header.Get("Content-Encoding") != "" && response.Header.Get("Content-Encoding") != "identity") {
		return nil, SharedReadIncompatible, fmt.Errorf("shared artifact has incompatible media container or encoding")
	}
	if response.ContentLength > limit || response.ContentLength < -1 || (len(response.TransferEncoding) != 0 && (len(response.TransferEncoding) != 1 || response.TransferEncoding[0] != "chunked" || response.ContentLength != -1)) {
		return nil, SharedReadIncompatible, fmt.Errorf("shared artifact has invalid or oversized framing")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, SharedReadUnavailable, ctx.Err()
		}
		return nil, SharedReadIncompatible, fmt.Errorf("shared artifact body: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, SharedReadUnavailable, err
	}
	if int64(len(body)) > limit || (response.ContentLength >= 0 && int64(len(body)) != response.ContentLength) {
		return nil, SharedReadIncompatible, fmt.Errorf("shared artifact body length mismatch or limit exceeded")
	}
	return body, SharedReadHit, nil
}
