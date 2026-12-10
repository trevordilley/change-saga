// Trusted, classic (not module) script. This runs on a fresh wrapper document,
// before any authored code. URL/query/hash are never evidence of isolation.
(() => {
  "use strict";
  // file/data/other scheme hosting has no supported captured HTTP resource base.
  // Refuse it explicitly, even when that top-level document has an opaque origin.
  if (location.protocol !== "http:" && location.protocol !== "https:") {
    document.body.replaceChildren(document.createTextNode("Isolated viewing requires an HTTP or HTTPS host."));
    return;
  }
  // An opaque TOP-LEVEL document is still an outer wrapper, never the authored
  // installation target. Comparing WindowProxy identities is safe cross-origin.
  if (self === top || self.origin !== "null") {
    const frame = document.createElement("iframe");
    frame.setAttribute("sandbox", "allow-scripts");
    frame.title = "Isolated authored document";
    frame.style.cssText = "display:block;border:0;width:100%;height:100vh";
    frame.src = location.href;
    document.body.replaceChildren(frame);
    return;
  }

  // Only a nested ACTUAL opaque origin installs authored content. A sandbox inherited
  // across a relative navigation already has that origin; no nested frame or
  // query flag is needed. Classic initializer scripts work here without CORS.
  const payload = globalThis.__changeSagaStaticDocuments;
  delete globalThis.__changeSagaStaticDocuments;
  const key = decodeURIComponent(location.pathname); // exactly one decoding
  const selectedKey = payload && Object.prototype.hasOwnProperty.call(payload.aliases || {}, key) ? payload.aliases[key] : key;
  if (!payload || !Object.prototype.hasOwnProperty.call(payload.documents, selectedKey)) {
    throw new Error("Missing isolated document payload");
  }
  const selected = payload.documents[selectedKey];
  const requestedScheme = new URLSearchParams(location.search).get('saga_scheme');
  const scheme = requestedScheme === 'light' || requestedScheme === 'dark' ? requestedScheme : '';
  // Selection happens only in the actual opaque authored installation target.
  // Every body is an exact captured native rendition, never browser-restyled XML.
  const entry = selected.variants && Object.prototype.hasOwnProperty.call(selected.variants, scheme)
    ? selected.variants[scheme] : selected;
  const binary = atob(entry.bytes);
  const bytes = Uint8Array.from(binary, character => character.charCodeAt(0));
  const source = new TextDecoder(entry.encoding).decode(bytes);
  const capturedBase = new URL(entry.base_url, location.href);
  // For an original HTML route retain even the request's percent-escape case.
  // Separate SVG HTML routes instead use their explicitly captured source base.
  const base = decodeURIComponent(capturedBase.pathname) === key
    ? location.href
    : new URL(entry.base_url + location.search + location.hash, location.href).href;
  const escapedBase = base.replace(/&/g, "&amp;").replace(/"/g, "&quot;").replace(/</g, "&lt;");
  // Native bounded resource capabilities, without unsupported meta sandbox or
  // frame-ancestors directives. The element sandbox supplies origin isolation.
  // A trusted base precedes policy; later authored base changes are denied.
  const policy = "default-src 'self' data: blob:; script-src 'self' 'unsafe-inline' blob:; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'";
  // A standalone SVG uses the document viewport for omitted root dimensions.
  // HTML's replaced-element intrinsic sizing would instead impose an aspect-
  // ratio height. Supply only those omitted defaults, at zero specificity so
  // authored SVG attributes/styles keep their native precedence. HTML entries
  // retain their normal document/body layout.
  const svgLayout = entry.media_type.split(';', 1)[0].trim().toLowerCase() === 'image/svg+xml'
    ? '<style>:where(html,body){height:100%;margin:0}:where(body>svg:not([width])){width:100%}:where(body>svg:not([height])){height:100%}</style>' : '';
  document.open();
  document.write('<!doctype html><meta charset="utf-8"><base href="' + escapedBase + '"><meta http-equiv="Content-Security-Policy" content="' + policy + '">' + svgLayout + source);
  document.close();
})();
