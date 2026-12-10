# Wire selected-level output into exports and saved slide assets {#task-overview}

Deliver the existing story `author-abstraction-ranges` through the bounded change below. This
is planned implementation, not a claim that the behavior already exists.

## Starting point and intended change {#current-and-change}

Add selected-level whiteboard export and route static slide/thumbnail assets through the shared renderer. Interactive named boards and Plan Data Model canvas explicitly request interactive mode through their distinct builders.

Inspected baseline integration points (not proof of future behavior):

- `internal/requirements/whiteboard.go:437-458` — Existing resolved whiteboard rendering seam.
- `internal/cli/diagram_whiteboard.go:31-87` — Current command dispatch accepts complete board publication, not focused abstraction edits.
- `internal/cli/diagram.go:103-124` — Existing complete diagram transaction retains the source alongside slide metadata.
- `internal/server/plan_model.go:87-112` — Independent Plan Data Model composition/whiteboard builder.

## Implementation {#implementation}

1. Add proposed whiteboard export --id ID [--level ID] --output FILE.svg and discoverable grammar/help; selection does not edit the authored initial level or content pins.
2. Use static selected-anchor output for saved slide assets/thumbnails and replay-compatible previews; retain all abstraction metadata in saved source.
3. Verify requirements.resolveWhiteboard and server.makePlanModelView independently, including cache keys that depend on output selection. Do not assume both rendering surfaces share the same server entry point.

## Dependencies and human input {#dependencies}

Phase: `static-consumers`. Dependencies: selected-level-svg, author-abstraction-cli.
Relevant slides: authoring-flow, compatibility, execution. Applicable human input:
existing-sagas, discoverable-cli. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/cli ./internal/requirements ./internal/server -run 'Test(Whiteboard|Diagram|Slide|Abstraction)'
```

Both interactive whiteboard paths retain derived metadata; exports/slides/thumbnails show exactly one level and full source data remains unchanged.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

1.5 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.
