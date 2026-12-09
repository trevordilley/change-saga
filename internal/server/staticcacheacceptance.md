# Export / ordinary cache acceptance

Base: `5a26f298853a9ba7b528cee83e960ed3de45674c`.
Reviewed compatibility predecessor: `dcc9148514af79189c4b5fba3073ddd86eb4190d`,
ported as `e7a8cf29`.

The bounded fixture writes two Markdown packages with real text landmarks,
two native Task essays, a technical definition with saved code evidence, and
a whiteboard. It uses actual selected-commit `ExportStatic`, then ordinary
`newMux` GETs at the original Saga root. It does not use the prefix worker's
205-file closure fixture or a whole-server run.

The 14 ordinary requests cover both narratives, Task and peer Task pages,
the Task board and walkthrough, Task code, documentation, diagram actions,
usages, whiteboard actions/code, code listing and file diff. Every ordinary
warm request must perform lookup, every such lookup must hit, and every hit
must match a native publication object or its implementation input fingerprint.
Ordinary complete HTML is compared byte-for-byte against cold native output,
including links and landmark/anchor metadata. A subprocess reopens the same
original-root cache after the complete publication directory is deleted.
Corrupting a real object must produce exactly one native narrative render and
the original native response. Repository status, index and local Git config
must remain unchanged by export/reading.

A second independent case exports commit A, changes only one narrative body,
commits B, and reads B without exporting it. Exactly the changed fragment
renders; the unchanged fragment hits before rendering. This is a same-binary
renderer compatibility result. It makes no cross-build reuse promise or
whole contextual page reuse promise when consumed inputs change.

## Native implementation

Ordinary Plan handlers prepare all nonempty essays, including peer drawers,
through the same heading-configured `planTaskEssayProducer` units and existing
`*WithEssays` builders as selected preparation. They still compose the native
outer pages. Inspector demand and selected capture share a raw input capture
with their real roots/resolvers; demand creates no extracted or fake selected
snapshot. Native capture/admission failures retain the existing handler's
status/text behavior. Provisional code diagnostics remain readable with
no-store and bypass successful cache lookup/publication.

`CaptureInventory` retains every consumed deferred visual consistency check
inside the described input. Native visual rendering happens after fingerprint
and lookup, through the accepted producer/preparer composition. Selected-root,
GitSource, callback and source-context validation remains in place.

Completed native bytes go to the original `a.narratives.cache` owner. Only after
successful native write/flush are completed owned results offered to the
existing bounded `fragmentPersistence` intake. A full queue or actual filesystem
publication failure cannot change ordinary HTML/status/media/no-store. Explicit
export still refuses incomplete durable output and removes staging. The native
delivery tests observe an empty intake at flush and completed owned records
afterward; failure/provisional tests assert exact 400/404/409 text and zero
lookup/publication.

`surfaceobserve.go` supplies one request-scoped observer in the common preparer's
miss branch immediately before dispatch. Events contain immutable kind, path,
representation, canonical request and input strings, never input/spec pointers.
Existing nested context inheritance observes composed units. Ordinary narrative
Markdown/template counts use the existing `countedNarrativePreparer` capture
and render hooks; production narrative/server context behavior is unchanged.

## Validation

All Go work is routed through bounded `hivecontrol exec oneshot` with this
agent's supplied context, `env GOTOOLCHAIN=go1.26.6 GOMEMLIMIT=512MiB`,
`go test ./internal/server -p=1 -parallel=2 -count=1`, focused `-run`, and an
inner timeout smaller than the managed limit. No source templates, portable
cache formats, namespaces, persistence scheduler, canonical Saga records,
publications or human checkpoint assessments were changed.

Final command output and measured results are recorded below after completion.

Final normal focused run passed in **89.973s** (inner 220s / managed 240s).
Actual selected export prepared 251 native objects in 14.994005041s; the
ordinary cold reads took 520.33625ms with narrative one/two renders 1/1,
Plan essay renders 8 (two units in each of four placements), pinned-code 2,
inspector 4 and comparison 2. Ordinary warm reads took 503.521458ms with
18 matching native hits and zero renders. Actual narrative stages changed
from Markdown/templates 2/2 to 0/0. The new subprocess also recorded 18 hits,
zero renders and narrative Markdown/templates 0/0, finishing in 0.55s.

The two-commit case passed in 16.33s: changed narrative render 1, unchanged
render 0, unchanged hit 1. Real damaged-object fallback rendered the selected
narrative exactly once and preserved its bytes. The failed-storage/full-intake
case passed in 8.54s; explicit export reported the real `objects: not a
directory` error and no completed output/staging. Native flush ordering and
exact failed/provisional contracts passed in 0.54s / 0.60s.

The same run passed the focused existing native regressions for comparison
shared-store hits, effective attributes/driver drift, actual OID context,
selected-root equivalence; unrelated-source pinned reuse and original selected
resolver; deferred inventory validation; inspector history/context/strict
capture and contextual reuse; peer essays/placements; and existing ordinary
Plan/technical/whiteboard/diagram contracts. Timings are observations, not a
speed threshold or benchmark claim.

Exact normal and final race invocations, including the supplied CLI context,
are saved in `/tmp/static-cache-reuse-c0dc-commands.txt`. Full normal output is
`/tmp/static-cache-reuse-c0dc-normal.log`; subprocess stdout appears inside its
parent test log. Race output is `/tmp/static-cache-reuse-c0dc-race-final.log`.

The race integration also observed 251 prepared objects (24.096307542s), cold
ordinary reads 873.473417ms, warm ordinary reads 738.912916ms with 18 hits and
zero renders, and the fresh subprocess 18 hits / zero renders (0.79s). The
race two-commit case passed in 25.21s with the same changed/unchanged 1/0
native render counts. Final race package result is recorded below.

Final race focused run **PASS, 82.758s**, with no race report. It includes all
new acceptance and native delivery/failure tests, existing peer essay placement,
strict selected source drift, unrelated-source pinned reuse, comparison shared
hits and effective-input drift. The final race failed-storage case passed in
17.47s and flush/error contracts in 0.67s / 1.41s. Both final invocations use
`-timeout=220s` under managed `oneshot 240s`; the subprocess uses the same
executable with `-test.run=^TestStaticCacheAcceptanceReadProcess$`,
`-test.count=1 -test.timeout=40s -test.v` under a 45s parent deadline.

These implementation acceptance results do not pass the canonical Task,
local-ready, publication-ready or human review checkpoints; root retains that
acceptance decision.
