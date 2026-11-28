**Retrospective reconstruction.** This Task describes locally completed work. Its steps explain the chosen implementation; it is not an instruction to redo that work.

## Outcome and scope

Make the Plan explicitly say which application relationships change and why, including an honest distinction between unassessed and assessed no-change work.

## Starting code and resulting edits

The pinned references identify the committed starting point 24dce698191c. They do not pretend that the new working-tree implementation already existed in that commit.

- internal/saga/plan.go at 137-160: Committed Plan fields before the optional relationship assessment.
- internal/cli/plans.go at 465-520: Existing checked Plan metadata writer to extend.

Extend PlanManifest with an optional typed Data Model assessment. Implement strict decoding and operation validation in internal/saga/plan_data_model.go, publish through plan set --data-model-source, expose the assessment in query plan and doctor, and describe the optional field in schema/v5/plan.schema.json. Store the existing native diagram.Document and explicit change-to-element bindings in the same assessment. Render through the existing internal/diagram renderer and shared whiteboard chrome/controller in internal/server/whiteboard.go and whiteboard_script.go; internal/server/plan_model.go adds only Plan binding and inspector behavior.

## Reconstructed implementation steps

1. Preserve absent assessments on existing Plans; reject explicit null, unknown fields, duplicate change IDs and invalid before/after combinations.
2. Require an after description for create, before for delete, distinct descriptions for change, and a rationale. An empty list requires an explicit summary.
3. Use the existing checked content editor for preview, publication, replay and delivered-Plan refusal. Preserve all omitted phases, gates and identities.
4. Show entities, cardinalities and relationship changes on the shared whiteboard. Validate and publish the native source with explicit change/element bindings atomically. Reuse pan/zoom, section focus and field details; open escaped before/after and rationale in the selection drawer. Preserve legacy assessments without inventing a drawing from prose.

## Dependencies and assumptions

No implementation prerequisite inside this reconstructed sequence.

Rollout condition R1 applies: a supported local build is required before authoring this field into a shared Saga. No historical review evidence is altered.

## Verification and completion

Run TestPlanDataModel tests in internal/saga, TestPlanDataModelRoundTripAndPublicationGuards in internal/cli, and the assessed/unassessed browser case. Expect dry-run and same-value retries to preserve bytes, old Plans to load, and unsafe or ambiguous input to be rejected before writes. Reject missing, unknown, duplicate or decorative bindings and unsupported composition/evidence ownership before publication. Exercise zoom, section focus, keyboard inspection, themes and narrow layout, then rerun existing Technical Design and whiteboard cases.

**Observed after implementation:** Native source/binding validation and checked CLI round trips pass, including focused race tests. The actual example has six assessments, 29 native elements and 16 explicit bindings. Its shared canvas, typed selection drawer, zoom/focus and narrow layout were inspected. The text-only presentation was corrected after user feedback.

Completion means the behavior and invariants above are demonstrated, not merely that files changed or a worker reported done. The manager would review the diff and evidence against this outcome. This example was actually implemented by one agent; it does not invent worker assignments or commits.

## Canonical entity baseline follow-up

Use the native element source target and exact content digest for an existing
canonical data entity. Validate it before Plan preview/publication. An edge can
select a relationship owned by that exact definition. New entities without a
canonical record stay unpinned. Reuse the inventory and the overall ERD's composed
semantic instance paths; do not match labels or copy canonical definitions into
the Plan. The reader adds source currency, an exact-definition link and matching
overall-ERD links in internal/server/plan_model_sources.go. Preserve the board digest
and instance path in each destination, including repeated/nested appearances.
Refuse unavailable or wrong-Saga authored sources without modifying the Plan.
On read, show unresolved or stale baselines explicitly. Navigation confers no
coverage. Test no assigned board, changed/missing appearances, exact historical
links, relationship ownership and selection/return behavior across browsers.

## Sizing

One bounded schema/writer/read projection change, estimated at at most two human developer days.
