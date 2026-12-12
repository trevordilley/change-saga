# Reusing technical capture work within a committed publication

The slow work in the two-hour progressive artifact run was mainly acquiring
native inputs and registering their descriptions, rather than producing HTML
or writing artifact files. This change removes repeated work inside one open
selected capture. It does not yet retain native families between publication
passes.

## Evidence from the two-hour run

Run `48933327148` accepted 9,763 units in 7,200.98 seconds. Its discovery graph
had 10,233 discovered units, 9,759 completed, 470 queued, four failed, and had
not finished enumeration. These are not a known total or a full-Saga success.

Exclusive diagnostic time included:

| Stage | Seconds | Share of elapsed time |
| --- | ---: | ---: |
| Native owner capture | 1,880.88 | 26.12% |
| Technical capture | 1,648.53 | 22.89% |
| Peer description/registration | 1,230.25 | 17.08% |
| Actual render | 153.34 | 2.13% |
| Artifact PUT | 114.81 | 1.59% |

The render stage excludes work performed inside native capture. PUT here means
the local directory artifact destination, not a measurement of remote S3.
Elapsed time divided by accepted units is about 0.738 seconds, including all
other work; it is not a fragment-render latency.

Native facts were captured once and reused 164 times, but the technical family
was captured 159 times across 165 passes. `Sync` calls
`prepareSharedSelection` for each bounded pass. That opens a new selected
snapshot and `withLazySelectedNative` allocates fresh native family owners.
The 64-unit preparation bound therefore does not bound all acquisition work
performed before an attempt is due.

## Changes

- Build the technical usage index once for the selected callback, sharing it
  between technical pages and inspector drawers. Standalone captures retain
  their own local index. Memoize the definition-pin list and clone it before
  each page expands its closure.
- Index the final technical-page slots by the complete canonical request,
  including saved content pins and focus. Returned content remains detached;
  later prototype adaptation can update the indexed slot.
- Resolve an inspector's complete native pin closure first, then detach only
  the inventory records that it consumes. The previous path serialized the
  full inventory and discarded most of it.
- Reuse successful comparison identities and cache keys only within a sealed
  committed Git policy and its owned comparison capture. Failed or canceled
  computations are not retained. Closing the capture releases the memo.
  Ordinary live comparisons keep their original behavior.
- Use exact canonical roots already recorded by an immutable Git view before
  repeating filesystem resolution. Other path spellings and symlink aliases
  retain the normal resolution path.

These changes do not alter renderer inputs, dependency identities, publication
ordering, conditional-write checks, or checkpoint readiness semantics.

## Controlled component measurements

The committed Saga was `fb8596b7e0d74b13211c6242d804db9b3f6585a8`.
The baseline used Go overlays to restore the previous functions without
resetting the working tree. Both sides used Go 1.26.6, two Go processors,
a 2 GiB soft heap limit, and disabled server inlining on the same Apple M3 Pro.
These are one-shot component measurements, not end-to-end publication runs.

| Capture | Before | After |
| --- | ---: | ---: |
| Complete 137-page technical input family | 17.847 s | 11.999 s |
| Bytes allocated by that family | 5,259,257,144 | 2,347,445,952 |
| One-record inspector closure | 4.161 ms | 0.245 ms |

The technical family took about 33% less elapsed time and allocated about 55%
fewer bytes in this pair. All 137 exact requests, raw inputs and read closures
produced the same aggregate hash before and after:
`bd7c775e113ad2edcd652ee5de6ea7eacb2cc68d2ab9c57bde0f2e65f6f08e7d`.
The sampled inspector DTO also matched exactly. It consumed one of 36 inventory
records; its reduction is not representative of every inspector target.

The final trace built one usage index instead of 124. It computed 11 comparison
identities with 125 hits and 26 comparison keys with 184 hits. Cached attribute
path bookkeeping dropped from 3,297,771 to 323,993; actual Git attribute queries
remained eight, with the same 593 new paths. This is less cache-hit processing,
not fewer underlying attribute queries.

Earlier exploratory capture timings varied substantially, including an
unexplained 74.51-second after-run. Later paired runs and allocation reductions
support the local improvement, but do not establish a whole-site speedup or a
five-minute completion time. CPU profiles also include setup outside the
benchmark timer. Machine-readable results are in
[technical-capture-reuse.json](evidence/technical-capture-reuse.json).

## Validation and remaining work

Full Git execution and Git diff race suites passed. Focused server race checks
passed native input parity, saved-pin isolation, detached content, callback
lifetime, cancellation, inspector visual checks, and portable artifact resume.
One earlier broader invocation timed out after three minutes in the existing
201-owner authored-overflow fixture; that fixture is not reported as passing.

The next larger reuse boundary is the committed preparation job rather than a
single 64-attempt pass. Retaining detached family inputs or keeping an owned
snapshot open across chunks needs explicit lifetime, cancellation, memory and
fairness checks. It must not retain invalid readers after closing their trees
or turn saved discovery state into trusted Ready publication. That change is
not implemented here.
