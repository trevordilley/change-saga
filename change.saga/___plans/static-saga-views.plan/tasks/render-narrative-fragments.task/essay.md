# Return reusable bytes from the narrative renderer

Create one reusable producer for the first supported fragment family: non-slide narrative explanations with Markdown or plain-text content. This intentionally starts with the prose already fetched by `/api/fragment?target=...`; it is not a generic cache in front of every HTTP handler.

## Concrete change

Extract the narrative setup and template execution from `fragmentContent` into proposed `renderNarrativeFragment`. It accepts the captured document/target and returns owned HTML bytes plus the content type. Reuse `makeFragmentView` and the existing `fragment` template, preserving DOM IDs, marked places, permalinks and read-only links. Keep the original handler calling this producer, so the browser receives the same narrative output.

Return sufficient captured-context information for the caller to key those bytes. Reuse current freshness state and `rendererIdentity`; include the exact narrative target and a representation/version identifier. Local working data must have its local generation identity instead of being labelled as a clean commit. Keep the producer free of disk persistence, uploads and comparison/coverage preparation.

Slide decoration, full/partial page shells, live review routes and code/prototype assets stay on their existing paths in this first slice. Retain current browser cache headers. We are adding internal rendered-byte reuse, not removing `no-store` everywhere. This small boundary lets later surfaces adopt the producer/store pattern deliberately.

## Identify the inputs before rendering

Expose a stable fingerprint of this narrative fragment's actual rendering inputs before template execution: target/representation, entrypoint bytes, the metadata and marked places consumed by the template, and renderer/format identity. Use stable values, not absolute checkout paths or file timestamps, in this fingerprint. Include a snapshot/source-context value if it affects the returned bytes. A whole-repository commit identifies the view but is not by itself a reason to invalidate unrelated fragments.

For the initial Markdown/plain-text family, enumerate these inputs directly at the existing producer. Do not introduce an inferred cross-repository dependency graph. A changed metadata field used in the output must invalidate it; an unrelated committed file must not.

## Dependencies and walkthrough

This is independent of `store-local-fragments`; request integration joins them. See Current foundations, Artifact relationships and Response first. Initial Assumptions `fragment-boundaries` and `commit-identity` are the relevant checks. No assumption becomes supported just because a helper is extracted.

## Verification and completion

Exercise an ordinary overview explanation and a feature explanation with an anchor/marked place through the current handler before and after extraction. Assert the meaningful body/IDs/links match, the producer returns owned bytes, and source comparison preparation is never called. Keep `TestFragmentContentNeverLoadsTheSourceComparison` passing. Proposed command: `go test ./internal/server -run 'TestFragmentContentNeverLoadsTheSourceComparison|TestNarrativeFragmentProducer'` after the added test exists.

The manager reviews the selected media/target boundary and the unchanged browser output. Do not generalize this Task into all read surfaces, add a second template system or replace existing cache/data preparation.
