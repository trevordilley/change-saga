# Author Levels of abstraction

Use this guide for named levels, diagram visibility ranges, summary-to-detail
replacement, frame maps and selected-level SVG export. It is installed with the
skill; no Change Saga source checkout or repository example directory is needed.
Use the current executable's help and `spec --json` for the complete contract.

## Design for depth

Each deeper level must show a **new picture**: the inside of what the reader
is looking at, drawn as its own workflow, structure or system with new shapes
and connections. Stepping to a deeper level should feel like opening the thing,
not reading more about it.

**Know how readers move between levels**

A board opens at its opening level with **Follow zoom** on: the level follows
the camera, so zooming toward an element passes its level's zoom anchor and
reveals what is inside it, and Go to level moves the camera to that anchor.

Readers can also change the level by hand with Option/Alt + scroll, `[` / `]`
or the gauge's level marks. The whole visible area then changes level at once
and Follow zoom turns off, so zooming only changes scale until they turn it
back on (L or the gauge button). Home returns to the opening level.

Design for both: drawn as nested detail, a board rewards zooming into one
area; and every level must still make sense from wherever the reader is
looking when they change it by hand, including the opening view.

**Keep one narrative across levels**

Levels are not separate diagrams. They are one story told at different depths,
and a reader moving down the ladder must never lose their place: at every level
they should be able to say where each element came from and how it relates to
what they saw a moment ago.

- **Persist what persists.** An element present at several levels keeps its
  position, name, shape and colour. Readers navigate by these landmarks.
- **Expand in place.** An element that opens up is replaced in its own region
  by its parts (`expands`), so the parts appear where the reader was already
  looking. Keep the parent's frame and name visible around its parts.
- **Carry relationships down.** A connection between A and B at one level should
  reappear at the next between A and B, or between the specific parts of A and B
  that realise it. Do not silently drop, reverse or redirect a relationship.
- **Echo the parent.** Parts share their parent's colour family, and their names
  should read as pieces of it, so the lineage is visible without a legend.
- **Move things locally, not globally.** Rearranging parts inside the element
  being expanded is fine. Reflowing the whole board between levels, moving
  unrelated elements or swapping sides breaks comprehension even when every
  individual level is correct.
- **Split rather than reshuffle.** If a deeper level genuinely needs a different
  arrangement, it is a different picture: give it its own board or frame and
  link to it from the element it details, instead of rearranging this one.

**Decide what each level shows**

- **A level adds structure, not text.** If the only thing a deeper level would
  add is words about an element above it, those words belong to that element:
  in its label, its `description` (shown on hover) or its `note` (a callout).
  Do not create a level for it.
- **Only expand what has an inside.** An element expands when it is made of
  parts, steps or actors worth drawing. Elements with nothing to open stay as
  they are; not every element needs a deeper level.
- **Draw the inside as its own diagram.** Steps of a process become a flow of
  boxes and arrows; parts of a system become boxes and their relationships;
  states become a state graph. Use the same vocabulary you would use for a
  standalone diagram of that thing.
- **Keep each level's text short.** A level carries names on shapes and labels
  on arrows. Move explanations at any level into notes or descriptions.
- **Stop when there is no new structure.** A board with three honest levels is
  better than five where the last two only reveal text.

**Lay it out so both ways reveal it in place**

- **Nest each level inside what it explains** and mark the replacement with
  `expands`. The parts should fill the parent's region, so the reader finds
  them wherever they zoom within it, not in one corner; a reader switching
  levels sees each summary give way to its parts in the same place.
- **Keep each level legible where it will be read.** Readers may change levels
  by hand from the opening view, so a level should at least show its structure there.
  Detail drawn small inside its parent reads once the reader zooms to it,
  which suits boards with many areas; a board with few areas can draw deeper
  levels at sizes legible from the opening view and let them redraw their
  parent's region rather than shrink into it.
