# Early lazy native `/decks`

The lazy selected-native catalog now announces one exact native `/decks`
request after reserved infrastructure and HOME, before recursive prose/history
and later product stages. HOME completes before deck owner acquisition begins.
The request uses the existing async native representation and renderer.

Acquisition stays inside the current selected callback. It calls the provided
native `StaticCaptureFacts.DeckContent` owner, or the existing lazy wrapper
owner's `DeckContent` method. `captureStaticDeck` builds one predescribed spec
from its exact raw/private deck metadata, story inputs and fragment bodies.
Strict `captureStaticNative` calls that same factory after its existing anchor
work; lazy deck acquisition never enumerates anchor specs.

The catalog registers that spec with `staticNativeProducer` before ordinary
yield. A narrow registry Describe path consumes the predescribed spec while
retaining the original producer for render and discovery. Normal
`c.withPeerReads` still captures deck deprecation reads, and the existing
`nativeDeckReads` and asset expectation gates still own resource/history/code
closure. Embedded inventory visuals use the existing `selectedNativeChecks`
path on both hits and misses. No resource, native consistency check or peer
read is waived to make the endpoint ready.

`nativeDeckView` is unchanged and remains miss-only. Native `/decks` bytes,
status and media remain exact; the existing explicit static response adaptation
keeps full 200/no-cache without inventing a live ETag/conditional 304. The normal
store, original-owner `EnsurePersist`, immutable publication and root runtime
callbacks remain unchanged. Missing required projectors, mismatched/private
inputs and cancellation are refused by the same native constructor contract.

The focused tests use a real nonempty selected native deck with raw SVG,
private slide/Item state, actual story rows and peer deprecation. They compare
actual `newMux` bytes/media/no-cache, exercise detached post-cleanup preparation
and original-owner normal-store reopen with zero additional deck renders, and
verify native HOME and deck origin acceptance before a held unrelated product
owner. They also guard missing/edited/canceled projector refusal and embedded
native visual checks. These are component tests, not literal export or canonical
acceptance.

Only root commits `0d4fe2ceeed19ff700bfdb1f2c9505eab6a1c4d3`,
`a5f29235c387024b9c0f015be6aae40f4b43f5ba`, and
`9559f4c91ac65a97d4a262842a2eb2765e71f8ca` were imported, in that order,
on top of the accepted `a7024a56` / `0d351fce` chain. No other parent drafts
were imported. Root retains staticHTMX/probe integration, literal preview
freezing, and final acceptance.

Focused command: managed `hivecontrol exec oneshot 5m` with this worker's host
context before `--`, then Go 1.26.6 with `GOMEMLIMIT=512MiB`:

```
go test ./internal/server -p=1 -parallel=2 -count=1 -run '^TestSharedReconcileDecks' -v
```

Log: `/tmp/sharedreconcile-decks-focused-1.log`. No broad server/export suite or
literal baseline is part of this correction.

The single focused run passed: package 16.113 s. Native parity/detached reuse
passed in 1.99 s with repeat deck render count **0**. The actual incremental
preparation path passed in 13.66 s: HOME then native deck origin acceptance
preceded the held product, with **3** peer deprecation units and **9** actual
assets observed before cancellation/release. There were no failed runs for this
correction. `git diff --check` also passed. No browser, literal or broad baseline
was rerun; root retains those integration checks.
