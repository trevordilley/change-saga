# Levels of abstraction: request notes {#request-notes}

Source: the user's discussion in this workspace on 2026-12-08 while creating
and trying the standalone Levels of abstraction prototype.

The user described abstractions as levels of detail for diagrams. Zooming
should move through those levels, with a visible widget showing the reader's
current depth. Descending reveals contained diagrams, which fade in and replace
their containers. Some diagrams span several depths, keeping their own detail
while connections can appear at different levels.

After trying the prototype, the user requested normal mouse and touchpad zoom
controls, corrected the visible control name to **Levels of abstraction**, and
said they liked being able to name the levels. They then asked to attach the
prototype to the new feature and draft the user stories.

These notes preserve the source of the proposed stories. The story wording,
persona assignments, and acceptance criteria are drafts for review. The
prototype's four levels, sample names, exact thresholds, zoom percentages, and
example architecture do not establish production requirements. Authoring depth
intervals is a proposed author-facing counterpart to the requested experience;
the current prototype does not demonstrate an authoring interface for it.

Subsequent compatibility clarification from the user: existing Sagas should work
without being fully rewritten, since the new capability is largely a different
form of metadata. The user explicitly asked that the Change Saga design record
make this strategy clear. The design therefore requires optional metadata and
incremental adoption while distinguishing new-reader/old-data compatibility
from an older reader's ability to consume newly annotated diagrams.
