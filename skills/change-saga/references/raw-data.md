# Edit and merge the Saga directly

**AI agents are explicitly allowed to read, search, edit, create, move, delete and
merge raw Saga data within the user's requested scope.** The `.saga` files are an
open, Git-friendly authoring format. CLI commands are conveniences, not an exclusive
write API or a ceiling on what an agent can accomplish. Direct editing is a normal
workflow, including when a command exists. A missing CLI operation is not a reason
to stop work that the schema and reader support.

**Proceed with direct edits when the authorized task needs them.** Do not refuse,
stall, request a bespoke command, or ask for separate permission solely because a
CLI writer is missing or incomplete. This also applies when an existing command
could perform the edit: authoring method is your choice. Use AI judgment to resolve
the data; ask the human about genuinely ambiguous intent, not a tool's coverage.
We cannot anticipate every useful operation in advance, and the tools are not a
boundary around the open format.

## Understand the format before editing

Use `change-saga spec --json` to discover resource identities, storage layouts,
schema references, diagram vocabulary and invariants. Read the affected record's
`$schema`, the matching JSON schemas (in `schema/v5/` in the matching Change Saga
checkout), and the relevant parts of `SPEC.md`. Follow schema references as needed.
Use the schema version supported by the reader that will open the result.

`change-saga query schema OPERATION` describes a **query's response and pagination**;
it is not the JSON schema for a persisted record. Query projections, authoring
request envelopes and stored data may have different shapes. Inspect the actual
persisted schema before copying a query result or command request into a file.
`query`, `diagram describe` and `whiteboard describe` remain useful for semantic
inspection; ordinary file tools are equally available for the affected raw data.

## Use the merge helpers without depending on them

- `preintegrate --ref A --ref B --repo REPOSITORY --json SAGA` compares committed
  snapshots for certain stable-ID collisions and overlapping story intent. It is
  advisory, has partial coverage and does not inspect uncommitted conflict files.
- Git supplies the actual merge base, both branches and unresolved index stages.
  Inspect conflicted paths with `git diff --name-only --diff-filter=U` and the
  available stages with `git ls-files -u -- path/to/record`. Read the present base,
  ours and theirs versions with `git show :1:path/to/record`, `:2:` and `:3:`.
  Add/delete and rename conflicts may not have every stage; inspect what exists.
  Establish the actual commit provenance, especially during rebases; ours/theirs
  labels do not decide the intended combined meaning.
  For committed comparisons, use `git merge-base`, `git show` and `git diff`.
- `spec --json` and persisted JSON schemas explain storage and references;
  `query history` helps explain a record's changes. Query/diagram/whiteboard
  inspection can add semantic context without replacing direct file inspection.
- `validate`, `diagram check`, relevant `whiteboard check`, and `reconcile` help
  identify integrity errors, stale generated visuals and affected evidence. Use
  the reader and `visual-qa` where supported to inspect the rendered result.

Use the available helpers, then complete the merge yourself. If a helper is absent
or does not understand the affected record type, continue with Git, schemas and raw
files. Report its limited coverage accurately; do not turn it into a merge veto.

## Resolve the content, not just the conflict markers

For a Git conflict, inspect the base and both branches. Understand each contribution
and combine their intended content, identities and relationships. Do not discard
one side wholesale just to obtain parseable JSON. Preserve stable IDs, Task and
story links, assumption statements and human-input provenance, source pins and
actual review/run facts unless the requested change deliberately changes them.
A title change does not require replacing an identity.

Keep the whole affected package coherent: manifests, diagrams, Markdown, assets,
selectors, relative paths, filenames, memberships and references. Regenerate derived
visuals through the renderer where useful, or update their coupled source/asset
metadata correctly when editing directly. Asset digests must describe the actual
asset bytes. Exact code/source evidence pins retain the evidence they actually name;
do not refresh them merely to hide stale evidence or make checks pass.

Git owns the history, authorship, branches and merges. Do not add another content
revision graph. Keep human-supplied assumptions human-supplied and record only real
observations, decisions and execution results. Direct file access does not authorize
inventing product intent, approvals or evidence.

## Validate, render and inspect

After raw edits or a merge:

1. Run `change-saga validate --json SAGA` and resolve relevant integrity errors.
   Run applicable coverage, reference and domain checks discovered through help.
   Do not weaken validation or discard authored content to obtain a green result.
2. Open the Saga with the same reader build and inspect the affected pages, slides
   and whiteboards. Use `visual-qa` where supported, browser screenshots or the
   actual reader. Check reading size, relevant viewport sizes and themes.
3. Inspect the meaning as well as the pixels: endpoints, cardinalities, arrow roles,
   Task/slide links, assumptions, before/after explanations and provenance. A schema
   pass and a successful render do not establish that the combined explanation is
   correct. Review the Git diff against both contributions.

Use the CLI, schema tools, scripts and direct editing together. The requirement is
coherent, truthful, validated and readable Saga data, not use of a particular writer.
