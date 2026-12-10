# Prove old Sagas and gradual adoption remain compatible {#task-overview}

Deliver the existing story `author-abstraction-ranges` through the bounded change below. This
is planned implementation, not a claim that the behavior already exists.

## Starting point and intended change {#current-and-change}

Prove old data remains usable without migration and selected-board adoption is incremental. Distinguish intentional shared camera changes (resize and authored-level Home semantics) from accidental content/pin/presentation regressions.

Inspected baseline integration points (not proof of future behavior):

- `internal/diagram/model.go:230-261` — Strict decoding and canonical encoding; omitted optional metadata must remain absent.
- `internal/diagram/composition_test.go:184-235` — Existing compatibility test to extend with real invariants.
- `internal/requirements/whiteboard.go:321-374` — Publication validates and resolves a board under the Saga lock before writing current content.

## Implementation {#implementation}

1. Hash authored files around open/get/query/describe and unrelated saves; ordinary boards retain metadata absence, exact IDs/pins and legacy overview/detail presentation.
2. Opt in one board with one or several levels; check omitted ranges, fixed detailed legacy-field precedence and diagnostics without dropping saved fields or rewriting pinned sources.
3. Compare static legacy output and supported schema loading to the pre-feature baseline. Separately assert the revised camera requirements on ordinary boards instead of demanding the old implicit-resize refit behavior. Unsupported new metadata remains a visible old-reader failure.

## Dependencies and human input {#dependencies}

Phase: `verification`. Dependencies: static-consumer-wiring, accessible-persistent-interaction.
Relevant slides: compatibility, zoom-contract. Applicable human input:
existing-sagas. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/diagram ./internal/requirements ./internal/cli -run 'Test(AbstractionCompatibility|WhiteboardAbstraction|CompositionValidationAndCompatibility)'
```

Compatibility evidence proves data preservation and no whole-Saga rewrite, while explicitly acknowledging the required camera reconciliation instead of falsely promising identical navigation.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

2 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.
