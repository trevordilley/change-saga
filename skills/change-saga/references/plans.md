# Writing a Plan

Read this when asked to plan work before building it, to draft a technical
design for a change, or to break work into Tasks. Run `change-saga plan guide
change.saga` for the workflow and `change-saga plan guide --plan ID change.saga`
to see what is not yet ready.

Check the actual executable before diagnosing missing support: `type -a
change-saga`, then its `version` command and `change-saga query schema plans`.
v0.7.0 authors phased Plans; v0.8.0 adds Plan queries. Both reject the later
normalized current-record layouts even though the root manifest is still v5.
This build supports those layouts together with native `checkpoint` and
`checkpoint_passer` fields. Earlier builds, including `ce8d796d`, reject them. Never delete
unsupported fields or silently downgrade data. Use one absolute, pinned build
for the whole Saga; this branch's `doctor --json change.saga` reports its
capabilities and runs read-only whole-Saga validation. See
[compatibility and diagnosis](../../../docs/plan-cli-compatibility.md).

A Plan describes a body of work and how it can be executed in parallel. It is
where the technical design for a change is drafted, and its Tasks are how the
work gets done. A review explains what a change did; a Plan says what it will do.
A Plan belongs to no feature. When it changes, it is the same record, committed
again. A different body of work gets its own Plan.

The reader should be able to explain what will be built, why, how the work will
proceed, and how completion will be demonstrated from the Plan and its Tasks.
Complete research, discovery, experiments and prototypes before creating the
concrete Plan. Every Task is clear, understandable, concrete and actionable
implementation work that moves the feature toward completion. Do not create
research, investigation, spike or prototype-building Tasks in an implementation
Plan. Completed research and prototypes can be linked as evidence for its chosen
approach.

## The rules

- **Every Task is a visible peer.** There are no subtasks or hidden Tasks.
  Prerequisites are ordinary Tasks shown alongside the work they unblock;
  dependencies specify order, not parent-child ownership. Completed, blocked
  and future Tasks stay on the board. Checkpoints gate execution without folding
  away any work, and selecting a Task highlights its path without removing others.

- **Every Task leads to a user story.** A Task names one with `--story`, or
  unblocks a Task that leads to one, with `--unblocks`. Anything else is refused,
  refactors included. If there is no story to point at, write the story first.
- **Add Tasks top-down.** Add the Task that names the story, then add its
  prerequisites with `--unblocks`. A storyless Task cannot exist before what it
  unblocks does.
- **A phase is a set of Tasks that can run in parallel.** The next phase follows
  it, so a Task can only depend on Tasks of an earlier phase; anything else is
  refused. Keep dependencies inside one Plan. To reorder phases, add them again
  and `plan remove-phase` the old ones.
- **Size each Task honestly.** Each Task should be reasonably granular: a coherent
  piece of work that one human developer, coding it without AI help, would finish
  in two days or less, which implies it is well understood. Judge it as that
  developer, not by how long an agent would take. If you are not confident,
  finish the research or prototype before creating the concrete Plan. Split
  understood work that is too large into meaningful implementation outcomes. Record
  the judgment with `--sizing`, and never mark a Task `within-2-days` to get past this.
- **Done is a report.** `task done` says the work was finished; it never proves
  the work is correct. Mark Tasks done as you finish them, and update the Plan as
  you learn. A Plan is a working document until it is delivered.

## Author through commands or raw data

Plans, Tasks, assumptions, essays and diagram sources may be edited and merged
directly. CLI commands are conveniences, not limits on the work. Use `spec --json`,
the persisted JSON schemas and `SPEC.md` to understand the fields and relationships;
`query schema` describes query responses. Follow [direct editing and merging](raw-data.md):
preserve identities, human-input provenance and real evidence, validate after edits,
then render the Plan and inspect its essay, Tasks, assumptions and whiteboards.
Human-supplied assumption rules apply whichever authoring method is used.

## Remove a Plan

