# Native inline-style delivery boundary

`StaticNavigationOptions.NativeHTML` accepts completed native HTML results from
the same request projection. `NativeFonts` accepts the completed native regular
and/or mono font results actually referenced by those styles. `Packages` must
contain each font's exact sealed delivery mapping. Nil HTML/font options retain
the previous navigation behavior.

Before any navigation cache lookup, every supplied result is checked against
its actual completed body digest, response metadata, canonical selector, input,
and full descriptor in the request catalog. Font assets additionally retain the
native asset renderer, selection, provenance, concrete URL and package output.
Missing or foreign parent/body/font/package receipts fail immediately. The
adapter performs no filesystem, source, renderer, remote or deferred reads.

After native preparation, the existing HTML parser extracts style text and the
existing `staticCSSReplace` tokenizer rewrites only `@font-face src` tokens for
the exact native diagram regular/mono URLs. It selects the captured delivery
path; it never derives a URL from a local filename. Unknown fonts, comments,
strings, non-font URLs and all other CSS bytes remain unchanged.

`StaticNavigationConfig.Styles` contains exact original/delivery text plus
source descriptors and used font/delivery receipts. This config participates in
the existing navigation initializer's derived key and ordinary store. Native
HTML, descriptors, input keys and assets remain immutable. Mount replaces only
an exact style-text match, before initial launcher adoption and htmx insertion.
Native lazy callers already use the same detached-template mount contract.
Opaque authored document runtimes stay within their existing isolation.

`data-whiteboard-url` now uses the existing lazy-coordinate adapter. Its exact
native value remains in `data-saga-native-whiteboard-url`; the native navigation
helper consumes an absolute prefixed URL. Remounts and serialized htmx content
remain idempotent even at a native-path collision prefix such as `/reviews/`.

Focused checks:

* `TestStaticNavigationStylesExactNativeReceiptsAndNormalStore`: real diagram
  render/style output, actual font bytes, unchanged native receipts, prefix/key
  separation, ordinary same-owner store reopen.
* `TestStaticNavigationStylesRejectBeforePackagingLookup`: missing/wrong native
  parent, body, font and package receipts refuse before lookup.
* `TestStaticNavigationStylesTokenizerPreservesRawCSS`: exact raw CSS comments,
  strings and non-font URL preservation through the existing token adapter.
* `TestStaticNavigationStylesHeaderlessBrowser`: installed Chrome/Playwright;
  concrete path-only files, native shell compositor/appJS/htmx, native
  whiteboard template/inline helper and standalone diagram styles, real Go
  fonts, initial focus URL/history/sidebar highlight, remount iframe-history
  stability, actual htmx swap and detached lazy mount at `/published/` and
  `/reviews/`. Its own server/browser have a cleanup watchdog; no arbitrary
  network is permitted.

The opt-in browser check uses `STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE` and optional
`STATIC_DOCUMENT_CHROME`/`STATIC_NAVIGATION_STYLES_OUTPUT`. This is a focused
navigation helper boundary, not an ExportStatic or whole-server certification.
Standalone native shell `app.css` is a separate package CSS delivery boundary;
this API only adapts inline native HTML style nodes.
