# Select runnable verification from recorded intent

A canonical test case is a human-readable verification scenario. It can link to
unit, integration, or end-to-end implementation evidence without listing every
individual automated test function. One authored suite invocation can cover many
canonical cases. A label, package, project or custom wrapper script is just part
of that invocation's shell text; Change Saga does not discover its meaning from
filenames or runner conventions.

An author (human or AI) records those instructions once. Afterward, the CLI can
select and emit them mechanically from a Git diff, without AI assistance:

```sh
change-saga quality list --against v1.0 --head v1.1 --json change.saga
change-saga quality exec --against main --head HEAD --format sh change.saga > selected-tests.sh
change-saga quality list --story STORY_ID --json change.saga
change-saga quality exec --criterion CRITERION_URN --format json change.saga
change-saga quality exec --all --format sh change.saga
```

Comparisons are exact `against..head` comparisons, including release tags. They do
not require a Saga Review or GitHub PR. `--review ID` optionally uses the existing
review range resolver. The source checkout can be supplied with `--repo PATH`.
Story and criterion selection conservatively include all linked cases of the
whole story, and say so. Diff selection reuses the review planner's recorded
source → dependency → story traversal, plus cases whose own evidence or execution
dependencies intersect the changed code. It never infers dependencies from
names or nearby files. Unmapped changes remain gaps.

`list` returns selected cases, reasons, criterion/story identities, exact source
evidence, invocation mappings and gaps. `exec` emits instructions; **it never
executes commands**, invokes a test runner, or records results. JSON retains the
ordered `execution[].blocks` with their context; the compatibility `commands`
array is a text index, not a substitute for that context. Exit 3 means the
selection is partial. Script stdout contains only the script; a partial script
retains the gaps as comments and the available current instructions. Callers
choose how to handle exit 3 before using a partial selection. Inspect scripts
before choosing to run them.

## Author execution documentation

Quality is a project reference under **Overview → Quality** (`/quality`). Its
**Test cases** catalog (`/quality/test-cases`) holds canonical human-readable
behavior in `___quality/test-cases/<id>.test/`. A case can verify criteria in
several stories or features. Feature and Roadmap pages reference that same case
through authored `verifies` relations; directory placement does not confer coverage.

**Automated testing** (`/quality/automated-testing`) contains test banks, each in
`___quality/banks/<id>.json` using [the bank schema](../schema/v5/test-bank.schema.json).
A bank names an explicit platform and optional runtime. Each automated entry has a
stable ID, `unit`, `integration` or `e2e` level, exact test `code` pins, optional
`implementation_under_test` pins, and canonical `cases` with exact definition pins.
Optional mapping `steps` limits the implemented portion; omit it for the entire
case. Unmapped steps remain explicit manual/additional verification gaps. An entry
can represent a suite or label rather than every test function. The same case may
have several implementations within and across banks (web, iOS, Android, JVM, .NET).

```sh
change-saga quality test-case add --id checkout --from case.json change.saga
change-saga quality bank set --from web-bank.json --dry-run --json change.saga
change-saga quality bank set --from web-bank.json change.saga
change-saga query quality-banks --saga change.saga --platform web
change-saga quality exec --against main --platform web --format sh change.saga
change-saga quality list --story checkout --bank web --json change.saga
```

The bank's native page is `/quality/banks/<id>`. Its ordered documentation blocks
reference automated entry IDs with `automated_tests`; the canonical case mapping
is authored once on the entry. Example pins below are placeholders: obtain actual
case content digests from `query quality` and exact code pins from committed source.

```json
{
  "$schema": "https://changesaga.dev/schema/v5/test-bank.schema.json",
  "version": 5,
  "id": "web",
  "title": "Web checkout automation",
  "platform": "web",
  "runtime": "Node / Playwright",
  "tests": [
    {
      "id": "checkout-smoke",
      "title": "Checkout smoke suite",
      "level": "e2e",
      "cases": [
        {
          "test_case": "urn:change-saga:shop:test-case:checkout",
          "test_revision": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        }
      ],
      "code": [
        {
          "commit": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
          "path": "tests/checkout.spec.ts",
          "digest": "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
        }
      ]
    }
  ],
  "blocks": [
    {
      "id": "requirements",
      "kind": "instructions",
      "prose": "Install the runtime and create a local fixture account. Supply environment values locally. Review manual device requirements."
    },
    {
      "id": "prepare",
      "kind": "setup",
      "shell": "export APP_ENV=test\n./scripts/prepare-fixtures.sh"
    },
    {
      "id": "smoke-suite",
      "kind": "invocation",
      "cwd": "apps/web",
      "prose": "One suite or label selector can implement many canonical cases.",
      "shell": "npm test -- --grep smoke",
      "automated_tests": [
        "checkout-smoke"
      ],
      "needs": [
        "prepare"
      ]
    },
    {
      "id": "cleanup",
      "kind": "cleanup",
      "shell": "./scripts/remove-fixtures.sh"
    }
  ]
}
```

Commands are arbitrary authored shell. Use `dotnet test --filter Category=Smoke`,
`./gradlew integrationTest`, `npm test -- --grep smoke`, `pwsh -File verify.ps1`,
or `./scripts/verify.sh --suite checkout` in the appropriate bank. Change Saga
does not interpret labels or invent runner arguments. A wrapper can manage any
project-specific runner behavior; pin its relevant source in block `code`.

Old Sagas without banks remain readable. Legacy feature-local cases/policies and
`execution.json` guides retain identities, pins, native routes and authoring
compatibility. New cases/policies default to project Quality; explicit `--feature`
retains legacy placement. Moving a case package unchanged preserves its identity
and content pins. Duplicate case IDs across locations are rejected. Legacy
case-level `automation` and `level` remain readable, but bank entries establish
modern implemented E2E classification; old automation is never guessed to be E2E.
Upgrade strict older readers before using project Quality or test banks.

