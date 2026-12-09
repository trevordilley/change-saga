# Author levels with one shared operation vocabulary

`checkout.json` is a complete source: Overview shows the Checkout summary;
Detail shows the records in the same world region. Identity spans both levels.
The new connection is visible only while its target is active. IDs and exact
source pins are references; level names are editable labels.

From a source checkout with the current `change-saga` executable and `jq`:

```sh
change-saga whiteboard publish --id checkout --name Checkout --from examples/levels-of-abstraction/checkout.json change.saga
change-saga whiteboard describe --id checkout --format json change.saga > /tmp/checkout-description.json
observed_digest=$(jq -r .content_digest /tmp/checkout-description.json)
change-saga whiteboard abstraction edit --id checkout --expected-content-digest "$observed_digest" --from examples/levels-of-abstraction/edit.json --dry-run --json change.saga
change-saga whiteboard abstraction edit --id checkout --expected-content-digest "$observed_digest" --from examples/levels-of-abstraction/edit.json --json change.saga
change-saga whiteboard export --id checkout --level detail --output /tmp/checkout-detail.svg change.saga
```

The dry run validates the complete final composition without writing. Reusing
`observed_digest` after the real edit is stale and must fail without changes.
Export chooses a root level explicitly; omission uses authored initial/first.
The external SVG is replaced atomically. Output inside the Saga is refused so an
export cannot overwrite authored source or a pinned asset.

The same `edit.json` array is accepted by the saved-slide adapter:

```sh
change-saga diagram edit --slide SLIDE --expected SNAPSHOT --request-id REQUEST --from examples/levels-of-abstraction/edit.json --repo SOURCE_REPO --json change.saga
```

Use the actual saved slide, its observed snapshot and a fresh request ID. This
assumes that slide has the same source element/level IDs as `checkout.json`.
Static slide assets show initial/first level; complete source, Items and evidence
remain saved even for elements outside that selected view. A renderer asset
contains no executable app: prototypes are saved previews there.

For an ordinary single-node board, `level-add` alone explicitly opts it in:

```json
[{"op":"level-add","id":"only","set":{"name":"One level","zoom":1}}]
```

No metadata means zero saved levels. One level still zooms geometrically; its
representation and semantic depth stay constant. Removing the last level is
refused; explicit opt-out is a complete-source edit. Renaming keeps stable IDs.
Level removal never cascades through ranges, expansions or frame maps: repair
all references in the same final-valid batch. `range-clear` and `expand-clear`
remove only their own metadata; a geometric parent never implicitly gates child
paint. A persistent element omits its range deliberately.

## Import a rich source independently at each frame

Use a registered exact ERD target/content digest from query/describe as the
frame source; no placeholder pin is runnable. The test corpus creates this source
through the real inventory writer. Each placement has its own canonical path.
With host levels Landscape, Systems, Services, Internals, a host summary through
Landscape and a same-region frame from Systems, this complete map:

```json
[{"op":"level-map-set","id":"source-frame","set":{"level_map":{"overview":"systems","detail":"services"}}}]
```

starts at the frame's first active host level and includes every local level in
order. The child reaches Detail at Services and remains there through Internals.
`level-map-clear` freezes its authored opening level, retaining the source pin.
Another placement of that pin can use a different map or stay frozen. Imported
local ranges belong to that pinned source, and the host frame gates the whole
appearance. Endpoints limit effective connection membership.

Root anchors can fall between mapped child anchors. Static output uses the
shared discrete projection, with incoming winning a tie; interactive travel can
fade continuously through that local midpoint. No-map sources use their pinned
opening level. Legacy `visibility`, detail thresholds and summary alternatives
are inactive in opted-in appearances: detailed fields are kept, overview-only
paint is suppressed. They remain saved and diagnostics report their inactive
policy; reads do not invent a replacement hierarchy or rewrite the source.

## Read the camera and inspect membership

Physical zoom and semantic depth are distinct. Home uses the exact initial
anchor and opening center; Fit fits the complete board. Resize preserves world
center/width on ordinary, one-level and multi-level boards. The small gauge is
read-only, abstract above concrete. Go to level is separate from Focus section
and preserves camera center. Hover/focus/touch inspection shows named membership
on plain and imported instances without manufacturing evidence links. An active
embedded app owns input; Navigate canvas transfers navigation over its surface.

The earlier HTML prototype is a feel study. Automated browser input is not proof
of physical Safari pinch or intuitive feel. The recorded checks and manual gaps
are in `docs/design/levels-of-abstraction/experience-review.md` and the final
acceptance packet. Independent-Saga merge scope remains unconfirmed until the
human supplies it; branch reconciliation cannot establish that broader claim.
