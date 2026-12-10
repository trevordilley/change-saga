# Product and Plan E2E assertion audit

Baseline source: `20d88951829db1b5f032b90cb63defc4f4bf96c2`. This is implementation documentation for later controlled proof, not an execution report. No suite, runner setup, emitted instructions or synthetic result was executed. The read-only shared CLI was used against this isolated worktree’s `change.saga`.

The public `query quality --limit 500` projection returned all **234** project cases in one snapshot (`has_more: false`). The catalog was screened for related cases, whose current step actions/outcomes were compared with the allocated assertion bodies and relevant fixtures. No applicable `AGENTS.md` was present in this checkout or its ancestor directories. The Change Saga skill, `references/quality.md`, `references/raw-data.md`, the v5 persisted evidence schema and `e2e/README.md` governed authoring.

**Result:** 20 complete stable steps in 10 canonical cases, represented by 19 independent evidence facts and 7 real scenario/suite entries across 6 file selectors. The other 6 allocated files have no complete canonical-step association. The relevant current-definition gap inventory below contains 95 unsupported steps. These are limits of this source allocation, not claims that other allocated specs or lower test layers lack coverage.

Cases and their existing `verifies` relations remain unchanged, including many-to-many story associations. New evidence pins the public current case digest; old evidence is untouched and may remain stale. No relevant existing implementation-under-test evidence was available on the 10 mapped cases, so no product pins were invented or refreshed. All new facts have empty `supersedes`, `verifications` and `citations` arrays and role `test_implementation`.

## Why these are E2E implementations

`e2e/support/global-setup.ts:10–17` builds the real CLI; it was inspected, not invoked. `fixture-builder.ts:61–76` invokes that binary, `158–180` commits deterministic source, `183–244` creates a companion Saga, and `250–283` spawns the real loopback server with exact source checkout context. `286–305` gives each scenario fresh repositories. The `saga` fixture in `support/test.ts:38–49` opens the feature URL in the browser; `sagaRepositories` scenarios start the real server explicitly. Source pins here name this repository’s immutable assertion code, not the synthetic runtime fixture commit.

Fixtures matter to interpretation: `fixture-builder.ts:175` defines `Greeting(name string)` as a function; `200` attaches the greeting term to lines 3–5; `224–229` creates the criterion-free Tide Charts story. `plans.spec.ts:161–190` creates a done Task with exact code and an essay for drawer tests. `plan-reader.spec.ts:10–13,65–78` authors the Plan and native relationship diagram. None of those setup writes independently proves its later assertion outcome.

Explicit Playwright selectors are containing-file regexes relative to `e2e`, such as `tests/plans\.spec\.ts$`. The parent may deduplicate identical file selectors. The two Plan scenarios retain separate entries with one shared file selector; the native-model entry deliberately represents the file suite’s separate assessed/native/prose variants. A scenario can map several cases; entries are never duplicated by story.

## Every allocated scenario

Locations refer to the baseline above. “Adjacent” means useful existing coverage whose complete current canonical step is not asserted. Screenshots and accessibility scans do not supply missing functional assertions.

### `e2e/tests/feature-list.spec.ts`

| Assertion body | Scenario | Mapping or limit |
| --- | --- | --- |
| 19–65 | @critical lists every feature and opens only the one being read | Sidebar feature rows and active feature; no exact canonical step. |
| 67–84 | the open feature follows the page, and no reading preference is stored | Page-owned open state and cookie absence; no exact canonical step. |
| 86–115 | @critical the list is plain links, so it works with JavaScript disabled | JavaScript-disabled links, empty feature and Features directory; no exact canonical step. |

### `e2e/tests/feature-organization.spec.ts`

| Assertion body | Scenario | Mapping or limit |
| --- | --- | --- |
| 4–51 | shared labels and milestones group built and planned features independently | Four core-feature-grouping steps supported. Shared-label/milestone record identity and stronger grouping variants remain gaps. |

### `e2e/tests/feature-themes.spec.ts`

| Assertion body | Scenario | Mapping or limit |
| --- | --- | --- |
| 4–81 | product themes preserve shared feature links, grouping preference and rationale navigation | Theme duplication, rationale deck, Features preference and navigation; adjacent coverage only. |

### `e2e/tests/plan-reader.spec.ts`

