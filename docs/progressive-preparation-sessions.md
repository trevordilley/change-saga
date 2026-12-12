# Retain committed preparation owners across bounded passes

A progressive publication job now holds one committed selected snapshot and its
lazy native capture owners open across successive chunks. The finite `Sync`
publisher previously reopened them for every 64-attempt pass, repeating source
materialization, inventory loads and technical-family acquisition even when
the selected commits were unchanged.

`withSharedPreparation` owns the source trees, comparison readers, native facts
and catalog for the duration of its callback. `sharedPreparationSession.prepare`
processes one normal bounded pass inside that scope. Native families remain lazy:
this does not require constructing the complete Saga graph up front.

The finite publisher keeps this scope until completion, its caller's duration,
or `MaxPasses`. Background publication processes successive chunks within its
existing ten-minute worker budget and gives a newer selected commit control at
the next chunk boundary. The single-pass diagnostic mode remains single-pass.
Neither path extends caller cancellation or stores borrowed readers in the
durable discovery checkpoint.

Successful native captures are retained. An acquisition failure marks the
session unusable; retry opens fresh source memoizers and native owners. An
ordinary delivery/prerequisite wait keeps successful captures available.
Per-pass callbacks are restored after each pass so retained catalogs do not
accumulate nested publication hooks. Closing the callback clears the session's
borrowed fields before releasing its source trees; subsequent preparation is
refused.

The 64-attempt limit, per-unit retry/backoff, dependency wake-up rules, discovery
fairness, expected-input checks, conditional publication, and complete-Saga gate
are unchanged. The job's fixed commit views continue to supply authoritative
native inputs. Saved graph state does not authorize Ready publication.

## Validation

A technical fixture was published both by reopening the session for each pass
and by retaining it across three passes. Each pass still used 64 attempts. Both
paths produced the same 191 accepted native descriptors, including exact input
fingerprints, output digests, dependencies, headers and context. The remaining
attempt was an absence, not another accepted artifact.

| Work across three passes | Reopen every pass | Retain the job |
| --- | ---: | ---: |
| Selected preparation sessions | 3 | 1 |
| Native inventory loads | 3 | 1 |
| Technical owner captures | 3 | 1 |

The actual finite artifact publisher also completed a small narrative fixture:
three passes, 149 completed discovery nodes, 148 accepted native units, and one
preparation session. Restoring the original `Sync` loop through a Go overlay
makes that regression fail, reporting three sessions and inventory loads.

Normal and race checks passed owner reuse, descriptor parity, source-tree
cleanup, failed-capture reopening, cancellation, background continuation,
new-selection handoff, queue fairness, unchanged worker deadlines and portable
artifact resume. The broader focused race invocation passed in 214.361 seconds.
Two opt-in MinIO/browser tests were skipped; no new live-browser acceptance is
claimed here.

These are fixture correctness and work-count results. Race-instrumented elapsed
times are not a publication throughput benchmark. Large-Saga completion time
and retained-memory behavior still need the CI workload. Keeping successful
owners longer trades a longer memory lifetime for less reacquisition; it does
not introduce a persistent cache or an additional worker.

Diagnostics expose `preparation_session_open`, `preparation_pass`, and existing
native capture/input counters. The `preparation_session` elapsed span includes
time between chunks; use the nested pass and acquisition spans to assess work.

Machine evidence: [preparation-sessions.json](evidence/preparation-sessions.json).
