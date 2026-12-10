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

## Implementation evidence

Whiteboard export now accepts --id, optional stable root --level and --output
FILE.svg. It uses exact resolved composition, emits portable SVG without viewer
font URLs, refuses destinations inside the Saga, and atomically replaces only
the requested external file. Unknown levels leave an existing output untouched.
No selected level or camera state is persisted. Selection is rendered afresh,
so sequential exports cannot reuse another level's output. Both named-board and
Plan Data Model builders explicitly retain Interactive mode.

Saved slide assets use the default static initial/first selection while keeping
complete source, Items, code evidence and criterion pins. The actual shared-CLI
parity regression exposed missing selected-out Item IDs in the static SVG.
Transaction validation now passes its source pin through and admits only known
inactive semantic elements from a verified complete source; absent/active IDs and
bad source digests remain rejected. Typed opted-in ERD bindings are validated
against their complete source, and regenerated SVG digests verify selected assets;
manual/legacy visual binding checks remain unchanged.

Requirements/server focused checks passed, including retained inactive bindings
and portable visual policy. Targeted public export, slide transaction, shared CLI
parity and Saga source-selector checks passed after the integration fix. The
source-preserving export test hashes all Saga files and verifies the destination
is unchanged after failed selection. The full broader suite is still part of the
subsequent verification work; no human assumption is established here.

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