| Assertion body | Scenario | Mapping or limit |
| --- | --- | --- |
| 15–55 | Plan entity baselines link exact repeated appearances in the overall ERD | Entity baseline/overall-ERD appearances; exact-erd requires additional relationship/no-role variants. |
| 80–131 | Data Model shows assessed changes and distinguishes unassessed from no changes | Native, unassessed and explicit no-change Data Model variants; combined with the next scenario implements native-model. |
| 133–144 | an existing prose assessment stays intact and asks for an authored whiteboard | Prose-only missing visual; completes the native-model file-suite mapping. |
| 146–159 | Stories use a green column in both themes and retain keyboard interaction | Green story band and keyboard drawer; no exact canonical step. |
| 161–179 | slide Task references deduplicate and both Task surfaces link to every slide | Task-to-slide reverse links, deduplication and legacy hash redirect; no full current canonical step. |
| 181–226 | Assumptions and Expectations collect human premises and consequences without inferring answers or success | Synthetic human assumptions, none, refutation, Task links and unverified outcome; escaping variant absent. |

### `e2e/tests/plans.spec.ts`

| Assertion body | Scenario | Mapping or limit |
| --- | --- | --- |
| 16–37 | checkpoint gates hold later tasks without hiding any work | Checkpoint hold/visible peers; current gated-board also requires old fold parameters. |
| 39–59 | Plan sections are sidebar links and browser history preserves them | Plan section links and history; no exact standalone canonical step. |
| 61–82 | selecting a node on Tasks marks its path and shows its detail | Plan-owned Task containment supported; selection and chain assertions are additional behavior. |
| 84–108 | a Task's page highlights its chain while keeping independent work visible | Independent board work and selection; selected-task readiness matrix absent. |
| 110–144 | a Plan opens on its essay, and a slide's Tasks appear in a slide-out | Phase rail and two completion/progress steps supported; listed Task link is not asserted. |
| 146–158 | a record link in an essay opens that record's page | Record URN essay link and missing-record 404; no exact canonical step. |
| 193–236 | a Plan slide's node highlights, opens its Task, and its code opens in the drawer | Node Task/story drawers, done state, essay and code; Task-page essay requirement is not asserted. |
| 238–268 | a Task's references open from its page and the board, and an unreadable one says so | Code drawer from board and Task page; corrupt saved commit is readable as error, but no full current code-authoring/line-shift case. |
| 271–291 | inline Plan essay images load by short ID and full Plan slide URN | Inline slide images by ID/URN and annotation navigation; no exact current canonical step. |

### `e2e/tests/quality-definitions.spec.ts`

| Assertion body | Scenario | Mapping or limit |
| --- | --- | --- |
| 6–120 | Roadmap verification gains step evidence on the same case without run outcomes | Four planned-case enrichment steps plus inert-command and definition-staleness steps supported. |
| 123–153 | Quality lists focused positive, negative, and edge definitions | Positive/negative/edge case labels and planned outcomes; no accepted-criterion policy/coverage matrix. |

### `e2e/tests/reading-surfaces.spec.ts`

| Assertion body | Scenario | Mapping or limit |
| --- | --- | --- |
| 4–61 | product context and test walkthroughs remain readable across themes and narrow screens | Theme/persona/term/test reading surfaces, native disclosure and mobile width; no exact canonical step. |

### `e2e/tests/requirements.spec.ts`

| Assertion body | Scenario | Mapping or limit |
| --- | --- | --- |
| 6–62 | requirements remain canonical while stories and criteria get dedicated review targets | Canonical story/criterion targets and progressive details; no full current canonical case step. |
| 64–106 | an active requirement opens its implementation Item and exact linked source | Accepted criterion to exact Item and code drawer path; not the design/Task/verification query fixture. |
| 108–141 | retired stories and criteria distinguish explicit replacements from prose | Retired intent explicitly linked replacement vs prose; no exact current canonical step. |

### `e2e/tests/roadmap.spec.ts`

| Assertion body | Scenario | Mapping or limit |
| --- | --- | --- |
| 4–52 | Roadmap reuses feature essays, stories and themes and preserves links when built | Planning context, collection promotion and priority-order steps supported; full identity/design/prototype preservation remains unsupported. |

### `e2e/tests/section-directories.spec.ts`

| Assertion body | Scenario | Mapping or limit |
| --- | --- | --- |
| 11–76 | @critical every section header opens its page rather than only expanding | Project directory headers and desktop columns; no narrow scroll-region case. |
| 78–105 | a deck's header opens its essay and retains direct slide links | Technical header opens an overview, then explicit first-slide selection; incompatible with canonical first-slide-on-header requirement. |
| 107–146 | @critical a directory filters as it is typed into, and without JavaScript too | Live filter, empty/reset state, JavaScript-disabled submit and Clear; no canonical wide-scroll step. |

### `e2e/tests/story-reading.spec.ts`

