# Store rendered fragments outside the repository

Implement the disposable local file store that lets one prepared explanation survive a reader restart. Consume the value contract from define-fragment-addresses; do not combine key design, Git discovery and rendering in this Task. The result is a package API used by requests, later export and later shared imports, all serving reopen-prepared-saga.

## Concrete storage and lookup

Add proposed `internal/fragmentcache/store.go`. Use the OS user-cache convention and `CHANGE_SAGA_CACHE_DIR`, with a fragment-specific child directory so the current comparison/coverage cache remains separate. The owning original Saga root selects local placement. Reject cache placement inside that authored Saga. Keep generated objects, descriptors and context entries out of authored data and Git. The exporter will supply this same owning namespace even when its immutable input lives in a temporary checkout.

Within a bucket, keep immutable byte objects by output digest, prepared descriptors by render-input fingerprint, and independently ready context/surface entries selecting descriptors. Publish in that order: object, descriptor, entry. Use store.WriteFile/WriteJSON for atomic replacement/create; never expose a descriptor whose output object is still being written. Take the existing store.WithSagaLock on the cache bucket for the entire mutation, in addition to the store's small in-process mutation lock. This lock is used only by background writes and explicit preparation jobs, never by request lookup. A failed write leaves a miss or disposable orphan, not a reason to delay or fail reading.

Lookup takes an already computed input fingerprint and expected representation/renderer. Read the descriptor, then read and verify the output digest, and return owned bytes plus content type. Missing, truncated, incompatible or removed files are misses. Context maps can accelerate discovery but cannot bypass the current input-key match. A new snapshot may reference a descriptor prepared under an older snapshot. On such a hit, creation of the new context entry is background bookkeeping, never a synchronous prerequisite for the response.

Keep this first format bounded: dependencies are explicit and empty for narrative HTML; do not build a dependency engine, complete publication catalog, database or delivery queue. The store does not read Saga/source Git, decide what to render or call a template. Identity tests from the preceding Task remain the authority for serialized key behavior.

## Verification and acceptance

Add package tests that write one descriptor/object/entry, reopen the store and recover byte-identical output; reuse that descriptor in a second context; and show that changed input/renderer/representation cannot hit it. Two input descriptors producing identical bytes must share one object. Delete an object between descriptor read and object open: lookup must report a miss, and previously returned owned bytes must remain valid. Exercise an interrupted publication and a contending writer using the existing atomic-write and lock patterns. Verify the authored Saga is unchanged.

Run `go test ./internal/fragmentcache` once the package exists. The manager inspects actual file order, digest verification, cache placement and the absence of request-side writer locks. A passing storage test proves neither website completeness nor a performance target. See Artifact relationships and Snapshot addressing; commit-identity and outside-authored-history remain the relevant unverified records.
