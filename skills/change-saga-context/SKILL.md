---
name: change-saga-context
description: 'Read existing Change Saga documentation to guide everyday repository work: answering product and architecture questions, planning features, implementing changes, debugging, and tracing intent or dependencies. Use proactively when the repository has a Saga and its documented context could inform the task, even when the user does not mention Saga. Revisit relevant records as new questions arise. This is a read-only context skill; use change-saga for requested authoring or end-of-work documentation updates.'
---

# Use Saga context during work

Reach for the repository's Saga early and throughout the task to understand
what the product should do, how the system fits together, and where the relevant
code lives. Read the smallest useful slice, then continue the user's work.
Reading context does not start a documentation project.

Current records are editable documentation. Git owns versions, attribution,
branches, and merges; Saga has no separate content revision graph. Read-only
queries do not persist legacy normalization. Treat an unresolved old pin as
unresolved, and never substitute current content for historical evidence.

## When to look

- Before planning or implementing a feature, read its existing stories,
  criteria, design, and implementation explanation to discover constraints
  and reuse established concepts.
- When debugging unexpected behavior, compare the observed behavior with
  documented intent and follow linked code and tests.
- When a component, term, boundary, or dependency is unfamiliar, consult its
  definition and relationships before guessing or asking the user to repeat
  knowledge already recorded.
- When scope changes or a new question arises during implementation, return
  to the relevant records. Reuse context already read while it remains current;
  there is no need to query on every turn or reload the whole Saga.
- When explaining a system or evaluating a proposed change, use the documented
  model to locate responsibilities, decisions, and affected behavior. For an
  explicitly requested code review, inspect the diff independently before
  checking the author's explanation and evidence.

Skip lookups that cannot inform the task, such as a mechanical edit whose
context is already clear. A Saga lookup should answer a concrete question.

## Find and read a focused slice

Use the Saga path supplied by the user or repository guidance, usually
`change.saga` at the repository root. A directory existence check is enough
for initial discovery; then inspect the relevant scope. If no Saga exists, continue
with code and other documentation without creating one. If the CLI is missing
or a query fails, state a material limitation and use available sources;
ordinary context gathering does not require installation or repair.

Use the installed CLI's help and `change-saga query schema <operation>` to
discover supported flags and response paths. `query`, `diagram describe` and
`whiteboard describe --id ID` provide useful semantic views.

Read diagrams and whiteboards progressively, the way a person zooms. Describe
returns an outline: one entry per concept, nested by what contains it, with
notes, fields, source pins and relationships. A diagram with levels of
abstraction opens at its top level and marks what each concept hides
(`▸ N more inside … --inside PATH`); follow the `Next:` line, `--level ID` or
`--inside PATH` only into the parts your question needs. This costs a small
fraction of the SVG, `whiteboard get` or `--view full`; use those only when you
need exact geometry or are about to edit the source. Add `--format json` (with
`--view outline` for whiteboards) when a tool needs structure. You may also open,
search and inspect raw metadata with ordinary file tools. Use `spec --json`, the
record's `$schema`, matching JSON schemas and `SPEC.md` to understand storage;
query schema describes query responses rather than persisted records.

This context skill remains read-only in purpose. When authoring or merging is
requested, direct raw-data edits are explicitly supported alongside CLI writers;
use the authoring skill's schema, validation and rendered-inspection workflow.
A missing CLI operation does not make the open data format off-limits. Within an
authorized authoring or merge task, do not refuse raw edits or seek separate
permission merely because no dedicated writer exists. CLI coverage is not an
authoring boundary; use the schema, Git and judgment, then validate and render.

| Question | Starting read |
| --- | --- |
| Where is the relevant feature or deck? | `change-saga query overview --saga PATH`, then `change-saga query children --saga PATH --parent URN` |
| What is the narrative for this deck? | `change-saga query overview --saga PATH --deck URN` expands only its overview report |
| What do we already know about this feature? | `change-saga query context --saga PATH --feature ID` |
| What is the exact intent behind one story? | `change-saga query context --saga PATH --feature ID --expand STORY_ID` |
| What behavior is required, and for whom? | `query requirements` and `query personas` for the relevant identities |
| What does this term or component mean? | `query terms` or `query inventory` |
| How does this part work? | `change-saga diagram describe --slide TARGET PATH` (then `--inside PATH` for one element), or `query fragment` for design prose |
| How does this technical design fit together? | Read the technical-design approach essay and supporting pages, then `change-saga whiteboard describe --id ID PATH` for `data-model`, `infrastructure`, `data-flows` and `architecture`; drill in with `--level ID` or `--inside PATH` as its `Next:` line suggests, use `--focus INSTANCE_PATH` inside an embedded frame, and `query history --node URN` or a real Git commit view for saved history |
| What stories and cases relate to this source location? | `story list --ref COMMIT:PATH#L42 --json PATH` or `quality list --ref ...`; bank-aware recorded ownership, provenance and gaps |
| What design and narrative evidence relate to this code? | `query traceability --ref LOCATION`; a separate projection that does not include every Quality bank path |
| Which cases and runnable instructions relate to a diff/story? | `quality list --against BASE --head HEAD --json PATH` or `--story ID`; `quality exec` interpolates the bank-owned template and emits instructions, never executes them |
| Which acceptance criteria lack current implemented E2E coverage? | `quality coverage --json PATH`; explicit E2E classification, current mappings and exact implementation evidence, independent of runs |
| Which automated tests should run for a review? | `change-saga review test-plan --review ID --json PATH` is the optional legacy range adapter; `quality list` / `exec --review ID` use authored bank templates and expose affected stories and gaps |
| Why did the documented intent change? | `query citations` for provenance and `query history --node URN` for actual Git commits touching the selected record |

