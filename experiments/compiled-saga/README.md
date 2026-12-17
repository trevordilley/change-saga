# Compiled Saga measurements

This experiment starts at `3fd233e0ee246d91504b381789b4097ad15bc849` on
`experiment/memory-mapped-saga`. It changes derived local reads, not authored
Saga storage. No SQLite/PostgreSQL work is included.

Run bounded commands through the workspace's supplied `hivecontrol exec oneshot`
invocation. The commands below are the commands after its literal `--` separator.

```sh
go test ./internal/compiledsaga ./internal/livingapp -run '^$' \
  -bench 'BenchmarkImage|BenchmarkAuthoredOpen|BenchmarkCompiledOpen|BenchmarkInitialCompilation|BenchmarkCompiledRequirementPage' \
  -benchtime=3x -count=1

go test ./internal/server -run '^$' -bench BenchmarkFeaturePageCompiled -benchtime=1x

go test -race ./internal/compiledsaga ./internal/livingapp -run 'TestCompiled|TestCache|TestCompilation|TestDeterministic'

go test ./internal/compiledsaga -run '^$' -fuzz FuzzReader -fuzztime=10s
```

`BenchmarkAuthoredOpen/0` and `BenchmarkCompiledOpen/0` use the repository's
Saga. `/100` and `/1000` create valid on-disk Saga fixtures with 100 and 1,000
stories and criteria. Fixture creation is excluded. `BenchmarkImage` exercises
1,000–100,000 entities with three edges and one source interval per entity.
It isolates reader/index scaling from filesystem input identification.

Initial compilation clears the artifact before each measured open. Warm open
primes the artifact, closes its reader, then measures new maps, input identity
resolution, validation and metadata decoding. It asserts that the authored Saga
loader is never entered. A one-record requirements page has its own benchmark.

All recorded measurements use a warm or uncontrolled filesystem cache. **An
empty application/cache is not a cold OS filesystem cache.** No global cache
purge, privileged command or OS setting is used. To measure physical cold I/O,
run the same reader command on a disposable machine after independently
establishing a cold filesystem cache, and label those results separately.

For a separate-process heap/RSS measurement:

```sh
go build -o .devswarm-temp/compiled-readbench ./experiments/compiled-saga/readbench
CHANGE_SAGA_CACHE_DIR="$PWD/.devswarm-temp/compiled-cache" \
  .devswarm-temp/compiled-readbench --saga change.saga
# Use the image path printed by that command in a NEW process:
/usr/bin/time -l .devswarm-temp/compiled-readbench --image /absolute/path/to/saga.bin
```

On Linux use `/usr/bin/time -v`. `--image` imports only the binary reader: it
never opens authored files or creates a semantic model. It reports mapped bytes,
entity/edge/location counts, elapsed open time, retained Go heap delta after GC,
and cumulative Go allocations. RSS includes mapped file pages, unlike Go heap.

The initial unmodified baseline on Apple M3 Pro, darwin/arm64, Go 1.26.1 was:

| Operation | Time | Allocated bytes | Allocations |
| --- | ---: | ---: | ---: |
| Authored repository session open, single sample | 4.282 s | 442,668,168 | 2,203,041 |
| Authored session, 100 stories | 30.99 ms | 18,828,928 | 184,427 |
| Authored session, 1,000 stories | 349.93 ms | 188,907,904 | 1,836,279 |
| Fresh feature page/application, single sample | 59.961 s | 41,663,383,488 | 87,662,909 |
| Warm feature page/application, single sample | 708.23 ms | 83,040,552 | 452,304 |

The renderer baseline comes from the existing
`BenchmarkFeaturePageCold`/`BenchmarkFeaturePageWarm`. The warm benchmark primes
its application before measurement. These are cumulative allocations, not live
memory or RSS. They were collected before runtime changes; generated fixture
setup errors were corrected before collecting the 100/1,000-story rows.

See `benchmarks.txt` for current raw measurements and
[the architecture document](../../docs/compiled-saga.md) for interpretation and
remaining compatibility paths. Short runs on a shared development machine are
diagnostic, not statistically controlled performance guarantees.

## Current results

Final primary-image benchmark samples (`-benchtime=3x`):

| Workload | Authored open | Compiled open | Compiled allocated bytes | Artifact bytes |
| --- | ---: | ---: | ---: | ---: |
| Repository Saga | 4.002 s | 178.18 ms | 3,996,944 | 35,376,135 |
| 100 generated stories | 32.94 ms | 22.49 ms | 1,195,405 | 711,054 |
| 1,000 generated stories | 350.89 ms | 125.52 ms | 10,811,490 | 7,031,766 |

Dirty generated fixtures still require content hashing at every open. That
explains their remaining linear filesystem cost. A one-record requirements page
was 55–101 microseconds across the generated sizes. The standalone format test
with 100,000 entities / 300,000 edges mapped and validated in 25.82 ms using
600 allocated bytes and six allocations. Endpoint queries used 634 allocated
bytes, independent of total graph size; reverse evidence lookup used 1,312.

Primary repository compilation took 7.20 seconds and 1.21 GB cumulative Go
allocation. The related-navigation artifact's initial compilation/page took
31.39 seconds. After both artifacts existed, a fresh application rendered the
first feature page in 2.99 seconds with 402,754,536 allocated bytes, versus the
original 59.96 seconds / 41,663,383,488 bytes. See `render-benchmark.txt`.
This is a warm-artifact/new-application measurement: compilation is excluded
from that rendering number and explicitly reported alongside it.

`reader-process.json` records a new process opening only the image: 15
allocations, 6,448 cumulative allocated bytes and 5,928 additional retained heap
bytes after GC. `reader-process-time.txt` reports maximum RSS 48,578,560 bytes,
which includes mapped pages. Its single-sample 70.48 ms timing includes uncontrolled
filesystem scheduling/page faults and should not replace the repeated benchmark.

The allocation/CPU profiles record the earlier 48-second compiled feature page,
before preserving bounded Git patch planning and compiling related-navigation
results. More than 80% of cumulative allocation was in the related-review
intersections. They explain why mapping authored semantics alone did not fix
first-page rendering; they are diagnosis artifacts, not final performance data.

Validation: full server and focused CLI catalog/help suites, canonical semantic
packages, concurrent process/restart tests, differential source/rendering tests,
and race checks passed. A 10-second reader fuzz run executed 2,342,404 inputs
without a crash. The reader test binary also cross-compiled for Linux/amd64 and
Windows/amd64; those are compilation checks, not native platform execution.

## Live navigation follow-up

The first manual viewer test exposed repeated map opening and graph setup on
unchanged requests. Retaining that immutable state per verified file generation
reduced live responses from 530–620 ms to 31–54 ms, without skipping authored edit
or HEAD checks. See `live-navigation.txt`; browser DOM/layout is excluded from
these HTTP measurements. The viewer was rebuilt and restarted at the same URL.
