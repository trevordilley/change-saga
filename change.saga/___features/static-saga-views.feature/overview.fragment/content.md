# Statically rendered Saga views {#static-saga-views}

Developers can reuse already rendered Saga views from local disk, share those same artifacts, and publish a read-only snapshot that other people explore using only static HTTP hosting. Local disk reuse is independently useful: no bucket, account, remote source or hosted service is required.

This is a **proposed Roadmap capability**. The stories below are drafts from the user's direction, not accepted lifecycle decisions or claims of implementation. The detailed sequence is a design proposal; concrete implementation Tasks follow story review, completed boundary experiments and human Assumptions/Expectations input. There is no new review verdict, recorded execution or deployment in this feature.

## The three user outcomes {#user-outcomes}

1. **[Load the Saga UI from local static assets](/requirements/reopen-prepared-saga).** As a developer, I can load the Change Saga UI from locally stored static assets so I can reopen its views without repeatedly preparing and rendering them. This works locally with no shared service or upload destination.
2. **[Publish a commit as a static Saga website](/requirements/share-prepared-saga-views).** As a developer, I can publish the Change Saga at a selected repository commit as a static website at a configured location so other people can explore it without installing the CLI or running a Change Saga server.

3. **[Use and populate shared static views while working locally](/requirements/reuse-and-populate-shared-views).** As a developer, I can reuse Saga views from my configured CDN or static host while working locally and contribute prepared views for new commits so other readers can reuse the same work.

All three drafts use the existing Developer persona. The user initially narrowed the feature to local reuse and static publication, then explicitly added CDN-first reuse and commit-driven shared population as a third outcome. Hashing, manifest lookup, disk placement, asynchronous preparation, transfer/retry, exact source inspection and hosting adapters remain technical requirements and implementation work. Their design remains below.

The local-static-assets story extends the existing responsive-review-reading outcome across process restarts; it does not rewrite or move that existing story. GitHub Pages and S3/CloudFront are deployment examples of the static-publication story, not separate product capabilities. The existing self-hostable-server proposal remains separate; its own-cloud server and authentication boundary are not claimed as implemented by static publication.

## Two addresses, one reusable format {#two-addresses}

A reader knows the repository, Saga path, selected commit and viewing context before it knows any generated HTML. A predictable snapshot lookup locates a manifest. The manifest names the immutable objects needed for pages, lazy fragments, diagrams, assets and prepared evidence.

Illustrative layout, not existing commands or a finalized public format:

```text
snapshots/<snapshot-key>/manifest.json
objects/sha256/<fragment-digest>.html
objects/sha256/<asset-digest>.svg
objects/sha256/<data-digest>.json
```

The snapshot key includes canonical Saga/source identities, full commits, the selected comparison and the artifact/renderer format. A plain document view and two different review comparisons must not accidentally select the same manifest. An optional human-friendly branch/latest pointer is a moving lookup convenience; the selected manifest still names exact captured inputs.

Object hashes describe output bytes. Two snapshots can reference the same object when those bytes are identical. This does not by itself make every report reusable across code changes: preparation dependencies must include all selected source, comparison and rendering inputs. A renderer upgrade can change output for the same Saga commit.

Local working edits need a distinct captured content fingerprint. They must not claim to be a clean Git commit. Local working-view reuse is in scope; whether dirty or untracked content can be shared needs an explicit publication policy before implementation Tasks are finalized.

## What exists now {#current-foundations}

The inspected starting point is main commit `3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5`, not the separate in-progress Clojure port.

