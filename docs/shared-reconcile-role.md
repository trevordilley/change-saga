# Recovering the selected shared publication

The server's existing shared watcher owns reconciliation. It observes the opened
Saga/source selection at startup and on five-second ticks, even without HTTP
requests. The same single worker has one replaceable pending selection; it does
not replay all intervening commits. An observation with unchanged refs can still
schedule repair. Successful contexts are checked again after a minute, and
incomplete contexts receive retry opportunities with a five-second exponential
delay capped at a minute. The instance-local tick and clock seams allow these
bounds to be exercised without provider configuration or wall-clock sleeps.

A pass has a ten-minute cancellation budget, including strict selected-context
acquisition, and attempts at most 64 native units. The literal repository with
25 saved reviews exceeded the former two-minute budget before reaching unit
preparation; repeated cancellation could not make that acquisition complete.
This does not extend the publisher's separate 30-second deadline or delay
shutdown cancellation.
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

The watcher exposes four instance-local callbacks for root's separately accepted
hosted implementation:

- `selectionReady(context.Context, CapturedViewContext) error` runs after strict
  captured fact binding and before native traversal. It can conditionally publish
  the detached bootstrap even if a native owner is unavailable. An error leaves
  the pass incomplete while independent native units continue.
- `declareSurfaces(context.Context, CapturedViewContext, []CatalogSurface) error`
  receives a bounded structural declaration list at native factory entry, before
  demand traversal. It reuses identity metadata already captured by the original
  global facts/shell owner; root need not recapture metadata. It provides typed
  selectors only, not Describe inputs or a complete dependency graph.
- `selectSurface(context.Context, CapturedViewContext, CatalogSurface) error`
  reports the exact existing typed request after canonical catalog admission but
  before its owner acquisition or Describe. It supplies no input fingerprint,
  asset completion metadata, ready body or readiness claim. A later owner failure
  therefore cannot erase the original pending selector/link. Callback errors keep
  the pass incomplete while independent native publication continues; cancellation
  ends the traversal before that owner's acquisition.
- `unitReady(context.Context, CapturedViewContext, SurfaceSpec, PrepareResult)
  error` runs only after the native unit's conditional origin acceptance. The
  callback must confirm all required hosting assets/projections before publishing
  an immutable route-ready receipt. An incomplete callback keeps that unit
  retryable even though its native entry has already reached the origin.

These callbacks execute in the same cancellable worker with the exact captured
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

## Follow-up: acquisition is lazy before the first unit

The first reconciliation delivery isolated owner errors but still acquired every
family, including every product page's native source code, before entering the
runtime visitor. Root's literal export observation exposed this additional
latency boundary. The runtime now branches into the same native catalog/registry
before those acquisitions. It yields ordinary prose first. Directory, technical,
Plan, review, inspector, asset and wrapper owners are callback-scoped and acquired
once on first request or their own traversal stage. Product sections also defer
their metadata capture until needed.

Product identity enumeration uses the accepted directory, quality and prototype
owners' finite selectors. It acquires no product page code or prototype source.
Each product page's Describe uses the existing `CaptureSelectedProductPage` demand
owner and delegates shell/content projection to the existing ProductDataset page
producer for that one captured selection. Its canonical raw/code inputs are
unchanged. The existing saved-prototype adapter applies to the selected technical
page, rather than eagerly capturing every product page. Other native family APIs
still capture their own family on first need; this is not a claim that every
existing family exposes a one-selection acquisition API.

Mandatory selected view/source pairing, original comparison lifetime and global
native facts remain strict before runtime entry. Asset and pin requests still
acquire all known competing native expectations before their first publication;
a failed prerequisite leaves those requests incomplete while independently ready
prose remains publishable. Owner/Describe failures become bounded per-request
retry obligations. Supersession and the pass ceiling are checked before acquiring
the next native owner/selection, not only at its completed publication handoff.
The strict exporter continues through its original eager owner acquisitions,
including `CaptureSelectedProductPages`, and refuses incomplete full capture.

`selectionReady` remains the bootstrap hook before native traversal. Its caller
must accommodate initially undescribed/pending routes. Neither bootstrap nor a
pending route catalog may wait for a complete eager Describe traversal. Root and
the hosted owner retain that integration; no new bootstrap/reader implementation
or derived native Descriptor is added here.

