# Plan CLI compatibility and diagnosis

Use a pinned release that supports the fields in the actual Saga. **v0.9.1 ships
Git-owned current records and native Plan checkpoints. v0.10.0 adds typed
human-supplied assumptions and Plan Data Model assessments, including whiteboard
sources, change bindings and entity/relationship source links.** Upgrade readers
before writing those optional fields; v0.9.1 rejects them. Existing phased Plans without
them remain readable by v0.10.0 without migration.

The root manifest remains version 5 across these changes, so its version alone
does not establish compatibility. Check the running executable with `doctor`,
then validate the whole Saga without changing it. See
[the migration contract](git-owned-history.md).

## Capability matrix

| Release | Plan layout | Plan authoring | Plan queries | Native checkpoints | Current records | Assumptions and Data Model |
| --- | --- | --- | --- | --- | --- | --- |
| v0.9.1 | Phases | Yes | Yes | Yes | Yes; legacy reads retained | Rejected |
| v0.10.0 | Phases | Yes | Yes | Yes | Yes; legacy reads retained | Yes; typed assumptions, whiteboard source/bindings and entity links |

The following rows are historical compatibility evidence, not recommended builds
for new authoring:

| Historical build | Plan layout | Plan authoring | Plan queries | Native checkpoints | Current records |
| --- | --- | --- | --- | --- | --- |
| Observed `0.5.1-local.removal` binary | Legacy waves/work items | Old workflow | No | Not verified | No |
| v0.7.0 (`0b399de788e8`) | Phases | Yes | No | Rejected | Rejected |
| v0.8.0 (`cd8a55c74ffe`) | Phases | Yes | Yes | Rejected | Rejected |
| Git-owned-history base `6536dafb9affaa8318a22adfcfddcf48aea48de7` and diagnostic build `ce8d796d` | Phases | Yes | Yes | Rejected | Yes; legacy reads retained |

Native fields include `phases[].checkpoint` and `checkpoint_passer`. Even an
empty checkpoint object carries semantics. Strict JSON decoding is intentional:
never strip unknown fields, replace checkpoints with ordinary phases, or retry
through a reader that silently drops data. Wave/work-item data needs an explicit,
reviewed migration; changing field names is not a supported conversion. v0.9.1
and v0.10.0 retain strict rejection of unknown checkpoint fields and legacy waves.
Reads do not pass gates.

### Format support and reader behavior

Loading the records does not imply that an older reader has every later UI
change. v0.10.0 supports the current Plan fields, but its Tasks board can fold
work across checkpoints. The always-visible peer Tasks behavior was added after
v0.10.0, together with guidance requiring completed research and prototypes
before a concrete implementation Plan. Those changes add no persisted fields.
Use an exact source build containing that change until a release includes it;
do not diagnose the older UI behavior as an incompatible Saga format.

## Edit scope without replacing identities

Use `plan set` to update an open Plan's title and deck objective. A title edit
updates both the Plan record and its deck; omitted fields, Tasks, phases,
checkpoint expectations and passes stay unchanged. The objective must contain
1 to 240 characters. Delivered Plans remain immutable.

```sh
change-saga plan set --plan PLAN_ID --title "Revised scope" \
  --objective "Explain the approved operational access boundary." --dry-run --json PATH
change-saga plan set --plan PLAN_ID --title "Revised scope" \
  --objective "Explain the approved operational access boundary." PATH
```

`--checkpoint-passer person|agent` remains a separate optional flag. Changing
display text does not change that authority. `--json` reports the changed fields
and paths; `--dry-run` writes nothing. A failed edit restores any files written
by the operation. Git retains committed earlier content.

Story wording already has an edit command; it does not require new revision IDs:

```sh
change-saga story revise --story urn:change-saga:SAGA:story:STORY_ID \
  --title "Revised story title" --statement "As a user, I can ..." PATH
change-saga story revise --story urn:change-saga:SAGA:story:STORY_ID \
  --overview-source revised-story.md PATH
```

