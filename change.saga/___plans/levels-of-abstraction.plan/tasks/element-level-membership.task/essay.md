# Expose level membership for plain and nested elements {#task-overview}

Deliver the existing story `see-and-select-abstraction-level` through the bounded change below. The
completion evidence below records implemented canonical membership inspection.

## Starting point and intended change {#current-and-change}

Add membership interaction from the full canonical instance index, independently of evidence metadata. Reuse native interaction placement/dismissal without assuming enhanceWhiteboardElements already makes every element interactive.

Inspected baseline integration points (not proof of future behavior):

- `internal/server/whiteboard_elements.go:26-71` — Existing enhancement returns early without metadata and only marks selected host elements.
- `internal/server/diagram_interactions.go:7-45` — Native interaction registration currently requires tabindex plus metadata/note support.

## Implementation {#implementation}

1. Register every nondecorative node/frame/diagram and connection, including plain host elements with no source/evidence links and nested/repeated instances. Do not manufacture evidence or source links.
2. Show authored level names and explain effective connection membership and frame gates. Frozen sources report their fixed source level plus active host range; mapped appearances report the resolved membership.
3. Provide hover, keyboard focus and touch inspection. Reuse existing interaction pause/dismissal and geometric connection hit regions; remove hidden representations from interaction and show no stale popover after camera changes.

## Dependencies and human input {#dependencies}

Phase: `reader-controls`. Dependencies: scene-visibility-runtime, inspect-abstraction-metadata, reader-fixture.
Relevant slides: compact-control. Applicable human input:
intuitive-zoom, compact-depth-and-membership. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/server -run 'Test(AbstractionMembership|Whiteboard)'; cd e2e && npm test -- tests/whiteboard-abstraction.spec.ts --grep membership
```

The membership criterion works on evidence-free and imported elements, not only metadata-bearing host nodes; focus/touch and clipped edge cases retain accessible feedback.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

2 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Implementation evidence {#implementation-evidence}

The browser derives authored names, effective board memberships, frozen/mapped
source explanations and endpoint/frame restrictions from the full compiled
canonical instance index. Native interaction registration includes evidence-free
nodes, repeated imports, frames, unbounded groups and connections. It retains
existing note/evidence controls without manufacturing links. Keyboard placement
uses cached authored geometry, including a child union for unbounded groups;
connection hit regions retain native tracing. Camera changes clear transient
feedback and restore current keyboard inspection after settling. Hidden
representations cannot open membership through touch inspection.

The final Chromium membership check passed, including focus, touch, named
memberships, frames/groups, endpoint restriction, evidence-free content and
card bounds at a narrow dark viewport. Light and narrow dark screenshots were
inspected. A legacy overview/entity/note whiteboard interaction regression passed
after the native helper changes. The full pinned Go diagram/server suites passed
before the final small follow-ups; focused server/application JavaScript checks
and Node 22.22.3 typecheck then passed. The Home follow-up and camera resize checks
also passed, including boards without an authored opening region and ordinary,
one-level and multi-level resize.

This completes the bounded membership implementation. Final focus transfer,
iframe lifetime and the depth gauge remain separate Tasks. No observation here
proves physical pinch, human assumptions, or passes experience review. Exact
implementation pins supplement the original baseline references.
