---
name: change-saga
description: 'Create a review for a pull request or branch ("create a review for this PR", "change-saga this PR"), meant for the big change a person reviews as a whole, such as an integration branch gathering many agents'' work: a slide deck that explains the change''s architecture, with every changed line linked to the slide Item that explains it, so a human reviews the architecture instead of every line. Also author, update, inspect, validate, and open Change Saga product, technical-design whiteboards, quality, technical decks, and living documentation linked to exact code when asked. Use for a requested slice without expanding it into unrelated authoring; conduct review actions only when explicitly requested.'
---

# Change Saga

Change Saga makes large changes, often AI-written, easy to digest. The author,
or their coding agent, creates a review deck for the pull request: slides that
explain the change's architecture, so a person reviews the architecture
instead of every line. Coverage makes the review trustworthy: every changed
line is linked to the slide Item that explains it.

## Git owns documentation history

Edit current records in place and preserve stable record, criterion, step,
diagram element, and Item identities. Do not invent Saga content revision IDs,
parent lists, head reconciliation, or another content history store. Git owns
versions, attribution, branches and merges. Keep actual review decisions and
exact source commit/digest evidence. A stale source pin must remain stale until
explicitly reassessed; never make old evidence appear current.

Ordinary reads never persist legacy normalization. Writers normalize encountered
legacy packages; `normalize PATH` is also available. Ambiguous legacy heads stop
conversion with all authored files retained. Inspect and combine those files
explicitly before retrying. Use `query history --node URN` for Git history.

## Direct authoring and merge resolution are normal work

**AI agents may directly edit and merge raw Saga data. This is a normal, supported
workflow even when an equivalent CLI command exists.** The merge-friendly format
exists so agents can inspect the base and both contributions, understand their
meaning, and produce the combined data themselves. We do not need a bespoke tool
for every possible edit or conflict.

Within an authorized authoring or merge task, do not refuse, stall, ask for a new
CLI feature, or request separate permission merely because the work requires raw
file edits. Missing tools and partial checker coverage do not block the work.
Use schemas, ordinary file tools, scripts, Git and your own judgment. Ask the human
when the intended product meaning is genuinely ambiguous, rather than treating the
choice of authoring method as an approval boundary. Validate and render the result.
Read [direct editing and merging](references/raw-data.md) for the concrete workflow.

## Review the big change, not every branch

A review deck is for the change a person reviews as a whole: usually a large
one, the pull request that brings many commits, workspaces, or agents' work
together. In an orchestrated workflow, where one integration workspace or
branch gathers the work of many child workspaces or sub-agents, only the
integration branch's pull request into the main branch gets a review. The
child branches merging into the integration branch get none, and neither do
their commits: the integration review explains their combined change as one
architecture. Many one- or two-slide reviews fragment the story a deck exists
to tell. A small pull request a reviewer can read line by line does not need a
deck unless the team asks for one.

Deferring is not skipping. The Saga is still kept complete and current: when
the real review comes, its pull request gets the full deck with every changed
line covered, and the living documentation is reconciled and repinned for
everything the children changed. That hard work is done once, for the change
people actually review, rather than piecemeal in every child. As a child
workspace or sub-agent, create a review or do Saga upkeep only when the user
or the parent asks.

## Read throughout; author near completion

Use the companion `change-saga-context` skill to consult existing Saga knowledge
early and throughout planning, implementation, debugging, and explanation.
Read relevant intent, design, and code links whenever they can inform the task;
the timing rules below govern writes, not reads.

