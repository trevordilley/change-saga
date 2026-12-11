# Efficient construction of the committed publication cache

## Decision

Optimize cache construction before treating lazy loading as the performance fix.
The main opportunity is sharing committed reads and independently reusable
derived results. Moving the existing complete build off the critical path would
improve first publication, but would not remove its total work.

This is an evaluation, not an implemented optimization or a five-minute SLA.
No production code, cache contents, publisher configuration or renderer output
was changed for this evaluation.

## Evidence and limits

The evaluated publication binary is code commit
`1f9a47fa672e2e8d6f464f9aa6638b58551d9302`. The selected Saga commit is
`5f5181bb5f1f07d559ddf15e642777125b9bb682`, with source commit
`9559f4c91ac65a97d4a262842a2eb2765e71f8ca`.

The cold run used a separate empty artifact cache and bucket. Its final
observation at 303.844 seconds reported zero origin-accepted units and no
selected context, hosted HOME, or native narrative. The normal warm-cache
publisher was restored afterward. This proves the current pre-publication
path misses the five-minute goal; it does **not** attribute those seconds to
individual loaders or prove that JSON parsing is the dominant cost.

Local evidence is retained at
`/tmp/static-saga-cold-ab-20261211T214030Z/five-minute-result.json`.

Read-only inspection of that committed checkout found:

| Input | Count / size |
| --- | --- |
| Saga files, excluding hidden directories | 5,712 |
| JSON files in that walk | 5,264 / 5,966,854 bytes |
| Current-record files | 405 |
| JSON files beneath legacy `revisions` directories | 0 |
| Review directories | 25 |
| Plan phases / checkpoints linked to reviews | 67 / 0 |
| Entire selected Saga commit tree | 7,338 files / 30,518,363 blob bytes |
| Refs copied into the isolated input repository | 977 |

The blob totals are sizes, not checkout timings. The JSON total includes more
than the inputs consumed by any one loader. The source commit is distinct from
the Saga commit; its exact tree size was not measured here.

An older instrumented run attributed 182.89 exclusive seconds of 219.85 seconds
to native fact capture. It used earlier code, a different Go toolchain and two
fact captures, so its 83.19% share must not be applied to the current binary.
Report: `/tmp/static-saga-prepdiag-364d/result.md`.

## Findings

### 1. Cache lookup happens after expensive setup and observations

`prepareSharedSelectionOnce` resolves saved ranges through
`ReadSelectedSnapshot`, then opens another selected snapshot for acquisition.
The snapshot reader creates a private committed Git view, checks out source
files and extracts the Saga. `BeginCommittedReadTree` initializes a private
Git directory, configures it, copies captured refs and checks out the commit.
This setup precedes lookup of saved native acquisition data.

`captureSelectedNativeFacts` also loads the narrative and computes all review
landing states before calling `lookupNativeAcquisition`. A hit therefore does
not mean a cheap lookup at the start of the operation.

Recommendation: open one owned committed read session for selection and
acquisition, retain the already read narrative, and look up commit-only
components before history-derived observations. Reuse a materialized tree within
its owning session where compatible. Avoid retaining expired temporary paths.
Measure ref installation and checkout separately before replacing them with a
larger persistent materialization cache.

### 2. Cache granularity prevents reuse across small commits

The native acquisition key includes the whole snapshot context, review ranges,
landing data and a refs observation. Any selected commit change misses this
combined entry, even if most requirement records, inventory and review ranges
are unchanged. The completed bundle is saved only after all capture succeeds.
Several early returns suppress saving the whole bundle; completed subresults
are not individually checkpointed there.

Recommendation: keep the existing cache placement and disposable storage, but
store components independently. Use committed blob/subtree identities for
loaded records; exact base/head plus consumed code inputs and renderer policy
for comparison results. Include dependencies and format versions. Record
completed components immediately and assemble the view from their handles.
Unchanged records should survive a new Saga commit without being decoded again.

### 3. Loaders do not share one immutable input dataset

The opening selection loads the narrative; native acquisition loads it again.
When reviews exist, acquisition later calls the broader `saga.Load`, which
also loads narrative information. Requirements, quality, inventory, prototypes
and whiteboard metadata are acquired through separate loaders. Later native
body owners can load their domain data again instead of consuming a shared
committed read provider.

Recommendation: introduce a typed, session-owned input provider backed by the
existing snapshot cache. Each input component loads once, concurrent consumers
share its in-flight result, and consumers receive read-only values. Bodies must
still obtain full native inputs; the reduced shell metadata currently saved by
`nativeAcquisitionMemo` is not an adequate substitute for a full body dataset.

### 4. Review intersections have a useful cache boundary that is discarded

`buildRelatedReviewsUsing` already keys its `touched` map by review base/head,
documented-code digest and attribute identity. However, cold acquisition passes
a newly empty map. An acquisition bundle miss therefore cannot reuse individual
unchanged review intersections from an earlier bundle. All reviews are
intersected before the combined facts receipt is produced.

