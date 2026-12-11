# Technical design: a repository is the durable model {#technical-design-a-repository-is-the-durable-model}

Read the design in four views:

- [ERD](/technical/erd) explains the logical records, ownership and optionality. These are file-backed entities, not SQL tables.
- [Infrastructure](/technical/whiteboards/infrastructure) locates the binary, browser, source checkout, Saga directory and disposable caches on the developer workstation, with the build and release services outside that runtime boundary.
- [Data flows](/technical/whiteboards/data-flows) follows authoring, reading, code comparison and review actions through their validation and persistence boundaries.
- [Architecture](/technical/whiteboards/architecture) maps the codebase and explains its current records and Git history, cache validity and shared presentation mechanisms. The [Architecture notes](/technical/pages/architecture) give supporting detail and evidence; the [technology stack](/technical/pages/technology-stack) records the shared technology choices and their rationale.

## Separate intent, design and review {#separate-intent-design-and-review}

Product describes why an application exists: personas, durable features, stories and independent acceptance criteria. Features and stories carry authored essays. A criterion can have a short navigation title and a Markdown explanation while retaining its full pass/fail statement. Explanations can change an obligation, so criterion title or overview changes require evidence to be reassessed; a prettier reading page does not make an old pin current.

Technical design is this approach essay, optional supporting essays, and the four whiteboards. Implementation decks explain mechanisms at a narrower feature scope. A pull-request review deck explains a change between commits. Those artifacts share diagram grammar and semantic links, but they have different jobs: a whiteboard source pin does not own changed-line review coverage, and a review decision does not accept a product requirement. Existing Component and System records remain readable for historical pins; they are not the organizing structure of this design.

## Stable identities, explicit history {#stable-identities-explicit-history}

The Saga manifest establishes a stable namespace and source repository. Features own storage locations, while story identities remain stable across feature moves. Story definitions and product state are edited in one current record; Git is their history. Stable criterion IDs identify obligations within current content, while exact digest pins preserve what supporting evidence assessed. Typed relations connect intent to designs, slides and tests. Legacy ambiguity is explicit and never resolved by timestamp.

Decks contain slides, and slides contain addressable Items. An Item names the visual element it explains and can own precise code evidence. A code reference pins a repository commit, path, selection and digest. Readers can remap moved bytes; changed bytes remain stale until an author reassesses the explanation. The [ERD](/technical/erd) distinguishes this stored evidence from the comparison and coverage projections derived from it.

Whiteboards publish complete editable current documents under independent stable IDs. ERD, Infrastructure, Data flows and Architecture are conventions for the four design views, not different rendering engines. Publication replaces current content; historical Git views keep their original source pins. Native groups and connections let readers focus on a section without splitting the design into disconnected files.

## Write through a checked boundary {#write-through-a-checked-boundary}

Public CLI commands parse a typed request, resolve current content and any explicit evidence or comparison pins, validate content and source references, then publish through the storage layer. Locks serialize cooperating writers. Individual files and staged directories use filesystem publication primitives; multi-file batches attempt rollback but are not globally crash-atomic. Relative diagram edits reject a stale expected content digest. Complete publications replace current content under the lock; they do not infer a merge from prior parents. Invalid requests and ambiguous legacy content are refused without discarding the authored inputs. See [Storage and evolution](/technical/pages/storage) for the boundary and recovery rules.

## Derive views instead of storing verdicts {#derive-views-instead-of-storing-verdicts}

A read combines the Saga with a chosen source revision or comparison. The query application projects a bounded answer with a snapshot and cursor. The browser renders HTML from related application services and loads expensive evidence on demand. Git supplies commits and diff atoms; reference resolution supplies current, moved, missing or stale evidence. Coverage and readiness are derived facts about those inputs, not a declaration that the software is correct.

The server keeps reusable generations outside the Saga. Cache keys bind the source context and Saga fingerprint; unpinnable worktree inputs do not become trusted persistent cache hits. Cache deletion changes latency, not the authored record. The [Data flows board](/technical/whiteboards/data-flows) shows where projections branch toward JSON, HTML and source inspection. Health checks now reuse source-comparison geometry across CLI processes and limit cold patch generation to referenced files, while reassessing the Saga on every call. See [Health check performance and cache validity](/technical/pages/health-check-performance) for the algorithm, measurements and exact implementation evidence.

## Trust the boundary, keep uncertainty visible {#trust-the-boundary-keep-uncertainty-visible}

The reviewer listens only on loopback and rejects remote binding. It constrains request hosts, mutation access and asset paths; authored Markdown and embedded visuals pass their own rendering restrictions. Git actions run against the selected source checkout. No hosted MCP service, cloud database or remote application deployment is part of this main-branch runtime. [Runtime and trust](/technical/pages/runtime) explains that layout.

Deprecations are explicit annotations with a reason and either content scope or exact code scope. A replacement is a pointer for a reader, not a claim that all surrounding code is deprecated. Missing evidence, competing definitions and old review decisions stay visible. The design favors inspectable uncertainty over a convenient green summary.

## Use the model to make a change {#use-the-model-to-make-a-change}

Begin with the relevant [feature](/features) and its stories, then use the boards to locate the affected records and flow. Update the implementation and tests. Revise the affected explanation through the CLI, retaining stable identities, exact source pins and actual review and evidence facts. Check the diagram, validate the Saga and inspect the browser rendering. Where a code reference became stale, read the changed code before accepting a remap or replacement. The [Authoring and review workflow](/technical/pages/workflow) connects these steps to the public commands.

## Whiteboard elements keep their evidence honest {#whiteboard-element-evidence}

The [shared presentation section](/technical/whiteboards/architecture?focus=presentation) now uses its own native element references. The Whiteboards element pins the metadata projection and the exact-content drawer handler; the diagram element pins the optional metadata fields. Its record control opens the Visual implementation feature. These are real code references on the board, not GitHub URLs hidden in its info note.

A semantic element can carry direct evidence, exact criterion links, a record link and a saved technical-definition pin. Inventory-format-2 selections reuse the declared-hop and selected-byte validation used by slide Items. A definition link alone grants no code ownership. Source imports keep their source record's semantics, while direct element evidence belongs to the stable board element and participates in references, reconciliation and documented-code coverage. Review decks keep independent change coverage.

When referenced code changes, the reader marks the element stale, status counts it against health, and reconciliation asks for reassessment. Export the complete source with `whiteboard get`, read the changed code and intent, update the affected explanation and pins, then `whiteboard publish --id ID --from board.json change.saga`. Git retains previously committed content and its exact pins. A proposal is never accepted automatically, and independent stale evidence is never silently refreshed. `whiteboard check` reports repository links in notes as warnings without blocking or rewriting them.

The implementation is checked by CLI lifecycle tests covering code and criterion changes, reassessed publication, selection eligibility and Git-backed historical reads. The browser regression clicks from the sidebar into the board, opens code, story, record and definition controls in light and dark, then follows changed current content and an explicit Git-saved historical pin. `npm run typecheck` is part of verification. Native geometry, reading order and annotation shapes replace slide selectors, hotspots and slide ownership; review decisions remain on review records.


## Incremental preparation and reuse {#incremental-preparation}

The [incremental preparation design](/technical/pages/incremental-preparation) records the current fragment cache and traversal limits, measured progressive behavior, and the proposed lazy shared discovery index. It preserves Git commit identity and existing native render/publication guards. The [implementation Plan](/plans/incremental-fragment-preparation) separates this new work from the earlier static-export checkpoints.
