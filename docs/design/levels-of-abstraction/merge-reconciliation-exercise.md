# Recorded reconciliation exercise

The implementation agent read the base, both contributions, the complete-source
schema and domain diagnostics, then authored the saved combined document. This
is a controlled branch/copy exercise on one diagram. It is not an independent
AI study or a merge of independently authored Sagas. The human's intended scope
for that latter case remains unconfirmed.

Inputs and results live in
`internal/diagram/testdata/abstraction-merge/`. Stable IDs identify meaning;
display names are editable. JSON property order does not define level order:
the saved `levels` array and strictly increasing zoom anchors do.

| Input | Observed contribution or result |
| --- | --- |
| `base.json` | Four host anchors, same-region summary/mapped frame, a repeated frozen source and persistent Identity. |
| `ours.json` | Renames stable `detail` to Services and adds Identity's context note. |
| `theirs.json` | Adds Audit and a detail-only connection from Identity to `mapped/inner`. |
| `merged.json` | Keeps the rename, note, added node and connection, all original IDs, both exact source pins and opening level. |
| `removed.json` | A separately valid removal of `detail`, repairing the mapped child endpoint to `code`. |
| `invalid-merge.json` | Combining that removal with the other contribution's range is invalid: the affected range names an unknown level. |
| `conflicting-name.json` | Renames the same stable ID to Storage boundaries. Both names validate; neither schema nor anchor order chooses between their architectural meanings. No `resolved-name.json` is manufactured. |

For the compatible result I retained `detail` as the ID, kept its zoom anchor and
position, applied Services only as its name, and retained the new endpoint path
verbatim. Composition limits the new connection to `detail` and `code`, when
both endpoints are active. The mapped child reaches its last level at `detail`
and stays there through `code`. The other placement has no map and stays at its
own pinned opening level. The host source gate applies to the whole appearance;
ordinary geometric ancestry does not become an implicit visibility gate.

`TestAbstractionMergeCompatibleContributions` checks both contributions, original
IDs/pins, compiled connection membership, rendering of every named anchor and
byte-preserving inspection. The structural conflict test also checks that a
schema-valid competing name remains unresolved. The adjacency/order/map/bounds
test deliberately breaks each invariant and requires an affected-reference
diagnostic. These focused diagram tests passed with Go 1.26.6.

The child fixture has SHA-256
`fd5f113a3df9a78d5484ca26471e20746d7aef7f5bf442c37272160f3bc62b55`.
The controlled resolver accepts only the base's exact target/revision pair and
returns those fixture bytes. This tests reference preservation and composition;
it does not establish availability of a remotely registered source. Real
registered-source publication and map/freeze operations are separately exercised
by `TestAbstractionExamplesRichSourceMapAndFreeze`.

Reproduce the mechanical checks:

```sh
go test ./internal/diagram -run TestAbstractionMerge
```

For another reconciliation, read every input before editing, preserve stable
identities and exact pins, repair references in one final-valid batch, then
validate and render all affected levels. Ask for intended meaning when two
valid contributions disagree. Passing these fixtures does not prove the broader
human assumption that an AI can reconcile every Saga conflict.
