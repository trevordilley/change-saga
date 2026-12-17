The [Architecture whiteboard](/technical/whiteboards/architecture) starts with the codebase map and has focused sections for [mergeable history](/technical/whiteboards/architecture?focus=mergeability), [cache validity](/technical/whiteboards/architecture?focus=cache-validity), and [shared presentation](/technical/whiteboards/architecture?focus=presentation). The [technology stack](/technical/pages/technology-stack) is the shared reference for implementation choices. These views describe cross-cutting mechanics; a feature deck should explain how its capability uses them.

## Dependency boundaries are explicit Go calls {#dependency-boundaries}

CLI commands and HTTP handlers compose domain packages rather than asking a dependency-injection container to assemble the application. The CLI also starts the server. Requirements, Saga narrative, quality, semantic links, evidence resolution and diagram rendering remain separate packages. This is a pragmatic package boundary, not a promise that every package is independent: the server still composes many domains and its application object owns several caches.

One concrete seam is `coverage.Resolver`: coverage asks an interface to resolve a code reference against a view. The production implementation is `coderesolve.Resolver`. This separates coverage accounting from the mechanics of locating source bytes and gives tests a replaceable boundary. It does not imply a universal plugin system, factory pattern or runtime service container.

## Small records preserve parallel intent {#mergeable-records}

Stories have stable identities and editable current definitions and product state. Independent records use separate packages. Concurrent changes to the same current file use normal Git merge conflicts; Saga adds no parent/head graph or secondary reconciliation workflow. Legacy ambiguity is reported without choosing a winner or deleting independently authored content.

The publication layer serializes cooperating local writers with locks. Individual file and directory publication uses filesystem primitives; multi-file batches stage their writes and attempt rollback after a publication error. A batch is neither reader-atomic nor crash-atomic across files. Presentation metadata, including whiteboard role assignments, is mutable and still needs observed-owner checks. Mergeability reduces accidental contention; it does not eliminate semantic conflicts or all mutable files.

## Cache keys describe the question being answered {#cache-validity}

The server shares freshness checks across requests and derives separate keys for the navigation outline, documentation, all files and source-dependent projections. Documentation parts are loaded lazily once per fingerprint. Changing the underlying inputs replaces the generation rather than trusting a global time-to-live.

The experimental compiled reader adds immutable, indexed binary images outside the authored Saga. Living query sessions identify exact inputs, map a matching image, and compile through the existing semantic loaders on a miss. The browser reuses matching compiled records and retains its presentation graph within a verified generation; without a matching primary image it reads authored files lazily. Editing a diagram or record replaces the generation rather than mutating a mapped file. On Windows and other platforms without a reliable Git change-time proof, even warm opens hash the actual working bytes to establish identity. Primary images can be prepared with `change-saga compile`; automatic background primary rebuild-and-swap and fine-grained incremental compilation are not implemented. Some compatibility projections still materialize complete domains.

Review coverage has a narrower key: commit range, repository identity, Git attributes and the deck Items' code references. Failed or provisional evidence resolution is not retained as a stable coverage answer. Persistent snapshot generations use the Saga location, tree fingerprint and source identity; unpinnable WORKTREE inputs are not admitted to that cache. Staging then renaming publishes a complete generation. These derived files live outside the Saga and can be deleted without changing authored knowledge.

Health checks reuse a narrower source-comparison cache across CLI invocations. It stores successful file changes and hunk geometry in the existing disposable snapshot cache, while each invocation loads the Saga and reassesses its health. Keys include full commit IDs, repository identity, selected paths, Git configuration and history overrides, effective attributes, Git version and environment. Missing pins and failed computations are not retained as healthy answers; corrupt or unavailable cache data falls back to a fresh comparison. Publication rechecks the inputs, keeps the newest 128 generations per repository, and preserves recent staging directories used by concurrent builders.

