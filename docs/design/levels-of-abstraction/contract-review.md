# Levels of abstraction: first human checkpoint

Status: the user authorized continuation after this report with “Oh keep going,
let’s do it.” Commit `51f68b34` records that human approval of `contract-review`
only. This packet preserves the evidence and limits of the first four Tasks.
Later checkpoints and human assumption assessments remain separate.

This stretch implements the optional drawing data contract, local graph
validation, canonical composition index and pure projection/camera helpers.
Production camera input, representation markup, the read-only gauge, all-element
membership interactions, accessibility, prototype lifecycle and static consumers
are later Tasks. No new physical mouse/touchpad or Safari gesture behavior has
been delivered or verified here.

## Reviewable changes

- `e53d0884`: optional metadata types, schema, installed vocabulary, SPEC,
  in-development Format note and a valid complete diagram example.
- `343236d8`: registry/range/expansion/connection validation and advisory
  diagnostics for legacy controls that fixed detailed presentation will disable.
- `657165c9`: source-owned frame gates, mapped/frozen scopes, canonical
  replacement paths, effective membership, endpoint overlap and dependency order.
- `9aaa1320`: shared Go/JavaScript camera and scene projection helpers, with
  common JSON vectors and composed-scene parity tests.

The [complete diagram example](example.json) satisfies the schema and domain
validator. The older [proposal study](example.proposal.json) remains conceptual;
it includes composition commentary rather than a directly publishable document.
The [authoring proposal](authoring-contract.proposal.md) is the concrete operation
and adapter grammar for human review before the authoring Tasks begin. Its
commands were not implemented by this first stretch; they are implemented by the
subsequent authoring commits identified in that contract.

## Evidence and limits

`go test ./internal/diagram ./internal/cli ./internal/server` passed. This includes
existing ordinary drawing/whiteboard behavior checks. Domain tests additionally
check zero/one/many registries, omitted metadata, null/unknown/unsupported
metadata, exact canonical round trips, invalid ranges and expansion graphs,
local/world containment, source mapping/freeze, repeated identity, endpoint
visibility and immutable snapshots. This is bounded evidence, not proof that
every supported pre-feature Saga or every application surface behaves correctly.
The later compatibility and browser acceptance Tasks still own that evidence.

The final full `go test ./internal/diagram` run passed. The verbose
`go test ./internal/diagram -run TestAbstractionProjection -v` run passed all four
tests, including `TestAbstractionProjectionBrowserVectors` in Node (not skipped).

The shared projection vectors live in
`internal/diagram/testdata/abstraction-projection.json`. Go and JavaScript tests
exercise the same camera, depth, fade and mapping values; composed scene parity
also compares opacity and interaction ownership. JavaScript runs in Node for
these pure math checks. This does not establish browser input delivery, Safari
pinch support, reduced-motion accessibility behavior or subjective zoom feel.

The Saga validates with zero errors and the same 269 existing warnings
(including nine unchanged Plan slide item-count warnings). Original source
and code pins remain exact; no blanket refresh or whole-Saga normalization was
performed. All four Tasks have completion summaries, actual implementation code
pins and verification notes; the original baseline pins remain intact. No Task completion
passes the human gate or marks an assumption supported.

The local reader served the Work Plan, four completed Task pages, Data Model,
Walkthrough and Assumptions pages successfully (HTTP 200). Rendered Work Plan
HTML reports 4 of 24 Tasks done and marks `contract-review` as the current gate.
Visual browser inspection could not run because the browser access host is
unavailable. Review the [running Plan](http://127.0.0.1:7356/plans/levels-of-abstraction/tasks)
for the visual check. No new visual presentation is claimed by this domain stretch.
No story-level acceptance run or checkpoint Review has been recorded yet; those
remain distinct from domain unit-test evidence.

## Decisions reserved for the human

Review whether the optional schema/runtime contract and the proposed shared
operation grammar are acceptable before authoring implementation begins. The
proposal leaves initial-level changes and complete opt-out as complete-source
edits; it spells out anchor adjustment through `level-move` rather than silently
adding another operation. Final-state batches validate all affected references
and reject unresolved semantics instead of selecting replacements.

The registry cap of 32 remains an engineering choice from the design, not a
human requirement. Extremely close anchors whose derived floating-point camera
widths coincide are rejected as unsafe, since exact named-level jumps could not
distinguish them. World-region tolerance is the renderer's .001 coordinate
rounding, not an expansion margin.

All human-supplied statements and assessment states are unchanged. The scope of
AI reconciliation for independently authored Sagas remains unconfirmed. Schema
validity and the present tests do not resolve that uncertainty. Intuitive zoom
and the compact abstract-to-concrete read-only gauge still require the working
experience and human review in later phases. There is no slider proposal.
