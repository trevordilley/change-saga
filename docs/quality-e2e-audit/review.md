# Allocated review E2E audit

Source: `20d88951829db1b5f032b90cb63defc4f4bf96c2`. This is a static implementation mapping, not an execution report. No suite, runner setup, cloud operation or emitted instruction was run.

Inspected all 16 allocated specs, screened all 234 case titles and read related canonical actions/outcomes from the complete public Quality projection (one snapshot `sha256:60745d5ad38358e2df544bcf992043ff03d40ffa2fcdad25911d79d993dca1e8`). Added 17 independent `test_implementation` facts for 20 distinct steps in 10 cases. Five real scenarios become five aggregation entries; the one implementation-deck scenario maps four cases rather than being duplicated per story. Two containing-file selectors cover those entries; selecting a file also runs its unassociated scenarios.

Case content digests come from `query quality --saga change.saga --limit 1000`; all 234 returned, no continuation. Stable case/step IDs, definitions, lifecycle, verifies relations and old evidence remain untouched. Each new fact pins exact assertion bytes at the source commit and the projected current case digest, with empty supersedes. Relevant existing current-definition product pins are copied verbatim only to the ignored aggregation artifact, including their original commit/range/digest; none is refreshed or newly asserted.

No applicable AGENTS.md was present in the checkout, its ancestors or inspected repository subtrees. Applied `skills/change-saga/SKILL.md`, `references/quality.md` and `references/raw-data.md`, with schema/v5/quality-evidence.schema.json as the persisted contract.

## E2E boundary and fixture inspection

`e2e/README.md` explicitly admits browser, real-server HTTP and built-CLI subprocess scenarios. `support/global-setup.ts:6–17` builds the real binary; `support/fixture-builder.ts:61–77` invokes it, `158–247` builds separate real source/Saga repositories and exact coverage, and `250–310` starts the real loopback server. `support/test.ts:24–73` supplies these fixtures and `78–80` waits for shell readiness. These helpers and playwright.config.ts were read, not executed. API route.fulfill failures in the specs are controlled client-failure injections; they are not evidence that real server validation refuses bad input.

The decision-current mapping uses the equivalent two-slide browser fixture: greeting/app.go and theme/theme.css take the queue/queue.go and table/table source-ownership roles from the canonical fixture. Both decisions are current first; changing only greeting source leaves theme changes_requested current. No wording, expected diagnostic, range or author assertion is inferred from that equivalence. In particular, review-decision-code-stale remains unmapped because its exact file/range reason is not asserted.

## Supported steps

Case and step identifiers below retain the `urn:change-saga:change-saga:test-case:` prefix; only that common prefix is abbreviated.

| Case | Step | Inspected action/assertion location |
| --- | --- | --- |
| `review-decision-ui` | `approve` | `e2e/tests/pull-request-review.spec.ts:126–132` |
| `review-decision-ui` | `changes` | `e2e/tests/pull-request-review.spec.ts:126–132` |
| `review-decision-current` | `current` | `e2e/tests/pull-request-review.spec.ts:126–132` |
| `review-decision-current` | `isolation` | `e2e/tests/pull-request-review.spec.ts:154–170` |
| `review-rectangle-place-resize` | `draw` | `e2e/tests/pull-request-review.spec.ts:332–360` |
| `review-rectangle-place-resize` | `resize` | `e2e/tests/pull-request-review.spec.ts:374–399` |
| `review-annotation-anchor` | `resize-window` | `e2e/tests/pull-request-review.spec.ts:354–369` |
| `review-sticky-text-location` | `place` | `e2e/tests/pull-request-review.spec.ts:577–584` |
| `review-decision-withdrawal` | `approve` | `e2e/tests/pull-request-review.spec.ts:673–685` |
| `review-decision-withdrawal` | `withdraw` | `e2e/tests/pull-request-review.spec.ts:686–691` |
| `review-bounded-deck-navigation` | `thumbnail` | `e2e/tests/implementation-deck.spec.ts:63–79` |
| `review-bounded-deck-navigation` | `next` | `e2e/tests/implementation-deck.spec.ts:169–177` |
| `review-bounded-deck-navigation` | `other-deck` | `e2e/tests/implementation-deck.spec.ts:179–185` |
| `review-story-code-controls` | `story` | `e2e/tests/implementation-deck.spec.ts:143–157` |
| `review-story-code-controls` | `code` | `e2e/tests/implementation-deck.spec.ts:163–167` |
| `review-story-details-current` | `drawer` | `e2e/tests/implementation-deck.spec.ts:127–135` |
| `review-story-details-current` | `details` | `e2e/tests/implementation-deck.spec.ts:105–125` |
| `review-story-summary-preview` | `hover` | `e2e/tests/implementation-deck.spec.ts:105–116` |
| `review-story-summary-preview` | `unhover` | `e2e/tests/implementation-deck.spec.ts:105–116` |
| `review-story-summary-preview` | `focus` | `e2e/tests/implementation-deck.spec.ts:105–116` |