The existing `TestSharedWatchNativeCatalogRejectsConflictingAssetBeforeYield`
fixture assumes `native.assets` is already acquired at factory entry. Lazy
factory entry intentionally no longer guarantees that. The root-owned fixture
needs an explicit `native.acquireRequest(ctx, validAssetRequest)` before inspecting
or mutating the inventory. `/tmp/shared-reconcile-watch-fixture.patch` contains the
concrete narrow adjustment for root; this worker did not edit the existing
out-of-scope test. The equivalent owned lazy-path regression explicitly acquires
the inventory and verifies the conflicting unit never reaches yield while
independent siblings continue.

Follow-up checks use the same own-context managed FIFO, one job at a time,
Go 1.26.6, 512 MiB memory limit, race instrumentation and package parallelism
limits as above:

- `/tmp/shared-reconcile-lazy-first.log`: failed the successful held-owner case
  after prose had already reached the destination; the asset enumeration adapter
  had retained its pre-acquisition nil inventory. It now selects the acquired
  inventory before enumeration. The failed-owner and early-stop cases passed;
  aggregate server 18.699s, not a passing run.
- `/tmp/shared-reconcile-lazy-race.log`: aggregate passed, server 59.515s,
  fragmentcache 1.771s, CLI 1.477s with no matching tests.
- `/tmp/shared-reconcile-lazy-parity.log`: the new term-code parity fixture failed
  strict declared-repository verification because it lacked an origin; server
  1.244s. The fixture now registers its exact declared test remote, with no
  verification override.
- `/tmp/shared-reconcile-lazy-delivery.log`: aggregate passed, server 72.902s,
  fragmentcache 1.658s, CLI 1.472s with no matching tests. Held and failed product
  capture both observed two prose entries accepted by the actual conditional fake
  SDK destination before release (16 independent origin entries at that point).
  One real native term-code demand matched the eager native owner's exact
  canonical inputs, with no unrelated product selection captured. Competing asset
  expectations remained gated before yield.

The aggregate command remains `go test -v -race -p=1 -parallel=2 -count=1
-timeout=150s ./internal/server ./internal/fragmentcache ./internal/cli -run
'SharedReconcile|SharedStatus|SharedPublish'` with the three-minute managed host
limit. A final focused run checks the acquired-inventory copy isolation and removal
of the now-unreachable old runtime factory branch, including strict missing-owner
rejection: `/tmp/shared-reconcile-lazy-final.log`, selector
`SharedReconcileLazy|SharedReconcileNativeOwnerFailure`, same limits.

The final focused run passed under race: server 50.044s. Both held/failed product
acquisition cases, early catalog stop without product acquisition, native
term-code input parity, lazy asset conflict gating, and actual missing asset-owner
isolation with strict eager rejection passed. Formatting and `git diff --check`
pass. Follow-up parent is exactly
`95a2c032d2facf341f3f304f2b2e04d6490e9d5c`; no root/peer/main commits were imported
and the literal export process was not touched or repeated.


## Follow-up: typed admission before demand Describe

Root's hosted owner needs to admit a pending route without freezing bootstrap to
only successfully described native units. `sharedWatchHooks.selectSurface` is the
small existing-catalog seam for this: it receives a `CatalogSurface` with the
original concrete `SurfaceRequest` arguments and the exact captured view before
`selectedNativeCatalog.acquireRequest` or Describe. The ordinary described-unit
`ReadSurfaceCatalog` handoff is preserved, including its existing conflict and
failed-body gates. No hosted draft, transport schema or new native protocol is
introduced.

This callback follows finite incremental native discovery. Each canonical selector
is reported once per traversal, including typed peer requests when discovered.
It is not an eager complete graph, an assertion that an unresolved owner has a
body, or a complete website claim. Root may project/persist the selected route
need through its accepted hosted API; later `unitReady` carries the independently
validated native input fingerprint and owned prepared result after origin
acceptance. Pending owner failure can recover at the same typed request and
original link. Native absence/unsupported hosting cases remain subject to their
existing native/hosted admission policies; pre-selection itself invents no 404,
substitute current content, asset metadata or input binding.

The follow-up changes only the shared watcher hook/wiring, the existing native
catalog callback, owned regression tests and this role document. Parent is exact
`55d157f417b4b72629285e283bcf158e508afd8c`; root/hosted/main drafts were not
imported. Verification uses the same managed three-minute host and 150-second Go
limits and aggregate race selector as above. Output is preserved in
`/tmp/shared-reconcile-selection-race.log`. The new native regression admits a
concrete ProductPageArgs request, fails the actual demand-owner boundary without
binding ready inputs, then recovers with the exact original request/link and
captured context. A cancellation at pre-selection starts no product acquisition.

