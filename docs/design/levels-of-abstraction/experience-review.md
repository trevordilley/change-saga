# Review the working abstraction experience

Checkpoint disposition: the user subsequently approved experience-review with
“okay looks good let's go”, recorded in `ba8a7bec`. The report below is the packet
as presented for that checkpoint. Current static/verification work and remaining
observation gaps are in [the verification handoff](verification-handoff.md).

The reader implementation now includes camera-derived depth, the small read-only
gauge, separate named-level navigation, native element membership, midpoint
interaction ownership and live prototype retention. This packet prepares the
`experience-review` checkpoint. It does not pass that checkpoint.

## Open the production fixture

After refreshing the server, use:

- [Multiple levels](http://127.0.0.1:7357/technical/whiteboards/abstraction-many)
- [One named level](http://127.0.0.1:7357/technical/whiteboards/abstraction-one)
- [Ordinary board](http://127.0.0.1:7357/technical/whiteboards/abstraction-ordinary)
- [Canonical Plan](http://127.0.0.1:7356/plans/levels-of-abstraction)

The left imported appearance maps Child overview/Child detail to Systems/Services;
the right appearance freezes at Child detail. Both keep their exact source pins.
The nested legacy drawing uses fixed detailed presentation. Persistent context,
Identity, the plain element, and the host counter span all named levels. Child
counters are visible only while their own local range and containing frame permit.

The gauge labels abstract above concrete and displays the nearest authored name
and continuous depth. It has no slider, draggable thumb, selectable stop, or tab
stop. One level shows only its sole name, without a travel track. Go to level is a
separate toolbar action that keeps the current world center and geometric focus;
Go returns to the shown anchor even when only one named level exists. Physical
zoom can continue beyond semantic endpoints. Home uses the authored initial
anchor; Fit fits the complete board. Resize preserves world center and width.

Hover, focus or touch-inspect plain and imported elements, groups, frames and
connections to see authored names and effective board memberships. Source mode,
frame gates and endpoint restrictions are explained without invented evidence.
Prototype host labels expose the same membership without taking input from the
embedded app. Existing notes and exact evidence controls retain their native interaction.
Inactive representations are excluded from pointer and keyboard inspection.

## Check persistent and embedded interaction

1. Focus the host Persistent counter and increment it. Travel forward/back using
   named levels, including Landscape and Internals. While the counter remains in
   view, its existing iframe and count should survive; returning from geometric
   offscreen unloading starts a new session under the existing reader policy.
2. Focus the mapped frame, choose Services and increment Child counter. Move to
   Internals and back. Its iframe and count should survive across the active
   range. As it fades toward Systems, positive-opacity content remains mounted
   but becomes inert after interaction ownership transfers at the midpoint.
   At zero opacity, the inactive appearance unloads.
3. Focus a representation about to disappear and move through its boundary.
   Focus should return to the canvas, hidden controls should leave tab order,
   and one changed named level should be announced. Continued movement within
   the same nearest level should not repeat that announcement.
4. Repeat with reduced motion: representations switch discretely while using
   the same ownership boundary and preserved identities.
5. The active embedded app owns its wheel/pointer input. Navigate canvas gives
   that surface back to board navigation without replacing an active iframe.
   Toolbar and canvas keyboard controls remain available. Touch inspection is
   supported; touchscreen pinch is outside this mouse/touchpad delivery.

## Physical review remains open

Please supply browser/version and input device with actual observations of
mouse-wheel/modified-wheel zoom, touchpad pinch, pan, reverse travel and pointer
anchoring on the ordinary, one-level and multi-level boards. Include Home, Fit,
window resize and a wide Fit followed by zoom. Actual Safari pinch requires a
real Safari/touchpad observation: feature-detected gesture fallback and duplicate
stream suppression have synthetic tests, which cannot establish physical event
delivery or intuitive feel.

No physical browser/device observations have been supplied yet. The user's
continuation requests authorize implementation; they do not establish those
observations or pass experience review. The camera Task reports completed
software implementation and automated checks, with this manual requirement
explicitly pending at the checkpoint. This corrects an earlier implementation
hold that treated the required pre-review checks as a gate before gauge work.

## Verification and limits

The focused camera, gauge, membership, midpoint focus and iframe tests exercise
the production reader and published exact sources, rather than the earlier feel
prototype. All 11 Chromium abstraction/prototype tests passed together, including a scan
with no serious accessibility violations and the legacy lifecycle cases. Final
Go 1.26.6 focused diagram/server checks, Node 22.22.3 typecheck and the updated
retained-fixture smoke check passed. Sixteen of 24 Tasks report completed
implementation. Exact committed implementation pins and results are recorded
on the Tasks.
Light/dark and narrow screenshots are inspected. Pending real-input observations
and human judgments remain distinct from these automated checks.

The original human Assumption/Expectation wording and unverified statuses remain
unchanged. Independent-Saga merge scope is still unconfirmed. Stable identities,
exact baseline pins and legacy authored fields remain intact. No selected-level
export/static-consumer work has begun; those Tasks follow this human checkpoint.
