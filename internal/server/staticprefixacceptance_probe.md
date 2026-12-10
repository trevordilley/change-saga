# Combined native prefix acceptance

`TestStaticPrefixAcceptanceExport` creates a bounded committed fixture through
`savedHistoryFixture`, `documentTheFixture`, `testfixture.WriteInventoryFixture`,
the ordinary Plan/technical/prototype writers and `coderesolve.Author`. It calls
real `ExportStatic` twice, with `/repo/` and `/org/repo/`, and calls
`VerifyStaticExport` before and after deleting the original repository. It does
not assemble a replacement renderer, alter captured native bytes or serve an
application endpoint.

The fixture has one saved review with decisions, resolved/outdated line-thread
history and annotations, a 433-row source file, pinned narrative/Task code,
Plan essay/task board/held checkpoint/model/unverified assumptions/walkthrough,
the realistic technical inventory's component/System/entity/ERD/overlay pins,
an ERD source imported into a whiteboard, an HTML slide and a themed SVG slide,
and an HTML prototype with nested CSS, SVG and HTML. Its prototype link carries
`?tag=one&tag=two#saved`. It does not repeat the 205-file export. The native
200-row diff and coverage-file limits force independent continuation windows.
Original history, readonly feedback/line-thread and Task-pin responses are
captured through accepted selected producer APIs before source removal; each
publication must preserve their exact body digests, media type, status and headers.
`native-facts.json` records the actual detected review state and resolved source
and review ranges; the fixture does not relabel a review as open or merged.

The probe starts a temporary loopback GET-only file host for each deployment.
It selects files using only the pathname and ordinary `index.html` lookup, sends
only a content type plus normal HTTP framing, and installs no rewrite rules.
Only completed artifact directories are exposed. Installed Chrome runs native
controls and existing listeners. Every HTTP request/status, browser request,
page error, request failure, passed check and failure phase is written into
`prefix-browser-evidence.json`. Browser scope is installed Chromium, not an
all-browser or actual Pages claim. The implicit `/favicon.ico` request is
recorded separately from required artifact reads.

Run with the existing installed Playwright package and Chrome. Set
`STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE` to its absolute `package.json` path,
optionally `STATIC_DOCUMENT_CHROME` to the installed Chrome executable, and
`STATIC_PREFIX_ACCEPTANCE_OUTPUT` to a new directory outside Git. Invoke a
bounded queued command, appending this agent's own supplied context before
`--`:

```sh
hivecontrol exec oneshot 12m --agent-context YOUR_OWN_CONTEXT -- \
  env GOTOOLCHAIN=go1.26.6 GOMEMLIMIT=512MiB \
  STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE=/absolute/playwright/package.json \
  STATIC_PREFIX_ACCEPTANCE_OUTPUT=/tmp/new-prefix-acceptance \
  go test ./internal/server -p=1 -parallel=2 -count=1 \
  -run '^TestStaticPrefixAcceptanceExport$' -timeout 11m -v
```

The output must be new because export never replaces an existing publication.
After a probe-only assertion change, rerun the Node probe against the retained
`deployments.json` through the same bounded shared queue instead of exporting
again. Both source roots have already been removed, so this also preserves the
source-free boundary. `TestStaticPrefixAcceptanceNativeFacts` independently
checks the fixture's authored policy and native page availability without a
browser or another export. Existing focused producer/native checks cover
selected Plan, technical import, pinned code, saved history/readonly policy,
partial shells/assets and CLI help, with normal and race execution.

## Current result

Passed on production checkpoint `108332d06316ae5e34a1423d11e0b6e489a42187`
with the final probe in this change. The fresh combined test passed in 130.858s
using Go 1.26.6 and installed Chrome 159.0.8154.58. Both `/repo/` and
`/org/repo/` passed 21 browser checks each, with 1,078 application requests per
deployment and no HTTP failures, page errors or failed browser requests.
Implicit favicon requests are recorded separately. Both standalone closure
reports are complete: 490 artifacts, 570 native reads and 7,780 parsed reads,
with no closure issues. The first export prepared 619 results; the second
prepared 26 and reused 593 from the same original-owner cache.

The probe exercises native Plan controls, directory filtering and reload,
independent code/coverage continuations, the native 400-row Item limit and its
35-row omission disclosure, saved discussion, history and linked-code drawers,
technical documentation/Used by and saved revision links, shell navigation and
back/forward, OS and explicit SVG schemes, opaque HTML slides, passive SVG,
and the nested prototype link with repeated query values and an anchor.
All four original/selected roots were removed before browser execution;
standalone verification also passed after removal. Original native response
receipts are checked through the prepared transport for both publications.

Evidence is `/tmp/static-saga-prefix-root-final-v5-20261209/`, including
`prefix-browser-evidence.json`, both export reports, removed source roots,
original native receipts and prototype screenshots. The complete log is
`/tmp/static-saga-prefix-root-final-v5.log`. Earlier failed runs remain as
diagnostic evidence; this final pass uses fresh exports with all production
corrections together. These machine-local paths are review evidence, not
checked-in generated output. Focused normal/race native and packaging checks
were run for the individual production corrections; this combined browser
test is not a whole-server race suite or an actual hosted Pages deployment.

The hosting example in `docs/static-publication.md` remains documentation only.
No generated bundle, workflow, cloud deployment or human checkpoint is added
by this acceptance work.
