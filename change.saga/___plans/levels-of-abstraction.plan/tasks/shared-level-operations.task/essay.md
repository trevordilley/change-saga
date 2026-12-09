# Add shared operations for named abstraction levels {#task-overview}

Deliver the existing story `name-abstraction-levels` through the bounded change below. The
completion evidence below records what is implemented and verified.

## Starting point and intended change {#current-and-change}

Extend diagram.Operation/Edit and its installed Contract with level-add, level-rename, level-move and level-remove. Both slide and whiteboard editing use this one operation array, not a separate replacement dialect. Review the operation shapes at contract-review before implementing them.

Inspected baseline integration points (not proof of future behavior):

- `internal/diagram/edit.go:11-45` — Existing strict operation structure and clone-before-edit entry point.
- `internal/diagram/model.go:498-548` — Offline installed diagram contract to extend.

## Implementation {#implementation}

1. Use stable IDs, before for ordering, and strict set payloads for name/zoom. Names never become keys; one-level registries are valid.
2. Apply a batch to a clone and validate its final registry/reference graph atomically. Removing the last level requires an explicit complete source edit rather than silently inventing a level; invalid moves/deletions report affected references.
3. Expose discoverable examples and contract vocabulary; preserve all geometry, endpoints, evidence and unrelated source metadata.

## Dependencies and human input {#dependencies}

Phase: `authoring-levels`. Dependencies: metadata-contract, validate-abstraction-graph.
Relevant slides: authoring-flow, execution, relationships. Applicable human input:
discoverable-cli, ai-mergeable-sagas, existing-sagas. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/diagram ./internal/cli -run 'Test(AbstractionLevelOperations|Contract|Spec)'
```

Rename preserves IDs and references; deliberate add/move/remove batches have reproducible results and invalid edits leave the source unchanged.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

2 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Implementation evidence {#implementation-evidence}

`196db89d` implements the reviewed level operation shapes and strict payload
checks. `0475a148` completes the shared operation dispatch. Focused operation and
contract/spec tests passed; the later public CLI parity check also passed.
Rename/move retain stable IDs and all geometry/evidence; invalid final graphs
leave the input unchanged.

The final Go 1.26.6 diagram, CLI, requirements, server and grammar suites
passed. These observations do not pass the next human checkpoint or establish
the human Assumptions and Expectations. Original baseline pins remain exact.
