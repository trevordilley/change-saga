# Expose authored levels and effective membership in queries {#task-overview}

Deliver the existing story `author-abstraction-ranges` through the bounded change below. The
completion evidence below records what is implemented and verified.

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

## Implementation evidence {#implementation-evidence}

`4865f963` adds authored names/ranges/maps and canonical scoped membership to
text/JSON/list/query projections, including mapped versus frozen modes and
inactive legacy-control diagnostics. Focused/bounded describe tests and CLI
read-only file-hash checks passed; all inspected exact source pins remain saved.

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