| Assertion body | Scenario | Mapping or limit |
| --- | --- | --- |
| 4–72 | authored feature and story overviews lead into accessible criterion disclosures | Feature/story essays, safe story prose, criterion keyboard/hash/no-JS/mobile navigation; no complete current canonical step. |
| 74–122 | criteria have readable titles and explanations while retaining full obligations | Full criterion title/statement and safe authored prose steps supported. |

### `e2e/tests/terms.spec.ts`

| Assertion body | Scenario | Mapping or limit |
| --- | --- | --- |
| 4–45 | project destinations stay visible, and a term links its code and stories both ways | Function-based definition/alias/story/code navigation; typed-constant canonical precondition is absent. |

## Supported exact step mappings

Each row names its existing canonical case and stable step. The evidence file stores the exact baseline commit, path, inclusive lines and SHA-256 of those bytes. All case pins were obtained from the public projection. Setup omitted from a narrow code reference is described above and is not counted as its own assertion.

| Canonical case / step | Assertion locations | Assertion supporting the whole step | Evidence filename |
| --- | --- | --- | --- |
| `core-feature-grouping` / `check-independent-preferences` | `feature-organization.spec.ts:16–29` | Features label and Roadmap milestone selections remain aria-current after the member feature opens. | `e2e-product-plans-feature-organization-check-independent-preferences.json` |
| `core-feature-grouping` / `check-membership-without-copying` | `feature-organization.spec.ts:37–38` | The Roadmap label view contains exactly two links for the feature assigned two labels. | `e2e-product-plans-feature-organization-check-membership-without-copying.json` |
| `core-feature-grouping` / `check-unassigned-visible` | `feature-organization.spec.ts:18–23`, `feature-organization.spec.ts:37–39` | The milestone and label views explicitly retain No milestone and Unlabeled headings; this is not the stronger unassigned-member assertion. | `e2e-product-plans-feature-organization-check-unassigned-visible.json` |
| `core-feature-grouping` / `check-find-shared-names` | `feature-organization.spec.ts:30–36` | After both renames the member plan and both sidebar groups expose the new names. | `e2e-product-plans-feature-organization-check-find-shared-names.json` |
| `core-feature-lifecycle` / `check-planning-context` | `roadmap.spec.ts:25–33` | The planned feature is opened from Roadmap and its essay emphasis, subtext, milestone and story navigation are asserted. | `e2e-product-plans-roadmap-check-planning-context.json` |
| `core-feature-lifecycle` / `check-separate-views` | `roadmap.spec.ts:14–20`, `roadmap.spec.ts:42–45` | Before promotion the feature is in the Roadmap sidebar and absent from Features; after promotion it is in the Features directory and absent from Roadmap. | `e2e-product-plans-roadmap-check-separate-views.json` |
| `core-feature-priority` / `check-priority-order` | `roadmap.spec.ts:6–18` | CLI setup assigns priorities 2, 1 and 0, and the Roadmap row identities are asserted in 1, 2, 0 order. | `e2e-product-plans-roadmap-check-priority-order.json` |
| `core-criterion-reading` / `check-full-statement` | `story-reading.spec.ts:79–103` | The authored title and full statement are asserted on the story disclosure and dedicated criterion page. | `e2e-product-plans-story-reading-check-full-statement.json` |
| `core-criterion-reading` / `check-safe-prose` | `story-reading.spec.ts:79–97` | The CLI-authored Markdown contains emphasis and unsafe script/link payloads; the disclosure asserts emphasis and zero script/javascript-link elements. | `e2e-product-plans-story-reading-check-safe-prose.json` |
| `core-planned-case-enrichment` / `check-planned-definition` | `quality-definitions.spec.ts:19–47` | A new planned case is authored without evidence/runs, opened through Roadmap, and exposes its assertion, criterion preview and planned stage with no run surface. | `e2e-product-plans-quality-definitions-check-planned-definition.json` |
| `core-planned-case-enrichment` / `check-step-traceability` | `quality-definitions.spec.ts:60–63`, `quality-definitions.spec.ts:73–87` | The query asserts the canonical evidence URN on the assertion step; the evidence drawer opens and setup has no links. | `e2e-product-plans-quality-definitions-check-step-traceability.json` |
| `core-planned-case-enrichment` / `check-built-case-reader` | `quality-definitions.spec.ts:68–76` | The feature is promoted and its same named case opens with implementation linked displayed. | `e2e-product-plans-quality-definitions-check-built-case-reader.json` |
| `core-planned-case-enrichment` / `check-reader-identity` | `quality-definitions.spec.ts:12–17`, `quality-definitions.spec.ts:25–37`, `quality-definitions.spec.ts:60–76` | The same fixed canonical case URN is used for authoring, querying and enrichment; exact /tests/planned-check URLs are asserted before and after promotion. | `e2e-product-plans-quality-definitions-check-reader-identity.json` |
| `core-quality-definition-staleness` / `check-inert-command` | `quality-definitions.spec.ts:60–67` | After inert failed-run metadata is appended, the definition remains linked, explicit history retains failed, and the command marker does not exist. | `e2e-product-plans-quality-definitions-check-inert-command.json` |
| `core-quality-definition-staleness` / `check-definition-staleness` | `quality-definitions.spec.ts:91–108` | A title revision retains old evidence; the query, mapping, evidence section and drawers explicitly report staleness/test revision changed. | `e2e-product-plans-quality-definitions-check-definition-staleness.json` |
| `plans-map-task-dependencies` / `tasks-belong-to-plan` | `plans.spec.ts:61–81` | Two Tasks are added to the named Plan and its Tasks page asserts the direct Task, prerequisite path and story detail. This covers Plan containment, not the dependency-readiness matrix. | `e2e-product-plans-plans-tasks-belong-to-plan.json` |
| `plans-read-plan-by-phase` / `deck-groups-phases` | `plans.spec.ts:110–134` | A slide authored in First phase is reached via the Walkthrough sidebar link; its thumbnail rail contains that section. | `e2e-product-plans-plans-deck-groups-phases.json` |
| `plans-see-done-on-slides` / `done-shown-on-slide` | `plans.spec.ts:134–143` | The slide control changes from 0 of 1 to 1 of 1 after task done and reloading the Walkthrough; no slide publication follows task done. | `e2e-product-plans-plans-done-shown-on-slide.json` |
| `plans-see-done-on-slides` / `done-without-republishing` | `plans.spec.ts:134–143` | The slide control changes from 0 of 1 to 1 of 1 after task done and reloading the Walkthrough; no slide publication follows task done. | `e2e-product-plans-plans-done-shown-on-slide.json` |
| `plans-assessed-design-context` / `native-model` | `plan-reader.spec.ts:80–131`, `plan-reader.spec.ts:133–144` | The file suite covers unassessed and dry-run states, an explicitly bound native relationship with before/after/rationale, explicit no-change, and the separate prose-only missing-visual variant. | `e2e-product-plans-plan-reader-native-model.json` |