The pre-selection aggregate passed under race: server 94.572s, fragmentcache
1.663s, CLI 1.482s with no matching tests. The new failed-owner/original-link
recovery case passed in 22.12s and cancellation-before-owner case in 4.78s.
Existing lazy isolation, fairness, retry, strict missing-owner, GC, conditional
repair/convergence, TLS reuse and status cases also passed. Formatting and
`git diff --check` pass. This is native selection/binding seam evidence; actual
hosted immutable need/binding records and browsable bootstrap remain root/hosted
integration work, with no canonical Task/human completion asserted here.


## Follow-up: structural declaration list at factory entry

A per-request callback alone can wait behind an earlier held owner before the
next selector is discovered. The factory now also exposes `DeclaredSurfaces(ctx)`
and wires its result into `sharedWatchHooks.declareSurfaces` before normal catalog
traversal. Root can publish the initial immutable selection/bootstrap contract
inside this callback rather than in the earlier view-only `selectionReady` hook.
The earlier hook remains available for independent prerequisites.

The original global native facts owner retains its already captured document,
requirements, quality, inventory, prototype and whiteboard identity metadata.
Declaration reuses that owner, including its original list of whiteboard IDs;
there is no second metadata or source scan in factory entry. Existing native
identity helpers/catalogs and typed request factories supply directory/product/
technical selectors, structural Plan/review variants, narrative/section needs and
nonordinary fragment selectors. No demand owner, source-code capture, renderer,
ready body, input key, asset completion record or alternative route parser is
used to produce the list. Canonical deduplication enforces the existing
100,000-selector ceiling before the callback sees a list.

This is a finite structural declaration list, not the complete native dependency
closure. For example the existing ComparisonSurfaceProducer catalog itself uses
Describe to derive pagination. Those deeper continuation and peer selectors stay
on the incremental `selectSurface` seam before their demand Describe. Root's
hosted contract must accommodate these admissions and must not freeze its scope
to only successfully described units or infer a complete website. `unitReady`
continues to bind exact validated inputs and owned bytes only after native origin
acceptance. A declaration callback failure leaves bootstrap work incomplete while
independent native contribution can continue; cancellation prevents demand
traversal.

The changes are a clean child of
`b7e52f31f8e4b6017f37b7322c4a5b26986f48b4`. New files are
`sharedreconcile_declarations.go` and its tests. Narrow existing edits retain the
callback-scoped metadata owner in native facts, expose/wire the declaration
callback, and extend the owned original-link recovery regression. No hosted,
root/main, protocol, routing, renderer or human-state changes were imported.

Verification used own-context managed one-shots with the existing Go 1.26.6,
512 MiB memory limit, race, `-p=1 -parallel=2 -count=1` limits:

- `/tmp/shared-reconcile-declarations-first.log`: new declaration and selection
  cases passed under race; server 30.558s.
- `/tmp/shared-reconcile-declarations-final.log`: passed under race, server
  52.097s, after reusing the global owner's original whiteboard ID list. Selector
  `SharedReconcileDeclaration|SharedReconcileDeclared|SharedReconcileSelection|SharedReconcileLazyProductDemand|SharedReconcileNativeOwnerFailure`,
  150-second Go / three-minute managed host limits. Metadata declarations matched
  36 actual native primary page selectors including Plan and saved review. The
  declaration callback ran with zero product captures, zero renders, zero binds
  and zero publications. The complete declaration list stayed identical across a
  real native owner failure and later successful binding at the original link.
  Existing exact eager/demand term-code inputs and strict missing-owner rejection
  passed in the same run.

Formatting and `git diff --check` pass. The earlier full reconciliation/status/
publisher race aggregate evidence remains above; this follow-up reran the focused
native declaration, selection, parity and strict-owner boundaries it changes.
No literal export or hosted browser proof was repeated or claimed.

## Follow-up: an actual full native page before unrelated held owners

Prose entries alone are not a browsable page. The lazy runtime now uses
`selectedNativeCatalog.earlyStages` immediately after ordinary prose and before
comparison, pin, history, product or technical traversal. The early stage first
visits the actual asset inventory owner's reserved `native-shell`, `native-theme`
and `native-font` requests, then prepares `/` through its existing directory owner
and the existing `PageShellRequest(..., RepresentationFull, PageStaticReadOnly)`
producer and renderer. The structural declaration list includes that FULL request.
No synthetic HTML wrapper, asset-byte source, renderer, route or transport is added.
Strict eager exporter assembly is unchanged.

