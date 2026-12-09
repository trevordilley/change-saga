# Validate ranges, expansion boundaries and connection overlap {#task-overview}

Deliver the existing story `author-abstraction-ranges` through the bounded change below. This
is planned implementation, not a claim that the behavior already exists.

## Starting point and intended change {#current-and-change}

Validate stable level IDs, finite positive ordered anchors, finite derived anchor widths R/zoom, range references, inclusive order and acyclic adjacent expansion. R is viewport.width when authored, otherwise document.width; runtime limits expand to include accepted anchors rather than rejecting them against a different reference.

Inspected baseline integration points (not proof of future behavior):

- `internal/diagram/model.go:266-281` — Existing aggregated validation entry point.
- `internal/diagram/composition.go:359-382` — Endpoint references resolve after the instance index is populated.

## Implementation {#implementation}

1. A single level is valid; from/through default to first/last. Report duplicate IDs, unknown levels, reversed ranges and nonfinite derived widths with exact owner/field names.
2. Require targets and revealing diagram representations to have known bounds. Validate local adjacency and local bounds here; validate final world containment and frame-owned content gates after composition.
3. Emit explicit diagnostics for legacy visibility/detail_scale whose automatic behavior is inactive in abstraction mode. Preserve those saved fields and pins. Do not silently infer ranges or rewrite ordinary drawings.

## Dependencies and human input {#dependencies}

Phase: `validation`. Dependencies: metadata-contract.
Relevant slides: compatibility, composition, relationships. Applicable human input:
existing-sagas, ai-mergeable-sagas, discoverable-cli. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/diagram -run 'Test(Abstraction|Validate|Composition)'
```

Positive/negative fixtures cover zero/one/many levels, invalid anchors, cycles, gaps and region violations. Shared camera vectors make accepted anchors reachable; screen aspect is not substituted for the depth reference.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

2 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Implementation evidence {#implementation-evidence}

Implementation commit: `343236d8` adds aggregated local range/graph/bounds and
endpoint-overlap checks plus advisory fixed-detail diagnostics. The compiler
commit `657165c9` adds the resolved world/source checks. The full diagram suite
passed, as did the broader CLI/server regression suites. Fixed-detail rendering
itself remains assigned to the later representation Tasks.

These checks do not pass a checkpoint or establish the human Assumptions and
Expectations. The original baseline code pins remain intact.