## Every allocated spec

### e2e/tests/deck-overview.spec.ts

Five scenarios (36–105, 107–177, 179–203, 205–245, 247–264) assert feature essay selection/history, authored report/table/visual and evidence previews, generated directory/Front, citation story/code choices and empty-review Overview. Header navigation deliberately opens an essay (54, 101, 199), not the first ordered slide required by review-implementation-opening/open. Citations are overview annotations, not the canonical exact Item details flow. Front/Back is not presentation mode. No complete canonical step is associated.

### e2e/tests/deck-sections.spec.ts

The four review/implementation × sectioned/plain variants (6–103) assert contiguous section labels, unique targets, arrow traversal, position, essay and Item deep links, reload, review approval and narrow layout. They do not use the two-deck Request flow/Failure path boundary fixture or assert previous-transition anchors and disabled Previous together. No complete additional canonical step is associated; related bounded navigation is mapped from implementation-deck.

### e2e/tests/deprecation-discovery.spec.ts

Two scenarios (6–81, 83–97) assert compact count/markers, focus/hover details, drawer close/focus, directory filters/empty state, shared marker aggregation, stale-content geometry suppression and a delayed response staying closed. They do not test escaped script text plus explicit replacement, exact-location versus adjacent-line query, or committed assertion/Git preservation after withdrawal. No complete canonical deprecation step is associated.

### e2e/tests/deprecations.spec.ts

Two scenarios (14–73, 75–104) assert content reasons, Related code only versus Authored deprecated code, withdrawn reason and active query membership; a historical review keeps code exact after HEAD changes. Despite the first title mentioning history, it neither commits the original deprecation nor checks unchanged assertion bytes or Git history. Its scope UI checks do not assert the canonical exact-location query pin/role plus neighboring line exclusion. No complete canonical deprecation step is associated.

### e2e/tests/diagram-code-example.spec.ts

One scenario (6–52), using docs/examples/api-code-slide.json, asserts exact source indentation, two highlights, escaped script text/no script elements, loaded code font/width and Item fragment targeting. The catalog has no matching code-example case; this is not the SVG/HTML/raster media matrix or invalid-publication scenario. No complete canonical step is associated.

### e2e/tests/diagram-notes.spec.ts

Three scenarios (28–225, 227–273, 275–383) assert Markdown note controls and formatting, hover/focus/tap/Escape, pointer and Tab reachability, non-overlap, Item drawer notes, nested-group notes, compact surprise badges and reduced-motion controls. Notes/callouts are authored explanation, not saved review annotations. Opening a code drawer does not establish a complete canonical source pin, independent Story/Code drawer exclusivity, or presentation transition. No complete canonical step is associated.

### e2e/tests/diagram-reveal.spec.ts

Two scenarios (50–95, 97–117) assert initial/replayed fade animations, ordinary slides without animation, finished landmark target, and immediate complete reduced-motion display. No canonical case describes reveal playback; reduced motion alone is not the responsive bounded source-reading case. No complete canonical step is associated.

