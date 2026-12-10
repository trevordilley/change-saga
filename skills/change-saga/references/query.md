# Reading a Saga through the query API

`change-saga query` is the versioned query API. Use it for Saga record reads;
use the dedicated diagram and whiteboard reads below for visual documents.
Raw metadata may also be opened, searched and edited directly under the
[direct editing and merging workflow](raw-data.md). Queries are a useful semantic
view, not an exclusive gateway to the data. The query API is
deterministic, paginated, and safe to call concurrently; it never starts a
server and never mutates either repository.

## The envelope

Pass `--saga <path>` to every query, and `--repo <source-checkout>` when the
source repository is separate. Pass `--against REV` (and optionally `--head
REV`) to read one comparison; without it a query observes the head. The one
exception is `change-saga query schema <operation>`, which describes that
operation's data paths and pagination contract without opening a Saga. Use it
instead of probing or guessing response shapes.

Every invocation writes exactly one JSON envelope carrying `schema`, `ok`,
`snapshot`, `data`, and `page`; failures carry `error.code`. Branch on `ok` and
`error.code`; never parse message text. Each cursor schema names the response
collection counted by `page.total` and `page.returned` as
`pagination.counted_path`: the current page length at that path must equal
`page.returned`. Follow `page.next_cursor` while `page.has_more` is true, and
confirm the aggregate count equals `page.total`. Do not raise `--limit` to
silently swallow a partial result. Compare `snapshot` across calls to detect a
Saga that changed underneath a multi-step read.

## Navigating

Start at `query overview` for the compact directory of names, targets and
counts, then walk one level at a time with `query children`. Full deck reports
are omitted by default. Use `query overview --deck URN` to include the report
for one relevant deck, including its annotations and overview coverage; other
decks remain compact. The same snapshot rules apply to this focused read.
Read a slide with `change-saga diagram describe --slide TARGET <saga>`: compact
text with its takeaway, Items in reading order with the `path:start-end` of
their first code references and each reference's note, and a diagram's
elements and connections, without asset bytes. Use `query slide` only when you
need the raw visual or an Item's evidence beyond the first eight references, and `query slide-diffs` for Item evidence
atoms; read narrative content through `query fragment`. A fragment's
children are its landmarks, and each one reports the target URN to pass to
`change-saga cover --target`. Navigate evidence in both directions with `query
fragment-diffs` and `query diff-owners`, and page completeness problems with
`query gaps --kind uncovered|stale|overlap --against <base>`.

Hierarchy nodes report inclusive `diffs.current` and `diffs.stale` totals plus
`direct_current`, `direct_stale`, `descendant_current`, and
`descendant_stale`, so evidence owned by a landmark or child is not mistaken
for a node with no explained code.

## Reading Ways of Working

`query overview` exposes `data.ways_of_working`, an ordered list of authored page
nodes: Definition of Done, Version Control Strategy, Reviewing Work and
Releasing Work. Missing pages are omitted. Follow returned stable targets with
`query fragment` for the essay and its landmarks, `query children` for decks and
Items, and `diagram describe` or `query slide` for visuals and exact evidence.
`query overview --deck URN` includes the chosen process deck's authored Overview.

## Reading technical design

