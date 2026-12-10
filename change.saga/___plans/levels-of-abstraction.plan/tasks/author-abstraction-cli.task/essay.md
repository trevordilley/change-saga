# Add a focused abstraction authoring command with atomic validation {#task-overview}

Deliver the existing story `name-abstraction-levels` through the bounded change below. The
completion evidence below records what is implemented and verified.

## Starting point and intended change {#current-and-change}

Add proposed whiteboard abstraction edit --id ID --expected-content-digest DIGEST --from FILE|- [--dry-run] [--json], consuming the exact shared operation array used by diagram edit. The intent operations are implemented by the preceding two operation Tasks; this Task owns the writer adapter, concurrency guard and discovery.

Inspected baseline integration points (not proof of future behavior):

- `internal/cli/diagram_whiteboard.go:31-87` — Current command dispatch accepts complete board publication, not focused abstraction edits.
- `internal/requirements/whiteboard.go:321-374` — Publication validates and resolves a board under the Saga lock before writing current content.
- `internal/diagram/edit.go:217-243` — Existing element patch semantics preserve IDs and remove explicitly null fields.

## Implementation {#implementation}

1. Publish operation-oriented help and examples, including level-add/rename/move/remove, range-set/clear, expand-set/clear and level-map-set/clear. Keep complete source publication available.
2. Under one Saga lock, compare the observed digest, clone the board, apply all shared operations, validate the complete composition and persist only the selected board. Dry run performs the same validation and reports changed IDs without writes; avoid nested locks.
3. Preserve immutable element/level IDs, geometry, endpoints and exact source/evidence pins. Do not re-pin content merely because metadata changed. Test stale digests, batch errors and cancellation with unchanged file hashes.

## Dependencies and human input {#dependencies}

Phase: `authoring`. Dependencies: shared-range-operations, compile-instance-levels.
Relevant slides: authoring-flow, compatibility, relationships. Applicable human input:
existing-sagas, ai-mergeable-sagas, discoverable-cli. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/cli ./internal/requirements -run 'Test(WhiteboardAbstraction|SpecWhiteboard)'
```

The same operations author a slide and board consistently; help is intent-revealing; stale or invalid batches cannot partially write or alter ordinary neighboring boards.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

2 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Implementation evidence {#implementation-evidence}

`4865f963` implements the digest-guarded single-lock writer and installed help.
`f36a7ae3` covers complete-source null-metadata rejection without writes.
`d51f27e2` verifies the same array through both public authoring commands and
compares their stored documents while retaining slide code/criterion pins.
Dry-run, stale digest, invalid source/map, canceled-context, legacy-original and
neighboring-file hash checks passed. The selected current record is published;
legacy originals are retained and no neighboring pins are rewritten.

The final Go 1.26.6 diagram, CLI, requirements, server and grammar suites
passed. These observations do not pass the next human checkpoint or establish
the human Assumptions and Expectations. Original baseline pins remain exact.

## Independent data review follow-up

The separate Claude review prompted failing-then-passing regressions for
unrelated operations through the focused command, null/empty metadata through
general add/update, invalid clone decoding, suppressed effective membership and
missing selected-level export context. Core corrections are in e639f352 with
a diagnostic clarification in 872ab637. Exact owning implementation/test pins
are appended here. Data-review-followup.md records the bounded checks, remaining
notes and disputed Describe-alias claim; no assumption or human gate is passed.

Focused diagram/requirements/CLI checks passed (0.473s/0.895s/2.301s), as did
full diagram/requirements/Saga checks (0.710s/35.388s/1.832s). The clean full CLI rerun passed
(106.133s) after correcting an old help expectation and freezing the bundled
guide to avoid a packaging-test race. Task state and original human wording
are preserved; this is implementation/evidence maintenance, not acceptance.

Final server checks passed (8.666s). Saga validation has zero errors with the
identical 269 baseline warning records; all appended exact code pins match.
