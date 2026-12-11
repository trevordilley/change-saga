# Reusable Saga views {#static-saga-views}

Prepare Saga UI fragments once, reuse them locally, export them as a complete static website and share ready fragments with teammates. These are capabilities of **one fragment-caching feature**, using the existing native renderer and one preparation pipeline.

The initial local narrative cache, warming and cleanup are implemented. Native progressive bucket publication now has scoped browser verification; complete static export and all-Saga progressive convergence remain unverified. The [full Plan](/plans/static-saga-views) contains 42 visible peer Tasks, a detailed [walkthrough](/plans/static-saga-views/walkthrough), the native [Data Model whiteboard](/plans/static-saga-views/data-model) and the human’s [Assumptions & Expectations](/plans/static-saga-views/assumptions). Each Task is scoped for one engineer coding without AI in two days or less. The user explicitly passed local-ready after reviewing the local build and prepared HTML. Publication-ready remains person-owned and unpassed; the assumptions and expectations remain unverified.

## Three user stories {#user-outcomes}

1. **[Load the Saga UI from local static assets](/requirements/reopen-prepared-saga).** Reopen compatible prepared views without repeating their projection/rendering. Local use requires no shared service.
2. **[Export a commit as a static Saga website](/requirements/share-prepared-saga-views).** Explicitly prepare the complete selected view and package it for GitHub Pages or another static host. That same preparation leaves the normal local cache warm.
3. **[Use and populate shared views while working locally](/requirements/reuse-and-populate-shared-views).** Consume matching fragments prepared by teammates and contribute committed output through a configured shared location.

These remain three proposed stories in this feature. Their identities, criteria and human citations are retained.

## One pipeline, three delivery stages {#delivery-order}

The earlier Plan sequenced **local fragment caching**, **full static exports**, and **incremental shared synchronization**. Current user direction prioritizes progressive bucket publication independently of full export; the [incremental preparation Plan](/plans/incremental-fragment-preparation) adds retained lazy discovery and shared reuse without rewriting the earlier checkpoints. The full Work Plan has seven local Tasks, twenty-eight native-surface/export Tasks and seven shared-sync Tasks. Every Task is an ordinary visible peer, with explicit prerequisites and code-referenced implementation instructions.

The first human checkpoint follows the useful local narrative pipeline. The second follows complete export plus shared reuse/sync. There is no additional checkpoint between export and shared sync. Generated cache/export artifacts stay outside authored Saga and Git history.

## Snapshot context, fragment inputs and output bytes {#two-addresses}

A **captured context** identifies the selected Saga/source commits, comparison, repository/Saga identity and compatible renderer/format. A **fragment input fingerprint** identifies the actual values needed to render one representation and can be computed before rendering. An **output digest** identifies the resulting bytes afterward.

A new commit selects a new context without necessarily changing every input fingerprint. If one explanation changes, rerender that explanation and reuse unaffected prepared work. Identical final byte hashes alone prove storage deduplication, not avoided rendering. Absolute temporary checkout paths do not become portable identity; the original owning Saga still selects the normal local cache.

Working files are local observations. Captured input keys may reuse identical shared descriptors, but those files are never advertised or uploaded as an exact clean commit. Only the immutable committed caller publishes committed context/surface associations.

## Runtime preparation and complete export {#incremental-generation}

**Normal operation** serves a matching local hit immediately. On a miss, it may consult a configured shared descriptor before generating. A miss renders once, writes the response and then attempts a non-blocking handoff of owned bytes for persistence and optional upload. Individual fragments become ready without a complete website first.

**Explicit export** captures a selected commit, asks the same cache-backed producer for the complete registered surface set, waits for required object writes and packages the result. A cold export fills the normal cache; a warm export reuses it. No viewing server or sync job is required. GitHub Pages receives that full deployment artifact, rather than accepting individual runtime object writes.

## Earlier baseline and preparation foundations {#current-foundations}

