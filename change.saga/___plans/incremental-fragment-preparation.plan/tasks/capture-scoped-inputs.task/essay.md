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

## Delivered native acquisition reuse

The progressive worker now reuses detached shell/declaration and comparison fact projections through the existing versioned snapshot-cache generation mechanism beneath the normal original-owner fragment bucket. Input identity includes exact selected commits, renderer/schema, resolved review ranges, fresh comparison attributes/configuration, conservative refs observation and freshly computed native review landing. Cached projections contain no producer callbacks, borrowed resolvers or extracted root paths. A fresh shell owner binds them to the current callback; body owners still capture current native inputs normally. Whiteboard navigation projections are separate owned input parts.

Normal and race real-Git checks pass, including legacy and current story records, review/checkpoint metadata, identical native shell and declaration inputs across three separately extracted/cleaned callbacks, one full capture plus two verified reuses, independent decoded ownership, conservative unused-ref recapture with stable fact receipt, corruption fallback, changed config/attributes refusal, followed-range/source rejection, and cancellation. This avoids repeated shared base acquisition under unchanged inputs; it does not claim every family-specific body acquisition is now cached or a measured cold-start speedup.