### e2e/tests/diagram-tracing.spec.ts

Four runtime scenarios: tracing (26–73), annotation reachability for ab and b (75–124), and repeated imports (126–158). They assert incident-edge highlighting/muting, visible columns, Escape/pan cleanup, no annotation fetch for plain tracing, nearby stable actions, and instance-path/cross-frame tracing. Imported ERD pins and a cross-frame path are setup; this does not assert the canonical optional-many/one marker matrix, unknown cardinality, exact focus/history/reload, or definition actions. No complete canonical technical-design step is associated.

### e2e/tests/implementation-deck.spec.ts

One shared scenario (6–216) implements four canonical cases and ten distinct steps below. Setup (12–37) authors two decks, independent code-only/story-only Items and two links to one story. It also asserts no review controls (137–140), touch story navigation (197–215), compact section rows and scoped hidden-surface arrows (188–195). Those extra assertions have no complete additional canonical step here. Deck headers open objectives (52–55), preserving the implementation-opening disagreement.

### e2e/tests/merged-reviews.spec.ts

One scenario (31–96) uses explicitly recorded merged metadata (19–28), not detected merge proof. It asserts merged filtering/order, hidden summaries, sidebar counts and lazy row details. No canonical case describes this directory behavior; read-only merged controls are tested separately in pull-request-review, without a matching canonical step.

### e2e/tests/pull-request-review.spec.ts

Fifteen scenarios are enumerated below. Four supply the supported mappings; the remaining behavior is retained as unassociated or partial, without upgrading it to canonical proof.

| Scenario lines | Assertion scope and association |
| --- | --- |
| 52–102 | Full Code Diff workspace, mobile tree and return to same slide; no canonical bounded-source request or presentation step. |
| 104–174 | Maps decision-ui approve/changes and decision-current current/isolation. Item comment/reply lacks saved target/reload and resolve/count assertions; out_of_date lacks precise file/range reason. |
| 180–215 | SPA entry and one decision POST per click after revisit; extra approval assertion, no complete additional canonical step. |
| 217–263 | One active slide, hash/reload, keyboard, Item deep link and narrow screen; not the canonical two-deck boundary/Previous-anchor contract. |
| 265–313 | Unsaved composer placement/viewport/draft retention; does not save the canonical rectangle or sticky position history. |
| 315–431 | Maps rectangle draw/resize and annotation resize-window. Includes replies, movement/color undo/redo, reload and delete; no freehand, source-byte comparison or navigate/back isolation. |
| 433–445 | Merged annotations and forms read-only; catalog has no matching complete step. |
| 447–462 | Read-only living layers beside current review; not status observe/default-and-selected-head semantics. |
| 466–482 | Direct SVG CSP/opaque-origin and framed visual; not interactive HTML plus raster matrix. |
| 484–542 | Injected refusals preserve Item and rectangle drafts; retries save once without full GET/navigation. No real malformed-server rejection proof. |
| 544–570 | A saved decision with lost receipt recovers once; unseen source disables controls and keeps one record. No invalid decision submission is made after head changes. |
| 572–597 | Maps sticky place only; edit draft/refusal/update count is additional behavior, not normalized-location persistence. |
| 603–660 | Structured diagram publication, Items, surprise badge and diff; no canonical invalid-media/selector or exact README pin query. |
| 662–704 | Maps withdrawal approve/withdraw. Double-click deduplication and later request-change withdrawal are additional; approval → none → changes_requested is not direct replacement. |
| 706–761 | Human/AI setup and contrast/axe in both themes; assertions inspect state/readability, not AI name/agent/model with human-principal attribution. |

### e2e/tests/review-line-comments.spec.ts

Five runtime scenarios: line discussion/reply/resolve/reopen/old-side/range (30–140); stale controls in drawer and code (147–171); stale submission draft retention (173–193); lost receipt deduplication (195–219). These are exact code-line threads, not the why/node Item comment, pr-7 table/node discussion-count fixture, or ordinary whole-slide thread in the canonical definitions. They do not assert the complete ordered A/B/C/D Item-thread history. The stale checks are comment refusal, not decision refusal. No complete canonical step is associated.

