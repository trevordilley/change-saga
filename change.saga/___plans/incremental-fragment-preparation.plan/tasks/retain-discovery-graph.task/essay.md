# Retain a lazy dependency graph and runnable frontier

## Outcome and chosen change

Implement the versioned transport-independent work model in proposed internal/preparation. Add nodes as roots or dependency discovery produces them; do not enumerate the entire Saga. Distinguish mandatory prerequisites from lazy links, deduplicate canonical IDs, and retain a bounded runnable queue. Complete nodes once and wake only mandatory dependents; reject mandatory cycles atomically and allow lazy navigation cycles. Keep failures explicit and retries deliberate. Never retain producers, source handles or HTML bodies in graph records. The first slice is a single-owner core, not a parallel worker pool.

## Existing integration points

- `internal/server/selectednativecatalog.go:133-193`: Current callback-local discovery and repeated pre-due setup.
- `internal/server/sharedreconcile.go:31-60`: Existing retry flags are not a dependency graph.

These references pin the inspected starting implementation at `064b07b0fb5b0248a3f4f8e3b14d2bbca67bce76`. Proposed new symbols are not claimed as implemented.

## Prerequisites and boundaries

This is the first independent implementation slice. The Plan's commit-identity and progressive-primary premises apply. Keep this task visible beside its prerequisites; do not invent hidden subtasks.

## Verification and completion

Use diamond/shared-dependency tests, lazy cycles, mandatory cycle rejection, cancellation/requeue and stale completion after invalidation. Assert bounded growth, deterministic ordering, no duplicate preparation and leaf completion waking only its parents.

A done Task reports implementation and checks; it does not satisfy the user outcome automatically. Update its summary with exact commands, scope and limitations.
