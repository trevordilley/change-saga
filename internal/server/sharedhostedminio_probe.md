# Native MinIO progressive delivery probe

`TestSharedHostedMinIONativeAcceptance` is an explicitly gated local acceptance
fixture. Normal test runs skip it before SDK configuration or network discovery.
It starts from `watchNarrativeFixture`, makes actual Git commits, retains the
original source selections, and uses the normal `prepareSharedSelection` /
`newSharedHostedRuntime` path. The first native and derived publications pass a
nil SDK client. The second uses only a recording delegate around the actual
`NewBackgroundS3Client`; every HEAD/PUT/GET reaches the existing MinIO.

The selected portable namespace is the fixture's actual Git origin,
`https://example.test/app.git`. This is fixture evidence, not a claim to render
the literal Change Saga repository. The original-owner normal cache stores are
separate from the public hosted delivery directories.

The real selected `/features/core` product capture waits on a local channel,
then calls `CaptureSelectedProductPage`. HOME must already be ready. The browser
follows the original product link and requires honest pending behavior, including
an actual HTTP 200 Full entry/reload and the exact native entry-v3 original-
request handoff within that context/bootstrap. The accepted launcher temporarily
owns the pending URL; Ready must restore the exact original browser URL. Actual
stored entry bytes and MIME must be identical before and after Ready.
It then signals product release through a local evidence file. The next actual
`/design-system` product capture is held independently, after Core's four native
shell representations have been visited. Exact HOME Full, Core Full/read-only Core/kept-HX/
replacement-HX and the `story`/`other` native lazy receipts, descriptors, response
metadata and raw bytes must be accepted through the real gateway before a ready
milestone is written. The unrelated owner is cancelled and reaped, with every
non-cancellation failure leaf rejected. No directory, technical, Plan or Review
sweep is required, and complete selection success is not claimed.

The browser retains the original bootstrap and checks recovered native HX, lazy
prose, title/OOB/page-root callbacks, read-only controls, CSS SRI and loaded fonts.
Its `first-browsed` signal comes only after original pending Full recovery and
ready reload; the second real Git commit cannot precede that signal. A second
bounded native prefix uses the same exact selectors and a recording delegate
around the real SDK. Original links and reloads must retain the old source, while
unchanged native and hosted raw keys must show actual checksum HEAD reuse with
zero PUTs. All HTTP requests use the existing nginx/MinIO; no origin, response,
global fetch/XHR or native event is replaced.

The Go assertions compare runtime bootstrap bytes/MIME and native full/HX ready
records, descriptors, raw bytes, status, native media type and headers through
the ordinary gateway. Native HTML uses an octet-stream HTTP container. Two
isolated normal-cache owners prepare the existing unchanged native narrative
using a strict HTTPS `SharedReader` on port 18443 and the normal native producer.
The observer must report zero renders, and the recorded read path must be
exactly the input descriptor then output object, without a context-entry GET.
On macOS this fixture supplies the command-local CA through the existing reader
transport seam with hostname and chain verification enabled. It does not claim
macOS default CLI trust; the separately documented Linux default-trust proof
remains separate.

Run only with the existing local services healthy, the active infrastructure
checkout preserved, and the wrapper's empty AWS files and fake local credentials:

```sh
# Submit this command once through hivecontrol exec oneshot 13m, adding this
# agent's current --agent-context immediately before the literal -- separator.
/path/to/active/dev/shared-minio/with-local-env.sh env \
  CHANGE_SAGA_HOSTED_MINIO_ACCEPTANCE=1 \
  CHANGE_SAGA_HOSTED_MINIO_OUTPUT=/tmp/sharedhosted-minio-UNIQUE-RUN \
  STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE=/path/to/playwright/package.json \
  go test ./internal/server -run '^TestSharedHostedMinIONativeAcceptance$' \
    -p=1 -parallel=2 -count=1 -timeout=12m -v
```