### e2e/tests/slide-viewed.spec.ts

Three scenarios (12–80, 82–102, 105–126) assert manual local reading progress, separate named profiles/decks, storage-unavailable behavior, and independence from approval. No canonical case describes Viewed. Neither marking Viewed nor counting unchanged approvals establishes review decision history, author identity or general inventory no-approval-side-effects. No complete canonical step is associated.

### e2e/tests/slides-on-tokens.spec.ts

One scenario (18–101) asserts generated canvas/node colors, manual light/dark persistence, retained landmark fragment and hand-authored paper treatment. No canonical theme case exists; a single hand SVG is not the supported-media matrix. No complete canonical step is associated.

### e2e/tests/svg-measurement.spec.ts

One scenario (3–39) injects root SVG handlers/links and inspects the sanitized measurement clone while preserving hotspot geometry. It does not publish invalid media, try unavailable evidence, or exercise interactive HTML parent-access refusal. No complete canonical step is associated.

### e2e/tests/theme.spec.ts

One scenario (45–151) asserts theme init/check, reader/sidebar/slide colors and font in both schemes, overview selection, direct visual colors, immutable committed token SVG and preview panes. Unchanged bytes during theming do not implement annotation-source-immutable, whose precondition and action require annotation edits. No complete canonical step is associated.

## Unsupported related steps

These omissions are relative to this allocation, not claims that another allocated agent or a unit/integration test cannot implement them. The source allocation bounds this audit. Product history, source-layout, query/store contracts, Plan and unrelated technical-design cases were screened in the full catalog but have no assertion-level association here. Existing test flags, old code evidence and filenames were not treated as proof.

