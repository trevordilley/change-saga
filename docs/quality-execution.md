# Select runnable verification from recorded intent

A canonical test case is a human-readable verification scenario. It can link to
unit, integration, or end-to-end implementation evidence without listing every
individual automated test function. One authored suite invocation can cover many
canonical cases. A label, package, project or custom wrapper script is authored
runner metadata or invocation text; Change Saga does not discover its meaning from
filenames or runner conventions.

An author (human or AI) records those instructions once. Afterward, the CLI can
select and emit them mechanically from a Git diff, without AI assistance:

```sh
change-saga quality list --against v1.0 --head v1.1 --json change.saga
change-saga quality exec --against main --head HEAD change.saga > selected-tests.sh
change-saga quality list --ref 'HEAD:src/checkout.cs#L42' --json change.saga
change-saga story list --ref 'COMMIT:src/checkout.cs#L42-L45' --json change.saga
change-saga quality exec --ref 'HEAD:src/checkout.cs#L42' --bank dotnet change.saga
change-saga quality list --story STORY_ID --json change.saga
change-saga quality list --criterion CRITERION_URN --json change.saga
change-saga quality exec --all change.saga
```

Comparisons are exact `against..head` comparisons, including release tags. They do
not require a Saga Review or GitHub PR. `--review ID` optionally uses the existing
review range resolver. The source checkout can be supplied with `--repo PATH`.
Story and criterion selection conservatively include all linked cases of the
whole story, and say so. Diff selection reuses the review planner's recorded
source → dependency → story traversal, plus cases whose own evidence or execution
dependencies intersect the changed code. Bank test/config dependencies select their
recorded entries; product dependencies select whole stories across banks. The
ownership walk includes all banks before applying output filters, so a known source
from an excluded bank does not become an unmapped change. Committed bank, case,
story and relation edits also select their current owners when the Saga lives in
the compared source repository. Historical run/evidence metadata edits do not
trigger selection; their recorded exact implementation source still participates
in the dependency walk. Bank edits conservatively select that bank; removed
or unknown Quality/intent records remain explicit gaps. It never infers dependencies from
names or nearby files. Unmapped changes remain gaps.

`list --json` returns selected cases, reasons, criterion/story identities, exact
source evidence, invocation mappings, rendered bank outputs and gaps. `exec`
interpolates the selected data into each bank's authored `template` and emits
**exactly that text**. The bank defines the output: shell, PowerShell, a runner
command, JSON, a file list or any other authored text. There is no `--format` or
`--json` override on `exec`, no CLI-chosen wrapper and no automatic execution.

Exit 3 means partial selection; inspect `quality list --json` for gaps. Templates
can expose `.Gaps` in their own output. Exit 0 reports no selection gaps, never a
passing result. Broken templates or a relevant bank without a template make exec
fail with exit 1 and empty stdout; use list for diagnostics. The CLI never inserts comments or a failure guard into the bank's
text. Missing templates and stale template dependencies stay explicit; no format
is fabricated. An old bank without a template remains readable.

