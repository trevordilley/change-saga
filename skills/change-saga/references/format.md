# Format quick reference

Use this reference only to orient around resource shapes and stable target
identities. The installed CLI remains authoritative: use `change-saga spec
--json` for resources and legal relation endpoints, command `-h` for mutation
syntax, and `change-saga query schema <operation>` for response shape. Do not
guess storage constraints from this summary alone. Read the matching persisted
JSON schemas and `SPEC.md`; [direct editing and merging](raw-data.md) is explicitly
supported alongside CLI commands.

## App shape

There is one Saga format, version 5. The recommended idiom is one Saga per
repository, `change.saga` at its root, which `change-saga init` creates by
default; any `<name>.saga` directory is equally valid. A monorepo keeps one
`change.saga` and documents each app through its own features:

```text
change.saga/
  saga.json
  theme.css           optional token overrides; see theme.md
  ___overview/
  ___personas/
  ___designsystem/
  ___whiteboards/<board-id>/current.json
  ___onboarding/
  ___labels/<id>.json       # shared label names; feature plans reference URNs
  ___milestones/<id>.json   # shared milestone names; feature plans reference URNs
  ___featureflags/
  ___features/<feature>.feature/
    ___requirements/
    ___design/
    ___quality/
    ___slides/<deck>.deck/
  ___reviews/<review>.review/
  ___plans/<plan>.plan/
  ___claims/
  ___verifications/
  ___merges/
```

The layout is part of the open authoring format. Use queries or raw inspection to
discover resources, and CLI commands or schema-aware direct edits to change them.

## Ways of Working

Overview has a defined optional SDLC area at `___overview/ways-of-working`:
`work-standards.fragment` is the **Definition of Done** overview essay; its fixed
child workflow essays are `definition-of-done/{features,tasks,bugs}.fragment`,
with titles **Features**, **Tasks** and **Bugs**, in that order, following
`schema/v5/definition-of-done-work-kind.schema.json`. These explain how work
becomes defined and what makes it complete; workflows and Jira mappings are data.
`___slides/{version-control-strategy,reviewing-work,releasing-work}.deck` holds
**Version Control Strategy**, **Reviewing Work** and **Releasing Work**.
Use role `ways-of-working`; preserve these IDs, titles and page order.

Discover schemas/storage through `spec --json` at `ways_of_working`, and ordered
page targets with `query overview` at `data.ways_of_working`. Read pages with the
ordinary fragment/children/slide queries. Author with
`overview set-work-standards` (add `--kind features|tasks|bugs` for a child essay), `add-deck --role ways-of-working`,
`apply-slide`, `deck overview`, `add-landmark`, `cover`, or schema-aware raw edits.
Process Items may carry optional curated exact committed documentation, workflow,
script and code references. They owe no implementation criteria or changed-line
coverage and carry no review decisions. Distinguish documented policy, mechanisms,
recommendations and unknown repository settings. Never invent agreements.

This is a specific product area, not arbitrary Overview navigation. Missing pages
are valid and require no migration. An older reader rejects the new directory
and role; upgrade rather than stripping new data.

## Windows path portability

Deck records retain a 64-byte filename format limit on every platform. Absolute
paths exceeding the 240-byte compatibility budget produce warnings only on
Windows. These warnings do not invalidate the Saga or block loading or authoring;
actual filesystem failures still return errors. macOS and Linux do not emit these
checkout-location warnings. This is not a guarantee that every Windows tool can
handle the same long path.

Creation warnings allow space for a full 64-byte filename; validation measures
each existing filename. The diagnostic reports the directory, filename allowance,
total length, and reduction needed for compatibility. On Windows, use a shorter
checkout/worktree or Saga location to resolve the warning. Preserve uncommitted
work and managed workspaces; use a separate checkout at a shorter path when
appropriate instead of moving an active managed workspace behind its manager.
Before creating a new record, shorter deck or review IDs can also help. Preserve stable IDs when reorganizing paths. Direct changes to stored filenames
and packages must retain their format constraints and update coupled references. Run
`change-saga validate --json <saga>` at the shorter location to verify the warning
is resolved. Basename and structural format errors remain errors on all platforms.

## Technical design layout

Technical design combines `___overview/technical-design.fragment`, optional
`technical-design-<page>.fragment` supporting essays, and four whiteboards with
IDs `data-model`, `infrastructure`, `data-flows`, and `architecture`.

Named technical-design whiteboards use the shared diagram schema and editable current records whose history is Git. Their directory placement determines the format; there is
no kind discriminator. Publish and inspect them with the public `whiteboard`
commands described in [diagrams.md](diagrams.md#named-whiteboards).

For technical definitions, use the [inventory authoring guidance](diagrams.md#existing-inventory-definitions-components-and-systems).

## Stable targets

Query responses and mutation results return the URNs to reuse. Common forms
are:

```text
urn:change-saga:<saga>:saga
urn:change-saga:<saga>:persona:<persona>
urn:change-saga:<saga>:story:<story>
urn:change-saga:<saga>:story:<story>:criterion:<criterion>
urn:change-saga:<saga>:term:<term>
urn:change-saga:<saga>:deck:<deck>
urn:change-saga:<saga>:slide:<slide>
urn:change-saga:<saga>:slide:<slide>:item:<item>
urn:change-saga:<saga>:chapter:<chapter>
urn:change-saga:<saga>:section:<section>
urn:change-saga:<saga>:fragment:<fragment>
urn:change-saga:<saga>:fragment:<fragment>:landmark:<landmark>
urn:change-saga:<saga>:review:<review>:slide:<slide>:item:<item>
```

No listed story, deck, slide, or Item URN includes its feature. Do not parse a
URN to infer a resource's current feature or lifecycle head; query it.

## Authoritative discovery

- `change-saga --help` lists top-level commands.
- `change-saga <command> -h` and family help list exact flags and subcommands.
- `change-saga spec --json` lists resources, relations, and command shapes.
- `change-saga query schema <operation>` describes response paths and
  pagination without opening a Saga.
- `change-saga status --json <saga>` supplies the ordered work queue but no
  verdict.
- `change-saga validate --json <saga>` checks the authored result.

Use `--json` where a mutation offers a machine-readable result. When the Saga
is separate from its source repository, consult
[integration.md](integration.md) before using `--repo`. For reading,
pagination, and conflict-preserving projections, consult [query.md](query.md).
