# Wake delivery after verified prerequisite completion

## Outcome and chosen change

Keep publication obligations separate from native-complete graph state. Feed completed verified native results through existing deliveryUnits/unitReady and conditional publisher. Record exact known prerequisite keys so their completion wakes waiting parents instead of requiring a full graph sweep or special HOME/decks policy. Preserve input binding, resource containment, internal-source handling, rendition identity and object-before-Ready ordering. A successful object upload is not hosted Ready.

## Existing integration points

- `internal/server/sharedhosted_runtime.go:199-244`: Mandatory delivery closure and native ownership checks.
- `internal/server/sharedreconcile.go:116-153`: Current dueDelivery exception and bounded attempt accounting.

These references pin the inspected starting implementation at `064b07b0fb5b0248a3f4f8e3b14d2bbca67bce76`. Proposed new symbols are not claimed as implemented.

## Prerequisites and boundaries

Depends on capture-scoped-inputs. The Plan's commit-identity and progressive-primary premises apply. Keep this task visible beside its prerequisites; do not invent hidden subtasks.

## Verification and completion

Withhold a real required asset, complete it, and assert only its waiting parents are retried and Ready follows exact prerequisite bytes. Keep unknown URL-less refusal, failed upload, immutable conflict and cancellation negative cases.

A done Task reports implementation and checks; it does not satisfy the user outcome automatically. Update its summary with exact commands, scope and limitations.

## Delivered implementation

Implemented in 5241ed7c and 451e7346, refined in bb4c5522. Exact missing current closure requests enter a bounded reverse delivery index. The actual hosted-font test withholds a real mandatory font, refuses parent Ready, persists that exact input/output and wakes the original parent through unchanged publication. Native local completion, origin acceptance and hosted Ready remain separate; unknown owners/internal sources do not get waived.
