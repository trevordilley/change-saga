# Existing Quality cases and E2E implementations

This map documents existing automation against the existing canonical case bank. It adds no E2E tests, canonical cases, acceptance criteria or execution results. All 47 E2E spec files were inspected, and all 234 canonical cases are accounted for below. Assertion source is pinned to immutable commit `20d88951829db1b5f032b90cb63defc4f4bf96c2`; canonical definitions and their existing criterion relations are unchanged.

The native reader exposes the authored bank at **Overview → Quality → Automated testing → Change Saga end-to-end verification** (`/quality/banks/playwright-chromium`). Its [structured record](../change.saga/___quality/banks/playwright-chromium.json) is the machine-readable source for selection and output. Each existing case page links back to its implementations.

The bank contains **20 scenario/suite entries**, mapping **55 complete stable steps in 29 cases** to **14 containing-file selectors**. 10 cases have every step mapped in this bank; 19 have only some steps mapped, and 205 have no authored E2E mapping. A partial case does not establish coverage for its remaining steps. Shared selectors are emitted once, so several mappings do not duplicate a suite invocation.

A single E2E scenario can cover several cases and several stories. For example, the Quality definition/enrichment scenario maps both `core-planned-case-enrichment` and `core-quality-definition-staleness`, reaching `record-test-proof` and `quality-result-trust`. The technical ERD selection scenario reaches four stories. This is a many-to-many graph, with no ownership rule limiting one test to one story.

## Runner and selection

This bank declares Chromium only, matching the existing supported-browser target. Firefox/WebKit and other platforms receive no implied coverage. The runner uses Node 22.22.3, npm, Playwright 1.62.1, Git, POSIX sh and command-local Go 1.26.6. The bank-owned template emits shared dependency/browser setup once, then one Playwright invocation with deduplicated explicit file selectors. Setup requires package/download access. Its global setup builds the real CLI and its fixtures create disposable source/Saga repositories and real loopback servers. None of these instructions has been executed for this mapping.

For a diff, no bank choice is required to discover related tests. Use the optional bank filter when requesting this particular runner context:

```sh
change-saga quality list --against BASE --head HEAD --json change.saga
change-saga quality exec --against BASE --head HEAD --bank playwright-chromium change.saga
change-saga quality list --story record-test-proof --bank playwright-chromium --json change.saga
change-saga quality coverage --bank playwright-chromium --json change.saga
```

`quality exec` only interpolates the authored template. Inspect its output and `quality list` gaps before deciding to run anything. Exit 3 denotes partial selection, with gaps retained in the emitted script comments; it does not mean a test failed. Missing/broken relevant templates fail with exit 1 and empty stdout. This bank uses file selectors deliberately: other scenarios in a selected file may also run. Exact assertion ranges establish the mapped steps, rather than claiming every scenario in the file verifies every case.

Product/intent changes use the recorded story dependency traversal conservatively. Changes to exact test source select the owning bank entries. Shared harness/config pins select their associated candidates. Unrelated docs/evidence history does not manufacture test selection. Relevant case, criterion, source and execution pins are reassessed explicitly after changes; old evidence remains intact.

## Current coverage denominator

Coverage here means current authored relationships and implementation evidence, independently of execution. The denominator is every current criterion of accepted stories in non-archived built/planned features, including criteria/stories with zero tests. It is narrower than the all-lifecycle 234-case catalog. Unit/integration tests and legacy execution records do not qualify as E2E.

| Measure | Total | Covered | Missing |
| --- | ---: | ---: | ---: |
| Criterion definition coverage | 62 | 62 | 0 |
| Current Chromium E2E criterion coverage | 62 | 10 | 52 |
| Current instruction availability in this bank | 62 | 10 | 52 |

Of 24 accepted stories, 0 are fully covered, 7 partially covered and 17 uncovered by current Chromium E2E mappings. A fully covered story needs every in-scope criterion covered. This exposes implementation/mapping omissions; it makes no pass/fail or delivery claim.

| Accepted story | Current E2E criteria | Missing criterion IDs |
| --- | ---: | --- |
| `agents-keep-plan-current` | 0/2 (uncovered) | `agent-marks-done`, `agent-updates-plan` |
| `changed-code-explained` | 0/2 (uncovered) | `separate-states`, `no-verdict` |
| `compare-plan-with-reviews` | 0/2 (uncovered) | `plan-and-reviews-link`, `comparison-shows-differences` |
| `contextual-comments` | 0/1 (uncovered) | `element-context` |
| `delegated-ai-attribution` | 0/2 (uncovered) | `human`, `delegated-ai` |
| `design-usage-path` | 0/2 (uncovered) | `bidirectional-path`, `pinned-context` |
| `draft-design-in-the-plan` | 1/2 (partially_covered) | `tasks-carry-out-design` |
| `find-plans-in-their-section` | 0/4 (uncovered) | `plans-section`, `reads-as-a-plan`, `plan-crosses-features`, `change-stays-one-plan` |
| `hide-done-plans` | 0/4 (uncovered) | `deliver-is-explicit`, `delivered-hidden-in-reader`, `delivered-filtered-in-cli`, `delivered-stays-readable` |
| `link-tasks-to-stories` | 0/4 (uncovered) | `story-required`, `plan-stories-from-tasks`, `follow-the-chain`, `stranding-refused` |
| `map-task-dependencies` | 1/3 (partially_covered) | `dependencies-shown-both-ways`, `graph-shows-parallel` |
| `one-way-to-plan` | 0/2 (uncovered) | `one-grammar`, `no-old-records` |
| `parallel-authoring` | 0/3 (uncovered) | `partitioned`, `conflicts`, `atomic` |
| `product-intent-path` | 0/2 (uncovered) | `current-paths`, `stale-paths` |
| `read-plan-by-phase` | 1/2 (partially_covered) | `says-what-runs-together` |
| `reverse-impact` | 0/2 (uncovered) | `reverse-path`, `blockers` |
| `review-decision` | 2/4 (partially_covered) | `identifies-author`, `preserves-history` |
| `see-done-on-slides` | 2/3 (partially_covered) | `slide-lists-tasks` |
| `size-tasks-small` | 0/2 (uncovered) | `sizing-recorded`, `unsized-stands-out` |
| `source-or-companion` | 0/2 (uncovered) | `repository-identity`, `companion-cursor` |
| `structured-ai-contract` | 0/2 (uncovered) | `envelope`, `discovery` |
| `visual-annotation` | 2/5 (partially_covered) | `freehand`, `visible-author`, `preserves-source` |
| `visual-technical-explanation` | 0/2 (uncovered) | `media`, `evidence` |
| `whiteboard-element-evidence` | 1/3 (partially_covered) | `currency`, `coverage` |

## Existing automated scenario mappings

Stories below are derived only from mapped steps and current existing `verifies` relations. They include proposed and accepted intent; the accepted denominator above is separate.

