# Compile level ranges and frame mappings for resolved instances {#task-overview}

Deliver the existing story `retain-diagrams-across-depths` through the bounded change below. This
is planned implementation, not a claim that the behavior already exists.

## Starting point and intended change {#current-and-change}

Compile canonical paths, world bounds, semantic expansion and source-ownership gates. A frame range gates its entire imported appearance, unlike geometric Parent. A summary-to-frame transition uses a separate same-scope host summary and frame.expands, so the ordinary adjacency rule covers imported sources too.

Inspected baseline integration points (not proof of future behavior):

- `internal/diagram/composition.go:210-248` — Composition clones source documents and builds canonical instances and world transforms.
- `internal/diagram/composition.go:359-382` — Endpoint references resolve after the instance index is populated.
- `internal/diagram/composition.go:66-100` — Instance identity and existing composition limits.
- `internal/diagram/composition_test.go:184-235` — Existing compatibility, recursive-source and round-trip checks.

## Implementation {#implementation}

1. Resolve host/local ranges and world transforms. Check every revealing bounded diagram/group/frame/prototype stays inside its expansion target region within rendering-rounding tolerance; allow connections to leave the region.
2. No child map means the pinned child opening level is frozen, including a rich source inside a one-level host. An explicit map includes every child level once in increasing host order within the frame range, starts at frame.from, interpolates between positions and clamps at the last child level through frame.through.
3. Compose nested source gates independently from geometric parents, reject empty endpoint overlap and invalid maps, retain repeated appearance identity and existing composition limits. Compile effective membership for queries and interaction.

## Dependencies and human input {#dependencies}

Phase: `projection`. Dependencies: validate-abstraction-graph.
Relevant slides: composition, outcome, relationships. Applicable human input:
existing-sagas, ai-mergeable-sagas. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/diagram -run 'Test(Abstraction|Composition)'
```

Fixtures show summary/frame adjacency, no out-of-region reveal, frozen rich sources in one-level hosts and a two-of-four host mapping that persists at the last child level instead of leaving an empty frame.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

2 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Implementation evidence {#implementation-evidence}

Implementation commit: `657165c9` builds a bounded canonical scene with independent
geometric ancestry and source-owned gates, mapped/frozen local scopes, world
containment, endpoint overlap, effective membership and dependency order.
Repeated instances preserve their own paths and exact pins. Tests cover frozen
rich sources in one-level hosts, partial-host maps with last-level persistence,
invalid maps and nested imports. The full diagram, CLI and server suites passed.

These checks do not pass a checkpoint or establish the human Assumptions and
Expectations. The original baseline code pins remain intact.
