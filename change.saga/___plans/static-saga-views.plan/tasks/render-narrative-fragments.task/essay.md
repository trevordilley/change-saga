# Return reusable bytes from the narrative renderer

Extract one producer that turns captured ordinary narrative inputs into owned HTML bytes and a content type. It serves the same fragmentContent route used today and becomes the producer consumed by local lookup, warming and later complete export. This Task delivers the rendering boundary for reopen-prepared-saga, not all read-only surfaces.

## Native rendering from owned inputs

Consume the captured value from capture-narrative-inputs. Add proposed renderNarrativeFragment and a byte-fed ordinary-fragment view helper in `internal/server/narrativefragments.go`. Reuse the existing makeFragmentView logic and the native `fragment` template. Separate the ordinary Markdown/plain-text branch so the captured producer never reopens the entrypoint or calls loadSlideNotes. Keep the existing disk-backed helper for unsupported images, HTML, diagrams and slides. Return an owned byte buffer; template errors return an error before any HTTP status/body is sent. Leave persistence, lookup and response writing to callers.

Preserve today's viewScope{} output: DOM IDs, namespaced headings, marked-place attributes, region affordances and lazy-code presence. Run Markdown only after a cache miss, not while forming the input key. Keep ordinary fragment rendering free of requirements decoration, coverage and source comparisons. Slide-specific decoration and its requirements.Load remain on the existing route. No second renderer, Next.js application or frontend replacement is part of this work.

## Contextual links are part of the representation

Current ordinary prose HTML does not embed the selected commit in its links. It carries hash permalinks, root-relative history/deprecation/code affordances, and Markdown record links rewritten to `/records/<URN>`. Their destination is resolved by the currently open reader. Preserve that local-live representation exactly, including `Cache-Control: no-store` at the handler. Internal disk reuse does not change browser caching or promise that a previously opened live page freezes later lazy requests to a commit.

A host prefix or static route mapping that changes these bytes is a different explicit rendering context and must change the input fingerprint. Do not rewrite links to a chosen commit in this extraction. Later export Tasks own static route/dependency closure and must also populate compatible normal-local descriptors to meet export warming. This boundary prevents a clean committed snapshot, a live reader and a deployment prefix from accidentally sharing incompatible HTML.

## Verification and manager acceptance

Add producer-equivalence tests for an overview and feature explanation with a heading, landmark, plain text, a record URN link and lazy-code indicator. Include empty Markdown/plain-text bodies and their existing Open file fallback links; renaming the captured entrypoint changes that fallback URL and must invalidate its input key. Compare meaningful body, IDs, attributes and links against the existing native path. Render a captured input after its source files are changed/removed and require unchanged output; the producer must not perform a second file read. Keep template failures as clean errors and keep TestFragmentContentNeverLoadsTheSourceComparison passing.

Run `go test ./internal/server -run 'NarrativeFragmentProducer|TestFragmentContentNeverLoadsTheSourceComparison|TestAnEssaysRecordLinkPointsAtThisReader'` after the new tests exist. The named comparison-independence and record-link tests were actually run on the planning baseline and passed; no future producer test is reported as run. The manager inspects byte ownership, absence of file reads and preserved links in the actual reader. See Current foundations and Response first. Assumption fragment-boundaries remains unverified.
