# Checkpoint discovery beside the normal fragment cache

## Outcome and chosen change

Add a versioned, bounded, atomic preparation checkpoint under the normal original-owner cache. Reuse internal/store publication and locking primitives. Store canonical request/dependency identities and selected context, never source paths as portable identity or live handles. Restore interrupted work as runnable; restored completed records must be independently revalidated against current expected inputs and verified store bytes before authorizing reuse. Reject unknown versions, corruption, excessive nodes/edges and mismatched contexts as safe misses. Pruning must not retain artifacts merely because an untrusted checkpoint mentions them.

## Existing integration points

- `internal/fragmentcache/store.go:25-115`: Normal original-owner cache placement and expected-input lookup.
- `internal/fragmentcache/store.go:250-259`: Nonempty descriptor Dependencies are currently unsupported; do not silently change this format.

These references pin the inspected starting implementation at `064b07b0fb5b0248a3f4f8e3b14d2bbca67bce76`. Proposed new symbols are not claimed as implemented.

## Prerequisites and boundaries

Depends on retain-discovery-graph. The Plan's commit-identity and progressive-primary premises apply. Keep this task visible beside its prerequisites; do not invent hidden subtasks.

## Verification and completion

Restart across an interrupted graph and retain its frontier. Test corruption, unknown schema, cache eviction, path containment, exact context mismatch, failed writes and same-owner concurrent publication. No restored output may bypass owner/input checks.

A done Task reports implementation and checks; it does not satisfy the user outcome automatically. Update its summary with exact commands, scope and limitations.
