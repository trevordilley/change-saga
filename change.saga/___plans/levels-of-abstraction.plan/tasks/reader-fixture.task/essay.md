# Create the representative board and browser spec before reader integration {#task-overview}

Deliver the existing story `explore-abstraction-depth` through the bounded change below. This
is planned implementation, not a claim that the behavior already exists.

## Starting point and intended change {#current-and-change}

Create e2e/support/abstraction-fixture.ts and e2e/tests/whiteboard-abstraction.spec.ts now, before camera/runtime Tasks. This is a production-reader fixture and initial smoke test, not a new exploratory prototype or a late verification prerequisite.

Inspected baseline integration points (not proof of future behavior):

- `e2e/tests/whiteboard-navigation.spec.ts:1-40` — Existing deterministic fixture publication and pinned repeated-source pattern.
- `e2e/tests/whiteboard-prototypes.spec.ts:47-70` — Current live counter fixture and server-opening pattern.

## Implementation {#implementation}

1. Publish zero-metadata, one-level and four-level boards, a non-first opening level with an authored viewport, persistent Identity, a bounded summary/frame expansion, mapped and frozen repeated sources, metadata-free nodes/edges and a live counter.
2. Export fixture helpers and add passing setup/publication/interactive-metadata smoke checks. Functional Tasks add their own camera/projection/membership scenarios to this existing spec as they implement them.
3. Keep stable fixture IDs and exact source pins. Provide a reproducible local route for the subsequent user experience checkpoint.

## Dependencies and human input {#dependencies}

Phase: `reader-fixture`. Dependencies: composed-representation-layers, author-abstraction-cli.
Relevant slides: execution, zoom-contract. Applicable human input:
intuitive-zoom, existing-sagas, compact-depth-and-membership. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
cd e2e && npm run typecheck && npm test -- tests/whiteboard-abstraction.spec.ts --grep fixture
```

Fixture data validates and loads before any reader Task runs; the experience review can use this board without waiting for a later verification phase.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

1 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.
