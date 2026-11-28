**Retrospective reconstruction.** This Task describes locally completed work. Its steps explain the chosen implementation; it is not an instruction to redo that work.

## Outcome and scope

Keep the user outcome visible at the end of the Tasks board and make stories recognizable without changing their identity or dependencies.

## Starting code and resulting edits

The pinned references identify the committed starting point 24dce698191c. They do not pretend that the new working-tree implementation already existed in that commit.

- internal/server/plans.go at 924-942: Baseline board bands and phase headings.
- internal/server/plans.go at 1349-1373: Baseline Task/story node styling before the green role distinction.

Assign the Stories band and story nodes the shared green diagram tokens. Retain separate Task state and selection styling, text labels, keyboard behavior and light/dark theme variants.

## Reconstructed implementation steps

1. Apply a dedicated Stories class to that column, not an arbitrary phase name.
2. Use the existing green tint/accent/ink/sticky tokens for theme-aware contrast.
3. Keep story role shapes and labels; let selected/focused state remain visible over the semantic color.
4. Check the whole board and an open story drawer in both themes and with keyboard activation.

## Dependencies and assumptions

No implementation prerequisite inside this reconstructed sequence.

A1 applies to whether the visual emphasis helps real readers. Color is a reinforcement of labels and role shape, never the sole cue.

## Verification and completion

Run the focused story-color browser case in Chromium, Firefox and WebKit. Assert the expected theme-token fills and activate a story by Enter. Visually check role distinction and readable labels at ordinary board scale.

**Observed after implementation:** All three browser engines passed the green-band and keyboard-interaction case; light and dark screenshots were inspected during implementation.

Completion means the behavior and invariants above are demonstrated, not merely that files changed or a worker reported done. The manager would review the diff and evidence against this outcome. This example was actually implemented by one agent; it does not invent worker assignments or commits.

## Sizing

A focused accessible styling change, estimated at half a human developer day.