Each selected bank is interpolated once, with selected automated entries in its
authored order. Its `.Selectors` are deduplicated; the same canonical case can
still select implementations from several banks. With no bank/platform filter,
outputs are concatenated in bank order **without added separators**. Each template
must supply any separator it needs; `list --json` retains separate bank outputs.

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
change-saga quality exec --against main --platform web change.saga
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
      ],
      "selector": "checkout-smoke"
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
  ],
  "template": "#!/bin/sh\n# {{.Bank.Title}}\n{{range .Gaps}}{{range lines (printf \"%s: %s \u2014 %s\" .Code .Target .Message)}}# {{.}}\n{{end}}{{end}}saga_source_root=$PWD\n(\nset -e\n{{range .Blocks}}# {{.Kind}}: {{.ID}}\n{{if .Prose}}{{range lines .Prose}}# {{.}}\n{{end}}{{end}}{{if and .Current .Shell}}{{if .Cwd}}(\ncd \"$saga_source_root\"/{{shquote .Cwd}}\n{{.Shell}}\n)\n{{else}}{{.Shell}}\n{{end}}{{end}}{{end}})\nsaga_execution_status=$?\nif [ \"$saga_execution_status\" -ne 0 ]; then exit \"$saga_execution_status\"; fi\n"
}
```

Templates can emit commands for any runner. Use `dotnet test --filter Category=Smoke`,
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

## Bank interpolation contract

The template is Go `text/template`, validated by `quality bank set --dry-run`.
Syntax/functions and bindings are checked with current and partial sample data.
Conditions depending on actual selection values can still fail at rendering;
exec treats these errors atomically as hard failures, with no partial stdout. Rendering only produces text;
templates receive no filesystem, network, environment lookup or process API.
The input is:

| Binding | Value |
| --- | --- |
| `.Bank` | `ID`, `Title`, `Platform`, `Runtime` |
| `.Tests` | Selected automated entries in bank order: `ID`, `Title`, `Level`, authored `Selector`, selected `Cases`, exact `Code`/`ImplementationUnderTest`, `Current` source assessment and `Issues` |
| `.Selectors` | Nonempty authored selectors, deduplicated in entry order; never guessed from names or paths |
| `.Cases` | Selected canonical cases with `TestCase`, `Title`, `Stories`, `Criteria`, `Reasons` |
| `.Blocks` | Needed documentation blocks in authored order, with `Current`, `Issues`, `SelectedTests` |
| `.Against`, `.Head` | Resolved comparison commits |
| `.Complete`, `.Gaps` | Selection completeness and gaps (`Code`, `Target`, `Message`) |

Helpers are `join` (string array then separator), `json`, `shquote` (POSIX shell
argument quoting), `psquote` (PowerShell single-quoted argument escaping), and `lines` (split prose into lines), plus standard template
operations such as `range`, `if` and `printf`. Use the quoting appropriate to the
bank's chosen output; `shquote` does not imply shell is the required format.
JSON produced by the `json` helper consistently uses snake_case keys, while Go
template field bindings retain the names above. `.Complete` and `.Gaps` describe
the entire selection, including other banks; use `list --json` for separate outputs
and their template issues. Templates are bounded to 1 MiB and output to 16 MiB per bank.

A selector can be a suite, label, runner ID or path. It is authored explicitly;
source evidence alone does not invent a runner selector. For example, a bank with
selectors `Category=Smoke` and `Category=Refund` can define:

```gotemplate
dotnet test --filter {{shquote (join .Selectors "|")}}
```

The interpolated output is `dotnet test --filter 'Category=Smoke|Category=Refund'`.
A bank that supplies `{{json .Selectors}}` instead emits a JSON array directly.
No format argument changes either template. Blocks are optional when a bank's
template works directly from the selected test metadata.

### Use the runner your project already has

The author supplies runner syntax once; subsequent diff selection needs no AI or
framework adapter. For a .NET bank, an entry might map a canonical checkout case
to `tests/Checkout.Tests/CheckoutTests.cs`, with an exact source pin and an explicit
selector such as `FullyQualifiedName~CheckoutTests`. The bank can own this template:

```gotemplate
#!/bin/sh
set -e
cd 'tests/Checkout.Tests'
dotnet restore
dotnet test --no-restore --filter {{shquote (join .Selectors "|")}}
```

Another entry can select a trait or whole suite, rather than enumerate every test
method. Use properties supported by the project's actual runner/adapter; xUnit
traits, NUnit categories, MSTest categories and other test platforms have their
own filter conventions. Change Saga passes authored values through unchanged.
See the runner's [.NET filtering](https://learn.microsoft.com/en-us/dotnet/core/testing/selective-unit-tests),
[Playwright CLI](https://playwright.dev/docs/test-cli) or
[Gradle filtering](https://docs.gradle.org/current/userguide/java_testing.html#test_filtering)
documentation when choosing selectors; shell quoting and runner expression escaping
are separate concerns.
Record product source in `implementation_under_test` or the existing story
dependency graph so a product-code diff can reach the case. Test source pins alone
identify test changes; they do not infer which product files those tests exercise.
Pin relevant `.csproj`, runner configuration or wrapper dependencies with
`template_code` when changing them should require reassessing the instructions.

Different subprojects can have separate banks and working directories, while
sharing canonical cases. Their templates can combine selected entries differently:

| Runner | Example authored selector | Template command |
| --- | --- | --- |
| .NET with VSTest filters | `FullyQualifiedName~CheckoutTests` | `dotnet test --filter {{shquote (join .Selectors "|")}}` |
| Playwright | `@checkout` | `npx playwright test --grep {{shquote (join .Selectors "|")}}` |
| Gradle tests | `com.example.CheckoutTest` | `./gradlew test{{range .Selectors}} --tests {{shquote .}}{{end}}` |
| A custom wrapper | A project-defined suite ID | `./scripts/verify{{range .Selectors}} --suite {{shquote .}}{{end}}` |

These templates target POSIX shell; a Windows bank can author PowerShell instead.
Use `psquote` for literal arguments, or consume `{{json .Selectors}}` as JSON data
and pass the result as arguments to its runner. Do not use `shquote` for PowerShell or assume
one runner's filter syntax works in another. A bank may simply emit
`{{json .Selectors}}` for an existing cross-platform wrapper to consume.

`quality exec --against BASE --head HEAD change.saga` selects across banks without
a bank argument. When banks emit different languages, use `quality list --json`
and its separate `execution[].output` values to route each output to the appropriate
tool. Concatenation does not convert PowerShell and shell into one runnable script.
Selection remains conservative at the authored case/suite granularity; splitting
a large suite into a few meaningful labels is optional, not a per-function catalog
requirement. None of these commands or mappings assert that tests passed.

Blocks remain reusable documentation/data. Shared instructions/setup/cleanup are
included once; selected invocation blocks and transitive earlier `needs` remain
in authored array order. Forward/cyclic dependencies are invalid. `.Blocks`
exposes each block's prose, shell text, cwd and currency; the **authored template**
decides how to emit them. The example above explicitly implements a shell session,
`set -e`, source-root cwd subshells and prose/gap comments. Those are authored
choices, not a CLI shell format. A template using `.Selectors` need not use blocks.
Cleanup and environment/manual instructions belong to the bank's template or
documentation; use an authored trap/wrapper if needed. No execution engine is
introduced. Missing/manual portions and stale/unmapped candidates remain in list
output and exit status; selected candidates never prove coverage or correctness.

## Reassess relevant changes

Quality staleness includes case definitions and criterion relation pins, exact
`test_implementation` and `implementation_under_test` source evidence, and
execution mappings. Optional `template_code` pins the runner/configuration on which
the whole output template actually depends. Optional block `code` contains the existing exact source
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

## Commit, file and line lookup

Use `quality list --ref 'COMMIT:path/to/file#L42' --json SAGA` to discover recorded
stories, canonical cases, exact source provenance, runnable mappings and gaps.
`story list --ref ... --json SAGA` exposes the same lookup through the story family;
its JSON schema is `change-saga.story-code/v1`, while Quality retains
`change-saga.test-plan/v1`. `quality exec --ref ...` emits the same selected bank
instructions without executing them. A bank is optional; use `--bank`/`--platform`
only to choose an output context. Pass `--repo` for a separate source checkout.
`--ref` is exclusive with comparison/story/criterion/review/all scopes, and
`--head` belongs to comparison selection; the location already names its commit.

A location can name a single line, an inclusive `#L42-L45` range or a whole file.
HEAD, branch/tag names and short commits resolve to a full source commit. The
current Saga definitions remain the documentation snapshot, even when the source
location is historical. Invalid commits, missing paths and out-of-bounds ranges
fail explicitly. No source or documentation pins are refreshed by this lookup.

