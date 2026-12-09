# Compiled native CSS admission

The native `app.css` is an actual font consumer: `whiteboardStyles` contributes
its regular diagram `@font-face` declaration. It now enters the existing
`PrepareStaticFonts` and `prepareStaticExportFonts` source selection instead of
being skipped solely because its class is `AssetNative`.

There is no API, tokenizer, resolver, containment or cache change. The existing
`staticCSSReplace` scanner still reads only `@font-face src` URL tokens. With no
authored package root, `staticFontResolve` permits only the existing regular/mono
native diagram paths, backed by completed `AssetNative`/`AssetNativeFont`
results. Other local font URLs still require an owning containment receipt.
Remote/data URLs and unrelated CSS strings/comments are unchanged.

The existing derived font projection embeds the actual captured font bytes in
a data URL, preserving the original compiled CSS result/body/descriptor/key.
The existing sealed package composition retains both native and derived
receipts. Navigation uses the selected delivery output digest for stylesheet
SRI. No global root, native renderer, resource URL, font-name guess, network
fetcher, cache namespace, or deferred source read is introduced.

`TestStaticCSSCompiledNativeAdmissionAndPackage` checks actual compiled
`shellAssets["app.css"]`, real regular/mono font inputs, exact one-token derived
CSS bytes, both source-selection paths, package/native identity distinction,
unchanged native results, and ordinary same-owner store reopen.

`TestStaticCSSCompiledNativeUsedFontRefusalBeforeLookup` checks missing fonts,
wrong provenance/media/URL, modified native parent/font bodies, and a nonnative
local font without a containment root. Both source-selection paths refuse
before a projection lookup.

`TestStaticCSSCompiledNativeHeaderlessBrowser` uses installed Chrome/Playwright
with actual native page composition, whiteboard template/inline helper, appJS,
and the sealed package/navigation delivery pipeline. Standalone SVG style
output and navigation inline-style mappings are absent. It checks actual
rendered regular font loading from compiled CSS, a data URL font face, correct
selected-output SRI, prefix-preserved focus at `/published/` and `/reviews/`, and
no font/backend/external network requests. A second fresh browser context
substitutes original native CSS for the selected derived CSS and verifies that
browser SRI rejects it. The probe owns its ephemeral server/browser and keeps
its cleanup watchdog active through final shutdown.

Run the browser check with `STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE` and optional
`STATIC_DOCUMENT_CHROME`/`STATIC_CSS_COMPILED_NATIVE_OUTPUT`. This is a focused
compiled CSS admission check. Root retains ExportStatic integration, source and
security review, and canonical acceptance.
