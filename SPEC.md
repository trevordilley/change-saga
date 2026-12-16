# Change Saga format

A Change Saga is the durable, version-controlled documentation and history of
an application: its personas, its requirements, their design, how they are
verified, and how they are implemented, with every implementing line of code
referenced at the commit it was documented against. The application evolves
through many bodies of work; the Saga keeps all of its requirements current as
the code changes, and every change is a comparison of the Saga and its code
between two commits.

There is exactly one Saga format. It is identified by `version: 5` and the
schemas under [`schema/v5`](schema/v5). Readers reject any other manifest
version, a root `00-saga.json`, and a manifest `presentation` member. A Saga may
live in the code repository or in a companion repository; code references
resolve against the repository the manifest declares.

Git is the revision history. Saga stores editable current documentation and
stable identities, not an independent version-control graph. Git supplies
historical versions, attribution, branching, merging, and conflict resolution.
Actual review decisions and evidence remain domain facts; source commit and
content-digest pins preserve what an assertion relied on. Staleness is derived
from those pins.

### Current records and legacy normalization

The normative current layout and compatibility procedure are specified in
[Git owns documentation history](docs/git-owned-history.md). Record packages
retain their identity file and store authored `content` and current `state` in
one `current.json`, validated by
[current-record.schema.json](schema/v5/current-record.schema.json). Whiteboards
store `name` and `document` as content; prototypes include their state in their
content. No current content contains revision IDs, parent lists, head pointers,
or historical content arrays. Nested element identities remain stable.

A complete slide retains its `25-t-*.json` atomic publication path and stores one
`content` value under [slide-current.schema.json](schema/v5/slide-current.schema.json),
version 2. Asset and source digests remain evidence pins. Content edits replace
that record in place. Requests support `create` and `update`; an optional
expected digest checks concurrent edits without creating history.

Reads never persist normalization. Writers normalize encountered legacy record
packages under the Saga lock; `change-saga normalize PATH` does so explicitly.
References are converted from exact legacy revision URNs to content digests
before historical source files can be discarded. Legacy competing heads or
missing pin sources stop conversion without discarding authored content.
Publication precedes idempotent cleanup. A partial run can be retried; no
permanent migration history store is created. Older readers reject the new
component layout. Historical content remains available through Git commit
views and `query history`; Saga graph-history selectors and reconciliation are
not part of current authoring.

### Layout

A Saga documents one application. Material about the whole application sits at
the root; everything else belongs to a **feature**, a durable area of the
product. The manifest carries identity and source only: it adds no aggregate
quality, coverage, relation, or deck fields. A Saga's identity is the manifest
`id`, never its directory name.

A Saga is any directory whose name ends in `.saga`. The recommended idiom is
one Saga per repository, named `change.saga` at the repository root, which
`change-saga init` creates when given no path. A monorepo of several apps
follows the same idiom: one `change.saga` at its root, with each app
documented through its own features. The idiom is a recommendation, not a
validity rule: `<name>.saga` is equally valid, and a repository with more than
one Saga is neither invalid nor reported as a problem.

```text
<name>.saga/                   # change.saga by default
  saga.json
  ___overview/                 # product prose, technical-design essays, and vocabulary
    technical-design.fragment/ # the application technical approach
    technical-design-<page>.fragment/ # optional supporting technical pages
  ___designsystem/             # design-system references
  ___personas/<id>.persona/    # who the application serves
  ___featureflags/<id>.flag/   # flags and the stories or features they gate
  ___onboarding/<id>.deck/     # a deck that explains the application
  ___feature-themes/<id>.theme/ # optional product categories
    theme.json                  # authored Markdown overview and feature URN set
    ___slides/                  # normal rationale deck, role feature-theme
  ___whiteboards/<board-id>/current.json  # optional named whiteboards
  ___deprecations/<id>.deprecation/{deprecation.json,current.json}
  ___features/<id>.feature/
    feature.json
    <report content>           # chapters, sections, fragments
    ___requirements/
      prototypes/              # editable prototype definitions and pinned source assets
      stories/                 # stories and their acceptance criteria
      citations/
      relations/               # typed, pinned edges between resources
      coverage-exceptions/     # immutable per-criterion, per-axis decisions
    ___design/                 # technical design chapters
    ___slides/                 # the feature's implementation deck
  ___quality/                  # project-wide Quality under Overview
    policies/
    test-cases/<id>.test/
    banks/<id>.json            # platform/runtime automation and runner instructions
  ___claims/
  ___verifications/
  ___merges/                   # landed commits and their branch messages
  ___reviews/<id>.review/      # pull-request reviews: a deck, approvals, comments
  ___plans/<id>.plan/          # Plans: a deck and Tasks (section 9)
```

Report content and feature roots are invalid at the application root. No URN names
a feature, so every resource ID is unique across the whole Saga: a story, deck,
slide, fragment, or any other resource can move between features without breaking
a link to it.

Each record is interpreted by the schema its `$schema` names. Report content
records use the v2 component schemas, living requirement records the v3 schemas,
and deck, slide, and item records the v4 deck schemas; those
component versions are part of this one format, not separate formats. The
records introduced with the format are listed below. Every listed object
boundary is closed; record files are bounded to one MiB, collection limits are
enforced at runtime, and every ID uses `[A-Za-z0-9][A-Za-z0-9._-]{0,127}`.

| Record | Schema | Required semantic fields | Runtime-only checks |
| --- | --- | --- | --- |
| Manifest | `v5/saga.schema.json` | identity, title, source, `version: 5` | canonical repository identity |
| Product theme | `v5/feature-theme.schema.json` | mutable Markdown overview and many-to-many feature URN membership; Git history | optional; same-Saga members exist; one normal rationale deck |
| Feature | `v5/feature.schema.json` | immutable ID and creation time; mutable display title | directory name equals ID |
| Persona | `v5/current-record.schema.json` | stable persona identity, name, description, active/retired state | referenced personas exist |
| Term | `v5/current-record.schema.json` | name, definition, optional aliases, links and code, current state | distinct aliases, valid links |
| Flag | `v5/current-record.schema.json` | description, story/feature targets, off/on/retired state | targets exist; retirement is terminal |
| Relation | `v5/relation.schema.json` | endpoints, type, scope, pins required by the matrix, rationale, state, time | same Saga, no self-edge, canonical conflict ordering, graph acyclicity/currentness |
| Coverage exception | `v5/coverage-exception.schema.json` | one of six axes, criterion/revision pin, rationale, citation, supersession set | current revision, resolved citations, one unsuperseded head per criterion/axis |
| Test-case identity | `v5/test-case.schema.json` | immutable ID and creation time | filename/package match and one identity per package |
| Test-case definition | `v5/current-record.schema.json` | current definition, kinds, automation, ordered stable steps | unique step IDs |
| Test state | `v5/current-record.schema.json` | proposed/active/deprecated/retired | current domain transition rules |
| Quality evidence | `v5/quality-evidence.schema.json` | test revision, role, at least one locator, supersession set | current code references, resolved local URNs, acyclic supersession |
| Test run (deprecated history) | `v5/test-run.schema.json` | test revision, parents, source identity, result, evidence, execution time | immutable history, one root, acyclic graph; never a coverage/readiness input |
| Quality policy | `v5/quality-policy.schema.json` | criterion/revision, required kinds, allowed automation, rationale | resolved current criterion, acyclic supersession, one policy head |
| Plan | `v5/plan.schema.json` | title, ordered phases, prototypes, reviews, delivery time; Git history | one role `plan` deck; section 9 |
| Task | `v5/task.schema.json` | title, state, phase, story, same-Plan dependencies, code, sizing; Git history | every Task leads to a story, no dependency cycle; section 9 |

Nothing in a Saga is required up front. A first change is asked only to have
its implementation explained; personas, stories, design, quality, and terms
grow from there. Coverage is reported, never enforced (section 11).
Coverage-exception records are read and evaluated; no command writes them
yet.

### Application records

**Features** are durable areas of the product, not changes: revising a story that
belongs to an older feature refines that area in place. Features are listed in the
order they were created. A feature's ID and creation time are immutable;
`feature rename` changes its display title without changing its URN,
`urn:change-saga:<saga>:feature:<id>`. Moving a story
between features moves its directory and changes nothing else.

`feature remove` deletes only a feature that holds nothing but its metadata;
`feature remove --with-content` deletes it with everything in it (see Removing
records below). A feature can instead be archived: `feature archive [--reason TEXT]`
sets `archived` (and `archived_reason`) in its `plan.json`, keeping its planned
or built status and every record it holds. An archived feature is omitted from
the Features and Roadmap lists and from theme pages, its page stays reachable
with an archived notice, and status leaves it and its stories out of coverage,
so it adds no gaps. Its records are still validated. `feature restore` clears
the flag and returns it to its previous placement. A plan without the field is
not archived.

A planned feature can add stories to an existing feature without mixing
planned work into it. `feature add --augments ID|URN` or `feature set-plan
--augments ID|URN` records the canonical URN of another existing feature as
`augments` in its `plan.json` (an empty value clears it); only a planned
feature may augment. The reviewer's Roadmap shows the planned feature as
extending its target, and the target's page lists its planned extensions. An
`augments` link to a feature that no longer exists is reported by status as a
dangling reference.

`feature deliver --feature ID|URN [--into ID|URN] [--dry-run] [--json]`
delivers a planned feature into the feature it augments (or `--into`; it
refuses if neither is given). Under the Saga lock it moves every story,
citation, relation and repin directory, coverage exception, prototype and
annotation directory, test case, quality policy, and deck to the same place
beneath the recipient, so no URN changes, then deletes the planned feature's
directory with its `feature.json`, `plan.json`, and overview essay, and drops
it from feature themes. Content it cannot place (report chapters and fragments
other than the overview, design, anything unrecognized) is
listed, and the delivery refuses unless `--dry-run`. Like a removal it is kept
only if it introduces no validation error, and the dry run reports the same
moves. The output includes the planned feature's overview text, the delivered
stories with their criteria, and the next command. The delivery appends
`{feature, stories}` to the recipient's `overview_revision_pending`; status
lists each such feature under `overview_revisions`, and `check --covers
health` counts its overview as unhealthy, naming the delivered stories and
the `feature set-overview --feature RECIPIENT` command, until `feature
set-overview` on the recipient clears the field.

### Removing records

