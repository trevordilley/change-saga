**Retrospective reconstruction.** This Task describes locally completed work. Its steps explain the chosen implementation; it is not an instruction to redo that work.

## Outcome and scope

Let a developer read the Plan and Task essays and understand the implementation without repeating the design research.

## Starting code and resulting edits

The pinned references identify the committed starting point 24dce698191c. They do not pretend that the new working-tree implementation already existed in that commit.

- internal/cli/plans.go at 246-282: Previous guided workflow and its sizing/deck checks.
- skills/change-saga/references/visual-storytelling.md at 33-70: Existing ownership/color/canvas conventions to refine.

Expand skills/change-saga/references/plans.md and the shipped skill routing, update planGuideWorkflow and structural advice, and define shared relationship/role styling in visual-storytelling.md, diagrams.md and architecture.md.

## Reconstructed implementation steps

1. Require a researched approach, a plain-language action title, implementation steps, exact starting-code references and observable completion checks in Task essays.
2. Teach detailed question-led slides with named sections, semantic colors, visible explanations, real surprises and Task associations.
3. Require a native Data Model whiteboard showing entities, cardinalities, changed connections and visible reasons. Supply explicit change-to-element bindings; use the existing whiteboard grammar and reader controls. Keep before/after detail in the selection inspector rather than making the main view an essay.
4. Add an Assumptions and affected Tasks overview section: stable labels, checks already performed, remaining limits, dependent Tasks, invalidation signals and replanning responses.
5. Recommend a manager that maintains Plan state, reviews worker diffs and verification against the goal, and pauses only dependent work when a premise fails.
6. Distinguish sequence, storage access and other relationships with line styles and labels; distinguish node roles using shapes/outlines while shared ownership colors retain their family.
7. Report missing essays, pinned code, slide links and relationship assessments as advice. Do not claim to prove quality by finding fields or invent automatic assumption gates.

## Dependencies and assumptions

No implementation prerequisite inside this reconstructed sequence.

A2 remains: useful prose and a manager workflow must be validated in actual use. Guide output and test success do not establish user comprehension or reliable worker reporting.

## Verification and completion

Run the Plan guide and shipped-skill contract tests, skill validator and changed-document link checker. Guide a fixture from missing content to complete structure and confirm every guide invocation is read-only. Inspect the CLI output and packaged instructions for discoverability and compatible commands.

**Observed after implementation:** Focused Plan/skill tests passed with race detection; the skill validator and documentation link checks passed. Manual output inspection confirmed the manager, assumptions and mixed-relationship instructions are present. The corrected guide includes a valid native diagram and binding example, preserves old assessments, and advises authors when the visual is missing. Final packaged-skill/help contracts and skill validation pass.

Completion means the behavior and invariants above are demonstrated, not merely that files changed or a worker reported done. The manager would review the diff and evidence against this outcome. This example was actually implemented by one agent; it does not invent worker assignments or commits.

## Sizing

A coherent authoring-contract and advisory-output update, estimated at one to two human developer days.
