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

The root-owned record constructor's raw-key policy remains authoritative.
Accepted correction `6a0c9c92` preserves spaces, literal percent, question mark,
hash, Unicode and literal `%2e%2e` segments as opaque UTF-8 S3 key characters.
Controls, actual traversal/absolute paths, ambiguous slash forms and bounds
still reject before publication. URL escaping belongs to the delivery mapper:
for an escaped HTTP artifact path, decode the path exactly once when mapping
to a raw S3 key, then hand that exact key to the storage API. Do not parse it as
a URL, turn question/hash characters into URL fields, or unescape it again.

Publisher composition checks: `/tmp/sharedhosted-publish-checked.log` passed
focused `SharedHosted|SharedPublish|SharedTransfer` under the same Go 1.26.6 race
limits (server 8.270s, fragmentcache 1.932s; browser intentionally not repeated).
After adding callback-buffer isolation, `/tmp/sharedhosted-publish-owned.log`
passed the focused publication tests in 3.646s. These use a bounded fake S3
client to verify ordering, exact MIME/bytes, retry, conditional conflict and
cancellation; actual MinIO/gateway publication remains root integration work.

## Initially undescribed owners: v1 limit and root extension seam

The held-body browser proof is deliberately narrower than initial acquisition
failure recovery. In v1 a route is selectable only if its owning `SurfaceSpec`
was successfully described and included in `PrepareSharedHosted` before the
bootstrap was frozen. An initially failed Describe/capture that yields no spec
has no `SharedHostedRoute` and no expected-input binding in that bootstrap.
The browser reports it outside the captured catalog; it does not probe a live
endpoint, pretend that it is ready, or acquire an arbitrary native descriptor.
Publishing a body later cannot make that route selectable in the original view.
The root reconciler must retain that failed acquisition as unresolved work,
including the native selection/need when available, rather than drop it from
required work or infer complete publication from the finite successful subset.

V1's available recovery is explicit view reissuance: retry the native owner
against the same immutable captured tree and consumed facts, obtain/validate
its normal spec/result, then prepare a larger catalog at a **fresh immutable
base prefix** and publish its prerequisites/receipt/entry normally. The captured
context key can remain the same only when its source, renderer and consumed
facts are unchanged. Changed source/facts/renderer require a new captured key.
The old bootstrap and old links remain bound to the old finite view; their
previously missing route does not recover transparently. Reusing the old base
changes the trusted launcher bytes and must fail immutable publication before
the new route receipt or entry is advertised. This is not acceptance of
failure recovery through an already published progressive view.

`TestSharedHostedInitiallyUndescribedSelectionRequiresNewView` locks that limit:
it omits a later native spec from the initial catalog, rejects adding its ready
receipt to the old projection, rejects same-base catalog expansion through the
conditional publisher, and permits a fresh view prefix with the exact same
native input/output while retaining the old launcher. It tests the delivery
contract using actual owned native fixture results; it does not simulate or
claim native acquisition lifecycle or browser failure-recovery acceptance.

The declaration/input-binding extension is now implemented separately as
`shared-hosted-v2`; v1 remains the finite successfully described-spec mode.
The required progressive runtime should use the v2 APIs below when a declared
owner may initially fail. It does not need to reissue the original view to
recover that already-declared owner. The v1 guard above remains valid for v1.

## Declared selections and immutable input bindings (v2)

`CaptureSharedHostedSelection(request SurfaceRequest)` creates an opaque,
sealed declaration before Describe. It uses the existing canonical typed
selector decoder, `NativeStaticRequest`, native query contract and
`staticNativeSurfaceIdentity`. It accepts no owned inputs or fingerprint and
rejects unknown schemas, live shells and private code implementation inputs.
`selection.Request()` and `selection.NativeRequest()` return detached typed
requests for the normal native owner/reconciler. This is a native need
contract, not a guessed URL, completed spec or native descriptor.