- [`sagaFiles`](https://github.com/trevordilley/change-saga/blob/3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5/internal/server/sagafiles.go#L16-L105) lazily retains parsed content, inventories and presentation in memory while a local fingerprint matches. Embedded deck HTML already has a shared presentation cache.
- [`buildSnapshot`](https://github.com/trevordilley/change-saga/blob/3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5/internal/server/snapshot.go#L230-L269) persists expensive comparison/coverage generations. [`snapshotcache`](https://github.com/trevordilley/change-saga/blob/3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5/internal/snapshotcache/snapshotcache.go#L10-L34) publishes staged generations atomically outside every Saga. Its key currently includes local path identity, so copying that cache directory is not a portable snapshot protocol.
- [Incremental reader endpoints](https://github.com/trevordilley/change-saga/blob/3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5/internal/server/server.go#L756-L850) already render sections and narrative fragments on demand. Some carry live review state and deliberately return `no-store`; recording their raw HTTP responses is not a safe static export design.
- [`renderPage` and `decksPage`](https://github.com/trevordilley/change-saga/blob/3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5/internal/server/server.go#L1141-L1170) separate full-page and partial-page rendering. Deck responses revalidate using content/renderer identity. [Shell assets](https://github.com/trevordilley/change-saga/blob/3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5/internal/server/assets.go#L22-L108) already use hashed URLs.
- [Prototype serving](https://github.com/trevordilley/change-saga/blob/3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5/internal/server/prototype_page.go#L20-L25) relies on a sandbox boundary. [The existing offline example test](https://github.com/trevordilley/change-saga/blob/3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5/internal/cli/offline_example_test.go#L25-L100) proves a deliberately source-independent authored Saga can be read without a checkout, but it still starts the Go reader; it does not prove static hosting.

These are source-inspection findings. No fragment implementation, browser experiment, performance benchmark or hosting deployment has been executed for this draft.

## The proposed implementation sequence {#implementation-sequence}

### 1. Define the portable snapshot contract {#snapshot-contract}

Choose explicit input descriptors for a document view, a review comparison and a local working generation. Define manifest versioning, renderer compatibility, canonical surface keys, media types, object digests and relative dependencies. A route can have full-page, shell and partial representations; these cannot be conflated in one cache key. The contract must be independent of absolute checkout paths and deployment hostnames.

Define a complete supported read-surface inventory before calling a bundle complete: overview, directories, stories/criteria, terms, quality descriptions, Technical Design, decks, whiteboards, Plans/Tasks, supported prototype viewers, anchors and prepared code/diff surfaces. Optional historical snapshots and comparisons not generated must be explicitly unavailable, not promised by the word static.

### 2. Add a local content-addressed fragment store {#local-store}

Build a local store outside the authored repository with the existing user-cache convention and configurable root. Store immutable bytes by their digest and keep manifest lookup separate. Use staged writes plus rename, verify object bytes/format before reuse, bound resource use and make damaged or incomplete derived data disposable. Reuse existing durability/publication primitives rather than persisting a new content-revision graph.

A valid warm read should resolve a compatible manifest/object without running the corresponding renderer. If inputs are available, a miss can regenerate; a read-only consumer without those inputs must report the missing material. Deleting this local cache changes latency, never authored content.

### 3. Extract reusable read-only rendering {#readonly-rendering}

Reuse the current templates and native SVG renderer, while making a read-only projection explicit. Generate content-only HTML fragments and supporting assets/data; omit mutation forms, runtime tokens, shutdown controls, local paths, credentials and personalized controls. Preserve navigation and normal browser-side interactions.

Separate captured historical discussion displayed in a snapshot from live mutable comments. Static viewing does not implement GitHub login, new comments, approvals or cloud tenant permissions. Avoid a Next.js rewrite and avoid maintaining two independent visual renderers.

This is a material extraction, not a response-cache switch: today's incremental handlers can mix live review data and page variants. Existing `no-store` behavior remains appropriate until the read-only boundary is explicit.

### 4. Connect open to disk reuse and background preparation {#open-pipeline}

Open serves its shell immediately and selects one captured generation. Without shared reading configured, resolve compatible memory/disk hits first. With shared reading configured, check its exact snapshot manifest and objects before local generation; fall back to matching local bytes or generation on a miss or unavailable source. Prepare missing read surfaces without blocking unrelated ready content. Write the completed response before handing its owned bytes to background persistence. Deduplicate concurrent work for the same input/surface. Recheck the captured inputs before publishing a generation, cancel obsolete work safely and never relabel an older view as a newer one.

Warm local reuse is the first independently deliverable slice. It must work with no network configuration and across process restarts. Visible status distinguishes preparing, ready, unavailable and failed; upload status is a separate concern.

### 5. Export complete portable publications {#portable-publication}

Provide a headless path using the same projection/renderer/store contract, usable by a developer or CI. Enumerate and prepare all promised surfaces and their transitive dependencies, not only pages the author happened to visit. Include the shared shell, JS/CSS/fonts, diagrams, allowed assets, navigation/anchor maps and the selected code/diff data. Validate the graph before declaring the manifest complete.

The artifact dependency graph is proposed new derived data: a snapshot manifest references many fragment descriptors; each descriptor names an immutable object and its dependencies; multiple manifests may reference one object. Source/comparison descriptors name exact repository inputs. None of these derived objects belong in `change.saga` or its Git history.

Read-only mode must not depend on hidden API endpoints. Direct page loads, lazy drawers, browser back/forward and deep links must resolve from static URLs, including under a project subpath. The static-host test must fail any attempted Change Saga API call rather than accidentally leaving a local reader running.

### 6. Consume shared artifacts and optionally publish them {#shared-transfer}

Configure a read source independently from the upload destination, because a write endpoint and public/CDN read prefix can differ. The configured shared read source is checked before local generation: resolve the exact snapshot manifest, then retrieve and verify its named objects. A hit supplies the response without rerendering; after responding, schedule local persistence of downloaded bytes for later reuse. On a miss or unavailable source, use a compatible local fragment or render from the exact captured inputs. Remote miss, timeout, integrity failure and successful hit remain distinct outcomes. Choose a bounded lookup policy before implementation so a remote outage cannot indefinitely stall local reading; no timeout value has been agreed. Do not substitute another snapshot when a remote object is absent.

The local Change Saga server owns a background sync/watch job when shared sync is configured. On startup and changes to the selected committed repository context, reconcile the exact snapshot against the shared store, reuse verified published fragments, prepare missing views, persist locally and upload through the configured destination. This does not require visiting every route or running a manual sync command. Read the captured commit, never label dirty working files as that commit. Watch the selected repository context; this proposal does not implicitly fetch remote Git refs or render every branch.

The watcher lives with the server. Stopping the server stops its work; startup reconciles the currently selected snapshot and retries incomplete publication. It does not promise to publish every intermediate commit missed while stopped. A separate daemon, CI job or Git hook is unnecessary for this local workflow and is outside this draft.

Each teammate's server is both a consumer and a possible producer through the configured shared storage. Once one has published compatible objects, another can reuse them without rendering again. This is decentralized production, not direct peer discovery or a central rendering coordinator. Two machines can race to prepare a missing snapshot; content-addressed immutable objects and idempotent publication must make duplicate work harmless. Reuse requires the same repository, selected source/comparison context and compatible renderer, not merely a matching short commit label. Inspect shared availability before speculative work, bound concurrency and retries, and keep warming/persistence/upload off the foreground response path. Speedups remain a hypothesis to measure, not a recorded performance result.

For optional publication, queue immutable objects after local persistence, deduplicate by digest, retry idempotently and publish the completed manifest only after its required objects are present. Keep credentials in local/environment/provider configuration, outside shared artifacts. A local render, successful disk write and completed shared publication are separate status events.

The first upload protocol/provider and credential integration are still design choices. A filesystem export plus static HTTP read path is enough to exercise the portable boundary and GitHub Pages; a native S3/S3-compatible or generic authenticated HTTP upload adapter must be selected before its implementation Tasks are finalized. No infrastructure or access is created by this draft.

### 7. Prove static-host interoperability {#static-hosting}

Use one artifact format for a plain static file server, GitHub Pages and S3/CloudFront. Pages deployment can consume an Actions artifact; generated files do not need commits to a deployment branch. Keep publishing workflow definitions in Git, while the build output stays in artifact/cache storage.

Validate `/change-saga/`-style subpath hosting and direct links without server rewrite assumptions. Include the Pages publishing example and a repository entry-link pattern. A selected latest pointer may move, but exact snapshot retention must be explicit; a Pages redeployment does not automatically preserve every old snapshot forever.

Sandboxing is an open boundary to prove before Tasks are ready: Pages does not provide arbitrary per-response security headers, so the static prototype/HTML viewer must preserve isolation, including full-page/new-tab entry. In-flight whiteboard prototype nodes are separate work; this draft does not claim their branch is merged. Exercise the applicable prototype presentation supported by the eventual implementation base.

### 8. Verify local and portable behavior {#verification}

Measure the local cold/warm path with the same authored snapshot and workload, and assert that compatible warm reads do not rerun the relevant projection/render step. No latency percentage or SLA has been agreed. Test a fresh process, a cleared cache, incompatible renderer, changed code/base, corrupt object, interrupted write/upload and two clients preparing the same snapshot.

Run the finished publication on a plain static HTTP server in a process with no repository checkout or Change Saga backend. Navigate every promised surface, a direct deep link, the subpath deployment, code drawers, the saved diff and supported HTML/prototype interactions. Network inspection must distinguish allowed asset loads from accidental live APIs. Verify local caches and exports leave all authored files unchanged and preserve real review/test facts.

When multi-agent implementation is authorized, use a manager to maintain the Plan, assign visible peer Tasks, inspect workers' commits and assess completion against these stories. Workers should not each be responsible for maintaining the full Plan. No manager or agent is authorized to fabricate human assumptions, approvals or test outcomes.

## Two delivery checkpoints and demand-priority warming {#delivery-checkpoints}

The [draft implementation Plan](/plans/static-saga-views) has exactly two human checkpoints, neither passed:

1. **Local pipeline ready:** disk-backed rendered views work without a remote service, survive a reader restart, preserve generation/atomic-publication correctness, and prioritize hot fragments across their data preparation and rendering. This is the first independently useful delivery.
2. **Static publication ready:** CDN-first local reuse and server-owned background watching and team reuse work; a selected-commit snapshot is complete, can be transferred through configured locations, and is navigable on plain static hosting without a Saga backend or source checkout. GitHub Pages and object-store/CDN hosting use one artifact format.

The foreground sequence is open the shell; check the configured CDN for the exact snapshot, otherwise use matching local bytes or prepare only the requested view's required data; render and display the requested view; persist those bytes asynchronously; then optionally upload. The optional warming path can prepare other fragments as their dependencies become ready. Do not wait for unrelated data caches as a global barrier.

User requests use a read-through fragment cache: return matching bytes when present; otherwise prepare the required data and render the requested view normally, then write the response before handing owned completed bytes to an asynchronous disk writer. The request never waits for disk I/O, upload or a full persistence queue; a saturated best-effort queue may skip cache persistence. Skipping is not successful publication, and complete publication requires its own retry/completion accounting. There is no second render just to populate disk. Optional warming is separate background work and must not put queued speculative fragments in front of a requested view. Identical in-flight work can be shared, and background work remains bounded. Do not introduce an application-wide priority scheduler unless later measurements demonstrate the need. Captured generations still prevent old content from being mislabelled as current.

Current Go source already provides background snapshot/watcher goroutines, eight-way directory listing, four-worker prepared-reference warming, and reusable Git child pools sized from GOMAXPROCS. However, `warmCaches` visits its three page routes serially, and the browser's existing linked-code fetch priority is not an end-to-end backend scheduler. This draft records source inspection, not a benchmark or a claim of full multi-core utilization.

## Decisions to settle before concrete Tasks {#open-decisions}

- Human Assumptions and Expectations have been asked for and are not yet collected. Existing user wording defines the proposed requirements above; no invented or empty assumption set is recorded.
- Choose the first optional upload adapter/protocol and its supported credential mechanism; keep read and write locations independent.
- Define the publication policy for dirty/untracked local content and source inclusion. Local working caching must work without disguising it as a commit.
- Define the first complete supported surface catalog and verify static HTML/prototype isolation and subpath navigation with a focused experiment. No research Tasks should be put in the concrete implementation Plan.
- Set public snapshot retention and local eviction policy independently; decide which historical contexts are included in each publication.

## Scope and authority {#scope-boundary}

This feature covers the open-source generation, local reuse, portable read-only artifacts, configurable transfer boundaries and static-host interoperability. It does not include hosted GitHub authentication, a collaboration database, live commenting, remote mutation, account permissions or a cloud deployment. Those can consume the publication protocol in separately authorized work.

Sources for hosting capability: [GitHub Pages](https://docs.github.com/en/pages/getting-started-with-github-pages/what-is-github-pages), [Pages custom artifact workflows](https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages), [S3 static website content](https://docs.aws.amazon.com/AmazonS3/latest/userguide/WebsiteHosting.html) and [CloudFront S3 origins](https://docs.aws.amazon.com/AmazonCloudFront/latest/DeveloperGuide/DownloadDistS3AndCustomOrigins.html). These document hosting capabilities, not a deployed Change Saga publication or proof that the current reader is static.
