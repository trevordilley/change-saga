# Native code capture batch planning

Parent: `33819b81c93587cfa13e13250236532c71d1aca8`.

`captureCode` declares its already-known references and viewed commit through the existing optional `PrepareReferences` method after checking cancellation. `selectedCodeResolver` forwards that declaration to the same native resolver that handles `Resolve`, while its original resolver continues to own object reads. Planning performs no I/O and starts no workers. No renderer, cache, identity, dependency key, source guard, Git algorithm or settings implementation changes.

The independent full oracle in `internal/server/pinnedcapture_planning_test.go` hides the optional planner behind `codeCaptureResolver` and owns a separate native resolver. It preserves the selected native repository locator for comparison provenance. Both sides execute in the same test binary, avoiding renderer VCS identity differences between builds.

Coverage includes complete `CapturedCode` facts and bytes, typed canonical input bytes, complete surface specs and fingerprints, native projection and response body/status/media/headers/completion. Real Git commits cover moved current lines, changed stale lines, rename with an occupied old name, deletion, binary data and the existing type-change fallback. Type changes run separately so their full-comparison fallback cannot conceal selected-path behavior for ordinary references. Missing pinned/viewed commits compare required refusal and optional provisional responses.

Selected checks use `ReadSelectedSnapshot` and its paired callback context/source root, retain the original object resolver, refuse an unpaired context, check root/nested/info/external-global attributes and local diff-driver settings, exercise cold publication and a same-owner store hit without another render, then render owned inputs after callback cleanup. Source drift checks fresh comparison identity and the existing `ValidateSourceInputs` publication refusal. Cancellation is checked before the planner and followed by a live evaluation using the same resolver.

The bounded work fixture has six unrelated files with 2,000 changed lines each. Its work test runs the independent full comparison first, then selected capture in the actual paired native wrapper. It counts Git raw/patch commands and persisted geometry records, rejects unrestricted/unrelated patch generation, and checks a fresh resolver's selected generation hit without another raw scan or patch. It is functional work evidence, not a timing benchmark or a full-export performance claim.

Focused normal and race validation passed; exact bounded commands and results follow. The frozen literal export was not stopped, restarted, rerun or bypassed. The earlier six-minute sample identified a full-comparison decode during inspector capture; the 23m26 sample was already beyond inspectors. This change makes no claim about inspector duration, full-run speedup or an SLO.

## Bounded validation

Toolchain: `go version go1.26.6 darwin/arm64`. Every heavy command used DevSwarm's managed FIFO with this agent's own context, one own job at a time. Environment: `GOMEMLIMIT=512MiB`, `GOMAXPROCS=2`; Go flags: `-p 1 -parallel 2 -count 1`. No whole-server suite, export, 205-file suite or repository-wide benchmark ran.

The exact focused test selection was:

```sh
run='^Test(CodeCapturePlanning.*|PinnedCodeTaskOwnsOldMovedEvidenceAndNativeDTO|PinnedCodeSelectedSnapshotRetainsOriginalResolverAndNormalKey|PinnedCodeMissingRequiredCommitFailsBeforeLookup|PreparedResolverPreservesFindingsAndHandlesExpandedOrUnplannedPaths|SelectedChangesPreserveGlobalRenamesAndFileGeometry|SelectedChangesPreserveTypeChangeSemantics)$'
hivecontrol exec oneshot 4m --agent-context <this-agent-context> -- env GOTOOLCHAIN=go1.26.6 GOMEMLIMIT=512MiB GOMAXPROCS=2 go test -p 1 -parallel 2 -count 1 -timeout 150s ./internal/server ./internal/coderesolve ./internal/gitdiff -run "$run" -v
hivecontrol exec oneshot 5m --agent-context <this-agent-context> -- env GOTOOLCHAIN=go1.26.6 GOMEMLIMIT=512MiB GOMAXPROCS=2 go test -race -p 1 -parallel 2 -count 1 -timeout 180s ./internal/server ./internal/coderesolve ./internal/gitdiff -run "$run" -v
```

Normal result: PASS, exit 0. Package times: server 11.158s, coderesolve 0.520s, gitdiff 1.411s. Log: `/tmp/static-saga-code-planning-normal-verified.log`.

Observed paired native work: one global raw metadata scan, one patch command restricted to `:(literal)src/move.go`, one selected cached change record; independent full comparison: 13 records and six unrelated hunks across 12,000 changed lines. A fresh selected resolver then reused its existing selected generation without another raw scan or patch command. These counts describe this fixture only.

Race result: PASS, exit 0. Package times: server 16.057s, coderesolve 1.457s, gitdiff 2.579s. Log: `/tmp/static-saga-code-planning-race.log`. The same selected/full work counts were observed under race instrumentation.

Earlier focused runs exposed fixture errors (missing native template and an assumed rename pairing). The corrected fixture uses distinct source bytes, asserts a plain native rename, and compares reoccupation of the old path separately against the full oracle. No full/planned finding mismatch was observed in those runs. Earlier failure logs: `/tmp/static-saga-code-planning-normal.log` and `/tmp/static-saga-code-planning-normal-final.log`.
