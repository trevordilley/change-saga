# Selected-commit preparation owned by the server

`startWatching` starts and joins the live watcher and an independent shared
watcher. Only a configured upload bucket enables the shared watcher. HTTP
readiness precedes it, and neither ordinary HTTP requests nor the live cache
warmer wait for it. Live warming and its two-minute idle cutoff keep their
existing behavior. The shared observer runs at startup and every five seconds,
including when there have been no page visits.

The shared watcher has one preparation/publication worker and one replaceable
pending selection. It follows this server's Saga HEAD and source opening, not
all repository branches or every intervening commit. A full source SHA stays
fixed; a symbolic source or against expression can advance. Existing native
review ranges are resolved independently and frozen for each run by
`resolveSelectedNativeSelection`, also used by explicit export. Separate Saga
and source repositories remain explicit. Source files/index, original resolver,
configuration and history stay paired inside `ReadSelectedSnapshot`; authored
branches, index and files are never switched or relabelled.

`captureSelectedNative` acquires the accepted native facts and families once
inside the selected callback. The runtime continuation precedes export's route
binding, transport variants and complete graph closure. The comparison owner's
lifetime encloses lazy surface visits. The existing native registry checks
all known competing asset/pin expectations before first publication, and
existing native producers render each surface. The runtime
never calls `ExportStatic`, export batches, either complete `Prepare` method,
or package, transport or font projection. Core page selections and independently
discoverable reading panels/assets are visited incrementally. No manifest or
queue of ready bodies is built.

Each unit is described before lookup, then uses the original owner's ordinary
store, direct expected-input shared lookup, and the native producer on a miss.
The normal `EnsurePersist` operation precedes conditional publication through
`SharedPublishUnit`. Context and descriptor renderers validate independently.
A missing context entry does not prevent reuse of its unchanged descriptor and
object. Native embedded checks and composition inputs retain their ordinary
preparation/persistence gates; lazy `SurfaceRequest` reads are separate units,
not invented output-object dependencies. A failure returns an incomplete run
while other surfaces continue. No pending/failed descriptor or complete-site
claim is published. Traversal retains only captured native DTOs, the normal
registry, visited identities and bounded error samples; identity traversal has
the same 100,000-unit ceiling as native static closure.

## Native observation receipt

`TestSharedWatchNativeLandingContext` reproduces a collision in the predecessor:
advance `main` to a review landing while Saga HEAD and selected source SHA stay
fixed. The actual native Plan Tasks input changes, but the original context key
does not. Immutable context/surface entries therefore need an explicit native
observation receipt, independently of all existing body fingerprints.

The optional `SnapshotContext.FactsReceipt` hashes owned native review landing,
checkpoint, Plan comparison, related-review, technical-newness and exact saved
range facts. Diagnostic elapsed times and borrowed paths are excluded. Empty
receipt encoding and every existing native InputKey stay unchanged. Old and new
bodies still reuse their descriptors whenever their actual inputs match.

Existing `RefsDigest` is a conservative cheap observation signal for original
Saga/source refs and configuration. It can trigger a native fact recapture for
an unrelated ref update; the digest itself never enters a body key or facts
receipt. Before persistence/publication, fresh detached Git sessions validate
selected source inputs and, when the observation signal changed, recompute and
compare actual native facts. An unrelated ref can leave the exact captured
unit valid; changed consumed facts reject publication under the older receipt.
A later selected capture receives the distinct receipt. An unchanged actual
context skips native family acquisition and publication after conservative ref
invalidation; it does not turn an unconsumed ref update into automatic repair.
This intentionally uses the original native landing/selection owners rather than duplicating their ref
fallback or history rules.

Namespaces are explicitly local path hashes using the CLI export convention.
They do not infer portable repository equivalence from a remote URL. Exact-input
shared reuse remains independent of context namespace.

## Verification boundary

Focused tests use injected ticks and instance-local observation/preparation/
publication seams, real immutable native producers, an in-memory fake SDK client,
and controlled TLS. They do not use AWS provider files, credentials or resources.
They cover idle ref advances without page visits, latest-selection coalescing,
normal local and remote reuse, 1/0 changed-fragment rendering, dirty persisted
bytes, unmixed held selections, native landing context refinement, independent
publication after failure, and cancellation/join. Focused existing selected and
route-capture checks protect the strict exporter boundary. Broad export, large
205-file, browser, cloud, merge and deployment checks are outside this worker's
assignment. Reconciliation/retry/status and final team proof belong to later
Tasks.

## Delivery evidence

The implementation starts from exact parent
`db7a9b6c095155dd1fb7d93a3d203fb3ea679ad0`. Verification used managed FIFO
one-shots with `GOTOOLCHAIN=go1.26.6 GOMEMLIMIT=512MiB`, `-p=1 -parallel=2
-count=1`, explicit Go/host timeouts, and at most one queued worker check.

The final checks were split to stay within bounded runs:

- `/tmp/shared-watch-delivery-race.log`: race checks passed for unchanged native
  context suppression, idle publication without requests, upload cancellation/
  cleanup, native surface failure isolation and catalog stop, and empty-receipt
  compatibility; server 42.482s, fragmentcache 1.248s.
- `/tmp/shared-watch-native-guard-final.log`: the actual native ref changes at
  render time; publication under the older receipt is rejected; passed 16.756s.
- `/tmp/shared-watch-delivery-parity.log`: five focused existing selected-reader,
  selected-snapshot, native review/Plan capture, visual registration and renderer
  identity checks passed under race; server 20.529s.
- `/tmp/shared-watch-final-native.log`: nine worker cases passed before the
  aggregate 170-second Go timeout interrupted the idle case after 18 seconds.
  Completed cases include native landing context refinement, conflicting asset
  rejection, 1/0 changed/sibling prose rendering, remote unchanged prose rendering
  zero times, dirty-byte isolation, coalescing, disabled upload, real Plan/code/
  inspector/asset publication after failure, fixed source selection, and held
  exact contexts. This aggregate command is **not** a passing suite. The idle
  case subsequently passed in the smaller final race selection above.

The actual native idle run created two context identities without page visits,
with remote records growing from 161 to 282. The one-fragment change rendered
1/0; unchanged prose reused remote descriptors without fetching context entries.
Thirty-seven commit-sensitive native units legitimately recomposed after the
unrelated source commit. Publication continued for 98 native units after an
injected upload failure. The current SDK key/byte limits are used through the
accepted shared reader/publisher, without a worker transport schema.

Earlier outcomes remain preserved: the intentional predecessor collision failed
in `/tmp/shared-watch-native-before.log`; initial fixture/assertion failures are
in `/tmp/shared-watch-native-suite.log` and `...suite2.log`; the intermediate
nine-case native suite passed in `...suite3.log` (server 88.615s). A broader race
selection hit its 130-second host limit in `TestStaticRouteSelectedAssembly`
(`/tmp/shared-watch-focused-parity-race.log`), and an earlier guard selection hit
its 100-second host limit (`/tmp/shared-watch-guards-race.log`). An interrupted
remaining-case job was killed and has no completed cases in
`/tmp/shared-watch-remaining-race.log`. None of these incomplete runs is reported
as a pass. `/tmp/shared-watch-process-trace.json` records this worker's exact
managed commands, process IDs and terminal dispositions. Formatting and
`git diff --check` pass. Canonical Saga, Task and human checkpoint states remain
root-owned and were not edited.
