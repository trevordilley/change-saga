# Reuse saved narrative fragments and persist responses in the background

Make the first local fragment path useful during normal `change-saga open`. A repeat read, including after restart, should use saved narrative HTML instead of executing the same projection/template again. The normal miss response still comes first.

## Concrete change

Initialize the fragment store and one bounded persistence worker as part of the local server lifetime. Factor cache lookup and `renderNarrativeFragment` into a small shared preparation function that captures inputs and returns owned bytes plus their entry metadata. Requests and warming call that same function; the later exporter can drive it over the full surface set without a second renderer or cache implementation. Keep HTTP response writing outside the preparation function. A matching request hit writes the saved bytes; a miss writes the prepared response, then attempts a non-blocking handoff of owned bytes to the worker. The worker writes the object/index through the store. If its queue is full, skip this best-effort write rather than blocking the request. Let ordinary later demand or warming refill it.

Keep foreground rendering out of the background warming queue. A requested miss runs normally; this first version needs no application-wide priority scheduler or distributed lock. End and join the owned worker when the server stops. Do not change user-facing behavior when the cache is unavailable: the existing render path remains the fallback.

After existing data-cache warming, enumerate eligible non-slide narrative Markdown/plain-text fragments and call the same producer/cache path in a single background pass. Reuse what already exists; do not render a second time only to write disk. Keep existing data warming useful. The current watcher's idle policy can remain for this local stretch; the later shared sync job has its separately stated server-lifetime requirement.

## Make generation incremental

Before rendering a selected surface, compute its fragment-input fingerprint and look for a prepared descriptor, including output prepared under an older snapshot. Reuse unchanged bytes in the new snapshot's surface mapping. Render only misses or fragments whose relevant input/renderer changed; render the whole affected fragment, not an HTML patch.

Add a real-Git fixture with two narrative explanations. After both are prepared, commit a change to one explanation. Opening/warming the new snapshot must render that explanation once and reuse the other without another template run. An unrelated source-file commit must not rerender these prose fragments when none of their rendering inputs changed. Record actual render counts, not an invented percentage speedup.

The explicit static-export entrypoint drives this same cache-backed preparation for the full view, then packages its ready objects. This naturally warms the normal cache. Runtime requests, local warming and later shared sync do not invoke a full export or wait for a complete website. Pages receives a full bundle, while normal sync can publish individual ready objects. Generated output remains outside Git.

## Dependencies and walkthrough

Depends on `store-local-fragments` and `render-narrative-fragments`. See Response first, Current foundations and Local work sequence. This Task checks Expectations `local-static-reading` and `response-before-caching`. No shared destination or network service is required.

## Verification and completion

Use a small real-Git Saga fixture and a render counter: cold read renders once; after persistence, repeat read and server restart use disk without another render. Edit the explanation or change renderer/context and observe fresh output. Delay the disk worker and fill its queue, then verify the HTTP body completes without waiting for disk and no extra render is used for persistence. Check the current anchor/read behavior remains intact.

Add focused integration tests named for these behaviors, then run `go test ./internal/fragmentcache ./internal/server -run 'FragmentCache|NarrativeFragment|TestFragmentContentNeverLoadsTheSourceComparison'`. Also record a simple cold/warm comparison and cache size on the same fixture; do not claim a percentage speedup or an agreed latency SLA.

The manager checks the write-response/handoff order and watches the restart reuse in the actual reader. This delivers the narrative-fragment slice, not the full UI or a complete publication.
