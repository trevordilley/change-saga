# Technical E2E assertion audit

Source baseline: `20d88951829db1b5f032b90cb63defc4f4bf96c2`. Scope: eight allocated spec files, 37 test definitions (42 scenarios after parameter expansion); the public Quality projection contains 234 canonical cases at snapshot `sha256:60745d5ad38358e2df544bcf992043ff03d40ffa2fcdad25911d79d993dca1e8`. All definitions, lifecycle states, case/step identities and verifies relations remain unchanged. This audit adds implementation documentation only; no suite was run and no execution verdict is recorded.

## Method and limits

Read every allocated assertion body, the authoring helpers in those files, `e2e/README.md`, `e2e/support/test.ts`, `fixture-builder.ts` and `global-setup.ts`. The fixtures invoke the real built CLI, create separate disposable Git repositories and spawn the actual server. Classification as E2E follows the exercised process/browser boundary; setup digest queries are not assertion coverage. Public `query quality --limit 250` returned all 234 cases in one snapshot and supplies the exact current `content_digest` pins used below.

Only whole canonical steps are linked. Existing evidence is retained unchanged even where an old mapping is broader than the current assertions. References to r1/r2 in current canonical prose are interpreted as the original/changed saved content addressed by exact public content digests, never as a newly invented Saga revision. Literal `?revision=r1` routes now tested as 410 are explicitly gaps. No old product pin is refreshed. The temporary aggregation artifact copies only existing current-definition product references relevant to mapped steps, verbatim; their original commits/digests and any source staleness remain authoritative.

## Supported complete steps

Each row is a new independent v5 `test_implementation` fact with empty `supersedes`, pinned to the current canonical digest and the immutable baseline range. The one ERD/selection scenario maps multiple cases, and each case keeps its existing many-story verifies relations.

| Scenario entry | Canonical case / steps | Inspected assertion locations |
| --- | --- | --- |
| `e2e-technical-shared-system` | `inventory-shared-contexts` / `shared`, `saved` | `shared`: `e2e/tests/inventory.spec.ts:32-50`, `saved`: `e2e/tests/inventory.spec.ts:52-59` |
| `e2e-technical-technical-approach` | `inventory-technical-approach` / `approach`, `support` | `approach`: `e2e/tests/technical-design.spec.ts:22-32`, `support`: `e2e/tests/technical-design.spec.ts:35-42` |
| `e2e-technical-usage-roundtrip` | `inventory-usage-navigation` / `definition`, `navigate`, `currency` | `definition`: `e2e/tests/technical-inventory-ui.spec.ts:62-70`, `navigate`: `e2e/tests/technical-inventory-ui.spec.ts:72-89`, `currency`: `e2e/tests/technical-inventory-ui.spec.ts:91-104` |
| `e2e-technical-erd-selection` | `inventory-erd-canonical-navigation` / `same-pin` | `same-pin`: `e2e/tests/technical-inventory-ui.spec.ts:238-255` |
| `e2e-technical-erd-selection` | `inventory-selected-code-roundtrip` / `selected`, `return` | `selected`: `e2e/tests/technical-inventory-ui.spec.ts:257-272`, `return`: `e2e/tests/technical-inventory-ui.spec.ts:273-281` |
| `e2e-technical-instance-focus` | `inventory-whiteboard-instance-focus` / `instances` | `instances`: `e2e/tests/whiteboard-navigation.spec.ts:43-76` |
| `e2e-technical-child-pin` | `inventory-whiteboard-historical-pins` / `child` | `child`: `e2e/tests/whiteboard-navigation.spec.ts:100-128` |
| `e2e-technical-whiteboard-actions` | `whiteboard-evidence-inspection` / `actions` | `actions`: `e2e/tests/whiteboard-evidence.spec.ts:41-75` |

Total: 7 scenario entries, 8 canonical cases, 13 complete steps, 13 new evidence files. Entries use explicit Playwright containing-file regular expressions relative to `e2e`; duplicate file selectors intentionally remain for parent deduplication. Code pins identify assertion bodies rather than entire files. The child-pin mapping also depends on `whiteboard-navigation.spec.ts:6-40`: original board sources are committed, the local child is revised, and the saved board is read afterward. Its old source href and a separate newer-definition route are asserted at 117-124. This supports the child-pin step without claiming the later historical-SVG step. No bank is authored here.

## Every allocated spec and scenario

### `e2e/tests/current-records.spec.ts`

- `6` — current whiteboard edits preserve identity and refuse evidence from an older page: Identity/digest/storage and old-page rejection plus Git notes: partial exact rejection only; no missing-digest 400.

