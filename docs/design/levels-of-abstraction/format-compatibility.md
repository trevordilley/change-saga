# Format and compatibility evidence

Abstraction is optional version-1 metadata on the existing diagram document and
elements. There is no automatic migration, alternate content history or new
identity store. Omitted metadata stays absent on read. Levels use stable IDs;
names can change without changing ranges, connections, source targets or pins.
Unsupported versions and malformed/null metadata fail visibly.

The current reader supports zero, one and many authored levels in the same Saga.
One selected board can adopt levels without rewriting its neighbors or pinned
sources. `TestAbstractionCompatibilityReadsAndIncrementalAdoption` hashes all Saga
files around get/describe/check/list/query, checks an unrelated save, then adopts
one board while retaining every element and exact neighbor bytes. Contract,
composition and visual tests cover omitted ranges and fixed detailed presentation
inside adopted scopes. Old legacy fields stay saved and diagnostics explain
their inactive policy there.

## Actual pre-feature executable comparison

On 2026-12-09 the agent archived **ebdeeb93**, built its CLI with Go 1.26.6 and
compared it with the current implementation against a temporary controlled Saga.
The old source libraries were not modified. A temporary render harness called
each version's `diagram.Decode` and `diagram.Render` with the same title/source.

| Check | Observed result |
| --- | --- |
| Ordinary board `whiteboard get` JSON | Old and current results equal. |
| Hashes before/after those reads | Every authored Saga file unchanged. |
| Ordinary board SVG bytes | Old and current bytes equal, SHA-256 `1bd6fef3c06847a737bad2ee286fb8f0ace197e056c77c67d652c7854dac8e6e`. |
| Old CLI reading a newly opted-in board | Exit 1, `error: json: unknown field "abstraction"`. |
| Hashes around that failed old read | Every authored Saga file unchanged. |

The representative source was a version-1 800×600 diagram with one normal rect:
ID `plain`, label Legacy board, position (20,20), size 300×150. The renderer title
was Legacy compatibility. The adopted copy added exactly one named level
(`only`, One level, zoom 1). The controlled repository used a local committed
README and `https://example.invalid/compat/app.git` as its explicit repository
identity; this comparison did not depend on a remote service.

To repeat, archive ebdeeb93 into a temporary directory, build its CLI, publish
the ordinary source with the current CLI into a temporary Saga, compare both
get results and file hashes, then publish the adopted copy and assert the old
CLI's visible rejection and unchanged files. Render the ordinary document with
both source versions and compare bytes. Existing legacy diagram goldens are
unchanged and the full diagram package passed. This is bounded evidence, not a
claim to have sampled every legacy Saga.

## Static selection and complete authored source

Interactive readers retain the complete scene. Static rendering selects the
root's initial/first anchor unless an explicit root level ID is supplied.
Selected-out paint, labels and markers are omitted; geometric wrappers can
remain to position independently active children. Mapped source ranges, frozen
opening levels and endpoint gates use the shared projection. A host anchor
between child anchors uses the discrete projection (incoming wins a tie), while
continuous interactive travel can fade there.

Saved slides and typed ERDs keep their complete diagram source, Items, evidence
and bindings. Validation may accept an absent SVG landmark only when the exact
saved source proves it is selected out. Unknown or active missing landmarks,
wrong source digests and dangling bindings still fail. Regenerating a selected
asset must agree with its saved digest. No Item, evidence link or binding is
fabricated for an element merely because it is in the scene.

`whiteboard export --level ID --output FILE.svg` resolves the exact composition
and writes only an external SVG, atomically. It refuses Saga-internal output and
invalid selections without changing authored data or an existing destination.
Prototypes are saved previews in static SVG, not executable embedded apps.

## Intentional camera changes and limits

Ordinary boards retain legacy content/presentation and now share the required
resize behavior: preserve world center and width instead of implicitly fitting.
Adopted boards use exact authored opening anchors for Home, independent of
viewport aspect ratio. Fit explicitly fits complete bounds. Physical zoom
continues on ordinary and single-level boards and beyond semantic endpoints
within camera limits. These are required navigation changes, not promises of
byte-identical camera behavior to ebdeeb93.

Chromium, Firefox and WebKit automation covers camera and scene behavior. It
does not establish real mouse/touchpad feel or physical Safari pinch. The user
approved experience-review with “okay looks good let's go”; device/browser
details have not been supplied. Independent-Saga merge scope and fresh-reader
discoverability remain unverified. Human assumption wording/status is preserved.
