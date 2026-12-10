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

The runnable corpus under examples/levels-of-abstraction uses
one shared operation array through public whiteboard and saved-slide adapters.
Tests cover add/rename/move/remove, range/expansion edits and clearing/repair,
expected-digest conflicts and dry run, plus actual registered rich-source map
and freeze operations with unchanged exact pins. Installed help and the
repository diagram reference describe export, camera/depth separation, fixed
legacy detail and limits. The focused CLI suite passed and the broad CLI suite
passed (176.005s).

These are observations by the implementing agent and executable examples.
At the initial handoff, separate authoring observations had not yet been
collected; parser success was not treated as discoverability evidence.

The parent reviewer subsequently performed an actual first whiteboard-authoring
attempt through help and the README in a disposable Git/Saga fixture. The exact
report and its limitations are preserved in parent-authoring-observation.json
and explained in parent-authoring-observation.md. Publish/describe/dry-run/edit/
stale rejection/explicit and default export behaved as documented, including
unchanged authored bytes after rejection/dry run and stable IDs. The review found and
prompted correction of export missing from top-level usage.

This Task now reports complete implementation plus a separate reviewer
observation. That reviewer had conversation context and was not a newly spawned
blind agent; no independent saved-slide, rich-map or hardware observation is
claimed. Automated adapter/map checks stay distinct. The broader human
discoverability statement remains unverified and no checkpoint is passed.

After the discovery correction, focused help/spec/export/example CLI checks passed
(1.445s). Saga validation retained zero errors and exactly the same 269 existing
warning records. All appended code pins match their exact committed line ranges.

## Portable installed guidance follow-up

The user's binary/install-skill question exposed a portability gap: the short
installed reference linked to repository-only examples. The binary now embeds a
self-contained levels-of-abstraction reference with complete source and shared
operations, digest/dry-run steps, selected export, source-map ownership and
reader behavior. SKILL.md routes abstraction tasks directly to that reference.
The CLI help points to install-skill; users do not need the source checkout.

The packaging/command/installed-route checks and real installed-input workflow
test passed with Go 1.26.6 (1.377s). The workflow extracts JSON from the embedded
skill, publishes it, edits with the observed digest, checks/inspects it and
exports actual detail SVG from temporary files. Dry-run hashes remain unchanged.
The skill command checker now recognizes intermediate grammar families such as
whiteboard abstraction, while still requiring declared leaves/flags. This is
automated package/CLI evidence, not a new human assumption or gate assessment.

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