`SurfacePreparer.PrepareSharedHostedSelections(ctx, snapshot, selections,
SharedHostedOptions)` freezes the entire declared set, including owners that
have failed Describe. The existing optional ObjectBasePath and native
absence/redirect/anchor metadata contracts remain available. V2 route refs
contain native key/request/selector/surface/renderer, `binding_url` and
`receipt_url`; they intentionally omit `expected_input`. The immutable
bootstrap can therefore exist before those owners' inputs are known.

After the original native owner successfully describes **and settles** a spec
against the same captured tree/consumed facts,
`PrepareSharedHostedInputBinding(ctx, snapshot, projection, spec)` checks its
normal owning input schema/fingerprint and exact frozen selection, surface and
renderer. It prepares `SharedHostedInputBindingProjection{Binding, Artifact}`.
The artifact is owned derived JSON with adapter
`shared-hosted-input-binding-v1`, context, native request key, canonical selector,
native surface/renderer and the actual `expected_input`. Its immutable path is
`<view>_saga/shared-hosted/<context-digest>/bindings/<native-request-key-hash>.json`.
It makes no body/output/readiness claim and does not create a native descriptor
for missing inputs. Its process-local seal also binds the original catalog.

Persist the binding artifact with the original owner's normal `EnsurePersist`
and publish it with the accepted conditional record helper. A binding may be
published before its body is ready; the ready receipt remains absent. Successful
publication fixes one expected input for that exact context/selection. A retry
with different consumed facts must use the correct new context, rather than
overwrite the old binding. The API takes an actual owned native spec, not a
caller-supplied raw input-key string. As with native publication, the captured
snapshot argument is the caller's acquisition contract: the reconciler must
supply the settled spec from that exact selected capture, retaining its normal
context/facts guards. No unknown or mutable facts can be filled under an old
context key. A different renderer cannot satisfy the frozen declaration.

`SharedHostedReadyOptions.Bindings` supplies the exact sealed binding for every
included unit in v2. Ready assembly rejects missing/edited/foreign bindings,
foreign native inputs and normal descriptor/body/response mismatches.
`SharedHostedReady.InputBindings` and `ready.Artifacts()` carry the required
binding closure before objects, ready receipt and entry. The existing
`NewSharedHostedPublication` wrapper publishes common bootstrap, input bindings,
mandatory objects, receipt and entry in order under the same total deadline
and immutable conditional protocol. V1 callers keep their existing APIs and
provide no bindings. Only the requested unit's immediate prerequisite closure
must be bound; unrelated declared/lazy owners can remain unavailable.

The optional provider's v2 path first fetches the exact context-scoped binding
and verifies its key/selector/surface/renderer against the frozen declaration.
It then fetches the normal ready receipt and loads/validates bindings for every
included entry before exposing any entry. Exact bound input equals descriptor
input, finite HTTP metadata and body SHA checks remain unchanged in the same
request/navigation/HTMX machinery. The provider retains validated positive
bindings in private state; it never mutates the frozen bootstrap config.
Missing binding or readiness is a visible, retryable request failure with no
negative caching or polling. AbortSignal cancellation applies during binding
fetches, and native HTMX uses its existing saved continuation after readiness.
The metadata paths are ordinary immutable objects on the trusted publication
origin, not new application endpoints or a second content renderer.

`TestSharedHostedDeclaredOwnerOriginalLinkBrowser` uses a controlled availability
wrapper around the actual native Plan PageProducer. All three work-page
representations initially fail Describe and have no spec/input fingerprint in
the fixture. Other native pages/assets browse from a concrete file origin.
After source-root removal, the same captured owner successfully describes and
renders its real native units. The test advances publication through missing
binding, binding-only and ready stages, then retries the **same original native
link**, verifies real HX/title/history handling, reloads that URL, and checks
that bootstrap/config bytes and published bootstrap objects never changed.
It also cancels a held binding fetch and retries, rejects foreign binding
context/selector/renderer/input, and rejects a ready descriptor carrying an
input different from its binding. Go tests reject edited ownership receipts,
invalid declarations and immutable binding drift. This is a native-producer
component proof; actual watcher/runtime, selected-repository and MinIO/gateway
integration remain root-owned acceptance.

