# Verify one-level and multi-level whiteboard camera behavior {#task-overview}

Deliver the existing story `explore-abstraction-depth` through the bounded change below. This
is planned implementation, not a claim that the behavior already exists.

## Starting point and intended change {#current-and-change}

Extend the early shared fixture with a focused navigation acceptance matrix in e2e/tests/whiteboard-abstraction-navigation.spec.ts. Functional reader Tasks already own positive checks; this Task owns the cross-state/aspect/input regression matrix.

Inspected baseline integration points (not proof of future behavior):

- `internal/server/whiteboard_script.go:381-438` — Baseline Home/Fit/zoom currently use different scaling paths.
- `internal/server/whiteboard_script.go:565-575` — Baseline ResizeObserver invokes Home/Fit implicitly.
- `e2e/playwright.config.ts:1-27` — Existing three browser projects and supported test harness.

## Implementation {#implementation}

1. Check zero/one/many levels, wide/tall viewports, non-first initial anchors, Home versus Fit, resize at Home/Fit, normal pan, pointer anchoring and smooth zoom from a wide Fit or semantic endpoint.
2. Check the read-only gauge and separate named-level action without frame focus; assert a one-level board never changes abstraction representation solely from zoom.
3. Run supported Chromium/Firefox/WebKit projects and record actual mouse/touchpad checks on the supported device/browser setup. Distinguish synthetic events from real Safari pinch; camera-depth-navigation owns any missing gesture handling before the experience gate passes.

## Dependencies and human input {#dependencies}

Phase: `verification`. Dependencies: camera-depth-navigation, compact-widget-membership, reader-fixture.
Relevant slides: zoom-contract. Applicable human input:
existing-sagas, intuitive-zoom, compact-depth-and-membership. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
cd e2e && npm run typecheck && npm test -- tests/whiteboard-abstraction-navigation.spec.ts
```

Every revised zoom criterion has an observable test result, with real gesture evidence and any platform limits stated rather than inferred from synthetic wheel success.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

1.5 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Verification evidence (2026-12-09)

The wide (1600×700) and tall (940×1100) matrix passes for ordinary, one-level and
multi-level boards in Chromium, Firefox and WebKit: six cases passed. It checks
Home's exact authored anchor/usable center, Home/Fit resize world center and width,
complete Fit bounds, keyboard and pointer-anchored modified-wheel zoom, constant
single-level paint, named-level navigation independent of frame focus, and
continued physical zoom at the semantic endpoint. Positive pan and gesture
stream deduplication checks remain in the shared scene spec.

Actual physical mouse/touchpad device/browser observations have not been
supplied. WebKit automation is not physical Safari pinch evidence. The user's
experience-review approval is preserved separately and is not used to invent
those details. This Task stays in progress pending the required observation.

## Independent runtime review follow-up

The user said “feels pretty good” after using the updated feature and requested
independent Claude reviews. This is positive human feedback without supplied
browser/device details or a claim of all required gesture coverage. Task state
and human assumption assessments remain unchanged.

The runtime review prompted three failing-then-passing production regressions:
zero-size initial Home, zoom-out back to a wide Fit, and short gesture-end
trailing-wheel deduplication. The complete wide/tall plus new-edge-case file
passes 15 cases in Chromium/Firefox/WebKit (1.3m), including later hide/reveal
camera preservation and a zero-overlay-read zoom check. Hardware-specific
observations are still pending; runtime-review-followup.md records review
dispositions separately from actual browser evidence.
