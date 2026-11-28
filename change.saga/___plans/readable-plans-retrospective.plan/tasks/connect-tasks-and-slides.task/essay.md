**Retrospective reconstruction.** This Task describes locally completed work. Its steps explain the chosen implementation; it is not an instruction to redo that work.

## Outcome and scope

Let a reader move from any touched slide to its Task and from that Task to every slide explaining its work, with trustworthy counts.

## Starting code and resulting edits

The pinned references identify the committed starting point 24dce698191c. They do not pretend that the new working-tree implementation already existed in that commit.

- internal/server/plans.go at 380-441: Original per-Item slide Task projection and completion counts.
- internal/server/plans.go at 1144-1235: Original Task page and slide backlink derivation.
- internal/cli/query_plans.go at 57-61: Original compact query slide row before Task targets.

Share canonical Task-to-slide derivation in the reader, add backlinks to Task cards/drawers, expose slide Task targets in query output, and deduplicate repeated Item records per slide.

## Reconstructed implementation steps

1. Keep Item.record as the sole authored Task association; do not create a reverse-link table.
2. Count each Task once per slide even if several elements name it, while keeping each element individually selectable.
3. Use the same record identity to derive backlinks for Task pages, Tasks-board drawers and slide Task drawers.
4. Point every backlink at /walkthrough with the existing slide anchor. Preserve authored slide order.
5. Expose canonical deduplicated Task URNs in query plan slide rows and use the same rows in query task.

## Dependencies and assumptions

No implementation prerequisite inside this reconstructed sequence.

The existing Item association model is a verified fact, not a remaining assumption. A1 still applies to how usable the resulting navigation is.

## Verification and completion

Publish two slides with two Items each naming the same Task. Expect one Task/count per slide and two reverse slide links from both Task surfaces. Follow the second backlink and an old base-page bookmark; expect the second slide to open.

**Observed after implementation:** Reader and public-query regression tests passed, including race checks. The duplicate-reference browser case passed in Chromium, Firefox and WebKit.

Completion means the behavior and invariants above are demonstrated, not merely that files changed or a worker reported done. The manager would review the diff and evidence against this outcome. This example was actually implemented by one agent; it does not invent worker assignments or commits.

## Sizing

One shared read-projection change across CLI and reader surfaces, estimated at one human developer day.
