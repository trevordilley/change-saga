# Diagrams, narrative, and exact evidence

Read this reference when the task creates or changes a feature implementation
deck, pull-request review deck, whiteboard, narrative fragment, landmark, code evidence,
claim, or verification. Read [query.md](query.md) first when a Saga already
exists. Use `change-saga --help`, command `-h`, and `change-saga spec --json`
for current syntax.

Before storyboarding, read [visual storytelling](visual-storytelling.md) for
the first-draft standard: named ownership sections, meaningful color, distinct
relationship and element-role styles, visible mechanisms and consequences,
concrete examples, and a connected deck narrative.
Its worked compositions apply to slides and whiteboards; the API example below
shows publication mechanics, not the target depth of a finished review.

## Choose the artifact

Technical design is one approach essay plus four whiteboards: ERD (`data-model`),
Infrastructure (`infrastructure`), Data flows (`data-flows`) and Architecture
(`architecture`). Read [architecture guidance](architecture.md) when explaining
codebase structure, patterns and technology choices. The essay explains
how the application works, the major decisions and tradeoffs, and links into the
boards. Use `overview set-technical-design --source FILE PATH`; add a supporting
page with `--page ID --title TITLE` and its own `--subtext`. Supporting pages
open at `/technical/pages/ID` and are linked from the Technical Design essay,
not extra sidebar children. An empty subtext currently displays a generic
Technical Design subtitle; it does not inherit the main essay's authored subtext.
Systems and Components are no longer design navigation areas.

Those IDs are defaults, not required identities. Before creating a board,
inspect `change-saga whiteboard list --json change.saga`. Reuse an existing
document with `whiteboard assign-role`; see [reorganize.md](reorganize.md) for
observed-owner checks, role reassignment, rename and archival. Do not copy a
board or rename its ID merely to give it the ERD role.

The ERD uses proper crow's-foot `head`/`tail` markers (`only-one`, `zero-or-one`,
`one-or-many`, `zero-or-many`) matching recorded cardinality and optionality.
Infrastructure shows the actual platform and resource layout. Data flows show
movement through key services, stores and transformations, with directed and
labeled connections. Link from the essay to `/technical/erd`,
`/technical/whiteboards/infrastructure`, `/technical/whiteboards/data-flows`,
and `/technical/whiteboards/architecture`;
append `?focus=SECTION_PATH` for a specific section.

Use long-form essays for Product overviews, features and user stories, and slide
decks for implementation and code reviews. All whiteboards share the same diagram
grammar, nested sections, cross-section connections and current-record contract.