Blocks retain array order. All instructions, setup and cleanup blocks are shared
by that document's selected invocations and included once. A selected invocation
appears once even if several selected cases map to it. Put identical suite commands
in one block with several mappings. Distinct authored blocks/documents retain their
contexts; text equality alone cannot prove their side effects redundant.

A document is one shell session, isolated from other documents. The emitted
session uses `set -e`; author explicit shell error handling or a wrapper where
needed. Shell variables,
functions and directory changes persist when a block omits `cwd`. An explicit
`cwd` runs only that block in a subshell, relative to the source checkout root.
Start the emitted script there. Earlier prerequisite blocks can be included with
`"needs": ["earlier-block-id"]`; dependency inclusion is transitive, and output
still uses the authored array order. Forward/cyclic needs are invalid. Independent
invocations may be omitted when not selected; declare prerequisites explicitly or
put them in shared setup. Cleanup is an ordered final command, not a trap: it is
not guaranteed after a failing command. Use an authored shell trap or wrapper when
failure cleanup is required. The emitter does not interpret or rearrange shell.

An invocation may contain prose instead of shell, to reference instructions or
manual work. It remains discoverable and reports `instructions_only` rather than
fabricating a runnable command. Canonical cases without a mapped bank implementation and manual portions stay explicit in direct selection. Missing commands, broken links, stale definitions, stale exact source
pins and unmapped code likewise remain visible.

## Reassess relevant changes

Quality staleness includes case definitions and criterion relation pins, exact
`test_implementation` and `implementation_under_test` source evidence, and
execution mappings. Optional block `code` contains the existing exact source
reference shape (`commit`, `path`, `digest`, optional `start`/`end` and `note`):
use it for the custom runner, configuration or setup script on which that block
actually depends. Pin the narrowest content that matters. Existing source
remapping preserves currency when lines only move or unrelated content changes.
Changing one invocation's dependency does not stale unrelated invocations.
Shared setup dependencies apply to the document's invocations.

Inspect `status --json`, `quality list --json`, and `quality coverage --json` after
changes. Read affected wording/code and explicitly reassess the relevant pins.
Reads never refresh them. Stale mappings/evidence cannot establish CURRENT E2E
coverage. A selected candidate is not a claim of current coverage or correctness.

The existing `review test-plan` remains compatible with old Sagas: when the Saga
has no execution documents, that adapter can still expose inert legacy command
metadata with run provenance. New `quality list`/`exec` always use authored
execution documentation and never recover commands from run records.

## Count E2E omissions without run results

```sh
change-saga quality coverage --json change.saga
change-saga quality coverage --platform ios --repo ../source --head HEAD change.saga
change-saga quality coverage --bank web --json change.saga
```

The report counts every current criterion of accepted stories in non-archived
features, both built and planned, including stories/criteria with zero tests.
Its three independent counts are:

- **Test definition coverage:** a current active `verifies` link to a proposed or
  active case with ordered steps; explicit step mappings must map that criterion.
  This is case presence, separate from the positive/negative/edge policy obligations
  reported by `check --covers quality`.
- **CURRENT implemented E2E coverage:** a qualifying definition explicitly authored
  on an active bank entry with `level: "e2e"`, current canonical case/step mappings,
  and current exact test `code` evidence for that criterion. Relevant
  stale definition/product-code evidence prevents current coverage. `unit` and
  `integration` remain useful classifications; unclassified or automated cases
  never become E2E merely because of their path or file extension.
- **Execution instruction availability:** a current mapped authored invocation
  (shell or prose), with current relevant block/prerequisite dependencies.
  Instructions can exist before implementation does.

A story is fully E2E-covered only when every in-scope criterion qualifies. The
report gives total, fully/partially/uncovered stories; total, covered/missing
criteria; missing IDs; and candidate reasons such as missing implementation,
stale relation/source, inactive case, absent classification or missing instructions.
Retired/deprecated cases and superseded relations never establish current coverage.
Neither coverage nor selection uses run results or asserts that tests passed.

## Local synthetic demo

Build a local binary with the repository's pinned Go toolchain, then create a new
isolated fixture directory:

```sh
GOTOOLCHAIN=go1.26.6 go build -o /tmp/change-saga-quality ./cmd/change-saga
python3 scripts/demo-quality-execution.py --cli /tmp/change-saga-quality --output /tmp/quality-demo
/tmp/change-saga-quality quality coverage --repo /tmp/quality-demo /tmp/quality-demo/change.saga
/tmp/change-saga-quality serve --addr 127.0.0.1:7462 --repo /tmp/quality-demo /tmp/quality-demo/change.saga
```

Open `http://127.0.0.1:7462/quality/banks/posix`. The fixture deliberately
shows partial/uncovered acceptance criteria. Its emitted `selected-tests.sh`
contains the selected invocation and explicit gap comments; the CLI returns 3
and the demo does not execute the script. Use a fresh output directory each time. The fixture's explicit
E2E classification is synthetic demonstration metadata, not a classification of
this repository's tests.

Top-level E2E counts mean at least one qualifying implementation in the selected
banks. The JSON `platforms` breakdown and readable platform counts show each
explicitly authored platform separately over the same criterion denominator.
`--bank` and `--platform` narrow implementation scope, while `--feature` narrows
story/criterion scope by authored relations. iOS coverage does not imply Android
coverage. There is no invented policy declaring which platforms each story must
support; a filtered report states its scope and missing IDs. Unit and integration
implementations remain valuable and visible without satisfying E2E counts.