V2 authorizes only the initial explicit typed declarations. If even a native
need/declaration cannot be obtained initially, retain that acquisition failure:
neither the browser nor uploader may invent a selection from JSON/HTML or
silently mark the successful subset complete. A newly discovered declaration
still needs an explicit new immutable view/catalog. V2 solves temporary failure
of an already-declared owner with established context/facts, not unknown
declarations, changed facts or producer-version substitution.

The v1 initial-description guard passed the focused Go 1.26.6 race run in
`/tmp/sharedhosted-initial-description-limit.log` (3.494s, `-p=1 -parallel=2
-count=1`). This is the finite-catalog limit check described above; it adds no
browser initial-acquisition failure-recovery acceptance claim.

## Multiple contexts and a shared immutable object namespace

A project can retain multiple captured views concurrently. Each view has its
own immutable `BasePath`; entry-v3's fixed launcher target, the request config
and native navigation's logical/history URLs all retain that view prefix.
Publishing B never rewrites A's entry, launcher or route receipt. In the checked
layout, the view ID includes `SnapshotContext.Key()`'s context digest, so the
context remains visible in the URL after both full-document `replaceState` and
native HTMX navigation. A direct old URL and its reload continue to select A
while B is present. An additional catalog generation is required for v1 view
reissuance within the same captured context, as explained above; do not reuse
an existing immutable view prefix for a different frozen catalog.

`StaticRequestOptions.ObjectBasePath`, `StaticRequestConfig.object_base_path`
and `SharedHostedOptions.ObjectBasePath` are one optional placement contract:
a canonical rooted **same-origin directory** for immutable raw native objects.
Omission retains the original `BasePath` confinement and the default hosted
`BasePath + _saga/shared-hosted/objects/` layout. The finite export config omits
the empty field and keeps its existing behavior. An explicit separate root
cannot be relative, a URL, noncanonical, or overlap a trusted bootstrap
namespace. Concrete object URLs must stay within the declared root; the
existing exact native input/selector/renderer/finite-envelope/body-digest checks
still apply. It is not a live fallback, relaxed origin policy or inferred URL.

For hosted preparation with an explicit root, the raw body path is
`ObjectBasePath + <output-sha256-hex> + / + <sha256-of-exact-native-MIME> + .bin`.
Neither captured context nor source commit enters that raw placement. Equal
native bytes and MIME therefore share one object across views, including lazy
HTML bodies and native shell assets. The MIME suffix permits identical native
bytes to have distinct legitimate HTTP media without mutating an existing
object's content type. Native shared-cache objects/descriptors/entries retain
their existing keys and bytes; this explicit HTTP delivery placement does not
rewrite their original octet-stream container metadata.

Bootstrap, ready receipts, entry stubs, active-document wrappers and other
package projections remain view-scoped. A package projection may still require
a view-specific delivery path or adapted bytes under its existing sealed
contract; this change does not claim universal deduplication of every derived
package artifact. Raw active originals remain inert receipt payloads, never
executable objects in the shared raw namespace. The publisher accepts an
out-of-view prerequisite only under the sealed config's declared object root;
common bootstrap, receipt and entry are still confined to the view base.
Navigation treats an outside-view URL as a physical resource only when it is
an already-bound exact object placement. Thus repeated DOM mounts retain a
shared stylesheet/object URL instead of adding the view prefix to it.

The exact reference layout used by the two-context proof is:

