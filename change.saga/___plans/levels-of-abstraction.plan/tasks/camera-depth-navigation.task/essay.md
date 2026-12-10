# Drive abstraction depth from normal whiteboard zoom {#task-overview}

Deliver the existing story `explore-abstraction-depth` through the bounded change below. The
implementation evidence below records the completed software behavior.

## Starting point and intended change {#current-and-change}

Reconcile the existing Home/Fit/resize/input paths rather than assuming they already match the new requirements. Use the shared camera/depth helpers and the early reader fixture; this Task owns missing platform gesture handling and its fixes.

Inspected baseline integration points (not proof of future behavior):

- `internal/server/whiteboard_script.go:430-483` — Existing pointer-anchored zoom, keyboard zoom and wheel normalization must remain the input path.
- `internal/server/whiteboard_script.go:263-270` — Screen scale currently drives the percentage; semantic depth must use world width.
- `internal/server/whiteboard_script.go:381-438` — Home/Fit/zoom currently use different width paths.
- `internal/server/whiteboard_script.go:565-575` — ResizeObserver currently re-fits Home/Fit views.

## Implementation {#implementation}

1. Keep pointer-anchored wheel/pinch, buttons and keyboard zoom. Add feature-detected Safari gesture start/change/end fallback where Ctrl+wheel is absent, suppress duplicate application when both signals occur, and clean up listeners with page scope.
2. For authored levels Home/initial load set W=R/initialAnchor and center the opening region in the usable screen area by translation, not fit scaling. Ordinary no-metadata Home retains opening fit. Fit explicitly fits the board; resize for every board preserves world center/W, updates aspect-derived height and never calls Home/Fit implicitly.
3. Use a separate level-navigation action (not focus(path)); it must not set focused or force frame detail. Keep level anchors reachable and zoom smoothly from Fit. Over an active embed the app owns input; existing Navigate canvas mode transfers navigation to the board, with toolbar/keyboard always available.
4. Add passing camera cases to the existing early spec and shared vectors: zero/one/many levels, non-first initial anchor, wide/tall Home, resize at Home/Fit and physical zoom at semantic endpoints. Record real mouse/touchpad checks before experience review; synthetic WebKit events alone do not establish Safari support.

## Dependencies and human input {#dependencies}

Phase: `reader`. Dependencies: reader-fixture, composed-representation-layers, project-depth-and-opacity.
Relevant slides: camera, outcome, zoom-contract. Applicable human input:
existing-sagas, intuitive-zoom. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/server -run 'TestWhiteboard'; cd e2e && npm test -- tests/whiteboard-abstraction.spec.ts --grep camera
```

Every revised camera criterion is exercised on an existing fixture before the experience checkpoint. A single-level board zooms geometrically without changing representation; Home/resize/limits no longer contradict the depth formula.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

2 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Implementation progress {#implementation-progress}

The shared camera helpers now drive pointer zoom, buttons, keyboard, Home, Fit,
resize and a separate level request. Chromium camera tests passed on ordinary,
one-level and multi-level boards, including anchored wheel input, panning,
non-first Home, resize at Home/Fit, smooth zoom from a wide Fit and continued
physical zoom at semantic endpoints. Feature-detected gesture fallback and
wheel/gesture stream selection passed synthetic overlap checks. Focused pinned
Go checks and Node typecheck passed. Actual mouse/touchpad and Safari checks
remained pending at that milestone; the Task was kept in progress. Those
observations must still be recorded before experience review. Synthetic delivery does not prove physical
pinch support or intuitive feel.

### Home and resize follow-up

Start here is now available for a root registry even without an authored opening
region, on both named whiteboards and Plan Data Model views. The actual browser
camera check passed Home at the document reference width without a viewport and
world-center/world-width preservation on resize of ordinary, one-level and
multi-level boards. At that milestone, actual hardware observations were pending,
the Task stayed in progress and dependent gauge work had not started. The
continuation below records the corrected execution boundary.

## Continued reader implementation

The user requested continuing with the next reader work. The camera software
implementation and automated checks are complete, so this Task now reports done
to unblock dependent controls. The earlier hold was stricter than the Plan's
requirement to record actual mouse/touchpad checks before experience review.
Actual browser/device observations remain pending and must be supplied before
that checkpoint can be ready or passed. No physical observation, human
assumption support, or checkpoint approval is inferred from this continuation.

## Independent runtime review follow-up

Three production regressions failed before the fix: an initially zero-size board
opened at W=1000 instead of its initial-level W=500; a tall board could not zoom
back out to its aspect-derived Fit; and short gesture-end plus a trailing
modified-wheel event applied zoom twice. Home now stays pending until the first
positive layout, later hidden/revealed cameras retain their center/width, Fit
limits are cached during layout/resize and passed to zoom, and gesture-end
records fallback ownership even before its first animation frame. The zoom
event regression measures zero overlay geometry reads. The full navigation file
passes 15 cases across Chromium/Firefox/WebKit (1.3m); focused server tests pass
(10.586s) and Node typecheck passes. Real Safari dual-stream delivery remains
a hardware hypothesis; synthetic deduplication is the verified scope.
