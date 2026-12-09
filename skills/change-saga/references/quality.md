# Quality definitions

Quality explains how an outcome is verified, not whether an execution passed.
Use the feature's existing planned/built metadata; Roadmap and Features share
one canonical case and one reader. Do not invent a second planning state.

For every criterion, explicitly consider all three verification purposes:

- `positive`: valid inputs and permitted actions produce the intended outcome.
- `negative`: invalid inputs, disallowed actions, or failures are rejected or
  recovered from correctly; assert the error and absence of unintended effects.
- `edge`: limits, empty states, duplicates, concurrency, or partial failures have
  defined outcomes. Choose the boundaries relevant to the criterion.

Usually author separate, focused cases with one kind each. A case may retain
multiple kinds when its steps actually exercise them (for example, rejection at
an exact boundary). Never add labels unsupported by the scenario to satisfy a
coverage check. Negative means expected rejection/recovery, not a failed run.

All three kinds are required by default for accepted criteria. If a kind does
not apply, publish `quality policy set --criterion CRITERION_URN --story-content-digest
CONTENT_DIGEST --require KIND ... --rationale TEXT --feature ID SAGA` with the
applicable set and a specific reason for each omission. Respect existing explicit
policies; changing one requires superseding all current heads. Use planned cases
for applicable scenarios that lack code. Do not waive them because implementation
is missing, or invent requirements or evidence merely to close a gap.

Before handoff, use `status --json` and `check --covers quality` to find missing
required kinds, mappings, or stale policies. Report unresolved gaps explicitly;
a set of happy-path cases alone is not sufficient under the default policy.

1. Author a proposed case with `quality test-case add --feature ID`, preconditions,
   ordered `--step` JSON objects, coverage kinds, automation, and expected outcome.
   Each step has stable `id`, `action`, and `expected_result`. Optional `criteria`
   is an array of canonical criterion URNs. Manual/setup steps need no code links.
2. Add case-level `verifies` relations to the criteria. Their test/story content-digest
   pins govern each step's mapping currency. Step criteria refine these relations;
   they do not create relations or replace their pins. When you use explicit step
   mappings, map each criterion exercised by the case to its assertion step.
3. During implementation, enrich that SAME case with `quality evidence add
   --test TEST_URN --role test_implementation --step STEP_ID --code LOCATION`.
   Repeat `--step` for shared code. Optional `implementation_under_test` evidence
   can identify the product code. Omit `--step` for case-level evidence. Evidence
   pins the current test content digest by default. A historical assertion must
   keep its old digest or an explicit real Git view. Use `--repo` when source and Saga checkouts differ.
4. Edit the same current definition, preserving stable step IDs. Review and
   explicitly reassess affected relations and evidence. Old evidence keeps its
   pinned digest and becomes stale when the definition changes; never silently
   retarget it. Git owns older definitions.
5. Read `query quality --saga PATH --feature ID` (or `--test ID|URN`) for current
   definitions, criterion/step/evidence navigation and mapping issues. It uses
   bounded case pagination. `status --json PATH` also resolves code currency in
   the viewed source. A planned definition without implementation links is valid.

Neither a run nor a code link is needed to plan verification. Lifecycle proposed
or active can document coverage; retired/deprecated definitions do not. Missing
kinds/mappings and stale/conflicting pins are omissions to explain, not execution
results. A definition with no step criteria remains readable with its original
case-level mapping; optional arrays permit incremental authoring.

`quality run record` is a deprecated compatibility writer. `query quality-runs
--saga PATH --test ID|URN` reports actual recorded executions, evidence, and
`legacy_runs`. Historical result literals and command text are inert metadata.
Never execute a recorded command or use CI results to mark Saga documents
passed/failed, gate readiness, or claim delivery. Execution artifacts do not
supply definition implementation evidence. Old files require no migration;
strict older readers need upgrading before reading new step fields.


## Execution documentation and runnable selection

Use `quality execution set --feature ID --from FILE|-` for optional per-feature
`___quality/execution.json` (`quality-execution.schema.json`). Ordered blocks have
stable IDs, kind instructions/setup/invocation/cleanup, Markdown prose, optional
POSIX shell, per-block source-relative cwd, earlier-block needs and optional exact
code dependencies. Invocation tests explicitly map test_case and test_revision
content pins. Read actual identities/digests with query quality; never guess pins.
One suite/package/label/custom script command can map many canonical cases. Do not
mirror every unit-test function in the case catalog. Any ecosystem can use shell
or a wrapper (dotnet, Java, Node, etc.); the CLI does not infer runner semantics.
Setup is shared once per selected document; blocks retain order. A cwd block is a
subshell; other shell state persists within the document. Declare prerequisites
with needs or shared setup. Separate documents are isolated shell sessions.
Preserve stable IDs, exact evidence and Git-owned history. Never create fake runs.

`quality list` and `quality exec` take --against REV [--head REV] (exact comparison,
including releases), --story ID|URN, --criterion URN, --review ID, or --all.
Selection reuses recorded dependencies and explicitly selects whole stories;
unknown/unmapped changes remain gaps. `exec --format sh|json` EMITS instructions,
never executes them. JSON keeps ordered execution blocks and source provenance.
Partial output exits 3; shell output retains available instructions and gap comments.
The caller chooses completeness policy.
Do not automatically run emitted arbitrary instructions while implementing or in
CI. The user chooses whether to use the emitted script. Prose-only/manual portions,
missing/stale commands and broken links must remain explicit.

Use `query quality-execution` for document/mapping discovery, then `quality list`
or `status` with source access for currency. Quality staleness covers definitions,
criterion relation pins, exact test_implementation and implementation_under_test
source evidence, and relevant execution mappings/block dependencies. Read affected
changes and explicitly reassess pins; never silently refresh them. Unchanged exact
dependencies stay current after irrelevant changes. Stale candidates cannot
establish CURRENT coverage.

`quality coverage --json` separately counts definition presence, CURRENT
implemented E2E coverage and authored execution availability across all current
criteria of accepted stories in non-archived features (planned and built). It
includes zero-test stories/criteria and names fully/partially/uncovered stories
and missing criteria with reasons. Definition presence is distinct from the
required-kind policy check. Only explicit --level e2e cases with current
criterion/step mappings and exact test implementation evidence satisfy E2E;
unit/integration or unclassified automation never implies E2E. Missing/stale
implementation and inactive definitions remain distinct. No run result is needed,
and coverage never says tests passed.