The same `done-shown-on-slide` and `done-without-republishing` assertions share one evidence record with both step IDs. No other current-definition steps inherit coverage merely because they share a case, criterion or selector.

## Unsupported current steps

The table preserves the current definitions, including stronger requirements that the existing automation does not meet. Partial conjunctions are not labeled complete. A case may retain supported steps above while its other steps remain listed here. The absence of fixture extensions needed only for these remaining steps is explicit rather than treated as supplied setup.

| Canonical case / step | Why the allocated assertions are insufficient |
| --- | --- |
| `core-feature-grouping` / `check-group-options` | feature-themes tests Theme/Persona/None only; feature-organization uses label/milestone URLs. No complete option matrix with and without themes in both collections. |
| `core-feature-grouping` / `check-story-preferences` | No allocated scenario chooses Features label plus Roadmap milestone, traverses a story, then revisits both collections. feature-themes checks only Features Persona. |
| `core-feature-grouping` / `check-canonical-group-links` | The duplicate feature-link count is asserted, but both Roadmap occurrences are not opened and compared. |
| `core-feature-grouping` / `check-unassigned-membership` | `No milestone` and `Unlabeled` heading text is checked; the unassigned feature row is not asserted under both groups. |
| `core-feature-grouping` / `check-both-directory-searches` | Neither directory is filtered separately by both renamed label and milestone names. |
| `core-feature-lifecycle` / `check-planned-design-context` | The planned story is opened, but its criterion and associated design are not followed. |
| `core-feature-lifecycle` / `check-stable-identity` | The URL/essay/story/milestone survive promotion in roadmap, but saved feature identity bytes are not compared. |
| `core-feature-lifecycle` / `check-additional-preservation` | No saved label, design and prototype links are compared after promotion; roadmap has no prototype/design setup. |
| `core-feature-lifecycle` / `check-built-design-context` | No post-promotion criterion/design traversal is asserted. |
| `core-feature-priority` / `check-equal-priority-order` | Only priorities 1, 2 and 0 are created; no equal-priority pair tests creation order. |
| `core-shared-labels` / `check-shared-definition` | The CLI assigns shared labels, but tests do not assert shared identity and absence of copied names in persisted plan records. |
| `core-shared-labels` / `check-rename-once` | feature-organization asserts the renamed plan on future and renamed sidebar group, but not every member feature page nor unchanged memberships. |
| `core-shared-labels` / `check-preserve-or-clear` | No priority-only omission preservation followed by explicit label clearing is exercised. |
| `core-shared-milestones` / `check-unassigned-target` | Sharing/renaming is setup and a member plan plus sidebar display is asserted, but no two-plan identity/no-copied-name or unchanged-reference assertion, omission inspection, or clearing scenario is present. |
| `core-shared-milestones` / `check-optional-shared-target` | Sharing/renaming is setup and a member plan plus sidebar display is asserted, but no two-plan identity/no-copied-name or unchanged-reference assertion, omission inspection, or clearing scenario is present. |
| `core-shared-milestones` / `check-rename-once` | Sharing/renaming is setup and a member plan plus sidebar display is asserted, but no two-plan identity/no-copied-name or unchanged-reference assertion, omission inspection, or clearing scenario is present. |
| `core-shared-milestones` / `check-preserve-or-clear` | Sharing/renaming is setup and a member plan plus sidebar display is asserted, but no two-plan identity/no-copied-name or unchanged-reference assertion, omission inspection, or clearing scenario is present. |
| `core-label-invalid-writes` / `check-duplicate-name` | No duplicate label, missing/cross-Saga membership refusal, unchanged-plan snapshot or existing-definition diagnostic is exercised. |
| `core-label-invalid-writes` / `check-valid-references` | No duplicate label, missing/cross-Saga membership refusal, unchanged-plan snapshot or existing-definition diagnostic is exercised. |
| `core-label-invalid-writes` / `check-duplicate-diagnostic` | No duplicate label, missing/cross-Saga membership refusal, unchanged-plan snapshot or existing-definition diagnostic is exercised. |
| `core-label-replacement` / `check-nonempty-replacement` | No replacement of a nonempty label set is exercised. |
| `core-milestone-invalid-references` / `check-valid-references` | No invalid or foreign milestone assignment and unchanged-plan assertion is exercised. |
| `core-milestone-invalid-references` / `check-foreign-milestone` | No invalid or foreign milestone assignment and unchanged-plan assertion is exercised. |
| `core-story-acceptance` / `check-draft-without-criteria` | The fixture creates a criterion-free story and reading scenarios load it, but none asserts its proposed lifecycle; canonical state outcome is not fully asserted. |
| `core-story-acceptance-rejection` / `check-acceptance-requires-criterion` | No acceptance request on a criterion-free story and unchanged-proposed-state assertion is exercised. |
| `core-requirement-ownership` / `check-feature-in-query` | requirements tests browser targets; no feature-filtered requirements query asserts exclusive rows and owning feature. |
| `core-criterion-prose-preservation` / `check-preservation` | story-reading supplies criterion prose once; omission, sibling preservation and explicit clearing are not asserted. |
| `core-criterion-prose-currency` / `check-reassess` | No title/overview/subtext currency matrix with unchanged sibling pins is exercised. |
| `core-criterion-verifies-currency` / `check-criterion-pin` | quality-definitions changes the test case title, not the referenced criterion, and never deliberately repins verifies. |
| `core-criterion-verifies-currency` / `check-conscious-repin` | quality-definitions changes the test case title, not the referenced criterion, and never deliberately repins verifies. |
| `core-term-context` / `check-term-context` | terms asserts name, definition, alias, story navigation and exact function source. The canonical fixture requires a named typed constant; the shared fixture has Greeting(name string), so this is an adjacent function-based variant rather than the complete canonical scenario. |
| `core-term-context` / `check-code-currency` | No defining-constant rename, stale health finding and consciously reassessed references are exercised. |
| `core-term-optional-growth` / `check-optional-suggestions` | No enum-value addition or optional-growth next-action comparison is exercised. |
| `core-term-revision-health` / `check-affected-term-revision` | No changed defining constant and exact stale-owner finding is exercised. |
| `core-quality-history-separation` / `check-history-boundary` | quality-definitions asserts failed in explicit history and absence of historical summary/command in the reader, but never asserts that the definition query contains no run fields. This partial conjunction is not complete evidence. |
| `core-case-immutable-enrichment` / `check-immutable-enrichment` | Definition bytes are compared after evidence addition, but the canonical content-edit plus explicitly superseding replacement-evidence sequence is not exercised. |
| `core-evidence-enrichment-history` / `check-evidence-provenance` | The definition stays byte-identical after enrichment and old evidence becomes stale, but no superseding replacement evidence is appended and complete exact public provenance fields are not compared. |
| `core-evidence-enrichment-history` / `check-exposed-provenance-fields` | The definition stays byte-identical after enrichment and old evidence becomes stale, but no superseding replacement evidence is appended and complete exact public provenance fields are not compared. |
| `core-case-removed-step-id` / `check-step-id-reuse` | No remove/reintroduce-step sequence or old-digest retention assertion is exercised. |
| `core-definition-step-mapping` / `check-specific-mapping` | The fixture has explicit assertion criteria, but no remapping to a different criterion and both resulting mapping diagnostics is exercised. |
| `core-definition-coverage` / `check-required-kinds` | quality-definitions renders all three kinds, but does not inspect accepted-criterion required-kind gaps or compare full status after removing runs. |
| `core-definition-coverage` / `check-planned-without-runs` | quality-definitions renders all three kinds, but does not inspect accepted-criterion required-kind gaps or compare full status after removing runs. |
| `core-definition-known-uncertainty` / `check-known-reasons` | Case-revision staleness alone does not cover the missing/excluded/stale-verifies fixture and original/current pins. |
| `core-definition-remaining-states` / `check-definition-state-matrix` | No complete inactive/invalid/conflicted/disallowed/stale definition-state matrix is exercised. |
| `core-quality-policies` / `check-default-policy` | Rendering positive, negative and edge case labels is not policy coverage. No default-automation or required-kind subset matrix, accepted coverage query or explicit policy supersession is exercised. |
| `core-quality-policies` / `check-required-kinds` | Rendering positive, negative and edge case labels is not policy coverage. No default-automation or required-kind subset matrix, accepted coverage query or explicit policy supersession is exercised. |
| `core-quality-policies` / `check-default-automation-matrix` | Rendering positive, negative and edge case labels is not policy coverage. No default-automation or required-kind subset matrix, accepted coverage query or explicit policy supersession is exercised. |
| `core-quality-policies` / `check-required-kind-subsets` | Rendering positive, negative and edge case labels is not policy coverage. No default-automation or required-kind subset matrix, accepted coverage query or explicit policy supersession is exercised. |
| `core-quality-boundary` / `check-run-removal` | One failed legacy run leaves implementation_linked intact; no full-status equality after run removal or conflicting-run/proposed-lifecycle matrix is asserted. |
| `core-quality-boundary` / `check-conflicting-run-coverage` | One failed legacy run leaves implementation_linked intact; no full-status equality after run removal or conflicting-run/proposed-lifecycle matrix is asserted. |
| `core-quality-run-outcome-matrix` / `check-all-surfaces` | Only missing and failed legacy metadata appear; no all-run-state comparison across coverage/readiness/health/reader is asserted. |
| `core-quality-source-staleness` / `check-code-staleness` | quality-definitions stales the case title, not the evidence code, and retains a legacy run; no no-run stale-source coverage scenario is exercised. |
| `plans-map-task-dependencies` / `dependencies-shown-both-ways` | The board marks prerequisite/downstream classes, but both Task pages and their two dependency listings are not asserted. |
| `plans-map-task-dependencies` / `graph-shows-parallel` | No two-independent-prerequisite fixture and task list --ready before/after completion is exercised. |
| `plans-read-plan-by-phase` / `says-what-runs-together` | No assertion of parallel-phase language or refused dependency within a phase is exercised. |
| `plans-see-done-on-slides` / `slide-lists-tasks` | plans:136 checks Task row text, and plan-reader:172 checks row count. Neither asserts that the listed Task has its required Task link; reverse slide links are a different direction. |
| `plans-visible-peer-tasks` / `gated-board` | plans:16–37 checks visible Tasks/checkpoint, hold text and no fold/stretch, but never requests old fold parameters as the current step requires. |
| `plans-visible-peer-tasks` / `selected-task` | plans:84–108 checks independent opacity, downstream selection and drawer changes, but not all nodes at full opacity nor the required task list --ready before/after matrix with two independent prerequisites. |
| `plans-assessed-design-context` / `assumption-states` | plan-reader:181–226 distinguishes uncollected/explicit none, links Tasks, preserves synthetic input, refutes a premise and keeps outcomes unverified. It never supplies escaped statement payloads, so the full current step is unsupported. |
| `plans-assessed-design-context` / `exact-erd` | plan-reader:15–55 tests repeated entity appearances, stale definition and an unbound board. It does not test relationship matches or absence of an assigned overall ERD, both required by the current step. |
| `plans-understand-a-task` / `task-names-story` | The prerequisite Task page keeps a board chain visible, but does not assert no-direct-story text and onward links. |
| `plans-understand-a-task` / `task-has-essay` | plans:214 asserts the essay in a node drawer; plans:250 opens the Task page but asserts only a code label. No Task-page essay assertion exists. |
| `coverage-understand-a-task-positive` / `task-cites-code` | The Task page code link opens and the authored label is checked, but no Task-page assertion verifies the intended exact pinned source context (file/range/source bytes). The stronger page-to-exact-code outcome is not complete. |
| `coverage-understand-a-task-negative` / `task-cites-code` | The test corrupts an existing saved commit to test an unreadable drawer. It does not attempt unavailable-path/invalid-range Task authoring or assert a refusal without publication. |
| `coverage-understand-a-task-edge` / `task-cites-code` | Only one code reference is authored; no multiple-range line-shift preservation/currency scenario is exercised. |
| `plans-draft-design-in-the-plan` / `design-in-plan` | The no-code slide scenario asserts Overview visibility, not the authored overview essay; inline essay images use a code-backed Task. No missing-Task Item rejection is attempted. |
| `plans-draft-design-in-the-plan` / `tasks-carry-out-design` | The no-code slide scenario asserts Overview visibility, not the authored overview essay; inline essay images use a code-backed Task. No missing-Task Item rejection is attempted. |
| `plans-agents-keep-plan-current` / `agent-marks-done` | Task completion is by short ID only, without ready-task assertions; no full slide publish/update/print/essay plus missing-Task rejection sequence is exercised. |
| `plans-agents-keep-plan-current` / `agent-updates-plan` | Task completion is by short ID only, without ready-task assertions; no full slide publish/update/print/essay plus missing-Task rejection sequence is exercised. |
| `plans-find-plans-in-their-section` / `plans-section` | Allocated tests open Plan URLs directly; no Plans section peer/listing assertion, explicit Plan-vs-review wording, two-feature Plan query, or duplicate-ID refusal is exercised. |
| `plans-find-plans-in-their-section` / `reads-as-a-plan` | Allocated tests open Plan URLs directly; no Plans section peer/listing assertion, explicit Plan-vs-review wording, two-feature Plan query, or duplicate-ID refusal is exercised. |
| `plans-find-plans-in-their-section` / `plan-crosses-features` | Allocated tests open Plan URLs directly; no Plans section peer/listing assertion, explicit Plan-vs-review wording, two-feature Plan query, or duplicate-ID refusal is exercised. |
| `plans-find-plans-in-their-section` / `change-stays-one-plan` | Allocated tests open Plan URLs directly; no Plans section peer/listing assertion, explicit Plan-vs-review wording, two-feature Plan query, or duplicate-ID refusal is exercised. |
| `plans-hide-done-plans` / `deliver-is-explicit` | No delivery gate matrix, delivered filtering, frozen edits or delivered-page scenario is exercised. |
| `plans-hide-done-plans` / `delivered-hidden-in-reader` | No delivery gate matrix, delivered filtering, frozen edits or delivered-page scenario is exercised. |
| `plans-hide-done-plans` / `delivered-filtered-in-cli` | No delivery gate matrix, delivered filtering, frozen edits or delivered-page scenario is exercised. |
| `plans-hide-done-plans` / `delivered-stays-readable` | No delivery gate matrix, delivered filtering, frozen edits or delivered-page scenario is exercised. |
| `plans-link-tasks-to-stories` / `story-required` | Task/story nodes and transitive board paths are used, but no complete refusal/stranding matrix, story-under-feature listing, or both Task-page onward-link scenario is asserted. |
| `plans-link-tasks-to-stories` / `plan-stories-from-tasks` | Task/story nodes and transitive board paths are used, but no complete refusal/stranding matrix, story-under-feature listing, or both Task-page onward-link scenario is asserted. |
| `plans-link-tasks-to-stories` / `follow-the-chain` | Task/story nodes and transitive board paths are used, but no complete refusal/stranding matrix, story-under-feature listing, or both Task-page onward-link scenario is asserted. |
| `plans-link-tasks-to-stories` / `stranding-refused` | Task/story nodes and transitive board paths are used, but no complete refusal/stranding matrix, story-under-feature listing, or both Task-page onward-link scenario is asserted. |
| `plans-one-way-to-plan` / `one-grammar` | No removed-command refusal or legacy ___workplan/readiness scenario is exercised. |
| `plans-one-way-to-plan` / `no-old-records` | No removed-command refusal or legacy ___workplan/readiness scenario is exercised. |
| `plans-plan-with-a-guide` / `guide-names-unready-tasks` | No plan guide invocation or unsized/oversized/sized result assertions exist in these specs. |
| `plans-see-plans-from-stories` / `feature-shows-plans` | No feature-associated Plan list with unrelated Plan, association-only derivation or receiving-feature delivery scenario is exercised. |
| `plans-see-plans-from-stories` / `worked-out-from-links` | No feature-associated Plan list with unrelated Plan, association-only derivation or receiving-feature delivery scenario is exercised. |
| `plans-see-plans-from-stories` / `survives-delivery` | No feature-associated Plan list with unrelated Plan, association-only derivation or receiving-feature delivery scenario is exercised. |
| `plans-show-plan-prototypes` / `several-prototypes` | No prototype is attached to a Plan in the allocated specs. |
| `plans-size-tasks-small` / `sizing-recorded` | No sizing judgments or unsized visibility assertions are exercised. |
| `plans-size-tasks-small` / `unsized-stands-out` | No sizing judgments or unsized visibility assertions are exercised. |
| `plans-compare-plan-with-reviews` / `plan-and-reviews-link` | No linked Review pair or Plan/Review delivery comparison is exercised. |
| `plans-compare-plan-with-reviews` / `comparison-shows-differences` | No linked Review pair or Plan/Review delivery comparison is exercised. |
| `coverage-read-wide-directories-positive` / `reachable-columns` | section-directories asserts table columns at desktop; no populated narrow directory named-region keyboard and touch horizontal-scroll test exists here. |
| `coverage-read-wide-directories-edge` / `reachable-columns` | No narrow/wide/narrow focus preservation and last-column activation scenario exists here. |
| `review-implementation-opening` / `open` | section-directories:78–105 explicitly asserts a deck overview on the Technical header click and only then chooses Request enters. The canonical first-slide-on-open outcome remains an explicit incompatible requirement; it is not weakened. |