Supply `--saga PATH` to queries. Use returned IDs and URNs instead of guessing
them. Start directly with a known feature or record; an overview is only needed
when its location is unknown. Expand exact prose and code references only for
records relevant to the question. Whiteboard IDs name documents, not kinds;
`data-model` is the convention for the Data model page. Use instance paths
returned by describe, and preserve exact source pins when following evidence.

The default overview is a directory; it omits deck report bodies and their
annotations. Select one deck explicitly when its narrative is useful. A
Component named in prose is not necessarily a declared dependency: follow
Item documentation pins and `query inventory-uses` for the recorded links,
and preserve that query's completeness limits.

For query responses, check the JSON envelope's `ok`, `data`, `snapshot`, and `page`. Follow
`page.next_cursor` while `page.has_more` for the selected query; byte- or
offset-paged operations use the pagination described by their schema. Keep a
consistent snapshot across related reads and restart if it changes. Read
reported completeness limits, stale evidence, and competing heads before
drawing conclusions. Absence from a bounded projection is not proof that
something is undocumented.

## Apply what you learned

Use the results to guide the next code read, implementation decision, or
focused question. Cite useful record identities and their code locations in
an explanation or handoff so the reasoning can be followed.

Distinguish accepted intent, proposed work, historical review explanations,
and current implementation. Check material behavior claims against source and
tests; a linked or fully covered line does not prove the prose is correct.
Preserve conflicts and uncertainty. If documentation and code disagree, explain
the mismatch rather than silently deciding which one defines the desired behavior.

## Read throughout; update near completion

This skill performs reads only. Keep discovered documentation gaps in the
working context while investigating and implementing. Do not interrupt each
edit, commit, or answer to refresh decks, repin evidence, reconcile the whole
Saga, or create missing records.

Use the companion `change-saga` authoring skill when the user explicitly asks
to create or update documentation, including when that request arises during
a PR deck conversation. Otherwise do scoped upkeep near the end of the work,
normally when preparing or updating its PR, or during a final handoff whose
agreed workflow includes documentation. Finish implementation and relevant
verification first so the documentation describes the resulting behavior.
Ending an ordinary question-and-answer turn is not an upkeep trigger.

When authoring starts, update the affected records and preserve their identities;
a request to document one feature does not require onboarding the whole
repository. Reading a Saga never authorizes implementation, publication,
review decisions, or unrelated documentation changes.


## Check recorded deprecations

For “what is deprecated?”, enumerate `change-saga query deprecations --saga PATH`
to completion. For one content identity add `--target URN`; for code use
`--ref COMMIT:PATH#LSTART-LEND`. Discover the response with `query schema deprecations`.
Report authored scope, reason, lifecycle, all conflicting heads, exact evidence
and target/code health. Content annotations and related code never establish code
deprecation. An uncertain same-path match is not verified line overlap; withdrawn,
stale, missing and provisional assertions remain explicitly qualified. No records
means “no recorded deprecation”, not “not deprecated”. Optional story relations
may be historical or retired; neither their existence nor activity is required.
This read-only skill never withdraws or revises an assertion on its own.


## Story scope and implementation intent

When drafting a technical design, mark plain semantic diagram elements with
`"intent": "proposed"` or `"intent": "implemented"` and link the actual story URNs
in `"stories": ["urn:change-saga:<saga>:story:<id>"]`. No Component, System or data
entity is required. A group's, section's or frame's intent applies to descendants;
a descendant can override it. Omission without an ancestor means unspecified.
Story links do not inherit or propagate from hidden descendants to containers.
Link overview containers explicitly when they should match alongside their details. Existing `criterion_links` and
`record` pointing at a story also count. Keep decorative elements unannotated.
Publish whiteboards with `whiteboard publish --id ID --from board.json --repo .
change.saga`; linked stories must exist in the Saga. Pin actual code evidence
separately when explaining implementation; intent never changes story lifecycle.

Read with **Filters** in the whiteboard toolbar. Focus **Search features** to
open its multi-select combobox, then type to search and choose one or more
features. Each feature includes its currently owned stories referenced on the
board. The reader keeps this picker features-only, without a grouping switch or
individual story choices. Searching changes the results list without changing
active selections. Use arrow keys to navigate, Enter to toggle a choice, and
Escape or Tab to close the dropdown. Each selected feature has an **×** button
that removes only that feature. **Close** dismisses the filter panel while keeping
the filter active; Escape again or clicking outside also closes it.
Proposed / Implemented / Unspecified further narrows the
result; no checked intent includes every intent. Empty selections include the
whole board. Membership follows current story ownership, without new diagram
fields or inventory dependencies.
Nonmatches dim, connections must match themselves and both endpoints, and the count
reflects the current level of abstraction. Geometry, level and camera stay stable;
**Clear filters** restores everything. All controls support keyboard navigation.
Agents can use `whiteboard describe --id ID --story URN --intent proposed
change.saga` or `diagram describe --slide TARGET --story URN --intent implemented
change.saga`; repeat either flag to combine values. Outlines include effective
intent and direct story links. To read a feature through the CLI, obtain its
story URNs with `query context --feature ID --saga change.saga`, then repeat
`--story` for the stories you need; describe has no `--feature` flag. `whiteboard check --id ID change.saga` reports
possible lifecycle/intent inconsistencies as warnings for reassessment, never
as publication blockers or automatic lifecycle updates.