Preview first: `change-saga plan remove --plan ID|URN --dry-run --json change.saga`.
Remove it with the same command without `--dry-run`. This deletes the whole
undelivered Plan across every feature, including its Tasks and essays, phases,
checkpoints, assumptions, Data Model, walkthrough and assets. Delivered Plans
cannot be removed. Git keeps history; features, stories, other Plans, linked
prototypes and Reviews are preserved. Incoming Review Task links remain authored
and are listed under `adjust`, with repair guidance; `status` and
`check --covers health` continue reporting them. Arbitrary prose links are not
scanned or repaired. Use the ordinary authoring interface; the native reader
reflects canonical changes on navigation or reload.

A Plan belongs to no feature. To stop it appearing under one feature while
keeping the Plan, revise the Tasks and story links that derive that association
with `task set` / `task remove`, preserving valid dependencies and walkthrough
links. `plan remove` is never a feature-only detach and never deletes a feature's
separate Roadmap `plan.json` metadata.

## Establish the approach before assigning implementation

Read the relevant stories, current code, tests and data relationships. Trace the
actual paths the change will affect, including boundaries, failure behavior and
compatibility constraints. Run focused experiments or build a prototype when a
material design choice is still uncertain. Record what was checked, its result,
and the exact source or command that supports it. A proposed design and an
observation about current behavior are different claims.

Resolve questions that determine the architecture or implementation sequence
before drafting the concrete Plan and its Tasks. Ask the user about product intent
that evidence cannot settle. If essential discovery remains, finish it before
creating the concrete Plan;
do not disguise it as an implementation Task titled “Investigate,”
“Figure out,” or “Implement whatever we discover.” Normal reading while coding
is expected, but a Task must already name a chosen change and how to verify it.

## Write a walkthrough that onboards its reader

Read [visual storytelling](visual-storytelling.md) as well as
[diagrams and evidence](diagrams.md). Write a connected overview essay and a
detailed slide deck. Neither a Task list drawn as boxes nor a collection of file
names explains how the work will play out.

Begin with the user outcome, the current limitation and the evidence for it.
Teach the relevant existing system before showing the proposed change. Follow
the work through its phases: what changes, who owns it, how data and control
move, what depends on it, and how the resulting behavior will be checked. Give
data relationships particular attention: show which will be created, changed or
deleted, their endpoints, ownership and cardinality, and why. Use the Data Model
assessment alongside the walkthrough; if no relationships change, explain why.

Use question-led titles and named `slide.section` divisions. Inside slides, use
real ownership sections, a consistent semantic color palette, labeled edges,
concrete examples and visible text annotations. Distinguish next-step, data-access
and dependency connections by style and label. Related elements can share a
domain color while their shapes, icons and outlines distinguish their roles.
Put the explanation close to
the thing it explains. The Front summarizes the slide; the Back explains the
mechanism with enough detail to follow it without opening every inspector.
Take as many slides as the explanation needs; split review stretches rather
than compressing the story to meet an estimated slide count.

Call out surprises explicitly: a reasonable expectation, what actually happens
or is proposed instead, why, and its consequence. Include hidden coupling,
ordering constraints, changed conventions, compatibility costs and important
failure/recovery behavior when relevant. Use callout Items and visible
annotations; do not manufacture surprises to fill a quota.

Make the deck evidence based without claiming the future code already exists.
Pin existing code on the relevant Tasks, link work Items to those Tasks with
`record`, and explain which observations support the proposed design. Plan Items
cannot own code evidence or criterion links. Cite inspected tests, experiments
or prototypes in the essay and Task explanations, with their actual results and
limits. Use existing story identities for the intended outcomes. Link every
Task to the slides that explain its work, including each relevant slide when a
Task spans several; the reader derives the reverse links from those Items.

Inspect the whole deck in narrative order and each slide at reading size, in
light and dark themes. Check explanatory completeness as well as clipping,
contrast and text size. Mechanical QA, code links and a clean guide report do
not establish that a new reader can understand the implementation.

## Write Tasks someone can implement

