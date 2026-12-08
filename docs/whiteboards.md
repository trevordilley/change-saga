# Whiteboards for technical design

A Technical design explains how an application works through one approach essay
and four whiteboards. The essay is the starting point at `/technical`; supporting
pages expand decisions and link back into the relevant diagrams.

| Part | What it explains | Document / route |
| --- | --- | --- |
| General approach | Architecture, responsibilities, important decisions and tradeoffs, with links into the diagrams. | `/technical` |
| ERD | Entities and relationships with proper crow's-foot cardinality and optionality. | `data-model` · `/technical/erd` |
| Infrastructure | The actual layout of platforms, deployed services, resources, boundaries and connections. | `infrastructure` · `/technical/whiteboards/infrastructure` |
| Data flows | How data moves through the application, including key services, stores, transformations, inputs and outputs. | `data-flows` · `/technical/whiteboards/data-flows` |
| Architecture | How the codebase fits together: dependency direction, ownership, design patterns, state management and consequential technology choices. | `architecture` · `/technical/whiteboards/architecture` |

Systems and Components are no longer Technical design navigation areas. Existing
inventory definitions remain readable through saved evidence links. Authors can
use the shared diagram grammar to explain platforms and services directly.

Write the essay and optional supporting pages as Markdown:

```sh
change-saga overview set-technical-design --source approach.md change.saga
change-saga overview set-technical-design --page reliability \
  --title "Reliability decisions" --source reliability.md change.saga
```

The main essay lives in `___overview/technical-design.fragment`; supporting
pages live in `___overview/technical-design-<page>.fragment` and open at
`/technical/pages/<page>`. Later writes replace content while preserving fragment
identity; Git records the prose history. `--title` sets the title on creation.
Link with ordinary Markdown, for example:

```markdown
[Infrastructure](/technical/whiteboards/infrastructure)
[Retry path](/technical/whiteboards/data-flows?focus=delivery/retry)
```

For ERD relationships, use the renderer's `head` and `tail` markers:
`only-one`, `zero-or-one`, `one-or-many`, or `zero-or-many`, according to the
recorded relationship. The crow's foot goes at the many end; circles and bars
express optionality and required participation. An arrow or a text “N” does
not replace a crow's-foot marker. Infrastructure and data-flow connections use
directed arrows where direction matters, with labels explaining their meaning.

Each whiteboard is a cohesive spatial document with nested sections and room to
pan, zoom and inspect detail. All four use the shared diagram grammar and
independent current records with history in Git. They are authoring conventions, not new
inventory kinds or different JSON formats.

## Architecture: the context for implementation

Open with a codebase map a new maintainer can read at a glance. Show real
responsibility boundaries, dependency direction and the seams that keep changes
local. Then provide focused sections or linked supporting whiteboards for the
interesting mechanisms: dependency injection and composition, factories or
adapters, frontend state ownership, caching and invalidation, concurrency, or
mergeable persistence. Choose what the code actually does; a pattern name alone
is not an explanation or a quality score. Show the tradeoff and remaining
coupling as well as the intended benefit.

Keep one authoritative technology-stack essay, for example
`/technical/pages/technology-stack`, listing each choice, its responsibility,
why it is used, and its constraints. Link to it from the board and the approach.
Use supporting essays for detail; the main Architecture surface stays visual.
Feature implementation decks link to the relevant architecture section and
explain their local mechanism rather than repeating the application-wide map.
See the [architecture authoring guidance](../skills/change-saga/references/architecture.md)
for the question-led storyboard and evidence expectations.

## Named documents

A Saga can hold several independent whiteboards. Each has a document ID, title
and Git-backed history. All use the same shared diagram grammar and
whiteboard JSON contract; data models, infrastructure, data flows and architecture are
authoring subjects, not kinds. Use `change-saga whiteboard
publish|get|describe|check --id ID`. For example, publish separate documents:

