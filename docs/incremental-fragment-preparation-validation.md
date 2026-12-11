# Incremental preparation validation

Progressive bucket publication now retains typed pending identities in the normal original-owner fragment cache. It does not require full export or complete graph discovery before useful fragments can be published. Commit-selected native inputs, normal body verification, conditional publication, and object-before-Ready ordering remain authoritative.

## Delivered boundaries

- Callback-free discovery graph and checksummed bounded checkpoints. Restart preserves unfinished FIFO work, revokes old claims, and requires current owner/input/store rechecks.
- Detached native metadata acquisition under fresh source/configuration/attribute/range guards. Callback-local native sources and relationship analysis are shared by sibling product selections; borrowed resolvers, producers and source trees do not survive the callback.
- Runnable native requests are reacquired only when their frontier entry is eligible. New body reads extend the graph. Required delivery resources wake their actual waiting parents. Eight priority jumps per pass advance retries and owned first-presentation hints without increasing the 64-attempt ceiling.
- Per-input, body-digest-bound discovery records use the normal cache. Foreground reads consult available local records; they do not wait for optional remote metadata. Optional persistence uses the existing response-after-flush background intake.
- New commits start from current native roots. Fresh owner input identities reuse compatible bodies and discovery; old-context nodes are not copied wholesale, so removed roots do not retain obsolete work. This is not a new O(changed-files) invalidation engine: native owner capture still establishes compatibility.
- Configured background transfer publishes content-addressed discovery chunks, immutable per-input associations, and committed-context/surface associations. Bounded compatible imports suggest typed work and never authorize native bytes. Independent reader B imports through normal descriptor/object verification and then works locally without shared reading.

Graph format, acquisition projection format and discovery chunk format are independently versioned. Git commits own authored history. These derived records introduce no content revision IDs and are not artifact GC roots.

## Concrete checks

All runs used Go 1.26.6. Focused normal and race checks cover source/configuration/attributes/saved-range changes, cancellation, immutable conflicts, denied publication recovery, current competing owners, missing internal source refusal, queue fairness, checkpoint corruption/limits, cache eviction, and optional persistence saturation.

Native resume test: three fresh selected callbacks prepare 12 different native bodies without reacquiring already completed requests. Publisher test: two unchanged 64-attempt passes reach 128 distinct public native units. A separate actual hosted-font test withholds the mandatory font, checks no parent Ready, persists the exact font, wakes the original parent, and publishes its Ready normally.

Warm local discovery test adds no rendering or producer discovery after the first materialized record. A real two-commit native fixture changes one fragment: the changed input is captured/rendered again; the unaffected fragment reuses both body and discovery. Corrupt or incompatible metadata falls back to the normal owner.

Independent reader B starts in a separate empty normal cache. Four TLS GETs import an exact native body and compatible discovery chunk, with zero corresponding renders/discovery calls; subsequent shared-disabled preparation reuses the local record. Interrupted associations, tampered chunks and immutable input-association conflicts remain negative cases. Foreground mode makes no extra discovery requests after good shared native bytes arrive.

## Real bucket/browser evidence

The checked-in [machine summary](evidence/incremental-fragment-preparation.json) records the measured scopes.

The generated fixture has 24 current-record stories and 72 criteria. It starts with an isolated cold cache, publishes through the real existing loopback MinIO/nginx setup, drops process-local bookkeeping after two passes, and resumes from normal checkpoints. It settles all 557 discovered units in 11 bounded passes: 556 native units accepted and one native absence. No queued/waiting/failed graph nodes remain. Native facts are captured once and reused ten times. Measured preparation duration is 356.396 seconds; fixture construction is excluded.

Home, first feature/story/criterion were first observed Ready after the first completed pass, around 37.1 seconds; the late criterion was observed around 247.2 seconds. These are coarse after-pass observations, not precise initial publication timestamps or paint/cold-load benchmarks. The 2,903 render observations include derived transport/package projections and are not a native-page count or a count of redundant renders.

Actual Chrome makes native Home → feature → story → criterion clicks, reloads the criterion, then opens/reloads a late branch. All four checks pass with zero page errors and pending alerts. The screenshot was visually inspected.

