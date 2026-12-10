# Integrate imported representations and both whiteboard render paths {#task-overview}

Deliver the existing story `reveal-contained-diagrams` through the bounded change below. The
completion evidence below records what is implemented and verified.

## Starting point and intended change {#current-and-change}

Extend composed frames/connections and interactive server rendering after primitive representation layers exist. A frame range gates the entire imported source appearance; geometric groups only gate their own paint. Frozen/mapped source modes and fixed legacy detail must survive nested rendering.

Inspected baseline integration points (not proof of future behavior):

- `internal/diagram/composition_render.go:57-111` — Current nested frame render/options seam.
- `internal/server/whiteboard.go:166-174` — Inline SVG allowlist.
- `internal/server/plan_model.go:87-112` — Plan Data Model independently resolves/renders a composition and constructs a whiteboard.

## Implementation {#implementation}

1. Thread interactive/static options and compiled membership through compositionFrame and nested renderTree calls; keep canonical instance paths and exact evidence selectors.
2. Update the bounded SVG attribute allowlist and named-board builder. Also wire makePlanModelView in plan_model.go, which renders independently of requirements.resolveWhiteboard.
3. Test nested/repeated sources, opaque imports, connection gates and Plan Data Model canvas output separately. Source frames use separate host summary elements with expands, not scale-driven implicit summaries.

## Dependencies and human input {#dependencies}

Phase: `composition-markup`. Dependencies: representation-layers, compile-instance-levels.
Relevant slides: compatibility, composition, execution. Applicable human input:
existing-sagas, intuitive-zoom. Preserve the human statements and keep them
unverified until actual observations support or refute them. Checkpoints in the
Plan gate execution; this document passes none. General app/sidebar UX remains
outside scope.

## Verification and completion {#verification}

Run after implementation with the repository's pinned toolchains and tracked
execution workflow:

```sh
go test ./internal/diagram ./internal/server -run 'Test(Abstraction|Composition|Whiteboard|PlanModel)'
```

A child replacement preserves world transforms; a frame outside its host range gates all its imported content; both named whiteboards and Plan Data Model receive the same interactive metadata.

Record real results and inspect the diff/output before reporting done. No command
listed here is evidence that the proposed implementation has already passed.

## Size {#size}

2 human developer day(s), coding without AI help, for this bounded
change using the cited existing infrastructure. Dependent work is assigned to
separate Tasks rather than hidden in this estimate.

## Implementation evidence {#implementation-evidence}

`c4fdb3e2` integrates independent frame/imported layers, exact connections and
both named-board/Plan Data Model metadata paths. The first production fixture
run found an ERD visual-policy rejection of pointer-events. The Task was reopened;
`f36a7ae3` fixes that path and adds a regression using real ERD publication.
Subsequent pinned Go and Chromium fixture checks passed. Opaque imports remain
whole; automatic legacy policies skip fixed detailed scopes.

The final Go 1.26.6 diagram, CLI, requirements, server and grammar suites
passed. These observations do not pass the next human checkpoint or establish
the human Assumptions and Expectations. Original baseline pins remain exact.
