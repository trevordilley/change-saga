# Render one selected abstraction level in deterministic SVG {#task-overview}

Deliver the existing story `follow-depth-specific-connections` through the bounded change below. This
is planned implementation, not a claim that the behavior already exists.

## Starting point and intended change {#current-and-change}

Render a deterministic single selected anchor with the same fixed-detail, expansion, frame-gate and frozen/mapped-source rules as interactive output. This Go renderer depends on representation/domain contracts, not browser focus or iframe lifecycle.

Inspected baseline integration points (not proof of future behavior):

- `internal/diagram/render.go:20-23` — Existing render Options to extend.
- `internal/diagram/render.go:120-164` — Recursive group rendering currently combines transform ownership with painted content.
- `internal/diagram/composition_render.go:57-111` — Pinned frames render a transform-bearing detail group and a separate summary.
- `internal/diagram/composition_render.go:11-20` — Composition render currently draws the same tree without a level option.

## Implementation {#implementation}

1. Add explicit static/interactive mode plus selected level in Options. Default static output to authored initial/first level; unknown IDs fail. One-level output has no fades or invented levels.
2. Thread selection through composed sources; frozen sources use their pinned opening level, mapped sources clamp at the final child level within the active host frame. Suppress legacy overview-only paint and keep detailed form consistently.
3. Exclude inactive representations, labels, markers and controls while preserving transforms. Golden checks at each anchor must match browser anchor snapshots and preserve ordinary legacy SVG output.

## Dependencies and human input {#dependencies}

Phase: `static-output`. Dependencies: composed-representation-layers, project-depth-and-opacity.
Relevant slides: compatibility, composition. Applicable human input:
existing-sagas, intuitive-zoom. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/diagram -run 'Test(Abstraction|Render|Composition)'
```

Static output never overlays all depths; endpoints and imported contents agree with the interactive anchor, including one-level hosts and partial-host maps.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

2 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Implementation evidence

Static Options.Level selects a stable root level ID; omission selects the authored
initial/first level. Unknown IDs and static selection in interactive mode are
rejected. The same compiled projection picks a discrete source representation,
including mapped/clamped and frozen sources. Inactive semantic paint is omitted
before labels or markers are generated. Geometric wrappers remain, so an inactive
container does not remove active geometric children. Ordinary drawings without
metadata keep the original rendering path.

The focused static tests passed. Four exact serialized anchor goldens cover
transforms, endpoints and marker omission; mapped/frozen and one-level cases,
default initial selection, invalid selection, deterministic bytes and immutable
source data passed. The broader diagram run exposed an unrelated missing
label_box in the new merge fixture; that input has been corrected and its rerun
is pending. The static cases themselves passed in that normal golden-check run.
These checks do not establish human assumptions or final acceptance.
