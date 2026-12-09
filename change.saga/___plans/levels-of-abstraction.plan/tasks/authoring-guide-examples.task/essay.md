# Publish tested CLI examples for intuitive multi-level diagrams {#task-overview}

Deliver the existing story `name-abstraction-levels` through the bounded change below. This
is planned implementation, not a claim that the behavior already exists.

## Starting point and intended change {#current-and-change}

Publish tested operation-oriented examples across the same slide/board editing vocabulary. Cover zero/one/many levels, frame ownership and optional maps, physical zoom versus semantic depth and fixed legacy presentation.

Inspected baseline integration points (not proof of future behavior):

- `internal/diagram/model.go:498-548` — Installed diagram contract is the existing offline discovery surface.
- `internal/cli/diagram_whiteboard.go:31-87` — Current command dispatch accepts complete board publication, not focused abstraction edits.
- `internal/cli/spec_whiteboard_test.go:50-77` — Existing help/spec alignment checks.

## Implementation {#implementation}

1. Demonstrate level-add/rename/move/remove and range/expand/map operations in one shared array through diagram edit and whiteboard abstraction edit; include dry run and expected-digest conflicts.
2. Show one-level authoring, a frozen rich source, mapped last-level clamping, explicit host summary/frame replacement, bounded geometry and effective connection membership.
3. Align installed grammar, spec/schema, repository skill help and a runnable workflow. Record fresh AI authoring observations rather than assuming JSON batch support alone is discoverable.

## Dependencies and human input {#dependencies}

Phase: `verification`. Dependencies: author-abstraction-cli, inspect-abstraction-metadata, static-consumer-wiring.
Relevant slides: authoring-flow, execution, merge-safety. Applicable human input:
existing-sagas, ai-mergeable-sagas, discoverable-cli. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/cli -run 'Test(WhiteboardAbstraction|SpecWhiteboard|AbstractionExamples)'
```

Every example is accepted by the implemented shared grammar and produces the documented visible levels and diagnostics without a second authoring dialect.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

1.5 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Verification evidence (2026-12-09)

The committed-style runnable corpus under examples/levels-of-abstraction uses
one shared operation array through public whiteboard and saved-slide adapters.
Tests cover add/rename/move/remove, range/expansion edits and clearing/repair,
expected-digest conflicts and dry run, plus actual registered rich-source map
and freeze operations with unchanged exact pins. Installed help and the
repository diagram reference describe export, camera/depth separation, fixed
legacy detail and limits. The focused CLI suite passed and the broad CLI suite
passed (176.005s).

These are observations by the implementing agent and executable examples.
A fresh AI's authoring/discoverability observations have not been collected;
passing parser tests alone does not establish that required outcome. This Task
stays in progress for that observation; the original human statement stays
unverified.