```sh
change-saga whiteboard publish --id data-model \
  --name "Application data" --from data-model.json change.saga
change-saga whiteboard publish --id infrastructure \
  --name "Infrastructure" --from infrastructure.json change.saga
change-saga whiteboard publish --id data-flows \
  --name "Data flows" --from data-flows.json change.saga
```

The files contain complete diagram documents. Each board is stored under
`___whiteboards/<board-id>/current.json` and opens at
`/technical/whiteboards/<id>`. `--id` always names the document; `--focus PATH`
selects an element inside it. There is no kind selector or `diagram` command alias.
The existing Data model page at `/technical/erd` uses `data-model` by default.
Use `whiteboard list --json` to inspect effective roles and
`whiteboard assign-role --id ID --role erd --expect ID_OR_none` to assign an
existing board. Role assignment preserves its ID, content, history, and named
URLs. The sidebar contains ERD, Infrastructure, Data flows, and Architecture; other boards
remain discoverable from the Technical Design overview. See
[authoring operations](authoring-operations.md) for reassignment, rename,
archival, dry-run and concurrency checks.

The [data-model authoring guide](erd-whiteboard-guide.md) gives a worked example
of the shared grammar, current-record contract and viewer. Current source adapters resolve
exact ERD and data-entity pins and import ERD frames. Component and system inventory
pins are not supported, regardless of the subject or name of the whiteboard.
Existing feature `___design` fragments are not automatically migrated.

## First application: one data-model document

Use the `data-model` document for **one cohesive explanation of the data model**,
expressed on a large, zoomable whiteboard.
It explains the system data model through selected entities, relationships,
meaningful sections, narrative, annotations and evidence. It is one cohesive
explanation with room to spread out. Its size is determined by what makes the model readable,
not by a slide, one screen, or a fixed SVG viewport.

This supersedes the earlier framing of a board as a catalog of independent ERD
documents. Diagrams within diagrams are a composition technique. They do not
require the author or reader to maintain a collection of separate documents.
New content can be authored directly in the whiteboard, with sections containing
entities and connections crossing section boundaries. A section is part of the
same document, not another inventory record.

The whiteboard is the comprehensive explanatory document, not an exhaustive
schema inventory. Choose the concepts and relationships that help a human
understand the system. It need not depict every table, column or recorded edge.
What it does depict must have evidence; omission is preferable to an invented
association. Original drawings need not remain on the canvas. Historical source
records can retain detail without turning the board into their catalog.

Existing ERDs are useful migration material. Their artwork, explanations, exact
revisions and source bindings can be reused internally. That compatibility does
not define the document's outline or oblige the reader to navigate the old ERD
list. Historical records remain readable; the data-model page presents the
cohesive document.

DayLight motivates the change: its many focused drawings describe one larger
model. A good result carries their richness forward while making the connections
between capture, delivery, search, identity and authority explicit. Placing the
old drawings beside one another is only an intermediate migration step.

## Reading at different scales

Apply the shared [visual storytelling guidance](../skills/change-saga/references/visual-storytelling.md)
before laying out the board. Begin with the questions a reader needs answered,
then use named, colored ownership regions, a concrete journey across them, and
focused detail. Calibrate one representative region in the viewer before
extending the board. Color, sectionality and visible explanations should make
where things fit apparent without opening every inspector.

The opening view explains the overall model with legible titles, summaries,
callouts and meaningful relationships. It gives readers a direction and context.
It does not need to show every part of the document at once. Fit-to-board is an
optional map for orientation, not the required reading scale.

Readers pan or zoom into a section, follow a relationship into another section,
and inspect entities or fields as needed. Local explanations and code evidence
remain available at detail. Dense field lists should not obscure the high-level
data model. An outline navigates places within this one document; it is not a
catalog of source documents. The whiteboard fills the space beside the sidebar,
with a floating title and expandable description.

## Shared composition grammar

