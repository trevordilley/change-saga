// Trusted, classic (not module) script. This runs on a fresh wrapper document,
// before any authored code. URL/query/hash are never evidence of isolation.
(() => {
  "use strict";
  if (self.origin !== "null") {
    const frame = document.createElement("iframe");
    frame.setAttribute("sandbox", "allow-scripts");
    frame.title = "Isolated authored document";
    frame.style.cssText = "display:block;border:0;width:100%;height:100vh";
    frame.src = location.href;
    document.body.replaceChildren(frame);
    return;
  }

  // Only an ACTUAL opaque origin installs authored content. A sandbox inherited
  // across a relative navigation already has that origin; no nested frame or
  // query flag is needed. Classic initializer scripts work here without CORS.
  const payload = globalThis.__changeSagaStaticDocuments;
  delete globalThis.__changeSagaStaticDocuments;
  const key = decodeURIComponent(location.pathname); // exactly one decoding
  if (!payload || !Object.prototype.hasOwnProperty.call(payload.documents, key)) {
    throw new Error("Missing isolated document payload");
  }
  const entry = payload.documents[key];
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
  document.open();
  document.write('<!doctype html><meta charset="utf-8"><base href="' + escapedBase + '"><meta http-equiv="Content-Security-Policy" content="' + policy + '">' + source);
  document.close();
})();
