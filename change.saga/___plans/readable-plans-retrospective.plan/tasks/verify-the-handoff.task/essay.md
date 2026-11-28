**Retrospective reconstruction.** This Task describes locally completed work. Its steps explain the chosen implementation; it is not an instruction to redo that work.

## Outcome and scope

Demonstrate that the combined feature works as one understandable Plan, with preserved identities, exact associations and a compatible local reader.

## Starting code and resulting edits

The pinned references identify the committed starting point 24dce698191c. They do not pretend that the new working-tree implementation already existed in that commit.

- internal/server/plans_test.go at 180-202: Baseline tests for the old two-view Plan navigation.
- internal/server/plans_test.go at 506-557: Baseline interactive Plan Item and callout reader coverage.
- internal/cli/plans_test.go at 319-347: Baseline structural guide test before the new omissions.

Add schema/writer/reader/query tests, extend the existing Plan browser cases, add the new plan-reader browser group, validate the actual Saga and inspect the rendered retrospective example.

## Reconstructed implementation steps

1. Exercise missing versus explicit no-change assessments, rejected input, dry-run preservation and same-value publication.
2. Publish a real native Data Model drawing and explicit bindings through this binary. Inspect the shared canvas and selection details; verify keyboard activation, zoom, section focus and mobile fit. Preserve other Plans and reject invalid bindings without writes.
3. Exercise four-section navigation, history, old anchors, overview citations, bidirectional associations, duplicate Items and story keyboard behavior.
4. Run the regular CLI and server suites and focused race checks on a stable source tree. If a run overlaps source edits, rerun the affected suite rather than treating it as a clean result.
5. Check light/dark themes, a narrow Data Model viewport, help discoverability and skill packaging.
6. Separate local implementation evidence from merge/release evidence; list remaining usability assumptions and the older installed reader explicitly.

## Dependencies and assumptions

[assess-relations](urn:change-saga:change-saga:plan:readable-plans-retrospective:task:assess-relations), [teach-ready-tasks](urn:change-saga:change-saga:plan:readable-plans-retrospective:task:teach-ready-tasks), [separate-reading-sections](urn:change-saga:change-saga:plan:readable-plans-retrospective:task:separate-reading-sections), [connect-tasks-and-slides](urn:change-saga:change-saga:plan:readable-plans-retrospective:task:connect-tasks-and-slides), [highlight-story-outcomes](urn:change-saga:change-saga:plan:readable-plans-retrospective:task:highlight-story-outcomes), [expose-the-guide](urn:change-saga:change-saga:plan:readable-plans-retrospective:task:expose-the-guide)

A1 and A2 remain human-use questions, not test failures. R1 must be addressed before sharing new-format data with the older installed CLI. A complete local check is not a release.

## Verification and completion

Use the recorded successful suite outputs and browser runs, validate change.saga with this exact local binary, then read this Plan and its Task drawers. No synthetic approvals, worker commits, checkpoint passes or release claims are permitted.

**Observed after implementation:** Regular CLI suite: PASS (284.988s); final standalone server suite: PASS (257.112s). Focused Plan server race checks: PASS (9.085s); later Plan/skill race checks: PASS (15.808s). Twelve distinct Plan browser cases passed in Chromium; the three new cases also passed in Firefox and WebKit. Earlier overlapping-build failures were superseded by the stable-tree reruns. The existing Saga validated with 235 advisory warnings and zero errors before this Plan was authored. After the whiteboard correction, focused Saga/CLI/server race suites pass; all four Plan reader cases pass in Firefox and WebKit (8 total), and 38 Chromium shared-canvas/navigation/evidence regression cases pass. Full regular Saga, server and grammar packages pass. A full CLI run overlapped a guidance edit and failed only its embedded-file equality test; the final stable packaging rerun passes. The final stable full CLI rerun passes (183.328s), resolving that overlapping-build result. Full regular server (235.236s), Saga and grammar suites also pass.

Completion means the behavior and invariants above are demonstrated, not merely that files changed or a worker reported done. The manager would review the diff and evidence against this outcome. This example was actually implemented by one agent; it does not invent worker assignments or commits.

## Sizing

One integrated regression and reader-inspection deliverable, estimated at one to two human developer days.
