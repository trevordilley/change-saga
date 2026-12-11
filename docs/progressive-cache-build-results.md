# Committed publication cache construction

Code commit: `963426d12224bd62a2d8fa9021044d7a6e336f76` on
`perf/efficient-native-cache`. The owning workspace remains at
`5f5181bb5f1f07d559ddf15e642777125b9bb682`; its index was preserved.

## Changes

* Resolve review ranges and acquire inputs inside one open committed snapshot,
  replacing the two-snapshot publication path. Keep ordinary native/export
  snapshot semantics.
* Share narrative, full-document, requirement, projected-requirement, quality,
  inventory, prototype, theme and whiteboard inputs among converted consumers
  for that snapshot. Relation projections receive their own slice. Borrowed
  history readers remain inside the owning callback.
* Save each successfully computed review-range intersection independently.
  Its key includes exact range commits, documented code, effective comparison
  inputs, repository namespaces and renderer version. Unchanged intersections
  survive prose commits and interrupted aggregate builds. Canceled, provisional
  or corrupt results do not authorize reuse.
* Memoize accepted current-record envelopes by actual bytes with an 8 MiB
  in-memory bound, and memoize raw-content canonical digests with a 4,096-entry
  bound. File checks/reads and domain decoding remain; callers receive separate
  envelope byte slices. The duplicate-key decoder itself is unchanged.
* Preserve the existing reference-planning API through the provisional-result
  wrapper. That wrapper had hidden the API from coverage, causing complete
  repository patches instead of the existing selected-path operation. No
  additional warmup workers were enabled.
* Within an immutable committed source snapshot, retain Git's per-path attribute
  answers, including empty answers, with a 16 MiB bound. Different comparisons
  reuse those answers. Ordinary live and strict-native readers retain fresh
  attribute reads; closing the capture releases its answers. Attribute bytes and
  comparison identities remain identical to the native path.

## Measured construction result

The real committed Saga/source pair was used, not generated fixture data:
Saga `5f5181bb5f1f07d559ddf15e642777125b9bb682`, source
`9559f4c91ac65a97d4a262842a2eb2765e71f8ca`.

A fresh isolated generated cache was constructed in **33.882 seconds** to the
selected context key. Including extraction cleanup, the test took 36.021
seconds. The normal publisher was paused for the measurement and resumed.

| Measurement | Result |
| --- | ---: |
| Native fact acquisition | 28.854 s |
| Related-review calculation, nested within acquisition | 25.142 s |
| Range resolution | 0.635 s |
| Review landing detection, nested within acquisition | 0.572 s |
| Shared narrative / records / quality / inventory loads | 1 each |
| Independent review-range results computed | 22 |
| Actual Git attribute queries | 9 |
| Newly evaluated attribute paths | 11,581 |
| Reused path-attribute answers | 7,943,120 |

Inclusive durations nest and must not be added. Cached-path counts are logical
answers, not that many avoided Git processes or unique filesystem paths.

This was the actual cache-construction path, without SDK/publication or browser
work. The server test package had inlining disabled to bound compilation cost;
runtime limits were GOMAXPROCS=2 and GOMEMLIMIT=512MiB. Git objects and OS page
cache were shared and not flushed. It is not a production timing speedup ratio
or a full-Saga publication result.

Evidence:
`/tmp/static-saga-efficient-cache/literal-963426d1/{test.log,trace.complete.json,manifest.json,result.json}`.

## Production diagnostic

The frozen, normally optimized CLI was also run for 300 seconds with a fresh
local generated cache and empty local MinIO bucket. It acquired the **same
context key at 288.027 seconds**, but completed **zero public Ready fragments**
within the bound. Nine discovery/bootstrap objects were persisted/uploaded;
these are not nine rendered pages. Credential, upload and immutable publication
conflict failures were zero.

This full server run spent 203.742 seconds inside native fact acquisition,
including 145.648 seconds in related-review computation. It still loaded each
shared typed input once and issued nine attribute queries. SDK HEAD/PUT spans
were about 0.157 seconds in total. The isolated builder and full server have
materially different timings; the cause of that difference has not been
established. **The 34-second isolated result must not be presented as production
startup or publication latency.** No before/after production speedup is claimed.

Evidence:
`/tmp/static-saga-efficient-cache/cold-963426d1/{manifest.json,result.json,trace.complete.json}`.

## Verification

Focused normal and race checks cover native context/fact parity, feature/story/
criterion canonical input parity, fixed-range reuse after a prose commit,
independent result persistence, cancellation, corruption, separate returned
bytes, bounded record caching, and reference-planning/provisional-result
behavior. Existing resolver checks compare planned and complete comparisons.
Existing mutable attribute/configuration/index/history checks remain in scope.

The native attribute-query regression answers twelve overlapping range questions
with one Git attribute query and equal comparison identities. The corresponding
ordinary native test still requires fresh queries on each batch.

The complete current-record test suite also passed. A synthetic 500-element
record benchmark measured repeated envelope reads at 71.318 ms uncached versus
1.446 ms cached, with 63,107 versus 2 allocations. This measures that operation
only and is not an application or publication speedup.

Two earlier five-minute production diagnostic passes (before the attribute
answer cache) did not acquire an initial context. The first left 18 independently
completed range-cache records; all 18 stored checksums were verified. These are
intermediate derived results, not published pages. The source profiles exposed
full-patch fallback and repeated repository-wide attribute queries. Those red
runs are retained, not relabeled as passes.

The five-minute whole-Saga publication target remains a separate acceptance
criterion. Publication still must discover and prepare every required body,
resource and delivery record; a successful cache build is not site completeness.

## Installation

The normally optimized code build is installed as tracked service
`16315bf3-8a00-4850-ac2b-fcf1c40e905d`, PID 50038, API port 63370, diagnostics
disabled. Only the previous owned publisher was stopped. The original generated
cache, MinIO bucket and source commit were retained. The replacement acquired
the same `a4650eaf…` selected context. The existing `cab2aecc…` preview still
returns HTTP 200 with the exact same body SHA-256. Installation is not a claim
that every fragment is published.