## Adjacent scenarios and unassociated files

`feature-list`, `feature-themes`, `reading-surfaces`, `requirements`, `section-directories` and `terms` are intentionally absent from executable entries. Their complete scenario inventory and limits appear above; the temporary artifact repeats an explanation for each whole unassociated file. Within mapped files, scenarios without an exact association also remain explicit in that inventory.

The notable incompatible requirement is `review-implementation-opening/open`: the current canonical definition expects the first ordered slide immediately. `section-directories.spec.ts:97–104` explicitly opens the deck overview and only then selects the first slide. This audit does not infer an accepted intent change or weaken the canonical case.

The strongest seed associations rejected after assertion inspection were `plans-visible-peer-tasks/gated-board` (old fold requests absent), `plans-understand-a-task/task-has-essay` (drawer, not Task page), `plans-see-done-on-slides/slide-lists-tasks` (text, not link), `core-quality-history-separation/check-history-boundary` (definition-query run absence not asserted), `core-shared-labels/check-rename-once` (all member pages/membership preservation not asserted) and `core-term-context/check-term-context` (function, not typed constant). Seeds were hints, not evidence.

## Handoff and validation

The ignored local aggregation artifact is `.devswarm-temp/e2e-audit-product-plans.json`, with `source_commit`, `domain`, scenario/suite `entries`, `unmapped_files`, `unmapped_steps` and `evidence_paths`. It is not a new public schema or test bank. The parent owns bank authoring, shared setup, deduplicated selectors and integration.

Model checks and their limits:

- `validate --json change.saga` completed with exit 0. Exact inclusive source bytes, SHA-256 digests, stable step membership, current case digests, unique entry IDs and file regex selectors were also checked with a dependency-free local consistency script.
- `query quality` returned all 19 new evidence records as current with no stale reasons; canonical contents and existing verifies projections matched the original snapshot. Final assertion-boundary review tightened five new source ranges before commit; those facts were checked again.
- `status --json` exited 0 and reported `schema_valid: true`, 239 existing-record warnings and 24 stale source references outside this new evidence. These were retained rather than repinned.
- `check --covers quality --json` exited 3: 252 of 294 criteria have definition coverage, with 42 explicit definition gaps. This report does not establish implemented E2E coverage or execution success; the new evidence does not change canonical definitions/policies.
- The matching server rendered all 10 affected `/tests/<id>` pages with HTTP 200. Their returned HTML contained all 19 new evidence IDs and every mapped step; the extracted reader text was inspected. Browser visual QA could not run because the computer-use browser host returned “The browser access host is unavailable.” No screenshot or visual-layout claim is made.

No tests or runner setup were run, no instruction output was evaluated, and no execution outcome was recorded. The ignored validation and rendered-reader captures remain local alongside the aggregation artifact.
