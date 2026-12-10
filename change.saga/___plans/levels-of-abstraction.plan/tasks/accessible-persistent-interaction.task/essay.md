# Preserve focus and live prototype state across abstraction changes {#task-overview}

Deliver the existing story `retain-diagrams-across-depths` through the bounded change below. The
completion evidence below records the implemented reader behavior.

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

## Implementation evidence

`fae0c32d` transfers pointer/tab ownership at the shared midpoint, makes inactive
paint and HTML prototype panels inert, and returns lost focus to the canvas.
The level status changes only when the nearest named level changes. Membership
uses a current accessible description and restores pre-existing ARIA references
when it closes. Prototype host labels expose membership without intercepting app
input; read-only membership cards allow input through while native actions remain
clickable. Existing app and Navigate canvas ownership remain distinct.

Positive-opacity iframe sessions retain their nodes and state; semantic source
and frame gates combine with existing geometric offscreen unloading. The fixture
now contains child counters in mapped/frozen repeated sources, so this policy is
exercised on actual nested appearances rather than a mocked gate.

All 11 Chromium abstraction/prototype tests passed together, including midpoint
focus/tab transfer, one named announcement per change, reduced motion, root and
nested counter identity/state, positive-opacity inert sessions, zero-opacity
unloading, host-label membership, embed/navigation input, a scan with no serious
accessibility violations, and legacy hidden/offscreen/stale/missing/provider
behavior. Final Go 1.26.6 focused diagram/server tests and Node 22.22.3 typecheck
passed. The updated retained-fixture smoke test also passed.

The full run exposed three issues beyond the initial focused checks: a renamed
fixture shared mutable level objects with later tests; overlay wrapping canceled
focus flights; and ignoring zero-size camera observations also prevented hidden
iframe unloading. Fixture registries are now copied, only actual viewport size
changes cancel flights, and hidden-session cleanup preserves the camera. The
legacy regressions passed after those repairs. A host-label membership card also
blocked the adjacent Focus control; read-only card paint now passes pointer input
through, and the real control/counter checks passed.

This completes software integration up to experience review. Actual physical
mouse/touchpad and Safari observations, intuitive feel and human assumptions are
still unverified. No human checkpoint is passed by these tests or Task status.

## Hidden hover regression follow-up

The user reported mouseovers for elements outside the current abstraction level.
A real-pointer Chromium regression reproduced hidden root connections at computed
opacity 0.07 instead of 0: relationship trace CSS overrode the SVG semantic
opacity attribute. Trace owners and edges now require current visibility and
interaction eligibility. Trace opacity multiplies the scene opacity, retaining
zero and partial fades. Each edge defaults its own multiplier so containing
source opacity is not inherited and applied twice.

Hidden frame/source clicks are consumed before focus or global documentation
handlers; membership inspection also rejects abstraction-inactive targets.
The expanded regression checks real hover, keyboard tracing, hidden plain/nested
source elements, inactive frame clicks and both active/muted partial fades. It
passes in Chromium, Firefox and WebKit (3 cases, 21.5s). Four focused Chromium
legacy-trace/projection/membership/focus cases also passed (16.1s); focused Go
lifecycle/runtime checks passed (0.268s) and Node typecheck passed. This records
a specific reproduced defect and its software checks, not physical gesture/feel
proof or a human acceptance pass. Authored documents and exact pins are untouched.