The Saga is the current documentation and Git is its history, so a record that
should not exist is deleted, never left for other records to point at. `story
remove`, `persona remove`, `term remove`, `flag remove`, `citation remove`,
`prototype remove`, `quality test-case remove`, and `feature remove
--with-content` delete the record and every record that exists only to link to
it or to something beneath it (a story's criteria): relations in
any state with their repin directories, prototype annotations, quality
policies, coverage exceptions, and theme membership. The removal runs under
the Saga lock and is kept only if it introduces no validation error.

Records with content of their own that named it (stories, slide Items' criterion
links, test-case steps, terms, flags, and onboarding or theme Items) are left as
they are. Status reports each current one as a dangling reference with the
command that adjusts it, and `check --covers health` counts it as unhealthy
until it is fixed. To make that possible, whether a term's, flag's, or story's
links and an onboarding Item's record still exist is not a load rule; it is
checked when current content is written; only current content is judged.
Every remove accepts `--dry-run`, which writes nothing and reports the same
removals, rewrites, and adjustments.

Product themes optionally classify features without moving or duplicating them.
Their stable URN is `urn:change-saga:<saga>:feature-theme:<id>`. A theme records
an authored Markdown overview and a set of canonical feature URNs; features may
belong to several themes or none. Its optional single rationale deck uses the
normal deck, slide, and Item format with role `feature-theme`. Missing decks are
shown as authoring gaps. Theme Items may reference existing personas, features,
or stories and may cite code; no code minimum or missing-code warning applies.
They cannot carry implementation criterion links. The viewer groups Features by
Theme (default when themes exist), Persona (derived from current story personas),
or All, retaining ungrouped features and stable deep links. See
[Product themes](docs/feature-themes.md) for authoring, limits, and query contracts.


**Personas** are the people who get value from the application: the "As a
<persona>" of a user story. A tool, an agent, or a system that operates the
product is not a persona, however much the product is built to work with it.
Personas are application-level current records containing `name`, `description`,
and `active` or `retired` state; they can be restored. Their stable URNs are
`urn:change-saga:<saga>:persona:<id>`. Git holds earlier content and state.
A story may name the personas it serves in `personas`; the list is
optional, but any persona it names must exist. A story's `priority` is optional
free text that the reviewer shows; the tool gives it no meaning. Persona coverage (which active
personas an accepted story serves, and which stories served only a retired
persona) is reported and never blocks.

**Feature flags** have a stable identity, current target list naming at least
one story or feature, and current state `off`, `on`, or `retired`. A current `off` or conflicted flag gates its targets, and a story is
gated directly or through its feature; a retired flag gates nothing. Status
reports each story as `not_implemented`, `implemented_not_enabled`, or
`implemented_enabled`, where implemented means every current criterion's
implementation axis is covered.

The **overview** is formal. Its parts are the project **name** (the manifest's
`title`), the **elevator pitch** (`___overview/pitch.fragment`), the
**description**, a short essay (`___overview/description.fragment`), and **terms
and vocabulary** (`___overview/terms/<id>.term/`), and the optional shared
**data-model overview** (`___overview/data-model.fragment/`). The data-model
overview is Markdown, rendered on the Data model page rather than duplicated
in the application overview; its version-2 fragment manifest follows
`schema/v5/data-model-overview.schema.json`, and Git holds its content history.
The optional **Ways of Working** area at `___overview/ways-of-working/` defines
four SDLC guidance pages, in this reading order. Definition of Done explains how
something becomes defined work and what must happen to consider it done:

1. **Definition of Done** — `work-standards.fragment/`, a Markdown essay
   following `schema/v5/ways-of-working-standards.schema.json`. Stable fragment
   and landmark IDs are authored data. Put exact evidence on narrow landmarks.
   Its three fixed child workflow essays are **Features**, **Tasks**, and **Bugs**,
   in that order, stored as `definition-of-done/{features,tasks,bugs}.fragment/`
   with `schema/v5/definition-of-done-work-kind.schema.json`. Each describes how
   that kind of work is defined and what makes it complete. Workflow rules and
   references to Jira or another operational workflow are authored data, with no
   built-in statuses, transition rules or extra approval requirements. Each child
   is optional and uses ordinary Markdown fragments, landmarks and exact evidence.
2. **Version Control Strategy** — `___slides/version-control-strategy.deck/`.
3. **Reviewing Work** — `___slides/reviewing-work.deck/`.
4. **Releasing Work** — `___slides/releasing-work.deck/`.

The three decks retain their listed IDs and titles and use role `ways-of-working`
(`schema/v5/ways-of-working-deck.schema.json`). Their normal Deck → Slide → Item
spine, authored Overview/Front/Back, diagram renderer, stable links, exact source
references and query readers are shared with other documentation decks. They teach
process: they are neither implementation coverage gates nor review verdicts.
Items may cite curated exact committed ranges of documentation, YAML, scripts or
source code with ordinary code-reference digests; evidence is optional, never a
demand to cover every changed line. They do not carry criterion links or
record/documentation pins. The defined reading order does not depend on deck ranks.

`overview set-work-standards` writes the overview essay; add `--kind features|tasks|bugs`
to write a child workflow essay; `add-deck --role ways-of-working`
creates one of the three decks; `apply-slide`, `deck overview`, `add-landmark` and
`cover` support ordinary content and evidence authoring. Schema-aware raw edits
are equally supported. `spec --json` exposes the storage and schemas at
`ways_of_working`; `query overview` returns the ordered authored page targets at
`data.ways_of_working`, with the three authored child targets at
`data.definition_of_done`. These essays are excluded from `data.overview_fragments`
to avoid duplicate essay listings. `query children` on the overview essay includes its
work-kind essays and landmarks, and each workflow Node names the authored
overview essay as its parent. Without an overview essay, child targets remain
discoverable at `data.definition_of_done`. Follow those targets with `query children`, `query fragment`,
`query slide` and `diagram describe`, retaining the ordinary snapshot contract.

The Overview directory and sidebar link to Ways of Working. Its directory is
`/ways-of-working`; Definition of Done is `/ways-of-working/definition-of-done`,
with child pages at `/ways-of-working/definition-of-done/{features,tasks,bugs}`.
The previous `/ways-of-working/work-standards` URL redirects to the overview,
preserving query parameters. Decks
use the native deck/slide/Item hash links and shared assets and evidence drawers.
Each page and the entire area are optional: existing Sagas require no migration
or new standards. Older readers reject this new Overview directory and deck role;
do not erase or flatten its content to make an older reader load it. Upgrade the
reader instead. Git owns content history; this introduces no revision graph.

Technical Design also owns `technical-design.fragment` and named
`technical-design-<page>.fragment` supporting Markdown essays. Other arbitrary
content may not live in `___overview`. Every part is optional; a missing part is reported as a gap and
never blocks.

A **term** names a word the project uses that a newcomer would not know. Terms
are current records like personas, containing `name`, `definition`, optional
`aliases`, `stories`, `records`, and `code`, and active/retired state. Their URNs
are `urn:change-saga:<saga>:term:<id>`. Git holds their earlier values.
`stories` and `records` link the term to the stories, personas, features, flags, or
other terms it relates to, and must exist. `code` holds code references
(section 5) to the lines that define the term, usually an enum value or a
constant. The links run both ways: a term reaches its stories and code, and a
line of code or a story reports the terms that reference it.

Term code references never count toward coverage; they are watched instead. A
term's current references are judged, so renaming the enum or constant it
names makes the term stale, naming exactly which term to update. When a
comparison adds an enum value or a typed constant that no term references, and
no term's name or alias matches it, a growth suggestion proposes defining it;
it never blocks. Recognizing enum values and constants is a conservative
per-language heuristic.

The **onboarding deck** is a flat deck with role `onboarding`, one per
application. Its Items carry `record`, the URN of a persona, feature, or story they
explain, and never own code references. Implementation decks keep role
`change` and never carry `record`. They may carry a separate pinned
`documentation` link to a Component or System.

### Components and Systems

A **Component** is an identifiable unit of logic/transformation with a name,
meaningful explanation, and exact pinned code. A **System** is a reusable
interaction/data-flow diagram whose ordered Component members pin their
revisions and whose directed interactions each explain their own exact code.
Systems also carry a name, explanation, and direct scoped evidence. There is
no prescribed C4 hierarchy, and terms remain a distinct vocabulary concept.

These inventory definitions support existing reusable deck evidence; they are
not required Technical design sections. A Technical design consists of the
approach essay and ERD, Infrastructure, Data flows and Architecture whiteboards described
below. Slide Items may continue to pin Component, System or data-entity
definitions while retaining their own context and exact evidence. A matching
name in prose or a diagram is not a declared dependency. Inspect declared uses
before claiming connected impact coverage; record counts alone do not establish
completeness.

Records live under `___inventory/components/<id>.component/` and
`___inventory/systems/<id>.system/`, with stable identity files and editable
`current.json`. Their stable URNs identify the Component or System, while
semantic links pin exact content digests. Components require 1–64 exact code
references in inventory format 1; Systems have 2–32 unique Component pins and
1–64 directed interactions with stable IDs and member endpoints. Each
interaction requires 1–64 scoped code references.
These evidence minimums describe legacy inventory format 1; current format 2
distinguishes proposed designs from implemented definitions as described below.

An implementation or review Item may carry `documentation: {target, revision}`
conforming to `v5/documentation-link.schema.json`; onboarding Items may not.
This field is separate from `record` and transfers **no code coverage**. The
Item must still explain its own exact scoped evidence. Pins enter the existing
Item/slide content digest; changing a definition does not mutate existing pins,
slide content, historical review content, or approval currency. New pins must
be current, active and unconflicted. Reads retain stale/retired/conflicted pins
with unresolved historical sources explicitly labelled; validation errors on missing pins and warns
on other noncurrent states. `query inventory` reports exact code health using
the existing code resolver, with snapshot-bound pagination; historical records come from Git. `query slide` returns its Items' documentation pins.

Public writers are `component|system add|revise|set-state`. Complete authored
content follows `v5/technical-definition.schema.json`; revision and parent IDs
are not inputs. The CLI resolves source commits and verifies digests before
atomically replacing current content under the Saga lock. See
[compatibility and migration](docs/git-owned-history.md#legacy-normalization).

### Technical inventory format 2

Format 2 is the current authoring format for technical inventory, including
Components, Systems, data entities and ERDs. Format 1 is retained for legacy
compatibility. These are storage generations within Saga version 5, not two
documentation styles or an ERD versus non-ERD choice. Choose diagrams according
to what they explain; using format 2 does not require an ERD.

When asked to author technical inventory, agents initialize it with the public
command below and use the current schema, without a format-choice interview.
Reading documentation or authoring ordinary slide decks needs no inventory
initialization.

Inventory format 2 is adopted only by `change-saga inventory adopt-format
--format 2`, which writes `___inventory/format.json`
(`v5/inventory-format.schema.json`: `$schema`, `format: 2`, `created_at`). Its
absence means format 1. Adoption rewrites nothing: legacy definitions keep their
bytes, read as `unspecified` intent, and their references have no evidence IDs.
Readers refuse format-2 records or Item fields without the marker, and refuse
any other marker value. Older readers reject the marker, the new directories
and the new Item fields, so they refuse rather than drop content. The Saga
manifest and every record `version` remain 5.

**Intent.** Component, System and data-entity definitions state `intent`:
`proposed` or `implemented`. After adoption every new Component/System
definition must state it. A proposed definition names `baseline`: the digest of
implemented content of the same record, pinned by digest,
or `"none"` (required for an initial definition). Git retains the earlier implementation; no baseline is inferred. A proposed definition may have no code. An
implemented definition names `delivery: {repository, commit}`: the Saga's
canonical source repository and the full commit, resolved once by the command,
at which its evidence was validated. It needs 1–64 references per owner. Each
interaction (System) and relationship (data entity) has its own `intent`; an
implemented edge requires an implemented owner and implemented endpoint
definitions, and nothing is promoted by cascade. Evidence code is health, not
intent: later drift does not demote an implemented definition, and intent never
implies verification, integration or approval.

**Evidence IDs.** In format-2 definitions every reference carries `id`, unique
across the whole definition (entity code, interactions and relationships). A
selection names a definition pin and an evidence ID, never an array position.

**Implementation assertion.** Publishing an implemented definition, or any
implemented edge, verifies every such reference's original bytes and digest at
its own commit and resolves it at the delivery commit: pure movement is
accepted and the original reference is kept; changed, deleted or unavailable
bytes refuse the definition. Any refusal writes nothing.

**Data entities** (`___inventory/data-entities/<id>.data-entity/`,
`urn:change-saga:<saga>:data-entity:<id>`, `v5/data-entity*.schema.json`)
describe logical payloads or persisted records: `fields` (0–64, curated;
`keys` roles `primary|foreign|unique|partition`, which imply no physical
constraint), `holders` (0–16 Component pins with a `role`; the resource is not
the entity) and outgoing `relationships` (0–64) with a stable `id`, exact
data-entity `destination` pin, `explanation`, `intent` and optional code.
`meaning` is `association` (requires `cardinality {owner, destination}` of
`unknown|0..1|1|0..many|1..many`) or `production` (requires `flow`
`owner_to_destination|destination_to_owner` and a `label`, no cardinality).
Incoming relationships are derived, never duplicated.

**ERDs** (`erds/<id>.erd/`) are authored views: an immutable offline SVG
`visual` stored at `assets/<sha256>.svg` in the record package, a `directory`
of 1–512 data-entity pins, and 0–512 `bindings` of a unique SVG element `id` to
exactly one entity pin or `relationship {owner, id}`. Bound pins must be in the
directory, so the visual is a subset; directory members without a binding are
omitted from the visual, not from the model. The SVG is allowlisted: only
static drawing elements in the SVG namespace and presentation/geometry
attributes, links only to same-document `#fragments`, no `javascript:` or
`data:` values, no SMIL animation, DTDs, CDATA sections, prefixed element
names or processing instructions other than one leading XML declaration, and
no external `url()`/`@import`. **Overlays** (`erd-overlays/<id>.erd-overlay/`) name an exact `erd`
definition as their baseline, an optional `feature`, `pins` that replace a
baseline entity's pin or add an entity, `removals {target, explanation}`, and
an optional visual whose bindings resolve against the composed directory. An
overlay never modifies the ERD, and a removal does not retire an entity. The
model (directory, bindings, meaning, cardinality) is readable without the SVG.

**Feature and story overview prose.** `feature set-overview --feature ID|URN
(--text MARKDOWN | --source FILE|-)` writes an optional ordinary Markdown fragment
at `___features/<id>.feature/overview.fragment/`. Its manifest follows
`schema/v5/feature-overview.schema.json` (the existing v2 fragment contract).
The immutable Feature identity is unchanged; fragment identity and Git history
retain normal query and deep-link semantics. `query context` exposes an optional
`feature.overview {target,path,media_type}` descriptor.

Story definitions have optional authored Markdown `overview`. Title is the short
value in navigation, and Statement the full authored need, normally “As a
<persona> I can <value>”; existing wording is never transformed. `story add|revise`
accepts `--overview MARKDOWN` or `--overview-source FILE|-`. Flag-based edits preserve omitted prose; explicit empty clears. Structured
requests replace the complete current content.
Criterion conveniences preserve overview. It participates in whole-story
obligation currency and changed-record context, without changing independent
criterion-content carry-forward or lifecycle acceptance semantics. Queries
expose current and Git-backed historical views. Both additions are optional: existing
Sagas remain readable without migration. See [authoring and reading](docs/feature-story-reading.md).

Acceptance criteria in a complete v3 story definition may have optional `title`
and Markdown `overview` strings alongside required `id` and `statement`.
Omission means absent; no generated title or prose is persisted. Criterion
add/revise commands accept `--title`, `--overview`, and `--overview-source`.
A criterion revise is a patch: omitted fields preserve current values, explicit
empty title/overview clears them, and an empty statement is invalid. Full story
edits replace the complete current definition. Criterion titles, statements,
and overviews all participate in criterion and whole-story obligation currency;
unchanged siblings carry forward. The stable `criterion_statement_changed` code
also covers title/overview changes. Queries expose historical and current prose,
and the viewer renders safe Markdown with the full statement always visible.
Older strict readers reject these optional fields when used; upgrade readers
before adopting them. Existing records require no migration.

**Multiple ERD documents and shared overview.** An app may have any number of
independently named ERD records: for example `sqlite`, `postgres`, and
`cross-store`. Each owns its name, explanation, current definition, SVG, directory,
and bindings. The ID `application` has no special priority. Documents can share
exact entity definition pins; a cross-store document can show production flows
between entities held by different store Components without inventing
cross-database foreign keys. An ERD remains one diagram document, not a mutable
collection of diagrams.

`overview set-data-model (--text TEXT | --source FILE|-)` authors the optional
shared Markdown overview. It describes how the separate documents relate.
Ordinary Markdown links are navigation, not validated inventory pins or evidence;
use canonical document routes (`/technical/erd/<id>`) and a stable target and digest when linking to exact ERD content. Actual entity and
relationship pins remain in ERD records. `query inventory` exposes the app-wide
`data_model_overview` fragment target, path and media type (or `null` when absent),
independently of inventory filters and pagination; `query fragment --target URN`
and `query history --node URN` read its content and Git history.

Without a `data-model` whiteboard, the viewer's `/technical/erd` page shows shared prose and
equal ERD document links, followed by overlays and data entities. Documents precede entities in
sidebar navigation. One unambiguous active ERD may additionally render inline;
multiple ERDs never select a primary by ID or ordering. Every document keeps
its existing `/technical/erd/<id>` route and exact content pins.

Compatibility: existing v5 Sagas and inventory formats 1 and 2 remain readable,
including old ERD definitions and SVG assets. Adopting this optional overview slot
changes the allowed v5 layout but adds no record fields or global/inventory
version bump. Older readers report the new slot as an unknown overview entry;
they do not silently discard it. Upgrade readers before adopting the slot.
There is no migration or automatic rewrite. See [ERD documents](docs/erd-documents.md)
for authoring and discovery.

**Items.** Implementation and review Items may pin data entities too.
`documentation_view` is the full commit of a saved Saga view that admitted a
non-current pin: the Saga must be committed inside its canonical source
repository at that commit, with the same identity and source, and the pin must
be that view's unambiguous active current definition. Sagas kept in a companion
repository cannot use saved views. `selections` (0–64, `v5/item-selection.schema.json`)
each hold a unique `id`, a `path` of 1–8 pins starting at the documentation pin
where each hop is declared by the previous hop's saved definition (System member,
data-entity holder or relationship destination), an `evidence` ID in the last
hop's definition, and `code`: the same commit and path as that evidence, a
contained line range and the digest of the selected bytes only. Selections
never substitute newer definitions or widen ranges; validation errors when one no
longer resolves. Documentation and selections transfer no coverage by
themselves.

Public writers: `data-entity|erd|erd-overlay add|revise|set-state` alongside
`component|system`, with `--delivery REV` for implemented definitions and
`--visual SVG` for ERD kinds; `add-item`/`revise-item` `--documentation-view`
and `--selections`; `apply-slide` item `documentation_view`/`selections`.
Writers keep the lock and require explicit current or Git-backed evidence pins. See the
[records implementation note](docs/technical-inventory-records-implementation.md).

### Whiteboards for technical design

Technical design opens at `/technical` with one Markdown essay explaining the
application's general approach and linking to four whiteboards: **ERD** (ID
`data-model`, with proper crow's-foot cardinality and optionality),
**Infrastructure** (ID `infrastructure`, the actual platform/resource layout),
**Data flows** (ID `data-flows`, movement through key services and elements),
and **Architecture** (ID `architecture`, codebase boundaries, dependency direction,
state ownership, design patterns and technology tradeoffs). Architecture supplies
the shared context for feature implementation decks; it does not duplicate them.
Focused sections and linked supporting boards can explain separate mechanisms;
a supporting essay can hold the authoritative technology stack and rationale.
These replace Systems and Components as reading/navigation areas. Existing
inventory definitions and exact saved pins remain addressable.

`overview set-technical-design` writes `___overview/technical-design.fragment`.
With `--page ID`, it writes `technical-design-<ID>.fragment`, served at
`/technical/pages/<ID>`; `--title` sets a new page's title. All these fragments
must be Markdown. They use normal fragment identity and Git history. Essays
link to supporting pages and to board sections with `?focus=PATH`; boards retain
their histories in Git. Missing essays and boards are
visible authoring gaps. Other named boards remain available as supporting material.


Whiteboards are a spatial presentation form alongside long-form product essays
and implementation/review slide decks. They compose one technical-design
document from nested sections, diagrams, relationships and annotations. A Saga
can contain independent named whiteboards. Data models (ERDs), infrastructure
topology and system design are authoring applications of the same shared grammar,
not whiteboard types. There is no kind discriminator.
This adds no inventory kind, entity holder semantics or slide Item ownership.

**Storage and publication.** The optional
`___whiteboards/<board-id>/current.json` contains one editable document,
validated by [current-record.schema.json](schema/v5/current-record.schema.json).
Its content has `name` and a shared [diagram](schema/v5/diagram.schema.json)
`document`. The directory gives the board its stable identity. Directories must
be real and record files regular JSON. There may be at most 10,000 boards; a
board's authored diagram is limited to 1 MiB.

`whiteboard publish --id ID [--name TITLE] [--repo CHECKOUT] --from FILE|- PATH`
validates and atomically replaces current content under the Saga lock. Reads use
`whiteboard get|describe|check --id ID`; `--focus` selects an element appearance,
not a historical version. Git owns prior board versions. Whiteboards do not
currently support slide `diagram edit` transactions.

**Presentation metadata and navigation roles.** Optional
`___whiteboards/.metadata.json` is validated by
[whiteboard-metadata.schema.json](schema/v5/whiteboard-metadata.schema.json).
It contains `$schema`, `version: 1`, `saga_id`, `roles`, and `boards`. `roles`
requires `erd`, `infrastructure`, and `data-flows` keys and permits an optional
`architecture` key; no other keys are allowed. An absent Architecture role in
existing metadata is unassigned. Values are existing
board IDs or an empty string for explicitly unassigned roles. Each board may
occupy at most one role. `boards` maps existing IDs to optional display `name`
and `archived` properties. Archived boards cannot occupy a role.

Without this file, existing `data-model`, `infrastructure`, `data-flows`, and `architecture`
boards provide the corresponding default assignments. The first metadata edit
records those effective assignments. An explicit empty role never falls back
to a conventional ID. Subsequent publication does not override explicit role
metadata. Older readers reject metadata containing the new `architecture` key;
upgrade readers before assigning it. New readers accept existing three-role
metadata without migration. Stable whiteboard URNs are unchanged. Names and archival are presentation
properties; Git records earlier content and presentation values.

`whiteboard assign-role --id ID --role ROLE --expect ID|URN|none` replaces the
observed role owner under the Saga lock. A different current owner rejects the
operation. Moving an already assigned board between roles additionally needs
`--move --expected-snapshot SNAPSHOT`; `whiteboard list --json` returns that
metadata snapshot. `unassign-role --id ID --role ROLE` checks the observed
owner before clearing it. `rename --id ID --name TITLE`, `archive --id ID`, and
`restore --id ID` change presentation only. All metadata writes support
`--dry-run`, `--json`, and an optional `--expected-snapshot`; they replace one
file atomically. Archive refuses an assigned board and preserves direct and
historical reads. Git retains whiteboard history; normalization removes obsolete Saga graph files.

**Composition and sources.** Native elements use the shared diagram grammar,
styles, icons, groups, annotations and renderer. Groups can nest; frames may
embed ERDs. Sources identify a stable `target` and exact content digest in the
compatibility-named `revision` field, with optional `element` or owned
`relationship` selectors. Supported composition sources are ERDs and data entities, plus registered
prototypes on native `prototype` elements.
A frame pins a whole ERD. Component and System inspection uses an element's
`documentation` link instead. Source updates replace the current board only
after explicit reassessment. A stale pin never follows current content; exact
historical sources are read from Git when available, otherwise unresolved.

Repeated appearances have distinct instance paths. Connections address those
paths, retain their semantic endpoints at overview scale and may have authored
bends. Focused descriptions include transformed bounds, source pins and relevant
connection context. Opaque SVG imports render as whole diagrams; explicit source
bindings can support inspection, but internal targeting requires recorded bounds.
**Prototype nodes.** `kind: "prototype"` is a native rectangular element with
explicit geometry (width at least 240, height at least 180), style, label and
optional summary. Its required `source.target` is a canonical same-Saga
prototype URN; `source.revision` MUST be the exact `sha256:` authored-content
digest of its definition, with no element/relationship selectors. It MUST NOT
be decorative or specify a shape. Publication/check validates the registered
identity and exact saved definition; reads keep missing references explicit
without removing surrounding board content. Ordinary groups, connections,
notes and element metadata retain their meanings.

Portable diagram rendering emits a static title/summary preview. The whiteboard
MUST automatically run visible supported local prototypes in their transformed
canvas bounds without an activation click, selection or zoom threshold.
Multiple visible nodes may run simultaneously. Camera updates MUST preserve
frame identity and app state while a node remains visible. Viewport exit may
unload it; re-entry automatically starts a fresh session. Page teardown cancels
pending loads and removes all frames. Loading MUST NOT steal keyboard focus.
An optional Navigate canvas mode may route input over live frames to board
navigation without resetting them; direct prototype interaction is the default.
Repository and packaged HTML reuse the prototype viewer's opaque `allow-scripts` sandbox and contained `/p/`
resource routes. External/embed providers retain link-out behavior; this kind
grants no new permissions. Open prototype links to `/prototypes/<id>` with the
same `content_digest`, preserving the full viewer and its annotations. Stale,
retired, unavailable and unsupported sources remain disclosed. Exact definitions
may resolve through Git; missing definitions/assets/commits MUST NOT substitute
current content. Existing boards need no migration; older readers rejecting an
unknown element kind require an upgrade.

**Element references.** Semantic elements may carry optional `evidence` (code
references), `criterion_links` (the complete-slide Item link shape: stable `id`,
exact `criterion`, `story_revision`, and `rationale`), `record` (a same-Saga record
URN), and `documentation` (an exact Component, System or data-entity content
pin). Inventory-format-2 `selections` and optional `documentation_view` reuse
Item syntax and validation: exact declared pin paths, evidence IDs, contained
line subsets and selected-byte digests. Eligible selections contribute inherited
coverage; selection and containing-evidence health stay separate, including
semantic reassessment when only bytes outside a subset changed. `code` remains displayed code-block text; `source` retains its exact record
composition meaning. These additions are optional; existing diagrams and Sagas
need no migration. Decorative elements cannot own evidence or semantic links.
An evidence reference stores `commit`, `path`, optional inclusive `start`/`end`,
`digest` and optional `note`. Publication accepts commit-ish values and omitted
digests, resolves source bytes through `--repo` (default the Saga checkout), and
rejects a supplied digest that disagrees. Saved references contain full commit
OIDs and digests. Each stable owner is
`urn:change-saga:<saga>:whiteboard:<board>:element:<element>`.

Element code opens in the shared drawer at its exact saved Git commit and
range. Changed code makes the element stale in the reader, `references`,
`status`, health, and `reconcile`. Reassessment edits current content and its
explicit evidence pins. Git retains the earlier explanation; Saga stores no
board parent graph. Unchanged moved bytes use ordinary reference remapping.
Only current active boards contribute living documented-code coverage and
changed-line ownership. Review-deck coverage stays independent, and a
`documentation` link does not transfer its definition's code ownership.
Actions from an already-open page carry the board content digest and refuse a
changed board instead of substituting replacement evidence.

No internal structure is inferred from SVG artwork.

**Reading and validation.** `whiteboard get|describe|check --id ID PATH` reads
current content. `--focus PATH` describes an appearance and its context;
`describe --format json` returns structured output. `check` validates the
current composition and reports repository links in notes as non-blocking
warnings; it does not infer code ranges or rewrite prose. `validate PATH`
checks all named whiteboards. `--id` identifies the document; `--focus` selects
an element appearance. There is no kind selector or diagram command alias.

The reader at `/technical/whiteboards/<id>` provides pan, zoom, fit, focus and
shared source inspection. `/technical/erd` selects the effective ERD-role board,
defaulting to `data-model` only without metadata. Old `?revision=ID` page links
return an explicit removed-selector response; they never silently display
current content. Historical documentation is viewed at its real Git commit.
Technical Design navigation has ERD, Infrastructure, Data flows, and Architecture entries;
an assigned board has no duplicate sidebar entry. Other active named boards
and supporting essay pages remain discoverable from the overview. Named board URLs continue to identify
their original document regardless of its current role.
Whiteboard sources do not supply slide or review line coverage.

Display-name overrides apply to current views; Git views retain the name saved
at that commit. Archived boards are omitted from overview
discovery but remain in `whiteboard list` and `query whiteboards` with
`archived: true`, so authors can inspect and restore them. The query's
`data.snapshot` is the metadata CAS token, whereas its envelope snapshot binds
pagination to the complete listing; the latter is not a mutation precondition.

**Storage compatibility.** The optional subtree extends v5 without changing the
manifest or inventory format version. Current readers accept Sagas without whiteboards.
Older readers reject an adopted `___whiteboards` root as an unknown reserved
directory, including during server startup; upgrade readers before publishing.
There is no automatic migration of existing feature `___design` fragments or
older ERD records into whiteboards. See the
[ERD whiteboard guide](docs/erd-whiteboard-guide.md) for authoring and viewer details.

The optional metadata file also extends v5 without a version bump. Readers
predating presentation metadata reject that file as an unexpected whiteboard
root entry; upgrade before using these commands. New readers accept earlier
whiteboards with their default assignments. No content-history migration is
performed.

### V5 identities and quality records

Quality URNs are canonical and local to the manifest Saga ID:

```text
urn:change-saga:<saga>:test-case:<test>
urn:change-saga:<saga>:test-case:<test>:step:<step>
urn:change-saga:<saga>:test-case:<test>:evidence:<evidence>
urn:change-saga:<saga>:test-case:<test>:run:<run>
urn:change-saga:<saga>:quality-policy:<policy>
urn:change-saga:<saga>:coverage-exception:<exception>
```

A test has a stable identity and one editable definition. Its `steps` array is
execution order and preserves stable step IDs. `coverage_kinds` is a nonempty
unique subset of `positive`, `negative`, and `edge`; `automation` is `manual`,
`automated`, or `hybrid`. Current state is `proposed`, `active`, `deprecated`, or
`retired`; state does not imply a run result. Definition and state edits replace
`current.json` without an event graph. A proposed or active definition can
satisfy coverage with a step and a current direct `verifies` relation.

Quality evidence roles are `test_implementation`,
`implementation_under_test`, and `execution_artifact`. The first two require
one or more code references. Execution artifacts forbid code references and
require a verification or citation. Every evidence record contains the four
explicit arrays `code`, `verifications`, `citations`, and `supersedes`;
projection uses the supersession graph, never timestamps, to choose current
heads.

Quality documents HOW verification is performed and where it is implemented;
it never reports whether execution succeeded. A Roadmap feature uses the same
canonical test-case entities and reader as a built feature. Requirement links,
preconditions, ordered steps, and expected outcomes suffice before implementation.
Feature planning metadata remains the source of delivery intent; there is no
independent stored planned/implemented test state. The derived definition stage
is `planned` until current `test_implementation` evidence is linked, then
`implementation_linked`; outdated evidence is `stale_evidence`. None is a verdict.

Steps MAY carry `criteria`, a unique array of canonical same-Saga criterion URNs.
These refine the case-level `verifies` relations, whose `from_revision` and
`to_revision` pins govern currency. They neither create relations nor copy criteria.
Missing case-level relations are visible mapping issues. If any step declares
criteria, each covered criterion must occur on a step. Older definitions with
no step criteria retain their case-level coverage. Manual and setup steps need
neither criterion nor code references.

Implementation evidence MAY carry `steps`, a unique array of stable IDs present
in its pinned `test_revision`. Omitting it preserves case-level evidence. This
inverse reference lets steps navigate canonical evidence records without creating
a revision/evidence cycle: author the definition, link criteria, then append
evidence. One evidence record can map several steps; no code records are copied.
An absent step, duplicate ID, foreign/malformed criterion, or execution artifact
with step mappings is rejected before publishing. Evidence and relation pins do
not advance automatically after a definition edit. Actual evidence records are retained; Git owns earlier definitions. Step IDs
continue to identify the same authored steps across edits.

Runs and `execution_artifact` evidence are deprecated historical metadata. The
`quality run record` compatibility writer and schemas remain supported, including
immutable parent graphs and all four original result literals. `query
quality-runs` exposes them under `legacy_runs`. Runs, their results, missing
runs, conflicts, or stale pins MUST NOT affect coverage, readiness, health,
delivery evidence, or the Quality reader. Recorded commands MUST NOT be executed.
`query quality` returns definitions, requirement/step mappings, and implementation
evidence with revision currency, filtered by `--feature` or `--test` and paginated
by case. Code currency against the viewed source remains in `status`.

Compatibility: no migration or history rewrite is required. New readers accept
old cases without the optional arrays and preserve historical runs. Older strict
v5 readers reject newly authored `criteria`/`steps` fields and need an upgrade;
older readers also retain the old run-dependent semantics. Optional arrays alone
do not make their semantics safe. Status no longer emits run fields/states;
consumers should use definition/mapping fields or the explicit history query.

Policies are immutable per-criterion decisions. `required_kinds` and
`allowed_automation` are non-empty unique sets. In the absence of a policy the
quality projection requires `positive`, `negative`, and `edge` for each accepted
criterion. Missing required kinds remain visible definition gaps in status and
`check --covers quality`, even when another kind has a current verifies link.
A current revision-pinned policy replaces this default with its explicit set;
its rationale should explain why each omitted kind does not apply. Missing code
or unimplemented verification is not a reason to omit an applicable kind: define
a planned case instead. Stale or conflicting policies cannot waive the default.

Existing cases and explicit policies remain readable and unchanged. Older Sagas
without policies can now report additional negative/edge coverage gaps; this is
a stricter derived obligation, not an invalid record or failed execution. No
history is rewritten or cases automatically relabeled. Coverage exceptions use one of the six axes
`prototype`, `ux`, `ui`, `technical`, `quality`, or `implementation`, pin one
story revision, and require a nonblank rationale plus at least one resolved
citation. An exception declares an axis inapplicable to a criterion, and there is one unsuperseded head per
criterion/axis. There is no exception from exact changed-source accounting: documentation-only work still
ends at its documentation diff.

#### Quality execution documentation, selection and E2E omissions

Project Quality is under Overview, with a canonical Test cases catalog and
Automated testing banks. Canonical cases live in `___quality/test-cases/` and can
verify criteria across stories/features. Feature and Roadmap pages show related
verification through authored verifies relations, not physical storage ownership.

Each optional `___quality/banks/<id>.json` conforms to `v5/test-bank.schema.json`.
Its stable target is `urn:change-saga:<saga>:test-bank:<id>`; automated entries use
`:automated-test:<id>`. A bank declares `platform` and optional `runtime`;
entries declare explicit `unit|integration|e2e`, lifecycle, `cases` with exact
canonical definition pins and optional stable step IDs, exact test `code` evidence,
and optional `implementation_under_test` evidence. A case may have several
implementations across banks. Suite/label entries avoid per-function inventories.
Ordered prose/setup/invocation/cleanup blocks keep stable IDs; invocations reference
`automated_tests` entry IDs. Per-block source-relative subshell cwd, earlier-block
needs and exact block source dependencies preserve existing execution semantics.
A bank's optional `template` is authored Go text/template. `quality exec` supplies
Bank metadata, selected Tests and deduplicated authored Selectors, canonical Cases,
needed ordered Blocks, Against/Head commits and Complete/Gaps. It emits exactly
interpolated text; banks define shell/runner/JSON/list output themselves. Helpers
are join, json, shquote, psquote and lines; there is no filesystem/network/process API.
Optional template_code holds exact dependencies of that template. Selectors are
optional per-entry runner IDs/labels/paths, never inferred. Blocks may be omitted
when a template uses test metadata directly. Each selected bank renders once;
multiple outputs concatenate in bank order without inserted separators. list --json
retains separate outputs and diagnostics. Missing templates remain explicit gaps;
old banks still load and no output format is fabricated. spec.quality_execution_template
publishes the binding contract. JSON helper output uses snake_case keys; template
field bindings keep Go field names. `.Complete`/`.Gaps` describe the whole selection.
Authoring validates current/partial samples; dynamic render errors remain possible.
No commands execute and no pin refresh occurs on read.

Native routes are `/quality`, `/quality/test-cases`, `/quality/automated-testing`
and `/quality/banks/<id>`. `quality bank set --from FILE|- [--dry-run] [--json]`
authors a bank; `query quality-banks [--bank ID|URN] [--platform ID] [--test ID|URN]`
pages mappings with explicitly unassessed source currency. New case/policy writers
default to project Quality. Legacy feature-local records and execution guides
remain readable/writable with explicit --feature; unchanged relocation preserves
identities and pins. Duplicate case IDs across placements are invalid. No platform
or E2E classification is inferred from legacy case fields, paths, or automation.

`quality execution set --feature ID --from FILE|- [--dry-run] [--json]` remains the
legacy guide writer; `quality bank set` authors bank templates.
`query quality-execution` pages documents with definition-pin issues and explicitly
unassessed source currency. `quality list` and `quality exec` take exactly one of
`--against REV [--head REV]`, `--story ID|URN`, `--criterion URN`, `--review ID`,
`--ref COMMIT:PATH[#LSTART[-LEND]]`, or `--all`. Explicit comparisons are exact Git ranges, including releases; named
reviews adapt their existing range resolution. Selection reuses review test-plan's
recorded dependency traversal. Intent/product changes conservatively select whole
stories; bank test/config changes select recorded entries. Ownership walks all banks
before output filtering, preserving known excluded-bank changes. Committed bank,
case, story and relation edits in the compared source repository also select their
current definition/lifecycle owners; bank edits conservatively select that bank.
Run/evidence metadata edits are not selection triggers; exact implementation source
evidence still participates in the dependency walk. Unknown/removed
Quality/intent records produce gaps. JSON
returns cases, reasons, story/criterion links, source evidence, ordered invocation
mappings and gaps. `exec` interpolates each bank’s authored `template` and emits its exact output,
with no --format/--json override or CLI-added wrapper. Blocks remain ordered input
data, including needed prerequisites and shared setup; the template controls shell,
working-directory and cleanup syntax when those apply. One mapped block appears once for several
selected cases; distinct authored contexts remain distinct. Templates receive
explicit completeness/gap data and CLI exit 3 reports partial output; the CLI
does not alter authored text. Broken or missing relevant bank templates make exec
return a hard error (exit 1) with empty stdout; list retains the detailed gaps.
No tests are executed.

`story list --ref COMMIT:PATH[#LSTART[-LEND]] [--repo PATH] [--bank ID|URN]
[--platform ID] [--json] SAGA` provides the same source lookup from the story
family. It returns the selected stories and canonical cases with their existing
criterion links, reasons, invocation mappings and gaps (`change-saga.story-code/v1`).
Quality list retains `change-saga.test-plan/v1`; both include optional `source_lookup`
with resolved `location` and `matches`. Each match retains `target`, optional
`evidence_file`, exact pinned `reference`, optional viewed `location`,
`source_current`, and `reasons`. Saved Item selections additionally expose
`inherited_selection` with their original subset/path/documentation pins and
structural, pin and byte health. Ineligible saved selections stay candidates with
`inherited_selection_issue`; they cannot establish a current source-to-story path.
Source currency alone is not current definition,
relationship, test implementation or execution coverage.

Location lookup evaluates the current Saga snapshot against the explicitly named
source commit, without opening a historical Saga implicitly. Branches/tags/short
SHAs resolve to full commits. Invalid commits, missing files and invalid ranges
are errors. Exact source references remap across unchanged moves and renames using
the existing resolver. Product/intent owners conservatively select whole stories;
test/config owners select their recorded bank entries, preserving many-to-many
case/story links and all-bank ownership before output filtering. Stale source
proposals (or unresolved same-file candidates) are retained with explicit gaps,
never counted as current or written back. Unsupported remapping does not invent
a source association. `unmapped_source` reports requested lines lacking a current
recorded story path; whole-file lookup discovers intersecting owners rather than
asserting coverage of every file line. No runner names, filenames or code proximity
are used to infer test coverage. These reads never execute authored instructions.

Quality staleness includes definitions/criterion pins, exact test implementation
and implementation-under-test source pins, and relevant execution mappings and
block dependencies. Existing source currency/remapping applies. Unrelated source
changes do not stale an unchanged selected dependency. Stale candidates stay
visible but cannot establish CURRENT coverage. Reassessment never happens on read.

`quality coverage [--bank ID|URN] [--platform ID] [--feature ID|URN] [--repo PATH] [--head REV] [--json]` counts all
current criteria of accepted stories in non-archived features (built and planned,
including zero-test stories). It separately reports definition presence, CURRENT
implemented E2E coverage and execution instruction availability. E2E needs a
current verifies relation and canonical definition, active/proposed bank entry
explicitly classified `e2e`, relevant current case/step pins and exact test source.
Relevant stale product-code evidence blocks current E2E coverage. Top-level counts
mean any qualifying implementation in selected banks. Each platform is separately
reported over the same explicit denominator; one platform cannot establish another's
coverage. Filters narrow implementation scope without inventing platform policy.
Definition counts remain
separate from required-kind policy coverage (`check --covers quality`). Only all
qualifying criteria make a fully covered story; partial/uncovered stories and
missing criteria include IDs and reasons. Retired/deprecated cases, superseded or
stale relationships never establish current coverage. No run result is consulted.

See [execution authoring and emission](docs/quality-execution.md) for complete
block/session semantics and examples across Node, .NET, Java and custom scripts.

### V5 relation matrix

Every v5 relation carries `scope`. `self` applies only to the named source;
`descendants` is valid only for a Deck or Slide source on an `addresses` or
`explains` relation. An Item and every report-design source MUST use `self`.
Every digest is lowercase `sha256:` followed by 64 hexadecimal digits.

| Type | Source | Target | Required pins |
| --- | --- | --- | --- |
| `refines` | story or criterion | story or criterion | source and target story content digests |
| `addresses` | report design, Deck, Slide, or Item | story or criterion | source content digest and target story content digest |
| `explains` | Deck, Slide, or Item | story or criterion | target story content digest; source digest is recommended |
| `verifies` | claim, verification, or test case | criterion | target story content digest; test cases also pin their definition digest |
| `supersedes` | resource | same resource kind | pins applicable to each mutable endpoint |
| `conflicts_with` | story or criterion | story or criterion | both story content digests |

All endpoints MUST use the same Saga ID. Self-relations are invalid. Active
`refines` and `supersedes` graphs are acyclic. A `conflicts_with` edge is stored
once with endpoints in lexical order and is interpreted symmetrically. V3
relations remain valid history in a v5 container; their existing meaning and
bytes do not change. In particular, a v3 `explains` relation is a legacy review
explanation and never becomes design coverage.

### Canonical visual content digests

Visual digests use the following `visual-v1` algorithm. It is deliberately
independent of filesystem record names and excludes diffs, claims,
verifications, comments, approvals, and every other overlay.

1. Parse each v4 manifest with strict JSON (duplicate keys and trailing data
   are invalid), then serialize its semantic JSON value with RFC 8785 JSON
   Canonicalization Scheme (JCS). The original `$schema`, if present, is part
   of the value. Storage filenames and filesystem metadata are not.
2. A framed value is `uint64-big-endian(byte-length) || bytes`. Hash input is a
   UTF-8 domain string followed by NUL, then each stated value as one frame.
3. Item manifest digest is SHA-256 over domain
   `change-saga-visual-item-manifest-v1` and the canonical Item manifest.
4. Item content digest is SHA-256 over domain `change-saga-visual-item-v1`, the
   canonical Item manifest, and the raw bytes of its Slide's validated
   entrypoint asset.
5. Slide content digest is SHA-256 over domain `change-saga-visual-slide-v1`,
   the canonical Slide manifest, the raw entrypoint bytes, then every Item
   manifest digest ordered by `(rank, id)` as lowercase ASCII
   `sha256:<64-hex>`.
6. Deck content digest is SHA-256 over domain `change-saga-visual-deck-v1`, the
   canonical Deck manifest, then every Slide content digest ordered by
   `(rank, id)` in the same ASCII form.
7. The externally stored result is lowercase `sha256:<64-hex>`.

Thus a selector, Item, Slide asset, Slide manifest, or Deck manifest edit
invalidates the relevant relation; adding or changing an overlay does not.
Deck/Slide containment is traversed only after validating exact parent IDs and
only when the relation explicitly says `scope: descendants`.

### Query API v2 contract

The closed response contract is
[`schema/v5/query-v2.schema.json`](schema/v5/query-v2.schema.json). V2 uses the
existing query envelope with `schema: "change-saga.ai/v2"`, snapshot-bound
cursor pagination, deterministic ordering, and operation-specific closed
`data`. The current-record format changes definition payloads to current content and
state; clients using the removed history operations must use Git-backed history.

Every transitive path is an ordered array of typed hops. Hop types are
`relation`, `contains`, `owns_diff`, `has_quality_evidence`, and
`matches_item_diff`; each carries `from`, `to`, and an independently reported
`current`, `stale`, `invalid`, or `conflicted` status. A path separately reports
`precision`, relation/evidence provenance, shared-diff state, and diagnostics.
No score or percentage substitutes for the per-axis facts.

Design coverage states are `covered_direct`, `covered_broad`, `excluded`,
`gap`, `stale`, `invalid`, and `conflicted`. Quality states are `covered`,
`missing_kind`, `missing_mapping`, `stale`, `inactive`, `excluded`, `invalid`,
`conflicted`, and `automation_not_allowed`. Every criterion/axis cell is exactly one of a current link,
an explicit exclusion, or a visible gap.

Schema validation cannot establish same-Saga equality, graph rules, current
Git identity, exact selector resolution, or canonical URI equivalence. Runtime
validation MUST enforce those checks before returning a current path or a ready
gate. Reads do not write files, execute commands, fetch URLs, or resolve
external content.

## Implementation deck

The implementation deck is the core of a Change Saga: the visual explanation
of the change a reviewer came to read. It lives beneath
`___slides/<deck-id>.deck/`, and the reviewer presents it as the
Implementation section itself. A Saga normally has one deck; several decks are
allowed when the change has separable implementations. Stories, acceptance
criteria, technical design, prototypes, chapters, and
ordinary fragments are never converted into slides.

Each deck bundle is flat and independently mergeable. It contains exactly one
deck record plus its slide, Item, asset, and `40-e` evidence records, all
interpreted by the v4 deck schemas. The directory basename must equal the deck
ID and the deck uses `role: "change"`. Deck, slide, and Item URNs use the Saga
ID:

```text
urn:change-saga:<saga-id>:deck:<deck-id>
urn:change-saga:<saga-id>:slide:<slide-id>
urn:change-saga:<saga-id>:slide:<slide-id>:item:<item-id>
```

```text
checkout.saga/
  saga.json
  ___features/checkout.feature/
    feature.json
    ___slides/
      validation-flow.deck/
        10-d-....json
        20-s-....json
        20-s-....svg
        30-i-....json
        40-e-....json
```

`add-deck`, `add-slide`, `set-slide-content`, and `add-item` author the deck.
Exact diff evidence on a slide is owned only by Items, so every changed line a
reviewer sees in the deck is attached to the specific visual element that
explains it.

A feature's `___slides/` may also hold UX flows decks, created with
`add-deck --feature ID --role ux`. A UX deck follows the implementation Item
rules, but its slides are not asked for code and the feature audit neither
requires code evidence from its Items nor accepts their `explains` links as the
implementation's explanation. Its `addresses` relations cover a criterion's
`ux` axis. The reviewer shows each feature's sections in a fixed order, omitting
any that are empty: Stories, Prototypes, UX, UI, then Technical. Project-wide
Quality sits under Overview; feature pages reference related verification through
authored verifies relations.

A prototype is a reading surface of its own. `/prototypes/<id>` frames the
current app in a sandbox and lists its requirement annotations. Its files are
served under `/p/` with an opaque origin so scripts cannot reach the reviewer.
`html` sources are copied into content-addressed package assets; `repo` sources
pin an entrypoint, optional root, full Git commit and package Git object;
`external` and `embed` sources identify an app hosted elsewhere. Repository
sources continue to serve their pinned bytes and become stale when HEAD's
package differs. `prototype update` replaces the current definition after
reassessment. Earlier definitions are Git history, and old revision selectors
never fall back to today's app.

### Deck overview and slide Front/Back

Deck records may include `overview: {body, annotations?}`. `body` is nonblank
Markdown and retains ordinary Markdown tables and visual rendering. Each
annotation has a unique stable `id`, nonblank accessible `label`, required
`slide`, and optional `item`. Cite it with `[label](annotation:ID)` in the body.
Render annotations in an accessible reference list as well as inline links.
A slide reference is an exact same-deck slide ID or full stable slide URN;
an Item reference is an exact local Item ID or that slide's full Item URN.
References never resolve across decks or to independent evidence: following one
opens the existing slide or Item and its stories, code, or diff. IDs, routes,
storage filenames, Item ownership, and existing evidence stay unchanged.

The body can reuse an existing image slide asset with `![alt](slide:SLIDE_ID)`
or `![alt](slide:FULL_SLIDE_URN)`. The named slide must belong to this deck and
use an image media type (SVG, PNG, JPEG, or WebP). The viewer serves the existing
asset through its stable slide route. This adds no asset files and creates no
evidence ownership. A visual alone does not count as an annotation citation.

Every slide should be reached by at least one valid annotation actually cited
in the Markdown body; one cited Item covers its owning slide for this purpose.
Parsed Markdown links count, including those in tables; citation-like text in
code spans, fenced blocks, and raw HTML does not. Annotations that are only
listed in the reference list do not earn overview coverage. Unknown citation
IDs, duplicate/invalid annotation IDs, blank labels or body, broken slide/Item
references, invalid slide visuals, and cross-deck references are errors.
Missing authored overview, uncited annotation definitions, and uncovered slides
are warnings for compatibility. Overview coverage never contributes code
coverage or transfers ownership transitively through story/documentation links.

When `overview` is absent the viewer uses an explicitly labeled **Generated
slide directory**, deterministically listing existing slides. It is generated
at read time, never persisted or counted as authored overview coverage.
`deck overview (--deck TARGET | --review ID) --file JSON [--dry-run] [--json]
<saga>` replaces the authored overview after validation under the Saga lock.
`deck overview (--deck TARGET | --review ID) --check [--json] <saga>` checks
only the named deck's authored overview: exit 0 for complete, 3 for missing
coverage, and 1 for invalid content. Normal `validate` keeps missing coverage
as warnings. `query overview` returns a compact directory with deck identities
and counts, omitting report bodies and annotations. `query overview --deck URN`
adds only the selected deck's effective report, generated status, resolved
reference targets, covered/uncovered slides, and validation diagnostics under
that deck's `overview` field. Other deck summaries and the snapshot are unchanged.
The selector must be an exact deck URN, including for onboarding and review decks;
an unknown deck returns `not_found`. Consumers that previously read reports
from the default response must now select the relevant deck explicitly.

Slide records may include `front: ["summary bullet", ...]`; each bullet must be
nonblank. Front displays authored bullets, falling back to the existing takeaway,
then Item labels if neither is available. The existing visual `entrypoint` is
Back. It reuses the same Items and evidence; Front is not another evidence owner.
`add-slide --front TEXT` is repeatable; complete `apply-slide` requests accept
`slide.front`. Front round-trips through current requests, diagram edits, evidence
repair, query output, and complete-slide snapshot hashes. Optional fields omitted
from legacy content do not change its previous snapshot serialization.

These fields are additive to the v4 deck records used within v5 Sagas. No data
migration is required. Tolerant older viewers ignore optional fields and continue
to show the existing visual. Strict older Go readers (`DisallowUnknownFields`)
and older schemas (`additionalProperties: false`) reject the new fields; upgrade
those readers before authoring them. Do not silently strip authored content.

### Complete-slide transactions and diagram sources

`apply-slide` atomically replaces one complete slide: its visual, Items,
scoped evidence, and criterion links. The `25-t-<deck-key>-<slide-key>.json`
record follows [slide-current.schema.json](schema/v5/slide-current.schema.json)
and contains one editable `content` value. Content-addressed `24-a-*` sidecars
are published before the record references them. Legacy transactions collapse
to their selected current content; ambiguous legacy heads require explicit
non-destructive resolution before normalization.

`remove-slide` updates the current removal state; `remove-deck` removes active
slides and updates deck state. Assets and actual review evidence are preserved.
Git supplies historical content. An optional `--expected-snapshot` is a current
content-digest concurrency check, not a parent pointer. Review slides cannot be
removed by these commands. Updates to a transaction-managed Item use a complete
slide request that preserves stable Item IDs and reading order.

A revision's visual is either an authored asset (SVG, HTML, or raster image)
or a **diagram source**. A diagram source is a
[`diagram.schema.json`](schema/v5/diagram.schema.json) document: an ordered list
of explicitly positioned nodes, edges, text, groups, allowlisted graphics,
stickies, annotations, and literal code examples.
The CLI renders it deterministically to the revision's SVG asset and stores the
canonical source beside it as a `24-a-*.json` sidecar. The revision pins both:

```json
"diagram": {"source": "24-a-….json", "source_digest": "sha256:…", "renderer": "change-saga-diagram/2"}
```

Everything downstream of the asset is unchanged: the SVG is what digests,
approvals, selectors, the reviewer, and visual QA read. Each diagram element is
rendered with its element ID as its SVG `id`, so an Item selects it with an
`element` selector, which must name a non-decorative element. Rendering never
lays out, resizes, or reroutes anything; text that does not fit its explicit
box is refused. Generated SVGs reference the measurement font the reviewer
serves at `/_diagram/fonts/go-regular.ttf` and fall back to a system
sans-serif elsewhere. Code examples use bundled Go Mono at
`/_diagram/fonts/go-mono.ttf`, with a monospace fallback elsewhere.

### Optional abstraction metadata

The shared operation array supports `level-add`, `level-rename`, `level-move`,
`level-remove`, `range-set`, `range-clear`, `expand-set`, `expand-clear`,
`level-map-set` and `level-map-clear`. Discover exact shapes through `spec --json`
and `whiteboard abstraction --help`. Slide `diagram edit` and
`whiteboard abstraction edit --id ID --expected-content-digest DIGEST --from
FILE|- [--dry-run] [--json] SAGA` use the same operation engine. The board adapter
compares the current digest under one lock, validates the final composed result,
and writes only that selected board. Stale/invalid/canceled edits and dry runs
leave authored files unchanged. Original legacy files are retained when the
selected current record is published; this path performs no neighboring pin
normalization. Complete-source publication remains available for initial-level
selection and explicit opt-out. Describe/query output exposes stable names,
raw metadata, mapped/frozen source modes, gates and effective membership without
saving inferred metadata.

Drawing version 1 and Saga version 5 accept an optional document `abstraction`
object with `version: 1`, `levels` (1–32 entries), and optional `initial_level`.
Each level has a stable `id` (`^[a-z][a-z0-9-]{0,63}$`), a nonblank `name` (at most
2000 characters), and a finite positive `zoom`. Array order is abstract to
concrete; anchors strictly increase. Initial level defaults to the first entry.
The depth reference R is authored `viewport.width`, otherwise `document.width`;
every derived camera width R/zoom must be finite, positive and distinguishable
from its neighboring anchors (strictly decreasing). Metadata versions
other than 1 are unsupported. Null metadata is invalid; omit it instead.

An element's optional `abstraction` has inclusive `from` and `through` level IDs
(default first/last), optional `expands` (a same-document element ID), and
frame-only `level_map` (child level ID to host level ID). References use stable
IDs, never names. Ranges must resolve in order. Expansion is acyclic, starts
strictly deeper than its target, and starts immediately after the target ends.
Both representations need known bounds; revealing non-connection representations
must fit within the target's world region (renderer rounding tolerance only).
Geometric parentage is independent of semantic replacement and never gates child
paint. Connections retain exact endpoints and require overlapping permitted
membership with both endpoints; their opacity is the minimum of their own,
endpoint and inherited source gates.

A frame range gates its entire imported appearance. No map freezes a child with
levels at its pinned opening level. An explicit nonempty map includes every child
level exactly once, in child order, at distinct increasing host levels within the
frame range; the first mapping equals frame.from. Local depth interpolates between
mapped positions and clamps at its endpoints; the last child level persists
through frame.through. A one-level child is constant. Opaque SVG/prototype content
remains whole; do not infer internal levels or representations.

Inside an opted-in appearance, resolve fixed detailed presentation before range
projection: suppress legacy overview-only paint; retain detail-only paint,
authored detailed fields, imported frame detail and exact connection endpoints.
Legacy `visibility`, `detail_scale`, decoration scale switches, automatic frame
summaries, field/summary switches and collapsed-ancestor edge promotion are
inactive. Preserve their saved values and report inactive controls. Pinned legacy
sources inherit that fixed presentation; a child with its own registry uses its
mapped or frozen local depth. Ordinary drawings keep legacy presentation.

No metadata means no authored registry: old supported Sagas need no migration,
and reads never save inferred metadata, compiled indices or camera state. One
level still permits normal physical zoom, with depth zero; multiple levels use
log-anchor depth and endpoint clamping. Existing IDs, geometry and exact evidence
pins survive adoption; pins are not automatically advanced. Older strict readers
reject opted-in content and need upgrading; unsupported metadata must never be
silently stripped. Rendering and authoring integration are under development in
the Levels of abstraction Plan; this contract increment alone is not releasable.

Custom entries in `styles` are complete styles, not overrides of a default.
Each requires `fill`, `stroke`, `ink`, `font_size` (8–200), and `stroke_width`
(0–50). Colors accept the documented theme tokens, `none`, or `#rrggbb`.
`dash` is an optional boolean and defaults to false. For example:

```json
"styles": {"browser": {"fill": "@diagram-blue-tint", "stroke": "@diagram-blue-accent", "ink": "@diagram-blue-ink", "font_size": 20, "stroke_width": 2, "dash": false}}
```

Ordinary `edge` endpoints (`from` and `to`) must name `node` elements, not
groups or sections. Composed `connection` endpoints instead name instance paths
to non-decorative elements with explicit bounds. Text is measured with the
bundled font; unsupported glyphs are rejected with their character and code
point. For example, Go Regular lacks U+2713 (`✓`) and U+25B7 (`▷`); use words,
bundled icons or the appropriate edge terminator instead of those text symbols.

A **code** element displays an API invocation or library usage example as
literal source, never executed. It has `kind: "code"`, a required `code` string,
an optional `language` display label, optional `line_numbers`, and optional
`highlight_lines` (unique 1-based line numbers within the source). The ordinary
label, description, note, position, dimensions, and style fields still apply.
The default `code` style uses an 18px monospace font. Indentation and blank lines
are preserved; tabs advance to 4-column stops. Text never wraps or shrinks, and
source that exceeds its explicit box is refused. Source is limited to 16,000
characters and 100 lines. An Item of kind `example` can select the element and
retain exact evidence on that stable Item. `diagram edit`, `diagram describe`,
and the published vocabulary expose the code fields. Existing sources without
code elements retain their rendered output. Standalone SVG readers can display
the published visual without understanding the source kind. Older CLI/source
validators may reject a deck containing this kind even on load; upgrade those
readers before authoring or loading it.

An edge's `head` and `tail` take one terminator vocabulary: `arrow`, `open`,
`triangle` (UML generalization), `diamond` and `filled-diamond` (aggregation
and composition), `circle`, `dot`, `bar`, and the ERD crow's-foot
cardinalities `one`, `only-one`, `zero-or-one`, `many`, `one-or-many`, and
`zero-or-many`. A tail is drawn facing outward, so each reads the same at
either end. `head_label` and `tail_label` place text such as a cardinality at
an end, each in its own explicit box. `curve: smooth` draws a curve through an
edge's points, and `line` (`solid`, `dashed`, or `dotted`) overrides its
style's dash. Terminators grow with strokes thicker than 2 unless `head_size`
sets their size. `describe` prints an edge's terminators and end labels when
they say more than a plain arrow.

Any semantic element may carry an optional `note`: at most 1,000 characters
of Markdown limited to bold, italics, inline code, lists, and `http`, `https`,
or `mailto` links. Raw HTML, headings, images, tables, code blocks, block
quotes, footnotes, and other link schemes are refused, as are a note that
renders no text and a note on a decorative element. The SVG carries the note as plain text in the element's
`desc`, so the standalone drawing and assistive technology read it, and an
element without a note renders exactly as before. The reviewer renders the
note with its sanitizing Markdown renderer and shows it in a popover on the
app page, beside the element and never inside the sandboxed slide frame, when
a reader hovers, focuses, or taps its info control at the element's bottom-left.
The info control fades in on element hover or keyboard focus; touch readers
see it without hover. Reduced motion disables the fade. Moving over the element
itself reveals the control without opening detail. The popover stays open while the
pointer moves into its text and links. A tap, a click, or keyboard focus pins it,
and its links follow the control in the Tab order. Ordinary Item labels and
descriptions do not generate notes. An explicitly noted Item
may name its label as context; the note adds detail beyond the visible text.
Callout Items expose their bodies through always-visible warning controls alongside
info controls, with no automatically expanded panel over the diagram. An Item's
drawer also carries its note.

Beyond the original `service`, `datastore`, `decision`, `rect`, `ellipse`,
and `boundary`, a node may be a `triangle`, `hexagon`, `parallelogram`,
`document`, `cloud`, `actor`, `queue`, `circle` (equal width and height), or
`star`. These shapes center their icon, label, and detail in a text area
inside the outline, default to `middle` alignment, and refuse text that does
not fit it. An `entity` node draws an ERD table: a header naming it and one
row per entry of its `fields` (`name`, optional `type`, and `key` `pk`, `fk`,
or `pk,fk`). Rows have fixed metrics, published by `change-saga spec`, so an
author can aim an edge at a row, and an edge's optional `from_field` or
`to_field` names the field it ends on, which must exist on that endpoint. The
description prints an entity's fields and an edge's field endpoints, such as
`orders.customer_id -> customers.id`, and omits purely geometric shapes. Icons
name any of the bundled Lucide set, listed and searched by tag with
`change-saga diagram icons`; a generated SVG that uses one carries Lucide's
license notice.

A diagram may also carry a board layer. A **section** is a group with shape
`section`: a tinted frame whose label sits in a title tab inside its top-left
corner; sections nest like any group. A **sticky** is a square of wrapped label
text with a soft, renderer-owned shadow. An **annotation** is a speech
`bubble` whose pointer reaches an explicit element-local `target` or, without
one, the nearest point of the box of the element it is `about`; a numbered
`pin` (a circle of at most three characters); a translucent `highlight`; or a
curly `bracket` whose point faces its `side`. Stickies, sections, and
annotations take their colours from a fixed `color` palette (yellow, pink,
blue, green, purple, gray) so their text always has contrast; their style
supplies only the font size, stroke width, and dash. A sticky or annotation
may name the semantic element it is `about`; removing that element requires
`cascade`. The one `<defs>` entry they add, a sticky's shadow filter, has the
renderer-owned id `diagram-shadow`, and a source that uses none of them
renders exactly as before.

A diagram may opt into a staggered entrance with `"reveal": "fade"`, and any
element may carry an integer `step` from 1 to 1,000; a `step` without a
reveal, or any other reveal value, is refused. A semantic element without a
step enters at its position in reading order among semantic elements; a
decorative one without a step enters with its group, or is present from the
start. No element appears before its group, elements with the same step
appear together, and steps are ranked, so gaps between them cost no time. The
renderer writes the animation as CSS keyframes inside the SVG, keyed to
`:target` of the renderer-owned anchors `#diagram-reveal` and
`#diagram-reveal-replay`, and disables it under `prefers-reduced-motion`; it
adds no script. Opened without either fragment, as a thumbnail, an export,
visual QA, or an element landmark link, the drawing shows its finished state,
and a diagram without a reveal renders exactly as before. The reviewer
targets a slide's frame at a reveal anchor each time the slide is shown,
alternating the two so the animation replays; an element landmark then
retargets the frame at its element and shows the finished drawing.
Semantic elements may carry optional `intent: "proposed" | "implemented"` and
`stories: ["urn:change-saga:<saga>:story:<id>"]`. Story URNs must be unique;
whiteboard publication verifies that they exist in this Saga. Decorative elements
cannot carry either field. Intent inherits from the nearest enclosing group,
section or imported frame unless a descendant overrides it; no authored intent
means `unspecified` in reading projections. Story links are direct, not inherited; overview containers need their own links
when they should match alongside hidden details.
`criterion_links` also link their stories, and `record` counts when it names a story.
No inventory definition is needed. These claims are independent of story lifecycle.

The whiteboard toolbar offers a features-only multi-select search combobox whose
results open on focus. Feature choices include their currently owned referenced
stories. Effective story sets combine across selected features, then AND with any
selected intent. Empty selections match everything. Search changes the available
choices without changing active selections. Results close on Escape, Tab, outside
click or leaving the picker; arrows navigate and Enter toggles choices. Selected
features have individually labeled removal buttons. Close, Escape from outside the
open dropdown, or an outside click dismisses the filter panel without clearing
its active selection; Close and Escape return focus to the Filters trigger. The reader
has no grouping switch or individual story choices. Feature membership comes from
current story ownership, without new format fields or inventory derivation.
Nonmatches dim without
moving or hiding; connections must match themselves and both endpoints. Match counts use the
current abstraction. Clear filters restores all paint. `whiteboard describe` and
`diagram describe` accept repeatable `--story URN` and
`--intent proposed|implemented|unspecified`, applying the same rules before
pagination and showing intent and stories in their outlines. `whiteboard check`
reports (without blocking) implemented elements linked only to proposed, deferred
or rejected stories, and proposed elements linked only to accepted stories when
they carry code evidence. Missing/conflicted lifecycle state is not inferred.

`diagram describe` prints the reveal and each element's ranked step.

A generated slide paints with the [design tokens](#design-tokens), so it
follows the reviewer's light and dark mode and a theme. A style colour, and
the document `background`, is `#rrggbb`, `none`, or a colour token written
`@name`, such as `@diagram-primary-fill` or `@accent`, which must name a
colour token of the contract; a hex colour stays exactly as authored. The
default styles, the board palette, the default background (`#fafaf8`, which
new documents store), markers, and the text and ring on a section tab or pin
(`diagram-on-accent`) paint with `diagram-` tokens. The renderer writes each
token colour twice, as the presentation attribute's light value and as an
inline style that reads the token with that value as its fallback, such as
`fill="#ffffff" style="fill:var(--diagram-normal-fill,#ffffff)"`: CSS custom
properties are not reliable in SVG presentation attributes, and a consumer
without them still draws the light slide. The SVG's own style declares the
tokens it uses with their light values, and their dark values under
`prefers-color-scheme: dark`, so a standalone SVG, on a code host for
example, themes itself.

Renderer `change-saga-diagram/2` is that change: every generated SVG gained
token styles, while its light drawing is byte-for-byte the same attributes.
It is a one-time re-render. `diagram check` reports each earlier slide as
stale and `diagram edit` with an empty operation list (`[]`) republishes it;
a merged review is read-only history and keeps the SVG it was approved with.

In the reviewer, a slide frame or thumbnail inherits the page's
`color-scheme`, and its URL names the reviewer's pinned theme when that
differs from the OS preference (`?saga_scheme=light` or `dark`), because not
every browser passes a frame element's `color-scheme` to the frame's
`prefers-color-scheme`. Every SVG or HTML slide visual is served with a
style appended that declares every token, for the named scheme or else for
both under `prefers-color-scheme`, so the toggle wins and a hand-authored
slide may paint with tokens too. A slide that does neither, a hand-authored
SVG or HTML page that neither switches on `prefers-color-scheme` nor reads a
contract token, or a raster image, keeps a light frame and sits on a paper
card in dark mode (`slide-paper`, `slide-paper-inset`), so it reads as paper
rather than glare. `visual-qa` renders every surface in both schemes.

A reader validates a pin's digest and structure;
`change-saga diagram check` re-renders sources and reports any published SVG
that differs from its source, for example after a renderer change.

`change-saga diagram edit` applies explicit operations to a diagram at an exact
snapshot and republishes the slide through the same transaction, carrying its
Items, evidence, and criterion links. `change-saga diagram describe` reads any
slide compactly: its takeaway, Items in reading order with their first eight
code references each (`path:start-end`, marked old when pinned to a review's
base, with the reference note; the rest are counted), and, for a diagram
source, its semantic elements, connections, notes, and reveal steps, with
sections and their members, and stickies and annotations listed as notes about their
targets. The description omits geometry,
styling, decorative elements, and asset bytes, and cannot rebuild the drawing.

A pull request review's deck uses the same transaction. A request that names
`"review"` (or a review deck's URN) publishes into that open review's
`deck/` directory, and the slide and its Items are named inside the review.
A review Item carries no evidence or criterion links in the request; `cover`
writes its code references as ordinary `40-e-` records keyed by the Item's
URN, and readers attach them to the current slide's Items, so coverage
survives later slide and diagram edits. An edit that would drop a
covered Item is refused. The diagram commands take `--review` or a review
slide's URN, and a merged review's slides are read-only.

Stories and their acceptance criteria are the traceability backbone. A deck,
slide, or Item relates to a story or criterion through an active relation that
pins the exact story content it relied on. Linking a story applies to every
acceptance criterion in that pinned content; linking a criterion is the
narrower form. A stale relation is never coverage, and relations never move
exact diff ownership away from Items.

A relation names stable endpoints and pins exact authored content digests.
Pins remain what an author confirmed. An edited source or target can make the
link stale; a reader never silently moves an old digest to current content.
Reassessment updates the relation's current pins and rationale in place.
Git supplies earlier values and attribution. Actual review decisions, code
evidence and recorded verification facts remain separate domain records.

Legacy relation confirmations define a sequential effective-state projection:
readers order them by `created_at`, then ID, and fold each nonempty endpoint pin
over its predecessor. Normalization MUST preserve that effective projection
exactly, convert surviving legacy revision pins to exact content digests, and
publish the current relation before removing `relation-repins/`. It retains the
relation's original rationale, as the legacy projection does. It MUST NOT choose
the confirmation that matches current content or freshly confirm stale evidence.
This legacy fold is distinct from competing content revision heads, which remain
an explicit, non-destructive migration error.

`query traceability` returns the complete current paths from each accepted
criterion through its linked review targets to Item-owned code references. It can be
filtered in reverse with `--ref <location>`, or with `--commit` to select
evidence pinned at that commit. Its `unlinked_code_evidence` collection exposes Item
evidence that has no active, current path to an accepted story. Thus a caller
can traverse from a story to code, or from the current head commit or diff back
to the story, without duplicating story text inside slide records.

### Design tokens

Every colour, font, and size the reviewer and its generated slides paint with
is a named design token with a light value and, when it changes, a dark value.
`change-saga spec` publishes the contract under `theme`: each token's name,
group (surface, status, review, diff, syntax, shape, chrome, diagram, and
diagram-palette), kind, and values. The `review-` tokens colour each review
decision state (approved, changes requested, none or withdrawn, and out of
date) as an ink on its own background. The reviewer declares the light values on
`:root` and the dark values when dark mode is chosen or preferred, so every
rule reads through the tokens and light and dark cannot drift apart. The
`diagram-` tokens name the colours of the default diagram styles and of the
sticky and annotation palette, which generated slides paint with; see
[diagram sources](#complete-slide-transactions-and-diagram-sources) for how slides follow them. Renaming or removing a token is a breaking
change to the contract.

A Saga may hold one theme, `theme.css` at its root beside `saga.json`, of
token overrides only: a `:root` block for light mode and a
`:root[data-theme="dark"]` block for dark mode, each setting only contract
tokens with values of the token's kind (hex, `rgb()`, `rgba()`, `hsl()`,
`hsla()`, or named colours; px, rem, or em lengths; font family lists; and
`[inset] x y [blur [spread]] colour` shadows). Other selectors, `url()`,
@-rules, escapes, and `!important` are refused, so a theme cannot restyle or
hide review controls or load anything. `change-saga validate` reports each
problem with its line, and an invalid theme is not applied at all. The
reviewer serves the validated values, re-serialized rather than copied, after
its defaults for light mode and for dark mode by preference or toggle, and
appends every token, with the theme applied, to each SVG and HTML slide it
serves, so a slide painting with `var(--token)` follows the theme while its
committed bytes, digests, and approvals stay the same. `change-saga theme`
writes a starter (`init`), checks validity and WCAG AA contrast of the key
text and background pairs in both modes (`check`), and opens a preview
(`preview`).

## Report content, evidence, and review

The report carries the Saga's authored narrative, and the same component model
carries code evidence and claims across every part of the Saga. Report records use the v2 component schemas.

## 1. Model

A Change Saga is a Git-native review document with six layers:

1. **Overview** explains the change as a whole.
2. **Chapters** divide the change into independently reviewable units—roughly
   the PRs that might have existed if the work had been split.
3. **Sections and fragments** recursively organize each chapter; fragments are
   the smallest units of authored content.
4. **Diff links** connect a saga, chapter, section, or fragment to immutable source
   changes, including changes in another repository.
5. **Claims and verification** make falsifiable author assertions and their
   independently recorded verification state machine-readable.
6. **Review overlays** add anchored discussions without modifying the authored
   fragments.

Every persistent object is an ordinary file. Content and review data can be
branched, merged, audited, and committed independently.

## 2. Root and source

A saga root ends in `.saga` and contains `saga.json` conforming to
[`schema/v5/saga.schema.json`](schema/v5/saga.schema.json):

```json
{
  "$schema": "https://changesaga.dev/schema/v5/saga.schema.json",
  "version": 5,
  "id": "checkout-rewrite",
  "title": "Checkout rewrite",
  "source": {
    "repository": "https://github.com/acme/payments.git"
  }
}
```

New sagas also contain a root `README.md` written by `change-saga init`. It is
non-normative reviewer bootstrap material: it identifies the directory as a
Change Saga, explains how to install and open the local reviewer, and directs
AI assistants to the structured `change-saga query` interface. Engines ignore
the file when loading content and calculating diff coverage. Because a saga may arrive in an untrusted pull request,
the bootstrap tells assistants to obtain user permission before downloading or
executing software.

`source.repository` is a canonical absolute URI and identifies the source
repository, not necessarily the repository containing the saga. Repository
identities never contain URL userinfo; credentials in a remote URL are removed
before the identity is persisted, and a persisted identity that still carries
userinfo is invalid rather than silently stripped on read.

The manifest holds no comparison. A comparison is how a Saga is opened: commands
that read one take `--against REV` and an optional `--head REV` (default
`HEAD`), and compare the merge-base of the two through the head, exactly as a
pull request does. Without `--against`, a command observes the Saga at its head
with no changed-line accounting. Comparisons are always between commits: code
references pin commits, so uncommitted working-tree changes are not a
comparison. A pull request belongs to its review (section 8), not to the
manifest.

A Saga that lives in a companion repository, separate from its code, records a
sync cursor in `sync.json`, conforming to
[`schema/v5/sync.schema.json`](schema/v5/sync.schema.json): the code commit the
Saga currently documents. Every Saga commit that updates the documentation moves
the cursor, with `change-saga sync` or `repin`. When such a Saga is compared, the
code delta comes from the code repository and the Saga delta from the Saga
commit whose cursor matched the base. A Saga in its code repository has no
cursor: it documents the commit it is read at.

`change-saga init` uses the canonical portable `origin` identity when available.
Without an origin, or when origin is itself a local path, the author must provide
a portable `--repository` URI or explicitly opt in to a local `file://` identity
with `--allow-local-repository`; a local home-directory path is never selected
silently. When a saga is stored
separately, readers provide a local source checkout with `change-saga status
--repo PATH` or `change-saga open --repo PATH`. Local checkout paths are runtime
configuration and are never committed into the portable format. Readers verify
a declared file identity or checkout origin against the declared repository; a
checkout without origin is unverifiable and fails closed. CLI authoring and
status commands expose
`--allow-repository-mismatch` for the exceptional case where a known-equivalent
checkout cannot be identified from its origin.

## 3. Chapters, sections, and fragments

The root overview is followed by direct child directories ending in `.chapter`.
Each contains `chapter.json` conforming to
[`schema/v2/chapter.schema.json`](schema/v2/chapter.schema.json):

```text
backend.chapter/
├── chapter.json
├── overview.fragment/
└── request-flow/
    ├── section.json
    └── interactive-flow.fragment/
```

```json
{ "version": 2, "id": "backend", "title": "Backend behavior", "order": 20 }
```

A chapter is a review boundary: it may own diffs, threads, and approvals, and
can be reviewed independently by a different person. Chapters are direct
children of the saga root and cannot nest. Ordinary directories inside them are
recursive sections containing `section.json`:

```json
{ "version": 2, "id": "request-flow", "title": "Request flow", "order": 20 }
```

A directory ending in `.fragment` is a fragment package rather than a section.
It contains `fragment.json` plus an entrypoint and any supporting files:

```text
interactive-flow.fragment/
├── fragment.json
├── index.html
├── app.js
├── styles.css
├── sample-data.json
├── ___landmarks/
│   └── submit-action.landmark/
│       ├── landmark.json
│       └── ___code/
└── ___code/
```

```json
{
  "version": 2,
  "id": "interactive-request-flow",
  "title": "Try the new request flow",
  "media_type": "text/html",
  "entrypoint": "index.html",
  "order": 30
}
```

The reference engine supports `text/markdown`, `text/plain`, `text/html`,
`image/svg+xml`, and raster `image/*` fragments. A fragment is directory-backed
so HTML and SVG can use JavaScript, CSS, images, data, and other relative assets.

`entrypoint` is a normalized package-relative slash path. It is never absolute,
never begins with a drive letter, never contains `\` or a control character,
never traverses with `.` or `..`, and never addresses `fragment.json` or a
reserved `___` path. Backslash is excluded because it is an ordinary filename
byte on Unix and a separator on Windows, so one saga would otherwise address two
different files. Entrypoints cannot escape their package. Engines should warn
about component names that cannot be checked out on every supported platform,
such as reserved Windows device names.

Markdown headings should declare a durable fragment-local anchor after the
visible heading text:

```markdown
## Request validation {#request-validation}
```

The anchor begins with a lowercase letter, contains only lowercase letters,
digits, and hyphens, is at most 64 characters, and is unique within its
fragment. Engines namespace it with the fragment target when producing a page
anchor. The reference validator warns about headings without explicit anchors
and rejects invalid or duplicate explicit anchors. Engines may derive fallback
anchors for older content, but authored anchors are the stable sharing contract.

Markdown footnotes are the standard prose citation form. Authors place the
citation after a focused implementation claim and make the reference definition
an exact-text landmark. When that landmark owns diff evidence, reference
renderers should let both the inline marker and the definition open the linked
code. Citation definition text should remain plain, unique within its fragment,
and focused on one claim so its exact-text selector is durable. Footnote syntax
does not itself create coverage; the landmark's independent `___code` records
remain the authoritative association.

A landmark inherits the traceability of what contains it. Code attached to a
heading inside a fragment reaches the stories that fragment's relations name,
and a fragment reaches its section's or chapter's, up to the nearest container
with relations of its own. A relation on the landmark itself names which
criterion that one heading addresses, so it is more precise and always wins
over what would be inherited. Decks, slides, and Items are excluded: there,
reach across descendants is declared with `--scope descendants`, and inheriting
would override an author's explicit statement. Without inheritance, moving
evidence onto landmarks as this section recommends would drop that code out of
the story chain.

A prose diff citation and a code-bearing visual landmark have identical
completion criteria: a stable addressable landmark plus focused diff evidence.
A footnote marker or definition without that evidence is an incomplete citation,
just as an SVG node without linked diffs is incomplete. Validators SHOULD warn
for each Markdown footnote definition that lacks a matching exact-text landmark
or whose landmark owns no diff evidence. Living-Saga provenance citations are a
separate requirements surface and do not satisfy this implementation-evidence
contract.

Addressable subparts use one `<id>.landmark` package under `___landmarks/`.
Its `landmark.json` conforms to
[`schema/v2/landmark.schema.json`](schema/v2/landmark.schema.json) and contains a
stable fragment-local ID, a reviewer-facing label, and one selector:

- `heading` enriches an explicit Markdown heading anchor;
- `element` identifies an `id` in an HTML or SVG entrypoint;
- `text` identifies an exact quote, with optional prefix and suffix, in Markdown
  or plain text;
- `region` identifies a normalized rectangle in an image.

```json
{
  "version": 2,
  "id": "submit-action",
  "label": "Submit action",
  "description": "The validated request crosses into persistence.",
  "selector": { "type": "element", "element_id": "submit-action" }
}
```

Landmark IDs follow the Markdown-anchor grammar and are unique within the
fragment. A `heading` package intentionally shares its ID with the heading it
enriches. Engines combine the fragment target and landmark ID into a portable
page anchor and assign the landmark its own target URN. Each `___code/*.json`
inside the landmark package associates code references with that exact
narrative element; each association remains an independent file.
Meaningful visual landmarks should carry a concise semantic `description` that
explains their role without relying on geometry, color, or position. Query
clients return this description so non-visual consumers do not need to infer
meaning from SVG or HTML source.
Every code-bearing SVG or HTML node or edge should prefer its own stable element
ID and element landmark over evidence attached only to the enclosing fragment.

SVG element landmarks use the rendered element bounds as their on-canvas
interaction area by default, including groups, nodes, lines, paths, and graph
edges. Static SVG, HTML, and image landmarks may include a normalized `hotspot`
rectangle to override or supply that geometry. The renderer uses an external
overlay to reveal permalink and related-code controls directly on hover without
trusting or modifying the fragment document. A `region` selector is itself a
hotspot. The fragment target remains the portable fallback for media without a
native selector; authors may use an HTML wrapper with element landmarks when
inner addressability is important.

HTML and SVG fragments execute in an iframe with `sandbox="allow-scripts"` and a
network-denying Content Security Policy. They can execute bundled JavaScript but
cannot access the review application, navigate its parent, submit forms, open
popups, or make network connections. Engines must provide equivalent isolation;
they must not insert fragment HTML directly into trusted application markup.

## 4. Stable target URNs

Review and engine data use stable identifiers rather than filesystem paths:

```text
urn:change-saga:<saga-id>:saga
urn:change-saga:<saga-id>:chapter:<chapter-id>
urn:change-saga:<saga-id>:section:<section-id>
urn:change-saga:<saga-id>:fragment:<fragment-id>
urn:change-saga:<saga-id>:fragment:<fragment-id>:landmark:<landmark-id>
```

IDs are 1–128 characters from `A-Z`, `a-z`, `0-9`, `.`, `_`, and `-`, beginning
with an alphanumeric character. Chapter, section, and fragment IDs are unique
across the saga. Renaming or moving a directory does not change its target URN.

## 5. Code references

Evidence never stores a diff. A code reference says "this node explains these
lines, as of this commit", and a diff is a way of viewing references against
two commits. Evidence records conform to
[`schema/v2/code.schema.json`](schema/v2/code.schema.json):

```json
{
  "commit": "b127...40-hex-commit",
  "path": "internal/checkout/handler.go",
  "start": 18,
  "end": 42,
  "digest": "sha256:<hex of the exact referenced bytes>",
  "note": "The behavior demonstrated by this fragment"
}
```

`commit` is a full commit object name, never a symbolic ref. `start` and `end`
select a 1-based inclusive line range; both are absent for a whole-file
reference. `digest` is `sha256:` followed by the hex digest of the exact
referenced bytes: the selected lines including their newlines, or the whole file
blob. References do not repeat the repository; it is the Saga's declared
`source.repository`.

The compact location form, used by CLI flags, query arguments, URLs, and
traceability results, omits the digest:

```text
<commit>:<path>[#L<start>[-L<end>]]
```

**Deletions** reference the base side of a comparison, since removed lines exist
only there. Renames, mode and type changes, binary changes, and file additions
or deletions are referenced by whole-file references.

### 5.1 Viewing a reference at another commit

A reference pinned at commit P is viewed at commit V by diffing P against V
(renames followed, `.saga` paths excluded):

- The pinned digest is verified first. A mismatch makes the reference stale.
- Insertions and deletions entirely before the range shift it; the reference is
  **remapped** and stays current.
- Any change touching the range, including an insertion inside it, makes the
  reference **stale**, with the reason and the diff since the pin available.
- A whole-file reference remaps only on a pure rename and is stale on any
  content, mode, or binary change.
- Commits that change only `.saga` paths leave the code identical, so they
  never move or stale a reference.
- If the pinned commit is no longer available, the reference is resolved by
  searching for its digest in the same path at V; only a unique match counts.

A reference that is current but covers no changed line is not stale: it
explains unchanged code.

## 6. Attaching code

A report target (a section, fragment, or landmark) holds evidence in
`___code/*.json`, and a deck Item holds it in its `40-e-*.json` record, both as
`{"version": 2, "references": [ ... ]}`. The containing object is the target of
the evidence. An evidence file holds at least one reference.

Coverage is computed for a comparison, never stored. For the merge-base M and
head H (excluding `.saga` paths), every reference is viewed at both M and H.
Added and modified lines are covered by references current at H, and deleted
lines by references current at M. File events are covered only by whole-file
references on the side where the file exists (M for a deletion). A whole-file
reference does not cover the file's individual lines. `cover --changed-lines`
therefore writes a whole-file reference for each file event plus line ranges
for the changed lines. All atoms are mapped when every changed line and file
event is covered and no reference in the Saga is stale. This is an omission
invariant only; it does not establish explanation quality, claim truth, review
completion, or correctness. Overlap is reported but permitted.

CLI-generated evidence filenames are a deterministic function of the target's
canonical reference set and exclude reviewer-facing notes. Unrelated reference
sets therefore write unrelated files, while two branches that explain the same
code differently write the same path and require an explicit Git
reconciliation. A generated filename collision MUST NOT be resolved by adding a
timestamp or numeric suffix: preserving both records would turn an authored
disagreement into an accidental overlap. Explicit `--name` values remain stable
author-chosen repair handles.

Every Git-reported product file has at least one event or line atom, so an
unrepresentable file record cannot make a nonempty comparison appear complete.
Comparisons are between commits; uncommitted working-tree changes are not a
comparison.

Changes under a `.saga` path in the source repository are classified separately
as saga-only changes. When source and saga are different repositories, all saga
history is naturally outside the source comparison.

### 6.1 Observing and comparing

Opened without a comparison, a Saga is **observed**: everything is shown as of
its head, and each code reference's health is judged against that commit.

Opened with `--against`, a Saga is **compared**, and the comparison is reported
in three layers (`status --json` under `comparison`, `query layers`, and the
reviewer's Change view):

1. **Changed:** Saga records added, revised, or retired between the Saga at the
   merge-base and the Saga at the head, each with its before and after.
2. **Affected:** records the change did not edit but invalidated: records whose
   referenced code the change touched, records pinned to a revision the change
   revised, and records reached through the persona → story → design → code
   chain, so a change to code alone still reaches the stories and personas it
   touches. A removed line or destructive file event that intersects code a
   record references means that record must be revisited; a new line adjacent to
   referenced code is a prompt for consideration, not proof that the record is
   stale; a change no record can own requires new or expanded documentation.
3. **Code:** the diff, grouped under the records whose references it touches,
   plus every changed line no record references.

A comparison never compares authored prose, rendered content, or diagram
geometry, and it never rewrites evidence.

**Why things changed.** When a slide, design, or test case drops out and
another takes its place, the comparison pairs them: the pairing is inferred from
a shared story or criterion, an explicit `supersedes` relation wins, and an
ambiguous case lists its candidates. The commit messages in the comparison are
attached to the records whose files or referenced code each commit touched,
including the messages a squash merge preserved in `___merges`. `query history
--node URN` reports when a record was introduced, what it replaced, the reviews
that changed it, and the command that opens each of those comparisons.

### 6.2 Re-pinning at merge

When a change lands, `change-saga repin --onto REV [--branch REV]` re-pins
coverage references from branch commits to the landed commit, following moved
lines exactly as viewing does. A squash merge or a deleted branch therefore
loses nothing. References to deleted code, which exist only at the base, stay
pinned and are reported. Claims, quality evidence, threads, and file reviews are
immutable records; they keep their pins and resolve through the same viewing
rules and digest fallback.

`repin` also writes `___merges/<landed-commit>.json`, conforming to
[`schema/v2/merge.schema.json`](schema/v2/merge.schema.json). It records the
landed commit, the merge-base it was compared from (so `--against <base> --head
<commit>` reproduces the change), the review it froze, and the branch's commit
messages, ancestors first, so the
reasoning in individual commits survives a squash merge. `--branch` must be
given while the branch still exists. `--dry-run` reports the complete impact
without writing.

`change-saga references [--stale] [--diff]` reports every reference's health:
current, remapped, or stale with its reason and the diff since the pin.

## 7. Claims and verification

Author claims are independent `___claims/<id>.json` records conforming to
[`schema/v2/claim.schema.json`](schema/v2/claim.schema.json). A claim contains a
falsifiable `statement`, a `kind`, one existing narrative `target`, at least one
code reference in `evidence`, and `created_at`. Claim evidence never
contributes to coverage; readers independently report whether it is current and
whether every matching atom is already mapped to the claim's target.

Verification results are independent append-only
`___verifications/<id>.json` records conforming to
[`schema/v2/verification.schema.json`](schema/v2/verification.schema.json).
Each references a claim and records `unverified`, `verified`, `failed`, or
`inconclusive`, a human-readable summary, and—except for an unverified result—a
method: `test`, `command`, `measurement`, `inspection`, or `analysis`. An
optional command makes a check reproducible. The latest result is convenient
navigation state; every earlier result remains part of the audit history.

Claims and results never accept an author name. Readers derive attribution from
the Git commit that first introduced each file.

## 8. Reviews

### Automated test selection

`change-saga review test-plan --review ID [--repo PATH] [--json] <saga>`
is a read-only selection over the named review's resolved merge-base/head (or
frozen range), using the supplied Saga's current documentation snapshot. It
never executes commands, records runs, or changes review decisions.

The planner matches changed code on both sides against living documentation,
the selected review's Item evidence, eligible inventory selections and test
evidence. Declared story/criterion links identify affected stories. A criterion
reaches its parent story; all automated or hybrid cases verifying any criterion
of that story are selected, including tests whose own code did not change.
Cases whose own evidence intersects the change are also candidates. Shared
cases are returned once, with every affected story and criterion. Retired and
deprecated cases are excluded. No dependency is inferred from naming or file
proximity, and no minimal-suite optimization assumes tests are interchangeable.
Whole-file dependencies include changed lines. File events (including renames)
intersect dependencies anywhere inside the affected file; narrow line ranges
still leave unrelated changed lines unmapped.

The `change-saga.test-plan/v1` JSON report includes `snapshot`, `review`,
`range`, `strategy`, `stories` (with evidence-owner paths), `tests`, deduplicated
`commands`, `gaps`, and `complete`. Each selected test includes its revision,
automation mode, selection reasons, linked stories/criteria, test-implementation
code resolved at the review head, exact source provenance and authored execution
mappings. When execution documentation exists, ordered `execution` blocks supply
invocations and context. For old Sagas with no execution documents, this review
adapter retains the newest inert legacy command for that exact test revision with
run provenance. New `quality list`/`exec` never consult legacy commands. Commands
are never inferred from file extensions or executed. A single authored command
may run a broader suite than its case.

Unmapped changes, missing tests for stories or criteria, manual steps, missing
test code or commands, stale links/evidence, and unresolved heads are explicit
gaps. Stale links retain candidates conservatively but cannot establish current
coverage. Exit 0 means no reported mapping gaps; exit 3 returns a usable partial
plan with gaps; exit 1 means selection failed. `complete` describes only the
recorded graph, not semantic correctness or coverage of undeclared dependencies.

### Review records

The Saga is documentation: stories, designs, test cases, feature decks, and report
content carry no approvals and no comments. Review happens in **reviews**. A
review is equivalent to a pull request, and it is always a slide deck:

```text
___reviews/<id>.review/
├── review.json
├── deck/                      # one flat deck bundle with role "review"
│   ├── 10-d-....json
│   ├── 20-s-....json
│   ├── 30-i-....json
│   └── 40-e-....json
├── approvals/<event-id>.json
└── comments/<event-id>.json
```

`review.json` conforms to
[`schema/v5/review.schema.json`](schema/v5/review.schema.json). It names the pull
request (`number`, `url`), the `base` it merges into, the `head` reference it
follows (omitted means the checkout's `HEAD`), and its creation time. A review's
range is the merge-base of base and head through head, exactly as a pull
request's is, and the head follows the pull request as commits are pushed. There
is one review per pull request number.

The review deck explains what the change did and why, including the transition
and reasoning that the current documentation no longer shows. Its URNs are
scoped to the review, `urn:change-saga:<saga>:review:<id>[:deck:<d>|:slide:<s>[:item:<i>]]`,
so slide IDs never collide across reviews. An Item may reference code, which a
reviewer sees as a diff against the review's base, and may carry a `record`: the
URN of a persona, feature, story, test case, deck, slide, chapter, section, or
fragment in the documentation, or of a Plan's Task (section 9). Review decks never join the documentation's
structure, so they have no effect on coverage, readiness, or comparison layers.

**A review deck must account for its change.** Review coverage is computed,
never stored, over the review's own range with the same rules as documentation
coverage (section 6): every added or modified line must be covered by a review
Item reference current at the head, every deleted line by one current at the
base, and every file event by a whole-file reference. It is reported per review
(`review list`, `status` under `reviews[].coverage`, and the review page) as
covered and total counts, the uncovered lines with ready-to-use locations,
stale references, and overlap. It is a report, not a verdict; `review list
--uncovered` lists only reviews with gaps. Review decks never count toward the
documentation's own coverage. `cover` on a review Item defaults to the review's
range, so it needs no `--against`. `review list` also names each slide's
callouts, marking any with no code references of its own; that too is only
reported.

**Approvals are per slide.** Each decision is an append-only record in
`approvals/`, conforming to
[`schema/v5/review-approval.schema.json`](schema/v5/review-approval.schema.json):
the slide, a state of `approved`, `changes_requested`, or `none` (which
withdraws), the reviewer, the full pull-request head commit at the time of the
decision, a `slide_digest` over the slide's manifest, visual, Items, and their
evidence, an optional body (required when requesting changes), and the creation
time. The reviewer is `human` or `ai`; an AI reviewer also names a distinct
reviewer seat, the agent, and the exact model, so `Claude 1` and `Claude 2`
remain independent even on the same model. Git supplies the authoritative author
identity. The latest decision for each Git author and reviewer seat on a slide
is that reviewer's current decision. A decision that would not change it
records nothing: the same state at the same head commit over the same slide
digest with no body, or a withdrawal when the seat holds no decision. A
repeated click, retried request, or second command leaves the existing record
current, and no record is ever rewritten.

**A decision is out of date** when the slide's digest differs from the one it
recorded, or when the code referenced by any of the slide's Items changed
between the decision's commit and the pull request's current head. Currency is
`current`, `out_of_date` with its reasons, or `unknown` when the decision's
commit is not available. This is how a review is known to be out of date for a
pull request: slide by slide.

**The format records; teams decide.** There is no aggregate state for a slide
or a review. Every current decision is reported individually, and an AI
approval is never presented as a human one. Repository policy, not this
format, decides which combination of decisions permits merging.

**Comments** are append-only records in `comments/`, conforming to
[`schema/v5/review-comment.schema.json`](schema/v5/review-comment.schema.json).
A comment targets a review slide or Item, may reply to another comment, carries
the reviewer and the head commit, and may resolve or reopen its thread.

**Comments on code lines.** A root comment may be made on lines of the review's
diff, as a pull request's inline comment is. Its `code_line` is a code
reference in the terms of section 6, plus the side of the diff:

```json
"code_line": {"commit": "<full commit>", "path": "internal/orders/list.go",
              "side": "new", "start": 42, "end": 44, "digest": "sha256:<64 hex>"}
```

`side` is `new` for the head's lines or `old` for the lines the change deleted
or replaced. `commit` is the commit whose file holds the lines: the head the
comment was made at for `new`, the merge-base for `old`. `start..end` is an
inclusive 1-based range and `digest` is the reference digest of exactly those
lines. Replies carry no `code_line`: they join the thread's lines, and resolve
and reopen it as for any comment. A code-line comment cannot also carry slide
markup (`anchor`). It targets the review Item whose code holds the lines, or,
when no Item does, the review itself (`urn:change-saga:<saga>:review:<id>`),
which only a code-line thread and its replies may target. `review comment
--path --line` picks that Item when `--target` is omitted.

A code-line thread is viewed at the review's current range, the way every
code reference is resolved (section 6): at the head for `new`, at the
merge-base for `old`. It is **current** while the lines are unchanged. When
lines only moved, because lines were added or removed above them or the file
was renamed, it shows where they are now and says where it was made. It is
**outdated** once its lines change or are deleted: it stays at the line
number it was made on, with the code it was made on read from its commit, and
is never moved onto different code. It is **unknown** when its commit is not
in the checkout. `review list` reports each review's open line threads with
their currency (`line_threads`, `open_line_threads` per review and slide), and
`query review-threads` returns every thread with its comments and placement.

This extension needs no migration. Readers before it decode strictly, so they
reject a comment that carries `code_line` and refuse the Saga rather than show
the comment without its lines; upgrade readers before commenting on lines.
Reviews without line comments read as before.

Every decision and comment is its own file with a unique time-plus-random
identifier, written with exclusive creation, so two reviewers acting on the same
slide add disjoint files and do not create a Git conflict.

**After merge**, `repin` freezes the review: `review.json` gains `merged` with
the exact base and head commits and the landed commit, and the merge record in
`___merges/` names the review. A frozen review stays viewable against its exact
range and refuses new decisions and deck edits. A node's history lists the
reviews that changed it.

## 9. Plans and Tasks

A **Plan** describes a body of work and how it can be executed in parallel: the
technical design for a change, as a slide deck, and the **Tasks** that carry it
out. A review explains what a change did; a Plan says what it will do. A Plan
belongs to no feature; its stories and features are derived from its Tasks. Git
is a Plan's history: a change rewrites the same small `plan.json` or `task.json`,
with no revisions or events. Its slides use the same editable current-slide
layout as other decks; Git retains their earlier content.

```text
___plans/<id>.plan/
├── plan.json
├── deck/                      # one flat deck bundle with role "plan"
│   ├── 10-d-....json
│   ├── 24-a-...               # diagram sources and rendered slides
│   └── 25-t-....json
└── tasks/<id>.task/
    ├── task.json
    └── essay.md               # optional
```

A Plan MUST have a real `deck/` directory holding exactly one deck record.
`tasks/` is optional. Any other entry in a Plan or a Task is invalid, and each
directory name must equal its record's `id`. Slide, Item, and Task URNs are
scoped to the Plan, so their IDs never collide across Plans:

```text
urn:change-saga:<saga>:plan:<plan>[:deck:<deck>|:slide:<slide>[:item:<item>]|:task:<task>]
```

Tasks form a flat, always-visible set of concrete implementation work. Dependencies
express execution order, not subtask ownership. The Tasks board and individual Task
pages retain every Task, including done, blocked, future and independent work;
checkpoints never replace Tasks with folded summaries. Selection highlights a path
without filtering the board. Research, discovery, experiments and prototypes precede
creation of the concrete Plan; completed results can be linked as design evidence.
If new evidence invalidates the approach, pause affected implementation and revisit
the Plan rather than inserting discovery Tasks into its execution queue.

### Plan and Task records

`plan.json` conforms to [`schema/v5/plan.schema.json`](schema/v5/plan.schema.json):

| Field | Meaning |
| --- | --- |
| `id`, `title`, `created_at` | Required identity. |
| `phases` | Ordered `{id, title}` entries with unique IDs. Optional. A phase's Tasks can run in parallel and the next phase follows, so a Task depends only on Tasks of earlier phases. |
| `prototypes` | URNs of prototypes showing what the Plan builds. |
| `reviews` | IDs of the pull request reviews that implement the Plan. |
| `data_model` | Optional authored application-relationship assessment; see below. Absence means unassessed. |
| `assumptions` | Optional human-supplied Assumption and Expectation sets, with checks and affected Tasks; absence means input has not been collected. |
| `delivered_at` | Set only by `plan deliver`. |

`task.json` conforms to [`schema/v5/task.schema.json`](schema/v5/task.schema.json):

| Field | Meaning |
| --- | --- |
| `id`, `title`, `state`, `created_at` | Required. `state` is `planned`, `in_progress`, or `done`. |
| `phase` | A phase of this Plan. |
| `story` | Canonical URN of a user story of this Saga. |
| `depends_on` | IDs of Tasks of this Plan. What a Task unblocks is the derived inverse and is not stored. |
| `code` | Code references naming exact lines; a whole-file reference is invalid. |
| `sizing` | `{within_two_days, reason}`: the author's judgment that one human developer, coding without AI help, would finish the Task in two days or less. |
| `summary` | What was done. |

`done` is what an author reports; it never proves the work is correct. A Task can
start when it is `planned` and every dependency is `done`. `plan guide --plan ID`
reports Tasks that are unsized or judged larger than two days, lack implementation
essays, pinned code or walkthrough links, a Plan without Tasks or a data-relationship
assessment, and a deck without slides or an essay. These are advisory omissions,
not format errors or automatic execution gates. The guide cannot establish the
quality of an explanation, validity of assumptions or fitness of the implementation.
Authors ask the human for Assumptions and Expectations while drafting, record
only their supplied or explicitly confirmed statements in the typed Plan sets,
and explain their consequences in the overview essay and walkthrough. The guide
reports uncollected sets and unverified/refuted records without inventing answers
or changing execution gates.

### Plan data model assessments

An optional `data_model` object contains `summary` text and a required `changes`
array. Each change has a unique stable `id`, `operation` (`create`, `change`, or
`delete`), a human-readable `relation`, and nonempty `rationale`. `before` and
`after` describe the relationship, including endpoints, cardinality and ownership
when known. They are authored descriptions, not inferred schema or deployment facts.

A creation requires `after` and no nonempty `before`; a deletion requires `before`
and no nonempty `after`. A change requires distinct nonempty before/after descriptions.
An empty changes array requires a summary explaining the explicit no-change
assessment. Missing assessment and explicitly assessed no changes are different.
Unknown fields and null assessments are refused. At most 1,000 changes are permitted.

The primary reading surface is a whiteboard, reusing the native diagram source
and the shared whiteboard canvas. An optional `diagram` uses
[`diagram.schema.json`](schema/v5/diagram.schema.json). Its entities, connections,
cardinalities, sections and operation styles are authored explicitly. `bindings`
is an array of `{change, element}` pairs associating assessed change IDs with
nondecorative diagram element IDs. Every change needs a binding when a diagram
is present; unknown IDs and duplicate pairs are refused. Several elements may
explain one change and one element may explain several changes. At most 10,000
bindings are permitted. Bindings require a diagram; explicit nulls are refused.
The diagram is self-contained and does not own evidence or record links; exact
code references stay on Tasks. Native nodes and edges may use the existing
`source` object to pin a canonical data-entity target and exact SHA-256 content
digest in `revision`. Only edges may add an owned `relationship` ID; field selectors,
decorative sources and other source kinds are refused for Plan models. Publication
and validation require the exact source to resolve in this Saga. A source records
an assessed baseline, not a claim that the proposed drawing equals current content.
Selecting it exposes source currency and the exact definition. The reader links
matching semantic appearances in the assigned overall ERD by target, digest and
optional relationship ID, preserving the board digest and focused instance path.
Missing drawings, changed pins and unavailable content never cause name matching
or substitution of current content. Proposed entities without a canonical record
remain unpinned and should be visibly labeled new. These links transfer no code
ownership and confer no coverage. Drawing and bindings publish atomically with
the assessment. Older text-only assessments remain readable with an explicit
missing-whiteboard state. No entities or relationships are inferred from prose.

### Plan Assumptions and Expectations

Assumptions (`initial`) and Expectations (`outcome`) are separate required arrays
inside an optional `assumptions` object, with required `human_input` naming the source of the human's
supplied or explicitly confirmed set. Nulls and unknown fields are refused. An
absent object means not collected; explicit empty arrays mean the human identified
none. Creation returns both interview questions, including in JSON output. Agents
must ask and help clarify the statements; they must not invent assumptions or infer
confirmation from silence. The source reference is authored provenance, not proof
of identity or approval.

Each record has a stable `id`, `title`, `statement`, `check`, `if_false`, optional
`tasks` (same-Plan Task IDs; empty means Plan-wide), optional `status` and `evidence`.
IDs are unique across both sets. Status defaults to `unverified`; `supported` and
`refuted` require actual evidence. Task completion does not establish any assumption.
An Assumption states a premise of the chosen approach; an Expectation
states an expected consequence of finished implementation. Refuted records generate
replanning/goal warnings and links to affected Tasks, without modifying execution
state or checkpoint judgments. Unknown Task links and deletion of referenced Tasks
are refused. Stable targets are `<plan-URN>:assumption:<id>`; Git retains old content.
At most 200 records are allowed per set. Bounds: human input 4,000 characters, title
240, statement/check 8,000 each, if-false response 4,000, evidence 16,000, and 1,000
unique Task links per record.

`plan set --assumptions-source FILE|-` replaces both sets with preview, replay and
delivered-Plan guards. Omission preserves the records and every other Plan field.
`query plan` returns the source object and derived kind/target rows; `query task`
returns applicable assumptions. The reader's Assumptions & Expectations sidebar destination separates
the two sets, shows uncollected versus explicit-none states, and links Tasks both
ways. Existing prose is never automatically promoted to human-supplied records.

### Plan authoring and navigation

`plan set --data-model-source FILE|-` replaces this assessment through the checked,
previewable Plan writer. Omission preserves it; delivered Plans refuse edits.
The reader exposes Overview, Assumptions & Expectations, Data Model, Walkthrough and Work Plan as sidebar destinations.
Slide-to-Task links come from Items' `record` fields; Task backlinks use those same
records, deduplicated per slide. Reading never creates such associations.

Existing Plans need no migration. Strict readers released before this optional field
was introduced reject Plans that contain it. Upgrade all readers before authoring it;
never delete an authored assessment to make an older reader appear compatible.

### Live Plan Tasks

`open --plan ID|URN --tasks --live SAGA` opens the native Tasks view with Live
on. `--plan` alone opens Overview; `--tasks` without `--live` opens Tasks with
Live off. The Tasks view MUST offer an explicit on/off control when the native
server can follow its working tree. Pinned `--head` openings, delivered Plans
and static renderings MUST NOT advertise Live updates.

Live reads canonical Plan/Task state through bounded conditional requests to the
selected server. It uses native working-tree freshness, including uncommitted
edits where normally served. Unchanged checks MUST avoid reloading or rebuilding
the view. Changed state updates Tasks, dependencies, readiness and checkpoints
while retaining relevant selection, open drawers, camera, focus, scroll and
expanded details. Off and navigation MUST cancel requests and timers. A small
disconnected indication retains the last displayed state during transient failed
checks. Missing Plans stop Live with an explicit notice and leave the toggle
enabled for a manual retry. Unavailable openings and delivered Plans disable Live.
Restoration from the browser page cache resumes checks when Live was enabled.

Ordinary Saga authoring supplies updates. No notification command, activity
protocol, telemetry, task-owner database, commit requirement or cross-worktree
aggregation is involved. Viewer reads MUST NOT persist Saga state. Code commits
MUST NOT infer Task completion, checkpoint passes or assumption/expectation
assessments. Existing authored authority rules continue to apply.

### The Task graph

- Every Task MUST lead to a user story: it names one in `story`, or a Task that
  leads to one depends on it. `task add --unblocks TASK` adds the new Task to
  that Task's `depends_on`, so a Task with no story is added after what it
  unblocks.
- `depends_on` MUST stay inside one Plan and MUST NOT name the Task itself or the
  same Task twice. Cycles are refused.
- A write that touches the graph checks the whole resulting graph first, and a
  write that would strand a Task or close a cycle is refused and names each Task.
  The check is a linear walk over the Tasks and their dependencies, so every write
  can afford it. Loading reports the same problems as validation errors.
- `task remove` also removes every dependency on the Task. It is refused when
  that would strand another Task, or while a slide of the Plan still names it.
- `task add` and `task set` refuse a story that does not exist. A Task whose story
  is later removed is reported as a dangling reference by `status` and
  `check --covers health`.

`query plans`, `query plan`, and `query task` read Plans and Tasks as JSON, including
a Plan's deck essay and a Task's essay. `query plans` omits delivered Plans unless
`--all` is given. `query prototype` reads a prototype's HTML the same way, in
byte-range pages.

### Checkpoints

A phase MAY have a `checkpoint` object. A checkpoint MUST NOT hold Tasks; it
covers the Tasks in phases since the previous checkpoint. The first unpassed
checkpoint holds later work out of readiness in the CLI, queries and reader.
Optional `expectations` contain stable `id` and `statement` pairs; `review` names
the review covering that stretch. A null checkpoint is invalid, and unknown
fields MUST be rejected rather than silently discarded.

The Plan's optional `checkpoint_passer` is `person` (the default) or `agent`.
`plan pass` requires completed covered Tasks, all earlier checkpoints passed,
confirmation of every expectation through `--met ID=HOW`, and the caller's name
and reason. An agent pass requires explicit permission in the Plan. The saved
`passed` object records `at`, `by`, `reason`, optional `agent`, confirmed `met`
expectations, the exact review `base` when available, and `to_come` Task/phase
pairs. These are actual recorded judgments, not a content revision graph.
Reading, validating, editing slides or normalizing MUST NOT pass a checkpoint.
A pass does not itself merge code, deploy or grant permissions.

`plan checkpoint` reports the stretch and its expectations, current evidence,
estimated review size and material surprises. `plan expect`, `plan set`, and
`plan link-review --checkpoint` author its requirements and review association.
`plan widen --to PHASE` records a review's optional `since` base; it changes the
reviewed range, never its merge destination. A delivered Plan requires every
checkpoint passed. Git retains earlier wording, diagram content and Plan states.

### Plan decks

A Plan's deck is authored with `apply-slide --plan ID` and `deck overview --plan
ID`. A Plan Item MUST NOT own code evidence or criterion links; code references
belong on Tasks. An Item's optional `record` MUST name a Task of this Plan or a
story of this Saga. The reader shows a named Task's state on the slide.

An Item that names a Task or story and selects an element or region is
interactive in the reader, except a callout, which stays in the slide's list. Its
place highlights on hover, a `done` Task's place is marked done, and selecting it
opens the Task or story in a slide-out. A Task's slide-out shows its title, state,
phase, story, dependencies, what it unblocks, essay, and code references, and links
to its page.

Wherever a Task is shown, each of its code references opens that reference's lines
at its pinned commit, with its note, in the shared code drawer. A reference whose
commit or file cannot be read says so in the drawer, and no other lines are
substituted.

### Plans and reviews

`plan link-review` records a review in `reviews`. In a review deck, an Item whose
`record` is a Task's URN says the review delivers that Task, and a callout whose
`record` is a Task's URN says why the work departed from it. A linked review's
slide that names no Task of the Plan is listed as not in the Plan. This comparison
only reports differences. It never blocks a merge, and a person judges whether the
work matches.

### Delivery

`plan deliver` is explicit; nothing marks a Plan delivered on its own. It is
refused, naming what is outstanding, until every Task is `done`, at least one
review is linked, and every linked review exists and has merged. It then sets
`delivered_at`.

A delivered Plan is hidden by default, as a merged review is: `plan list --all`,
`plan list --json`, and the reader's delivered filter show it, and it still reads.
Every edit to it, including its deck, is refused. Further work gets a new Plan.

### Removal

`plan remove --plan ID|URN [--dry-run] [--json] <saga>` deletes an
undelivered Plan as a whole, including its Tasks and essays, dependency graph,
phases and checkpoints, Assumptions and Expectations, Data Model, and walkthrough
with its assets. Git retains their history. Delivered Plans refuse removal,
consistent with their immutability.

This removes the Plan from every derived feature and story listing. It does not
detach the Plan from just one feature: membership comes from Task story links,
and one Plan can span features. To change that membership while retaining the
Plan, revise its Tasks and their story links with `task set` or `task remove`,
respecting dependency and walkthrough constraints. Feature `plan.json` Roadmap
metadata is a separate record and is not removed by this command.

Features, stories, other Plans, linked prototypes and Reviews remain intact.
Pure linking records about the removed Plan are removed with it. Review Items
that delivered its Tasks retain their own content and evidence; the removal
report and `status` / `check --covers health` name their dangling Task links and
how to adjust them. Arbitrary links in Markdown prose are not scanned or repaired.
`--dry-run` previews the same removed paths and incoming links without writing;
`--json` uses the shared removal result (`resource`, `removed`, `changed`, `adjust`
and `dry_run`). Removal holds the Saga writer lock and rolls back if it introduces
structural validation errors. The native reader remains read-only; it reflects
the canonical deletion on navigation or reload, and removed Plan/Task URLs return
not found.

### Plans and coverage

Plans never count toward coverage. A Plan deck joins no feature, so its slides are
not design or implementation coverage, and a `done` Task is not delivery evidence.
Readiness's `plan_coverage` axis counts the criteria whose story a Task names. It
is planning guidance and never gates peer-review readiness.

## 10. Reserved names

`___code` is reserved on saga/chapter/section/fragment targets.
`___landmarks` is reserved inside fragments.
`___overview`, `___designsystem`, `___personas`, `___featureflags`,
`___onboarding`, `___features`, `___reviews`, `___plans`, `___claims`,
`___verifications`, `___merges` and `___whiteboards` are reserved at the saga root.
`___requirements`, `___design`,
`___slides` are reserved at a feature root; project `___quality` is also allowed at the app root (feature-local Quality remains compatible);
`___slides` contains only real `<deck-id>.deck` directories.
Reserved metadata directories must be
real directories, not symlinks. So must every entity package: a `.chapter`,
`.fragment`, or `.landmark` entry that is a symlink or a
regular file is invalid rather than ignored, because silently skipping it would
hide authored content behind a valid-looking saga. Other names beginning with
`___` are invalid.

## 11. CLI behavior

- `change-saga init SAGA` creates a Saga in the one format, ready for
  prototypes and stories. It never creates any other kind of Saga.
- `change-saga feature add`, `persona add|revise|set-state`, `flag
  add|revise|set-state`, and `story move --story URN --feature ID` author the
  application's structure. Commands that create a record inside a feature
  require `--feature`; commands that revise one accept it as an assertion.
- `change-saga term add|revise|set-state` authors terms, with `--ref
  <rev>:<path>#L<start>[-L<end>]` for their code, and `change-saga overview
  set-pitch|set-description` writes the overview's text. `query terms` finds
  terms by term, story, or code location.
- `change-saga references [--stale] [--diff]` reports every code reference's
  health, and `change-saga repin --onto REV [--branch REV]` re-pins references
  when a change lands (see section 6.2).
- `change-saga relation add|repin|supersede|status` authors and maintains
  pinned traceability edges. `repin --relation URN --rationale TEXT` records
  that a relation still holds after what it points at changed; omitted pins
  default to the heads the relation is behind. `status` reports each relation
  as current, carried forward, stale, or superseded.
- `change-saga install-skill` prints an agent-agnostic prompt for installing the
  project-local Change Saga authoring skill. It MUST NOT mutate the repository
  or assume an agent-specific skill path.
- `change-saga add-fragment` creates Markdown, HTML, SVG, text, or image fragments.
- `change-saga add-landmark` creates and validates a separately addressable
  Markdown heading, exact text span, HTML/SVG element, or normalized image
  region. It prints the target accepted by `change-saga cover`.
- `change-saga add-claim` creates one falsifiable assertion file without
  changing coverage. `change-saga verify-claim` appends one independent result.
- `change-saga add-chapter` creates a top-level independently reviewable chapter and
  its overview fragment.
- `change-saga cover --target ...` attaches code references to a target.
- `change-saga status --json` (`status_schema` `change-saga.status/v3`) reports
  a **coverage report** under `coverage`: a scope (the change with `--against`,
  otherwise the whole application; `--feature` narrows either) and six areas.
  `implementation` counts changed lines referenced by the Saga's documentation
  (an implementation deck or narrative), with test code counted when a test
  case's evidence references it;
  `stories` and `personas` count changed lines that reach a story or persona
  through the chain; `design` counts stories in scope that have design;
  `quality` counts acceptance criteria in scope that have a test; `health`
  counts existing records that went stale or broke. Each area gives its unit,
  total, covered, uncovered, and `complete`, with the covered and uncovered
  entries listed. It also reports the pin-derived stale set, the comparison
  layers, reviews, and ordered `next_actions`: each is a command shape from the
  grammar `spec --json` publishes, or one focused question. Growth suggestions
  (a story, persona, design, test, or term that would help) explain the practice
  they teach and are never demanded. Nothing is reduced to a score or
  percentage, and the JSON shape is a contract teams may script against.
- `change-saga check --covers AREA[,AREA...]` answers whether the named areas are
  fully covered in scope, printing only their gaps; it takes the same
  `--against`, `--head`, and `--feature` as `status`.
- Commands that need a feature default to the only feature when there is exactly
  one. With none, the first such command creates one named after the branch
  (or, on a default branch, after the application).
- `--against REV [--head REV]` opens `status`, `references`, `cover`,
  `replace-coverage`, every `query` operation, `serve`, and `open` in compare
  mode; without it they observe. `query layers` returns the three comparison
  layers and `query history --node URN` a record's history.
- `change-saga sync --repo PATH [--commit REV]` moves a companion Saga's sync
  cursor.
- `change-saga query mappings --sort scrutiny` ranks broad or thin evidence
  records without claiming that a low score proves correctness. `query claims`
  and `query verifications` expose assertions, exact evidence, attribution, and
  result history.
- `change-saga review create|list|approve|request-changes|withdraw|comment`
  manages a pull request's review: its deck is authored with `add-slide`,
  `set-slide-content`, and `add-item` using `--review`, and decisions and
  comments apply to review slides and Items only, comments also to lines of
  the review's diff (`review comment --path --line`).
- `change-saga open` divides the application in the header, into **Documentation**
  — what the application is — and **Review** — how it is changing. Review holds
  the pull-request reviews (`/reviews`) and the views that read a comparison:
  Code Diff, Coverage, and Change. Each side's sidebar has two sections, and
  lists what that side is about. **Overview** is on both, because it is what
  the application is: the application's prose plus a directory of its parts —
  personas (`/personas`), terms and vocabulary (`/terms`), the design system
  (`/design-system`), onboarding, and feature flags (`/flags`). The second
  section is the distinction the header draws. On Documentation it is
  **Features** (`/features`), listing every feature in creation order, each
  opening its own page; the feature whose content is on screen expands over its
  Product, Design, Quality, and Implementation. On Review it is **Reviews**
  (`/reviews`), listing every review as a row naming its pull request. Neither
  section appears on the other side, so no destination is offered twice. The
  Reviews sidebar opens no review, so it costs no range resolution: a review's
  slides, decisions, and coverage belong to its own page. Every section header is a
  destination rather than a row that only expands, and a deck header
  (onboarding, or a feature's implementation) opens the deck at its first slide.
  Every directory is a server-rendered table that filters with `?q=` and without
  JavaScript, showing counts only.
- A feature, story, or acceptance criterion page lists its **related reviews**.
  The list is derived, never authored: a review is related when its range
  changed lines inside the code that record explains, transitively through the
  same code references the Coverage view uses. The page says so, so a reader
  does not mistake a derivation for a claim someone made.
- `change-saga open` serves a page per record: the overview and its terms,
  each persona, each feature, each story and each acceptance criterion, each test
  case with its steps, the criteria it verifies, its evidence code and its
  implementation evidence, each slide, and each review. Observing, the Coverage view lists the
  documented code in both directions and does not treat unreferenced code as a
  gap, because ownership accumulates. Counts are never a score or a verdict,
  and missing links are stated as growth with the command that acts on them.
- `change-saga open` also serves a Saga view with attached-diff drawers, a Code Diff view
  with a changed-file tree, and a bidirectional Coverage Manifest. The Manifest
  must derive both code-to-narrative and narrative-to-code projections from the
  same atom assignments. Attached code is grouped by collapsed source file, and
  evidence `note` values provide the reviewer-facing what-and-why summary before
  linked ranges are expanded. The documentation has no comment or approval
  controls; review happens in reviews (section 8).
- `change-saga validate` checks structure, identifiers, URIs, anchors, entrypoints, and
  review history independently from coverage completeness.

`status` carries no verdict: it exits 0 whenever it can produce a trustworthy
report and 1 when it cannot (a structural error, records that fail to load such
as duplicate IDs, or a repository mismatch). Every gap, including uncovered
changed lines, is a finding. `check` exits 0 when every named area is covered,
3 when one has a gap, and 1 when the report cannot be trusted. `validate` exits
1 for structural errors. Unknown v2 JSON fields are rejected.


## Deprecation annotations

The optional app-level `___deprecations` root stores authored assertions with a
stable identity and editable content plus active/withdrawn state in `current.json`.
`deprecation add`, `revise`, and `set-state` are the public writers. State changes
require reasons. Git owns earlier assertions and states; editing an assertion
never edits its target.

Current assertion content requires `reason`, explicit `scope` (`content` or `code`) and a
self-scoped target pin. Code scope requires exact digest-bearing `code`
references and applies only to those references. Content scope's references and
direct evidence reached from its target remain related evidence, never implied
code deprecation. An optional replacement is independently pinned. Evidence is
not changed-line coverage. `references` includes active unconflicted assertions;
repairs edit the current assertion while retaining its exact evidence pins.

Targets are existing fragments/landmarks, decks/slides/Items (including review
URNs), technical inventory identities, and named whiteboard identities
`urn:change-saga:<saga>:whiteboard:<board>`. Narrative and visual targets pin the
existing canonical authored-content digest; technical and whiteboard targets pin content digests. Whiteboards name
`urn:change-saga:<saga>:whiteboard:<board>` and optionally an
exact composition appearance `element` path. Paths do not create independent
technical entities. Target changes, removal and conflicts are reported as health;
they never rewrite historical assertions. Replacement links do not expand scope.

V5 `explains` relations additionally accept a deprecation source, with `self`
scope and exact source deprecation and target story/criterion content pins.
The v3 relation grammar is unchanged. Stories are optional and may be historical
or retired; normal relation currency and traversal apply. Withdrawal does not
remove story relations. V5 `supersedes` permits deprecation-to-deprecation
relations as same-kind history links, but lifecycle withdrawal remains explicit.

`query deprecations` uses the standard snapshot and pagination envelope, with
global, annotation, target, story, scope, state and exact code-location filters.
All current states are included by default. Competing legacy heads are exposed
as a migration ambiguity; no winner is inferred. `query history` reads the identity's history from Git. Code matches distinguish verified overlap from uncertain
same-path stale evidence, retain exact provenance, and label related evidence
separately. No rows means no recorded deprecation, never proof of non-deprecation.
See [deprecations.md](docs/deprecations.md) for authoring and interpretation.

Schemas: `v5/deprecation.schema.json` for stable identity and
`v5/current-record.schema.json` with embedded deprecation content/state schemas.
Existing Sagas without the root retain their
behavior; older strict readers must upgrade to read the new records/endpoints.
