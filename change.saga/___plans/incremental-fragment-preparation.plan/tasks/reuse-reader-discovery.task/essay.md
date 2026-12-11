# Reuse the shared discovery index on local reading

## Outcome and chosen change

Let local read-only demand consult the same validated discovery records as background preparation. Retain direct request ownership, response-first optional persistence and local-only operation. Demand must not wait behind a global traversal or writer/collector lock. Keep live review/mutation responses outside immutable preparation. Use known dependency identities to locate compatible artifacts without repeating an entire background catalog walk.

## Existing integration points

- `internal/server/sharedresponse.go:19-51`: Normal live read-only preparer and exact expected-input local/shared lookup.
- `internal/server/surface.go:240-299`: Existing input fingerprint validation before cache hits/rendering.

These references pin the inspected starting implementation at `064b07b0fb5b0248a3f4f8e3b14d2bbca67bce76`. Proposed new symbols are not claimed as implemented.

## Prerequisites and boundaries

Depends on capture-scoped-inputs. The Plan's commit-identity and progressive-primary premises apply. Keep this task visible beside its prerequisites; do not invent hidden subtasks.

## Verification and completion

Compare direct demand before/after for matching inputs with shared transfer disabled, changed inputs, slow storage and saturated optional handoff. Reuse must avoid discovery work as well as rendering; preserve foreground response behavior.

A done Task reports implementation and checks; it does not satisfy the user outcome automatically. Update its summary with exact commands, scope and limitations.

## Delivered implementation

Implemented in 451e7346 and bb4c5522. Normal-cache records bind canonical typed reads to current native input, surface/renderer and verified body digest. Warm native demand reuses discovery; corruption and changed input fall back to the original owner. Optional foreground persistence is after flush through the existing bounded intake. Foreground shared body hits never wait for additional optional discovery HTTP. Normal and race checks include held locks, full intake and failed flush.
