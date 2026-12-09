# Native static navigation boundary

`SurfacePreparer.PrepareStaticNavigation(ctx, requests, htmx, options)` consumes
completed `StaticRequestProjection` and `StaticHTMXProjection` values. Optional
`options.Directory` is the completed `StaticDirectoryProjection` from the same
base directory. `options.LauncherPath` defaults to
`<base>_saga/static-navigation/index.html` and must stay in that separate
packaging namespace. The result has `Config`, `Initializer`, `Bootstrap`, and
`Launcher` artifacts. Persist their normal completed results with the original
owner's `EnsurePersist`, just like the prerequisite projections. The adapter's
key includes its actual code, configuration, launcher template and response
contract; unrelated page/VCS context is absent.

Before any navigation projection lookup, preparation rebuilds the request,
htmx and optional sealed directory owned-input receipts and checks their exact body,
input, surface, renderer, completion, status, media and header contracts.
Checking the directory receipt does not invoke its renderer again.
Neither native HTML nor native assets are modified or written by this API.

## Full document delivery

Entry-v3's existing `StaticEntries` callback must return `navigation.Launcher.Path`
for full-page descriptors. The callback target is a trusted packaging page,
never a native object URL. The launcher loads the exact completed prerequisite
artifacts in this order: request initializer/bootstrap, optional directory
controls, navigation initializer/bootstrap, htmx initializer/bootstrap.

On entry the launcher consumes the single `__saga_static_request` handoff,
resolves native aliases through the accepted resolver, fetches the exact
completed `native-full` representation, and verifies its raw digest before
mounting. It holds native scripts while adapting the native DOM's link, lazy
URL and resource attributes. It restores the original logical URL (including
query/hash) before loading the exact captured native scripts in original order.
Script and stylesheet delivery uses the captured asset receipts and browser
integrity checks. Native cached body bytes/digests stay unchanged.

Entry handoffs and typed request `{path, query, representation}` values use native
coordinates. Request `{url, representation}` values use delivery coordinates.
Mounted native links become absolute prefixed URLs, so a prefix that is also a
native route (such as `/reviews/` or `/assets/`) is never guessed from a raw cached
path. Native continuation builders retain those absolute coordinates in static
mode; live mode keeps its original URL form. Htmx full-page handoffs use the same
native coordinate as entry-v3 stubs.

The required htmx assembly seam is an optional
`createTransport(config, {requests, fullDocumentURL})` hook. `documentURL` must
resolve/validate the full native representation first and then call
`fullDocumentURL(resolved)` to obtain only the trusted launcher path. The htmx
adapter adds the original logical query/hash and entry handoff. Auto assembly
reuses `ChangeSagaStaticNavigation.requests` (which applies the directory mapper
once) and `ChangeSagaStaticNavigation.fullDocumentURL`. This hook belongs to the
htmx owner. Without it, the prerequisite adapter's historical raw-object
fallback does not provide native application bootstrap.

## Native callers and package delivery

The actual app/review callers use a closure-local `fetchNative` seam; live mode
passes the original input and init directly to native fetch. Static callers
select representations from the completed native catalog, then invoke the
shared `preparedFetch` once with the original AbortSignal. Response status,
errors, continuation headers and existing native loading controls are preserved.
Global fetch and XMLHttpRequest are unchanged. Static DOM mapping is idempotent,
retains external/data/blob/hash-only values, and maps native assets before
connection. Native frame delivery keeps the original logical source separately
from its concrete placement. Static mutation methods are refused and the page
shows a read-only snapshot notice. Completed static responses do not enter the
native 202 polling paths.

`options.Packages` accepts the actual completed `StaticPackageProjection`. Its
private composition receipt binds the resources, manifest and completed delivery
artifacts before navigation lookup. Every resource must also match an expected
input/output in the completed native request catalog. Prefix differences,
edited receipts, missing owners and navigation-namespace collisions fail.
The explicit resource mapping includes:
`NativeInput`, `NativeOutput`, `Asset.ResourceURL`/`Asset.Selection`, `Path`,
`PassivePreviewPath` and `ActiveOpenPath`, backed by completed package artifacts.
Native images use the passive path; iframe/object documents and explicit resource
links use the isolated active-open path when available. Resource links bypass
htmx boosting. The mapper preserves query/hash and refuses a requested native
variant that differs from the selected package receipt. Stylesheet integrity
uses the actual delivered digest, including an explicit font adaptation; native
descriptors and their raw output digests remain unchanged. Without a package
projection, prerequisite-only navigation retains captured object placements.

