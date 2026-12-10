# Levels of abstraction: technical design draft {#abstraction-design}

Status: proposed design, grounded in the interactive prototype and the seven
proposed stories first committed in `6241aae8`, refined by the user’s whiteboard
zoom and one-or-many-level clarification. This draft adds documentation and
design diagrams. It does not change the production diagram grammar or reader.

Start with the [logical data model](/technical/whiteboards/abstraction-data-model)
and the [reader pipeline](/technical/whiteboards/abstraction-runtime). The
[prototype](/prototypes/levels-of-abstraction-depth) remains the interaction
reference. The JSON example beside this document is proposed input, deliberately
separate from the current schema.

## Core decision: identity outlives visibility {#identity-and-visibility}

Keep one authored diagram document and its stable element identities. Give the
document an ordered set of named levels. Give individual diagram representations
and connections optional visibility ranges over those levels. A diagram that
spans several levels keeps the same content and identity; a renderer changes its
opacity and the connections around it. It does not load a different document for
each level or clone shared diagrams into several scenes.

Use the existing group/frame composition for geometry and pinned child sources.
Introduce a separate semantic expansion relation for “this diagram reveals the
contents of that diagram.” Geometric ancestry cannot also be the hiding rule:
setting opacity on a containing SVG group would hide its children exactly when
they need to appear. Keep transform wrappers alive, and apply visibility to the
representation owned by each instance. Expanded contents use the existing world
transforms and stay in their containing diagram's authored region.

The existing implementation seams are shown, with exact code evidence, in the
[baseline section](/technical/whiteboards/abstraction-runtime?focus=baseline).
The proposed additions are explicitly labeled separately on that board.

## Durable data {#durable-data}

The following are logical records embedded in the existing JSON drawing; they
are not new database tables or a second history system.

| Concept | Proposed location and meaning |
| --- | --- |
| Metadata contract | Optional `document.abstraction.version: 1`; drawing version stays 1 and Saga version stays 5. |
| Level | `document.abstraction.levels[]`: stable `id`, editable `name`, and positive `zoom` anchor. Array order is shallow to deep. Names do not serve as keys. |
| Opening level | `document.abstraction.initial_level`: optional stable level ID; defaults to the first level. |
| Visibility range | `element.abstraction.from` and `through`: inclusive level IDs. Omission means the whole level range. Single-level and multi-level ranges use the same shape. |
| Expansion | `element.abstraction.expands`: optional ID of the representation whose contents this element reveals. This is independent of the existing geometric `parent`. |
| Connection | Existing edge/connection identity and endpoint references, plus its own optional visibility range. Endpoints retain their identities; no implicit replacement endpoint is invented. |
| Frame level mapping | `frame.abstraction.level_map`: proposed explicit child-level to host-level ID mapping when composing a child document that defines its own levels. |

A board without abstraction metadata retains its existing behavior. A document
that opts in must define at least one level. Level IDs are unique, names are
nonempty, and zoom anchors are finite, positive, and strictly increasing in array
order. For the first implementation, bound the registry to 32 levels. That limit
is an engineering proposal, not a user requirement.

Range references must resolve in the owning document, and the start must not
follow the end. An expansion target must resolve in the same document scope;
self-expansion and expansion cycles are rejected. Children must start at a
deeper level than their expansion target starts. The target must end at the
level immediately before the children start, so the transition is a replacement
with no stable-state gap. Several children may reveal one target together.
Changing a level name never changes references. Reordering or deleting levels
requires validation of ranges, expansion transitions, mappings, and anchors.

For nested pinned frames, resolve local IDs to canonical instance paths first.
A frame's range gates its entire imported appearance, including its shell and
source contents. This is source ownership, not inheritance from geometric
`parent`. For summary-to-frame expansion, author a separate summary element in
the host scope and put `expands: summary-id` on the frame. The frame starts the
level immediately after the summary ends, occupies the same world region, and
keeps the imported source pinned. There is no hidden automatic frame-summary
threshold in abstraction mode. Internal source expansions still keep their own
geometric wrappers alive.