| Artifact | Public path |
| --- | --- |
| View A / B | `/hosted/project/views/<context-A-or-B-digest>/` |
| Raw native object | `/hosted/project/objects/<output-hex>/<MIME-hash>.bin` |
| Trusted provider | `<view>_saga/shared-hosted/<code-hash>.provider.js` |
| Request / HTMX scripts | `<view>_saga/static-requests/…` and `<view>_saga/static-htmx/…` |
| Navigation scripts | `<view>_saga/static-navigation/…` |
| Immutable launcher | `<view>_saga/static-navigation/<context-digest>/index.html` |
| Route readiness | `<view>_saga/shared-hosted/<context-digest>/routes/<native-request-key-hash>.json` |
| Native page entry | `<view><native-path-without-leading-slash>/index.html` |
| Package deliveries | Existing view-scoped package/document projection paths |

With the fixture's explicit `keyForPath = strings.TrimPrefix(path, "/")` and
`UploadPrefix = "team"`, `/hosted/project/…` maps to S3 key
`team/hosted/project/…`. Root can mount a trusted hosted gateway prefix onto
those exact concrete keys, or supply a different explicit agreeing mapping.
Artifact `Path`, media and bytes are returned by the preparation APIs; the
gateway need not infer them. The reference paths above are ASCII; if a package
artifact path contains escaped filenames, an explicit mapper can use
`url.PathUnescape(strings.TrimPrefix(path, "/"))` once instead of a second
escaping or decoding pass. A literal `%2e%2e` filename segment is represented
as `%252e%252e` in the HTTP path and remains literal `%2e%2e` in the raw S3 key. Browser query/hash state remains with entry and
navigation machinery, not S3 `versionId` or another storage query selector.
Directory-index/query normalization and gateway CSP/header behavior remain
root-owned integration work; no MinIO/gateway fix or actual hosted-site
acceptance is implied by this local proof.

The two-context fixture publishes A with the accepted conditional record
protocol, snapshots its concrete object table, then publishes B into the same
project table. It verifies one PUT per unique raw key and shared native lazy
body placement. Its browser first opens A, then observes B's publication,
opens B, returns to A's saved native direct URL and reloads it, checking the
captured context and distinct native page content throughout. It also checks
native HTMX history, remounting shared resources, body SHA mismatch, forbidden
object-prefix fetches, malformed object roots and replay of A's receipt into B.
These are two explicit native capture fixture contexts with real native owner
results; the proof does not replace literal selected-Git, watcher or MinIO
integration acceptance.

Checked optional-object-root/two-context delivery:
`/tmp/sharedhosted-object-namespace-final.log` passed the focused Go 1.26.6
race selector in 33.946s with the same bounded queue/build limits. The new
installed-Chrome159 report
`/tmp/sharedhosted-two-contexts-final/browser-evidence.json` passed four samples,
73 GETs and no page errors; nine native asset receipts reused shared raw URLs,
with 20 unique raw-object PUTs across both views and one PUT per key. The
unchanged native lazy HTML body also has one shared placement. The default
progressive probe still passed six samples/122 GETs, and finite request and
HTMX browser regressions passed with the optional field omitted. The first
new probe run failed only an overly specific expected error-message assertion
for a malformed object root; the canonical path validator already rejected it.


## Opaque package filenames at the storage boundary

`TestSharedHostedOpaquePackageKeyMappingDecodesOnce` prepares a real native
passive asset and sealed package delivery with `%2e%2e/café % ?#.txt`, creates
its owned hosted receipt/publication, and maps the escaped artifact path once.
The accepted conditional publisher receives the exact raw UTF-8 key, body and
MIME. This checks the delivery mapper seam; root's separate actual MinIO/HTTPS
check validates the real SDK/transport mechanics. The worker imported only the
accepted record-helper correction and its unit-test changes, retaining the
absence of the dependency-bearing MinIO test file from this isolated checkout.

The mapper/accepted-helper check passed the bounded Go 1.26.6 race run in
`/tmp/sharedhosted-opaque-key-mapper.log` (server 4.654s, fragmentcache 1.226s).
It includes hosted publication ordering/mutation checks and the accepted raw-key
unit cases. No browser, actual MinIO or gateway checks were repeated here.

