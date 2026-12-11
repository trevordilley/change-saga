# Drive native discovery from retained pending identities

## Outcome and chosen change

Adapt selectedNativeCatalog to consume and extend the shared frontier instead of starting an ordered depth-first replay each pass. Reacquire the selected callback owner and register current expected inputs only for runnable work and mandatory validation dependencies. Discover additional reads as each native Describe completes. Preserve independent roots and explicit continuation windows; retain global work/time bounds and finite fairness. A callback exits with only serializable identities retained. Remove superseded route-specific ordering exceptions only when equivalence and fairness are proven.

## Existing integration points

- `internal/server/selectednativecatalog.go:157-300`: Acquisition/Describe/discovery currently precede due checks.
- `internal/server/selectednativecatalog.go:351-420`: Existing navigation priority bands are an adapter concern, not a reusable frontier.

These references pin the inspected starting implementation at `064b07b0fb5b0248a3f4f8e3b14d2bbca67bce76`. Proposed new symbols are not claimed as implemented.

## Prerequisites and boundaries

Depends on capture-scoped-inputs. The Plan's commit-identity and progressive-primary premises apply. Keep this task visible beside its prerequisites; do not invent hidden subtasks.

## Verification and completion

Repeated bounded passes through an actual native fixture must reach later feature/story/criteria roots without reacquiring completed prefixes. Test late dependency discovery, shared owners, cycle/failure diagnostics, supersession and the existing 64-unit ceiling.

A done Task reports implementation and checks; it does not satisfy the user outcome automatically. Update its summary with exact commands, scope and limitations.

## Delivered implementation

Implemented in 5241ed7c and bb4c5522. Three fresh selected callbacks prepare 12 distinct native bodies without reacquiring completed prefixes; two normal 64-attempt publisher passes reach 128 distinct units. New body reads extend retained work, checkpoint restart rechecks current owners, and bounded priority preserves the untouched FIFO tail. Normal and race checks pass. Legacy finite/export enumeration remains separate.