A child document with its own registry has two explicit resolved modes:

- **No level map:** freeze that appearance at the pinned child's `initial_level`,
  or its first level. This supports a one-level host containing a richer source
  and a persistent frame that retains its own detail. Do not invent local levels.
- **A level map:** include every child level exactly once, mapped to distinct
  increasing host levels within the frame's own range. The first mapped anchor
  must equal the frame's first active level. Interpolate local depth between
  mapped positions; clamp to the child's first/last level at the ends. The last
  child level persists through the frame's last host level. Missing, reversed,
  duplicate or out-of-range maps fail validation. A one-level child is constant;
  a multi-level child cannot map injectively to a one-level host, so omit the
  map to use its frozen opening level instead.

For example, a frame active Systems through Internals can map child overview to
Systems and child detail to Services. It remains on child detail at Internals;
it never becomes an empty frame. A preceding Landscape summary is a separate
host element. Unannotated children span all local levels, then the frame's host
range gates the imported appearance. Opaque SVG/prototype sources remain whole
instances; no internal diagram structure is inferred from them.

Validate expansion geometry after resolving world transforms. Summary targets
and revealing diagram/group/frame/prototype representations need known bounds;
children must fit within the target's architectural region, allowing only the
renderer’s rounding tolerance. Connections may cross region boundaries. Reject
unbounded or out-of-region expansions, as well as gaps/overlap in the
summary-to-frame replacement boundary. These checks serve `preserve-region`.

## One camera, physical zoom and abstraction depth {#camera-and-depth}

**Every whiteboard zooms normally whether it has no authored abstraction
metadata, one named level, or several.** Physical camera zoom and abstraction
depth are different values. A one-level abstraction-enabled board keeps that
level and its authored representation while its geometry zooms normally. It has
no transitions, division by zero, disabled zoom buttons or artificial second
level. A multi-level board crosses authored boundaries as zoom changes. Beyond
the first/last semantic level, physical zoom continues within camera limits and
the readout remains at that semantic endpoint.

Reuse the existing camera and pointer anchoring, but reconcile its Home, Fit,
resize and detail policies as implementation work. They do not already satisfy
this contract at baseline `6241aae8`.

| Operation | Required camera behavior |
| --- | --- |
| Touchpad pinch or Ctrl/Cmd + mouse wheel | Change geometric scale continuously about the pointer; derive depth from the resulting camera. |
| Plain wheel/two-finger scroll or drag | Change position only; keep world zoom and depth. |
| Buttons and keyboard zoom | Use the same camera path, anchored at its center when no pointer anchor is supplied. |
| Initial load / Home, authored levels | Center the authored opening region and set the exact authored `initial_level` anchor, or the first level. Home returns to that level; it is not an implicit Fit. |
| Initial load / Home, no level metadata | Retain opening-region/whole-board fitting, without adding a saved registry. |
| Fit | Explicitly fit the complete board with overlay insets; derive and update depth from the resulting camera. |
| Resize, including at Home or Fit | Preserve world center and world width, recompute height for the new viewport aspect ratio, and repaint. Never call Home/Fit implicitly. Ignore zero-sized viewport observations. |
| Named-level jump | Use a separate level request in existing toolbar navigation, retain camera center, and set its exact anchor. Never call `focus(path)` or set frame focus merely to select a level. |

Use one reference width **R**: `document.viewport.width` when authored, otherwise
`document.width` (the root SVG viewBox width). Let **W** be the actual camera
world width. The shared contract is `semanticZoom = R / W`; level `i` has camera
width `R / levels[i].zoom`. Use log interpolation between ordered anchors for
fractional depth, and return depth zero for a one-level registry. Root document
width still supplies the existing base physical bounds; it is not substituted
for R in the depth formula.

