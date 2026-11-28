**Retrospective reconstruction.** This Task describes locally completed work. Its steps explain the chosen implementation; it is not an instruction to redo that work.

## Outcome and scope

Help a reader learn the design, inspect relationship changes, find Tasks and follow slides through clear sibling destinations.

## Starting code and resulting edits

The pinned references identify the committed starting point 24dce698191c. They do not pretend that the new working-tree implementation already existed in that commit.

- internal/server/plans.go at 291-304: Old Deck/Tasks header-tab projection.
- internal/server/plans.go at 306-342: Shared Plan page loading and heading data before the split.

Replace Plan header tabs with Overview, Data Model, Tasks and Walkthrough sidebar entries. Split overview and walkthrough handlers, add stable routes and templates, and retain old slide/item bookmarks through a targeted redirect.

## Reconstructed implementation steps

1. Reuse the existing Plan identity and base route for the overview essay. Add /data-model and /walkthrough without moving stored deck or Task records.
2. Add the four destinations to open and delivered Plan navigation; keep Tasks selected while reading a Task detail page.
3. Move slide controls, thumbnails and Task drawers into the walkthrough. Keep overview visuals and its citations pointed at the owning Plan.
4. Route only recognized legacy slide or Item hashes from the old base URL into the walkthrough; leave ordinary essay anchors intact.
5. Preserve browser history, native navigation and view-specific empty states.

## Dependencies and assumptions

[assess-relations](urn:change-saga:change-saga:plan:readable-plans-retrospective:task:assess-relations)

A1 remains: the four-destination reading order is a design hypothesis until the user evaluates this example. Revisit navigation if it makes the explanation harder to follow.

## Verification and completion

Run server Plan tests and the Plan sidebar/history browser case. Open all four destinations, follow overview citations, use back/forward, and reload an old slide bookmark. Expect the same Plan identity and the intended active sidebar entry throughout.

**Observed after implementation:** Full regular server suite passed on the final stable source; the focused Plan server race tests passed. Chromium tested navigation, history, overview images/citations and legacy slide routing.

Completion means the behavior and invariants above are demonstrated, not merely that files changed or a worker reported done. The manager would review the diff and evidence against this outcome. This example was actually implemented by one agent; it does not invent worker assignments or commits.

## Sizing

One reader routing/navigation deliverable, estimated at up to two human developer days.