- **Author top-down and start big.** Draw the overview at about 64× ordinary
  sizes, such as font 1280 and stroke 128 (ordinary is font 20, stroke 2), on a
  canvas around 100,000 units. That leaves room for six more levels at 2× or
  three at 4×. Unused headroom only leaves the deepest level a little larger.
- **Halve sizes per 2× step.** A level with zoom twice its parent's draws its
  shapes, text and strokes at half the parent's sizes. Give each level its own
  named styles.
- **Open on a sparse overview.** Set `initial_level` to the first level. The
  overview must read with the whole board on screen, so it holds only a
  handful of large elements.
- **Step 2–4× between levels.** Smaller steps barely change what is legible;
  larger ones make the reader zoom a long way between reveals.
- **Out of room? Scale up.** `{"op":"scale","value":4}` multiplies every length
  on the board (canvas, viewport, geometry, routes, fragments and styles) and
  keeps level zooms, so each level still opens on the same content. Apply it
  with `whiteboard abstraction` before adding the deeper level.
- **Stay within the precision limit.** Keep each level's camera width at least
  the canvas extent ÷ 10,000. Browsers cannot place content precisely deeper
  than that, so panning jitters; `whiteboard check` warns, and a board that
  needs more depth should be split.
- **Give prototypes a viewport width.** An embedded HTML prototype lays out at
  its box's board width unless `viewport_width` says otherwise, so on a board
  drawn at large sizes set it to the device you designed for (390 for a phone,
  1280 for a desktop). The page then lays out normally and scales to its box.
  `scale` fills it in for prototypes that had none.
- **Keep entities at concrete levels.** Entity field rows have a fixed height
  that does not grow with the font, so large entities show undersized rows.

**Check before publishing:** zoom into each expanded element, then press Home
and step through every level by hand with `]` from the opening view. At
each step, ask whether a newcomer could point to where every new element came
from and which earlier relationship every arrow continues. If landmarks moved,
relationships vanished or the whole layout jumped, fix it before publishing. If what appears is mostly
text, move it into a note or description, and either draw the element's real
inside or leave it unexpanded. If a level makes no sense when switched in
place, because its parts are scattered away from what they explain, re-nest it.

## Publish a complete example

Work in the user's authorized project with an existing `change.saga`. If it has
none, follow `change-saga init --help` first and use the actual repository identity.
Choose a board ID that will not replace another authored board accidentally.
Save the following complete source as `checkout.json` in your working directory:

```json
{
  "version": 1,
  "width": 1000,
  "height": 700,
  "abstraction": {
    "version": 1,
    "initial_level": "overview",
    "levels": [
      {"id":"overview","name":"Overview","zoom":1},
      {"id":"detail","name":"Detail","zoom":2}
    ]
  },
  "elements": [
    {"id":"summary","kind":"node","shape":"rect","label":"Checkout","x":100,"y":80,"width":600,"height":320,"style":"normal","abstraction":{"through":"overview"}},
    {"id":"contents","kind":"node","shape":"entity","label":"Checkout records","x":100,"y":80,"width":600,"height":320,"style":"normal","fields":[{"name":"id","type":"uuid"},{"name":"status","type":"text"}],"abstraction":{"from":"detail","expands":"summary"}},
    {"id":"identity","kind":"node","shape":"rect","label":"Identity persists","x":100,"y":480,"width":280,"height":100,"style":"normal"},
    {"id":"detail-link","kind":"edge","from":"identity","to":"contents","x":0,"y":0,"points":[{"x":240,"y":480},{"x":240,"y":400}],"head":"arrow","style":"secondary","abstraction":{"from":"detail"}}
  ]
}
```

Publish and inspect it:

```sh
change-saga whiteboard publish --id checkout --name Checkout --from checkout.json change.saga
change-saga whiteboard describe --id checkout --format json change.saga
change-saga whiteboard check --id checkout --json change.saga
```

Overview shows Checkout; Detail replaces it with Checkout records in the same
world region. Identity spans both levels. The detail-only connection also needs
both visible endpoints. `expands` identifies the replaced summary; geometric
parenting alone never changes visibility. Author the incoming representation's
range explicitly. Reads and inspection never author an inferred hierarchy.

