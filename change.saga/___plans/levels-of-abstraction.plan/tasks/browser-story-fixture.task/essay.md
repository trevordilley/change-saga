# Verify containment, persistence and connections in the browser {#task-overview}

Deliver the existing story `reveal-contained-diagrams` through the bounded change below. This
is planned implementation, not a claim that the behavior already exists.

## Starting point and intended change {#current-and-change}

Extend e2e/tests/whiteboard-abstraction.spec.ts and the representative helper already created by reader-fixture; do not create the first fixture here. Camera/aspect/gauge navigation matrices are owned by browser-zoom-acceptance.

Inspected baseline integration points (not proof of future behavior):

- `e2e/tests/whiteboard-navigation.spec.ts:610-645` — Existing browser fixtures exercise native element hover/focus and wheel-driven camera changes.
- `e2e/tests/whiteboard-prototypes.spec.ts:47-104` — Existing browser coverage checks live iframe identity, state, camera alignment and accessible navigation.
- `e2e/playwright.config.ts:1-27` — Existing browser projects, timeouts and screenshot/trace configuration.

## Implementation {#implementation}

1. Extend production reader checks for all containment/region/reverse criteria, retained content and prototype state, connection ranges/endpoints and new connections on persistent Identity.
2. Cover mapped/frozen nested/repeated sources, summary-to-frame geometry, one-level rich imports, legacy visibility precedence and membership on plain/nested elements and edges.
3. Capture light/dark and narrow/desktop evidence and run supported browser projects. Functional Tasks already added their positive cases before experience review; this Task adds regression/negative scene coverage and documents actual limits.

## Dependencies and human input {#dependencies}

Phase: `verification`. Dependencies: reader-fixture, accessible-persistent-interaction, static-consumer-wiring.
Relevant slides: compatibility, execution. Applicable human input:
existing-sagas, intuitive-zoom, compact-depth-and-membership. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
cd e2e && npm run typecheck && npm test -- tests/whiteboard-abstraction.spec.ts tests/whiteboard-prototypes.spec.ts
```

Scene criteria have reproducible browser evidence using the same pre-checkpoint fixture; navigation coverage is neither duplicated nor left until this Task.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

1.5 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Verification evidence (2026-12-09)

The production scene regression now compares summary/frame world regions and
contained child bounds across forward and reverse travel; persistent Identity
keeps its world bounds and DOM identity. Every CLI-selected static anchor is
compared to the active interactive reduced-motion projection, including edge
endpoints. The Details control cannot resurrect inactive summary/edge paint or
hide fixed detailed fields. Complete saved source and initial level remain intact.

The nine scene tests ran in Chromium, Firefox and WebKit: the first run passed
25/27 cases; two WebKit failures exposed fractional synthetic wheel rounding at
an exact midpoint. The browser tests now cross to depth .505 and check
complementary near-half opacity; exact midpoint math remains covered by shared
Go/JavaScript vectors. The six projection/focus cases then passed in all three
engines. Other cases passed in the original run, including the new region/static
parity test. Earlier Chromium prototype tests passed as recorded in
experience-review.md. Light/dark and desktop/narrow captures are produced by the
gauge and scene specs. These are automated browser observations, not physical
hardware or human intuitive-feel proof.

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
