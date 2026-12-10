# Recovering the selected shared publication

The server's existing shared watcher owns reconciliation. It observes the opened
Saga/source selection at startup and on five-second ticks, even without HTTP
requests. The same single worker has one replaceable pending selection; it does
not replay all intervening commits. An observation with unchanged refs can still
schedule repair. Successful contexts are checked again after a minute, and
incomplete contexts receive retry opportunities with a five-second exponential
delay capped at a minute. The instance-local tick and clock seams allow these
bounds to be exercised without provider configuration or wall-clock sleeps.

A pass has a two-minute cancellation budget and attempts at most 64 native units.
The finite traversal and disposable progress map retain at most 100,000 request
identities, with no queued bodies. A sweep remembers units already attempted so
that previously accepted units cannot starve unstarted work when their recheck
interval expires. Failures stay retryable. Progress is reset for a different
captured context, including its native facts receipt. The started unit keeps its
exact selected inputs; supersession is checked between units. Shutdown cancels
observation, selected acquisition, providers and SDK requests and joins the worker
without draining pending work.

Every attempted unit follows the accepted path: native DescribeSurface and its
actual expected inputs, lock-free ordinary local lookup, bounded direct-input
public HTTPS lookup on a local miss, normal native rendering on a miss, normal
EnsurePersist, then SharedPublishUnit. Destination checks and immutable
conditional creation confirm object, descriptor and exact context entry in that
order on every retry. There is no bucket LIST, mutable latest pointer, durable
queue/database or publication lease. An unchanged descriptor remains reusable
when its new-context entry is absent. The local mutation lock is released before
network I/O. Current native Descriptor.Dependencies remains explicitly empty;
lazy SurfaceRequest reads are separate units, not fabricated output dependencies.

A cache lookup returns owned bytes or a miss. GC before ownership therefore
causes a normal refetch or native rederivation; GC after ownership cannot destroy
the uploader's bytes. The existing normal preparer persists embedded native
checks/composition inputs before publication. No context entry can become ready
until the publisher confirms its remote predecessors. GC never deletes the
shared destination.

## Independent native owner acquisition

Runtime capture now retains concrete family acquisition failures and reaches the
visitor with only acquired owners. A failed technical/product/Plan/review/
inspector/asset/wrapper owner does not abort valid independent prose or other
available families. Dependent callbacks explicitly report unavailable owners;
they never manufacture current content, absence, a 404, review states or a
replacement renderer. Original selected view/source validation and mandatory
native facts remain strict. CaptureStaticRoutes without the runtime visitor
still rejects any incomplete full graph, before exporter closure.

The owner errors survive in the returned incomplete result; bounded owner names
also appear in runtime status. Missing owners are reacquired on later passes,
including when the selected context key has not changed. The old once-only
context suppression helper records a key only after successful preparation; the
reconciliation worker does not use that suppression.

## Hosted publication integration seam

The watcher exposes two instance-local callbacks for root's separately accepted
hosted implementation:

- `selectionReady(context.Context, CapturedViewContext) error` runs after strict
  captured fact binding and before native traversal. It can conditionally publish
  the detached bootstrap even if a native owner is unavailable. An error leaves
  the pass incomplete while independent native units continue.
- `unitReady(context.Context, CapturedViewContext, SurfaceSpec, PrepareResult)
  error` runs only after the native unit's conditional origin acceptance. The
  callback must confirm all required hosting assets/projections before publishing
  an immutable route-ready receipt. An incomplete callback keeps that unit
  retryable even though its native entry has already reached the origin.

Both callbacks execute in the same cancellable worker with the exact captured
view and owned native result. They must use the accepted derived-record publisher
rather than disguising hosted artifacts as native Descriptors. They must preserve
immutable prerequisite-before-receipt ordering and the shared exporter reader/
request/navigation/resource machinery. Reconciliation supplies no second browser
implementation and writes no complete export manifest. These hooks alone are not
a wired or demonstrated browsable hosted product; root owns acceptance and wiring
of the hosted API, bootstrap/route proof, full literal Saga export and canonical
Task/human state.

## Runtime progress

The existing `/api/runtime` response preserves `ok` and `cache` and conditionally
adds `shared` only for an upload destination. This is the existing runtime
surface, not a new reader or progress endpoint. Shared fields are:

- `context`, `stage` (`preparing`, `entries-ready`, `incomplete`, `error`), `local_ready`,
  `origin_accepted`, and `missing`;
- bounded `missing_owners`, `bootstrap_pending`, fixed safe `last_error`, separate
  credential/upload/conflict counts, and the existing saturating
  `skipped_foreground_handoffs` diagnostic;
- `read_source_visibility`, currently always `unobserved`.