Checked v2 declaration/binding delivery:
`/tmp/sharedhosted-binding-final.log` passed the combined bounded Go 1.26.6
race selector in 49.760s, including v2, v1 hosted, two-context reuse and finite
request/HTMX browser regressions. The original-link report
`/tmp/sharedhosted-input-binding-final/browser-evidence.json` passed five samples,
108 GETs, three failed then three successful native Describe calls, unchanged
bootstrap and no page errors. Two-context reuse remained four samples/73 GETs;
finite request browser cases and the 26-sample native HTMX compositor probe also
passed. After aligning the input-binding writer with the provider's 1-MiB
metadata bound, `/tmp/sharedhosted-binding-seal-final.log` passed the targeted
binding/owned-input/reconciliation guards in 8.519s. The browser binding
cancellation test holds an actual metadata fetch, aborts it before an entry can
install, and verifies a subsequent explicit retry succeeds. No live native API,
watcher, MinIO, source-fetch or generic gateway work was added by this delivery.

## Optional dynamic declaration mode (v3)

`PrepareSharedHostedDynamicSelections(ctx, snapshot, seeds, options)` captures
an immutable context and a closed native admission contract. Seeds are optional
structural metadata, not the maximum selector catalog. The contract derives
path patterns from `StaticNativeRouteAudit`, query names/default semantics from
the existing native query policies, and exact renderer identities from
`staticNativeSurfaceIdentity` applied to typed owning-factory requests. Each
pattern has explicit native kind/representation owners. No wildcard renderer,
unknown query admission, DTO-to-URL inference or second content renderer exists.
Admission authorizes only a trusted metadata lookup; it asserts no input/output.

For the root's native hooks, use this sequence:

1. `declareSurfaces`: capture each seed with `CaptureSharedHostedSelection` and
   prepare the v3 bootstrap once. `NewSharedHostedBootstrapPublication(snapshot,
   projection, keyForPath)` can publish it while every route is still unready.
2. `selectSurface`: capture the exact typed native need, then call
   `PrepareSharedHostedSelectionDeclaration(ctx, snapshot, projection, selection)`
   before acquisition/Describe. It returns a sealed `SharedHostedSelectionProjection`
   with an owned JSON artifact at `.../<context>/selections/<sha256(key)>.json`.
   `NewSharedHostedSelectionPublication` freezes common bootstrap + declaration.
   The declaration binds context, native request/key/selector/surface/renderer
   and deterministic binding/ready addresses. It contains no expected input.
3. Once the owning native Describe succeeds, call
   `PrepareSharedHostedDynamicInputBinding(ctx, snapshot, projection, declaration,
   spec)`. `NewSharedHostedInputBindingPublication` orders bootstrap, selection
   declaration, then exact owned-input binding. Failed Describe supplies no
   binding or native descriptor. Unknown source/global facts must be captured
   by their native owner before this call; this adapter does not acquire them.
4. `unitReady`: only after native origin acceptance, supply completed native
   `Units`, their `Declarations`, and exact `Bindings` to
   `PrepareSharedHostedReady`. Include the mandatory asset/delivery closure.
   `NewSharedHostedPublication` freezes the whole sequence before placement/I/O:
   bootstrap, selection declarations, input bindings, raw/package prerequisites,
   ready receipt, then optional entry. All publication stages use the accepted
   conditional/checksum/budget engine. Conflict never overwrites old facts.

The browser first admits the normalized request using the Go contract, then
fetches its immutable selection declaration, owned-input binding and ready
closure from the trusted same origin. Every missing stage yields the existing
explicit retry action with no polling, negative cache or bootstrap overwrite.
The provider hashes the exact native key solely to address metadata. It does
not derive native selectors or request URLs from arbitrary JSON. Successful
metadata is retained only after validation; cancelled work installs no entry.

Native absence/record redirect/anchor receipts supplied at bootstrap retain
their existing finite behavior. This API does not dynamically add new absence,
redirect or anchor-index outcome metadata. In v3 an otherwise valid locator
missing from an optional partial anchor index remains pending its exact native
selection; it must not become a fabricated unknown-anchor 404. Root can compose
further typed native outcome metadata separately. Finite v1/v2 behavior is
unchanged, including their explicit absence/redirect/locate receipts.