## Edit with one shared operation array

Save this as `edit.json`:

```json
[
  {"op":"level-add","id":"code","set":{"name":"Code","zoom":8}},
  {"op":"level-rename","id":"detail","set":{"name":"Service detail"}},
  {"op":"level-move","id":"detail","before":"code","set":{"zoom":4}},
  {"op":"range-set","id":"summary","set":{"through":"overview"}},
  {"op":"range-set","id":"contents","set":{"from":"detail"}},
  {"op":"expand-set","id":"contents","set":{"expands":"summary"}},
  {"op":"level-remove","id":"code"}
]
```

Obtain a fresh `content_digest` from describe. With `jq` available:

```sh
change-saga whiteboard describe --id checkout --format json change.saga > checkout-description.json
observed_digest=$(jq -r .content_digest checkout-description.json)
change-saga whiteboard abstraction edit --id checkout --expected-content-digest "$observed_digest" --from edit.json --dry-run --json change.saga
change-saga whiteboard abstraction edit --id checkout --expected-content-digest "$observed_digest" --from edit.json --json change.saga
change-saga whiteboard describe --id checkout --format json change.saga
```

Without `jq`, read the digest from describe JSON and pass that exact value.
Dry run validates the complete final graph without writing. The real edit keeps
`overview` and `detail` stable, renames Detail to Service detail, changes its
anchor to 4 and removes the temporary unreferenced Code level. Reusing the old
digest after the real edit must fail without changes: inspect again before editing.

The same array works through saved-slide editing:

```sh
change-saga diagram edit --slide SLIDE --expected SNAPSHOT --request-id REQUEST --from edit.json --repo SOURCE_REPO --json change.saga
```

Substitute an actual saved slide with matching element/level IDs, its observed
snapshot, a fresh request ID and its source checkout. This command needs an
existing slide; it does not create one. Complete-source slide/board authoring and
schema-aware direct edits remain supported.

## Read a board progressively

`whiteboard describe` reads a board as an outline: one entry per concept, with
its representations across levels merged, nested under what contains it, and
relationships listed where both ends meet. Read it the way a person zooms:

```sh
change-saga whiteboard describe --id checkout change.saga                     # opening level + counts per level
change-saga whiteboard describe --id checkout --level detail change.saga      # one level
change-saga whiteboard describe --id checkout --inside summary change.saga    # one element's whole inside
change-saga whiteboard describe --id checkout --view outline --format json change.saga
```

`diagram describe --slide TARGET` reads a slide's diagram the same way when it
has levels, after the slide's Items, and takes the same `--level`, `--inside`
and `--view outline|full` flags.

Start with the default, then drill into the levels or elements the task needs.
Each concept the current read hides inside another is counted on that concept
(`▸ N more inside at LEVELS: --inside PATH`), and the `Next:` line names the
next level and an example drill-in.
This is far cheaper than the SVG or `--view full` (the JSON default, which lists
every representation with geometry); use those only when you need exact
coordinates or edit the source.

## Inspect and export

```sh
change-saga whiteboard export --id checkout --level detail --output checkout-detail.svg change.saga
change-saga whiteboard export --id checkout --output checkout-initial.svg change.saga
```

Use an external destination outside the Saga. Detail shows records and their
connection; the default uses authored initial/first, not the last browser camera.
Identity remains in both. Export resolves exact source pins and replaces only the
external file atomically. Unknown levels leave an existing destination unchanged.
Saved slide/ERD source, Items, evidence and bindings remain complete even when
some paint is omitted at the selected anchor. Prototypes are static previews in SVG.

## Preserve identity, ranges and source ownership