Give a Task a plain-language action title and a thorough essay. Explain the
change in familiar words, then name exact code where precision helps. A title,
a file list, or “implement the design above” is not a sufficient handoff.
Include:

- **Outcome and scope:** the user-visible result or prerequisite this Task
  delivers, the story it serves or Task it unblocks, and its boundaries.
- **Current code and intended edits:** affected entry points, functions, types,
  storage and tests; what each does now, what will change, and why. Distinguish
  code to edit from code used as a reference or constraint.
- **Implementation steps:** the chosen sequence of concrete edits and the
  important invariants, edge cases, compatibility and failure behavior to keep.
- **Dependencies and assumptions:** prerequisites, required inputs, relevant
  walkthrough slides and the Plan assumptions that this work relies on.
- **Verification and completion:** focused commands or checks and their
  expected observable results, including relevant negative and edge behavior.
  Describe what the manager will inspect before accepting the work as complete.

Attach existing affected and reference code with repeatable
`--code PATH:START-END=WHY` arguments and the correct `--repo`. Read those lines
first. These references pin the current committed source at HEAD; they explain
the starting point, not proof of an unimplemented change. Prefer narrow,
meaningful ranges over whole files. In the essay, identify planned new paths
or symbols as proposed. When there is no applicable existing code, explain that
and the intended new locations rather than inventing a pin; otherwise include
the real integration points and relevant tests.

Use `task add` or `task set --essay-source FILE` for the essay. `task set --code`
replaces the reference set, so supply all references that should remain. Keep
Tasks coherent and confidently within two human developer days; split by
deliverable behavior rather than creating a bookkeeping Task for every file.

## Human-supplied Assumptions and Expectations

Ask the human for **both sets while creating the Plan**, before drafting
implementation-ready Tasks. Reuse explicit answers already supplied in the current
conversation; do not ask again merely to fill a form. The creator prints both questions and returns them
as `questions` in JSON output. `plan guide` explains the interview and reports
uncollected sets. A missing answer is not permission to invent one or assume none.

- **Assumptions** are premises relied on when choosing the approach.
  Ask: “What must already be true for this approach to work? Which premise,
  if false, would make us stop and rethink part or all of the Plan?”
- **Expectations** are consequences the human expects from the finished
  implementation. Ask: “What should be true because this work is finished?
  How would we check it against an agreed baseline and scope?”

The human supplies the statements or explicitly confirms their exact wording.
Offer explanations, examples and focused questions; do not create or save
assumptions on their behalf. A suggestion, inferred intention or unanswered
question is not confirmation. A reference in `human_input` records where the
human supplied or confirmed the set; it is authored provenance, not independent
proof of approval. Do not fabricate a response or use this feature's examples
as real assumptions for the repository.

Help the human make the statements useful:

- An Assumption should describe a consequential, falsifiable premise,
  with its scope and affected design. For an identity/account-boundary premise,
  clarify which users, accounts and reuse behavior are intended; verify the
  actual platform constraints. For an endpoint premise, clarify the expected
  DNS, routing and HTTPS responsibilities. Do not accept a service capability
  as established just because it appears in a proposed assumption.
- An Expectation should describe an observable consequence, not an
  implementation action or “all Tasks are done.” For search latency, ask which
  baseline, workload, metric and acceptable regression the human means; do not
  choose a threshold for them. For “two users cannot access the same cheese
  record,” ask whether they mean exclusive ownership, authorization or concurrent
  access. These lead to different implementations; the AI must not choose one.
- Keep statements small enough to check. Ask follow-ups before finalizing ambiguous
  wording. Research material Assumptions before calling implementation
  Tasks ready. Record actual results and remaining limits rather than presenting
  assumptions as facts. Outcome checks belong in the verification work.

Publish the human's answers with
`plan set --plan ID --assumptions-source FILE|- [--dry-run] [--json] SAGA`.
The JSON object replaces both sets atomically. The storage keys remain `initial` for
Assumptions and `outcome` for Expectations; query record kinds use these same
values. Omission preserves existing data;
`null` is refused. Explicit empty arrays mean the human explicitly identified none.
Older Plans without the field remain readable and show that input is uncollected.
Do not convert old assumption prose into human-supplied records without asking.