Before the preparation implementation, the starting source retained parsed records and some deck presentation in `sagaFiles`, persisted derived comparison/coverage generations outside the Saga and served shell assets by hash. Its warmer rendered three routes serially and discarded response HTML to populate useful data caches. This is historical context for the earlier Plan, not the current progressive scheduler or a measured speedup. The current cache/traversal boundaries and measurements are recorded in the [incremental preparation design](/technical/pages/incremental-preparation#current-preparation).

Some current lazy endpoints deliberately carry live state and use `no-store`. The Plan extracts explicit reusable read-only representations while preserving live response contracts and keeping mutation controls outside immutable content. Exact current code and tests are pinned on the Tasks. Focused content-capture, browser-wrapper/htmx and Go deadline experiments support the chosen mechanisms; their results and limits are recorded in the Plan, not as feature-delivery evidence.

## First stretch: local fragments {#first-work-plan}

The seven local Tasks separate the address format, owned narrative inputs, external storage, native rendering, response integration, warming and cleanup. The initial eligible surface is ordinary non-slide Markdown/plain-text narrative content. Store and capture can proceed independently after their common contract; demand integration joins them with rendering, then warming and retention complete the first delivery.

This first checkpoint establishes the local process, not full read-only UI parity. The later export stretch extends preparation to the other native reading families.

## The chosen implementation sequence {#implementation-sequence}

### Capture compatible inputs {#snapshot-contract}

Use typed producer requests and representations. Capture relevant bytes/metadata before fingerprinting and render those same owned values. File sizes, timestamps and a HEAD read are not proofs of byte equality. Committed preparation retains the original Git context for bounded history, moved Saga paths, exact source pins and companion mappings while reading the selected file trees.

### Prepare the complete reading surface {#fragment-boundaries}

The finite catalog covers native pages, directories, stories/criteria, quality descriptions, essays, Plans/Tasks, decks, whiteboards and their inspectors, existing prototype viewers, anchors, saved review facts, history and exact code/diff windows. Producers declare lazy dependencies and every required continuation. Full pages, HX/async bodies, drawers, JSON and assets have distinct representation keys. Complete directory data preserves free-text filtering without pre-rendering infinitely many query URLs.

### Respond before optional storage {#async-write}

Application response Write/Flush precedes best-effort persistence handoff. Disk latency, upload and a full queue never hold that response; a saturated queue can skip the optional write. This does not claim browser-paint acknowledgement. Export has different completion ownership: it must finish its required writes before declaring the bundle complete, using the same renderer, input keys and store.

### Reuse and warm locally {#local-cache}

Requests take their direct preparation path rather than queuing behind speculative warming. The first narrative warmer is a bounded pass through that same producer. Explicit export prepares independent ready surfaces with a small Go worker pool capped at min(GOMAXPROCS, 4), without an application-wide priority scheduler.

Retain current/recent local contexts, initially three as a proposed implementation default, and reclaim unreferenced descriptors/objects. Owned response bytes stay coherent if local copies are evicted. Retaining a fixed number of contexts bounds history, not the bytes of one large current Saga. Measure real cost before assessing the human’s practical-storage/performance premise; no numerical SLA is invented.

### Share ready work {#shared-sync}

The implemented uploader uses AWS S3 through the Go SDK’s standard credential chain, with an independently configured public HTTPS read base. Read-only and upload-only configurations are independently useful; absent configuration preserves local operation. No account, bucket, CDN or credential access is provisioned by this Plan.

A matching local hit makes no network request. On a miss, a known current input key can directly retrieve its shared descriptor, even without a new commit’s context entry. Committed entries additionally support discovery/prefetch. The proposed configurable total foreground lookup budget is 250 ms, not a human-agreed latency target. A miss or unavailable source falls back using the same captured inputs.

After local persistence, publish output/dependency objects, then their descriptor, then the committed context entry. Conditional immutable S3 writes make identical retries safe. A configured running server watches the selected refs and prepares/publishes committed views without page visits; it stops with the server and reconciles after restart. No daemon, Git hook, automatic Git fetch, all-branches warmer, distributed render lock or durable delivery broker is required. Runtime sync does not create or wait for a complete export manifest.

### Host the complete artifact {#static-hosting}

Emit concrete directory entrypoints and a static request index so direct links, query state, lazy drawers and back/forward work beneath a Pages project prefix. Keep native Go templates and browser controls; add bounded request adaptation for fetch and htmx instead of another UI framework. Pages can deploy a full Actions artifact without generated-file commits. Older published snapshots survive later deployments only when retained deliberately.

Interactive authored documents use a trusted same-URL wrapper. Top-level entry creates an opaque sandbox; an already opaque child installs encoded authored bytes without changing its real path/query/hash. Copy passive relative resources normally and apply targeted font/SVG handling. This preserves the existing boundary without custom host headers, a general runtime URL rewriter or a service-worker dependency. Current native network/CORS restrictions and external-prototype link-out behavior remain explicit; unmerged whiteboard prototype-node work is not a dependency of this Plan.

### Demonstrate the outcomes {#verification}

Use render counters, restart and one-fragment-change fixtures, bounded worker/cancellation checks and measured cache bytes. Serve the complete bundle through a plain static host with no Saga backend or visitor checkout, test nested prefixes, exact source, all registered continuations and native interactions. Then use two independent readers to demonstrate shared hits, coherent concurrent publication and idle commit/restart synchronization. Export must also prove it warms matching normal local reading.

These are implementation acceptance instructions. The local narrative slice has passed its human checkpoint with focused and race checks plus bounded restart/cleanup demonstrations. Complete static export and all-Saga progressive publication have not passed their acceptance checks. Progressive shared publication has scoped native-route, immutable bucket-origin and browser verification, with other families still pending. Detailed historical checks remain on the earlier Tasks; current limits and next work are recorded in the incremental preparation Plan. No general performance benchmark is claimed.

## Two human delivery checkpoints {#delivery-checkpoints}

1. **Local-ready:** demonstrate the explicit narrative slice, restart/input-key reuse, response-before-persistence, warming, coherent owned bytes and local retention.
2. **Publication-ready:** demonstrate complete standalone static reading, exact prepared source, export warming the normal cache and working shared transfer/watch/recovery between independent readers.

A manager agent maintains the Plan, assigns visible peer Tasks, reviews actual commits and evaluates progress against the intended outcomes. Workers report changes, checks and limits. The manager does not fabricate assumptions or pass the human gates. A done Task is a report, not proof that an outcome is met.

## Design choices and remaining outcome checks {#open-decisions}

The producer boundary, source capture, request mapping, same-URL wrapper and first upload API now have concrete implementation choices and scoped Tasks. The user’s five Initial Assumptions and eight Expectations remain unverified. Real full-utility, cost and cross-machine checks belong to implementation acceptance; if a premise fails, revisit its affected Tasks and architecture instead of silently weakening it or creating a research Task inside this Plan.

## Scope and authority {#scope-boundary}

The first hosted path uses intentionally public artifacts and public/open-source repositories. Prepared source/diff objects keep normal published reading independent of live GitHub API requests. Private-repository viewer authentication, private hosting access, live commenting/approvals and remote mutations remain separate work. Local private-checkout reading remains local unless an operator configures publication.

Hosting references: [GitHub Pages](https://docs.github.com/en/pages/getting-started-with-github-pages/what-is-github-pages), [Pages artifact workflows](https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages), [S3 static content](https://docs.aws.amazon.com/AmazonS3/latest/userguide/WebsiteHosting.html). These establish host capabilities, not a deployed Change Saga site.


## Current progressive preparation direction {#incremental-preparation-direction}

The shared fragment cache and native publication machinery now exist, with scoped browser-verified feature/story/slide reading and explicit pending recovery. That is not complete Saga publication. Expensive acquisition and callback-local discovery can still repeat across bounded passes. The [technical design](/technical/pages/incremental-preparation) distinguishes those measured limits from the proposed retained dependency frontier. Prepare and share useful fragments progressively, retain discovered work, and reuse compatible knowledge across commits and coworkers. Do not calculate the entire tree or require a complete GitHub Pages export before a bucket view becomes useful.