### `e2e/tests/inventory.spec.ts`

- `6` — shared System opens saved Components and code without losing a slide @critical: Mapped shared/saved. The 390px extension and no-eager-request checks add regressions, but do not establish the separate directory scrolling case.

### `e2e/tests/technical-design.spec.ts`

- `6` — technical design links its approach, supporting pages and four whiteboards: Mapped approach/support; four-role order, essay CSS and accessibility checks extend those outcomes.

### `e2e/tests/technical-inventory-ui.spec.ts`

- `35` — Technical design lists shared definitions and traces a slide Item to its pinned page and back @critical: Mapped definition/navigate/currency; directory counts and unknown-newness are partial matrix checks.
- `112` — Technical design stays readable on a 390px touch screen: Unmapped: 390px touch layout and one usage/ERD link do not inspect every wide-directory column.
- `145` — Technical Design keeps four role links while legacy inventory pages retain breadcrumbs: Unmapped: four role links/breadcrumbs are navigation regressions; no complete remaining canonical step.
- `169` — stable Technical design addresses and exact content pins keep working: Unmapped: stable digest URLs and 410 legacy revision refusal are narrower than canonical historical/currency matrices.
- `183` — a missing definition or content digest is a 404, never the latest definition: Unmapped: four 404 paths are useful negatives, but no canonical case currently defines that standalone matrix.
- `194` — an authored ERD and an Item's exact selection open the same pinned definitions @critical: Mapped same-pin and selected/return. Inherited coverage label alone does not establish exact bounded coverage. Sidebar directory/overlay/provenance remain gaps.
- `298` — a large ERD drawing zooms and pans by toolbar, keyboard, mouse and touch: Unmapped: zoom/pan/focus/touch regression does not establish canonical directory scrolling or cardinality.
- `394` — Data model has shared prose and independent SQLite, Postgres and cross-store documents @critical: Unmapped: prose sanitization and three independent ERD documents do not compare named-whiteboard sibling bytes or full canonical ERD composition.

### `e2e/tests/whiteboard.spec.ts`

- `60` — whiteboard explains the overview and focuses pinned entity detail @critical: Unmapped: overview/detail/camera/fields and accessibility; no canonical application runtime/path validation or directory parity.
- `181` — mixed nested detail keeps each connection on its visible semantic endpoint: Unmapped: semantic endpoints/bends/marker adaptation lacks the canonical optional-many/one cardinality assertions.
- `222` — authored opening camera, fields and renderer reveal stay separate from full-board fit: Unmapped: opening camera/fields/reveal and exact current definition are narrower than historical SVG/pin reconstruction.
- `266` — offscreen diagrams restore on focus while camera updates batch without screen transform reads: Unmapped: culling, lazy restoration, focus and camera batching are regressions without matching complete canonical steps.
- `350` — wheel and trackpad scroll pan the board while modified scroll zooms: Unmapped: wheel delta modes and modified zoom are camera regressions without a matching complete canonical step.
- `398` — opening camera follows toolbar wrapping without resetting a manual camera: Unmapped: toolbar wrapping/manual camera preservation has no matching canonical step.
- `432` — named technical-design whiteboards keep independent Git history and focus: Unmapped: deployment Git history and sibling navigation do not compare sibling bytes after a data-model update; historical revision route explicitly returns 410.

### `e2e/tests/whiteboard-evidence.spec.ts`

- `6` — whiteboard element pins open the shared drawer through clicked navigation in light and dark @critical: Mapped actions in both themes. The later browser reassessment/history assertions do not complete CLI health/reconcile/active-reference ownership requirements.

### `e2e/tests/whiteboard-navigation.spec.ts`