Normalize an opted-in camera viewBox to the viewport aspect ratio:
`view.height = W * viewportHeight / viewportWidth`, with x/y derived from its
world center. This avoids a `preserveAspectRatio=meet` letterbox changing the
meaning of W. Apply the same resize normalization to ordinary whiteboards so
resize preserves their world zoom too. At Home, translate the opening center
into the usable content area's screen center while preserving the exact W;
reserve overlay space by translation, not a hidden fit/scale change. An authored
opening rectangle may therefore be cropped at a narrow aspect ratio: use Fit to
see the whole board. This is an explicit navigation choice, not a depth drift.

Use a shared limit calculation for validation, named jumps and runtime zoom.
Validate positive finite anchors and safe finite derived widths. Start from the
existing document-based physical limits and expand them to include every valid
authored anchor width; named levels must always be reachable. Explicit Fit may
produce a wider view. A subsequent zoom step must move smoothly from that view,
allowing the current width as a limit endpoint instead of snapping it to a
smaller bound. Recompute aspect-derived fitting limits without moving the camera
on resize. Cover these rules with matching Go/browser vectors.

The proposed centered fade is 0.4 level units wide. At depths 1.3, 1.5 and 1.7,
outgoing/incoming opacity pairs are (1,0), (.5,.5) and (0,1). Use smoothstep;
reduced motion switches at the midpoint. These are tuning values, not a user
assumption or persisted transition constant.

## Read-only depth gauge and element membership {#depth-gauge}

Use a small display-only **Levels of abstraction** gauge, **abstract** at the
top and **concrete** at the bottom. Show the nearest authored level name and
continuous position; for one level show its sole name with no implied travel.
There is no slider, draggable thumb, clickable stop or separate selected-depth
state. Named-level navigation, retained from the story, lives outside the gauge
and uses a distinct camera-level action rather than frame focus.

Hovering an element or connection shows its authored named memberships; keyboard
focus/touch inspection expose equivalent information. Cover plain elements with
no evidence metadata, nested/repeated instances and connections whose effective
membership is limited by endpoints. Do not depend on enhanceWhiteboardElements
alone: it currently only enhances selected metadata-bearing host elements.
Register membership interaction from the full canonical composition index and
reuse the native interaction layer without manufacturing evidence links.

Embedded applications keep input ownership while being used. Existing Navigate
canvas mode transfers pointer/wheel navigation over their surface to the board;
normal zoom controls and keyboard navigation remain available outside that mode.
Document and test this boundary instead of promising interception of cross-origin
iframe events. The camera Task owns feature-detected Safari gesture fallback
where Ctrl+wheel is not synthesized, duplicate-event suppression and real
mouse/touchpad verification. Synthetic WebKit wheel tests alone do not prove
Safari pinch support. Touchscreen pinch is outside this mouse/touchpad delivery;
touch inspection remains supported.

## Scene projection and connections {#scene-projection}

Compile authored ranges, expansion references, and frame mappings into a bounded
instance index when loading/resolving the document. Each camera update derives
depth, then updates the affected instances in one animation frame. Do not reload
documents, change code/story pins, or write camera state to the Saga on zoom.
Initially use a linear pass bounded by the existing composition limits; optimize
only after measuring a representative maximum-size board.

For each instance, compute its own range opacity. A connection's effective
opacity is the minimum of its own opacity and the effective opacity of both
endpoint representations. This prevents a line remaining visible after one of
its endpoints has disappeared, including during fades. Hide an edge entirely
where either endpoint is unavailable. Reject a connection whose permitted range
has no overlap with both endpoints. Do not automatically promote a detailed edge
to a container: authors supply the overview connection explicitly.

### Precedence over existing overview/detail behavior {#visibility-precedence}

A drawing with an abstraction registry uses one abstraction-controlled
presentation in browser and static output. Existing `visibility:
overview|detail`, `detail_scale`, the scale < .6 decoration switch, automatic
frame summaries, automatic field/summary switching and collapsed-ancestor edge
promotion must not run as a second depth system inside that appearance.

