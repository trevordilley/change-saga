# Add optional abstraction metadata to the drawing contract {#task-overview}

Deliver the existing story `author-abstraction-ranges` through the bounded change below. The
completion evidence below records what is implemented and verified.

## Starting point and intended change {#current-and-change}

Add optional version-1 abstraction objects to Document/Element, keep drawing v1 and Saga v5, allow one named level as well as many (proposed cap 32), and preserve omitted fields. Include the fixed-detailed precedence rule for legacy visibility/detail_scale inside abstraction mode. Old stored content remains usable without migration; the shared camera reconciliation is an intentional navigation improvement, not a promise of identical old Home/resize behavior.

Inspected baseline integration points (not proof of future behavior):

- `internal/diagram/model.go:104-179` — Existing element and document fields to extend without changing their identities.
- `internal/diagram/model.go:230-261` — Strict decoding and canonical encoding; omitted optional metadata must remain absent.
- `schema/v5/diagram.schema.json:1-76` — Existing version-1 document schema rejects unknown properties.
- `internal/diagram/schema_test.go:38-61` — Existing positive and negative schema contract checks.

## Implementation {#implementation}

1. Align Go types, strict JSON schema, Contract, SPEC and example.proposal.json on abstraction.version:1, level IDs/names/anchors, ranges, expands and optional level_map.
2. Document zero metadata versus one-level versus many-level behavior and frozen child opening-level default. Do not persist inferred registries, compiled indices or camera state.
3. Ship the complete format/spec/runtime/tests/Format changelog and two-direction compatibility note together; this Task alone is not a releasable partially supported format.

## Dependencies and human input {#dependencies}

Phase: `contract`. Dependencies: none.
Relevant slides: authoring-flow, compatibility, execution, outcome, relationships. Applicable human input:
existing-sagas, ai-mergeable-sagas, discoverable-cli. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/diagram -run 'Test(Abstraction|Schema|Contract|Decode)'
```

Old fixtures encode without injected metadata; one-level and multi-level shapes are accepted; unknown fields/metadata versions fail clearly. Contract, schema and example agree.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

2 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Implementation evidence {#implementation-evidence}

Implementation commit: `e53d0884` adds the optional types/schema/Contract and
compatibility documentation. Later validation hardening in `657165c9` rejects
null metadata and unsafe indistinguishable camera widths. Legacy canonical
round-trip and unsupported-metadata tests passed. This is a domain contract
increment; production authoring, presentation and input integration are pending.

These checks do not pass a checkpoint or establish the human Assumptions and
Expectations. The original baseline code pins remain intact.

## Source ingress follow-up {#source-ingress-follow-up}

`f36a7ae3` extends strict metadata checks to every Document JSON ingress,
including full-source publication and nested inventory drawings. Rejected null
metadata leaves file hashes unchanged. Focused and final pinned Go suites passed;
this does not establish the whole-Saga compatibility Assumption.

## Independent data review follow-up

The separate Claude review prompted failing-then-passing regressions for
unrelated operations through the focused command, null/empty metadata through
general add/update, invalid clone decoding, suppressed effective membership and
missing selected-level export context. Core corrections are in e639f352 with
a diagnostic clarification in 872ab637. Exact owning implementation/test pins
are appended here. Data-review-followup.md records the bounded checks, remaining
notes and disputed Describe-alias claim; no assumption or human gate is passed.

Focused diagram/requirements/CLI checks passed (0.473s/0.895s/2.301s), as did
full diagram/requirements/Saga checks (0.710s/35.388s/1.832s). The clean full CLI rerun passed
(106.133s) after correcting an old help expectation and freezing the bundled
guide to avoid a packaging-test race. Task state and original human wording
are preserved; this is implementation/evidence maintenance, not acceptance.

Final server checks passed (8.666s). Saga validation has zero errors with the
identical 269 baseline warning records; all appended exact code pins match.