- `43` — ERD links focus exact instances without replacing the whiteboard and restore history: Mapped instances: focus, back/forward, reload and DOM sentinel.
- `78` — latest ERD routes enter the board; exact Git content and entity inspection survive: Unmapped: latest-route redirects and exact Git source inspection are narrower than canonical saved-board SVG/pin/missing-object reconstruction.
- `100` — saved ERD links match exact pins and prefer their enclosing repeated instance: Mapped child: navigationBoard commits the original board, revises local ERD, then the scenario reads the saved board and asserts its old exact source href while the newer digest opens a separate definition. Historical SVG reconstruction and missing objects remain gaps.
- `170` — native ERD fields appear on zoom and focus with explicit overrides @critical: Unmapped: automatic field visibility and explicit overrides lack matching canonical complete steps.
- `220` — one native model exposes sections, fields and exact entity/relationship evidence without child ERDs @critical: Unmapped: native sections/fields/entity/relationship evidence and reduced-motion checks do not implement the required application-runtime/path or named-directory case.
- `330` — section and imported-source focus share history without carrying a source pin into the section: Unmapped: section/imported-source history and pin removal is narrower than the canonical historical section route.
- `357` — focused actions return after a camera change unless they were dismissed: Unmapped: focused-action dismissal during camera work is a distinct race regression.
- `386` — native hover reuses slide actions and loads real pinned code and Item story panels lazily: Unmapped: lazy native code/story provenance is not the exact fixture and complete canonical Item story-summary/controls case.
- `456` — late annotation responses cannot restore an overlay after : Unmapped: three parameterized late-annotation races (pan/leave/navigate), no matching canonical step.
- `475` — touch readers reach the shared native action strip before opening a panel: Unmapped: touch action strip reaches stories but not the complete four-action light/dark canonical scenario.
- `491` — native annotation dismissal, note exit and camera changes preserve keyboard focus: Unmapped: keyboard action/note dismissal, pan and resize focus are distinct regressions.
- `529` — late native code panels cannot reopen after : Unmapped: three parameterized late-code-panel races (pan/navigate/revisit), no matching canonical step.
- `571` — long relationship hover actions stay reachable from the visible segment in : Unmapped: two parameterized visible-segment action tests (shared/delivery), no matching canonical step.
- `610` — oversized native entity actions stay reachable at readable field zoom: Unmapped: oversized entity hover/keyboard reachability is a distinct regression.
- `658` — role reassignment opens an existing whiteboard without a duplicate technical entry: Unmapped: role reassignment/rename keeps content and navigation, but is not data-model current-content publication with sibling-byte invariance.

### `e2e/tests/whiteboard-prototypes.spec.ts`

- `47` — visible prototype nodes run together immediately and retain state during navigation @critical: Unmapped: simultaneous sandboxed playback/state/camera/native actions and full-page annotations; existing canonical cases concern package immutability, endpoint pins, allowlists or Plan attachments.
- `121` — viewport entry runs prototypes automatically and cancels offscreen work and page sessions: Unmapped: viewport automatic startup/cancellation/hidden-page teardown has no matching canonical step.
- `162` — automatic playback preserves saved pins and discloses stale, missing, retired and provider sources: Unmapped: stale/retired/missing/provider source disclosure does not perform the package tamper or dual annotation-endpoint assertions.

## Canonical steps left unassociated in this allocation

This is an allocation-specific gap list, not a claim that other suites or unit/integration tests are absent. Every inventory, whiteboard-evidence, core prototype and wide-directory canonical case was considered. Canonical cases requiring unrelated review/Plan/quality histories remain with the other source allocations; native board code/story controls and prototype annotations cannot substitute for those cases’ specified fixtures and actions.