Resolve a fixed detailed presentation before applying abstraction ranges:
legacy overview-only paint is suppressed, detail-only paint is retained, fields
use their authored detailed form, frames show their imported detail, and
connections retain exact authored endpoints. Existing legacy fields and source
pins stay saved and unchanged. Validation/describe reports the fields whose
automatic behavior is inactive so authors can assign explicit ranges if needed;
never infer or persist a replacement level hierarchy. Apply the same fixed view
to a pinned legacy source used inside an abstraction-enabled frame. The entire
source appearance still follows the frame range. A frozen source with its own
registry instead uses its explicitly resolved opening level.

Ordinary drawings without abstraction metadata keep their existing overview/
detail presentation rules. Opting in is an explicit change to the selected
drawing's presentation, not a Saga migration. Camera reconciliation (notably
resize preserving the view) is a documented whiteboard navigation improvement
for old and new boards; backward compatibility means old data remains usable
without a rewrite, not that every old camera interaction remains byte-for-byte
identical. Explicit controls may inspect content, but cannot resurrect a
representation outside its active range or silently reinstate scale gates.

Do not reroute edges during fading. Static output and interactive anchor
snapshots must use the same fixed detailed presentation and range/mapping rules.

In a crossfade, only one representation of an expansion set owns interaction.
Transfer hit testing and accessibility at the midpoint; incoming wins ties. A
persistent diagram remains interactive. If the focused element becomes inactive,
move focus to the canvas and announce the new level once, rather than on every
animation frame. Preserve the current prototype iframe lifecycle: opacity
updates must not remount an otherwise active, visible prototype; the existing
offscreen unloading policy still applies.

## Compatibility: optional metadata, incremental adoption {#compatibility-and-authoring}

**Adding this feature must not require rewriting existing Sagas.** Every Saga
supported by the pre-feature reader must remain readable in the upgraded reader
without a feature-specific migration. The new persisted data is optional
diagram metadata layered onto the existing drawing model, not a replacement
for its geometry, element identities, connections, or evidence links.

Use these defaults and adoption rules:

- **No document abstraction metadata:** retain authored content, exact identities, legacy
  summary/detail/connection semantics and export behavior. The shared camera
  improvements apply without changing saved data. Absence does not
  create an authored level registry. A virtual legacy mode is runtime state
  only and must never be saved back as invented metadata.
- **Opt in one diagram at a time:** an author adds a named level registry to
  the selected drawing and annotates the representations that should change
  with depth. Other drawings and their files remain untouched; there is no
  whole-Saga conversion or automatic inferred hierarchy.
- **An opted-in drawing with an unannotated element or connection:** an
  omitted visibility range means all of that drawing's levels. A connection
  is still limited by the visibility of its endpoints. Unannotated elements
  do not need to be rewritten before the drawing can be used.
- **Preserve existing identity and evidence:** keep element IDs, geometry,
  geometric parentage, endpoint references, and story/code links. An explicit
  metadata edit naturally changes that drawing's content digest. Existing
  exact source pins keep naming their saved content; adoption does not silently
  repin imports or trigger an unrelated Saga-wide evidence refresh.
- **Reading is not migration:** opening, querying, describing, or zooming an
  existing drawing must not write metadata or normalize it as a side effect.
  Saving unrelated content must not inject empty abstraction objects or alter
  drawings that have not opted in.

Compatibility has two directions:

| Reader and saved content | Required behavior |
| --- | --- |
| Upgraded reader, existing supported Saga with no abstraction metadata | Open and use it unchanged; no rewrite or feature migration. |
| Upgraded reader, Saga containing a mixture of opted-in and ordinary drawings | Apply abstraction behavior only to the drawings that opt in; ordinary drawings retain their existing content and legacy presentation; shared camera reconciliation still applies. |
| Older reader, drawings left in the existing format | Remain in the existing format; this feature has added no fields to them. Other unrelated format changes retain their own compatibility rules. |
| Reader that does not support metadata present in an opted-in drawing | Fail clearly with an unsupported-format/capability diagnostic. Do not silently flatten levels, discard metadata on save, or claim equivalent rendering. A strict older reader may reject the containing Saga rather than just that drawing. |