### Raw response containers

For all hosted modes, non-asset native body objects now have a separate owned
`native-container` receipt delivering `application/octet-stream`. Their bytes
and output digest are identical to the native response. Native input, surface,
renderer, status, media and headers stay exact in the ready descriptor/envelope;
the ordinary verified transport reconstructs the native Response. Raw placement
is addressed by native output plus **delivery MIME**, so equal inert bodies
share an object across view prefixes without altering native cache identities.
Script/CSS/font and passive asset objects keep actual MIME and SRI. Active
authored originals remain inert package payloads. A raw HTML `.bin` is never a
public executable document.

The v3 component fixture uses actual Plan/page-shell/asset producers and an
initially unavailable native owner, an empty-selector bootstrap, and detached
concrete files. The new probe reuses installed Chrome159 and native HTMX. It
covers original-link declaration404 -> binding404 -> ready404 -> native success,
unchanged bootstrap/direct reload, cancellation, foreign metadata/input rejects,
and unsupported family/query rejection before network I/O. The focused native
cursor check discovers a real `ComparisonSurfaceProducer` continuation after
bootstrap and preserves its input/key/body/status/media/pagination metadata.
These are component proofs; watch hooks, real MinIO delivery and canonical
product acceptance remain the integration agent's responsibility.

Checked component evidence for v3:

- `/tmp/sharedhosted-dynamic-final-check.log`: bounded Go1.26.6 race selector
  `^TestSharedHostedDynamic|^TestStaticRequestsHeaderlessBrowser$` passed in
  22.454s, including the real native `queue.go` file-diff continuation.
- `/tmp/sharedhosted-dynamic-final/browser-evidence.json`: Chrome159 passed
  nine samples/311 GETs, three failed then three successful native Describe
  calls, unchanged bootstrap, and zero page errors or native endpoint GETs.
- `/tmp/sharedhosted-finite-chrome159-check.log`: final ownership/prefix guards
  and finite request probe passed in 4.101s. The installed Chrome159 finite
  probe passed eleven cases/15 GETs; no browser installation was performed.
- The combined focused race regression also passed the existing v1 six-sample
  browser, v2 five-sample recovery browser, two-context four-sample browser
  (nine reused asset receipts, twenty raw PUTs), twenty-six native HTMX cases,
  and shared publisher/transfer checks. Its initial new code-list cursor fixture
  had only one product file; the corrected real line-pagination fixture passed
  the final selector above. This component result does not close the canonical
  human gate or assert a real-MinIO/watch/literal-export acceptance result.

V3 metadata is bounded to `fragmentcache.MaxSharedRecordBytes` (1 MiB): the
bootstrap configuration and each selection, input-binding and ready record
must fit before publication. The v3 provider measures fetched records in UTF-8
bytes, including multibyte text. Finite v1/v2 retain their existing limits.
A large ordinary native body can still use its inert raw container; a large
active original embedded as base64 in a ready receipt can exceed this metadata
budget and is rejected explicitly. This adapter does not split records or
invent a new native/payload protocol. Dynamic admission excludes live runtime
and theme diagnostics, mutation endpoints, and `/plans/{id}/tasks-state`
polling; ordinary captured task pages remain native reading selections.

The approved bound follow-up passed the managed Go1.26.6 race selector in
`/tmp/sharedhosted-dynamic-metadata-check.log` (15.935s): actual native active
asset/package bytes remain unchanged; finite v1 accepts its existing larger
receipt, while v3 rejects oversized bootstrap/selection/ready metadata. V1/v2
owned-input guards also pass. Installed Chrome159 again passed nine cases/317
GETs in `/tmp/sharedhosted-dynamic-metadata-final/browser-evidence.json`, including
oversized ASCII/multibyte ready-record rejection and tasks-state admission
rejection before I/O.