| Canonical case | Unsupported step IDs | Reason |
| --- | --- | --- |
| `core-prototype-external-origins` | `check-trusted-external-origin` | The external link fixture is valid, but no allocated scenario asserts exact-origin embed acceptance plus mismatched/missing allowlist rejection. |
| `core-prototype-package` | `check-immutable-revision` | whiteboard-prototypes imports a package then revises/removes saved source; it does not edit only the original directory and assert saved bytes unchanged, then tamper and assert digest mismatch. |
| `core-prototype-stale-pins` | `check-visible-currency`, `check-retained-stale-pins` | Prototype board source staleness and retired state are asserted, but both annotation endpoint changes and retained exact annotation prototype/story pins are not. |
| `core-prototype-unresolved-pins` | `check-pinned-annotation`, `check-annotation-pin-fields` | No allocated scenario composes an annotation with missing endpoints then admits exactly matching endpoints and checks both navigation directions and authored selector fields. |
| `coverage-read-wide-directories-edge` | `reachable-columns` | No allocated scenario resizes narrow-wide-narrow and keyboard-activates a final-column link from the named scrolling region. |
| `coverage-read-wide-directories-positive` | `reachable-columns` | 390px layout width and one canonical link are checked, but keyboard/touch traversal of every column in the named scrolling region is not. |
| `inventory-all-kind-context-matrix` | `discover`, `filters`, `navigate`, `successors` | currentRecordPin uses public query to obtain a digest as setup; no allocated assertion exercises the complete paginated all-kind/filter/successor or holder/member/reverse-use matrix. |
| `inventory-baseline-boundaries` | `conflicts`, `unknown-base`, `scope-path` | No allocated assertion implements this canonical subprocess/query/coverage scenario. Fixture creation or digest lookup is setup, not verification of its full actions and expected outcome; other source allocations may supply it. |
| `inventory-bounded-coverage` | `counts`, `owners`, `public` | No allocated assertion implements this canonical subprocess/query/coverage scenario. Fixture creation or digest lookup is setup, not verification of its full actions and expected outcome; other source allocations may supply it. |
| `inventory-code-free-proposal` | `create`, `all-kinds` | Code-free data entities appear in fixtures, but there is no Component proposal intent query or design reference assertion across all three inventory kinds. |
| `inventory-definition-query` | `code`, `link`, `drift` | Setup queries only extract content digests; no allocated assertion checks exact code fields/digest or changed Component membership and source health in public query output. |
| `inventory-entity-progressive-detail` | `entity`, `feature` | Allocated ERD inspection asserts holder/production text and separate System usages, but does not follow PDF report usages through its feature-specific Item explanation to selected code with full code location/currency. |
| `inventory-erd-authored-composition` | `composition`, `omissions` | Illustrative composition is rendered, but no assertion compares the declared field list with source or verifies omitted fields are not classified as missing implementation. |
| `inventory-erd-canonical-navigation` | `directory`, `named-board` | The legacy ERD body has drawing/directory parity, but the sidebar entity directory is explicitly absent (technical-inventory-ui:235-236); native/named boards expose instance focus without the required expandable entity directory. |
| `inventory-erd-cross-surface-status` | `compare`, `health` | No scenario compares identical pins across ERD, directory, details and public query, or repeats all three inventory kinds with missing/changed/unavailable evidence. |
| `inventory-erd-entity-meaning` | `record`, `payload`, `relations` | The report/job fixture lacks JobID foreign-key note, separately identified Record store/Job queue holders and the reporting 0..many/unknown association. Production alone is partial. |
| `inventory-erd-entry-overlay` | `open`, `overlay`, `context` | The allocated application ERD scenario uses a smaller report/job fixture without the required Job queue, pdf-jobs overlay or reporting association. It does not exercise the complete canonical baseline/overlay/design context. |
| `inventory-erd-query-handoff` | `changes`, `scope`, `handoff` | No allocated assertion implements this canonical subprocess/query/coverage scenario. Fixture creation or digest lookup is setup, not verification of its full actions and expected outcome; other source allocations may supply it. |
| `inventory-implementation-history` | `implement`, `successor`, `pin` | No allocated assertion implements this canonical subprocess/query/coverage scenario. Fixture creation or digest lookup is setup, not verification of its full actions and expected outcome; other source allocations may supply it. |
| `inventory-inheritance-health` | `selected-drift`, `stale-pin`, `overlap` | No allocated assertion implements this canonical subprocess/query/coverage scenario. Fixture creation or digest lookup is setup, not verification of its full actions and expected outcome; other source allocations may supply it. |
| `inventory-inheritance-provenance` | `paths`, `owners` | No allocated assertion implements this canonical subprocess/query/coverage scenario. Fixture creation or digest lookup is setup, not verification of its full actions and expected outcome; other source allocations may supply it. |
| `inventory-inherited-subset` | `selection`, `coverage` | No allocated assertion implements this canonical subprocess/query/coverage scenario. Fixture creation or digest lookup is setup, not verification of its full actions and expected outcome; other source allocations may supply it. |
| `inventory-no-approval-side-effects` | `implement`, `isolation`, `coverage` | No allocated assertion implements this canonical subprocess/query/coverage scenario. Fixture creation or digest lookup is setup, not verification of its full actions and expected outcome; other source allocations may supply it. |
| `inventory-public-roadmap` | `intent`, `new`, `scope` | No allocated assertion implements this canonical subprocess/query/coverage scenario. Fixture creation or digest lookup is setup, not verification of its full actions and expected outcome; other source allocations may supply it. |
| `inventory-query-usages` | `direct`, `transitive`, `absence` | No allocated assertion implements this canonical subprocess/query/coverage scenario. Fixture creation or digest lookup is setup, not verification of its full actions and expected outcome; other source allocations may supply it. |
| `inventory-reject-bad-delivery` | `missing-delivery`, `stale-digest`, `missing-evidence` | No allocated assertion implements this canonical subprocess/query/coverage scenario. Fixture creation or digest lookup is setup, not verification of its full actions and expected outcome; other source allocations may supply it. |
| `inventory-review-saved-view` | `select`, `preserve`, `historical`, `full-handoff` | Only implementation deck Items are created here; no allocated review Item selection/saved-view admission matrix or complete proposed/delivered design handoff is asserted. |
| `inventory-selected-code-roundtrip` | `provenance` | The selection scenario asserts live selected code and integrity but never repeats captions with stale and unavailable references and checks full source commit/path/range. |
| `inventory-shared-contexts` | `two-decks` | The fixture has checkout/search slides in one deck; it never authors/query-checks contextual Items in two distinct decks. |
| `inventory-stale-coverage` | `initial`, `edit` | No allocated assertion implements this canonical subprocess/query/coverage scenario. Fixture creation or digest lookup is setup, not verification of its full actions and expected outcome; other source allocations may supply it. |
| `inventory-successor-roadmap` | `implemented`, `successor` | No allocated assertion implements this canonical subprocess/query/coverage scenario. Fixture creation or digest lookup is setup, not verification of its full actions and expected outcome; other source allocations may supply it. |
| `inventory-technical-cardinality` | `render`, `focus`, `unknown` | No allocated scenario asserts optional-many/one tail/head markers in detail and overview, focused source endpoints and explicit unknown cardinality. |
| `inventory-technical-data-movement` | `paths`, `boundaries` | The boards are illustrative two-store synchronization models; assertions do not verify the actual application service/transformation/store path or authoring/reading/review failure and persistence boundaries. |
| `inventory-technical-runtime-infrastructure` | `read`, `verify` | Illustrative deployment labels do not verify actual local binary/browser/checkout/filesystem runtime resources or deferred hosting against implementation. |
| `inventory-unreferenced-choice` | `new-exemption`, `existing-choice`, `unknown`, `context` | No allocated assertion implements this canonical subprocess/query/coverage scenario. Fixture creation or digest lookup is setup, not verification of its full actions and expected outcome; other source allocations may supply it. |
| `inventory-whiteboard-historical-pins` | `history` | The child-pin step is mapped separately. No allocated scenario saves/compares original SVG and child pins or tests missing Git objects after current-board republication. current-records has no child ERD; whiteboard-evidence history uses native evidence rather than child source pins. |
| `inventory-whiteboard-independent-history` | `publish`, `sibling` | whiteboard:432-486 revises deployment-topology and reads Git history while keeping data-model readable, but does not update data-model then compare sibling current bytes/pins as required. |
| `inventory-whiteboard-instance-focus` | `section` | The named-board scenario explicitly rejects ?revision=r1 with HTTP 410 (whiteboard:472); it does not render the required historical revision-preserving section link. |
| `inventory-whiteboard-stale-parent` | `reject` | No allocated scenario performs a relative diagram move twice with the old snapshot or asserts the unchanged slide snapshot after refusal. |
| `whiteboard-evidence-boundaries` | `base`, `subset`, `criterion`, `history` | The browser checks saved original code, changed current code and historical digest, but does not list active references to prove nonduplication. No allocated scenario asserts base-side health/reconcile, outside-subset drift, or changed-criterion reassessment. |
| `whiteboard-evidence-inspection` | `reassess`, `owners` | Reassessment browser assertions omit status/health/reconcile; no allocated scenario lists native direct/selected references and reverse inventory uses with exact owning element. |
| `whiteboard-evidence-rejections` | `exact`, `parent`, `selection` | current-records:18-20,35 asserts a valid request then 409, but never missing-digest 400. No allocated test submits an outdated relative diagram edit or rejects an undeclared evidence selector. |

## Validation

- Final `validate --json change.saga`: exit 0, valid, 269 warnings on existing documentation; none on the new evidence paths.
- Public Quality reader projection: all 234 cases read in one bounded page. All 13 new evidence facts report current with no stale reasons. Before/after comparison confirms every canonical content digest, complete definition, lifecycle state, verifies relation and existing evidence projection is unchanged.
- Exact immutable Git line digests were recomputed for all 13 new source pins; all match. Selectors match their containing files. The four relevant existing product references in the temporary artifact were checked for verbatim preservation.
- `status --json change.saga`: exit 0 and `schema_valid: true`; no new evidence occurs in stale references. Its project summary retains 24 stale references and 68 next actions; these are not execution results or claims of complete documentation.
- `check --covers quality --json change.saga`: exit 3, 252/294 criteria covered by definitions, 42 uncovered. This check concerns definition coverage, not E2E execution. The accepted gaps remain explicit; no policy or requirement was weakened.
- Staged diff inspection and `git diff --cached --check` found only the 13 intended new evidence records and this audit, with no whitespace errors.

Public query inspection is the reader projection for these evidence-only changes; this task changes no visual document or reader layout. No suites or runner setup were run. No installed binary/configuration changes, old evidence repins or bank edits were made.
