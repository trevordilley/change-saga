# Hosted progressive native delivery

`PrepareSharedHosted(ctx, snapshot, specs, base)` freezes one captured committed
`SnapshotContext.Key()` and explicit native `SurfaceSpec` bindings. It prepares
owned derivative results for the existing static request, HTMX and navigation
adapters, a small receipt provider, and a versioned trusted launcher. It does
not prepare the route graph or call `ExportStatic`. Native input keys, descriptor
identities and object bytes are unchanged.

`PrepareSharedHostedWithOptions` additionally accepts validated native absence,
redirect and anchor receipts captured by their existing owners.

`specs` are public native GET selections. The authoritative native decoder,
`NativeStaticRequest`, registry binding checks and native renderer identity
checks generate the request keys. Private implementation inputs are not routes.
The bootstrap has selectors, expected inputs, surfaces and renderers; it has no
unknown output claims. Output readiness is separate from native publication.

`PrepareSharedHostedReady(ctx, snapshot, projection, request, options)` accepts
existing native specs/results and optional completed sealed package projections.
`options.Units` includes this route's mandatory immediate assets; independent
lazy reads need not be ready. HTML script/link/image/frame/object resource
attributes must have ready native entries. Active authored documents require
the existing isolated package adapter, and inline native font adaptation uses
the existing owning font/package receipts. This is delivery assembly, not a
second content renderer. No sources, Git handles or watcher API are retained.

The returned ready JSON binds its context/key to unchanged native input,
selector, renderer, descriptor, finite response metadata and concrete object
placement. It includes completed mandatory resource delivery, style and shell
receipts needed by the existing adapters. Original active asset bytes occur
only as inert base64 data; they are never public executable object files.

## Publication order and hosting

Use the original cache owner's `EnsurePersist` for all derived results. Publish
exact paths, MIME types and owned bytes through the ordinary immutable
conditional-write primitive:

1. `projection.Artifacts()`: provider, request/HTMX/navigation scripts, launcher.
2. `ready.Objects`: native body copies and completed package delivery artifacts.
3. `ready.Receipt`: the immutable per-request ready advertisement.
4. `ready.Entry`, if present: the existing entry-v3 handoff stub for a full page.

`ready.Artifacts()` returns steps 2–4 in that order. The root integration can
construct each exact conditional object with
`fragmentcache.NewSharedPublishRecord(key, artifact.Result.MediaType, artifact.Result.Body)`
and invoke its `Publish` method. The explicit S3 key mapping must agree with the
public `artifact.Path` and the configured gateway prefix.

A failed prerequisite must stop publication before the ready advertisement.
An entry stub retains query/hash and resolves through the trusted launcher;
opening an octet-stream cache object is not a hosted entry point. Native response
MIME/status/headers are still reconstructed from the verified descriptor/envelope.
HTTP-loaded script/style/font/package objects must have their explicit delivery
MIME. This layer never writes a complete-export manifest or all-ready status.

`base` names an immutable deployment prefix. Reusing it for a different captured
view can conflict at human-facing entry paths and must fail conditional writes.
Choose a fresh prefix for another context (for example under a versioned view
directory); old entry and launcher links continue to resolve their original
context. There is no mutable latest pointer or context-entry overwrite.
A CloudFront-like file gateway must serve these exact objects and normal nested
`index.html` directory entries; it must not route native API URLs to a backend.
Set the distribution's negative-cache TTL for absent receipt paths to zero.
The browser explicitly uses `cache: no-store` for readiness requests.

## Browser resolution

The optional provider loads just the requested immutable receipt and validates
all entries against the initial captured bindings before exposing any entry.
The existing synchronous resolver then supplies native objects to the same
prepared fetch, resource mapping, full-page adoption and HTMX pipeline. Body
SHA-256 and finite HTTP metadata checks remain in those adapters. No global
fetch/XHR replacement is installed.

