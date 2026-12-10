# Progressive native outcomes and pending Full entry

This v3-only delivery extension keeps the bootstrap immutable. It publishes
closed, context-scoped observations without manufacturing native success/error
descriptors. Finite and v1/v2 delivery keep their existing policy.

Inside the original selected callback:

* `CaptureSharedHostedObservingAbsence(ctx, selected, spec)` takes the actual
  owned History Describe result for `/api/change`. It requires observing Range,
  selected NoComparison, paired source commit/attributes, unchanged input
  fingerprint and the normal native request/renderer identity.
* `CaptureSharedHostedAnchorIndex(ctx, selected, document)` takes the actual
  owned document with its selected root and Saga ID. It derives the existing
  `CaptureStaticAnchorIndex` and native `Locate` locations once, without a
  history/code/render closure. Exact anchors precede successive owner suffixes.
* `CaptureSharedHostedRecordRedirect(ctx, selected, document, path)` resolves
  one explicit `/records/{urn}` or `/chapters/{chapter}` alias through the native
  decision logic. It does not enumerate HistoryTargets. Unknown aliases return
  an error and remain unavailable; it does not publish a generic 404.

Each returns opaque `SharedHostedNativeObservation` with detached bytes and a
process-local seal. There is no arbitrary JSON-to-native observation API.

The delivery callback then calls
`SurfacePreparer.PrepareSharedHostedNativeOutcome(ctx, captured, projection,
observation)`, persists `result.Artifact.Result` with the original owner's
`EnsurePersist`, constructs `NewSharedHostedNativeOutcomePublication(captured,
projection, result, keyForPath)`, and uses its ordinary `Publish` method. The
common conditional publisher owns ordering, checksums and immutable comparison;
there is no separate outcome write engine. Edited/foreign projections are
rejected before placement callbacks. Records live under the exact context's
`outcomes/` namespace. Each is at most 1 MiB including UTF-8 encoding.

The browser requests only the closed typed metadata needed by the selected
native request. Observing absence requires its exact native declaration. Anchor
metadata allows native success, missing 400 and unknown 404 without a body
renderer or an invented descriptor. Go-derived locations preserve actual
`domID` data; JSON encoding preserves sorted native map keys, HTML escaping and
trailing newline. Redirects keep all Full/HX variants as navigation metadata:
302/Location versus 204/HX-Redirect, without inventing body/media. Metadata
requests use bounded byte streams before JSON parsing. Failed/missing fetches
are not cached and there is no polling or live API fallback.

`SharedHostedSelectionProjection.Artifacts()` now returns declaration then an
optional pending Full entry. Root runtime must persist **all** of those artifacts
with the original owner before publishing the selection. NonFull has no entry.
The pending entry and future Ready entry use the same existing entry-v3 template
and factory, yielding identical bytes, output digest, descriptor and public path.
The original browser query/hash travels through the existing handoff. This
publishes only an exact announced Full path, never an unknown-URL fallback. The
entry launches the common bootstrap; missing bindings/readiness remain visibly
retryable and never claim a completed body.

Integration boundary: root owns selected-native acquisition and runtime wiring.
It must deliver the actual observing spec before the existing native-absence
skip, actual document metadata once within its selected lifetime, and any exact
alias selection it elects to publish. This component does not add those root
callbacks or parent browser backend requests. Source validation and the original
selected-lifetime constraints remain the root owner's responsibility.

Validation is fixture component evidence, including real selected native
History/document facts and actual `newMux` response parity. It is not literal
f31/ceaad9 export, MinIO integration, canonical 39/42 acceptance, or a human gate.
The explicit >1 MiB active-payload limitation remains; there is no split protocol.

## Component evidence (2026-12-09 Pacific)

Using Go 1.26.6, `GOMEMLIMIT=512MiB`, `-p=1 -parallel=2 -count=1`,
managed `hivecontrol exec oneshot 5m` jobs with this agent's host context before
`--`:

* `-run '^TestSharedHosted(NativeOutcomesOwnedPublication|PendingFullEntry)$'`
  passed in 4.239 s (`/tmp/hosted-outcomes-owned-fixed.log`).
* `-run '^TestSharedHostedNativeOutcomesAndPendingBrowser$'` passed in
  12.59 s on installed Chrome **159.0.8154.59** with the installed Playwright
  package at `/Users/20idemo/.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright/package.json`.
  Eleven cases, 117 concrete-origin requests; details in
  `/tmp/sharedhosted-outcomes-browser-2/browser-evidence.json`, screenshot
  `/tmp/sharedhosted-outcomes-browser-2/pending-released.png`, command output
  `/tmp/hosted-outcomes-browser-2.log`.

Retained red evidence: the first owned Go run failed a fixture ContextKey cast
at compile time (`/tmp/hosted-outcomes-owned.log`). The first Chrome probe passed
native parity/rejection/cancellation and then expected the HTMX retry button
label on the launcher, whose actual existing label is “Retry this captured
page” (`/tmp/hosted-outcomes-browser-1.log` and
`/tmp/sharedhosted-outcomes-browser-1/browser-evidence.json`). The cast and exact
fixture label were corrected; assertions were not weakened. The successful
replacement also checks native fragment JSON property order and suffix bytes.

Final focused regression passed in 23.805 s
(`/tmp/hosted-outcomes-regression.log`): existing v1 native-origin, v2 declared
owner and v3 dynamic-owner Chrome probes; native receipts/owner persistence;
legacy native metadata; declaration validation; publication ordering and
pre-I/O rejection; dynamic declaration ownership and publication containers;
v3 metadata bounds with finite-mode preservation. No broad server suite,
full export or literal-repository baseline was run.
