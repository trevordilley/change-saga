# Native shared responses

The shared reader is opt-in at `SurfacePreparer.Shared`. The existing native
Describe step captures owned inputs before lookup. Prepare revalidates those
same inputs and request, then checks the normal original-owner local store.
A local hit performs no HTTP or rendering. On a miss, the reader addresses the
exact expected input descriptor and verified object under one total configured
chain deadline. It does not need a committed context entry. Remote failure
rechecks local availability before invoking the ordinary native producer once.
Generation uses the original caller context, never the reader's expired child
budget. Original request cancellation still cancels preparation.

`app.liveSurfacePreparer` opts in only the existing admitted read-only units:
Plan Task essays, stable technical inspectors, pinned code, comparison,
coverage and history. Narrative HTTP demand uses
`prepareNarrativeFragmentContext`; its direct preparation wrapper retains its
existing signature. Child composition inherits the enclosing preparer's cache,
reader and cancellation. Dependencies are rediscovered on every successful
local or remote hit. Lazy read requests remain independent of the descriptor's
explicit empty output-dependency list.

Live full/HX shells retain their original native compositor, mutation tokens
and controls. Unsupported endpoints and provisional diagnostics retain native
fallbacks; they cannot acquire successful shared descriptors. Native status,
media type, finite headers and body remain the response contract. No generic
HTTP response cache or static export shell is involved.

Successful handlers finish `Write` and supported `Flush` before offering owned
bytes to the existing `fragmentPersistence.trySubmit`. Remote hits take exactly
the same route as locally generated or locally cached bytes. The normal store's
`PublishContext` acquires its usual bucket locks only in the background worker,
then uses its unchanged object → descriptor → entry transaction and GC rules.
No foreground disk write or lock spans HTTP lookup. Owned bytes survive cache
removal; a concurrent GC read returns verified owned bytes or an ordinary miss.
Failed writes, short writes, failed/unsupported Flush retain the existing
no-handoff behavior.

Intake uses TryLock and a bounded channel. Full, busy or closed intake drops the
optional offer without waiting or a synchronous fallback. Its atomic `skipped`
counter saturates at uint32's maximum; it measures skipped offers, not durable
pending work or publication. Background storage can stall without holding the
intake mutex. Queue payloads own independent bytes and descriptor slices.

Every live entry remains the persistence owner's LOCAL observation. A HEAD or
renderer match never labels these bytes committed. This path never constructs
an S3 publisher or invokes publication. A future immutable selected worker must
compute its own expected input and only reuse offered/persisted bytes if equal;
watcher hooks and reconciliation are separate Tasks.

Startup constructs a read-only reader without I/O whenever public read is
configured, independently of optional local-store availability. Zero and
upload-only configuration do not construct a reader or invoke HTTP/AWS. Reader
construction does not assert remote readiness.

`TestSharedResponse*` uses controlled TLS, native records, render counters,
request-scoped immutable miss observation, the normal local store and bounded
persistence. It exercises ordered lookup, exact identity/metadata, dirty input
changes, unrelated commits, original cancellation, budget expiry, child essays,
response-before-import, held mutation locks, GC, full/closed intake, failed
delivery and I/O-free readiness. Existing native regression tests cover shells,
provisional responses and comparison-free prose. These tests establish request
ordering and ownership, not WAN latency, cloud readiness or publication.

## Focused verification

On accepted base `410c5ff9f7cf7a6b8973bdb890552534f3d0218a`, the final managed
FIFO race job passed 52 top-level tests and 79 subtests, with fragmentcache at
1.372 seconds and server at 11.285 seconds. The exact Go command was:

```sh
GOTOOLCHAIN=go1.26.6 GOMEMLIMIT=512MiB go test -race -p=1 -parallel=2 -count=1 \
  -timeout=60s ./internal/fragmentcache ./internal/server \
  -run 'SharedResponse|FragmentCache|^TestFragmentContentNeverLoadsTheSourceComparison$|^TestNarrativeFragment|^TestSurface|^TestComparisonSurfaceForegroundDeliveryDoesNotWaitForPersistence$|^TestHistoryOrdinaryDemandReusesSelectedDescriptor$|^TestReviewFeedbackLiveEmptySnapshotWireContract$|^TestPreparedPlanEssayUnitsReuseWhileNativeOuterPagesRecompose$' -v
```

Host timeout was 120 seconds; process
`4704096a-5f92-4dba-aed8-5aa534b9ca5c` exited 0. The local log is
`/tmp/static-saga-shared-responses-race.log`; the process trace is
`/tmp/static-saga-shared-responses-process-trace.json`. Formatting and
`git diff --check` also passed. There was only one queued/running job at a time.

Observed request traces show zero GETs and zero renders on a matching local
hit; exact remote hits use descriptor then object without a context entry.
Missing/bad/slow remote plus concurrent normal-store fill renders zero times;
a double miss renders once. Child remote essays render zero times, while their
native enclosing page composes once. Write and Flush precede normal import;
holding the real cache lock permits further responses and a full-intake skip.
Imported entries retain the owner's local context. Native full/HX shells,
mutation controls, unsupported routes and error responses match the live path.

An earlier focused run exposed a test fixture placing `.git` inside the Saga;
the fixture now uses the enclosing repository. A broader native regression
selection passed 55 top-level tests and 76 subtests before reaching its
60-second Go timeout in the existing
`TestCoverageSurfaceFinitePagesReconstructNativeReport` catalogue traversal.
That broad run is not reported as a pass. Its log is
`/tmp/static-saga-shared-responses-regression.log`. The final narrower race job
above completed all its selected checks, including comparison-free prose.