HTMX keeps its real request serialization and swap/OOB/title/history behavior.
A `htmx:confirm` listener retains htmx's native `issueRequest` continuation.
When the subsequent `configRequest` needs an unloaded route, it cancels before
XHR, asynchronously loads the exact key selected by the already serialized
request, and invokes that continuation. The resumed native request runs normal
configuration and verification. Missing readiness produces a visible retry
button; it is not cached, polled, or represented by a successful empty body.
Preflight cancellation and source-element cleanup abort the pending readiness
load. Explicit prepared fetch accepts the caller's AbortSignal.

The complete fixed-export path still uses its finite manifest provider. A
missing config alone retains normal live behavior; malformed or incomplete
hosted data never falls back to live native endpoints.

## Scope and verification

The focused `TestSharedHosted*` fixture uses actual native PlanDataset,
PageShellProducer, AssetSurfaceProducer and DeprecationReadDataset results. It
removes source roots before detached delivery, serves only concrete files, and
checks `/`, `/repo/` and `/org/repo/`, a ready full page while another required
route is held, retry after publication, native HX/lazy handling, direct entry
refresh, cancellation and foreign context/renderer rejection. It is a bounded
component proof, not literal repository export, watcher wiring or MinIO
integration acceptance; those are owned by the integrating caller.

The initial captured route set is explicit and finite. A newly discovered
native selection needs a new immutable bootstrap/catalog rather than a mutation
of this one. Absent or failed route receipts remain retryable; no permanent
failure record is written into the immutable ready key. Existing native absence,
alias and anchor contracts can be supplied through their normal finite adapter
metadata through `SharedHostedOptions`; no contracts are fabricated from DTO strings.

Checked component delivery on parent `db7a9b6c095155dd1fb7d93a3d203fb3ea679ad0`:
`/tmp/sharedhosted-delivery-db7.log` records the focused Go 1.26.6 race run
(`-p=1 -parallel=2 -count=1`) passing in 27.148s, including owner reopen and
native metadata/receipt rejection, the progressive probe, finite request
browser tests and finite HTMX browser tests. The final progressive report is
`/tmp/sharedhosted-native-db7-delivery/browser-evidence.json`: six samples,
122 concrete GETs, no page errors. One earlier Chrome startup stalled; only
that owned tracked test was stopped, and the bounded launch-server probe then
passed. No cloud deployment, MinIO transport, watcher runtime or literal
selected-repository acceptance is claimed by this component delivery.

The optional `NewSharedHostedPublication(snapshot, projection, ready, keyForPath)`
wrapper now performs that composition directly. Preparation seals the exact
catalog, context and artifact receipts; the constructor rejects edited fields,
foreign catalogs, conflicting placements or invalid keys before any I/O. It
freezes all bodies before invoking the synchronous placement callback, so a
caller cannot alter a later record by reusing its original buffers. The
callback supplies the actual relative S3 key for every explicit HTTP path.
The configured gateway mount must agree; no placement is inferred from a DTO.

`publication.Publish(ctx, options, client)` uses one 30-second total deadline,
loads the accepted standard background client once when none is supplied, and
delegates each record to `SharedPublishRecord.Publish`. It stops on the first
failed/conflicting/canceled predecessor, leaving receipt and entry unpublished.
An exact retry verifies already published objects through the existing shared
protocol. The caller still uses its normal original-owner `EnsurePersist` for
prepared results; this wrapper retains no cache or source handles.

The root-owned record constructor's safe-key policy remains authoritative.
In particular, its current validation excludes literal percent, question mark
and hash characters. An incompatible mapping fails before publication; the
integration must supply compatible concrete placements or a root-owned policy
extension for authored filenames requiring those literal S3 key characters.

Publisher composition checks: `/tmp/sharedhosted-publish-checked.log` passed
focused `SharedHosted|SharedPublish|SharedTransfer` under the same Go 1.26.6 race
limits (server 8.270s, fragmentcache 1.932s; browser intentionally not repeated).
After adding callback-buffer isolation, `/tmp/sharedhosted-publish-owned.log`
passed the focused publication tests in 3.646s. These use a bounded fake S3
client to verify ordering, exact MIME/bytes, retry, conditional conflict and
cancellation; actual MinIO/gateway publication remains root integration work.
