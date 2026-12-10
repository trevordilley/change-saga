# Independent runtime review follow-up

Claude reviewed ebdeeb93 through 888d2b7e read-only and reported findings in
message `3b5ef30c-79fb-472a-9cec-6cf65413da68`. The implementation agent checked
the claims against the production reader and authored focused regressions.
Review labels are not treated as proof or human approval.

| Reported issue | Adjudication and result |
| --- | --- |
| Hidden edge hit strokes block visible content | Retracted by the reviewer. The original reduced SVG probe omitted production's inactive-descendant `pointer-events:none!important` rule. A new reduced probe including that rule and marker returned the underlying node in Chromium and WebKit; the control without the marker still hit the hidden stroke. This was a scoped CSS/hit-test probe, not a full reader e2e run. Server rendering and scene paint both stamp the inactive marker. |
| Stale trace after camera/depth changes | Retracted by the reviewer after static code-path re-verification. Camera operations toggle `data-whiteboard-interacting`; its tracing observer clears hover, derives current focus and repaints. The reviewer did not run a live-reader reproduction for this item. |
| Initial zero-size layout loses Home | Confirmed in the real reader: revealing an initially hidden adopted board gave W=1000 rather than initial-level W=500. Fixed by keeping Home pending until the first positive layout. Later hiding/revealing an initialized camera preserves width and center. Ordinary opening Fit is covered too. |
| Cannot zoom back out to an aspect-derived wide Fit | Confirmed with a tall ordinary board and repeated zoom in/out. Fixed by including complete-board Fit width in zoom limits, cached during layout/resize. A regression verifies that a zoom event performs zero overlay rectangle reads. |
| Short gesture end followed by duplicate modified wheel | Confirmed for that synthetic event sequence before the first animation frame. Fixed by recording gesture ownership when gesture-end applies the pending zoom. Actual Safari delivery of that sequence remains a hardware hypothesis. |
| SVG inert does not itself prove exclusion | Coverage caveat retained. Production pointer exclusion uses CSS; keyboard/accessibility exclusion also uses `aria-hidden`, tabindex updates and event guards. The reviewer found no residual production hit-test bug. This does not establish native SVG inert support or prevention of every programmatic focus attempt. |
| Initial server gauge maximum is off by one | Corrected: `MaxLevelIndex` now supplies the zero-based maximum in initial HTML, matching JavaScript and the shared depth domain. |

The reviewer explicitly retracted the two claims in message
`19f99f63-1162-41fe-8553-5172e4ec8d05`. No tracked files were changed during
re-verification, and no focused e2e suite was run by that reviewer. These
corrections require no additional runtime code change; they preserve the
separately reproduced camera defects and their actual software checks.

In follow-up message `5bef6f3b-ede6-4035-861b-077150aa19dc`, the reviewer also
inspected the `265206f4` diff and found its pending-Home, cached-Fit,
gesture-end and meter-maximum corrections sound, with no new blocking finding.
No tests were run for that inspection. The message referred to the older
44176e25 snapshot; its requested retraction updates were already committed in
`a53e2594`, and it does not review the later data/CLI corrections.
The reviewer retained two nonblocking notes: programmatic navigation before a
hidden board's first valid layout can cancel pending Home, and overlay resize
callbacks refresh the cached fitting bound and schedule paint. These are not
claims of observed hardware failures or human acceptance.

The three new Chromium camera/gesture regressions failed before their fixes.
Afterward, the complete navigation file passed **15 cases across Chromium,
Firefox and WebKit** (1.3m), including wide/tall ordinary/one/many boards,
hidden first layout and subsequent hide/reveal, wide Fit round trips and the
short gesture sequence. Focused whiteboard/abstraction/interaction server tests
passed (10.586s), as did Node 22.22.3 typechecking. The implementation and tests
are committed in `265206f4`; exact source references are appended on the Tasks.

The user said “feels pretty good” and asked for independent code reviews.
Browser/device details and the full manual gesture matrix were not supplied.
This records positive feedback without inventing those observations. All human
Assumption/Expectation wording and assessments remain unchanged; acceptance is
unpassed and the Plan remains at 22/24 Tasks done. Independent-Saga merge scope
is still unconfirmed. The separate [data and CLI review](data-review-followup.md) now records its
confirmed fixes and remaining notes.
