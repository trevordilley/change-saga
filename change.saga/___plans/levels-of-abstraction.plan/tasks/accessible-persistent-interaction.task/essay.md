# Preserve focus and live prototype state across abstraction changes {#task-overview}

Deliver the existing story `retain-diagrams-across-depths` through the bounded change below. This
is planned implementation, not a claim that the behavior already exists.

## Starting point and intended change {#current-and-change}

Integrate interaction ownership and prototype lifecycle after both the gauge and full-instance membership path exist. Use the early reader fixture, not a later-created verification board.

Inspected baseline integration points (not proof of future behavior):

- `internal/server/whiteboard_script.go:8-36` — Existing prototype state and unmount/focus lifecycle.
- `internal/server/whiteboard_script.go:350-363` — Current visibility-derived tab order and prototype paint integration.
- `e2e/tests/whiteboard-prototypes.spec.ts:47-104` — Existing browser coverage checks live iframe identity, state, camera alignment and accessible navigation.

## Implementation {#implementation}

1. Incoming representations own midpoint hit testing/tab order; hidden representations and their membership/evidence popovers become inert. Transfer lost focus to the canvas and announce a changed named level once.
2. Keep an active persistent iframe mounted and retain state while only opacity/depth changes. Apply semantic frame gates as well as the existing geometric offscreen policy; do not remount on every paint.
3. Respect embed input ownership and Navigate canvas mode; verify repeated reverse travel, keyboard/touch inspection and discrete reduced-motion switches on the early counter fixture.

## Dependencies and human input {#dependencies}

Phase: `reader-accessibility`. Dependencies: compact-widget-membership, element-level-membership, scene-visibility-runtime.
Relevant slides: camera, compact-control, crossfade, execution, outcome. Applicable human input:
existing-sagas, intuitive-zoom, compact-depth-and-membership. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/server -run 'TestWhiteboard'; cd e2e && npm test -- tests/whiteboard-abstraction.spec.ts tests/whiteboard-prototypes.spec.ts
```

Before experience review, the counter preserves identity/state across its active range, inactive controls cannot be reached, and gauge/membership feedback remains accessible without replayed announcements.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

2 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.