Both reports include `source_lookup.location` and `source_lookup.matches`.
Matches retain the original pinned `reference`, owner `target`, optional
`evidence_file`, viewed `location`, `source_current` and reasons. Their currency
is only source currency: inspect test/link/mapping issues and report gaps before
claiming current implemented E2E coverage. A source line owned by an automated
entry can reach many canonical cases and stories. Product/intent ownership uses
whole-story selection conservatively; test/config ownership stays local to its
recorded bank entries. Sources are walked across all banks before output filters.

The existing resolver remaps unchanged lines and renames. Where a changed pin has
an arithmetic proposal, its candidate remains visible with `stale_source_mapping`;
when exact remapping is unavailable, a same-file candidate is explicitly unresolved.
These candidates never establish current coverage. If source cannot be located,
the lookup reports a gap rather than guessing a new path. `unmapped_source` means
some requested lines have no current recorded path to a story; an empty selection
is not complete coverage. Whole-file lookup is intersection discovery. Exit 3
reports partial selection, including missing commands or manual portions, even
when story discovery succeeded. Rendering templates never runs the instructions.

For this repository's recorded example:

```sh
change-saga quality list --ref 'HEAD:internal/server/technical_selection.go#L141' --json change.saga
change-saga story list --ref 'HEAD:internal/server/technical_selection.go#L141' --json change.saga
change-saga quality exec --ref 'HEAD:internal/server/technical_selection.go#L141' --bank playwright-chromium change.saga
```