| Bank entry | Canonical cases | Stories reached | Exact assertion source |
| --- | --- | --- | --- |
| `e2e-product-plans-feature-organization` | [core-feature-grouping](../change.saga/___quality/test-cases/core-feature-grouping.test/current.json) | `group-feature-views-independently` | [e2e/tests/feature-organization.spec.ts](../e2e/tests/feature-organization.spec.ts):4–51 |
| `e2e-product-plans-plan-reader` | [plans-assessed-design-context](../change.saga/___quality/test-cases/plans-assessed-design-context.test/current.json) | `draft-design-in-the-plan` | [e2e/tests/plan-reader.spec.ts](../e2e/tests/plan-reader.spec.ts):80–131<br>[e2e/tests/plan-reader.spec.ts](../e2e/tests/plan-reader.spec.ts):133–144 |
| `e2e-product-plans-plans-node-path` | [plans-map-task-dependencies](../change.saga/___quality/test-cases/plans-map-task-dependencies.test/current.json) | `map-task-dependencies` | [e2e/tests/plans.spec.ts](../e2e/tests/plans.spec.ts):61–82 |
| `e2e-product-plans-plans-slide-progress` | [plans-read-plan-by-phase](../change.saga/___quality/test-cases/plans-read-plan-by-phase.test/current.json)<br>[plans-see-done-on-slides](../change.saga/___quality/test-cases/plans-see-done-on-slides.test/current.json) | `read-plan-by-phase`, `see-done-on-slides` | [e2e/tests/plans.spec.ts](../e2e/tests/plans.spec.ts):110–144 |
| `e2e-product-plans-quality-definitions` | [core-planned-case-enrichment](../change.saga/___quality/test-cases/core-planned-case-enrichment.test/current.json)<br>[core-quality-definition-staleness](../change.saga/___quality/test-cases/core-quality-definition-staleness.test/current.json) | `quality-result-trust`, `record-test-proof` | [e2e/tests/quality-definitions.spec.ts](../e2e/tests/quality-definitions.spec.ts):6–120 |
| `e2e-product-plans-roadmap` | [core-feature-lifecycle](../change.saga/___quality/test-cases/core-feature-lifecycle.test/current.json)<br>[core-feature-priority](../change.saga/___quality/test-cases/core-feature-priority.test/current.json) | `plan-and-deliver-one-feature` | [e2e/tests/roadmap.spec.ts](../e2e/tests/roadmap.spec.ts):4–52 |
| `e2e-product-plans-story-reading` | [core-criterion-reading](../change.saga/___quality/test-cases/core-criterion-reading.test/current.json) | `read-authored-criterion-context` | [e2e/tests/story-reading.spec.ts](../e2e/tests/story-reading.spec.ts):74–122 |
| `e2e-review-decision-currency` | [review-decision-ui](../change.saga/___quality/test-cases/review-decision-ui.test/current.json)<br>[review-decision-current](../change.saga/___quality/test-cases/review-decision-current.test/current.json) | `review-decision`, `review-decision-freshness` | [e2e/tests/pull-request-review.spec.ts](../e2e/tests/pull-request-review.spec.ts):104–174 |
| `e2e-review-decision-withdrawal` | [review-decision-withdrawal](../change.saga/___quality/test-cases/review-decision-withdrawal.test/current.json) | `withdraw-review-decision` | [e2e/tests/pull-request-review.spec.ts](../e2e/tests/pull-request-review.spec.ts):662–704 |
| `e2e-review-implementation-decks` | [review-bounded-deck-navigation](../change.saga/___quality/test-cases/review-bounded-deck-navigation.test/current.json)<br>[review-story-code-controls](../change.saga/___quality/test-cases/review-story-code-controls.test/current.json)<br>[review-story-details-current](../change.saga/___quality/test-cases/review-story-details-current.test/current.json)<br>[review-story-summary-preview](../change.saga/___quality/test-cases/review-story-summary-preview.test/current.json) | `diagram-element-intent`, `visual-deck-navigation` | [e2e/tests/implementation-deck.spec.ts](../e2e/tests/implementation-deck.spec.ts):6–216 |
| `e2e-review-rectangle-edits` | [review-rectangle-place-resize](../change.saga/___quality/test-cases/review-rectangle-place-resize.test/current.json)<br>[review-annotation-anchor](../change.saga/___quality/test-cases/review-annotation-anchor.test/current.json) | `visual-annotation` | [e2e/tests/pull-request-review.spec.ts](../e2e/tests/pull-request-review.spec.ts):315–431 |
| `e2e-review-sticky-edit` | [review-sticky-text-location](../change.saga/___quality/test-cases/review-sticky-text-location.test/current.json) | `text-annotation` | [e2e/tests/pull-request-review.spec.ts](../e2e/tests/pull-request-review.spec.ts):572–597 |
| `e2e-technical-child-pin` | [inventory-whiteboard-historical-pins](../change.saga/___quality/test-cases/inventory-whiteboard-historical-pins.test/current.json) | `inspect-named-whiteboard-history` | [e2e/tests/whiteboard-navigation.spec.ts](../e2e/tests/whiteboard-navigation.spec.ts):100–128 |
| `e2e-technical-erd-selection` | [inventory-erd-canonical-navigation](../change.saga/___quality/test-cases/inventory-erd-canonical-navigation.test/current.json)<br>[inventory-selected-code-roundtrip](../change.saga/___quality/test-cases/inventory-selected-code-roundtrip.test/current.json) | `erd-distinguish-proposals`, `erd-entity-context`, `inventory-scoped-deck-coverage`, `inventory-trace-slide-code` | [e2e/tests/technical-inventory-ui.spec.ts](../e2e/tests/technical-inventory-ui.spec.ts):238–255<br>[e2e/tests/technical-inventory-ui.spec.ts](../e2e/tests/technical-inventory-ui.spec.ts):257–281 |
| `e2e-technical-instance-focus` | [inventory-whiteboard-instance-focus](../change.saga/___quality/test-cases/inventory-whiteboard-instance-focus.test/current.json) | `inspect-named-whiteboard-history` | [e2e/tests/whiteboard-navigation.spec.ts](../e2e/tests/whiteboard-navigation.spec.ts):43–76 |
| `e2e-technical-shared-system` | [inventory-shared-contexts](../change.saga/___quality/test-cases/inventory-shared-contexts.test/current.json) | `inventory-compose-designs` | [e2e/tests/inventory.spec.ts](../e2e/tests/inventory.spec.ts):32–50<br>[e2e/tests/inventory.spec.ts](../e2e/tests/inventory.spec.ts):52–59 |
| `e2e-technical-technical-approach` | [inventory-technical-approach](../change.saga/___quality/test-cases/inventory-technical-approach.test/current.json) | `read-application-technical-design` | [e2e/tests/technical-design.spec.ts](../e2e/tests/technical-design.spec.ts):22–32<br>[e2e/tests/technical-design.spec.ts](../e2e/tests/technical-design.spec.ts):35–42 |
| `e2e-technical-usage-roundtrip` | [inventory-usage-navigation](../change.saga/___quality/test-cases/inventory-usage-navigation.test/current.json) | `inventory-documentation-and-usages` | [e2e/tests/technical-inventory-ui.spec.ts](../e2e/tests/technical-inventory-ui.spec.ts):62–89<br>[e2e/tests/technical-inventory-ui.spec.ts](../e2e/tests/technical-inventory-ui.spec.ts):91–104 |
| `e2e-technical-whiteboard-actions` | [whiteboard-evidence-inspection](../change.saga/___quality/test-cases/whiteboard-evidence-inspection.test/current.json) | `whiteboard-element-evidence` | [e2e/tests/whiteboard-evidence.spec.ts](../e2e/tests/whiteboard-evidence.spec.ts):41–75 |
| `reader-cli-coverage-result-codes` | [contracts-coverage-result-codes](../change.saga/___quality/test-cases/contracts-coverage-result-codes.test/current.json) | `scoped-coverage-check` | [e2e/tests/cli.spec.ts](../e2e/tests/cli.spec.ts):85–151 |

