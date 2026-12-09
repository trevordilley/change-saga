# Expose authored levels and effective membership in queries {#task-overview}

Deliver the existing story `author-abstraction-ranges` through the bounded change below. This
is planned implementation, not a claim that the behavior already exists.

## Starting point and intended change {#current-and-change}

Extend bounded describe/query projections with authored levels/ranges/expands/maps and effective membership, including fixed legacy presentation and frozen versus mapped child modes. The editable get output retains complete source; read projections never invent metadata.

Inspected baseline integration points (not proof of future behavior):

- `internal/diagram/describe.go:46-79` — Bounded semantic description currently omits abstraction metadata.
- `internal/diagram/composition.go:420-455` — Current composition description projection.
- `internal/cli/diagram_whiteboard.go:121-158` — Existing text/JSON board description paths.

## Implementation {#implementation}

1. Show stable IDs and names for zero/one/many registries and canonical paths for repeated/nested sources.
2. Expose optional map absence as frozen source opening-level mode; show last-level clamping, frame gates and endpoint-limited connection membership.
3. Report inactive legacy visibility/detail_scale automation and validation issues honestly. Keep pagination and text/JSON parity; every read leaves file hashes unchanged.

## Dependencies and human input {#dependencies}

Phase: `authoring`. Dependencies: compile-instance-levels.
Relevant slides: authoring-flow, execution. Applicable human input:
existing-sagas, ai-mergeable-sagas, discoverable-cli. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/diagram ./internal/cli -run 'Test(Describe|Abstraction|QueryWhiteboard|WhiteboardCLI)'
```

An AI can inspect all modes and reference errors without reading SVG or guessing local-to-host indices; ordinary sources and exact pins remain untouched.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

1.5 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.
