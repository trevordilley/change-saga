# Static document projection probe

`TestStaticDocumentsHeaderlessBrowser` builds its fixture with the real
`SurfacePreparer.PrepareStaticDocuments` API and runs `static-documents-probe.mjs`.
It does not start the Change Saga application or the usual e2e global setup.
The Node probe owns an ephemeral loopback HTTP server and browser and closes
both in `finally`. Ordinary fixtures supply only Content-Type headers; no CSP or
CORS response headers supply their isolation. One separately labeled fixture
adds `CSP: sandbox allow-scripts` solely to put its top-level wrapper in an
already-opaque context and verify that it still creates the intended iframe.
The exact emitted bootstrap is also executed at a direct opaque `data:` URL to
verify the explicit unsupported-scheme refusal. Production viewing supports
HTTP/HTTPS only; unsupported schemes never install authored bytes.

Use an existing Playwright installation (the e2e package when installed, or an
existing local Playwright package). Set `STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE` to
its absolute package.json. Optionally set
`STATIC_DOCUMENT_CHROMIUM_EXECUTABLE` to a local Chrome executable; otherwise
Playwright uses its installed Chromium. No installation is part of the probe.
Set `STATIC_DOCUMENT_BROWSER_OUTPUT` to retain the generated fixture, exact
artifact SHA256s, request/console log, assertions, and active SVG screenshot.

Run through the host's managed one-shot runner, for example:

```sh
hivecontrol exec oneshot 3m --agent-context CONTEXT -- env \
  GOMEMLIMIT=512MiB \
  STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE=/absolute/path/to/e2e/package.json \
  STATIC_DOCUMENT_BROWSER_OUTPUT=/tmp/static-document-browser \
  go test ./internal/server -p=1 -parallel=2 -count=1 -timeout=120s \
  -run '^TestStaticDocumentsHeaderlessBrowser$' -v
```

The default Go suite skips this opt-in browser test. Other `TestStaticDocuments`
tests cover deterministic owned serialization, provenance, safe paths, exact
filenames, explicit unsupported-type/encoding refusal, namespace collisions,
source removal, normal-cache reopen hits, and concurrent publication.

The browser checks direct arbitrary-query/hash entry, actual opaque origins,
parent/opener/DOM/storage and top-navigation isolation, denied forms/connect/
objects, same-URL relative and nested HTML navigation, classic initializer
transport without fetch, exact escaped location and trusted base, relative
classic JS/CSS/import/image loading, UTF-8/legacy/UTF-16 HTML, active SVG geometry
at an HTML route, malicious closing-script/Unicode/base64 payload isolation,
and inert direct initializer opening/execution. Top-level identity is checked
before installation, even when the top-level origin is already opaque.

Integration boundaries: the API consumes completed native asset results and
trusted base/document selections. It returns an inert JSON result plus typed
wrapper/initializer/bootstrap results using the caller's normal cache/store.
Callers persist these with `EnsurePersist`. They must supply all owned package
assets for namespace checking, reserve `_saga/static-documents/` outside package
mounts, preserve each artifact's exact path/media type, and consume every
required active document or return a diagnostic. `.svg` routes cannot serve
these HTML wrappers. Package copying, passive SVG envelopes, font embedding,
public representation metadata, route manifests and fragment adaptation remain
separate owners. XML/XHTML active documents and unsupported TextDecoder labels
are refused explicitly; their raw bytes are never returned as published HTML.

`BaseURL` is optional and is derived from the selected captured
`AssetMetadata.ResourceURL`; an explicit value must match it exactly before
`BasePath` is applied. Missing selected resource URLs fail closed. HTML wrappers
retain that original logical resource path; SVG selects a distinct HTML route
while its base remains the original SVG resource path. The native descriptor's
canonical request must match the exact package/file/scheme selection and any
resource URL, and response metadata/digest must match the completed descriptor.
Class/provenance is the authoritative owned native producer metadata, checked
for its typed native/authored classification; cache descriptors do not duplicate
the native input preimage. Generated visuals lacking a captured resource URL
cannot yet be selected through this base-binding contract.

Every provided resource URL participates in wrapper-route collision checks.
An active HTML wrapper may replace only its matching source, with no other
provided resource at that URL. An SVG HTML route must be free of all provided
active, passive, and native resources. Conflicting schemes/payloads and reserved
renderer namespaces fail; ordinary package `payload.js`/`wrapper.js` names remain
separate from generated content-hashed trusted code.

Evidence is scoped to the tested generated artifacts and local Chromium. It
does not certify a complete bundle, native application parity, arbitrary SVG
XML semantics, other browsers or universal security, and changes no human
assessment, Task acceptance or publication checkpoint.