Start with the approach essay at `___overview/technical-design.fragment` and
its linked `technical-design-<page>.fragment` supporting pages. Read their prose
through `query fragment --target URN`, using the fragment identities returned
by the query API. Query the whiteboard role assignments, then inspect ERD
(crow's-foot cardinality), Infrastructure (platforms and resources), and
Data flows (movement through key services and elements), and Architecture
(codebase boundaries, dependency direction, patterns and state ownership). Conventional IDs are
defaults; use the IDs actually assigned to these roles.

## Reading whiteboards

Use `change-saga query whiteboards --saga PATH` for snapshot-bound, paginated
board discovery, including titles and current content, archival, and role
assignments. Page to completion with the returned cursor. `data.snapshot` is
the presentation metadata snapshot used for authoring concurrency; the query
envelope snapshot also includes current board rows. These snapshots have
different purposes. `whiteboard list --json` is the unpaginated authoring view.

Use `change-saga whiteboard describe --id ID --format json PATH` for a named
technical-design document. Add `--focus INSTANCE_PATH` to inspect a returned
section or element path, and use `query history` for Git-backed historical inspection.
Use `change-saga whiteboard get --id ID PATH` for the complete shared diagram
source and `change-saga whiteboard check --id ID PATH` for validation. These
are dedicated document commands, not paginated query-envelope responses.
Document identity is independent of subject; the ERD role selects an existing
document, defaulting to `data-model` before explicit metadata is authored.
Source pins identify exact entity/relationship content digests;
repeated appearances have distinct instance paths. Existing ERD inventory
records remain readable through `query inventory`, but are optional sources,
not a required document per whiteboard section.

## Feature-first reads

Use `query context --feature ID|URN` when the task starts from one durable
feature. Its compact, paged projection carries owned story and criterion
identities, one-hop neighbors, linked terms and their two semantic axes,
visual Item links and evidence counts, gaps, and conflicts without repeating
full prose or code references. Use `--expand STORY-ID|URN` for one owned story
when exact prose, citations, relation records, and code evidence are needed;
expansion and cursors are mutually exclusive. The projection is deliberately
bounded and reports its inclusions and exclusions in `data.completeness`.

Use `query audit --feature ID|URN` for the read-only feature handoff check. It
does not accept `--against`; `--head` selects the source revision whose Item
selectors are resolved. Exit `8` means the command produced a valid audit with
blocking findings or unresolved conflicts, not that the query failed. Current
canonical Item-to-requirement links may cross feature ownership and still
satisfy exact Item intent or an owned criterion explanation. Such ownership is
reported as informational context and does not by itself block readiness;
stale, invalid, retired, or conflicted endpoints and genuine intent/evidence
gaps still do.

## Personas, terms, and their explicit references

Use `query personas --persona ID|URN` for a complete current persona definition
and `query terms --term ID|URN` for the corresponding term definition and code
health. Selection is by stable identity only; never substitute a display name.
Retired records remain readable. If a query reports competing heads, preserve
them and do not infer a current definition.

Use `query persona-references` or `query term-references` to inspect direct
explicit uses. Page to completion and read `data.completeness` as part of the
answer: it names covered typed fields and canonical relations, unresolved
conflicted owners, and the deliberately excluded prose, SVG text, historical,
and transitive classes. Each result identifies the exact owner, selector, and
provenance. Do not claim that excluded text was searched or that a lexical
match is a semantic dependency.

Unresolved owners have their own bounded `unresolved_page`, independent of the
primary reference page and still present when no references resolve. Follow
`unresolved_page.next_cursor` with `--conflict-cursor` until its `has_more` is
false; `--conflict-limit` controls that page size and otherwise inherits
`--limit` or the default. Do not treat a complete primary reference traversal
as complete while unresolved conflict pages remain.

Supply `--limit` to `query terms` for bounded enumeration and follow
the returned cursor. Persona enumeration and both reference operations are
always bounded. A cursor is operation-, filter-, and snapshot-specific; restart
the traversal after `stale_snapshot` and never reuse a cursor with another
operation.

There is no guarded name-only rename command yet. Use the existing explicit
persona or term revision operation only when the task authorizes a deliberate
edit and preserves its stable identity and evidence. Never emulate
a rename by editing files, changing a URN, rewriting prose/SVG, or repinning or
approving dependencies.

## Technical inventory

`query inventory` reports each Component/System with the exact revisions it
answers about (`selected`), their explicit intent, declared use counts and
code health. Treat `unspecified` intent as unknown; never infer it.
`--intent` filters explicit intent. `--new` requires `--against`: newness is
identity introduction relative to that base, independent of intent, and an
unreadable base fails with `baseline_unknown` rather than making everything
new. `--feature` restricts to pins reachable from that feature's
implementation Items and returns the declared `scope_paths`. Filters never
remove unresolved records: page `data.unresolved` with `--conflict-cursor`
until `data.completeness.unresolved_page.has_more` is false.

`query inventory-uses --target URN [--depth N]` pages declared reverse uses;
read `data.completeness` before claiming a definition is unused.
`query inventory-coverage` measures code accounted for by the inventory in a
named `--path` scope. It is not implementation-deck or review coverage, and
covered lines are not proof of a correct explanation.

## Operations

<!-- query-operations:begin -->
- `deprecations`: authored deprecation assertions, exact content and code scope, target health, optional story relations and current state; absence is no recorded deprecation, never proof of non-deprecation.
  `change-saga query deprecations --saga PATH [--deprecation ID|URN] [--target URN] [--scope content|code] [--state active|withdrawn|conflicted|all] [--story ID|URN] [--ref LOCATION] [--head REV] [--repo PATH] [--cursor CURSOR] [--limit N]`
- `schema`: the response paths and pagination contract for a query operation; no saga is required.
  `change-saga query schema <operation>`
- `overview`: compact saga directory, source comparison and coverage summary; --deck URN includes only that deck's full overview report.
  `change-saga query overview --saga PATH [--deck URN] [--repo PATH] [--against REV [--head REV]]`
- `children`: one level of children under a target; a fragment's children are its landmarks.
  `change-saga query children --saga PATH --parent TARGET [--cursor TOKEN] [--limit N] [--repo PATH] [--against REV [--head REV]]`
- `fragment`: bounded fragment content by byte range, without reading files directly.
  `change-saga query fragment --saga PATH --target FRAGMENT [--offset N] [--limit N] [--repo PATH] [--against REV [--head REV]]`
- `fragment-diffs`: the changed atoms a saga, chapter, section, fragment, or landmark references, and its stale references.
  `change-saga query fragment-diffs --saga PATH --target TARGET [--cursor TOKEN] [--limit N] [--repo PATH] [--against REV [--head REV]]`
- `slide`: bounded visual slide content and its ordered semantic Items.
  `change-saga query slide --saga PATH --target SLIDE [--offset N] [--limit N] [--repo PATH] [--against REV [--head REV]]`
- `slide-diffs`: the changed atoms a slide Item references.
  `change-saga query slide-diffs --saga PATH --target ITEM [--cursor TOKEN] [--limit N] [--repo PATH] [--against REV [--head REV]]`
- `diff-owners`: in a comparison (--against), the narrative targets whose code references hold the changed lines or file at a code location, and the terms whose code contains each line; for any line, use traceability --ref.
  `change-saga query diff-owners --saga PATH --ref LOCATION [--cursor TOKEN] [--limit N] [--repo PATH] [--against REV [--head REV]]`
- `gaps`: uncovered atoms, stale selectors, and overlapping coverage.
  `change-saga query gaps --saga PATH [--kind uncovered|stale|overlap] [--cursor TOKEN] [--limit N] [--repo PATH] [--against REV [--head REV]]`
- `mappings`: coverage records ranked by breadth and justification signals so scrutiny starts at the weakest mappings.
  `change-saga query mappings --saga PATH [--target TARGET] [--sort scrutiny|target|path] [--minimum-score N] [--cursor TOKEN] [--limit N] [--repo PATH] [--against REV [--head REV]]`
- `claims`: falsifiable author assertions, exact evidence, current mapping state, and latest verification result.
  `change-saga query claims --saga PATH [--target TARGET] [--status unverified|verified|failed|inconclusive] [--cursor TOKEN] [--limit N] [--repo PATH] [--against REV [--head REV]]`
- `verifications`: append-only verification history for author claims.
  `change-saga query verifications --saga PATH [--claim ID] [--status unverified|verified|failed|inconclusive] [--cursor TOKEN] [--limit N] [--repo PATH] [--against REV [--head REV]]`
- `context`: a compact, bounded feature-owned index with one-story expansion for exact intent, provenance, visual Items, code links, terms, neighbors, gaps, and conflicts.
  `change-saga query context --saga PATH --feature ID|URN [--expand STORY-ID|URN] [--cursor TOKEN] [--limit N] [--repo PATH] [--against REV [--head REV]]`
- `personas`: current persona definitions and state, selected exactly by stable ID or canonical URN.
  `change-saga query personas --saga PATH [--persona ID|URN] [--cursor TOKEN] [--limit N] [--repo PATH] [--against REV [--head REV]]`
- `feature-themes`: optional product themes with authored Markdown overview, feature membership, and rationale decks in the current Saga.
  `change-saga query feature-themes --saga PATH [--theme ID|URN] [--cursor TOKEN] [--limit N]`
- `labels`: shared feature label definitions.
  `change-saga query labels --saga PATH [--cursor TOKEN] [--limit N]`
- `milestones`: shared milestone definitions.
  `change-saga query milestones --saga PATH [--cursor TOKEN] [--limit N]`
- `roadmap`: planned features in priority order with optional milestones and theme memberships.
  `change-saga query roadmap --saga PATH [--cursor TOKEN] [--limit N]`
- `persona-references`: direct explicit incoming and outgoing persona references with provenance and declared coverage.
  `change-saga query persona-references --saga PATH --persona ID|URN [--cursor TOKEN] [--limit N] [--conflict-cursor TOKEN] [--conflict-limit N] [--repo PATH] [--against REV [--head REV]]`
- `requirements`: current requirement definitions and state without fabricating winners for conflicts.
  `change-saga query requirements --saga PATH [--feature ID|URN] [--requirement ID|URN] [--state STATE] [--cursor TOKEN] [--limit N] [--against REV [--head REV]]`
- `citations`: immutable requirement provenance records.
  `change-saga query citations --saga PATH [--citation ID|URN] [--requirement ID|URN] [--cursor TOKEN] [--limit N] [--against REV [--head REV]]`
- `relations`: typed current, stale, and superseded living-Saga relations.
  `change-saga query relations --saga PATH [--relation ID|URN] [--type TYPE] [--from URN] [--to URN] [--state STATE] [--cursor TOKEN] [--limit N] [--against REV [--head REV]]`
- `traceability`: current story-to-design/task/review/code/test paths (design that addresses the whole story is also listed as broad), and reverse lookup by a code location at any revision (remapped as staleness is) or by pinned commit.
  `change-saga query traceability --saga PATH [--requirement ID|URN] [--criterion ID|URN] [--ref LOCATION | --commit OID] [--cursor TOKEN] [--limit N] [--repo PATH] [--against REV [--head REV]]`
- `quality`: verification definitions, criterion-to-step mappings, and implementation evidence; no run results.
  `change-saga query quality --saga PATH [--feature ID] [--test ID|URN] [--cursor TOKEN] [--limit N]`
- `quality-execution`: ordered execution documentation, canonical test mappings and pin issues; source currency is assessed by quality list/exec/coverage and status.
  `change-saga query quality-execution --saga PATH [--feature ID] [--test ID|URN] [--cursor TOKEN] [--limit N]`
- `quality-banks`: project automated test banks, platform contexts, exact implementation evidence and canonical case mappings.
  `change-saga query quality-banks --saga PATH [--bank ID|URN] [--platform ID] [--test ID|URN] [--cursor TOKEN] [--limit N]`
- `quality-runs`: recorded executions including deprecated legacy_runs; inert metadata only.
  `change-saga query quality-runs --saga PATH [--feature ID] [--test ID|URN] [--cursor TOKEN] [--limit N]`
- `readiness`: independent requirement, plan, and delivery coverage axes; only immutable delivery evidence gates peer-review readiness.
  `change-saga query readiness --saga PATH [--requirement ID|URN] [--status ready|blocked] [--cursor TOKEN] [--limit N] [--against REV [--head REV]]`
- `audit`: a complete feature handoff audit: broad intent, exact Item evidence, criterion explanations, stale pins/selectors, cross-feature links, exceptions, and unresolved conflicts.
  `change-saga query audit --saga PATH --feature ID|URN [--repo PATH] [--head REV]`
- `layers`: one comparison's Changed records (each with before and after), Affected records (with why), and Code (hunks grouped under the records that reference them, plus unreferenced lines).
  `change-saga query layers --saga PATH --against REV [--head REV] [--layer changed|affected|code] [--repo PATH]`
- `history`: when a record was introduced, what it replaced, and every commit that changed it, each with the command that opens that comparison.
  `change-saga query history --saga PATH --node URN`
- `review-threads`: one review's discussion thread by thread: every comment on its slides, Items, and code lines, with each code-line thread's anchor and where it shows in the review's current range (current, moved, or outdated since its lines changed).
  `change-saga query review-threads --saga PATH --review ID [--path PATH] [--state open|resolved] [--lines] [--repo PATH]`
- `whiteboards`: Whiteboard identities, titles, current content and state and technical design role assignments without rendering source.
  `change-saga query whiteboards --saga PATH [--cursor TOKEN] [--limit N]`
- `inventory`: Shared data-model overview reference and Component/System/data-entity/ERD documents, pinned graph links, exact code health and current definitions; explicit intent and comparison-relative newness filters, declared feature scope and a separate unresolved page.
  `change-saga query inventory --saga PATH [--kind component|system|data-entity|erd|erd-overlay] [--target URN] [--feature ID|URN] [--intent proposed|implemented|unspecified] [--new] [--cursor TOKEN] [--limit N] [--conflict-cursor TOKEN] [--conflict-limit N] [--repo PATH] [--against REV] [--head REV]`
- `inventory-uses`: declared reverse uses of one technical identity: implementation and review deck Items and technical owners, with bounded transitive paths and explicit completeness.
  `change-saga query inventory-uses --saga PATH --target URN [--content-digest DIGEST] [--depth N] [--role implementation_item|review_item|system_member|data_holder|relationship_destination|erd_directory|erd_overlay] [--cursor TOKEN] [--limit N] [--repo PATH]`
- `inventory-coverage`: which tracked code at one source revision the current technical definitions account for: covered and uncovered ranges with every owner, stale references, and unresolved or excluded owners, separate from deck and review coverage.
  `change-saga query inventory-coverage --saga PATH [--path PREFIX]... [--kind component|system] [--state ranges|covered|uncovered|stale|unresolved|excluded] [--cursor TOKEN] [--limit N] [--repo PATH] [--head REV]`
- `inventory-selections`: saved implementation Item selections with their declared path, containing evidence, pin health, and separately resolved selected-byte and containing-evidence health; whether each contributes inherited deck coverage.
  `change-saga query inventory-selections --saga PATH [--feature ID|URN] [--item URN] [--state eligible|ineligible|unresolved] [--cursor TOKEN] [--limit N] [--repo PATH] [--head REV]`
- `terms`: the project's vocabulary: each term's independent definition maturity and implementation-evidence availability, definition, aliases, links, and exact code health at the head; missing assessments are unknown, and evidence availability never proves implementation.
  `change-saga query terms --saga PATH [--term ID|URN] [--story ID|URN] [--ref LOCATION] [--cursor TOKEN] [--limit N] [--repo PATH] [--against REV [--head REV]]`
- `term-references`: direct explicit incoming and outgoing term references with provenance and declared coverage.
  `change-saga query term-references --saga PATH --term ID|URN [--cursor TOKEN] [--limit N] [--conflict-cursor TOKEN] [--conflict-limit N] [--repo PATH] [--against REV [--head REV]]`
- `plans`: the current Plans with their progress and links; delivered Plans only with --all.
  `change-saga query plans --saga PATH [--all] [--cursor TOKEN] [--limit N]`
- `plan`: one Plan in full: its essay, relationship assessment, phases, compact Tasks with their dependencies and what can start, and slides with Task references.
  `change-saga query plan --saga PATH --plan ID|URN`
- `task`: one Task in full: its essay, story, code references, what it depends on and unblocks, and the slides that name it.
  `change-saga query task --saga PATH --task ID|URN [--plan ID|URN]`
- `prototype`: one prototype's HTML as it was recorded, by byte range, with its current source, files, and annotations; a prototype hosted elsewhere returns its URLs.
  `change-saga query prototype --saga PATH --prototype ID|URN [--file PATH] [--offset N] [--limit N] [--repo PATH]`
<!-- query-operations:end -->

Feature `query context` includes an optional `feature.overview` descriptor
(target, path, media_type). Read it with `query fragment --target URN`; use
`query history --node URN` for Git history. Story `content.overview`
in `query requirements` and expanded context is optional authored Markdown,
not a generated summary. Earlier values come from Git commits. Missing prose
remains missing; never derive personas from old titles.

Definition of Done has fixed Features, Tasks and Bugs workflow essays. Discover
them at `query overview` → `data.definition_of_done`, or through `query children`
on the overview essay target. Their parent is that essay; read each with the
normal `query fragment` and evidence queries.
