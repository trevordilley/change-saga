# Share immutable discovery chunks with compatible readers

## Outcome and chosen change

Extend the explicit configured shared-transfer path with versioned content-addressed discovery chunks and context associations. Publish completed subsets without waiting for full graph closure. Import only bounded structurally valid records, establish current local owner/expected inputs before reuse, and use the normal verified descriptor/object path. Do not share process leases, retry timestamps, credentials, source handles or machine-local paths. Local reading remains useful without upload/read configuration.

## Existing integration points

- `internal/fragmentcache/sharedread.go:1-90`: Existing bounded shared-reader trust and lookup boundaries.
- `internal/server/sharedhostedpublish.go:206-246`: Existing conditional publication and prerequisite-first protocol.

These references pin the inspected starting implementation at `064b07b0fb5b0248a3f4f8e3b14d2bbca67bce76`. Proposed new symbols are not claimed as implemented.

## Prerequisites and boundaries

Depends on reuse-commit-dependencies. The Plan's commit-identity and progressive-primary premises apply. Keep this task visible beside its prerequisites; do not invent hidden subtasks.

## Verification and completion

Independent reader B imports A's partial graph and valid artifacts and demonstrably avoids corresponding discovery/rendering, continuing missing work. Test tampered/cross-context/incompatible records, interrupted publish, eviction and unconfigured local mode.

A done Task reports implementation and checks; it does not satisfy the user outcome automatically. Update its summary with exact commands, scope and limitations.

## Delivered implementation

Implemented in 451e7346. Explicit configured background preparation publishes immutable content-addressed chunks, input associations and committed context/surface associations through the existing conditional SDK path. Independent empty reader B imports exact native bytes plus compatible discovery in four TLS GETs with zero corresponding rendering/discovery, persists normally, then works with shared reading disabled. Tampering, interrupted association, immutable conflict and incompatible records remain negative cases. Shared metadata does not authorize bodies or process claims.
