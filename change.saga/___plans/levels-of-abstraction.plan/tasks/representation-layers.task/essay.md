# Render abstraction representations without hiding child transforms {#task-overview}

Deliver the existing story `reveal-contained-diagrams` through the bounded change below. The
completion evidence below records what is implemented and verified.

## Starting point and intended change {#current-and-change}

Limit this Task to primitive/group representation paint in render.go and the fixed detailed presentation policy. Composed frames, server allowlists and Plan Data Model are assigned to composed-representation-layers.

Inspected baseline integration points (not proof of future behavior):

- `internal/diagram/render.go:120-164` — Recursive group rendering currently combines transform ownership with painted content.
- `internal/diagram/composition_render.go:57-111` — Pinned frames render a transform-bearing detail group and a separate summary.
- `internal/server/whiteboard.go:79-117` — Named whiteboards resolve SVG, enhance exact source controls and retain their opening viewport.
- `internal/server/whiteboard.go:166-174` — The inline SVG attribute allowlist currently has no abstraction attributes.

## Implementation {#implementation}

1. Keep positioned transform wrappers separate from the primitive representation group so a summary fade does not hide sibling/revealing children with geometric Parent.
2. In abstraction mode freeze detail presentation: suppress legacy overview-only paint, retain detail-only paint and authored field detail; disable scale-driven automatic summaries. Keep legacy fields/pins saved. Ordinary documents retain their legacy presentation rules.
3. Render node/group/text/code/note/edge primitive fixtures with stable IDs, source/evidence selectors and a clearly bounded interactive metadata contract. Do not add camera or iframe lifecycle work here.

## Dependencies and human input {#dependencies}

Phase: `representation`. Dependencies: compile-instance-levels, project-depth-and-opacity.
Relevant slides: compact-control, crossfade, outcome, relationships. Applicable human input:
existing-sagas, intuitive-zoom. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/diagram ./internal/server ./internal/requirements -run 'Test(Abstraction|Whiteboard|Composition|Render)'
```

Primitive golden/DOM checks show preserved transforms and one detailed presentation with no second scale gate. Composed integration can build on this seam without rewriting every primitive.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

1.5 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Implementation evidence {#implementation-evidence}

`7e8b743f` separates stable semantic paint IDs from positioned geometric
wrappers and retains detailed field paint in opted-in scopes. Primitive
rendering/DOM assertions passed for hidden parent paint with visible children,
legacy precedence and ordinary-document presentation. The later composed and
Chromium fixture checks passed, with screenshot inspection of one/many levels.

The final Go 1.26.6 diagram, CLI, requirements, server and grammar suites
passed. These observations do not pass the next human checkpoint or establish
the human Assumptions and Expectations. Original baseline pins remain exact.
