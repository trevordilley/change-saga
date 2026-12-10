# Recover missing shared entries after failures and restart

## Recover the hosted progressive view too

Recovery includes the required hosted bootstrap, route-ready receipts and
their actual delivery prerequisites as well as native fragment entries. A
native upload alone does not establish that its page can be browsed. Never
advertise a route until its exact captured native descriptor, mandatory assets
and hosting projections are accepted at the destination. Repair interrupted
derived publication with the same immutable conditional-write protocol. Keep
the existing reader/navigation machinery shared with complete export, make
missing readiness retryable without a browser-side live backend, and preserve
the explicit distinction between independently ready routes and a verified
complete website.

Make the running server recover missing S3 publication work independently of foreground cache enqueue success. Startup and later reconciliation compare the selected captured context's registered surface catalog with verified destination entries and the normal local cache. Reuse prepared artifacts, render only missing actual-input fingerprints and upload only missing immutable keys. This completes the shared story's server-owned contribution behavior after interrupted uploads or a dropped best-effort response handoff.

## Recover from committed inputs and immutable entries

Extend the preceding selected-commit loop with a startup pass and bounded later retry opportunities. Reconcile known catalog keys using the publisher's checksum lookup and conditional create/compare operation; no bucket-wide listing or separate remote index is needed. No durable delivery database is needed: captured committed inputs plus the deterministic catalog describe desired surface work, and verified entries/objects describe what survived. On restart, regenerate a missing part if local eviction or a skipped handoff removed it. A dropped request handoff is not permanent success. Local imports/index/object mutations use the same cache-bucket `store.WithSagaLock` protocol as local GC, in background work only. Lock-free reads return owned bytes or a miss after concurrent eviction; pending/upload bytes are owned in memory and do not imply durable queue retention. Release the local mutation lock before network I/O. Local cleanup never deletes S3 objects. Concurrent processes may evict disposable local maps/dependencies during publication. The uploader owns each current unit's bytes or records a miss and refetches/recomputes the pruned dependency from the immutable captured inputs; it cannot publish the context entry until all referenced remote dependencies are confirmed. There is no global publication lease or cache-retention pin obligation.

Maintain one pending selected context with per-surface progress and a capped retry delay. Cancellation applies between units and to SDK credential discovery, requests and retries. Avoid tight loops on denied/offline S3 or CDN errors; use the publisher's conditional operation and its object/dependency → descriptor → context-entry ordering on every retry. Reconcile source identities again if selection changes; a started unit keeps its captured identity. Superseded ready entries remain valid while continued preparation owes work to the current selection, not every historical commit. HTTP startup/readiness does not wait for reconciliation, and shutdown does not drain unlimited work. Foreground local hits and response completion never wait for the worker.

The runtime only produces independently ready surface entries. It never labels a directory/bucket prefix a complete static website and never writes a complete export manifest, even after all selected entries have uploaded. The explicit exporter owns the full website closure and complete manifest and can run without this server. A successful S3 write proves origin acceptance; it does not prove CDN visibility. A lagging/negative-cached CDN can miss and later recover while normal requests continue local fallback.

## Truthful progress through existing runtime surfaces

Emit concise non-secret structured progress in the server log and optional shared fields in managed CLI status: selected context, preparing/entries-ready/incomplete/error, prepared/uploaded/missing entry counts and last error. Preserve existing required fields, HTTP route responses and control endpoints. Report skipped handoffs, credential failures and rejected/conflicting uploads separately from hits and uploaded entries. Distinguish local readiness, S3 origin acceptance and observed read-source visibility; no full-bundle completion status is inferred. Do not introduce a new live progress API or public reader UI.

## Verification and acceptance

Add fake-clock/client tests interrupting after an object, after a descriptor and before its context entry. Restart and inspect strict repair order, exact context and render counts. Drop a full response handoff and verify reconciliation independently repairs the selected commit. Fail credentials or upload permission, recover the fake provider and assert bounded retries and eventual entry readiness while the server runs. Evict a needed local dependency after job discovery but before the uploader owns its bytes: verify a miss/retry/recompute and no context entry until its remote dependency is confirmed. Already-owned unit bytes must remain usable after local eviction. No runtime complete manifest may appear. Check unchanged objects are not overwritten and concurrent conditional publishers converge.

Run `go test ./internal/server ./internal/cli ./internal/fragmentcache -run 'SharedReconcile|SharedStatus|SharedPublish'`. The manager reviews actual entry state, retry traces, startup nonblocking behavior and stop/join behavior. This Task depends on the watcher and S3 publisher. `shared-transfer`, `automatic-sync`, `team-reuse` and `response-before-caching` remain unverified until exercised; no real account access or cloud result is claimed. The recovery walkthrough will link it.
