# Reader, navigation and process-boundary E2E mapping

This audit compares the existing canonical case steps with the actual assertions
at source commit `20d88951829db1b5f032b90cb63defc4f4bf96c2`. It documents automation;
it does not execute tests or record their outcomes. Exact evidence is added beside
the existing case, with its current content digest and stable step IDs.

## Verified existing-case mapping

| E2E scenario | Canonical case and steps | Assertion evidence | Remaining boundary |
| --- | --- | --- | --- |
| The real CLI distinguishes complete implementation coverage from missing story coverage | [contracts-coverage-result-codes](../../change.saga/___quality/test-cases/contracts-coverage-result-codes.test/current.json): `complete`, `gap` | [cli.spec.ts](../../e2e/tests/cli.spec.ts), lines 85–151; implementation-only check returns 0, adding stories returns 3 | `untrusted` requires the duplicate-ID health fixture; rejecting an empty-title Saga when serving is a different scenario |

The entry is one real subprocess E2E scenario with two canonical step mappings.
A containing-file selector can run it alongside other tests in `cli.spec.ts`.
Additional canonical cases and stories may share an entry when their actual
assertions support it; this audit imposes no one-test/one-story ownership rule.

## Complete allocated-source audit

| E2E source | Observed automation | Mapping boundary |
| --- | --- | --- |
| [accessibility.spec.ts](../../e2e/tests/accessibility.spec.ts) | Real tabs, keyboard movement, inert closed drawers, focus return and axe scans | No existing canonical case specifies this complete accessibility walkthrough; do not substitute the test for unrelated inventory or coverage obligations |
| [bounded-surfaces.spec.ts](../../e2e/tests/bounded-surfaces.spec.ts) | Browser fault injection for building snapshots, bounded hunk/context loading, cancellation, repeated cursors and coverage direction | Query-cursor cases concern a different public contract. Responsive-reading cases additionally require multiple independently filtered references and current source context; individual mocked responses are not credited as the whole canonical step |
| [cli.spec.ts](../../e2e/tests/cli.spec.ts) | Real binary/repositories: exact code-location rejection and positive controls, claims, source identity refusal and coverage exit codes | Only `complete` and `gap` above are complete matching steps. Canonical query-schema matrices, source relocation and companion-cursor assertions are stronger than the assertions here |
| [directory-width.spec.ts](../../e2e/tests/directory-width.spec.ts) | 390px touch-emulation layout, programmatic table panning, real keyboard scrolling and desktop widths | `coverage-read-wide-directories-*` calls for keyboard **and touch** scrolling; the test sets scroll positions rather than delivering a touch gesture. This partial match is not promoted to complete step coverage |
| [documentation.spec.ts](../../e2e/tests/documentation.spec.ts) | Observe/compare reading lacks review controls; reading history and changing views preserve both repositories | Coverage-no-verdict cases require check/status/query projections and decision comparisons, not only absence of browser controls. The browser contract remains available for a focused canonical case |
| [htmx-navigation.spec.ts](../../e2e/tests/htmx-navigation.spec.ts) | Kept-shell link navigation, sidebar/history restoration, refresh equivalence, changed Saga navigation and external-port escape | No complete existing case describes this full navigation contract; do not credit unrelated feature lifecycle, source-history or current-record cases |
| [large-navigation.spec.ts](../../e2e/tests/large-navigation.spec.ts) | A real 104-slide fixture checks hidden requests, active-frame bounds, navigation smoke ceilings and last-slide deep links | Large-navigation bounds do not alone implement the canonical responsive-code-reading step's independently filtered references |
| [navigation.spec.ts](../../e2e/tests/navigation.spec.ts) | Linked code/coverage round trips, wide code paths, Markdown/SVG/raster/interactive fragments and opaque-origin HTML | Existing slide-authoring cases use different authoring endpoints and stronger sandbox/identity assertions; rendering a fragment is not credited as creating each slide format |
| [page-loading.spec.ts](../../e2e/tests/page-loading.spec.ts) | A held real navigation response exposes and clears a loading indicator and `aria-busy` | No complete existing canonical step specifies this loading-state interaction |
| [performance.spec.ts](../../e2e/tests/performance.spec.ts) | Real large-fixture payload bounds and lazy chapter, coverage and linked-code loading | Current case `bounded-current-reads` also requires independently filtered references to the same file. One opened reference and exact row identity do not establish that whole obligation |
| [security.spec.ts](../../e2e/tests/security.spec.ts) | Real HTTP/process boundaries reject removed write endpoints, foreign origins/hosts, malformed/out-of-range code locations, filesystem disclosure and non-loopback serving | Do not relabel these as unit tests or silently assign them to stronger unrelated scenarios. Existing repository-mismatch cases additionally require credential-bearing origin refusal and comparison override; the neighboring CLI test overrides a cover write instead |

These are documentation gaps, not failed executions or claims that the behaviors
lack automated checks. Existing unit/integration evidence remains intact. A later
step can author focused canonical scenarios for the unmatched E2E behavior and
explicitly connect them to current intent, or strengthen a test to meet an
existing complete canonical step.