Native infrastructure is acquired from the normal complete `captureAssetInventory`
owner. Its requests must retain their native class and package-specific native
provenance; every matching expectation from that actual owner is registered
before publication. These reserved infrastructure packages are not authored or
technical asset namespaces. Other asset requests and pin requests retain the
existing full peer-owner competing-expectation gate. The native infrastructure
stage therefore does not acquire a held product or technical page owner just to
obtain the shell's own scripts, styles and fonts.

The normal asset owner may itself be expensive or fail while capturing authored
resources. Prose still publishes first. A native FULL origin artifact alone then
proves neither mandatory-resource acceptance nor hosted readiness; the root
`unitReady` implementation must leave its route receipt pending until its actual
mandatory resources and delivery projections are confirmed. Origin acceptance
also remains distinct from observed CDN visibility and browser proof.

Checked on exact parent `9be4151f2b6575b157eafbab0cdbda7ff9e2b654`, with no root or
peer imports. Managed own-context checks retain Go 1.26.6, `GOMEMLIMIT=512MiB`,
`-race -p=1 -parallel=2 -count=1`, 150-second Go / three-minute host limits,
one worker-owned job at a time:

- `/tmp/shared-reconcile-full-first.log`: passed, server 42.343s. Actual native
  FULL HTML and nine native infrastructure resources, including two fonts, were
  conditionally accepted before either held product or held technical acquisition
  was released. The test tokenizes the real FULL HTML and checks that every local
  script and stylesheet reference has an accepted native resource. The actual
  asset-owner failure case preserves two prose entries while the full hosting
  callback remains incomplete without resources.
- `/tmp/shared-reconcile-full-resources-race.log`: passed after class/provenance
  checks, server 57.094s, fragmentcache 1.631s, CLI 1.544s with no matching tests.
  Selector `SharedReconcileEarlyNative|SharedReconcileDeclared|SharedReconcileDeclarations|SharedReconcileLazyCompeting|SharedReconcileFinite|SharedReconcileRetry|SharedStatus|SharedPublish`.
- `/tmp/shared-reconcile-full-repair-race.log`: passed, server 100.034s. Selector
  `SharedReconcileNative|SharedReconcileSelection|SharedReconcileLatest|SharedReconcileUnchanged|SharedReconcileLazyProduct|SharedReconcileLazyCatalog`.
  Related actual-owner isolation, declaration/selection recovery, held owner,
  exact-context stop/join, denied upload/hosted retry, GC and HTTPS convergence
  cases continue to pass after the new ordering. Splitting these logical groups
  keeps each managed run bounded without repeating a broad export/browser suite.

Formatting and `git diff --check` pass. These are actual native origin and
prerequisite-ordering tests, not a claim that this worker exercised a hosted
browser, a deployed CDN or the complete literal Saga export. Root owns those
integration results and all canonical Task/human state.

## Follow-up: primary variants, selected inspectors and private essay entries

Runtime primary page admission now expands each existing directory, product,
technical, Plan and review identity through `PageShellRepresentations` with
`PageStaticReadOnly`. Full, HX kept shell, HX replacement shell and Core all use
that family's existing `c.pages` `PageShellProducer`. Acquisition unwraps the
normal `PageShellArgs.Page`. The raw family Core request remains a private input,
without a second public Core alias. Structural declarations use these same shell
variants without Describe or rendering; continuation and deeper peer selectors
still arrive incrementally. The early actual HOME Full and nine reserved native
shell/theme/font resources retain their independent ordering before held owners.

The inspector catalog's original finite authored identity walk is factored from
its eager body capture. Strict eager export still captures its complete request
and dependency closure. Runtime shares one callback-scoped
`selectedInspectorSources` owner and uses the existing
`TechnicalInspectorSurfaceProducer{live: sources}` for only the selected request,
including pinned code aliases. Identity enumeration and page read selection do
not acquire every code body. The same raw inventory supplies asset expectations;
normal competing asset/pin checks still precede native origin publication. A
failed selected code capture cannot poison the shared raw source owner or force
capture of another inspector. No selected tree, resolver or live producer escapes
the callback; owned specs remain renderable after source cleanup.

Private Task essays now have explicit runtime publication obligations. A bounded
visitor reads the existing Plan owner's Task-board/drawer inputs (summary clones
intentionally omit essays), calls `describePlanTaskEssays`, and yields each native
producer/spec to the same normal preparer/store and immutable publisher. Each
private canonical identity receives the existing independent retry bookkeeping.
A failed child origin entry does not prevent another child or a parent from
publishing. A later parent hit still visits the child obligation without asking
the warm parent to discover or render its children. Private units never invoke
public `selectSurface`/`unitReady`, acquire a route alias, or enter static export's
resource edges. No descriptor schema, key, renderer, output dependency or body
queue is added. The other existing composed inputs are inventory visual units,
which retain their normal independently enumerated asset obligations.