| Case | Step | Why no new E2E implementation fact was authored |
| --- | --- | --- |
| `coverage-contextual-comments-edge` | `element-context` | No same-local-ID cross-slide Item-comment isolation scenario. |
| `coverage-contextual-comments-negative` | `element-context` | No cross-slide Item-target mutation rejection with no-write assertion. |
| `coverage-delegated-ai-attribution-edge` | `human` | No distinct human/AI or two-agent seat identity comparison after reload. |
| `coverage-delegated-ai-attribution-edge` | `delegated-ai` | No distinct human/AI or two-agent seat identity comparison after reload. |
| `coverage-delegated-ai-attribution-negative` | `human` | No contradictory/incomplete provenance submission followed by no-action-written assertions. |
| `coverage-delegated-ai-attribution-negative` | `delegated-ai` | No contradictory/incomplete provenance submission followed by no-action-written assertions. |
| `coverage-responsive-review-reading-edge` | `bounded-current-reads` | No duplicate file/range request and successful empty-patch request-reuse assertion. |
| `coverage-responsive-review-reading-negative` | `bounded-current-reads` | Stale line-control refusal is not stale exact-reference plus failed duplicate-patch read/retry behavior. |
| `coverage-responsive-review-reading-positive` | `bounded-current-reads` | Narrow responsive layout and line comments do not assert bounded, source-bound code pages with independently filtered duplicate reference views. |
| `coverage-review-decision-edge` | `approve` | Approval/withdrawal state is tested, but this stricter definition additionally requires author/seat isolation and direct ordered replacement/history scenarios. |
| `coverage-review-decision-edge` | `request-changes` | Approval/withdrawal state is tested, but this stricter definition additionally requires author/seat isolation and direct ordered replacement/history scenarios. |
| `coverage-review-decision-edge` | `identifies-author` | Approval/withdrawal state is tested, but this stricter definition additionally requires author/seat isolation and direct ordered replacement/history scenarios. |
| `coverage-review-decision-edge` | `preserves-history` | Approval/withdrawal state is tested, but this stricter definition additionally requires author/seat isolation and direct ordered replacement/history scenarios. |
| `coverage-review-decision-negative` | `approve` | Lost-receipt recovery disables unseen-head controls; it does not submit the defined invalid token/context/identity requests and assert server refusal with no appended decision. |
| `coverage-review-decision-negative` | `request-changes` | Lost-receipt recovery disables unseen-head controls; it does not submit the defined invalid token/context/identity requests and assert server refusal with no appended decision. |
| `coverage-review-decision-negative` | `identifies-author` | Lost-receipt recovery disables unseen-head controls; it does not submit the defined invalid token/context/identity requests and assert server refusal with no appended decision. |
| `coverage-review-decision-negative` | `preserves-history` | Lost-receipt recovery disables unseen-head controls; it does not submit the defined invalid token/context/identity requests and assert server refusal with no appended decision. |
| `coverage-visual-annotation-edge` | `freehand` | Rectangles are ordinary interior geometry; boundary/minimal geometry, equal-local-ID isolation, distinct participants and source-byte preservation are not fully asserted. |
| `coverage-visual-annotation-edge` | `shapes` | Rectangles are ordinary interior geometry; boundary/minimal geometry, equal-local-ID isolation, distinct participants and source-byte preservation are not fully asserted. |
| `coverage-visual-annotation-edge` | `anchored` | Rectangles are ordinary interior geometry; boundary/minimal geometry, equal-local-ID isolation, distinct participants and source-byte preservation are not fully asserted. |
| `coverage-visual-annotation-edge` | `visible-author` | Rectangles are ordinary interior geometry; boundary/minimal geometry, equal-local-ID isolation, distinct participants and source-byte preservation are not fully asserted. |
| `coverage-visual-annotation-edge` | `preserves-source` | Rectangles are ordinary interior geometry; boundary/minimal geometry, equal-local-ID isolation, distinct participants and source-byte preservation are not fully asserted. |
| `coverage-visual-annotation-negative` | `freehand` | Client 400 responses are injected for draft retention, not real malformed geometry/target/provenance server validation plus source/persistence invariance. |
| `coverage-visual-annotation-negative` | `shapes` | Client 400 responses are injected for draft retention, not real malformed geometry/target/provenance server validation plus source/persistence invariance. |
| `coverage-visual-annotation-negative` | `anchored` | Client 400 responses are injected for draft retention, not real malformed geometry/target/provenance server validation plus source/persistence invariance. |
| `coverage-visual-annotation-negative` | `visible-author` | Client 400 responses are injected for draft retention, not real malformed geometry/target/provenance server validation plus source/persistence invariance. |
| `coverage-visual-annotation-negative` | `preserves-source` | Client 400 responses are injected for draft retention, not real malformed geometry/target/provenance server validation plus source/persistence invariance. |
| `coverage-visual-technical-explanation-edge` | `media` | Opaque SVG origin is tested; the HTML/direct/frame/media matrix and exact range move-then-byte-edit currency scenario are absent. |
| `coverage-visual-technical-explanation-edge` | `evidence` | Opaque SVG origin is tested; the HTML/direct/frame/media matrix and exact range move-then-byte-edit currency scenario are absent. |
| `coverage-visual-technical-explanation-negative` | `media` | Sanitizing an injected SVG measurement clone does not test invalid publication, escaping bundle paths, missing visual selectors or unavailable source locations. |
| `coverage-visual-technical-explanation-negative` | `evidence` | Sanitizing an injected SVG measurement clone does not test invalid publication, escaping bundle paths, missing visual selectors or unavailable source locations. |
| `inventory-technical-cardinality` | `render` | Tracing uses a zero-or-many edge, but never asserts both detail/overview markers, pinned focused multiplicities, or unknown destination cardinality. |
| `inventory-technical-cardinality` | `focus` | Tracing uses a zero-or-many edge, but never asserts both detail/overview markers, pinned focused multiplicities, or unknown destination cardinality. |
| `inventory-technical-cardinality` | `unknown` | Tracing uses a zero-or-many edge, but never asserts both detail/overview markers, pinned focused multiplicities, or unknown destination cardinality. |
| `inventory-whiteboard-instance-focus` | `instances` | Repeated-import tracing uses explicit instance paths, but does not test a-first/z-copy/history/reload retained DOM or revision-preserving historical section focus. |
| `inventory-whiteboard-instance-focus` | `section` | Repeated-import tracing uses explicit instance paths, but does not test a-first/z-copy/history/reload retained DOM or revision-preserving historical section focus. |
| `review-annotation-anchor` | `navigate` | The rectangle scenario checks desktop-to-390px scaling but never navigates to theme/back and reloads the saved original relative position. |
| `review-annotation-participant-author` | `author` | No allocated annotation scenario commits A feedback and opens it as distinct participant B while checking A identity. |
| `review-annotation-participant-author` | `reader` | No allocated annotation scenario commits A feedback and opens it as distinct participant B while checking A identity. |
| `review-annotation-source-immutable` | `annotate` | No scenario creates the complete freehand/rectangle/sticky annotation set and compares source hash/bytes before and after edits. Theme byte preservation is a different action. |
| `review-annotation-source-immutable` | `compare` | No scenario creates the complete freehand/rectangle/sticky annotation set and compares source hash/bytes before and after edits. Theme byte preservation is a different action. |
| `review-bounded-deck-navigation` | `previous-anchor` | Implementation scenario never returns to the second Request flow slide and chooses Previous while asserting disabled Previous plus each transition URL anchor. Section variants lack the canonical deck-boundary assertions. |
| `review-decision-author` | `other` | Default human fixture/record.kind checks do not create distinct committed Other and Dev seats, withdraw only Dev, and inspect surviving Other attribution. |
| `review-decision-author` | `visible` | Default human fixture/record.kind checks do not create distinct committed Other and Dev seats, withdraw only Dev, and inspect surviving Other attribution. |
| `review-decision-code-stale` | `change-code` | The browser asserts out_of_date and isolates the other slide, but never asserts a diagnostic naming the exact changed file and range. |
| `review-decision-replacement-history` | `replace` | UI scenarios use different slides or an intervening withdrawal, not direct same-seat approval → changes-requested replacement with ordered history; the seven-event retention fixture is absent. |
| `review-decision-replacement-history` | `history` | UI scenarios use different slides or an intervening withdrawal, not direct same-seat approval → changes-requested replacement with ordered history; the seven-event retention fixture is absent. |
| `review-decision-replacement-history` | `retention-fixture` | UI scenarios use different slides or an intervening withdrawal, not direct same-seat approval → changes-requested replacement with ordered history; the seven-event retention fixture is absent. |
| `review-decision-slide-stale` | `change-slide` | No allocated scenario edits a visual after recording a decision and asserts the slide-changed reason. |
| `review-decision-unreadable` | `missing-commit` | No allocated scenario removes the decision commit or makes the followed head unreadable and asserts unknown currency and its precise diagnostic. |
| `review-decision-unreadable` | `missing-head` | No allocated scenario removes the decision commit or makes the followed head unreadable and asserts unknown currency and its precise diagnostic. |
| `review-delegated-provenance` | `record` | Decision-pill setup records an AI action and commits as the human, but assertions never inspect saved AI name/agent/model together with visible human-principal provenance. |
| `review-delegated-provenance` | `inspect` | Decision-pill setup records an AI action and commits as the human, but assertions never inspect saved AI name/agent/model together with visible human-principal provenance. |
| `review-deprecation-reason` | `reason` | Reasons are displayed, but literal script escaping and an explicitly selected independent replacement are not exercised. |
| `review-deprecation-reason` | `replacement` | Reasons are displayed, but literal script escaping and an explicitly selected independent replacement are not exercised. |
| `review-deprecation-withdrawal` | `withdraw` | Withdrawn state/reason and active-list exclusion are asserted, but original assertion/state is not committed first, Git history is not read, and immutable assertion content is not compared. |
| `review-deprecation-withdrawal` | `immutable` | Withdrawn state/reason and active-list exclusion are asserted, but original assertion/state is not committed first, Git history is not read, and immutable assertion content is not compared. |
| `review-exact-deprecation` | `scope` | UI distinguishes related from deprecated code but never asserts the exact-location query commit pin and both roles together. |
| `review-exact-deprecation` | `neighbor` | No adjacent supported line query proves scope was not widened. |
| `review-freehand` | `draw` | Allocated annotation scenarios draw rectangles and sticky notes; no curved multi-point freehand save/reload assertions exist. |
| `review-freehand` | `reload` | Allocated annotation scenarios draw rectangles and sticky notes; no curved multi-point freehand save/reload assertions exist. |
| `review-human-provenance` | `report` | A default human decision or approval pill does not assert the committed Other identity in report and visible action. |
| `review-human-provenance` | `display` | A default human decision or approval pill does not assert the committed Other identity in report and visible action. |
| `review-implementation-opening` | `open` | Existing header assertions require an Overview/essay, whereas the unchanged canonical step requires first ordered slide A. Intent clarification remains pending; thumbnail clicks are not section opening. |
| `review-item-comment` | `comment` | The critical scenario saves Item discussion, but neither reloads it nor asserts persisted canonical why/node target. Line comments have code_line anchors, not that Item-comment assertion. |
| `review-item-exact-code-pin` | `cover` | Exact refs are fixture inputs, but no allocated scenario asserts whole-slide rejection plus the canonical committed README.md line-1 evidence query. |
| `review-item-exact-code-pin` | `read` | Exact refs are fixture inputs, but no allocated scenario asserts whole-slide rejection plus the canonical committed README.md line-1 evidence query. |
| `review-item-only-intent` | `reject` | Exact Item relations are fixture setup. No allocated scenario checks broad deck/slide rejection, no write, and the same-target explains/addresses acceptance matrix. |
| `review-item-only-intent` | `accept` | Exact Item relations are fixture setup. No allocated scenario checks broad deck/slide rejection, no write, and the same-target explains/addresses acceptance matrix. |
| `review-item-only-intent` | `same-target-matrix` | Exact Item relations are fixture setup. No allocated scenario checks broad deck/slide rejection, no write, and the same-target explains/addresses acceptance matrix. |
| `review-presentation` | `enter` | Front/Back/Essay and presentation-control visibility checks never enter/exit presentation on the second implementation slide and assert hidden chrome/hotspots plus retained position. |
| `review-presentation` | `exit` | Front/Back/Essay and presentation-control visibility checks never enter/exit presentation on the second implementation slide and assert hidden chrome/hotspots plus retained position. |
| `review-raster-html-sandbox` | `raster` | SVG opaque-origin serving is asserted, but the separate PNG/JPEG/WebP matrix and interactive HTML DOM/parent-access scenario are absent. |
| `review-raster-html-sandbox` | `sandbox` | SVG opaque-origin serving is asserted, but the separate PNG/JPEG/WebP matrix and interactive HTML DOM/parent-access scenario are absent. |
| `review-slide-comment` | `comment` | No allocated scenario submits and reloads an ordinary whole-slide comment with cross-slide isolation. Drawing/sticky annotations have a different action/anchor contract. |
| `review-slide-comment` | `reload` | No allocated scenario submits and reloads an ordinary whole-slide comment with cross-slide isolation. Drawing/sticky annotations have a different action/anchor contract. |
| `review-sticky-text-location` | `location` | Original note is placed at 40%/40%, but its normalized position is not checked across reload and viewport resize. |
| `review-story-code-controls` | `exclusive` | The two drawers open and show corresponding content, but no assertion excludes unrelated intent/code content from each drawer. |
| `review-story-details-stale-invalid` | `stale` | Implementation links are current; no allocated scenario revises an Item-linked story and inspects stale rationale, or loads a supported malformed missing-endpoint fixture. |
| `review-story-details-stale-invalid` | `drawer` | Implementation links are current; no allocated scenario revises an Item-linked story and inspects stale rationale, or loads a supported malformed missing-endpoint fixture. |
| `review-story-details-stale-invalid` | `invalid-drawer` | Implementation links are current; no allocated scenario revises an Item-linked story and inspects stale rationale, or loads a supported malformed missing-endpoint fixture. |
| `review-story-summary-preview` | `blur` | Focus is removed only after a drawer is opened/closed; no assertion checks every Item preview clears after a pure blur without opening a drawer. |
| `review-story-summary-scope` | `summary` | Two exact links are deduplicated, but no legacy deck/slide plus superseded/unrelated relation fixture is authored; no Needs element assignment or legacy-only zero-count assertions occur. |
| `review-story-summary-scope` | `legacy-only` | Two exact links are deduplicated, but no legacy deck/slide plus superseded/unrelated relation fixture is authored; no Needs element assignment or legacy-only zero-count assertions occur. |
| `review-svg-html-authoring` | `svg` | These specs publish valid SVG diagrams, but not the canonical default change-overview SVG plus interactive-comparison HTML/decision-element deck validation scenario. |
| `review-svg-html-authoring` | `html` | These specs publish valid SVG diagrams, but not the canonical default change-overview SVG plus interactive-comparison HTML/decision-element deck validation scenario. |
| `review-thread-reopen-history` | `resolved` | Line-thread reopening asserts state, but not the complete A/B/C/D ordered Item-thread history and slide open-thread count in the canonical scenario. |
| `review-thread-reopen-history` | `reopen` | Line-thread reopening asserts state, but not the complete A/B/C/D ordered Item-thread history and slide open-thread count in the canonical scenario. |
| `review-thread-reopen-history` | `history` | Line-thread reopening asserts state, but not the complete A/B/C/D ordered Item-thread history and slide open-thread count in the canonical scenario. |
| `review-thread-reply-resolve` | `root` | The critical Item reply is not resolved or checked for exact thread target/report counts. review-line-comments resolves code-line threads, not the canonical pr-7 table/node Item fixture. |
| `review-thread-reply-resolve` | `reply` | The critical Item reply is not resolved or checked for exact thread target/report counts. review-line-comments resolves code-line threads, not the canonical pr-7 table/node Item fixture. |
| `review-thread-reply-resolve` | `context` | The critical Item reply is not resolved or checked for exact thread target/report counts. review-line-comments resolves code-line threads, not the canonical pr-7 table/node Item fixture. |