This source range maps through recorded product evidence to the shared ERD/selected
code E2E scenario. The planner may select additional whole-story cases and will
retain their missing instructions or manual steps. Use returned IDs and matches;
line numbers in examples can move as source changes. `query traceability --ref`
remains a separate design/evidence projection; it is not a substitute for this
bank-aware lookup.

Canonical `test_implementation` evidence remains an independent case dependency.
It does not transfer source ownership to bank entries merely because their code
pins use the same file. Entry selection uses its own exact source intersections
at the requested view (or the same diff atoms), before bank/platform filtering.
When canonical test source has no matching entry ownership, selection retains the
case and its stories with `unmapped_automated_source` and any missing-command gap,
without emitting a disjoint same-file entry. This is a missing execution mapping,
not a missing recorded story path or a failed test.

Current bank implementations also honor relevant current-head canonical
`implementation_under_test` evidence. A stale product pin prevents current E2E
coverage and remains a visible selection gap. Superseded evidence and product
pins explicitly scoped to another assertion step do not stale an unrelated
implementation. Old test-source evidence is independent of each bank entry's
explicit test source, so another platform's test does not override that source.

For cases that retain only case-level criterion links, a bank can map the whole
case or every canonical step. A partial step map without criterion-specific
assertion links cannot establish criterion coverage. Explicit step criteria retain
their narrower meaning. Manual portions are assessed per platform within the
selected banks: complementary banks on the same platform may supply different
steps, while another platform's steps cannot close the gap. A selected automated
entry pointing at a retired/deprecated case reports `inactive_case_mapping` even
when the case has no story links.

Instruction availability checks template dependencies and relevant invocation,
prerequisite and shared setup/cleanup block dependencies. An unrelated invocation
is not a dependency merely because it sits in the same bank. Keep multiline gap
text inside comments with `{{range lines (printf "%s: %s — %s" .Code .Target .Message)}}# {{.}}`:
Git filenames can contain newlines. Templates determine their output, including
escaping appropriate to that output language; emission never executes it.

Source-location discovery includes every saved Item selection, even when its
source, documentation pin or structural path needs reassessment. The optional
`source_lookup.matches[].inherited_selection` preserves the original selection
and separate pin/byte health. `source_current` still describes source bytes;
`inherited_selection_issue` prevents an ineligible selection from establishing a
current path while retaining its known owner, story and test candidates. This
does not change inherited coverage eligibility or substitute newer pins.
Canonical evidence attribution checks only its intersection with the requested
range; surrounding unmapped lines do not erase valid bank attribution inside it.

Native bank and case pages distinguish whole-case mappings from explicit step
subsets, display mapped/current step counts and link to stable case-step anchors
in both directions. A missing current step remains named with a diagnostic rather
than receiving an invented current anchor. Scope labels describe authored mappings;
source and definition currency remain separate.

A stale canonical product-evidence pin does not erase a valid bank test mapping
or its current test-source locations. Selection retains that authored candidate
with `current: false` and its product-evidence reasons. It cannot establish
CURRENT E2E coverage; product currency and test-source availability stay separate.
