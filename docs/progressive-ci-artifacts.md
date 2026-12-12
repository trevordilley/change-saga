# Progressive publication artifacts in CI

`Progressive Saga artifacts` runs on pushes, manual dispatch and external-fork
pull requests. Same-repository PRs use their push run, avoiding duplicate work.
It checks out the exact commit (PR head, not the synthetic merge), builds the
publisher, restores compatible preparation/artifact caches, and runs a finite
preparation job until the Saga is complete, with a two-hour safety ceiling. It
never loads cloud credentials or deploys a site.

Every run uploads a downloadable `saga-COMMIT-RUN-ATTEMPT` artifact. Its job summary
labels the result **complete** or **partial**, with counts and elapsed time. A
partial run saves useful output, but fails the final completeness gate. A green
job requires exhausted discovery with no queued, waiting or failed obligations,
and entries ready. The artifact and updated cache are saved before that gate.
Rerunning the job can restore the latest compatible cache and
advance the same commit. Cache keys are unique per attempt; restore prefixes
include branch and renderer-source hash, so immutable CI caches can advance.
The native cache is disposable and a cache miss remains a valid cold run.

## Watch a running publication

The preparation step streams a JSON heartbeat every 15 seconds and after every
pass. It includes elapsed time, current pass, accepted/local/incomplete counts,
active diagnostic stages and cumulative counters. `progress.json` contains the
latest atomic snapshot and is included in the downloadable artifact. Discovery
totals are explicitly the last completed pass's observation, not a live total or
a percentage of a graph that is still being discovered.

A separate **Saga publication progress** GitHub check updates approximately every
minute. Its output can be read while preparation runs through the commit's Checks
UI or the [Checks API](https://docs.github.com/en/rest/checks/runs), without waiting
for the Actions job's archived log:

```sh
gh api repos/OWNER/REPOSITORY/commits/COMMIT/check-runs \
  --jq '.check_runs[] | select(.name == "Saga publication progress") | .output'
```

The check is observational: its success requires a complete preparation result;
it cannot grant readiness. On fork PRs without check-writing permission, stdout
heartbeats remain available. New runs queue behind an active run rather than
cancelling its in-memory preparation work.

The portable artifact contains:

* `manifest.json`: versioned report, commits, namespace, progress and dependency
  checkpoints, plus the ordered publication records and their hashes.
* `records/`: a recoverable record journal with logical object keys/media types.
* `blobs/`: immutable bytes addressed by SHA-256, with portable filenames.
* `inspect_saga.py`: a loopback inspector using only Python's standard library.
* `trace.sync.json`: aggregate stage/count and incomplete-unit diagnostics.

The journal retains the normal publisher's prerequisite-before-Ready ordering.
The existing native shared reader validates expected inputs/renderer/digests
when a bundle warms a new checkout's cache. Checkpoints are disposable scheduling
hints and cannot authorize a body hit. No runner-local source tree or borrowed
reader is packed into the bundle. Native platform-specific derived memo data
can remain in the separate CI cache; portable artifact inspection does not
require that memo or the original checkout.

## Download and inspect

Download the artifact from the workflow run and unzip it into `./artifact`.
New runs contain `saga-bundle.tar.gz` and its checksum: packaging the file set
first avoids the artifact action's observed call-stack failure with very large
file lists. Unpack with the repository helper, which also accepts older expanded
artifacts unchanged:

```sh
python3 scripts/saga-artifact-bundle.py ./artifact
python3 artifact/inspect_saga.py --verify
python3 artifact/inspect_saga.py --port 7344
```

No Go build or original checkout is needed for the bundled Python inspector.
The CLI also supports `change-saga artifact verify ./artifact` and
`change-saga artifact inspect ./artifact`. Open the printed loopback URL. The overview shows the report and links to the
prepared Saga. Native hosted paths are served from verified record mappings,
not from arbitrary filesystem paths. Partial selections keep their existing
pending/retry behavior; inspection never renders missing content.

## Resume a saved CI artifact after a tooling fix

Manual dispatch accepts `saga_commit` (the exact authored/source commit) and
`resume_run` (an earlier run's downloadable journal). The workflow code can move
forward while the Saga/source inputs stay fixed:

```sh
gh workflow run saga-artifacts.yml --ref ci/progressive-artifact-cache \
  -f saga_commit=COMMIT -f resume_run=RUN_ID
```

The seed's report must name that commit for both trees. Its journal replaces the
restored artifact directory rather than merging unrelated record sequences;
normal native input/renderer/digest validation still governs reuse. Artifact
manifests are compact JSON with a matching 256 MiB read/write bound. Oversized
metadata fails with a named bound error rather than producing an unreadable
manifest. Preparation's partial/completion semantics remain unchanged.

Recovery preserves the original renderer build as well as the Saga commit:
the native renderer identity includes its software Git commit. The controller
builds that unmodified commit in a separate CI worktree, while current tooling
handles progress, inspection and verification. `producer.json` records the
renderer build for later resumes. Only auxiliary diagnostic metadata and other
contexts' scheduling hints are omitted from the compact seed; publication
records, blobs and the selected context's checkpoint are unchanged. Original
diagnostics remain in trace files and `seed-report.json`. Older producers report
pass boundaries through stdout; their final report supplies terminal discovery
counts. A tooling repair never relabels old bytes as a new renderer version.

## Prepare or resume locally

Use a stable caller-supplied repository namespace, not a checkout path:

```sh
change-saga artifact prepare --repo . --commit HEAD \
  --repository-id github.com/owner/repository \
  --duration 5m --output ../saga-artifact change.saga
```

Both Saga and source are pinned to that exact commit. Existing bundle bytes are
reused through the ordinary native shared-reader checks. Preparation has its
normal 64-attempt pass bound and continues until complete or the overall budget.
`--max-passes 1` bounds a diagnostic to one pass. `--require-complete` makes a
partial result return an error, while still retaining the inspectable bundle.
The existing Git-oriented `change-saga sync` command is unchanged.

## Publish the same bytes to S3

When an operator has configured the intended bucket and standard AWS credentials:

```sh
change-saga artifact upload --bucket BUCKET --region REGION ./artifact
```

`--prefix PREFIX` maps the bundle beneath an explicit origin mount. Upload uses
the existing checksum/conditional-write engine in recorded publication order;
no fragment is rerendered and immutable conflicts are refused. The bucket/CDN
must serve those logical keys at the matching HTTP paths. The CI workflow only
publishes its downloadable artifact; it does not assume or create a production
bucket or AWS identity.

CI behavior follows GitHub's [cache model](https://docs.github.com/en/actions/concepts/workflows-and-actions/dependency-caching)
and [downloadable workflow artifact model](https://docs.github.com/en/actions/concepts/workflows-and-actions/workflow-artifacts).
