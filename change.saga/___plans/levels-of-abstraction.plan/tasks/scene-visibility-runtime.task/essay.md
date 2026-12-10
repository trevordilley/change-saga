# Project diagram and connection visibility in the browser {#task-overview}

Deliver the existing story `follow-depth-specific-connections` through the bounded change below. This
is planned implementation, not a claim that the behavior already exists.

## Starting point and intended change {#current-and-change}

Implement browser range projection from the compiled index with exactly the fixed presentation and source ownership used by static output. No visibility/detail_scale/scale<.6, automatic frame/field summaries or collapsed-ancestor edge promotion may run as a second abstraction system.

Inspected baseline integration points (not proof of future behavior):

- `internal/server/whiteboard_script.go:263-310` — Current scale/focus detail selection and group visibility can hide descendants during expansion.
- `internal/diagram/composition_render.go:181-216` — Current connection overview promotion must be bypassed for explicit abstraction representations.
- `internal/server/whiteboard_script.go:348-354` — Existing overview/detail decoration scale gate must be disabled in abstraction mode.

## Implementation {#implementation}

1. Index representations once and project in the existing animation frame. Keep geometric wrappers alive; multiply imported content by its semantic frame gate. Do not reload sources or recreate retained SVG on zoom.
2. Use frozen child opening levels when maps are absent; interpolate mapped child depth and clamp through frame end when maps exist. A one-level host/source is constant. Gate legacy source appearances to a fixed detailed view.
3. Add passing projection cases to the early spec now, including local and frame expansion, world-region preservation, legacy-field precedence, effective edge opacity and reverse travel. Leave focus/prototype cleanup to accessible-persistent-interaction.

## Dependencies and human input {#dependencies}

Phase: `reader`. Dependencies: reader-fixture, composed-representation-layers, project-depth-and-opacity.
Relevant slides: camera, compact-control, crossfade, outcome. Applicable human input:
existing-sagas, intuitive-zoom. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/server -run 'TestWhiteboard'; cd e2e && npm test -- tests/whiteboard-abstraction.spec.ts --grep projection
```

Browser values match shared vectors; no competing screen-scale visibility remains in abstraction mode, no empty mapped frames occur, and persistent content is unchanged solely from zoom.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

2 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.
