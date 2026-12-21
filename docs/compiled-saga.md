# Compiled Saga read images

This experimental implementation compiles the authored Saga into an immutable,
indexed local read image. The filesystem Saga remains authoritative and
mergeable. Images are disposable and live outside it. There is no database,
remote cache, WebAssembly implementation or change to authoring records.

## Existing lifecycle and the compiler boundary

`livingapp.Open` previously performed a complete `saga.Load`, a second walk to
hash authored files, `quality.Load`, requirements loading, design-content
indexing, slide/whiteboard relationship projection and relation evaluation.
Requirements, quality, feature discovery and pin auditing independently traverse
parts of the same tree. Query implementations repeatedly scan relation slices;
trace/readiness queries build further indexes and evaluate criteria again.
Historical content pins can invoke Git while relationships are evaluated.

The server has separate outline, narrative, full-document, requirements,
whiteboard, inventory and comparison caches. They already preserve useful lazy
UI boundaries: the root must not build source coverage or read every asset.
The persistent comparison cache uses gzip/JSON and reconstructs Go values and
its reverse indexes on reopening. Persisting that representation alone would
not provide a mapped query model.

The new pipeline is:

```
identify authored/source inputs
  -> existing validated Saga, requirements and quality loaders
  -> existing semanticgraph projection and requirements currency evaluator
  -> existing readiness and optional Git evidence/coverage evaluators
  -> deterministic records, adjacency and source indexes
  -> validated staged image -> atomic publication -> read-only reader
```

`internal/compiledsaga` owns the format, indexes, buffer/mapping readers and
artifact cache. `internal/livingapp/compiled*.go` is the semantic compiler and
application adapter. It calls the existing semantic functions; the binary
package does not introduce another interpretation of relations or coverage.
`internal/docmarkdown` contains the renderer extracted from the server, shared
by the compiler and the authored fallback, including safe GFM, heading IDs,
footnotes and record-link rewriting.

## Binary format, version 1

All integers are **little-endian**. Offsets are unsigned byte offsets, not Go
pointers. The representation has byte alignment: accessors use bounded byte
slices and explicit integer decoding, without native casts or `unsafe`.
Format and compiler versions are separately checked (current compiler revision: 2). A semantic rule, payload
shape or rendering change requires advancing `CompilerVersion`; changing table
layout requires advancing `Version`.

The 192-byte header is:

| Byte | Width | Field |
| ---: | ---: | --- |
| 0 | 8 | ASCII `SAGAMAP1` |
| 8 | 4 | Format version |
| 12 | 4 | Compiler version |
| 16 | 8 | Total file length |
| 24, 32 | 8 each | Entity table offset and count |
| 40, 48 | 8 each | Edge table offset and count |
| 56, 64 | 8 each | Outgoing and incoming permutation offsets |
| 72, 80 | 8 each | Source-location table offset and count |
| 88, 96 | 8 each | String table offset and byte length |
| 104, 112 | 8 each | Payload area offset and byte length |
| 120 | 32 | SHA-256 input identity |
| 152 | 32 | SHA-256 of the complete image except this checksum field |
| 184 | 8 | Edge-type permutation offset |

Sections follow in canonical order: entities, edges, outgoing positions,
incoming positions, type positions, source locations, string bytes, payloads.
The reader requires exactly contiguous, non-overlapping sections covering the
file. Arithmetic is checked before slicing or converting indexes.

An entity record is 64 bytes:

| Byte | Field |
| ---: | --- |
| 0, 4 | Identifier string offset and length, uint32 each |
| 8, 12 | Kind string offset and length, uint32 each |
| 16, 24 | Payload offset relative to payload area and length, uint64 each |
| 32, 36 | Outgoing permutation start and count, uint32 each |
| 40, 44 | Incoming permutation start and count, uint32 each |
| 48 | Authored order, uint32 |
| 52–63 | Reserved, written zero |

Entities are sorted by identifier and are their own identifier index. A lookup
uses binary search. Reserved `$...` identifiers describe compiler records;
canonical URNs identify domain entities. Index aliases under `$rows/` retain
established application ordering without decoding full records.

