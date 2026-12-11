# Checkpoint discovery beside the normal fragment cache

## Outcome and chosen change

Add a versioned, bounded, atomic preparation checkpoint under the normal original-owner cache. Reuse internal/store publication and locking primitives. Store canonical request/dependency identities and selected context, never source paths as portable identity or live handles. Restore interrupted work as runnable; restored completed records must be independently revalidated against current expected inputs and verified store bytes before authorizing reuse. Reject unknown versions, corruption, excessive nodes/edges and mismatched contexts as safe misses. Pruning must not retain artifacts merely because an untrusted checkpoint mentions them.

## Existing integration points

- `internal/fragmentcache/store.go:25-115`: Normal original-owner cache placement and expected-input lookup.
- `internal/fragmentcache/store.go:250-259`: Nonempty descriptor Dependencies are currently unsupported; do not silently change this format.

These references pin the inspected starting implementation at `064b07b0fb5b0248a3f4f8e3b14d2bbca67bce76`. These pins preserve the inspected starting behavior. The delivered checkpoint implementation has separate exact code pins on this Task.

## Prerequisites and boundaries

Depends on retain-discovery-graph. The Plan's commit-identity and progressive-primary premises apply. Keep this task visible beside its prerequisites; do not invent hidden subtasks.

## Verification and completion

Restart across an interrupted graph and retain its frontier. Test corruption, unknown schema, cache eviction, path containment, exact context mismatch, failed writes and same-owner concurrent publication. No restored output may bypass owner/input checks.

A done Task reports implementation and checks; it does not satisfy the user outcome automatically. Update its summary with exact commands, scope and limitations.

## Delivered checkpoint and verification

Commit `8b2093a0` provides `preparation.Checkpoints` and lazy `Recheck`/`Confirm` restoration. Save writes a versioned, checksummed compact record in the original-owner fragment bucket, under the existing writer locks and atomic file primitives. Each record is byte/node/edge bounded. Load checks exact context, schema, checksum and graph structure; unknown, corrupt or incompatible derived data safely misses. Queued order survives; interrupted claims lose ownership and return to runnable work. Failure retries remain explicit.

A restored node cannot be prepared or complete just because a saved digest exists. Its current native owner must confirm expected inputs/dependencies and a verified normal-store hit; a miss becomes normal pending preparation. Required-child counts and reverse edges are derived, so confirmed completion wakes parents without rescanning a wide prerequisite list. Restored failures, partial rechecks and cancellation preserve these boundaries.

The ordinary collector retains recent/protected checkpoint contexts independently of installed entries. Checkpoints never mark body/descriptor objects as reachable, and unknown files are left alone. Atomic concurrent-write/lock-free-read and path containment tests pass. A real collector test proves an evicted body cannot be recovered from checkpoint metadata alone. Deep and wide 5,000-node fixtures settle after rechecks without replaying discovery/render stages.

Verified using Go 1.26.6: `go test ./internal/preparation ./internal/fragmentcache ./internal/store -count=1` and the same command with `-race`. Both passed. Fourteen new top-level tests cover checkpoint storage and restoration, alongside the existing graph/cache/store tests. Native acquisition, reader/publisher integration and shared synchronization remain later Tasks; the running publisher was not upgraded and no live throughput or full-Saga outcome is claimed.
