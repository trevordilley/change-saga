# Publish ready fragments and complete manifests atomically

Add proposed file publication support beside the normal fragment store. A developer running the server with a publication directory can contribute each ready fragment as soon as it is prepared. Publishing a complete manifest remains a separate final operation that requires the entire selected context's exported dependency closure. This serves the existing shared story and uses exactly the objects produced by normal reading and explicit export.

## One artifact graph, independently visible entries

Use the common producer/export format, not a second shared-site serializer. Write an immutable object under its output-byte digest, then an immutable prepared descriptor under its actual render-input fingerprint, then the exact context/surface entry. The entry binds the captured context and representation to the descriptor. Publish dependency objects before the entry that makes them usable. Unchanged inputs in a later context reuse the old descriptor/object; only the new context entry needs publication. Output-byte equality can save transfer even when changed inputs happen to produce equal bytes, but it must not masquerade as avoiding a render.

Each surface has its own immutable entry path. Do not read/modify/write one growing context map: two producers could lose one another's entries. Do not publish a mutable latest-context pointer. The complete manifest uses the exporter's canonical sorted catalog and closure check and is written only after every required entry, asset/source object and dependency exists and verifies at the publication destination. A ready entry is useful without that manifest; an incomplete context never gets marked complete. No export command is required for incremental publication.

## File transport and failures

Use `store.WriteFile`'s atomic exclusive creation, after staging complete bytes on the same filesystem. On an existing key, verify the existing record/object: identical bytes are success; a conflicting immutable record is a reported publication failure, never overwritten. Context records and descriptors use the common deterministic serialization. A format/input-key defect that produces competing bytes must remain visible. Concurrent identical producers are safe without a coordinator or distributed lock. Do not apply the older comparison-cache repair behavior that deletes a damaged generation to this shared immutable namespace.

The destination is a configured directory with local atomic create/link semantics, which may be mounted storage or a static-host root. Unsupported filesystem atomicity and unavailable/full mounts are surfaced as failed publication. Keep local and shared storage separate: local cleanup does not delete shared content. No credential store, new database, remote cleanup, provider framework or bucket deployment is included. An external host synchronization process must preserve object-before-entry-before-complete ordering; a staging directory alone is not a successful CDN upload.

## Verification and acceptance

Add package tests for one entry readable before the context is complete, objects before entries, closure gating, interrupted staging, identical concurrent producers, conflicting descriptors and unchanged fingerprints reused by a second context. Inspect final bytes, not just successful return codes. Reuse the existing atomic-file helper tests as reference. The planning scratch program also confirmed two identical writers can converge through atomic create-if-absent on this machine's local filesystem; no mounted/cloud filesystem was exercised.

Run `go test ./internal/fragmentcache -run 'SharedPublish'`. The manager inspects publication ordering and the actual incomplete directory, verifies authored/Git bytes are unchanged, and confirms no shared file is overwritten or removed on a collision. Prerequisites are the local object store and common export closure format supplied by earlier phases. `shared-transfer`, `commit-identity`, `outside-authored-history` and `incremental-generation` are relevant unverified records. The publication-order walkthrough will link this Task.
