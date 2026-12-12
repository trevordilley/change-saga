# Progressive publisher startup

Code: `d4f20d8e374e08c2044335044251d00e988444fb` on
`perf/publisher-startup`, based on the efficient-cache delivery `963426d1`.
The workspace HEAD and user index are preserved.

## Cause and correction

`ListenManaged` starts both the committed publication watcher and the live Saga
watcher. The latter speculatively renders `/requirements`, `/reviews?details=all`
and `/terms`, then prepares live narrative fragments. This acquires differently
keyed working-tree data alongside the committed publication inputs. With two Go
CPUs and a 512 MiB runtime memory target, the extra work substantially delayed
publication.

Upload mode now skips that speculative live warmup. The committed publisher,
live freshness watcher and actual local page handlers remain active. A local
page is built when requested and still sees subsequent working-tree edits.
Ordinary local serving and shared-read-only mode retain eager warming. Native
renderers, publication checks, bodies and preparation/retry limits are unchanged.

## Real CLI result

The two sequential runs used the same frozen committed Saga/source checkout and
produced the exact same selected context `b0f5e332…`. Each started with a fresh
generated cache and an empty local-only MinIO bucket. Both used Go 1.26.6, normal
production optimization, GOMAXPROCS=2 and GOMEMLIMIT=512MiB. The normal publisher
was paused during each diagnostic and restored afterward. OS/Git caches were not
flushed; this is one stage comparison, not a statistical benchmark.

| Measurement | Before: eager live warming | After: committed upload priority |
| --- | ---: | ---: |
| Selected context acquired, API observation | 288.027 s | 40.673 s |
| Native fact acquisition, inclusive | 203.742 s | 33.146 s |
| Related reviews, nested within acquisition | 145.648 s | 28.058 s |
| Range resolution | 21.852 s | 0.759 s |
| First native origin acceptance, API observation | None by 300 s | 56.802 s |
| Completed bounded diagnostic | Stopped at 300 s | First 64-attempt pass at 141.355 s |
| Native units accepted at origin | 0 | 64 |
| Units with completed delivery | 0 | 57 |
| Credential / upload / publication conflict failures | 0 / 0 / 0 | 0 / 0 / 0 |

Nested timings are not additive. The before run did not reach the same amount
of work as the after run, so total SDK/render times cannot be compared as rates.
The 64-unit bound was not increased.

The entry launcher was observed at 58.808 seconds. That 1,411-byte launcher is
**not** the native HOME page. The actual `native-full /` Ready receipt was
published about **59.674 seconds** after service start, from MinIO Last-Modified
(whole-second precision). Separate actual HTTP reads verified its exact context,
input binding and **645,125-byte native HTML body**, whose SHA-256 matches the
receipt descriptor. The local bucket was accessed using the existing signed
local HTTP harness, not a browser or remote deployment.

Seven attempted units remain delivery-incomplete in that first pass: `/decks`
and six SVG renditions. All seven native bodies are local and origin-accepted;
their delivery attempts reported `selected units awaiting retry`. The recorded
blockers name known owners with missing normal-store prerequisites at those
attempts. They are not seven demonstrated absent source files. The discovery
snapshot contains 5,096 selectors, 57 completed, 5,038 queued and one failed;
that failure count is not a permanent-invalidity conclusion. Enumeration is
not complete. **No full-Saga or five-minute completion claim is made.**

After startup acquisition, technical-family capture remains a measured cost:
36.696 seconds inclusive, 31.818 exclusive. Native owner capture, dependency
closure and delivery work also remain. The full-site workload must be measured
past the first 64-unit pass before estimating convergence time.

## Checks and deployment

The new regression fails against the preceding implementation: upload mode
starts three unrequested live responses and four narrative captures. It passes
with the correction. It also requests a real local page, edits the working-tree
manifest and verifies the next response contains the edit.

Focused normal and race checks passed, including ordinary watcher warming,
narrative warm behavior, request freshness, cancellation/join and committed
watcher coalescing. Test compilation disables server-package inlining only to
bound compilation; the measured CLI is normally optimized.

The checked build is installed as tracked service
`68a9c427-8af5-4bda-aae1-737af8cc4865`, PID 36614, API port 63370, diagnostics off.
Only the previous owned publisher was stopped. The original cache, bucket and
source selection were preserved. The replacement acquired the original normal
publisher context `a4650eaf…` and accepted native units without credential,
upload or conflict failures. The prior `cab2aecc…` preview remains HTTP 200 with
an unchanged body hash. Existing progress access continues through its sidecar.

Machine evidence: [publisher-startup.json](evidence/publisher-startup.json).
Detailed local artifacts:
`/tmp/static-saga-publisher-startup/{comparison.json,normal.json,race.json,red.log,upgrade.json}`
and `cold-d4f20d8e/{trace.complete.json,result.json,HOME-ready.json,HOME-native.html}`.
