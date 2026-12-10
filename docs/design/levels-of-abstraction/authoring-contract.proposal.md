# Proposed abstraction authoring contract

Status: the user authorized proceeding at `contract-review` with “Oh keep going,
let’s do it.” Shared operations and the whiteboard adapter are implemented in
`196db89d`, `0475a148` and `4865f963`. The operation shapes below are the reviewed
starting contract; remaining reader/experience checkpoints are still separate.
Complete-source publication remains available.

Use one `diagram.Operation` array for slides and whiteboards. `id` addresses a
stable level ID for level operations and an existing element ID for range,
expansion and mapping operations. `before` addresses a stable level ID, never a
name. `set` accepts only the fields stated below; unknown or unrelated operation
fields are errors. No operation edits geometry, parentage, endpoints or pins.

| Operation | Proposed shape | Meaning |
| --- | --- | --- |
| `level-add` | `{"op":"level-add","id":"services","before":"internals","set":{"name":"Services","zoom":4}}` | Add a new stable ID; omit `before` to append. The first add opts a drawing into version 1. Intermediate invalid states are permitted within one final-valid batch. |
| `level-rename` | `{"op":"level-rename","id":"services","set":{"name":"Service detail"}}` | Change the display name only; retain ID and all references. |
| `level-move` | `{"op":"level-move","id":"services","before":"internals","set":{"zoom":4}}` | Move before the named level, or append without `before`; optional `set.zoom` changes its anchor. To change only an anchor, retain its current successor as `before`, or omit `before` if it is already last. |
| `level-remove` | `{"op":"level-remove","id":"services"}` | Remove that level. Never cascade, infer replacement references or remove the last level. Repair affected ranges/maps/initial-level references in the same batch or fail with diagnostics. |
| `range-set` | `{"op":"range-set","id":"checkout","set":{"from":"systems","through":"internals"}}` | Replace both range bounds. At least one is supplied; an omitted side means first/last. Keep expansion and map fields. |
| `range-clear` | `{"op":"range-clear","id":"checkout"}` | Remove range bounds, spanning all local levels; keep expansion and map fields. |
| `expand-set` | `{"op":"expand-set","id":"checkout-detail","set":{"expands":"checkout"}}` | Set a same-scope semantic target; do not change geometric parent or ranges. |
| `expand-clear` | `{"op":"expand-clear","id":"checkout-detail"}` | Remove only the semantic expansion link. |
| `level-map-set` | `{"op":"level-map-set","id":"checkout-frame","set":{"level_map":{"overview":"systems","detail":"services"}}}` | Replace the entire frame map. Every pinned child level appears once, in order, within the frame range, starting at frame.from. |
| `level-map-clear` | `{"op":"level-map-clear","id":"checkout-frame"}` | Remove the map and freeze the pinned child's opening level. |

Clear operations remove an empty element abstraction object when no other metadata
remains. They do not inject an empty document registry. Initial-level selection,
complete registry replacement and explicit opt-out remain complete-source edits
in this first proposed grammar. Human review may change that decision before the
operation Tasks begin; no unreviewed extra operation is implied here.

For example, a drawing containing `checkout`, `validate` and `payments` can opt in
and define an adjacent replacement in one transaction:

```json
[
  {"op":"level-add","id":"landscape","set":{"name":"Landscape","zoom":1}},
  {"op":"level-add","id":"systems","set":{"name":"Systems","zoom":2}},
  {"op":"level-add","id":"services","set":{"name":"Services","zoom":4}},
  {"op":"range-set","id":"checkout","set":{"through":"systems"}},
  {"op":"range-set","id":"validate","set":{"from":"services"}},
  {"op":"range-set","id":"payments","set":{"from":"services"}},
  {"op":"expand-set","id":"validate","set":{"expands":"checkout"}},
  {"op":"expand-set","id":"payments","set":{"expands":"checkout"}}
]
```

The batch clones the source, applies the explicit edits, validates the final
registry and composed graph, and commits only on success. All intermediate
results, dry runs, stale-digest failures and cancellation leave saved bytes
unchanged. Errors identify the element/level/map entry and all relevant affected
references; a valid schema alone does not establish the intended architectural
meaning of a merge.

The whiteboard adapter is:

```sh
change-saga whiteboard abstraction edit --id BOARD \
  --expected-content-digest DIGEST --from operations.json --dry-run --json change.saga
```

`DIGEST` is the exact current content digest returned by inspection, not an
invented sample pin. Remove `--dry-run` to publish after preview. The adapter
compares the digest and validates/resolves under one Saga lock. It uses the same
array and domain engine as `diagram edit`; no second board-specific edit dialect
is introduced. Full-source `whiteboard publish` and complete slide authoring
remain supported. The source digest naturally changes when metadata changes;
existing imports keep their exact saved pins until explicitly reassessed.