An edge record is 40 bytes: from/to entity ordinals at 0/4, type string
reference at 8/12, payload reference at 16/24 and eight reserved zero bytes.
Edges sort by source, type, target and payload. Three uint32 permutation arrays
provide outgoing CSR, incoming CSR and type-sorted access. Adjacency queries
visit the selected endpoint's degree; type queries use binary search.

A source-location record is 40 bytes: path and commit string references at
0/8, inclusive start/end at 16/20, owner/evidence entity ordinals at 24/28,
prefix maximum end at 32 and four reserved bytes. Zero/zero denotes a whole
file. Records sort by path, commit, start, end, owner and evidence; exact
repetitions are removed. Binary search selects a file/commit and upper start
bound; prefix maxima stop a backward overlap scan. This avoids a global
relationship scan. Worst-case heavily nested intervals can still scan a file's
cohort; this is not a general interval tree.

The string table is lexically sorted and deduplicated, without terminators.
String references are uint32 offset/length pairs, limiting string bytes to
4 GiB and entity/edge ordinals to uint32. File and payload offsets are uint64.

Payloads are individually addressable records or raw asset/rendered bytes.
`MarshalRecord` uses deterministic JSON with exported field names, including
derived fields omitted from authored/output JSON. Maps are sorted by the JSON
encoder; nil values and empty collections remain distinct. It never persists
private Go fields, function values or raw Go struct memory. Explicit domain
read-state adapters preserve current-record/legacy distinctions and restore
scoped target-name functions. This compatibility codec is compiler-versioned,
not a stable external Go schema.

This uses no new dependency. Gob and gzip/JSON snapshots require graph
reconstruction. A schema/code-generation framework could provide indexed
records but would still need the Saga's adjacency, source and row indexes.
The small fixed tables make those requirements explicit with existing
standard-library facilities; a general storage engine is unnecessary.

## Semantic and rendering records

Canonical records include requirements, criteria, personas, citations,
relations, feature/documentation nodes, claims, verifications and evidence.
Containment, documentation pins and evidence associations use indexed edges.
Unresolved endpoints remain explicit and do not become current by compilation.
Evidence IDs include owner, authored evidence-file identity, reference ordinal
and reference contents. Source intervals identify the pinned locations; a
source-evaluated image also indexes resolved locations.

Accepted criteria have compiled traceability and readiness results. Filtering
and aggregation operate on those results rather than reevaluating the graph.
An explicit source context adds per-atom ownership, per-target coverage,
coverage totals and resolved evidence. The compiler uses the production
resolver and inherited-selection coverage evaluator. Provisional source
resolution failures prevent publication.

The server's historical presentation projection has slightly different
currency inputs from livingapp's complete cross-domain projection. Its existing
projection/evaluator is also invoked at compilation. Its adjacency lives under
`$render-node/` and `render/` types, keeping presentation compatibility separate
from canonical outgoing/incoming relations without a second semantic algorithm.

Fragment entrypoint bytes and safe rendered Markdown are stored independently.
The fragment endpoint can retrieve one fragment/body/HTML from the mapped image.
It uses the same DOM/heading identity function and renderer as the authored path.

## Input identities and freshness

The full SHA-256 identity commits to format/compiler versions, compiler profile,
absolute Saga location, authored tree identity, Saga history HEAD and relevant
Git state, plus an optional source repository and exact source commits.
The related-navigation profile also fingerprints all source refs and probes the compact list of pinned commits with Git batch-check. This detects a fetch making a previously missing pin available without requiring a full object-store traversal.

The absolute location is currently an explicit local compiler input: restored
compatibility records retain local paths. Cross-checkout artifact sharing is
not implemented.

A clean Git Saga uses its exact tree object and history HEAD. Git status is
restricted to the Saga, includes untracked/ignored entries, and disables
fsmonitor, untracked-cache and ignorestat shortcuts while requiring ctime
checks. Assume-unchanged and skip-worktree entries disable the clean fast path.
A branch name is never an identity.

