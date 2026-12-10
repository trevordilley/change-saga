# Reader integration progress

This packet records the earlier camera/membership increment. See
[the working-experience review](experience-review.md) for the subsequent gauge,
separate navigation and accessible prototype implementation. Its physical input
observations and human checkpoint remain open.

The production fixture now derives semantic depth from camera world width. This
is an implementation progress packet. The experience checkpoint remains
unpassed; the depth gauge, separate named-level UI, and final focus/prototype
integration are still later Tasks.

## Review the current build

Refresh the retained production-reader fixture after a server update:

- [Multi-level board](http://127.0.0.1:7357/technical/whiteboards/abstraction-many)
- [One-level board](http://127.0.0.1:7357/technical/whiteboards/abstraction-one)
- [Ordinary board](http://127.0.0.1:7357/technical/whiteboards/abstraction-ordinary)
- [Canonical Plan](http://127.0.0.1:7356/plans/levels-of-abstraction)

The camera and projection increment is `4c7d88bb`. Modified wheel zoom is
pointer-anchored; ordinary wheel and drag pan. Buttons and canvas keyboard zoom
use the same camera math. Home chooses the authored initial anchor and opening
center. Fit fits the complete board; resize preserves world center and width.
A single authored level still permits physical zoom without changing depth.

In the multi-level board, zoom out to the Landscape summary, then in through
Systems and Services. The left mapped appearance changes its local source
level; the right frozen appearance retains Child detail. Fields retain the fixed
detailed presentation. Zoom can continue beyond the semantic endpoints. The
existing Focus section control is geometric focus; the named-level toolbar UI
has not yet been implemented.

The membership increment registers canonical instances independently of evidence
metadata. Hover or focus the plain element, imported elements, a frame, or a
connection to inspect authored names, effective board levels, mapped/frozen
source mode and endpoint/frame restrictions. Touch inspection uses the native
interaction strip. Authored notes and existing exact evidence links retain their
own controls. No membership-only interaction manufactures evidence.

## Actual input observations are still required

The camera Task explicitly requires real mouse/touchpad checks before experience
review. Its implementation is in progress until those observations are recorded.
Please report the browser/version and input device along with what happened:

1. On each board, pan and zoom with the physical mouse/touchpad. On one level,
   verify geometry changes while representations remain constant.
2. On the multi-level board, pinch or use modified-wheel zoom forward and back
   through the replacements. Check that the pointer anchor stays stable.
3. Check Home, Fit and window resize, including zooming in from a wide Fit.
4. On Safari, check actual touchpad pinch. The feature-detected gesture fallback
   and wheel/gesture deduplication have synthetic tests; those tests cannot prove
   physical Safari delivery or intuitive feel.

Embedded applications own their input while being used. Navigate canvas transfers
navigation over the embed to the board. Toolbar/canvas keyboard controls remain
available. Final semantic iframe gating and focus cleanup are a later Task.

At this point no physical input observations have been supplied. The user saying
the earlier fixture shows content approved reader-readiness only. It does not
prove camera feel, pinch support, or any human Assumption or Expectation.

## Evidence and limits

The initial camera/projection increment passed three Chromium tests covering
ordinary/one/many cameras, anchored modified wheel, pan, Home, Fit, resize,
separate level requests, mapped/clamped/frozen projection, reverse travel,
endpoint-limited opacity, reduced motion and gesture stream overlap. Exact
midpoint behavior is covered by shared Go/JavaScript vectors; Chromium wheel
input crosses slightly beyond the midpoint because its delivered delta is
float32. Browser automation is not a hardware-input observation.

The subsequent full Go 1.26.6 diagram/server suites and Node 22.22.3 typecheck
passed. Six Chromium fixture/camera/projection/membership and legacy whiteboard
interaction checks passed before the final Home/card-clipping follow-ups.
The final Home/all-board-resize, narrow dark membership bounds, native legacy
interaction, focused Go and typecheck follow-ups passed. Exact implementation
pins are recorded on the Tasks. There are 13 completed Tasks; the camera Task
remains in progress for actual input observations.
Saga validation at that stage found zero errors and the same 269 existing
warnings as the first checkpoint. Unrelated app/sidebar UX is outside scope.

Stable record identities, baseline source pins and human input are retained.
The human assumption statements and their unverified statuses have not changed.
Independent-Saga merge scope remains unconfirmed. This packet passes no human
checkpoint and provides no final story acceptance evidence.
