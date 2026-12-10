# Separate reviewer authoring observation

The parent workspace reviewer supplied an actual first authoring attempt on
2026-12-09 (message `c1da5095-f5fa-47a2-8a71-f9f50e7339d1`). The reviewer copied
the built executable and examples into a disposable Git repository/Saga. The
implementation checkout was not edited during the exercise.

The [unaltered report](parent-authoring-observation.json) records exact argv,
stdout, stderr, exits, durations, source hashes and parsed results. Its SHA-256 is
`76a6b0040a7a4072ae0823a29868934a0b05c103f234d066a13c61900b55d787`;
the observed executable SHA-256 is
`c5b60354414b545f3f9009b359a1f65ffb4b7b0d7ba9c77803e0f0661a721834`.
The implementation agent verified the report's README/source/operation hashes
against the committed examples before attaching it. Temporary absolute paths in
the report identify the exercise's disposable files, not required repository paths.

The reviewer discovered the path through `whiteboard --help` and the published
README, then ran init, publish, JSON describe, dry-run edit, actual edit, stale
digest reuse, final describe, explicit detail export and default initial export.
All intended successes exited 0; stale reuse exited 1 with the content-change
diagnostic. Dry run and stale rejection retained every Saga file byte-for-byte.
Stable `overview`/`detail` IDs remained; Detail became Service detail at zoom 4
and the temporary Code level was removed. Actual exported SVGs showed Checkout
records at Detail and omitted them at the initial level; Identity persisted in both.

The reviewer reported no blocking confusion in this whiteboard path and found a
small real omission: the top-level usage alternatives lacked `export`, although
Operations and detailed help included it. The usage and unsupported-operation
diagnostic now include both abstraction and export. The existing focused help,
specification, export and executable-example checks passed after that correction
(Go 1.26.6, 1.445s). The source correction is committed as `9f584edf`.

This is a separate AI reviewer's authoring observation, with conversation context;
it is not a newly spawned fully blind study. It exercises only the whiteboard
workflow. The reviewer did not exercise the saved-slide adapter, rich frame maps,
browser behavior or physical hardware. Those other independent observations are
not claimed complete. Existing automated adapter/map tests remain separate
evidence. Together with the tested shared corpus this completes the bounded
authoring-guide Task's implementation and recorded-observation work; it does not
establish the human discoverability assumption or pass any checkpoint.