Use a fresh evidence directory each run: milestone files coordinate only this
owned browser and native worker. Authorized final bounds are ten minutes overall
inside Go, a twelve-minute Go test timeout, a thirteen-minute managed host job,
and a nine-minute-thirty-second browser watchdog. Each required milestone has
at most five minutes within that existing overall budget. This is based on two roughly
30-unit selected prefixes (the measured 26 units before Core plus four Core
shells), rather than the earlier two 147-unit sweeps. The accepted strict HOME
case took 8.52 seconds; no new final timing result is claimed before root sends
the accepted combined baseline. The browser watchdog stays armed through its bounded five-second close
and owned kill fallback. Failed evidence and uploaded immutable fixture keys
are retained. No cloud, global trust, service recreation, volume reset, export,
complete manifest or canonical acceptance is performed.

At accepted parent `e2b9264dc7e198b9025c793ad881a1dfd1c10159`, a selected Full
route does not yet publish a pending direct entry. The browser records the
actual direct/reload status rather than inventing another entry fixture. Final
direct-link pending/reload acceptance requires root's exact accepted production
outcome commit; this fixture does not supply that implementation.

Recorded result at the accepted parent: independent real HOME/pending/CSS/font
browser checks passed, but the full gated attempt failed with six actual missing
hosted prerequisites; see the narrow evidence section in
`docs/shared-minio-local.md`. Native full/HX envelopes for HOME/features/core
were verified over actual nginx/MinIO. The browser's 120-second continuation
milestone expired before directory traversal reached the second hold. Later
assertions are targets, not successful acceptance evidence.

`TestSharedHostedMinIOExistingNativeRead` provides the independent native cache
proof even when derived hosting fails. It takes
`CHANGE_SAGA_HOSTED_MINIO_EXISTING=/absolute/path/to/this-worker/evidence`, reads
its actual `native-first.json`, creates a fresh committed fixture and runs the
two normal-cache native readers. Supply a separate fresh output directory. It
passed with exact descriptor/object GET paths and zero renders; no hosted lazy
readiness is inferred. Both tests skip normally without the explicit common
opt-in.

The explicit `existing-native` browser mode reads the same worker's retained
`initial.json` from `CHANGE_SAGA_HOSTED_MINIO_EXISTING` and visits its real stored
origin. It does no publication. With the common explicit opt-in, run it as:

```sh
node internal/server/sharedhostedminio_probe.mjs /fresh/absolute/output existing-native
```

Use a two-minute managed job and the same active wrapper/Playwright package.
This mode confirms actual native HOME-to-Core HX/title/OOB callbacks and the
original native fragment failure/reload placeholders. It preserves that failure
as evidence and asserts missing prose never appears successful. The corrected
check passed with 39 GETs and zero page errors; the earlier adapter-error-selector
mistake and diagnostic evidence are documented in `docs/shared-minio-local.md`.
A pass in this mode is explicitly **not final acceptance**.

`TestSharedHostedMinIOHOMEBeforeHeldHistory` is the stricter early-order check.
It uses the existing typed `sharedWatch.selectSurface` notification to hold the
first `SurfaceHistory` `/api/history` need **before** `acquireRequest` or native
`DescribeSurface` can read old trees. It leaves the normal nil-client native
publisher intact, wraps only the normal runtime constructor with a nil client,
and requires HOME entry/bootstrap/native-envelope acceptance in actual MinIO
before running the `history-home` browser mode. The held owner stays unacquired
through the browser check. The owned native run is then cancelled and reaped;
every non-cancellation leaf in its returned aggregate remains a test failure.
This test does not claim completed history or a completed selection. It is
expected to fail against the old family-before-earlyStages ordering and must
pass on root's exact accepted ordering fix before final integration.

Diagnostic evidence also retains native event target **and** `detail.elt`
ID/tag/page-root matches, installed runtime functions, computed view/fragment
visibility, fragmentLoading, URL, full DOM, actual downloaded script SHA-256 and
console/request errors. A zero rectangle on a `display: contents` page wrapper
must not be treated as a hidden native view. Console errors remain separate
from uncaught page errors, including a real favicon 404 when present.

Native cache metadata and native HTTP envelopes are distinct for legacy
narratives: the original descriptor remains header-free, while the ordinary
fragment handler adds no-store. Required ready response metadata is compared
with the existing `staticNativeHTTPResponse` contract; native descriptor and
body equality stay exact. The first accepted-combination run exposed the
probe's prior mistaken cache-header comparison, as recorded in the MinIO doc.
Its corrected expectation has not been rerun; no passing final result is
inferred from source review.
