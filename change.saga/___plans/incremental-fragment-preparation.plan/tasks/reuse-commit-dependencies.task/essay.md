# Reuse unaffected nodes across selected commits

## Outcome and chosen change

Seed a new commit-selected context from compatible discovery records after comparing consumed input identities. Invalidate changed inputs and transitively affected mandatory dependents, discover newly introduced references lazily, and reuse unchanged artifacts through the existing expected-input cache. Git commits own history; do not add content revision IDs. Renderer/schema and effective configuration changes remain explicit compatibility boundaries.

## Existing integration points

- `internal/fragmentcache/identity.go:135-198`: Existing commit/context identity and source constraints.
- `internal/fragmentcache/identity.go:234-270`: Captured input fingerprints exclude implicit global freshness.

These references pin the inspected starting implementation at `064b07b0fb5b0248a3f4f8e3b14d2bbca67bce76`. Proposed new symbols are not claimed as implemented.

## Prerequisites and boundaries

Depends on resume-native-frontier, wake-publication-parents, reuse-reader-discovery. The Plan's commit-identity and progressive-primary premises apply. Keep this task visible beside its prerequisites; do not invent hidden subtasks.

## Verification and completion

Two-commit fixture changes one shared input: affected dependents revalidate/rebuild, unaffected branches reuse, newly linked children discover, removed links stop retaining obsolete work. Include renderer/config changes and dirty local observations not advertised as commits.

A done Task reports implementation and checks; it does not satisfy the user outcome automatically. Update its summary with exact commands, scope and limitations.

## Delivered implementation

Implemented through fresh current roots and compatible per-input records in 451e7346, rather than copying an old context wholesale. The real two-commit fixture changes one native fragment: that input is recaptured/rendered while the unaffected branch reuses body and discovery. Graph core tests cover mandatory ancestor invalidation and lazy-referrer independence; renderer/config/source/attribute/range mismatches retain current checks. This does not add an O(changed-files) reverse-file index or skip native owner compatibility capture.
