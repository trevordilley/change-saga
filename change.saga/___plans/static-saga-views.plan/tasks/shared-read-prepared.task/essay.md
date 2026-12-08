# Resolve and verify shared fragments before local generation

Add proposed `internal/fragmentcache` HTTPS lookup support for one captured context and one registered surface/representation. A ready fragment can be read while other surfaces of that context are still missing; lookup must not require a complete website manifest. This is the transport primitive used by the later request integration and watcher, and implements the existing shared story's remote-first and miss-generation criteria.

## Exact addresses and current constraints

Reuse the local/export format's context digest, surface key, prepared input fingerprint, descriptor and output-byte digest. Extend that same format only where needed: one exact context-to-surface entry points to an immutable prepared descriptor, which identifies object bytes and its direct dependencies. Separate entry paths avoid concurrent whole-map updates. A descriptor keyed by the actual input fingerprint remains reusable across commits; a complete context is an address for selection, not a blanket fragment invalidation key. Absolute checkout paths are never remote identities. Existing `snapshotcache.Key` is reference evidence for local generation storage, not the portable wire key: it includes an absolute Saga path.

Fetch the context/surface entry, check exact captured context, surface, representation and compatible renderer/format, obtain its descriptor, then fetch the required object bytes. Reject malformed entries, missing dependencies, wrong digest/length/content type and mismatched context as misses with an observable failure reason. Verify descriptor/object hashes using the common format; never execute cached content merely because an HTTP request returned 200. The configured public host is the source of these bytes; a hash verifies consistency, not publisher authentication.

## Bounded foreground behavior

Use one cancellable `http.Client` lookup with the earlier of caller cancellation and the configured total read budget for the entire chain, including response bodies and redirects. Keep requests under the configured base and prevent a redirect from extending the budget. Enforce the common artifact reader's byte limits while streaming reads. Distinguish hit, not-found, incompatible/corrupt and unavailable/timeout results. Do not add automatic foreground retry loops. A remote descriptor may use already verified local object bytes rather than downloading them again. No remote/local disk write occurs before the caller has returned its response; return owned bytes and a persistence candidate.

The local caller falls back on a remote miss or failure to matching local prepared bytes, then ordinary generation. It must not substitute another commit, a latest pointer or another renderer. Working generations that cannot be addressed as an exact shareable committed context use local reuse/generation. This Task provides the resolver; it does not change a live endpoint or add cache-dependent HTTP status codes.

## Evidence and completion

The planning scratch program `/tmp/static-shared-mechanism.go` used a TLS `httptest` server and a single 50 ms context shared by two GETs; the delayed second GET was cancelled. That checks the chosen Go primitive, not Change Saga behavior, WAN latency or a performance target. The reproducible source and run details are in the manager handoff.

Add resolver tests with `httptest.NewTLSServer` for an individual ready entry without a complete manifest, exact-prefix URLs, byte equality, truncated/corrupt data, wrong context/renderer, missing object, 404, slow headers/body, deadline across multiple GETs and request cancellation. Run `go test ./internal/fragmentcache -run 'SharedRead'`. The manager checks these outcomes and that no projection/render function is called by the resolver. Assumptions `commit-identity`, `fragment-boundaries` and `shared-transfer` remain unverified by authoring; the shared lookup walkthrough will link this Task.
