# Levels of abstraction: reader readiness review

Status: ready for human review; 11/24 Tasks are reported done. The
`reader-readiness` checkpoint remains unpassed, and no Tasks are dependency-ready.
Only the earlier `contract-review` checkpoint has human approval,
recorded from “Oh keep going, let’s do it.” Camera/runtime work starts after this
next gate; the current fixture is a production-reader baseline for that work.

## What this stretch delivers

The shared operation engine supports stable-ID level add/rename/move/remove,
inclusive ranges, independent expansion, and complete frame maps. The same JSON
array works through slide editing and `whiteboard abstraction edit`. The board
adapter compares the observed content digest under one lock, validates the final
composed drawing, and writes only the selected current board. Dry run, stale
input, invalid graphs/maps, and a canceled context leave file hashes unchanged.
Legacy originals remain retained; this path performs no neighboring pin rewrite.

Describe/query output exposes stable IDs and names, authored ranges and maps,
resolved expansion paths, mapped versus frozen source scopes, inherited source
gates, and effective endpoint-limited root membership. Inspection does not save
inferred metadata. Complete-source publication remains available for opening
level selection, explicit opt-out, and full replacements. Null or unsupported
metadata is rejected at document JSON ingress, including complete publication.

Representation paint is separate from geometric child transforms. Frame shells
and imported content are independent paint layers; source gates are compiled
once and do not multiply ancestor opacity. Fixed detailed presentation suppresses
legacy overview paint, retains detailed fields and exact endpoints, and bypasses
legacy summary/field/decoration scale switches. Ordinary documents retain their
legacy presentation. Opaque sources remain whole imports. Named whiteboards and
Plan Data Model receive the same bounded compiled interactive metadata.

## Implementation commits

- `51f68b34`: records the user's approval of the first contract checkpoint.
- `196db89d`: shared level operations and final-state validation.
- `0475a148`: shared range, expansion and frame-map operations.
- `4865f963`: atomic whiteboard adapter, discovery and named-scope inspection.
- `7e8b743f`: primitive paint/transform separation and fixed detailed fields.
- `c4fdb3e2`: composed source layers, exact endpoints and both server render paths.
- `f36a7ae3`: ERD visual-policy and complete-source ingress integration fixes.
- `a86b47f6`: production fixture and initial Chromium smoke spec.
- `d51f27e2`: parity through both public authoring commands, preserving slide pins.

The browser fixture found an ERD publication policy missing `pointer-events`.
That integration gap was corrected, with a regression using the actual portable
ERD publication path. The policy still refuses active/external SVG content.
The fixture was rerun successfully. No earlier test result is presented as proof
that this missing path already worked.

## Verification

The final Go 1.26.6 suites passed for `internal/diagram`, `internal/cli`,
`internal/requirements`, `internal/server` and `internal/grammar`. Node 22.22.3
TypeScript checking passed. The latest Chromium fixture smoke test passed with no
page errors. Two existing Chromium regressions passed for exact-instance
navigation/history and visible prototype session retention. The public CLI
parity test passed through both adapters with identical stored source and
unchanged slide evidence/criterion pins. Saga validation reports zero errors and
the same 269 existing warnings as the first checkpoint. No native mouse/touchpad feel check or
story acceptance run is implied by these results.

## Representative fixture

`e2e/support/abstraction-fixture.ts` publishes three real boards:

| Board | What it covers |
| --- | --- |
| `abstraction-ordinary` | No registry; ordinary frame/detail presentation remains available. |
| `abstraction-one` | One level containing a richer source frozen at its pinned child opening level. |
| `abstraction-many` | Four levels, non-first opening level, authored reference viewport, adjacent host summary/frame replacement, mapped/frozen repeated sources, nested legacy frame, persistent Identity, plain elements/edge with no evidence metadata, depth-specific connections and a live counter. |

`e2e/tests/whiteboard-abstraction.spec.ts` checks publication, source validity,
loaded zero/one/many metadata, map positions, plain-element membership, detailed
field paint and counter interaction. Screenshot inspection shows the expected
mapped summary beside frozen detail, preserved fields, and the working counter.
These checks establish fixture readiness; they do not establish normal physical
pinch/modified-wheel behavior, camera-derived transitions, accessible focus
transfer, iframe retention across depth changes, the gauge or membership hover.
Those remain assigned to later Tasks. No slider has been added. Formal story
acceptance evidence and a checkpoint Review have not been authored; the passing
tests here are implementation and fixture evidence, not a human gate verdict.

Use Node `22.22.3` from `e2e/.node-version` and Go `1.26.6` from `.go-version`.
From the repository root:

```sh
npm ci --prefix e2e
GOTOOLCHAIN=go1.26.6 npm run typecheck --prefix e2e
GOTOOLCHAIN=go1.26.6 npm test --prefix e2e -- tests/whiteboard-abstraction.spec.ts --grep fixture
```

To retain a local review copy, set `CHANGE_SAGA_ABSTRACTION_PREVIEW` to a new
empty destination path on the fixture command. It refuses an existing path,
copies both fixture repositories there, and writes `preview.json` with relative
paths and actual source pins. Start the built reader on that copy:

```sh
hivecontrol exec service -- e2e/.cache/change-saga serve \
  --repo .devswarm-temp/abstraction-reader-preview/source \
  --addr 127.0.0.1:7357 \
  .devswarm-temp/abstraction-reader-preview/saga/wave-one.saga
```

When using DevSwarm, append this session's supplied agent-context flag before
`--` as usual. The retained review copy in this workspace is available at
[the multi-level fixture](http://127.0.0.1:7357/technical/whiteboards/abstraction-many),
[one level](http://127.0.0.1:7357/technical/whiteboards/abstraction-one), and
[the ordinary board](http://127.0.0.1:7357/technical/whiteboards/abstraction-ordinary).

## Human checkpoint and remaining limits

Review the implemented authoring path and representative fixture before the
camera and scene Tasks begin. The current toolbar still uses the existing
camera; geometric zoom is not yet wired to semantic depth. The compact read-only
abstract-to-concrete gauge, separate named-level navigation, all-element hover,
accessible interaction and selected-level export are later gated work.

Human Assumptions and Expectations retain their supplied wording and unverified
assessment states. Passing this gate does not prove them. In particular, zoom
feel still requires actual mouse/touchpad review, and the scope of AI merging for
independently authored Sagas remains unconfirmed. This is a reviewable increment,
not a claim of complete feature delivery.
