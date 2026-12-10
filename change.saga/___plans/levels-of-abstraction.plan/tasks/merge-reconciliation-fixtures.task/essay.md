# Demonstrate schema-guided reconciliation of conflicting diagram edits {#task-overview}

Deliver the existing story `author-abstraction-ranges` through the bounded change below. This
is planned implementation, not a claim that the behavior already exists.

## Starting point and intended change {#current-and-change}

Exercise base/ours/theirs reconciliation using the shared level/range operations, schema and complete source workflow. Independent-Saga identity consolidation remains unconfirmed; no static-export dependency is required to test merge semantics.

Inspected baseline integration points (not proof of future behavior):

- `internal/diagram/model.go:230-261` — Strict decoding and canonical encoding; omitted optional metadata must remain absent.
- `internal/diagram/model.go:266-281` — Validation is the structural check, not an intent oracle.
- `internal/requirements/whiteboard.go:326-342` — Current publication already preserves ambiguous legacy inputs rather than choosing a head.

## Implementation {#implementation}

1. Merge compatible level rename and range/edge additions without changing stable IDs or exact source pins.
2. Cover conflicting level removal/order, summary/frame adjacency, map clamping/frozen modes and bounds. Structural diagnostics expose invalid combinations; contradictory schema-valid meaning still needs human intent.
3. Provide a recorded AI exercise that reads all inputs and preserves both contributions, validates and renders resulting levels using available domain helpers. Do not claim the broader human merge assumption is proved by branch fixtures alone.

## Dependencies and human input {#dependencies}

Phase: `verification`. Dependencies: author-abstraction-cli, inspect-abstraction-metadata.
Relevant slides: compatibility, merge-safety. Applicable human input:
existing-sagas, ai-mergeable-sagas, discoverable-cli. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/diagram ./internal/cli -run 'TestAbstractionMerge'; use the documented reconciliation exercise on the saved fixtures
```

Saved fixture results and actual AI exercise evidence distinguish mechanical validity, semantic uncertainty and unresolved independent-Saga scope.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

2 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Verification evidence (2026-12-09)

Saved base/ours/theirs/result inputs cover compatible stable-ID rename plus
range/node/edge additions, conflicting removal/order, summary/frame adjacency,
map order and region bounds. The implementation agent read the complete inputs
and authored merged.json, retaining both contributions and every source pin.
Focused diagram tests pass, render every resulting level and assert no mutation.

The exercise is recorded in merge-reconciliation-exercise.md. A schema-valid
Services versus Storage boundaries name conflict is deliberately left unresolved;
validation cannot choose product meaning. The controlled child resolver tests
exact reference preservation, not remote availability. Independently authored
Saga identity consolidation remains unconfirmed, and the broader human merge
assumption is not marked supported.