```json
{
  "human_input": "Reference to the actual human response or wording confirmation",
  "initial": [],
  "outcome": []
}
```

Use empty sets only for that actual human answer. Each nonempty set contains records
with `id`, `title`, `statement`, `check` and `if_false`. Optional `tasks` contains
existing Task IDs of this Plan; an empty list means the whole Plan. IDs are unique
across both sets and remain stable as wording, assessment or classification changes.
Choose affected Task links deliberately, including dependent work that relies on a
premise. Each Task page and drawer links back to its assumptions. Explain their
consequences in its essay and the walkthrough. Do not copy a statement into several
independent records or use it to create a second user story.

Assessment starts `unverified`. An author may record `supported` or `refuted` only
with nonempty `evidence` describing the actual observation and its limits. Human
agreement defines the assumption; it does not establish that it is true. Task
completion never establishes an Expectation automatically. Preserve the
human-confirmed statement while assessing it; changed requirements need another
human confirmation. Keep checks and evidence specific and reproducible.

A refuted Assumption calls for human/manager replanning before dependent
work continues. A refuted Expectation means an expected consequence has
not been achieved. The reader and guide show warnings and link affected Tasks;
these records do not change Task state, pass a checkpoint, or assert delivery.
Ask the human about ambiguous responses and update the affected approach, Tasks,
checks and walkthrough together. Unrelated work can continue under the manager's
judgment. Git retains previous values, not a new assumption history store.

`query plan --plan ID` exposes the round-trippable `assumptions` object and derived
`assumption_records` with kind and stable target. `query task --task ID` exposes
its applicable records. Use the returned assumption target URNs to link from the
overview, walkthrough and Task essays to the corresponding card. Do not write the
derived target/kind fields back into the
source JSON. The reader offers an Assumptions & Expectations sidebar destination
with separate Assumptions and Expectations sections. Upgrade strict readers before
publishing this optional field; `doctor --json` reports the Plan `assumptions` capability.

## Authoring

A checkpoint is a phase that holds no Tasks and covers the work since the
previous checkpoint. Later Tasks stay out of `task list --ready` until it passes.
`query plan` includes checkpoint expectations, linked review and pass record;
`query task` and `task list --json` include `held_by` when a gate holds a Task.

```sh
change-saga plan add-phase --plan ID --id SECURITY --title "Security review" --checkpoint --after DESIGN change.saga
change-saga plan expect --plan ID --checkpoint SECURITY --id approved --statement "The designated reviewer approved the design" change.saga
change-saga plan checkpoint --plan ID --checkpoint SECURITY change.saga
```

Keep the Plan's displayed scope current with `plan set --plan ID --title TEXT
--objective TEXT PATH`. Title updates both the Plan and its deck. Omitted fields
and checkpoints are preserved; `--dry-run --json` previews changes. Delivered
Plans cannot change. Story wording uses `story revise --story URN --title TEXT
--statement TEXT PATH`; omitted criteria, personas and citations are retained.
An already current story edit does not normalize unrelated legacy packages;
legacy targets still require safe normalization and explicit conflict resolution.

The default passer is a person. `plan set --checkpoint-passer agent` explicitly
permits agent passes; the agent still stops for a person when the report raises
something surprising. `plan pass --checkpoint PHASE --plan ID --by NAME --reason
TEXT --met approved=HOW change.saga` records the judgment only after all covered
Tasks are done, earlier gates passed, and every expectation is confirmed.
It does not perform a Git merge, deploy, grant access, or replace a customer's
approval process. Reads and slide regeneration never pass a checkpoint.
`plan link-review --checkpoint PHASE` associates its review; `plan widen` can
show a later checkpoint's review from an earlier recorded base without changing
the branch the review merges into. Git owns earlier Plan and diagram content.

```sh
change-saga plan create --id ID --title TEXT change.saga
change-saga plan add-phase --plan ID --id PHASE --title TEXT change.saga
change-saga task add --plan ID --id TASK --title TEXT --phase PHASE --story STORY_URN \
  --essay-source essay.md --code path/to/file.go:10-40=why --sizing within-2-days --sizing-reason TEXT change.saga