Omitted story fields retain their current values, including criteria, personas
and citations. A structured `--from` supplies complete content instead. Editing
an already current story no longer normalizes unrelated legacy packages, so an
independent legacy whiteboard fork does not block that edit or get resolved as
a side effect. The requirements domain still loads strictly and validates the
authored story and its references. Unknown fields and invalid requirements
remain errors. A legacy target still requires pin-preserving normalization;
competing legacy values or missing pin sources continue to block it explicitly.
This is not a bypass for unresolved target content or malformed JSON.

## Diagnose the actual invocation

Ask the person seeing the failure to run these in the **same shell/environment**
as the failing command (including an IDE or agent's environment if applicable):

```sh
type -a change-saga
change-saga version
change-saga query schema plans
```

Capture the exit codes, exact failing command, exact error, and whether the Saga
has been normalized or contains native checkpoints. A missing query operation
does not prove authoring is absent. An unknown field is a data/reader mismatch,
not a reason to delete content. On PowerShell use
`Get-Command change-saga -All` for executable resolution.

v0.9.1 and later provide:

```sh
/absolute/path/to/change-saga doctor --json
/absolute/path/to/change-saga doctor --json /path/to/change.saga
```

`doctor` reports the executing file and symlink resolution, its SHA256, version,
Go toolchain, available VCS revision/dirty state, and separate Plan and Saga
capabilities. v0.10.0 reports `data_model`, `assumptions`,
`data_model_whiteboard` and `data_model_entity_links` under `capabilities.plans`,
in addition to checkpoint support; `capabilities.saga.current_records` describes
current-record support. Older diagnostic reports can omit newer capability keys;
absence is not evidence of support. VCS fields can be unavailable; a version label
by itself is not proof of source identity. A checksum identifies file bytes, not their provenance.
The JSON schema is `change-saga.doctor/v1`. With a Saga path, it runs the same
whole-Saga validation as `validate`, including requirements, prototypes, quality,
inventory and whiteboards. Invalid or unreadable data exits 1 with its findings
in the report; without a path it reports capabilities only. Warnings do not fail
validation. It does not normalize, repin, repair, contact services, execute other
PATH candidates, or establish semantic correctness of the documentation.

Run `query schema plan` and `query schema task` too when those operations matter.
Then validate the **whole** Saga with the selected absolute binary and exercise
the needed queries. A schema probe alone never certifies a particular Saga.
Use that same binary for authoring and serving, including any long-lived reader
process. Restart a reader after deliberately changing builds.

## Pin one build for the data

Prefer a pinned released binary for supported data:

- [v0.9.1](https://github.com/trevordilley/change-saga/releases/tag/v0.9.1)
  supports current records and native checkpoints, without the later optional
  Plan fields.
- [v0.10.0](https://github.com/trevordilley/change-saga/releases/tag/v0.10.0)
  also supports typed assumptions and the Data Model whiteboard and source links.
  Use it for Sagas containing those fields.

Download the platform archive and `SHA256SUMS` from the same release and verify
the archive before extracting it into a separate directory. The pinned installer
also checks the archive against that release's `SHA256SUMS`. See
[release artifact verification](releasing.md#artifacts) for checksums and build
provenance. Do not use `latest` or overwrite a working binary as a diagnostic
step. Record the selected tag, binary path, checksum and validation result.

Use an exact reviewed source commit when unreleased behavior is required, such
as the always-visible Tasks change described above. Build from a separate clean
checkout with the toolchain pinned by that checkout's `.go-version`, keeping
PATH and the working Saga unchanged. From that checkout:

```sh
SAGA_BUILD_COMMIT=$(git rev-parse HEAD)
test -z "$(git status --porcelain)" || exit 1
SAGA_BUILD_DIR=$(mktemp -d)
GOTOOLCHAIN=local go build -trimpath \
  -ldflags "-X github.com/twentyideas/changesaga/internal/cli.Version=source-$SAGA_BUILD_COMMIT -X github.com/twentyideas/changesaga/internal/cli.Commit=$SAGA_BUILD_COMMIT" \
  -o "$SAGA_BUILD_DIR/change-saga" ./cmd/change-saga
"$SAGA_BUILD_DIR/change-saga" version
"$SAGA_BUILD_DIR/change-saga" doctor --json /path/to/change.saga
"$SAGA_BUILD_DIR/change-saga" query plans --saga /path/to/change.saga
```

Record the full reviewed commit, toolchain, absolute binary path, SHA256 and
validation result together. The `source-<commit>` version is a local build label,
not a release. Keep that exact executable for authoring, queries and serving.

Agree on the build **before writing**. Writers can normalize encountered legacy
packages; upgrade all readers first. Git owns content history; preserve stable
identities, actual review facts, checkpoint authority and passes, exact
commit/digest evidence and stale pins. Diagnosis must not normalize, delete gates,
repin evidence or otherwise repair the Saga. To inspect a pre-normalization
layout, use its Git commit in a separate checkout. See
[checkpoint integration and Git migration](checkpoint-integration.md) for the
historical integration and repair contract.

## Release evidence (2026-11-28)

The local release tags and their tagged changelogs, Plan schemas and `doctor`
implementation establish the matrix above:

- v0.9.1 resolves to `ee5b334c60ea39a0ca01e9858cf9f068a57149a1`.
  Its changelog records current records, native checkpoints and read-only
  diagnostics; its `doctor` reports checkpoint and current-record support.
- v0.10.0 resolves to `e4a9b5fea3d70674cc21c39131c33b2cf2a94769`.
  Its Plan schema accepts `assumptions` and `data_model`, including diagram,
  binding and source-link fields; its `doctor` reports the corresponding
  capabilities. Its changelog requires upgrading older readers before authoring
  those optional fields.
- Post-v0.10.0 commit `447256cce540a956901e94436e82ea57be1ea5e9`
  removes Task folding and strengthens implementation-Task guidance. The diff
  from v0.10.0 changes reader behavior and guidance without changing JSON schemas.

These are tagged-source checks, not a fresh download or attestation verification
of release assets. Validate the selected executable and actual Saga as described
above.

## Historical audit evidence and limits (2026-11-20)

These observations were recorded before v0.9.1 and v0.10.0. They explain older
failures and do not describe the current release or the reader on another machine.

- The [v0.8.0 release](https://github.com/trevordilley/change-saga/releases/tag/v0.8.0)
  was published 2026-11-03 at 03:43:18 UTC. Its tag resolves to
  `cd8a55c74ffe109f3452071d6eb317081c98e53c`. The tagged changelog and
  `internal/cli/query.go` add the three Plan queries; v0.7.0 already defines
  `PlanPhase`, `phases`, `plan add-phase` and `task --phase`.
- That audit downloaded the Darwin ARM64 release archive and verified it
  against its release `SHA256SUMS`:
  `1c213962e845843534ed5310d8efb9d75861b4caa0b7c131612ad12a3658f4b8`.
  It reports `0.8.0 (cd8a55c74ffe)`, answers `query schema plans`, and exits 1
  validating the then-current normalized repository Saga, rejecting current-slide
  `$schema` and unfamiliar current records. Release provenance was not independently
  attestation-verified in this audit.
- In an isolated legacy-layout Saga, the installed v0.7.0 successfully created
  a Plan and added a phase; the checksummed v0.8.0 release then read that phase
  through `query plan`. Adding `phases[].checkpoint: {}` made both v0.8.0 and
  `ce8d796d` reject the query, retaining the checkpoint bytes. That diagnostic
  build's whole-Saga `doctor` also validated the repository's normalized
  Saga successfully (235 warnings, no errors); it did not refresh any pins.
- In that audit environment, `type -a` resolved `~/.local/bin/change-saga` first:
  `0.7.0 (0b399de788e8)`, which rejected `query schema plans` as an unknown
  schema operation. `/opt/homebrew/bin/change-saga` reported
  `0.5.1-local.removal (4ba5fcad71d4-dirty)`; its schema catalog contained
  `waves`, `work-items`, `work-events`, and `work-conflicts`, not Plan queries.
  These observations did not establish another user's executable or capabilities.

For a new report, collect that user's resolved executable, version/build, exact
failing command and exact error together with the diagnostic output. Do not
attribute these historical observations to their machine or select a build from
an old environment snapshot.