There are 1–32 levels in an opted-in registry, with stable IDs, nonblank names and
strictly increasing positive zoom anchors. Anchors use `q = R / W`: `R` is the
authored viewport width, or document width when no viewport is authored; `W` is
the camera world width. Doubling an anchor halves the visible world width. Use
these document-relative anchors rather than a viewport-dependent pixel scale.
No metadata means zero saved levels;
reads do not inject it. One named level still permits geometric zoom without
changing presentation. Add a sole level with:

```json
[{"op":"level-add","id":"only","set":{"name":"One level","zoom":1}}]
```

Omitting an element's range spans its owning registry. `from`/`through` are
inclusive. Connections intersect their own range with both endpoints' effective
membership. Use `range-set`/`range-clear`, `expand-set`/`expand-clear` and
`level-map-set`/`level-map-clear` in the same final-valid batch. Clearing one field
never clears the others. Level removal never cascades: repair all references
first in the same batch. Removing the last level is refused; explicit opt-out
and initial-level selection are complete-source edits. Renaming changes display
text, not IDs/order/geometry/ranges/pins. Preserve human wording and exact evidence.

`level-move` without `before` moves the level to the end, even when `set` only
changes its zoom. To keep a middle level in place, supply `before` with its next
level's stable ID. Review ranges after any intentional reorder.
`range-set` replaces both bounds: an omitted `from` or `through` becomes
unbounded. To adjust one bound while retaining the other, include both values.
The focused whiteboard command accepts only level/range/expansion/map operations;
use complete-source publication for geometry, source or element changes. General
saved-slide `diagram edit` retains its wider operation vocabulary.

Each imported frame appearance owns a local registry and canonical instance path.
Use a real registered source target plus its exact content digest; do not invent
pins or silently follow current content. A complete ordered frame map names every
local level, starts at the frame's first active host level and clamps at its last
child anchor. For a source with local `overview`/`detail` and host
`landscape`/`systems`/`services`/`internals`:

```json
[{"op":"level-map-set","id":"source-frame","set":{"level_map":{"overview":"systems","detail":"services"}}}]
```

This requires that actual pinned source/frame and host registry; it is not part
of the self-contained example above. The summary ends at Landscape and the
same-region frame starts at Systems. Child Detail remains through Internals.
No map, or clearing the map, freezes the child's authored initial/first level.
Different placements of the same exact source can map independently. A frame
visibility gate affects its complete appearance, while ordinary geometric
ancestry does not implicitly gate child paint. Validation checks adjacency,
ordering, references, endpoint overlap and bounded world regions.

In adopted appearances, detailed authored fields stay visible and overview-only
paint is suppressed. Legacy visibility/detail/summary policies remain saved and
are reported as inactive by describe; do not delete them or synthesize evidence.
Root static anchors between mapped child anchors use the shared discrete
projection, with incoming winning ties; interactive travel can fade continuously.

## Explain the reader correctly

Physical camera zoom is separate from semantic depth. Home uses the exact
initial anchor and opening center, Fit fits complete bounds, and resize preserves
world center and width. Physical zoom continues within supported camera limits
on ordinary, one-level and multi-level boards, including at semantic endpoints.
The small abstract-to-concrete gauge stays faint until hovered, focused or in
use. It marks every level; hovering a mark names it and clicking goes to that
level. By default the level follows zoom, and Go to level moves the camera to
the level's anchor. Option/Alt + scroll, `[` / `]` or a mark change the level by
hand and turn Follow zoom off, so zooming then only changes scale; L or the
Follow zoom button turns it back on, and Home returns to the opening level. Go to level is separate from
Focus section and preserves camera center/focus. Hovering an element no longer
shows its level membership; `whiteboard describe` reports levels instead.
Hover/focus/touch inspection shows named membership on plain and nested instances
without requiring evidence metadata. An active embedded app owns input over its
surface; Navigate canvas transfers that surface to board navigation.

Validate and render affected levels after authoring or merging. Structural validity
does not resolve conflicting architectural meaning. Preserve unresolved intent,
independent-Saga merge scope, real-device gesture/feel limits and human review
gates rather than declaring them proved by tests or the earlier feel prototype.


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