A separate actual native SVG fixture has its exact first-frame Ready in the first 64-attempt pass, observed at 33.146 seconds while 89 graph nodes remain queued. All 165 discovered units subsequently settle in three passes, 88.697 seconds total; 164 native units are accepted and one native absence is retained. Actual Chrome renders the native authored SVG in its opaque-origin frame, then reloads the slides with no pending/error alerts. Its screenshot was visually inspected. The fixture has an empty overview placeholder named Onboarding, so the probe uses the real native slides entry and authored thumbnail; the initial placeholder-click failure is retained in local evidence, not relabeled as success.

The fixture runs do not establish a speedup ratio, an all-repository latency guarantee, complete repository-Saga publication, or full-export acceptance. Live repository verification is a separate final integration step.

## Baseline exceptions

Two older tests encode ordering assumptions that already fail on unmodified d07cf057, before the retained-frontier integration: TestSharedReconcileDecksHostedPendingResourceRetry expects no product capture before its lazy child; TestSharedReconcileLazyProductOwnerHeldAfterProseOriginAcceptance expects both prose units before the now-early navigation owner. Go overlay runs reproduced both baseline failures. They were not weakened or relabeled. The focused current tests above establish the retained publisher, current ownership boundaries, recovery, and real-browser outcomes.

## Actual Saga integration and bounded continuation

The first real-Saga publisher pass retained 5,096 discovered identities and accepted 60 native units before the unchanged ten-minute bound. Actual bucket-origin Chrome navigation from Visual implementation documentation to Stories, the first individual story, its media acceptance criterion, and reload passed. This is selected-route evidence, not whole-Saga completeness. Onboarding's slide directory loaded, but its first artwork and many badge reads were still unpublished.

That live run exposed an inherited watcher bug: generation de-duplication discarded later retries of the same unchanged commit, stranding the retained queue after its first pass. Issued-notification sequence numbers now distinguish a previously queued, validated duplicate from a new scheduled retry. Regression tests require three unchanged-observation passes after a unit bound, a time bound and an ordinary pending failure, while preserving the existing equivalent-notification de-duplication test. The unmodified watcher fails the retry regression.

Fresh source validation now batches overlapping committed comparison ranges under one current settings/attribute observation. Each identity remains byte-equal to independent native `ComparisonIdentity`; settings, actual native attributes, environment, history overrides, object availability, cancellation and before/after stability checks remain required. No validation answer is retained across calls. Borrowed selected-index and ordinary live contexts both have native parity tests, including deleted and unusual paths, nested/global/info attributes, index fallback, same-size/mtime edits, configuration, replacement refs and pruned objects. Oversized or unrecognized native attribute output falls back to independent validation.

A single bounded warm measurement on this actual repository's 23 overlapping committed ranges took 1.395 seconds independently and 0.134 seconds batched (Go 1.26.6). This measures only comparison identity validation; it is not a page-load or end-to-end preparation speedup. The benchmark is opt-in and reads committed trees without changing the repository.

The next real-Saga run (b8478506) advanced through three consecutive bounded passes: 64, 128 and 193 origin-accepted units, while completed graph entries increased from 57 to 120 to 184. The queue retained its untouched tail and all credential/upload/conflict counters stayed zero. This warm-cache run establishes continuation, not cold throughput or whole-Saga completion.

Live inspection also exposed a delivery continuation that consumed no remaining priority slot and was then appended behind the untouched inventory. Deferred priority is now retained in the graph checkpoint (preparation format 2). A same-pass wake retains a next-pass turn, and deferred candidates precede failures that already consumed a turn; the eight-jump/64-attempt limits still leave ordinary FIFO work progressing. Tests include a ninth continuation behind eight persistent failures, same-pass deferral, restart of scheduling metadata, and the existing 128-retry/56-fresh fairness check. Scheduling hints grant no native-input or readiness authority. The native Onboarding role supplies its actual initial slide target, whose matching owned entrypoint is prioritized regardless of fragment storage order.

Initial root scheduling now puts each current destination's ordinary Full page before its sibling HX/core variants. All original variants remain in the graph. The existing reader falls back to an independently verified Full page only when HX is pending; invalid HX bindings still refuse. This changes preparation order, not rendering/admission or the publication contract. An 80-destination test checks Full breadth and preservation of every native representation.