Ways of Working uses native process decks under Overview: Version Control
Strategy, Reviewing Work and Releasing Work, plus a Definition of Done overview
essay with fixed Features, Tasks and Bugs workflow essays beneath it.
See [format](format.md#ways-of-working). Use role `ways-of-working` and normal
`apply-slide`/`deck overview` authoring. Curated exact evidence is optional;
process Items do not need implementation criterion links or changed-line coverage.

Every deck has a Deck -> Slide -> Item spine. A feature's single living
implementation deck explains the domain's current implementation. Update its
affected slides rather than creating one deck per change. A pull-request review
deck explains a transition and its reasoning. An onboarding deck teaches the
app without owning code. Requirements, prototypes, and design are not slides. Requests to describe
implemented features belong in actual Product story records (see
[stories.md](stories.md)); deck Items may reference those stories.

Every deck opens with an Essay: an authored report combining explanation, tables,
and visualizations. A Technical deck's overview is the detailed implementation
account that its slides make digestible through diagrams and explanation. Explain responsibilities, data models, execution
paths, invariants, failure handling, and tradeoffs with enough depth to work on
the implementation.
A slide tour or reading guide does not replace this technical account.
Every slide has a short bullet-summary Front and a visual
Back. Keep precise evidence on stable Back Items. Overview citations name a
slide and optionally an Item, so code, diffs, and stories are reached through
that slide. Reference every slide from the authored Overview. That coverage
check is separate from exact code coverage: a citation never covers an
otherwise unexplained code line. A generated directory is not authored coverage.
Use the installed CLI help and spec for the overview and Front authoring
commands and field limits. Publish a deck report with `change-saga deck overview
--deck DECK --file overview.json change.saga`, or `--review ID` for a review;
use `deck overview --deck DECK --check change.saga` to require authored coverage.
The JSON body uses `[label](annotation:ID)` citations and
`![diagram](slide:SLIDE_ID)` to reuse a same-deck visual. Each annotation is
`{"id":"ID","label":"label","slide":"SLIDE_ID","item":"ITEM_ID"}`; `item`
is optional. Only citations actually present in rendered report content earn
overview coverage, never unused definitions or example text in a code block.
Supply `slide.front` as a list of summary bullets in complete-slide requests.

Chapters, sections, and fragments carry longer design notes, overviews, and
walkthroughs. Use Markdown to orient and connect visual artifacts, not as the
default container. A substantial chapter should lead with a diagram,
interactive walkthrough, or concrete before/after example and state its
boundary, invariants, decisions, risks, compatibility concerns, and proof.

## Named whiteboards

Author each technical-design document with native groups, shapes, text,
annotations and connections. Layout, color, large overview text and callouts
should explain selected concepts. For data-model diagrams, a complete table or
column inventory is not required. Pin depicted data entities and recorded
associations to exact source revisions, including relationship IDs. Distinguish
conceptual flows from recorded relationships and use declared crow's-foot
cardinalities. Existing ERD frames are optional imports. Component and system inventory pins are not
supported whiteboard composition sources; use an element's `documentation` pin to inspect a Component or System.

Use `change-saga whiteboard publish --id ID --name TITLE --from board.json PATH`
for the complete current document. Source adoption requires explicit reassessment;
Git owns earlier board content. Use `whiteboard describe --id ID PATH` (an
outline; drill in with `--level ID` or `--inside PATH`, and add `--format json`
for structured output), `whiteboard get
--id ID [--focus PATH] PATH` and `whiteboard check --id ID PATH`
to inspect and validate it. `--id` always selects the document; `--focus` selects
an element inside it. There is no kind selector or `diagram` command alias.
A whiteboard has no `diagram edit` transaction; publish its complete current
source in place. Distinct instance paths identify repeated appearances. Opaque
imported SVGs remain whole diagrams; do not infer internal geometry or fabricate
slide Items for them.

Publication currently has no `--dry-run`, and `visual-qa` selects slides, not
whiteboards. Iterate complete publications in a scratch Saga, then inspect the
opening board and every `?focus=SECTION_PATH` in the reader in light and dark
mode. See [architecture](architecture.md#generate-validate-and-inspect) for the
generator, overflow-repair and fact-check workflow. `open` starts a managed
reader; `change-saga serve status SCRATCH_SAGA` finds it and `change-saga serve
stop SCRATCH_SAGA` stops it. Always supply the scratch path so unrelated readers
are left running.

Current documents live at `___whiteboards/<board-id>/current.json`;
each document has independent history and must satisfy the shared whiteboard
JSON contract. Read it at `/technical/whiteboards/<id>`. Use `data-model` for
the document shown by convention at `/technical/erd`; other names can explain
other designs without changing the supported source adapters. Existing feature
`___design` fragments are not automatically migrated.

Whiteboard elements own optional `evidence`, `criterion_links`, `record`, and
`documentation` metadata. Pin code here, not as a repository URL in the note:

```json
{
  "id": "resolver", "kind": "node", "shape": "rect", "label": "Resolver",
  "x": 80, "y": 100, "width": 260, "height": 120, "style": "normal",
  "evidence": [{"commit": "HEAD", "path": "internal/coderesolve/resolver.go",
                "start": 10, "end": 30, "note": "Resolves the saved bytes."}]
}
```

Use an actual verified path/range. `whiteboard publish --repo CHECKOUT` resolves
the commit-ish and authors the digest; if a digest is supplied, it must match.
The current document contains full exact references. `code` still means code-block
text. `criterion_links` uses the same `{id, criterion, story_revision, rationale}`
shape as complete-slide Items. `record` names a canonical same-Saga record.
`documentation` uses `{target, revision}` for a Component, System or data entity;
this inspection link does not transfer that definition's code ownership.
Inventory-format-2 `selections` and `documentation_view` carry over from Items
unchanged: an explicit path of exact definition pins, a stable evidence ID and
an exact selected code range with its own digest and note. The CLI verifies
saved hops, containment and selected bytes. Only eligible selections contribute
inherited coverage; stale, retired, conflicted or missing pins stay visible.
Changes to the containing evidence outside the subset still require semantic
reassessment. Inspect with `query inventory-selections --item ELEMENT_URN`.
Decorative elements cannot carry these semantic links.

Slide selectors, hotspots, slide/rank ownership and review decisions do not
carry over: the native element already supplies geometry, reading order and
annotation shape, and a whiteboard remains living documentation. Use native
annotations and notes for callouts rather than fabricating slide Items.

The viewer reuses the slide action strip and drawer for code, stories and
records. When referenced code changes, the element is stale in the reader,
`references`, `status`, health and `reconcile`, even when the comparison base
still matches. Reassess the explanation and code, get the complete source, then
publish the current board in place; Git retains the earlier content. A move of unchanged bytes follows ordinary code
reference remapping. Only current active boards contribute living
documented-code coverage. A review's own deck retains independent coverage.
`whiteboard check` warns about repository links in notes without blocking or
rewriting them. Keep the opening view legible; readers can pan and focus detail.

## Make the depth readable

These principles apply to the in-depth Back of every deck: implementation,
review, and onboarding. Keep the Front simple and high-level, like a flash
card: a few short bullets with the main idea and takeaway.

- Make group membership explicit. Use the slide API's groups, regions, and
  sections to separate responsibilities, system boundaries, or segments of a
  flow. In diagram source, use `group` elements with `section`, `boundary`, or
  `rect` shapes and nest related elements inside them. Combine labeled frames,
  spacing, and consistent color so readers can see what belongs together and
  what belongs in a different group. Color should reinforce labeled structure.
- Keep visual meaning consistent across the deck. Give recurring domains the
  same colors and styles on each slide; use a compact labeled key when helpful.
  Distinguish systems with named boundaries, suitable shapes and icons, and
  clear heading hierarchy. Readers should recognize the areas and their roles
  at a glance. Use the audience's product terms consistently in labels.
- Make flows explicit. Label arrows with what moves or happens, and show where
  they cross system boundaries. Separate materially different paths, such as
  success and failure or alternate branches of a decision. Show an intentional
  absence when it matters to the explanation, such as "no further action",
  so readers can distinguish a completed path from an omitted one.
- Distinguish relationship types, not just paths. A next-step arrow and a read
  from object storage must not look interchangeable. Use different line patterns,
  weights or arrow ends with explicit labels; distinguish element roles through
  shapes, icons and outlines while shared colors and groups retain relatedness.
  Follow the [shared visual vocabulary](visual-storytelling.md#distinguish-relationship-types-and-element-roles)
  throughout the deck rather than inventing a new key on each slide.
- Put useful text on the slide. Sentences, short paragraphs, and descriptions
  beside the elements they explain help readers understand responsibilities,
  behavior, reasons, and consequences. Text arranged within a slide's visual
  structure is easier to absorb than a large undifferentiated document block.
  Keep the explanation needed to understand the slide visible; use notes behind info buttons
  for supplemental depth.
- Aim for clarity and understanding of the system. Give readers enough detail
  to explain how the parts interact, what happens along the important paths,
  and why the design works this way. Organize detail with headings, sections,
  and readable text; split a crowded slide into connected slides when needed.
  Preserve the explanation when simplifying the layout.

## Storyboard before drawing

For each proposed slide, identify privately:

- the specific reviewer question, intent, and one-sentence takeaway;
- the minimum system model or meaningful surprise it explains;
- the relationship the picture must make visible;
- the visual form that truthfully encodes that relationship; and
- the nodes, edges, states, regions, transitions, examples, or callouts that
  will become evidence-bearing Items.

Choose the form from the relationship:

- system context for actors, external systems, and trust or ownership
  boundaries;
- architecture/composition for containment, dependencies, and responsibility;
- data flow for direction, transformations, storage, consumers, and retry or
  failure paths;
- sequence for participants, time, calls, responses, and exceptional returns;
- state machine for states, labeled events, guards, and terminal states;
- entity-relationship for entities, keys, ownership, and cardinality;
- decision flow for predicates, branches, joins, loops, and outcomes;
- matched before/after axes for a meaningful delta;
- failure path for trigger, propagation, containment, cleanup, recovery, and
  observable outcome; and
- evidence view for a concrete claim or risk and its tests or measurements.

`--intent` names the slide's rhetorical job and `--layout` its canvas
arrangement; neither supplies the diagram's meaning. A row of cards is valid
only when membership or matched comparison is the relationship. Boxes joined
only by reading order are an outline, not a diagram.

Author stable architecture, boundaries, data models, flows, and sequences as a
diagram source (below); the CLI renders it to SVG. Hand-author SVG only when a
composition needs what the source cannot express, and use self-contained HTML
when switching paths, stepping through states, changing an input, or comparing
behavior materially helps. Load no network dependencies, and make the default
state understandable without interaction.

## Author diagrams as source

A diagram source is an ordered list of explicitly positioned elements; the CLI
renders it to the slide's SVG. Pass it as `"diagram"` instead of `"asset"` in
an `apply-slide` request, for an implementation or a review deck alike. `change-saga spec --json` publishes its vocabulary
under `implementation_deck.diagram_source`; list icons with `change-saga
diagram icons`.

- Kinds: `node` (shape `service`, `datastore`, `decision`, `rect`, `ellipse`,
  `boundary`, `triangle`, `hexagon`, `parallelogram`, `document`, `cloud`,
  `actor`, `queue`, `circle`, `star`, or `entity`), `edge` (`from`/`to` nodes
  plus explicit `points` or `path`), `text`, `group`, `graphic`
  (allowlisted SVG drawing markup), `sticky`, `annotation` (below), and `code`
  (literal API or library usage examples).
- A `graphic` draws its own SVG: shapes, text and `textPath`; `defs`, `symbol`
  and `use`; linear and radial gradients, patterns, clip paths, masks and
  markers; and filters (blur, offset, drop shadow, flood, composite, blend,
  colour matrix, merge, morphology). Colours may be hex (3, 4, 6 or 8 digits),
  `rgb()`/`hsl()`, `currentColor`, a theme token such as `@diagram-blue-accent`
  (follows light and dark mode), or `url(#id)` naming a gradient or pattern.
  `id` values and `url(#id)`/`href="#id"` references stay inside the fragment;
  each element's IDs are renamed when rendered, so two graphics may reuse an id.
  Scripts, `style`, images, `foreignObject` and external references are refused.
- Use a `code` element when the reviewer needs to see how an API or library is
  invoked. Supply literal `code`, an optional `language` display label,
  `line_numbers`, and `highlight_lines` (unique 1-based line numbers). Keep the
  example focused and place it in explicit `x`, `y`, `width`, and `height` bounds.
  The default `code` style is 18px Go Mono. Indentation and blank lines are
  preserved, tabs use four-column stops, and overflow is refused; source never
  wraps, shrinks, or executes. The bounds are 16,000 characters and 100 lines.
  Select the element with an `example` Item and attach real exact evidence to
  that Item; a displayed snippet is not itself code coverage.

- Pick a shape for what a node is: `actor` for a person or external role,
  `queue` for a queue or stream, `document` for a file or report, `cloud` for
  an external or hosted system, `datastore` for storage. The shapes from
  `triangle` on center their icon, label, and detail inside the outline and
  default to `middle` alignment; a `circle` needs equal width and height. The
  description omits purely geometric shapes, so a label must say what the
  node is.
- Draw an ERD with `entity` nodes: the label names the table and `fields`
  lists its rows. An edge's `from_field`/`to_field` names the row it ends on;
  aim its points at that row's middle, `header + 28 * index + 14` below the
  entity's top, where `header` is the style's `font_size * 1.25 + 16` (43.5
  for `normal`):

  ```json
  {"id": "orders", "kind": "node", "shape": "entity", "label": "orders",
   "x": 600, "y": 480, "width": 320, "height": 128, "style": "normal",
   "fields": [{"name": "id", "type": "uuid", "key": "pk"},
              {"name": "customer_id", "type": "uuid", "key": "fk"},
              {"name": "total", "type": "numeric"}]},
  {"id": "places", "kind": "edge", "from": "orders", "to": "customers",
   "from_field": "customer_id", "to_field": "id", "style": "secondary",
   "tail": "zero-or-many", "head": "only-one",
   "points": [{"x": 600, "y": 565.5}, {"x": 360, "y": 537.5}]}
  ```

  `diagram describe` reads it as `fields: id uuid pk, customer_id uuid fk,
  total numeric` and `places: orders.customer_id -> customers.id
  tail=zero-or-many head=only-one`.
- `icon` names any bundled Lucide icon; search by what it depicts with
  `change-saga diagram icons --query storage`.
- Use named styles for edge families and node roles. An edge's `line` accepts
  `solid`, `dashed` or `dotted`; its style supplies `stroke` and `stroke_width`,
  and `head`/`tail` specify meaningful ends. A style's `dash` is a boolean;
  use the edge's `line` for the explicit pattern. Select supported `shape` and
  `icon` values for role differences. Styling clarifies the relationship; it
  does not establish whether that relationship exists.
- Every coordinate is explicit and local to the parent group. Nothing is laid
  out, resized, or rerouted for you: moving a node leaves its edges where they
  are, so update their `points` in the same batch.
- Element order is reading order. Put participants, then messages in time
  order, so the description reads in sequence.
- A group with `shape` `rect` or `boundary` draws a frame and parents its
  contents; use one for containers, lanes, trust boundaries, and `alt`/`loop`
  fragments, so moving the frame moves what it contains.
- Edges end in terminators: `head` and `tail` take `arrow`, `open`, `triangle`,
  `diamond`, `filled-diamond`, `circle`, `dot`, `bar`, or an ERD cardinality
  (`one`, `only-one`, `zero-or-one`, `many`, `one-or-many`, `zero-or-many`).
  For an ERD, draw `orders -> customers` with `"tail": "zero-or-many", "head":
  "only-one"` and put `N` and `1` in `tail_label`/`head_label` with their own
  boxes. Use `curve: "smooth"` for a flowing line through its points, `line:
  "dashed"` or `"dotted"` for optional or asynchronous flows, and a style with
  a thick `stroke_width` for an emphatic arrow; its head grows with it.
- An ordinary `edge` must name `node` IDs in `from` and `to`; it cannot end on
  a `group`, including a section. Use real endpoint nodes inside the boundary.
  Composed `connection` elements instead use instance paths to non-decorative
  elements with explicit bounds; do not confuse the two endpoint contracts.
- Edge labels need a `label_box`; a node whose shape is too small for its
  label may place it in a `label_box` outside the shape. `align` is `start`,
  `middle`, or `end`.
- Text that does not fit its box is refused, never shrunk: widen the box,
  wrap, or shorten the text.
- Name styles; define custom ones under `styles`. Graphics use `currentColor`
  for their style's stroke instead of hard-coded colors.
- A custom style is complete, not a partial override: supply `fill`, `stroke`,
  `ink`, `font_size` (8–200) and `stroke_width` (0–50). `dash` is an optional
  boolean, default false, not a dash-pattern string. For example:

  ```json
  "styles": {
    "browser": {
      "fill": "@diagram-blue-tint", "stroke": "@diagram-blue-accent",
      "ink": "@diagram-blue-ink", "font_size": 20, "stroke_width": 2,
      "dash": false
    }
  }
  ```
- Prefer colour tokens over hex in custom styles: `"fill": "@diagram-primary-fill"`
  or `"stroke": "@accent"` follows light and dark mode and a theme, while a
  hex colour stays fixed in both. `change-saga spec` lists the tokens under
  `theme` (and `diagram.color_tokens`).
- Text uses the bundled Go font, not arbitrary system glyphs. ASCII labels are
  a safe starting point; the font also supports some non-ASCII text, but not all
  Unicode. In particular, `✓` (U+2713) and `▷` (U+25B7) are rejected. Use words
  or a bundled Lucide `icon` discovered with `diagram icons`; use an edge
  terminator for an arrowhead. The missing-glyph error names the character and
  code point. There is currently no CLI character-set listing; validate chosen
  symbols in the scratch publication before using them throughout the board.
- Mark lifelines and chrome `decorative`, and a title unless it carries a
  `note` (a decorative element is hidden from readers, so it cannot). Everything else is semantic,
  appears in the description, and needs a `description` when its label does
  not stand alone. A semantic element cannot sit in a decorative group.
- Give every Item an `element` selector naming a semantic element ID.
- Board elements annotate a drawing. A group with shape `section` is a tinted
  frame with its label in a title tab; nest sections for sub-areas. A
  `sticky` is a coloured square of wrapped text. An `annotation` is a
  `bubble` (its pointer reaches `target`, an element-local point, or else the
  box of the element it is `about`), a numbered `pin` (`width` is its
  diameter), a translucent `highlight`, or a `bracket` whose point faces
  `side`; a highlight or bracket label needs a `label_box`. Set `about` to the
  element a sticky or annotation explains, so `diagram describe` lists it as a
  note about that element. `color` picks from yellow, pink, blue, green,
  purple, and gray. A sticky or bubble is visible commentary; a surprise still
  belongs in a callout Item.

  ```json
  {"id": "ingest", "kind": "group", "shape": "section", "label": "Ingest", "color": "blue",
   "x": 60, "y": 100, "width": 560, "height": 360, "style": "normal"},
  {"id": "why", "kind": "sticky", "label": "Writes are keyed by batch, so a retry overwrites itself.",
   "about": "store", "x": 840, "y": 420, "width": 200, "height": 200, "style": "normal"},
  {"id": "hot", "kind": "annotation", "shape": "bubble", "label": "Hot path", "about": "store",
   "x": 1080, "y": 300, "width": 180, "height": 90, "style": "normal"},
  {"id": "first", "kind": "annotation", "shape": "pin", "label": "1", "about": "queue",
   "x": 272, "y": 152, "width": 32, "style": "normal"}
  ```
- Any semantic element may carry an optional `note`: useful detail beyond the
  visible label and description. Readers hover, focus, or tap its small info
  control at the element's bottom-left. The control fades in on node hover or
  keyboard focus; touch readers see it directly. Node hover reveals the icon
  without opening detail. `diagram describe` also prints the note. Explain responsibility,
  protocol, constraints, failure behavior, rationale, or an example the visible
  text does not already explain. Do not repeat or paraphrase the cell's text,
  and do not add a note to every element just for consistency. Omit it when
  there is no additional grounded information. Keep the explanation needed to
  understand the system visible on the detailed slide.
  Keep notes to a few sentences (at most 1,000 characters) of Markdown limited
  to bold, italics, inline code, lists, and http, https, or mailto links; raw
  HTML, headings, images, tables, and code blocks are refused. Surprises remain
  callout Items with their own always-visible warning controls and exact evidence.
- A diagram may unfold in reading order with `"reveal": "fade"`: the
  reviewer fades its elements in, step by step, each time the slide is shown.
  Use it when order carries meaning, such as a request's path or a
  before-and-after, not as decoration. Elements enter in reading order
  unless they set an integer `step`; equal steps appear together, and no
  element appears before its group. Decorative chrome is present from the
  start. Thumbnails, exports, landmark links, and readers who prefer reduced
  motion see the finished drawing, so it must read completely without the
  animation. Turn it on with `{"op": "canvas", "set": {"reveal": "fade"}}` and
  let an edge enter with its target node:

  ```json
  {"id": "reply", "kind": "edge", "from": "api", "to": "client", "points": [{"x": 900, "y": 360}, {"x": 300, "y": 360}], "head": "arrow", "style": "secondary", "step": 3}
  ```

  `diagram describe` prints `Reveal: fade in N steps` and each element's
  `step=N`; check that order reads as intended.

Read a slide with `change-saga diagram describe --slide TARGET PATH`: the
takeaway, Items in reading order, and the diagram. A diagram with levels of
abstraction reads as an outline that opens at its first level and marks what
each concept hides; drill in with `--level ID` or `--inside PATH`, and choose
with `--view outline|full`. Use `diagram get` only for one element's exact
properties before editing it.

Revise a published diagram with `change-saga diagram edit --slide TARGET
--expected SNAPSHOT --request-id ID --from OPS.json <saga>`. Operations are
`add` (optionally `before` an ID), `update` (`set` fields; `null` removes one,
so `{"op": "update", "id": "miss", "set": {"note": null}}` clears a note),
`move` (`dx`, `dy`), `remove` (`cascade` for dependents), `style`, `align`,
`distribute`, `canvas`, and `scale` (`value` multiplies every length: canvas,
viewport, geometry, routes, fragments and the styles the diagram uses). The edit republishes through `apply-slide` with
the slide's Items, evidence, and criterion links unchanged, so stale evidence
or criteria still refuse it. Name a review slide by its URN or with
`--review ID`. Use `change-saga diagram get` for one element's
exact properties before editing it, and `change-saga diagram describe` to read
the slide; do not read or edit the stored source or SVG. Validation reports
every problem in a batch at once; fix them all before retrying. Run
`change-saga diagram check` before handoff to confirm every published SVG still
matches its source.

## Complete-slide publication

Discover `apply-slide` in the installed CLI before use; otherwise use the existing
focused slide, Item, relation, and evidence commands without inventing the
transaction.

When available, `apply-slide --from FILE|- [--review ID] [--repo PATH]
[--dry-run] [--json] <saga>` accepts one versioned, complete desired slide of
an implementation or review deck: the visual asset or diagram source, slide
metadata, and ordered semantic Items and selectors; an implementation slide's
Items also carry exact code evidence and pinned Item-level criterion links.
Create requires `expected_snapshot: "absent"`; update requires the exact snapshot from the preceding result or
`query slide`. Inspect current content and preserve independent edits in Git.
Resolve authored file conflicts with Git. Legacy competing heads stop
normalization without discarding content; inspect and combine them explicitly.
Complete-slide requests support create/update and store one current value.

A request supplies exactly one of `asset` or `diagram`; with a diagram,
`media_type` is `image/svg+xml` and may be omitted.

Each Item needs a resolving selector. An implementation Item also needs
focused line-range evidence whose digest matches the named commit and an exact
criterion link with its current story revision and rationale; a review Item
carries neither (see below). The transaction refuses whole-file evidence, broad
Deck/Slide criterion ownership, stale criteria, unsafe asset paths, and
selector-breaking replacements. Its atomic boundary is one slide; it does not
atomically include story edits, another slide, a Git commit, or external work.
Once a slide is transaction-managed, update its complete desired state through
`apply-slide`; older partial slide, Item, and evidence mutations refuse it.
`apply-slide --print-current SLIDE <saga>` prints the slide's complete current
request with `expected_snapshot` and a fresh `request_id`: edit the field that
changes and apply it, never rebuild the slide by hand (applied unchanged, it
publishes nothing; give the slide's target when its ID is shared by another
deck's slide). Stale evidence moves
with `repin --accept-proposed` without a request at all.
After a post-publication durability error, query the current snapshot before
retrying; the published record and its referenced asset must remain intact.

### Review deck slides

Use `slide.section` in an `apply-slide` request (or `add-slide --review ID
--section "Request flow"`) to label divisions in a review outline, just as in a
feature implementation deck. Consecutive slides with the same label share one
divider; a different label starts a new division. An empty label ends the run,
and repeating an earlier label later starts a fresh division in place. Sections
do not reorder slides or introduce extra slides; slide and Item links, review
decisions, and the deck Essay keep their existing destinations.

Author review slides the same way: set `"review": ID` instead of `"deck"` (or
pass `apply-slide --review ID`). A review Item carries no `evidence` or
`criterion_links`, and may set `record` to a Saga record to open beside the
change. Call out each surprise (see "Reviewer surprises" below) with a
`"kind": "callout"` Item whose `about` names the responsible element's Item
and whose `body` gives expectation, actual behavior, reason, and consequence;
reviewers open callout details from compact warning controls on the element, and
`review list` names them. A minimal review slide with a diagram source and
one surprise:

```json
{
  "version": 1, "operation": "create", "request_id": "pr-42-architecture",
  "review": "pr-42", "expected_snapshot": "absent",
  "slide": {
    "id": "architecture", "title": "Reads go through the cache", "rank": 10,
    "intent": "explain", "layout": "diagram",
    "takeaway": "Reads hit the cache first and fall through to the database on a miss.",
    "reading_order": ["cache", "database", "stale-reads"]
  },
  "diagram": {
    "version": 1, "width": 1280, "height": 720,
    "elements": [
      {"id": "title", "kind": "text", "label": "Reads go through the cache", "x": 60, "y": 28,
       "width": 800, "height": 48, "style": "title", "decorative": true},
      {"id": "cache", "kind": "node", "shape": "service", "label": "Read-through cache",
       "x": 120, "y": 240, "width": 300, "height": 110, "style": "primary"},
      {"id": "database", "kind": "node", "shape": "datastore", "label": "Database",
       "x": 760, "y": 240, "width": 280, "height": 120, "style": "normal"},
      {"id": "miss", "kind": "edge", "from": "cache", "to": "database", "head": "arrow",
       "points": [{"x": 420, "y": 295}, {"x": 760, "y": 295}], "label": "on a miss",
       "label_box": {"x": 520, "y": 255, "width": 140, "height": 28}, "style": "secondary",
       "note": "A miss reads the row and **writes it back** with a 60-second TTL; a database error reaches the caller and is not cached."}
    ]
  },
  "items": [
    {"id": "cache", "rank": 10, "kind": "node", "label": "Read-through cache",
     "description": "Why reads now go through the cache.",
     "selector": {"type": "element", "element_id": "cache"}},
    {"id": "database", "rank": 20, "kind": "node", "label": "Database",
     "description": "Reached only on a cache miss.",
     "selector": {"type": "element", "element_id": "database"}},
    {"id": "stale-reads", "rank": 30, "kind": "callout", "label": "Reads can be stale",
     "about": "cache",
     "body": "You would expect writes to invalidate the cache; entries expire after 60s instead, so a read can lag a write by up to a minute. Invalidation would couple every writer to the cache.",
     "description": "Why the cache expires entries instead of invalidating them.",
     "selector": {"type": "element", "element_id": "cache"}}
  ]
}
```

After publishing, cover each Item's code with `change-saga cover --target
ITEM-URN --path PATH --changed-lines` (cover a surprise's actual behavior,
such as the expiry setting, from its callout); that coverage stays attached across
later revisions and diagram edits. A callout's own evidence must include the
code that decides the behavior it states, where the outcome is determined,
not just code nearby: "a receiver given a release without X fails promotion"
cites the release validation that rejects such a release first, if one does,
even when another Item on the slide covers it. `review list --review ID`
marks a surprise with no code evidence.

Edge descriptions and notes make claims too, and carry no evidence of their
own. State only what the connected elements' Items show; a claim beyond them
("only a validated runtime reaches a receiver" when validation checks the
whole package) belongs on an Item that covers the code, or should be cut. A revision that drops a covered Item is
refused until its coverage is removed. Read review slides with `diagram
describe` or `query slide`, and check them with `diagram check` and
`visual-qa --review ID`.

## Compose semantic, reviewable visuals

One slide carries one intent, one takeaway of at most 180 characters, and one
bounded 16:9 composition. Aim for 1-7 primary semantic Items on a standard slide;
this is a focus guideline, not a reason to strip away explanatory structure.
Every non-decorative node, edge, region, transition, statement, risk, metric,
example, and callout belongs in `reading_order`, with a label, a semantic
description that stands without the picture, and an element or normalized
region selector.

Only Items own deck code evidence. Deck- and slide-level coverage is refused.
A callout may name another Item with `--about` and may own exact evidence for
its claim. Keep callout bodies at most 240 characters. Short explanatory
paragraphs belong beside the mechanisms they explain. If several competing
ideas or too many primary Items make the slide hard to read, split at a reviewer
question or choose a better composition; do not replace explanation with labels
or move the essential story into hover notes.

Show a concrete input, important intermediate state, output or side effect,
and a consequential edge or failure path where relevant. At 1280x720 and
1024x576, verify clipping, overlap, legibility, focus geometry, scan order,
and a useful narrow linear reading. A custom layout needs a rationale and does
not waive accessibility or evidence requirements.

### Reviewer surprises

After establishing the smallest useful system model, foreground behavior that
breaks a reasonable maintainer expectation: counterintuitive public behavior,
intentional convention changes, hidden coupling, displaced costs, ordering or
ownership constraints, tradeoffs, rejected alternatives, and important
failure or recovery behavior.

For each material surprise, show expectation, actual behavior, rationale, and
consequence together. Attach a callout Item to the responsible visual element
and give the actual behavior and consequence exact evidence from the code that
decides them; an element
`note` supplies optional depth; a surprise uses a callout Item so its warning
control remains visibly distinct. Ground the
contrast in source material or a plausible reviewer mental model. Do not
manufacture novelty; when none exists, teach system shape, risk boundaries,
and verification instead.

### Four visual audits

1. **Silhouette:** without text or color, topology still communicates
   containment, flow, sequence, state, entity structure, branching, or
   comparison.
2. **Relationship:** every relationship essential to the takeaway is encoded
   as an edge, boundary, lane, nesting, cardinality, axis, or transition.
3. **Understanding:** the visible diagram and text let a reader explain the
   system's groups, responsibilities, and interactions. When there is a
   surprise, they can name the highest-consequence deviation, its reason,
   and its tradeoff.
4. **Contact sheet:** recurring domains retain their colors, labels, and styles;
   repeated visual grammar represents the same underlying relationship.
   Unrelated slides have not collapsed into identical cards.

Run these before chasing coverage. Coverage cannot rescue a generic visual.

### Mechanical visual QA

Run `change-saga visual-qa` after authoring or revising slides. It renders raw
assets and the real reviewer at 1280x720 and 1024x576, then emits a contact
sheet and `visual-qa.json`. Use selectors to narrow to the requested feature,
deck, or slide. Keep output outside the Saga in either a new directory or an
existing directory bearing the visual-QA managed marker.

Treat missing/empty selectors, clipping, text overflow, and reviewer-surface
failures as mechanical defects. Overlap is a warning because it can be
intentional. The report explicitly leaves semantic arrow direction
`not_evaluated`; inspect relationship meaning yourself. A successful render
does not prove the diagram, evidence, or product claim is correct.

## Narrative fragments and landmarks

Create chapters, sections and fragments with their public commands or by editing
schema-conforming packages directly. `set-fragment-content` installs entrypoints
conveniently; direct edits may also update the entrypoint, assets and owning
metadata together. Preserve identities and selectors, validate, and inspect the
rendered result. See [direct editing and merging](raw-data.md).

Create landmarks for independently discussable headings, concepts, states,
controls, nodes, and edges, not decorative shapes or every sentence. Preserve
stable lowercase heading anchors. Give every meaningful visual landmark a
description that works without geometry, color, or position. SVG element
bounds become links automatically; use normalized hotspots or image regions
only where needed. Evidence attached to a landmark already reaches the owning
fragment's design relation; do not duplicate it at fragment scope.

Every concrete prose claim about implementation, behavior, an invariant, or a
data transition needs a focused footnote citation or deliberately
evidence-bearing heading. Make a footnote definition an exact-text landmark
and attach only substantiating code. Requirement provenance citations do not
replace implementation evidence.

## Evidence discipline

Code references are pinned to a commit and digest of the exact bytes. Pure
line movement may remap them; changed bytes make them stale. Repair or remove
stale evidence through commands or justified direct edits while retaining its
Git history and the actual evidence provenance.
`references --stale`, `reconcile`, `review list`, and `review refresh-coverage`
show each stale reference's proposed range (its start and end mapped through
the diff, widened over lines inserted inside) with the diff inside it and the
nearest hunk on each side. After reading it, `repin --accept-proposed --record
FILE [--reference N]` (or `--target URN`, `--review ID`) keeps the note and
owner and pins the proposal, also on `apply-slide` slides. A reference with
nothing proposed (deleted file, rewritten range, only braces or blank lines
left) is refused: re-cover it by hand.

- Attach code to the narrowest Item or landmark that actually explains it.
- Each reference note says both what changed and why this target owns it.
- Keep one file and coherent reason per record; split different reasons.
- Preserve deletions, migrations, generated files, snapshots, lockfiles, and
  vendored changes as explicit evidence rather than hiding them in broad
  ranges.
- Use changed-lines coverage only when every changed line in that file belongs
  to the same focused target. `cover --batch -` may plan several focused
  records atomically, and `--dry-run` previews supported mutations. Never widen
  a selector merely because a batch makes broad coverage convenient.
- Treat overlap as intentional only for distinct reviewer journeys. Repair an
  existing record with `replace-coverage`, not a duplicate.
- Use `query mappings --sort scrutiny` after coverage. Never hand-edit a
  record to make stale evidence pass.

A landmark target may be passed back as its returned URN or, where the command
accepts it, as `<fragment>#<landmark-id>`. Use returned targets rather than
deriving storage paths.

An Item may relate to a story or criterion with a pinned, self-scoped relation.
Prefer a criterion when the visual explains one obligation; use the story only
when it genuinely applies to every criterion. A slide's summary is derived
from Item relations; deck or slide links do not apply automatically to every Item.

## Claims and verification

Use `add-claim` for a falsifiable assertion such as an invariant,
compatibility promise, measured performance result, security property, or
test outcome. Claim evidence is separate from coverage. Append a result with
`verify-claim` only after performing its named method; record a reproducible
command where possible. Use `unverified` when it was not checked. Claims and
results are append-only.

## Handoff checks

When the user needs tests for a review, run `review test-plan --review ID
--json <saga>`. Every test case should verify a story's acceptance criteria;
automated cases also need exact `test_implementation` evidence naming their
test code. Those declared links let a change reach a story and then its tests,
even when the test file itself did not change. Missing links, unresolved code
and manual-only obligations remain gaps. Record a run command with actual run
results; never invent a historical run to fill a missing command.

Check every sentence before handing off a deck; no command reads the prose,
so `check`, `validate`, `diagram check`, and `visual-qa` all pass a deck
whose sentences are wrong. Give a fresh-context reader, ideally a sub-agent
that did not write the deck, each slide's `diagram describe`. It reads every
takeaway, Item description, callout body, edge description, and note against
the code that Item lists (`path:start-end` under each Item) and the code the
claim depends on: what runs before or after it, validation, and error paths.
It flags each sentence that is false, overstated ("each artifact" when one is
connected), or unverifiable from the code, and the author revises it with
`diagram edit` or `apply-slide`.

Read the deck in order without relying on author knowledge. Confirm its visual
forms and four audits, exact evidence, useful collapsed-file notes, current
code agreement, accessible semantics, and explicit uncertainty. Query until
no requested changed line is uncovered, no reference is stale, and each
overlap is defensible. Verify claims independently; complete coverage is not
verification. Remove scaffold content, run validation, and use the relevant
bounded queries before handoff.

## Existing inventory definitions: Components and Systems

Components and Systems remain available for existing inventory and pinned deck
evidence. They are not required parts of a Technical design. For a new design,
write the approach essay and the ERD, Infrastructure, Data flows and Architecture whiteboards;
do not build a Component/System catalog as a prerequisite.

When the requested work involves those existing records, start with
`query inventory` and reuse their identities. Components identify meaningful
logic/transformation with exact code; Systems pin Components and explain their
directed interactions with scoped evidence. Discover the JSON contract through
`spec --json` and command help. Update definitions with `add|revise --from` and
lifecycle with `set-state`, preserving stable identity and source provenance.

Use data entities for meaningful persisted/domain records and their evidenced
relationships; explain them together in one cohesive data-model whiteboard.
Existing ERD records can supply optional pinned imports, without requiring a
separate ERD document per section. A function, endpoint or table does not
automatically need a record.

For example, when an existing Component describes a job runner or service
gateway, slides may pin that definition while keeping their contextual
explanations and exact code.
Naming it in prose or drawing a matching box creates no declared link. Preserve
the simple Front summary; use Back, notes and linked definitions for depth.

Before handing off the requested documentation, inspect the selected inventory
records and `query inventory-uses --target URN`: do the Items and Systems that
rely on a shared definition actually reference it? Check `query slide` for
Item pins, exact evidence and criterion links. Report meaningful missing links
within the requested scope; do not fill an inventory quota, invent relationships,
or claim whole-codebase impact coverage from an unconnected set of decks.

An implementation Item may link a canonical definition with `--documentation`
and `--documentation-content-digest`, or the optional `documentation` field of an
`apply-slide` Item. Keep contextual labels and exact Item evidence: a System
link grants no coverage of that System's code. Read the saved revision before
explicitly repinning; never rewrite old review content or approve a slide as a
side effect. The drawer opens the explanation, its Components and exact code,
then returns to the same implementation slide. Use `query inventory` for
current heads, code and Component pin health, and selected-record history;
`query inventory-uses` for the Items and Systems that declare a definition; and
`query inventory-coverage` for code the inventory accounts for. `reconcile`
reports stale definition evidence, Item pins that are not current, and
definitions without implementation-deck use. Inventory is not part of generic
`references`/`repin`, feature audits or comparison layers; do not infer those
integrations.

Before inventory authoring, run the idempotent initialization command
`change-saga inventory adopt-format --format 2 <saga>`. Use the current schema
without a format-choice interview. Reads and ordinary slide authoring need no
inventory initialization.

Every current Component, System or data-entity definition states `intent`. Record a
design as `proposed` (with `baseline` naming the implemented content digest it
changes, or `none`) before code exists. Update current content to `implemented`
with `--delivery` at the commit whose code you verified; Git retains the proposal. Give each
reference a stable evidence `id`. Leave a relationship or interaction
`proposed` until its own evidence exists; nothing is promoted by implication.
To show only the relevant code of a documented entity, add `--selections`
naming the path of saved pins, the evidence ID and the subset range. Pin an
older content digest only with `--documentation-view` naming the saved Saga commit
that bound it. Intent and selections are never approval or proof of coverage.

### Registered prototypes on whiteboards

Use native `kind: "prototype"` with a same-Saga `source.target` prototype URN and
its exact definition digest in `source.revision`. Obtain both from
`query prototype`'s `data.prototype` (`target`, `content_digest`); do not use the
source package digest, commit, a URL, or a latest selector. Author a label,
summary and geometry (minimum 240 × 180; about 900 × 650 works well for an app).
Publish the complete board normally. Group transforms, connections, notes and
ordinary code/story controls still apply. Exported/slide diagrams show static
previews. The whiteboard automatically runs visible supported local HTML nodes
without selection, activation or a zoom threshold. Several can run at once; pan
and zoom preserve visible sessions. Navigate canvas routes input over live apps
without resetting them. Viewport exit unloads a frame and re-entry restarts it
automatically. Open prototype retains the full existing viewer and annotations. Never
repin a stale or missing source implicitly. See the
[whiteboard guide](../../../docs/whiteboards.md#interactive-prototype-nodes).

## Explicit levels of abstraction

Read [the installed authoring workflow](levels-of-abstraction.md) for complete
source plus the shared level/range/expansion/map operation array. It is bundled
with this skill and works without the source checkout.
Whiteboards use `whiteboard abstraction edit --expected-content-digest`; saved
slides use `diagram edit --expected`. Preserve observed digests, stable IDs,
geometry and exact pins. Dry run validates the final graph without writes;
stale digests fail unchanged. `whiteboard export --id ID [--level ID] --output
FILE.svg` selects one root anchor outside the Saga; omission uses initial/first.
The full source and its Items stay authored even when paint is outside that view.

No metadata means zero saved levels. One level still permits physical zoom.
The level follows zoom by default; Option/Alt + scroll, `[` / `]` or the gauge's
level marks change it by hand and turn Follow zoom off, so zooming then only
changes scale until the reader turns it back on (L). Levels are one continuous narrative:
keep landmarks in place, expand elements where they are, carry relationships
down and never reflow the whole board between levels (see the levels guide). Go to level is separate from
Focus section. Home, Fit and resize follow the documented camera contract.
Geometric parents do not gate child paint: author each incoming representation's
range. Imported appearances own local registries; a complete ordered map starts
at the frame's first active host level and clamps at its final child anchor.
Omitting/clearing a map freezes the source opening level. A frame gates its whole
appearance and endpoints limit connections. Legacy visibility/detail policies
are inactive in opted-in scopes, retained in source and reported by describe.

A successful schema check, scripted pointer event or earlier prototype does not
prove intuitive physical zoom, Safari pinch, discoverability to another agent,
or independent-Saga reconciliation. Preserve those limits and human wording.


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