change-saga task add --plan ID --id PREREQUISITE --title TEXT --unblocks TASK change.saga
change-saga task list --plan ID --ready change.saga
```

The deck is authored as a review's is, with `apply-slide --plan ID --from
SLIDE.json` and `deck overview --plan ID --file OVERVIEW.json`; see
[diagrams and evidence](diagrams.md). Group its slides under `slide.section`,
usually by phase.
A Plan Item carries no evidence and no criterion links: its `record` names a Task
of the Plan (`urn:change-saga:SAGA:plan:ID:task:TASK`) or a story, and the slide
lists those Tasks and their done state in a slide-out. Put code references on Tasks. Read a
Plan's slides with `diagram describe --slide SLIDE_URN`; each Item's `record` names
its Task or story, which `query task` then opens.

Read Plans through `query`, not the rendered reader: `query plans` lists them,
`query plan --plan ID` returns a Plan's essay, phases, Tasks and slides, and
`query task --task ID` returns a Task's essay, story, code and dependencies. `query prototype --prototype ID`
returns a prototype's HTML in byte-range pages, with its files and annotations.

Give each diagram node that represents work an Item that selects the node
(`selector: {type: element, element_id: NODE}`) and names its Task in `record`:

```json
{"id": "read-tides", "rank": 10, "kind": "node", "label": "Read the tide table",
 "description": "The work.", "selector": {"type": "element", "element_id": "read-tides"},
 "record": "urn:change-saga:SAGA:plan:ID:task:read-tides"}