Recommendation: persist or session-reuse the existing per-range results with
their exact inputs. Rebuild only affected intersections and the inexpensive
record-link aggregation. Keep review landing observations separate from
commit-only record data; do not silently discard an observation that actually
changes the rendered body. Key the full derived result by its consumed inputs,
including renderer policy and comparison attributes where relevant.

### 5. Parsing and projection repeat work within a single load

`currentrecord.Decode` token-walks the complete JSON for duplicate keys, then
decodes it again. `Read` invokes it for the envelope and embedded content/state;
`Project` invokes it again for the domain type. Digest construction and some
visual input detachment also marshal/unmarshal their values multiple times.

Recommendation: first avoid repeated record loads. Then benchmark a shared
validated raw-record representation and a cheaper duplicate-key scanner while
retaining domain decoding. Preserve duplicate-key rejection (including escaped
and nested keys), unknown fields, malformed/trailing JSON and digest semantics.
The main-workspace performance effort has already proposed decoder work; avoid
a competing implementation of that file.

### 6. Two tempting candidates are not established causes here

* `plancheckpoint.Stories` reloads requirements and quality for each checkpoint
  report. It should accept shared inputs, but this selected Saga has no linked
  checkpoint reviews, so that branch is not an explanation for this run.
* `AuditPins` can scan the entire Saga on compatibility paths. This checkout has
  no JSON under legacy revision directories. Current whiteboard reads return
  before legacy normalization. Do not attribute the cold delay to repeated pin
  audits without observing those calls; the separate DayLight whiteboard report
  concerns a different workload.

## Preserve the improvements already present

The committed Git policy already freezes its inputs across bounded passes of
one job, repeated mutable source validation is skipped for that committed view,
completed native acquisition metadata is already persisted, and prepared body
bytes have a separate reusable cache. Completed graphs can remain idle, and
confirmed immutable upload records are reused within the publication session.
The proposal extends those mechanisms; it should not rebuild them under new
names or restore per-fragment mutable-environment checks.

## Proposed implementation order

1. Add bounded substage timings and operation counts around snapshot creation,
   range resolution, landing detection, each domain loader, related-review
   intersections, encoding and cache lookup/save. Record the active stage at a
   five-minute cancellation. Existing `native_facts` timing is too broad.
2. Share the owned snapshot/narrative and loaded domain components within a
   committed job. Add independently reusable comparison results using the
   existing per-range input identity. These changes remove work even if the
   overall build remains upfront initially.
3. Persist completed components with blob/subtree-based reuse across commits and
   interrupted runs. Cache layout remains private and versioned; no second
   authored history store or complete precomputed graph is required.
4. Integrate measured decoder improvements and eliminate proven redundant
   projection/serialization. Increase concurrency only after checking memory,
   contention and per-stage cost under the existing limits.
5. Let fragments consume this provider independently. This improves first-use
   latency without duplicating the cache-building work in another pipeline.

## Acceptance criteria

Measure the same commits and renderer with the existing GOMAXPROCS=2 and
GOMEMLIMIT=512MiB, recording host-load limitations. Include time before the
first fragment. Use five-minute bounded cold runs, with the active incomplete
stage reported at cutoff; do not extend them into hours automatically.

* Cold: each immutable record is read/validated for its shared representation
  once per required type/codec; later consumers reuse it. Domain projections
  and compatibility checks are counted explicitly rather than hidden under a
  claim that every JSON byte is parsed exactly once.
* Same-commit warm: unchanged components perform no domain reload or repeated
  comparison calculation after their cache records are verified. Opening a job
  may still perform lightweight identity and object-availability checks.
* One-record commit: unchanged component blobs and independent comparisons are
  reused; only changed inputs and their affected derivatives rebuild.
* Interrupted build: independently completed components are reused on resume.
  Incomplete or canceled results never authorize a cache hit.
* Correctness: selected HTML, discovered links, native digests and derived review
  results agree with the native path. Missing input objects and corrupt cache
  records regenerate or report the specific missing input, without publishing
  a false Ready result.

Report first usable fragment, total completed obligations, total cache-build
time, actual read/decode/derivation counts, peak memory and the slowest stages.
An earlier first fragment alone is not evidence of lower total construction
cost, and the five-minute full-Saga goal remains unproven.

For scale, the restored publisher reported 5,104 discovered obligations while
enumeration was still incomplete during this evaluation. Even that lower bound
requires about 17 completions per second over a full five minutes, or about 19
per second if construction consumes 30 seconds. These are planning rates, not
measured renderer throughput; obligations include variants and supporting reads,
not just pages. Efficient cache construction is necessary, but the five-minute
goal also needs a separate sustained preparation/publication throughput check.