## Mapped and remaining steps

Every listed mapped step is backed by complete matching assertions, exact source bytes and the current case digest. Narrower or neighboring behavior is left unmapped. The bank links steps and retains current exact test implementation pins; independent evidence facts beside each case provide native step/source navigation.

| Canonical case | Mapped steps | Remaining steps in this bank |
| --- | --- | --- |
| [contracts-coverage-result-codes](../change.saga/___quality/test-cases/contracts-coverage-result-codes.test/current.json) | `complete`, `gap` | `untrusted` |
| [core-criterion-reading](../change.saga/___quality/test-cases/core-criterion-reading.test/current.json) | `check-full-statement`, `check-safe-prose` | None |
| [core-feature-grouping](../change.saga/___quality/test-cases/core-feature-grouping.test/current.json) | `check-independent-preferences`, `check-membership-without-copying`, `check-unassigned-visible`, `check-find-shared-names` | `check-group-options`, `check-story-preferences`, `check-canonical-group-links`, `check-unassigned-membership`, `check-both-directory-searches` |
| [core-feature-lifecycle](../change.saga/___quality/test-cases/core-feature-lifecycle.test/current.json) | `check-planning-context`, `check-separate-views` | `check-planned-design-context`, `check-stable-identity`, `check-additional-preservation`, `check-built-design-context` |
| [core-feature-priority](../change.saga/___quality/test-cases/core-feature-priority.test/current.json) | `check-priority-order` | `check-equal-priority-order` |
| [core-planned-case-enrichment](../change.saga/___quality/test-cases/core-planned-case-enrichment.test/current.json) | `check-planned-definition`, `check-step-traceability`, `check-built-case-reader`, `check-reader-identity` | None |
| [core-quality-definition-staleness](../change.saga/___quality/test-cases/core-quality-definition-staleness.test/current.json) | `check-inert-command`, `check-definition-staleness` | None |
| [inventory-erd-canonical-navigation](../change.saga/___quality/test-cases/inventory-erd-canonical-navigation.test/current.json) | `same-pin` | `directory`, `named-board` |
| [inventory-selected-code-roundtrip](../change.saga/___quality/test-cases/inventory-selected-code-roundtrip.test/current.json) | `selected`, `return` | `provenance` |
| [inventory-shared-contexts](../change.saga/___quality/test-cases/inventory-shared-contexts.test/current.json) | `shared`, `saved` | `two-decks` |
| [inventory-technical-approach](../change.saga/___quality/test-cases/inventory-technical-approach.test/current.json) | `approach`, `support` | None |
| [inventory-usage-navigation](../change.saga/___quality/test-cases/inventory-usage-navigation.test/current.json) | `definition`, `navigate`, `currency` | None |
| [inventory-whiteboard-historical-pins](../change.saga/___quality/test-cases/inventory-whiteboard-historical-pins.test/current.json) | `child` | `history` |
| [inventory-whiteboard-instance-focus](../change.saga/___quality/test-cases/inventory-whiteboard-instance-focus.test/current.json) | `instances` | `section` |
| [plans-assessed-design-context](../change.saga/___quality/test-cases/plans-assessed-design-context.test/current.json) | `native-model` | `assumption-states`, `exact-erd` |
| [plans-map-task-dependencies](../change.saga/___quality/test-cases/plans-map-task-dependencies.test/current.json) | `tasks-belong-to-plan` | `dependencies-shown-both-ways`, `graph-shows-parallel` |
| [plans-read-plan-by-phase](../change.saga/___quality/test-cases/plans-read-plan-by-phase.test/current.json) | `deck-groups-phases` | `says-what-runs-together` |
| [plans-see-done-on-slides](../change.saga/___quality/test-cases/plans-see-done-on-slides.test/current.json) | `done-shown-on-slide`, `done-without-republishing` | `slide-lists-tasks` |
| [review-annotation-anchor](../change.saga/___quality/test-cases/review-annotation-anchor.test/current.json) | `resize-window` | `navigate` |
| [review-bounded-deck-navigation](../change.saga/___quality/test-cases/review-bounded-deck-navigation.test/current.json) | `thumbnail`, `next`, `other-deck` | `previous-anchor` |
| [review-decision-current](../change.saga/___quality/test-cases/review-decision-current.test/current.json) | `current`, `isolation` | None |
| [review-decision-ui](../change.saga/___quality/test-cases/review-decision-ui.test/current.json) | `approve`, `changes` | None |
| [review-decision-withdrawal](../change.saga/___quality/test-cases/review-decision-withdrawal.test/current.json) | `approve`, `withdraw` | None |
| [review-rectangle-place-resize](../change.saga/___quality/test-cases/review-rectangle-place-resize.test/current.json) | `draw`, `resize` | None |
| [review-sticky-text-location](../change.saga/___quality/test-cases/review-sticky-text-location.test/current.json) | `place` | `location` |
| [review-story-code-controls](../change.saga/___quality/test-cases/review-story-code-controls.test/current.json) | `story`, `code` | `exclusive` |
| [review-story-details-current](../change.saga/___quality/test-cases/review-story-details-current.test/current.json) | `drawer`, `details` | None |
| [review-story-summary-preview](../change.saga/___quality/test-cases/review-story-summary-preview.test/current.json) | `hover`, `unhover`, `focus` | `blur` |
| [whiteboard-evidence-inspection](../change.saga/___quality/test-cases/whiteboard-evidence-inspection.test/current.json) | `actions` | `reassess`, `owners` |

## Cases without an authored E2E mapping

These cases remain in the canonical bank with their existing unit/integration/manual evidence. “Unmapped” means this audit did not find an existing E2E assertion that implements a complete current step; it does not claim no automation exists or that a test failed. No cases or definitions were weakened to close the table. Domain audits below record the specific partial, incompatible and unassociated scenarios.