```

That Item is what makes the node interactive. The node highlights on hover, shows a
check once the Task is done, and opens a slide-out of the Task: its state, phase,
story, what it needs and unblocks, its essay, and its code references, each opening
its pinned lines. A node with no such Item is only a drawing. An Item naming a story
opens that story the same way, and a callout stays in the list under the slide.

Attach completed pre-Plan prototypes as design evidence with `plan add-prototype`;
this link does not make prototyping an implementation Task.

## While the work happens

Open the Plan's Tasks directly with the normal reader workflow:

```sh
change-saga open --plan ID --tasks --live change.saga
```

`--plan ID` alone opens Overview; `--tasks` selects Work Plan, and `--live`
starts its explicit **Live on** mode. Without `--live`, Tasks open with
**Live off**. Toggle the control to follow or pause updates. Live checks this
server's canonical Plan/Task state about every two seconds after the preceding
check finishes. Ordinary checked CLI commands or schema-aware raw edits supply
updates, including uncommitted edits the native server serves. The viewer makes
no writes and needs no notification command. It retains the selected Task or
story, open detail drawer, camera, focus, scroll and expanded details while
updating the board. An unchanged check does not rebuild the view. A disconnected
notice means the last displayed state remains visible while transient failures
retry. A missing Plan stops checks with a clear notice; turn Live on to retry
after the Plan returns. Unavailable openings and delivered Plans disable Live.
Restoring a retained browser page resumes its enabled Live checks.

Follow the selected server's checkout: Live does not aggregate other worktrees.
Pinned `--head` openings, delivered Plans and static renderings offer no Live
control. Leaving Tasks or turning Live off stops its checks. An operator still
maintains the ordinary Saga records and judges accepted work. A code commit
never completes a Task, supports an assumption or passes a checkpoint; those
remain explicit authored state under the existing authority rules.

For multi-agent execution, recommend one **manager agent** that maintains the
Plan and its Task records. Implementation agents report to it, concentrating on
their assigned changes instead of each maintaining the whole Plan. This is a
workflow recommendation when delegation is authorized, not an instruction to
spawn agents or widen their permissions.

The manager assigns ready Tasks with their outcome, code context, dependencies,
assumptions and verification expectations, and coordinates ownership of shared
files. Workers report meaningful progress, blockers, changed assumptions, exact
commits, checks actually run and remaining gaps. They flag discoveries early
rather than silently changing the approach or recording completion prematurely.

The manager reviews each submitted commit and its diff against the Task's goal,
checks relevant verification evidence, and evaluates whether the combined work
still achieves the Plan's intended outcome. A passing test or a worker's “done”
message is not enough if the behavior misses the goal. Request corrections when
needed; update Task state, explanations, code references, assumptions and deck
links as the accepted work changes. Reassess only affected parts, keeping Git
as history and actual evidence intact. Do not blanket-refresh pins to look current.

If an assumption is invalidated, the manager identifies dependent Tasks, pauses
those that rely on it, investigates the discrepancy and revises the design,
Tasks and walkthrough together before resuming them. Escalate changes to user
intent or consequential scope decisions to the user. Review and bookkeeping
ownership does not grant checkpoint-passing, merging or publication authority.

```sh
change-saga task set --plan ID --task TASK --state in_progress change.saga
change-saga task done --plan ID --task TASK --summary TEXT change.saga
```

A change that would leave a Task with no path to a story, or make a dependency
cycle, is refused and names the Tasks. Adjust the chain rather than working around it.

Before handing the Plan to implementers, read it as someone new to the work:
can they explain the outcome, implementation sequence, data changes, surprises,
Task edits and completion checks without reconstructing the research? Run
`plan guide --plan ID` for structural omissions, then make that editorial and
technical judgment explicitly. The guide cannot prove prose quality, assumption
validity or that the proposed implementation will achieve its goal.

## Reviews and delivery

Link each pull request review that implements the Plan with `plan link-review`.
In that review's deck, an Item whose `record` is a Task's URN says the review
delivers it, and a callout whose `record` is a Task's URN says why the work
departed from it. The Plan's comparison reads those links. It only reports
differences; a person judges whether the work matches.

`plan deliver` is explicit, and is refused until every Task is done, at least
one Review is linked, and every linked Review has merged. A delivered Plan is hidden by default, as a merged
review is (`plan list --all` shows it), still reads, and no longer changes.

## Reader sections and relationship changes

A Plan opens on its Overview essay. Its sidebar then offers Assumptions & Expectations,
Data Model, Walkthrough, and Work Plan. Work Plan shows the Tasks and their dependencies.
The walkthrough shows the slides, and every Item whose `record`
names a Task contributes a slide-to-Task link and that Task's reverse link. Several
Items naming the same Task count once per slide. Author these links deliberately;
never infer them from matching names or source paths.

To assess application data relationships, use this build's
`plan set --plan ID --data-model-source FILE|- [--dry-run] [--json] SAGA`:

**Data Model is a whiteboard, not an essay.** Reuse the native diagram source and
shared whiteboard canvas used elsewhere in Change Saga. Author entity shapes,
curated fields, ownership/cardinality ends, named sections and visible reasons.
Distinguish existing context, creates, changes and deletions with labeled styles;
show before/after connections where the relationship changes. Do not invent a
deletion when none exists. Supply `diagram` and explicit `bindings` from each
change ID to the diagram elements that explain it. Several elements may bind to
one change. A selection opens the change's before/after descriptions and rationale;
the main reading surface remains the visual. Never infer the graph from prose.
Keep the source self-contained and exact code references on Tasks. Existing
assessments without a drawing remain intact but are not a finished visual handoff.

```json
{
  "summary": "Move ownership from the workspace to the account.",
  "changes": [
    {
      "id": "project-owner",
      "operation": "change",
      "relation": "Project ownership",
      "before": "Each Project belongs to one Workspace.",
      "after": "Each Project belongs to one Account; an Account owns many Projects.",
      "rationale": "Ownership must survive workspace reorganization."
    }
  ],
  "diagram": {
    "version": 1, "width": 1600, "height": 900,
    "styles": {"changed":{"fill":"none","stroke":"@accent","ink":"@ink","stroke_width":3,"font_size":18}},
    "elements": [
      {"id":"workspace","kind":"node","shape":"entity","label":"Workspace","x":100,"y":200,"width":300,"height":160,"fields":[{"name":"id","type":"ID","key":"pk"}],"style":"normal"},
      {"id":"account","kind":"node","shape":"entity","label":"Account","x":100,"y":520,"width":300,"height":160,"fields":[{"name":"id","type":"ID","key":"pk"}],"style":"normal"},
      {"id":"project","kind":"node","shape":"entity","label":"Project","x":1100,"y":350,"width":300,"height":160,"fields":[{"name":"id","type":"ID","key":"pk"}],"style":"normal"},
      {"id":"before-owner","kind":"edge","from":"workspace","to":"project","points":[{"x":400,"y":280},{"x":800,"y":280},{"x":800,"y":400},{"x":1100,"y":400}],"tail":"only-one","head":"zero-or-many","line":"dashed","style":"secondary","label":"Before: workspace owner","label_box":{"x":490,"y":215,"width":360,"height":45}},
      {"id":"after-owner","kind":"edge","from":"account","to":"project","points":[{"x":400,"y":600},{"x":800,"y":600},{"x":800,"y":460},{"x":1100,"y":460}],"tail":"only-one","head":"zero-or-many","style":"changed","label":"After: account owner","label_box":{"x":490,"y":640,"width":360,"height":45}}
    ]
  },
  "bindings": [{"change":"project-owner","element":"before-owner"},{"change":"project-owner","element":"after-owner"}]
}
```

Use `create` with `after`, `delete` with `before`, and `change` with distinct
before/after text. Preserve stable change IDs. Describe endpoints, multiplicity
and why; keep unknown details explicit. No relationships are inferred or applied
to a database. An explicit no-change assessment is
`{"summary":"Presentation changes only; data relationships are unchanged.","changes":[]}`.
### Link existing entities to the overall ERD

Read `query inventory --kind data-entity --saga SAGA` and follow its pagination.
Use the returned stable `target` and exact `content_digest` for an existing entity.
On the corresponding native node, author the existing diagram `source` object:

```json
{"target":"urn:change-saga:app:data-entity:project","revision":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
```

This object is the node's `source` value, not a separate Plan field. The example
hash is illustrative: replace both values with an actual query result. The
compatibility-named `revision` field stores a content digest; Git owns history.
It identifies the **assessed baseline**, even when the Plan draws proposed fields
or connections differently. It does not claim the proposed state already exists.
Existing context nodes can have source pins without a change binding. Changes
still require explicit bindings to the visual elements explaining them.

Selection opens the exact assessed definition, shows whether that pin is current,
stale, retired or unresolved, and offers **View in overall ERD** for each matching
appearance in the whiteboard assigned the ERD role. Matching uses the saved entity
target and digest, never its label. The ERD destination retains its own exact board
digest and instance path, including nested or repeated appearances. If there is no
assigned overall ERD, no matching appearance, or unavailable content, keep that
limitation visible and use the independent assessed definition when available.
Never route a stale pin into a different current entity value.

For an existing relationship, an edge may pin its owning data entity with the
same `source` object plus `relationship: "STABLE_RELATIONSHIP_ID"`. Read that
relationship from the exact owner definition first. A newly proposed relationship
has no existing edge pin; pin its existing endpoints and label the new connection.
A newly proposed entity with no canonical definition has no source pin: label it
as new and explain it. Do not manufacture a canonical definition or refresh pins
just to obtain a link. `plan set --data-model-source` validates source resolution
before preview or publication; it never edits the overall ERD or grants coverage.
When a baseline changes, reassess the affected Tasks and Plan explicitly before
replacing the source digest.

An absent assessment means unassessed. `query plan` exposes `data_model` and each
slide's Task targets. Strict older readers, including v0.9.1, reject authored
`data_model`; upgrade them before adding it. Existing Plans without the field
remain compatible.