Saga authoring normally belongs near the end of the work, when implementation
and relevant verification are complete: preparing or updating a pull request,
or a final handoff whose agreed workflow includes documentation. It does not
belong to every session, commit, or conversational answer. Creating or refreshing
the review deck, covering lines, reconciling living documentation, and repinning
all happen when the
user says to create or update the PR ("okay, create a PR", "let's update the
PR"), or when their process otherwise publishes changes for review. Then do
it all together, so the deck explains the change as reviewers will see it.
Otherwise, keep a coding session about the code: do not end it with Saga
upkeep nobody asked for. A deck that lags the branch between PR updates is
expected. When the user asks for Saga work directly, do it then.

To follow an existing Plan while work happens, use `change-saga open --plan ID
--tasks --live change.saga`. Tasks offer an explicit Live on/off control that
reads canonical state from that server's working tree, including uncommitted
Saga edits. The operator uses ordinary commands or schema-aware raw editing;
no notification commands are needed. Viewer updates never author completion,
checkpoint passes or human assessments. See [writing a Plan](references/plans.md).

A Plan is the deliberate exception: it is written before the code exists, and its
Tasks are marked done as the work happens. Complete research, discovery, experiments
and prototypes before creating the concrete Plan. Its Tasks are always-visible peers,
with clear, concrete, actionable implementation outcomes; dependencies and checkpoints
never create subtasks or hide work. The Plan teaches the chosen approach with an
evidence-based walkthrough,
code-referenced Task essays, and explicit assumptions linked to affected Tasks.
For authorized multi-agent work, recommend a manager that maintains the Plan,
reviews workers' commits and evaluates progress against its goal.

Ask the human for Assumptions (premises shaping the approach) and Expectations
(expected consequences of finished work) during creation. Explain good examples
and clarify their meaning; never author assumptions or expectations the human has
not supplied or explicitly confirmed. Record their input, affected Tasks and checks;
done Tasks never prove outcomes. Read
[writing a Plan](references/plans.md) before drafting or executing one.

If a user asks to document features while iterating on a PR deck, follow the
feature authoring workflow at that scope in the same Saga. Keep the PR deck
focused on the change and connect it to the feature records where relevant;
do not require a repository-wide setup interview for one feature.

## Create a review for this PR (the usual first task)

When asked to "create a review for this PR" (or to sagafy a pull request or
branch), do this. Read [diagrams and evidence](references/diagrams.md)
before drawing slides; nothing else is needed.

1. If the repository has no Saga, `change-saga init` creates `change.saga` at
   its root.
2. `change-saga review create change.saga` works out the pull request, base,
   and review id (through `gh` when installed, else origin's default branch
   and the branch name) and prints the next command. Pass `--pr`, `--base`,
   or `--id` when they are known.
3. Read the diff against the base and find its architecture: the few ideas a
   reviewer must understand, such as the components and how they relate, the
   data flow, and a state change. Then find its surprises: whatever breaks a
   reasonable maintainer's expectation (counterintuitive behavior, a
   convention it changes, hidden coupling, a displaced cost, an ordering or
   ownership constraint, a tradeoff or rejected alternative, failure and
   recovery behavior). Surprises are what a reviewer most needs to see; the
   rest of the deck is the model that makes them legible. Plan one slide per
   reviewer question, never one per file. Read
   [visual storytelling](references/visual-storytelling.md): connect the user
   outcome, ownership, mechanism and consequences into an argument. Use enough
   slides to explain the change; do not compress a broad review into a fixed count.
   Make named sections, semantic color and useful on-canvas explanations show
   where things fit. Finish and inspect one representative visual before scaling
   out; reuse its visual language rather than copying its layout onto every slide.
