# Reuse saved narrative bytes and persist after responding

Make ordinary narrative reads reuse prepared HTML during normal `change-saga open`, including after restart. Keep the stable Task ID reuse-and-warm-fragments; actual warming enumeration has been split into warm-narrative-fragments so this integration is a credible two-day human Task. The resulting path is the first visible slice of reopen-prepared-saga.

## One cache-aware preparation path

Add proposed prepareNarrativeFragment around the preceding capture, key, lookup and producer APIs. Its result owns body bytes, content type, descriptor and optional context-entry metadata. Compute the selected input fingerprint before template projection. On a compatible local descriptor hit, return saved bytes. On a miss, render exactly once from that same captured value and return its ready result. A context/surface map may help discovery but cannot override a differing current fingerprint. A new context can reuse an older input descriptor without rendering. Keep response writing and persistence policy outside this preparation function so the warmer and later exporter can use it directly.

Wire eligible fragmentContent requests through it. Keep 404/500 behavior, unsupported families, browser no-store headers and live lazy endpoint links on their current contracts. A missing/damaged/unavailable cache falls back to normal capture/render; it is not a request failure. Foreground rendering is not submitted to a speculative queue and does not join a warmer's render or wait for a writer/cleanup lock. Concurrent demand and warming may duplicate a render in this first bounded implementation; output hashing and atomic publication deduplicate saved bytes without a priority scheduler.

## Response order and lifetime

Create one bounded persistence worker owned by the server lifetime. A successful handler writes the whole owned response and flushes through the supported net/http response interface before attempting a nonblocking queue send of the ready result. On write/flush failure, skip the optional handoff. Queue entries contain owned bytes, never closures that reopen changing files. A full queue skips best-effort persistence; a later read or warming pass may refill it. A hit requiring a new context entry follows the same post-response rule. The worker alone performs request-triggered store mutation; disk errors/contended writer locks remain background misses, with no synchronous fallback write.

State the observable guarantee accurately: application response bytes are written/flushed before optional handoff. net/http may still finalize framing and the network/browser may still be receiving; there is no browser-paint or remote-receipt acknowledgement. Tests must not claim a stronger ordering. Server shutdown stops intake, cancels/joins the owned worker and may discard queued best-effort writes. No new durable-delivery requirement is created.

## Demonstrate completion

Use a real-Git two-fragment fixture and separate capture/Markdown/template counters. A cold demand renders once, persistence finishes, then a repeat read and server restart avoid that projection/template. Input reading/hash validation still occurs. Commit a change to one explanation: only it renders; the unchanged explanation and an unrelated source-file commit reuse saved descriptors. Keep that incremental check in ordinary operation, without invoking an exporter.

Inject a blocked writer, full queue, corrupted/missing object, failed response write and producer error. Observe application Write/Flush before persistence starts; blocked disk/queue/worker shutdown cannot hold a requested response. Proposed focused command: `go test ./internal/fragmentcache ./internal/server -run 'FragmentCache|NarrativeFragment|TestFragmentContentNeverLoadsTheSourceComparison'`. Manager acceptance includes inspecting the actual order and a restart demonstration in the native reader. See Response first and Local work sequence. Existing local-static-reading, response-before-caching and incremental-generation cards remain unverified until their real checks are performed.