The focused completion regression covers exact Plan/product native shell input,
renderer, body and response metadata parity, including ordinary Full/both-HX
composition; eager/demand record, annotation, whiteboard and pinned-code parity
with detached rendering; and isolation from an unrelated unavailable exact code
commit. The private-unit regression uses the actual fake SDK to deny one context
entry after its object/descriptor, confirms a sibling's cold entry, repairs the
same child/context after parent hits with zero parent render misses, and verifies
an ordinary direct descriptor/object HTTPS essay hit. These are native-origin
proofs. Root owns the real MinIO/browser/runtime/hosted wiring and canonical
acceptance; this completion does not claim a hosted website or literal export.

Completion checks used the existing pinned Go 1.26.6 binary, `GOTOOLCHAIN=local`,
`GOMEMLIMIT=512MiB`, `-p 1 -parallel 2 -count 1`, and own-context managed FIFO
one-shots, with one worker-owned job at a time:

- `/tmp/native-progressive-completion-normal3.log`: passed, server 77.739s;
  new shell/inspector/private-entry cases, exact-context retries, bounded sweep,
  asset conflict, GC and native-facts guards. Go timeout five minutes.
- `/tmp/native-progressive-completion-race-demand.log`: passed, server 90.564s;
  new shell/selected-inspector/private-entry cases plus existing eager inspector
  native/source-free parity, missing-pin, saved-digest, cancellation, metadata,
  inventory and required-object guards. Go timeout three minutes.
- `/tmp/native-progressive-completion-race-guards.log`: each status, declaration,
  source, conflict, recovery, fairness, GC, stop/join and selected-facts case
  passed. The aggregate failed only the newly strengthened held-owner fixture's
  mandatory evidence validation before that fixture was corrected.
- `/tmp/native-progressive-completion-race-final.log`: after removing duplicate
  inspector catalog visitation, primary native parity, selected inspector parity
  and isolation, zero-Describe declarations/144 native variants, ordinary Plan
  response metadata and existing warm-parent essay semantics passed. This
  intermediate aggregate still rejected the new held fixture's omitted evidence
  note; that fixture-only failure is superseded by the next run.
- `/tmp/native-progressive-completion-race-held.log`: passed, server 67.804s,
  Go timeout three minutes. The corrected fixture uses an actual committed code
  reference and provenance note. Actual HOME Full plus all nine reserved native
  resources reach the conditional origin before either held owner. After release,
  Plan and product/technical pages provide all four native shell variants.

The executable commands are retained in `/tmp/native-progressive-completion-normal3.sh`,
`/tmp/native-progressive-completion-race.sh`,
`/tmp/native-progressive-completion-race-final.sh` and
`/tmp/native-progressive-completion-race-held.sh`. Formatting and
`git diff --check` pass. No broad server suite, literal Saga export, real MinIO,
CDN visibility, hosted/browser result or canonical Task/human gate is claimed by
these component checks.

### Interrupted pass fairness

An outer preparation deadline now keeps the current reconciliation sweep, just
as the existing 64-unit yield does. Previously a timed-out walk advanced the
sweep and made expired prefix units eligible again before unvisited tail units;
the literal publisher stopped advancing at 239 accepted units while the first
Onboarding SVG had not even been declared. The outer pass has a distinct context
cause. A shorter publication deadline remains an ordinary unit failure, so a
completed catalog walk still advances verification. Cancellation, the ten-minute
pass limit, per-unit backoff and the 64-unit limit remain in force.

`TestSharedReconcilePassBudgetPreservesUnvisitedWork` reproduced the old behavior
in `/tmp/static-saga-pass-budget-red.log`: the second interrupted pass reverified
`native-000` before reaching the tail. The corrected regression reaches all 79
units across interrupted 11-unit passes even after each verification TTL expires,
then verifies that a completed walk and an inner deadline permit re-verification.
Focused normal checks passed in 3.729s
(`/tmp/static-saga-pass-budget-verified.log`). The initial combined check also
exposed an older supersession fixture that expected changed narrative prose in
whichever object published first; it now holds actual `narrative-html` objects
because native infrastructure publishes first. Its original context/body and
shutdown/join assertions remain. No publication or browser success is inferred
from these scheduler checks.
The same focused group also passed with `-race` in 7.361s
(`/tmp/static-saga-pass-budget-race.log`), pinned Go 1.26.6, 512MiB,
`-p=1 -parallel=2 -count=1 -timeout=150s`, one managed three-minute job.