For the cold path, coverage declares the paths its references need before resolution. Git still establishes renames across the whole comparison, then constructs patches for selected files in bounded argument chunks. At most four workers warm independent comparisons; unexpected metadata, type changes and unplanned references retain the complete-comparison fallback. A health-only check also skips unrelated review reports and next-action suggestions. The JSON contract and exit codes remain unchanged.

The [Health check performance and cache validity](/technical/pages/health-check-performance) page records the measured cold and repeated timings, invalidation rules, verification, and remaining costs. The implementation and regression evidence are pinned at source commit `5799fdee43a2184202891f68568ffe51886c1650`. A passing HEAD health check verifies reference currency; it does not establish semantic correctness or a latency bound for a different large Saga.

The browser defers another kind of work. Ordinary documentation navigation does not load the deck viewer. Opening a deck fetches its markup, and frame prefetch is bounded around the active slide. This keeps hidden viewers out of ordinary navigation, but the first viewer open still renders all embedded deck markup. That remaining cost matters for large Sagas.

## Reuse presentation without merging semantics {#shared-presentation}

Essays, slide decks and whiteboards are the three presentation families. Stories and acceptance criteria compose Essay framing while retaining requirement semantics. Essays share safe Markdown rendering. Structured slide visuals and whiteboards share the diagram grammar and deterministic SVG renderer; the surrounding reading experience differs.

Slides have stable Items that can own exact code evidence. Whiteboards have independent complete current documents and Git-backed history and focusable sections. Their source pins do not grant changed-line review coverage. Sharing drawing code must not collapse those ownership rules.

The browser uses server-rendered HTML with htmx page swaps inside a persistent shell. Plain JavaScript owns viewer interaction; URLs carry reading locations, and page-scoped abort/cleanup releases handlers when a page leaves. Session response caches are discarded when the incoming Saga state changes. There is no Redux or TanStack Query layer to duplicate this state model.

## Where feature explanations fit {#feature-context}

A storage feature can point to the mergeability section and then explain its own identity, exact-pin and publication rules. A navigation feature can point to cache validity and then explain which request or projection it defers. A visual feature can point to shared presentation and then explain its own interaction and evidence ownership. Use the [ERD](/technical/erd) for record relationships, [Infrastructure](/technical/whiteboards/infrastructure) for runtime resources, and [Data flows](/technical/whiteboards/data-flows) for the end-to-end journeys.

## Whiteboard elements keep their evidence honest {#whiteboard-element-evidence}

The [shared presentation section](/technical/whiteboards/architecture?focus=presentation) now uses its own native element references. The Whiteboards element pins the metadata projection and the exact-content drawer handler; the diagram element pins the optional metadata fields. Its record control opens the Visual implementation feature. These are real code references on the board, not GitHub URLs hidden in its info note.

A semantic element can carry direct evidence, exact criterion links, a record link and a saved technical-definition pin. Inventory-format-2 selections reuse the declared-hop and selected-byte validation used by slide Items. A definition link alone grants no code ownership. Source imports keep their source record's semantics, while direct element evidence belongs to the stable board element and participates in references, reconciliation and documented-code coverage. Review decks keep independent change coverage.

When referenced code changes, the reader marks the element stale, status counts it against health, and reconciliation asks for reassessment. Export the complete source with `whiteboard get`, read the changed code and intent, update the affected explanation and pins, then `whiteboard publish --id ID --from board.json change.saga`. Git retains previously committed content and its exact pins. A proposal is never accepted automatically, and independent stale evidence is never silently refreshed. `whiteboard check` reports repository links in notes as warnings without blocking or rewriting them.

The implementation is checked by CLI lifecycle tests covering code and criterion changes, reassessed publication, selection eligibility and Git-backed historical reads. The browser regression clicks from the sidebar into the board, opens code, story, record and definition controls in light and dark, then follows changed current content and an explicit Git-saved historical pin. `npm run typecheck` is part of verification. Native geometry, reading order and annotation shapes replace slide selectors, hotspots and slide ownership; review decisions remain on review records.