Counts describe discovered current-selection units at their last preparation/
publication attempt. Local readiness does not pin cache files against later GC. `missing` also includes
known missing owner/bootstrap obligations; unknown surfaces behind a failed owner are not
claimed enumerated. Origin acceptance and derived readiness can differ. An
accepted native unit with an incomplete hosted callback counts as origin accepted
and missing. Entries-ready means the visited unit obligations succeeded, never a
verified complete website. No HTTP/CDN read probe is performed or fabricated.
The structured log prints the context, safe stage, readiness counts and fixed
error classification; raw provider errors, paths, bodies, credentials and signed
URLs are not logged. Foreground handoff skips are diagnostic, never durable
pending work, and do not control reconciliation.

## Verification record

Implementation starts at exact parent
`f39567e570d554d6c33d4114f6e7bec04c5387f2`. All Go checks use managed FIFO one-shots,
one worker-owned job at a time, `GOTOOLCHAIN=go1.26.6 GOMEMLIMIT=512MiB`, race
instrumentation, `-p=1 -parallel=2 -count=1`, and explicit host/Go timeouts. Tests
use temporary committed native fixtures, fake SDK clients and no AWS account or
provider files.

Preserved intermediate evidence:

- `/tmp/shared-reconcile-compile.log`: initial compile failure in two interface
  zero-value returns, corrected to nil interface values.
- `/tmp/shared-reconcile-first-race.log`: initial five tests passed; server
  17.128s. Actual native asset-owner acquisition failed while two independent
  prose fragments published; strict export capture rejected the same graph.
- `/tmp/shared-reconcile-recovery-race.log`: broader run had a server test compile
  failure (GC called on the narrower preparer store interface); fragmentcache
  passed in 1.694s and CLI had no matching tests in 1.523s. This run is not a
  passing aggregate. The test now uses its concrete native Store for GC.

Additional preserved runs:

- `/tmp/shared-reconcile-recovery-race2.log`: aggregate passed; server 32.333s,
  fragmentcache 1.671s, CLI 1.491s with no matching tests. This included native
  object/descriptor/entry interruption and restart with zero unchanged prose
  renders, real GC before/after ownership, denied upload recovery, three actual
  full-intake skips and later derived-readiness recovery.
- `/tmp/shared-reconcile-final-race.log`: the additional native supersession
  regression timed out after 30 seconds awaiting the new selection; server
  aggregate failed in 63.890s. Other recovery cases and separate failure-status
  checks passed; fragmentcache 1.761s and CLI 1.528s passed/no matches.
- `/tmp/shared-reconcile-lifecycle-debug.log`: returned error was `invalid
  selected narrative`. The test had replaced the prose that its authored native
  landmark selected. The fixture now preserves that selected prose and appends
  new text. The trusted TLS expected-input reuse/concurrent publisher case
  passed in 0.58s; the invalid-fixture lifecycle case failed. This run is not a
  passing aggregate.

Final delivery command (managed three-minute host limit, 150-second Go limit):

```sh
GOTOOLCHAIN=go1.26.6 GOMEMLIMIT=512MiB go test -v -race -p=1 -parallel=2 -count=1 -timeout=150s ./internal/server ./internal/fragmentcache ./internal/cli -run 'SharedReconcile|SharedStatus|SharedPublish'
```

The command is run through `hivecontrol exec oneshot 3m` with this worker's own
host-provided agent context before the literal `--` separator. The first delivery run is preserved in
`/tmp/shared-reconcile-delivery-race.log`: server 46.912s failed only the cleanup
assertion, which compared the deliberately advanced authored HEAD as well as
worktree paths. Both old/new units published under distinct exact contexts and
shutdown joined; the assertion now compares registered worktree paths.
Fragmentcache passed in 1.599s and CLI had no matches in 1.478s. This run is not
a passing aggregate. The same command is rerun in
`/tmp/shared-reconcile-delivery-race2.log`, including explicit global acquisition/
observation error status checks added after the preceding run.

Final aggregate **passed** in `/tmp/shared-reconcile-delivery-race2.log`: server
33.879s, fragmentcache 1.626s, CLI 1.511s with no matching tests. All twelve owned
reconciliation/status cases passed under race, as did the selected existing
SharedPublish cases. Native supersession published one started old unit, yielded
unstarted old units, then canceled and joined the newer upload; registered
worktree paths were restored. Trusted TLS reuse made exactly one expected-input
descriptor and one object request with zero renders; two conditional publishers
converged on the missing new-context entry without changing predecessors.
Formatting and `git diff --check` pass. No literal export was repeated, no real
cloud resources were accessed, and no hosted browser/full-site or canonical
Task/human completion is claimed by this component delivery.