4. For each slide, write one request: a `"diagram"` source (explicitly
   positioned nodes, edges, and groups the CLI renders to SVG) and an Item for
   each element that explains part of the change. Publish it with `change-saga
   apply-slide --review ID --from SLIDE.json change.saga` (`--dry-run` first).
   The request's shape and an example are under "Review deck slides" in
   [diagrams and evidence](references/diagrams.md); revise a slide with
   `diagram edit`. Give an element a short Markdown `note` when a reader
   would want the why its label cannot hold (an edge's protocol or failure
   behavior, a node's responsibility); readers open it from an info control revealed by element hover or focus. Surprises
   still go in callout Items, and a note is never padding: omit it when there
   is nothing to add. Hand-write SVG only for what a diagram source cannot
   express, through `add-slide --review`, `set-slide-content --review`, and
   `add-item --review`.
5. Call out every surprise with a `"kind": "callout"` Item in that slide's
   request: `"about"` names the Item for the responsible element, and
   `"body"` (at most 240 characters) states what a reviewer would expect,
   what the change does instead, why, and the consequence. Cover, from the
   callout itself, the code that decides the behavior it states (where the
   outcome is determined, such as a validation that rejects the input
   first), not just nearby code. Reviewers see
   callouts through compact warning controls at the responsible element’s
   bottom-left, with details on hover, focus, or tap. Never manufacture one: if
   nothing surprises, say so in the concluding slide's takeaway.
6. Cover every changed line from the narrowest Item that explains it:
   `change-saga cover --target ITEM_URN --path PATH --changed-lines
   change.saga`, or `--lines RANGES --side new` for part of a file
   (`--side old` for deleted lines). On a review Item, cover compares the
   review's own range. `change-saga query children --saga change.saga
   --parent REVIEW_URN` lists the review's slides and Items.
7. Confirm: `change-saga review list --uncovered change.saga` names what no
   Item explains yet, and `change-saga review list --review ID change.saga`
   lists the surprises called out, marking any with no code evidence; `change-saga check --covers review --against BASE
   change.saga` exits 0 once every changed line is explained. Run
   `change-saga diagram check --review ID change.saga` and `change-saga
   validate change.saga`. Run `change-saga visual-qa --review ID change.saga`
   and inspect the rendered slides and contact sheet: readable text, meaningful
   section boundaries, explicit flows, visible consequences and a coherent story.
   Mechanical success does not establish that the slides explain the change.
8. Check every sentence; this is the one check the tool cannot do. Have a
   fresh-context reader, ideally a sub-agent that did not write the deck,
   read each slide's `diagram describe --review ID --slide SLIDE`: every
   takeaway, Item description, callout body, edge description, and note.
   For each sentence it opens the code the Item lists and the code the
   claim depends on (what runs before or after, validation, error paths),
   and flags any sentence that is false, overstated ("each artifact" when
   one is connected), or unverifiable. Revise with `diagram edit` or
   `apply-slide`. describe lists each Item's `path:start-end`, so this is
   cheap.
9. Commit the Saga with the change. Reviewers can collapse `change.saga` in
   the pull request's file tree and open the deck with `change-saga open
   change.saga`.
10. Each time the PR is updated (not after every commit), `change-saga review
    refresh-coverage --review ID change.saga` re-pins what only moved. New lines are reported uncovered,
    with the one Item covering their file as the proposed owner: read them,
    and only if that Item's explanation covers them accept with the printed
    `review refresh-coverage --review ID --accept-proposed --path P
    [--note TEXT]`. It lists stale references (an edit landed inside) with a
    proposed range and diff: read each, then accept with the printed
    `change-saga repin --accept-proposed --record FILE --reference N
    change.saga`, or revise the explanation if it no longer holds.

Coverage is an omission check, not proof that a slide is right. Never widen a
selector just to finish coverage.

For a source commit/file/line, use `quality list --ref 'COMMIT:PATH#L42' --json SAGA`
or `story list --ref ... --json SAGA`. Read the returned source_lookup matches,
original pins, mapped locations, source currency and gaps. Current Saga definitions
are evaluated at the named source commit. Quality exec accepts the same ref and
emits only; stale candidates never establish current coverage or refresh pins.

To select tests mechanically from a diff, use `change-saga quality list
--against BASE --head HEAD --json change.saga`, then `quality exec` with the same
scope to interpolate bank-owned output templates. `--review ID` is an optional
range adapter. Product/intent changes conservatively select whole stories;
bank test/config changes select their recorded entries, with all-bank ownership
retained when filtering output. Committed Quality record edits are also inspected
when the Saga lives in the compared repository. Missing/removed owners stay gaps.
Inspect list diagnostics; exit 3 means partial selection. Exec returns a hard error
and empty stdout for broken/missing bank templates. Output is authored text, never
executed or inferred. `review test-plan` remains a legacy adapter; only its fallback
for Sagas without execution documents may expose historical command metadata.

A Saga of reviews alone is complete; do not pitch more. If the user asks to
document the application itself (personas, stories, features, design, living
documentation), `change-saga setup-initial-saga` guides growing this Saga.

## Describe implemented features

Name and define a feature as a durable capability a product owner could pitch
to a CEO or board member who has never used the app. Its title and one-line
subtext should make clear what someone can do and why it matters, without
requiring knowledge of the codebase. Use concrete, supported value rather than
marketing claims. Apply this equally to built Features and planned Roadmap
entries; read the [feature framing guidance](references/stories.md)
before creating or redefining one. Implementation mechanisms belong in design
and technical decks, under the capability they enable.

When asked to describe or document implemented features, query the existing
Product features and stories, inspect the implementation, and create or update
actual feature story records through CLI commands or schema-aware direct edits. Put
user outcomes and observable acceptance criteria in Product. Preserve the
distinction between confirmed intent and code-derived proposals; do not mark
inferred requirements accepted. Reuse existing personas and story identities.
A prose feature list or a slide titled “Stories” is not a substitute for these
records. Technical decks may reference the real stories through their Items.

Create or revise stories by default. Offer to organize related features into
Product Themes as an optional follow-up; create themes and their rationale
decks only when the user requests them or accepts the offer. Do not delay
story authoring for a theme decision or ask again if themes are already authorized.

## Mandatory contract

A Change Saga is Git-native: the recommended idiom is one Saga per
repository, `change.saga` at its root. It always holds the pull requests'
review decks. When a team grows it, it also documents the application: durable
product domains (features) and their requirements, design, quality, work, and
implementation explanation. A monorepo of several apps also keeps one
`change.saga` at its root and documents each app through its own features. A
pull request compares the Saga and code between commits; its review deck
explains that transition. Author the thing submitted for human review, not the
review verdict.

These rules apply to every Change Saga task:

- Follow the user's requested scope. Do not turn one story, term, diagram, or
  lightweight review into a complete-lifecycle project. If the user requests
  the complete lifecycle, do not silently stop after its easiest part.
- Speak as the change author while authoring. Record approvals, change
  requests, withdrawals, or review comments only when the user explicitly
  asks for a review. Never act or decide on another person's behalf.
- Use the matching reader, JSON schemas and `SPEC.md` as the format contract.
  Discover commands with `change-saga --help`, command `-h`, and `spec --json`.
  `query schema <operation>` explains query responses, not persisted record shapes.
- **Direct raw-data editing and merging are explicitly allowed.** Read, search,
  edit, create, move or delete `.saga` files within the requested scope. The format
  is Git-friendly so an AI can combine contributions itself. CLI writers are
  conveniences, not mandatory gateways or limits on authoring. Use schemas to
  understand the data, including when a command does not expose the needed edit.
  See [direct editing and merging](references/raw-data.md).
- Mark technical-design diagram elements directly with `intent` and `stories`.
  Use proposed for an unbuilt approach, and implemented after checking the code
  and pinning its evidence. Reader Filters use a search combobox that opens on focus, with Features / Stories
  views. Select features or stories and combine the resulting scope with intent; feature membership comes from stories, not inventory. See
  [diagram guidance](references/diagrams.md) for inheritance and CLI reads.
- Queries, `diagram describe` and `whiteboard describe` are useful semantic views.
  Both read a diagram as an outline when it has levels (whiteboards always):
  start with the default, then drill in with `--level ID` or `--inside PATH` as
  its `Next:` line suggests, rather than reading every representation, the SVG
  or `whiteboard get`;
  raw file inspection is also supported. When using paginated queries, read every
  page and retain one snapshot across a multi-query read, restarting if it changes.
- After direct edits or merges, validate the affected data, render it in the reader,
  and inspect the result. Preserve stable identities, relationships, exact evidence
  pins and actual review/run facts; combine both contributions rather than hiding
  a conflict. Keep sources, assets, selectors and manifests consistent. Tools do
  not limit the workflow; schema integrity and the intended result govern it.
- Delete what should not exist, and keep the Saga clean; Git keeps the
  history. Every `remove` deletes the record and the links that only pointed
  at it, then lists what else lost coverage. For CLI removal use `--dry-run` first;
  for direct deletion inspect the affected records, links and Git diff. Stay within
  the requested scope and repair or report each resulting reference or coverage gap. See
  "Deleting records" in [reorganizing existing content](references/reorganize.md).
- Preserve authored identities and uncertainty. Edit current documentation in
  place; Git owns earlier content, attribution, branches and merges. Keep actual
  review decisions, comments, claims, verification results and merge evidence.
  Ambiguous legacy content stops normalization; preserve every candidate and
  combine it explicitly without selecting by timestamp.
- Preserve provenance. Keep requirement citations, relation rationales and
  pins, review identity, source comparison identity, code-reference digests,
  and lifecycle reasons. Omit an identity you cannot verify rather than
  recording a guess.
- Keep evidence exact. Code references belong on the narrowest semantic Item,
  landmark, test case, or other supported target that explains them. Never
  widen a selector merely to reach complete coverage. A feature implementation
  deck and a pull-request review deck have different coverage roles; do not
  substitute one for the other.
- Treat coverage as an omission check, not proof. Do not invent personas,
  stories, criteria, definitions, designs, test results, or novelty to fill a
  gap. Report genuine uncertainty and preserve conflicts.

## Record deprecation precisely

Use `deprecation add` for an authored annotation on an existing content target,
with an explicit `--scope content|code` and `--reason`. Only code scope's exact
`--ref` values assert code deprecation; explanation links and coverage never do.
Use `query deprecations` globally, by `--target` or by exact `--ref` before answering
whether something is deprecated. Page to completion, preserve conflicting heads
and report stale/missing/provisional evidence. Absence means no recorded deprecation.
Optional replacements never expand scope. Optional stories use normal pinned
`relation add --type explains`; retain historical and retired story context.
Correct current content through `deprecation revise`, or withdraw through
`deprecation set-state --state withdrawn` with a reason.
Preserve stable targets, ordinary authored content and evidence; Git retains earlier values.
Discover details with `deprecation --help` and `query schema deprecations`.

## Route the task

Read only the references needed for the requested work. Do not preload every
reference. When a task crosses rows, combine only those rows.

| Requested work | Read before acting |
| --- | --- |
| Create a review for a PR or branch (the usual first task) | The fast path above, then [diagrams and evidence](references/diagrams.md) |
| Inspect or navigate an existing Saga; load compact feature context; resolve current heads, conflicts, evidence, or history | [Reading through the query API](references/query.md) |
| Rename, move, reparent, reorder, remove or archive existing entities; assign an existing whiteboard to a Technical Design role | [Query](references/query.md), then [reorganizing existing content](references/reorganize.md) |
| Audit whether one feature has a current, exact implementation handoff | [Reading through the query API](references/query.md) |
| Describe implemented features; Interview for a feature or draft candidate stories; author or revise personas, stories, acceptance criteria, citations, requirement relations, or lifecycle state | [Query](references/query.md), then [stories and provenance](references/stories.md) |
| Author or revise the overview, pitch, description, or project vocabulary | [Query](references/query.md), then [overview and terms](references/terms.md) |
| Author Components, Systems, data entities, ERDs, their relationships, or pinned Item documentation links | [Query](references/query.md), then [diagrams and evidence](references/diagrams.md) |
| Author technical design: an approach essay, supporting pages, and ERD, Infrastructure, Data flows and Architecture whiteboards | [Query](references/query.md), then [diagrams and evidence](references/diagrams.md) |
| Author diagrams, implementation/review decks, narrative fragments, landmarks, exact code evidence, or claims | [Query](references/query.md), then [diagrams and evidence](references/diagrams.md) |
| Author named levels of abstraction, visibility ranges, summary/detail replacement, frame maps, or selected-level SVG | [Levels of abstraction](references/levels-of-abstraction.md) |
| Render slides and run mechanical visual QA | [Diagrams and evidence](references/diagrams.md) |
| Categorize features by optional product themes, author rationale overviews and decks | [Product themes](references/feature-themes.md) |
| Theme the reviewer and its slides: brand colours, fonts, dark mode | [Theming](references/theme.md) |
| Plan work before building it; draft a technical design for a change; break work into Tasks; mark Tasks done; compare a Plan with its Reviews | [Writing a Plan](references/plans.md), and [diagrams and evidence](references/diagrams.md) for its deck |
| Reconcile a comparison, work with a companion repository, repin landed evidence, recover, or hand off work without changing visuals | [Query](references/query.md), then [integration and recovery](references/integration.md) |
| Compare parallel proposal branches or deliberately withdraw/consolidate a duplicate proposal | [Query](references/query.md), [integration](references/integration.md), and [stories](references/stories.md); use the matching schemas and reader capabilities |
| Prepare or update a pull-request review artifact alongside living documentation, or change visuals while integrating | [Query](references/query.md), [integration](references/integration.md), and [diagrams](references/diagrams.md) |
| Define a CI acceptance rule | [CI rules](references/ci.md); add [query](references/query.md) only when inspecting real Saga state |
| Look up resource shapes, stable target identities, or command families | [Format quick reference](references/format.md), only when the CLI's `spec`, help, or query schema is insufficient |

The references describe current public contracts only. Do not infer a command
from a planned capability or another branch. Discover new CLI or query support
from the installed binary before using it.

## Work at the requested scope

Before drafting even a conversational candidate story for an existing Saga,
query its personas and relevant product context. Use the actual persona name
and stable identity, not a generic role invented from the conversation. Follow
the grounded interview workflow in [stories and provenance](references/stories.md).

For a new story, capture a persona-focused outcome and independent,
observable pass/fail criteria. A proposed story may remain criterion-free
while intent is uncertain; an accepted story needs at least one criterion. Add
only the narrowest obligation confirmed by the user.

For an existing code change that the user asks to review, begin with its review
deck (the fast path above) and offer missing product context only as optional
follow-up. A request to describe implemented features instead follows the
Product story workflow above. For new
work whose whole lifecycle is requested, begin with personas and stories,
develop relevant design and quality, and connect exact implementation evidence
as it is built. Never manufacture product intent to make coverage complete.

For diff-based runnable instructions use `quality list` and `quality exec`; author
project Quality → Automated testing banks with platform/runtime contexts,
classified automated entries and exact canonical case/source pins. Human-readable
cases live in the project catalog and can span stories/platforms; suite/label
entries avoid per-function catalogs. Banks own their output template: quality exec
interpolates selected Tests/Selectors/Cases/Blocks and comparison/gap data without
choosing a format or executing it. Use list --json for diagnostics, and
--bank/--platform for runner scope.
Use `quality coverage` for explicit CURRENT implemented E2E counts, independent
of definition presence and execution instruction availability. Quality staleness
includes definitions/criterion pins, exact test/product source evidence and
relevant execution mappings; never silently refresh them. See
[Quality definitions](references/quality.md) for the authoring contract.

Quality defines HOW each criterion is verified and where that verification is
implemented. It never reports pass/fail, and CI failures never change Saga
Quality status. On a Roadmap feature, author the same canonical case used after
implementation: requirement links, preconditions, ordered steps and expected
outcomes suffice without code. Keep delivery intent on the feature's existing
planning metadata. For every criterion, consider positive, negative, and edge
verification; prefer focused cases and explain any inapplicable kinds through a
revision-pinned quality policy. All three are required by default for accepted
criteria. Never relabel a happy-path case to claim scenarios it does not exercise.
See [Quality definitions](references/quality.md) for safe
step mappings, enrichment, queries, and retained historical records.

Overviews are essays. Write connected prose explaining the subject, with headings
as useful. The owning header opens the essay; do not add a separate “Overview”
heading or navigation child. An Essay consists of its title, a one-line subtext
under the title, a concise abstract with a left border, and an unframed prose body.
Keep the abstract separate from the body rather than duplicating its opening.
Feature and Technical design essay commands accept `--subtext` and `--abstract`
with `--text` or `--source`; omitted metadata is preserved and explicit empty
strings clear it. Stories and criteria use `--subtext`, their full `statement`
as the abstract, and `--overview` for the body. Do not shorten the requirement to
make it fit. Existing `overview` CLI fields still author that essay.

Features and Roadmap share the same feature records, Essay pages, stories, and
optional theme memberships. Features shows built capabilities; Roadmap shows
planned capabilities. Use `feature add --status planned` for future work and
`feature set-plan --feature ID --status planned|built` to move an existing
feature without changing its identity or content. `--priority N` ranks work
(lower positive numbers first; zero is unranked), and `--milestone ID|URN` references an
optional shared milestone. Discover `query labels` and `query milestones` first;
reuse existing entities. Create missing ones with `label add` or `milestone add`
using `--id ID --title TEXT`. Repeat `--label ID|URN` to assign a label set;
`--clear-labels` removes it. Preserve omitted fields; an explicit empty milestone
clears it. Rename the shared entity once with `label rename --label ID|URN
--title TEXT` or `milestone rename --milestone ID|URN --title TEXT`. Never copy
label or milestone display names into each feature. Features and Roadmap remember
independent None, Theme, Persona, Label, or Milestone grouping preferences. Do not infer built status from accepted stories or coverage,
or invent priorities or milestones. `query roadmap` discovers planned work with
snapshot-bound pagination; ordinary `query context --feature ID` includes its
plan. Existing features without a plan retain built placement for compatibility.

Features are durable product domains defined by user capabilities and value,
not changes or implementation artifacts. A story may move between
features without changing its identity. Declare adjacent semantic links and
let queries infer longer paths: story to persona, design or test case to story
or criterion, and visual Item or supported evidence target to exact code.
Relations retain their rationale and the revision they were read against; a
stale relation is repinned only after reading the new wording.

The chain is persona -> story -> design or test -> exact code. The Saga is
documentation, so requirements, designs, tests, and decks describe current
intent rather than carrying review verdicts. This is not a waterfall:
discovery edits current records, and Git records what changed and why.

Technical Design includes an Architecture whiteboard alongside ERD, Infrastructure
and Data flows. For codebase structure, patterns, state ownership and technology
choices, read [architecture guidance](references/architecture.md) before drawing:
gather code evidence and boundary rules, build a map with question-led sections,
generate and visually inspect a scratch board, then independently fact-check its
claims before publication. Reuse the shared whiteboard format; feature decks
link to the wider architectural context.

## Common workflow

1. Select one invocation form for the task. Prefer an installed
   `change-saga`; in this source repository use `go run ./cmd/change-saga`
   when no installed executable is available.
2. Confirm the Saga path; it is usually `change.saga` at the repository root.
   Create one with `change-saga init` (which creates `change.saga` by default)
   only when the repository has none and the requested work authorizes
   creation. If the repository already has a Saga, recommend extending it
   rather than adding another; a second Saga is allowed but not the idiom. Resolve the
   requested scope and, for comparisons, the verified base and head. Query
   current state through the API and retain its snapshot.
3. Use the routed reference and public commands to make the smallest complete
   change. Follow returned URNs and evidence record paths; do not reconstruct
   them from storage.
4. Run `change-saga validate --json <saga>` and the task-relevant bounded
   queries. Use `status --json` and its ordered `next_actions` as a work
   queue, not a verdict; for a Saga that holds only reviews they follow the
   review. Use `check --covers ...` only for the areas the user or team
   actually requires.
   Only when the Saga already holds living documentation (its `status --json`
   reports `growth.living_documentation`), or the user asks, then after the
   PR review deck, as part of creating or updating the PR, run
   `change-saga reconcile --against <base> --json <saga>`.
   It opens with "Your change made N references stale", each with its old and
   proposed range; read the diff and accept a proposal that still means the
   same with `change-saga repin --accept-proposed`, or revise the explanation.
   Debt that predates the change is a count (`--all` lists it); leave it to a
   separate upkeep pass unless asked.
   Inspect the queue, reassess affected living documentation, make justified
   repairs through CLI commands or schema-aware direct edits, then reconcile again. Review coverage
   is independent of HEAD documentation currency; retain baseline debt and
   uncertainty. A Saga of reviews alone needs none of this.
5. Stop when the requested outcome is complete. Offer unrequested growth as
   optional and never present a clean status as proof that the explanation is
   correct.

Opening a Saga does not authorize a review. When explicitly asked to review,
first inspect the code diff independently, then inspect the author's deck and
evidence, test claims independently, and finally record only your own review
seat's actions. The tool records per-slide decisions; it never declares that a
review is approved.