Windows and other platforms without a reliable Git change-time proof always use
the content-hashed working-tree identity, even when Git reports a clean index.
This conservatively identifies the actual bytes and detects same-size edits that
restore modification time. Warm opens on those platforms still read authored
bytes to establish identity; they do not parse or reconstruct the graph.

A dirty/non-Git Saga is hashed by contents, sorted relative names, entry kinds
and lengths, including ignored and untracked inputs. Symlinks and special files
are refused. A reusable copy buffer bounds hashing allocation; mtime/size alone
are never a persistent artifact key. Dirty opens therefore still traverse and
read authored bytes, but do not parse or validate them again.

Saga history HEAD matters even when its tree is unchanged: historical pin
lookup is bounded by history. Git replacements, shallow/graft boundaries,
effective configuration, Git version and attribute files participate in Git
state identities. Attribute contents are hashed, including nested, ignored,
repository-info, global and system attribute locations reported by Git.
Source contexts require full commit IDs. Observe, compare and authored-only
images differ, as do dirty Saga inputs. `WORKTREE` source contexts are refused;
a mutable source checkout cannot masquerade as a committed source revision.

Inputs are reidentified before and after compilation. A change returns
`ErrInputsChanged` and publishes nothing. Compilation gets a fresh isolated Git
session so request-level memoization cannot supply diffs from an earlier
attribute state. Published images are immutable snapshots: an already-open
session continues to describe its original inputs after an edit. A new open
selects the new identity.

Server in-process freshness probes additionally include filesystem inode/change
time, detecting edits that restore mtime and length. Platforms lacking that
portable metadata use content hashing for these probes.

## Cache publication and lifecycle

Artifacts extend `snapshotcache` under its existing user-cache root:
`.../snapshot-index/compiled-v1/<saga-bucket>/<input-generation>/saga.bin`.
`CHANGE_SAGA_CACHE_DIR` redirects the root. Publication is refused inside the
Saga, including cache-root symlink aliases.

A miss builds a sibling staging directory. The image is validated, written with
exclusive creation, synced and published with the existing manifest/directory
rename protocol. Neither readers nor writers modify a published inode. Unix
processes serialize compilation with a kernel file lock per Saga; a crashed
process releases its lock automatically. Other platforms may perform redundant
compilations, but staging and atomic publication coordinate immutable results
safely. Losing stages are removed. Recent stages are preserved by pruning;
old abandoned stages can be cleaned after 24 hours.

A missing, truncated, incompatible or corrupt image is a cache miss for the
compiler and is rebuilt. Replacement unlinks the damaged generation instead of
truncating a mapped file. Inspection reports validation errors. Discard/pruning
unlink generations; existing Unix maps remain valid, and portable readers own
their buffers.

`Reader` validates magic, both versions, exact lengths, sections, checksum,
UTF-8/string/payload bounds, sorted identifiers, edge endpoints, CSR ownership,
type permutation and source-index invariants. Validation is linear in image
bytes/records and faults mapped pages for the checksum. Opening is not zero-I/O,
but it allocates no graph or identifier map.

Darwin, Linux and supported BSDs use a read-only shared mmap, falling back to an
owned file buffer when mapping is unavailable. Other platforms, including
Windows, use the buffer backend. `FromBytes` has no OS dependency and takes
ownership of an immutable caller-supplied buffer. That is the boundary for a
future WebAssembly reader, not a WebAssembly implementation.

The owner must call `Close`. Accessors hold a read lock, Close waits for active
accessors and is idempotent, and subsequent access reports `ErrClosed`. Returned
strings, records, source locations and payload bytes are copies; they remain
valid after unmapping. This trades small bounded copies for an explicit safe
lifetime. Multiple processes and readers can share the same immutable file.

## Runtime integration and remaining adapters

`livingapp.Open` returns an owned `ReadSession`. Warm opening resolves identity,
validates/maps the image and decodes small metadata. Requirements, personas,
citations, endpoint/type relation queries, traceability and readiness consume
indexed/precomputed records. Unfiltered row pages decode only their page's
records. Dynamic filters may scan compact row headers; they do not reconstruct
the semantic graph.

