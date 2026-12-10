# Shared fragment reader

`internal/fragmentcache.NewSharedReader(options, transport)` constructs a bounded
HTTPS reader using normalized `SharedOptions`. Pass `nil` for the normal Go
transport, or the `Transport` of a TLS test client. The reader owns its HTTP
client and redirect policy. It has no renderer, Git, publication or disk mutation
dependency. Configuration alone does not call it from a server endpoint.

```go
reader, err := fragmentcache.NewSharedReader(options, nil)
// Handle invalid options before using reader.
result := reader.Lookup(ctx, expectedInput, nativeSurface, renderer, local.Lookup)
```

The expected input, native surface and renderer must come from the same captured
CURRENT inputs that ordinary generation would consume. The reader cannot prove
that capture is complete; HEAD or a context key cannot supply that evidence.
`Store.Lookup` is the optional local callback. Its matching verified bytes return
a hit with zero HTTP requests, without waiting on the cache mutation lock. A
miss permits remote lookup; a second local lookup after reading the descriptor
can reuse a matching verified object prepared in the meantime. GC races simply
continue to the remote object read.

The normal remote chain is exactly the accepted
`fragments/<full-input-key>/descriptor`, then `objects/<full-output-digest>`
under the configured namespace. It needs no context entry or website manifest.
An unchanged input remains reusable in a new commit with no new context entry.
Consumed dirty body or metadata changes must already have changed the caller's
expected input fingerprint.

`Prefetch(ctx, snapshot, expectedInput, nativeSurface, renderer, local.Lookup)` optionally
starts with the accepted per-context/surface entry address. The supplied
`SnapshotContext` must be committed and valid; the fetched native `Entry` must
match its exact context key, surface and expected input before the normal
descriptor/object chain proceeds. The caller remains responsible for capturing
an immutable selected tree. A prefetch entry never overrides a current live
input mismatch. Matching local bytes also bypass HTTP for prefetch.
The expected renderer is the native producer's renderer, which may differ from
the snapshot view renderer for assets, code and inspectors.

The result distinguishes `hit`, `not-found`, `incompatible` and `unavailable`.
An absent descriptor or discovery entry is not-found. An absent required object,
corrupt record/body, unknown schema/dependency, or exact-identity mismatch is
incompatible. Disabled reads, remote service errors, redirects outside the
namespace, transport failures and cancellation are unavailable. Each miss
includes `Err` for diagnostics; no miss changes native response status or the
caller's ordinary generation fallback.

On a hit, `Fragment` owns its bytes and preserves the native descriptor's status,
headers, content type and identities. A remote hit additionally returns
`PersistenceCandidate`, another independently owned native `Fragment`. It is
data for a later background mutation in the original owner's normal cache; the
reader never invokes `Publish`, creates an entry or calls `EnsurePersist`.
Removing the cache or captured source cannot invalidate the returned bytes.
Local hits return no candidate because they are already prepared locally.

One deadline, bounded by the caller and `SharedOptions.ReadTimeout`, covers the
entire remote chain, redirects, headers and body streaming. There are no reader
retry loops. Requests and redirects must remain HTTPS on the exact configured
host/port and path prefix, with no credentials, query, fragment, encoded path
separators or dot-segment routing. At most ten GETs per redirect chain bound loops.
Standard HTTP transport framing is checked along with bounded streaming reads:
1 MiB per native JSON record and 64 MiB per object. Automatic decompression is
disabled, records require `application/json`, and object containers require
`application/octet-stream`; the object's container media never replaces native
`Descriptor.ContentType`. Valid chunked streaming is supported within the same
limits. Unsupported/nonempty native output dependencies miss; independent lazy
surface requests do not become descriptor dependencies.

The focused `TestSharedRead*` tests use TLS fake servers only. Their verbose logs
record actual ordered GET paths/counts, exact-input reuse, committed entry
mismatches, malformed/truncated/oversized/chunked reads, media/framing errors,
deadlines, cancellation, redirect boundaries, owned candidates and unchanged
cache/source trees. They establish resolver behavior, not live endpoint wiring,
real CDN behavior, provider/account readiness or WAN latency targets.

Focused verification on the accepted predecessor
`5e7f72944f9c58438f0d464a5c2c93dfc2eeafca` passed in 2.085 seconds using:

```sh
GOTOOLCHAIN=go1.26.6 GOMEMLIMIT=512MiB go test -p=1 -parallel=2 -count=1 \
  -timeout=60s ./internal/fragmentcache -run SharedRead -v
```

The command ran in the managed global FIFO with a 120-second host timeout.
Observed requests were zero for local hits, two for a normal remote hit, three
for a successful committed prefetch, and one when a verified local object
became available after the descriptor read. Descriptor/entry identity failures
stopped after one GET; missing/corrupt objects stopped after two. The redirect
loop stopped after ten same-namespace GETs, and the foreign TLS endpoint
received zero requests. No real provider or account was contacted.