| Existing canonical case | Current title |
| --- | --- |
| [contracts-atomic-entity-directory](../change.saga/___quality/test-cases/contracts-atomic-entity-directory.test/current.json) | Publish a complete new entity directory or none |
| [contracts-atomic-record-write](../change.saga/___quality/test-cases/contracts-atomic-record-write.test/current.json) | Leave the previous record intact after interrupted file publication |
| [contracts-coverage-no-verdict](../change.saga/___quality/test-cases/contracts-coverage-no-verdict.test/current.json) | Keep factual coverage separate from review approval |
| [contracts-coverage-states](../change.saga/___quality/test-cases/contracts-coverage-states.test/current.json) | Distinguish covered lines, gaps, overlaps and stale references |
| [contracts-criterion-axis-reasons](../change.saga/___quality/test-cases/contracts-criterion-axis-reasons.test/current.json) | Resolve each required axis to linked, excluded or a reasoned gap |
| [contracts-cursor-context-rejection](../change.saga/___quality/test-cases/contracts-cursor-context-rejection.test/current.json) | Reject malformed and cross-context continuation tokens |
| [contracts-cursor-pages](../change.saga/___quality/test-cases/contracts-cursor-pages.test/current.json) | Traverse two bounded child pages without duplicates |
| [contracts-cursor-stale-snapshot](../change.saga/___quality/test-cases/contracts-cursor-stale-snapshot.test/current.json) | Reject a cursor after the Saga snapshot changes |
| [contracts-design-paths](../change.saga/___quality/test-cases/contracts-design-paths.test/current.json) | Follow design links to requirements and delivered evidence |
| [contracts-documentation-named-areas](../change.saga/___quality/test-cases/contracts-documentation-named-areas.test/current.json) | Report documentation areas independently with covered and gap entries |
| [contracts-history-complete-snapshots](../change.saga/___quality/test-cases/contracts-history-complete-snapshots.test/current.json) | Read earlier story content and state from real Git commits |
| [contracts-intent-alternate-paths](../change.saga/___quality/test-cases/contracts-intent-alternate-paths.test/current.json) | Enumerate every declared current design and Task path |
| [contracts-intent-broad-design-path](../change.saga/___quality/test-cases/contracts-intent-broad-design-path.test/current.json) | Preserve the explicit story hop for broad design |
| [contracts-intent-delivery-path](../change.saga/___quality/test-cases/contracts-intent-delivery-path.test/current.json) | Expose verified evidence on a criterion's delivery path |
| [contracts-intent-stale-criterion](../change.saga/___quality/test-cases/contracts-intent-stale-criterion.test/current.json) | Expose stale links when criterion wording changes |
| [contracts-intent-stale-design](../change.saga/___quality/test-cases/contracts-intent-stale-design.test/current.json) | Expose stale links when design content changes |
| [contracts-page-limits](../change.saga/___quality/test-cases/contracts-page-limits.test/current.json) | Check cursor-page defaults and limit boundaries |
| [contracts-parallel-partitioned-conflicts](../change.saga/___quality/test-cases/contracts-parallel-partitioned-conflicts.test/current.json) | Merge independent current records and preserve Git conflicts |
| [contracts-query-operation-discovery](../change.saga/___quality/test-cases/contracts-query-operation-discovery.test/current.json) | Discover operation usage, pagination and stable errors |
| [contracts-query-versioned-envelope](../change.saga/___quality/test-cases/contracts-query-versioned-envelope.test/current.json) | Emit one versioned JSON envelope for query success and failure |
| [contracts-reconcile-all-story-heads](../change.saga/___quality/test-cases/contracts-reconcile-all-story-heads.test/current.json) | Preserve competing legacy story content before Git resolution |
| [contracts-reconcile-baseline-debt](../change.saga/___quality/test-cases/contracts-reconcile-baseline-debt.test/current.json) | Keep existing documentation debt separate from a new change |
| [contracts-reconcile-currency-regression](../change.saga/___quality/test-cases/contracts-reconcile-currency-regression.test/current.json) | Distinguish living currency regression from base-side coverage |
| [contracts-reconcile-impacted-records](../change.saga/___quality/test-cases/contracts-reconcile-impacted-records.test/current.json) | Find declared-link reassessment after code and requirement-only changes |
| [contracts-reconcile-pin-recheck](../change.saga/___quality/test-cases/contracts-reconcile-pin-recheck.test/current.json) | Recheck after pin repair without clearing semantic reassessment |
| [contracts-reconcile-review-isolation](../change.saga/___quality/test-cases/contracts-reconcile-review-isolation.test/current.json) | Keep complete review coverage separate from living documentation |
| [contracts-reconcile-selected-head](../change.saga/___quality/test-cases/contracts-reconcile-selected-head.test/current.json) | Resolve living currency at the explicitly selected head |
| [contracts-reconcile-slide-snapshot](../change.saga/___quality/test-cases/contracts-reconcile-slide-snapshot.test/current.json) | Repair a transaction-managed slide from its complete snapshot |
| [contracts-reverse-current-location](../change.saga/___quality/test-cases/contracts-reverse-current-location.test/current.json) | Resolve current code locations back to persisted intent |
| [contracts-reverse-stale-conflict-report](../change.saga/___quality/test-cases/contracts-reverse-stale-conflict-report.test/current.json) | Show stale and conflicted reverse links without current claims |
| [contracts-selected-coverage-areas](../change.saga/___quality/test-cases/contracts-selected-coverage-areas.test/current.json) | Return only requested coverage areas in caller order |
| [contracts-selected-coverage-scope](../change.saga/___quality/test-cases/contracts-selected-coverage-scope.test/current.json) | Compare app, Git and feature scopes explicitly |
| [contracts-serialized-lock-writers](../change.saga/___quality/test-cases/contracts-serialized-lock-writers.test/current.json) | Serialize supported writers and return busy at timeout |
| [contracts-stale-story-parent](../change.saga/___quality/test-cases/contracts-stale-story-parent.test/current.json) | Reject a relative edit from an outdated content digest |
| [core-case-conflicting-heads](../change.saga/___quality/test-cases/core-case-conflicting-heads.test/current.json) | Reject ambiguous legacy test definitions without losing content |
| [core-case-immutable-enrichment](../change.saga/___quality/test-cases/core-case-immutable-enrichment.test/current.json) | Enrich a case without rewriting its definition |
| [core-case-removed-step-id](../change.saga/___quality/test-cases/core-case-removed-step-id.test/current.json) | Reintroduced steps do not inherit historical evidence |
| [core-criterion-prose-currency](../change.saga/___quality/test-cases/core-criterion-prose-currency.test/current.json) | Reassess changed criterion prose |
| [core-criterion-prose-preservation](../change.saga/___quality/test-cases/core-criterion-prose-preservation.test/current.json) | Preserve omitted criterion prose |
| [core-criterion-verifies-currency](../change.saga/___quality/test-cases/core-criterion-verifies-currency.test/current.json) | Keep verifies links pinned when criterion content changes |
| [core-definition-coverage](../change.saga/___quality/test-cases/core-definition-coverage.test/current.json) | Assess verification definitions without requiring execution |
| [core-definition-known-uncertainty](../change.saga/___quality/test-cases/core-definition-known-uncertainty.test/current.json) | Expose missing stale and excluded definition states |
| [core-definition-remaining-states](../change.saga/___quality/test-cases/core-definition-remaining-states.test/current.json) | Keep unsupported definition states explicit |
| [core-definition-step-mapping](../change.saga/___quality/test-cases/core-definition-step-mapping.test/current.json) | Require criterion-specific assertion mappings |
| [core-domain-isolation](../change.saga/___quality/test-cases/core-domain-isolation.test/current.json) | Keep requirement, prototype and quality histories independent |
| [core-evidence-enrichment-history](../change.saga/___quality/test-cases/core-evidence-enrichment-history.test/current.json) | Retain exact evidence pins across current definition edits |
| [core-invalid-domain-composition](../change.saga/___quality/test-cases/core-invalid-domain-composition.test/current.json) | Refuse composition with an invalid domain |
| [core-label-invalid-writes](../change.saga/___quality/test-cases/core-label-invalid-writes.test/current.json) | Reject duplicate labels and invalid memberships |
| [core-label-replacement](../change.saga/___quality/test-cases/core-label-replacement.test/current.json) | Replace a nonempty label set |
| [core-legacy-history-compatibility](../change.saga/___quality/test-cases/core-legacy-history-compatibility.test/current.json) | Retain immutable legacy run metadata without reviving execution gates |
| [core-legacy-run-head-guards](../change.saga/___quality/test-cases/core-legacy-run-head-guards.test/current.json) | Guard legacy run appends and preserve history |
| [core-legacy-run-missing-inputs](../change.saga/___quality/test-cases/core-legacy-run-missing-inputs.test/current.json) | Reject missing inputs to legacy run history |
| [core-milestone-invalid-references](../change.saga/___quality/test-cases/core-milestone-invalid-references.test/current.json) | Reject invalid milestone assignments |
| [core-policy-automation-restriction](../change.saga/___quality/test-cases/core-policy-automation-restriction.test/current.json) | Exclude test definitions outside allowed automation |
| [core-policy-currency](../change.saga/___quality/test-cases/core-policy-currency.test/current.json) | Keep stale policy obligations until deliberate supersession |
| [core-prototype-external-origins](../change.saga/___quality/test-cases/core-prototype-external-origins.test/current.json) | Require an exact allowlisted external embed origin |
| [core-prototype-package](../change.saga/___quality/test-cases/core-prototype-package.test/current.json) | Retain immutable prototype source and detect package tampering |
| [core-prototype-stale-pins](../change.saga/___quality/test-cases/core-prototype-stale-pins.test/current.json) | Expose both stale annotation pins |
| [core-prototype-unresolved-pins](../change.saga/___quality/test-cases/core-prototype-unresolved-pins.test/current.json) | Resolve an annotation authored before its endpoints |
| [core-quality-boundary](../change.saga/___quality/test-cases/core-quality-boundary.test/current.json) | Keep historical executions separate from definitions |
| [core-quality-history-separation](../change.saga/___quality/test-cases/core-quality-history-separation.test/current.json) | Keep legacy runs in explicit history |
| [core-quality-policies](../change.saga/___quality/test-cases/core-quality-policies.test/current.json) | Apply criterion kinds and automation policy without executions |
| [core-quality-run-outcome-matrix](../change.saga/___quality/test-cases/core-quality-run-outcome-matrix.test/current.json) | Keep all definition surfaces independent of legacy execution |
| [core-quality-source-staleness](../change.saga/___quality/test-cases/core-quality-source-staleness.test/current.json) | Expose stale code without a fresh run |
| [core-requirement-ownership](../change.saga/___quality/test-cases/core-requirement-ownership.test/current.json) | Identify the owner of feature-filtered requirements |
| [core-roadmap-prerequisite](../change.saga/___quality/test-cases/core-roadmap-prerequisite.test/current.json) | Read prerequisite direction between planned features |
| [core-shared-labels](../change.saga/___quality/test-cases/core-shared-labels.test/current.json) | Share labels without copying names or losing memberships |
| [core-shared-milestones](../change.saga/___quality/test-cases/core-shared-milestones.test/current.json) | Keep milestone identity through sharing, renaming and clearing |
| [core-story-acceptance](../change.saga/___quality/test-cases/core-story-acceptance.test/current.json) | Keep unfinished intent proposed until a criterion exists |
| [core-story-acceptance-rejection](../change.saga/___quality/test-cases/core-story-acceptance-rejection.test/current.json) | Refuse acceptance without criteria |
| [core-term-context](../change.saga/___quality/test-cases/core-term-context.test/current.json) | Keep terms tied to definitions, intent and source |
| [core-term-optional-growth](../change.saga/___quality/test-cases/core-term-optional-growth.test/current.json) | Keep terminology growth optional |
| [core-term-revision-health](../change.saga/___quality/test-cases/core-term-revision-health.test/current.json) | Identify the exact defining-code pin that needs reassessment |
| [coverage-changed-code-explained-edge](../change.saga/___quality/test-cases/coverage-changed-code-explained-edge.test/current.json) | Changed code explained — edge verification |
| [coverage-changed-code-explained-negative](../change.saga/___quality/test-cases/coverage-changed-code-explained-negative.test/current.json) | Changed code explained — negative verification |
| [coverage-configure-self-hosted-saga-repositories-edge](../change.saga/___quality/test-cases/coverage-configure-self-hosted-saga-repositories-edge.test/current.json) | Configure self hosted saga repositories — edge verification |
| [coverage-configure-self-hosted-saga-repositories-negative](../change.saga/___quality/test-cases/coverage-configure-self-hosted-saga-repositories-negative.test/current.json) | Configure self hosted saga repositories — negative verification |
| [coverage-configure-self-hosted-saga-repositories-positive](../change.saga/___quality/test-cases/coverage-configure-self-hosted-saga-repositories-positive.test/current.json) | Configure self hosted saga repositories — positive verification |
| [coverage-contextual-comments-edge](../change.saga/___quality/test-cases/coverage-contextual-comments-edge.test/current.json) | Contextual comments — edge verification |
| [coverage-contextual-comments-negative](../change.saga/___quality/test-cases/coverage-contextual-comments-negative.test/current.json) | Contextual comments — negative verification |
| [coverage-delegated-ai-attribution-edge](../change.saga/___quality/test-cases/coverage-delegated-ai-attribution-edge.test/current.json) | Delegated ai attribution — edge verification |
| [coverage-delegated-ai-attribution-negative](../change.saga/___quality/test-cases/coverage-delegated-ai-attribution-negative.test/current.json) | Delegated ai attribution — negative verification |
| [coverage-design-usage-path-edge](../change.saga/___quality/test-cases/coverage-design-usage-path-edge.test/current.json) | Design usage path — edge verification |
| [coverage-design-usage-path-negative](../change.saga/___quality/test-cases/coverage-design-usage-path-negative.test/current.json) | Design usage path — negative verification |
| [coverage-host-saga-outside-target-repo-edge](../change.saga/___quality/test-cases/coverage-host-saga-outside-target-repo-edge.test/current.json) | Host saga outside target repo — edge verification |
| [coverage-host-saga-outside-target-repo-negative](../change.saga/___quality/test-cases/coverage-host-saga-outside-target-repo-negative.test/current.json) | Host saga outside target repo — negative verification |
| [coverage-host-saga-outside-target-repo-positive](../change.saga/___quality/test-cases/coverage-host-saga-outside-target-repo-positive.test/current.json) | Host saga outside target repo — positive verification |
| [coverage-parallel-authoring-edge](../change.saga/___quality/test-cases/coverage-parallel-authoring-edge.test/current.json) | Parallel authoring — edge verification |
| [coverage-parallel-authoring-negative](../change.saga/___quality/test-cases/coverage-parallel-authoring-negative.test/current.json) | Parallel authoring — negative verification |
| [coverage-plan-with-a-guide-edge](../change.saga/___quality/test-cases/coverage-plan-with-a-guide-edge.test/current.json) | Plan with a guide — edge verification |
| [coverage-plan-with-a-guide-negative](../change.saga/___quality/test-cases/coverage-plan-with-a-guide-negative.test/current.json) | Plan with a guide — negative verification |
| [coverage-plan-with-a-guide-positive](../change.saga/___quality/test-cases/coverage-plan-with-a-guide-positive.test/current.json) | Plan with a guide — positive verification |
| [coverage-product-intent-path-edge](../change.saga/___quality/test-cases/coverage-product-intent-path-edge.test/current.json) | Product intent path — edge verification |
| [coverage-product-intent-path-negative](../change.saga/___quality/test-cases/coverage-product-intent-path-negative.test/current.json) | Product intent path — negative verification |
| [coverage-read-wide-directories-edge](../change.saga/___quality/test-cases/coverage-read-wide-directories-edge.test/current.json) | Read wide directories — edge verification |
| [coverage-read-wide-directories-positive](../change.saga/___quality/test-cases/coverage-read-wide-directories-positive.test/current.json) | Read wide directories — positive verification |
| [coverage-responsive-review-reading-edge](../change.saga/___quality/test-cases/coverage-responsive-review-reading-edge.test/current.json) | Responsive review reading — edge verification |
| [coverage-responsive-review-reading-negative](../change.saga/___quality/test-cases/coverage-responsive-review-reading-negative.test/current.json) | Responsive review reading — negative verification |
| [coverage-responsive-review-reading-positive](../change.saga/___quality/test-cases/coverage-responsive-review-reading-positive.test/current.json) | Responsive review reading — positive verification |
| [coverage-reverse-impact-edge](../change.saga/___quality/test-cases/coverage-reverse-impact-edge.test/current.json) | Reverse impact — edge verification |
| [coverage-reverse-impact-negative](../change.saga/___quality/test-cases/coverage-reverse-impact-negative.test/current.json) | Reverse impact — negative verification |
| [coverage-reverse-impact-positive](../change.saga/___quality/test-cases/coverage-reverse-impact-positive.test/current.json) | Reverse impact — positive verification |
| [coverage-review-decision-edge](../change.saga/___quality/test-cases/coverage-review-decision-edge.test/current.json) | Review decision — edge verification |
| [coverage-review-decision-negative](../change.saga/___quality/test-cases/coverage-review-decision-negative.test/current.json) | Review decision — negative verification |
| [coverage-see-plans-from-stories-edge](../change.saga/___quality/test-cases/coverage-see-plans-from-stories-edge.test/current.json) | See plans from stories — edge verification |
| [coverage-see-plans-from-stories-negative](../change.saga/___quality/test-cases/coverage-see-plans-from-stories-negative.test/current.json) | See plans from stories — negative verification |
| [coverage-see-plans-from-stories-positive](../change.saga/___quality/test-cases/coverage-see-plans-from-stories-positive.test/current.json) | See plans from stories — positive verification |
| [coverage-show-plan-prototypes-edge](../change.saga/___quality/test-cases/coverage-show-plan-prototypes-edge.test/current.json) | Show plan prototypes — edge verification |
| [coverage-show-plan-prototypes-negative](../change.saga/___quality/test-cases/coverage-show-plan-prototypes-negative.test/current.json) | Show plan prototypes — negative verification |
| [coverage-show-plan-prototypes-positive](../change.saga/___quality/test-cases/coverage-show-plan-prototypes-positive.test/current.json) | Show plan prototypes — positive verification |
| [coverage-source-or-companion-edge](../change.saga/___quality/test-cases/coverage-source-or-companion-edge.test/current.json) | Source or companion — edge verification |
| [coverage-source-or-companion-negative](../change.saga/___quality/test-cases/coverage-source-or-companion-negative.test/current.json) | Source or companion — negative verification |
| [coverage-structured-ai-contract-edge](../change.saga/___quality/test-cases/coverage-structured-ai-contract-edge.test/current.json) | Structured ai contract — edge verification |
| [coverage-structured-ai-contract-negative](../change.saga/___quality/test-cases/coverage-structured-ai-contract-negative.test/current.json) | Structured ai contract — negative verification |
| [coverage-understand-a-task-edge](../change.saga/___quality/test-cases/coverage-understand-a-task-edge.test/current.json) | Understand a task — edge verification |
| [coverage-understand-a-task-negative](../change.saga/___quality/test-cases/coverage-understand-a-task-negative.test/current.json) | Understand a task — negative verification |
| [coverage-understand-a-task-positive](../change.saga/___quality/test-cases/coverage-understand-a-task-positive.test/current.json) | Understand a task — positive verification |
| [coverage-visual-annotation-edge](../change.saga/___quality/test-cases/coverage-visual-annotation-edge.test/current.json) | Visual annotation — edge verification |
| [coverage-visual-annotation-negative](../change.saga/___quality/test-cases/coverage-visual-annotation-negative.test/current.json) | Visual annotation — negative verification |
| [coverage-visual-technical-explanation-edge](../change.saga/___quality/test-cases/coverage-visual-technical-explanation-edge.test/current.json) | Visual technical explanation — edge verification |
| [coverage-visual-technical-explanation-negative](../change.saga/___quality/test-cases/coverage-visual-technical-explanation-negative.test/current.json) | Visual technical explanation — negative verification |
| [inventory-all-kind-context-matrix](../change.saga/___quality/test-cases/inventory-all-kind-context-matrix.test/current.json) | Discover all inventory kinds and preserve their selected revision context |
| [inventory-baseline-boundaries](../change.saga/___quality/test-cases/inventory-baseline-boundaries.test/current.json) | Do not infer newness or hide conflicting definitions |
| [inventory-bounded-coverage](../change.saga/___quality/test-cases/inventory-bounded-coverage.test/current.json) | Measure bounded inventory coverage with exact owners |
| [inventory-code-free-proposal](../change.saga/___quality/test-cases/inventory-code-free-proposal.test/current.json) | Create and reference a proposal before implementation |
| [inventory-definition-query](../change.saga/___quality/test-cases/inventory-definition-query.test/current.json) | Read canonical definitions, exact code and stale link health |
| [inventory-entity-progressive-detail](../change.saga/___quality/test-cases/inventory-entity-progressive-detail.test/current.json) | Follow an ERD entity to its feature behavior and code |
| [inventory-erd-authored-composition](../change.saga/___quality/test-cases/inventory-erd-authored-composition.test/current.json) | Review the ERD as an authored architectural explanation |
| [inventory-erd-cross-surface-status](../change.saga/___quality/test-cases/inventory-erd-cross-surface-status.test/current.json) | Compare entity and relationship states across all reading surfaces |
| [inventory-erd-entity-meaning](../change.saga/___quality/test-cases/inventory-erd-entity-meaning.test/current.json) | Read logical payloads, persisted records and declared relationships |
| [inventory-erd-entry-overlay](../change.saga/___quality/test-cases/inventory-erd-entry-overlay.test/current.json) | Open the application ERD and compare a proposed overlay |
| [inventory-erd-query-handoff](../change.saga/___quality/test-cases/inventory-erd-query-handoff.test/current.json) | Retrieve design-specific ERD changes and their implementation context |
| [inventory-implementation-history](../change.saga/___quality/test-cases/inventory-implementation-history.test/current.json) | Record implementation while preserving the committed proposal |
| [inventory-inheritance-health](../change.saga/___quality/test-cases/inventory-inheritance-health.test/current.json) | Keep stale selections visible while excluding them from coverage |
| [inventory-inheritance-provenance](../change.saga/___quality/test-cases/inventory-inheritance-provenance.test/current.json) | Expose inherited ownership and unresolved selection paths |
| [inventory-inherited-subset](../change.saga/___quality/test-cases/inventory-inherited-subset.test/current.json) | Credit only selected code through declared inventory paths |
| [inventory-no-approval-side-effects](../change.saga/___quality/test-cases/inventory-no-approval-side-effects.test/current.json) | Implementation and coverage do not grant approval |
| [inventory-public-roadmap](../change.saga/___quality/test-cases/inventory-public-roadmap.test/current.json) | Query explicit proposals independently from comparison newness |
| [inventory-query-usages](../change.saga/___quality/test-cases/inventory-query-usages.test/current.json) | Follow declared reverse usages to their implementation Items |
| [inventory-reject-bad-delivery](../change.saga/___quality/test-cases/inventory-reject-bad-delivery.test/current.json) | Reject unsupported implementation assertions |
| [inventory-review-saved-view](../change.saga/___quality/test-cases/inventory-review-saved-view.test/current.json) | Carry canonical inventory pins and code selections into review |
| [inventory-stale-coverage](../change.saga/___quality/test-cases/inventory-stale-coverage.test/current.json) | Exclude stale and conflicting evidence from current coverage |
| [inventory-successor-roadmap](../change.saga/___quality/test-cases/inventory-successor-roadmap.test/current.json) | Keep a proposed successor discoverable after delivery |
| [inventory-technical-cardinality](../change.saga/___quality/test-cases/inventory-technical-cardinality.test/current.json) | Preserve one, many and optional association endpoints |
| [inventory-technical-data-movement](../change.saga/___quality/test-cases/inventory-technical-data-movement.test/current.json) | Follow directed labeled application flows |
| [inventory-technical-runtime-infrastructure](../change.saga/___quality/test-cases/inventory-technical-runtime-infrastructure.test/current.json) | Read the actual local runtime infrastructure |
| [inventory-unreferenced-choice](../change.saga/___quality/test-cases/inventory-unreferenced-choice.test/current.json) | Ask for reconciliation of existing unreferenced entities |
| [inventory-whiteboard-independent-history](../change.saga/___quality/test-cases/inventory-whiteboard-independent-history.test/current.json) | Publish named whiteboards without changing their siblings |
| [inventory-whiteboard-stale-parent](../change.saga/___quality/test-cases/inventory-whiteboard-stale-parent.test/current.json) | Separate complete whiteboard publication from relative diagram edits |
| [plans-agents-keep-plan-current](../change.saga/___quality/test-cases/plans-agents-keep-plan-current.test/current.json) | An agent keeps a Plan current through the CLI |
| [plans-compare-plan-with-reviews](../change.saga/___quality/test-cases/plans-compare-plan-with-reviews.test/current.json) | A Plan and its Reviews read side by side |
| [plans-draft-design-in-the-plan](../change.saga/___quality/test-cases/plans-draft-design-in-the-plan.test/current.json) | A Plan holds its design before the code exists |
| [plans-find-plans-in-their-section](../change.saga/___quality/test-cases/plans-find-plans-in-their-section.test/current.json) | Plans have their own section and identity |
| [plans-hide-done-plans](../change.saga/___quality/test-cases/plans-hide-done-plans.test/current.json) | Delivered Plans are set aside and frozen |
| [plans-link-tasks-to-stories](../change.saga/___quality/test-cases/plans-link-tasks-to-stories.test/current.json) | Every Task reaches a story |
| [plans-one-way-to-plan](../change.saga/___quality/test-cases/plans-one-way-to-plan.test/current.json) | One way to plan work |
| [plans-plan-with-a-guide](../change.saga/___quality/test-cases/plans-plan-with-a-guide.test/current.json) | The guide names what is not ready |
| [plans-see-plans-from-stories](../change.saga/___quality/test-cases/plans-see-plans-from-stories.test/current.json) | Features list the Plans touching them |
| [plans-show-plan-prototypes](../change.saga/___quality/test-cases/plans-show-plan-prototypes.test/current.json) | A Plan holds several prototypes |
| [plans-size-tasks-small](../change.saga/___quality/test-cases/plans-size-tasks-small.test/current.json) | Task sizing stands out |
| [plans-understand-a-task](../change.saga/___quality/test-cases/plans-understand-a-task.test/current.json) | A Task page says where it leads and why |
| [plans-visible-peer-tasks](../change.saga/___quality/test-cases/plans-visible-peer-tasks.test/current.json) | All peer Tasks remain readable while dependencies and checkpoints order work |
| [quality-e2e-omission-counts](../change.saga/___quality/test-cases/quality-e2e-omission-counts.test/current.json) | Distinguish E2E omissions from definition and instruction coverage |
| [quality-execution-selection](../change.saga/___quality/test-cases/quality-execution-selection.test/current.json) | Select and emit authored suite instructions |
| [review-added-records](../change.saga/___quality/test-cases/review-added-records.test/current.json) | Classify records introduced after the comparison base |
| [review-annotation-participant-author](../change.saga/___quality/test-cases/review-annotation-participant-author.test/current.json) | Show an annotation and its author to another participant |
| [review-annotation-source-immutable](../change.saga/___quality/test-cases/review-annotation-source-immutable.test/current.json) | Leave original visual bytes unchanged after annotation edits |
| [review-canonical-repository](../change.saga/___quality/test-cases/review-canonical-repository.test/current.json) | Initialize portable source identity without transport credentials |
| [review-code-chain-impact](../change.saga/___quality/test-cases/review-code-chain-impact.test/current.json) | Propagate code impact without claiming Saga records were edited |
| [review-companion-cursor](../change.saga/___quality/test-cases/review-companion-cursor.test/current.json) | Record the exact commit documented by a companion Saga |
| [review-companion-source-delta](../change.saga/___quality/test-cases/review-companion-source-delta.test/current.json) | Read source changes from the intended checkout while Saga lives in a separate repository |
| [review-decision-author](../change.saga/___quality/test-cases/review-decision-author.test/current.json) | Keep a committed human decision attributed to its author |
| [review-decision-code-stale](../change.saga/___quality/test-cases/review-decision-code-stale.test/current.json) | Name the exact changed code that invalidates a decision |
| [review-decision-replacement-history](../change.saga/___quality/test-cases/review-decision-replacement-history.test/current.json) | Replace an approval with changes requested without losing the approval |
| [review-decision-slide-stale](../change.saga/___quality/test-cases/review-decision-slide-stale.test/current.json) | Name a changed slide that invalidates a decision |
| [review-decision-unreadable](../change.saga/___quality/test-cases/review-decision-unreadable.test/current.json) | Report unknown currency when the decision commit or head is unreadable |
| [review-delegated-provenance](../change.saga/___quality/test-cases/review-delegated-provenance.test/current.json) | Display both an AI reviewer and its human principal |
| [review-deprecation-reason](../change.saga/___quality/test-cases/review-deprecation-reason.test/current.json) | Show the authored reason and explicitly chosen replacement |
| [review-deprecation-withdrawal](../change.saga/___quality/test-cases/review-deprecation-withdrawal.test/current.json) | Withdraw current guidance while preserving its assertion |
| [review-exact-deprecation](../change.saga/___quality/test-cases/review-exact-deprecation.test/current.json) | Distinguish explicit deprecated code from related code and neighboring lines |
| [review-freehand](../change.saga/___quality/test-cases/review-freehand.test/current.json) | Draw a freehand mark on a review slide |
| [review-history-multiple-and-dirty](../change.saga/___quality/test-cases/review-history-multiple-and-dirty.test/current.json) | Distinguish committed event history from uncommitted record changes |
| [review-history-replacement](../change.saga/___quality/test-cases/review-history-replacement.test/current.json) | Read the introducing replacement event and reopen its comparison |
| [review-human-provenance](../change.saga/___quality/test-cases/review-human-provenance.test/current.json) | Show the human actor on a human-authored action |
| [review-implementation-opening](../change.saga/___quality/test-cases/review-implementation-opening.test/current.json) | Open the first slide from a feature Implementation section |
| [review-item-comment](../change.saga/___quality/test-cases/review-item-comment.test/current.json) | Attach a comment to an exact review Item |
| [review-item-exact-code-pin](../change.saga/___quality/test-cases/review-item-exact-code-pin.test/current.json) | Attach exact committed source evidence to an addressable Item |
| [review-item-only-intent](../change.saga/___quality/test-cases/review-item-only-intent.test/current.json) | Reject broad visual intent links and accept exact Item links |
| [review-merge-base](../change.saga/___quality/test-cases/review-merge-base.test/current.json) | Resolve a diverged comparison to its actual merge base |
| [review-observe](../change.saga/___quality/test-cases/review-observe.test/current.json) | Observe the selected committed head without comparison layers |
| [review-presentation](../change.saga/___quality/test-cases/review-presentation.test/current.json) | Present and exit while retaining the active slide |
| [review-raster-html-sandbox](../change.saga/___quality/test-cases/review-raster-html-sandbox.test/current.json) | Accept raster slides and sandbox interactive HTML |
| [review-repository-mismatch](../change.saga/___quality/test-cases/review-repository-mismatch.test/current.json) | Refuse a different source repository unless override is explicit |
| [review-retired-replacement-history](../change.saga/___quality/test-cases/review-retired-replacement-history.test/current.json) | Retire a replaced slide while retaining its replacement context |
| [review-revised-record-and-pin](../change.saga/___quality/test-cases/review-revised-record-and-pin.test/current.json) | Separate a revised story from the relation pinned to its previous revision |
| [review-slide-comment](../change.saga/___quality/test-cases/review-slide-comment.test/current.json) | Attach an ordinary discussion to a whole review slide |
| [review-source-relocation](../change.saga/___quality/test-cases/review-source-relocation.test/current.json) | Resolve the same Item evidence from companion and in-repository layouts |
| [review-story-details-stale-invalid](../change.saga/___quality/test-cases/review-story-details-stale-invalid.test/current.json) | Expose stale and invalid Item intent links |
| [review-story-summary-scope](../change.saga/___quality/test-cases/review-story-summary-scope.test/current.json) | Count distinct exact-Item stories and isolate legacy links |
| [review-svg-html-authoring](../change.saga/___quality/test-cases/review-svg-html-authoring.test/current.json) | Accept SVG and HTML implementation slides |
| [review-thread-reopen-history](../change.saga/___quality/test-cases/review-thread-reopen-history.test/current.json) | Reopen a resolved thread without losing ordered discussion |
| [review-thread-reply-resolve](../change.saga/___quality/test-cases/review-thread-reply-resolve.test/current.json) | Reply to an Item thread and resolve it |
| [review-worktree-refusal](../change.saga/___quality/test-cases/review-worktree-refusal.test/current.json) | Reject WORKTREE and explain how to compare committed work |
| [whiteboard-evidence-boundaries](../change.saga/___quality/test-cases/whiteboard-evidence-boundaries.test/current.json) | Keep comparison, subset and historical evidence boundaries visible |
| [whiteboard-evidence-rejections](../change.saga/___quality/test-cases/whiteboard-evidence-rejections.test/current.json) | Reject missing saved context and invalid whiteboard evidence publication |

## Assertion audit boundaries

The independent worktrees were integrated into this feature branch. Their source allocations cover all 47 spec files, without overlapping writes to canonical definitions. These audit notes explain why adjacent behavior or fixture setup was not credited as a complete step:

- [Product and Plans](quality-e2e-audit/product-plans.md): 12 spec files, 10 mapped cases, 20 steps; includes Quality’s cross-story scenario.
- [Review](quality-e2e-audit/review.md): 16 spec files, 10 mapped cases, 20 steps; decisions, annotations and implementation decks.
- [Technical design](quality-e2e-audit/technical.md): 8 spec files, 8 mapped cases, 13 steps; inventory, ERD and whiteboard context.
- [Reader and process boundaries](quality-e2e-audit/reader.md): 11 spec files, 1 mapped case, 2 steps; includes explicit unmatched browser/security/navigation coverage.

Known examples remain explicit: a directory test pans programmatically rather than delivering the required touch gesture; a Plan essay is asserted in a drawer rather than on the required Task page; and opening a technical section shows an overview while an older case expects the first slide. Those are mapping/intent differences to assess, not permission to infer coverage. Exact product-code pins that already existed were preserved; missing pins were not fabricated. Historical runs and evidence were neither removed nor silently repinned.