Other operations, including complex feature context, audit and parts of quality,
use a **lazy compatibility adapter**. It decodes domain records from the same
immutable image only when needed. Captured whiteboard data and precomputed
content pins keep this adapter from rereading mutable authored files. It can
still materialize a complete Go projection: this migration is deliberately
visible and has not been described as a completely mapped renderer.

The CLI's ordinary living queries resolve a bounded comparison catalog, then
open the compiled session while preserving the established public snapshot
namespace. Source contexts that cannot be persisted fall back to the previous
review application. Audit retains that application because it also inspects
source selector gaps. Authoring and source-analysis compositions keep their
existing validated authored path.

The server consumes available compiled narrative, requirements, projected
relations and quality records. App-page relationships use mapped presentation
adjacency without rebuilding relation indexes/currency. A verified in-process
file generation retains its immutable app graph and mapping across requests;
accessors keep the graph owner alive and cleanup closes the map only after the
old generation and active requests are released. Saga HEAD participates in this
generation key because historical pin evaluation can change with history. A fragment can render
from its own compiled record/body/HTML. Existing full-document and comparison
initialization can consume compiled structural records. Related-review navigation
has its own source-aware compiled image, with individually addressable lists by
record URN. Its expensive evidence intersections run on a cache miss; subsequent
applications map the image and read only the requested record's list. The index
owns that map, retains itself through each accessor with `runtime.KeepAlive`,
and registers a Go runtime cleanup to close it after both the application cache
and active requests release it. Returned lists own their data. Provisional
intersections are not published. The source currency wrapper also preserves the
existing resolver's bounded patch planning; profiling found its lost delegation
was causing whole-repository diffs for individual evidence pins.

The server keeps its existing bounded shell on a cache miss: it does not
synchronously compile a full Saga just to show an outline. Run `compile` to
prepare the primary image. A documentation request or the existing managed-server
warmer compiles the source-related navigation image on its first miss. Several server adapters still decode a whole domain, and the
legacy source-comparison gzip snapshot still rebuilds its comparison indexes.
Complex documentation/navigation and comparison surfaces therefore remain
migration work; a global UI speedup must not be inferred from the reader's
microbenchmarks. Editing, existing UI routes and rendering semantics remain in
place throughout these stages.

## Commands, verification and measurements

```sh
change-saga compile change.saga
change-saga compile --inspect --json change.saga
change-saga compile --keep 3 change.saga
change-saga compile --discard change.saga
change-saga compile --repo /path/to/source --head HEAD --against main change.saga
```

The compiler CLI resolves revision arguments to full object IDs. `--audit`
selects a profile containing coverage exceptions. Cleanup only affects derived
artifacts.

Tests cover shuffled-input determinism, differential living queries, source
coverage and reverse evidence, rendered HTML equivalence, dirty edits,
commit switching, ignored/assume-unchanged inputs, source attributes, process
restart reuse, concurrent processes/readers, damaged/truncated images, version
checks, compilation-time edits and mapped/buffer lifetimes. Fuzz seeds exercise
both valid and malformed images. The warm-open benchmark asserts that
`saga.FullLoadCount` does not advance; the standalone image reader has no path
that reads authored Saga files or constructs its graph.

[Measurement instructions and raw results](../experiments/compiled-saga/README.md)
separate initial compilation, new-reader opening, bounded queries and server
rendering. Allocated bytes, live Go heap and mapped-file RSS are distinct.
On this checkout, primary compilation took 7.20 seconds, and compiling/reading
the initial related-navigation page took another 31.39 seconds. A subsequent
fresh application's first feature page took 2.99 seconds, versus the original
59.96-second baseline; cumulative allocations fell from 41.66 GB to 403 MB.
Warm primary opening took 178 ms versus 4.00 seconds authored. A separate reader
process retained 5,928 additional Go heap bytes while mapping the 35.38 MB image
(maximum RSS 48.58 MB); it read no authored files. These measurements are short
runs, not statistical guarantees. Several compatibility adapters remain, so the
remaining 403 MB renderer allocation is not a claim of fully bounded UI memory.

Measurements use warm/uncontrolled OS filesystem caches; physical cold-cache
results have not been collected, and no global cache purge was performed.
