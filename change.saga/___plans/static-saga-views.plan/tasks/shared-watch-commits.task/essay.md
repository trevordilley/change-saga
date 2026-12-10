# Prepare and publish selected commits while the server is idle

## Progressive publication must be browsable

The person's clarification on 2026-12-09 requires progressive publication to
include the hosted navigation machinery, not only native cache objects. Both
progressive publication and a complete static export must be readable through
a storage-backed origin such as CloudFront. Use the existing trusted reader
bootstrap, request transport, navigation, resource isolation and native
producers. Publish a versioned bootstrap for one captured context and explicit
immutable route-ready receipts only after that route's mandatory delivery
prerequisites are durable. Visitors can navigate ready pages while other
surfaces are still preparing. Missing ready receipts are an honest retryable
state, never a fake successful page, an uncaptured live request or a claim that
the website is complete. Runtime preparation still does not produce a complete
export manifest; the exporter verifies the complete dependency closure over
the same preparation and delivery machinery.

Start shared preparation and publication with the running local server when a publication destination is configured. It must continue without page visits, observe the selected committed repository context and offer independently ready fragments to the publisher. This implements commit-warming in the existing shared story. It must not invoke the explicit full-export command or require a browser, Git hook, CI workflow, daemon or automatic Git fetch.

## Why the current watcher is not enough

`startWatching` already owns a cancellable goroutine and waits for it on shutdown. Its `watchSaga` polls current files and HEAD, but pauses after `pollIdle` when there have been no requests. Its warmer asks three live endpoints and discards their responses. Keep that live-working-tree behavior and existing freshness contracts. Add a small shared-preparation loop under the same server lifecycle instead of making ordinary documentation warming an always-active full render.

Use the common captured-commit loader and canonical surface catalog supplied by `prepare-selected-snapshot`, the surface producer Tasks and `export-route-manifest`. The proposed contract is a captured view context plus a surface request (native path, canonical semantic query and representation): DescribeSurface returns actual render-input fingerprint and dependencies BEFORE rendering; PrepareSurface returns owned bytes/object; EnumerateReadSurfaces yields descriptors and dependencies. These are illustrative planned API names, not existing code or mandated symbols. The catalog preserves status, media type and pagination headers. Consume its reusable per-surface portion without calling complete export assembly or waiting for full closure. Resolve only the currently opened Saga/source selection and comparison expressions to full commits; a full SHA stays fixed, while HEAD or an explicitly selected symbolic ref can advance. Capture the Saga commit, source/against/head commits and renderer/representation context once per run. When Saga and source live separately, keep their captured identities explicit. Committed preparation reads captured Git bytes through the existing planned snapshot adapter, never current dirty files relabelled as that commit. This is the only source of clean context-entry publication. A live request may offer candidate bytes after responding; DescribeSurface against this immutable captured tree independently computes the expected fingerprint, and only equality allows reusing the offered descriptor/object without rendering. A mismatch means prepare the committed surface from captured inputs, not upload the live observation under HEAD. Normal live reading can continue showing working edits independently.

## Bounded incremental work

On startup and each selected-context change, walk the catalog lazily with one bounded worker rather than enqueueing all surfaces into unbounded memory. For each surface, DescribeSurface against captured immutable inputs gives its expected input key BEFORE rendering. Check the normal local store, then directly fetch the shared `fragments/<input-key>/descriptor` and verified objects before rendering a miss. Context/surface entries are useful prefetch/discovery but are not required for that exact-key hit. A missing new-commit context entry must not force rendering when the unchanged descriptor already exists remotely: reuse it and publish only the missing new context entry after ensuring dependencies/descriptor exist at the upload destination. Local hits can be offered directly to the background publisher without a CDN lookup. Prepare only a miss using the same producer used by normal requests and export, persist it locally, then publish its ready entry. Unchanged fingerprints across commits reuse prior descriptors/objects before render, even when unrelated commits change the context address. Continue after a surface failure so other ready entries can publish independently; leave failures pending for reconciliation. The runtime never creates a complete export manifest; that belongs to the explicit runtime-independent export operation.

Poll selected ref identities at a modest interval using existing HEAD-reading support where applicable, not a full diff/build on every tick. Coalesce redundant notifications and superseded unstarted work to the latest selected context; historical every-commit replay and all branches are outside scope. A started unit always retains its captured identity, so a later ref change cannot mix its output into another context. No priority scheduler is needed: foreground requests use their own producer path and never wait behind this worker. Share prepared results opportunistically without sharing an unbounded speculative queue or a worker lock.

## Verification and completion

Add tests with an injectable tick/ref resolver and producer counters. After an idle period longer than the existing watcher cutoff, advance the selected ref without HTTP requests and observe new entries. Edit one of two fragments and commit: only the affected producer runs; delete/omit the new context entries while retaining remote unchanged descriptors and assert direct-key reuse still avoids rendering; an unrelated source commit does not rerender unchanged narrative inputs. Create dirty changes alongside the selected commit and offer their live response bytes; verify the captured worker reuses them only on expected-input equality and otherwise prepares/publishes the committed bytes. Hold one producer then advance the ref and assert each emitted entry retains one exact context. Stop the server and verify no further Git reads or preparation occurs.

Run `go test ./internal/server -run 'SharedWatch|StoppingTheWatcherWaitsForIt'`. The manager inspects the idle no-browser run and counters. This Task consumes the earlier complete surface catalog, captured-commit loader and shared integration; it does not implement those again. `automatic-sync`, `incremental-generation`, `commit-identity` and `bounded-cache-cost` remain unverified until checked. The linked server-lifetime walkthrough explains this Task.