## Evidence and handoff

New files are under their existing case packages at `evidence/e2e-review-*.json`. The ignored `.devswarm-temp/e2e-audit-review.json` contains all exact scenario-body pins, current case digests, supported steps, existing product pins and bounded omissions for the parent’s single Chromium bank. No bank files are created here. Old assertions, source pins and staleness are preserved.

The model checks completed as follows. This audit records no pass/fail result for any automated scenario. No reader server was launched; the public Quality projection is the inspected read model for these nonvisual evidence additions.

- `validate --json change.saga`: exit 0, `valid=true`; 269 warnings before and after, with identical warning sets and no added issues.
- Public `query quality`: all 234 cases returned; all 17 new facts resolve `current=true` with no stale reasons. Every canonical content digest, definition, lifecycle, verifies projection and prior evidence fact matches the pre-authoring projection.
- Independent structural checks verified unique evidence IDs, schema-required fields, stable step membership, exact Git commit/path/range SHA-256 bytes, containing-file selector regexes and verbatim carried-forward product pins.
- `status --json change.saga`: exit 0. Its global queue still reports existing stale documentation, including 24 stale source references; these unrelated pins were preserved.
- `check --covers quality --json change.saga`: exit 3, 252 of 294 criteria definition-covered and 42 definition omissions. This is a documentation gap report, not an automated execution result or an E2E coverage claim. The parent must integrate explicit bank entries before assessing bank-scoped E2E coverage.
- `git diff --cached --check`: no whitespace errors. Only 17 new evidence files and this audit are staged; no existing Saga record or application/test source is edited.
