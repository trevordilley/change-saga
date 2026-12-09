# Calculate physical zoom and reversible abstraction depth {#task-overview}

Deliver the existing story `follow-depth-specific-connections` through the bounded change below. This
is planned implementation, not a claim that the behavior already exists.

## Starting point and intended change {#current-and-change}

Implement pure shared camera/depth/projection math in proposed domain helpers, with matching Go/browser vectors. R = authored viewport width or root document width; W = normalized camera world width; semantic zoom R/W is independent of fit insets and screen scale.

Inspected baseline integration points (not proof of future behavior):

- `internal/diagram/render.go:20-23` — Render options currently have only title/description; projection is a new domain helper.
- `internal/server/whiteboard_script.go:430-483` — Existing pointer-anchored zoom, keyboard zoom and wheel normalization must remain the input path.

## Implementation {#implementation}

1. Use W=R/anchor for initial/Home/named jumps. Normalize view height to W*viewportHeight/viewportWidth; resize preserves world center/W and never invokes Fit/Home. One level always yields semantic depth zero while physical camera zoom continues.
2. Use one limit helper: existing document-based base bounds expanded for valid anchor widths and explicit Fit. Zoom smoothly from an outlying Fit instead of snapping to a clamp. Validate positive finite derived widths and handle zero-sized viewport observations without movement.
3. Use log-anchor interpolation, endpoint clamping, 0.4-level smoothstep fades and midpoint interaction ownership. Apply min(own, endpoint, inherited frame gate) for connections. Static anchors and reduced motion use the same contract.

## Dependencies and human input {#dependencies}

Phase: `projection`. Dependencies: validate-abstraction-graph.
Relevant slides: camera, crossfade, outcome, zoom-contract. Applicable human input:
existing-sagas, intuitive-zoom. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/diagram -run 'TestAbstractionProjection'
```

Shared vectors cover Home and Fit, wide/tall resize, single-level constants, no zoom jump at clamp entry, reverse travel, persistent opacity and endpoint/frame-gated edge visibility.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

1.5 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Implementation evidence {#implementation-evidence}

Implementation commit: `9aaa1320` adds the Go camera/depth/opacity projector,
embedded pure JavaScript counterpart and shared JSON vectors. The verbose
`TestAbstractionProjection` run passed all four tests, including the actual Node
parity test (not skipped). The final full diagram suite also passed. Shared
vectors cover R-based non-first Home under wide/tall viewports, resize preserving
world width/center, zoom from a wide Fit, pointer anchoring, exact named jumps,
constant single-level depth, reverse fades, map clamping, endpoint gating and
midpoint interaction transfer. Existing CLI/server regression suites passed.

Browser input, Safari gesture delivery, accessibility/focus behavior, prototype
state retention and subjective zoom feel remain unverified and assigned to later
Tasks. These pure domain checks do not pass a checkpoint or establish the human
Assumptions and Expectations. Original baseline code pins remain intact.
