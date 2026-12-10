# Add shared range, expansion and frame-map operations {#task-overview}

Deliver the existing story `author-abstraction-ranges` through the bounded change below. The
completion evidence below records what is implemented and verified.

## Starting point and intended change {#current-and-change}

Extend the same Edit operation vocabulary with range-set/range-clear, expand-set/expand-clear and level-map-set/level-map-clear. Register these through the shared dispatch introduced by shared-level-operations; no board-only JSON dialect.

Inspected baseline integration points (not proof of future behavior):

- `internal/diagram/edit.go:217-255` — Existing immutable identity and strict element patch behavior.
- `internal/cli/diagram.go:126-168` — Existing diagram edit already runs the shared operation engine and complete transaction validation.

## Implementation {#implementation}

1. Address the target by existing element ID. Strict set payloads use stable level IDs and expansion IDs; map-clear selects frozen child opening-level mode.
2. Use final-state validation so one atomic batch can repair references while reordering levels. Expansion does not change geometric Parent; reject out-of-region or nonadjacent replacements through shared validation.
3. Preserve immutable IDs and exact source pins; provide the same operations to diagram edit and whiteboard abstraction edit.

## Dependencies and human input {#dependencies}

Phase: `authoring-ranges`. Dependencies: shared-level-operations, compile-instance-levels.
Relevant slides: authoring-flow, execution. Applicable human input:
discoverable-cli, ai-mergeable-sagas, existing-sagas. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/diagram ./internal/cli -run 'TestAbstraction(Range|Expansion|Map|Edit)'
```

One array yields equivalent stored metadata for slides and boards; invalid references/mapping/geometry do not partially apply.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

1.5 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Implementation evidence {#implementation-evidence}

`0475a148` implements range/expand/map set and clear through the same engine.
Focused diagram operation tests passed, including atomic range/expansion repair
and map-clear freezing. The initial CLI regex selected no tests; subsequent
adapter tests and the full CLI suite passed, including actual public slide/board
operation parity and unchanged evidence pins.

The final Go 1.26.6 diagram, CLI, requirements, server and grammar suites
passed. These observations do not pass the next human checkpoint or establish
the human Assumptions and Expectations. Original baseline pins remain exact.
