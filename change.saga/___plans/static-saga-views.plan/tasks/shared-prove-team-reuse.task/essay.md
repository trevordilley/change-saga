# Verify incremental reuse between two independent local readers

## Exercise a browsable progressive publication

The final proof must include the person's requested Docker Compose topology:
a local MinIO S3 destination, a storage-only web gateway representing the
CloudFront origin, and independent reader caches. Use only explicit local test
credentials and verified HTTPS trust; do not create real cloud resources or
weaken certificate checks. Publish the shared hosted bootstrap and browse an
actual native page, navigation and required assets while another required
surface is deliberately held. Visiting that surface must expose an honest
not-ready state; after publication, retrying it must resolve the same captured
context and verified immutable content. No Change Saga backend may answer
published-origin requests. The runtime must not claim a complete export before
closure is verified. Also export and inspect this repository's literal
committed `change.saga`; a synthetic fixture alone does not satisfy that
acceptance. Preserve any timeout/failure evidence and report exactly which
artifact and source commit were actually demonstrated.

Demonstrate the complete shared contribution path with two isolated local servers and separate normal cache roots. A uses the configured S3 bucket/prefix through an injected S3 transport; a separate public HTTPS fixture serves accepted objects to B under a project prefix. AWS S3 is the proposed first write transport for review, not a human-confirmed provider/account choice. This Task adds integration coverage and an acceptance recipe for the existing reuse-and-populate-shared-views story; it is not a claim that any implementation or cloud test has already run.

## One fixture that proves reuse

Use a small committed Saga with two independently rendered narrative fragments, a native page/shell variant and a prepared code/diff dependency from the earlier export fixture. Launch A with shared publication and no browser. Wait for one independently ready entry, with another surface deliberately delayed so no complete manifest exists. Launch/request B against that exact captured context and count producer invocations: the ready fragment must come from the verified shared object with zero B renders. Omit its committed context entry and repeat: B must use the known current input-key descriptor directly, without a clean whole-Saga context or temporary checkout. Read one dependency-bearing surface after its entry is ready. Assert the runtime does not emit a complete manifest even after its catalog pass: complete export is a separate runtime-independent operation. B's cache is independent, so this cannot accidentally pass by sharing one on-disk store.

Make a new commit changing only one narrative fragment. A should reuse the unaffected descriptor/object before render and create the affected one. Omit the new context entries while retaining unchanged remote descriptors; B must reuse the unchanged expected-input-key descriptor with zero renders. Then allow the worker to publish the missing context entries and confirm captured prefetch/discovery uses them. Then commit an unrelated source file and confirm unchanged narrative producers do not run. Compare producer counts, bytes transferred and stored artifact counts; do not infer incremental generation from final content hashes alone. Repeat using explicit export first to show its warmed normal local cache is usable by the same publisher, without making export a prerequisite for the normal loop.

## Failure and compatibility checks

Use controlled HTTPS faults for not-found, slow headers/body and corrupt objects. First prime B's matching local cache, hang the CDN and prove that B returns with zero remote calls and zero renders. On a local miss, verify B checks the CDN before generation and falls back within the configured total read budget to newly available matching local bytes or one normal generation, never another snapshot. Stall local persistence and the publication writer, fill the handoff queue and prove B's body completes before either optional write proceeds. Interrupt A before a context entry upload and restart it: ready entries remain usable and reconciliation repairs the missing part. Race A with another identical producer against the same S3 bucket/prefix and verify immutable records remain byte-valid.

Check a dirty working edit is never published under the selected commit; full/partial representations, renderer versions and source/comparison identities do not cross-hit. Confirm live route status/headers/body contracts and local-only use still work when both shared locations are absent. Compare authored repository/Saga bytes before/after; generated files must stay in fixture cache roots or fake S3 object storage, outside the authored checkout. Stop both servers and check workers terminate. Tests may use trusted TLS fixtures but must not weaken production HTTPS verification.

## Commands and manager review

Add focused integration tests, then run `go test ./internal/server ./internal/fragmentcache ./internal/cli -run 'SharedTeam|SharedResponse|SharedWatch|SharedReconcile|SharedConfig'`. Use the existing native reader for a manual two-process smoke run and attach actual logs, exact contexts, producer counts and commands to the eventual completion report. A local TLS host and injected S3 transport establish exercised client behavior, not a deployed CDN or real S3 account result; separately report any real operator-provided host check if one is performed. No cloud resources are created by these tests. No numerical speedup or human approval may be invented.

The manager checks the five story criteria against the observed results and current assumptions `shared-transfer`, `commit-identity`, `fragment-boundaries` and `bounded-cache-cost`, plus outcomes `automatic-sync`, `team-reuse`, `incremental-generation` and `response-before-caching`. S3 origin upload success and CDN read-source visibility must be distinguishable. This final shared Task is followed by the existing publication-ready human checkpoint, which remains unpassed until the designated person judges the combined export and sync evidence. The manager will add walkthrough Task links and update assumption applicability without changing human wording/provenance/status.
