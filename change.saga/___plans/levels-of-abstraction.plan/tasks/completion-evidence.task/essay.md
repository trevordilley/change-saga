# Assemble story and assumption evidence for final human review {#task-overview}

Deliver the existing story `see-and-select-abstraction-level` through the bounded change below. This
is planned implementation, not a claim that the behavior already exists.

## Starting point and intended change {#current-and-change}

Assemble evidence for the revised seven stories and 30 criteria, four original human Assumptions and the gauge Expectation. The schema validation result is not proof of product behavior, intuitive feel or human acceptance.

Inspected baseline integration points (not proof of future behavior):

- `CONTRIBUTING.md:93-108` — A format change requires spec/schema/code/tests and a compatibility note together.
- `e2e/tests/whiteboard-prototypes.spec.ts:47-104` — Existing browser coverage checks live iframe identity, state, camera alignment and accessible navigation.

## Implementation {#implementation}

1. Collect exact commits, focused unit/CLI/browser results, camera vectors and actual mouse/touchpad/experience-review observations. Distinguish the required camera changes from old-data compatibility checks.
2. Map every revised criterion to its actual evidence, including one-level boards, Home/Fit/resize, gauge/menu separation, all-element membership and frame-map behavior. Reassess assumptions only from observations, preserving their original statements.
3. Prepare final human checkpoint evidence and Format compatibility notes. Keep independent-Saga merge scope visibly unverified until confirmed; do not pass human checkpoints or assert delivery automatically.

## Dependencies and human input {#dependencies}

Phase: `handoff`. Dependencies: legacy-adoption-regressions, merge-reconciliation-fixtures, browser-story-fixture, browser-zoom-acceptance, authoring-guide-examples.
Relevant slides: execution, merge-safety. Applicable human input:
existing-sagas, intuitive-zoom, ai-mergeable-sagas, discoverable-cli, compact-depth-and-membership. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
change-saga validate --json change.saga; change-saga plan guide --plan levels-of-abstraction change.saga; inspect the focused test reports and the user’s recorded experience review
```

The reviewer can trace all current requirements to observed results and see remaining uncertainty; none is declared met merely by green validators or done Tasks.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

1 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.