Inside authored documents the browser resolves relative links, classic scripts,
styles, imports and dynamically assigned image URLs from the captured base.
The trusted wrapper installs only in a nested actual opaque HTTP(S) context;
direct top-level opening first creates the sandbox. No authored DOM URL
interception or runtime router is installed. Nested history/reload/query/hash,
passive SVG versus isolated active SVG, fonts and denied parent/network/forms
are covered by the package probes. Final output assembly and deployment remain
later Tasks; denied network/CORS/module capabilities remain native limitations.

Complete export supplies `StaticRequestOptions.ActiveAssets` with the actual
completed public SVG/HTML (and other active-media) native asset results. The
request preparer binds each to its manifest owner, expected input, original
output and metadata before lookup. Their original bytes are base64 data in the
trusted initializer. `preparedFetch` decodes and verifies that unchanged native
digest before making a Response; it does not fetch a public raw active file.
Packages remain the only executable delivery authority. This also keeps original
source reads distinct from font-adapted document payloads. Passive native object
files and the normal private cache retain their existing contracts.

The actual five-prefix browser fixture omits every raw active HTTP object and
checks successful original-source reads, no source markup insertion, and tampered
inert-byte rejection. Focused navigation/request race passed in 57.579s, with
Chrome159 recording 59 cases/628 requests. Evidence:
`/tmp/static-saga-inert-active-asset-race.log` and
`/tmp/static-saga-inert-active-asset-native/browser-evidence.json`.

## Browser evidence

`TestStaticNavigationNativeHeaderlessBrowser` captures the actual native route
registry from a saved review fixture, keeps the real page specs/results through
assembly, and includes a selected 904-line reviewed diff with native continuation
windows and saved discussion. Its static server only serves concrete files by
path (with ordinary directory-index lookup); query/header values never select
responses. It sends no application response headers. A separate real `newMux`
server is used exclusively to verify unchanged live behavior. Both ephemeral
servers close before the test exits.

The additional overlapping-prefix proof serves five independent concrete file
tables (not overlapping deployments in one file table). Pinned Go1.26.6 focused
navigation/request/htmx/app race passed in 61.000s; Chrome159 recorded 59 cases and
633 requests across `/`, `/repo/`, `/org/repo/`, `/reviews/` and `/assets/`.
Evidence: `/tmp/static-saga-navigation-native-coordinates-race.log` and
`/tmp/static-saga-navigation-native-coordinates/browser-evidence.json`.

The installed Chrome159 probe exercises `/`, `/repo/` and `/org/repo/`: fresh
query/hash entry, exact native app/htmx assets, actual code/coverage tabs and
linked-code drawer, all bounded diff rows, kept/replacement shell and OOB/title
lifecycle, prefix mapping, native lazy abort on leavePage, native error UI on
digest mismatch, and launcher digest rejection before mount. It also checks
back/forward history entries, fresh root directory URLs with query/hash, and
native live async headers and enabled review controls. Repeated resource mounts
leave unchanged iframe sources untouched, avoiding extra joint history entries.
The probe never replaces
fetch/XHR or rewrites caller functions.

Integrated package acceptance used pinned Go1.26.6, the focused
`Test(StaticNavigation|StaticPackages)` race suite (59.191s), and Chrome159:
37 native cases/409 requests, seven isolated-package samples/61 requests and
five font-composition samples/53 requests. Evidence is under
`/tmp/static-saga-package-navigation-final-{native,documents,fonts}` and
`/tmp/static-saga-package-navigation-final-race.log`.

Run focused checks through a managed bounded one-shot, with your own current
agent context before `--`:

```
hivecontrol exec oneshot 4m --agent-context <own-context> -- env GOTOOLCHAIN=go1.26.6 GOMEMLIMIT=512MiB STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE=/Users/20idemo/.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright/package.json STATIC_NAVIGATION_BROWSER_OUTPUT=/tmp/staticnavigation-browser-final go test -race ./internal/server -run '^(TestStaticNavigation|TestAppJavaScript)' -p=1 -parallel=2 -count=1 -timeout=210s
```

Do not substitute the host Go1.26.1 runtime. No broad whole-server test, installed
CLI replacement, publication, or human checkpoint result is asserted here.
