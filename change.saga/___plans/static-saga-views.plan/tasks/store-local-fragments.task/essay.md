# Store rendered fragments outside the repository

Build the small storage layer used by the first local fragment path. A prepared explanation should survive a server restart, without putting generated HTML in `change.saga` or Git history. This is a prerequisite of the local-static-reading story, not a complete static website.

## Concrete change

Add proposed `internal/fragmentcache` with a plain snapshot-context descriptor, a surface/representation key, an index entry and immutable byte objects. The context includes canonical repository/Saga identity, captured commit or local-generation identity, source context and renderer/format identity. The caller supplies captured inputs; this package does not inspect Git or start a comparison. Hash the canonical context for the snapshot’s surface map, the actual fragment inputs for prepared-work lookup, and output bytes for object identity. Two people who fetched the same commit can address the same committed context; absolute checkout paths belong only in local cache placement.

Put the store under the existing OS user-cache convention, respecting `CHANGE_SAGA_CACHE_DIR`, in a fragment-specific subdirectory. Save object bytes and then publish the small surface entry with the existing atomic-file helper. An entry records its content type and object digest. Read hits return owned bytes; an absent object or missing entry is a normal miss. No database, background daemon, multi-provider registry, full publication manifest or durable delivery queue is part of this Task.

The proposed Data Model's local entry → descriptor → object relationships are the contract for this slice. Complete publication manifests come later. Keep the existing comparison/coverage cache unchanged.

## Reuse unchanged work across commits

Keep two addresses separate. A snapshot context identifies the selected commit/view, while a fragment-input fingerprint identifies the data actually used to produce this fragment. Store the prepared descriptor under that input fingerprint and let the new snapshot's surface entry reference the existing descriptor/object. A new commit does not automatically force a new render of every fragment.

The input fingerprint includes the target/representation, renderer/format and the content/metadata dependencies supplied by the narrative producer. Include context values only when they affect these bytes. This first slice needs a small input-key lookup, not a general repository dependency engine or patch-based reconstruction. Content hashes deduplicate output objects even when changed inputs happen to render identical bytes.

Extend restart/key tests with two distinct snapshot contexts using the same fragment-input fingerprint: both should resolve the same prepared bytes. Changing a relevant input must miss.

## Dependencies and walkthrough

This Task and `render-narrative-fragments` can be implemented independently. The request integration needs both. See Snapshot addressing, Artifact relationships and the Local work sequence slides. Initial Assumptions `commit-identity` and `fragment-boundaries` shape the key; `bounded-cache-cost` will be checked when the pipeline is exercised.

## Verification and completion

Add focused package tests that write an entry, reopen the store and read byte-identical output; change the context/renderer and get a miss; store identical bytes for two surface entries without a second object; remove the derived store and rebuild it. Verify no authored files change. Proposed command: `go test ./internal/fragmentcache` once the package exists.

The manager reviews the concrete key fields, placement and call contract, and checks the restart result. A passing storage test does not establish site completeness, a performance target or either checkpoint.
