# Prepare and publish selected commits while the server is idle

Start shared preparation and publication with the running local server when a publication destination is configured. It must continue without page visits, observe the selected committed repository context and offer independently ready fragments to the publisher. This implements commit-warming in the existing shared story. It must not invoke the explicit full-export command or require a browser, Git hook, CI workflow, daemon or automatic Git fetch.

## Why the current watcher is not enough

`startWatching` already owns a cancellable goroutine and waits for it on shutdown. Its `watchSaga` polls current files and HEAD, but pauses after `pollIdle` when there have been no requests. Its warmer asks three live endpoints and discards their responses. Keep that live-working-tree behavior and existing freshness contracts. Add a small shared-preparation loop under the same server lifecycle instead of making ordinary documentation warming an always-active full render.

Use the earlier export phase's captured-commit loader and canonical surface catalog. Resolve only the currently opened Saga/source selection and comparison expressions to full commits; a full SHA stays fixed, while HEAD or an explicitly selected symbolic ref can advance. Capture the Saga commit, source/against/head commits and renderer/representation context once per run. When Saga and source live separately, keep their captured identities explicit. Committed preparation reads captured Git bytes through the existing planned snapshot adapter, never current dirty files relabelled as that commit. Normal live reading can continue showing working edits independently.

## Bounded incremental work

On startup and each selected-context change, walk the catalog lazily with one bounded worker rather than enqueueing all surfaces into unbounded memory. For each surface, look for a matching shared entry, then the normal local store's actual-input fingerprint before rendering. Prepare only a miss using the same producer used by normal requests and export, persist it locally, then publish its ready entry. Unchanged fingerprints across commits reuse prior descriptors/objects before render, even when unrelated commits change the context address. Continue after a surface failure so other ready entries can publish independently; leave failures pending for reconciliation. The complete manifest is attempted only through the closure checker.

Poll selected ref identities at a modest interval using existing HEAD-reading support where applicable, not a full diff/build on every tick. Coalesce redundant notifications and superseded unstarted work to the latest selected context; historical every-commit replay and all branches are outside scope. A started unit always retains its captured identity, so a later ref change cannot mix its output into another context. No priority scheduler is needed: foreground requests use their own producer path and never wait behind this worker. Share prepared results opportunistically without sharing an unbounded speculative queue or a worker lock.

## Verification and completion

Add tests with an injectable tick/ref resolver and producer counters. After an idle period longer than the existing watcher cutoff, advance the selected ref without HTTP requests and observe new entries. Edit one of two fragments and commit: only the affected producer runs; an unrelated source commit does not rerender unchanged narrative inputs. Create dirty changes alongside the selected commit and inspect published bytes. Hold one producer then advance the ref and assert each emitted entry retains one exact context. Stop the server and verify no further Git reads or preparation occurs.

Run `go test ./internal/server -run 'SharedWatch|StoppingTheWatcherWaitsForIt'`. The manager inspects the idle no-browser run and counters. This Task consumes the earlier complete surface catalog, captured-commit loader and shared integration; it does not implement those again. `automatic-sync`, `incremental-generation`, `commit-identity` and `bounded-cache-cost` remain unverified until checked. The server-lifetime walkthrough will link it.
