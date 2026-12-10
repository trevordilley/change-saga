# Independent runtime review follow-up

Claude reviewed ebdeeb93 through 888d2b7e read-only and reported findings in
message `3b5ef30c-79fb-472a-9cec-6cf65413da68`. The implementation agent checked
the claims against the production reader and authored focused regressions.
Review labels are not treated as proof or human approval.

| Reported issue | Adjudication and result |
| --- | --- |
| Hidden edge hit strokes block visible content | Challenged; independent production recheck requested. The review's reduced SVG probe omitted the existing application rule disabling pointer events on every descendant of an abstraction-inactive representation with `!important`. Its isolated result does not establish a production defect. |
| Stale trace after camera/depth changes | Challenged; production recheck requested. The application toggles `data-whiteboard-interacting` during camera work; tracing observes that attribute, clears hover and repaints. The initial report did not account for that route. |
| Initial zero-size layout loses Home | Confirmed in the real reader: revealing an initially hidden adopted board gave W=1000 rather than initial-level W=500. Fixed by keeping Home pending until the first positive layout. Later hiding/revealing an initialized camera preserves width and center. Ordinary opening Fit is covered too. |
| Cannot zoom back out to an aspect-derived wide Fit | Confirmed with a tall ordinary board and repeated zoom in/out. Fixed by including complete-board Fit width in zoom limits, cached during layout/resize. A regression verifies that a zoom event performs zero overlay rectangle reads. |
| Short gesture end followed by duplicate modified wheel | Confirmed for that synthetic event sequence before the first animation frame. Fixed by recording gesture ownership when gesture-end applies the pending zoom. Actual Safari delivery of that sequence remains a hardware hypothesis. |
| SVG inert does not itself prove exclusion | Valid coverage caveat. The application also uses CSS, `aria-hidden`, explicit tabindex updates and event guards. Attribute assertions alone do not establish native focus/hit behavior. No broad new claim is made from the isolated probe. |
| Initial server gauge maximum is off by one | Corrected: `MaxLevelIndex` now supplies the zero-based maximum in initial HTML, matching JavaScript and the shared depth domain. |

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
is still unconfirmed. The separate data/schema/CLI review is outstanding.
