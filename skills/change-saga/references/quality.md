# Quality definitions

Quality explains how an outcome is verified, not whether an execution passed.
Quality lives under Overview at project scope. Canonical cases are platform-agnostic
and can verify criteria across stories/features. Use existing planned/built metadata; Roadmap and Features share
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
CONTENT_DIGEST --require KIND ... --rationale TEXT SAGA` with the
applicable set and a specific reason for each omission. Respect existing explicit
policies; changing one requires superseding all current heads. Use planned cases
for applicable scenarios that lack code. Do not waive them because implementation
is missing, or invent requirements or evidence merely to close a gap.

Before handoff, use `status --json` and `check --covers quality` to find missing
required kinds, mappings, or stale policies. Report unresolved gaps explicitly;
a set of happy-path cases alone is not sufficient under the default policy.

1. Author a proposed case with `quality test-case add`, preconditions,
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

Use project **Quality → Automated testing** test banks in
`___quality/banks/<id>.json` (`test-bank.schema.json`). Author with `quality bank set
--from FILE|- [--dry-run] [--json]`. Each bank has a stable ID, explicit `platform`
and optional runtime; each automated entry has ID, title, level `unit|integration|e2e`,
exact test `code` pins, optional exact implementation-under-test pins and canonical
case definition pins (optional stable step IDs). A case can have many implementations
across banks; suites/labels can implement many cases without per-function catalogs.
Classification belongs to the entry, not the human-readable canonical case.

Author the bank’s `template` to determine quality exec output completely. Go
text/template receives Bank (ID/Title/Platform/Runtime), selected Tests, deduplicated
authored Selectors, canonical Cases, needed ordered Blocks, Against/Head and
Complete/Gaps. Helpers: join, json, shquote, psquote and lines. JSON helper output uses snake_case keys; template bindings retain Go field names. A selector is explicit runner
metadata (suite/label/ID/path), never guessed from source. The template may emit
shell, PowerShell, JSON, a file list or custom instructions. No --format or --json
override exists on exec, and the CLI adds no wrapper, comments or output separators.
Use list --json for structured diagnostics/separate bank outputs. Missing templates
and stale template_code dependencies are gaps; no format is fabricated. Dry-run
checks syntax/functions and bindings with current/partial samples; dynamic conditions
can still fail at rendering. Broken or missing relevant bank templates make exec
fail with empty stdout (exit 1); list retains detailed gaps. Rendering never executes text.

Optional ordered blocks carry Markdown prose and inert POSIX shell for setup, invocations,
manual/environment requirements and optional cleanup. Invocation `automated_tests`
references entry IDs. Shared setup appears once; declared earlier `needs`, block
order and currency survive as template input; the authored template must implement
its intended shell state and cwd semantics. Blocks are optional for templates that
work directly from selected test metadata.
A custom wrapper can invoke any ecosystem (.NET, JVM, Node, native, etc.); pin its
relevant dependencies and never infer coverage from runner names or paths.

`quality list` / `quality exec` select by exact --against/--head comparison
(including release tags), `--ref COMMIT:PATH[#LSTART[-LEND]]`, story, criterion (explicitly whole-story), all cases,
or optional review adapter. Product/intent changes select whole stories; bank test
source/config changes select recorded entries. All-bank ownership is retained before
--bank/--platform output filters. Committed bank/case/story/relation edits in the
compared source repository also select current definition/lifecycle owners; run/evidence
metadata edits do not trigger selection. Exact implementation source evidence still
participates in dependency traversal. Unknown/removed owners stay
explicit gaps. --bank/--platform filters choose runner contexts.
Use list --json for selected cases, reasons, links, exact source, mappings and gaps;
exec interpolates the bank-owned template, never executes. Do not run arbitrary emitted commands
automatically. Missing/stale mappings, source, manual steps and unmapped changes
stay explicit. Exit 3 is partial; templates can emit .Gaps using their own syntax.

`quality coverage` reports accepted current criteria in non-archived built/planned
features, including zero-test stories. It distinguishes definition presence,
CURRENT implemented E2E and instruction availability. E2E needs current verifies,
case/step pins, an active explicit e2e bank entry and current exact test source;
stale implementation-under-test evidence prevents current E2E too. Unit/integration
and legacy case-level level fields do not establish E2E. Report fully/partially/
uncovered stories and missing criterion IDs/reasons. --bank/--platform filters
implementation scope; per-platform counts prevent iOS implying Android. No platform
support policy is guessed. No run results are used and coverage never means passed.

Quality staleness includes case/criterion definition pins, bank case/step mappings,
exact test and product source and relevant template_code/block dependencies. Reuse existing
source currency; unchanged dependencies remain current after irrelevant edits.
Inspect `status --json`, `query quality-banks`, list and coverage; reassess only
relevant pins explicitly. Never silently refresh. Git owns current-record history.

Legacy feature-local cases/policies and execution guides remain readable with
stable identities/pins. New cases/policies default to project Quality. Move
packages unchanged to preserve digest identity; reject duplicate IDs. Legacy
execution guides may still be authored with quality execution set --feature;
new banks provide explicit platform context. Old review test-plan command metadata
is compatibility-only and is never the command source for quality list/exec.

See [the complete bank and script contract](../../../docs/quality-execution.md).

For a single source location, use `quality list --ref 'COMMIT:PATH#L42' --json SAGA`
or `story list --ref ... --json SAGA`. Quality exec accepts the same --ref scope
and only emits bank-owned output. Current Saga definitions are evaluated at the
named source commit; --repo selects its checkout. Source ownership includes bank
implementation-under-test pins, exact test implementation/evidence and recorded
narrative/inherited dependencies. Product owners select whole stories; test/config
owners select their bank entries. Read source_lookup.matches for original pins,
remapped locations, source_current and reasons. Changed pins may retain explicit
stale proposals or unresolved same-file candidates; never treat those as current
coverage or write them back. Unmapped requested lines, stale relationships,
missing commands and manual portions remain gaps; exit 3 means partial selection.
Do not infer tests from paths or assume query traceability already exposes all
bank paths. Single-line, inclusive ranges and whole-file intersections are supported;
missing source and invalid locations fail explicitly.

Canonical current-head product evidence also constrains bank implementation
currency; respect relevant step/criterion scopes and do not refresh stale pins.
For a legacy case without step criteria, full step maps retain case-level
relevance; partial step maps need explicit assertion/criterion links. Manual
portions stay per platform even when selecting all banks. Template instruction
availability includes relevant block/needs/shared dependencies; unrelated
invocations remain independent. Report active entries pointing at inactive cases
explicitly. When emitting shell comments, route all dynamic gap text through
`lines` and prefix each line: Git filenames may contain newlines.
