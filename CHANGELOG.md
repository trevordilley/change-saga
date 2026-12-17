# Changelog

All notable changes to Change Saga are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
the policy in [docs/releasing.md](docs/releasing.md#versioning-policy).

Each GitHub Release also carries auto-generated notes listing the merged pull
requests. This file is the curated view: what changed for someone *using* the
tool, and what they have to do about it.

## [Unreleased]

### Fixed

- Documentation deck viewers use valid HTTP cache validators. Compiled read
  caches support Windows drives independently of the Saga location, detect
  timestamp-preserving edits, and bound portable freshness-check allocations.

### Added

- Experimental immutable, indexed Saga read images for local queries and
  documentation navigation, with memory mapping on supported Unix systems and a
  portable buffer fallback. `change-saga compile` builds and manages derived
  images; authored Saga files remain authoritative, and browser reads fall back
  to them when edits invalidate an image.

## [0.12.1] - 2026-12-14

### Changed

- The sidebar keeps Documentation, Features, Roadmap, Plans, and Reviews directly
  reachable, with a focused outline for the selected section. Contextual views
  and theme controls live in its footer, replacing the global header. Features and
  Roadmap default to priority grouping, with unranked work last; other grouping
  preferences remain available.
- A refreshed default light/dark theme brings slate surfaces, an indigo accent,
  clearer navigation states, and more readable directories. Custom Saga themes
  continue to override the shared tokens.
- Plan overviews show task readiness and link directly to Tasks & dependencies,
  where a task list complements the dependency board.

## [0.12.0] - 2026-12-12

### Added

- **Format:** Optional `intent` (`proposed` / `implemented`) and unique `stories`
  fields on semantic diagram elements, with intent inheritance through groups
  and frames. The whiteboard reader filters by feature and effective intent; agent outlines
  filter by story and intent. A features-only search combobox opens results on focus; selected features
  include their currently owned referenced stories without additional diagram fields.
  Selected features have removal buttons; Close dismisses the filter while preserving selection. Nonmatches dim without changing layout. `whiteboard check` reports
  possible lifecycle inconsistencies without failing when lifecycle data cannot load.
  Direct whiteboard story links participate in dangling-reference reporting; SVG
  metadata includes criterion and record story links, and focused filtered reads
  retain their enclosing context. Existing documents need no migration.

## [0.11.0] - 2026-12-11

### Added

- **Format:** Overview now has optional **Ways of Working**: a Definition of Done
  overview essay with Features, Tasks and Bugs workflow children, and native Version Control Strategy,
  Reviewing Work and Releasing Work process decks, with exact references to documentation, workflows and scripts.
  CLI/spec/query discovery and the native reader share the existing essay,
  diagram and evidence machinery. Existing Sagas need no migration. Older
  readers reject the new directory/role; upgrade them to read authored pages.

- **Format:** Whiteboards and diagrams can have **levels of abstraction**. Optional
  drawing `abstraction` metadata names ordered levels, gives elements inclusive
  level ranges, links summaries to the detail that `expands` them, and maps
  embedded frames' levels. Readers follow zoom through the levels by default
  (**Follow zoom**, toggled with L) or change level by hand with Option/Alt +
  scroll, `[` / `]` or the gauge's level marks; Home returns to the opening
  level. Existing drawings need no migration; older readers reject opted-in
  drawings, so upgrade them before authoring levels.
- **Format:** Deep boards are practical: diagram limits rise to 5,000 elements,
  a 10,000,000-unit canvas and much larger font, stroke, icon and arrowhead
  sizes. `whiteboard check` warns when a level zooms past what browsers place
  precisely (canvas extent ÷ 10,000). A new `scale` edit operation multiplies
  every length on a board to make room for deeper levels.
- **Format:** Graphic fragments accept gradients, patterns, clip paths, masks,
  markers, `defs`/`symbol`/`use`, `textPath`, self-contained filters, `rgb()`/`hsl()`
  colours and theme tokens. IDs and `url(#id)` references stay inside a fragment
  and are renamed per element; reference expansion is bounded.
- **Format:** Prototype nodes accept `viewport_width`, the CSS width their page
  lays out at, so embedded HTML stays legible on boards drawn at large sizes.
- `whiteboard describe` and `diagram describe` read a diagram as a compact
  **outline**: one entry per concept across levels, nested by containment, with
  notes, fields, pins and relationships, opening at the top level with what each
  concept hides. `--level`, `--inside` and `--view outline|full` drill in. This is
  far cheaper for agents than the SVG or the full listing.
- Authoring guidance for levels: design top-down at large scale, nest each
  level inside what it explains, keep one continuous narrative across levels,
  and add new structure rather than text at deeper levels.
- The whiteboard toolbar has a light/dark theme switch; the top-bar toggle shows
  the mode it switches to.

- **Quality:** Maintain project-wide cases under Overview → Quality and platform/runtime
  automated test banks under Automated testing. Entries classify implementations
  as unit/integration/E2E and link several platform implementations to the same case;
  author the bank’s output template (runner commands, scripts, JSON or lists).
  `quality exec` interpolates selected test metadata without a format override or
  CLI-added wrapper; `quality list --json` supplies diagnostics. Missing templates
  are explicit gaps, and older banks remain readable. Author reusable documentation,
  map suite or custom shell commands to canonical cases, and use `quality list`
  or `quality exec` to select from exact Git ranges, stories, criteria, reviews
  or all cases. `--ref COMMIT:PATH#L42` also selects from an exact source location;
  `story list --ref` exposes the same recorded stories and cases. Emission never runs tests. `quality coverage` separately counts
  definitions, current implemented explicitly classified E2E cases, and execution
  instruction availability, including uncovered and partially covered stories.
  Quality source and execution staleness stays explicit. Old Sagas need no
  migration; upgrade strict readers before authoring execution documents or
  project Quality/test-bank files. Legacy case-level classification stays readable
  but does not establish current bank E2E coverage. Use --bank/--platform for
  runner scope and per-platform coverage counts; iOS never implies Android.

- **Format:** Native `prototype` nodes in the shared diagram grammar pin registered
  prototypes by exact content digest. Technical Design whiteboards show lightweight
  portable previews, automatically run visible supported HTML in the canvas, and open the full
  annotated prototype page. Stale, retired, missing and provider sources stay
  disclosed. Existing boards need no migration; older readers need an upgrade to
  read boards using this element kind. Visible apps retain state during pan/zoom;
  optional Navigate canvas controls preserve sessions while routing board input.

### Changed

- Plain-text `whiteboard describe` now prints the outline; `--view full` restores
  the previous listing. JSON output keeps the full listing unless `--view outline`
  is given. Slide `diagram describe` keeps its paged element list unless the
  diagram has levels or an outline read is requested.
- Hovering a whiteboard element no longer shows its level membership; describe
  reports levels instead.

### Performance

- Strict JSON records are checked in one pass instead of walking decoder tokens,
  and pin auditing parses each record once, speeding up every command and page
  that reads records.
- The server reads whiteboards and the inventory through its Saga snapshot:
  each board is resolved and rendered once per snapshot. On a large Saga a
  repeat visit to a 441-element board drops from tens of seconds to about one,
  and `/technical` from ~11 s to under 2 s.
- Plan data-model pages reuse one validated Saga snapshot instead of reloading
  the Saga per request (about 8× less server CPU on a large Saga).

## [0.10.2] - 2026-11-28

### Changed

- The Plan sidebar places Walkthrough before the Tasks board, now titled **Work Plan**.

## [0.10.1] - 2026-11-28

### Changed

- Plan premises are titled **Assumptions** and expected consequences **Expectations**
  throughout the reader, CLI guidance and authoring docs; existing JSON fields
  and links stay compatible.
- Plan Tasks always remain visible, including across checkpoints and on individual
  Task pages. Checkpoint folding and its controls are removed; dependencies still
  highlight the path and checkpoints still hold later work.
- Plan guidance requires research, discovery and prototypes before the concrete
  Plan. Tasks are visible peers describing clear, actionable implementation work.

## [0.10.0] - 2026-11-28

### Changed

- AI guidance explicitly supports inspecting, editing and merging raw Saga data,
  using persisted schemas and validating and rendering the result. CLI-only
  authoring restrictions are removed from the shipped skills and help. Missing writers
  and partial checker coverage do not block authorized raw edits or merge resolution.

- **Format:** Plans collect human-supplied Initial and Outcome Assumptions, with drafting questions,
  affected Task links, evidence-backed assessments and replanning warnings.

- Plan Data Model entity source pins open their exact assessed definition and matching
  appearances in the overall ERD; source currency and unavailable baselines remain explicit.

- Plan Data Model uses the shared native whiteboard canvas with pan/zoom, section
  focus and field details. Authored diagram source and explicit change bindings
  connect the visual to before/after explanations in an inspector; older assessments
  retain their content and show when a whiteboard has not been authored.
- Top-level, Plan and Task help explicitly point to `plan guide` for authoring
  standards and `plan guide --plan ID` for structural omissions.
- Diagram guidance distinguishes relationship types through line styling and labels,
  and element roles through shapes, icons and outlines while retaining shared grouping.
- Plan authoring guidance calls for researched implementation Tasks, evidence-based
  walkthroughs, explicit assumptions linked to affected Tasks, and a manager agent
  that reviews contributions against the Plan's goal. `plan guide` also identifies
  missing Task essays, code references and walkthrough links, and unassessed data changes.
- Plans open on their overview essay, with Overview, Assumptions, Data Model, Tasks and
  Walkthrough in the sidebar. Task drawers and pages link back to every
  walkthrough slide that names them; repeated Task references count once per slide.
- The Tasks board highlights its User stories column with theme-aware green.
- **Format:** Plans optionally store an authored `data_model` relationship
  assessment with create/change/delete operations, before/after descriptions and
  rationale. `plan set --data-model-source FILE|-` publishes it and `query plan`
  returns it. Existing Plans stay readable without migration; strict older
  readers reject this field, so upgrade them before authoring assessments.

### Compatibility

- Existing Plans remain readable without migration. Upgrade readers before authoring
  the new optional `data_model` or `assumptions` fields: strict older readers reject
  them. `doctor --json` reports the supported capabilities. Existing prose assumptions
  are not promoted to human-supplied records automatically.

## [0.9.1] - 2026-11-22

### Changed

- **Format:** Native Plan checkpoints are integrated with Git-owned current
  records: expectations, explicit passes, held Task readiness, checkpoint reports,
  linked review context and widened review ranges. Earlier builds reject the new
  fields; `doctor` now reports checkpoint support. Reads never pass a gate.
- A complete authored `whiteboard publish` can resolve competing legacy values
  after their files are committed to Git. It publishes one current record,
  preserves exact pins and removes legacy storage; Git retains earlier values.

- **Format:** Git owns documentation revision history. Current record content
  and state are editable in place; legacy content graphs normalize on write
  after evidence pins are converted to exact content digests. Complete slides
  store one content value, and graph history selectors and reconciliation are
  removed. Stable identities, source commit pins, assets, actual review decisions,
  and evidence remain. Reads do not persist normalization; older readers must
  upgrade before reading the new current-record layouts. See
  [migration behavior](docs/git-owned-history.md).

### Added

- `plan set --title TEXT --objective TEXT` edits an open Plan's displayed scope,
  keeping the Plan and deck title consistent. Omitted fields and checkpoints
  remain unchanged; `--dry-run --json` previews the edit.
- `doctor [--json] [PATH]` reports the executing binary, SHA256, build metadata
  and separate phased Plan authoring/query, checkpoint and whole-Saga layout
  capabilities. With a Saga path it validates all record families without writes.
- Plan compatibility and pinned-build guidance, and a proposed support-access
  boundary separating operational log/metric reads, deployment triggers and
  approved temporary customer-data access; approval/revocation owners remain open.

- `query prototype` returns a prototype's HTML in byte-range pages, as recorded
  in the Saga or at its pinned commit, with its current digest, files, and annotations.
- `diagram describe` shows the record an Item names, so an agent reading a Plan
  slide can follow a node to its Task or story.

### Fixed

- Release-bundle validation fetches full Git history so the canonical Saga can
  resolve its historical definition pins. The v0.9.0 tag was not published.
- Reconciliation suggests current-content authoring commands instead of removed
  whiteboard parent/revision flags or slide-head reconciliation.
- `story revise` edits an already current story without normalizing unrelated
  legacy packages. Independent legacy conflicts remain untouched; strict
  requirements decoding and safe normalization for legacy targets are retained.
- Inline `slide:` images in Plan essays now resolve to the Plan's own visual
  routes. Previously the essay retained generic fragment URLs, causing broken
  images even though the Plan's visual endpoint worked.

- Downloadable example archives use a separately authored current-record Saga
  that validates and opens without a checkout. The full repository Saga retains
  its historical Git pins and remains available through a clone.

- Legacy wave fields in Plan/Task JSON explain the reader mismatch while
  retaining strict rejection and authored data. Unknown nested checkpoint fields
  and null checkpoints are rejected instead of discarding gate semantics.

## [0.8.0] - 2026-11-03

### Added

- `query plans`, `query plan`, and `query task` read Plans and Tasks like other
  records, including their full essays, which were only readable in the reader.

## [0.7.0] - 2026-11-02

### Added

- A Plan slide's nodes are interactive. A node whose Item names a Task or story
  highlights on hover and opens a slide-out of it, and a done Task's node shows a
  check. Author each node that represents work with such an Item; `plan guide` and
  the Plans reference now say so.
- A Task's code references open their pinned lines and note in the code drawer, from
  its page, the Tasks board, a slide's Task list, and a node's slide-out. A reference
  whose commit or file cannot be read says so. A Task's slide-out also shows its essay.
- **Format:** Plans and Tasks replace the work plan. A Plan is a body of work
  and how it can run in parallel: a slide deck and Tasks, in
  `___plans/<id>.plan/`, owned by no feature. Every Task must name a user story
  or unblock a Task that leads to one. Use `plan create`, `list`, `guide`,
  `add-phase`, `remove-phase`, `add-prototype`, `link-review`, and `deliver`; `task add`,
  `depend`, `set`, `done`, `remove`, and `list`; and `--plan` on `apply-slide`
  and `deck overview`. A phase's Tasks can run in parallel, so a Task depends only on earlier phases.
  The reader shows Plans beside Documentation and Review: each opens on its essay
  and deck, with Deck and Tasks in the header. Tasks is a whiteboard of the Tasks
  ending at their stories.
  See [writing a Plan](skills/change-saga/references/plans.md).
- **Format:** Whiteboard elements can pin exact code evidence and carry criterion, record
  and technical-definition links, using the same action strip and drawer as
  slide Items, including inventory code selections. `whiteboard publish --repo` authors exact commit/digest pins.
  Code changes mark the element stale in the reader, references, status, health
  and reconciliation; reassessment publishes a new board revision and preserves
  history. Current board evidence participates in living documented-code coverage.
- `whiteboard check` reports repository links in element notes as non-blocking
  warnings, encouraging pinned evidence instead of GitHub links in the info icon.
- A Roadmap feature can add stories to an existing feature without mixing
  planned work into it: `feature add --augments ID` or `feature set-plan
  --augments ID` (empty clears) records the feature it extends. The reviewer's
  Roadmap shows "→ extends" the target, and the target's page lists its
  Planned extensions. A link to a feature that no longer exists is reported as
  a dangling reference.
- `feature deliver --feature ID [--into ID] [--dry-run]` moves a Roadmap
  feature's stories, prototypes, test cases, citations, relations, and decks
  into the feature it augments with every URN unchanged, then deletes the
  Roadmap feature. It refuses when content it cannot place (design chapters,
  other report content) would be lost, listing it. It prints the
  Roadmap overview and the delivered stories, and marks the recipient's
  `overview_revision_pending`, which `status` and `check --covers health`
  report until `feature set-overview` revises the recipient's essay.
- **Format:** `plan.json` gains optional `augments` and
  `overview_revision_pending`; older Sagas load unchanged.

### Fixed

- A whiteboard element focused during a camera change gets its actions when the
  change ends. They could be lost for good if focus landed in that brief window;
  actions dismissed with Escape stay dismissed.
- `apply-slide` publishes a slide to a `--role ux` deck with no code evidence,
  as the format says it may. Code a UX Item does cite is still checked, and it
  still links a criterion.
- A `urn:change-saga:` link in an essay now opens that record's page in the
  reader, through a new `/records/<urn>` route. A record with no page here, or
  one in another Saga, answers not found rather than opening a wrong page.
- `visual-qa --deck` no longer crashes with a Playwright timeout on a UX deck. It
  opens the collapsed navigation heading a reader would open to reach the slide.

### Removed

- **Format:** the old work plan is gone: `plan add-wave`, `revise-wave`,
  `add-item`, `revise-item`, `add-dependency`, `add-contract`, `assign`,
  `progress`, and `record-merge`; queries `waves`, `work-items`, `work-events`,
  and `work-conflicts`; the `implements` relation type; the wave, work-item,
  dependency, and contract URN kinds; and readiness's transitive blocker paths.
  `query traceability` returns `tasks` in place of `work_items`, and readiness's
  plan coverage counts criteria whose story a Task names. A feature's
  `___workplan` directory is now an invalid reserved directory: move anything
  still useful into a Plan, then delete the directory (Git keeps it).

## [0.6.0] - 2026-10-29

### Added

- Records can be deleted outright: `story remove`, `persona remove`,
  `term remove`, `flag remove`, `citation remove`, `prototype remove`,
  `quality test-case remove`, and `feature remove --with-content`. A remove
  deletes the record and the records that only linked to it (relations and
  their repins, prototype annotations, quality policies, coverage exceptions,
  theme membership); Git keeps the history. Records with content of their own
  that referenced it are listed with the command that adjusts each, and
  `status` and `check --covers health` report them as dangling references
  until they are fixed. `--dry-run` previews the whole effect with a one-line
  summary of its size.
- Prototypes open on their own page in the reviewer, sandboxed, with their
  revisions, the annotations pinning them to criteria, and an "Open in new
  tab" link. The Prototypes sidebar rows now link to it.
- **Format:** `prototype add --path FILE` adds a prototype that is an HTML file committed
  in the project. Nothing is copied into the Saga; it points at the file as of
  a commit. The reviewer shows it as stale when the file changes, and
  `prototype update` records the new version. `prototype add-html` still
  copies an app into the Saga. Prototype revisions gain an optional `repo`
  source kind; upgrade readers before adopting it.
- **Format:** `add-deck --feature ID --role ux` creates a feature's UX flows deck. Its
  slides are not asked for code, and its `addresses` relations cover the
  criterion `ux` axis.
- **Format:** `feature archive --feature ID [--reason TEXT]` hides a feature that holds
  stories or other content without removing anything: it leaves the feature
  lists and adds no coverage gaps. `feature restore` brings it back. It is
  recorded as optional `archived` fields in the feature's `plan.json`.
- `setup-ci` prints guidance for no CI and no CODEOWNERS on Saga-only changes
  by default, with documentation checks and product, technical or quality
  review ownership available as separate opt-ins, including host limitations.

### Changed

- Feature guidance now frames built and planned capabilities around a clear user
  outcome and value that a product owner can explain to an unfamiliar audience,
  keeping implementation artifacts in design and technical documentation.
- Architecture authoring guidance now starts with code and boundary evidence,
  then a codebase map and question-led sections, scripted scratch publication,
  light/dark visual inspection and an independent factual review. Technology
  rationales distinguish decisions, provenance, inference and unknowns.
- Clarified whiteboard role defaults, complete custom styles, endpoint and glyph
  constraints, supporting Essay discovery, and managed reader shutdown.
- A term, flag, story, or onboarding Item that names a removed record no longer
  makes the Saga fail to load; it is reported as a dangling reference. Whether
  a link exists is still checked when a new revision is written.
- Each feature in the reviewer sidebar now lists Stories, Prototypes, UX, UI,
  Technical, then Quality as separate sections. Prototypes no longer sit
  inside Stories, and UX and UI no longer sit inside Design.
- **Format:** Optional `deleted` markers on slide revisions and retained deck
  manifests record removal without erasing transaction history. Existing
  documents and snapshot hashes need no migration. Upgrade readers before
  using removal; older strict readers reject the new markers.

### Fixed

- `remove-deck` and `remove-slide` now support slides published by `apply-slide`.
  Removal preserves revision history and assets, hides removed content, and
  reports dangling relations. `remove-slide --expected-snapshot` can guard
  against deleting a newer edit.

## [0.5.0] - 2026-10-16

### Added

- **Format:** Roadmap planning with canonical feature identities, shared labels
  and milestones, and independent grouping for built and planned features.
  Upgrade older readers before adopting the optional planning and classification
  records; existing features retain their built placement.
- **Format:** Essay presentation separates title, subtext, abstract, and body.
  Existing prose remains readable; upgrade strict readers before authoring the
  optional Essay metadata fields.

- Review slide outlines now show named sections with the same dividers as feature
  implementation decks. Use `add-slide --review ID --section LABEL` or
  `apply-slide` with `slide.section`; existing reviews need no migration.

- **Format:** Architecture is the fourth Technical Design whiteboard role, using
  the shared renderer, revision history and assignment commands. Existing
  three-role metadata remains valid; older readers must upgrade before reading
  metadata with the optional `architecture` key. Guidance covers codebase
  boundaries, design choices and a shared technology-stack reference.

- Visual storytelling guidance for first-time Saga authors: connected review
  narratives, named ownership sections, consistent semantic colors, concrete
  examples, and readable slide/whiteboard detail with visual calibration.
- **Format:** Optional test-step `criteria` and quality-evidence `steps` mappings
  reuse canonical criteria, stable steps, and revision-pinned evidence. Planned
  Roadmap cases need no code or execution record and gain evidence on the same
  identity. Quality coverage/readiness and the reader now describe definitions,
  never run outcomes. `query quality` exposes definitions and `query
  quality-history` retains immutable legacy runs; the run writer is deprecated
  but supported. Existing data needs no migration; older strict readers need an
  upgrade to read the new fields and use the corrected semantics.

- Compact deprecation badges and element markers with hover/focus previews,
  on-demand details in a narrow side panel, page discovery, and a searchable Saga-wide list. Whiteboard
  annotations no longer cover the canvas with expanded warning panels.

- Identity-preserving authoring operations: feature/theme rename, unused
  feature/theme/label/milestone removal, implementation deck and ordinary slide
  moves, and chapter/section/fragment reparenting, with dry-run and JSON output.
  Existing revision, rank, order, story-move and lifecycle commands remain the
  authoring paths for their entities. Complete-slide transaction histories move
  with their deck; moving an individual transaction slide is refused.
- **Format:** Optional `___whiteboards/.metadata.json` stores display names,
  archival and Technical Design role assignments independently of immutable
  board revisions. `whiteboard assign-role` reuses existing board identity and
  checks the observed role owner; rename/archive/restore preserve historical
  links. New readers retain legacy defaults when metadata is absent; older
  whiteboard readers reject the new file. Upgrade before adoption; no automatic
  migration or manifest version bump is required.
- Named whiteboards for technical design: independent documents with connected
  sections, readable overview narrative and focused detail. Data models,
  infrastructure topology and system design use the same shared diagram grammar.
  Reuses the diagram grammar, renderer, icons and annotation/source inspection UX
  from slides. Includes pan, zoom, fit, focus, crow's-foot associations and viewport
  culling. Source references support exact ERD and data-entity pins and ERD imports.
- **Format:** Optional `___whiteboards/<board-id>/revisions/<revision-id>.json`
  stores immutable, complete diagram snapshots for each named document.
  `whiteboard publish|get|describe|check --id ID` authors and inspects them;
  source revisions are pinned and adoption is explicit.
  Existing Sagas and ERD histories remain readable with current readers. Older
  readers reject the new reserved subtree: upgrade before publishing a whiteboard.
  No automatic migration or manifest/inventory version bump is required.
- **Format:** Acceptance criteria support optional authored titles and Markdown
  overviews in story revisions. CLI add/revise, editor, queries, and reading pages
  preserve them; changes require reassessing criterion and whole-story evidence.
  Existing Sagas need no migration. Upgrade strict readers before using the new
  fields, which older readers reject.

- **Format:** Optional shared Markdown data-model overview at
  `___overview/data-model.fragment`, authored with `overview set-data-model`.
  `query inventory` discovers its fragment target; existing fragment and history
  queries read it. Existing ERDs, their immutable revisions and SVGs are unchanged.
  New readers accept existing Sagas; older readers reject the newly adopted slot.
  No automatic migration or global/inventory format bump is required.

### Changed

- Quality requires positive, negative, and edge verification definitions by default,
  with explicit policy exceptions; execution results never determine coverage.
- Large Sagas defer hidden deck viewers and reuse navigation work for faster clicks.
- Absolute checkout path warnings are emitted only on Windows; portable Saga path
  validation remains enforced.

- Technical Design shows ERD, Infrastructure, Data flows, and Architecture role
  entries; assigning an existing board consolidates its navigation entry.
  Other active boards remain discoverable from the overview and named URLs.
- Named boards open at `/technical/whiteboards/<id>`. The whiteboard CLI uses
  `--id` for the document and `--focus` for an element; it has no kind selector.
- When the `data-model` whiteboard is present, `/technical/erd` opens that document
  by convention; its outline focuses sections within the board. Source histories
  remain available.
- Without a `data-model` whiteboard, Data model navigation gives independently named ERD
  documents equal standing and lists them before data entities. Multiple documents no longer choose an
  `application` or first ERD as primary; a single active document stays inline.

### Fixed

- Whiteboard opening and fit cameras follow toolbar wrapping, so returning to
  the authored start restores the same framing on different platforms.

- Evidence repair refuses ranges that converge onto duplicate references before
  writing, preserving all original evidence and explanation notes.

- Review annotation comment boxes open beside their marks and stay within the
  visible viewport as the slide or window resizes, instead of occupying a fixed corner.

## [0.4.0] - 2026-10-07

### Added

- `review test-plan --review ID` selects automated tests through changed code
  and affected user stories. It returns deduplicated cases, test-code locations,
  recorded commands, selection reasons, and explicit mapping/coverage gaps;
  `--json` supports automation. It never executes tests.

### Changed

- Sidebar navigation uses a grouped outline, compact numbered slides, and
  Documentation/Reviews tabs. Stories appear directly in feature navigation;
  Architecture sits under Technical. Theme tokens and stable links are preserved.
- `query overview` now returns a compact directory. Pass `--deck URN` to
  include one deck's full overview report; clients that read reports from the
  default response should select the relevant deck explicitly.
- Technical authoring and setup guidance connects shared responsibilities and
  data relationships to reusable inventory definitions, pins relevant slide
  Items, and checks declared uses before handoff.
- Agent guidance focuses on the current schema and required commands, removing
  legacy-format explanations and compatibility decision steps.

### Fixed

- Technical documentation guidance uses the current inventory schema for new
  authoring, removing the unnecessary format-choice prompt. ERDs are selected for explanatory value independently
  of the storage format.

- Overview, Front, Back, and reading controls sit below the slide instead of
  overlapping its title or diagram, including on narrow screens.
- Marked-place menu actions respond reliably to taps in Firefox.

## [0.3.1] - 2026-10-02

### Changed

- Info controls fade in on element hover or keyboard focus, while surprise
  controls stay visible. Touch readers retain direct access to both.

- Slide notes open from compact info controls instead of whole-element hover.
  Ordinary labels and descriptions no longer generate repetitive popovers;
  surprise details use adjacent warning controls without an overlapping panel.

### Added

- Browser line comments in review Item drawers and the Code Diff tab, with
  replies, resolve/reopen, deleted-side comments, and Shift-click line ranges.
  Comments bind to the displayed diff; stale submissions retain the draft, and
  an uncertain save blocks resubmission of that composer.

## [0.3.0] - 2026-09-30

- **Format:** Diagram sources support literal `code` elements for API and library
  usage examples, with a language label, optional line numbers and highlighted
  lines, measured in bundled Go Mono. Source is never executed; overflow is
  rejected without wrapping or shrinking. Existing diagram output is unchanged
  when no code element is present. Upgrade source readers before authoring this
  new kind: older CLI/source validators may reject it even on load. Standalone
  SVG readers can still display the published visual.
- Reviewer navigation calls feature decks **Technical** and the nested design
  section **Architecture**, preserving links and storage. Slides retain full
  opacity after pointer leave. Manual local **Viewed** markers show reading
  progress separately from decisions and persist per browser reader and address.
- Technical Overview links expand their owning feature and select its Overview
  in the sidebar, including on reload and browser history navigation.
- Feature-description guidance now creates or updates actual Product stories;
  technical decks reference those records instead of substituting story lists.

- **Format:** Decks can carry an authored Markdown `overview` with citations to
  existing slides/Items and reusable slide visuals; slides can carry `front`
  summary bullets. Stable identities, storage, and Item evidence are preserved.
  Missing overviews use an explicit generated directory and produce compatibility
  warnings. Broken/cross-deck references are errors; overview coverage never
  adds code coverage. `deck overview --file` authors reports and `--check` checks
  every-slide citation coverage. Front round-trips through transactions and query.
  No migration is needed for old decks. Tolerant older viewers ignore new fields;
  strict older readers/schemas must be upgraded before those fields are authored.

### Added

- `install-skill` now ships `change-saga-context` alongside the authoring
  skill. Agents consult existing Saga intent, architecture, and code links
  during everyday work; documentation updates stay near completion or follow
  an explicit request. Re-run skill installation to receive both skills.
- Slide authoring guidance distinguishes simple flash-card Fronts from in-depth
  Backs, using explicit grouping, consistent domain colors, labeled flows, and
  explanatory text to teach the system.

- `diagram describe` lists each Item's code references as `path:start-end`
  with the reference note, marking lines at a review's base `(old)`, in text
  and JSON (`code`, `code_references`, `code_more`). It lists up to eight per
  Item and counts the rest, naming the `query slide` that lists them all, so
  a reviewer or agent can open the code behind each sentence.
- `review list` marks a surprise whose callout has no code evidence of its
  own, and counts them; the JSON report gives each callout's `references`.
  It is only reported, never required.
- The skill's "Create a review" steps end with a sentence check before the
  Saga is committed: a fresh-context reader checks every takeaway,
  description, callout body, edge description, and note against the code it
  covers and the code the claim depends on, and flags what is false,
  overstated, or unverifiable. No command reads the prose, so this is the one
  check the tool cannot do.


- **Withdraw your decision from the review viewer.** Once you approve a
  slide, its Approve control becomes **Approved ✓** with an undo beside it,
  and your own row in the slide's decision panel offers **Withdraw
  approval** or **Withdraw request for changes**. Each appends a withdrawal
  record, as `change-saga review withdraw` does.
- **`review-` design tokens** colour every review decision state:
  `review-approved-`, `review-changes-`, `review-none-`, and
  `review-stale-` `bg` and `ink`. `change-saga theme check` holds each pair to
  WCAG AA, so a custom theme can restyle them and stay readable.


- `review comment --path PATH --line N [--end-line M] [--side new|old]` does
  comments on code lines from the CLI. Browser inline line-comment controls
  are not included in this release. Without `--target`, the comment goes under the
  first Item whose code holds the lines, or else on the review itself.
  `review list` reports each review's open line threads and whether they
  are outdated (JSON: `line_threads`, `open_line_threads`). The new `query
  review-threads` operation gives a reviewer agent every thread of a review
  with its comments and lines.
- A line thread follows its lines while they are unchanged, and says so if
  they moved. It becomes **outdated** once a later push changes them. An
  outdated thread stays at the line it was made on and shows the code it
  was made on. It is never moved onto different code.
- **Format:** a review comment may carry `code_line` (`commit`, `path`,
  `side`, `start`, `end`, `digest`), which is a code reference plus a diff
  side. A code-line thread on lines that no Item explains targets the
  review. Readers from 0.2.0 and earlier refuse a Saga that holds line
  comments, so upgrade them before using line comments.

### Changed

- The skill asks a callout to cite the code that decides the behavior it
  states, not just code nearby, and an edge description to claim only what
  its connected elements show.

### Fixed

- **Approving twice records one approval.** A bodiless decision that
  repeats your current one on that slide (same state, same head commit, same
  slide content) records nothing, in the viewer and in `change-saga review
  approve`/`request-changes`/`withdraw`, which say "nothing recorded" (and
  report `replayed: true` with `--json`). Withdrawing with no decision
  records nothing either. Existing records are never rewritten. The viewer
  also showed no change after a click, so reviewers clicked again. It now
  shows your decision as soon as the save returns.
- **Decision pills are readable in dark mode.** The review's decision chips,
  status badges, out-of-date markers, and Approve and Request changes
  controls painted white text on a light background in dark mode. They now
  read through the `review-` tokens in light, dark, and custom themes.
- The decision panel's **Withdraw decision** button could not submit
  without a note, because it shared the request-for-changes form's required
  field. Your own row's Withdraw button replaces it.

## [0.2.0] - 2026-09-28

Change Saga's first release built around its entry point: ask your coding
agent to **create a review for this PR**. It produces a slide deck that
explains the change's architecture and calls out its surprises, with every
changed line linked to the slide Item that explains it. The Saga can grow from
there into living documentation of the application. **Format:** Sagas are
format v5; v4 Sagas written by 0.1.x are not readable (see "Removed" below).

### Highlights

#### The Reviews page opens at once

- The Reviews page opens knowing which reviews have merged, so the first
  view already shows only the open ones. Each review's range, decisions,
  and coverage then load as its row comes into view, with a spinner while
  they do. A merged review set aside costs nothing until it is shown.
  Without JavaScript, `/reviews?details=all` renders everything at once.
- Reviews found merged are remembered across runs in a ledger under the
  user's cache directory (`CHANGE_SAGA_CACHE_DIR` moves it), never inside a
  Saga. A merge never comes undone, so as the base moves forward one
  ancestry check carries every known merge along, and only open reviews are
  asked about again. Deleting the ledger only makes the next read slower.
  The first read finds every unsettled review's landing commit in one
  `git log`, instead of one Git call per review.
- `review list` and `status` use the same ledger, so they agree with the
  Reviews page.
- A page that takes more than a moment to arrive shows a "Loading…"
  spinner under the top bar until it is swapped in, and marks the page busy
  for assistive technology. It waits 150ms before showing, so a quick page
  never flashes one.
- On this repository `/reviews` drops from about 1.1s to about 20ms, and a
  review's details take about 26ms.

#### Merged reviews are history

- A review whose change has merged now reads as merged even when nobody ran
  `repin --onto`. Git is checked whenever the review is read, and nothing is
  written to the Saga. The review's own `review.json` must be in its base
  (or origin's default branch). Then the commit on the base's first-parent
  line that brought it in, and the head the review follows, must show the
  change merged:
  - the head joined the base through a merge;
  - the landing merge names the review's pull request (`#N`) or, when it
    names no other pull request, its whole branch; this keeps a reused
    branch's earlier reviews merged;
  - the landing commit is a squash ending `(#N)`, even after the branch
    moved on; or
  - the head is outside the base, but merging it would change nothing.
  A merge recorded by `repin --onto` still wins. When Git can't tell,
  `state_source` is `unknown` and the review is shown as open. That covers
  a Saga in a companion repository, a base that doesn't resolve, and a pure
  fast-forward. A fast-forward looks exactly like a review committed to the
  base ahead of a branch with no commits yet.
- The Reviews page gives a merged review a Merged badge and lists it after
  the open reviews. It stays hidden until a filter matches it or the reader
  ticks "Show N merged", and the page skips its diff coverage (its own page
  still shows it). The sidebar lists only open reviews, then one "N merged"
  row. The review being compared, and the review being read, stay listed.
- `review list` says merged and hides merged reviews unless `--all` or
  `--review` names one. Its JSON gains `state` (`open` or `merged`),
  `state_source` (`recorded`, `detected`, or `unknown`), and `landed_in`,
  and still lists every review. Its `repair` array now skips reviews
  detected as merged, as it already skipped recorded ones. `status --json`
  `reviews`, and so `reconcile`'s open review decks, list only open reviews,
  so a detected-merged review drops out of both.
- A review with no slides yet opens to its title and the `apply-slide`
  command that publishes the first one, instead of failing with a 500.

#### Review the big change, not every branch

- The skill, `help`, `init`, `review create -h`, and README say a review deck
  is for the change a person reviews as a whole. When an integration branch
  gathers many workspaces' or agents' work, only its pull request gets a
  review, not each child branch merging into it. That review does the deck,
  coverage, and reconciling for all of their work at once: deferred, not
  skipped. A small PR a reviewer reads line by line needs no deck unless the
  team asks for one.
- The README's CI example now gates what matters for every pull request into
  `main`: the documentation stays current (`check --covers health`). Pull
  requests are reviewed on GitHub as usual; requiring a review deck is an
  opt-in step on top. This repository's CI drops its review-deck gate the same
  way.

#### Slides on design tokens

- Generated slides follow the reviewer's light and dark mode, including its
  manual toggle, and a theme: default styles, the board palette, the default
  canvas, markers, and text on tabs and pins read `diagram-` tokens, and a
  standalone SVG declares their dark values under `prefers-color-scheme`.
- A diagram style colour or background may name any colour token as `@name`,
  such as `@diagram-primary-fill` or `@accent`; hex colours stay as authored.
- The renderer is now `change-saga-diagram/2`: `diagram check` reports older
  generated slides as stale, and `diagram edit` with `[]` re-renders one.
- Hand-authored slides with fixed colours sit on a light paper card in dark
  mode; `visual-qa` renders every surface in light and dark.

#### Saga work happens at PR time

- The skill, `help`, `init`, and README say when to do Saga work: when a pull
  request is created or updated, not at the end of every coding session or
  commit. Creating or refreshing the review deck, covering lines, reconciling,
  and repinning happen together then, or whenever the user asks directly.

#### Hover notes, connectors, board elements, and reveal on diagrams

- **Notes:** any diagram element may carry a `note`: Markdown limited to
  bold, italics, inline code, lists, and http/https/mailto links, at most
  1,000 characters. Readers see it in a popover on hover, keyboard focus, or
  tap, in review and implementation decks; the SVG carries it as `<desc>`, and
  `diagram describe` prints it so an agent reads it without hovering. A
  review Item's popover also shows its label and description, and a callout
  is a warning badge at its element's bottom-left.
- **Connectors:** `head` and a new `tail` take arrow, open, triangle, diamond,
  circle, dot, and bar terminators plus ERD crow's-foot cardinalities
  (`one`, `only-one`, `zero-or-one`, `many`, `one-or-many`, `zero-or-many`);
  `head_label`/`tail_label` add end labels; `curve: smooth` and
  `line: dashed|dotted` restyle the line.
- **Board elements:** sections (`shape: section` groups with a title tab),
  stickies, and annotations (`bubble`, numbered `pin`, `highlight`, and
  `bracket`), coloured from a fixed palette.
- **Reveal:** `reveal: "fade"` fades a slide's elements in by reading order or
  per-element `step`, replayed whenever the slide becomes active and off under
  reduced motion.
- All are opt-in: diagrams that use none of them render byte-identically.

#### Diagram shapes, ERD entities, and every Lucide icon

- Diagram nodes gain `triangle`, `hexagon`, `parallelogram`, `document`,
  `cloud`, `actor`, `queue`, `circle`, and `star`. Each centers its icon,
  label, and detail inside the outline and still refuses text that does not
  fit.
- An `entity` node draws an ERD table from its `fields` (name, type, and a
  `pk`/`fk` key marker), and an edge may name the field it ends on with
  `from_field`/`to_field`. `diagram describe` reads
  `fields: id uuid pk, customer_id uuid fk` and
  `orders.customer_id -> customers.id`, and omits purely geometric shapes.
- The full Lucide set (1,856 icons) is bundled at the same pinned revision,
  about 0.6 MB of the binary; `diagram icons --query` also matches what an
  icon depicts, so `--query storage` finds `lucide:database`.
- Diagrams that use none of these render byte-identically.

#### Surprises called out in review decks

- A review slide's `callout` Items are its surprises: what a reviewer would
  expect, what the change does instead, why, and the consequence. The review
  viewer shows them in a collapsible Surprises panel on each slide and in the
  element's panel, labelled Surprise and linked to the element they are
  about.
- `review list` names each slide's surprises and counts them per review; its
  JSON carries them per slide as `callouts`. The count is reported, never
  required.
- The skill's "create a review" fast path makes calling out surprises its own
  step, and the review slide example includes one.

#### Large reviews open instantly

- A review page no longer renders its Items' diffs. An Item's code is fetched
  when a reviewer opens it (`GET /reviews/{id}/item-diffs?target=`), a page
  of about 25 references or 1,500 diff lines at a time with "Show more".
  One diff shows at most 400 lines; the Code Diff tab shows the whole file.
- A reference's diff shows its lines with three lines of context instead of
  the whole hunk, so a reference into a newly added file shows that part of
  the file, not all of it.
- A 53,743-line pull request's review page went from 288 MB (timing out) to
  228 KB; its largest Item opens in under half a second.

#### Cheap, judged repair of stale evidence

- Stale references come with a proposed range: the pinned start and end mapped
  through the diff hunks, widened over lines inserted inside (flagged
  `widened` whenever it takes in lines the range did not have), with the
  small diff inside the range and the nearest hunk on each side. Nothing is
  proposed for a deleted file, a binary file, a range rewritten together with
  code outside it, or one whose only surviving lines are braces, blank, or
  punctuation. `references
  --stale`, `reconcile`, `status --against`, `review list`, and
  `review refresh-coverage` show it.
- `repin --accept-proposed` accepts proposals explicitly, per reference
  (`--record FILE [--reference N]`) or in bulk (`--target`, `--review`,
  `--all`), keeping each note, owner, record, and side. It refuses a reference
  with no proposal, and works on `apply-slide` slides through one
  complete-slide update. `apply-slide --print-current SLIDE` prints a managed
  slide's complete current request.
- `review refresh-coverage --review ID` keeps a review deck current as a pull
  request iterates: it re-pins moved references and whole-file references whose
  file event persists, keeping each reference's side, and reports stale
  references with proposals for judgment. New lines are reported uncovered
  with the one Item covering their file as the proposed owner; only
  `--accept-proposed [--path P] [--note TEXT]` gives them to it, under a
  neutral "added in <head>" note by default.
- `reconcile` leads with "Your change made N references stale", one line each
  with owner and old -> proposed range; pre-existing debt is a count (`--all`
  lists its tasks) and documentation gaps, re-reads, and user choices print
  one line each. JSON adds a leading `summary` and per-reference `proposal`;
  `--json --summary` emits only the summary. `status --against` (JSON
  `stale_by_change`), `review list` (JSON `repair`), and `review create`
  (JSON `stale_by_change`) say the same. Existing fields are unchanged.
- `check --covers review` for a rewritten review now says to pin it with
  `review follow`, matching `status`, instead of "create one".

#### Create a review for this PR first

- Creating a review for a pull request or branch is the headline entry point.
  `init`, top-level help, the README, and the skill lead with it: `review
  create`, slides that explain the architecture, `cover --changed-lines`, and
  `review list` / `check --covers review`. A Saga of reviews alone is complete;
  personas, stories, features, and living documentation are documented as the
  way to grow it, never pitched or required.
- `status` answers first with the review deck's coverage of the change, and asks
  for a review when there is none. A Saga that holds only reviews is reported
  review first, without its documentation areas, changed-source actions, or
  growth suggestions; `status --full` gives the full report. `status --json`
  always carries every area, plus `.coverage.areas.review`, `.change_reviews`,
  and `.documentation`. A Saga with living documentation keeps the full
  report. Exit codes are unchanged.
- `check --covers review` asks whether the pull request's review deck explains
  every changed line (exit 0) or not (exit 3); a change with no review is
  uncovered. Comparing, the review area is measured over the comparison's own
  changed lines, so a stacked pull request's review (which covers only its own
  range) never reports the whole change complete. Reviews are matched by the
  branch they follow, also in a CI checkout without local branches or on
  GitHub's pull request merge commit, and also when their base branch was
  deleted; a review that follows HEAD is not taken for a later change once its
  evidence has landed. A fork's pull request, whose branch is absent from the
  base repository, is matched through its evidence in the change, and a review
  that follows HEAD whose evidence was rewritten (amend, rebase, squash) gets a
  `review follow` suggestion instead of a duplicate review.
- Every comparison with changed lines and no matching review gets a
  non-blocking "create a review" next action, in any Saga.
- README: "Use it in CI", an opt-in GitHub Actions gate with `check --covers
  review`. This repository's CI runs that gate on its own pull requests.
- `review create` no longer needs `--id` or `--base`: it records the
  checked-out branch as the ref the review follows, reads that branch's pull
  request through `gh` when installed and origin is on GitHub, else uses
  origin's default branch (preferring `origin/<branch>`) and names the review
  after the branch (`pr-N` with `--pr`). Explicit flags still win;
  `CHANGE_SAGA_NO_GH=1` skips `gh`. `--json` reports what was worked out.
- `review follow --review ID --head REF` pins an existing review to its
  branch.
- `query children` navigates reviews (review, deck, slides, Items), an unknown
  `cover` target lists the open reviews' slides and Items, and `review list`
  names each stale reference's evidence record for `replace-coverage`.
- `setup-initial-saga` grows a Saga that holds only reviews without
  `--overhaul`, and with no Saga suggests a review first.
- Review decks are authored like implementation decks: `apply-slide --review
  ID` (or `"review"` in the request) publishes a complete review slide from a
  diagram source or visual through the same transaction, stored under the
  review's `deck/`. Review Items carry no evidence or criterion links; `cover
  --changed-lines` covers them after publishing, and that coverage stays with
  them across revisions and diagram edits, in `review list`, `status`, and
  `check --covers review`. A revision that drops a covered Item is refused.
  `diagram describe|get|edit|check`, `visual-qa --review ID`, and `query
  slide` read review slides by URN or `--review`. `review create`, `init`,
  help, the README, and the skill now lead with `apply-slide --review` and a
  diagram source instead of hand-written SVG.

#### `change.saga`, one Saga per repository

- `change-saga init` with no path creates `change.saga` in the `--repo`
  directory, the current directory by default. A Saga named `change.saga` takes its default id and title from the
  repository's origin remote (without `.git`), or from the checkout's top-level
  directory when there is no origin, so its id is the repository's name rather
  than `change`. Explicitly named Sagas and `--id`/`--title` are unchanged.
- One Saga per repository, `change.saga` at its root, is the recommended idiom
  in help, `init`, `setup-initial-saga`, the skill, and the docs; a monorepo
  documents each app as features of its one Saga. It is not enforced: when the
  repository already has a Saga, `init` still creates the new one and only
  prints a note naming the existing one. Validation, `status`, and `check` are
  unchanged.
- This repository's own Saga is now `change.saga`, formerly `app.saga`. The
  downloadable `change-saga-example.saga.zip` expands to `change.saga`.
- A Saga renamed with `git mv` (for example `app.saga` to `change.saga`) keeps
  its past. Record history, comparison commit reasons, comparisons, saved
  views (`--view`, technical newness), sync-cursor history, and `preintegrate`
  read the Saga where it was at each commit; a record is still introduced where
  it was, and a move that left it unchanged is not one of its changes. A move
  is the same Saga only when the manifest `id` is unchanged and most files
  arrive byte for byte; otherwise, and before the Saga's first commit, an
  unrelated Saga that once had its name, or was replaced in the same commit, is
  never read as its past.

#### Technical inventory format 2 (proposed and implemented design)

- **Format:** Add inventory format 2, adopted only by an explicit
  `change-saga inventory adopt-format --format 2`, which writes
  `___inventory/format.json`. It adds explicit `proposed`/`implemented` intent on
  Component, System and data-entity revisions (proposed revisions name an
  implemented `baseline` revision or `none`; implemented revisions name a
  `delivery` repository and full commit), stable evidence `id`s unique per
  revision, data entities (`___inventory/data-entities/`: curated fields and key
  roles, holding Component pins, owned association/production relationships
  with independent intent), authored ERDs and overlays (`erds/`, `erd-overlays/`:
  offline SVG, directory, element bindings, overlay pins and removals), and
  Item `documentation_view` and `selections`. The Saga manifest and all record
  `version` fields stay 5.
  - *Older reader, newer Saga:* the marker, new directories and Item fields are
    rejected, so an older change-saga refuses the inventory or the Saga instead
    of dropping content. Upgrade readers before adopting.
  - *Newer reader, older Saga:* unchanged. Legacy revisions read as
    `unspecified` intent and their evidence has no IDs; nothing is rewritten.
  - *Migration:* none automatic. After adoption, new Component/System revisions
    must state intent; historical records stay as committed.
- Implementation assertions are validated at the delivery commit through the
  technical policy: original bytes and delivery currency for the entity and
  every implemented edge, and exact endpoint intent without cascading
  promotion. Any refusal writes nothing.

#### Component and System inventory

- **Format:** Add opt-in v5 Component/System identities, immutable definition
  revisions and lifecycle events, pinned Component interactions, exact scoped
  code, and optional pinned Item `documentation` links. Existing Saga formats
  remain readable; older readers require an upgrade to read the extension.
- Add public authoring, paged inventory queries, reference validation, and lazy
  in-slide canonical explanations with local code and preserved slide context.

### Changed

- **A Saga documents an application.** It holds application-level material
  (overview, personas, design system, onboarding deck, feature flags) and
  durable features, each carrying prototypes, stories and acceptance criteria,
  design, test cases, and an implementation deck. Stories keep their identity
  when they move between features. `init` creates an application Saga.
- **Evidence references code at a commit instead of storing diffs.** A
  reference follows its code: it is remapped when later commits only move the
  lines and goes stale, with a reason, when the lines change. Merged Sagas keep
  resolving their evidence, and `repin` re-pins references when a change lands,
  recording the branch's commit messages.
- **A Saga is observed or compared, never configured with a comparison.**
  `saga.json` holds only identity and repository. Commands observe the head, or
  compare with `--against REV [--head REV]` from the merge-base as a pull
  request does, reporting what the change revised, what it affected (including
  through persona → story → design → code), and the code grouped by the records
  that explain it. Replaced records are paired, commit messages sit beside what
  they changed, and `query history` shows each record's history.
- **Review happens in pull-request reviews.** A review is a pull request's slide
  deck under `___reviews`; reviewers approve or request changes per slide, and a
  decision goes out of date when its slide or code changes. The documentation
  itself has no approvals or comments, and the tool never declares a review
  approved. Reviewers can mark up a slide with highlights, shapes, freehand
  drawing, and sticky notes; anchored discussion and every move, color change,
  undo, redo, or deletion remain append-only review records.
- **Adoption is incremental, and status reports instead of judging.** A first
  change is asked only to have its implementation explained. `status` reports
  six coverage areas (implementation, stories, personas, design, quality, and
  health) with every gap listed, suggests growth without demanding it, and
  exits 0 whenever it can report. `check --covers` answers whether named areas
  are covered. Commands default to the only feature, or create one from the
  branch.
- **A review deck must account for its change.** Every changed line in a
  review's range must be covered by its deck; coverage is reported per review,
  with the unexplained lines, and `cover` on a review Item uses the review's own
  range.
- **The overview is formal, and the project's vocabulary is documented.** The
  overview has a name, an elevator pitch, a description, and terms and
  vocabulary. A term links to its stories and the exact code that defines it;
  renaming that code makes the term stale, and a change that adds an enum value
  no term names suggests defining one.
- **The reviewer separates documentation from review in its header.** Each
  side's sidebar lists what that side is about: the Overview on both, then the
  Features on Documentation and the Reviews on Review. Review also holds the
  views that read a comparison (Code Diff, Coverage, Change). Neither section
  appears on the other side, so no destination is offered twice. Inside a
  feature the sidebar is still Product, Design, Quality, and Implementation,
  with Implementation the deck itself, open to its slides.
- **Features, stories, and acceptance criteria list their related reviews.**
  The list is derived from the diffs — a review is related when it changed
  lines inside the code that record explains — so it is never authored, never
  goes stale, and says on the page that it was derived.
- `status --json` reports readiness gates, per-criterion coverage on six axes,
  pin-derived staleness, changed-source accounting, and ordered next actions.
  `spec --json` publishes the matching command grammar.

### Fixed

- **A relation is stale only when what it points at changed.** Revising a story
  used to stale every relation to it, so adding a persona — changing no
  criterion any of them asserted — reported seven false gaps at once. A
  relation is now judged by the criterion's statement, or by the story's
  obligation: its title, statement, and acceptance criteria. Priority,
  personas, and citations do not stale it. The comparison is exact, so a typo
  fix still asks, because deciding which edits do not count is the reader's
  judgment to make. Pins that still hold are **carried forward, never silently
  re-affirmed**: `status` names both the revision somebody confirmed and the one
  it was carried to.
- **`status` no longer crashes on a stale quality-evidence record.** It built a
  command with a flag the grammar does not declare (`--diff` instead of
  `--code`) and panicked. Every next action's answer is now a runnable command,
  with a test that derives every stale record kind so the next such mismatch
  cannot reach a release.
- **Every judgment-call next action prints the command that answers it.** They
  used to ask a question and stop, leaving the reader to work out the grammar.
- **A heading landmark inherits the design that contains it.** `validate`
  recommends moving code evidence onto focused heading landmarks; doing so used
  to drop that code out of the story chain, so following the tool's own advice
  made its report worse. A landmark now reaches the stories its fragment's
  relations name, and a relation on the landmark itself still wins as the more
  precise statement. Decks, slides, and Items are unaffected, since `--scope
  descendants` is an author's explicit choice there.
- **A growth suggestion is asked once, and never for a record that exists.**
  Several uncovered places in one fragment produced one identical suggestion
  each, all printing the same command, which only the first run could satisfy.
  They are now one suggestion that relates every place. When the story it would
  capture is already written, the suggestion offers to relate the code to it
  instead of proposing a story that would collide.

### Added

- **Diagrams authored as source.** An `apply-slide` request may supply a
  structured `diagram` instead of an `asset`: an ordered list of explicitly
  positioned nodes, edges, text, framed groups, and allowlisted graphics with
  pinned Lucide icons. The CLI renders it deterministically to the slide's SVG
  and stores the source beside it, so selectors, digests, approvals, the
  reviewer, and visual QA work unchanged. `diagram edit` applies targeted
  operations at an exact snapshot, `diagram describe` reads any slide as
  compact text (or `--format json`) about an order of magnitude smaller than
  its SVG, `diagram get` returns one element, `diagram icons` lists icons, and
  `diagram check` reports SVGs that drifted from their source. Hand-authored
  SVG and HTML slides keep working unchanged.

- `query personas`, `query persona-references`, and `query term-references`
  provide exact current-record reads and bounded, provenance-bearing direct
  reference inspection. `query terms --limit` adds bounded enumeration while
  the unbounded legacy response remains compatible.
- **`relation repin`** records that a relation still holds after what it points
  at genuinely changed. Saying so used to cost `relation supersede` plus
  `relation add` under a new id, which retired a true relation and renamed it.
  A repin is an immutable record beside the relation; the relation keeps its
  id, its rationale, and the pins its author confirmed. Re-pinning a relation
  nothing has moved under is refused.
- `prototype`, `quality`, and `relation status` commands; test cases can verify
  acceptance criteria through pinned relations.
- `feature add`, `persona add|revise|set-state`, `flag add|revise|set-state`, and
  `story move`. Personas are optional; persona coverage is reported, never
  required.
- `references` reports each code reference's health, and `repin` re-pins
  references after a merge.
- `review create|list|approve|request-changes|withdraw|comment`, `sync` for a
  Saga in a companion repository, and `query layers` and `query history`.
- `check --covers AREA[,AREA...]`.
- `term add|revise|set-state`, `overview set-pitch|set-description`, `query
  terms`, and `review list --uncovered`.

### Removed

- Report-only, slide-only (`init --mode slides`), and report-with-decks as
  separate Saga modes, and the `upgrade` command.
- `saga-diff://` evidence URIs, `rebase-evidence`, and comparisons against the
  uncommitted working tree.
- Readiness gates and `status` exit codes that failed on gaps.
- The `compare` command (use `status --against`), `thread`, `reply`, the
  target-level `review` decisions, annotations and file-review marks on
  documentation, and the manifest's `source.base`, `source.head`, and `pr`. Earlier Sagas are not
  readable; no one depended on them.

## [0.1.1] - 2026-09-04

### Changed

- The README now introduces Change Saga concisely and uses the slide-native
  Saga and its video walkthrough as the canonical example.

### Fixed

- Slide thumbnails remain visible when hovered, and entering presentation mode
  closes and suppresses any linked-code drawer backdrop instead of allowing an
  opaque layer to cover the slide.

## [0.1.0] - 2026-09-04

### Added

- Slide-native v4 Sagas can be created explicitly with `init --mode slides`.
  Decks organize independently reviewable concerns, slides present one visual
  argument at a time, and semantic Items connect visible nodes, transitions,
  regions, risks, and callouts to exact diff evidence. The reviewer provides
  deck-grouped thumbnails, sequential navigation, fullscreen presentation, and
  a linked-code drawer that preserves the active slide.
- An opt-in living-documentation model for report Sagas adds sourced user
  stories and acceptance criteria, embedded or external prototypes, technical
  design fragments, and dependency-aware work plans. Work plans use waves to
  coordinate parallel workspaces and append progress, assignment, dependency,
  contract, conflict, and merge records without treating progress as delivery
  evidence.
- Structured CLI mutation and query operations cover living requirements,
  citations, revisions, relations, design, prototypes, work plans, readiness,
  and cross-Saga references. These capabilities remain optional for ordinary
  retrospective PR Sagas.
- Review decisions now identify a human or a distinct named AI reviewer,
  including the AI agent kind and model. Multiple human and AI decisions are
  retained as independent append-only records, so parallel review passes do
  not overwrite each other or imply that an AI approval is human approval.
- `rebase-evidence` safely rewrites evidence after a base branch moves only when
  the base-independent product diff is identical. It supports dry runs,
  preserves evidence intent, rolls immutable claims forward, and refuses
  changed product identity.
- The repository now includes a fully covered slide-native example Saga for the
  v4 implementation itself.

### Changed

- Agent and CLI guidance now distinguishes retrospective PR review from
  feature discovery, requirements, design, and parallel implementation
  planning. Slide authoring emphasizes reviewer mental models, tradeoffs,
  deviations, hidden coupling, and evidence-backed surprises instead of dense
  prose.
- Slide review decisions apply to the complete slide while Items remain the
  precise targets for evidence and discussion. Human and AI approval totals are
  visible separately on review surfaces.
- Prose citations and code-bearing visual Items now have the same completion
  rule: each concrete implementation statement needs a stable target with
  focused diff evidence. Requirements provenance remains separate from
  implementation evidence.

### Format

- **Format:** v4 is intentionally incompatible with report Sagas. Its on-disk
  hierarchy is `Saga → Deck → Slide → Item → evidence`, stored as compact flat
  records with deterministic target hashes and conservative filename/path
  budgets. Existing v2/v3 Sagas remain readable as reports and are never
  silently paginated or reinterpreted; moving content to v4 requires a semantic
  rewrite.

## [0.0.10] - 2026-08-29

### Added

- Review Activity now opens in a narrow slideout over the current saga or code
  context. The global Activity control shows the complete history, while
  chapter-directory comment counts open the same surface scoped to that review
  target. Individual comments and replies are visually separated within each
  thread so multi-reviewer conversations remain easy to follow.

### Fixed

- `change-saga open` now verifies that a remembered managed server can serve
  both its runtime endpoint and review page before reusing it. Unhealthy or
  half-started servers are stopped and replaced, and the browser opens only
  after the replacement is ready, preventing stale processes from leaving the
  reviewer spinning indefinitely.

## [0.0.9] - 2026-08-29

### Added

- The review app now follows the operating system's light or dark appearance
  by default and provides a persistent theme toggle for overriding it.
- Every reviewable section now carries its own approve, request-changes,
  comment, and annotation controls. Chapter review directories remain as a
  synchronized overview instead of being the only place to make decisions.

### Changed

- `change-saga open` now starts a managed background reviewer and returns by
  default; callers no longer need to know about `--detach`. Use
  `change-saga serve --open` for an intentionally foreground reviewer. Existing
  `open --detach` invocations remain accepted for compatibility.
- Code Diff and narrative-linked drawers now share one review surface that
  shows every changed hunk immediately while keeping bounded unchanged context
  collapsed behind GitHub-style expansion controls.
- Linked-code controls, drawer summaries, Code Diff, and Coverage now use one
  shared added/removed-count component with consistent green `+N` and red `−N`
  totals computed from the complete file diffs.
- Annotation tools stay bound to the section that opened them across view
  changes, and drawing plus comment composition update continuously while the
  reviewer works.

### Fixed

- Detached review servers now run in their own operating-system session or
  process group, so process runners that clean up a completed launcher's group
  no longer terminate the reviewer immediately after `change-saga open`
  returns.
- Section drawings and comments retain their intended review target, including
  annotations created after navigating between Saga and source views.

## [0.0.8] - 2026-08-25

### Added

- Opening a chapter now shows a sticky review directory listing everything
  inside it that needs a decision, with each item's state, comment count, and
  approve/request-changes controls in one place. The directory is styled as an
  accent-colored bar so it is not mistaken for chapter prose, and it carries a
  rotating chevron and a Show/Hide label so it is clear the panel collapses.
  It appears only on chapters, not on the overview.

### Changed

- A chapter no longer carries its own approve or request-changes decision;
  those decisions now belong to the explanations and sections inside it, which
  the chapter's review directory lists. Commenting on a chapter as a whole is
  unaffected: the comment control stays in the chapter heading.
- `change-saga cover --changed-lines` now emits one ranged diff URI per dense
  run of consecutive changed lines instead of one URI per line. Coalescing is
  restricted to line atoms that share a repository, base, head, path, and side
  and whose line numbers have no gap, so the emitted selectors address exactly
  the atoms the flag already selected: same coverage, same owners, same notes,
  same overlaps. File events are never coalesced. On a saga covering an entire
  codebase this replaced 529,599 single-line references with dense ranges.
  Because a dense range keeps matching when one line inside it stops being a
  changed line, stale detection for derived coverage is range-grained rather
  than line-grained. In practice a Saga's head identity is a digest of the whole
  product patch, so any edit that changes the diff already invalidates every
  reference in the comparison regardless of granularity.
- Manual `--lines` input is sorted, deduplicated, and coalesced into the same
  canonical dense ranges, so equivalent selector spellings cannot inflate an
  evidence record.
- Generated evidence filenames now identify their canonical selector set
  instead of the authoring timestamp. Unrelated selectors remain independent
  Git merge units; two branches that explain the same selectors differently
  write the same path and must reconcile the disagreement explicitly.
- Review-session selector construction now resolves coverage assignments
  through a direct identity index instead of scanning every selector owned by
  the target. Focused scale benchmarks measure up to a 60× improvement and
  guard linear growth. Atom URI lookup stores positions into the canonical atom
  slice rather than copying each atom into the map.
- `query overview` and `query children` now open aggregate-only sessions. Their
  responses are unchanged, but coverage uses contiguous atom-indexed state and
  sparse overlap storage, skips reparsing generated atom URIs, and does not
  retain ownership, atom-gap, fragment-content, or reverse-selector indexes
  that only focused queries consume. On the diagnosed 532,290-atom saga, the
  unmigrated overview falls from 1,049.7 seconds to 10.74 seconds; regenerating
  its evidence as dense ranges brings it to 3.80 seconds.
- Opening Code now builds a changed-file catalog from bounded Git metadata and
  reads the selected file with a path-scoped diff. Neither request constructs
  the all-files atom set or coverage ownership graph, while exact comparison
  identities, rename paths, comments, and disk-backed file-review state remain
  intact.
- Narrative linked-code controls now resolve one target's authored evidence and
  named source files on demand. Opening a contextual drawer or one of its files
  no longer builds the all-target coverage snapshot, so Saga-to-Code navigation
  remains available on pathological whole-codebase Sagas.
- The Code Diff “Explained by” panel now loads every explanation or marked place
  that cites the selected file. Its compact reverse evidence index is built
  independently from the file diff and reused across file navigation, keeping
  the diff responsive without constructing the global coverage snapshot.
- Dwelling over or focusing an explanation now prefetches its linked-code
  summary before its marked places, through a two-request speculative queue.
  Leaving cancels queued and in-flight speculation, clicks promote work to
  interactive priority, and each completed summary immediately fills the diff
  counts on its heading, marked-place menu, SVG hotspot, and citation controls.
  Summaries remain in a bounded session cache, while full file diff bodies stay
  click-only.
- Coverage now fills itself in continuously after it opens. Code → Saga lists
  changed files first and Saga → Code lists explanations first; opening one
  then loads its ownership ranges and linked files as needed, while source diff
  contents remain deferred until their file is opened.
- The README and authoring skill now set the expectation that a generated Saga
  is a first draft requiring a separate clarity pass, with concise prompting
  guidance and an optional pointer to external agent-style guidance.
- GitHub now accepts blank issues and offers a minimal general feedback form
  that asks only for the feedback, coding assistant, and exact model/provider.

## [0.0.7] - 2026-08-22

### Added

- Deterministic server and browser performance budgets now guard large-Saga
  payload size, DOM size, diff-row count, and on-demand request behavior.
- Large-Saga benchmarks exercise a fully covered comparison instead of a
  coverage-free approximation, while wall-clock and allocation measurements
  remain diagnostic to avoid flaky CI thresholds.

### Changed

- Coverage files and linked-code drawers now fetch diff bodies only when a
  reviewer opens them. A representative 38,209-atom Saga drops from roughly
  115 MB to 3 MB of initial HTML and from 2.5 million to about 30,000 DOM
  elements without changing chapter links or review workflows.
- The server reuses a review snapshot while both the Saga tree and resolved Git
  comparison remain unchanged. Working-tree comparisons are never cached, and
  review mutations invalidate the snapshot.
- Diff rows carry one canonical diff URI, and authored file notes are matched
  against changed lines grouped by kind and path instead of scanning every note
  against every line.

## [0.0.6] - 2026-08-21

### Added

- `change-saga compare` projects a PR's Git range or another Saga's source
  comparison onto a maintained codebase Saga. Its diff-only impact report names
  directly intersected targets, nearby additive work, ownerless changes,
  content paths, and evidence files without comparing authored prose or media.
- Browser coverage now proves that an SVG landmark linked only to a file
  lifecycle event can still expand the complete source patch in place.

### Changed

- Linked-code files load their complete diff lazily and highlight the exact
  evidence owned by the selected narrative element. Event-only mappings no
  longer strand reviewers on a metadata row with no source code.

## [0.0.5] - 2026-08-21

### Added

- SVG element landmarks now infer their on-canvas interaction area from the
  rendered element bounds. Nodes, groups, paths, lines, and graph edges link to
  their exact code with `--element-id` alone; `--hotspot` remains an explicit
  geometry override.
- The browser E2E fixture now proves that both an SVG node and an SVG edge can
  reveal and open their independently mapped code.

### Changed

- The authoring skill now requires an explicit addressability pass: concrete
  implementation claims in prose use focused footnote citations or deliberate
  heading landmarks, while code-bearing SVG nodes, edges, transitions, and
  states own focused element landmarks. Complete atom coverage no longer serves
  as a reason to omit those narrower links.
- `install-skill`, the format reference, the public specification, and README
  carry the same granular citation and visual-mapping guidance.
- HTML landmarks may use explicit hotspot geometry for on-canvas controls.

### Fixed

- Validation warns when Markdown owns evidence only at fragment scope without
  any evidence-bearing text or heading landmark, when mapped HTML elements lack
  a hotspot, or when an SVG cannot infer element geometry because it lacks a
  usable `viewBox`.

## [0.0.4] - 2026-08-21

### Changed

- A comment drawn onto an explanation — a rectangle, a freehand mark, a
  highlight, or a sticky note — now renders as a compact bubble on the mark
  itself instead of in the list under the explanation. Hovering or focusing
  either the mark or its bubble reveals the thread, replies and resolution work
  as before, and comments on a whole explanation, section, chapter, or diff line
  keep exactly the placement they had.
- Attachment pickers in the comment, suggestion, and reply forms now carry an
  accessible name.
- Query schemas now expose `pagination.counted_path`, identifying the response
  collection described by `page.total` and `page.returned`. This disambiguates
  multi-collection responses such as `fragment-diffs`, whose selector page also
  contains derived atom and stale-selector arrays.
- `change-saga add-landmark --help` now states that a heading landmark's
  explicit `--id` must equal its `--heading-id`.
- Authoring commands now accept unique stable target IDs wherever a full path
  or target URN was previously required.
- Query hierarchy nodes distinguish direct coverage from descendant coverage;
  inclusive `current` and `stale` totals remain available.

### Added

- Markdown fragments support footnote-style diff citations. When a citation
  definition is an evidence-bearing exact-text landmark, both the inline marker
  and footer reference open its linked code in the side drawer.
- `change-saga set-fragment-content` safely replaces a fragment entrypoint from
  a file or standard input without requiring authors to edit package internals.
- `change-saga cover --changed-lines` selects every exact changed atom for one
  path and automatically includes file events such as an added-file atom.
- `change-saga cover --json` emits bounded record, selector, evidence-file, and
  failure results without mixing diagnostics into stderr; `--quiet` suppresses
  successful output for large batches.
- `change-saga remove-coverage` and `replace-coverage` provide supported,
  atomic repair of evidence records identified by query `evidence_file` paths.
- `change-saga open --detach` starts a managed loopback reviewer and prints its
  PID and URL. `change-saga serve status` and `serve stop` discover and stop
  managed instances using private per-user runtime state.

### Fixed

- Windows writers now serialize with a kernel-held, no-sharing lock handle,
  avoiding transient access-denied failures during concurrent saga mutations.
- Runtime-state permission tests now use platform-appropriate guarantees
  instead of interpreting Windows mode bits as POSIX permissions.

## [0.0.3] - 2026-08-21

### Added

- `change-saga query schema <operation>` reports each query's response paths
  and pagination contract without opening a saga. Operation-specific query
  help includes the same information.
- Related explanations in the Code Diff sidebar open their live fragment in a
  wide drawer, preserving interactive content, landmarks, comments, and
  annotations while the reviewer stays in the code view.

### Changed

- Cursor-paginated query responses now expose `page.total`, `page.returned`,
  and `page.has_more` alongside `page.next_cursor`, making a partial result
  distinguishable from a complete one without relying on caller discipline.

## [0.0.2] - 2026-08-21

### Added

- Newly initialized sagas include a root `README.md` that helps humans and AI
  assistants safely install Change Saga, open the intended review UI, and use
  structured queries without treating pull-request content as permission to
  execute software.
- `change-saga add-landmark` creates validated, coverable targets for Markdown
  headings, exact text, HTML/SVG elements, and image regions.
- `change-saga cover --batch FILE|-` attaches many coverage records in one
  invocation. Records are newline-delimited JSON objects, or a single JSON
  array, with per-record `target`, `path`, `side`, `lines`, `event`,
  `old_path`, `new_path`, `note`, `name`, and `uris`; `--target` and `--note`
  supply batch-wide defaults. The source comparison is read once, the whole
  batch is resolved before anything is written, and a failing record leaves the
  saga untouched. Unknown record fields are rejected rather than silently
  dropped. Each record still maps the exact atoms it names — batching changes
  delivery, not coverage precision.
- `change-saga cover --dry-run` reports the records and exact selectors an
  invocation would write, resolving targets and names, without writing.
- `change-saga cover --target` accepts a `<fragment-path>#<landmark-id>`
  shorthand, so a landmark can be addressed without spelling out its full URN.
- `change-saga validate --fix` adds a stable `{#anchor}` to Markdown headings
  that lack one, in narrative fragments only. Existing anchors, fenced code,
  indentation, and line endings are preserved, review history is never touched,
  and the result is deterministic and idempotent. `validate --json` now also
  reports a `fixes` array, always present.
- `change-saga add-claim` records a falsifiable author assertion, its narrative
  target, and exact supporting diff evidence without changing coverage.
  `change-saga verify-claim` appends an independent `unverified`, `verified`,
  `failed`, or `inconclusive` result with a reproducible method.
- The query API adds `mappings`, `claims`, and `verifications`. Mapping results
  rank broad, stale, or thinly justified evidence for scrutiny; claim results
  resolve evidence against current atoms and prove whether it is mapped to the
  asserted target; verification results retain Git-derived attribution.
- Landmark records accept semantic descriptions, and fragment queries return a
  non-visual landmark outline alongside the original media.

### Changed

- New overview and text fragments start empty instead of exposing authoring
  instructions as reviewer-facing content. Validation identifies legacy
  scaffolds and warns about visuals without landmarks or linked code.
- **Contract:** `change-saga status --json` always emits its collections, and
  never as `null`. A complete saga reports `"uncovered": []`, and `overlaps`,
  `orphans`, `targets`, `saga_changes`, and `schema_issues` are likewise always
  present. Diff atoms always carry `content`, including for an empty changed
  line, so a consumer can read it without first testing for the key.
- `change-saga install-skill` now instructs agents to read an existing saga
  through the versioned `change-saga query` API and names every operation with
  its purpose and usage. The operation list is generated from the CLI's own
  dispatch table, so it cannot drift from the shipped commands.
- Human-readable status now says `ALL ATOMS MAPPED` rather than `COMPLETE`, and
  structured coverage reports declare `mapping_only` scope. Mapping detects
  omissions; it is not presented as correctness or explanation quality.

### Fixed

- Markdown fragments now use a safe CommonMark/GFM renderer, including tables,
  nested and ordered lists, emphasis, links, task lists, and inline code while
  retaining stable Change Saga permalinks.
- `change-saga open -h` described `serve`, a command the user did not type and
  whose `--open` default differs. Every command's `-h` now leads with its own
  usage line, and a flagless command such as `install-skill` explains what it
  does instead of printing an empty banner.
- A generated coverage record name was slugged as a whole and truncated to 60
  characters, which discarded the uniquifying event ID for any realistic path
  and made repeated coverage of one file collide. Generated names now keep the
  uniquifier intact and are uniquified deterministically when a name is already
  taken.
- Reusing an explicit `--name`, including two long names that truncate to the
  same file, now fails with an error naming the stored file instead of a raw
  link error. Two batch records that resolve to the same name are reported
  before anything is written.
- An unresolvable `--target` now names the known targets and points at
  `change-saga query children`, instead of failing without a way forward. An
  unknown landmark lists the landmarks its fragment declares, or says where to
  create one.

## [0.0.1] - 2026-08-21

The first public release of Change Saga. The v2 format and CLI are experimental;
there is no compatibility promise before 1.0.

- A `change-saga` CLI covering `init`, `add-chapter`, `add-section`,
  `add-fragment`, `cover`, `thread`, `reply`, `review`, `validate`, `status`,
  structured read-only `query`, `serve`/`open`, `install-skill`, and `spec`.
- The v2 on-disk format specified in [SPEC.md](SPEC.md) with JSON Schemas in
  [`schema/`](schema).
- A local, loopback-only reviewer with Saga, Code Diff, and Manifest surfaces.
- Release automation for six platform archives, with a checksum manifest and
  build-provenance attestations on published releases. macOS Developer ID
  signing and Apple notarization are optional, separately configured steps.

### Added

- A transport-independent read application layer and deterministic
  `change-saga query` JSON commands for overview, hierarchy, bounded fragment
  content, bidirectional diff ownership, reviews, and coverage gaps. Queries
  use stable errors and cursors, accept separate saga/source repositories, and
  never start the server or mutate either repository.

### Changed

- **Format:** v2 repository identities containing URL userinfo are rejected.
  Rewrite values such as `ssh://git@host/path` as `ssh://host/path`; generated
  diff identities already use the credential-free form.
- **Format:** empty `___diffs/*.json` evidence records are invalid, matching the
  existing schema requirement that each evidence file select at least one diff.
- Fragment entrypoints now use one portable slash-path grammar on every OS and
  reject traversal, reserved metadata paths, control characters, and ambiguous
  backslashes.

### Fixed

- Authoring and review mutations publish complete entities atomically, refuse
  structurally invalid sagas, and serialize concurrent writers.
- Append-only review state has deterministic timestamp-and-ID ordering, and
  structural entity symlinks can no longer hide authored or review content.
- Diff and review identities are checked against the saga's declared source
  repository before any record is written.
- The local reviewer now enforces per-process mutation tokens, same-origin and
  bound-host requests, bounded uploads, and strict loopback-only serving.
- Workspace tabs, linked-code focus management, diff interactions, and color
  contrast now pass the serious/critical real-browser accessibility gate.
- Release archives carry fixed member permissions (`0755` binary, `0644`
  documents) instead of inheriting the umask of the machine that built them.
- Release packaging stages archives, checksum sidecars, and standalone wrappers
  before replacement, preserving the previous usable output when preparation
  fails.

<!--
Maintainers: when cutting a release, rename this section to

## [X.Y.Z] - YYYY-MM-DD

start a fresh `## [Unreleased]` above it, and add the link definitions at the
bottom. Group entries under Added / Changed / Deprecated / Removed / Fixed /
Security, and mark anything that changes the on-disk format as **Format**.
-->

[Unreleased]: https://github.com/trevordilley/change-saga/compare/v0.12.1...HEAD
[0.12.1]: https://github.com/trevordilley/change-saga/compare/v0.12.0...v0.12.1
[0.12.0]: https://github.com/trevordilley/change-saga/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/trevordilley/change-saga/compare/v0.10.2...v0.11.0
[0.10.2]: https://github.com/trevordilley/change-saga/compare/v0.10.1...v0.10.2
[0.10.1]: https://github.com/trevordilley/change-saga/compare/v0.10.0...v0.10.1
[0.10.0]: https://github.com/trevordilley/change-saga/compare/v0.9.1...v0.10.0
[0.9.1]: https://github.com/trevordilley/change-saga/compare/v0.8.0...v0.9.1
[0.8.0]: https://github.com/trevordilley/change-saga/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/trevordilley/change-saga/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/trevordilley/change-saga/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/trevordilley/change-saga/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/trevordilley/change-saga/compare/v0.3.1...v0.4.0
[0.3.1]: https://github.com/trevordilley/change-saga/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/trevordilley/change-saga/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/twentyideas/changesaga/compare/v0.1.1...v0.2.0
[0.0.9]: https://github.com/twentyideas/changesaga/compare/v0.0.8...v0.0.9
[0.0.8]: https://github.com/twentyideas/changesaga/compare/v0.0.7...v0.0.8
[0.0.7]: https://github.com/twentyideas/changesaga/compare/v0.0.6...v0.0.7
[0.0.6]: https://github.com/twentyideas/changesaga/compare/v0.0.5...v0.0.6
[0.0.5]: https://github.com/twentyideas/changesaga/compare/v0.0.4...v0.0.5
[0.0.4]: https://github.com/twentyideas/changesaga/compare/v0.0.3...v0.0.4
[0.0.3]: https://github.com/twentyideas/changesaga/compare/v0.0.2...v0.0.3
[0.0.2]: https://github.com/twentyideas/changesaga/releases/tag/v0.0.2
[0.0.1]: https://github.com/twentyideas/changesaga/releases/tag/v0.0.1
