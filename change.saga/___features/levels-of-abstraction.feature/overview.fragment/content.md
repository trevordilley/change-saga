# Levels of abstraction {#levels-of-abstraction}

Readers can explore an architecture from its overview down to its details
without losing the surrounding context. A diagram has named levels of
abstraction, and a compact read-only depth gauge shows where the reader is: abstract at the top
and concrete at the bottom. Hovering an element reveals its named memberships.

Physical zoom works on every whiteboard, whether it has one abstraction level
or many. A one-level board keeps its abstraction content while its geometry
zooms normally. On multi-level boards, zooming in descends toward detail and
zooming out returns toward the overview.
As the reader descends, contained diagrams fade in and replace their
containing diagrams in the same region. A diagram can span several levels,
retaining its identity and level of detail while other diagrams unfold around
it. Connections can become visible at different depths to explain more
specific relationships.

The initial interaction study is a standalone HTML prototype. It explores four
editable level names, continuous crossfades, persistent diagrams, and changing
connections. Normal touchpad pinch and Ctrl/Cmd + mouse-wheel zoom drive the
same camera depth; ordinary scrolling pans. The earlier prototype has a slider
and large sidebar. Those are not the production design: the gauge is read-only,
with any named-level navigation outside it.

This is planned work. The prototype uses example architecture and does not
change Change Saga's diagram format or production renderer. The revised stories now define physical zoom, one-level behavior, Home, Fit,
resize and gauge/menu separation. The Plan reconciles existing camera behavior
with those requirements; the prototype is not evidence that they are implemented.

## Adopt without rewriting existing Sagas {#incremental-adoption}

Abstraction levels are optional diagram metadata. Upgrading the reader must
keep existing supported Sagas usable without a feature-specific migration or
rewrite. Shared camera corrections apply to old and new boards while preserving
saved content and exact identities. Authors opt in one drawing at a time;
unannotated elements remain visible across that drawing's levels, with connection
visibility also constrained by its endpoints. Ordinary saved drawings remain
untouched. Abstraction mode fixes detailed presentation so old overview/detail
automation cannot compete with the authored levels.
Older readers may reject newly annotated content, and must never silently
flatten it or discard the new metadata when saving.

## Technical design draft {#technical-design-draft}

The [technical approach](#feature-design) develops the proposed durable model,
reader projection, compatibility rules, and remaining design questions. Explore
the [logical data model](/technical/whiteboards/abstraction-data-model) and
[reader pipeline](/technical/whiteboards/abstraction-runtime) alongside it.
These describe proposed behavior and retain links to the existing code they
would extend.

The [Levels of abstraction Plan](/plans/levels-of-abstraction) now contains the
draft implementation sequence, attached prototype, visual Data Model, and
walkthrough. Its assumptions, expectations, and concrete Task breakdown remain
under discussion.