Reuse the existing
[diagram source](../skills/change-saga/references/diagrams.md#author-diagrams-as-source)
and renderer: styles, icons, entities, text, groups, annotations, callouts, notes,
code blocks and connectors. The AI authors the layout, typography and reading
order. The viewer starts read-only.

- Ordinary **groups**, including `shape: "section"`, organize related content.
  Groups can nest and contribute local coordinates without creating new records.
- **Entities and relationships** can be authored directly in the document and
  pinned to their recorded definitions. Child ERD documents are optional.
- A **frame** can reuse exact existing ERD artwork or structured source where
  helpful. Its child coordinates scale into the authored region. Frames can nest.
- A **connection** can cross any section boundary and address a particular
  appearance by path. Its semantic endpoints remain intact when the displayed
  connector is simplified at overview scale.

Use the visual language of the existing implementation diagrams: colored
section headers, document and database shapes where their meanings fit, a few
clear concepts, short explanations, callouts and deliberately labeled links.
Color should distinguish responsibilities or outcomes, not decorate an otherwise
dense table grid. Give the story generous space and large overview text. Keep
selected field detail local and optional. Author straightforward connector routes
with optional bends.
Avoid an elaborate automatic layout or routing engine. Shared slide presentation
capabilities apply where their semantics fit; ERDs do not need fabricated slide
Items or fragment-owned evidence records.

## Interactive prototype nodes

A native `prototype` element references an existing registered Saga prototype.
Use `query prototype --saga change.saga --prototype ID` and copy
`data.prototype.target` and `data.prototype.content_digest` into `source.target`
and `source.revision`. This is the definition's authored-content digest, not
its HTML package digest or repository commit. Publication never chooses a newer source.

```json
{
  "id": "checkout-preview", "kind": "prototype", "label": "Checkout",
  "summary": "Try the saved checkout flow.",
  "x": 200, "y": 300, "width": 900, "height": 650, "style": "primary",
  "source": {
    "target": "urn:change-saga:shop:prototype:checkout",
    "revision": "sha256:<64 lowercase hex from data.prototype.content_digest>"
  }
}
```

Place it in the complete document's `elements` array and publish normally.
Prototype nodes support group coordinates, connections, notes and ordinary
code/story metadata. Minimum geometry is 240 × 180; use about 900 × 650 for a
usable app viewport, and large title styles for an overview. `source` takes no
internal element or relationship selector. The title and summary form a cheap
static preview, including in exported SVG and slide diagrams.

Supported local HTML prototypes run automatically when their nodes enter the
visible viewport, including the board's opening overview. No selection,
activation click or zoom threshold is required. Several visible nodes can run
at once. Ordinary pan, zoom and optional section focus keep the same frame and
app state while the node stays visible; only its canvas bounds change.

Use the toolbar's **Navigate canvas** toggle to pan or scroll over interactive
frames. It temporarily routes pointer and keyboard input to the board while
keeping the apps running. Toggle it off to interact again. Tab past an app
reaches its Navigate canvas button; Escape on a prototype control or the canvas
also returns focus to canvas navigation. Keys inside a sandbox belong to that prototype.
Automatic loading never moves keyboard focus into an app.

Nodes outside the viewport unload their frames and cancel pending loads.
Returning starts them automatically with a fresh session. Leaving the page
cleans up all frames and pending requests. Missing or invalid saved resources
show an error instead of loading a replacement.

**Open prototype** opens the existing full prototype page in a new tab, selecting
the same exact content digest and retaining its story/criterion annotations.
Repository-backed and Saga-packaged HTML reuse the existing `allow-scripts`
sandbox and contained `/p/` resource routes. External and embedded providers
keep their supported link-out behavior; they receive no new iframe permissions.

Stale and retired references remain disclosed. A saved definition is recovered
from real Git history when available, and its exact repository commit or
retained HTML package is used. Missing definitions, packages or commits never
fall back to current content. Commit the original prototype content before
changing it if a whiteboard must keep playing that saved version. `whiteboard
check` reports unresolved pins; the reader keeps the surrounding board usable.
Try the [working counter example](../examples/whiteboard-prototypes/README.md).

Existing boards require no migration. Older readers reject the new element
kind; upgrade them before reading boards containing prototype nodes.

## Relationships and evidence

Every meaningful line should explain how its endpoints relate. Distinguish a
recorded data relationship from transport, derivation, authorization context or
a repeated appearance of the same entity. Neither proximity nor a drawn line
creates a foreign key. Cross-section connections need the same source diligence
as connections inside a section. Use the shared crow’s-foot markers for declared
association cardinality at both ends, including optionality. Preserve explicit
unknown cardinalities instead of guessing. Directional transport and production
connections keep their distinct semantics.

Pin depicted entities and recorded relationships to exact definitions. A
relationship reference includes its owning entity revision and relationship ID.
Pin arbitrary implementation code directly on the native element using its
optional `evidence` array (`commit`, `path`, optional inclusive `start`/`end`,
`note`). `whiteboard publish --repo CHECKOUT` resolves the commit and authors the
digest. Elements also carry optional `criterion_links`, `record` and exact
Component/System/data-entity `documentation` pins, with the same shapes as slide
Item metadata. The `code` field remains literal code-block text.

Use pinned evidence instead of repository URLs in the info note. `whiteboard
check` reports these URLs as warnings without blocking or rewriting them. When
referenced code changes, the element reads stale in the reader and status and
counts against health. Reassess the element and replace its current content and explicit pins.
Git retains the earlier explanation. Current
active board evidence joins `references`, `reconcile`, and living documented-code
coverage. Review decks retain their own independent coverage.
Overview explanations also identify their sources. A reader should be able to
inspect the meaning and evidence without leaving the model's spatial context.
Hover and keyboard focus use the implementation slides’ annotation action strip,
with the same note, documentation, code and story controls. Resolve those actions
from actual references: an entity does not acquire story ownership merely because
it appears near another element, and a slide Item’s links retain that provenance.
Repeated appearances remain allowed and have distinct instance paths while
sharing the same underlying source identity.

Publishing atomically replaces the selected whiteboard current document.
Adopting changed source content is an explicit pin edit after reassessment.
Historical boards and ERDs are read at real Git commits; no pin silently follows
a current replacement. No holder semantics
or inventory kinds are changed.

## Inspection and viewer behavior

`whiteboard describe --id data-model` provides meaningful structured inspection of the
whole model, a section, entity, connection or imported region, including source references:

```sh
change-saga whiteboard describe --id data-model change.saga
change-saga whiteboard describe --id data-model --focus cloud/identity change.saga
change-saga whiteboard describe --id data-model --focus cloud/identity/organization change.saga
```

Pan, zoom, fit and focus keep readers in the same document. Focus URLs and browser
history restore a place in it. Offscreen content may stop drawing and detail can
be deferred, but restoration, keyboard access and source inspection must remain
predictable. Visible explanations must not disappear merely to improve a score.

An existing SVG can be reused as a whole drawing. Internal targeting and
structured inspection depend on actual structured source or explicit bindings
with known geometry. Do not infer fields, relationships or evidence from pixels.
Expose those limits honestly while retaining whole-region connections and the
source directory where available.

## Acceptance

A representative native document must work without creating child ERD records:
multiple sections, pinned entities, cross-section connections, overview narrative,
field detail and source inspection all belong to the same whiteboard revision.
The migrated DayLight document must preserve the existing model's richness and
connect its meaningful parts rather than presenting a gallery of thumbnails.

Review the opening, regional and detailed views in a real browser. Can a reader
explain the system model, follow the relationships between sections, choose the
detail they need, and trace it to code? Does navigation stay within one document?
Those are the product tests for the first application. Infrastructure and system
design should use the same principle: one cohesive document for each design,
with space to explain its boundaries, relationships and evidence.