The first format-2 cold recheck ran concurrently with other validation and the previous publisher, reached 421 origin-accepted units after restart, then stopped at the test harness's eight-minute total deadline without settling its remaining graph. Its incomplete evidence is retained at `/tmp/static-saga-frontier-acceptance-final-v2`; it is not a convergence pass. The total multi-pass acceptance harness budget is now twelve minutes to permit the complete SDK exercise; the production ten-minute pass and 64-attempt bounds are unchanged.

## Final format-2 acceptance

Engine commit 972080fb passed the final cold generated fixture: 557 settled graph entries (556 native accepted units plus one native absence), 11 unchanged bounded passes including checkpoint restart, native facts capture=1/reuse=10, and 455.549 seconds of preparation. Home/first feature/story/criterion were first observed Ready after the first completed pass (46.8 seconds); the late criterion was Ready after the second completed pass (98.9 seconds). These are after-pass Ready observations, not paint times. Real bucket-origin Chrome feature/story/criterion navigation and late-branch reload passed with zero page errors or pending alerts.

The separate cold native SVG fixture settled all 165 graph entries in three passes, 127.346 seconds. Its first frame was Ready in the first pass at the 50.474-second observation while 89 nodes were still queued. Actual Chrome rendered the authored SVG in its opaque-origin frame and reloaded with zero pending alerts or page errors; screenshots for both fixtures were visually inspected.

That SVG fixture recorded 164 native render calls and 679 derived delivery/projection render calls, 1,452 cache hits, 843 total cache misses/renders, 2,293 discovery captures across native and derived preparations, two discovery-index hits, 3,336 persistence calls, 6,674 SDK HEAD calls, 1,543 successful PUTs and 5,131 existing-record reuses. The broad preparation/discovery totals include composed and derived outputs, not 2,293 native fragments. Native facts were captured once/reused twice. Exclusive stage time was dominated by persistence (58.616 seconds), fresh input validation (41.477 seconds), HEAD (8.595 seconds) and PUT (8.361 seconds); actual rendering totaled 0.913 seconds exclusive. These counters identify remaining persistence/validation/confirmation cost; the retained graph does not eliminate every repeated delivery operation.

All 14 current dynamic-adapter browser cases also passed (462 concrete requests), including verified Full fallback while HX is pending and refusal of an invalid HX binding despite a valid Full receipt. The original failed eight-minute run remains recorded separately. The final machine summary links both successful scopes; no whole repository-Saga or full-export completion is inferred.

## Immutable preparation reuse

Commit-pinned comparison path plans now survive repeated validation within the owned selected-read-tree callback. The retained plan includes each range's split path list and the sorted combined native attribute stdin. It is bounded to 64 MiB, released with the callback, and bound to the exact root, commit ranges, history/settings state and environment. Availability, effective native attributes, configuration, history and before/after stability still use fresh observations. No mutable validation answer is retained. Ordinary live callers and oversized plans keep their native behavior.

Derived delivery artifacts now persist in dependency-ordered groups under one original-owner writer lease. Duplicate objects/descriptors/unchanged entry selections in that group incur one durable publication. The first publication retains the existing file and directory sync barriers. Cancellation or failure creates no reusable success receipt; the next group verifies/publishes normally, including after pruning. Ready is still advertised only after the existing selected-source guard and all prerequisite publications succeed.

The [machine comparison](evidence/immutable-preparation-reuse.json) records the measured scopes. On the actual repository's 23 commit ranges, ten-iteration validation microbenchmarks measured 192.7 ms/op without the retained plan and 95.0 ms/op with it, with allocations 137.6 MB/op and 25.4 MB/op respectively. The retained plan occupied about 20.7 MB. A separate shared-dependency durable-publication microbenchmark measured 454.5 ms/op individually and 290.0 ms/op batched; three iterations are directional evidence only.

The before/after cold native SVG fixture settled the same 165 graph obligations, with identical render/cache/SDK counts and one native facts capture plus two reuses. The new persistence grouping suppressed 457 duplicate descriptor publications. Baseline persistence recorded 3,336 recursive calls; the new path recorded 378 ordinary calls plus 343 groups, so those call totals are not directly comparable operations. Exclusive persistence time was 72.2 seconds before and 60.7 seconds after (ordinary plus group stages); total fixture time was 145.6 versus 140.5 seconds. The live publisher and some validation work ran concurrently, so these times do not establish a large-Saga speedup ratio. Native rendering, conditional S3 publication and the 64-attempt ceiling are unchanged. Full-repository publication remains a separate ongoing run.
