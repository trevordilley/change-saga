# Add the read-only depth gauge and separate level navigation {#task-overview}

Deliver the existing story `see-and-select-abstraction-level` through the bounded change below. The
implementation evidence below records the completed software behavior.

## Starting point and intended change {#current-and-change}

Limit this Task to the small read-only gauge and the separate toolbar level-navigation action. All-element membership interaction is now element-level-membership; do not assume evidence controls provide it.

Inspected baseline integration points (not proof of future behavior):

- `internal/server/whiteboard.go:300-329` — Existing canvas, toolbar and named focus controls to extend.
- `internal/server/whiteboard_elements.go:26-71` — Existing native semantic element enhancement.
- `e2e/tests/whiteboard-navigation.spec.ts:610-645` — Existing browser fixtures exercise native element hover/focus and wheel-driven camera changes.

## Implementation {#implementation}

1. Label the display Levels of abstraction, abstract at the top and concrete at the bottom. Show the current authored name/continuous marker, or the sole name for one level. No slider, draggable thumb, selectable stops or independent selected depth.
2. Add separate level navigation outside the gauge using an action type distinct from frame focus. Delegate to the camera adapter without setting focused, and reflect all zoom/Home/Fit changes from the same camera.
3. Check light/dark and narrow/desktop layouts, readable renamed names, read-only meter semantics and input noninterference using the early spec. Do not implement general app/sidebar UX.

## Dependencies and human input {#dependencies}

Phase: `reader-controls`. Dependencies: camera-depth-navigation, scene-visibility-runtime, inspect-abstraction-metadata.
Relevant slides: compact-control, execution. Applicable human input:
intuitive-zoom, discoverable-cli, compact-depth-and-membership. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/server -run 'TestWhiteboard'; cd e2e && npm test -- tests/whiteboard-abstraction.spec.ts --grep gauge
```

The read-only gauge serves show-current-level/gauge-is-read-only and separate navigation serves select-named-level/consistent-navigation without forcing frame detail.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

1.5 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Implementation evidence

The production reader renders a small display-only Levels of abstraction gauge.
Its multi-level meter shows continuous camera depth and the nearest authored
name, with abstract above concrete. A sole level shows its name and no travel
track. The gauge contains no controls or tab stops and allows wheel input through
to the canvas. Separate Go to level navigation delegates to the distinct camera
request, retains camera center and geometric focus, and reflects zoom/Home/Fit.
A Go button also makes a one-level anchor reachable after ordinary physical zoom.

Pinned focused server/abstraction/JavaScript tests passed. The Chromium gauge
check passed on ordinary, one-level and multi-level boards, including renamed
names, pointer input over the gauge, frame-focus independence, light/dark and
narrow bounds. Screenshots were inspected; a narrow provenance/toolbar overlap
was fixed only on abstraction boards, and that follow-up check passed. The first
Fit test incorrectly expected depth zero; it now checks camera-derived depth
and the nearest name, since fitting the board can land between anchors.

These automated observations do not establish physical pinch, human assumptions
or pass the experience checkpoint. Actual hardware observations remain required
before that review; the user authorized continued implementation.

## Independent runtime review follow-up

The independent runtime review found the server-rendered meter maximum was the
level count before JavaScript corrected it. MaxLevelIndex now supplies the same
zero-based maximum in the initial HTML. Shared whiteboard rendering/server
checks passed (focused suite 10.586s), and the cross-browser navigation matrix
passes. This corrects initial accessibility metadata without adding an
independent gauge state or changing the preserved human expectation.