The current decoder rejects unknown fields. A new application version is needed
to read newly annotated diagrams, but that must not become a requirement to
rewrite old content when upgrading. The draft chooses an additive optional-field contract:
keep drawing version 1 and Saga version 5, and identify the extension with
`document.abstraction.version: 1`. Reject unsupported metadata versions. This
contract applies across CLI writers, schemas, composition and rendering; it
preserves existing supported data without a blanket Saga version bump or
repository rewrite. Do not put the example's new fields into
production documents before that implementation exists. Ship the format/spec
updates, positive and negative compatibility tests, and release compatibility
note together, as required by the repository's format-change workflow.

Read/query/describe should expose level definitions, ranges, expansion targets,
and resolved instance paths without mutating data. Authoring operations should
share intent-named edit operations between slide diagrams and whiteboards:
`level-add`, `level-rename`, `level-move`, `level-remove`, `range-set`,
`range-clear`, `expand-set`, `expand-clear`, `level-map-set` and `level-map-clear`.
`whiteboard abstraction edit --id ID --expected-content-digest DIGEST --from
FILE|-` applies the same operation array as `diagram edit`, validates the whole
result atomically, and offers dry run. These are proposed commands/operations,
not current grammar. Preserve complete source authoring and stable IDs. A validation preview should identify affected references before deleting or
reordering a level. A visual authoring UI is still an open design question.

The [proposed authoring contract](authoring-contract.proposal.md) supplies concrete
operation shapes and examples for the first human checkpoint. They remain
unimplemented until that gate passes.

Static slides and exports need a selected abstraction-level input. The proposed
default is the authored opening level, evaluated at its anchor with no transition
fade. Include the level name in export context. Never export the overlaid union
of all levels. Integration with shared slide rendering is required before
claiming the metadata works on every drawing surface.

## Checks before implementation {#design-checks}

Validate the example's references, order, expansion graph, and endpoint overlap.
Then verify the eventual shared projector at each anchor, both sides of each
boundary, and the exact midpoint. Cover reverse zoom, persistent instances,
endpoint opacity, frame mappings, invalid references/cycles, legacy documents,
and deterministic static export. Browser checks must exercise actual pinch or
modified wheel, scroll-to-pan, pointer anchoring, keyboard focus transfer,
reduced motion, viewport resize, and prototype iframe retention.

Compatibility checks must open pre-feature supported fixtures in the upgraded
reader without migrating them; compare rendering and navigation with the
pre-feature baseline; and verify that reads leave the working tree unchanged.
An incremental-adoption fixture must add levels to one drawing, retain ordinary
drawings beside it, and leave unannotated elements visible by default. Saving
unrelated content must leave those ordinary drawings untouched. Also check that
unsupported new metadata fails visibly and cannot be silently dropped on save,
and that exact pins to earlier drawing content are not automatically advanced.

The corrected Plan creates the representative fixture/spec skeleton before
reader Tasks and the experience checkpoint, then extends its cases during each
functional Task. Domain/grammar review precedes authoring implementation. Separate
Tasks own primitive versus composed representation layers, the gauge versus
all-element membership, and camera versus scene acceptance coverage. Real zoom
feel and transition calibration are reviewed on the working fixture; they are
not research Tasks hidden in an implementation assignment. The draft remains
proposed; no production format or reader behavior is delivered by this document.

Additional regression cases: zero/one/many authored levels; Home at non-first
initial levels under wide/tall aspect ratios; resize while at Home and Fit;
zoom from a wide Fit without snapping; fixed legacy overview/detail precedence;
summary-to-frame adjacency and bounds; partial-host level maps with a clamped
last child level; frozen rich sources in one-level hosts; and metadata-free
elements with membership affordances. See the revised stories for observable
requirements and the Plan for their owning Tasks.
