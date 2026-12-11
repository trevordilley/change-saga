# Reuse validated native acquisition facts at safe boundaries

## Outcome and chosen change

Factor native acquisition into reusable immutable fact records keyed by actual consumed inputs. Reuse existing domain loaders/batch APIs and comparison/snapshot caches. Record input dependencies when capture produces its DTOs; separate committed object computations from fresh effective attributes/configuration and moving selected-range checks. Establish one validated acquisition session per pass and reuse compatible immutable results between sessions. Do not keep callback-owned producers/readers alive past their selected snapshot. Avoid whole-Saga fact loading as a mandatory dependency of every independently readable fragment.

## Existing integration points

- `internal/server/staticexport_native.go:39-100`: Shared native fact capture currently precedes progressive work.
- `internal/server/sharedwatch.go:340-417`: Selected context and equivalent-observation validation remain mandatory.

These references pin the inspected starting implementation at `064b07b0fb5b0248a3f4f8e3b14d2bbca67bce76`. Proposed new symbols are not claimed as implemented.

## Prerequisites and boundaries

Depends on checkpoint-discovery. The Plan's commit-identity and progressive-primary premises apply. Keep this task visible beside its prerequisites; do not invent hidden subtasks.

## Verification and completion

Use real-Git tests for unrelated ref changes, changed source/facts, followed saved ranges, attrs/config changes and cancellation. Counters must identify capture calls avoided, with unchanged native bytes for valid reuse. This Task does not declare a warm-only test a cold-start benchmark.

A done Task reports implementation and checks; it does not satisfy the user outcome automatically. Update its summary with exact commands, scope and limitations.
