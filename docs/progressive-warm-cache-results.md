# Warm persisted-cache trial

The real Saga was replayed using the same normally optimized code build
`d4f20d8e374e08c2044335044251d00e988444fb`, committed Saga `5f5181bb…`,
source `9559f4c9…`, selected context `b0f5e332…`, two Go CPUs and a 512 MiB runtime
memory target as the earlier cold run.

A private copy of that run's cache retained every prepared input and artifact.
Only its private preparation checkpoint was removed to replay the initial batch;
the original checkpoint and normal publisher's queue/cache were untouched. The
same local MinIO bucket was reused. The process was fresh, so this tests persisted
reuse rather than already resident Go values. OS/Git caches were not flushed.

## Observed results

| Measurement | Earlier cold run | Warm persisted-cache replay |
| --- | ---: | ---: |
| Selected context observed | 40.673 s | 69.542 s |
| First native origin acceptance observed | 56.802 s | 168.477 s |
| End of measurement | First 64-unit pass at 141.355 s | External 300-second limit |
| Native units accepted at origin | 64 | 10 |
| Added bucket keys during warm replay | — | 0 |
| Changed/removed existing bucket keys during warm replay | — | 0 |
| Credential / upload / immutable conflict failures | 0 / 0 / 0 | 0 / 0 / 0 |

All ten warm completed checkpoint entries belong to the prior cold batch and
retain identical input/output digests: nine native shell/font assets and the
full HOME page. This is scheduling/checkpoint evidence, not ten independent
public Ready receipts. Of 1,427 original non-checkpoint local files, none changed
or disappeared. The only added non-checkpoint file was review-state metadata.
The original cold checkpoint hash is also unchanged.

**This trial did not demonstrate an end-to-end warm-cache speedup.** It did not
finish the same workload: the warm checkpoint has 5,085 queued nodes, ten
completed and one failed. The failed count at the interrupted frontier does not
establish permanent invalidity. There is no valid warm per-fragment rate here.

A host-load sample during the warm run was approximately 64–69 on an 11-CPU
machine. This is a material comparison limitation; there is no matched cold
host-load sample and the exact slowdown attributable to contention is unknown.
A one-second stack window showed mostly process waits/read boundaries with
sparse Go unwinding; it does not identify one dominant application stage.

The final in-memory stage trace did not flush before the supervisor forced
shutdown after its graceful interruption window. The retained observation log,
API status, checksummed checkpoint, local-file hashes and bucket before/after
listing survive. Render counts, cache-hit counts and stage durations therefore
remain unavailable. Zero new objects proves no added persistent upload output;
it does not alone prove that computation or render calls were skipped.

The useful conclusion is narrower: immutable outputs were reused without
changing the bucket, while a nearly-free unchanged sync remains unproven.
A further latency benchmark needs a completed matched workload under comparable
host load, plus a cancellation snapshot saved before cleanup can terminate the
worker. No second run, cache redesign or application-code change was made here.

## Normal publisher preserved

The diagnostic service was stopped and original service
`68a9c427-8af5-4bda-aae1-737af8cc4865` resumed. Its API returned HTTP 200 in its
original `a4650eaf…` context with 977 native units origin-accepted, 972 discovery
nodes complete and zero credential/upload/conflict failures. Those counts are
one observation, not full-site completeness. The prior `cab2aecc…` preview
remains HTTP 200 with the same body SHA-256.

Machine evidence: [progressive-warm-cache.json](evidence/progressive-warm-cache.json).
Detailed local artifacts: `/tmp/static-saga-warm-cache/`.
